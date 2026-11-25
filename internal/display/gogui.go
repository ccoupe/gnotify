//go:build gogui

package display

import (
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/backend"
)

// GoGuiDisplay renders fixed-size, machine-configured text in a two-line
// viewport. Layout and font measurement run only on the GUI thread.
type GoGuiDisplay struct {
	window     *gui.Window
	fontName   string
	fontHeight float32

	mu          sync.Mutex
	text        string
	lines       []string
	firstLine   int
	layoutWidth float32
	pageTimer   *time.Timer
	pageEpoch   uint64
	handoff     chan struct{} // exists while a switch is requested, even after completion
	settled     bool          // a single page has dwelled, or the last page is held for handoff
	closed      bool
}

// NewGoGui creates a display. Font height is go-gui's font size in logical
// pixels, not a physical measurement or an instruction to auto-scale.
// Call Run on the main goroutine to start the native event loop.
func NewGoGui(title string, width, height int, fontName string, fontHeight float32) *GoGuiDisplay {
	d := &GoGuiDisplay{fontName: fontName, fontHeight: fontHeight}
	d.window = gui.NewWindow(gui.WindowCfg{
		State: &GuiState{}, Title: title, Width: width, Height: height,
		OnInit: func(w *gui.Window) {
			w.SetView(d.view)
			if d.fontName != "" {
				families := gui.ListSystemFonts(w)
				for _, family := range families {
					if strings.EqualFold(family, d.fontName) {
						return
					}
				}
				if len(families) > 0 {
					slog.Warn("configured font is not listed by the backend; rendering may use a fallback",
						"font_name", d.fontName)
				}
			}
		},
	})
	return d
}

// GuiState is the per-window state used by go-gui.
type GuiState struct{}

func (d *GoGuiDisplay) textStyle() gui.TextStyle {
	// A partial style replaces rather than inherits the framework defaults.
	style := gui.DefaultTextStyle
	if d.fontName != "" {
		style.Family = d.fontName
	}
	style.Size = d.fontHeight
	style.Align = gui.TextAlignCenter
	return style
}

func (d *GoGuiDisplay) view(w *gui.Window) gui.View {
	style := d.textStyle()
	windowWidth, _ := w.WindowSize()
	// Match tblogin's approximately eight-wide-character viewport, capped
	// by the actual window. Resizing changes wrapping, never font size.
	width := min(float32(windowWidth), w.TextWidth("MWTH", style)*2)
	width = max(width, 1)
	lineHeight := style.Size * 1.2
	if measurer := w.TextMeasurer(); measurer != nil {
		lineHeight = measurer.FontHeight(style)
	}

	d.mu.Lock()
	// Re-measure on each view rebuild so backend/font changes cannot leave
	// approximate pre-initialization measurements cached forever.
	lines := layoutLines(d.text, width, func(s string) float32 { return w.TextWidth(s, style) })
	if !slices.Equal(lines, d.lines) {
		d.stopPageTimerLocked()
		if d.settled && d.handoff != nil {
			// A resize must not restart paging while we're holding for a switch.
			d.firstLine = min(d.firstLine, max(0, len(lines)-1)/visibleLines*visibleLines)
		} else {
			d.firstLine = 0
			d.settled = false
		}
	}
	d.lines, d.layoutWidth = lines, width
	page := append([]string(nil), lines[d.firstLine:min(d.firstLine+visibleLines, len(lines))]...)
	if d.text != "" && d.pageTimer == nil && !d.settled && !d.closed {
		// Even a single page needs a full interval before another message
		// can replace it, e.g. if a queue tick and an arrival coincide.
		d.pageEpoch++
		epoch := d.pageEpoch
		d.pageTimer = time.AfterFunc(time.Second, func() { d.advancePage(epoch) })
	}
	d.mu.Unlock()

	rows := make([]gui.View, 0, visibleLines)
	for i := 0; i < visibleLines; i++ {
		text := ""
		if i < len(page) {
			text = page[i]
		}
		rows = append(rows, gui.Column(gui.ContainerCfg{
			Sizing: gui.FixedFixed, Width: width, Height: lineHeight,
			Padding: gui.NoPadding, Spacing: gui.NoSpacing, SizeBorder: gui.NoBorder,
			HAlign: gui.HAlignCenter, VAlign: gui.VAlignMiddle, Clip: true,
			Content: []gui.View{gui.Text(gui.TextCfg{Text: text, TextStyle: style})},
		}))
	}
	return gui.Column(gui.ContainerCfg{
		Sizing: gui.FillFill, HAlign: gui.HAlignCenter, VAlign: gui.VAlignMiddle, Clip: true,
		Padding: gui.NoPadding, Spacing: gui.NoSpacing, SizeBorder: gui.NoBorder,
		Content: []gui.View{gui.Column(gui.ContainerCfg{
			Sizing: gui.FixedFixed, Width: width, Height: lineHeight * visibleLines,
			Padding: gui.NoPadding, Spacing: gui.NoSpacing, SizeBorder: gui.NoBorder,
			Content: rows,
		})},
	})
}

// Show resets paging only when the text changes. A scheduler repeat of the
// same message must not interrupt its one-second paging cycle.
func (d *GoGuiDisplay) Show(text string) {
	d.mu.Lock()
	if d.closed {
		d.mu.Unlock()
		return
	}
	if text != d.text {
		d.stopPageTimerLocked()
		d.cancelHandoffLocked()
		d.text, d.lines, d.firstLine = text, nil, 0
		d.settled = false
	} else if d.handoff != nil {
		// The queue selected the same text (for example, the waiting entry
		// expired). Resume a held pass, or let an active pass continue.
		resume := d.settled && len(d.lines) > visibleLines
		d.cancelHandoffLocked()
		if resume {
			d.firstLine, d.settled = 0, false
		}
	}
	d.mu.Unlock()
	d.window.InvalidateLayout()
}

func (d *GoGuiDisplay) Blank() { d.Show("") }

func (d *GoGuiDisplay) PauseAfterPass() <-chan struct{} {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed || d.text == "" || d.settled {
		return nil
	}
	if d.handoff == nil {
		d.handoff = make(chan struct{})
	}
	return d.handoff
}

func (d *GoGuiDisplay) cancelHandoffLocked() {
	if d.handoff != nil && !d.settled {
		close(d.handoff)
	}
	d.handoff = nil
}

func (d *GoGuiDisplay) stopPageTimerLocked() {
	if d.pageTimer != nil {
		d.pageTimer.Stop()
		d.pageTimer = nil
	}
}

// advancePage changes only thread-safe display state, never native GUI state.
func (d *GoGuiDisplay) advancePage(epoch uint64) {
	d.mu.Lock()
	// A stopped timer's callback may already be in flight. Never let it
	// advance a replacement notification or a reflowed page.
	if d.pageTimer == nil || d.pageEpoch != epoch {
		d.mu.Unlock()
		return
	}
	d.pageTimer = nil
	if next := d.firstLine + visibleLines; next < len(d.lines) {
		d.firstLine = next
	} else if d.handoff != nil || len(d.lines) <= visibleLines {
		// Keep the current page. Wrapping and waking the GUI here could
		// paint page one just before the scheduler hands off to the next text.
		d.settled = true
		if d.handoff != nil {
			close(d.handoff)
		}
		d.mu.Unlock()
		return
	} else {
		d.firstLine = 0
	}
	d.mu.Unlock()
	d.window.InvalidateLayout()
}

func (d *GoGuiDisplay) stopPaging() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.closed = true
	d.stopPageTimerLocked()
	d.cancelHandoffLocked()
}

// Close stops paging and requests native window closure. Safe from any goroutine.
func (d *GoGuiDisplay) Close() {
	d.stopPaging()
	d.window.Close()
}

// Run blocks until the native window closes.
func (d *GoGuiDisplay) Run() {
	defer d.stopPaging()
	backend.Run(d.window)
}

var _ PagingDisplay = (*GoGuiDisplay)(nil)
