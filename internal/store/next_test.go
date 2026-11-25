package store

import (
	"testing"
	"time"
)

func TestNextCyclesWithoutConsumingOrRenewing(t *testing.T) {
	st, fc := newTestStore(t, 5, 5*time.Minute)
	first := st.Push("first", "test")
	fc.Advance(time.Second)
	second := st.Push("second", "test")
	cursor := ""
	for _, want := range []string{first.ID, second.ID, first.ID, second.ID} {
		n, ok := st.Next(cursor)
		if !ok || n.ID != want {
			t.Fatalf("Next(%q) = %q, %v; want %q", cursor, n.ID, ok, want)
		}
		cursor = n.ID
	}
	if st.Len() != 2 {
		t.Fatal("Next must not consume entries")
	}
	fc.Advance(5*time.Minute - time.Second)
	n, ok := st.Next(first.ID)
	if !ok || n.ID != second.ID || !n.ExpiresAt.Equal(second.ExpiresAt) {
		t.Fatal("Next must skip expired entries and preserve the original expiry")
	}
	fc.Advance(time.Second)
	if _, ok := st.Next(second.ID); ok {
		t.Fatal("Next returned an expired entry")
	}
}

func TestNextMissingCursorStartsAtOldest(t *testing.T) {
	st, _ := newTestStore(t, 2, time.Minute)
	dropped := st.Push("dropped", "test")
	first := st.Push("first retained", "test")
	st.Push("second retained", "test")
	for _, cursor := range []string{"", "unknown", dropped.ID} {
		n, ok := st.Next(cursor)
		if !ok || n.ID != first.ID {
			t.Fatalf("Next(%q) must start at oldest retained entry", cursor)
		}
	}
}
