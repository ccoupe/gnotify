//go:build gogui

// This file is compiled with -tags gogui and provides the go-gui
// display backend factory.
package main

import (
	"log/slog"

	"github.com/allhat/gnotify/internal/config"
	"github.com/allhat/gnotify/internal/display"
)

// newGoGuiDisplay creates a go-gui display backend and returns it along
// with a start function (which blocks) and the display interface.
func newGoGuiDisplay(cfg *config.Config) (display.Display, func()) {
	slog.Info("using go-gui display backend",
		"title", cfg.Display.Title,
		"width", cfg.Display.Width,
		"height", cfg.Display.Height,
		"font_name", cfg.Display.FontName,
		"font_height", cfg.Display.FontHeight,
	)
	d := display.NewGoGui(cfg.Display.Title, cfg.Display.Width, cfg.Display.Height,
		cfg.Display.FontName, cfg.Display.FontHeight)
	// Run returns after the window is closed.
	return d, d.Run
}
