package worker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/manuelgilm/mlflow-go"
	"github.com/manuelgilm/tubectl/internal/ai"
	"github.com/manuelgilm/tubectl/internal/prompting"
	"github.com/manuelgilm/tubectl/internal/storage/postgres"
	"github.com/manuelgilm/tubectl/internal/youtube"
)

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// newTestMlflowClient builds a library MLflow client pointed at the given URL.
func newTestMlflowClient(serverURL string) *mlflow.Client {
	c, err := mlflow.New(
		mlflow.WithTrackingURI(serverURL),
		mlflow.WithBasicAuth("u", "p"),
	)
	if err != nil {
		panic(err)
	}
	return c
}

func TestBackoff(t *testing.T) {
	tests := []struct {
		attempt int
		want    time.Duration
	}{
		{1, 5 * time.Minute},
		{2, 10 * time.Minute},
		{3, 20 * time.Minute},
		{4, 40 * time.Minute},
		{5, 80 * time.Minute},
		{6, 160 * time.Minute},
		{7, 320 * time.Minute},
		{8, 6 * time.Hour},
		{100, 6 * time.Hour},
	}
	for _, tt := range tests {
		if got := backoff(tt.attempt); got != tt.want {
			t.Errorf("backoff(%d) = %v, want %v", tt.attempt, got, tt.want)
		}
	}
}

func TestIsAfterCursor(t *testing.T) {
	cursorTime := time.Date(2026, 12, 14, 1, 0, 0, 0, time.UTC)
	cursor := &postgres.Cursor{LastPublishedAt: cursorTime, LastCommentID: "b"}

	tests := []struct {
		name      string
		published time.Time
		commentID string
		want      bool
	}{
		{"after", cursorTime.Add(time.Second), "a", true},
		{"before", cursorTime.Add(-time.Second), "z", false},
		{"same time newer id", cursorTime, "c", true},
		{"same time same id", cursorTime, "b", false},
		{"same time older id", cursorTime, "a", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isAfterCursor(tt.published, tt.commentID, cursor); got != tt.want {
				t.Errorf("isAfterCursor() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestTruncateReply(t *testing.T) {
	t.Run("trims whitespace", func(t *testing.T) {
		if got := truncateReply("  hello  "); got != "hello" {
			t.Errorf("truncateReply() = %q, want %q", got, "hello")
		}
	})

	t.Run("keeps short replies", func(t *testing.T) {
		input := strings.Repeat("a", 10)
		if got := truncateReply(input); got != input {
			t.Errorf("truncateReply() changed short input")
		}
	})

	t.Run("truncates long replies by rune", func(t *testing.T) {
		input := strings.Repeat("a", maxReplyRunes+10)
		got := truncateReply(input)
		if len([]rune(got)) != maxReplyRunes {
			t.Errorf("rune length = %d, want %d", len([]rune(got)), maxReplyRunes)
		}
	})

	t.Run("does not split unicode", func(t *testing.T) {
		input := strings.Repeat("é", maxReplyRunes+5)
		got := truncateReply(input)
		if len([]rune(got)) != maxReplyRunes {
			t.Errorf("rune length = %d, want %d", len([]rune(got)), maxReplyRunes)
		}
		if strings.ContainsRune(got, '\uFFFD') {
			t.Error("truncated unicode contains replacement character")
		}
	})
}

func TestParseYouTubeTime(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		want    time.Time
		wantErr bool
	}{
		{
			name:  "rfc3339",
			value: "2026-12-14T01:30:00Z",
			want:  time.Date(2026, 12, 14, 1, 30, 0, 0, time.UTC),
		},
		{
			name:  "rfc3339nano",
			value: "2026-12-14T01:30:00.123456789Z",
			want:  time.Date(2026, 12, 14, 1, 30, 0, 123456789, time.UTC),
		},
		{
			name:  "offset",
			value: "2026-12-14T01:30:00-05:00",
			want:  time.Date(2026, 12, 14, 6, 30, 0, 0, time.UTC),
		},
		{name: "empty", value: "", wantErr: true},
		{name: "invalid", value: "not-a-time", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseYouTubeTime(tt.value)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected error, got %v", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseYouTubeTime() error = %v", err)
			}
			if !got.Equal(tt.want) {
				t.Errorf("parseYouTubeTime() = %v, want %v", got, tt.want)
			}
			if got.Location() != time.UTC {
				t.Errorf("location = %v, want UTC", got.Location())
			}
		})
	}
}

func TestFirstNonEmpty(t *testing.T) {
	tests := []struct {
		values []string
		want   string
	}{
		{[]string{"a", "b"}, "a"},
		{[]string{"", "b"}, "b"},
		{[]string{"   ", "b"}, "b"},
		{[]string{"", "  "}, ""},
		{[]string{"  value  "}, "  value  "},
	}
	for _, tt := range tests {
		if got := firstNonEmpty(tt.values...); got != tt.want {
			t.Errorf("firstNonEmpty(%q) = %q, want %q", tt.values, got, tt.want)
		}
	}
}

func TestNullHelpers(t *testing.T) {
	if got := sqlNullTime(time.Time{}); got.Valid {
		t.Error("sqlNullTime(zero) should be invalid")
	}
	if got := sqlNullTime(time.Now()); !got.Valid {
		t.Error("sqlNullTime(now) should be valid")
	}
	if got := nullString(""); got.Valid {
		t.Error("nullString(empty) should be invalid")
	}
	if got := nullString("x"); !got.Valid || got.String != "x" {
		t.Errorf("nullString(x) = %#v", got)
	}
}

func TestBuildLLMClients(t *testing.T) {
	logger := testLogger()
	cfg := Config{MLflowServer: "https://mlflow.example/", Model: "gpt-4o-mini"}

	t.Run("mlflow only", func(t *testing.T) {
		primary, fallback := buildLLMClients(cfg, &Secrets{
			MLflowUsername: "user",
			MLflowPassword: "pass",
		}, logger)
		if primary == nil || fallback != nil {
			t.Fatalf("primary = %v, fallback = %v", primary, fallback)
		}
		if got, want := primary.BaseURL(), "https://mlflow.example/gateway/mlflow/v1"; got != want {
			t.Errorf("base URL = %q, want %q", got, want)
		}
	})

	t.Run("mlflow and openai", func(t *testing.T) {
		primary, fallback := buildLLMClients(cfg, &Secrets{
			MLflowUsername: "user",
			MLflowPassword: "pass",
			OpenAIAPIKey:   "key",
		}, logger)
		if primary == nil || fallback == nil {
			t.Fatalf("primary = %v, fallback = %v", primary, fallback)
		}
		if got, want := fallback.BaseURL(), "https://api.openai.com/v1"; got != want {
			t.Errorf("fallback base URL = %q, want %q", got, want)
		}
	})

	t.Run("openai only", func(t *testing.T) {
		primary, fallback := buildLLMClients(cfg, &Secrets{OpenAIAPIKey: "key"}, logger)
		if primary == nil || fallback != nil {
			t.Fatalf("primary = %v, fallback = %v", primary, fallback)
		}
		if got, want := primary.BaseURL(), "https://api.openai.com/v1"; got != want {
			t.Errorf("base URL = %q, want %q", got, want)
		}
	})

	t.Run("no credentials", func(t *testing.T) {
		primary, fallback := buildLLMClients(cfg, &Secrets{}, logger)
		if primary != nil || fallback != nil {
			t.Fatalf("primary = %v, fallback = %v", primary, fallback)
		}
	})
}

func TestSystemPromptFallback(t *testing.T) {
	ctx := context.Background()
	logger := testLogger()

	t.Run("no mlflow client", func(t *testing.T) {
		w := &Worker{cfg: Config{PromptName: "test-prompt"}, log: logger}
		got := w.systemPrompt(ctx, "world", logger)
		want := prompting.DefaultBotSystemText("world")
		if got != want {
			t.Errorf("prompt() = %q, want default prompt", got)
		}
	})

	t.Run("empty prompt name", func(t *testing.T) {
		w := &Worker{cfg: Config{}, mlflow: newTestMlflowClient("http://127.0.0.1:1"), log: logger}
		got := w.systemPrompt(ctx, "world", logger)
		want := prompting.DefaultBotSystemText("world")
		if got != want {
			t.Errorf("prompt() = %q, want default prompt", got)
		}
	})

	t.Run("mlflow prompt", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/api/2.0/mlflow/registered-models/get" {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"registered_model":{"latest_versions":[{"version":"1","tags":[{"key":"mlflow.prompt.text","value":"C={{comment}} T={{transcript}}"}]}]}}`))
		}))
		t.Cleanup(server.Close)

		w := &Worker{
			cfg:    Config{PromptName: "test-prompt"},
			mlflow: newTestMlflowClient(server.URL),
			log:    logger,
		}
		got := w.systemPrompt(ctx, "world", logger)
		if want := "C=" + prompting.CommentInUserMessage + " T=world"; got != want {
			t.Errorf("prompt() = %q, want %q", got, want)
		}
	})

	t.Run("mlflow error", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		}))
		t.Cleanup(server.Close)

		w := &Worker{
			cfg:    Config{PromptName: "test-prompt"},
			mlflow: newTestMlflowClient(server.URL),
			log:    logger,
		}
		got := w.systemPrompt(ctx, "world", logger)
		want := prompting.DefaultBotSystemText("world")
		if got != want {
			t.Errorf("prompt() = %q, want default prompt", got)
		}
	})

	t.Run("empty prompt text", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"registered_model":{"latest_versions":[{"version":"1","tags":[]}]}}`))
		}))
		t.Cleanup(server.Close)

		w := &Worker{
			cfg:    Config{PromptName: "test-prompt"},
			mlflow: newTestMlflowClient(server.URL),
			log:    logger,
		}
		got := w.systemPrompt(ctx, "world", logger)
		want := prompting.DefaultBotSystemText("world")
		if got != want {
			t.Errorf("prompt() = %q, want default prompt", got)
		}
	})
}

func TestIsDeletedCommentError(t *testing.T) {
	if !isDeletedCommentError(&youtube.APIError{Code: 404, Message: "not found"}) {
		t.Error("expected direct 404 APIError to be a deleted-comment error")
	}
	wrapped := fmt.Errorf("replying: %w", &youtube.APIError{Code: 404, Message: "not found"})
	if !isDeletedCommentError(wrapped) {
		t.Error("expected wrapped 404 APIError to be a deleted-comment error")
	}
	if isDeletedCommentError(&youtube.APIError{Code: 500, Message: "boom"}) {
		t.Error("500 must not be treated as a deleted comment")
	}
	if isDeletedCommentError(errors.New("unrelated")) {
		t.Error("generic error must not be treated as a deleted comment")
	}
}

func TestFormatPromptRecord(t *testing.T) {
	got := formatPromptRecord("system text", "viewer comment")
	want := "system text\n\n[user]\nviewer comment"
	if got != want {
		t.Errorf("formatPromptRecord() = %q, want %q", got, want)
	}
}

func completionServer(t *testing.T, status int, content string) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if status != http.StatusOK {
			w.WriteHeader(status)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"` + content + `"}}]}`))
	}))
	t.Cleanup(server.Close)
	return server
}

func TestGenerate(t *testing.T) {
	ctx := context.Background()

	t.Run("no client", func(t *testing.T) {
		w := &Worker{}
		if _, err := w.generate(ctx, "system", "comment"); err == nil {
			t.Fatal("expected error")
		}
	})

	t.Run("success", func(t *testing.T) {
		server := completionServer(t, http.StatusOK, "reply")
		w := &Worker{llm: ai.NewClient("key", "model").WithBaseURL(server.URL)}
		got, err := w.generate(ctx, "system", "comment")
		if err != nil {
			t.Fatalf("generate() error = %v", err)
		}
		if got != "reply" {
			t.Errorf("generate() = %q, want %q", got, "reply")
		}
	})

	t.Run("sends system and user messages", func(t *testing.T) {
		var body struct {
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
		}
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("decoding request: %v", err)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"reply"}}]}`))
		}))
		t.Cleanup(server.Close)

		w := &Worker{llm: ai.NewClient("key", "model").WithBaseURL(server.URL)}
		if _, err := w.generate(ctx, "system prompt", "viewer comment"); err != nil {
			t.Fatalf("generate() error = %v", err)
		}
		if len(body.Messages) != 2 {
			t.Fatalf("got %d messages, want 2", len(body.Messages))
		}
		if body.Messages[0].Role != "system" || body.Messages[0].Content != "system prompt" {
			t.Errorf("messages[0] = %+v, want system prompt", body.Messages[0])
		}
		if body.Messages[1].Role != "user" || body.Messages[1].Content != "viewer comment" {
			t.Errorf("messages[1] = %+v, want user comment", body.Messages[1])
		}
	})

	t.Run("fallback on 404", func(t *testing.T) {
		primary := completionServer(t, http.StatusNotFound, "")
		fallback := completionServer(t, http.StatusOK, "fallback")
		w := &Worker{
			llm:         ai.NewClient("", "model").WithBaseURL(primary.URL + "/gateway/mlflow/v1"),
			llmFallback: ai.NewClient("key", "model").WithBaseURL(fallback.URL),
		}
		got, err := w.generate(ctx, "system", "comment")
		if err != nil {
			t.Fatalf("generate() error = %v", err)
		}
		if got != "fallback" {
			t.Errorf("generate() = %q, want %q", got, "fallback")
		}
	})

	t.Run("no fallback on 500", func(t *testing.T) {
		primary := completionServer(t, http.StatusInternalServerError, "")
		fallback := completionServer(t, http.StatusOK, "fallback")
		w := &Worker{
			llm:         ai.NewClient("", "model").WithBaseURL(primary.URL + "/gateway/mlflow/v1"),
			llmFallback: ai.NewClient("key", "model").WithBaseURL(fallback.URL),
		}
		if _, err := w.generate(ctx, "system", "comment"); err == nil {
			t.Fatal("expected error for HTTP 500")
		}
	})
}
