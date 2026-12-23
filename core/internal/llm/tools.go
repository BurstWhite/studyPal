package llm

import (
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/BurstWhite/studyPal/core/internal/clock"
	"github.com/BurstWhite/studyPal/core/internal/db"
	"github.com/BurstWhite/studyPal/core/internal/fault"
	"github.com/BurstWhite/studyPal/core/internal/jsonx"
	"github.com/BurstWhite/studyPal/core/internal/schedule"
)

//go:embed tools.json
var toolsJSON []byte

//go:embed system_prompt.txt
var systemPrompt string

// toolDefinition is a tool the model may call. Writes are shown to the user for
// approval before they run.
type toolDefinition struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"inputSchema"`
	Write       bool            `json:"write"`
}

// tools are the tool definitions sent with every request.
var tools = loadTools()

func loadTools() []toolDefinition {
	var definitions []toolDefinition
	// The file is embedded at build time, so a parse failure is a bug here.
	if err := json.Unmarshal(toolsJSON, &definitions); err != nil {
		panic(err)
	}
	return definitions
}

func findTool(name string) (toolDefinition, bool) {
	for _, tool := range tools {
		if tool.Name == name {
			return tool, true
		}
	}
	return toolDefinition{}, false
}

const (
	maxRangeDays = 62
	// maxRows caps each list a tool returns.
	maxRows = 200
	// descriptionForModel is how much of an assignment's description the model
	// sees, in UTF-16 units.
	descriptionForModel = 1500
	// defaultFreeMinutes is the shortest free slot find_free_slots returns when
	// the model does not say.
	defaultFreeMinutes = 30
	// reminderSavedNote tells the model that reminders are saved but silent.
	reminderSavedNote = "提醒已保存，但系统日历写入没有开启，所以现在不会响。请告诉用户到「设置 → 系统日历」开启。"
)

// toolRun is the outcome of running a tool.
type toolRun struct {
	content string
	isError bool
	// changed is true when the tool changed schedule data.
	changed bool
}

// toolHandler runs one tool on input that has already been read as an object.
// It returns a fault.Error for input the model must correct, and any other
// error only when the database fails.
type toolHandler func(conn *sql.DB, input map[string]any) (any, error)

var handlers = map[string]toolHandler{
	"list_events":          listEvents,
	"list_assignments":     listAssignments,
	"find_free_slots":      findFreeSlots,
	"create_event":         createEventTool,
	"create_study_blocks":  createStudyBlocks,
	"set_reminders":        setRemindersTool,
	"set_study_block_done": setStudyBlockDone,
	"delete_study_block":   deleteStudyBlock,
}

// runTool validates the input a model sent for a tool and runs the tool.
// Problems with the input come back as an error result the model can correct;
// the error return is for a failing database.
func runTool(conn *sql.DB, name string, input json.RawMessage) (toolRun, error) {
	tool, found := findTool(name)
	handler, known := handlers[name]
	if !found || !known {
		return toolRun{content: fmt.Sprintf("没有名为 %s 的工具", name), isError: true}, nil
	}
	result, err := runHandler(conn, handler, input)
	var userError *fault.Error
	if errors.As(err, &userError) {
		return toolRun{content: userError.Message, isError: true}, nil
	}
	if err != nil {
		return toolRun{}, err
	}
	return toolRun{content: jsonx.String(result), changed: tool.Write}, nil
}

func runHandler(conn *sql.DB, handler toolHandler, rawInput json.RawMessage) (any, error) {
	var value any
	if err := json.Unmarshal(rawInput, &value); err != nil {
		return nil, fault.Bad("输入必须是一个对象")
	}
	input, ok := value.(map[string]any)
	if !ok {
		return nil, fault.Bad("输入必须是一个对象")
	}
	return handler(conn, input)
}

// offsetPattern is the check on the text of a time: it must carry a zone.
var offsetPattern = regexp.MustCompile(`[Zz]|[+-]\d{2}:\d{2}$`)

// instant reads a required time, which must be ISO 8601 with a zone.
func instant(input map[string]any, key string) (time.Time, error) {
	text, _ := input[key].(string)
	if offsetPattern.MatchString(text) {
		if at, err := clock.Parse(text); err == nil {
			return at, nil
		}
	}
	return time.Time{}, fault.Bad("%s 必须是带时区的 ISO 8601 时间", key)
}

// timeRange reads the from and to of a range, which is at most 62 days long.
func timeRange(input map[string]any) (from, to time.Time, err error) {
	if from, err = instant(input, "from"); err != nil {
		return from, to, err
	}
	if to, err = instant(input, "to"); err != nil {
		return from, to, err
	}
	span := to.Sub(from)
	if span <= 0 {
		return from, to, fault.Bad("to 必须晚于 from")
	}
	if span > maxRangeDays*clock.Day {
		return from, to, fault.Bad("时间范围不能超过 %d 天", maxRangeDays)
	}
	return from, to, nil
}

// requiredText reads a required, non-blank string, trimmed.
func requiredText(input map[string]any, key string) (string, error) {
	value, _ := input[key].(string)
	if value = strings.TrimSpace(value); value == "" {
		return "", fault.Bad("%s 不能为空", key)
	}
	return value, nil
}

// integer reads a required whole number.
func integer(input map[string]any, key string) (int64, error) {
	n, ok := input[key].(float64)
	if !ok || n != math.Trunc(n) {
		return 0, fault.Bad("%s 必须是整数", key)
	}
	return int64(n), nil
}

// remindersOf reads an optional list of lead times; absent or null is none.
func remindersOf(input map[string]any, key string) ([]int, error) {
	value, present := input[key]
	if !present || value == nil {
		return []int{}, nil
	}
	return schedule.ParseReminders(value)
}

// timedRow is a row of a listing, sorted by its start.
type timedRow struct {
	start string
	row   any
}

func sortRows(rows []timedRow) []any {
	sort.SliceStable(rows, func(a, b int) bool { return rows[a].start < rows[b].start })
	items := make([]any, 0, len(rows))
	for _, row := range rows {
		items = append(items, row.row)
	}
	return items
}

// reminderNote says when reminders cannot sound yet because mirroring to the
// system calendar is off. Clearing reminders needs no such note.
func reminderNote(conn *sql.DB, set bool) (string, error) {
	if !set {
		return "", nil
	}
	enabled, _, err := db.One(conn, func(scan func(...any) error) (string, error) {
		var value string
		err := scan(&value)
		return value, err
	}, "SELECT value FROM settings WHERE key = 'system_calendar_enabled'")
	if err != nil {
		return "", err
	}
	if enabled == "true" {
		return "", nil
	}
	return reminderSavedNote, nil
}

type eventRow struct {
	Kind      string  `json:"kind"`
	ID        int64   `json:"id"`
	Title     string  `json:"title"`
	Start     string  `json:"start"`
	End       string  `json:"end"`
	AllDay    bool    `json:"all_day"`
	Location  *string `json:"location"`
	Reminders []int   `json:"reminders_minutes_before,omitempty"`
}

type blockRow struct {
	Kind         string `json:"kind"`
	ID           int64  `json:"id"`
	Title        string `json:"title"`
	Start        string `json:"start"`
	End          string `json:"end"`
	Done         bool   `json:"done"`
	AssignmentID *int64 `json:"assignment_id"`
	Reminders    []int  `json:"reminders_minutes_before,omitempty"`
}

type listing struct {
	Items     []any `json:"items"`
	Truncated bool  `json:"truncated"`
}

// eventReminders maps each event id to the reminders its user set.
func eventReminders(conn *sql.DB) (map[int64]*string, error) {
	type stored struct {
		id       int64
		reminder string
	}
	rows, err := db.All(conn, func(scan func(...any) error) (s stored, err error) {
		err = scan(&s.id, &s.reminder)
		return s, err
	}, "SELECT id, reminders FROM events WHERE reminders IS NOT NULL")
	if err != nil {
		return nil, err
	}
	byID := map[int64]*string{}
	for i := range rows {
		byID[rows[i].id] = &rows[i].reminder
	}
	return byID, nil
}

func listEvents(conn *sql.DB, input map[string]any) (any, error) {
	from, to, err := timeRange(input)
	if err != nil {
		return nil, err
	}
	stored, err := eventReminders(conn)
	if err != nil {
		return nil, err
	}
	entries, err := schedule.ListEntries(conn, from, to)
	if err != nil {
		return nil, err
	}
	blocks, err := schedule.ListBlocks(conn, from, to)
	if err != nil {
		return nil, err
	}

	var rows []timedRow
	for _, entry := range entries {
		var builtin []int
		kind := "class"
		switch entry.Source {
		case "manual":
			kind = "event"
		case "exam":
			kind = "exam"
			builtin = schedule.ExamReminders
		}
		row := eventRow{
			Kind:      kind,
			ID:        entry.ID,
			Title:     entry.Title,
			Start:     clock.BeijingISO(entry.From),
			End:       clock.BeijingISO(entry.To),
			AllDay:    entry.AllDay,
			Location:  entry.Location,
			Reminders: schedule.EffectiveReminders(builtin, stored[entry.ID]),
		}
		rows = append(rows, timedRow{row.Start, row})
	}
	for _, block := range blocks {
		row := blockRow{
			Kind:         "study_block",
			ID:           block.ID,
			Title:        block.Title,
			Start:        clock.BeijingISO(block.From),
			End:          clock.BeijingISO(block.To),
			Done:         block.Done,
			AssignmentID: block.AssignmentID,
			Reminders:    schedule.EffectiveReminders(nil, block.Reminders),
		}
		rows = append(rows, timedRow{row.Start, row})
	}
	items := sortRows(rows)
	truncated := len(items) > maxRows
	if truncated {
		items = items[:maxRows]
	}
	return listing{Items: items, Truncated: truncated}, nil
}

type assignmentRow struct {
	ID          int64    `json:"id"`
	Course      *string  `json:"course"`
	Title       string   `json:"title"`
	Due         *string  `json:"due"`
	Status      string   `json:"status"`
	Reminders   []int    `json:"reminders_minutes_before,omitempty"`
	Description string   `json:"description,omitempty"`
	Attachments []string `json:"attachments,omitempty"`
}

func listAssignments(conn *sql.DB, input map[string]any) (any, error) {
	includeClosed := input["include_closed"] == true
	query := `SELECT id, course, title, due_at, status, description, attachments, reminders FROM assignments`
	if !includeClosed {
		query += " WHERE status = 'open'"
	}
	query += fmt.Sprintf(" ORDER BY status != 'open', due_at IS NULL, due_at, id LIMIT %d", maxRows)
	type storedAssignment struct {
		id          int64
		course      *string
		title       string
		dueAt       *string
		status      string
		description *string
		attachments *string
		reminders   *string
	}
	stored, err := db.All(conn, func(scan func(...any) error) (a storedAssignment, err error) {
		err = scan(&a.id, &a.course, &a.title, &a.dueAt, &a.status, &a.description, &a.attachments, &a.reminders)
		return a, err
	}, query)
	if err != nil {
		return nil, err
	}

	rows := []assignmentRow{}
	for _, a := range stored {
		row := assignmentRow{ID: a.id, Course: a.course, Title: a.title, Status: a.status}
		if a.dueAt != nil && *a.dueAt != "" {
			due, err := clock.Parse(*a.dueAt)
			if err != nil {
				return nil, err
			}
			formatted := clock.BeijingISO(due)
			row.Due = &formatted
			row.Reminders = schedule.EffectiveReminders(schedule.AssignmentReminders, a.reminders)
		}
		if a.description != nil && *a.description != "" {
			row.Description = *a.description
			if unitLen(row.Description) > descriptionForModel {
				row.Description = firstUnits(row.Description, descriptionForModel) + "…"
			}
		}
		if row.Attachments, err = schedule.ReadAttachments(a.attachments); err != nil {
			return nil, err
		}
		rows = append(rows, row)
	}
	return struct {
		Assignments []assignmentRow `json:"assignments"`
	}{rows}, nil
}

type freeSlot struct {
	Start   string `json:"start"`
	End     string `json:"end"`
	Minutes int    `json:"minutes"`
}

func findFreeSlots(conn *sql.DB, input map[string]any) (any, error) {
	from, to, err := timeRange(input)
	if err != nil {
		return nil, err
	}
	minutes := int64(defaultFreeMinutes)
	if _, present := input["min_minutes"]; present {
		if minutes, err = integer(input, "min_minutes"); err != nil {
			return nil, err
		}
	}
	if minutes < 5 || minutes > 600 {
		return nil, fault.Bad("min_minutes 必须在 5 到 600 之间")
	}

	entries, err := schedule.ListEntries(conn, from, to)
	if err != nil {
		return nil, err
	}
	blocks, err := schedule.ListBlocks(conn, from, to)
	if err != nil {
		return nil, err
	}
	// All-day entries (a sports day, a holiday marker) do not block time.
	busy := []schedule.Interval{}
	for _, entry := range entries {
		if !entry.AllDay {
			busy = append(busy, schedule.Interval{Start: entry.From, End: entry.To})
		}
	}
	for _, block := range blocks {
		if !block.Done {
			busy = append(busy, schedule.Interval{Start: block.From, End: block.To})
		}
	}

	slots := schedule.FreeSlots(busy, from, to, time.Duration(minutes)*time.Minute)
	list := make([]freeSlot, 0, len(slots))
	for _, slot := range slots {
		list = append(list, freeSlot{
			Start:   clock.BeijingISO(slot.Start),
			End:     clock.BeijingISO(slot.End),
			Minutes: schedule.Minutes(slot.Start, slot.End),
		})
	}
	truncated := len(list) > maxRows
	if truncated {
		list = list[:maxRows]
	}
	return struct {
		Slots     []freeSlot `json:"slots"`
		Truncated bool       `json:"truncated"`
	}{list, truncated}, nil
}

type createdEvent struct {
	CreatedEventID int64  `json:"created_event_id"`
	Note           string `json:"note,omitempty"`
}

func createEventTool(conn *sql.DB, input map[string]any) (any, error) {
	wanted, err := remindersOf(input, "reminders_minutes_before")
	if err != nil {
		return nil, err
	}
	in, err := schedule.ParseEventInput(map[string]any{
		"title":    input["title"],
		"startsAt": input["starts_at"],
		"endsAt":   input["ends_at"],
		"location": input["location"],
		"notes":    input["notes"],
	})
	if err != nil {
		return nil, err
	}
	var id int64
	err = db.Tx(conn, func(tx db.Q) (err error) {
		if id, err = schedule.CreateEvent(tx, in); err != nil {
			return err
		}
		_, err = schedule.SetReminders(tx, "event", id, wanted)
		return err
	})
	if err != nil {
		return nil, err
	}
	note, err := reminderNote(conn, len(wanted) > 0)
	return createdEvent{CreatedEventID: id, Note: note}, err
}

type plannedBlock struct {
	title        string
	startsAt     string
	endsAt       string
	minutes      int
	assignmentID *int64
	reminders    []int
}

func createStudyBlocks(conn *sql.DB, input map[string]any) (any, error) {
	list, ok := input["blocks"].([]any)
	if !ok || len(list) == 0 || len(list) > 30 {
		return nil, fault.Bad("blocks 必须是 1 到 30 个学习块")
	}
	// Every block is checked before any is written, so one bad block creates none.
	planned := make([]plannedBlock, 0, len(list))
	for index, item := range list {
		block, ok := item.(map[string]any)
		if !ok {
			return nil, fault.Bad("输入必须是一个对象")
		}
		start, err := instant(block, "starts_at")
		if err != nil {
			return nil, err
		}
		end, err := instant(block, "ends_at")
		if err != nil {
			return nil, err
		}
		if !end.After(start) {
			return nil, fault.Bad("第 %d 个学习块的结束时间必须晚于开始时间", index+1)
		}
		var assignmentID *int64
		if value, present := block["assignment_id"]; present && value != nil {
			id, err := integer(block, "assignment_id")
			if err != nil {
				return nil, err
			}
			n, err := db.Count(conn, "SELECT count(*) FROM assignments WHERE id = ?", id)
			if err != nil {
				return nil, err
			}
			if n == 0 {
				return nil, fault.Bad("作业 %d 不存在", id)
			}
			assignmentID = &id
		}
		title, err := requiredText(block, "title")
		if err != nil {
			return nil, err
		}
		reminders, err := remindersOf(block, "reminders_minutes_before")
		if err != nil {
			return nil, err
		}
		planned = append(planned, plannedBlock{
			title:        title,
			startsAt:     clock.BeijingISO(start),
			endsAt:       clock.BeijingISO(end),
			minutes:      schedule.Minutes(start, end),
			assignmentID: assignmentID,
			reminders:    reminders,
		})
	}

	ids := []int64{}
	anyReminders := false
	err := db.Tx(conn, func(tx db.Q) error {
		for _, block := range planned {
			id, err := db.Insert(tx, `INSERT INTO study_blocks (assignment_id, title, starts_at, ends_at, estimated_minutes)
				VALUES (?, ?, ?, ?, ?)`, block.assignmentID, block.title, block.startsAt, block.endsAt, block.minutes)
			if err != nil {
				return err
			}
			if _, err := schedule.SetReminders(tx, "study_block", id, block.reminders); err != nil {
				return err
			}
			ids = append(ids, id)
			anyReminders = anyReminders || len(block.reminders) > 0
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	note, err := reminderNote(conn, anyReminders)
	return struct {
		IDs  []int64 `json:"created_study_block_ids"`
		Note string  `json:"note,omitempty"`
	}{ids, note}, err
}

// reminderLabels names each kind of item in messages.
var reminderLabels = map[string]string{
	"event":       "日程",
	"assignment":  "作业",
	"study_block": "学习块",
}

func setRemindersTool(conn *sql.DB, input map[string]any) (any, error) {
	target, _ := input["target"].(string)
	label, known := reminderLabels[target]
	if !known {
		return nil, fault.Bad("target 必须是 event、assignment 或 study_block")
	}
	id, err := integer(input, "id")
	if err != nil {
		return nil, err
	}
	if _, present := input["minutes_before"]; !present {
		return nil, fault.Bad("需要 minutes_before")
	}
	wanted, err := remindersOf(input, "minutes_before")
	if err != nil {
		return nil, err
	}
	if target == "assignment" {
		due, found, err := db.One(conn, func(scan func(...any) error) (*string, error) {
			var value *string
			err := scan(&value)
			return value, err
		}, "SELECT due_at FROM assignments WHERE id = ?", id)
		if err != nil {
			return nil, err
		}
		if found && due == nil {
			return nil, fault.Bad("这项作业没有截止时间，无法设置提醒")
		}
	}
	set, err := schedule.SetReminders(conn, target, id, wanted)
	if err != nil {
		return nil, err
	}
	if !set {
		return nil, fault.Bad("%s %d 不存在", label, id)
	}
	note, err := reminderNote(conn, len(wanted) > 0)
	return struct {
		Target    string `json:"target"`
		ID        int64  `json:"id"`
		Reminders []int  `json:"reminders_minutes_before"`
		Note      string `json:"note,omitempty"`
	}{target, id, wanted, note}, err
}

func setStudyBlockDone(conn *sql.DB, input map[string]any) (any, error) {
	id, err := integer(input, "id")
	if err != nil {
		return nil, err
	}
	done, ok := input["done"].(bool)
	if !ok {
		return nil, fault.Bad("done 必须是布尔值")
	}
	changed, err := schedule.SetBlockDone(conn, id, done, time.Now())
	if err != nil {
		return nil, err
	}
	if !changed {
		return nil, fault.Bad("学习块 %d 不存在", id)
	}
	return struct {
		ID   int64 `json:"id"`
		Done bool  `json:"done"`
	}{id, done}, nil
}

func deleteStudyBlock(conn *sql.DB, input map[string]any) (any, error) {
	id, err := integer(input, "id")
	if err != nil {
		return nil, err
	}
	deleted, err := schedule.DeleteBlock(conn, id)
	if err != nil {
		return nil, err
	}
	if !deleted {
		return nil, fault.Bad("学习块 %d 不存在", id)
	}
	return struct {
		DeletedStudyBlockID int64 `json:"deleted_study_block_id"`
	}{id}, nil
}
