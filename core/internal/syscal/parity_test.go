package syscal

import (
	"database/sql"
	"testing"

	"github.com/BurstWhite/studyPal/core/internal/db"
	"github.com/BurstWhite/studyPal/core/internal/jsonx"
)

// The expected JSON and hashes were produced by the TypeScript version: the
// same rows loaded into its test database, then buildItems (calendar/system.ts)
// and sha1Hex(JSON.stringify(item)) (bytes.ts). The changed hash of a system
// calendar event would rewrite it after the upgrade, so these must not change.

// parityRows is loaded into a fresh database before BuildItems runs.
const parityRows = `INSERT INTO events (id, source, source_id, title, location, notes, starts_at, ends_at, all_day, rrule, reminders) VALUES
  (1, 'manual', NULL, '组会', '东1-101', NULL, '2026-11-10T14:00:00+08:00', '2026-11-10T15:00:00+08:00', 0, NULL, NULL),
  (2, 'manual', NULL, '答疑 & <Q> "x"', '西2', 'a&b <c> "d" \ e', '2026-11-10T14:00:00+08:00', '2026-11-10T15:00:00+08:00', 0, 'FREQ=WEEKLY;INTERVAL=2;UNTIL=20261231T155959Z', '[30, 1440]'),
  (3, 'manual', NULL, '🎉 生日 😀', NULL, '', '2026-11-12T00:00:00+08:00', '2026-11-14T00:00:00+08:00', 1, 'FREQ=DAILY;COUNT=3', '[]'),
  (4, 'zdbk', '2026-2027-1|数据结构|2026-11-09|6', '数据结构', '紫金港东1-101', '教师：张三', '2026-11-09T13:25:00+08:00', '2026-11-09T15:50:00+08:00', 0, NULL, NULL),
  (5, 'exam', 'x|final', '期末考试：数据结构', '西1-202', '座位号：23', '2027-01-12T08:00:00+08:00', '2027-01-12T10:00:00+08:00', 0, NULL, '[120]'),
  (6, 'manual', NULL, '控制字符 ' || char(1) || char(8) || char(12) || char(9) || char(31) || ' 结束', NULL, NULL, '2026-11-10T06:00:00.500Z', '2026-11-10T07:00:00Z', 0, 'RRULE:FREQ=DAILY;UNTIL=20261115', NULL),
  (7, 'manual', NULL, '每周 三', NULL, NULL, '2026-11-11T09:00:00+08:00', '2026-11-11T10:00:00+08:00', 0, 'FREQ=WEEKLY;COUNT=5', '[60]');
INSERT INTO assignments (id, source, source_id, course, title, due_at, status, url, reminders) VALUES
  (1, 'courses', '1', '数据结构', '实验三', '2026-11-20T23:59:00+08:00', 'open', 'https://courses.zju.edu.cn/course/778/learning-activity#/1', NULL),
  (2, 'courses', '2', NULL, '读论文 <重要>', '2026-11-21T15:59:00Z', 'open', NULL, '[120, 10]'),
  (3, 'courses', '3', '大学物理', '已完成', '2026-11-22T15:59:00Z', 'done', NULL, NULL),
  (4, 'manual', NULL, '大学物理', '作业 & 习题', '2026-11-22T10:00:00.250+08:00', 'open', NULL, NULL);
INSERT INTO study_blocks (id, assignment_id, title, starts_at, ends_at, estimated_minutes, done, reminders) VALUES
  (1, 1, '写实验三', '2026-11-18T19:00:00+08:00', '2026-11-18T21:00:00+08:00', 120, 0, '[15]'),
  (2, 1, '已完成的块', '2026-11-17T19:00:00+08:00', '2026-11-17T21:00:00+08:00', 120, 1, NULL),
  (3, NULL, '复习 "x"', '2026-11-19T10:00:00Z', '2026-11-19T10:30:00Z', 30, 0, NULL);
`

// tsCalendarItems lists, in BuildItems order, each item's key, the JSON the
// TypeScript version produced for it, and that JSON's SHA-1.
var tsCalendarItems = []struct{ key, json, hash string }{
	{"event-1", `{"key":"event-1","title":"组会","start":"2026-11-10T06:00:00Z","end":"2026-11-10T07:00:00Z","allDay":false,"location":"东1-101","notes":null,"url":null,"alarms":[],"rule":null}`, "65453a7233d280031a0bf406c937d381d1f78a74"},
	{"event-2", `{"key":"event-2","title":"答疑 & <Q> \"x\"","start":"2026-11-10T06:00:00Z","end":"2026-11-10T07:00:00Z","allDay":false,"location":"西2","notes":"a&b <c> \"d\" \\ e","url":null,"alarms":[1440,30],"rule":{"freq":"WEEKLY","interval":2,"until":"2026-12-31T15:59:59Z"}}`, "4130761b9bd3ca79ec70941d5bb36a00e25ef98c"},
	{"event-3", `{"key":"event-3","title":"🎉 生日 😀","start":"2026-11-12","end":"2026-11-14","allDay":true,"location":null,"notes":"","url":null,"alarms":[],"rule":{"freq":"DAILY","interval":1,"count":3}}`, "0e82416f433cfd0369b51fa355ed82d85f956365"},
	{"zdbk:2026-2027-1|数据结构|2026-11-09|6", `{"key":"zdbk:2026-2027-1|数据结构|2026-11-09|6","title":"数据结构","start":"2026-11-09T05:25:00Z","end":"2026-11-09T07:50:00Z","allDay":false,"location":"紫金港东1-101","notes":"教师：张三","url":null,"alarms":[],"rule":null}`, "f880b0737c34661dfc07296f2c6685fdbbc95ce0"},
	{"exam:x|final", `{"key":"exam:x|final","title":"期末考试：数据结构","start":"2027-01-12T00:00:00Z","end":"2027-01-12T02:00:00Z","allDay":false,"location":"西1-202","notes":"座位号：23","url":null,"alarms":[10080,1440,120],"rule":null}`, "1dbd1d0cf3881ec7083c66a406d107a911cecd63"},
	{"event-6", `{"key":"event-6","title":"控制字符 \u0001\b\f\t\u001f 结束","start":"2026-11-10T06:00:00Z","end":"2026-11-10T07:00:00Z","allDay":false,"location":null,"notes":null,"url":null,"alarms":[],"rule":{"freq":"DAILY","interval":1,"until":"2026-11-15T23:59:59Z"}}`, "561998b4600033994b1178cf53d93d5e93776f76"},
	{"event-7", `{"key":"event-7","title":"每周 三","start":"2026-11-11T01:00:00Z","end":"2026-11-11T02:00:00Z","allDay":false,"location":null,"notes":null,"url":null,"alarms":[60],"rule":{"freq":"WEEKLY","interval":1,"count":5}}`, "ce8e2a84cb2f91ba896c02d9dab3687c72368881"},
	{"assignment-1", `{"key":"assignment-1","title":"截止：实验三","start":"2026-11-20T15:29:00Z","end":"2026-11-20T15:59:00Z","allDay":false,"location":null,"notes":"数据结构","url":"https://courses.zju.edu.cn/course/778/learning-activity#/1","alarms":[2850,1410],"rule":null}`, "3141e355fd031f262d82170988cb2d8433a8c954"},
	{"assignment-2", `{"key":"assignment-2","title":"截止：读论文 <重要>","start":"2026-11-21T15:29:00Z","end":"2026-11-21T15:59:00Z","allDay":false,"location":null,"notes":null,"url":null,"alarms":[2850,1410,90,-20],"rule":null}`, "accde5e44267ddab421682f8596f06bdc87f89d0"},
	{"assignment-4", `{"key":"assignment-4","title":"截止：作业 & 习题","start":"2026-11-22T01:30:00Z","end":"2026-11-22T02:00:00Z","allDay":false,"location":null,"notes":"大学物理","url":null,"alarms":[2850,1410],"rule":null}`, "82fb3fa09f321650683f54040776d18d8b80e3b0"},
	{"block-1", `{"key":"block-1","title":"写实验三","start":"2026-11-18T11:00:00Z","end":"2026-11-18T13:00:00Z","allDay":false,"location":null,"notes":null,"url":null,"alarms":[15],"rule":null}`, "e82226db52e9978689eaea104a862c3c7d97e16e"},
	{"block-3", `{"key":"block-3","title":"复习 \"x\"","start":"2026-11-19T10:00:00Z","end":"2026-11-19T10:30:00Z","allDay":false,"location":null,"notes":null,"url":null,"alarms":[],"rule":null}`, "aac7cc6244de21a96afddc4d9a9e49129d191a95"},
}

func TestBuildItemsEncodesEveryItemAsTheTypeScriptVersionDid(t *testing.T) {
	conn := loadRows(t, parityRows)
	items, err := BuildItems(conn)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != len(tsCalendarItems) {
		t.Fatalf("items = %d, want %d", len(items), len(tsCalendarItems))
	}
	for i, want := range tsCalendarItems {
		if items[i].Key != want.key {
			t.Errorf("item %d key = %s, want %s", i, items[i].Key, want.key)
		}
		if got := jsonx.String(items[i]); got != want.json {
			t.Errorf("%s JSON =\n%s\nwant\n%s", want.key, got, want.json)
		}
		if got := hash(items[i]); got != want.hash {
			t.Errorf("%s hash = %s, want %s", want.key, got, want.hash)
		}
	}
}

// parityTitleRow holds a title with U+2028, which JSON.stringify writes raw.
const parityTitleRow = `INSERT INTO events (id, source, source_id, title, starts_at, ends_at, all_day) VALUES
  (1, 'manual', NULL, '第一行' || char(8232) || '第二行', '2026-11-10T14:00:00+08:00', '2026-11-10T15:00:00+08:00', 0);
`

func TestTitleWithLineSeparatorHashesAsTheTypeScriptVersionDid(t *testing.T) {
	conn := loadRows(t, parityTitleRow)
	items, err := BuildItems(conn)
	if err != nil {
		t.Fatal(err)
	}
	want := []struct{ key, json, hash string }{
		{"event-1", `{"key":"event-1","title":"第一行 第二行","start":"2026-11-10T06:00:00Z","end":"2026-11-10T07:00:00Z","allDay":false,"location":null,"notes":null,"url":null,"alarms":[],"rule":null}`, "08aa858e43ce05c645fbf1a73ec3bf8edd176a87"},
	}
	for i := range want {
		if got := jsonx.String(items[i]); got != want[i].json {
			t.Errorf("JSON = %q, want %q", got, want[i].json)
		}
		if got := hash(items[i]); got != want[i].hash {
			t.Errorf("hash = %s, want %s", got, want[i].hash)
		}
	}
}

// loadRows opens a migrated database holding the given rows.
func loadRows(t *testing.T, rows string) *sql.DB {
	t.Helper()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	if _, err := conn.Exec(rows); err != nil {
		t.Fatal(err)
	}
	return conn
}
