// Package display defines the Display interface and provides backends.
package display

// Display is the rendering interface. Each backend (console, go-gui, embedded)
// implements this interface.
type Display interface {
	// Show renders the given text on the display, handling wrapping and scrolling.
	Show(text string)
	// Blank clears the display.
	Blank()
	// Close releases display resources.
	Close()
}

// PagingDisplay optionally lets the scheduler switch at a paging boundary.
type PagingDisplay interface {
	Display
	// PauseAfterPass asks the display to hold the last page at the end of
	// the current pass until the next Show or Blank. It returns a channel
	// closed when the pass finishes or is abandoned, or nil if no wait is needed.
	PauseAfterPass() <-chan struct{}
}
