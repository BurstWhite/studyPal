package usage

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/BurstWhite/studyPal/core/internal/clock"
)

// logLookback is how old a log file can be and still hold anything in the
// windows: the longest one is seven days.
const logLookback = 7 * clock.Day

// Totals is the token use in one window.
type Totals struct {
	// Requests is the number of model requests counted.
	Requests int64 `json:"requests"`
	// Input is uncached input; CacheWrite and CacheRead are cache writes and
	// reads; Output is generated tokens. All are in tokens.
	Input      int64 `json:"input"`
	CacheWrite int64 `json:"cacheWrite"`
	CacheRead  int64 `json:"cacheRead"`
	Output     int64 `json:"output"`
	Total      int64 `json:"total"`
}

// TokenWindows is the token use over the three windows the app shows.
type TokenWindows struct {
	Last5h Totals `json:"last5h"`
	Today  Totals `json:"today"`
	Last7d Totals `json:"last7d"`
}

// LimitWindow is one rate-limit window.
type LimitWindow struct {
	// UsedPercent is 0 to 100, or above when over the limit.
	UsedPercent float64 `json:"usedPercent"`
	ResetsAt    instant `json:"resetsAt"`
}

// Limits is a snapshot of rate-limit windows.
type Limits struct {
	FiveHour *LimitWindow `json:"fiveHour"`
	SevenDay *LimitWindow `json:"sevenDay"`
	// CapturedAt is when the figures were recorded.
	CapturedAt instant `json:"capturedAt"`
}

// instant is a time written as ISO 8601 in UTC with milliseconds, the form
// the app has always used for instants in JSON.
type instant time.Time

// MarshalJSON writes the instant as a JSON string.
func (t instant) MarshalJSON() ([]byte, error) {
	return json.Marshal(clock.ISO(time.Time(t)))
}

// sample is one model request.
type sample struct {
	at         time.Time
	input      int64
	cacheWrite int64
	cacheRead  int64
	output     int64
}

func (t *Totals) add(s sample) {
	t.Requests++
	t.Input += s.input
	t.CacheWrite += s.cacheWrite
	t.CacheRead += s.cacheRead
	t.Output += s.output
	t.Total += s.input + s.cacheWrite + s.cacheRead + s.output
}

// summarize sums samples into the three windows. A request later than now is
// not counted yet. "Today" starts at midnight in Beijing.
func summarize(samples []sample, now time.Time) TokenWindows {
	var windows TokenWindows
	midnight := clock.BeijingMidnight(now)
	week := now.Add(-7 * clock.Day)
	fiveHours := now.Add(-5 * time.Hour)
	for _, s := range samples {
		if s.at.After(now) {
			continue
		}
		if s.at.After(week) {
			windows.Last7d.add(s)
		}
		if !s.at.Before(midnight) {
			windows.Today.add(s)
		}
		if s.at.After(fiveHours) {
			windows.Last5h.add(s)
		}
	}
	return windows
}

// number reads a JSON number, or 0 for anything else.
func number(value any) int64 {
	n, ok := value.(float64)
	if !ok {
		return 0
	}
	return int64(n)
}

// eachLine calls fn with each line of r, without its newline. Lines are read
// one at a time, so a large log is never held in memory whole, and a line of
// any length arrives whole.
func eachLine(r io.Reader, fn func(line []byte)) error {
	reader := bufio.NewReaderSize(r, 64<<10)
	for {
		line, err := reader.ReadBytes('\n')
		if len(line) > 0 {
			fn(bytes.TrimSuffix(line, []byte("\n")))
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

// parseClaudeLog reads one Claude Code transcript. A response is logged once
// per content block, each line repeating the same usage, so the requests are
// keyed by message id.
func parseClaudeLog(r io.Reader) (map[string]sample, error) {
	samples := map[string]sample{}
	err := eachLine(r, func(line []byte) {
		// Cheap filter before parsing: most lines carry no usage.
		if !bytes.Contains(line, []byte(`"usage"`)) {
			return
		}
		var entry struct {
			Type      any `json:"type"`
			Timestamp any `json:"timestamp"`
			Message   *struct {
				ID    any            `json:"id"`
				Usage map[string]any `json:"usage"`
			} `json:"message"`
		}
		if json.Unmarshal(line, &entry) != nil || entry.Message == nil {
			return
		}
		id, _ := entry.Message.ID.(string)
		timestamp, _ := entry.Timestamp.(string)
		at, err := clock.Parse(timestamp)
		usage := entry.Message.Usage
		if entry.Type != "assistant" || usage == nil || id == "" || err != nil {
			return
		}
		samples[id] = sample{
			at:         at,
			input:      number(usage["input_tokens"]),
			cacheWrite: number(usage["cache_creation_input_tokens"]),
			cacheRead:  number(usage["cache_read_input_tokens"]),
			output:     number(usage["output_tokens"]),
		}
	})
	return samples, err
}

// codexLog is what one Codex session log holds.
type codexLog struct {
	samples []sample
	// limits is the most recent rate-limit snapshot in the file, if any.
	limits *Limits
}

// limitWindow reads one Codex or Claude rate-limit window. usedField names
// the field holding the percentage.
func limitWindow(raw json.RawMessage, usedField string) *LimitWindow {
	var fields map[string]any
	if json.Unmarshal(raw, &fields) != nil {
		return nil
	}
	used, usedOK := fields[usedField].(float64)
	resets, resetsOK := fields["resets_at"].(float64)
	if !usedOK || !resetsOK {
		return nil
	}
	// Seconds since the epoch, truncated to the millisecond as JavaScript's
	// Date does.
	return &LimitWindow{
		UsedPercent: used,
		ResetsAt:    instant(time.UnixMilli(int64(resets * 1000)).UTC()),
	}
}

// parseCodexLog reads one Codex session log.
func parseCodexLog(r io.Reader) (codexLog, error) {
	var log codexLog
	lastThreadTotal := int64(-1)
	err := eachLine(r, func(line []byte) {
		if !bytes.Contains(line, []byte(`"token_count"`)) {
			return
		}
		var entry struct {
			Timestamp any `json:"timestamp"`
			Payload   *struct {
				Type any `json:"type"`
				Info *struct {
					Total map[string]any `json:"total_token_usage"`
					Last  map[string]any `json:"last_token_usage"`
				} `json:"info"`
				RateLimits *struct {
					Primary   json.RawMessage `json:"primary"`
					Secondary json.RawMessage `json:"secondary"`
				} `json:"rate_limits"`
			} `json:"payload"`
		}
		if json.Unmarshal(line, &entry) != nil || entry.Payload == nil {
			return
		}
		timestamp, _ := entry.Timestamp.(string)
		at, err := clock.Parse(timestamp)
		if err != nil || entry.Payload.Type != "token_count" {
			return
		}

		if info := entry.Payload.Info; info != nil && info.Last != nil {
			threadTotal := number(info.Total["total_tokens"])
			// The event repeats when nothing new was spent; count each request once.
			if threadTotal != lastThreadTotal {
				lastThreadTotal = threadTotal
				// Codex reports cached tokens as part of the input figure.
				cached := number(info.Last["cached_input_tokens"])
				log.samples = append(log.samples, sample{
					at:         at,
					input:      max(0, number(info.Last["input_tokens"])-cached),
					cacheWrite: number(info.Last["cache_write_input_tokens"]),
					cacheRead:  cached,
					output:     number(info.Last["output_tokens"]),
				})
			}
		}

		if rate := entry.Payload.RateLimits; rate != nil {
			log.limits = &Limits{
				FiveHour:   limitWindow(rate.Primary, "used_percent"),
				SevenDay:   limitWindow(rate.Secondary, "used_percent"),
				CapturedAt: instant(at),
			}
		}
	})
	return log, err
}

// dropExpired forgets the windows whose reset time has passed, since they no
// longer describe current usage. It returns nil when none is left.
func dropExpired(limits *Limits, now time.Time) *Limits {
	if limits == nil {
		return nil
	}
	live := func(window *LimitWindow) *LimitWindow {
		if window == nil || !time.Time(window.ResetsAt).After(now) {
			return nil
		}
		return window
	}
	result := *limits
	result.FiveHour = live(limits.FiveHour)
	result.SevenDay = live(limits.SevenDay)
	if result.FiveHour == nil && result.SevenDay == nil {
		return nil
	}
	return &result
}

// fileCache keeps what parsing made of each log file. A file is parsed again
// only when its modification time or size changes.
type fileCache[T any] struct {
	mu    sync.Mutex
	files map[string]cachedFile[T]
}

type cachedFile[T any] struct {
	stamp string
	value T
}

// scan parses the .jsonl files under root that changed within the lookback
// and returns one value per file. A root that does not exist means the tool
// is not installed, and gives no files.
func (c *fileCache[T]) scan(root string, now time.Time, parse func(io.Reader) (T, error)) []T {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.files == nil {
		c.files = map[string]cachedFile[T]{}
	}
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		return nil
	}

	var results []T
	seen := map[string]bool{}
	cutoff := now.Add(-logLookback)
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		// Hidden files and folders are skipped, as they always were.
		if path != root && strings.HasPrefix(d.Name(), ".") {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() || !strings.HasSuffix(d.Name(), ".jsonl") {
			return nil
		}
		info, err := fileInfo(path, d)
		if err != nil || !info.Mode().IsRegular() || info.ModTime().Before(cutoff) {
			return nil
		}
		seen[path] = true
		stamp := fmt.Sprintf("%d:%d", info.ModTime().UnixNano(), info.Size())
		if cached, ok := c.files[path]; ok && cached.stamp == stamp {
			results = append(results, cached.value)
			return nil
		}
		value, err := parseFile(path, parse)
		if err != nil {
			return nil // unreadable now: skipped, and not remembered
		}
		c.files[path] = cachedFile[T]{stamp: stamp, value: value}
		results = append(results, value)
		return nil
	})

	// Forget files that aged out or were deleted.
	for path := range c.files {
		if !seen[path] {
			delete(c.files, path)
		}
	}
	return results
}

// fileInfo describes a directory entry, following a symbolic link to its target.
func fileInfo(path string, d fs.DirEntry) (fs.FileInfo, error) {
	if d.Type()&fs.ModeSymlink != 0 {
		return os.Stat(path)
	}
	return d.Info()
}

func parseFile[T any](path string, parse func(io.Reader) (T, error)) (T, error) {
	f, err := os.Open(path)
	if err != nil {
		var zero T
		return zero, err
	}
	defer f.Close()
	return parse(f)
}

// readClaudeUsage sums the Claude Code transcripts under the Claude home. found
// is false when there are none.
func (s *Service) readClaudeUsage(now time.Time) (found bool, tokens TokenWindows) {
	logs := s.claudeFiles.scan(filepath.Join(s.claudeHome, "projects"), now, parseClaudeLog)
	// A resumed session can repeat a message in a second file.
	unique := map[string]sample{}
	for _, log := range logs {
		for id, value := range log {
			unique[id] = value
		}
	}
	samples := make([]sample, 0, len(unique))
	for _, value := range unique {
		samples = append(samples, value)
	}
	return len(logs) > 0, summarize(samples, now)
}

// readCodexUsage sums the Codex sessions under the Codex home and takes the
// newest rate-limit snapshot among them.
func (s *Service) readCodexUsage(now time.Time) (found bool, tokens TokenWindows, limits *Limits) {
	logs := s.codexFiles.scan(filepath.Join(s.codexHome, "sessions"), now, parseCodexLog)
	var samples []sample
	var latest *Limits
	for _, log := range logs {
		samples = append(samples, log.samples...)
		if log.limits != nil && (latest == nil || time.Time(log.limits.CapturedAt).After(time.Time(latest.CapturedAt))) {
			latest = log.limits
		}
	}
	return len(logs) > 0, summarize(samples, now), dropExpired(latest, now)
}
