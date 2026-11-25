//go:build gogui

package display

import (
	"testing"

	"github.com/go-gui-org/go-gui/gui"
)

func TestGoGuiNotificationStyleIsVisible(t *testing.T) {
	d := NewGoGui("test", 800, 600, "", 96)
	defer d.Close()
	d.Show("Hello display")
	style := d.textStyle()
	if style.Color.A == 0 {
		t.Fatal("notification text is transparent")
	}
	if style.Size != 96 {
		t.Fatalf("font size = %v, want 96", style.Size)
	}
	if style.Family != gui.DefaultTextStyle.Family {
		t.Fatal("notification must inherit the default font family")
	}
}

func TestGoGuiTextChangesRebuildView(t *testing.T) {
	d := NewGoGui("test", 800, 600, "", 96)
	defer d.Close()

	// Drive frames without a native window. A wake alone does not rebuild
	// the view: this test must observe a fresh view after Show and Blank.
	views := 0
	var renderedText string
	d.window.SetView(func(w *gui.Window) gui.View {
		views++
		d.mu.Lock()
		renderedText = d.text
		d.mu.Unlock()
		return d.view(w)
	})
	d.window.FrameFn()

	for _, text := range []string{"Hello display", "Another notification", ""} {
		before := views
		done := make(chan struct{})
		go func() {
			if text == "" {
				d.Blank()
			} else {
				d.Show(text)
			}
			close(done)
		}()
		<-done
		d.window.FrameFn()
		if views <= before {
			t.Fatalf("text %q did not trigger a view rebuild", text)
		}
		if renderedText != text {
			t.Fatalf("view read %q, want %q", renderedText, text)
		}
	}
}
