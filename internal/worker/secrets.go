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
		return secretsFromEnv()
	}

	cred, err := azidentity.NewDefaultAzureCredential(nil)
	if err != nil {
		return nil, fmt.Errorf("create Azure credential: %w", err)
	}
	client, err := azsecrets.NewClient(cfg.KeyVaultURI, cred, nil)
	if err != nil {
		return nil, fmt.Errorf("create Key Vault client: %w", err)
	}

	get := func(name string) (string, error) {
		resp, err := client.GetSecret(ctx, name, "", nil)
		if err != nil {
			return "", fmt.Errorf("get secret %s: %w", name, err)
		}
		if resp.Value == nil {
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

	return validateSecrets(secrets)
}

func secretsFromEnv() (*Secrets, error) {
	secrets := &Secrets{
		YouTubeClientID:     strings.TrimSpace(os.Getenv("YOUTUBE_CLIENT_ID")),
		YouTubeClientSecret: strings.TrimSpace(os.Getenv("YOUTUBE_CLIENT_SECRET")),
		YouTubeRefreshToken: strings.TrimSpace(os.Getenv("YOUTUBE_REFRESH_TOKEN")),
		YouTubeOwnerToken:   strings.TrimSpace(os.Getenv("YOUTUBE_OWNER_REFRESH_TOKEN")),
		MLflowUsername:      strings.TrimSpace(os.Getenv("MLFLOW_TRACKING_USERNAME")),
		MLflowPassword:      strings.TrimSpace(os.Getenv("MLFLOW_TRACKING_PASSWORD")),
		OpenAIAPIKey:        strings.TrimSpace(os.Getenv("OPENAI_API_KEY")),
	}
	return validateSecrets(secrets)
}

func validateSecrets(secrets *Secrets) (*Secrets, error) {
	if secrets.YouTubeClientID == "" {
		return nil, fmt.Errorf("youtube-client-id is not configured")
	}
	if secrets.YouTubeClientSecret == "" {
		return nil, fmt.Errorf("youtube-client-secret is not configured")
	}
	if secrets.YouTubeRefreshToken == "" {
		return nil, fmt.Errorf("youtube-refresh-token is not configured")
	}
	return secrets, nil
}
