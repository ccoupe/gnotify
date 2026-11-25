package scheduler

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/allhat/gnotify/internal/display"
	"github.com/allhat/gnotify/internal/idle"
	"github.com/allhat/gnotify/internal/store"
)

// fakeDisplay records calls for test assertions.
type fakeDisplay struct {
	shown  []string
	blanked int
	closed  int
}

func (f *fakeDisplay) Show(text string) {
	f.shown = append(f.shown, text)
}

func (f *fakeDisplay) Blank() {
	f.blanked++
}

func (f *fakeDisplay) Close() {
	f.closed++
}

var _ display.Display = (*fakeDisplay)(nil)

func TestSchedulerEvaluatesOnNotify(t *testing.T) {
	fc := &fakeClock{now: time.Unix(0, 0)}
	st := store.New(5, time.Minute, fc.Now)
	fd := &fakeDisplay{}

	s := New(st, fd, time.Minute, fc.Now)
	ctx, cancel := context.WithCancel(context.Background())

	// Run in a goroutine.
	done := make(chan struct{})
	go func() {
		s.Run(ctx)
		close(done)
	}()

	// Push a notification — the scheduler should wake on the notify channel.
	st.Push("hello", "test")

	// Give the scheduler a moment to process.
	time.Sleep(50 * time.Millisecond)

	// Cancel and stop.
	cancel()
	<-done

	if len(fd.shown) == 0 {
		t.Fatal("expected at least one Show call")
	}
	if fd.shown[0] != "hello" {
		t.Fatalf("expected first shown text 'hello', got %q", fd.shown[0])
	}
}

func TestSchedulerBlanksOnEmpty(t *testing.T) {
	fc := &fakeClock{now: time.Unix(0, 0)}
	st := store.New(5, time.Minute, fc.Now)
	fd := &fakeDisplay{}

	s := New(st, fd, time.Minute, fc.Now)
	ctx, cancel := context.WithCancel(context.Background())

	done := make(chan struct{})
	go func() {
		s.Run(ctx)
		close(done)
	}()

	// No messages pushed — the initial evaluate should blank.
	time.Sleep(50 * time.Millisecond)

	cancel()
	<-done

	if fd.blanked == 0 {
		t.Fatal("expected at least one Blank call for empty queue")
	}
}

func TestSchedulerStopsOnCancel(t *testing.T) {
	fc := &fakeClock{now: time.Unix(0, 0)}
	st := store.New(5, time.Minute, fc.Now)
	fd := &fakeDisplay{}

	s := New(st, fd, time.Minute, fc.Now)
	ctx, cancel := context.WithCancel(context.Background())

	done := make(chan struct{})
	go func() {
		s.Run(ctx)
		close(done)
	}()

	// Stop immediately.
	cancel()

	select {
	case <-done:
		// Good — stopped.
	case <-time.After(time.Second):
		t.Fatal("scheduler did not stop within 1 second")
	}

	// Blank should have been called on shutdown.
	if fd.blanked == 0 {
		t.Fatal("expected Blank call on shutdown")
	}
}

// fakeClock is a simple controllable clock. It is safe for concurrent use so it
// can be shared between the scheduler loop and a test goroutine.
type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func (f *fakeClock) Now() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.now
}

func (f *fakeClock) Set(t time.Time) {
	f.mu.Lock()
	f.now = t
	f.mu.Unlock()
}

func (f *fakeClock) Advance(d time.Duration) {
	f.mu.Lock()
	f.now = f.now.Add(d)
	f.mu.Unlock()
}

// lastShown returns the most recent text passed to Show.
func lastShown(fd *fakeDisplay) string {
	if len(fd.shown) == 0 {
		return ""
	}
	return fd.shown[len(fd.shown)-1]
}

// TestSchedulerIdleBlanksUntilDelayThenClock exercises the synchronous
// evaluate() path: an empty queue blanks, the screen stays blank until the idle
// delay elapses, then the clock appears, and a new notification resumes.
func TestSchedulerIdleBlanksUntilDelayThenClock(t *testing.T) {
	fc := &fakeClock{now: time.Date(2024, 6, 15, 9, 30, 0, 0, time.UTC)}
	st := store.New(5, 5*time.Minute, fc.Now)
	fd := &fakeDisplay{}
	s := New(st, fd, time.Minute, fc.Now, WithIdleProvider(idle.NewClock(idle.Options{Delay: 120 * time.Second})))

	// An empty queue blanks the display.
	s.evaluate()
	if fd.blanked != 1 || len(fd.shown) != 0 {
		t.Fatalf("empty queue should blank: blanked=%d shown=%v", fd.blanked, fd.shown)
	}

	// Before the delay the screen stays blank and is not repainted.
	for i := 0; i < 3; i++ {
		fc.Advance(30 * time.Second) // total +90s, still short of 120s
		s.evaluate()
	}
	if fd.blanked != 1 || len(fd.shown) != 0 {
		t.Fatalf("clock appeared before the idle delay: blanked=%d shown=%v", fd.blanked, fd.shown)
	}

	// After the delay the clock shows, stacked as DD/MM over HH:MM.
	fc.Advance(40 * time.Second) // total +130s >= 120s
	s.evaluate()
	if got := lastShown(fd); got != "15/06\n09:32" {
		t.Fatalf("clock not shown after delay: got %q", got)
	}

	// A new notification ends the idle period and is displayed.
	st.Push("hello", "test")
	s.evaluate()
	if got := lastShown(fd); got != "hello" {
		t.Fatalf("expected notification after idle, got %q", got)
	}
}

// TestSchedulerIdleDelayRestartsOnResume checks that resuming notifications
// restarts the idle countdown rather than keeping the old clock on screen.
func TestSchedulerIdleDelayRestartsOnResume(t *testing.T) {
	fc := &fakeClock{now: time.Date(2024, 6, 15, 9, 30, 0, 0, time.UTC)}
	st := store.New(5, 5*time.Minute, fc.Now)
	fd := &fakeDisplay{}
	s := New(st, fd, time.Minute, fc.Now, WithIdleProvider(idle.NewClock(idle.Options{Delay: 120 * time.Second})))

	// First idle period reaches the clock.
	s.evaluate()
	fc.Advance(121 * time.Second)
	s.evaluate()
	if got := lastShown(fd); got != "15/06\n09:32" {
		t.Fatalf("first clock wrong: %q", got)
	}

	// A notification resumes, then expires, leaving the queue empty again.
	st.Push("hi", "test")
	s.evaluate()
	fc.Advance(5*time.Minute + time.Second)
	s.evaluate() // purge -> empty -> re-enter idle -> blank

	// The delay restarts: partway through it, no new clock is shown.
	shownBefore := len(fd.shown)
	fc.Advance(60 * time.Second)
	s.evaluate()
	if len(fd.shown) != shownBefore {
		t.Fatalf("clock reappeared before the restarted delay: %v", fd.shown)
	}

	// After the full delay the clock shows again.
	fc.Advance(61 * time.Second)
	s.evaluate()
	if len(fd.shown) != shownBefore+1 {
		t.Fatalf("clock did not reappear after the restarted delay: %v", fd.shown)
	}
}

// TestSchedulerIdleTickRefreshesClock drives the full loop so the idle ticker,
// not just evaluate(), is covered: an idle tick shows the clock once the delay
// has elapsed and a notification ends the idle period.
func TestSchedulerIdleTickRefreshesClock(t *testing.T) {
	fc := &fakeClock{now: time.Date(2024, 6, 15, 9, 30, 0, 0, time.UTC)}
	st := store.New(5, 5*time.Minute, fc.Now)
	d := &eventDisplay{events: make(chan string, 32)}
	s := New(st, d, time.Minute, fc.Now, WithIdleProvider(idle.NewClock(idle.Options{Delay: 120 * time.Second})))

	ctx, cancel := context.WithCancel(context.Background())
	ticks := make(chan time.Time)
	idleTicks := make(chan time.Time)
	done := make(chan struct{})
	go func() { s.run(ctx, ticks, idleTicks); close(done) }()
	defer func() {
		cancel()
		<-done
	}()

	expect := func(want string) {
		t.Helper()
		select {
		case got := <-d.events:
			if got != want {
				t.Fatalf("displayed %q, want %q", got, want)
			}
		case <-time.After(time.Second):
			t.Fatalf("no display event, want %q", want)
		}
	}

	expect("") // initial empty-queue blank

	// An idle tick before the delay keeps the screen blank.
	idleTicks <- time.Now()
	select {
	case got := <-d.events:
		t.Fatalf("unexpected event before the idle delay: %q", got)
	case <-time.After(50 * time.Millisecond):
	}

	// After the delay, an idle tick shows the clock.
	fc.Advance(121 * time.Second)
	idleTicks <- time.Now()
	expect("15/06\n09:32")

	// A notification ends the idle period.
	st.Push("hello", "test")
	expect("hello")
}
