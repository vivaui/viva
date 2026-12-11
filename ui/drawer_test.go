package ui_test

import (
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

type drawerModel struct {
	open, nonModal   bool
	swipe            bool
	title            string
	side             ui.DrawerSide
	saves, behind    int
	Name             string
	inset            gfx.Insets
	titleLeading     float32
	titleTrailing    float32
	bodyFn, footerFn func()
}

func (m *drawerModel) page() {
	m.titleLeading, m.titleTrailing = ui.TitlebarInsets()
	if ui.Shortcut(ui.Primary, "s") {
		m.saves++
	}
	ui.Column().Pad(16).Gap(8).Children(func() {
		if ui.Button("Open").Clicked() {
			m.open = true
		}
		if ui.Button("Behind").Clicked() {
			m.behind++
		}
	})
	// A Drawer keeps the body and footer it is given for a later paint, so a
	// closure made here would be allocated on every one: they are made once.
	if m.bodyFn == nil {
		m.bodyFn = func() {
			ui.TextField(&m.Name, "Name", "")
		}
		m.footerFn = func() {
			if ui.Button("Done").Clicked() {
				m.open = false
			}
		}
	}
	ui.Drawer(&m.open, m.title, ui.DrawerSpec{Side: m.side, Size: 300, NonModal: m.nonModal, Swipe: m.swipe, Inset: m.inset}, m.bodyFn, m.footerFn)
}

// A Drawer comes in from its edge with its body in the panel, takes the keyboard for
// its first control, and Escape, its close button, a press beside it and its own
// buttons close it.
func TestDrawerOpensAndCloses(t *testing.T) {
	for _, close := range []string{"escape", "close", "outside", "done"} {
		t.Run(close, func(t *testing.T) {
			m := &drawerModel{title: "Host"}
			d := openPage(t, m.page)
			d.click("Open")
			if err := d.driver.Advance(time.Second); err != nil {
				t.Fatal(err)
			}
			name := d.hit("Name").Bounds
			if !d.page.Overlay() || name.X < 480-300 || name.X+name.Width > 480 {
				t.Fatalf("overlay %v, the body at %v is not in the right 300 of the window", d.page.Overlay(), name)
			}
			if d.Focused() != "Name" {
				t.Fatalf("focus is on %q, not the first control", d.Focused())
			}
			if done := d.hit("Done").Bounds; done.Y < name.Y+name.Height {
				t.Fatalf("the footer %v is not under the body %v", done, name)
			}
			switch close {
			case "escape":
				d.key(gfx.KeyEscape)
			case "close":
				d.click("Close drawer")
			case "outside":
				if err := d.driver.Click(20, 400); err != nil {
					t.Fatal(err)
				}
			case "done":
				d.click("Done")
			}
			if m.open || m.behind != 0 {
				t.Fatalf("open %v, the page behind took %d presses", m.open, m.behind)
			}
		})
	}
}

// Without a title the body has the panel to itself; a drawer from the left is on
// the left.
func TestDrawerUntitledAndLeft(t *testing.T) {
	m := &drawerModel{side: ui.DrawerLeft}
	d := openPage(t, m.page)
	d.click("Open")
	if err := d.driver.Advance(time.Second); err != nil {
		t.Fatal(err)
	}
	name := d.hit("Name").Bounds
	if name.X > 1 || name.Y > 1 || d.has("Close drawer") {
		t.Fatalf("an untitled left drawer's body starts at %v, close shown %v", name, d.has("Close drawer"))
	}
}

// A NonModal drawer leaves the keyboard to the page: the page's shortcuts act.
func TestDrawerNonModal(t *testing.T) {
	m := &drawerModel{title: "Assistant", nonModal: true}
	d := openPage(t, m.page)
	d.click("Open")
	if d.page.Overlay() || d.Focused() == "Name" {
		t.Fatalf("overlay %v, focus %q", d.page.Overlay(), d.Focused())
	}
	if _, err := d.driver.ShortcutChord(ui.Primary, 's'); err != nil {
		t.Fatal(err)
	}
	if m.saves != 1 {
		t.Fatal("the page's Shortcut did not act with a NonModal drawer open")
	}
}

// A swipe on the handle moves the panel under the pointer; let go short of half its
// size it slides back, past half or thrown it closes; it opens again where it opens.
func TestDrawerSwipe(t *testing.T) {
	m := &drawerModel{title: "Host", side: ui.DrawerBottom, swipe: true}
	d := openPage(t, m.page)
	d.click("Open")
	if err := d.driver.Advance(time.Second); err != nil { // its entrance
		t.Fatal(err)
	}
	field := d.hit("Name").Bounds
	handle := d.hit("Drag to dismiss").Bounds
	x, y := handle.X+handle.Width/2, handle.Y+handle.Height/2
	drag := func(by float32, over time.Duration) {
		t.Helper()
		if err := d.driver.Press(x, y, gfx.PointerButtonPrimary); err != nil {
			t.Fatal(err)
		}
		if err := d.driver.Advance(over); err != nil {
			t.Fatal(err)
		}
		if err := d.driver.Move(x, y+by); err != nil {
			t.Fatal(err)
		}
	}
	release := func(by float32) {
		t.Helper()
		if err := d.driver.Release(x, y+by, gfx.PointerButtonPrimary); err != nil {
			t.Fatal(err)
		}
	}

	drag(60, time.Second) // slowly, less than half of 300
	if moved := d.hit("Name").Bounds.Y - field.Y; moved < 59 || moved > 61 {
		t.Fatalf("the body moved %v under a 60px drag", moved)
	}
	release(60)
	if err := d.driver.Advance(time.Second); err != nil {
		t.Fatal(err)
	}
	if !m.open || d.hit("Name").Bounds != field {
		t.Fatalf("let go short: open %v, body at %v, not %v", m.open, d.hit("Name").Bounds, field)
	}

	drag(40, 20*time.Millisecond) // thrown: 2000 px/s
	release(40)
	if m.open {
		t.Fatal("a throw did not close the drawer")
	}

	m.open = true // again, in the next paint
	d.repaint()
	if err := d.driver.Advance(time.Second); err != nil {
		t.Fatal(err)
	}
	if d.hit("Name").Bounds != field {
		t.Fatalf("it opened again at %v, not %v", d.hit("Name").Bounds, field)
	}
	drag(200, time.Second) // past half
	release(200)
	if m.open {
		t.Fatal("dragged past half, the drawer stayed open")
	}
}

func BenchmarkDrawerOpen(b *testing.B) {
	m := &drawerModel{open: true, title: "Host"}
	page, canvas := ui.NewPage(ui.PageConfig{Theme: &pageTheme}), benchCanvas()
	b.ReportAllocs()
	for b.Loop() {
		drawPage(page, canvas, m.page)
	}
}

// A Drawer with a swipe handle repaints without allocating.
func TestDrawerSwipeRepaintAllocates(t *testing.T) {
	m := &drawerModel{open: true, title: "Host", side: ui.DrawerBottom, swipe: true}
	d := openPage(t, m.page)
	if allocs := testing.AllocsPerRun(100, d.repaint); allocs != 0 {
		t.Fatalf("%v allocations a repaint", allocs)
	}
}

// A drawer can leave a strip of the window it does not own outside itself: the
// panel, its body and its dismiss target stay within the frame less Inset, and a
// press on the strip still reaches the page.
func TestDrawerInsetLeavesTheWindowEdgeOutside(t *testing.T) {
	m := &drawerModel{title: "Host", inset: gfx.Insets{Top: 40, Right: 20, Bottom: 10, Left: 20}}
	d := openPage(t, m.page)
	d.click("Open")
	if err := d.driver.Advance(time.Second); err != nil {
		t.Fatal(err)
	}
	name, done := d.hit("Name").Bounds, d.hit("Done").Bounds
	if name.X < 480-20-300 || name.X+name.Width > 460 || name.Y < 40 || done.Y+done.Height > 470 {
		t.Fatalf("body %v, footer %v outside the inset viewport", name, done)
	}
	if err := d.driver.Click(10, 10); err != nil {
		t.Fatal(err)
	}
	if !m.open {
		t.Fatal("a press on the strip outside the drawer's viewport closed it")
	}
	if err := d.driver.Click(60, 400); err != nil {
		t.Fatal(err)
	}
	if m.open {
		t.Fatal("a press beside the panel did not close it")
	}
}

// In a custom-titlebar window a drawer still covers the whole window, the
// titlebar strip included, but its title and close button start below the strip
// the window buttons cover, and a press on the strip beside the panel is a
// press on the backdrop. The strip's height is whatever the window configured;
// the insets at its ends are platform ones and are not what keeps a title clear.
func TestDrawerHeaderKeepsClearOfTheTitlebar(t *testing.T) {
	m := &drawerModel{title: "Host", side: ui.DrawerLeft}
	const strip = float32(36)
	d := openPageWith(t, ui.PageConfig{View: m.page}, app.Config{
		WindowMode: app.WindowCustomTitlebar, TitlebarHeight: strip, Width: 480, Height: 480,
	})
	d.click("Open")
	if err := d.driver.Advance(time.Second); err != nil {
		t.Fatal(err)
	}
	close, name := d.hit("Close drawer").Bounds, d.hit("Name").Bounds
	if close.Y < strip || name.Y < strip || close.Y > strip+24 {
		t.Fatalf("close %v and body %v do not start just under the %vpx titlebar strip", close, name, strip)
	}
	left := max(float32(300), m.titleLeading)
	right := float32(480) - m.titleTrailing
	if left >= right {
		t.Fatalf("no unoccupied titlebar region remains beside the drawer: leading %v, trailing %v", m.titleLeading, m.titleTrailing)
	}
	if err := d.driver.Click((left+right)/2, strip/2); err != nil {
		t.Fatal(err)
	}
	if m.open {
		t.Fatal("the scrim does not cover the titlebar strip: a press there left the drawer open")
	}
}
