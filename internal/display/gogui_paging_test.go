//go:build gogui

package display

import (
	"reflect"
	"testing"
	"testing/synctest"
	"time"

	"github.com/go-gui-org/go-gui/gui"
)

func pageTexts(d *GoGuiDisplay) []string {
	layout := d.view(d.window).GenerateLayout(d.window)
	var texts []string
	var walk func(gui.Layout)
	walk = func(l gui.Layout) {
		if l.Shape != nil && l.Shape.TC != nil {
			texts = append(texts, l.Shape.TC.Text)
		}
		for _, child := range l.Children {
			walk(child)
		}
	}
	walk(layout)
	return texts
}

func TestGoGuiPagesTwoLinesAndWrapsWithoutBlankPage(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := NewGoGui("test", 800, 600, "", 96)
		defer d.Close()
		expect := func(want ...string) {
			t.Helper()
			if got := pageTexts(d); !reflect.DeepEqual(got, want) {
				t.Fatalf("page = %q, want %q", got, want)
			}
		}
		const text = "one two six ten more"
		d.Show(text)
		expect("one two", "six ten")
		time.Sleep(time.Second)
		synctest.Wait()
		expect("more", "")
		d.Show(text) // Repeating the same text must not reset the page or its timer.
		expect("more", "")
		time.Sleep(time.Second)
		synctest.Wait()
		expect("one two", "six ten")
		d.Show("Hello world")
		expect("Hello", "world")
		time.Sleep(time.Second)
		synctest.Wait()
		expect("Hello", "world")
		d.Blank()
		expect("", "")
	})
}

func TestGoGuiFontFixedAcrossWindowSizes(t *testing.T) {
	for _, size := range []int{240, 800} {
		d := NewGoGui("test", size, size, "Test Family", 48)
		d.Show("font test")
		layout := d.view(d.window).GenerateLayout(d.window)
		style := layout.Children[0].Children[0].Children[0].Shape.TC.TextStyle
		if style.Size != 48 || style.Family != "Test Family" || style.Color.A == 0 {
			t.Fatalf("window %d changed configured font or visibility: %+v", size, style)
		}
		if d.layoutWidth > float32(size) {
			t.Fatal("viewport exceeds window width")
		}
		d.Close()
	}
}

func TestGoGuiPagingStopsOnClose(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := NewGoGui("test", 800, 600, "", 96)
		d.Show("one two six ten more")
		pageTexts(d)
		done := d.PauseAfterPass()
		d.Close()
		time.Sleep(time.Second)
		synctest.Wait()
		if d.pageTimer != nil || d.firstLine != 0 {
			t.Fatal("paging continued after Close")
		}
		select {
		case <-done:
		default:
			t.Fatal("Close did not release a waiter for the handoff")
		}
	})
}
