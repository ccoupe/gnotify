// Package display provides a console-based fake display for testing.
package display

import "fmt"

// Console is a no-op display that prints to stdout. Useful for testing.
type Console struct{}

// NewConsole returns a new Console display.
func NewConsole() *Console {
	return &Console{}
}

// Show prints the text to stdout.
func (c *Console) Show(text string) {
	fmt.Println("[display]", text)
}

// Blank prints a blank indicator to stdout.
func (c *Console) Blank() {
	fmt.Println("[display] (blank)")
}

// Close is a no-op for the console display.
func (c *Console) Close() {}

// Ensure Console implements Display.
var _ Display = (*Console)(nil)
