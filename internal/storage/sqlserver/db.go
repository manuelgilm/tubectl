package sqlserver

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/microsoft/go-mssqldb/azuread"
)

type Config struct {
	Server   string
	Database string
	FedAuth  string
	ClientID string
}

// Open connects to Azure SQL using Entra ID. FedAuth is normally
// ActiveDirectoryManagedIdentity in Container Apps and
// ActiveDirectoryDefault for local development with `az login`.
func Open(ctx context.Context, cfg Config) (*sql.DB, error) {
	if cfg.Server == "" {
		return nil, fmt.Errorf("SQL server is empty")
	}
	if cfg.Database == "" {
		return nil, fmt.Errorf("SQL database is empty")
	}

	fedAuth := cfg.FedAuth
	if fedAuth == "" {
		if cfg.ClientID != "" {
			fedAuth = "ActiveDirectoryManagedIdentity"
		} else {
			fedAuth = "ActiveDirectoryDefault"
		}
	}

	parts := []string{
		"server=" + cfg.Server,
		"database=" + cfg.Database,
		"encrypt=true",
		"TrustServerCertificate=false",
		"connection timeout=120",
		"app name=tubectl-worker",
		"fedauth=" + fedAuth,
	}
	if fedAuth == "ActiveDirectoryManagedIdentity" && cfg.ClientID != "" {
		parts = append(parts, "user id="+cfg.ClientID)
	}

	connector, err := azuread.NewConnector(strings.Join(parts, ";"))
	if err != nil {
		return nil, fmt.Errorf("create Azure AD connector: %w", err)
	}
	db := sql.OpenDB(connector)

	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(30 * time.Minute)

	pingCtx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	if err := db.PingContext(pingCtx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping sql server: %w", err)
	}
	return db, nil
}

type Repo struct {
	db *sql.DB
}

func NewRepo(db *sql.DB) *Repo {
	return &Repo{db: db}
}
