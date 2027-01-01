package worker

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/manuelgilm/mlflow-go"
	"github.com/manuelgilm/tubectl/internal/ai"
	"github.com/manuelgilm/tubectl/internal/prompting"
	"github.com/manuelgilm/tubectl/internal/storage/postgres"
	"github.com/manuelgilm/tubectl/internal/youtube"
	"gopkg.in/yaml.v3"
)

const (
	maxReplyRunes    = 9000
	maxReplyAttempts = 5
)

type workerRepo interface {
	ClaimForPosting(ctx context.Context, commentID string) (bool, error)
	CountPostedToday(ctx context.Context) (int, error)
	DisableAllVideos(ctx context.Context) error
	EnsureReplyJob(ctx context.Context, commentID string) error
	FinishJobRun(ctx context.Context, id int64, status string, processed, posted, failed int, errMessage string) error
	GetComment(ctx context.Context, id string) (*postgres.Comment, error)
	GetCursor(ctx context.Context, scope string) (*postgres.Cursor, error)
	GetTranscript(ctx context.Context, videoID, language string) (*postgres.Transcript, error)
	ListEnabledVideos(ctx context.Context) ([]postgres.Video, error)
	ListReplyJobs(ctx context.Context, limit int) ([]postgres.ReplyJob, error)
	MarkDrafted(ctx context.Context, commentID, draft, model, promptRef string) error
	MarkFailed(ctx context.Context, commentID, errMessage string, nextAttempt sql.NullTime) error
	MarkPosted(ctx context.Context, commentID, postedID, draft string) error
	MarkSkipped(ctx context.Context, commentID, reason string) error
	RequeuePosting(ctx context.Context, commentID, state string) error
	SaveReplyAttempt(ctx context.Context, commentID string, attemptNo int, state, model, promptRef, promptText, draft, errMessage string) error
	SaveTranscript(ctx context.Context, t postgres.Transcript) error
	SetCursor(ctx context.Context, c postgres.Cursor) error
	SetVideoTranscriptStatus(ctx context.Context, videoID, status string) error
	StartJobRun(ctx context.Context, runID, jobName string) (int64, error)
	UpsertComment(ctx context.Context, c postgres.Comment) error
	UpsertVideo(ctx context.Context, v postgres.Video) error
}

type youtubeAPI interface {
	GetCommentThreadsPage(ctx context.Context, videoID, pageToken string, maxResults int, order string) (*youtube.CommentThreadsPage, error)
	GetVideo(ctx context.Context, videoID string) (*youtube.Video, error)
	ListCommentReplies(ctx context.Context, parentID string) ([]youtube.Comment, error)
	ReplyToComment(ctx context.Context, parentID, text string) (*youtube.Comment, error)
}

type transcriptAPI interface {
	DownloadTranscript(ctx context.Context, videoID, language string) (*youtube.Transcript, error)
}

type Worker struct {
	cfg    Config
	log    *slog.Logger
	repo   workerRepo
	bot    youtubeAPI
	owner  transcriptAPI
	mlflow *mlflow.Client

	botChannelID string
	llm          *ai.Client
	llmFallback  *ai.Client
	promptRef    string

	transcripts map[string]string
}

// Run opens the database, applies migrations, and executes one worker cycle.
func Run(ctx context.Context, cfg Config, logger *slog.Logger) error {
	if cfg.MigrateOnly {
		dbURL, err := LoadDatabaseURL(ctx, cfg)
		if err != nil {
			return err
		}
		if err := postgres.Migrate(ctx, dbURL); err != nil {
			return err
		}
		logger.Info("migrations applied")
		return nil
	}

	secrets, err := LoadSecrets(ctx, cfg, logger)
	if err != nil {
		return err
	}

	db, err := postgres.Open(ctx, secrets.DatabaseURL)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()

	if err := postgres.Migrate(ctx, secrets.DatabaseURL); err != nil {
		return err
	}

	repo := postgres.NewRepo(db)
	release, acquired, err := repo.AcquireRunLock(ctx)
	if err != nil {
		return err
	}
	if !acquired {
		logger.Info("another worker run is already active; skipping this cycle")
		return nil
	}
	defer release()

	botToken, err := youtube.TokenFromSecret(ctx, secrets.YouTubeClientID, secrets.YouTubeClientSecret, secrets.YouTubeRefreshToken)
	if err != nil {
		return fmt.Errorf("load bot token: %w", err)
	}
	botClient := youtube.NewClient(botToken)

	channel, err := botClient.GetMyChannel(ctx)
	if err != nil {
		return fmt.Errorf("get bot channel: %w", err)
	}

	ownerClient := botClient
	if secrets.YouTubeOwnerToken != "" {
		ownerToken, err := youtube.TokenFromSecret(ctx, secrets.YouTubeClientID, secrets.YouTubeClientSecret, secrets.YouTubeOwnerToken)
		if err != nil {
			logger.Warn("owner token unavailable; transcript downloads will use the bot token", "error", err)
		} else {
			ownerClient = youtube.NewClient(ownerToken)
		}
	} else {
		logger.Warn("owner token not configured; transcript downloads will use the bot token")
	}

	w := &Worker{
		cfg:          cfg,
		log:          logger,
		repo:         repo,
		bot:          botClient,
		owner:        ownerClient,
		botChannelID: channel.ID,
		promptRef:    "default",
		transcripts:  make(map[string]string),
	}

	if cfg.PromptName != "" {
		w.promptRef = cfg.PromptName
		if secrets.MLflowUsername != "" && secrets.MLflowPassword != "" {
			client, err := mlflow.New(
				mlflow.WithTrackingURI(cfg.MLflowServer),
				mlflow.WithBasicAuth(secrets.MLflowUsername, secrets.MLflowPassword),
			)
			if err != nil {
				logger.Warn("could not build MLflow client; using default prompt", "error", err)
			} else {
				w.mlflow = client
			}
		}
	}

	w.llm, w.llmFallback = buildLLMClients(cfg, secrets, logger)

	return w.run(ctx)
}

func buildLLMClients(cfg Config, secrets *Secrets, logger *slog.Logger) (*ai.Client, *ai.Client) {
	if secrets.MLflowUsername != "" && secrets.MLflowPassword != "" {
		primary := ai.NewClient("", cfg.Model).
			WithBaseURL(strings.TrimRight(cfg.MLflowServer, "/")+"/gateway/mlflow/v1").
			WithBasicAuth(secrets.MLflowUsername, secrets.MLflowPassword)
		logger.Info("using MLflow gateway for completions", "model", cfg.Model)
		if secrets.OpenAIAPIKey != "" {
			return primary, ai.NewClient(secrets.OpenAIAPIKey, cfg.Model)
		}
		return primary, nil
	}
	if secrets.OpenAIAPIKey != "" {
		logger.Info("using OpenAI directly for completions", "model", cfg.Model)
		return ai.NewClient(secrets.OpenAIAPIKey, cfg.Model), nil
	}
	logger.Warn("no LLM credentials configured; reply generation will fail")
	return nil, nil
}

func (w *Worker) run(ctx context.Context) error {
	runID := uuid.NewString()
	runDBID, err := w.repo.StartJobRun(ctx, runID, "worker")
	if err != nil {
		return err
	}
	runLog := w.log.With("run_id", runID)
	runLog.Info("worker run started")

	var (
		processed int
		posted    int
		failed    int
		runErr    error
	)

	videos, err := w.syncVideos(ctx, runLog)
	if err != nil {
		runErr = errors.Join(runErr, err)
	}

	for _, videoID := range videos {
		n, err := w.pollVideo(ctx, videoID, runLog)
		processed += n
		if err != nil {
			runLog.Error("video poll failed", "video_id", videoID, "error", err)
			runErr = errors.Join(runErr, err)
			continue
		}
		runLog.Info("video polled", "video_id", videoID, "comments", n)
	}

	posted, failed, err = w.processReplies(ctx, runLog)
	if err != nil {
		runErr = errors.Join(runErr, err)
	}

	status := "succeeded"
	errorMessage := ""
	if runErr != nil {
		status = "failed"
		errorMessage = runErr.Error()
	}
	if err := w.repo.FinishJobRun(ctx, runDBID, status, processed, posted, failed, errorMessage); err != nil {
		runLog.Error("could not finish job run", "error", err)
	}

	runLog.Info("worker run finished",
		"status", status,
		"processed", processed,
		"posted", posted,
		"failed", failed,
	)
	return runErr
}

func (w *Worker) syncVideos(ctx context.Context, logger *slog.Logger) ([]string, error) {
	if w.cfg.VideoID != "" {
		if err := w.upsertVideo(ctx, w.cfg.VideoID, logger); err != nil {
			return nil, err
		}
		return []string{w.cfg.VideoID}, nil
	}

	data, err := os.ReadFile(w.cfg.RegisteredVideosFile)
	if err != nil {
		logger.Warn("registered videos file unavailable; using enabled videos from SQL",
			"file", w.cfg.RegisteredVideosFile, "error", err)
		videos, listErr := w.repo.ListEnabledVideos(ctx)
		if listErr != nil {
			return nil, listErr
		}
		ids := make([]string, 0, len(videos))
		for _, video := range videos {
			ids = append(ids, video.ID)
		}
		return ids, nil
	}

	var file struct {
		Videos []string `yaml:"videos"`
	}
	if err := yaml.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("parse %s: %w", w.cfg.RegisteredVideosFile, err)
	}

	if err := w.repo.DisableAllVideos(ctx); err != nil {
		return nil, err
	}

	seen := make(map[string]struct{}, len(file.Videos))
	ids := make([]string, 0, len(file.Videos))
	for _, id := range file.Videos {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		if err := w.upsertVideo(ctx, id, logger); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	logger.Info("video registry synced", "videos", len(ids), "file", w.cfg.RegisteredVideosFile)
	return ids, nil
}

func (w *Worker) upsertVideo(ctx context.Context, videoID string, logger *slog.Logger) error {
	record := postgres.Video{
		ID:               videoID,
		Title:            "",
		Description:      "",
		ChannelID:        "",
		TranscriptStatus: "pending",
		Enabled:          true,
	}
	video, err := w.bot.GetVideo(ctx, videoID)
	if err != nil {
		logger.Warn("could not fetch video metadata; polling will continue", "video_id", videoID, "error", err)
	} else {
		record.Title = video.Snippet.Title
		record.Description = video.Snippet.Description
		record.ChannelID = video.Snippet.ChannelID
		if !video.Snippet.PublishedAt.IsZero() {
			record.PublishedAt.Valid = true
			record.PublishedAt.Time = video.Snippet.PublishedAt
		}
	}
	return w.repo.UpsertVideo(ctx, record)
}

type cursorPoint struct {
	published time.Time
	id        string
}

func (w *Worker) pollVideo(ctx context.Context, videoID string, logger *slog.Logger) (int, error) {
	scope := "video:" + videoID
	cursor, err := w.repo.GetCursor(ctx, scope)
	if err != nil {
		return 0, err
	}

	cutoff := time.Now().UTC().AddDate(0, 0, -w.cfg.BackfillDays)
	pageToken := ""
	processed := 0
	done := false
	capped := false
	var first, last *cursorPoint

	for page := 0; page < w.cfg.MaxPages; page++ {
		result, err := w.bot.GetCommentThreadsPage(ctx, videoID, pageToken, 100, "time")
		if err != nil {
			return processed, err
		}

		for _, thread := range result.Items {
			top := thread.Snippet.TopLevelComment
			commentID := top.ID
			if commentID == "" {
				commentID = thread.ID
			}
			published, err := parseYouTubeTime(top.Snippet.PublishedAt)
			if err != nil {
				logger.Warn("skipping comment with invalid publishedAt",
					"video_id", videoID, "comment_id", commentID,
					"published_at", top.Snippet.PublishedAt, "error", err)
				continue
			}
			if cursor != nil && !isAfterCursor(published, commentID, cursor) {
				done = true
				break
			}
			if published.Before(cutoff) {
				done = true
				break
			}

			updated, err := parseYouTubeTime(top.Snippet.UpdatedAt)
			if err != nil {
				updated = published
			}
			isOurs := w.botChannelID != "" && top.Snippet.AuthorChannelID.Value == w.botChannelID
			body := firstNonEmpty(top.Snippet.TextOriginal, top.Snippet.TextDisplay)

			if err := w.repo.UpsertComment(ctx, postgres.Comment{
				ID:              commentID,
				VideoID:         videoID,
				AuthorChannelID: nullString(top.Snippet.AuthorChannelID.Value),
				AuthorName:      top.Snippet.AuthorDisplayName,
				Body:            body,
				PublishedAt:     published,
				UpdatedAt:       updated,
				IsOurs:          isOurs,
			}); err != nil {
				return processed, err
			}
			processed++

			if first == nil {
				first = &cursorPoint{published: published, id: commentID}
			}
			last = &cursorPoint{published: published, id: commentID}

			replies := thread.Snippet.Replies.Comments
			if len(replies) < thread.Snippet.TotalReplyCount {
				// YouTube only returns a limited number of replies inline (often
				// none for a video listing); fetch the full list so the bot's own
				// replies are detected and stored.
				fetched, err := w.bot.ListCommentReplies(ctx, commentID)
				if err != nil {
					logger.Warn("could not list replies; reply detection may be incomplete",
						"video_id", videoID, "comment_id", commentID, "error", err)
				} else {
					replies = fetched
				}
			}

			alreadyReplied := false
			for _, reply := range replies {
				if w.botChannelID != "" && reply.Snippet.AuthorChannelID.Value == w.botChannelID {
					alreadyReplied = true
				}
				if err := w.upsertReply(ctx, videoID, commentID, reply); err != nil {
					return processed, err
				}
			}

			if !isOurs && !alreadyReplied {
				if err := w.repo.EnsureReplyJob(ctx, commentID); err != nil {
					return processed, err
				}
			}
		}

		pageToken = result.NextPageToken
		if done || pageToken == "" {
			break
		}
		if page == w.cfg.MaxPages-1 {
			capped = true
		}
	}

	point := first
	if capped && last != nil {
		// Continue from the oldest processed comment on the next run instead of
		// skipping the pages we did not reach.
		point = last
	}
	if point != nil {
		if err := w.repo.SetCursor(ctx, postgres.Cursor{
			Scope:           scope,
			LastPublishedAt: point.published,
			LastCommentID:   point.id,
		}); err != nil {
			return processed, err
		}
	}
	return processed, nil
}

func (w *Worker) upsertReply(ctx context.Context, videoID, parentID string, reply youtube.Comment) error {
	if reply.ID == "" {
		return nil
	}
	published, err := parseYouTubeTime(reply.Snippet.PublishedAt)
	if err != nil {
		return nil
	}
	updated, err := parseYouTubeTime(reply.Snippet.UpdatedAt)
	if err != nil {
		updated = published
	}
	parent := reply.Snippet.ParentID
	if parent == "" {
		parent = parentID
	}
	return w.repo.UpsertComment(ctx, postgres.Comment{
		ID:              reply.ID,
		VideoID:         videoID,
		ParentID:        nullString(parent),
		AuthorChannelID: nullString(reply.Snippet.AuthorChannelID.Value),
		AuthorName:      reply.Snippet.AuthorDisplayName,
		Body:            firstNonEmpty(reply.Snippet.TextOriginal, reply.Snippet.TextDisplay),
		PublishedAt:     published,
		UpdatedAt:       updated,
		IsOurs:          w.botChannelID != "" && reply.Snippet.AuthorChannelID.Value == w.botChannelID,
	})
}

func (w *Worker) processReplies(ctx context.Context, logger *slog.Logger) (int, int, error) {
	postedToday, err := w.repo.CountPostedToday(ctx)
	if err != nil {
		return 0, 0, err
	}
	if postedToday >= w.cfg.MaxRepliesPerDay {
		logger.Warn("daily reply cap reached", "posted_today", postedToday, "cap", w.cfg.MaxRepliesPerDay)
		return 0, 0, nil
	}

	jobs, err := w.repo.ListReplyJobs(ctx, w.cfg.MaxRepliesPerRun)
	if err != nil {
		return 0, 0, err
	}

	posted := 0
	failed := 0
	for _, job := range jobs {
		if w.cfg.MaxRepliesPerDay > 0 && postedToday+posted >= w.cfg.MaxRepliesPerDay {
			logger.Warn("daily reply cap reached during run", "posted_today", postedToday+posted, "cap", w.cfg.MaxRepliesPerDay)
			break
		}
		comment, err := w.repo.GetComment(ctx, job.CommentID)
		if err != nil {
			logger.Error("could not load comment", "comment_id", job.CommentID, "error", err)
			failed++
			continue
		}
		if comment == nil || comment.IsOurs {
			continue
		}

		jobLog := logger.With("comment_id", job.CommentID, "video_id", comment.VideoID)

		if job.State == "posting" {
			reconciled, err := w.reconcilePosting(ctx, comment.ID, job.Draft.String)
			if err != nil {
				jobLog.Error("could not reconcile posting state", "error", err)
				failed++
				continue
			}
			if reconciled {
				jobLog.Info("reconciled previously posted reply")
				posted++
				continue
			}
			if err := w.repo.RequeuePosting(ctx, comment.ID, "drafted"); err != nil {
				jobLog.Error("could not requeue reply", "error", err)
				failed++
				continue
			}
			job.State = "drafted"
		}

		if job.State == "failed" && strings.TrimSpace(job.Draft.String) != "" {
			// The previous post may have reached YouTube even though the job was
			// marked failed. Reconcile before retrying so we do not double-post.
			reconciled, err := w.reconcilePosting(ctx, comment.ID, job.Draft.String)
			if err != nil {
				jobLog.Error("could not reconcile failed post", "error", err)
				failed++
				continue
			}
			if reconciled {
				jobLog.Info("reconciled previously posted reply for failed job")
				posted++
				continue
			}
		}

		draft := job.Draft.String
		promptText := ""
		if job.State == "pending" || strings.TrimSpace(draft) == "" {
			transcript := w.transcript(ctx, comment.VideoID, jobLog)
			systemText := w.systemPrompt(ctx, transcript, jobLog)
			promptText = formatPromptRecord(systemText, comment.Body)
			draft, err = w.generate(ctx, systemText, comment.Body)
			if err != nil {
				w.failJob(ctx, job, err, promptText, jobLog)
				failed++
				continue
			}
			if strings.TrimSpace(draft) == "" {
				w.failJob(ctx, job, fmt.Errorf("model returned an empty reply"), promptText, jobLog)
				failed++
				continue
			}
			if w.cfg.DryRun {
				jobLog.Info("dry run: reply generated; not saving draft", "chars", len([]rune(draft)))
			} else {
				if err := w.repo.MarkDrafted(ctx, comment.ID, draft, w.cfg.Model, w.promptRef); err != nil {
					jobLog.Error("could not store draft", "error", err)
					failed++
					continue
				}
				job.Draft = sql.NullString{String: draft, Valid: true}
				if err := w.repo.SaveReplyAttempt(ctx, comment.ID, job.Attempts+1, "drafted",
					w.cfg.Model, w.promptRef, promptText, draft, ""); err != nil {
					jobLog.Warn("could not save reply attempt", "error", err)
				}
				jobLog.Info("reply drafted", "chars", len([]rune(draft)))
			}
		}

		if w.cfg.DryRun {
			jobLog.Info("dry run: not posting reply")
			continue
		}

		claimed, err := w.repo.ClaimForPosting(ctx, comment.ID)
		if err != nil {
			jobLog.Error("could not claim reply", "error", err)
			failed++
			continue
		}
		if !claimed {
			continue
		}

		reply, err := w.bot.ReplyToComment(ctx, comment.ID, draft)
		if err != nil {
			// The request may have been applied even though the response failed.
			// Check for our reply before scheduling a retry.
			if reconciled, rerr := w.reconcilePosting(ctx, comment.ID, draft); rerr == nil && reconciled {
				jobLog.Info("reply found after post error; treating as posted")
				posted++
				continue
			}
			job.Draft = sql.NullString{String: draft, Valid: draft != ""}
			if isDeletedCommentError(err) {
				// The comment was deleted upstream; retrying cannot succeed.
				if serr := w.repo.MarkSkipped(ctx, comment.ID, err.Error()); serr != nil {
					jobLog.Error("could not mark reply skipped", "error", serr)
				} else if serr := w.repo.SaveReplyAttempt(ctx, comment.ID, job.Attempts+1, "skipped",
					w.cfg.Model, w.promptRef, promptText, draft, err.Error()); serr != nil {
					jobLog.Warn("could not save skipped attempt", "error", serr)
				}
				jobLog.Warn("comment no longer exists; skipping reply", "error", err)
				continue
			}
			w.failJob(ctx, job, err, promptText, jobLog)
			failed++
			continue
		}
		if err := w.repo.MarkPosted(ctx, comment.ID, reply.ID, draft); err != nil {
			jobLog.Error("reply posted but could not be recorded", "posted_id", reply.ID, "error", err)
			failed++
			continue
		}
		if err := w.repo.SaveReplyAttempt(ctx, comment.ID, job.Attempts+1, "posted",
			w.cfg.Model, w.promptRef, promptText, draft, ""); err != nil {
			jobLog.Warn("could not save reply attempt", "error", err)
		}
		jobLog.Info("reply posted", "posted_id", reply.ID)
		posted++
	}
	return posted, failed, nil
}

func (w *Worker) reconcilePosting(ctx context.Context, commentID, draft string) (bool, error) {
	replies, err := w.bot.ListCommentReplies(ctx, commentID)
	if err != nil {
		return false, err
	}
	for _, reply := range replies {
		if w.botChannelID != "" && reply.Snippet.AuthorChannelID.Value == w.botChannelID {
			if err := w.repo.MarkPosted(ctx, commentID, reply.ID, draft); err != nil {
				return false, err
			}
			if err := w.repo.SaveReplyAttempt(ctx, commentID, 1, "posted", "", "", "", draft, "reconciled existing reply"); err != nil {
				w.log.Warn("could not save reconciled attempt", "comment_id", commentID, "error", err)
			}
			return true, nil
		}
	}
	return false, nil
}

func (w *Worker) failJob(ctx context.Context, job postgres.ReplyJob, cause error, promptText string, logger *slog.Logger) {
	attempt := job.Attempts + 1
	if attempt >= maxReplyAttempts {
		reason := fmt.Sprintf("max attempts reached (%d): %v", maxReplyAttempts, cause)
		if err := w.repo.MarkSkipped(ctx, job.CommentID, reason); err != nil {
			logger.Error("could not mark reply skipped", "error", err)
		}
		if err := w.repo.SaveReplyAttempt(ctx, job.CommentID, attempt, "skipped",
			w.cfg.Model, w.promptRef, promptText, job.Draft.String, cause.Error()); err != nil {
			logger.Warn("could not save skipped attempt", "error", err)
		}
		logger.Error("reply skipped after max attempts", "attempt", attempt, "error", cause)
		return
	}
	next := time.Now().UTC().Add(backoff(attempt))
	if err := w.repo.MarkFailed(ctx, job.CommentID, cause.Error(), sqlNullTime(next)); err != nil {
		logger.Error("could not mark reply failed", "error", err)
	}
	if err := w.repo.SaveReplyAttempt(ctx, job.CommentID, attempt, "failed",
		w.cfg.Model, w.promptRef, promptText, job.Draft.String, cause.Error()); err != nil {
		logger.Warn("could not save failed attempt", "error", err)
	}
	logger.Error("reply failed", "attempt", attempt, "next_attempt", next, "error", cause)
}

func (w *Worker) transcript(ctx context.Context, videoID string, logger *slog.Logger) string {
	if content, ok := w.transcripts[videoID]; ok {
		return content
	}

	stored, err := w.repo.GetTranscript(ctx, videoID, w.cfg.TranscriptLanguage)
	if err != nil {
		logger.Warn("could not load cached transcript", "error", err)
	}
	if stored != nil {
		w.transcripts[videoID] = stored.Content
		_ = w.repo.SetVideoTranscriptStatus(ctx, videoID, "available")
		return stored.Content
	}

	transcript, err := w.owner.DownloadTranscript(ctx, videoID, w.cfg.TranscriptLanguage)
	if err != nil {
		logger.Warn("transcript unavailable", "language", w.cfg.TranscriptLanguage, "error", err)
		_ = w.repo.SetVideoTranscriptStatus(ctx, videoID, "unavailable")
		w.transcripts[videoID] = ""
		return ""
	}

	var builder strings.Builder
	for _, line := range transcript.Lines {
		if builder.Len() > 0 {
			builder.WriteByte(' ')
		}
		builder.WriteString(line.Text)
	}
	content := strings.TrimSpace(builder.String())
	sum := sha256.Sum256([]byte(content))
	source := "owner"
	if transcript.TrackKind == "public" {
		source = "public"
	}

	if err := w.repo.SaveTranscript(ctx, postgres.Transcript{
		VideoID:       videoID,
		Language:      w.cfg.TranscriptLanguage,
		Content:       content,
		ContentSHA256: hex.EncodeToString(sum[:]),
		Source:        source,
		TrackKind:     transcript.TrackKind,
		CaptionID:     transcript.CaptionID,
		FetchedAt:     time.Now().UTC(),
	}); err != nil {
		logger.Warn("could not cache transcript", "error", err)
	} else {
		_ = w.repo.SetVideoTranscriptStatus(ctx, videoID, "available")
	}
	w.transcripts[videoID] = content
	logger.Info("transcript fetched", "language", transcript.Language, "source", source, "chars", len([]rune(content)))
	return content
}

// systemPrompt builds the system message: persona, guidelines, and transcript.
// The viewer comment is sent separately as the user message.
func (w *Worker) systemPrompt(ctx context.Context, transcript string, logger *slog.Logger) string {
	if w.mlflow != nil && w.cfg.PromptName != "" {
		template, err := w.mlflow.Prompts.Load(ctx, w.cfg.PromptName)
		if err != nil {
			logger.Warn("could not load MLflow prompt; using default", "prompt", w.cfg.PromptName, "error", err)
		} else if template != "" {
			return prompting.RenderSystemTemplate(template, transcript)
		}
	}
	return prompting.DefaultBotSystemText(transcript)
}

// formatPromptRecord stores both messages in reply_attempts.prompt_text so the
// audit trail reflects what the model saw.
func formatPromptRecord(system, comment string) string {
	return system + "\n\n[user]\n" + comment
}

func (w *Worker) generate(ctx context.Context, system, comment string) (string, error) {
	if w.llm == nil {
		return "", fmt.Errorf("no LLM client configured")
	}
	messages := prompting.BuildBotMessages(system, comment)
	reply, err := w.llm.Complete(ctx, messages)
	if err == nil {
		return truncateReply(reply), nil
	}

	if w.llmFallback == nil || !strings.Contains(w.llm.BaseURL(), "/gateway/mlflow/v1") {
		return "", err
	}
	if !ai.IsGatewayFallbackError(err) {
		return "", err
	}
	fallbackReply, fallbackErr := w.llmFallback.Complete(ctx, messages)
	if fallbackErr != nil {
		return "", fallbackErr
	}
	return truncateReply(fallbackReply), nil
}

// isDeletedCommentError reports whether the YouTube API rejected the reply
// because the parent comment no longer exists.
func isDeletedCommentError(err error) bool {
	var apiErr *youtube.APIError
	return errors.As(err, &apiErr) && apiErr.Code == http.StatusNotFound
}

func parseYouTubeTime(value string) (time.Time, error) {
	if value == "" {
		return time.Time{}, fmt.Errorf("empty timestamp")
	}
	t, err := time.Parse(time.RFC3339, value)
	if err != nil {
		t, err = time.Parse(time.RFC3339Nano, value)
	}
	if err != nil {
		return time.Time{}, err
	}
	return t.UTC(), nil
}

func isAfterCursor(published time.Time, commentID string, cursor *postgres.Cursor) bool {
	if published.After(cursor.LastPublishedAt) {
		return true
	}
	if published.Equal(cursor.LastPublishedAt) {
		return commentID > cursor.LastCommentID
	}
	return false
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func truncateReply(reply string) string {
	reply = strings.TrimSpace(reply)
	runes := []rune(reply)
	if len(runes) > maxReplyRunes {
		return string(runes[:maxReplyRunes])
	}
	return reply
}

func backoff(attempt int) time.Duration {
	delay := 5 * time.Minute
	for i := 1; i < attempt && delay < 6*time.Hour; i++ {
		delay *= 2
	}
	if delay > 6*time.Hour {
		return 6 * time.Hour
	}
	return delay
}

func sqlNullTime(value time.Time) sql.NullTime {
	return sql.NullTime{Time: value, Valid: !value.IsZero()}
}

func nullString(value string) sql.NullString {
	return sql.NullString{String: value, Valid: value != ""}
}
