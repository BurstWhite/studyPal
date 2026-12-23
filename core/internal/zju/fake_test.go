package zju

import (
	"crypto/rand"
	"crypto/rsa"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/BurstWhite/studyPal/core/internal/db"
)

// calendarJSON is the published calendar of the 2026-2027 autumn-winter term.
const calendarJSON = `{
  "sessionTime": [["00:00","00:00"],["08:00","08:45"],["08:50","09:35"],["10:00","10:45"],["10:50","11:35"],
    ["11:40","12:25"],["13:25","14:10"],["14:15","15:00"],["15:05","15:50"],["16:15","17:00"],["17:05","17:50"],
    ["18:50","19:35"],["19:40","20:25"],["20:30","21:15"],["21:20","22:05"],["22:10","22:55"]],
  "startEnd": ["20260914", "20261108", "20261109", "20270103"],
  "holiday": {"20260925": "中秋节", "20261001": "国庆节", "20261005": "国庆节"},
  "dummy": {"20260926": "中秋节"},
  "exchange": {
    "2026100620260920": "国庆节",
    "2026100720261010": "国庆节",
    "2026100220261017": "国庆节",
    "2026123120270104": "学生节"
  }
}`

// fakeZJU stands in for the ZJU sites: unified login, the academic system
// behind a service ticket, 学在浙大 behind a redirect chain with a meta
// refresh, and the term calendar. It is an http.RoundTripper, so no network
// is used.
type fakeZJU struct {
	t        *testing.T
	key      *rsa.PrivateKey
	password string
	// captcha, when set, must be sent back for the timetable to answer.
	captcha string
	todos   []any
	// dropWinter makes the second quarter of the timetable empty.
	dropWinter bool
	// brokenActivities are activity ids whose detail request fails.
	brokenActivities map[string]bool
	// examsDown and todosDown make those requests fail with HTTP 500.
	examsDown, todosDown bool

	timetableCalls int
	loginAttempts  int
	activityCalls  []string
}

func newFakeZJU(t *testing.T, password string, todos []any) *fakeZJU {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		t.Fatal(err)
	}
	return &fakeZJU{t: t, key: key, password: password, todos: todos, brokenActivities: map[string]bool{}}
}

func (f *fakeZJU) decrypt(cipher string) string {
	value, ok := new(big.Int).SetString(cipher, 16)
	if !ok {
		return ""
	}
	return string(new(big.Int).Exp(value, f.key.D, f.key.N).Bytes())
}

// fakeRecord is one kbList entry as the academic system sends it.
func fakeRecord(overrides map[string]any) map[string]any {
	record := map[string]any{
		"kcb":  "数据结构<br>秋冬{第1-8周|2节/周}<br>张三<br>紫金港东1-101zwf",
		"sfqd": "1", "xqj": "1", "djj": "1", "skcd": "2", "dsz": "2", "xxq": "秋冬",
	}
	for key, value := range overrides {
		record[key] = value
	}
	return record
}

func reply(req *http.Request, status int, contentType, body string, setCookies ...string) *http.Response {
	header := http.Header{}
	header.Set("Content-Type", contentType)
	for _, cookie := range setCookies {
		header.Add("Set-Cookie", cookie)
	}
	return &http.Response{
		StatusCode: status, Status: fmt.Sprint(status), Header: header,
		Body: io.NopCloser(strings.NewReader(body)), Request: req,
	}
}

func htmlReply(req *http.Request, body string, setCookies ...string) *http.Response {
	return reply(req, http.StatusOK, "text/html", body, setCookies...)
}

func jsonReply(req *http.Request, value any) *http.Response {
	data, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return reply(req, http.StatusOK, "application/json", string(data))
}

func redirectReply(req *http.Request, location string, setCookies ...string) *http.Response {
	response := reply(req, http.StatusFound, "text/html", "", setCookies...)
	response.Header.Set("Location", location)
	return response
}

func (f *fakeZJU) RoundTrip(req *http.Request) (*http.Response, error) {
	u := req.URL
	route := u.Host + u.Path
	cookies := req.Header.Get("Cookie")
	has := func(pair string) bool { return slices.Contains(strings.Split(cookies, "; "), pair) }

	switch {
	case route == "calendar.celechron.top/2026-2027-1.json":
		return reply(req, http.StatusOK, "application/json", calendarJSON), nil
	case u.Host == "calendar.celechron.top":
		return reply(req, http.StatusNotFound, "text/xml", "<Code>NoSuchKey</Code>"), nil

	case route == "zjuam.zju.edu.cn/cas/v2/getPubKey":
		return jsonReply(req, map[string]string{
			"modulus":  f.key.N.Text(16),
			"exponent": big.NewInt(int64(f.key.E)).Text(16),
		}), nil
	case route == "zjuam.zju.edu.cn/cas/login":
		return f.login(req, has), nil

	case route == "zdbk.zju.edu.cn/jwglxt/xtgl/login_ssologin.html":
		if u.Query().Get("ticket") != "ST-1" {
			return reply(req, http.StatusForbidden, "text/plain", "no ticket"), nil
		}
		return htmlReply(req, "ok", "JSESSIONID=zdbk; Path=/jwglxt", "route=r1; Path=/"), nil
	case route == "zdbk.zju.edu.cn/jwglxt/kaptcha":
		return reply(req, http.StatusOK, "image/jpeg", "\x01\x02\x03"), nil
	case route == "zdbk.zju.edu.cn/jwglxt/kbcx/xskbcx_cxXsKb.html":
		return f.timetable(req, has), nil
	case route == "zdbk.zju.edu.cn/jwglxt/xskscx/kscx_cxXsgrksIndex.html":
		return f.exams(req, has), nil

	case route == "courses.zju.edu.cn/user/index":
		if has("session=S1") {
			return htmlReply(req, "<html>index</html>"), nil
		}
		if u.Query().Get("ticket") == "ST-2" {
			return htmlReply(req, `<meta http-equiv="refresh" content="0;url=/user/index">`, "session=S1; Path=/"), nil
		}
		return redirectReply(req, "https://identity.zju.edu.cn/auth?next=courses"), nil
	case route == "identity.zju.edu.cn/auth":
		if !has("iPlanetDirectoryPro=SSO") {
			return htmlReply(req, "login please"), nil
		}
		return redirectReply(req, "https://courses.zju.edu.cn/user/index?ticket=ST-2"), nil
	case route == "courses.zju.edu.cn/api/todos":
		if !has("session=S1") {
			return reply(req, http.StatusUnauthorized, "text/plain", ""), nil
		}
		if f.todosDown {
			return reply(req, http.StatusInternalServerError, "text/plain", "oops"), nil
		}
		return jsonReply(req, map[string]any{"todo_list": f.todos}), nil
	case strings.HasPrefix(route, "courses.zju.edu.cn/api/activities/"):
		return f.activity(req, has), nil
	}
	return reply(req, http.StatusNotFound, "text/plain", "not found"), nil
}

func (f *fakeZJU) login(req *http.Request, has func(string) bool) *http.Response {
	if service := req.URL.Query().Get("service"); service != "" {
		if !has("iPlanetDirectoryPro=SSO") {
			return htmlReply(req, `<form><input name="username"></form>`)
		}
		return redirectReply(req, strings.Replace(service, "https://", "http://", 1)+"?ticket=ST-1")
	}
	if req.Method != http.MethodPost {
		return htmlReply(req, `<input type="hidden" name="execution" value="EXEC-1" />`, "JSESSIONID=cas; Path=/cas")
	}
	f.loginAttempts++
	body, _ := io.ReadAll(req.Body)
	form, _ := url.ParseQuery(string(body))
	accepted := has("JSESSIONID=cas") && form.Get("execution") == "EXEC-1" &&
		form.Get("username") == "3200100001" && f.decrypt(form.Get("password")) == f.password
	if !accepted {
		return htmlReply(req, `<p class="error" id="errormsg"><span>用户名或密码错误</span></p>`)
	}
	return redirectReply(req, "/cas/index", "iPlanetDirectoryPro=SSO; Domain=zju.edu.cn; Path=/")
}

func (f *fakeZJU) timetable(req *http.Request, has func(string) bool) *http.Response {
	f.timetableCalls++
	if !has("JSESSIONID=zdbk") || !has("route=r1") {
		return redirectReply(req, "https://zjuam.zju.edu.cn/cas/login")
	}
	body, _ := io.ReadAll(req.Body)
	form, _ := url.ParseQuery(string(body))
	if f.captcha != "" && form.Get("captcha_value") != f.captcha {
		return reply(req, http.StatusOK, "application/json", `"captcha_error"`)
	}
	if form.Get("xnm") != "2026-2027" {
		return reply(req, http.StatusOK, "application/json", "null")
	}
	switch form.Get("xqm") {
	case "1|秋":
		return jsonReply(req, map[string]any{"kbList": []any{
			fakeRecord(nil), fakeRecord(map[string]any{"xqj": "4", "sfqd": "0"}),
		}})
	case "1|冬":
		if f.dropWinter {
			return jsonReply(req, map[string]any{"kbList": []any{}})
		}
		return jsonReply(req, map[string]any{"kbList": []any{fakeRecord(nil)}})
	}
	return reply(req, http.StatusOK, "application/json", "null")
}

func (f *fakeZJU) exams(req *http.Request, has func(string) bool) *http.Response {
	if !has("JSESSIONID=zdbk") || !has("route=r1") {
		return redirectReply(req, "https://zjuam.zju.edu.cn/cas/login")
	}
	if f.examsDown {
		return reply(req, http.StatusInternalServerError, "text/plain", "oops")
	}
	return jsonReply(req, map[string]any{"items": []any{
		map[string]any{
			"xkkh": "(2026-2027-1)-CS101-0001", "kcmc": "数据结构",
			"kssj": "2027年01月12日(08:00-10:00)", "jsmc": "西1-202", "zwxh": "23",
		},
		map[string]any{
			"xkkh": "(2026-2027-1)-PH201-0002", "kcmc": "大学物理",
			"kssj": "考试周第3天(14:00-16:00)",
		},
	}})
}

func (f *fakeZJU) activity(req *http.Request, has func(string) bool) *http.Response {
	if !has("session=S1") {
		return reply(req, http.StatusUnauthorized, "text/plain", "")
	}
	id := req.URL.Path[strings.LastIndex(req.URL.Path, "/")+1:]
	f.activityCalls = append(f.activityCalls, id)
	if f.brokenActivities[id] {
		return reply(req, http.StatusInternalServerError, "text/plain", "oops")
	}
	var number int
	fmt.Sscan(id, &number)
	return jsonReply(req, map[string]any{
		"id":      number,
		"data":    map[string]any{"description": fmt.Sprintf("<p>作业 %s 的说明</p>", id)},
		"uploads": []any{map[string]any{"name": fmt.Sprintf("附件%s.pdf", id)}},
	})
}

// fakeSecrets is the keychain: a map.
type fakeSecrets map[string]string

func (s fakeSecrets) Get(name string) (string, error) { return s[name], nil }
func (s fakeSecrets) Set(name, value string) error    { s[name] = value; return nil }
func (s fakeSecrets) Delete(name string) error        { delete(s, name); return nil }

// savedAccount stores credentials the way SaveAccount does, without signing
// in, so the fake counts only the sign-ins a sync makes.
func savedAccount(t *testing.T, conn *sql.DB, secrets fakeSecrets, username, password string) {
	t.Helper()
	secrets[passwordSecret] = password
	if err := db.SetSetting(conn, usernameKey, username); err != nil {
		t.Fatal(err)
	}
}

func openDatabase(t *testing.T) *sql.DB {
	t.Helper()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}
