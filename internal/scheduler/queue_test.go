package scheduler

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/allhat/gnotify/internal/store"
)

func TestSchedulerCyclesUntilArrivalExpiry(t *testing.T) {
	fc := &fakeClock{now: time.Unix(0, 0)}
	st := store.New(5, 5*time.Minute, fc.Now)
	fd := &fakeDisplay{}
	s := New(st, fd, time.Minute, fc.Now)

	first := st.Push("first", "test")
	s.evaluate()
	fc.now = fc.now.Add(time.Second)
	second := st.Push("second", "test")
	s.evaluate()
	for _, want := range []string{"first", "second", "first"} {
		fc.now = fc.now.Add(time.Minute)
		s.evaluate()
		if got := fd.shown[len(fd.shown)-1]; got != want {
			t.Fatalf("cycle displayed %q, want %q", got, want)
		}
	}
	if st.Len() != 2 {
		t.Fatal("displaying messages must retain them for cycling")
	}

	fc.now = first.ExpiresAt
	s.evaluate()
	if got := fd.shown[len(fd.shown)-1]; got != "second" || st.Len() != 1 {
		t.Fatal("expired first message must be skipped")
	}
	s.evaluate()
	if got := fd.shown[len(fd.shown)-1]; got != "second" {
		t.Fatal("a single live message must repeat")
	}
	fc.now = second.ExpiresAt
	s.evaluate()
	if fd.blanked != 1 || s.lastID != "" {
		t.Fatal("display must blank when all messages reach their original expiry")
	}
}

func TestSchedulerCycleOverflowAndExpiry(t *testing.T) {
	fc := &fakeClock{now: time.Unix(0, 0)}
	st := store.New(5, 5*time.Minute, fc.Now)
	fd := &fakeDisplay{}
	s := New(st, fd, time.Minute, fc.Now)
	st.Push("dropped", "test")
	s.evaluate()
	for _, text := range []string{"a", "b", "c", "d", "e"} {
		st.Push(text, "test")
	}
	for _, want := range []string{"a", "b", "c", "d", "e", "a"} {
		s.evaluate()
		if got := fd.shown[len(fd.shown)-1]; got != want {
			t.Fatalf("displayed %q, want cycle entry %q", got, want)
		}
	}
	if st.Len() != 5 {
		t.Fatal("cycling must retain at most five messages including the displayed one")
	}
	fc.now = fc.now.Add(5 * time.Minute)
	s.evaluate()
	if len(fd.shown) != 7 || fd.blanked != 1 || st.Len() != 0 {
		t.Fatal("cycling must not renew message expiry")
	}
}

type eventDisplay struct{ events chan string }

func (d *eventDisplay) Show(text string) { d.events <- text }
func (d *eventDisplay) Blank()           { d.events <- "" }
func (*eventDisplay) Close()             {}

type pagingDisplay struct {
	eventDisplay
	firstPass chan struct{}
}

func (d *pagingDisplay) PauseAfterPass() <-chan struct{} {
	select {
	case <-d.firstPass:
		return nil
	default:
		return d.firstPass
	}
}

func TestSchedulerWaitsForPagingBoundary(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := store.New(5, 5*time.Minute, time.Now)
		d := &pagingDisplay{eventDisplay: eventDisplay{events: make(chan string, 10)}}
		s := New(st, d, 2*time.Second, time.Now)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		ticks := make(chan time.Time)
		go s.run(ctx, ticks, nil)
		expect := func(want string) {
			t.Helper()
			synctest.Wait()
			select {
			case got := <-d.events:
				if got != want {
					t.Fatalf("displayed %q, want %q", got, want)
				}
			default:
				t.Fatalf("no display event for %q", want)
			}
		}
		expect("")
		st.Push("long first message with several pages", "test")
		expect("long first message with several pages")
		d.firstPass = make(chan struct{})
		st.Push("second", "test")
		ticks <- time.Now()
		synctest.Wait()
		select {
		case got := <-d.events:
			t.Fatalf("interrupted the paging pass with %q", got)
		default:
		}
		close(d.firstPass)
		expect("second") // No extra tick needed after the last page.
	})
}

func TestSchedulerDoesNotWaitForExpiredOrDroppedMessage(t *testing.T) {
	for _, reason := range []string{"expiry", "overflow"} {
		t.Run(reason, func(t *testing.T) {
			fc := &fakeClock{now: time.Unix(0, 0)}
			capacity := 5
			if reason == "overflow" {
				capacity = 1
			}
			st := store.New(capacity, 5*time.Minute, fc.Now)
			d := &pagingDisplay{eventDisplay: eventDisplay{events: make(chan string, 2)}}
			s := New(st, d, time.Minute, fc.Now)
			first := st.Push("first", "test")
			s.evaluate()
			<-d.events
			d.firstPass = make(chan struct{})
			fc.now = fc.now.Add(time.Second)
			st.Push("second", "test")
			if reason == "expiry" {
				fc.now = first.ExpiresAt
			}
			if wait := s.evaluate(); wait != nil {
				t.Fatalf("still waiting for paging after %s", reason)
			}
			select {
			case got := <-d.events:
				if got != "second" {
					t.Fatalf("displayed %q, want second", got)
				}
			default:
				t.Fatal("did not display second message")
			}
		})
	}
}

func TestSchedulerTickCyclesTwoMessages(t *testing.T) {
	st := store.New(5, 5*time.Minute, time.Now)
	d := &eventDisplay{events: make(chan string, 10)}
	s := New(st, d, time.Minute, time.Now)
	ctx, cancel := context.WithCancel(context.Background())
	ticks := make(chan time.Time)
	done := make(chan struct{})
	go func() {
		s.run(ctx, ticks, nil)
		close(done)
	}()
	defer func() {
		cancel()
		select {
		case <-done:
		case <-time.After(time.Second):
			t.Error("scheduler did not stop")
		}
	}()
	expect := func(want string) {
		t.Helper()
		select {
		case got := <-d.events:
			if got != want {
				t.Fatalf("displayed %q, want %q", got, want)
			}
		case <-time.After(time.Second):
			t.Fatalf("no display event for %q", want)
		}
	}
	expect("") // Wait for initial evaluation before submitting messages.
	st.Push("first", "test")
	expect("first")
	st.Push("second", "test")
	expect("second")
	for _, want := range []string{"first", "second", "first"} {
		select {
		case ticks <- time.Now():
		case <-time.After(time.Second):
			t.Fatal("scheduler did not accept tick")
		}
		expect(want)
	}
}
