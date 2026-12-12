package sqlserver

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
		MERGE dbo.videos WITH (HOLDLOCK) AS target
		USING (SELECT @p1 AS id) AS source
		ON target.id = source.id
		WHEN MATCHED THEN UPDATE SET
			title = @p2,
			description = @p3,
			channel_id = @p4,
			published_at = @p5,
			transcript_status = @p6,
			enabled = @p7,
			updated_at = SYSUTCDATETIME()
		WHEN NOT MATCHED THEN INSERT
			(id, title, description, channel_id, published_at, transcript_status, enabled, registered_at, updated_at)
		VALUES
			(@p1, @p2, @p3, @p4, @p5, @p6, @p7, SYSUTCDATETIME(), SYSUTCDATETIME());`,
		v.ID, v.Title, v.Description, v.ChannelID, v.PublishedAt, v.TranscriptStatus, v.Enabled)
	if err != nil {
		return fmt.Errorf("upsert video %s: %w", v.ID, err)
	}
	return nil
}

func (r *Repo) DisableAllVideos(ctx context.Context) error {
	_, err := r.db.ExecContext(ctx, `UPDATE dbo.videos SET enabled = 0, updated_at = SYSUTCDATETIME()`)
	if err != nil {
		return fmt.Errorf("disable videos: %w", err)
	}
	return nil
}

func (r *Repo) ListEnabledVideos(ctx context.Context) ([]Video, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, title, description, channel_id, published_at, transcript_status, enabled
		FROM dbo.videos
		WHERE enabled = 1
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
		FROM dbo.cursors
		WHERE scope = @p1`, scope).Scan(&c.LastPublishedAt, &c.LastCommentID)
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
		MERGE dbo.cursors WITH (HOLDLOCK) AS target
		USING (SELECT @p1 AS scope) AS source
		ON target.scope = source.scope
		WHEN MATCHED THEN UPDATE SET
			last_published_at = @p2,
			last_comment_id = @p3,
			updated_at = SYSUTCDATETIME()
		WHEN NOT MATCHED THEN INSERT
			(scope, last_published_at, last_comment_id)
		VALUES
			(@p1, @p2, @p3);`,
		c.Scope, c.LastPublishedAt, c.LastCommentID)
	if err != nil {
		return fmt.Errorf("set cursor %s: %w", c.Scope, err)
	}
	return nil
}

func (r *Repo) UpsertComment(ctx context.Context, c Comment) error {
	_, err := r.db.ExecContext(ctx, `
		MERGE dbo.comments WITH (HOLDLOCK) AS target
		USING (SELECT @p1 AS id) AS source
		ON target.id = source.id
		WHEN MATCHED THEN UPDATE SET
			parent_id = @p3,
			author_channel_id = @p4,
			author_name = @p5,
			body = @p6,
			published_at = @p7,
			updated_at = @p8,
			is_ours = @p9,
			deleted_at = NULL
		WHEN NOT MATCHED THEN INSERT
			(id, video_id, parent_id, author_channel_id, author_name, body, published_at, updated_at, is_ours)
		VALUES
			(@p1, @p2, @p3, @p4, @p5, @p6, @p7, @p8, @p9);`,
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
		FROM dbo.comments
		WHERE id = @p1`, id).Scan(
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
		IF NOT EXISTS (SELECT 1 FROM dbo.reply_jobs WHERE comment_id = @p1)
		BEGIN
			INSERT INTO dbo.reply_jobs (comment_id, state) VALUES (@p1, 'pending');
		END`, commentID)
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
		SELECT TOP (@p1) comment_id, state, draft, posted_id, model, prompt_ref, attempts
		FROM dbo.reply_jobs
		WHERE state IN ('pending','drafted','posting')
		   OR (state = 'failed' AND (next_attempt_at IS NULL OR next_attempt_at <= SYSUTCDATETIME()))
		ORDER BY updated_at ASC`, limit)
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
		UPDATE dbo.reply_jobs
		SET state = 'drafted', draft = @p2, model = @p3, prompt_ref = @p4,
		    last_error = NULL, updated_at = SYSUTCDATETIME()
		WHERE comment_id = @p1`, commentID, draft, model, promptRef)
	if err != nil {
		return fmt.Errorf("mark drafted %s: %w", commentID, err)
	}
	return nil
}

func (r *Repo) ClaimForPosting(ctx context.Context, commentID string) (bool, error) {
	result, err := r.db.ExecContext(ctx, `
		UPDATE dbo.reply_jobs
		SET state = 'posting', updated_at = SYSUTCDATETIME()
		WHERE comment_id = @p1 AND state IN ('pending','drafted','failed')`, commentID)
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
		UPDATE dbo.reply_jobs
		SET state = 'posted', posted_id = @p2, posted_at = SYSUTCDATETIME(),
		    draft = @p3, last_error = NULL, updated_at = SYSUTCDATETIME()
		WHERE comment_id = @p1`, commentID, postedID, draft)
	if err != nil {
		return fmt.Errorf("mark posted %s: %w", commentID, err)
	}
	return nil
}

func (r *Repo) MarkFailed(ctx context.Context, commentID, errMessage string, nextAttempt sql.NullTime) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE dbo.reply_jobs
		SET state = 'failed', attempts = attempts + 1, last_error = @p2,
		    next_attempt_at = @p3, updated_at = SYSUTCDATETIME()
		WHERE comment_id = @p1`, commentID, errMessage, nextAttempt)
	if err != nil {
		return fmt.Errorf("mark failed %s: %w", commentID, err)
	}
	return nil
}

func (r *Repo) RequeuePosting(ctx context.Context, commentID, state string) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE dbo.reply_jobs
		SET state = @p2, updated_at = SYSUTCDATETIME()
		WHERE comment_id = @p1 AND state = 'posting'`, commentID, state)
	if err != nil {
		return fmt.Errorf("requeue posting %s: %w", commentID, err)
	}
	return nil
}

func (r *Repo) SaveReplyAttempt(ctx context.Context, commentID string, attemptNo int, state, model, promptRef, promptText, draft, errMessage string) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO dbo.reply_attempts
			(comment_id, attempt_no, state, model, prompt_ref, prompt_text, draft, error_message)
		VALUES
			(@p1, @p2, @p3, @p4, @p5, @p6, @p7, @p8)`,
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
		FROM dbo.reply_jobs
		WHERE posted_at >= CAST(SYSUTCDATETIME() AS date)`).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("count posted today: %w", err)
	}
	return count, nil
}

func (r *Repo) StartJobRun(ctx context.Context, runID, jobName string) (int64, error) {
	var id int64
	err := r.db.QueryRowContext(ctx, `
		INSERT INTO dbo.job_runs (run_id, job_name, started_at, status)
		OUTPUT INSERTED.id
		VALUES (CONVERT(uniqueidentifier, @p1), @p2, SYSUTCDATETIME(), 'running')`, runID, jobName).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("start job run: %w", err)
	}
	return id, nil
}

func (r *Repo) FinishJobRun(ctx context.Context, id int64, status string, processed, posted, failed int, errMessage string) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE dbo.job_runs
		SET finished_at = SYSUTCDATETIME(), status = @p2, processed = @p3,
		    posted = @p4, failed = @p5, error_message = @p6
		WHERE id = @p1`, id, status, processed, posted, failed, nullString(errMessage))
	if err != nil {
		return fmt.Errorf("finish job run %d: %w", id, err)
	}
	return nil
}

func (r *Repo) GetTranscript(ctx context.Context, videoID, language string) (*Transcript, error) {
	t := &Transcript{VideoID: videoID, Language: language}
	err := r.db.QueryRowContext(ctx, `
		SELECT content, content_sha256, source, track_kind, caption_id, fetched_at
		FROM dbo.transcripts
		WHERE video_id = @p1 AND language = @p2`, videoID, language).Scan(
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
		MERGE dbo.transcripts WITH (HOLDLOCK) AS target
		USING (SELECT @p1 AS video_id, @p2 AS language) AS source
		ON target.video_id = source.video_id AND target.language = source.language
		WHEN MATCHED THEN UPDATE SET
			content = @p3,
			content_sha256 = @p4,
			source = @p5,
			track_kind = @p6,
			caption_id = @p7,
			fetched_at = @p8
		WHEN NOT MATCHED THEN INSERT
			(video_id, language, content, content_sha256, source, track_kind, caption_id, fetched_at)
		VALUES
			(@p1, @p2, @p3, @p4, @p5, @p6, @p7, @p8);`,
		t.VideoID, t.Language, t.Content, t.ContentSHA256, t.Source, t.TrackKind, t.CaptionID, t.FetchedAt)
	if err != nil {
		return fmt.Errorf("save transcript %s/%s: %w", t.VideoID, t.Language, err)
	}
	return nil
}

func (r *Repo) SetVideoTranscriptStatus(ctx context.Context, videoID, status string) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE dbo.videos
		SET transcript_status = @p2, updated_at = SYSUTCDATETIME()
		WHERE id = @p1`, videoID, status)
	if err != nil {
		return fmt.Errorf("set transcript status %s: %w", videoID, err)
	}
	return nil
}

func nullString(s string) sql.NullString {
	return sql.NullString{String: s, Valid: s != ""}
}
