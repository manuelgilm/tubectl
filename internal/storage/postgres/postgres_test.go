package postgres

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
)

func testDSN(t *testing.T) string {
	t.Helper()
	dsn := os.Getenv("POSTGRES_TEST_URL")
	if dsn == "" {
		t.Skip("POSTGRES_TEST_URL is not set")
	}
	return dsn
}

func TestMigrate(t *testing.T) {
	dsn := testDSN(t)
	ctx := context.Background()

	if err := Migrate(ctx, dsn); err != nil {
		t.Fatalf("first migrate: %v", err)
	}
	if err := Migrate(ctx, dsn); err != nil {
		t.Fatalf("second migrate: %v", err)
	}

	db, err := Open(ctx, dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer func() { _ = db.Close() }()

	var count int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM schema_migrations`).Scan(&count); err != nil {
		t.Fatalf("count migrations: %v", err)
	}
	if count != 1 {
		t.Fatalf("schema_migrations count = %d, want 1", count)
	}
}

func TestRepoRoundTrip(t *testing.T) {
	dsn := testDSN(t)
	ctx := context.Background()

	if err := Migrate(ctx, dsn); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	db, err := Open(ctx, dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer func() { _ = db.Close() }()

	if _, err := db.ExecContext(ctx, `
		TRUNCATE TABLE reply_attempts, reply_jobs, comments, transcripts,
		               cursors, job_runs, videos RESTART IDENTITY CASCADE`); err != nil {
		t.Fatalf("truncate: %v", err)
	}

	repo := NewRepo(db)
	now := time.Now().UTC().Truncate(time.Second)

	if err := repo.UpsertVideo(ctx, Video{
		ID:               "video-1",
		Title:            "Test video",
		Description:      "Description",
		ChannelID:        "channel-1",
		PublishedAt:      sql.NullTime{Time: now, Valid: true},
		TranscriptStatus: "pending",
		Enabled:          true,
	}); err != nil {
		t.Fatalf("upsert video: %v", err)
	}

	videos, err := repo.ListEnabledVideos(ctx)
	if err != nil {
		t.Fatalf("list videos: %v", err)
	}
	if len(videos) != 1 || videos[0].ID != "video-1" {
		t.Fatalf("videos = %#v", videos)
	}

	if err := repo.UpsertComment(ctx, Comment{
		ID:          "comment-1",
		VideoID:     "video-1",
		AuthorName:  "viewer",
		Body:        "Great video!",
		PublishedAt: now,
		UpdatedAt:   now,
	}); err != nil {
		t.Fatalf("upsert comment: %v", err)
	}

	comment, err := repo.GetComment(ctx, "comment-1")
	if err != nil {
		t.Fatalf("get comment: %v", err)
	}
	if comment == nil || comment.Body != "Great video!" {
		t.Fatalf("comment = %#v", comment)
	}

	if err := repo.EnsureReplyJob(ctx, "comment-1"); err != nil {
		t.Fatalf("ensure reply job: %v", err)
	}

	jobs, err := repo.ListReplyJobs(ctx, 10)
	if err != nil {
		t.Fatalf("list reply jobs: %v", err)
	}
	if len(jobs) != 1 || jobs[0].CommentID != "comment-1" || jobs[0].State != "pending" {
		t.Fatalf("jobs = %#v", jobs)
	}

	if err := repo.MarkDrafted(ctx, "comment-1", "draft reply", "gpt-4o-mini", "prompt@champion"); err != nil {
		t.Fatalf("mark drafted: %v", err)
	}

	claimed, err := repo.ClaimForPosting(ctx, "comment-1")
	if err != nil {
		t.Fatalf("claim: %v", err)
	}
	if !claimed {
		t.Fatal("claim returned false")
	}

	if err := repo.MarkPosted(ctx, "comment-1", "reply-1", "draft reply"); err != nil {
		t.Fatalf("mark posted: %v", err)
	}

	posted, err := repo.CountPostedToday(ctx)
	if err != nil {
		t.Fatalf("count posted: %v", err)
	}
	if posted != 1 {
		t.Fatalf("posted today = %d, want 1", posted)
	}

	runID := uuid.NewString()
	jobID, err := repo.StartJobRun(ctx, runID, "worker")
	if err != nil {
		t.Fatalf("start job run: %v", err)
	}
	if err := repo.FinishJobRun(ctx, jobID, "succeeded", 1, 1, 0, ""); err != nil {
		t.Fatalf("finish job run: %v", err)
	}

	if err := repo.SetCursor(ctx, Cursor{
		Scope:           "video:video-1",
		LastPublishedAt: now,
		LastCommentID:   "comment-1",
	}); err != nil {
		t.Fatalf("set cursor: %v", err)
	}
	cursor, err := repo.GetCursor(ctx, "video:video-1")
	if err != nil {
		t.Fatalf("get cursor: %v", err)
	}
	if cursor == nil || cursor.LastCommentID != "comment-1" {
		t.Fatalf("cursor = %#v", cursor)
	}

	if err := repo.SaveTranscript(ctx, Transcript{
		VideoID:       "video-1",
		Language:      "en",
		Content:       "transcript",
		ContentSHA256: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		Source:        "owner",
		TrackKind:     "owner",
		CaptionID:     "caption-1",
		FetchedAt:     now,
	}); err != nil {
		t.Fatalf("save transcript: %v", err)
	}
	transcript, err := repo.GetTranscript(ctx, "video-1", "en")
	if err != nil {
		t.Fatalf("get transcript: %v", err)
	}
	if transcript == nil || transcript.Content != "transcript" {
		t.Fatalf("transcript = %#v", transcript)
	}

	if err := repo.SetVideoTranscriptStatus(ctx, "video-1", "available"); err != nil {
		t.Fatalf("set transcript status: %v", err)
	}
	if err := repo.DisableAllVideos(ctx); err != nil {
		t.Fatalf("disable videos: %v", err)
	}
	videos, err = repo.ListEnabledVideos(ctx)
	if err != nil {
		t.Fatalf("list disabled videos: %v", err)
	}
	if len(videos) != 0 {
		t.Fatalf("expected no enabled videos, got %#v", videos)
	}
}

func TestUpsertVideoPreservesExistingMetadata(t *testing.T) {
	dsn := testDSN(t)
	ctx := context.Background()

	if err := Migrate(ctx, dsn); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	db, err := Open(ctx, dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer func() { _ = db.Close() }()

	if _, err := db.ExecContext(ctx, `
		TRUNCATE TABLE reply_attempts, reply_jobs, comments, transcripts,
		               cursors, job_runs, videos RESTART IDENTITY CASCADE`); err != nil {
		t.Fatalf("truncate: %v", err)
	}

	repo := NewRepo(db)
	now := time.Now().UTC().Truncate(time.Second)
	if err := repo.UpsertVideo(ctx, Video{
		ID:               "video-1",
		Title:            "Test video",
		Description:      "Description",
		ChannelID:        "channel-1",
		PublishedAt:      sql.NullTime{Time: now, Valid: true},
		TranscriptStatus: "pending",
		Enabled:          true,
	}); err != nil {
		t.Fatalf("initial upsert: %v", err)
	}
	if err := repo.SetVideoTranscriptStatus(ctx, "video-1", "available"); err != nil {
		t.Fatalf("set transcript status: %v", err)
	}

	// A sync where fetching video details failed sends empty metadata and
	// "pending" status; existing values must be preserved.
	if err := repo.UpsertVideo(ctx, Video{
		ID:               "video-1",
		TranscriptStatus: "pending",
		Enabled:          true,
	}); err != nil {
		t.Fatalf("sparse upsert: %v", err)
	}

	videos, err := repo.ListEnabledVideos(ctx)
	if err != nil {
		t.Fatalf("list videos: %v", err)
	}
	if len(videos) != 1 {
		t.Fatalf("videos = %#v, want 1", videos)
	}
	v := videos[0]
	if v.Title != "Test video" {
		t.Errorf("title = %q, want preserved title", v.Title)
	}
	if v.Description != "Description" {
		t.Errorf("description = %q, want preserved description", v.Description)
	}
	if v.ChannelID != "channel-1" {
		t.Errorf("channel_id = %q, want preserved channel", v.ChannelID)
	}
	if !v.PublishedAt.Valid || !v.PublishedAt.Time.Equal(now) {
		t.Errorf("published_at = %v, want %v", v.PublishedAt, now)
	}
	if v.TranscriptStatus != "available" {
		t.Errorf("transcript_status = %q, want preserved available", v.TranscriptStatus)
	}
}

func TestAcquireRunLock(t *testing.T) {
	dsn := testDSN(t)
	ctx := context.Background()

	if err := Migrate(ctx, dsn); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	db1, err := Open(ctx, dsn)
	if err != nil {
		t.Fatalf("open db1: %v", err)
	}
	defer func() { _ = db1.Close() }()
	db2, err := Open(ctx, dsn)
	if err != nil {
		t.Fatalf("open db2: %v", err)
	}
	defer func() { _ = db2.Close() }()

	repo1 := NewRepo(db1)
	repo2 := NewRepo(db2)

	release1, acquired, err := repo1.AcquireRunLock(ctx)
	if err != nil {
		t.Fatalf("first acquire: %v", err)
	}
	if !acquired {
		t.Fatal("first acquire returned false")
	}
	defer release1()

	release2, acquired, err := repo2.AcquireRunLock(ctx)
	if err != nil {
		t.Fatalf("second acquire: %v", err)
	}
	if acquired {
		release2()
		t.Fatal("second acquire succeeded while lock was held")
	}

	release1()

	release3, acquired, err := repo2.AcquireRunLock(ctx)
	if err != nil {
		t.Fatalf("acquire after release: %v", err)
	}
	if !acquired {
		t.Fatal("acquire after release returned false")
	}
	release3()
}
