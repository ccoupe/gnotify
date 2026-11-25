// Package httpapi implements the HTTP REST adapter for POST /cmd.
package httpapi

import (
	"context"
	"encoding/json"
	"log/slog"
	"net"
	"net/http"
	"strings"

	"github.com/allhat/gnotify/internal/model"
	"github.com/allhat/gnotify/internal/store"
)

// Server wraps an HTTP handler and a Store.
type Server struct {
	store  *store.Store
	mux    *http.ServeMux
	addr   string
	logger *slog.Logger
}

// New creates an HTTP server that accepts POST /cmd requests and pushes
// notifications into the store.
func New(addr string, st *store.Store) *Server {
	s := &Server{
		store:  st,
		addr:   addr,
		logger: slog.Default().With("component", "http"),
	}

	s.mux = http.NewServeMux()
	s.mux.HandleFunc("/cmd", s.handleCmd)

	return s
}

// Handler returns the http.Handler for testing without starting a server.
func (s *Server) Handler() http.Handler {
	return s.mux
}

// Run starts the HTTP server. It blocks until the context is cancelled,
// then performs a graceful shutdown.
func (s *Server) Run(ctx context.Context) {
	ln, err := net.Listen("tcp", s.addr)
	if err != nil {
		s.logger.Error("http listen failed", "err", err)
		return
	}
	srv := &http.Server{Handler: s.mux}

	// Graceful shutdown on context cancellation.
	go func() {
		<-ctx.Done()
		s.logger.Info("http shutting down")
		_ = srv.Close()
	}()

	s.logger.Info("http listening", "addr", s.addr)
	if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
		s.logger.Error("http serve error", "err", err)
	}
}

// handleCmd is the POST /cmd handler. It accepts a JSON payload with a
// "text" field and pushes it into the store.
func (s *Server) handleCmd(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	ct := r.Header.Get("Content-Type")
	if !strings.Contains(ct, "application/json") {
		http.Error(w, "content-type must be application/json", http.StatusBadRequest)
		return
	}

	var p model.Payload
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		s.logger.Warn("malformed payload", "err", err)
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}

	if strings.TrimSpace(p.Text) == "" {
		http.Error(w, "empty text", http.StatusBadRequest)
		return
	}

	s.store.Push(p.Text, "http")
	s.logger.Debug("http accepted notification", "source", "http")

	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("OK"))
}
