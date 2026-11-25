// Package scheduler implements the display scheduler that wakes on a periodic
// interval and when new messages arrive, cycling through non-expired
// entries in arrival order and passing snapshots to the display backend.
package scheduler

import (
	"context"
	"log/slog"
	"time"

	"github.com/allhat/gnotify/internal/display"
	"github.com/allhat/gnotify/internal/model"
	"github.com/allhat/gnotify/internal/store"
)

// IdleProvider produces the text to show while the queue is empty, after an
// optional delay. A nil IdleProvider blanks the display when the queue is empty
// (the original behavior). It is the hook for a future digital-clock
// screensaver without hard-coding idle content in the scheduler.
type IdleProvider interface {
	// Begin marks the start of an idle period at now.
	Begin(now time.Time)
	// End marks the end of an idle period at now.
	End(now time.Time)
	// Content returns the text to display at now, or "" to keep the display
	// blank. It returns "" until the idle delay has elapsed.
	Content(now time.Time) string
}

// Scheduler drives the display by periodically evaluating the message store.
// It wakes on each new push and on a fixed interval.
type Scheduler struct {
	store    *store.Store
	display  display.Display
	interval time.Duration
	idleTick time.Duration // refresh cadence while the queue is idle
	clock    func() time.Time
	log      *slog.Logger
	lastID   string // cycle cursor, owned by the scheduler loop
	idle     IdleProvider
	// idleSince is the time the queue first became empty; zero means the
	// queue is not currently idle. lastIdle is the last idle content shown, so
	// an unchanged screensaver frame is not re-painted.
	idleSince time.Time
	lastIdle  string
}

// Option customises a Scheduler after construction.
type Option func(*Scheduler)

// WithIdleProvider sets the screensaver shown while the queue is empty. A nil
// provider (the default) blanks the display when the queue is empty.
func WithIdleProvider(p IdleProvider) Option {
	return func(s *Scheduler) { s.idle = p }
}

// WithIdleTick sets how often the screensaver is refreshed while the queue is
// idle. It defaults to one second, which keeps a minute-resolution clock timely
// without requiring a fast main interval. A non-positive value uses the default.
func WithIdleTick(d time.Duration) Option {
	return func(s *Scheduler) { s.idleTick = d }
}

// New creates a Scheduler with the given store, display backend, and
// re-evaluation interval. If clock is nil, time.Now is used. Options customise
// idle (screensaver) behaviour; see WithIdleProvider and WithIdleTick.
func New(st *store.Store, d display.Display, interval time.Duration, clock func() time.Time, opts ...Option) *Scheduler {
	if clock == nil {
		clock = time.Now
	}
	if interval <= 0 {
		interval = time.Minute
	}
	s := &Scheduler{
		store:    st,
		display:  d,
		interval: interval,
		idleTick: time.Second,
		clock:    clock,
		log:      slog.Default().With("component", "scheduler"),
	}
	for _, o := range opts {
		o(s)
	}
	if s.idleTick <= 0 {
		s.idleTick = time.Second
	}
	return s
}

// Run starts the scheduler loop. It blocks until the context is cancelled.
// On cancellation it blanks the display and stops.
func (s *Scheduler) Run(ctx context.Context) {
	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()
	idleTicker := time.NewTicker(s.idleTick)
	defer idleTicker.Stop()
	s.run(ctx, ticker.C, idleTicker.C)
}

// run accepts ticks separately so periodic cycling and idle refresh can be
// tested without sleeps. The idle tick only drives work while the queue is
// empty, so a busy display is not disturbed by it.
func (s *Scheduler) run(ctx context.Context, ticks, idleTicks <-chan time.Time) {
	s.log.Info("scheduler started", "interval", s.interval, "idle_screensaver", s.idle != nil)

	// Evaluate immediately so the display is populated at startup.
	ready := s.evaluate()

	for {
		select {
		case <-ctx.Done():
			s.log.Info("scheduler stopping, blanking display")
			if s.idle != nil {
				s.idle.End(s.clock())
			}
			s.display.Blank()
			return
		case <-ticks:
		case <-s.store.Notify():
		case <-idleTicks:
			// Only act on the idle refresh while the queue is empty. Ignoring it
			// otherwise leaves a live notification undisturbed.
			if s.idleSince.IsZero() {
				continue
			}
		case <-ready:
			// A switch was deferred. Select again from the live queue.
		}
		ready = s.evaluate()
	}
}

// pauseForSwitch requests a clean handoff only if the current entry is
// still retained and unexpired.
func (s *Scheduler) pauseForSwitch() <-chan struct{} {
	if d, ok := s.display.(display.PagingDisplay); ok && s.lastID != "" && s.store.Contains(s.lastID) {
		return d.PauseAfterPass()
	}
	return nil
}

// evaluate advances through retained live entries, wrapping at the end.
// With one entry it repeats that message. An empty store hands off to the idle
// provider (blank, or a screensaver after a delay). It returns a signal to
// retry if a switch must wait for the current paging pass. Only the
// scheduler loop calls it.
func (s *Scheduler) evaluate() <-chan struct{} {
	now := s.clock()
	n, ok := s.store.Next(s.lastID)
	if !ok {
		s.idleEnter(now)
		return nil
	}

	// A live notification is available: leave any idle state so the delay
	// restarts the next time the queue empties.
	s.idleExit(now)

	if n.ID != s.lastID {
		if done := s.pauseForSwitch(); done != nil {
			return done
		}
	}

	s.lastID = n.ID
	s.display.Show(n.Text)
	s.log.Debug("displaying notification", "id", n.ID, "source", n.Source, "age", now.Sub(n.ArrivedAt))
	return nil
}

// idleEnter handles an empty store: with no provider it blanks the display, with
// one it begins or continues the screensaver after its delay.
func (s *Scheduler) idleEnter(now time.Time) {
	s.lastID = ""
	if s.idle == nil {
		s.idleSince = time.Time{}
		s.lastIdle = ""
		s.display.Blank()
		s.log.Debug("no live notification, display blanked")
		return
	}

	entering := s.idleSince.IsZero()
	if entering {
		s.idleSince = now
		s.idle.Begin(now)
		// Clear the previous notification and start the blank countdown.
		s.lastIdle = ""
		s.display.Blank()
		s.log.Debug("idle period started", "delay", s.idleDelay())
		return
	}

	content := s.idle.Content(now)
	if content == s.lastIdle {
		return // No change; avoid re-painting the same screensaver frame.
	}
	s.lastIdle = content
	if content == "" {
		s.display.Blank()
		return
	}
	s.display.Show(content)
	s.log.Debug("displaying idle screensaver", "text", content)
}

// idleExit ends the current idle period so the delay restarts when the queue
// next empties. It is a no-op when the queue was not already idle.
func (s *Scheduler) idleExit(now time.Time) {
	if s.idle == nil || s.idleSince.IsZero() {
		return
	}
	s.idleSince = time.Time{}
	s.lastIdle = ""
	s.idle.End(now)
	s.log.Debug("idle period ended, resuming notifications")
}

// idleDelay reports the screensaver delay for logging, or 0 if unknown.
func (s *Scheduler) idleDelay() time.Duration {
	if c, ok := s.idle.(interface{ IdleDelay() time.Duration }); ok {
		return c.IdleDelay()
	}
	return 0
}

// DisplaySnapshot returns the oldest retained notification, or nil if the
// store is empty. It does not advance the display cycle.
func (s *Scheduler) DisplaySnapshot() *model.Notification {
	n, ok := s.store.Oldest()
	if !ok {
		return nil
	}
	return &n
}
