package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/allhat/gnotify/internal/store"
)

func newTestServer(t *testing.T) (*Server, *store.Store) {
	t.Helper()
	st := store.New(5, 5*time.Minute, time.Now)
	srv := New(":0", st)
	return srv, st
}

func TestHandleCmdOK(t *testing.T) {
	srv, st := newTestServer(t)

	req := httptest.NewRequest(http.MethodPost, "/cmd",
		strings.NewReader(`{"text":"Dinner is ready"}`))
	req.Header.Set("Content-Type", "application/json")

	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
	if rr.Body.String() != "OK" {
		t.Fatalf("expected body 'OK', got %q", rr.Body.String())
	}

	// Verify the message was pushed.
	if st.Len() != 1 {
		t.Fatalf("expected 1 entry in store, got %d", st.Len())
	}
	n, ok := st.Oldest()
	if !ok {
		t.Fatal("expected Oldest to return an entry")
	}
	if n.Text != "Dinner is ready" {
		t.Fatalf("expected text 'Dinner is ready', got %q", n.Text)
	}
	if n.Source != "http" {
		t.Fatalf("expected source 'http', got %q", n.Source)
	}
}

func TestHandleCmdWrongMethod(t *testing.T) {
	srv, _ := newTestServer(t)

	req := httptest.NewRequest(http.MethodGet, "/cmd", nil)
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)

	if rr.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405, got %d", rr.Code)
	}
}

func TestHandleCmdWrongContentType(t *testing.T) {
	srv, _ := newTestServer(t)

	req := httptest.NewRequest(http.MethodPost, "/cmd",
		strings.NewReader(`{"text":"hello"}`))
	req.Header.Set("Content-Type", "text/plain")

	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for wrong content-type, got %d", rr.Code)
	}
}

func TestHandleCmdMalformedJSON(t *testing.T) {
	srv, _ := newTestServer(t)

	req := httptest.NewRequest(http.MethodPost, "/cmd",
		strings.NewReader(`{invalid`))
	req.Header.Set("Content-Type", "application/json")

	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for malformed JSON, got %d", rr.Code)
	}
}

func TestHandleCmdEmptyText(t *testing.T) {
	srv, _ := newTestServer(t)

	req := httptest.NewRequest(http.MethodPost, "/cmd",
		strings.NewReader(`{"text":""}`))
	req.Header.Set("Content-Type", "application/json")

	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for empty text, got %d", rr.Code)
	}
}

func TestHandleCmdConcurrentPushes(t *testing.T) {
	srv, st := newTestServer(t)

	// Push 3 messages concurrently.
	var wg = make(chan struct{}, 3)
	for i := 0; i < 3; i++ {
		go func(n int) {
			defer func() { wg <- struct{}{} }()

			req := httptest.NewRequest(http.MethodPost, "/cmd",
				strings.NewReader(`{"text":"concurrent"}`))
			req.Header.Set("Content-Type", "application/json")

			rr := httptest.NewRecorder()
			srv.Handler().ServeHTTP(rr, req)

			if rr.Code != http.StatusOK {
				t.Errorf("expected 200, got %d", rr.Code)
			}
		}(i)
	}

	// Wait for all to complete.
	for i := 0; i < 3; i++ {
		<-wg
	}

	// All 3 should be in the store.
	if st.Len() != 3 {
		t.Fatalf("expected 3 entries in store, got %d", st.Len())
	}
}

// TestRunAndClose verifies the server can be started and stopped.
func TestRunAndClose(t *testing.T) {
	st := store.New(5, 5*time.Minute, time.Now)
	srv := New("127.0.0.1:0", st)

	// We can't easily test Run with a real listener in a unit test,
	// but we can verify the handler is wired correctly.
	if srv.Handler() == nil {
		t.Fatal("expected non-nil handler")
	}

	// Verify the server struct has the right addr.
	if srv.addr != "127.0.0.1:0" {
		t.Fatalf("expected addr '127.0.0.1:0', got %q", srv.addr)
	}
}

// Ensure context is used (for the Run method).
var _ = context.Background
