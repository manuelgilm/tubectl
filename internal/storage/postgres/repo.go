package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

type Video struct {
	ID               string
	Title            string
	Description      string
	ChannelID        string
	PublishedAt      sql.NullTime
	TranscriptStatus string
	Enabled          bool
}

type Comment struct {
	ID              string
	VideoID         string
	ParentID        sql.NullString
	AuthorChannelID sql.NullString
	AuthorName      string
	Body            string
	PublishedAt     time.Time
	UpdatedAt       time.Time
	IsOurs          bool
}

type Cursor struct {
	Scope           string
	LastPublishedAt time.Time
	LastCommentID   string
}

type ReplyJob struct {
	CommentID string
	State     string
	Draft     sql.NullString
	PostedID  sql.NullString
	Model     sql.NullString
	PromptRef sql.NullString
	Attempts  int
}

type Transcript struct {
	VideoID       string
	Language      string
	Content       string
	ContentSHA256 string
	Source        string
	TrackKind     string
	CaptionID     string
	FetchedAt     time.Time
}

func (r *Repo) UpsertVideo(ctx context.Context, v Video) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO videos (
			id, title, description, channel_id, published_at,
			transcript_status, enabled, registered_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, now(), now())
		ON CONFLICT (id) DO UPDATE SET
			title = CASE WHEN EXCLUDED.title <> '' THEN EXCLUDED.title ELSE videos.title END,
			description = CASE WHEN EXCLUDED.description <> '' THEN EXCLUDED.description ELSE videos.description END,
			channel_id = CASE WHEN EXCLUDED.channel_id <> '' THEN EXCLUDED.channel_id ELSE videos.channel_id END,
			published_at = CASE WHEN EXCLUDED.published_at IS NOT NULL THEN EXCLUDED.published_at ELSE videos.published_at END,
			enabled = EXCLUDED.enabled,
			updated_at = now()`,
		v.ID, v.Title, v.Description, v.ChannelID, v.PublishedAt, v.TranscriptStatus, v.Enabled)
	if err != nil {
		return fmt.Errorf("upsert video %s: %w", v.ID, err)
	}
	return nil
}

func (r *Repo) DisableAllVideos(ctx context.Context) error {
	_, err := r.db.ExecContext(ctx, `UPDATE videos SET enabled = false, updated_at = now()`)
	if err != nil {
		return fmt.Errorf("disable videos: %w", err)
	}
	return nil
}

func (r *Repo) ListEnabledVideos(ctx context.Context) ([]Video, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, title, description, channel_id, published_at, transcript_status, enabled
		FROM videos
		WHERE enabled = true
		ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("list videos: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var videos []Video
	for rows.Next() {
		var v Video
		if err := rows.Scan(&v.ID, &v.Title, &v.Description, &v.ChannelID,
			&v.PublishedAt, &v.TranscriptStatus, &v.Enabled); err != nil {
			return nil, fmt.Errorf("scan video: %w", err)
		}
		videos = append(videos, v)
	}
	return videos, rows.Err()
}

func (r *Repo) GetCursor(ctx context.Context, scope string) (*Cursor, error) {
	c := &Cursor{Scope: scope}
	err := r.db.QueryRowContext(ctx, `
		SELECT last_published_at, last_comment_id
		FROM cursors
		WHERE scope = $1`, scope).Scan(&c.LastPublishedAt, &c.LastCommentID)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get cursor %s: %w", scope, err)
	}
	return c, nil
}

func (r *Repo) SetCursor(ctx context.Context, c Cursor) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO cursors (scope, last_published_at, last_comment_id, updated_at)
		VALUES ($1, $2, $3, now())
		ON CONFLICT (scope) DO UPDATE SET
			last_published_at = EXCLUDED.last_published_at,
			last_comment_id = EXCLUDED.last_comment_id,
			updated_at = now()`,
		c.Scope, c.LastPublishedAt, c.LastCommentID)
	if err != nil {
		return fmt.Errorf("set cursor %s: %w", c.Scope, err)
	}
	return nil
}

func (r *Repo) UpsertComment(ctx context.Context, c Comment) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO comments (
			id, video_id, parent_id, author_channel_id, author_name,
			body, published_at, updated_at, is_ours
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (id) DO UPDATE SET
			parent_id = EXCLUDED.parent_id,
			author_channel_id = EXCLUDED.author_channel_id,
			author_name = EXCLUDED.author_name,
			body = EXCLUDED.body,
			published_at = EXCLUDED.published_at,
			updated_at = EXCLUDED.updated_at,
			is_ours = EXCLUDED.is_ours,
			deleted_at = NULL`,
		c.ID, c.VideoID, c.ParentID, c.AuthorChannelID, c.AuthorName,
		c.Body, c.PublishedAt, c.UpdatedAt, c.IsOurs)
	if err != nil {
		return fmt.Errorf("upsert comment %s: %w", c.ID, err)
	}
	return nil
}

func (r *Repo) GetComment(ctx context.Context, id string) (*Comment, error) {
	c := &Comment{ID: id}
	err := r.db.QueryRowContext(ctx, `
		SELECT video_id, parent_id, author_channel_id, author_name, body,
		       published_at, updated_at, is_ours
		FROM comments
		WHERE id = $1`, id).Scan(
		&c.VideoID, &c.ParentID, &c.AuthorChannelID, &c.AuthorName, &c.Body,
		&c.PublishedAt, &c.UpdatedAt, &c.IsOurs,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get comment %s: %w", id, err)
	}
	return c, nil
}

func (r *Repo) EnsureReplyJob(ctx context.Context, commentID string) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO reply_jobs (comment_id, state)
		VALUES ($1, 'pending')
		ON CONFLICT (comment_id) DO NOTHING`, commentID)
	if err != nil {
		return fmt.Errorf("ensure reply job %s: %w", commentID, err)
	}
	return nil
}

func (r *Repo) ListReplyJobs(ctx context.Context, limit int) ([]ReplyJob, error) {
	if limit <= 0 {
		limit = 25
	}
	rows, err := r.db.QueryContext(ctx, `
		SELECT comment_id, state, draft, posted_id, model, prompt_ref, attempts
		FROM reply_jobs
		WHERE state IN ('pending', 'drafted', 'posting')
		   OR (state = 'failed' AND (next_attempt_at IS NULL OR next_attempt_at <= now()))
		ORDER BY updated_at ASC
		LIMIT $1`, limit)
	if err != nil {
		return nil, fmt.Errorf("list reply jobs: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var jobs []ReplyJob
	for rows.Next() {
		var j ReplyJob
		if err := rows.Scan(&j.CommentID, &j.State, &j.Draft, &j.PostedID,
			&j.Model, &j.PromptRef, &j.Attempts); err != nil {
			return nil, fmt.Errorf("scan reply job: %w", err)
		}
		jobs = append(jobs, j)
	}
	return jobs, rows.Err()
}

func (r *Repo) MarkDrafted(ctx context.Context, commentID, draft, model, promptRef string) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE reply_jobs
		SET state = 'drafted', draft = $2, model = $3, prompt_ref = $4,
		    last_error = NULL, updated_at = now()
		WHERE comment_id = $1`, commentID, draft, model, promptRef)
	if err != nil {
		return fmt.Errorf("mark drafted %s: %w", commentID, err)
	}
	return nil
}

func (r *Repo) ClaimForPosting(ctx context.Context, commentID string) (bool, error) {
	result, err := r.db.ExecContext(ctx, `
		UPDATE reply_jobs
		SET state = 'posting', updated_at = now()
		WHERE comment_id = $1 AND state IN ('pending', 'drafted', 'failed')`, commentID)
	if err != nil {
		return false, fmt.Errorf("claim reply job %s: %w", commentID, err)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("claim reply job rows %s: %w", commentID, err)
	}
	return n > 0, nil
}

func (r *Repo) MarkPosted(ctx context.Context, commentID, postedID, draft string) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE reply_jobs
		SET state = 'posted', posted_id = $2, posted_at = now(),
		    draft = $3, last_error = NULL, updated_at = now()
		WHERE comment_id = $1`, commentID, postedID, draft)
	if err != nil {
		return fmt.Errorf("mark posted %s: %w", commentID, err)
	}
	return nil
}

func (r *Repo) MarkFailed(ctx context.Context, commentID, errMessage string, nextAttempt sql.NullTime) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE reply_jobs
		SET state = 'failed', attempts = attempts + 1, last_error = $2,
		    next_attempt_at = $3, updated_at = now()
		WHERE comment_id = $1`, commentID, errMessage, nextAttempt)
	if err != nil {
		return fmt.Errorf("mark failed %s: %w", commentID, err)
	}
	return nil
}

// MarkSkipped parks a reply job permanently, for cases that cannot succeed on
// retry (for example, the parent comment was deleted).
func (r *Repo) MarkSkipped(ctx context.Context, commentID, reason string) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE reply_jobs
		SET state = 'skipped', last_error = $2, next_attempt_at = NULL, updated_at = now()
		WHERE comment_id = $1`, commentID, reason)
	if err != nil {
		return fmt.Errorf("mark skipped %s: %w", commentID, err)
	}
	return nil
}

func (r *Repo) RequeuePosting(ctx context.Context, commentID, state string) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE reply_jobs
		SET state = $2, updated_at = now()
		WHERE comment_id = $1 AND state = 'posting'`, commentID, state)
	if err != nil {
		return fmt.Errorf("requeue posting %s: %w", commentID, err)
	}
	return nil
}

func (r *Repo) SaveReplyAttempt(ctx context.Context, commentID string, attemptNo int, state, model, promptRef, promptText, draft, errMessage string) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO reply_attempts
			(comment_id, attempt_no, state, model, prompt_ref, prompt_text, draft, error_message)
		VALUES
			($1, $2, $3, $4, $5, $6, $7, $8)`,
		commentID, attemptNo, state, model, promptRef, promptText, draft, errMessage)
	if err != nil {
		return fmt.Errorf("save reply attempt %s: %w", commentID, err)
	}
	return nil
}

func (r *Repo) CountPostedToday(ctx context.Context) (int, error) {
	var count int
	err := r.db.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM reply_jobs
		WHERE posted_at >= date_trunc('day', now() AT TIME ZONE 'UTC') AT TIME ZONE 'UTC'`).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("count posted today: %w", err)
	}
	return count, nil
}

func (r *Repo) StartJobRun(ctx context.Context, runID, jobName string) (int64, error) {
	var id int64
	err := r.db.QueryRowContext(ctx, `
		INSERT INTO job_runs (run_id, job_name, started_at, status)
		VALUES ($1::uuid, $2, now(), 'running')
		RETURNING id`, runID, jobName).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("start job run: %w", err)
	}
	return id, nil
}

func (r *Repo) FinishJobRun(ctx context.Context, id int64, status string, processed, posted, failed int, errMessage string) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE job_runs
		SET finished_at = now(), status = $2, processed = $3,
		    posted = $4, failed = $5, error_message = $6
		WHERE id = $1`, id, status, processed, posted, failed, nullString(errMessage))
	if err != nil {
		return fmt.Errorf("finish job run %d: %w", id, err)
	}
	return nil
}

func (r *Repo) GetTranscript(ctx context.Context, videoID, language string) (*Transcript, error) {
	t := &Transcript{VideoID: videoID, Language: language}
	err := r.db.QueryRowContext(ctx, `
		SELECT content, content_sha256, source, track_kind, caption_id, fetched_at
		FROM transcripts
		WHERE video_id = $1 AND language = $2`, videoID, language).Scan(
		&t.Content, &t.ContentSHA256, &t.Source, &t.TrackKind, &t.CaptionID, &t.FetchedAt,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get transcript %s/%s: %w", videoID, language, err)
	}
	return t, nil
}

func (r *Repo) SaveTranscript(ctx context.Context, t Transcript) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO transcripts (
			video_id, language, content, content_sha256, source,
			track_kind, caption_id, fetched_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (video_id, language) DO UPDATE SET
			content = EXCLUDED.content,
			content_sha256 = EXCLUDED.content_sha256,
			source = EXCLUDED.source,
			track_kind = EXCLUDED.track_kind,
			caption_id = EXCLUDED.caption_id,
			fetched_at = EXCLUDED.fetched_at`,
		t.VideoID, t.Language, t.Content, t.ContentSHA256, t.Source, t.TrackKind, t.CaptionID, t.FetchedAt)
	if err != nil {
		return fmt.Errorf("save transcript %s/%s: %w", t.VideoID, t.Language, err)
	}
	return nil
}

func (r *Repo) SetVideoTranscriptStatus(ctx context.Context, videoID, status string) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE videos
		SET transcript_status = $2, updated_at = now()
		WHERE id = $1`, videoID, status)
	if err != nil {
		return fmt.Errorf("set transcript status %s: %w", videoID, err)
	}
	return nil
}

func nullString(s string) sql.NullString {
	return sql.NullString{String: s, Valid: s != ""}
}
