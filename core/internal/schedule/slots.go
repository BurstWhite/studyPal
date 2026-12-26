package schedule

import (
	"sort"
	"time"

	"github.com/BurstWhite/studyPal/core/internal/clock"
)

// Slots fall inside this window of each Beijing day.
const (
	dayStartHour = 8
	dayEndHour   = 22
)

// Interval is a span of time.
type Interval struct{ Start, End time.Time }

// MergeIntervals sorts intervals and joins the ones that overlap or touch.
func MergeIntervals(intervals []Interval) []Interval {
	var sorted, merged []Interval
	for _, interval := range intervals {
		if interval.End.After(interval.Start) {
			sorted = append(sorted, interval)
		}
	}
	sort.SliceStable(sorted, func(a, b int) bool { return sorted[a].Start.Before(sorted[b].Start) })
	for _, interval := range sorted {
		if n := len(merged); n > 0 && !interval.Start.After(merged[n-1].End) {
			if interval.End.After(merged[n-1].End) {
				merged[n-1].End = interval.End
			}
		} else {
			merged = append(merged, interval)
		}
	}
	return merged
}

func later(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func earlier(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

// FreeSlots returns the free intervals within [from, to), limited to the
// waking window of each day and to gaps of at least minimum.
func FreeSlots(busy []Interval, from, to time.Time, minimum time.Duration) []Interval {
	taken := MergeIntervals(busy)
	slots := []Interval{}
	for day := clock.BeijingMidnight(from); day.Before(to); day = day.Add(clock.Day) {
		cursor := later(day.Add(dayStartHour*time.Hour), from)
		windowEnd := earlier(day.Add(dayEndHour*time.Hour), to)
		push := func(end time.Time) {
			if end.Sub(cursor) >= minimum {
				slots = append(slots, Interval{cursor, end})
			}
		}
		for _, interval := range taken {
			if !interval.End.After(cursor) {
				continue
			}
			if !interval.Start.Before(windowEnd) {
				break
			}
			push(earlier(interval.Start, windowEnd))
			cursor = later(cursor, interval.End)
		}
		if cursor.Before(windowEnd) {
			push(windowEnd)
		}
	}
	return slots
}
