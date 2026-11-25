package main

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type lifecycleDisplay struct{ closed chan struct{} }

func (*lifecycleDisplay) Show(string) {}
func (*lifecycleDisplay) Blank()      {}
func (d *lifecycleDisplay) Close()    { close(d.closed) }

func TestRunDisplayWindowCloseCancelsService(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	d := &lifecycleDisplay{closed: make(chan struct{})}
	started := false
	runDisplay(ctx, cancel, d, func() { started = true })
	if !started || ctx.Err() == nil {
		t.Fatal("window return must cancel the service")
	}
	select {
	case <-d.closed:
	default:
		t.Fatal("display was not closed")
	}
}

func TestRunDisplayCancellationClosesWindow(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	d := &lifecycleDisplay{closed: make(chan struct{})}
	runDisplay(ctx, cancel, d, func() {
		cancel()
		select {
		case <-d.closed:
		case <-time.After(time.Second):
			t.Fatal("cancellation did not close the running display")
		}
	})
}

func TestRunDisplayHeadlessWaitsForCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	d := &lifecycleDisplay{closed: make(chan struct{})}
	done := make(chan struct{})
	go func() {
		runDisplay(ctx, cancel, d, nil)
		close(done)
	}()
	select {
	case <-done:
		t.Fatal("headless display returned before cancellation")
	default:
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("headless display did not stop")
	}
}

func TestNewSlogHandlerFormats(t *testing.T) {
	if _, err := newSlogHandler("text", os.Stderr, slog.LevelDebug); err != nil {
		t.Fatalf("text handler rejected: %v", err)
	}
	if _, err := newSlogHandler("json", os.Stderr, slog.LevelDebug); err != nil {
		t.Fatalf("json handler rejected: %v", err)
	}
	if _, err := newSlogHandler("xml", os.Stderr, slog.LevelInfo); err == nil {
		t.Fatal("unknown format must be rejected")
	}
}

func TestParseLogLevel(t *testing.T) {
	for in, want := range map[string]slog.Level{
		"debug":  slog.LevelDebug,
		"DEBUG":  slog.LevelDebug,
		"info":   slog.LevelInfo,
		"":       slog.LevelInfo,
		"warn":   slog.LevelWarn,
		"warning": slog.LevelWarn,
		"error":  slog.LevelError,
		"  DEBUG  ": slog.LevelDebug,
	} {
		if got, err := parseLogLevel(in); err != nil || got != want {
			t.Fatalf("parseLogLevel(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	for _, bad := range []string{"trace", "verbose", "info1"} {
		if _, err := parseLogLevel(bad); err == nil {
			t.Fatalf("parseLogLevel(%q) accepted an invalid level", bad)
		}
	}
}

func TestNewSlogHandlerLevel(t *testing.T) {
	// A debug-level handler must record a Debug line; an info-level one must not.
	for _, tc := range []struct {
		level  slog.Level
		want   bool
		format string
	}{
		{slog.LevelDebug, true, "text"},
		{slog.LevelInfo, false, "text"},
		{slog.LevelDebug, true, "json"},
	} {
		var buf strings.Builder
		h, err := newSlogHandler(tc.format, &buf, tc.level)
		if err != nil {
			t.Fatalf("handler(%q) error: %v", tc.format, err)
		}
		slog.New(h).Debug("hello")
		if got := strings.Contains(buf.String(), "hello"); got != tc.want {
			t.Fatalf("format=%s level=%v: log %q contains message=%v, want %v", tc.format, tc.level, buf.String(), got, tc.want)
		}
	}
}

func TestOpenLogWriterStderr(t *testing.T) {
	w, closer, err := openLogWriter("")
	if err != nil || w != os.Stderr || closer != nil {
		t.Fatalf("empty path should yield stderr with a nil closer, got w=%v closer=%v err=%v", w, closer, err)
	}
}

func TestOpenLogWriterAppends(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gnotify.log")
	w, closer, err := openLogWriter(path)
	if err != nil || closer == nil {
		t.Fatalf("open failed: %v", err)
	}
	if _, err := w.Write([]byte("first\n")); err != nil {
		t.Fatal(err)
	}
	_ = closer.Close()

	// Reopen must append, not truncate.
	w2, closer2, err := openLogWriter(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w2.Write([]byte("second\n")); err != nil {
		t.Fatal(err)
	}
	_ = closer2.Close()

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(data); !strings.Contains(got, "first") || !strings.Contains(got, "second") {
		t.Fatalf("expected appended log, got %q", got)
	}
}
