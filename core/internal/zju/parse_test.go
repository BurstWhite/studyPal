package zju

import (
	"crypto/rand"
	"crypto/rsa"
	"math/big"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// baseSlot is a weekly Monday class in the first half of the term; edit
// adjusts it for one case.
func baseSlot(edit func(*slot)) slot {
	s := slot{
		name: "数据结构", teacher: "张三", location: "紫金港东1-101",
		dayOfWeek: 1, firstPeriod: 1, periodCount: 2,
		oddWeeks: true, evenWeeks: true, firstHalf: true,
	}
	if edit != nil {
		edit(&s)
	}
	return s
}

func calendarForTest(t *testing.T) *schoolCalendar {
	t.Helper()
	c, err := parseSchoolCalendar([]byte(calendarJSON))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func datesOf(c *schoolCalendar, s slot) []string {
	var dates []string
	for _, day := range c.expand(s) {
		dates = append(dates, day.date)
	}
	return dates
}

func TestSchoolCalendarRejectsAMissingTermOrPeriodTable(t *testing.T) {
	if _, err := parseSchoolCalendar([]byte(`{"sessionTime": [["08:00","08:45"]]}`)); err == nil {
		t.Error("a calendar without term dates was accepted")
	}
	if _, err := parseSchoolCalendar([]byte(`{"sessionTime": [["08:00","08:45"],["08:50","09:35"]], "startEnd": ["2026"]}`)); err == nil {
		t.Error("a calendar with a malformed term date was accepted")
	}
	if _, err := parseSchoolCalendar([]byte(`not json`)); err == nil {
		t.Error("invalid JSON was accepted")
	}
}

func TestWeeklyClassMeetsEveryWeekOfItsHalfAtThePeriodTimes(t *testing.T) {
	c := calendarForTest(t)
	got := c.expand(baseSlot(func(s *slot) { s.periodCount = 3 }))
	want := []string{"2026-09-14", "2026-09-21", "2026-09-28", "2026-10-12", "2026-10-19", "2026-10-26", "2026-11-02"}
	var dates []string
	for _, day := range got {
		dates = append(dates, day.date)
	}
	if !reflect.DeepEqual(dates, want) { // Monday 10-05 is a holiday
		t.Fatalf("dates = %v, want %v", dates, want)
	}
	if got[0] != (classDate{"2026-09-14", "2026-09-14T08:00:00+08:00", "2026-09-14T10:45:00+08:00"}) {
		t.Errorf("first class = %+v", got[0])
	}
}

func TestOddAndEvenWeeksAlternateAndRestartInTheSecondHalf(t *testing.T) {
	c := calendarForTest(t)
	if got := datesOf(c, baseSlot(func(s *slot) { s.dayOfWeek, s.evenWeeks = 3, false })); !reflect.DeepEqual(got,
		[]string{"2026-09-16", "2026-09-30", "2026-10-14", "2026-10-28"}) {
		t.Errorf("odd weeks = %v", got)
	}
	// Wednesday 10-07 is made up on Saturday 10-10.
	if got := datesOf(c, baseSlot(func(s *slot) { s.dayOfWeek, s.oddWeeks = 3, false })); !reflect.DeepEqual(got,
		[]string{"2026-09-23", "2026-10-10", "2026-10-21", "2026-11-04"}) {
		t.Errorf("even weeks = %v", got)
	}
	got := datesOf(c, baseSlot(func(s *slot) { s.dayOfWeek, s.evenWeeks, s.firstHalf, s.secondHalf = 3, false, false, true }))
	if len(got) < 2 || got[0] != "2026-11-11" || got[1] != "2026-11-25" {
		t.Errorf("second half odd weeks = %v", got)
	}
}

func TestClassesOnASwappedDayMoveToTheMakeUpDay(t *testing.T) {
	c := calendarForTest(t)
	tuesday := datesOf(c, baseSlot(func(s *slot) { s.dayOfWeek = 2 }))
	if !slices.Contains(tuesday, "2026-09-20") || slices.Contains(tuesday, "2026-10-06") || len(tuesday) != 8 {
		t.Errorf("tuesday = %v", tuesday)
	}
}

func TestAClassInBothHalvesCoversTheWholeTerm(t *testing.T) {
	c := calendarForTest(t)
	all := datesOf(c, baseSlot(func(s *slot) { s.dayOfWeek, s.secondHalf = 4, true }))
	if len(all) == 0 || all[0] != "2026-09-17" {
		t.Fatalf("first = %v", all[:min(1, len(all))])
	}
	if slices.Contains(all, "2026-10-01") || !slices.Contains(all, "2027-01-04") || len(all) != 15 {
		t.Errorf("all = %v (len %d)", all, len(all))
	}
}

func TestOneSittingReportedAsTwoRecordsBecomesOneClass(t *testing.T) {
	c := calendarForTest(t)
	// Period 6 on its own, then periods 7-8: 13:25-14:10 and 14:15-15:50.
	joined := c.joinAdjacent([]slot{
		baseSlot(func(s *slot) { s.firstPeriod, s.periodCount = 7, 2 }),
		baseSlot(func(s *slot) { s.firstPeriod, s.periodCount = 6, 1 }),
	})
	if len(joined) != 1 || joined[0].firstPeriod != 6 || joined[0].periodCount != 3 {
		t.Fatalf("joined = %+v", joined)
	}
	first := c.expand(joined[0])[0]
	if first.startsAt != "2026-09-14T13:25:00+08:00" || first.endsAt != "2026-09-14T15:50:00+08:00" {
		t.Errorf("first = %+v", first)
	}
	// Three records in a row join too.
	var three []slot
	for _, period := range []int{6, 7, 8} {
		three = append(three, baseSlot(func(s *slot) { s.firstPeriod, s.periodCount = period, 1 }))
	}
	if got := c.joinAdjacent(three); len(got) != 1 || got[0].periodCount != 3 {
		t.Errorf("three in a row = %+v", got)
	}
}

func TestSlotsAreNotJoinedAcrossABreakOrWhenAnythingDiffers(t *testing.T) {
	c := calendarForTest(t)
	apart := func(a, b slot) int { return len(c.joinAdjacent([]slot{a, b})) }
	at := func(first, count int, edit func(*slot)) slot {
		return baseSlot(func(s *slot) {
			s.firstPeriod, s.periodCount = first, count
			if edit != nil {
				edit(s)
			}
		})
	}
	cases := map[string][2]slot{
		"lunch":         {at(3, 3, nil), at(6, 1, nil)},
		"dinner":        {at(9, 2, nil), at(11, 2, nil)},
		"morning break": {at(1, 2, nil), at(3, 2, nil)},
		"other course":  {at(6, 1, nil), at(7, 2, func(s *slot) { s.name = "另一门课" })},
		"other room":    {at(6, 1, nil), at(7, 2, func(s *slot) { s.location = "另一间教室" })},
		"other day":     {at(6, 1, nil), at(7, 2, func(s *slot) { s.dayOfWeek = 2 })},
		"other weeks":   {at(6, 1, nil), at(7, 2, func(s *slot) { s.evenWeeks = false })},
		"second half":   {at(6, 1, nil), at(7, 2, func(s *slot) { s.secondHalf = true })},
		"a period gap":  {at(6, 1, nil), at(8, 1, nil)},
	}
	for name, pair := range cases {
		if got := apart(pair[0], pair[1]); got != 2 {
			t.Errorf("%s: %d slots, want 2", name, got)
		}
	}
}

func TestJoiningLeavesTheInputUntouched(t *testing.T) {
	c := calendarForTest(t)
	input := []slot{
		baseSlot(func(s *slot) { s.firstPeriod, s.periodCount = 6, 1 }),
		baseSlot(func(s *slot) { s.firstPeriod, s.periodCount = 7, 2 }),
	}
	c.joinAdjacent(input)
	if input[0].periodCount != 1 || input[1].periodCount != 2 {
		t.Errorf("input changed: %+v", input)
	}
}

func TestASlotBeyondTheKnownPeriodsYieldsNothing(t *testing.T) {
	c := calendarForTest(t)
	if got := c.expand(baseSlot(func(s *slot) { s.firstPeriod, s.periodCount = 15, 2 })); len(got) != 0 {
		t.Errorf("expand = %v", got)
	}
}

func TestAcademicYearTurnsOverInSeptemberBeijingTime(t *testing.T) {
	for text, want := range map[string]string{
		"2026-11-10T00:00:00Z": "2026-2027",
		"2027-03-01T00:00:00Z": "2026-2027",
		"2026-08-31T15:59:00Z": "2025-2026",
		"2026-08-31T16:00:00Z": "2026-2027",
	} {
		at, err := time.Parse(time.RFC3339, text)
		if err != nil {
			t.Fatal(err)
		}
		if got := academicYear(at); got != want {
			t.Errorf("academicYear(%s) = %s, want %s", text, got, want)
		}
	}
}

func TestParseSlotReadsARecordAndSkipsUnconfirmedClasses(t *testing.T) {
	got, ok := parseSlot(fakeRecord(nil))
	if !ok {
		t.Fatal("a confirmed class was skipped")
	}
	want := baseSlot(func(s *slot) { s.firstHalf, s.secondHalf = true, true })
	if got != want {
		t.Errorf("slot = %+v, want %+v", got, want)
	}

	if got, ok := parseSlot(fakeRecord(map[string]any{"dsz": "0", "xxq": "冬"})); !ok || got.oddWeeks != true || got.evenWeeks || got.firstHalf || !got.secondHalf {
		t.Errorf("odd-only second-half class = %+v", got)
	}
	if got, ok := parseSlot(fakeRecord(map[string]any{"kcb": "形势与政策(I)<br>秋<br>李四<br>zwf"})); !ok ||
		got.name != "形势与政策（I）" || got.teacher != "李四" || got.location != "" {
		t.Errorf("bracketed name = %+v", got)
	}

	for name, raw := range map[string]any{
		"not confirmed":  fakeRecord(map[string]any{"sfqd": "0"}),
		"a sports class": fakeRecord(map[string]any{"sfyjskc": "1"}),
		"no block":       fakeRecord(map[string]any{"kcb": nil}),
		"bad period":     fakeRecord(map[string]any{"djj": "x"}),
		"nil":            nil,
	} {
		if _, ok := parseSlot(raw); ok {
			t.Errorf("%s was read as a class", name)
		}
	}
}

func TestMergeSlotsJoinsACourseReportedInBothQuarters(t *testing.T) {
	merged := mergeSlots([]slot{
		baseSlot(func(s *slot) { s.firstHalf, s.secondHalf = true, false }),
		baseSlot(func(s *slot) { s.firstHalf, s.secondHalf = false, true }),
		baseSlot(func(s *slot) { s.dayOfWeek = 3 }),
	})
	if len(merged) != 2 || !merged[0].firstHalf || !merged[0].secondHalf {
		t.Errorf("merged = %+v", merged)
	}
}

func TestExamTimeIsReadFromTheSystemsWording(t *testing.T) {
	start, end, ok := parseExamTime("2027年01月12日(08:00-10:00)")
	if !ok || start != "2027-01-12T08:00:00+08:00" || end != "2027-01-12T10:00:00+08:00" {
		t.Errorf("exam = %q %q %v", start, end, ok)
	}
	start, end, ok = parseExamTime("2026-11-7 14:00~16:00")
	if !ok || start != "2026-11-07T14:00:00+08:00" || end != "2026-11-07T16:00:00+08:00" {
		t.Errorf("loose exam = %q %q %v", start, end, ok)
	}
}

func TestExamWithoutACalendarDateIsLeftOut(t *testing.T) {
	for _, text := range []string{"考试周第3天(08:00-10:00)", "2027年01月12日", "2027年01月12日(10:00-08:00)", ""} {
		if _, _, ok := parseExamTime(text); ok {
			t.Errorf("%q was read as a dated exam", text)
		}
	}
}

func TestCourseRecordYieldsItsMidtermAndFinal(t *testing.T) {
	exams := parseExams(map[string]any{
		"xkkh": "(2026-2027-1)-CS101-0001", "kcmc": "数据结构(H)",
		"qzkssj": "2026年11月07日(14:00-16:00)", "qzjsmc": "紫金港东2-101", "qzzwxh": "17",
		"kssj": "2027年01月12日(08:00-10:00)", "jsmc": "紫金港西1-202", "zwxh": "",
	})
	want := []exam{
		{id: "(2026-2027-1)-CS101-0001|midterm", course: "数据结构（H）", midterm: true,
			startsAt: "2026-11-07T14:00:00+08:00", endsAt: "2026-11-07T16:00:00+08:00",
			location: "紫金港东2-101", seat: "17"},
		{id: "(2026-2027-1)-CS101-0001|final", course: "数据结构（H）",
			startsAt: "2027-01-12T08:00:00+08:00", endsAt: "2027-01-12T10:00:00+08:00",
			location: "紫金港西1-202"},
	}
	if !reflect.DeepEqual(exams, want) {
		t.Errorf("exams = %+v", exams)
	}
	if got := parseExams(map[string]any{"kcmc": "x", "kssj": "2027年01月12日(08:00-10:00)"}); len(got) != 0 {
		t.Errorf("no selection number: %+v", got)
	}
	if got := parseExams(map[string]any{"xkkh": "a", "kcmc": "x", "kssj": "考试周第2天(08:00-10:00)"}); len(got) != 0 {
		t.Errorf("undated: %+v", got)
	}
	if got := parseExams(nil); len(got) != 0 {
		t.Errorf("nil record: %+v", got)
	}
}

func TestEncryptPasswordDecryptsBackToThePasswordBytes(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		t.Fatal(err)
	}
	password := "p@ss 密码 123"
	encrypted, err := encryptPassword(password, key.N.Text(16), big.NewInt(int64(key.E)).Text(16))
	if err != nil {
		t.Fatal(err)
	}
	if len(encrypted) != 256 {
		t.Fatalf("length = %d, want 256 (the modulus length)", len(encrypted))
	}
	cipher, _ := new(big.Int).SetString(encrypted, 16)
	plain := new(big.Int).Exp(cipher, key.D, key.N)
	if string(plain.Bytes()) != password {
		t.Errorf("decrypted = %q", plain.Bytes())
	}
}

func TestEncryptPasswordRefusesEmptyAndOversizedPasswords(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		t.Fatal(err)
	}
	modulus, exponent := key.N.Text(16), big.NewInt(int64(key.E)).Text(16)
	if _, err := encryptPassword("", modulus, exponent); err == nil || err.Error() != "密码不能为空" {
		t.Errorf("empty password: %v", err)
	}
	if _, err := encryptPassword(strings.Repeat("a", 130), modulus, exponent); err == nil || err.Error() != "密码过长" {
		t.Errorf("long password: %v", err)
	}
	if _, err := encryptPassword("x", "zz", exponent); err == nil {
		t.Error("a malformed public key was accepted")
	}
}

func TestLoginPageShowsTheRejectionMessage(t *testing.T) {
	page := "<p class=\"error text-left\" id=\"errormsg\" role=\"heading\">\n <span>用户名或密码错误</span>\n</p>"
	if got := loginPageError(page); got != "用户名或密码错误" {
		t.Errorf("message = %q", got)
	}
	if got := loginPageError(`<p id="errormsg">  </p>`); got != "" {
		t.Errorf("blank message = %q", got)
	}
	if got := loginPageError("<html></html>"); got != "" {
		t.Errorf("no message = %q", got)
	}
}

func TestHTMLBecomesReadablePlainText(t *testing.T) {
	got := htmlToText("<p>完成<b>第三章</b>习题&nbsp;1&ndash;5</p><ul><li>提交 PDF</li><li>A &amp; B &lt;组&gt;</li></ul><script>alert(1)</script><br>截止前提交")
	if want := "完成第三章习题 1&ndash;5\n- 提交 PDF\n- A & B <组>\n\n截止前提交"; got != want {
		t.Errorf("text = %q, want %q", got, want)
	}
	if got := htmlToText("  <div> </div> "); got != "" {
		t.Errorf("blank = %q", got)
	}
	if got := htmlToText(strings.Repeat("x", 5000)); len([]rune(got)) != 4001 {
		t.Errorf("long text has %d runes, want 4001 (4000 and an ellipsis)", len([]rune(got)))
	}
}

func TestActivityGivesDescriptionAndAttachmentNames(t *testing.T) {
	description, attachments := parseActivity(map[string]any{
		"id":   11,
		"data": map[string]any{"description": "<p>实现二叉树的遍历</p>"},
		"uploads": []any{
			map[string]any{"id": 1, "name": "实验指导.pdf"},
			map[string]any{"id": 2},
			"junk",
			map[string]any{"name": "模板.zip"},
		},
	})
	if description != "实现二叉树的遍历" || !reflect.DeepEqual(attachments, []string{"实验指导.pdf", "模板.zip"}) {
		t.Errorf("activity = %q %v", description, attachments)
	}
	description, _ = parseActivity(map[string]any{
		"description": "<p>顶层说明</p>",
		"data":        map[string]any{"description": ""},
	})
	if description != "顶层说明" {
		t.Errorf("top-level description = %q", description)
	}
	description, attachments = parseActivity(nil)
	if description != "" || attachments == nil || len(attachments) != 0 {
		t.Errorf("nil activity = %q %#v", description, attachments)
	}
}

func TestTodosKeepStudentWorkAndNormaliseDeadlines(t *testing.T) {
	todos, err := parseTodos(map[string]any{"todo_list": []any{
		map[string]any{"id": 11, "title": "实验三", "course_name": "数据结构", "course_id": 778,
			"type": "homework", "end_time": "2026-11-20T15:59:00Z", "is_student": true},
		map[string]any{"id": 12, "title": "批改作业", "course_name": "程序设计",
			"end_time": "2026-11-21T15:59:00Z", "is_student": false},
		map[string]any{"id": 13, "title": "", "course_name": "线性代数", "end_time": nil, "is_student": true},
		"garbage",
	}})
	if err != nil {
		t.Fatal(err)
	}
	if len(todos) != 2 {
		t.Fatalf("todos = %+v", todos)
	}
	first := todos[0]
	if first.id != "11" || first.title != "实验三" || *first.course != "数据结构" || *first.dueAt != "2026-11-20T15:59:00.000Z" ||
		*first.kind != "homework" || *first.url != "https://courses.zju.edu.cn/course/778/learning-activity#/11" {
		t.Errorf("first = %+v", first)
	}
	second := todos[1]
	if second.id != "13" || second.title != "未命名作业" || *second.course != "线性代数" || second.dueAt != nil || second.kind != nil || second.url != nil {
		t.Errorf("second = %+v", second)
	}
	if _, err := parseTodos(map[string]any{}); err == nil {
		t.Error("a payload without todo_list was accepted")
	}
}

func TestByteOrderMarkIsTrimmedLikeJavaScript(t *testing.T) {
	if got := htmlToText("\uFEFF作业说明"); got != "作业说明" {
		t.Errorf("text = %q, want %q", got, "作业说明")
	}
}

// Deliberate difference: the old code also read "1.0" and "1e0". The site sends
// whole numbers.
func TestSlotWithAFractionalDayIsLeftOut(t *testing.T) {
	if got, ok := parseSlot(fakeRecord(map[string]any{"xqj": "1.0"})); ok {
		t.Errorf("slot = %+v", got)
	}
}

// Deliberate difference: the old code kept an exam whose date rolls over
// ("2027-02-30T08:00:00+08:00" passed Date.parse and was stored as text). Go
// refuses a date that does not exist, so the exam is left out until the site
// gives a real date.
func TestExamWithAnImpossibleDateIsLeftOut(t *testing.T) {
	if _, _, ok := parseExamTime("2027年02月30日(08:00-10:00)"); ok {
		t.Error("an impossible date was accepted")
	}
}

// Deliberate difference: the old code treated a JSON array as a timetable with
// no classes, which would delete the stored classes of the term. Go reports it
// as an error and keeps what was stored.
func TestTimetableThatIsNotAnObjectIsAnErrorNotAnEmptyTerm(t *testing.T) {
	s := newTestSession(roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return reply(req, http.StatusOK, "application/json", "[]"), nil
	}))
	if _, err := s.fetchTimetable("2026-2027", "1|秋", ""); err == nil {
		t.Error("a JSON array was read as an empty timetable")
	}
}
