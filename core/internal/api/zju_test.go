package api

import (
	"net/http"
	"testing"

	"github.com/BurstWhite/studyPal/core/internal/db"
)

// These tests stop before anything would reach the university: they cover
// the account settings and the refusals that come before any sign-in.

func TestZJUAccountWithNothingSaved(t *testing.T) {
	f := newFixture(t)
	f.expect(f.do(http.MethodGet, "/api/zju/account", ""), http.StatusOK,
		`{"username":null,"lastSync":{"timetable":null,"exams":null,"assignments":null}}`)
}

func TestZJUAccountShowsTheLatestSyncs(t *testing.T) {
	f := newFixture(t)
	if err := db.SetSetting(f.conn, "zju_username", "3190000001"); err != nil {
		t.Fatal(err)
	}
	f.exec(`INSERT INTO sync_log (source, ok, message, item_count, started_at, finished_at) VALUES
		('zdbk', 0, '旧的失败', NULL, '2026-11-01T00:00:00.000Z', '2026-11-01T00:01:00.000Z'),
		('zdbk', 1, NULL, 12, '2026-11-02T00:00:00.000Z', '2026-11-02T00:01:00.000Z'),
		('courses', 1, '有 2 项的作业详情没有取到', 5, '2026-11-02T00:00:00.000Z', '2026-11-02T00:01:00.000Z')`)
	f.expect(f.do(http.MethodGet, "/api/zju/account", ""), http.StatusOK,
		`{"username":"3190000001","lastSync":{`+
			`"timetable":{"ok":true,"message":null,"itemCount":12,"finishedAt":"2026-11-02T00:01:00.000Z"},`+
			`"exams":null,`+
			`"assignments":{"ok":true,"message":"有 2 项的作业详情没有取到","itemCount":5,"finishedAt":"2026-11-02T00:01:00.000Z"}}}`)
}

func TestZJUAccountNeedsUsernameAndPassword(t *testing.T) {
	f := newFixture(t)
	for _, body := range []string{``, `{}`, `not json`, `[]`, `{"username":"  ","password":"x"}`, `{"username":"1","password":""}`, `{"username":"1"}`} {
		f.expectError(f.do(http.MethodPut, "/api/zju/account", body), http.StatusBadRequest, "请填写学号和密码")
	}
}

func TestZJUAccountRemoval(t *testing.T) {
	f := newFixture(t)
	if err := db.SetSetting(f.conn, "zju_username", "3190000001"); err != nil {
		t.Fatal(err)
	}
	f.host.secrets["zju-password"] = "secret"
	f.expect(f.do(http.MethodDelete, "/api/zju/account", ""), http.StatusOK,
		`{"username":null,"lastSync":{"timetable":null,"exams":null,"assignments":null}}`)
	if _, found := f.host.secrets["zju-password"]; found {
		t.Fatal("the password was left in the keychain")
	}
}

func TestSyncNeedsASavedAccount(t *testing.T) {
	f := newFixture(t)
	f.expectError(f.do(http.MethodPost, "/api/zju/sync", ""), http.StatusBadRequest, "还没有保存浙大账号")
	// A username without a password in the keychain is no account either.
	if err := db.SetSetting(f.conn, "zju_username", "3190000001"); err != nil {
		t.Fatal(err)
	}
	f.expectError(f.do(http.MethodPost, "/api/zju/sync", `{"captcha":"1234"}`), http.StatusBadRequest, "还没有保存浙大账号")
	if f.host.calls() != 0 {
		t.Fatal("a failed sync must not change the system calendar")
	}
}
