package worker

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	SQLServer     string
	SQLDatabase   string
	SQLFedAuth    string
	AzureClientID string
	KeyVaultURI   string
	MLflowServer  string
	Model         string
	PromptName    string

	RegisteredVideosFile string
	TranscriptLanguage   string

	BackfillDays     int
	MaxPages         int
	MaxRepliesPerRun int
	MaxRepliesPerDay int

	DryRun      bool
	MigrateOnly bool
	VideoID     string
}

func ConfigFromEnv() (Config, error) {
	cfg := Config{
		SQLServer:            os.Getenv("SQL_SERVER"),
		SQLDatabase:          os.Getenv("SQL_DATABASE"),
		SQLFedAuth:           os.Getenv("SQL_FEDAUTH"),
		AzureClientID:        os.Getenv("AZURE_CLIENT_ID"),
		KeyVaultURI:          os.Getenv("KEY_VAULT_URI"),
		MLflowServer:         env("MLFLOW_SERVER_URL", "https://sandbox-mlflow.gilmanuel.com"),
		Model:                env("WORKER_MODEL", "gpt-4o-mini"),
		PromptName:           os.Getenv("PROMPT_NAME"),
		RegisteredVideosFile: env("REGISTERED_VIDEOS_FILE", "/registered_videos.yaml"),
		TranscriptLanguage:   env("TRANSCRIPT_LANGUAGE", "en"),
	}

	var err error
	if cfg.BackfillDays, err = envInt("BACKFILL_DAYS", 7); err != nil {
		return Config{}, err
	}
	if cfg.MaxPages, err = envInt("MAX_PAGES", 5); err != nil {
		return Config{}, err
	}
	if cfg.MaxRepliesPerRun, err = envInt("MAX_REPLIES_PER_RUN", 25); err != nil {
		return Config{}, err
	}
	if cfg.MaxRepliesPerDay, err = envInt("MAX_REPLIES_PER_DAY", 50); err != nil {
		return Config{}, err
	}

	if cfg.SQLServer == "" {
		return Config{}, fmt.Errorf("SQL_SERVER is required")
	}
	if cfg.SQLDatabase == "" {
		return Config{}, fmt.Errorf("SQL_DATABASE is required")
	}
	if cfg.SQLFedAuth == "" {
		if cfg.AzureClientID != "" {
			cfg.SQLFedAuth = "ActiveDirectoryManagedIdentity"
		} else {
			cfg.SQLFedAuth = "ActiveDirectoryDefault"
		}
	}
	return cfg, nil
}

func env(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func envInt(key string, fallback int) (int, error) {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback, nil
	}
	n, err := strconv.Atoi(value)
	if err != nil {
		return 0, fmt.Errorf("%s must be an integer: %w", key, err)
	}
	if n < 0 {
		return 0, fmt.Errorf("%s must not be negative", key)
	}
	return n, nil
}
