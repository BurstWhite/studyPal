package db

import (
	"database/sql"
	"errors"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

// tables are the ones the first release created; the old server test listed
// the same set.
var tables = []string{
	"assignments", "calendar_links", "chats", "events", "messages",
	"providers", "settings", "study_blocks", "sync_log",
}

func tableNames(t *testing.T, conn *sql.DB) []string {
	t.Helper()
	names, err := All(conn, func(scan func(...any) error) (name string, err error) {
		err = scan(&name)
		return name, err
	}, "SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%' ORDER BY name")
	if err != nil {
		t.Fatal(err)
	}
	return names
}

func userVersion(t *testing.T, conn *sql.DB) int {
	t.Helper()
	n, err := Count(conn, "PRAGMA user_version")
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func openMemory(t *testing.T) *sql.DB {
	t.Helper()
	conn, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

func TestOpenCreatesEveryTableAndEnablesForeignKeys(t *testing.T) {
	conn := openMemory(t)
	if got := tableNames(t, conn); !reflect.DeepEqual(got, tables) {
		t.Errorf("tables = %v, want %v", got, tables)
	}
	if got, _ := Count(conn, "PRAGMA foreign_keys"); got != 1 {
		t.Errorf("foreign_keys = %d, want 1", got)
	}
	if got := userVersion(t, conn); got != len(migrations) {
		t.Errorf("user_version = %d, want %d", got, len(migrations))
	}
}

func TestOpenFileUsesWriteAheadLogAndCreatesFolders(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "studypal.db")
	conn, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	var mode string
	if err := conn.QueryRow("PRAGMA journal_mode").Scan(&mode); err != nil {
		t.Fatal(err)
	}
	if mode != "wal" {
		t.Errorf("journal_mode = %s, want wal", mode)
	}
}

func TestMigrateIsIdempotent(t *testing.T) {
	conn := openMemory(t)
	if err := migrate(conn); err != nil {
		t.Fatalf("second migrate: %v", err)
	}
	if got := userVersion(t, conn); got != len(migrations) {
		t.Errorf("user_version = %d after a second migrate", got)
	}
}

// buildOldDatabase creates a database the way an earlier release left it: the
// first n migrations applied, each recorded in user_version.
func buildOldDatabase(t *testing.T, path string, n int) {
	t.Helper()
	conn, err := sql.Open("sqlite3", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	for version := 0; version < n; version++ {
		if err := Tx(conn, func(tx Q) error {
			if _, err := tx.Exec(migrations[version]); err != nil {
				return err
			}
			_, err := tx.Exec("PRAGMA user_version = " + strconv.Itoa(version+1))
			return err
		}); err != nil {
			t.Fatalf("building version %d: %v", version+1, err)
		}
	}
}

// TestEveryEarlierVersionMigratesToCurrent builds a database at each version
// an earlier release could have left, fills it with the rows that exist at
// that version, and opens it with the current code. Rows must survive, and
// columns added later must take their defaults.
func TestEveryEarlierVersionMigratesToCurrent(t *testing.T) {
	for n := 0; n < len(migrations); n++ {
		t.Run("from version "+strconv.Itoa(n), func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "old.db")
			buildOldDatabase(t, path, n)
			if n >= 1 {
				seedOldRows(t, path)
			}

			conn, err := Open(path)
			if err != nil {
				t.Fatalf("Open: %v", err)
			}
			defer conn.Close()
			if got := userVersion(t, conn); got != len(migrations) {
				t.Fatalf("user_version = %d, want %d", got, len(migrations))
			}
			if got := tableNames(t, conn); !reflect.DeepEqual(got, tables) {
				t.Errorf("tables = %v", got)
			}
			if n >= 1 {
				checkOldRows(t, conn)
			}
		})
	}
}

// seedOldRows writes one row to each table that exists from the first version.
func seedOldRows(t *testing.T, path string) {
	t.Helper()
	conn, err := sql.Open("sqlite3", "file:"+path+"?_foreign_keys=on")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	statements := []string{
		`INSERT INTO events (title, starts_at, ends_at) VALUES ('旧课', '2026-09-14T08:00:00+08:00', '2026-09-14T09:35:00+08:00')`,
		`INSERT INTO assignments (title, due_at) VALUES ('作业', '2026-11-20T23:59:00+08:00')`,
		`INSERT INTO study_blocks (assignment_id, title, starts_at, ends_at, estimated_minutes)
			VALUES (1, '写作业', '2026-11-18T19:00:00+08:00', '2026-11-18T21:00:00+08:00', 120)`,
		`INSERT INTO chats (title) VALUES ('旧聊天')`,
		`INSERT INTO messages (chat_id, role, content) VALUES (1, 'user', '[{"type":"text","text":"你好"}]')`,
		`INSERT INTO settings (key, value) VALUES ('system_calendar_enabled', 'true')`,
	}
	for _, statement := range statements {
		if _, err := conn.Exec(statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
}

func checkOldRows(t *testing.T, conn *sql.DB) {
	t.Helper()
	var title string
	var reminders sql.NullString
	if err := conn.QueryRow("SELECT title, reminders FROM events").Scan(&title, &reminders); err != nil {
		t.Fatal(err)
	}
	if title != "旧课" || reminders.Valid {
		t.Errorf("event = %q, reminders %v; want the old title and no reminders", title, reminders)
	}

	var kind string
	var sessionKey, model sql.NullString
	if err := conn.QueryRow("SELECT kind, session_key, model FROM chats").Scan(&kind, &sessionKey, &model); err != nil {
		t.Fatal(err)
	}
	if kind != "anthropic" || sessionKey.Valid || model.Valid {
		t.Errorf("chat = %s, %v, %v; want the defaults for rows written before the columns existed", kind, sessionKey, model)
	}

	var attachments, details sql.NullString
	if err := conn.QueryRow("SELECT attachments, details_at FROM assignments").Scan(&attachments, &details); err != nil {
		t.Fatal(err)
	}
	if attachments.Valid || details.Valid {
		t.Errorf("assignment attachments %v, details_at %v; want NULL", attachments, details)
	}

	var messages int
	if err := conn.QueryRow("SELECT count(*) FROM messages").Scan(&messages); err != nil || messages != 1 {
		t.Errorf("messages = %d (%v), want 1", messages, err)
	}
}

func TestTxCommitsWhenTheFunctionSucceeds(t *testing.T) {
	conn := openMemory(t)
	err := Tx(conn, func(tx Q) error {
		_, err := tx.Exec("INSERT INTO settings (key, value) VALUES ('k', '1')")
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := Count(conn, "SELECT count(*) FROM settings"); n != 1 {
		t.Errorf("settings rows = %d, want 1", n)
	}
}

func TestTxRollsBackWhenTheFunctionFails(t *testing.T) {
	conn := openMemory(t)
	failure := errors.New("boom")
	err := Tx(conn, func(tx Q) error {
		if _, err := tx.Exec("INSERT INTO settings (key, value) VALUES ('k', '1')"); err != nil {
			return err
		}
		return failure
	})
	if !errors.Is(err, failure) {
		t.Errorf("Tx error = %v, want %v", err, failure)
	}
	if n, _ := Count(conn, "SELECT count(*) FROM settings"); n != 0 {
		t.Errorf("settings rows = %d after a failed transaction, want 0", n)
	}
}

func TestTxRollsBackWhenTheFunctionPanics(t *testing.T) {
	conn := openMemory(t)
	func() {
		defer func() {
			if recover() == nil {
				t.Error("the panic was swallowed")
			}
		}()
		_ = Tx(conn, func(tx Q) error {
			if _, err := tx.Exec("INSERT INTO settings (key, value) VALUES ('k', '1')"); err != nil {
				return err
			}
			panic("boom")
		})
	}()
	if n, _ := Count(conn, "SELECT count(*) FROM settings"); n != 0 {
		t.Errorf("settings rows = %d after a panic, want 0", n)
	}
	// The connection is free again: the next transaction runs.
	if err := Tx(conn, func(tx Q) error {
		_, err := tx.Exec("INSERT INTO settings (key, value) VALUES ('k', '2')")
		return err
	}); err != nil {
		t.Errorf("Tx after a panic: %v", err)
	}
}

// A migration that fails part way must leave the database at the version it
// had, with none of its statements applied. The broken migration is appended
// only for this test.
func TestFailedMigrationLeavesTheDatabaseUnchanged(t *testing.T) {
	saved := migrations
	t.Cleanup(func() { migrations = saved })
	broken := append(append([]string{}, saved...),
		"ALTER TABLE events ADD COLUMN probe TEXT; ALTER TABLE no_such_table ADD COLUMN x TEXT;")
	migrations = broken

	path := filepath.Join(t.TempDir(), "studypal.db")
	if _, err := Open(path); err == nil || !strings.Contains(err.Error(), "migration 8") {
		t.Fatalf("Open error = %v, want a failure at migration 8", err)
	}

	migrations = saved
	conn, err := Open(path)
	if err != nil {
		t.Fatalf("Open after removing the broken migration: %v", err)
	}
	defer conn.Close()
	if got := userVersion(t, conn); got != len(saved) {
		t.Errorf("user_version = %d, want %d", got, len(saved))
	}
	if _, err := conn.Exec("SELECT probe FROM events"); err == nil {
		t.Error("the column from the failed migration was kept")
	}
}

func TestSettingsStoreJSONLikeTheTypeScriptVersion(t *testing.T) {
	conn := openMemory(t)
	if err := SetSetting(conn, "system_calendar_id", "CAL-1"); err != nil {
		t.Fatal(err)
	}
	if err := SetSetting(conn, "system_calendar_enabled", true); err != nil {
		t.Fatal(err)
	}
	var stored string
	if err := conn.QueryRow("SELECT value FROM settings WHERE key = 'system_calendar_id'").Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if stored != `"CAL-1"` {
		t.Errorf("stored %s, want \"CAL-1\"", stored)
	}

	id, found, err := Setting[string](conn, "system_calendar_id")
	if err != nil || !found || id != "CAL-1" {
		t.Errorf("Setting = %q, %v, %v", id, found, err)
	}
	enabled, found, err := Setting[bool](conn, "system_calendar_enabled")
	if err != nil || !found || !enabled {
		t.Errorf("Setting[bool] = %v, %v, %v", enabled, found, err)
	}
}

func TestSettingOverwritesAndReportsMissingKeys(t *testing.T) {
	conn := openMemory(t)
	if _, found, err := Setting[string](conn, "missing"); found || err != nil {
		t.Errorf("missing key: found %v, err %v", found, err)
	}
	if err := SetSetting(conn, "k", "first"); err != nil {
		t.Fatal(err)
	}
	if err := SetSetting(conn, "k", "second"); err != nil {
		t.Fatal(err)
	}
	if got, _, _ := Setting[string](conn, "k"); got != "second" {
		t.Errorf("value = %q, want second", got)
	}
	if n, _ := Count(conn, "SELECT count(*) FROM settings"); n != 1 {
		t.Errorf("settings rows = %d, want 1", n)
	}
}

func TestSettingWithTheWrongTypeIsAnError(t *testing.T) {
	conn := openMemory(t)
	if err := SetSetting(conn, "k", "text"); err != nil {
		t.Fatal(err)
	}
	if _, found, err := Setting[bool](conn, "k"); err == nil || found {
		t.Errorf("reading text as bool: found %v, err %v", found, err)
	}
}

func TestHelpersReadAndWriteRows(t *testing.T) {
	conn := openMemory(t)
	none, err := All(conn, func(scan func(...any) error) (int, error) {
		var n int
		return n, scan(&n)
	}, "SELECT id FROM events")
	if err != nil || none == nil || len(none) != 0 {
		t.Errorf("All on an empty table = %#v, %v; want a non-nil empty slice", none, err)
	}

	id, err := Insert(conn, "INSERT INTO events (title, starts_at, ends_at) VALUES (?, ?, ?)",
		"组会", "2026-11-10T14:00:00+08:00", "2026-11-10T15:00:00+08:00")
	if err != nil || id != 1 {
		t.Fatalf("Insert = %d, %v", id, err)
	}
	changed, err := Exec(conn, "UPDATE events SET title = ? WHERE id = ?", "周会", id)
	if err != nil || changed != 1 {
		t.Errorf("Exec changed %d, %v", changed, err)
	}

	title, found, err := One(conn, func(scan func(...any) error) (string, error) {
		var s string
		return s, scan(&s)
	}, "SELECT title FROM events WHERE id = ?", id)
	if err != nil || !found || title != "周会" {
		t.Errorf("One = %q, %v, %v", title, found, err)
	}
	_, found, err = One(conn, func(scan func(...any) error) (string, error) {
		var s string
		return s, scan(&s)
	}, "SELECT title FROM events WHERE id = ?", 99)
	if err != nil || found {
		t.Errorf("One on a missing row: found %v, err %v", found, err)
	}
}

func TestSyncedItemsCannotBeStoredTwiceManualOnesCan(t *testing.T) {
	conn := openMemory(t)
	insert := "INSERT INTO assignments (source, source_id, title) VALUES (?, ?, ?)"
	if _, err := conn.Exec(insert, "courses", "42", "作业一"); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(insert, "courses", "42", "作业一"); err == nil {
		t.Error("the same synced item was stored twice")
	}
	for range 2 {
		if _, err := conn.Exec(insert, "manual", nil, "自己加的"); err != nil {
			t.Errorf("manual item: %v", err)
		}
	}
}

func TestDeletingAnAssignmentRemovesItsStudyBlocks(t *testing.T) {
	conn := openMemory(t)
	if _, err := conn.Exec("INSERT INTO assignments (id, title) VALUES (1, 'a')"); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(`INSERT INTO study_blocks (assignment_id, title, starts_at, ends_at, estimated_minutes)
		VALUES (1, 'b', '2026-11-10T09:00:00+08:00', '2026-11-10T10:00:00+08:00', 60)`); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec("DELETE FROM assignments WHERE id = 1"); err != nil {
		t.Fatal(err)
	}
	if n, _ := Count(conn, "SELECT count(*) FROM study_blocks"); n != 0 {
		t.Errorf("study blocks left after deleting their assignment: %d", n)
	}
}
