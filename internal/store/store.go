// Package store implements a thread-safe, bounded FIFO message store with
// independent TTL and drop-oldest overflow.
package store

import (
	"sync"
	"time"

	"github.com/allhat/gnotify/internal/model"
)

// Store is a bounded FIFO queue of Notifications. Entries expire after a
// configurable TTL from their arrival time. When the queue is full, the
// oldest entry is dropped to make room.
type Store struct {
	mu      sync.Mutex
	entries []model.Notification
	maxLen  int
	ttl     time.Duration
	clock   func() time.Time
	notify  chan struct{} // signaled on each successful push
}

// New creates a Store with the given capacity and TTL.
// If clock is nil, time.Now is used.
func New(maxLen int, ttl time.Duration, clock func() time.Time) *Store {
	if clock == nil {
		clock = time.Now
	}
	if maxLen <= 0 {
		maxLen = 5
	}
	return &Store{
		entries: make([]model.Notification, 0, maxLen),
		maxLen:  maxLen,
		ttl:     ttl,
		clock:   clock,
		notify:  make(chan struct{}, 1),
	}
}

// Push adds a notification to the queue. If the queue is at capacity the
// oldest entry is dropped first. A new ID and expiry time are assigned.
// The notify channel is signaled after a successful push (non-blocking).
func (s *Store) Push(text, source string) model.Notification {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.clock()
	n := model.Notification{
		ID:        now.Format(time.RFC3339Nano) + "-" + text[:min(8, len(text))],
		Text:      text,
		ArrivedAt: now,
		ExpiresAt: now.Add(s.ttl),
		Source:    source,
	}

	// Drop expired entries opportunistically.
	s.purgeLocked()

	// Drop oldest if at capacity.
	for len(s.entries) >= s.maxLen {
		s.entries = s.entries[1:]
	}

	s.entries = append(s.entries, n)

	// Non-blocking notify.
	select {
	case s.notify <- struct{}{}:
	default:
	}

	return n
}

// Oldest returns the oldest non-expired notification without removing it.
// Returns ok=false if the queue is empty or all entries are expired.
func (s *Store) Oldest() (model.Notification, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.purgeLocked()

	if len(s.entries) == 0 {
		return model.Notification{}, false
	}
	return s.entries[0], true
}

// Next returns the live entry following afterID in arrival order, wrapping
// to the oldest entry at the end. If afterID is absent (including after expiry
// or overflow), it starts at the oldest live entry. Entries remain in the
// store for subsequent cycles, with their original arrival-based expiry.
func (s *Store) Next(afterID string) (model.Notification, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.purgeLocked()
	if len(s.entries) == 0 {
		return model.Notification{}, false
	}
	for i, n := range s.entries {
		if n.ID == afterID {
			return s.entries[(i+1)%len(s.entries)], true
		}
	}
	return s.entries[0], true
}

// Contains reports whether id is still retained and unexpired.
func (s *Store) Contains(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.purgeLocked()
	for _, n := range s.entries {
		if n.ID == id {
			return true
		}
	}
	return false
}

// Len returns the number of live (non-expired) entries in the queue.
func (s *Store) Len() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.purgeLocked()
	return len(s.entries)
}

// Notify returns a receive-only channel that is signaled when a new entry
// is pushed. The channel is buffered (size 1) and non-blocking; a signal
// may coalesce multiple pushes.
func (s *Store) Notify() <-chan struct{} {
	return s.notify
}

// purgeLocked removes all expired entries. Caller must hold s.mu.
func (s *Store) purgeLocked() {
	now := s.clock()
	live := s.entries[:0]
	for _, n := range s.entries {
		if now.Before(n.ExpiresAt) {
			live = append(live, n)
		}
	}
	s.entries = live
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
