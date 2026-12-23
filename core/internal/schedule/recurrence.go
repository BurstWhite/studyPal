package schedule

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Rule is the subset of RFC 5545 recurrence studyPal creates and understands:
// FREQ=DAILY|WEEKLY with optional INTERVAL, UNTIL and COUNT.
//
// Occurrences are spaced by exact multiples of 24 hours, which keeps the wall
// clock time stable in zones without daylight saving (the app targets
// Asia/Shanghai).
type Rule struct {
	Freq     string // DAILY | WEEKLY
	Interval int
	// Until is the last instant (inclusive) at which an occurrence may start;
	// zero means no end.
	Until time.Time
	// Count limits the number of occurrences; 0 means no limit.
	Count int
}

// maxStepDays caps the spacing of occurrences. A longer step already leads past
// the year 9999, and the cap keeps the arithmetic from overflowing.
const maxStepDays = 10_000_000

// Occurrence is one concrete span of an event.
type Occurrence struct{ Start, End time.Time }

var untilPattern = regexp.MustCompile(`^\d{8}(T\d{6}Z)?$`)

func parseUntil(value string) (time.Time, error) {
	if untilPattern.MatchString(value) {
		if len(value) == 8 {
			value += "T235959Z" // a date covers that whole day
		}
		if at, err := time.Parse("20060102T150405Z", value); err == nil {
			return at, nil
		}
	}
	return time.Time{}, fmt.Errorf("Unsupported UNTIL value: %s", value)
}

// ParseRule reads an RRULE value, rejecting anything Expand cannot honour.
func ParseRule(rrule string) (Rule, error) {
	rule := Rule{Interval: 1}
	if len(rrule) >= 6 && strings.EqualFold(rrule[:6], "RRULE:") {
		rrule = rrule[6:]
	}
	for _, part := range strings.Split(rrule, ";") {
		key, value, ok := strings.Cut(part, "=")
		if !ok || key == "" {
			return rule, fmt.Errorf("Malformed rule: %s", rrule)
		}
		var err error
		switch key = strings.ToUpper(key); key {
		case "FREQ":
			rule.Freq = value
		case "INTERVAL":
			if rule.Interval, err = strconv.Atoi(value); err != nil || rule.Interval < 1 {
				return rule, fmt.Errorf("Invalid INTERVAL: %s", value)
			}
		case "UNTIL":
			if rule.Until, err = parseUntil(value); err != nil {
				return rule, err
			}
		case "COUNT":
			if rule.Count, err = strconv.Atoi(value); err != nil || rule.Count < 1 {
				return rule, fmt.Errorf("Invalid COUNT: %s", value)
			}
		default:
			return rule, fmt.Errorf("Unsupported rule part: %s", key)
		}
	}
	if rule.Freq != "DAILY" && rule.Freq != "WEEKLY" {
		freq := rule.Freq
		if freq == "" {
			freq = "(missing)"
		}
		return rule, fmt.Errorf("Unsupported FREQ: %s", freq)
	}
	return rule, nil
}

// Expand lists the occurrences that overlap the half-open range [from, to).
// An event without a rule yields itself when it overlaps.
func Expand(start, end time.Time, rrule *string, from, to time.Time) ([]Occurrence, error) {
	duration := end.Sub(start)
	overlaps := func(s time.Time) bool { return s.Before(to) && s.Add(duration).After(from) }

	if rrule == nil || *rrule == "" {
		if overlaps(start) {
			return []Occurrence{{start, end}}, nil
		}
		return nil, nil
	}
	rule, err := ParseRule(*rrule)
	if err != nil {
		return nil, err
	}
	days := min(rule.Interval, maxStepDays)
	if rule.Freq == "WEEKLY" {
		days *= 7
	}
	// Skip straight to the first occurrence that can still overlap the range.
	// Seconds and calendar days are used because a time.Duration cannot span
	// more than about 292 years.
	index := max(0, int((from.Unix()-end.Unix())/(int64(days)*86400)))
	var result []Occurrence
	for ; ; index++ {
		s := start.UTC().AddDate(0, 0, index*days).In(start.Location())
		if !s.Before(to) || (rule.Count > 0 && index >= rule.Count) ||
			(!rule.Until.IsZero() && s.After(rule.Until)) {
			return result, nil
		}
		if overlaps(s) {
			result = append(result, Occurrence{s, s.Add(duration)})
		}
	}
}
