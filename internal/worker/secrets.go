package worker

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strings"

	"github.com/Azure/azure-sdk-for-go/sdk/azidentity"
	"github.com/Azure/azure-sdk-for-go/sdk/security/keyvault/azsecrets"
)

type Secrets struct {
	DatabaseURL         string
	YouTubeClientID     string
	YouTubeClientSecret string
	YouTubeRefreshToken string
	YouTubeOwnerToken   string
	MLflowUsername      string
	MLflowPassword      string
	OpenAIAPIKey        string
}

// LoadSecrets reads runtime credentials from Key Vault. When KEY_VAULT_URI is
// empty, it falls back to environment variables for local development.
func LoadSecrets(ctx context.Context, cfg Config, logger *slog.Logger) (*Secrets, error) {
	if cfg.KeyVaultURI == "" {
		secrets := secretsFromEnv()
		if err := secrets.ValidateWorker(); err != nil {
			return nil, err
		}
		return secrets, nil
	}

	client, err := newVaultClient(cfg.KeyVaultURI)
	if err != nil {
		return nil, err
	}

	get := func(name string) (string, error) {
		resp, err := client.GetSecret(ctx, name, "", nil)
		if err != nil {
			return "", fmt.Errorf("get secret %s: %w", name, err)
		}
		if resp.Value == nil || strings.TrimSpace(*resp.Value) == "" {
			return "", fmt.Errorf("secret %s is empty", name)
		}
		return *resp.Value, nil
	}
	getOptional := func(name string) string {
		value, err := get(name)
		if err != nil {
			logger.Debug("optional secret unavailable", "secret", name, "error", err)
			return ""
		}
		return value
	}

	secrets := &Secrets{}
	if secrets.DatabaseURL, err = get("database-url"); err != nil {
		return nil, err
	}
	if secrets.YouTubeClientID, err = get("youtube-client-id"); err != nil {
		return nil, err
	}
	if secrets.YouTubeClientSecret, err = get("youtube-client-secret"); err != nil {
		return nil, err
	}
	if secrets.YouTubeRefreshToken, err = get("youtube-refresh-token"); err != nil {
		return nil, err
	}
	secrets.YouTubeOwnerToken = getOptional("youtube-owner-refresh-token")
	secrets.MLflowUsername = getOptional("mlflow-username")
	secrets.MLflowPassword = getOptional("mlflow-password")
	secrets.OpenAIAPIKey = getOptional("openai-api-key")

	if err := secrets.ValidateWorker(); err != nil {
		return nil, err
	}
	return secrets, nil
}

// LoadDatabaseURL returns only the Postgres URL. It is used by
// --migrate-only, which must not require the YouTube credentials.
func LoadDatabaseURL(ctx context.Context, cfg Config) (string, error) {
	if cfg.KeyVaultURI == "" {
		dsn := strings.TrimSpace(os.Getenv("DATABASE_URL"))
		if dsn == "" {
			return "", fmt.Errorf("DATABASE_URL is not configured")
		}
		return dsn, nil
	}

	client, err := newVaultClient(cfg.KeyVaultURI)
	if err != nil {
		return "", err
	}
	resp, err := client.GetSecret(ctx, "database-url", "", nil)
	if err != nil {
		return "", fmt.Errorf("get secret database-url: %w", err)
	}
	if resp.Value == nil || strings.TrimSpace(*resp.Value) == "" {
		return "", fmt.Errorf("secret database-url is empty")
	}
	return *resp.Value, nil
}

func newVaultClient(uri string) (*azsecrets.Client, error) {
	cred, err := azidentity.NewDefaultAzureCredential(nil)
	if err != nil {
		return nil, fmt.Errorf("create Azure credential: %w", err)
	}
	client, err := azsecrets.NewClient(uri, cred, nil)
	if err != nil {
		return nil, fmt.Errorf("create Key Vault client: %w", err)
	}
	return client, nil
}

func secretsFromEnv() *Secrets {
	return &Secrets{
		DatabaseURL:         strings.TrimSpace(os.Getenv("DATABASE_URL")),
		YouTubeClientID:     strings.TrimSpace(os.Getenv("YOUTUBE_CLIENT_ID")),
		YouTubeClientSecret: strings.TrimSpace(os.Getenv("YOUTUBE_CLIENT_SECRET")),
		YouTubeRefreshToken: strings.TrimSpace(os.Getenv("YOUTUBE_REFRESH_TOKEN")),
		YouTubeOwnerToken:   strings.TrimSpace(os.Getenv("YOUTUBE_OWNER_REFRESH_TOKEN")),
		MLflowUsername:      strings.TrimSpace(os.Getenv("MLFLOW_TRACKING_USERNAME")),
		MLflowPassword:      strings.TrimSpace(os.Getenv("MLFLOW_TRACKING_PASSWORD")),
		OpenAIAPIKey:        strings.TrimSpace(os.Getenv("OPENAI_API_KEY")),
	}
}

// ValidateDatabase checks the settings needed for migrations and database access.
func (s *Secrets) ValidateDatabase() error {
	if strings.TrimSpace(s.DatabaseURL) == "" {
		return fmt.Errorf("database-url is not configured (set the Key Vault secret database-url or DATABASE_URL)")
	}
	return nil
}

// ValidateWorker checks the settings needed to poll YouTube and draft replies.
func (s *Secrets) ValidateWorker() error {
	if err := s.ValidateDatabase(); err != nil {
		return err
	}
	if s.YouTubeClientID == "" {
		return fmt.Errorf("youtube-client-id is not configured")
	}
	if s.YouTubeClientSecret == "" {
		return fmt.Errorf("youtube-client-secret is not configured")
	}
	if s.YouTubeRefreshToken == "" {
		return fmt.Errorf("youtube-refresh-token is not configured")
	}
	return nil
}
