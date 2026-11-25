// Package main is the entry point for gnotify.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/allhat/gnotify/internal/config"
	"github.com/allhat/gnotify/internal/display"
	"github.com/allhat/gnotify/internal/httpapi"
	"github.com/allhat/gnotify/internal/idle"
	"github.com/allhat/gnotify/internal/mqtt"
	"github.com/allhat/gnotify/internal/scheduler"
	"github.com/allhat/gnotify/internal/store"
)

func main() {
	configPath := flag.String("c", "config.example.toml", "path to TOML configuration file")
	logLevel := flag.String("log-level", "info", "log level: debug, info, warn, or error")
	logFormat := flag.String("log-format", "text", "log format: text or json")
	logFile := flag.String("log-file", "", "log file path; empty logs to stderr")
	flag.Parse()

	// Configure the default logger before any component loggers are created,
	// so the scheduler, MQTT, and HTTP loggers inherit the chosen level,
	// format, and destination. cleanupLog closes a log file on exit; it is
	// deferred so normal returns flush it. The config-error path below uses
	// os.Exit, which skips defers, but there is no buffered writer, so the OS
	// reclaims the file descriptor without losing output.
	cleanupLog := setupLogging(loggingConfig{level: *logLevel, format: *logFormat, file: *logFile})
	defer cleanupLog()

	// Load config.
	cfg, err := config.Load(*configPath)
	if err != nil {
		slog.Error("failed to load config", "path", *configPath, "err", err)
		os.Exit(1)
	}
	slog.Info("config loaded", "device", cfg.Device.Name, "http", cfg.HTTP.Addr, "broker", cfg.MQTT.Broker)

	// Context with graceful shutdown.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Graceful shutdown on SIGINT/SIGTERM.
	go func() {
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
		<-sig
		slog.Info("shutdown signal received")
		cancel()
	}()

	// Create the message store.
	st := store.New(
		cfg.Queue.MaxEntries,
		time.Duration(cfg.Queue.ExpirySeconds)*time.Second,
		time.Now,
	)
	slog.Info("store created", "max_entries", cfg.Queue.MaxEntries, "expiry_seconds", cfg.Queue.ExpirySeconds)

	// Create the display backend.
	disp, startDisplay := newDisplay(cfg)

	// Start the scheduler (runs in a goroutine). The screensaver is shown
	// while the queue is empty, after a configurable delay.
	schedOpts := []scheduler.Option{}
	if *cfg.Idle.Enabled {
		clock := idle.NewClock(idle.Options{
			Delay:      time.Duration(cfg.Idle.DelaySec) * time.Second,
			DateFormat: cfg.Idle.DateFormat,
			TimeFormat: cfg.Idle.TimeFormat,
		})
		schedOpts = append(schedOpts, scheduler.WithIdleProvider(clock))
		slog.Info("idle screensaver enabled",
			"delay_seconds", cfg.Idle.DelaySec,
			"date_format", cfg.Idle.DateFormat,
			"time_format", cfg.Idle.TimeFormat,
		)
	} else {
		slog.Info("idle screensaver disabled; empty queue blanks the display")
	}
	sched := scheduler.New(st, disp, time.Duration(cfg.Queue.SchedulerIntervalSec)*time.Second, time.Now, schedOpts...)
	go sched.Run(ctx)

	// Start the HTTP server.
	htpsrv := httpapi.New(cfg.HTTP.Addr, st)
	go htpsrv.Run(ctx)

	// Start the MQTT client.
	mqttCfg := mqtt.Config{
		Broker:       cfg.MQTT.Broker,
		ClientID:     cfg.MQTT.ClientID,
		DeviceName:   cfg.Device.Name,
		TopicPrefix:  cfg.MQTT.TopicPrefix,
		DisplayTopic: cfg.MQTT.DisplayTopic,
		SubscribeSet: cfg.MQTT.SubscribeSet,
	}
	mqttClient := mqtt.New(st, mqttCfg)
	if err := mqttClient.Connect(ctx); err != nil {
		slog.Warn("mqtt connection failed, continuing without MQTT", "err", err)
	}

	// Native GUI event loops must run on the main goroutine (on macOS,
	// go-gui pins this goroutine to the initial OS thread during init).
	runDisplay(ctx, cancel, disp, startDisplay)
	slog.Info("gnotify stopped")

	// Give backends a moment to clean up.
	time.Sleep(100 * time.Millisecond)
}

// runDisplay runs a GUI loop on the caller's thread, or waits for cancellation
// for a headless display. Closing the GUI cancels the service; cancellation
// requests that the GUI close. A nil start function denotes a headless backend.
func runDisplay(ctx context.Context, cancel context.CancelFunc, disp display.Display, start func()) {
	closed := make(chan struct{})
	go func() {
		<-ctx.Done()
		disp.Close()
		close(closed)
	}()

	if start != nil {
		start()
		cancel()
	}
	<-closed
}

// newDisplay creates a display backend based on the configuration.
func newDisplay(cfg *config.Config) (display.Display, func()) {
	switch cfg.Display.Backend {
	case "gogui":
		return newGoGuiDisplay(cfg)
	case "console":
		slog.Info("using console display backend")
		return display.NewConsole(), nil
	default:
		slog.Warn("unknown display backend, using console", "requested", cfg.Display.Backend)
		return display.NewConsole(), nil
	}
}

// loggingConfig holds the parsed -log-level, -log-format, and -log-file flags.
type loggingConfig struct {
	level  string
	format string
	file   string
}

// setupLogging installs the default slog logger from cfg and returns a cleanup
// function that closes a log file if one was opened (nil-safe; safe to call
// even if no file was used). On invalid level or format it warns on the still-
// default logger and falls back to the documented defaults rather than exiting,
// so a mistyped flag never takes the service down.
func setupLogging(cfg loggingConfig) func() {
	lvl, err := parseLogLevel(cfg.level)
	if err != nil {
		slog.Warn("invalid -log-level, using info", "value", cfg.level, "err", err)
		lvl = slog.LevelInfo
	}

	w, closer, err := openLogWriter(cfg.file)
	if err != nil {
		slog.Warn("cannot open log file, logging to stderr", "path", cfg.file, "err", err)
		w, closer = os.Stderr, nil
	}

	h, err := newSlogHandler(cfg.format, w, lvl)
	if err != nil {
		slog.Warn("invalid -log-format, using text", "value", cfg.format, "err", err)
		h, _ = newSlogHandler("text", w, lvl)
	}
	slog.SetDefault(slog.New(h))
	return func() {
		if closer != nil {
			closer.Close()
		}
	}
}

// parseLogLevel maps a level name (case-insensitive) to a slog.Level. An empty
// string is treated as the info default.
func parseLogLevel(s string) (slog.Level, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "debug":
		return slog.LevelDebug, nil
	case "info", "":
		return slog.LevelInfo, nil
	case "warn", "warning":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	default:
		return 0, fmt.Errorf("unknown log level %q (want debug, info, warn, or error)", s)
	}
}

// openLogWriter returns a writer for path. An empty path logs to stderr and
// yields a nil closer. A non-empty path is opened in append mode so restarts do
// not clobber previous logs.
func openLogWriter(path string) (io.Writer, io.Closer, error) {
	if path == "" {
		return os.Stderr, nil, nil
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return nil, nil, err
	}
	return f, f, nil
}

// newSlogHandler builds a text or json handler at the given level. Any other
// format is an error.
func newSlogHandler(format string, w io.Writer, lvl slog.Level) (slog.Handler, error) {
	switch format {
	case "text":
		return slog.NewTextHandler(w, &slog.HandlerOptions{Level: lvl}), nil
	case "json":
		return slog.NewJSONHandler(w, &slog.HandlerOptions{Level: lvl}), nil
	default:
		return nil, fmt.Errorf("unknown log format %q (want text or json)", format)
	}
}
