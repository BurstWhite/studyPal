package zju

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// The undergraduate academic system (zdbk.zju.edu.cn).
const (
	zdbkEntry    = "https://zjuam.zju.edu.cn/cas/login?service=https%3A%2F%2Fzdbk.zju.edu.cn%2Fjwglxt%2Fxtgl%2Flogin_ssologin.html"
	timetableURL = "https://zdbk.zju.edu.cn/jwglxt/kbcx/xskbcx_cxXsKb.html"
	zdbkReferer  = "https://zdbk.zju.edu.cn/jwglxt/xtgl/index_initMenu.html"
	captchaURL   = "https://zdbk.zju.edu.cn/jwglxt/kaptcha"
	examsURL     = "https://zdbk.zju.edu.cn/jwglxt/xskscx/kscx_cxXsgrksIndex.html?doType=query&queryModel.showCount=5000"
)

var ajaxHeaders = map[string]string{
	"Referer":          zdbkReferer,
	"Accept":           "application/json, text/javascript, */*; q=0.01",
	"X-Requested-With": "XMLHttpRequest",
}

// seasons are the teaching quarters of each term, as the query names them.
var seasons = map[string][]string{"1": {"1|秋", "1|冬"}, "2": {"2|春", "2|夏"}}

// slot is one weekly class of a course.
type slot struct {
	name, teacher, location string
	dayOfWeek               int // 1 = Monday … 7 = Sunday
	firstPeriod             int // 1-based
	periodCount             int
	oddWeeks, evenWeeks     bool
	// Runs in the first half (秋 / 春) and/or second half (冬 / 夏) of the term.
	firstHalf, secondHalf bool
}

// captchaRequired means the site wants a captcha before it answers.
type captchaRequired struct {
	image       []byte
	contentType string
}

func (*captchaRequired) Error() string { return "教务网要求输入验证码" }

var errZdbkExpired = errors.New("教务网登录态已失效")

func looksLikeLoginPage(body string) bool {
	return strings.Contains(body, "cas/login") || strings.Contains(body, "login_ssologin") ||
		strings.Contains(body, "统一身份认证")
}

// record reads loosely typed JSON objects: the site mixes strings and numbers.
type record map[string]any

func (r record) text(key string) string {
	switch value := r[key].(type) {
	case nil:
		return ""
	case string:
		return value
	case float64:
		return strconv.FormatFloat(value, 'f', -1, 64)
	default:
		return fmt.Sprint(value)
	}
}

func (r record) trimmed(key string) string { return strings.TrimSpace(r.text(key)) }

var (
	courseBlock  = regexp.MustCompile(`(.*?)<br>(.*?)<br>(.*?)<br>(.*?)zwf`)
	fullBrackets = strings.NewReplacer("(", "（", ")", "）")
)

// parseSlot reads one kbList record; ok is false for records that are not a
// confirmed, schedulable class.
func parseSlot(raw any) (s slot, ok bool) {
	object, _ := raw.(map[string]any)
	r := record(object)
	// kcb packs name, class code, teacher and room into <br>-separated HTML.
	// Only classes whose enrolment is confirmed (sfqd) are real.
	block := r.text("kcb")
	if block == "" || r.text("sfyjskc") == "1" || r.text("sfqd") != "1" {
		return s, false
	}
	var errDay, errFirst, errCount error
	s.dayOfWeek, errDay = strconv.Atoi(r.trimmed("xqj"))
	s.firstPeriod, errFirst = strconv.Atoi(r.trimmed("djj"))
	s.periodCount, errCount = strconv.Atoi(r.trimmed("skcd"))
	if errors.Join(errDay, errFirst, errCount) != nil ||
		s.dayOfWeek < 1 || s.dayOfWeek > 7 || s.firstPeriod < 1 || s.periodCount < 1 {
		return s, false
	}
	if parts := courseBlock.FindStringSubmatch(block); parts != nil {
		s.name, s.teacher, s.location = parts[1], strings.TrimSpace(parts[3]), strings.TrimSpace(parts[4])
	} else {
		s.name, _, _ = strings.Cut(block, "<br>")
	}
	if s.name = fullBrackets.Replace(strings.TrimSpace(s.name)); s.name == "" {
		return s, false
	}
	weeks, half := r.text("dsz"), r.text("xxq") // dsz: "0" odd weeks only, "1" even weeks only
	s.oddWeeks, s.evenWeeks = weeks != "1", weeks != "0"
	s.firstHalf = strings.ContainsAny(half, "秋春")
	s.secondHalf = strings.ContainsAny(half, "冬夏")
	return s, true
}

// zdbkLogin exchanges the single sign-on cookie for an academic-system session.
func (s *Session) zdbkLogin() error {
	result, err := s.follow(zdbkEntry)
	if err != nil {
		return err
	}
	if !s.jar.has("JSESSIONID", timetableURL) || !s.jar.has("route", timetableURL) ||
		result.url.Hostname() != "zdbk.zju.edu.cn" {
		return errors.New("教务网登录失败：统一身份认证凭据无效")
	}
	return nil
}

func (s *Session) fetchCaptcha() error {
	result, err := s.request(fmt.Sprintf("%s?time=%d", captchaURL, time.Now().UnixMilli()), nil, nil)
	if err != nil {
		return err
	}
	contentType := result.header.Get("Content-Type")
	if !result.ok() || !strings.HasPrefix(contentType, "image/") {
		return fmt.Errorf("教务网验证码接口返回异常（HTTP %d）", result.status)
	}
	return &captchaRequired{result.body, contentType}
}

// fetchTimetable reads the slots of one quarter. It returns *captchaRequired
// when the site demands a captcha; call again with the user's answer on the
// same session.
func (s *Session) fetchTimetable(academicYear, season, captcha string) ([]slot, error) {
	result, err := s.request(timetableURL, url.Values{
		"xnm": {academicYear}, "xqm": {season}, "captcha_value": {captcha},
	}, ajaxHeaders)
	if err != nil {
		return nil, err
	}
	body := strings.TrimSpace(string(result.body))
	switch {
	case result.rejected() || looksLikeLoginPage(body):
		return nil, errZdbkExpired
	case !result.ok():
		return nil, fmt.Errorf("教务网课表接口返回 HTTP %d", result.status)
	case strings.Contains(body, "captcha_error"):
		return nil, s.fetchCaptcha()
	case body == "" || body == "null":
		return nil, nil
	}
	var payload map[string]any
	if json.Unmarshal([]byte(body), &payload) != nil {
		return nil, errors.New("教务网课表接口返回的不是 JSON")
	}
	var slots []slot
	list, _ := payload["kbList"].([]any)
	for _, raw := range list {
		if parsed, ok := parseSlot(raw); ok {
			slots = append(slots, parsed)
		}
	}
	return slots, nil
}

// mergeSlots combines the per-quarter results of one term. A course spanning
// both halves is reported once per quarter and becomes a single slot.
func mergeSlots(slots []slot) []slot {
	type key struct {
		name, location      string
		day, first, count   int
		oddWeeks, evenWeeks bool
	}
	index := map[key]int{}
	var merged []slot
	for _, s := range slots {
		k := key{s.name, s.location, s.dayOfWeek, s.firstPeriod, s.periodCount, s.oddWeeks, s.evenWeeks}
		if at, known := index[k]; known {
			merged[at].firstHalf = merged[at].firstHalf || s.firstHalf
			merged[at].secondHalf = merged[at].secondHalf || s.secondHalf
			continue
		}
		index[k] = len(merged)
		merged = append(merged, s)
	}
	return merged
}

// exam is a scheduled exam; times are ISO 8601 in Beijing time.
type exam struct {
	id       string // the course selection number plus which exam it is
	course   string
	midterm  bool
	startsAt string
	endsAt   string
	location string
	seat     string
}

var (
	examDate = regexp.MustCompile(`(\d{4})\D{1,3}(\d{1,2})\D{1,3}(\d{1,2})`)
	examTime = regexp.MustCompile(`(\d{1,2}):(\d{2})\s*[-~－—–至]\s*(\d{1,2}):(\d{2})`)
)

// parseExamTime reads a date and time range out of text such as
// "2027年01月12日(08:00-10:00)". ok is false while the exam has no calendar
// date yet (the system then says something like "考试周第3天").
func parseExamTime(text string) (startsAt, endsAt string, ok bool) {
	date, span := examDate.FindStringSubmatch(text), examTime.FindStringSubmatch(text)
	if date == nil || span == nil {
		return "", "", false
	}
	compose := func(hour, minute string) string {
		return fmt.Sprintf("%s-%02s-%02sT%02s:%s:00+08:00", date[1], date[2], date[3], hour, minute)
	}
	startsAt, endsAt = compose(span[1], span[2]), compose(span[3], span[4])
	start, errStart := time.Parse(time.RFC3339, startsAt)
	end, errEnd := time.Parse(time.RFC3339, endsAt)
	return startsAt, endsAt, errStart == nil && errEnd == nil && end.After(start)
}

// parseExams reads the exams of one course record that already have a date.
func parseExams(raw any) []exam {
	object, _ := raw.(map[string]any)
	r := record(object)
	selection, course := r.trimmed("xkkh"), r.trimmed("kcmc")
	if selection == "" {
		return nil
	}
	if course == "" {
		course = "未知课程"
	}
	var exams []exam
	add := func(kind, timeKey, roomKey, seatKey string) {
		startsAt, endsAt, ok := parseExamTime(r.trimmed(timeKey))
		if ok {
			exams = append(exams, exam{selection + "|" + kind, fullBrackets.Replace(course), kind == "midterm",
				startsAt, endsAt, r.trimmed(roomKey), r.trimmed(seatKey)})
		}
	}
	add("midterm", "qzkssj", "qzjsmc", "qzzwxh")
	add("final", "kssj", "jsmc", "zwxh")
	return exams
}

// fetchExams reads every scheduled exam the system lists for the student.
func (s *Session) fetchExams() ([]exam, error) {
	result, err := s.request(examsURL, url.Values{}, ajaxHeaders)
	if err != nil {
		return nil, err
	}
	if result.rejected() || looksLikeLoginPage(string(result.body)) {
		return nil, errZdbkExpired
	}
	if !result.ok() {
		return nil, fmt.Errorf("教务网考试接口返回 HTTP %d", result.status)
	}
	var payload map[string]any
	if json.Unmarshal(result.body, &payload) != nil {
		return nil, errors.New("教务网考试接口返回的不是 JSON")
	}
	items, ok := payload["items"].([]any)
	if !ok {
		return nil, errors.New("教务网考试接口缺少 items")
	}
	var exams []exam
	for _, item := range items {
		exams = append(exams, parseExams(item)...)
	}
	return exams, nil
}
