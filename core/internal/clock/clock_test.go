package clock

import (
	"testing"
	"time"
)

func TestParseReadsEveryFormatTheAppStores(t *testing.T) {
	// Expected instants are the ones JavaScript's Date gives for the same text.
	cases := map[string]string{
		"2026-11-10T14:00:00+08:00":     "2026-11-10T06:00:00Z",
		"2026-11-10T06:00:00Z":          "2026-11-10T06:00:00Z",
		"2026-11-10T06:00Z":             "2026-11-10T06:00:00Z",
		"2026-11-10T06:00:00.500Z":      "2026-11-10T06:00:00.5Z",
		"2026-11-10T14:00:00.250+08:00": "2026-11-10T06:00:00.25Z",
		"2026-11-10":                    "2026-11-10T00:00:00Z",
		"2026-11-10T06:00:00.000-05:00": "2026-11-10T11:00:00Z",
	}
	for text, want := range cases {
		got, err := Parse(text)
		if err != nil {
			t.Errorf("Parse(%q): %v", text, err)
			continue
		}
		if got.UTC().Format(time.RFC3339Nano) != want {
			t.Errorf("Parse(%q) = %s, want %s", text, got.UTC().Format(time.RFC3339Nano), want)
		}
	}
}

func TestParseReadsBareTimesInTheMachineZone(t *testing.T) {
	// A time without an offset is local to the machine, as in JavaScript.
	for _, text := range []string{"2026-11-10T14:00:00", "2026-11-10T14:00", "2026-11-10 14:00:00", "2026-11-10 14:00"} {
		got, err := Parse(text)
		if err != nil {
			t.Fatalf("Parse(%q): %v", text, err)
		}
		want := time.Date(2026, 11, 10, 14, 0, 0, 0, time.Local)
		if !got.Equal(want) {
			t.Errorf("Parse(%q) = %s, want %s", text, got, want)
		}
	}
}

func TestParseRejectsWhatIsNotAnInstant(t *testing.T) {
	for _, text := range []string{"", "not a time", "2026-13-01T00:00:00Z", "2026-11-10T25:00:00+08:00"} {
		if _, err := Parse(text); err == nil {
			t.Errorf("Parse(%q) succeeded, want an error", text)
		}
	}
}

func TestFormatting(t *testing.T) {
	at := time.Date(2026, 11, 10, 6, 0, 0, 500_000_000, time.UTC)
	if got := ISO(at); got != "2026-11-10T06:00:00.500Z" {
		t.Errorf("ISO = %s", got)
	}
	if got := Seconds(at); got != "2026-11-10T06:00:00Z" {
		t.Errorf("Seconds = %s, want the fraction dropped", got)
	}
	if got := BeijingISO(at); got != "2026-11-10T14:00:00+08:00" {
		t.Errorf("BeijingISO = %s", got)
	}
}

func TestBeijingMidnightIsTheStartOfTheBeijingDay(t *testing.T) {
	cases := map[string]string{
		// 17:00 UTC is already the next day in Beijing.
		"2026-11-09T17:00:00Z": "2026-11-10T00:00:00+08:00",
		// One second earlier it is still the 9th in Beijing.
		"2026-11-09T15:59:59Z":      "2026-11-09T00:00:00+08:00",
		"2026-11-10T14:00:00+08:00": "2026-11-10T00:00:00+08:00",
	}
	for text, want := range cases {
		at, err := Parse(text)
		if err != nil {
			t.Fatal(err)
		}
		if got := BeijingISO(BeijingMidnight(at)); got != want {
			t.Errorf("BeijingMidnight(%s) = %s, want %s", text, got, want)
		}
	}
}

func TestDayIsTwentyFourHours(t *testing.T) {
	if Day != 24*time.Hour {
		t.Errorf("Day = %s", Day)
	}
}

// Deliberate difference: JavaScript's Date rolled 30 February over to 2 March.
// A date that does not exist is refused instead of silently moved.
func TestParseRefusesImpossibleDays(t *testing.T) {
	if at, err := Parse("2027-02-30T08:00:00+08:00"); err == nil {
		t.Errorf("parsed as %s", ISO(at))
	}
}
