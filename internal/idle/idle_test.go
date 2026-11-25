package idle

import (
	"testing"
	"time"
)

func TestNewClockDefaults(t *testing.T) {
	c := NewClock(Options{})
	if c.Delay != 120*time.Second {
		t.Errorf("delay default = %v, want 120s", c.Delay)
	}
	if c.DateFormat != "02/01" {
		t.Errorf("date format default = %q, want 02/01", c.DateFormat)
	}
	if c.TimeFormat != "15:04" {
		t.Errorf("time format default = %q, want 15:04", c.TimeFormat)
	}
	if c.IdleDelay() != 120*time.Second {
		t.Errorf("IdleDelay() = %v, want 120s", c.IdleDelay())
	}
}

func TestNewClockKeepsOptions(t *testing.T) {
	c := NewClock(Options{Delay: 30 * time.Second, DateFormat: "2006/01/02", TimeFormat: "03:04"})
	if c.Delay != 30*time.Second || c.DateFormat != "2006/01/02" || c.TimeFormat != "03:04" {
		t.Fatalf("options not preserved: %+v", c)
	}
}

func TestClockBlankBeforeDelay(t *testing.T) {
	c := NewClock(Options{Delay: 120 * time.Second})
	start := time.Date(2024, 6, 15, 9, 30, 0, 0, time.UTC)
	c.Begin(start)
	// One second short of the delay is still blank.
	if got := c.Content(start.Add(119 * time.Second)); got != "" {
		t.Fatalf("content before delay = %q, want empty", got)
	}
	if got := c.Content(start); got != "" {
		t.Fatalf("content at start = %q, want empty", got)
	}
}

func TestClockShowsAfterDelay(t *testing.T) {
	c := NewClock(Options{Delay: 120 * time.Second})
	start := time.Date(2024, 6, 15, 9, 30, 0, 0, time.UTC)
	c.Begin(start)
	// At exactly the delay the clock appears, stacked as DD/MM over HH:MM.
	if got := c.Content(start.Add(120 * time.Second)); got != "15/06\n09:32" {
		t.Fatalf("content after delay = %q, want %q", got, "15/06\n09:32")
	}
	// A later tick advances the time line.
	if got := c.Content(start.Add(120*time.Second + 90*time.Second)); got != "15/06\n09:33" {
		t.Fatalf("content at +210s = %q, want %q", got, "15/06\n09:33")
	}
}

func TestClockEndResetsDelay(t *testing.T) {
	c := NewClock(Options{Delay: 120 * time.Second})
	start := time.Date(2024, 6, 15, 9, 30, 0, 0, time.UTC)
	c.Begin(start)
	// A notification (End) cancels the running idle period.
	c.End(start.Add(60 * time.Second))
	if got := c.Content(start.Add(180 * time.Second)); got != "" {
		t.Fatalf("content after End = %q, want empty", got)
	}
}

func TestClockCustomFormat(t *testing.T) {
	c := NewClock(Options{Delay: time.Nanosecond, DateFormat: "2006-01-02", TimeFormat: "03:04 PM"})
	start := time.Date(2024, 12, 5, 13, 7, 0, 0, time.UTC)
	c.Begin(start)
	// A sub-second delay means the clock shows almost immediately.
	if got := c.Content(start.Add(time.Nanosecond)); got != "2024-12-05\n01:07 PM" {
		t.Fatalf("custom format = %q", got)
	}
}
