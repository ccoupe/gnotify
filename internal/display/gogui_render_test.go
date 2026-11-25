//go:build gogui

package display

import (
	"testing"

	"github.com/go-gui-org/go-gui/gui"
)

func TestGoGuiFrameRendersCenteredVisibleLines(t *testing.T) {
	d := NewGoGui("test", 800, 600, "", 96)
	defer d.Close()
	d.window.SetView(d.view)
	d.Show("Hello world")
	d.window.FrameFn()
	var lines []gui.RenderCmd
	for _, r := range d.window.Renderers() {
		if r.Kind == gui.RenderText && r.Text != "" {
			lines = append(lines, r)
		}
	}
	if len(lines) != 2 || lines[0].Text != "Hello" || lines[1].Text != "world" {
		t.Fatalf("expected exactly two rendered text lines: %+v", lines)
	}
	for _, line := range lines {
		if line.Color.A == 0 || line.FontSize != 96 {
			t.Fatalf("rendered text is transparent or has the wrong size: %+v", line)
		}
		if line.X < 0 || line.Y < 0 || line.Y+line.H > 600 {
			t.Fatalf("rendered text is outside the window: %+v", line)
		}
		center := line.X + d.window.TextWidth(line.Text, d.textStyle())/2
		if center < 399 || center > 401 {
			t.Fatalf("text is not horizontally centered: center=%v", center)
		}
	}
}
