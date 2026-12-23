// Package clock parses and formats the instants studyPal stores and exchanges.
package clock

import (
	"errors"
	"time"
)

// Beijing is the zone the app is built around: "8 o'clock" always means +08:00.
var Beijing = time.FixedZone("+08:00", 8*3600)

const Day = 24 * time.Hour

var errInvalid = errors.New("invalid time")

// zoned layouts carry an offset (or are defined as UTC); fractions of a second
// are accepted by time.Parse without being named.
var zoned = []string{"2006-01-02T15:04:05Z07:00", "2006-01-02T15:04Z07:00", "2006-01-02"}
var local = []string{"2006-01-02T15:04:05", "2006-01-02T15:04", "2006-01-02 15:04:05", "2006-01-02 15:04"}

// Parse reads an ISO 8601 instant. A bare date is midnight UTC; a time without
// an offset is in the machine's zone.
func Parse(text string) (time.Time, error) {
	for _, layout := range zoned {
		if at, err := time.Parse(layout, text); err == nil {
			return at, nil
		}
	}
	for _, layout := range local {
		if at, err := time.ParseInLocation(layout, text, time.Local); err == nil {
			return at, nil
		}
	}
	return time.Time{}, errInvalid
}

// ISO formats an instant in UTC with milliseconds: 2026-11-10T01:00:00.000Z.
func ISO(at time.Time) string { return at.UTC().Format("2006-01-02T15:04:05.000Z") }

// Seconds formats an instant in UTC to the second: 2026-11-10T01:00:00Z.
func Seconds(at time.Time) string { return at.UTC().Format("2006-01-02T15:04:05Z") }

// BeijingISO formats an instant in Beijing time: 2026-11-10T09:00:00+08:00.
func BeijingISO(at time.Time) string {
	return at.In(Beijing).Format("2006-01-02T15:04:05-07:00")
}

// BeijingMidnight is the start of the Beijing day containing at.
func BeijingMidnight(at time.Time) time.Time {
	y, m, d := at.In(Beijing).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, Beijing)
}
