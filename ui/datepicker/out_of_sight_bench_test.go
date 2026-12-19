package datepicker_test

import (
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/datepicker"
	"github.com/vivaui/viva/ui/desktop"
)

// BenchmarkDatePickerAnchorInSight measures a paint with the date field open in
// view and one that closes it after its trigger is scrolled wholly out of sight.
// The date picker is a Popover, so the second path is the popover anchor check
// and the repaint it asks for.
func BenchmarkDatePickerAnchorInSight(b *testing.B) {
	for _, scrolled := range []bool{false, true} {
		name := "visible"
		if scrolled {
			name = "scrolled-out"
		}
		b.Run(name, func(b *testing.B) {
			value := date(2026, 11, 18)
			pick := datepicker.New().Clock(today)
			offset := float32(0)
			view := func() {
				ui.Column().Fill().Children(func() {
					ui.ScrollAt(offset).Height(120).FillWidth().Children(func() {
						ui.Column().FillWidth().Children(func() {
							pick.View("Due", &value).Width(220)
							ui.Slot().Height(160).Shrink(0)
						})
					})
				})
			}
			page := ui.NewPage(ui.PageConfig{View: view})
			driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 480, Height: 480}), nil)
			if err != nil {
				b.Fatal(err)
			}
			defer driver.Close()
			find := func() gfx.Rect {
				for _, hit := range driver.Snapshot().Hits {
					if hit.Label == "2026-11-18" && !hit.IsLabel && !hit.Backdrop {
						return hit.Bounds
					}
				}
				b.Fatal("no date trigger hit")
				return gfx.Rect{}
			}
			open := func() {
				if err := driver.Paint(); err != nil {
					b.Fatal(err)
				}
				r := find()
				if err := driver.Click(r.X+r.Width/2, r.Y+r.Height/2); err != nil {
					b.Fatal(err)
				}
				if err := driver.Paint(); err != nil {
					b.Fatal(err)
				}
				var month bool
				for _, hit := range driver.Snapshot().Hits {
					if hit.Label == "Next month" && !hit.IsLabel {
						month = true
					}
				}
				if !month {
					b.Fatal("the date picker did not open")
				}
			}
			b.ReportAllocs()
			if !scrolled {
				open()
				b.ResetTimer()
				for b.Loop() {
					if err := driver.Paint(); err != nil {
						b.Fatal(err)
					}
				}
				return
			}
			if err := driver.Paint(); err != nil {
				b.Fatal(err)
			}
			for b.Loop() {
				b.StopTimer()
				offset = 0
				open()
				offset = 160
				b.StartTimer()
				if err := driver.Paint(); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
