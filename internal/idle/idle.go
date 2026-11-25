// Package idle provides screensaver content shown while the notification
// queue is empty. The scheduler treats idle content as an "idle provider":
// a blank screen is simply a provider that always returns "".
package idle

import "time"

// DefaultDelay is how long the queue must stay empty before the screensaver
// shows.
const DefaultDelay = 120 * time.Second

// DefaultDateFormat and DefaultTimeFormat use Go's reference time. They render
// the date as DD/MM on the top line and the time as a 24-hour HH:MM on the
// bottom line.
const (
	DefaultDateFormat = "02/01"
	DefaultTimeFormat = "15:04"
)

// Options configures a Clock. Zero/empty fields fall back to defaults.
type Options struct {
	// Delay is how long the queue must be empty before the clock appears.
	Delay time.Duration
	// DateFormat and TimeFormat are Go time reference-time layouts.
	DateFormat string
	TimeFormat string
}

// Clock is an idle provider that shows the current date and time as a
// screensaver. It stays blank until the queue has been empty for Delay, then
// shows two lines: the date on top and the time below.
type Clock struct {
	Delay      time.Duration
	DateFormat string
	TimeFormat string

	// start is the wall time at which the current idle period began. It is
	// zero when the provider is not idle.
	start time.Time
	// active is true while the provider has been told the queue is empty.
	active bool
}

// NewClock builds a Clock from Options, applying defaults for any unset field.
func NewClock(opts Options) *Clock {
	c := &Clock{
		Delay:      opts.Delay,
		DateFormat: opts.DateFormat,
		TimeFormat: opts.TimeFormat,
	}
	if c.Delay <= 0 {
		c.Delay = DefaultDelay
	}
	if c.DateFormat == "" {
		c.DateFormat = DefaultDateFormat
	}
	if c.TimeFormat == "" {
		c.TimeFormat = DefaultTimeFormat
	}
	return c
}

// IdleDelay reports the delay before the clock appears, for logging.
func (c *Clock) IdleDelay() time.Duration { return c.Delay }

// Begin marks the start of an idle period. The displayed time is measured from
// now so the screensaver does not appear until the full delay has elapsed.
func (c *Clock) Begin(now time.Time) {
	c.start = now
	c.active = true
}

// End marks the end of an idle period (a notification arrived). It resets the
// delay so the next empty queue starts counting again.
func (c *Clock) End(_ time.Time) {
	c.active = false
	c.start = time.Time{}
}

// Content returns the text to show at now, or "" to keep the display blank.
// It returns "" until the delay has elapsed. The text is two lines separated
// by a newline: the date and the time, so a two-line viewport renders them
// stacked.
func (c *Clock) Content(now time.Time) string {
	if !c.active || now.Sub(c.start) < c.Delay {
		return ""
	}
	return now.Format(c.DateFormat) + "\n" + now.Format(c.TimeFormat)
}
