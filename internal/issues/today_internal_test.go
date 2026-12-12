package issues

import (
	"testing"
	"time"
)

func TestCalendarDateAcrossZones(t *testing.T) {
	at := time.Date(2026, 12, 12, 1, 0, 0, 0, time.UTC)
	for zone, want := range map[string]string{"": "2026-12-12", "Asia/Kolkata": "2026-12-12", "America/Los_Angeles": "2026-12-11"} {
		got, err := calendarDate(at, zone)
		if err != nil || got != want {
			t.Fatalf("%q: %q, %v; want %q", zone, got, err, want)
		}
	}
}
