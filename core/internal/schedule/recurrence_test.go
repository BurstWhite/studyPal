package schedule

import (
	"reflect"
	"testing"
	"time"

	"github.com/BurstWhite/studyPal/core/internal/clock"
)

func at(t *testing.T, text string) time.Time {
	t.Helper()
	value, err := clock.Parse(text)
	if err != nil {
		t.Fatalf("Parse(%q): %v", text, err)
	}
	return value
}

func rule(text string) *string { return &text }

// starts lists the start instants of occurrences as ISO strings, which keeps
// failure messages readable.
func starts(occurrences []Occurrence) []string {
	list := []string{}
	for _, occurrence := range occurrences {
		list = append(list, clock.ISO(occurrence.Start))
	}
	return list
}

func mustExpand(t *testing.T, start, end string, rrule *string, from, to string) []Occurrence {
	t.Helper()
	occurrences, err := Expand(at(t, start), at(t, end), rrule, at(t, from), at(t, to))
	if err != nil {
		t.Fatalf("Expand: %v", err)
	}
	return occurrences
}

func TestParseRuleReadsTheSupportedParts(t *testing.T) {
	got, err := ParseRule("FREQ=WEEKLY;INTERVAL=2;UNTIL=20261231T155959Z")
	if err != nil {
		t.Fatal(err)
	}
	want := Rule{Freq: "WEEKLY", Interval: 2, Until: at(t, "2026-12-31T15:59:59Z")}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ParseRule = %+v, want %+v", got, want)
	}

	count, err := ParseRule("FREQ=DAILY;COUNT=3")
	if err != nil || count.Freq != "DAILY" || count.Interval != 1 || count.Count != 3 {
		t.Errorf("ParseRule(COUNT) = %+v, %v", count, err)
	}
}

func TestParseRuleAcceptsTheRRULEPrefixAndLowerCaseKeysOnly(t *testing.T) {
	got, err := ParseRule("rrule:FREQ=WEEKLY;interval=3")
	if err != nil || got.Freq != "WEEKLY" || got.Interval != 3 {
		t.Errorf("ParseRule = %+v, %v", got, err)
	}
	// Keys are case-insensitive but the FREQ value is not, as in the old code.
	if _, err := ParseRule("FREQ=daily"); err == nil {
		t.Error("lower-case FREQ value was accepted")
	}
}

func TestDateOnlyUntilIncludesThatWholeDay(t *testing.T) {
	got, err := ParseRule("FREQ=DAILY;UNTIL=20261115")
	if err != nil {
		t.Fatal(err)
	}
	if want := at(t, "2026-11-15T23:59:59Z"); !got.Until.Equal(want) {
		t.Errorf("Until = %s, want %s", got.Until, want)
	}
}

func TestParseRuleRejectsWhatItCannotExpand(t *testing.T) {
	for _, text := range []string{
		"FREQ=MONTHLY",
		"FREQ=WEEKLY;BYDAY=MO,WE",
		"FREQ=WEEKLY;INTERVAL=0",
		"FREQ=DAILY;COUNT=0",
		"FREQ=DAILY;UNTIL=2026-11-15",
		"INTERVAL=2",
		"FREQ",
		"",
	} {
		if _, err := ParseRule(text); err == nil {
			t.Errorf("ParseRule(%q) succeeded, want an error", text)
		}
	}
}

func TestSingleEventAppearsOnlyWhenItOverlapsTheRange(t *testing.T) {
	const start, end = "2026-11-10T09:00:00+08:00", "2026-11-10T10:00:00+08:00"
	if got := starts(mustExpand(t, start, end, nil, "2026-11-10T00:00:00+08:00", "2026-11-11T00:00:00+08:00")); len(got) != 1 {
		t.Errorf("inside the range: %v", got)
	}
	if got := mustExpand(t, start, end, nil, "2026-11-11T00:00:00+08:00", "2026-11-12T00:00:00+08:00"); len(got) != 0 {
		t.Errorf("the day after: %v", got)
	}
	// Touching the range boundary is not an overlap, on either side.
	if got := mustExpand(t, start, end, nil, end, "2026-11-11T00:00:00+08:00"); len(got) != 0 {
		t.Errorf("starting where the event ends: %v", got)
	}
	if got := mustExpand(t, start, end, nil, "2026-11-10T00:00:00+08:00", start); len(got) != 0 {
		t.Errorf("ending where the event starts: %v", got)
	}
}

func TestEmptyRuleMeansNoRecurrence(t *testing.T) {
	const start, end = "2026-11-10T09:00:00+08:00", "2026-11-10T10:00:00+08:00"
	got := mustExpand(t, start, end, rule(""), "2026-11-10T00:00:00+08:00", "2026-11-30T00:00:00+08:00")
	if len(got) != 1 {
		t.Errorf("an empty rule gave %d occurrences, want the event itself", len(got))
	}
}

func TestWeeklyEventRepeatsOnTheSameWeekdayInsideTheRange(t *testing.T) {
	got := mustExpand(t, "2026-09-14T08:00:00+08:00", "2026-09-14T09:35:00+08:00", rule("FREQ=WEEKLY"),
		"2026-11-09T00:00:00+08:00", "2026-11-23T00:00:00+08:00")
	if want := []string{"2026-11-09T00:00:00.000Z", "2026-11-16T00:00:00.000Z"}; !reflect.DeepEqual(starts(got), want) {
		t.Fatalf("starts = %v, want %v", starts(got), want)
	}
	if want := at(t, "2026-11-09T09:35:00+08:00"); !got[0].End.Equal(want) {
		t.Errorf("first end = %s, want %s", got[0].End, want)
	}
}

func TestBiweeklyEventSkipsTheOffWeeks(t *testing.T) {
	got := mustExpand(t, "2026-11-02T08:00:00+08:00", "2026-11-02T09:00:00+08:00", rule("FREQ=WEEKLY;INTERVAL=2"),
		"2026-11-01T00:00:00+08:00", "2026-12-01T00:00:00+08:00")
	want := []string{"2026-11-02T00:00:00.000Z", "2026-11-16T00:00:00.000Z", "2026-11-30T00:00:00.000Z"}
	if !reflect.DeepEqual(starts(got), want) {
		t.Errorf("starts = %v, want %v", starts(got), want)
	}
}

func TestDailyIntervalSpacesOccurrencesByThatManyDays(t *testing.T) {
	got := mustExpand(t, "2026-11-01T08:00:00+08:00", "2026-11-01T09:00:00+08:00", rule("FREQ=DAILY;INTERVAL=3"),
		"2026-11-01T00:00:00+08:00", "2026-11-12T00:00:00+08:00")
	want := []string{"2026-11-01T00:00:00.000Z", "2026-11-04T00:00:00.000Z", "2026-11-07T00:00:00.000Z", "2026-11-10T00:00:00.000Z"}
	if !reflect.DeepEqual(starts(got), want) {
		t.Errorf("starts = %v, want %v", starts(got), want)
	}
}

func TestCountEndsTheSeries(t *testing.T) {
	const start, end = "2026-11-01T08:00:00+08:00", "2026-11-01T09:00:00+08:00"
	const from, to = "2026-11-01T00:00:00+08:00", "2026-12-01T00:00:00+08:00"
	if got := mustExpand(t, start, end, rule("FREQ=DAILY;COUNT=3"), from, to); len(got) != 3 {
		t.Errorf("COUNT=3 gave %d occurrences", len(got))
	}
	// COUNT counts from the start of the series, not from the window.
	got := mustExpand(t, start, end, rule("FREQ=DAILY;COUNT=3"), "2026-11-03T00:00:00+08:00", "2026-11-10T00:00:00+08:00")
	if want := []string{"2026-11-03T00:00:00.000Z"}; !reflect.DeepEqual(starts(got), want) {
		t.Errorf("window after the second occurrence: %v, want %v", starts(got), want)
	}
	if got := mustExpand(t, start, end, rule("FREQ=DAILY;COUNT=3"), "2026-11-10T00:00:00+08:00", to); len(got) != 0 {
		t.Errorf("a range entirely after the series: %v", got)
	}
}

func TestUntilEndsTheSeriesInBothForms(t *testing.T) {
	const start, end = "2026-11-01T08:00:00+08:00", "2026-11-01T09:00:00+08:00"
	const from, to = "2026-11-01T00:00:00+08:00", "2026-12-01T00:00:00+08:00"
	// 00:00Z is 08:00 Beijing, so this UTC UNTIL includes the 5th.
	utc := mustExpand(t, start, end, rule("FREQ=DAILY;UNTIL=20261105T000000Z"), from, to)
	if len(utc) != 5 {
		t.Errorf("UTC UNTIL gave %d occurrences, want 5", len(utc))
	}
	// A date-only UNTIL covers its whole day, so the 5th is included too.
	date := mustExpand(t, start, end, rule("FREQ=DAILY;UNTIL=20261105"), from, to)
	if len(date) != 5 {
		t.Errorf("date UNTIL gave %d occurrences, want 5", len(date))
	}
	// One second earlier the 5th drops out.
	almost := mustExpand(t, start, end, rule("FREQ=DAILY;UNTIL=20261104T235959Z"), from, to)
	if len(almost) != 4 {
		t.Errorf("UNTIL just before the 5th gave %d occurrences, want 4", len(almost))
	}
}

func TestOccurrenceStartingOnTheUntilInstantIsKept(t *testing.T) {
	got := mustExpand(t, "2026-11-01T08:00:00+08:00", "2026-11-01T09:00:00+08:00", rule("FREQ=DAILY;UNTIL=20261105T000000Z"),
		"2026-11-05T00:00:00+08:00", "2026-11-06T00:00:00+08:00")
	if want := []string{"2026-11-05T00:00:00.000Z"}; !reflect.DeepEqual(starts(got), want) {
		t.Errorf("starts = %v, want %v", starts(got), want)
	}
}

func TestAnOccurrenceThatStartedBeforeTheRangeButRunsIntoItIsKept(t *testing.T) {
	// Each day's occurrence runs 23:00 to 01:00 and so reaches into the next day.
	got := mustExpand(t, "2026-11-01T23:00:00+08:00", "2026-11-02T01:00:00+08:00", rule("FREQ=DAILY"),
		"2026-11-05T00:00:00+08:00", "2026-11-06T00:00:00+08:00")
	if len(got) != 2 {
		t.Errorf("occurrences = %v, want the one running into the 5th and the one starting on the 5th", starts(got))
	}
	// An occurrence that ends exactly where the window starts is not kept.
	got = mustExpand(t, "2026-11-01T23:00:00+08:00", "2026-11-02T01:00:00+08:00", rule("FREQ=DAILY"),
		"2026-11-06T01:00:00+08:00", "2026-11-06T02:00:00+08:00")
	if len(got) != 0 {
		t.Errorf("occurrences that ended before the window = %v", starts(got))
	}
}

func TestAllDayOccurrencesKeepTheirLength(t *testing.T) {
	// An all-day event is stored as midnight to midnight in Beijing time.
	got := mustExpand(t, "2026-11-12T00:00:00+08:00", "2026-11-14T00:00:00+08:00", rule("FREQ=WEEKLY"),
		"2026-11-19T00:00:00+08:00", "2026-11-20T00:00:00+08:00")
	if len(got) != 1 {
		t.Fatalf("occurrences = %v", starts(got))
	}
	if d := got[0].End.Sub(got[0].Start); d != 48*time.Hour {
		t.Errorf("duration = %s, want 48h", d)
	}
}

func TestDailySeriesCrossesMonthEndsWithoutSkippingOrRepeating(t *testing.T) {
	// 2027 is not a leap year: February has 28 days.
	got := mustExpand(t, "2027-02-27T08:00:00+08:00", "2027-02-27T09:00:00+08:00", rule("FREQ=DAILY"),
		"2027-02-27T00:00:00+08:00", "2027-03-03T00:00:00+08:00")
	want := []string{"2027-02-27T00:00:00.000Z", "2027-02-28T00:00:00.000Z", "2027-03-01T00:00:00.000Z", "2027-03-02T00:00:00.000Z"}
	if !reflect.DeepEqual(starts(got), want) {
		t.Errorf("starts = %v, want %v", starts(got), want)
	}
}

func TestWindowLongAfterTheSeriesStartsIsExpandedFromTheRightOccurrence(t *testing.T) {
	// Weekly from Monday 2026-09-14 08:00. 2030-01-07 is a Monday.
	got := mustExpand(t, "2026-09-14T08:00:00+08:00", "2026-09-14T09:35:00+08:00", rule("FREQ=WEEKLY"),
		"2030-01-07T00:00:00+08:00", "2030-01-14T00:00:00+08:00")
	if want := []string{"2030-01-07T00:00:00.000Z"}; !reflect.DeepEqual(starts(got), want) {
		t.Errorf("starts = %v, want %v", starts(got), want)
	}
}

func TestWindowWithinTwoHundredNinetyYearsOfTheSeriesIsExact(t *testing.T) {
	// Spans this long still fit in a time.Duration.
	got := mustExpand(t, "2026-09-14T08:00:00+08:00", "2026-09-14T09:00:00+08:00", rule("FREQ=DAILY"),
		"2290-01-02T00:00:00+08:00", "2290-01-03T00:00:00+08:00")
	if len(got) != 1 {
		t.Fatalf("occurrences = %v, want exactly one", starts(got))
	}
	if want := at(t, "2290-01-02T08:00:00+08:00"); !got[0].Start.Equal(want) {
		t.Errorf("start = %s, want %s", got[0].Start, want)
	}
}

// A window centuries away is beyond what a time.Duration can span.
func TestWindowFarAfterTheSeriesIsExpandedWithoutHanging(t *testing.T) {
	got := mustExpand(t, "2026-09-14T08:00:00+08:00", "2026-09-14T09:00:00+08:00", rule("FREQ=DAILY"),
		"2400-01-02T00:00:00+08:00", "2400-01-03T00:00:00+08:00")
	if len(got) != 1 {
		t.Fatalf("occurrences = %v, want exactly one", starts(got))
	}
	if want := at(t, "2400-01-02T08:00:00+08:00"); !got[0].Start.Equal(want) {
		t.Errorf("start = %s, want %s", got[0].Start, want)
	}
}

func TestExpandWithAStartAfterTheWindowGivesNothing(t *testing.T) {
	got := mustExpand(t, "2026-11-10T09:00:00+08:00", "2026-11-10T10:00:00+08:00", rule("FREQ=DAILY"),
		"2026-11-01T00:00:00+08:00", "2026-11-05T00:00:00+08:00")
	if len(got) != 0 {
		t.Errorf("occurrences = %v", starts(got))
	}
}

func TestHugeIntervalDoesNotOverflow(t *testing.T) {
	got := mustExpand(t, "2026-09-14T08:00:00+08:00", "2026-09-14T09:00:00+08:00",
		rule("FREQ=WEEKLY;INTERVAL=9223372036854775807"), "2026-09-01T00:00:00+08:00", "2027-09-01T00:00:00+08:00")
	if len(got) != 1 {
		t.Errorf("occurrences = %v, want only the first", starts(got))
	}
}
