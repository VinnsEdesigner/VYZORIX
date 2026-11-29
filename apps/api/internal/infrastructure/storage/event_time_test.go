package storage

import (
	"testing"
	"time"
)

// The device_events.timestamp column is TEXT, and the writer has stored two shapes in it.
// Scanning it straight into time.Time made the whole by-type endpoint fail on real rows
// ("unsupported Scan, storing driver.Value type string into type *time.Time"), so any
// device with events could not list them. These tests pin both shapes and the failure mode.

func TestParseEventTimeReadsUnixMillis(t *testing.T) {
	got := parseEventTime("1795892300454")
	want := time.UnixMilli(1795892300454)

	if !got.Equal(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestParseEventTimeReadsAFormattedDatetime(t *testing.T) {
	raw := "2026-11-28 18:58:20.454+00:00"

	got := parseEventTime(raw)
	if got.IsZero() {
		t.Fatalf("a formatted datetime must parse, got the zero time for %q", raw)
	}

	if got.Year() != 2026 || got.Month() != time.November || got.Day() != 28 {
		t.Fatalf("parsed the wrong date: %v", got)
	}
}

// An unreadable value must not fail the list: one bad row should not make a device's whole
// history unreadable.
func TestParseEventTimeDegradesToZero(t *testing.T) {
	for _, raw := range []string{"", "   ", "not-a-time"} {
		if got := parseEventTime(raw); !got.IsZero() {
			t.Errorf("parseEventTime(%q) = %v, want the zero time", raw, got)
		}
	}
}
