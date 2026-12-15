// Package db opens the panel's SQLite database and applies migrations.
package db

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"

	_ "modernc.org/sqlite" // pure-Go driver, no CGO
)

// migrations are applied in order; PRAGMA user_version records progress.
// Never edit an applied migration: append a new one.
var migrations = []string{
	`CREATE TABLE users (
		id            INTEGER PRIMARY KEY,
		username      TEXT NOT NULL UNIQUE,
		password_hash TEXT NOT NULL,
		created_at    INTEGER NOT NULL
	);
	CREATE TABLE sessions (
		token_hash TEXT PRIMARY KEY,
		user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		csrf       TEXT NOT NULL,
		expires_at INTEGER NOT NULL,
		created_at INTEGER NOT NULL
	);
	CREATE INDEX sessions_expires ON sessions(expires_at);
	CREATE TABLE audit_log (
		id         INTEGER PRIMARY KEY,
		user_id    INTEGER,
		action     TEXT NOT NULL,
		target     TEXT NOT NULL DEFAULT '',
		ip         TEXT NOT NULL DEFAULT '',
		created_at INTEGER NOT NULL
	);`,
	`ALTER TABLE users ADD COLUMN totp_secret TEXT NOT NULL DEFAULT '';
	CREATE TABLE settings (
		key   TEXT PRIMARY KEY,
		value TEXT NOT NULL
	);
	CREATE TABLE apps (
		id            INTEGER PRIMARY KEY,
		name          TEXT NOT NULL UNIQUE,
		spec          TEXT NOT NULL,
		webhook_token TEXT NOT NULL,
		created_at    INTEGER NOT NULL,
		updated_at    INTEGER NOT NULL
	);
	CREATE TABLE deploys (
		id          INTEGER PRIMARY KEY,
		app         TEXT NOT NULL,
		trigger     TEXT NOT NULL,
		status      TEXT NOT NULL,
		task_id     TEXT NOT NULL DEFAULT '',
		log         TEXT NOT NULL DEFAULT '',
		started_at  INTEGER NOT NULL,
		finished_at INTEGER NOT NULL DEFAULT 0
	);
	CREATE INDEX deploys_app ON deploys(app, id DESC);
	CREATE TABLE sites (
		id         INTEGER PRIMARY KEY,
		name       TEXT NOT NULL UNIQUE,
		spec       TEXT NOT NULL,
		created_at INTEGER NOT NULL,
		updated_at INTEGER NOT NULL
	);
	CREATE TABLE cron_jobs (
		id         INTEGER PRIMARY KEY,
		name       TEXT NOT NULL,
		schedule   TEXT NOT NULL,
		user       TEXT NOT NULL,
		command    TEXT NOT NULL,
		enabled    INTEGER NOT NULL DEFAULT 1,
		created_at INTEGER NOT NULL
	);
	CREATE INDEX audit_created ON audit_log(created_at DESC);`,
}

func Open(ctx context.Context, dataDir string) (*sql.DB, error) {
	dsn := "file:" + filepath.Join(dataDir, "panel.db") +
		"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_pragma=synchronous(NORMAL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // SQLite: one writer; avoids SQLITE_BUSY under load
	if err := migrate(ctx, db); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func migrate(ctx context.Context, db *sql.DB) error {
	var v int
	if err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&v); err != nil {
		return err
	}
	for i := v; i < len(migrations); i++ {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, migrations[i]); err != nil {
			tx.Rollback()
			return fmt.Errorf("migration %d: %w", i+1, err)
		}
		if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", i+1)); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}
