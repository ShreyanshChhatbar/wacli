package store

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"

	_ "github.com/lib/pq"
)

type DB struct {
	path       string
	sql        *sql.DB
	ftsEnabled bool
}

// Open connects to a PostgreSQL database using the given DSN.
// Example DSN: postgres://user:pass@host/dbname?sslmode=require
func Open(dsn string) (*DB, error) {
	if dsn == "" {
		return nil, fmt.Errorf("db DSN is required")
	}

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		return nil, fmt.Errorf("open postgres: %w", err)
	}
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("connect to postgres: %w", err)
	}

	s := &DB{sql: db}
	if err := s.init(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

// OpenFile opens a file-based SQLite DB (kept only so internal/app can open
// the whatsmeow session.db separately — this function is NOT used for the app DB).
// Deprecated: use Open(dsn) for the app database.
func OpenFile(path string) (*sql.DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("create db directory: %w", err)
	}
	return nil, fmt.Errorf("file-based DB not supported; use PostgreSQL DSN via WACLI_DB_URL")
}

func (d *DB) Close() error {
	if d == nil || d.sql == nil {
		return nil
	}
	return d.sql.Close()
}

func (d *DB) init() error {
	if err := d.ensureSchema(); err != nil {
		return err
	}
	return d.detectFTS()
}

// detectFTS checks if the search_vector column exists, meaning FTS is enabled.
func (d *DB) detectFTS() error {
	has, err := d.tableHasColumn("messages", "search_vector")
	if err != nil {
		return err
	}
	d.ftsEnabled = has
	return nil
}
