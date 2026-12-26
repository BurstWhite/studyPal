package schedule

import (
	"reflect"
	"testing"
	"time"

	"github.com/BurstWhite/studyPal/core/internal/clock"
)

// show formats intervals as "11-10T08:00→09:30", the way the old tests did.
func show(intervals []Interval) []string {
	list := []string{}
	for _, interval := range intervals {
		list = append(list, clock.BeijingISO(interval.Start)[5:16]+"→"+clock.BeijingISO(interval.End)[11:16])
	}
	return list
}

func span(t *testing.T, start, end string) Interval {
	t.Helper()
	return Interval{at(t, start), at(t, end)}
}

func TestMergeIntervalsJoinsOverlappingAndTouchingSpans(t *testing.T) {
	merged := MergeIntervals([]Interval{
		span(t, "2026-11-10T10:00:00+08:00", "2026-11-10T11:00:00+08:00"),
		span(t, "2026-11-10T08:00:00+08:00", "2026-11-10T09:00:00+08:00"),
		span(t, "2026-11-10T09:00:00+08:00", "2026-11-10T09:30:00+08:00"),
		span(t, "2026-11-10T10:30:00+08:00", "2026-11-10T12:00:00+08:00"),
	})
	if want := []string{"11-10T08:00→09:30", "11-10T10:00→12:00"}; !reflect.DeepEqual(show(merged), want) {
		t.Errorf("MergeIntervals = %v, want %v", show(merged), want)
	}
}

func TestMergeIntervalsDropsEmptySpansAndKeepsTheInputUntouched(t *testing.T) {
	input := []Interval{
		span(t, "2026-11-10T10:00:00+08:00", "2026-11-10T10:00:00+08:00"),
		span(t, "2026-11-10T12:00:00+08:00", "2026-11-10T11:00:00+08:00"),
		span(t, "2026-11-10T08:00:00+08:00", "2026-11-10T08:30:00+08:00"),
	}
	before := append([]Interval{}, input...)
	merged := MergeIntervals(input)
	if want := []string{"11-10T08:00→08:30"}; !reflect.DeepEqual(show(merged), want) {
		t.Errorf("MergeIntervals = %v, want %v", show(merged), want)
	}
	if !reflect.DeepEqual(input, before) {
		t.Error("MergeIntervals changed its input")
	}
	if got := MergeIntervals(nil); len(got) != 0 {
		t.Errorf("MergeIntervals(nil) = %v", got)
	}
}

func TestFreeSlotsAreTheGapsInsideEachDaysWindow(t *testing.T) {
	slots := FreeSlots([]Interval{
		span(t, "2026-11-10T08:00:00+08:00", "2026-11-10T09:35:00+08:00"),
		span(t, "2026-11-10T13:25:00+08:00", "2026-11-10T15:00:00+08:00"),
		span(t, "2026-11-11T07:00:00+08:00", "2026-11-11T23:00:00+08:00"),
	}, at(t, "2026-11-10T00:00:00+08:00"), at(t, "2026-11-12T00:00:00+08:00"), 30*time.Minute)
	// The second day is fully booked: its window 08:00 to 22:00 is covered.
	if want := []string{"11-10T09:35→13:25", "11-10T15:00→22:00"}; !reflect.DeepEqual(show(slots), want) {
		t.Errorf("FreeSlots = %v, want %v", show(slots), want)
	}
}

func TestFreeSlotsStartAtFromDropShortGapsAndHonourTheMinimum(t *testing.T) {
	busy := []Interval{span(t, "2026-11-10T10:20:00+08:00", "2026-11-10T21:30:00+08:00")}
	from, to := at(t, "2026-11-10T10:00:00+08:00"), at(t, "2026-11-11T00:00:00+08:00")
	if got := show(FreeSlots(busy, from, to, 30*time.Minute)); !reflect.DeepEqual(got, []string{"11-10T21:30→22:00"}) {
		t.Errorf("minimum 30 = %v", got)
	}
	if got := show(FreeSlots(busy, from, to, 20*time.Minute)); !reflect.DeepEqual(got, []string{"11-10T10:00→10:20", "11-10T21:30→22:00"}) {
		t.Errorf("minimum 20 = %v", got)
	}
	if got := FreeSlots(busy, from, to, 60*time.Minute); len(got) != 0 {
		t.Errorf("minimum 60 = %v", show(got))
	}
}

func TestAnEmptyCalendarGivesTheWholeWindowOfEveryDay(t *testing.T) {
	slots := FreeSlots(nil, at(t, "2026-11-10T00:00:00+08:00"), at(t, "2026-11-12T00:00:00+08:00"), 30*time.Minute)
	if want := []string{"11-10T08:00→22:00", "11-11T08:00→22:00"}; !reflect.DeepEqual(show(slots), want) {
		t.Errorf("FreeSlots = %v, want %v", show(slots), want)
	}
}

func TestFreeSlotsBeginWithTheDayContainingFromAndStopAtTo(t *testing.T) {
	// from is in the middle of the waking window; to cuts the last day short.
	slots := FreeSlots(nil, at(t, "2026-11-10T15:30:00+08:00"), at(t, "2026-11-11T12:00:00+08:00"), 30*time.Minute)
	if want := []string{"11-10T15:30→22:00", "11-11T08:00→12:00"}; !reflect.DeepEqual(show(slots), want) {
		t.Errorf("FreeSlots = %v, want %v", show(slots), want)
	}
}

func TestFreeSlotsFromTheSchedule(t *testing.T) {
	// The find_free_slots tool: busy time is what the events cover in the window.
	db := seededDB(t)
	from, to := at(t, "2026-11-10T00:00:00+08:00"), at(t, "2026-11-11T00:00:00+08:00")
	entries, err := ListEntries(db, from, to)
	if err != nil {
		t.Fatal(err)
	}
	var busy []Interval
	for _, entry := range entries {
		busy = append(busy, Interval{entry.From, entry.To})
	}
	slots := FreeSlots(busy, from, to, 60*time.Minute)
	if want := []string{"11-10T09:35→14:00", "11-10T15:00→22:00"}; !reflect.DeepEqual(show(slots), want) {
		t.Fatalf("FreeSlots = %v, want %v", show(slots), want)
	}
	if minutes := []int{Minutes(slots[0].Start, slots[0].End), Minutes(slots[1].Start, slots[1].End)}; !reflect.DeepEqual(minutes, []int{265, 420}) {
		t.Errorf("minutes = %v, want [265 420]", minutes)
	}
}
