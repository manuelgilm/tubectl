package sqlserver

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"sort"
	"strconv"
	"strings"
)

//go:embed migrations/*.sql
var migrationFS embed.FS

type migration struct {
	version int
	name    string
	body    string
}

// Migrate creates the migration bookkeeping table and applies every embedded
// migration newer than the recorded version. A SQL Server application lock
// serializes concurrent workers.
func Migrate(ctx context.Context, db *sql.DB) error {
	conn, err := db.Conn(ctx)
	if err != nil {
		return fmt.Errorf("acquire migration connection: %w", err)
	}
	defer func() { _ = conn.Close() }()

	var lockResult int
	if err := conn.QueryRowContext(ctx, `
		DECLARE @rc int;
		EXEC @rc = sp_getapplock
			@Resource = N'tubectl_migrations',
			@LockMode = 'Exclusive',
			@LockOwner = 'Session',
			@LockTimeout = 60000;
		SELECT @rc;`).Scan(&lockResult); err != nil {
		return fmt.Errorf("acquire migration lock: %w", err)
	}
	if lockResult < 0 {
		return fmt.Errorf("migration lock unavailable (result %d)", lockResult)
	}

	if _, err := conn.ExecContext(ctx, `
		IF OBJECT_ID(N'dbo.schema_migrations', N'U') IS NULL
		BEGIN
			CREATE TABLE dbo.schema_migrations (
				version    int           NOT NULL PRIMARY KEY,
				name       nvarchar(200) NOT NULL,
				applied_at datetime2(0)  NOT NULL CONSTRAINT df_schema_migrations_applied_at DEFAULT SYSUTCDATETIME()
			);
		END`); err != nil {
		return fmt.Errorf("create schema_migrations: %w", err)
	}

	defer func() {
		_, _ = conn.ExecContext(context.Background(), `
			EXEC sp_releaseapplock
				@Resource = N'tubectl_migrations',
				@LockOwner = 'Session';`)
	}()

	var current int
	if err := conn.QueryRowContext(ctx,
		`SELECT COALESCE(MAX(version), 0) FROM dbo.schema_migrations`).Scan(&current); err != nil {
		return fmt.Errorf("read migration version: %w", err)
	}

	migrations, err := loadMigrations()
	if err != nil {
		return err
	}

	for _, m := range migrations {
		if m.version <= current {
			continue
		}
		tx, err := conn.BeginTx(ctx, nil)
		if err != nil {
			return fmt.Errorf("begin migration %d: %w", m.version, err)
		}
		if _, err := tx.ExecContext(ctx, m.body); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("apply migration %d (%s): %w", m.version, m.name, err)
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO dbo.schema_migrations (version, name) VALUES (@p1, @p2)`,
			m.version, m.name); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("record migration %d: %w", m.version, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit migration %d: %w", m.version, err)
		}
	}
	return nil
}

func loadMigrations() ([]migration, error) {
	entries, err := fs.ReadDir(migrationFS, "migrations")
	if err != nil {
		return nil, fmt.Errorf("read migrations: %w", err)
	}

	migrations := make([]migration, 0, len(entries))
	seen := make(map[int]struct{}, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		parts := strings.SplitN(entry.Name(), "_", 2)
		if len(parts) != 2 {
			return nil, fmt.Errorf("invalid migration filename %q", entry.Name())
		}
		version, err := strconv.Atoi(parts[0])
		if err != nil {
			return nil, fmt.Errorf("invalid migration version in %q: %w", entry.Name(), err)
		}
		if _, ok := seen[version]; ok {
			return nil, fmt.Errorf("duplicate migration version %d", version)
		}
		seen[version] = struct{}{}

		body, err := migrationFS.ReadFile("migrations/" + entry.Name())
		if err != nil {
			return nil, fmt.Errorf("read migration %s: %w", entry.Name(), err)
		}
		migrations = append(migrations, migration{
			version: version,
			name:    strings.TrimSuffix(parts[1], ".sql"),
			body:    string(body),
		})
	}

	sort.Slice(migrations, func(i, j int) bool {
		return migrations[i].version < migrations[j].version
	})
	return migrations, nil
}
