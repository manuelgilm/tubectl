package worker

import (
	"context"
	"strings"
	"testing"
)

func clearWorkerEnv(t *testing.T) {
	t.Helper()
	for _, key := range []string{
		"KEY_VAULT_URI",
		"MLFLOW_SERVER_URL",
		"WORKER_MODEL",
		"PROMPT_NAME",
		"REGISTERED_VIDEOS_FILE",
		"TRANSCRIPT_LANGUAGE",
		"BACKFILL_DAYS",
		"MAX_PAGES",
		"MAX_REPLIES_PER_RUN",
		"MAX_REPLIES_PER_DAY",
		"DATABASE_URL",
		"YOUTUBE_CLIENT_ID",
		"YOUTUBE_CLIENT_SECRET",
		"YOUTUBE_REFRESH_TOKEN",
		"YOUTUBE_OWNER_REFRESH_TOKEN",
		"MLFLOW_TRACKING_USERNAME",
		"MLFLOW_TRACKING_PASSWORD",
		"OPENAI_API_KEY",
	} {
		t.Setenv(key, "")
	}
}

func TestConfigFromEnvDefaults(t *testing.T) {
	clearWorkerEnv(t)

	cfg, err := ConfigFromEnv()
	if err != nil {
		t.Fatalf("ConfigFromEnv() error = %v", err)
	}

	if cfg.KeyVaultURI != "" {
		t.Errorf("KeyVaultURI = %q, want empty", cfg.KeyVaultURI)
	}
	if cfg.MLflowServer != "https://sandbox-mlflow.gilmanuel.com" {
		t.Errorf("MLflowServer = %q", cfg.MLflowServer)
	}
	if cfg.Model != "gpt-4o-mini" {
		t.Errorf("Model = %q", cfg.Model)
	}
	if cfg.PromptName != "" {
		t.Errorf("PromptName = %q, want empty", cfg.PromptName)
	}
	if cfg.RegisteredVideosFile != "/registered_videos.yaml" {
		t.Errorf("RegisteredVideosFile = %q", cfg.RegisteredVideosFile)
	}
	if cfg.TranscriptLanguage != "en" {
		t.Errorf("TranscriptLanguage = %q", cfg.TranscriptLanguage)
	}
	if cfg.BackfillDays != 7 {
		t.Errorf("BackfillDays = %d, want 7", cfg.BackfillDays)
	}
	if cfg.MaxPages != 5 {
		t.Errorf("MaxPages = %d, want 5", cfg.MaxPages)
	}
	if cfg.MaxRepliesPerRun != 25 {
		t.Errorf("MaxRepliesPerRun = %d, want 25", cfg.MaxRepliesPerRun)
	}
	if cfg.MaxRepliesPerDay != 50 {
		t.Errorf("MaxRepliesPerDay = %d, want 50", cfg.MaxRepliesPerDay)
	}
}

func TestConfigFromEnvOverrides(t *testing.T) {
	clearWorkerEnv(t)
	t.Setenv("KEY_VAULT_URI", "https://vault.example")
	t.Setenv("MLFLOW_SERVER_URL", "https://mlflow.example")
	t.Setenv("WORKER_MODEL", "custom-model")
	t.Setenv("PROMPT_NAME", "prompt@alias")
	t.Setenv("REGISTERED_VIDEOS_FILE", "custom.yaml")
	t.Setenv("TRANSCRIPT_LANGUAGE", "es")
	t.Setenv("BACKFILL_DAYS", "30")
	t.Setenv("MAX_PAGES", "10")
	t.Setenv("MAX_REPLIES_PER_RUN", "5")
	t.Setenv("MAX_REPLIES_PER_DAY", "15")

	cfg, err := ConfigFromEnv()
	if err != nil {
		t.Fatalf("ConfigFromEnv() error = %v", err)
	}

	if cfg.KeyVaultURI != "https://vault.example" {
		t.Errorf("KeyVaultURI = %q", cfg.KeyVaultURI)
	}
	if cfg.MLflowServer != "https://mlflow.example" {
		t.Errorf("MLflowServer = %q", cfg.MLflowServer)
	}
	if cfg.Model != "custom-model" {
		t.Errorf("Model = %q", cfg.Model)
	}
	if cfg.PromptName != "prompt@alias" {
		t.Errorf("PromptName = %q", cfg.PromptName)
	}
	if cfg.RegisteredVideosFile != "custom.yaml" {
		t.Errorf("RegisteredVideosFile = %q", cfg.RegisteredVideosFile)
	}
	if cfg.TranscriptLanguage != "es" {
		t.Errorf("TranscriptLanguage = %q", cfg.TranscriptLanguage)
	}
	if cfg.BackfillDays != 30 {
		t.Errorf("BackfillDays = %d", cfg.BackfillDays)
	}
	if cfg.MaxPages != 10 {
		t.Errorf("MaxPages = %d", cfg.MaxPages)
	}
	if cfg.MaxRepliesPerRun != 5 {
		t.Errorf("MaxRepliesPerRun = %d", cfg.MaxRepliesPerRun)
	}
	if cfg.MaxRepliesPerDay != 15 {
		t.Errorf("MaxRepliesPerDay = %d", cfg.MaxRepliesPerDay)
	}
}

func TestConfigFromEnvInvalidIntegers(t *testing.T) {
	tests := []struct {
		name  string
		key   string
		value string
	}{
		{"not a number", "BACKFILL_DAYS", "abc"},
		{"negative", "MAX_PAGES", "-1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clearWorkerEnv(t)
			t.Setenv(tt.key, tt.value)
			if _, err := ConfigFromEnv(); err == nil {
				t.Fatalf("expected error for %s=%q", tt.key, tt.value)
			}
		})
	}
}

func TestEnvInt(t *testing.T) {
	t.Run("fallback", func(t *testing.T) {
		t.Setenv("TEST_ENV_INT", "")
		if got, err := envInt("TEST_ENV_INT", 42); err != nil || got != 42 {
			t.Fatalf("envInt() = %d, %v", got, err)
		}
	})

	t.Run("value", func(t *testing.T) {
		t.Setenv("TEST_ENV_INT", "7")
		if got, err := envInt("TEST_ENV_INT", 42); err != nil || got != 7 {
			t.Fatalf("envInt() = %d, %v", got, err)
		}
	})

	t.Run("invalid", func(t *testing.T) {
		t.Setenv("TEST_ENV_INT", "abc")
		if _, err := envInt("TEST_ENV_INT", 42); err == nil {
			t.Fatal("expected error")
		}
	})

	t.Run("negative", func(t *testing.T) {
		t.Setenv("TEST_ENV_INT", "-2")
		if _, err := envInt("TEST_ENV_INT", 42); err == nil {
			t.Fatal("expected error")
		}
	})
}

func TestEnv(t *testing.T) {
	t.Run("fallback", func(t *testing.T) {
		t.Setenv("TEST_ENV_VALUE", "   ")
		if got := env("TEST_ENV_VALUE", "fallback"); got != "fallback" {
			t.Errorf("env() = %q", got)
		}
	})

	t.Run("trims", func(t *testing.T) {
		t.Setenv("TEST_ENV_VALUE", " value ")
		if got := env("TEST_ENV_VALUE", "fallback"); got != "value" {
			t.Errorf("env() = %q", got)
		}
	})
}

func TestSecretsValidation(t *testing.T) {
	if err := (&Secrets{}).ValidateDatabase(); err == nil {
		t.Error("expected error for empty database URL")
	}
	if err := (&Secrets{DatabaseURL: "postgres://example"}).ValidateDatabase(); err != nil {
		t.Errorf("ValidateDatabase() error = %v", err)
	}

	tests := []struct {
		name    string
		secrets Secrets
		want    string
	}{
		{
			name:    "missing client id",
			secrets: Secrets{DatabaseURL: "postgres://example"},
			want:    "youtube-client-id",
		},
		{
			name: "missing client secret",
			secrets: Secrets{
				DatabaseURL:     "postgres://example",
				YouTubeClientID: "id",
			},
			want: "youtube-client-secret",
		},
		{
			name: "missing refresh token",
			secrets: Secrets{
				DatabaseURL:         "postgres://example",
				YouTubeClientID:     "id",
				YouTubeClientSecret: "secret",
			},
			want: "youtube-refresh-token",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.secrets.ValidateWorker()
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("ValidateWorker() error = %v, want substring %q", err, tt.want)
			}
		})
	}

	valid := Secrets{
		DatabaseURL:         "postgres://example",
		YouTubeClientID:     "id",
		YouTubeClientSecret: "secret",
		YouTubeRefreshToken: "refresh",
	}
	if err := valid.ValidateWorker(); err != nil {
		t.Errorf("ValidateWorker() error = %v", err)
	}
}

func TestSecretsFromEnv(t *testing.T) {
	clearWorkerEnv(t)
	t.Setenv("DATABASE_URL", "postgres://example")
	t.Setenv("YOUTUBE_CLIENT_ID", "id")
	t.Setenv("YOUTUBE_CLIENT_SECRET", "secret")
	t.Setenv("YOUTUBE_REFRESH_TOKEN", "refresh")
	t.Setenv("YOUTUBE_OWNER_REFRESH_TOKEN", "owner")
	t.Setenv("MLFLOW_TRACKING_USERNAME", "mlflow-user")
	t.Setenv("MLFLOW_TRACKING_PASSWORD", "mlflow-pass")
	t.Setenv("OPENAI_API_KEY", "openai-key")

	secrets := secretsFromEnv()
	if secrets.DatabaseURL != "postgres://example" ||
		secrets.YouTubeClientID != "id" ||
		secrets.YouTubeClientSecret != "secret" ||
		secrets.YouTubeRefreshToken != "refresh" ||
		secrets.YouTubeOwnerToken != "owner" ||
		secrets.MLflowUsername != "mlflow-user" ||
		secrets.MLflowPassword != "mlflow-pass" ||
		secrets.OpenAIAPIKey != "openai-key" {
		t.Fatalf("unexpected secrets: %#v", secrets)
	}
}

func TestLoadDatabaseURL(t *testing.T) {
	t.Run("from environment", func(t *testing.T) {
		clearWorkerEnv(t)
		t.Setenv("DATABASE_URL", "postgres://example")
		got, err := LoadDatabaseURL(context.Background(), Config{})
		if err != nil {
			t.Fatalf("LoadDatabaseURL() error = %v", err)
		}
		if got != "postgres://example" {
			t.Errorf("LoadDatabaseURL() = %q", got)
		}
	})

	t.Run("missing", func(t *testing.T) {
		clearWorkerEnv(t)
		if _, err := LoadDatabaseURL(context.Background(), Config{}); err == nil {
			t.Fatal("expected error")
		}
	})
}

func TestLoadSecretsFromEnv(t *testing.T) {
	t.Run("valid", func(t *testing.T) {
		clearWorkerEnv(t)
		t.Setenv("DATABASE_URL", "postgres://example")
		t.Setenv("YOUTUBE_CLIENT_ID", "id")
		t.Setenv("YOUTUBE_CLIENT_SECRET", "secret")
		t.Setenv("YOUTUBE_REFRESH_TOKEN", "refresh")

		secrets, err := LoadSecrets(context.Background(), Config{}, testLogger())
		if err != nil {
			t.Fatalf("LoadSecrets() error = %v", err)
		}
		if secrets.DatabaseURL != "postgres://example" {
			t.Errorf("DatabaseURL = %q", secrets.DatabaseURL)
		}
	})

	t.Run("missing database", func(t *testing.T) {
		clearWorkerEnv(t)
		t.Setenv("YOUTUBE_CLIENT_ID", "id")
		t.Setenv("YOUTUBE_CLIENT_SECRET", "secret")
		t.Setenv("YOUTUBE_REFRESH_TOKEN", "refresh")
		if _, err := LoadSecrets(context.Background(), Config{}, testLogger()); err == nil {
			t.Fatal("expected error")
		}
	})

	t.Run("missing youtube", func(t *testing.T) {
		clearWorkerEnv(t)
		t.Setenv("DATABASE_URL", "postgres://example")
		if _, err := LoadSecrets(context.Background(), Config{}, testLogger()); err == nil {
			t.Fatal("expected error")
		}
	})
}
