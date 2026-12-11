package ui_test

import (
	"strings"
	"testing"

	"github.com/vivaui/viva/ui"
)

func TestMemoDoesNotReplayOneShotFocusRequests(t *testing.T) {
	request, runs := true, 0
	view := func() {
		ui.Memo(func() {
			runs++
			b := ui.Button("Target")
			if request {
				b.RequestFocus()
				request = false
			}
		})
	}
	mp := newMemoPage()
	mp.draw(view)
	target := embeddedHitID(t, mp.Surface, "Target")
	if mp.Surface.FocusOnce() != target {
		t.Fatal("the declaration did not issue its one-shot focus request")
	}
	for range 4 {
		mp.draw(view)
		if !mp.Surface.FocusOnce().IsZero() || !mp.Surface.FocusRequest().IsZero() {
			t.Fatal("a cached part repeated its one-shot focus command")
		}
	}
	if runs != 1 {
		t.Fatal("the focus-command fixture did not actually reuse its declaration")
	}
}

func TestMemoAutofocusKeepsItsOrderAroundDetachedOverlays(t *testing.T) {
	for _, mainLast := range []bool{false, true} {
		t.Run(map[bool]string{false: "PaneLast", true: "MainLast"}[mainLast], func(t *testing.T) {
			open := true
			main, pane := "", ""
			view := func() {
				ui.Memo(func() {
					showMain := func() { ui.TextField(&main, "Main", "").AutoFocus() }
					showPane := func() {
						ui.Drawer(&open, "Pane", ui.DrawerSpec{NonModal: true, Size: 300}, func() {
							ui.TextField(&pane, "Pane field", "").AutoFocus()
						}, nil)
					}
					if mainLast {
						showPane()
						showMain()
					} else {
						showMain()
						showPane()
					}
				})
			}
			mp := newMemoPage()
			for range 4 {
				mp.draw(view)
				label := "Pane field"
				if mainLast {
					label = "Main"
				}
				if mp.Surface.FocusRequest() != embeddedHitID(t, mp.Surface, label) {
					t.Fatal("retaining an overlay reordered the persistent autofocus requests")
				}
			}
			mp.page.Close()
		})
	}
}

func TestMemoCheckDetectsUntrackedFocusRequestChanges(t *testing.T) {
	second := false
	view := func() {
		ui.Memo(func() {
			first := ui.Button("First")
			last := ui.Button("Second")
			if second {
				last.AutoFocus()
			} else {
				first.AutoFocus()
			}
		})
	}
	mp := newMemoPageWith(ui.PageConfig{MemoCheck: true})
	mp.draw(view)
	second = true
	defer func() {
		message, _ := recover().(string)
		if !strings.Contains(message, "MemoCheck") {
			t.Fatalf("a changed focus request escaped declaration checking: %q", message)
		}
	}()
	mp.draw(view)
}

// A one-shot focus request is not replayed, so a part that makes one in an
// ordinary paint because of something its value does not cover would lose it
// when it is copied. MemoCheck declares the part and says so.
func TestMemoCheckSeesAOneShotFocusRequestTheValueDoesNotCover(t *testing.T) {
	pending := false
	view := func() {
		ui.Memo(func() {
			b := ui.Button("Target")
			if pending {
				b.RequestFocus()
			}
		})
	}
	mp := newMemoPageWith(ui.PageConfig{MemoCheck: true})
	mp.draw(view)
	pending = true
	defer func() {
		if r := recover(); r == nil || !strings.Contains(r.(string), "one-shot focus request") {
			t.Fatalf("recover() = %v", r)
		}
	}()
	mp.draw(view)
}
