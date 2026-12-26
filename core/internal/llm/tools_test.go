package llm

import (
	"database/sql"
	"encoding/json"
	"testing"
)

// callTool runs a tool on JSON input. The run is an error result or decodes
// to the tool's JSON object.
func callTool(t *testing.T, conn *sql.DB, name, input string) (toolRun, map[string]any) {
	t.Helper()
	run, err := runTool(conn, name, json.RawMessage(input))
	if err != nil {
		t.Fatalf("%s returned a database error: %v", name, err)
	}
	var decoded map[string]any
	if !run.isError {
		if err := json.Unmarshal([]byte(run.content), &decoded); err != nil {
			t.Fatalf("%s returned invalid JSON %q: %v", name, run.content, err)
		}
	}
	return run, decoded
}

func TestToolDefinitions(t *testing.T) {
	if len(tools) != 8 || len(handlers) != 8 {
		t.Fatalf("got %d tools and %d handlers, want 8 of each", len(tools), len(handlers))
	}
	writes := map[string]bool{
		"create_event": true, "create_study_blocks": true, "set_reminders": true,
		"set_study_block_done": true, "delete_study_block": true,
	}
	for _, tool := range tools {
		var schema map[string]any
		if err := json.Unmarshal(tool.InputSchema, &schema); err != nil {
			t.Fatalf("%s has an invalid schema: %v", tool.Name, err)
		}
		if schema["type"] != "object" || schema["additionalProperties"] != false {
			t.Errorf("%s must be an object schema that forbids extra fields", tool.Name)
		}
		if _, known := handlers[tool.Name]; !known {
			t.Errorf("%s has no handler", tool.Name)
		}
		if tool.Write != writes[tool.Name] {
			t.Errorf("%s write = %v, want %v", tool.Name, tool.Write, writes[tool.Name])
		}
	}
	if systemPrompt == "" {
		t.Error("system prompt is not embedded")
	}
}

func TestListEventsReadsBeijingTime(t *testing.T) {
	run, got := callTool(t, seededDB(t), "list_events", `{"from":"2026-11-10T00:00:00+08:00","to":"2026-11-11T00:00:00+08:00"}`)
	if run.isError {
		t.Fatalf("unexpected error: %s", run.content)
	}
	items := got["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("got %d items, want 2: %s", len(items), run.content)
	}
	first := items[0].(map[string]any)
	if first["kind"] != "class" || first["title"] != "数据结构" || first["start"] != "2026-11-10T08:00:00+08:00" {
		t.Errorf("first item = %v", first)
	}
	if second := items[1].(map[string]any); second["kind"] != "event" || second["title"] != "组会" {
		t.Errorf("second item = %v", second)
	}
}

func TestRangeErrorsAreForTheModel(t *testing.T) {
	conn := seededDB(t)
	cases := map[string]struct{ input, message string }{
		"no zone":      {`{"from":"2026-11-10T00:00:00","to":"2026-11-11T00:00:00+08:00"}`, "from 必须是带时区的 ISO 8601 时间"},
		"backwards":    {`{"from":"2026-11-11T00:00:00+08:00","to":"2026-11-10T00:00:00+08:00"}`, "to 必须晚于 from"},
		"too long":     {`{"from":"2026-01-01T00:00:00+08:00","to":"2026-12-31T00:00:00+08:00"}`, "时间范围不能超过 62 天"},
		"not a string": {`{"from":5,"to":"2026-11-11T00:00:00+08:00"}`, "from 必须是带时区的 ISO 8601 时间"},
	}
	for name, c := range cases {
		run, _ := callTool(t, conn, "list_events", c.input)
		if !run.isError || run.content != c.message {
			t.Errorf("%s: got %+v, want error %q", name, run, c.message)
		}
	}
}

func TestBadToolCallsComeBackAsErrors(t *testing.T) {
	conn := seededDB(t)
	run, err := runTool(conn, "no_such_tool", json.RawMessage(`{}`))
	if err != nil || !run.isError || run.content != "没有名为 no_such_tool 的工具" {
		t.Errorf("unknown tool: %+v, %v", run, err)
	}
	run, err = runTool(conn, "list_events", json.RawMessage(`[1,2]`))
	if err != nil || !run.isError || run.content != "输入必须是一个对象" {
		t.Errorf("array input: %+v, %v", run, err)
	}
	run, _ = callTool(t, conn, "find_free_slots", `{"from":"2026-11-10T00:00:00+08:00","to":"2026-11-11T00:00:00+08:00","min_minutes":2}`)
	if !run.isError || run.content != "min_minutes 必须在 5 到 600 之间" {
		t.Errorf("min_minutes: %+v", run)
	}
}

func TestFreeSlotsSkipBusyTime(t *testing.T) {
	run, got := callTool(t, seededDB(t), "find_free_slots", `{"from":"2026-11-10T08:00:00+08:00","to":"2026-11-10T16:00:00+08:00","min_minutes":30}`)
	if run.isError {
		t.Fatalf("unexpected error: %s", run.content)
	}
	slots := got["slots"].([]any)
	if len(slots) == 0 {
		t.Fatalf("expected free time between the class and the meeting: %s", run.content)
	}
	for _, slot := range slots {
		if start := slot.(map[string]any)["start"]; start == "2026-11-10T08:00:00+08:00" {
			t.Errorf("a class is busy at 08:00, but a slot starts there")
		}
	}
}

func TestStudyBlocksAreAllOrNothing(t *testing.T) {
	conn := seededDB(t)
	bad := `{"blocks":[
		{"title":"复习","starts_at":"2026-11-10T19:00:00+08:00","ends_at":"2026-11-10T20:00:00+08:00"},
		{"title":"坏的","starts_at":"2026-11-10T21:00:00+08:00","ends_at":"2026-11-10T20:00:00+08:00"}]}`
	run, _ := callTool(t, conn, "create_study_blocks", bad)
	if !run.isError || run.content != "第 2 个学习块的结束时间必须晚于开始时间" {
		t.Fatalf("got %+v", run)
	}
	var n int64
	if err := conn.QueryRow("SELECT count(*) FROM study_blocks").Scan(&n); err != nil || n != 0 {
		t.Fatalf("%d blocks were created by a call with a bad block (err %v)", n, err)
	}

	good := `{"blocks":[{"title":"复习","assignment_id":1,"starts_at":"2026-11-10T19:00:00+08:00","ends_at":"2026-11-10T20:00:00+08:00","reminders_minutes_before":[10]}]}`
	run, got := callTool(t, conn, "create_study_blocks", good)
	if run.isError || !run.changed {
		t.Fatalf("got %+v", run)
	}
	if ids := got["created_study_block_ids"].([]any); len(ids) != 1 {
		t.Fatalf("ids = %v", ids)
	}
	if got["note"] == nil {
		t.Error("expected a note: reminders are set but the system calendar is off")
	}
}

func TestSetRemindersRules(t *testing.T) {
	conn := seededDB(t)
	if _, err := conn.Exec(`UPDATE assignments SET due_at = NULL WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	cases := map[string]string{
		"bad target":    `{"target":"course","id":1,"minutes_before":[10]}`,
		"no minutes":    `{"target":"event","id":1}`,
		"missing event": `{"target":"event","id":99,"minutes_before":[10]}`,
		"no due date":   `{"target":"assignment","id":1,"minutes_before":[10]}`,
	}
	for name, input := range cases {
		if run, _ := callTool(t, conn, "set_reminders", input); !run.isError {
			t.Errorf("%s: expected an error, got %s", name, run.content)
		}
	}
}
