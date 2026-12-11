package ui_test

import (
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// stars is a rating of five stars made of the public API alone: a Control whose
// stars are parts it declares as it draws, with its own keys.
type stars struct {
	handlers ui.Handlers
	Value    int
	pressed  []int // the parts a pointer event was aimed at
	typed    []string
	drawFn   func(*ui.DrawContext) // s.draw, made once: a method value made in each paint allocates
}

func newStars() *stars {
	s := &stars{}
	s.handlers.Key = s.key
	s.handlers.Pointer = s.pointer
	s.drawFn = s.draw
	return s
}

var starNames = [5]string{"Star 1", "Star 2", "Star 3", "Star 4", "Star 5"}

func (s *stars) part(target gfx.ID) (int, bool) { return target.In(s.handlers.Parts()) }

func (s *stars) key(event gfx.KeyEvent) gfx.EventResult {
	if event.Text != "" {
		s.typed = append(s.typed, event.Text)
		return gfx.EventResult{Handled: true}
	}
	i, ok := s.part(event.Target)
	if !ok {
		return gfx.EventResult{}
	}
	switch event.Key {
	case gfx.KeyRight:
		next := min(i+1, 4)
		return gfx.EventResult{Handled: true, Repaint: true, Focus: s.handlers.Parts().At(next), FocusVisible: true}
	case gfx.KeyLeft:
		prev := max(i-1, 0)
		return gfx.EventResult{Handled: true, Repaint: true, Focus: s.handlers.Parts().At(prev), FocusVisible: true}
	case gfx.KeyEnter, gfx.KeySpace:
		s.Value = i + 1
		return gfx.EventResult{Handled: true, Repaint: true}
	}
	return gfx.EventResult{}
}

func (s *stars) pointer(event gfx.PointerEvent) gfx.EventResult {
	if i, ok := s.part(event.Target); ok && event.Kind == gfx.PointerDown {
		s.pressed = append(s.pressed, i)
		s.Value = i + 1
		return gfx.EventResult{Handled: true, Repaint: true}
	}
	return gfx.EventResult{}
}

// draw declares a part for each star: a hit of its own with its name, drawn filled up
// to the value.
func (s *stars) draw(d *ui.DrawContext) {
	parts := s.handlers.Parts()
	for i := range 5 {
		r := gfx.Rect{X: d.Rect.X + float32(i)*34, Y: d.Rect.Y, Width: 32, Height: 32}
		color := d.Theme.Muted
		if i < s.Value {
			color = d.Theme.Primary
		}
		d.Canvas.Fill(r, color)
		d.Canvas.HitWithOptions(parts.At(i), r, starNames[i], gfx.HitOptions{Role: gfx.RoleButton})
	}
}

func (s *stars) page() {
	ui.Column().Pad(16).Gap(8).Children(func() {
		ui.Control("Rating", &s.handlers).Size(170, 32).Draw(s.drawFn)
		ui.Button("after")
	})
}

// A control declares the regions inside it as it draws; the pointer, the keys and the
// focus reach its handlers with the region as the target, so a component with
// several interactive parts is one Control.
func TestControlPartsTakeThePointerAndTheKeys(t *testing.T) {
	s := newStars()
	d := openPage(t, s.page)
	d.click("Star 4")
	if s.Value != 4 || len(s.pressed) == 0 || s.pressed[0] != 3 {
		t.Fatalf("a press on star 4: value %d, parts pressed %v", s.Value, s.pressed)
	}
	if d.Focused() != "Star 4" {
		t.Fatalf("the press focused %q", d.Focused())
	}
	d.key(gfx.KeyRight)
	if d.Focused() != "Star 5" {
		t.Fatalf("Right went to %q", d.Focused())
	}
	d.key(gfx.KeyLeft)
	d.key(gfx.KeyLeft)
	d.key(gfx.KeyEnter)
	if d.Focused() != "Star 3" || s.Value != 3 {
		t.Fatalf("focused %q, value %d after Left, Left, Enter", d.Focused(), s.Value)
	}
}

// A printable key typed while a part has the focus reaches the control's Key with
// its text, as typeahead needs; with a modifier it is the window's.
func TestControlKeyGetsPrintableKeys(t *testing.T) {
	s := newStars()
	d := openPage(t, s.page)
	d.click("Star 2")
	if _, err := d.driver.ShortcutChord(0, 'g'); err != nil {
		t.Fatal(err)
	}
	if _, err := d.driver.ShortcutChord(gfx.ModifierShift, 'r'); err != nil {
		t.Fatal(err)
	}
	if len(s.typed) != 2 || s.typed[0] != "g" || s.typed[1] != "r" {
		t.Fatalf("typed %q", s.typed)
	}
	if _, err := d.driver.ShortcutChord(gfx.ModifierMeta, 'k'); err != nil {
		t.Fatal(err)
	}
	if len(s.typed) != 2 {
		t.Fatalf("Meta+k reached the control: %q", s.typed)
	}
}

// What is aimed at another control or at the page is not the control's.
func TestControlPartsAreItsOwn(t *testing.T) {
	s := newStars()
	d := openPage(t, s.page)
	d.click("after")
	d.key(gfx.KeyRight)
	if _, err := d.driver.ShortcutChord(0, 'g'); err != nil {
		t.Fatal(err)
	}
	if s.Value != 0 || len(s.typed) != 0 {
		t.Fatalf("value %d, typed %q from a key on a button", s.Value, s.typed)
	}
}

// Declaring parts as it draws allocates nothing.
func TestControlPartsRepaintAllocates(t *testing.T) {
	s := newStars()
	d := openPage(t, s.page)
	d.click("Star 2")
	if allocs := testing.AllocsPerRun(100, d.repaint); allocs != 0 {
		t.Fatalf("%v allocations a repaint", allocs)
	}
}

// A ContextMenu on a control with parts keeps its rows and its backdrop apart from
// the parts: a click on any row chooses it, and the click that dismisses the menu
// presses no part, rather than either reaching the control as a press on a part.
func TestControlContextMenuIsNotItsParts(t *testing.T) {
	s := newStars()
	var chosen []string
	// A ContextMenu keeps the function it is given for a later paint, so a
	// closure made in the declaration would be allocated on every one.
	menu := func(menu *ui.MenuItems) {
		for _, label := range [...]string{"Clear", "Half", "Full"} {
			if menu.Item(label).Clicked() {
				chosen = append(chosen, label)
			}
		}
	}
	d := openPage(t, func() {
		ui.Column().Pad(16).Gap(8).Children(func() {
			rating := ui.Control("Rating", &s.handlers).Size(240, 32).Draw(s.drawFn)
			ui.ContextMenu(rating, menu)
		})
	})
	// The control's own area, right of the stars, opens the menu.
	rating := d.hit("Rating").Bounds
	x, y := rating.X+rating.Width-10, rating.Y+rating.Height/2
	openMenu := func() {
		t.Helper()
		if err := d.driver.ClickButton(x, y, gfx.PointerButtonSecondary); err != nil {
			t.Fatal(err)
		}
		if !d.has("Clear") {
			t.Fatal("a secondary press on the control did not open its menu")
		}
	}
	for _, label := range [...]string{"Clear", "Half", "Full"} {
		openMenu()
		d.click(label)
		if n := len(chosen); n == 0 || chosen[n-1] != label || d.has("Clear") {
			t.Fatalf("a click on %s chose %q, menu shown %v", label, chosen, d.has("Clear"))
		}
	}
	openMenu()
	if allocs := testing.AllocsPerRun(100, d.repaint); allocs != 0 {
		t.Fatalf("%v allocations a repaint with the menu open", allocs)
	}
	if err := d.driver.Click(rating.X+rating.Width/2, rating.Y+200); err != nil {
		t.Fatal(err)
	}
	if d.has("Clear") {
		t.Fatal("a click outside the menu left it open")
	}
	if len(s.pressed) != 0 || s.Value != 0 {
		t.Fatalf("the menu pressed the parts %v, value %d", s.pressed, s.Value)
	}
}
