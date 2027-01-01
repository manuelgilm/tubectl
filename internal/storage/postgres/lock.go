package postgres

import (
	"context"
	"fmt"
	"sync"
)

// AcquireRunLock attempts to acquire a session-level Postgres advisory lock
// that serializes worker cycles across processes. It returns acquired=false
// when another worker already holds the lock. The returned release function is
// safe to call more than once and must be called when the run finishes.
func (r *Repo) AcquireRunLock(ctx context.Context) (release func(), acquired bool, err error) {
	conn, err := r.db.Conn(ctx)
	if err != nil {
		return nil, false, fmt.Errorf("acquire worker run connection: %w", err)
	}

	var ok bool
	if err := conn.QueryRowContext(ctx,
		`SELECT pg_try_advisory_lock(hashtext('tubectl_worker_run')::bigint)`).Scan(&ok); err != nil {
		_ = conn.Close()
		return nil, false, fmt.Errorf("acquire worker run lock: %w", err)
	}
	if !ok {
		_ = conn.Close()
		return nil, false, nil
	}

	var once sync.Once
	release = func() {
		once.Do(func() {
			_, _ = conn.ExecContext(context.Background(),
				`SELECT pg_advisory_unlock(hashtext('tubectl_worker_run')::bigint)`)
			_ = conn.Close()
		})
	}
	return release, true, nil
}
