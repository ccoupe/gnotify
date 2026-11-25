//go:build gogui

package display

import (
	"reflect"
	"testing"
	"testing/synctest"
	"time"

	"github.com/go-gui-org/go-gui/gui"
)

func TestGoGuiHandoffHoldsLastFragment(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := NewGoGui("test", 800, 600, "", 96)
		defer d.Close()
		d.Show("one two six ten more")
		pageTexts(d)
		// Let the first pass wrap normally, then request a switch during
		// the repeat. Repeat pages need their full dwell time too.
		for range 2 {
			time.Sleep(time.Second)
			synctest.Wait()
			pageTexts(d)
		}
		done := d.PauseAfterPass()
		if done == nil {
			t.Fatal("cannot interrupt a repeat pass")
		}
		time.Sleep(time.Second)
		synctest.Wait()
		pageTexts(d)
		time.Sleep(time.Second - time.Millisecond)
		synctest.Wait()
		select {
		case <-done:
			t.Fatal("handoff was released before the last page finished")
		default:
		}
		time.Sleep(time.Millisecond)
		synctest.Wait()
		select {
		case <-done:
		default:
			t.Fatal("paging pass did not finish")
		}
		// Let the GUI win the race to build the next frame before the
		// scheduler submits the replacement. No outgoing page may flash.
		if got := pageTexts(d); !reflect.DeepEqual(got, []string{"more", ""}) {
			t.Fatalf("outgoing page changed at handoff: %q", got)
		}
		if d.PauseAfterPass() != nil {
			t.Fatal("completed handoff asked the scheduler to wait again")
		}
		d.Show("one two six ten more") // The waiting entry may have expired.
		if got := pageTexts(d); !reflect.DeepEqual(got, []string{"one two", "six ten"}) {
			t.Fatalf("same text did not resume paging: %q", got)
		}
	})
}

func TestGoGuiSinglePageCannotBeReplacedImmediately(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := NewGoGui("test", 800, 600, "", 96)
		defer d.Close()
		d.Show("Hello world")
		done := d.PauseAfterPass()
		pageTexts(d)
		time.Sleep(time.Second - time.Millisecond)
		synctest.Wait()
		select {
		case <-done:
			t.Fatal("single page released too soon")
		default:
		}
		time.Sleep(time.Millisecond)
		synctest.Wait()
		select {
		case <-done:
		default:
			t.Fatal("single page never released the handoff")
		}
	})
}

func TestGoGuiReplacementGetsOwnPagingTimer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := NewGoGui("test", 800, 600, "", 96)
		defer d.Close()
		d.window.SetView(d.view)
		expectFrame := func(want ...string) {
			t.Helper()
			d.window.FrameFn()
			var got []string
			for _, r := range d.window.Renderers() {
				if r.Kind == gui.RenderText && r.Text != "" {
					got = append(got, r.Text)
				}
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("frame = %q, want %q", got, want)
			}
		}
		d.Show("one two six ten more")
		expectFrame("one two", "six ten")
		time.Sleep(time.Second)
		synctest.Wait()
		expectFrame("more")
		oldEpoch := d.pageEpoch

		time.Sleep(500 * time.Millisecond)
		d.Show("red blue pink tan green")
		expectFrame("red blue", "pink tan")
		// Simulate a callback from the old message that was already in flight
		// when Show stopped its timer.
		d.advancePage(oldEpoch)
		time.Sleep(500 * time.Millisecond)
		synctest.Wait()
		expectFrame("red blue", "pink tan")

		wakes := make(chan struct{}, 1)
		d.window.SetWakeMainFn(func() { wakes <- struct{}{} })
		time.Sleep(500 * time.Millisecond)
		synctest.Wait()
		select {
		case <-wakes:
		default:
			t.Fatal("page change did not wake the native event loop")
		}
		expectFrame("green")
		d.window.SetWakeMainFn(nil)
	})
}
