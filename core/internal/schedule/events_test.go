package schedule

import (
	"database/sql"
	"errors"
	"reflect"
	"testing"

	"github.com/BurstWhite/studyPal/core/internal/db"
	"github.com/BurstWhite/studyPal/core/internal/fault"
)

// newDB opens an empty, fully migrated database.
func newDB(t *testing.T) *sql.DB {
	t.Helper()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

func mustExec(t *testing.T, conn *sql.DB, statement string) {
	t.Helper()
	if _, err := conn.Exec(statement); err != nil {
		t.Fatalf("%s: %v", statement, err)
	}
}

// seededDB is the database the old calendar and llm tests were written against.
func seededDB(t *testing.T) *sql.DB {
	t.Helper()
	conn := newDB(t)
	mustExec(t, conn, `
		INSERT INTO events (source, source_id, title, location, starts_at, ends_at) VALUES
		  ('zdbk', 'c1', '数据结构', '东1-101', '2026-11-10T08:00:00+08:00', '2026-11-10T09:35:00+08:00'),
		  ('manual', NULL, '组会', NULL, '2026-11-10T14:00:00+08:00', '2026-11-10T15:00:00+08:00');
		INSERT INTO assignments (id, course, title, due_at, status) VALUES
		  (1, '数据结构', '实验三', '2026-11-12T23:59:00+08:00', 'open'),
		  (2, '数据结构', '实验二', '2026-11-05T23:59:00+08:00', 'done');`)
	return conn
}

// input builds a valid event body; overrides replace single fields.
func input(overrides map[string]any) map[string]any {
	body := map[string]any{
		"title":    "  组会 ",
		"startsAt": "2026-11-10T14:00:00+08:00",
		"endsAt":   "2026-11-10T15:00:00+08:00",
	}
	for key, value := range overrides {
		body[key] = value
	}
	return body
}

func parse(t *testing.T, body map[string]any) EventInput {
	t.Helper()
	in, err := ParseEventInput(body)
	if err != nil {
		t.Fatalf("ParseEventInput: %v", err)
	}
	return in
}

// badRequest asserts err is a 400 with the given message.
func badRequest(t *testing.T, err error, message string) {
	t.Helper()
	var known *fault.Error
	if !errors.As(err, &known) || known.Status != 400 || known.Message != message {
		t.Errorf("error = %v, want a 400 %q", err, message)
	}
}

func TestEventInputIsValidatedAndTrimmed(t *testing.T) {
	in := parse(t, input(nil))
	if in.Title != "组会" {
		t.Errorf("title = %q", in.Title)
	}
	if in.Location != nil || in.Notes != nil || in.RRule != nil || in.AllDay {
		t.Errorf("optional fields should be empty: %+v", in)
	}

	if got := parse(t, input(map[string]any{"location": "  "})); got.Location != nil {
		t.Errorf("blank location = %q, want nil", *got.Location)
	}
	if got := parse(t, input(map[string]any{"allDay": true})); !got.AllDay {
		t.Error("allDay true was not kept")
	}
	if got := parse(t, input(map[string]any{"allDay": "true"})); got.AllDay {
		t.Error("allDay as text was accepted")
	}
	if got := parse(t, input(map[string]any{"startsAt": "2026-11-10T14:00:00.500Z", "endsAt": "2026-11-10T15:00:00Z"})); got.StartsAt != "2026-11-10T14:00:00.500Z" {
		t.Errorf("fractional seconds: %q", got.StartsAt)
	}
}

func TestEventInputRejectsBadFields(t *testing.T) {
	cases := []struct {
		name    string
		body    map[string]any
		message string
	}{
		{"blank title", input(map[string]any{"title": " "}), "标题不能为空"},
		{"title not text", input(map[string]any{"title": 3}), "title 必须是文本"},
		{"start without a zone", input(map[string]any{"startsAt": "2026-11-10T14:00:00"}), "startsAt 必须是带时区的 ISO 8601 时间"},
		{"start with a space", input(map[string]any{"startsAt": "2026-11-10 14:00"}), "startsAt 必须是带时区的 ISO 8601 时间"},
		{"end without a zone", input(map[string]any{"endsAt": "2026-11-10T14:00:00"}), "endsAt 必须是带时区的 ISO 8601 时间"},
		{"end before start", input(map[string]any{"endsAt": "2026-11-10T13:00:00+08:00"}), "结束时间必须晚于开始时间"},
		{"end equal to start", input(map[string]any{"endsAt": "2026-11-10T14:00:00+08:00"}), "结束时间必须晚于开始时间"},
		{"unknown rule", input(map[string]any{"rrule": "FREQ=YEARLY"}), "重复规则无效：Unsupported FREQ: YEARLY"},
		{"notes not text", input(map[string]any{"notes": []any{}}), "notes 必须是文本"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := ParseEventInput(c.body)
			badRequest(t, err, c.message)
		})
	}
	if _, err := ParseEventInput(nil); err == nil {
		t.Error("a nil body was accepted")
	}
}

func TestCreateListUpdateAndDeleteManualEvents(t *testing.T) {
	conn := newDB(t)
	id, err := CreateEvent(conn, parse(t, input(map[string]any{"rrule": "FREQ=WEEKLY"})))
	if err != nil {
		t.Fatal(err)
	}
	from, to := at(t, "2026-11-09T00:00:00+08:00"), at(t, "2026-11-23T00:00:00+08:00")

	entries, err := ListEntries(conn, from, to)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("entries = %d, want 2", len(entries))
	}
	first := entries[0]
	if first.ID != id || first.Title != "组会" || first.Source != "manual" || first.Start != "2026-11-10T06:00:00.000Z" || first.AllDay {
		t.Errorf("first entry = %+v", first)
	}
	// The series keeps the stored text of its times, not the normalised instant.
	if first.Series.StartsAt != "2026-11-10T14:00:00+08:00" || first.Series.EndsAt != "2026-11-10T15:00:00+08:00" ||
		first.Series.RRule == nil || *first.Series.RRule != "FREQ=WEEKLY" {
		t.Errorf("series = %+v", first.Series)
	}

	if err := UpdateEvent(conn, id, parse(t, input(map[string]any{"title": "周会"}))); err != nil {
		t.Fatal(err)
	}
	entries, _ = ListEntries(conn, from, to)
	if len(entries) != 1 || entries[0].Title != "周会" {
		t.Errorf("after the update: %+v", entries)
	}

	if err := DeleteEvent(conn, id); err != nil {
		t.Fatal(err)
	}
	if entries, _ = ListEntries(conn, from, to); len(entries) != 0 {
		t.Errorf("after the delete: %d entries", len(entries))
	}
	var notFound *fault.Error
	if err := DeleteEvent(conn, id); !errors.As(err, &notFound) || notFound.Status != 404 {
		t.Errorf("deleting twice: %v, want a 404", err)
	}
}

func TestSyncedEventsAreReadOnly(t *testing.T) {
	conn := newDB(t)
	mustExec(t, conn, `INSERT INTO events (id, source, source_id, title, starts_at, ends_at)
		VALUES (7, 'zdbk', 'x', '课', '2026-11-10T08:00:00+08:00', '2026-11-10T09:00:00+08:00')`)
	var conflict *fault.Error
	if err := UpdateEvent(conn, 7, parse(t, input(nil))); !errors.As(err, &conflict) || conflict.Status != 409 || conflict.Message != "同步来的日程不能在这里修改" {
		t.Errorf("update of a synced event: %v", err)
	}
	if err := DeleteEvent(conn, 7); !errors.As(err, &conflict) || conflict.Status != 409 {
		t.Errorf("delete of a synced event: %v", err)
	}
	var notFound *fault.Error
	if err := UpdateEvent(conn, 99, parse(t, input(nil))); !errors.As(err, &notFound) || notFound.Message != "日程不存在" {
		t.Errorf("update of a missing event: %v", err)
	}
}

func TestEntriesAreSortedByStartAndOldRowsAreRead(t *testing.T) {
	conn := newDB(t)
	// Rows as the TypeScript version wrote them: offsets, a UTC time, an
	// all-day row and an empty rule.
	mustExec(t, conn, `INSERT INTO events (title, starts_at, ends_at, all_day, rrule) VALUES
		('晚', '2026-11-10T19:00:00+08:00', '2026-11-10T20:00:00+08:00', 0, NULL),
		('早', '2026-11-10T06:00:00Z', '2026-11-10T07:00:00Z', 0, ''),
		('全天', '2026-11-12T00:00:00+08:00', '2026-11-13T00:00:00+08:00', 1, NULL)`)
	entries, err := ListEntries(conn, at(t, "2026-11-10T00:00:00+08:00"), at(t, "2026-11-13T00:00:00+08:00"))
	if err != nil {
		t.Fatal(err)
	}
	var titles []string
	for _, entry := range entries {
		titles = append(titles, entry.Title)
	}
	if want := []string{"早", "晚", "全天"}; !reflect.DeepEqual(titles, want) {
		t.Errorf("titles = %v, want %v", titles, want)
	}
	if entries[0].Start != "2026-11-10T06:00:00.000Z" || entries[0].Series.StartsAt != "2026-11-10T06:00:00Z" {
		t.Errorf("UTC row = %+v", entries[0])
	}
	if !entries[2].AllDay {
		t.Error("all-day row lost its flag")
	}
}

func TestDaysOfAMonthEndWithoutGapsInAStoredSeries(t *testing.T) {
	conn := newDB(t)
	mustExec(t, conn, `INSERT INTO events (title, starts_at, ends_at, rrule)
		VALUES ('每日', '2027-02-27T08:00:00+08:00', '2027-02-27T09:00:00+08:00', 'FREQ=DAILY;UNTIL=20270302')`)
	entries, err := ListEntries(conn, at(t, "2027-02-01T00:00:00+08:00"), at(t, "2027-04-01T00:00:00+08:00"))
	if err != nil {
		t.Fatal(err)
	}
	var starts []string
	for _, entry := range entries {
		starts = append(starts, entry.Start[:10])
	}
	if want := []string{"2027-02-27", "2027-02-28", "2027-03-01", "2027-03-02"}; !reflect.DeepEqual(starts, want) {
		t.Errorf("starts = %v, want %v", starts, want)
	}
}

func TestClearingEventsByScope(t *testing.T) {
	conn := seededDB(t)
	counts, err := CountEvents(conn)
	if err != nil {
		t.Fatal(err)
	}
	if want := (EventCounts{Manual: 1, Synced: 1, All: 2}); counts != want {
		t.Errorf("CountEvents = %+v, want %+v", counts, want)
	}
	if empty, _ := CountEvents(newDB(t)); empty != (EventCounts{}) {
		t.Errorf("empty database counts = %+v", empty)
	}

	removed, err := ClearEvents(conn, "manual")
	if err != nil || removed != 1 {
		t.Fatalf("clear manual = %d, %v", removed, err)
	}
	if titles := eventTitles(t, conn); !reflect.DeepEqual(titles, []string{"数据结构"}) {
		t.Errorf("after clearing manual: %v", titles)
	}

	conn = seededDB(t)
	if removed, _ := ClearEvents(conn, "synced"); removed != 1 {
		t.Errorf("clear synced = %d", removed)
	}
	if titles := eventTitles(t, conn); !reflect.DeepEqual(titles, []string{"组会"}) {
		t.Errorf("after clearing synced: %v", titles)
	}

	conn = seededDB(t)
	if removed, _ := ClearEvents(conn, "all"); removed != 2 {
		t.Errorf("clear all = %d", removed)
	}
	if titles := eventTitles(t, conn); len(titles) != 0 {
		t.Errorf("after clearing all: %v", titles)
	}
	if n, _ := db.Count(conn, "SELECT count(*) FROM assignments"); n != 2 {
		t.Errorf("assignments after clearing events = %d, want 2", n)
	}
	if removed, _ := ClearEvents(conn, "all"); removed != 0 {
		t.Errorf("second clear = %d, want 0", removed)
	}
	if _, err := ClearEvents(conn, "everything"); err == nil {
		t.Error("an unknown scope was accepted")
	}
}

func eventTitles(t *testing.T, conn *sql.DB) []string {
	t.Helper()
	titles, err := db.All(conn, func(scan func(...any) error) (string, error) {
		var title string
		return title, scan(&title)
	}, "SELECT title FROM events ORDER BY id")
	if err != nil {
		t.Fatal(err)
	}
	return titles
}
