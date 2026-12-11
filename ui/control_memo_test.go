package ui_test

import (
	"reflect"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestRetainedControlPartsRouteThroughTheWindow(t *testing.T) {
	s := newStars()
	runs := 0
	d := openPage(t, func() {
		ui.Column().Children(func() {
			ui.MemoOn(s.Value, func() {
				runs++
				ui.Control("Rating", &s.handlers).Size(170, 32).Draw(s.drawFn)
			})
			ui.Button("After")
		})
	})
	before := runs
	d.repaint()
	d.repaint()
	if runs != before {
		t.Fatal("unchanged custom control was declared instead of retained")
	}
	d.click("Star 4")
	d.key(gfx.KeyRight)
	d.key(gfx.KeyEnter)
	if s.Value != 5 || d.Focused() != "Star 5" {
		t.Fatalf("retained part input: value=%d focus=%q", s.Value, d.Focused())
	}
	if _, err := d.driver.ShortcutChord(0, 'g'); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(s.typed, []string{"g"}) {
		t.Fatalf("printable input lost its part target: %q", s.typed)
	}
}

func TestRetainedControlUnloadsDirectAndPartTargets(t *testing.T) {
	s := newStars()
	show, parentVersion := true, 0
	childRuns := 0
	view := func() {
		if show {
			ui.Part("parent")
			ui.MemoOn(parentVersion, func() {
				ui.Part("child")
				ui.Memo(func() {
					childRuns++
					ui.Control("Rating", &s.handlers).Size(170, 32).Draw(s.drawFn)
				})
			})
		}
	}
	mp := newMemoPage()
	mp.draw(view)
	direct := embeddedHitID(t, mp.Surface, "Rating")
	part := s.handlers.Parts().At(0)
	for range 5 {
		mp.draw(view)
	}
	parentVersion++
	mp.draw(view)
	if childRuns != 1 {
		t.Fatalf("a retained child was redeclared after its parent changed: %d runs", childRuns)
	}
	if result := mp.page.Key(gfx.KeyEvent{Target: part, Key: gfx.KeyEnter}); !result.Handled || s.Value != 1 {
		t.Fatal("the retained child's part route disappeared")
	}
	show = false
	mp.draw(view)
	for _, target := range []gfx.ID{direct, part} {
		if result := mp.page.Key(gfx.KeyEvent{Target: target, Text: "g"}); result.Handled {
			t.Fatal("an unmounted control still handled its stale key target")
		}
		if result := mp.page.Pointer(gfx.PointerEvent{Target: target, Kind: gfx.PointerDown}); result.Handled {
			t.Fatal("an unmounted control still handled its stale pointer target")
		}
	}
	if len(s.typed) != 0 {
		t.Fatal("a stale target reached the unmounted handler")
	}
}

func TestControlDrawAliasesBelongToTheRetainedScope(t *testing.T) {
	var tree gfx.Tree
	alias := tree.Feature("aliases").At(1)
	slider := ui.NewRangeSliderState(20, 80)
	slider.LowID = alias
	show, version := true, 0
	mp := newMemoPageWith(ui.PageConfig{Tree: &tree})
	view := func() {
		if show {
			ui.MemoOn(version, func() {
				ui.RangeSlider(slider).Width(240)
			})
		}
	}
	mp.draw(view)
	for range 5 {
		mp.draw(view)
	}
	if result := mp.page.Key(gfx.KeyEvent{Target: alias, Key: gfx.KeyRight}); !result.Handled || slider.Low <= 20 {
		t.Fatal("a Draw alias was discarded when its scope was skipped")
	}
	show = false
	mp.draw(view)
	before := slider.Low
	if result := mp.page.Key(gfx.KeyEvent{Target: alias, Key: gfx.KeyRight}); result.Handled || slider.Low != before {
		t.Fatal("a Draw alias outlived its unmounted scope")
	}
}

func TestControlDrawRetainsDragRegions(t *testing.T) {
	var handlers ui.Handlers
	var drag ui.DragState
	mp := newMemoPage()
	runs := 0
	view := func() {
		ui.Memo(func() {
			runs++
			ui.Control("Canvas", &handlers).Size(100, 100).Draw(func(d *ui.DrawContext) {
				part := handlers.Parts().At(0)
				d.Canvas.Hit(part, d.Rect)
				d.DragSource(&drag, part, d.Rect)
			})
		})
	}
	for range 4 {
		mp.draw(view)
	}
	if runs != 1 {
		t.Fatal("retaining a drawn drag source redeclared its control")
	}
	part := handlers.Parts().At(0)
	mp.page.Pointer(gfx.PointerEvent{Target: part, Kind: gfx.PointerDown, Button: gfx.PointerButtonPrimary, X: 1, Y: 1})
	result := mp.page.Pointer(gfx.PointerEvent{Kind: gfx.PointerMove, X: 20, Y: 20})
	if !result.Handled || !drag.Dragging() || drag.Source() != part {
		t.Fatal("a retained Draw source lost its pointer route")
	}
	mp.page.Close()
}

func TestMemoControlCheckEqualsRetaining(t *testing.T) {
	makeView := func(s *stars) func() {
		return func() {
			ui.MemoOn(s.Value, func() {
				ui.Control("Rating", &s.handlers).Size(170, 32).Draw(s.drawFn)
			})
		}
	}
	cached, checked := newMemoPage(), newMemoPageWith(ui.PageConfig{MemoCheck: true})
	view, checkView := makeView(newStars()), makeView(newStars())
	for range 4 {
		cached.draw(view)
		checked.draw(checkView)
		if !reflect.DeepEqual(cached.output(), checked.output()) {
			t.Fatal("retaining a Control changed its paint, hit or accessibility output")
		}
	}
}
