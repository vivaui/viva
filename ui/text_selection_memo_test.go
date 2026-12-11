package ui_test

import (
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestMemoTextSelectionRetainsTextsSelectionAndMovedGeometry(t *testing.T) {
	var area ui.TextSelectionState
	runs, innerRuns, top := 0, 0, float32(0)
	show := true
	view := func() {
		ui.Slot().Height(top)
		if show {
			ui.Memo(func() {
				runs++
				ui.TextSelectionArea(&area).Children(func() {
					ui.Text("First")
					ui.Memo(func() {
						innerRuns++
						ui.Text("Last")
					})
				})
			})
		}
	}
	mp := newMemoPage()
	for range 4 {
		mp.draw(view)
	}
	if runs != 1 || innerRuns != 1 {
		t.Fatal("a stable selectable area did not retain its declaration")
	}
	area.SelectAll()
	mp.draw(view)
	if area.Text() != "First\nLast" || runs != 2 || innerRuns != 2 {
		t.Fatal("selecting retained text did not redraw its highlights or nested text")
	}
	top = 70
	mp.draw(view)
	if runs != 2 || area.Text() != "First\nLast" {
		t.Fatal("moving a retained area lost its selection or redeclared it")
	}
	for _, text := range mp.Surface.Texts() {
		if text.Value == "First" && text.Bounds.Y < top {
			t.Fatal("retained selectable text kept its old position")
		}
	}
	show = false
	mp.draw(view)
	if area.Has() || area.Text() != "" {
		t.Fatal("unmounting an area retained selectable text payloads")
	}
	mp.page.Close()
}

// A Memo declared in a TextSelectionArea is kept: its texts are added to the area
// again on every paint, with the selection over them as it is, and two of its
// texts in a row are still joined with a tab.
func TestMemoInsideTextSelectionAreaKeepsItsTexts(t *testing.T) {
	for _, inRow := range []bool{false, true} {
		var area ui.TextSelectionState
		runs := 0
		view := func() {
			ui.TextSelectionArea(&area).Children(func() {
				ui.Text("First")
				ui.Memo(func() {
					runs++
					if inRow {
						ui.Row().Children(func() {
							ui.Text("Second")
							ui.Text("Last")
						})
					} else {
						ui.Text("Last")
					}
				})
			})
		}
		mp := newMemoPage()
		for range 4 {
			mp.draw(view)
		}
		if runs != 1 {
			t.Fatalf("in a row %v: a Memo in a selectable area was declared %d times", inRow, runs)
		}
		area.SelectAll()
		mp.draw(view)
		want := "First\nLast"
		if inRow {
			want = "First\nSecond\tLast"
		}
		if area.Text() != want || runs != 1 {
			t.Fatalf("in a row %v: a kept text was not selected with the area: %q, %d runs", inRow, area.Text(), runs)
		}
		mp.page.Close()
	}
}

func TestMemoSelectableTextKeepsNativeDragCopyAndMenu(t *testing.T) {
	for _, check := range []bool{false, true} {
		t.Run(map[bool]string{false: "Retained", true: "Check"}[check], func(t *testing.T) {
			s := &selectable{t: t}
			page := ui.NewPage(ui.PageConfig{MemoCheck: check, View: func() {
				ui.Memo(func() {
					ui.TextSelectionArea(&s.area).Gap(4).Children(func() {
						ui.Text("first words")
						ui.Text("decoration").Unselectable()
						ui.Memo(func() { ui.Text("last words") })
					})
				})
			}})
			s.open(page)
			for range 4 {
				s.must(s.driver.Paint())
			}
			fx, fy := s.start("first words")
			tx, ty := s.end("last words")
			s.drag(fx, fy, tx, ty)
			if got := s.copied(); got != "first words\nlast words" {
				t.Fatalf("retained text copied %q", got)
			}
			s.must(s.driver.Key(gfx.KeyEscape, 0))
			s.must(s.driver.Paint())
			if s.area.Has() {
				t.Fatal("Escape did not clear a retained selection")
			}
			s.must(s.driver.Key(gfx.KeyF10, gfx.ModifierShift))
			item := s.text("Select All")
			s.must(s.driver.Click(item.X+item.Width/2, item.Y+item.Height/2))
			s.must(s.driver.Paint())
			if got := s.copied(); got != "first words\nlast words" {
				t.Fatalf("retained selection menu copied %q", got)
			}
		})
	}
}

func BenchmarkMemoTextSelectionArea(b *testing.B) {
	var area ui.TextSelectionState
	view := func() {
		ui.Memo(func() { selectionPage(&area)() })
	}
	mp := newMemoPage()
	defer mp.page.Close()
	for range 4 {
		mp.draw(view)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		mp.draw(view)
	}
}
