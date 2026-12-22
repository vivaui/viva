package hovercard_test

import (
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
	"github.com/vivaui/viva/ui/hovercard"
)

type sightDriver struct {
	t       *testing.T
	driver  *app.Driver
	inv     *app.Invalidator
	offset  float32
	open    *bool
	changes []bool
}

func openSight(t *testing.T) *sightDriver {
	t.Helper()
	s := &sightDriver{t: t, inv: new(app.Invalidator)}
	view := s.view
	page := ui.NewPage(ui.PageConfig{View: view})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 480, Height: 480, Invalidator: s.inv}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(driver.Close)
	s.driver = driver
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	return s
}

func (s *sightDriver) view() {
	ui.Column().Fill().Children(func() {
		ui.Slot().Height(60)
		ui.ScrollAt(s.offset).Grow(1).FillWidth().Children(func() {
			ui.Column().FillWidth().Pad(16).Items(ui.Start).Children(func() {
				anchor := ui.Button("Profile").Outline().Width(160)
				card := &hovercard.Card{
					Anchor: anchor,
					Title:  "Ada Lovelace",
					Body:   func() { ui.Button("Engine") },
					Open:   s.open,
				}
				card.Delays(time.Millisecond, time.Hour)
				if s.open != nil {
					card.OnOpenChange = func(open bool) { s.changes = append(s.changes, open) }
				}
				hovercard.View("Profile", card)
				for range 80 {
					ui.Slot().Height(40).Shrink(0)
				}
			})
		})
	})
}

func (s *sightDriver) repaint() {
	s.t.Helper()
	s.inv.Invalidate()
	if err := s.driver.Pump(); err != nil {
		s.t.Fatal(err)
	}
}

func (s *sightDriver) hasText(value string) bool {
	for _, text := range s.driver.Snapshot().Texts {
		if text.Value == value {
			return true
		}
	}
	return false
}

func (s *sightDriver) openCard() {
	s.t.Helper()
	anchor := s.driver.Snapshot().Hits
	var profile gfx.Rect
	found := false
	for _, hit := range anchor {
		if hit.Label == "Profile" && !hit.IsLabel && !hit.Backdrop {
			profile, found = hit.Bounds, true
		}
	}
	if !found {
		s.t.Fatal("no Profile anchor hit")
	}
	if err := s.driver.Move(center(profile)); err != nil {
		s.t.Fatal(err)
	}
	if err := s.driver.Advance(2 * time.Millisecond); err != nil {
		s.t.Fatal(err)
	}
	if !s.hasText("Ada Lovelace") {
		s.t.Fatal("the hover card did not open while the anchor was in view")
	}
}

// A hover card hangs off its anchor: when the anchor is scrolled wholly out of
// sight the card closes at once through the caller's Open state (or the view's
// own), reporting OnOpenChange, instead of waiting for the close delay or
// floating over content that is not its anchor.
func TestHoverCardClosesWhenItsAnchorIsScrolledOutOfSight(t *testing.T) {
	t.Run("caller open", func(t *testing.T) {
		open := false
		s := openSight(t)
		s.open = &open
		s.repaint()
		s.openCard()
		if !open {
			t.Fatal("the open card did not write the caller's open state")
		}
		anchor := s.driver.Snapshot().Hits
		var profile gfx.Rect
		for _, hit := range anchor {
			if hit.Label == "Profile" && !hit.IsLabel && !hit.Backdrop {
				profile = hit.Bounds
			}
		}
		// Scroll the anchor wholly above the scroll area's top edge.
		s.offset = profile.Y + profile.Height - 60 + 1
		s.repaint()
		if open {
			t.Fatal("the anchor is out of sight and the caller's open state stayed true")
		}
		if s.hasText("Ada Lovelace") || s.hasText("Engine") {
			t.Fatal("the anchor is out of sight and the card still paints")
		}
		if len(s.changes) != 2 || !s.changes[0] || s.changes[1] {
			t.Fatalf("OnOpenChange calls = %v, want [true false]", s.changes)
		}
	})
	t.Run("view state", func(t *testing.T) {
		s := openSight(t)
		s.openCard()
		var profile gfx.Rect
		for _, hit := range s.driver.Snapshot().Hits {
			if hit.Label == "Profile" && !hit.IsLabel && !hit.Backdrop {
				profile = hit.Bounds
			}
		}
		s.offset = profile.Y + profile.Height - 60 + 1
		s.repaint()
		if s.hasText("Ada Lovelace") || s.hasText("Engine") {
			t.Fatal("the anchor is out of sight and the card still paints")
		}
		if err := s.driver.Move(470, 470); err != nil {
			t.Fatal(err)
		}
		s.offset = 0
		s.repaint()
		if s.hasText("Ada Lovelace") {
			t.Fatal("the card came back with its anchor")
		}
	})
}

func BenchmarkViewAnchorInSight(b *testing.B) {
	for _, scrolled := range []bool{false, true} {
		name := "visible"
		if scrolled {
			name = "scrolled-out"
		}
		b.Run(name, func(b *testing.B) {
			open := true
			offset := float32(0)
			if scrolled {
				offset = 160
			}
			card := &hovercard.Card{
				Title:       "Ada Lovelace",
				Description: "First programmer.",
				Open:        &open,
				Body:        func() {},
			}
			card.Delays(0, time.Hour)
			view := func() {
				ui.Column().Fill().Children(func() {
					ui.ScrollAt(offset).Height(120).FillWidth().Children(func() {
						ui.Column().FillWidth().Children(func() {
							card.Anchor = ui.Button("Profile").Outline().Width(160)
							hovercard.View("Profile", card)
							ui.Slot().Height(160).Shrink(0)
						})
					})
				})
			}
			canvas := &gfx.Canvas{}
			canvas.SetMeasurer(func(value string, size, weight float32) float32 { return float32(len(value)) * size / 2 })
			page := ui.NewPage(ui.PageConfig{View: view})
			draw := func() {
				canvas.BeginFrame()
				canvas.Reset()
				page.Draw(canvas, gfx.Rect{Width: 480, Height: 480}, view)
				canvas.EndFrame()
			}
			draw()
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				if scrolled {
					open = true
				}
				draw()
			}
		})
	}
}
