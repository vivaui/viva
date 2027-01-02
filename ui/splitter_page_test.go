package ui_test

import (
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func splitPageWith(split *ui.SplitterState) func() {
	return func() {
		ui.Row().Fill().Children(func() {
			ui.Column().Width(split.Pos).Children(func() { ui.Text("left") })
			ui.Splitter(split).Mins(80, 80).Label("Resize panes")
			ui.Column().Grow(1).Children(func() { ui.Text("right") })
		})
	}
}

// The page routes the keys of the focused divider, so a Splitter in a page needs no
// OnKey wiring to move with the arrows.
func TestSplitterKeysAreRoutedByThePage(t *testing.T) {
	split := ui.SplitterState{Pos: 200}
	d := openPage(t, splitPageWith(&split))
	d.click("Resize panes")
	d.key(gfx.KeyRight)
	if split.Pos != 200+16 {
		t.Fatalf("Right moved the splitter to %v, want 216", split.Pos)
	}
	d.key(gfx.KeyEnd)
	if want := float32(480 - 8 - 80); split.Pos != want {
		t.Fatalf("End moved the splitter to %v, want %v", split.Pos, want)
	}
	d.key(gfx.KeyHome)
	if split.Pos != 80 {
		t.Fatalf("Home moved the splitter to %v, want the minimum 80", split.Pos)
	}
}

// A window that is too narrow for the width the user chose clamps the pane, and the
// width they chose comes back when the window grows again.
func TestSplitterPreferredWidthSurvivesANarrowWindow(t *testing.T) {
	split := ui.SplitterState{Pos: 300}
	d := openPage(t, splitPageWith(&split))
	if split.Pos != 300 {
		t.Fatalf("the first pane is %v, want 300", split.Pos)
	}
	if err := d.driver.Resize(340, 480); err != nil {
		t.Fatal(err)
	}
	if want := float32(340 - 8 - 80); split.Pos != want {
		t.Fatalf("in a narrow window the first pane is %v, want %v", split.Pos, want)
	}
	if err := d.driver.Resize(480, 480); err != nil {
		t.Fatal(err)
	}
	if split.Pos != 300 {
		t.Fatalf("after the window grew the first pane is %v, want its preferred 300", split.Pos)
	}
}

type syncedSplitModel struct {
	split     ui.SplitterState
	paneWidth float32
}

func (m *syncedSplitModel) view() {
	m.paneWidth = m.split.Pos
	ui.Row().Fill().Children(func() {
		ui.Column().Width(m.paneWidth).Hit(gfx.Item(1), "First pane").Children(func() { ui.Text("left") })
		ui.Splitter(&m.split).Mins(80, 80).Label("Resize panes")
		ui.Column().Grow(1).Children(func() { ui.Text("right") })
	})
}

// Dragging a Splitter updates state.Pos during the pointer event pass; the
// repaint that follows must declare again rather than replaying the
// pre-mutation declaration kept during Delivering().
func TestSplitterDragUpdatesSyncedPaneOnRepaint(t *testing.T) {
	m := &syncedSplitModel{split: ui.SplitterState{Pos: 200}}
	d := openPage(t, m.view)
	x, y := center(d.hit("Resize panes").Bounds)
	if err := d.driver.Press(x, y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	if err := d.driver.Move(x+60, y); err != nil {
		t.Fatal(err)
	}
	if m.split.Pos != 260 {
		t.Fatalf("after drag move split.Pos = %v, want 260", m.split.Pos)
	}
	if m.paneWidth != 260 {
		t.Fatalf("after drag move paneWidth = %v, want 260 (stale declaration reused)", m.paneWidth)
	}
	if got := d.hit("First pane").Bounds.Width; got != 260 {
		t.Fatalf("after drag move First pane width = %v, want 260", got)
	}
	if err := d.driver.Move(x+20, y); err != nil {
		t.Fatal(err)
	}
	if m.split.Pos != 220 || m.paneWidth != 220 {
		t.Fatalf("after second drag move split.Pos = %v, paneWidth = %v, want 220", m.split.Pos, m.paneWidth)
	}
	if got := d.hit("First pane").Bounds.Width; got != 220 {
		t.Fatalf("after second drag move First pane width = %v, want 220", got)
	}
	if err := d.driver.Release(x+20, y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
}

// A SplitterBase moves as a Splitter does, and the application draws it where it is.
func TestSplitterBaseIsDrawnByThePage(t *testing.T) {
	split := ui.SplitterState{Pos: 200}
	drawn := 0
	d := openPage(t, func() {
		ui.Row().Fill().Children(func() {
			ui.Column().Width(split.Pos)
			ui.SplitterBase(&split).Mins(80, 80).SplitterThickness(3).Label("Resize panes").Draw(func(c *ui.DrawContext) {
				drawn++
				if c.Rect.X != split.Pos || c.Rect.Width != 3 {
					t.Errorf("the divider is at %v, want 3 wide at %v", c.Rect, split.Pos)
				}
			})
			ui.Column().Grow(1)
		})
	})
	if drawn == 0 {
		t.Fatal("Draw never ran")
	}
	d.click("Resize panes")
	d.key(gfx.KeyRight)
	if split.Pos != 216 {
		t.Fatalf("Right moved the divider to %v, want 216", split.Pos)
	}
}
