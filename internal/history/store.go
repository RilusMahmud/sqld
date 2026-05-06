// Package history persists user query history across sessions.
package history

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

// Entry is one history record.
type Entry struct {
	ID         int64
	TS         time.Time
	Project    string
	SQL        string
	DurationMs int64
	Rows       int64 // -1 if unknown / error
	Error      string
}

// Store is the SQLite-backed history store.
type Store struct {
	db   *sql.DB
	path string
}

// Open opens (and creates if needed) the history database at path. Pass
// "" to use the default location: $XDG_DATA_HOME/sqld/history.db.
func Open(path string) (*Store, error) {
	if path == "" {
		var err error
		path, err = defaultPath()
		if err != nil {
			return nil, err
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("mkdir history: %w", err)
	}
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, fmt.Errorf("open history: %w", err)
	}
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("ping history: %w", err)
	}
	if err := migrate(db); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db: db, path: path}, nil
}

// Close releases the database handle.
func (s *Store) Close() error { return s.db.Close() }

// Path returns the on-disk location of the history file.
func (s *Store) Path() string { return s.path }

// Add inserts an entry. The TS field is set to time.Now().UTC() if zero.
func (s *Store) Add(ctx context.Context, e Entry) (int64, error) {
	if e.TS.IsZero() {
		e.TS = time.Now().UTC()
	}
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO entries(ts, project, sql, duration_ms, rows, error) VALUES(?,?,?,?,?,?)`,
		e.TS.Format(time.RFC3339Nano),
		e.Project, e.SQL, e.DurationMs, nullableRows(e.Rows), nullable(e.Error),
	)
	if err != nil {
		return 0, fmt.Errorf("insert entry: %w", err)
	}
	id, _ := res.LastInsertId()
	return id, nil
}

// List returns the most recent entries. If project is non-empty, only
// entries from that project are returned. limit caps the count (0 = no cap).
func (s *Store) List(ctx context.Context, project string, limit int) ([]Entry, error) {
	q := `SELECT id, ts, project, sql, duration_ms, COALESCE(rows, -1), COALESCE(error, '')
	      FROM entries`
	args := []any{}
	if project != "" {
		q += ` WHERE project = ?`
		args = append(args, project)
	}
	q += ` ORDER BY ts DESC`
	if limit > 0 {
		q += ` LIMIT ?`
		args = append(args, limit)
	}
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("list entries: %w", err)
	}
	defer rows.Close()
	var out []Entry
	for rows.Next() {
		var e Entry
		var ts string
		if err := rows.Scan(&e.ID, &ts, &e.Project, &e.SQL, &e.DurationMs, &e.Rows, &e.Error); err != nil {
			return nil, fmt.Errorf("scan entry: %w", err)
		}
		t, err := time.Parse(time.RFC3339Nano, ts)
		if err != nil {
			return nil, fmt.Errorf("parse ts %q: %w", ts, err)
		}
		e.TS = t
		out = append(out, e)
	}
	return out, rows.Err()
}

// Prune trims the table to keep at most max entries (oldest first dropped).
func (s *Store) Prune(ctx context.Context, max int) error {
	if max <= 0 {
		return nil
	}
	_, err := s.db.ExecContext(ctx, `
		DELETE FROM entries WHERE id NOT IN (
			SELECT id FROM entries ORDER BY ts DESC LIMIT ?
		)`, max)
	if err != nil {
		return fmt.Errorf("prune: %w", err)
	}
	return nil
}

func defaultPath() (string, error) {
	if x := os.Getenv("XDG_DATA_HOME"); x != "" {
		return filepath.Join(x, "sqld", "history.db"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("home dir: %w", err)
	}
	return filepath.Join(home, ".local", "share", "sqld", "history.db"), nil
}

func migrate(db *sql.DB) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS entries (
			id          INTEGER PRIMARY KEY AUTOINCREMENT,
			ts          TEXT NOT NULL,
			project     TEXT NOT NULL,
			sql         TEXT NOT NULL,
			duration_ms INTEGER,
			rows        INTEGER,
			error       TEXT
		)`,
		`CREATE INDEX IF NOT EXISTS entries_project_ts ON entries(project, ts DESC)`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			return fmt.Errorf("migrate: %w", err)
		}
	}
	return nil
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func nullableRows(n int64) any {
	if n < 0 {
		return nil
	}
	return n
}

// ErrNotFound is returned for missing entries.
var ErrNotFound = errors.New("history: entry not found")
