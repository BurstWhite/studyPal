package schedule

import (
	"reflect"
	"testing"

	"github.com/BurstWhite/studyPal/core/internal/db"
	"github.com/BurstWhite/studyPal/core/internal/fault"
	"github.com/BurstWhite/studyPal/core/internal/jsonx"
)

func TestReminderListsAreValidatedDeduplicatedAndLongestFirst(t *testing.T) {
	got, err := ParseReminders([]any{30.0, 1440.0, 30.0, 0.0})
	if err != nil || !reflect.DeepEqual(got, []int{1440, 30, 0}) {
		t.Errorf("ParseReminders = %v, %v", got, err)
	}
	empty, err := ParseReminders([]any{})
	if err != nil || empty == nil || len(empty) != 0 {
		t.Errorf("empty list = %#v, %v; want a non-nil empty slice", empty, err)
	}
	for name, value := range map[string]any{
		"not a list":       "30",
		"negative":         []any{-1.0},
		"fractional":       []any{0.5},
		"beyond 4 weeks":   []any{40321.0},
		"text in the list": []any{"30"},
	} {
		if _, err := ParseReminders(value); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if got, err := ParseReminders([]any{40320.0}); err != nil || got[0] != 40320 {
		t.Errorf("exactly 4 weeks: %v, %v", got, err)
	}
}

func TestTooManyRemindersIsRefused(t *testing.T) {
	_, err := ParseReminders([]any{1.0, 2.0, 3.0, 4.0, 5.0, 6.0})
	if e, ok := err.(*fault.Error); !ok || e.Status != 400 || e.Message != "一项最多设置 5 个提醒" {
		t.Errorf("six reminders: %v", err)
	}
}

func TestStoredRemindersThatCannotBeReadCountAsNone(t *testing.T) {
	if got := readReminders(nil); got != nil {
		t.Errorf("NULL = %v", got)
	}
	for stored, want := range map[string][]int{
		"[60, 10]": {60, 10},
		"[]":       {},
		"[60,60]":  {60},
		"not json": nil,
		`{"a":1}`:  nil,
		"null":     nil,
		"[-5]":     nil,
	} {
		got := readReminders(rule(stored))
		if !reflect.DeepEqual(got, want) && !(len(got) == 0 && len(want) == 0) {
			t.Errorf("readReminders(%q) = %v, want %v", stored, got, want)
		}
	}
}

func TestBuiltInAndUserRemindersCombineWithoutDuplicates(t *testing.T) {
	builtin := []int{2880, 1440}
	cases := []struct {
		builtin []int
		stored  *string
		want    []int
	}{
		{builtin, nil, []int{2880, 1440}},
		{builtin, rule("[60, 1440, 4320]"), []int{4320, 2880, 1440, 60}},
		{nil, rule("[15]"), []int{15}},
		{nil, nil, []int{}},
	}
	for _, c := range cases {
		got := EffectiveReminders(c.builtin, c.stored)
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("EffectiveReminders(%v, %v) = %v, want %v", c.builtin, c.stored, got, c.want)
		}
		if got == nil {
			t.Errorf("EffectiveReminders returned nil, which would encode as null")
		}
	}
}

func TestBuiltInListsAreNotChangedByCombining(t *testing.T) {
	before := append([]int{}, ExamReminders...)
	EffectiveReminders(ExamReminders, rule("[120]"))
	if !reflect.DeepEqual(ExamReminders, before) {
		t.Errorf("ExamReminders changed to %v", ExamReminders)
	}
}

func TestSetRemindersStoresJSONAndClearsWithNull(t *testing.T) {
	conn := newDB(t)
	mustExec(t, conn, "INSERT INTO events (id, title, starts_at, ends_at) VALUES (2, '跑步', '2026-11-10T07:00:00+08:00', '2026-11-10T08:00:00+08:00')")

	found, err := SetReminders(conn, "event", 2, []int{1440, 60})
	if err != nil || !found {
		t.Fatalf("SetReminders = %v, %v", found, err)
	}
	var stored string
	if err := conn.QueryRow("SELECT reminders FROM events WHERE id = 2").Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if stored != "[1440,60]" {
		t.Errorf("stored %s, want [1440,60]", stored)
	}

	if _, err := SetReminders(conn, "event", 2, []int{}); err != nil {
		t.Fatal(err)
	}
	var cleared *string
	if err := conn.QueryRow("SELECT reminders FROM events WHERE id = 2").Scan(&cleared); err != nil {
		t.Fatal(err)
	}
	if cleared != nil {
		t.Errorf("cleared reminders stored %q, want NULL", *cleared)
	}

	if found, err := SetReminders(conn, "event", 99, []int{5}); err != nil || found {
		t.Errorf("missing item: found %v, err %v", found, err)
	}
	if _, err := SetReminders(conn, "chat", 1, []int{5}); err == nil {
		t.Error("an unknown target was accepted")
	}
}

func TestSetRemindersWritesTheTableOfEachKind(t *testing.T) {
	conn := newDB(t)
	mustExec(t, conn, `INSERT INTO assignments (id, title) VALUES (1, '实验三')`)
	mustExec(t, conn, `INSERT INTO study_blocks (id, title, starts_at, ends_at, estimated_minutes)
		VALUES (1, '写实验三', '2026-11-18T19:00:00+08:00', '2026-11-18T21:00:00+08:00', 120)`)
	for target, table := range map[string]string{"assignment": "assignments", "study_block": "study_blocks"} {
		if found, err := SetReminders(conn, target, 1, []int{15}); err != nil || !found {
			t.Fatalf("%s: %v, %v", target, found, err)
		}
		var stored string
		if err := conn.QueryRow("SELECT reminders FROM " + table + " WHERE id = 1").Scan(&stored); err != nil || stored != "[15]" {
			t.Errorf("%s: stored %q, %v", table, stored, err)
		}
	}
}

// Rows written by the TypeScript version hold reminders as JSON text, with an
// empty list where the old code wrote one.
func TestRemindersWrittenByTheOldVersionAreRead(t *testing.T) {
	conn := newDB(t)
	mustExec(t, conn, `INSERT INTO events (id, source, title, starts_at, ends_at, reminders) VALUES
		(1, 'manual', 'a', '2026-11-10T14:00:00+08:00', '2026-11-10T15:00:00+08:00', '[]'),
		(2, 'manual', 'b', '2026-11-10T14:00:00+08:00', '2026-11-10T15:00:00+08:00', NULL),
		(3, 'exam', 'c', '2027-01-12T08:00:00+08:00', '2027-01-12T10:00:00+08:00', '[120]')`)
	rows, err := db.All(conn, func(scan func(...any) error) ([]int, error) {
		var stored *string
		var id int
		if err := scan(&id, &stored); err != nil {
			return nil, err
		}
		return EffectiveReminders(nil, stored), nil
	}, "SELECT id, reminders FROM events ORDER BY id")
	if err != nil {
		t.Fatal(err)
	}
	if want := [][]int{{}, {}, {120}}; !reflect.DeepEqual(rows, want) {
		t.Errorf("reminders = %v, want %v", rows, want)
	}
	if got := jsonx.String(rows[0]); got != "[]" {
		t.Errorf("an empty list encodes as %s, want []", got)
	}
}
