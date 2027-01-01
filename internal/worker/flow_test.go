package worker

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"testing"

	"github.com/manuelgilm/tubectl/internal/ai"
	"github.com/manuelgilm/tubectl/internal/storage/postgres"
	"github.com/manuelgilm/tubectl/internal/youtube"
)

type saveAttemptCall struct {
	commentID string
	attemptNo int
	state     string
}

// fakeRepo embeds a nil *postgres.Repo for unused methods and overrides the
// repository operations exercised by the unit tests below.
type fakeRepo struct {
	*postgres.Repo
	postedToday     int
	jobs            []postgres.ReplyJob
	comments        map[string]*postgres.Comment
	markDrafted     []string
	saveAttempts    []saveAttemptCall
	claimCalls      int
	markPosted      []string
	markFailedCalls []string
	markSkipped     []string
	requeueCalls    []string
}

func (f *fakeRepo) CountPostedToday(context.Context) (int, error) {
	return f.postedToday, nil
}

func (f *fakeRepo) ListReplyJobs(context.Context, int) ([]postgres.ReplyJob, error) {
	return f.jobs, nil
}

func (f *fakeRepo) GetComment(_ context.Context, id string) (*postgres.Comment, error) {
	return f.comments[id], nil
}

func (f *fakeRepo) GetTranscript(context.Context, string, string) (*postgres.Transcript, error) {
	return nil, nil
}

func (f *fakeRepo) SetVideoTranscriptStatus(context.Context, string, string) error {
	return nil
}

func (f *fakeRepo) MarkDrafted(_ context.Context, commentID, _, _, _ string) error {
	f.markDrafted = append(f.markDrafted, commentID)
	return nil
}

func (f *fakeRepo) SaveReplyAttempt(_ context.Context, commentID string, attemptNo int, state, _, _, _, _, _ string) error {
	f.saveAttempts = append(f.saveAttempts, saveAttemptCall{commentID: commentID, attemptNo: attemptNo, state: state})
	return nil
}

func (f *fakeRepo) ClaimForPosting(context.Context, string) (bool, error) {
	f.claimCalls++
	return true, nil
}

func (f *fakeRepo) MarkPosted(_ context.Context, commentID, _, _ string) error {
	f.markPosted = append(f.markPosted, commentID)
	return nil
}

func (f *fakeRepo) MarkFailed(_ context.Context, commentID, _ string, _ sql.NullTime) error {
	f.markFailedCalls = append(f.markFailedCalls, commentID)
	return nil
}

func (f *fakeRepo) MarkSkipped(_ context.Context, commentID, _ string) error {
	f.markSkipped = append(f.markSkipped, commentID)
	return nil
}

func (f *fakeRepo) RequeuePosting(_ context.Context, commentID, _ string) error {
	f.requeueCalls = append(f.requeueCalls, commentID)
	return nil
}

type fakeBot struct {
	replies    map[string][]youtube.Comment
	listCalls  int
	replyCalls int
}

func (f *fakeBot) GetVideo(context.Context, string) (*youtube.Video, error) {
	return nil, errors.New("not used")
}

func (f *fakeBot) GetCommentThreadsPage(context.Context, string, string, int, string) (*youtube.CommentThreadsPage, error) {
	return nil, errors.New("not used")
}

func (f *fakeBot) ListCommentReplies(_ context.Context, parentID string) ([]youtube.Comment, error) {
	f.listCalls++
	return f.replies[parentID], nil
}

func (f *fakeBot) ReplyToComment(context.Context, string, string) (*youtube.Comment, error) {
	f.replyCalls++
	var c youtube.Comment
	c.ID = "new-reply"
	return &c, nil
}

type fakeOwner struct{}

func (fakeOwner) DownloadTranscript(context.Context, string, string) (*youtube.Transcript, error) {
	return nil, errors.New("not used")
}

func botReply(id, channelID string) youtube.Comment {
	var c youtube.Comment
	c.ID = id
	c.Snippet.AuthorChannelID.Value = channelID
	return c
}

func TestProcessRepliesReconcilesFailedJobBeforePosting(t *testing.T) {
	ctx := context.Background()
	repo := &fakeRepo{
		jobs: []postgres.ReplyJob{{
			CommentID: "comment-1",
			State:     "failed",
			Draft:     sql.NullString{String: "draft reply", Valid: true},
			Attempts:  1,
		}},
		comments: map[string]*postgres.Comment{
			"comment-1": {ID: "comment-1", VideoID: "video-1", Body: "viewer comment"},
		},
	}
	bot := &fakeBot{replies: map[string][]youtube.Comment{
		"comment-1": {botReply("reply-1", "bot-channel")},
	}}
	w := &Worker{
		cfg:          Config{MaxRepliesPerRun: 25, MaxRepliesPerDay: 50},
		log:          testLogger(),
		repo:         repo,
		bot:          bot,
		owner:        fakeOwner{},
		botChannelID: "bot-channel",
		transcripts:  map[string]string{},
	}

	posted, failed, err := w.processReplies(ctx, testLogger())
	if err != nil {
		t.Fatalf("processReplies() error = %v", err)
	}
	if posted != 1 || failed != 0 {
		t.Fatalf("posted, failed = %d, %d; want 1, 0", posted, failed)
	}
	if bot.replyCalls != 0 {
		t.Errorf("ReplyToComment called %d times, want 0 after reconciliation", bot.replyCalls)
	}
	if repo.claimCalls != 0 {
		t.Errorf("ClaimForPosting called %d times, want 0", repo.claimCalls)
	}
	if len(repo.markPosted) != 1 || repo.markPosted[0] != "comment-1" {
		t.Errorf("markPosted = %v, want [comment-1]", repo.markPosted)
	}
}

func TestProcessRepliesDryRunDoesNotPersistDraft(t *testing.T) {
	ctx := context.Background()
	server := completionServer(t, http.StatusOK, "generated reply")
	repo := &fakeRepo{
		jobs: []postgres.ReplyJob{{
			CommentID: "comment-1",
			State:     "pending",
		}},
		comments: map[string]*postgres.Comment{
			"comment-1": {ID: "comment-1", VideoID: "video-1", Body: "viewer comment"},
		},
	}
	bot := &fakeBot{}
	w := &Worker{
		cfg:          Config{MaxRepliesPerRun: 25, MaxRepliesPerDay: 50, DryRun: true},
		log:          testLogger(),
		repo:         repo,
		bot:          bot,
		owner:        fakeOwner{},
		botChannelID: "bot-channel",
		llm:          ai.NewClient("key", "model").WithBaseURL(server.URL),
		transcripts:  map[string]string{},
	}

	posted, failed, err := w.processReplies(ctx, testLogger())
	if err != nil {
		t.Fatalf("processReplies() error = %v", err)
	}
	if posted != 0 || failed != 0 {
		t.Fatalf("posted, failed = %d, %d; want 0, 0", posted, failed)
	}
	if len(repo.markDrafted) != 0 {
		t.Errorf("MarkDrafted called %d times in dry-run, want 0", len(repo.markDrafted))
	}
	if len(repo.saveAttempts) != 0 {
		t.Errorf("SaveReplyAttempt called %d times in dry-run, want 0", len(repo.saveAttempts))
	}
	if repo.claimCalls != 0 {
		t.Errorf("ClaimForPosting called %d times in dry-run, want 0", repo.claimCalls)
	}
}

func TestFailJobStopsAfterMaxAttempts(t *testing.T) {
	ctx := context.Background()

	t.Run("retries before max attempts", func(t *testing.T) {
		repo := &fakeRepo{}
		job := postgres.ReplyJob{
			CommentID: "comment-1",
			Attempts:  maxReplyAttempts - 2,
			Draft:     sql.NullString{String: "draft", Valid: true},
		}
		w := &Worker{cfg: Config{Model: "model"}, log: testLogger(), repo: repo}
		w.failJob(ctx, job, errors.New("boom"), "prompt", testLogger())

		if len(repo.markFailedCalls) != 1 || len(repo.markSkipped) != 0 {
			t.Errorf("markFailed=%d markSkipped=%d, want 1, 0", len(repo.markFailedCalls), len(repo.markSkipped))
		}
		if len(repo.saveAttempts) != 1 || repo.saveAttempts[0].state != "failed" {
			t.Errorf("saveAttempts = %+v, want one failed attempt", repo.saveAttempts)
		}
	})

	t.Run("terminal at max attempts", func(t *testing.T) {
		repo := &fakeRepo{}
		job := postgres.ReplyJob{
			CommentID: "comment-1",
			Attempts:  maxReplyAttempts - 1,
			Draft:     sql.NullString{String: "draft", Valid: true},
		}
		w := &Worker{cfg: Config{Model: "model"}, log: testLogger(), repo: repo}
		w.failJob(ctx, job, errors.New("boom"), "prompt", testLogger())

		if len(repo.markSkipped) != 1 || len(repo.markFailedCalls) != 0 {
			t.Errorf("markFailed=%d markSkipped=%d, want 0, 1", len(repo.markFailedCalls), len(repo.markSkipped))
		}
		if len(repo.saveAttempts) != 1 || repo.saveAttempts[0].state != "skipped" {
			t.Errorf("saveAttempts = %+v, want one skipped attempt", repo.saveAttempts)
		}
	})
}
