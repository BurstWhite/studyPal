// Package db opens studyPal's SQLite database and keeps its schema current.
package db

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"

	_ "github.com/mattn/go-sqlite3"

	"github.com/BurstWhite/studyPal/core/internal/jsonx"
)

// migrations are append only: a released migration is never edited, because
// PRAGMA user_version records how many have already run. The first seven were
// released with the TypeScript versions of the app.
var migrations = []string{
	`
  CREATE TABLE events (
    id          INTEGER PRIMARY KEY,
    source      TEXT NOT NULL DEFAULT 'manual',  -- manual | zdbk | exam
    source_id   TEXT,                            -- id in the source system
    title       TEXT NOT NULL,
    location    TEXT,
    notes       TEXT,
    starts_at   TEXT NOT NULL,                   -- ISO 8601 with offset
    ends_at     TEXT NOT NULL,
    all_day     INTEGER NOT NULL DEFAULT 0,
    rrule       TEXT,                            -- RFC 5545 recurrence rule
    created_at  TEXT NOT NULL DEFAULT (datetime('now')),
    updated_at  TEXT NOT NULL DEFAULT (datetime('now'))
  );
  CREATE UNIQUE INDEX events_source ON events(source, source_id)
    WHERE source_id IS NOT NULL;
  CREATE INDEX events_starts_at ON events(starts_at);

  CREATE TABLE assignments (
    id            INTEGER PRIMARY KEY,
    source        TEXT NOT NULL DEFAULT 'manual', -- manual | courses
    source_id     TEXT,
    course        TEXT,
    title         TEXT NOT NULL,
    due_at        TEXT,
    status        TEXT NOT NULL DEFAULT 'open',   -- open | done | dismissed
    url           TEXT,
    notified_48h  INTEGER NOT NULL DEFAULT 0,
    notified_24h  INTEGER NOT NULL DEFAULT 0,
    created_at    TEXT NOT NULL DEFAULT (datetime('now')),
    updated_at    TEXT NOT NULL DEFAULT (datetime('now'))
  );
  CREATE UNIQUE INDEX assignments_source ON assignments(source, source_id)
    WHERE source_id IS NOT NULL;
  CREATE INDEX assignments_due_at ON assignments(due_at);

  CREATE TABLE study_blocks (
    id                INTEGER PRIMARY KEY,
    assignment_id     INTEGER REFERENCES assignments(id) ON DELETE CASCADE,
    title             TEXT NOT NULL,
    starts_at         TEXT NOT NULL,
    ends_at           TEXT NOT NULL,
    estimated_minutes INTEGER NOT NULL,
    done              INTEGER NOT NULL DEFAULT 0,
    done_at           TEXT,
    created_at        TEXT NOT NULL DEFAULT (datetime('now'))
  );
  CREATE INDEX study_blocks_starts_at ON study_blocks(starts_at);

  CREATE TABLE providers (
    id          INTEGER PRIMARY KEY,
    name        TEXT NOT NULL,
    kind        TEXT NOT NULL,                    -- openai-compatible | anthropic
    base_url    TEXT NOT NULL,
    model       TEXT NOT NULL,
    is_default  INTEGER NOT NULL DEFAULT 0,
    created_at  TEXT NOT NULL DEFAULT (datetime('now'))
  );

  CREATE TABLE chats (
    id          INTEGER PRIMARY KEY,
    title       TEXT NOT NULL DEFAULT '',
    provider_id INTEGER REFERENCES providers(id) ON DELETE SET NULL,
    created_at  TEXT NOT NULL DEFAULT (datetime('now')),
    updated_at  TEXT NOT NULL DEFAULT (datetime('now'))
  );

  CREATE TABLE messages (
    id          INTEGER PRIMARY KEY,
    chat_id     INTEGER NOT NULL REFERENCES chats(id) ON DELETE CASCADE,
    role        TEXT NOT NULL,
    content     TEXT NOT NULL,                    -- JSON content blocks
    created_at  TEXT NOT NULL DEFAULT (datetime('now'))
  );
  CREATE INDEX messages_chat ON messages(chat_id, id);

  CREATE TABLE settings (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL                           -- JSON
  );

  CREATE TABLE sync_log (
    id          INTEGER PRIMARY KEY,
    source      TEXT NOT NULL,
    ok          INTEGER NOT NULL,
    message     TEXT,
    item_count  INTEGER,
    started_at  TEXT NOT NULL,
    finished_at TEXT NOT NULL
  );
	`,
	`
  -- Which system calendar event each item was written to, and a hash of
  -- what was sent, so only changes are pushed.
  CREATE TABLE calendar_links (
    key      TEXT PRIMARY KEY,
    event_id TEXT NOT NULL,
    hash     TEXT NOT NULL
  );
	`,
	`
  -- The wire format a chat's stored messages are in.
  ALTER TABLE chats ADD COLUMN kind TEXT NOT NULL DEFAULT 'anthropic';
	`,
	`
  -- A random identifier for the conversation, sent to providers that group
  -- requests by session.
  ALTER TABLE chats ADD COLUMN session_key TEXT;
	`,
	`
  -- What the course platform says about an assignment beyond its title.
  ALTER TABLE assignments ADD COLUMN kind TEXT;          -- homework, exam, ...
  ALTER TABLE assignments ADD COLUMN description TEXT;   -- plain text
  ALTER TABLE assignments ADD COLUMN attachments TEXT;   -- JSON array of file names
  ALTER TABLE assignments ADD COLUMN details_at TEXT;    -- when details were last fetched
	`,
	`
  -- Reminders the user asked for, as a JSON array of minutes before the item.
  -- They add to the built-in ones (deadlines and exams have their own).
  ALTER TABLE events ADD COLUMN reminders TEXT;
  ALTER TABLE assignments ADD COLUMN reminders TEXT;
  ALTER TABLE study_blocks ADD COLUMN reminders TEXT;
	`,
	`
  -- The model a chat talks to; NULL means its provider's default model.
  ALTER TABLE chats ADD COLUMN model TEXT;
	`,
}

// Q is a connection or a transaction.
type Q interface {
	Exec(query string, args ...any) (sql.Result, error)
	Query(query string, args ...any) (*sql.Rows, error)
	QueryRow(query string, args ...any) *sql.Row
}

// Open opens (creating if needed) and migrates the database at path;
// ":memory:" gives a private temporary one.
func Open(path string) (*sql.DB, error) {
	dsn := "file::memory:?_foreign_keys=on"
	if path != ":memory:" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return nil, err
		}
		dsn = "file:" + (&url.URL{Path: path}).EscapedPath() +
			"?_foreign_keys=on&_journal_mode=WAL&_busy_timeout=5000"
	}
	conn, err := sql.Open("sqlite3", dsn)
	if err != nil {
		return nil, err
	}
	// One connection: writes are serialised and an in-memory database is
	// shared. Read every row before issuing the next statement (see All).
	conn.SetMaxOpenConns(1)
	if err := migrate(conn); err != nil {
		conn.Close()
		return nil, err
	}
	return conn, nil
}

func migrate(conn *sql.DB) error {
	var version int
	if err := conn.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	for ; version < len(migrations); version++ {
		err := Tx(conn, func(tx Q) error {
			if _, err := tx.Exec(migrations[version]); err != nil {
				return err
			}
			_, err := tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", version+1))
			return err
		})
		if err != nil {
			return fmt.Errorf("migration %d: %w", version+1, err)
		}
	}
	return nil
}

// Tx runs fn inside one transaction. Inside fn, use only the given Q.
func Tx(conn *sql.DB, fn func(tx Q) error) error {
	tx, err := conn.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// All reads every row of a query. scan receives the row's Scan function.
func All[T any](q Q, scan func(func(...any) error) (T, error), query string, args ...any) ([]T, error) {
	rows, err := q.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []T{}
	for rows.Next() {
		item, err := scan(rows.Scan)
		if err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

// One reads a single row; found is false when there is none.
func One[T any](q Q, scan func(func(...any) error) (T, error), query string, args ...any) (item T, found bool, err error) {
	item, err = scan(q.QueryRow(query, args...).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return item, false, nil
	}
	return item, err == nil, err
}

// Exec runs a statement and returns how many rows it changed.
func Exec(q Q, query string, args ...any) (int64, error) {
	result, err := q.Exec(query, args...)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

// Insert runs an INSERT and returns the new row's id.
func Insert(q Q, query string, args ...any) (int64, error) {
	result, err := q.Exec(query, args...)
	if err != nil {
		return 0, err
	}
	return result.LastInsertId()
}

// Count reads a single number.
func Count(q Q, query string, args ...any) (n int, err error) {
	err = q.QueryRow(query, args...).Scan(&n)
	return n, err
}

// Setting reads a value from the settings table; found is false when unset.
func Setting[T any](q Q, key string) (value T, found bool, err error) {
	var text string
	err = q.QueryRow("SELECT value FROM settings WHERE key = ?", key).Scan(&text)
	if errors.Is(err, sql.ErrNoRows) {
		return value, false, nil
	}
	if err != nil {
		return value, false, err
	}
	err = json.Unmarshal([]byte(text), &value)
	return value, err == nil, err
}

// SetSetting stores a value as JSON.
func SetSetting(q Q, key string, value any) error {
	data, err := jsonx.Marshal(value)
	if err != nil {
		return err
	}
	_, err = q.Exec(`INSERT INTO settings (key, value) VALUES (?, ?)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value`, key, string(data))
	return err
}
