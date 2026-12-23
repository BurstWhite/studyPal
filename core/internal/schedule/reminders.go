package schedule

import (
	"encoding/json"
	"math"
	"slices"

	"github.com/BurstWhite/studyPal/core/internal/db"
	"github.com/BurstWhite/studyPal/core/internal/fault"
	"github.com/BurstWhite/studyPal/core/internal/jsonx"
)

// Reminders are lead times in minutes. They become alarms in the system
// calendar, so they only sound while mirroring to it is switched on.
var (
	// AssignmentReminders: every deadline is reminded 48 and 24 hours ahead.
	AssignmentReminders = []int{48 * 60, 24 * 60}
	// ExamReminders: every exam is reminded a week and a day ahead.
	ExamReminders = []int{7 * 24 * 60, 24 * 60}
)

const (
	maxReminders = 5
	// Four weeks; nothing needs a reminder further ahead than that.
	maxLeadMinutes = 28 * 24 * 60
)

// ReminderTables maps the kinds of items that can carry reminders to tables.
var ReminderTables = map[string]string{
	"event":       "events",
	"assignment":  "assignments",
	"study_block": "study_blocks",
}

// longestFirst sorts lead times and drops duplicates.
func longestFirst(minutes []int) []int {
	sorted := append([]int{}, minutes...) // never nil: it is stored as JSON
	slices.Sort(sorted)
	sorted = slices.Compact(sorted)
	slices.Reverse(sorted)
	return sorted
}

// ParseReminders validates a decoded JSON list of lead times. An empty list
// is valid and means "no extra reminders".
func ParseReminders(value any) ([]int, error) {
	list, ok := value.([]any)
	if !ok {
		return nil, fault.Bad("提醒时间必须是一个分钟数的列表")
	}
	if len(list) > maxReminders {
		return nil, fault.Bad("一项最多设置 %d 个提醒", maxReminders)
	}
	minutes := []int{}
	for _, item := range list {
		n, ok := item.(float64)
		if !ok || n != math.Trunc(n) || n < 0 || n > maxLeadMinutes {
			return nil, fault.Bad("每个提醒必须是 0 到 %d 之间的整数分钟（最多提前 4 周）", maxLeadMinutes)
		}
		minutes = append(minutes, int(n))
	}
	return longestFirst(minutes), nil
}

// readReminders reads a stored list; anything unreadable counts as none.
func readReminders(stored *string) []int {
	if stored == nil {
		return nil
	}
	var value any
	if json.Unmarshal([]byte(*stored), &value) != nil {
		return nil
	}
	minutes, err := ParseReminders(value)
	if err != nil {
		return nil
	}
	return minutes
}

// EffectiveReminders is what an item actually gets: the built-in ones for its
// kind plus the ones the user asked for, longest first.
func EffectiveReminders(builtin []int, stored *string) []int {
	return longestFirst(append(slices.Clone(builtin), readReminders(stored)...))
}

// SetReminders replaces the reminders the user asked for on an item. It
// returns false when the item does not exist.
func SetReminders(q db.Q, target string, id int64, minutes []int) (bool, error) {
	var stored *string
	if len(minutes) > 0 {
		text := jsonx.String(minutes)
		stored = &text
	}
	changed, err := db.Exec(q, "UPDATE "+ReminderTables[target]+" SET reminders = ? WHERE id = ?", stored, id)
	return changed > 0, err
}
