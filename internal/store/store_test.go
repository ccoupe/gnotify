package store

import (
	"testing"
	"time"
)

// fakeClock is a controllable clock for tests.
type fakeClock struct {
	now time.Time
}

func (f *fakeClock) Now() time.Time {
	return f.now
}

func (f *fakeClock) Advance(d time.Duration) {
	f.now = f.now.Add(d)
}

func newTestStore(t *testing.T, maxLen int, ttl time.Duration) (*Store, *fakeClock) {
	t.Helper()
	fc := &fakeClock{now: time.Unix(0, 0)}
	return New(maxLen, ttl, fc.Now), fc
}

func TestPushAndOldest(t *testing.T) {
	st, _ := newTestStore(t, 5, time.Minute)

	n1 := st.Push("first", "test")
	_ = st.Push("second", "test")

	if st.Len() != 2 {
		t.Fatalf("expected len 2, got %d", st.Len())
	}

	oldest, ok := st.Oldest()
	if !ok {
		t.Fatal("expected Oldest to return an entry")
	}
	if oldest.ID != n1.ID {
		t.Fatalf("expected oldest to be %q, got %q", n1.ID, oldest.ID)
	}
	if oldest.Text != "first" {
		t.Fatalf("expected text 'first', got %q", oldest.Text)
	}

	// The second entry is still in the queue.
	// Len should still be 2.
	if st.Len() != 2 {
		t.Fatalf("expected len 2 after Oldest, got %d", st.Len())
	}

	// Push a third and check Oldest is still the first.
	st.Push("third", "test")
	oldest, _ = st.Oldest()
	if oldest.Text != "first" {
		t.Fatalf("expected oldest to be 'first', got %q", oldest.Text)
	}
}

func TestDropOldestOnOverflow(t *testing.T) {
	st, _ := newTestStore(t, 3, time.Minute)

	st.Push("a", "test")
	st.Push("b", "test")
	st.Push("c", "test")

	// Queue is full at 3.
	if st.Len() != 3 {
		t.Fatalf("expected len 3, got %d", st.Len())
	}

	// Push a 4th — should drop "a".
	st.Push("d", "test")

	if st.Len() != 3 {
		t.Fatalf("expected len 3 after overflow, got %d", st.Len())
	}

	oldest, ok := st.Oldest()
	if !ok {
		t.Fatal("expected Oldest to return an entry after overflow")
	}
	if oldest.Text != "b" {
		t.Fatalf("expected oldest to be 'b' after dropping 'a', got %q", oldest.Text)
	}
}

func TestTTLExpiry(t *testing.T) {
	st, fc := newTestStore(t, 5, 5*time.Second)

	st.Push("alive", "test")
	st.Push("expired", "test")

	// Both should be present.
	if st.Len() != 2 {
		t.Fatalf("expected len 2, got %d", st.Len())
	}

	// Advance past the TTL.
	fc.Advance(6 * time.Second)

	// Both should now be expired.
	_, ok := st.Oldest()
	if ok {
		t.Fatal("expected no live entries after TTL expiry")
	}

	if st.Len() != 0 {
		t.Fatalf("expected len 0 after expiry, got %d", st.Len())
	}
}

func TestNotifyChannel(t *testing.T) {
	st, _ := newTestStore(t, 5, time.Minute)

	// Push should signal the notify channel.
	st.Push("test", "test")

	select {
	case <-st.Notify():
		// Good — signal received.
	default:
		t.Fatal("expected notify channel to be signaled after push")
	}

	// After draining, the channel should be empty.
	select {
	case <-st.Notify():
		t.Fatal("notify channel should be empty after draining")
	default:
		// Good — no signal.
	}
}

func TestNotifyChannelCoalesces(t *testing.T) {
	st, _ := newTestStore(t, 5, time.Minute)

	// Push multiple times rapidly.
	st.Push("a", "test")
	st.Push("b", "test")
	st.Push("c", "test")

	// Only one signal should be in the buffered channel.
	select {
	case <-st.Notify():
		// Good.
	default:
		t.Fatal("expected notify signal")
	}

	// No additional signals.
	select {
	case <-st.Notify():
		t.Fatal("notify should coalesce to one signal")
	default:
		// Good.
	}
}

func TestEmptyStore(t *testing.T) {
	st, _ := newTestStore(t, 5, time.Minute)

	_, ok := st.Oldest()
	if ok {
		t.Fatal("expected Oldest to return ok=false for empty store")
	}

	if st.Len() != 0 {
		t.Fatalf("expected len 0, got %d", st.Len())
	}
}

func TestSourceTracking(t *testing.T) {
	st, _ := newTestStore(t, 5, time.Minute)

	st.Push("from http", "http")
	st.Push("from mqtt", "mqtt")

	oldest, _ := st.Oldest()
	if oldest.Source != "http" {
		t.Fatalf("expected source 'http', got %q", oldest.Source)
	}
}
