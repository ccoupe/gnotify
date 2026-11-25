//go:build !gogui

// This file is compiled without -tags gogui and provides a no-op
// go-gui stub so main.go compiles without a GUI runtime.
package main

import (
	"log/slog"

	"github.com/allhat/gnotify/internal/config"
	"github.com/allhat/gnotify/internal/display"
)

// newGoGuiDisplay is a stub for non-gogui builds. It is only reached when the
// config requests the "gogui" backend, so warn loudly and fall back to the
// console rather than silently showing text where a window was expected.
func newGoGuiDisplay(_ *config.Config) (display.Display, func()) {
	slog.Warn("display backend 'gogui' requested but this binary was built without the gogui tag; using the console display instead",
		"rebuild", "go build -tags gogui (or 'make build')")
	return display.NewConsole(), nil
}
