package usage

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/BurstWhite/studyPal/core/internal/clock"
)

var testNow = time.Date(2026, 11, 10, 4, 0, 0, 0, time.UTC) // 12:00 in Beijing

// ago returns the ISO time that many hours before testNow; negative hours are in the future.
func ago(hours float64) string {
	return clock.ISO(testNow.Add(-time.Duration(hours * float64(time.Hour))))
}

// writeText creates a file with the given text, and any folders it needs.
func writeText(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// setModTime makes a file look modified at the given instant.
func setModTime(t *testing.T, path string, at time.Time) {
	t.Helper()
	if err := os.Chtimes(path, at, at); err != nil {
		t.Fatal(err)
	}
}

func claudeLine(id, timestamp string, usage map[string]any, kind ...string) string {
	entryType := "assistant"
	if len(kind) > 0 {
		entryType = kind[0]
	}
	data, _ := json.Marshal(map[string]any{
		"type":      entryType,
		"timestamp": timestamp,
		"message":   map[string]any{"id": id, "role": "assistant", "usage": usage},
	})
	return string(data)
}

func usageOf(input, output, cacheWrite, cacheRead float64) map[string]any {
	return map[string]any{
		"input_tokens":                input,
		"output_tokens":               output,
		"cache_creation_input_tokens": cacheWrite,
		"cache_read_input_tokens":     cacheRead,
	}
}

func codexLine(timestamp string, threadTotal float64, last map[string]any, rate map[string]any) string {
	payload := map[string]any{"type": "token_count"}
	if last != nil {
		payload["info"] = map[string]any{
			"total_token_usage": map[string]any{"total_tokens": threadTotal},
			"last_token_usage":  last,
		}
	} else {
		payload["info"] = nil
	}
	if rate != nil {
		payload["rate_limits"] = rate
	}
	data, _ := json.Marshal(map[string]any{
		"timestamp": timestamp,
		"type":      "event_msg",
		"payload":   payload,
	})
	return string(data)
}

func epoch(iso string) float64 {
	at, err := clock.Parse(iso)
	if err != nil {
		panic(err)
	}
	return float64(at.Unix())
}

func codexRate(five, week float64, fiveReset, weekReset string) map[string]any {
	return map[string]any{
		"primary":   map[string]any{"used_percent": five, "window_minutes": 300, "resets_at": epoch(fiveReset)},
		"secondary": map[string]any{"used_percent": week, "window_minutes": 10080, "resets_at": epoch(weekReset)},
	}
}

func join(lines ...string) string { return strings.Join(lines, "\n") }

func TestClaudeLogCountsEachResponseOnce(t *testing.T) {
	text := join(
		claudeLine("msg_1", ago(1), usageOf(10, 100, 1000, 5000)),
		claudeLine("msg_1", ago(1), usageOf(10, 100, 1000, 5000)),
		claudeLine("msg_2", ago(2), usageOf(5, 50, 0, 0)),
		`{"type":"user","timestamp":"`+ago(1)+`","message":{"content":"mentions \"usage\""}}`,
		claudeLine("msg_3", ago(1), usageOf(1, 1, 0, 0), "system"),
		`{"usage" broken json`,
		"",
	)
	samples, err := parseClaudeLog(strings.NewReader(text))
	if err != nil {
		t.Fatal(err)
	}
	if len(samples) != 2 || samples["msg_1"].input != 10 || samples["msg_2"].output != 50 {
		t.Fatalf("samples = %+v", samples)
	}
	if got := samples["msg_1"]; got.output != 100 || got.cacheWrite != 1000 || got.cacheRead != 5000 {
		t.Fatalf("msg_1 = %+v", got)
	}
}

func TestLongAndBrokenLinesAreTolerated(t *testing.T) {
	huge := strings.Repeat("x", 3<<20)
	text := join(
		`{"type":"user","message":{"content":"`+huge+`"}}`,
		`{"usage":"`+huge+``,
		claudeLine("msg_big", ago(1), usageOf(7, 8, 0, 0)),
	)
	samples, err := parseClaudeLog(strings.NewReader(text))
	if err != nil {
		t.Fatal(err)
	}
	if len(samples) != 1 || samples["msg_big"].output != 8 {
		t.Fatalf("samples = %+v", samples)
	}
}

func TestWindowsSumRecentRequests(t *testing.T) {
	at := func(hours float64, tokens int64) sample {
		return sample{at: testNow.Add(-time.Duration(hours * float64(time.Hour))), input: tokens}
	}
	// 1 h and 6 h ago are today (after Beijing midnight); 13 h ago was yesterday.
	windows := summarize([]sample{
		at(1, 1),
		at(6, 10),
		at(13, 100),
		at(24*6, 1000),
		at(24*8, 10000),
		at(-1, 5),
	}, testNow)
	check := func(name string, got Totals, requests, total int64) {
		t.Helper()
		if got.Requests != requests || got.Total != total {
			t.Errorf("%s = %+v, want %d requests and %d total", name, got, requests, total)
		}
	}
	check("last5h", windows.Last5h, 1, 1)
	check("today", windows.Today, 2, 11)
	check("last7d", windows.Last7d, 4, 1111)
}

func TestTodayStartsAtBeijingMidnight(t *testing.T) {
	// 23:30 in Beijing on the 10th: the 10th began at 00:00 +08:00.
	now := time.Date(2026, 11, 10, 23, 30, 0, 0, clock.Beijing)
	before := sample{at: time.Date(2026, 11, 9, 23, 59, 0, 0, clock.Beijing), input: 1}
	start := sample{at: time.Date(2026, 11, 10, 0, 0, 0, 0, clock.Beijing), input: 2}
	windows := summarize([]sample{before, start}, now)
	if windows.Today.Requests != 1 || windows.Today.Total != 2 {
		t.Fatalf("today = %+v", windows.Today)
	}
}

func TestClaudeUsageReadsRecentTranscripts(t *testing.T) {
	dir := t.TempDir()
	s := New(filepath.Join(dir, "data"), dir, filepath.Join(dir, "codex"))
	project := filepath.Join(dir, "projects", "-Users-me-app")
	a := filepath.Join(project, "a.jsonl")
	b := filepath.Join(project, "session", "subagents", "b.jsonl")
	old := filepath.Join(project, "old.jsonl")
	// A resumed session repeats msg_1 and adds msg_2.
	writeText(t, a, claudeLine("msg_1", ago(1), usageOf(10, 100, 0, 890))+"\n")
	writeText(t, b, join(
		claudeLine("msg_1", ago(1), usageOf(10, 100, 0, 890)),
		claudeLine("msg_2", ago(30), usageOf(1, 2, 0, 0)),
	))
	writeText(t, old, claudeLine("msg_old", ago(2), usageOf(999, 999, 0, 0)))
	setModTime(t, old, testNow.Add(-30*24*time.Hour))
	setModTime(t, a, testNow)
	setModTime(t, b, testNow)

	found, tokens := s.readClaudeUsage(testNow)
	if !found {
		t.Fatal("found = false")
	}
	want := Totals{Requests: 1, Input: 10, CacheRead: 890, Output: 100, Total: 1000}
	if tokens.Last5h != want {
		t.Fatalf("last5h = %+v, want %+v", tokens.Last5h, want)
	}
	if tokens.Last7d.Requests != 2 || tokens.Last7d.Total != 1003 {
		t.Fatalf("last7d = %+v", tokens.Last7d)
	}
}

func TestMissingClaudeHomeReportsNothingFound(t *testing.T) {
	dir := t.TempDir()
	s := New(dir, filepath.Join(dir, "missing"), filepath.Join(dir, "missing-codex"))
	found, tokens := s.readClaudeUsage(testNow)
	if found || tokens.Last7d.Requests != 0 || tokens.Last7d.Total != 0 {
		t.Fatalf("found = %v, tokens = %+v", found, tokens)
	}
}

func TestClaudeCacheReparsesOnlyChangedFiles(t *testing.T) {
	dir := t.TempDir()
	s := New(dir, dir, dir)
	file := filepath.Join(dir, "projects", "p", "a.jsonl")
	writeText(t, file, claudeLine("msg_1", ago(1), usageOf(1, 1, 0, 0))+"\n")
	setModTime(t, file, testNow)
	if _, tokens := s.readClaudeUsage(testNow); tokens.Last7d.Requests != 1 {
		t.Fatalf("first read: %+v", tokens.Last7d)
	}
	// Same size and mtime: the remembered parse is used even though the content differs.
	stat, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	writeText(t, file, claudeLine("msg_2", ago(1), usageOf(1, 1, 0, 0))+"\n")
	setModTime(t, file, stat.ModTime())
	if _, tokens := s.readClaudeUsage(testNow); tokens.Last7d.Requests != 1 {
		t.Fatalf("unchanged file was parsed again")
	}
	// A new size means a new parse.
	writeText(t, file, claudeLine("msg_3", ago(1), usageOf(1, 1, 0, 0))+"\n"+claudeLine("msg_4", ago(1), usageOf(1, 1, 0, 0))+"\n")
	setModTime(t, file, testNow)
	if _, tokens := s.readClaudeUsage(testNow); tokens.Last7d.Requests != 2 {
		t.Fatalf("changed file was not parsed: %+v", tokens.Last7d)
	}
}

func TestCodexLogCountsEachRequestOnce(t *testing.T) {
	log, err := parseCodexLog(strings.NewReader(join(
		codexLine(ago(3), 21500,
			map[string]any{"input_tokens": 21423, "cached_input_tokens": 13056, "output_tokens": 77},
			codexRate(1, 3, ago(-2), ago(-100))),
		// Repeated without new spending: same thread total.
		codexLine(ago(3), 21500,
			map[string]any{"input_tokens": 21423, "cached_input_tokens": 13056, "output_tokens": 77}, nil),
		codexLine(ago(2), 43796,
			map[string]any{"input_tokens": 22222, "cached_input_tokens": 21376, "output_tokens": 74},
			codexRate(12, 4, ago(-2), ago(-100))),
		codexLine(ago(1), 43796, nil, nil),
		"not json token_count",
	)))
	if err != nil {
		t.Fatal(err)
	}
	if len(log.samples) != 2 {
		t.Fatalf("samples = %+v", log.samples)
	}
	// Cached tokens are split out of the input figure.
	if first := log.samples[0]; first.input != 8367 || first.cacheRead != 13056 || first.output != 77 {
		t.Fatalf("first sample = %+v", first)
	}
	if log.limits == nil {
		t.Fatal("limits = nil")
	}
	if got := log.limits.FiveHour.UsedPercent; got != 12 {
		t.Errorf("five hour used = %v", got)
	}
	if got := clock.ISO(time.Time(log.limits.FiveHour.ResetsAt)); got != ago(-2) {
		t.Errorf("five hour resets = %s, want %s", got, ago(-2))
	}
	if got := clock.ISO(time.Time(log.limits.CapturedAt)); got != ago(2) {
		t.Errorf("captured = %s, want %s", got, ago(2))
	}
	if got := log.limits.SevenDay.UsedPercent; got != 4 {
		t.Errorf("seven day used = %v", got)
	}
}

func TestExpiredWindowIsDropped(t *testing.T) {
	limits := &Limits{
		FiveHour:   &LimitWindow{UsedPercent: 80, ResetsAt: instant(testNow.Add(-time.Hour))},
		SevenDay:   &LimitWindow{UsedPercent: 40, ResetsAt: instant(testNow.Add(50 * time.Hour))},
		CapturedAt: instant(testNow.Add(-3 * time.Hour)),
	}
	got := dropExpired(limits, testNow)
	if got == nil || got.FiveHour != nil || got.SevenDay == nil || got.SevenDay.UsedPercent != 40 {
		t.Fatalf("dropExpired = %+v", got)
	}
	if limits.FiveHour == nil {
		t.Fatal("dropExpired changed its input")
	}
	limits.SevenDay = nil
	if dropExpired(limits, testNow) != nil {
		t.Fatal("expected nil when no window is left")
	}
	if dropExpired(nil, testNow) != nil {
		t.Fatal("expected nil for nil limits")
	}
}

func TestCodexUsageTakesNewestLimitsAcrossSessions(t *testing.T) {
	dir := t.TempDir()
	s := New(dir, dir, dir)
	day := filepath.Join(dir, "sessions", "2026", "11", "10")
	one := filepath.Join(day, "one.jsonl")
	two := filepath.Join(day, "two.jsonl")
	writeText(t, one, codexLine(ago(4), 100,
		map[string]any{"input_tokens": 90, "cached_input_tokens": 0, "output_tokens": 10},
		codexRate(5, 2, ago(-1), ago(-90))))
	writeText(t, two, codexLine(ago(1), 300,
		map[string]any{"input_tokens": 250, "cached_input_tokens": 50, "output_tokens": 50},
		codexRate(30, 6, ago(-1), ago(-90))))
	setModTime(t, one, testNow)
	setModTime(t, two, testNow)

	found, tokens, limits := s.readCodexUsage(testNow)
	if !found {
		t.Fatal("found = false")
	}
	if tokens.Last5h.Requests != 2 || tokens.Last5h.Total != 400 {
		t.Fatalf("last5h = %+v", tokens.Last5h)
	}
	if limits == nil || limits.FiveHour.UsedPercent != 30 || limits.SevenDay.UsedPercent != 6 {
		t.Fatalf("limits = %+v", limits)
	}
}

func TestOldAndHiddenFilesAreSkipped(t *testing.T) {
	dir := t.TempDir()
	s := New(dir, dir, dir)
	project := filepath.Join(dir, "projects", "p")
	writeText(t, filepath.Join(project, ".hidden", "h.jsonl"), claudeLine("msg_h", ago(1), usageOf(1, 1, 0, 0)))
	writeText(t, filepath.Join(project, ".dot.jsonl"), claudeLine("msg_d", ago(1), usageOf(1, 1, 0, 0)))
	writeText(t, filepath.Join(project, "notes.txt"), claudeLine("msg_t", ago(1), usageOf(1, 1, 0, 0)))
	found, _ := s.readClaudeUsage(testNow)
	if found {
		t.Fatal("hidden or non-jsonl files were read")
	}
}

func TestCodexSessionsWithLimitsOnlyAreFound(t *testing.T) {
	dir := t.TempDir()
	s := New(dir, dir, dir)
	writeText(t, filepath.Join(dir, "sessions", "a.jsonl"), codexLine(ago(1), 0, nil, codexRate(1, 1, ago(-1), ago(-1))))
	found, tokens, limits := s.readCodexUsage(testNow)
	if !found || tokens.Last7d.Requests != 0 || limits == nil {
		t.Fatalf("found = %v, tokens = %+v, limits = %+v", found, tokens, limits)
	}
}

func TestLimitsJSONShape(t *testing.T) {
	limits := &Limits{
		FiveHour:   &LimitWindow{UsedPercent: 12.5, ResetsAt: instant(testNow)},
		CapturedAt: instant(testNow),
	}
	got := fmt.Sprint(jsonOf(t, limits))
	want := `{"fiveHour":{"usedPercent":12.5,"resetsAt":"2026-11-10T04:00:00.000Z"},"sevenDay":null,"capturedAt":"2026-11-10T04:00:00.000Z"}`
	if got != want {
		t.Fatalf("json = %s\nwant  %s", got, want)
	}
}

func jsonOf(t *testing.T, v any) string {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
