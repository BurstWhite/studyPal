package zju

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/BurstWhite/studyPal/core/internal/clock"
)

// calendarBase publishes one calendar per term. It is run by the Celechron
// project; ZJU itself offers no machine-readable calendar.
const calendarBase = "http://calendar.celechron.top/"

const dateLayout = "2006-01-02"

// maxBreak: periods further apart are separate sittings (lunch, dinner).
const maxBreak = 20 * time.Minute

type half struct{ start, end time.Time } // dates at midnight UTC, inclusive

// schoolCalendar is what turns weekly slots into dated classes.
type schoolCalendar struct {
	// periods[n] is the [start, end] of class period n as HH:MM; 0 is unused.
	periods [][2]string
	halves  [2]half
	// holidays have no classes and no make-up day.
	holidays map[string]bool
	// swaps: days whose classes move to another day, in both directions.
	swaps map[string]string
}

type classDate struct{ date, startsAt, endsAt string }

var clockTime = regexp.MustCompile(`^\d{2}:\d{2}$`)

func compactDate(text string) (time.Time, error) {
	at, err := time.Parse("20060102", text)
	if err != nil {
		return at, fmt.Errorf("校历日期格式无效：%s", text)
	}
	return at, nil
}

func parseSchoolCalendar(raw []byte) (*schoolCalendar, error) {
	var config struct {
		SessionTime [][]string     `json:"sessionTime"`
		StartEnd    []string       `json:"startEnd"`
		Holiday     map[string]any `json:"holiday"`
		Exchange    map[string]any `json:"exchange"`
	}
	if err := json.Unmarshal(raw, &config); err != nil {
		return nil, errors.New("校历格式无法识别")
	}
	if len(config.StartEnd) != 4 {
		return nil, errors.New("校历缺少四个学期起止日期")
	}
	var bounds [4]time.Time
	for i, text := range config.StartEnd {
		at, err := compactDate(text)
		if err != nil {
			return nil, err
		}
		bounds[i] = at
	}
	if len(config.SessionTime) < 2 {
		return nil, errors.New("校历缺少节次时间")
	}
	calendar := &schoolCalendar{
		halves:   [2]half{{bounds[0], bounds[1]}, {bounds[2], bounds[3]}},
		holidays: map[string]bool{}, swaps: map[string]string{},
	}
	for _, pair := range config.SessionTime {
		if len(pair) != 2 || !clockTime.MatchString(pair[0]) || !clockTime.MatchString(pair[1]) {
			return nil, errors.New("校历节次时间格式无效")
		}
		calendar.periods = append(calendar.periods, [2]string{pair[0], pair[1]})
	}
	for day := range config.Holiday {
		at, err := compactDate(day)
		if err != nil {
			return nil, err
		}
		calendar.holidays[at.Format(dateLayout)] = true
	}
	// In order of date, so that the outcome never depends on map iteration.
	for _, key := range slices.Sorted(maps.Keys(config.Exchange)) {
		if len(key) != 16 {
			continue
		}
		first, errFirst := compactDate(key[:8])
		second, errSecond := compactDate(key[8:])
		if errFirst != nil || errSecond != nil {
			continue
		}
		a, b := first.Format(dateLayout), second.Format(dateLayout)
		calendar.swaps[a], calendar.swaps[b] = b, a
	}
	return calendar, nil
}

// fetchSchoolCalendar reads a term such as "2026-2027-1"; nil when it has not
// been published yet.
func fetchSchoolCalendar(transport http.RoundTripper, term string) (*schoolCalendar, error) {
	client := &http.Client{Transport: transport, Timeout: requestTimeout}
	response, err := client.Get(calendarBase + term + ".json")
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, err
	}
	if response.StatusCode == http.StatusNotFound || strings.Contains(string(body), "<Code>NoSuchKey</Code>") {
		return nil, nil
	}
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("校历接口返回 HTTP %d", response.StatusCode)
	}
	return parseSchoolCalendar(body)
}

func weekday(day time.Time) int { return (int(day.Weekday())+6)%7 + 1 }

// expand lists every date a slot meets on. Week parity restarts at "odd" in
// each half of the term and flips every Monday.
func (c *schoolCalendar) expand(s slot) []classDate {
	last := s.firstPeriod + s.periodCount - 1
	if last >= len(c.periods) {
		return nil
	}
	var dates []string
	for i, runs := range []bool{s.firstHalf, s.secondHalf} {
		if !runs {
			continue
		}
		odd := true
		for day := c.halves[i].start; !day.After(c.halves[i].end); day = day.AddDate(0, 0, 1) {
			if weekday(day) == 1 && !day.Equal(c.halves[i].start) {
				odd = !odd
			}
			if weekday(day) != s.dayOfWeek || (odd && !s.oddWeeks) || (!odd && !s.evenWeeks) {
				continue
			}
			date := day.Format(dateLayout)
			if c.holidays[date] {
				continue
			}
			if moved, ok := c.swaps[date]; ok {
				date = moved
			}
			dates = append(dates, date)
		}
	}
	slices.Sort(dates)
	var classes []classDate
	for _, date := range dates {
		classes = append(classes, classDate{date,
			fmt.Sprintf("%sT%s:00+08:00", date, c.periods[s.firstPeriod][0]),
			fmt.Sprintf("%sT%s:00+08:00", date, c.periods[last][1])})
	}
	return classes
}

// academicYear is the year ("2026-2027") that now falls in, Beijing time; it
// turns over in September.
func academicYear(now time.Time) string {
	local := now.In(clock.Beijing)
	start := local.Year()
	if local.Month() < time.September {
		start--
	}
	return fmt.Sprintf("%d-%d", start, start+1)
}

// joinAdjacent joins slots the academic system reports separately although
// they are one sitting of the same course: for example period 6 on its own
// followed by periods 7–8, same room, same weeks. Slots separated by more than
// a short break stay apart, so a morning class never fuses with an afternoon
// one.
func (c *schoolCalendar) joinAdjacent(slots []slot) []slot {
	sorted := slices.Clone(slots)
	sort.SliceStable(sorted, func(a, b int) bool {
		if sorted[a].dayOfWeek != sorted[b].dayOfWeek {
			return sorted[a].dayOfWeek < sorted[b].dayOfWeek
		}
		return sorted[a].firstPeriod < sorted[b].firstPeriod
	})
	shortBreak := func(before, after int) bool {
		if before >= len(c.periods) || after >= len(c.periods) {
			return false
		}
		end, errEnd := time.Parse("15:04", c.periods[before][1])
		start, errStart := time.Parse("15:04", c.periods[after][0])
		return errEnd == nil && errStart == nil && start.Sub(end) <= maxBreak
	}
	var joined []slot
next:
	for _, s := range sorted {
		for i := range joined {
			previous := joined[i]
			end := previous.firstPeriod + previous.periodCount
			same := previous
			same.firstPeriod, same.periodCount = s.firstPeriod, s.periodCount
			if same == s && end == s.firstPeriod {
				if shortBreak(end-1, s.firstPeriod) {
					joined[i].periodCount += s.periodCount
					continue next
				}
				break
			}
		}
		joined = append(joined, s)
	}
	return joined
}
