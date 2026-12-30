package ui_test

import (
	"runtime"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

// clickDriver opens view in a driver and returns a click on a labelled control.
func clickDriver(tb testing.TB, view func()) (*app.Driver, func(string)) {
	tb.Helper()
	driver, err := app.NewDriver(desktop.Configure(ui.NewPage(ui.PageConfig{View: view}), app.Config{Width: 400, Height: 300}), nil)
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(func() { driver.Close() })
	return driver, func(label string) {
		for _, hit := range driver.Snapshot().Hits {
			if hit.Label == label && !hit.IsLabel {
				b := hit.Bounds
				if err := driver.Click(b.X+b.Width/2, b.Y+b.Height/2); err != nil {
					tb.Fatal(err)
				}
				return
			}
		}
		tb.Fatalf("no control %q", label)
	}
}

// Work a handler defers may ask where its element is.
func TestAfterPaintOfAClickFindsItsElementLaidOut(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var got gfx.Rect
	var canvas *gfx.Canvas
	config := desktop.Configure(ui.NewPage(ui.PageConfig{View: func() {
		button := ui.Button("Go").Width(120).Height(30)
		if button.Clicked() {
			canvas.AfterPaint(func() { got = button.Rect() })
		}
	}}), app.Config{Width: 400, Height: 300})
	paint := config.Paint
	config.Paint = func(c *gfx.Canvas, size gfx.Size) { canvas = c; paint(c, size) }
	driver, err := app.NewDriver(config, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()
	b := driver.Snapshot().Hits[0].Bounds
	if err := driver.Click(b.X+b.Width/2, b.Y+b.Height/2); err != nil {
		t.Fatal(err)
	}
	if got.Width != 120 || got.Height != 30 {
		t.Fatalf("the deferred work saw the button at %+v", got)
	}
}

// A page that only ever gets clicks lets go of what it no longer declares.
func TestClicksAloneDoNotRetainWhatThePageDropped(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	round := 0
	_, click := clickDriver(t, func() {
		if ui.Button("Next").Clicked() {
			round++
		}
		for i := range 5 {
			ui.KeyInt(round*5 + i)
			ui.Memo(func() {
				*ui.State[[64]int]("held") = [64]int{i}
				ui.Text("row")
			})
		}
	})
	heap := func() uint64 {
		runtime.GC()
		runtime.GC()
		var stats runtime.MemStats
		runtime.ReadMemStats(&stats)
		return stats.HeapAlloc
	}
	for range 100 {
		click("Next")
	}
	before := heap()
	for range 1000 {
		click("Next")
	}
	if after := heap(); after > before+(1<<19) {
		t.Fatalf("1000 clicks grew the live heap from %d to %d bytes", before, after)
	}
}

func BenchmarkClickBesideAList(b *testing.B) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var list ui.ListState
	count := 0
	driver, click := clickDriver(b, func() {
		if ui.Button("Add").Clicked() {
			count++
		}
		ui.Textf("%d", count)
		ui.List(&list, 1000, func(ui.ListRow) { ui.Text("row") }).Fill()
	})
	click("Add")
	at := driver.Snapshot().Hits[0].Bounds
	b.ReportAllocs()
	for b.Loop() {
		if err := driver.Click(at.X+4, at.Y+4); err != nil {
			b.Fatal(err)
		}
	}
}
