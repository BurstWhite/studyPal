package api

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

const sampleEvent = `{"title":" 组会 ","startsAt":"2026-11-10T14:00:00+08:00","endsAt":"2026-11-10T15:00:00+08:00"}`

func TestEventsCreateListUpdateDelete(t *testing.T) {
	f := newFixture(t)
	weekly := `{"title":"组会","startsAt":"2026-11-10T14:00:00+08:00","endsAt":"2026-11-10T15:00:00+08:00","rrule":"FREQ=WEEKLY"}`
	f.expect(f.do(http.MethodPost, "/api/events", weekly), http.StatusCreated, `{"id":1}`)

	list := f.do(http.MethodGet, "/api/events?from=2026-11-09T00:00:00%2B08:00&to=2026-11-23T00:00:00%2B08:00", "")
	f.expect(list, http.StatusOK, `[{"id":1,"source":"manual","title":"组会","location":null,"notes":null,`+
		`"start":"2026-11-10T06:00:00.000Z","end":"2026-11-10T07:00:00.000Z","allDay":false,`+
		`"series":{"startsAt":"2026-11-10T14:00:00+08:00","endsAt":"2026-11-10T15:00:00+08:00","rrule":"FREQ=WEEKLY"}},`+
		`{"id":1,"source":"manual","title":"组会","location":null,"notes":null,`+
		`"start":"2026-11-17T06:00:00.000Z","end":"2026-11-17T07:00:00.000Z","allDay":false,`+
		`"series":{"startsAt":"2026-11-10T14:00:00+08:00","endsAt":"2026-11-10T15:00:00+08:00","rrule":"FREQ=WEEKLY"}}]`)

	f.expect(f.do(http.MethodPut, "/api/events/1", `{"title":"周会","startsAt":"2026-11-10T14:00:00+08:00","endsAt":"2026-11-10T15:00:00+08:00"}`),
		http.StatusOK, `{"ok":true}`)
	f.expect(f.do(http.MethodGet, "/api/events?from=2026-11-09T00:00:00%2B08:00&to=2026-11-23T00:00:00%2B08:00", ""),
		http.StatusOK, `[{"id":1,"source":"manual","title":"周会","location":null,"notes":null,`+
			`"start":"2026-11-10T06:00:00.000Z","end":"2026-11-10T07:00:00.000Z","allDay":false,`+
			`"series":{"startsAt":"2026-11-10T14:00:00+08:00","endsAt":"2026-11-10T15:00:00+08:00","rrule":null}}]`)

	f.expect(f.do(http.MethodDelete, "/api/events/1", ""), http.StatusOK, `{"ok":true}`)
	f.expectError(f.do(http.MethodDelete, "/api/events/1", ""), http.StatusNotFound, "日程不存在")
	f.expectError(f.do(http.MethodPut, "/api/events/1", sampleEvent), http.StatusNotFound, "日程不存在")
}

func TestEventBodiesAreValidatedInTheOldWords(t *testing.T) {
	f := newFixture(t)
	cases := []struct {
		name, body, message string
	}{
		{"not JSON", "{", "请求内容不是有效的 JSON"},
		{"null", "null", "请求内容必须是 JSON 对象"},
		{"a string", `"组会"`, "请求内容必须是 JSON 对象"},
		{"an array has no fields", "[]", "标题不能为空"},
		{"blank title", `{"title":" ","startsAt":"2026-11-10T14:00:00+08:00","endsAt":"2026-11-10T15:00:00+08:00"}`, "标题不能为空"},
		{"title not text", `{"title":3,"startsAt":"2026-11-10T14:00:00+08:00","endsAt":"2026-11-10T15:00:00+08:00"}`, "title 必须是文本"},
		{"start without offset", `{"title":"a","startsAt":"2026-11-10 14:00","endsAt":"2026-11-10T15:00:00+08:00"}`, "startsAt 必须是带时区的 ISO 8601 时间"},
		{"end without offset", `{"title":"a","startsAt":"2026-11-10T14:00:00+08:00","endsAt":"2026-11-10T15:00:00"}`, "endsAt 必须是带时区的 ISO 8601 时间"},
		{"end before start", `{"title":"a","startsAt":"2026-11-10T15:00:00+08:00","endsAt":"2026-11-10T14:00:00+08:00"}`, "结束时间必须晚于开始时间"},
		{"location not text", `{"title":"a","startsAt":"2026-11-10T14:00:00+08:00","endsAt":"2026-11-10T15:00:00+08:00","location":[]}`, "location 必须是文本"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f.expectError(f.do(http.MethodPost, "/api/events", c.body), http.StatusBadRequest, c.message)
		})
	}
	bad := f.do(http.MethodPost, "/api/events", `{"title":"a","startsAt":"2026-11-10T14:00:00+08:00","endsAt":"2026-11-10T15:00:00+08:00","rrule":"FREQ=YEARLY"}`)
	if bad.Code != http.StatusBadRequest || !strings.HasPrefix(bad.Body.String(), `{"error":"重复规则无效：`) {
		t.Fatalf("unsupported rule: %d %s", bad.Code, bad.Body)
	}
}

func TestEventIdsAndRange(t *testing.T) {
	f := newFixture(t)
	f.expectError(f.do(http.MethodPut, "/api/events/abc", sampleEvent), http.StatusBadRequest, "无效的日程编号")
	f.expectError(f.do(http.MethodDelete, "/api/events/1.5", ""), http.StatusBadRequest, "无效的日程编号")
	f.expectError(f.do(http.MethodDelete, "/api/events/-1", ""), http.StatusBadRequest, "无效的日程编号")
	// A number too large for an id is still a number: nothing has it.
	f.expectError(f.do(http.MethodDelete, "/api/events/99999999999999999999999", ""), http.StatusNotFound, "日程不存在")

	f.expectError(f.do(http.MethodGet, "/api/events", ""), http.StatusBadRequest, "需要 from 和 to 两个时间参数")
	f.expectError(f.do(http.MethodGet, "/api/events?from=nope&to=2026-11-10", ""), http.StatusBadRequest, "需要 from 和 to 两个时间参数")
	f.expectError(f.do(http.MethodGet, "/api/events?from=2026-11-10T00:00:00Z&to=2026-11-10T00:00:00Z", ""),
		http.StatusBadRequest, "时间范围必须在 0 到 400 天之间")
	f.expectError(f.do(http.MethodGet, "/api/events?from=2026-01-01T00:00:00Z&to=2027-03-01T00:00:00Z", ""),
		http.StatusBadRequest, "时间范围必须在 0 到 400 天之间")
}

func TestSyncedEventsAreReadOnly(t *testing.T) {
	f := newFixture(t)
	f.exec(`INSERT INTO events (id, source, source_id, title, starts_at, ends_at)
		VALUES (7, 'zdbk', 'x', '课', '2026-11-10T08:00:00+08:00', '2026-11-10T09:00:00+08:00')`)
	f.expectError(f.do(http.MethodPut, "/api/events/7", sampleEvent), http.StatusConflict, "同步来的日程不能在这里修改")
	f.expectError(f.do(http.MethodDelete, "/api/events/7", ""), http.StatusConflict, "同步来的日程不能在这里修改")
}

func TestEventClearing(t *testing.T) {
	f := newFixture(t)
	f.exec(`INSERT INTO events (source, source_id, title, starts_at, ends_at) VALUES
		('manual', NULL, '组会', '2026-11-10T14:00:00+08:00', '2026-11-10T15:00:00+08:00'),
		('manual', NULL, '跑步', '2026-11-11T07:00:00+08:00', '2026-11-11T08:00:00+08:00'),
		('zdbk', 'a', '数据结构', '2026-11-09T08:00:00+08:00', '2026-11-09T09:35:00+08:00')`)
	f.expect(f.do(http.MethodGet, "/api/events/clear", ""), http.StatusOK, `{"manual":2,"synced":1,"all":3}`)

	f.expectError(f.do(http.MethodPost, "/api/events/clear", `{"scope":"some"}`), http.StatusBadRequest,
		"scope 必须是 manual、synced 或 all")
	f.expectError(f.do(http.MethodPost, "/api/events/clear", "not json"), http.StatusBadRequest,
		"scope 必须是 manual、synced 或 all")
	f.expect(f.do(http.MethodPost, "/api/events/clear", `{"scope":"synced"}`), http.StatusOK, `{"deleted":1}`)
	f.expect(f.do(http.MethodPost, "/api/events/clear", `{"scope":"all"}`), http.StatusOK, `{"deleted":2}`)
	f.expect(f.do(http.MethodPost, "/api/events/clear", `{"scope":"all"}`), http.StatusOK, `{"deleted":0}`)
}

func TestEventRouteMethodsAndPaths(t *testing.T) {
	f := newFixture(t)
	f.expectError(f.do(http.MethodPut, "/api/events/clear", ""), http.StatusMethodNotAllowed, "method not allowed")
	f.expectError(f.do(http.MethodGet, "/api/events/", ""), http.StatusNotFound, "not found")
}

func TestSystemCalendar(t *testing.T) {
	f := newFixture(t)
	f.expect(f.do(http.MethodGet, "/api/system-calendar", ""), http.StatusOK,
		`{"enabled":false,"hasCalendar":false,"last":null}`)
	f.expectError(f.do(http.MethodPut, "/api/system-calendar", `{"enabled":"yes"}`), http.StatusBadRequest, "需要 enabled 字段")

	f.exec(`INSERT INTO events (title, starts_at, ends_at) VALUES ('组会', '2026-11-10T14:00:00+08:00', '2026-11-10T15:00:00+08:00')`)
	enable := f.do(http.MethodPut, "/api/system-calendar", `{"enabled":true}`)
	if enable.Code != http.StatusOK || !strings.HasPrefix(enable.Body.String(), `{"enabled":true,"hasCalendar":true,"last":{"ok":true,"total":1,"written":1,"removed":0,"at":`) {
		t.Fatalf("enable: %d %s", enable.Code, enable.Body)
	}
	if f.host.calls() != 1 {
		t.Fatalf("switching on should push once, pushed %d times", f.host.calls())
	}

	push := f.do(http.MethodPost, "/api/system-calendar/push", "")
	if push.Code != http.StatusOK || !strings.HasPrefix(push.Body.String(), `{"enabled":true,"hasCalendar":true,"last":{"ok":true,"total":1,"written":0,"removed":0,"at":`) {
		t.Fatalf("push: %d %s", push.Code, push.Body)
	}

	f.expect(f.do(http.MethodPost, "/api/system-calendar/clear", ""), http.StatusOK,
		`{"enabled":false,"hasCalendar":false,"last":null}`)
}

func TestSystemCalendarClearFailureIsAServerError(t *testing.T) {
	f := newFixture(t)
	f.exec(`INSERT INTO settings (key, value) VALUES ('system_calendar_id', '"cal-1"')`)
	f.host.denied = true
	f.expectError(f.do(http.MethodPost, "/api/system-calendar/clear", ""), http.StatusInternalServerError,
		"没有日历访问权限。请在系统设置的「隐私与安全性 → 日历」里允许 studyPal 完全访问。")
}

func TestChangesAreMirroredWhenSwitchedOn(t *testing.T) {
	f := newFixture(t)
	f.expect(f.do(http.MethodPost, "/api/events", sampleEvent), http.StatusCreated, `{"id":1}`)
	if f.host.calls() != 0 {
		t.Fatal("nothing should be pushed while mirroring is off")
	}
	enable := f.do(http.MethodPut, "/api/system-calendar", `{"enabled":true}`)
	if enable.Code != http.StatusOK {
		t.Fatalf("enable: %d %s", enable.Code, enable.Body)
	}
	before := f.host.calls()

	f.expect(f.do(http.MethodPost, "/api/events", strings.Replace(sampleEvent, "组会", "讲座", 1)), http.StatusCreated, `{"id":2}`)
	// A change is pushed shortly after it is made, so wait for that push.
	deadline := time.Now().Add(5 * time.Second)
	for f.host.calls() == before {
		if time.Now().After(deadline) {
			t.Fatal("the change was not pushed")
		}
		time.Sleep(20 * time.Millisecond)
	}
}
