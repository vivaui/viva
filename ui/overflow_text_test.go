package ui_test

import (
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/overflowtext"
)

func TestOverflowText(t *testing.T) {
	const name = "WorkspaceIndex👩🏽‍💻ControllerImplementation.go"
	for _, duration := range []time.Duration{0, 200 * time.Millisecond, 400 * time.Millisecond} {
		t.Run(duration.String(), func(t *testing.T) {
			width := float32(84)
			clicks := 0
			reveal := overflowtext.New()
			d := openPage(t, func() {
				ui.Column().Pad(20).Children(func() {
					id := ui.ID()
					if ui.Row().Size(width, 28).Items(ui.Center).Clip().HitWith(id, "Open", gfx.HitOptions{Role: gfx.RoleButton}).Children(func() {
						reveal.Label(name, overflowtext.Spec{Owner: id, Height: 28, Fade: 12, Limit: 16, Duration: duration})
					}).Clicked() {
						clicks++
					}
				})
			})
			bounds := d.hit("Open").Bounds
			preview := func() gfx.Text {
				t.Helper()
				var base, over gfx.Text
				for _, label := range d.driver.Snapshot().Texts {
					if label.Value == name {
						base = label
					}
					if label.Layer == uint16(ui.LayerPaneChrome) {
						over = label
					}
				}
				if base.Value != name || (over.Value != "" && (over.Bounds.X != base.Bounds.X || over.Bounds.Y != base.Bounds.Y || over.Style != base.Style)) {
					t.Fatalf("label moved: base %+v preview %+v", base, over)
				}
				return over
			}
			if preview().Value != "" {
				t.Fatal("revealed without hover")
			}
			for _, primitive := range d.driver.Snapshot().Primitives {
				if primitive.Layer == uint16(ui.LayerPaneChrome) {
					t.Fatalf("resting fade painted on the pane chrome: %+v", primitive)
				}
			}
			if err := d.driver.Move(center(bounds)); err != nil {
				t.Fatal(err)
			}
			start := preview()
			if err := d.driver.Advance(100 * time.Millisecond); err != nil {
				t.Fatal(err)
			}
			mid := preview()
			if err := d.driver.Advance(400 * time.Millisecond); err != nil {
				t.Fatal(err)
			}
			end := preview()
			if end.Value != "WorkspaceIndex👩🏽‍💻…" || end.ClipOf.Right() <= bounds.Right() || d.hit("Open").Bounds != bounds {
				t.Fatalf("expected a clipped row with an extended preview: %+v", end)
			}
			if duration == 0 {
				if start.ClipOf != end.ClipOf {
					t.Fatal("default should be instant")
				}
			} else {
				fraction := (mid.ClipOf.Right() - bounds.Right()) / (end.ClipOf.Right() - bounds.Right())
				if start.ClipOf.Right() > bounds.Right()+1 || fraction <= 0 || fraction >= 1 || (duration == 200*time.Millisecond) != (fraction > 0.5) {
					t.Fatalf("unexpected reveal at 100ms: %f", fraction)
				}
				t.Logf("at 100ms: %.1f%% revealed", 100*fraction)
			}
			if d.driver.Snapshot().Hovered != d.hit("Open").ID {
				t.Fatal("preview took the row hit")
			}
			d.click("Open")
			if clicks != 1 {
				t.Fatal("preview swallowed click")
			}
			if err := d.driver.Move(350, 250); err != nil {
				t.Fatal(err)
			}
			if preview().Value != "" {
				t.Fatal("preview survived pointer exit")
			}
			width = 450
			d.repaint()
			if err := d.driver.Move(center(d.hit("Open").Bounds)); err != nil {
				t.Fatal(err)
			}
			if preview().Value != "" {
				t.Fatal("complete label should not expand")
			}
		})
	}
}

func TestOverflowTextRightToLeft(t *testing.T) {
	const name = "שלום עולם שלום עולם שלום עולם שלום עולם שלום עולם"
	runes := []rune(name)
	want := "…" + string(runes[len(runes)-15:])
	reveal := overflowtext.New()
	d := openPage(t, func() {
		ui.Column().Pad(20).Children(func() {
			id := ui.ID()
			ui.Row().Size(84, 28).Items(ui.Center).Clip().HitWith(id, "Open", gfx.HitOptions{Role: gfx.RoleButton}).Children(func() {
				reveal.Label(name, overflowtext.Spec{Owner: id, Height: 28, Fade: 12, Limit: 16})
			})
		})
	})
	bounds := d.hit("Open").Bounds
	if err := d.driver.Move(center(bounds)); err != nil {
		t.Fatal(err)
	}
	var base, over gfx.Text
	for _, label := range d.driver.Snapshot().Texts {
		if label.Value == name {
			base = label
		}
		if label.Layer == uint16(ui.LayerPaneChrome) {
			over = label
		}
	}
	if over.Value != want || over.Bounds.X != base.Bounds.X || over.Bounds.Y != base.Bounds.Y || over.ClipOf.Right() <= bounds.Right() {
		t.Fatalf("right-to-left preview = %q at %+v clipped to %+v, want %q at %+v", over.Value, over.Bounds, over.ClipOf, want, base.Bounds)
	}
}

func TestOverflowTextRightToLeftKeepsParagraphDirection(t *testing.T) {
	const name = "שלום עולם 1234567890123456789012345678901234567890"
	runes := []rune(name)
	want := "\u200f…" + string(runes[len(runes)-15:])
	reveal := overflowtext.New()
	d := openPage(t, func() {
		ui.Column().Pad(20).Children(func() {
			id := ui.ID()
			ui.Row().Size(84, 28).Items(ui.Center).Clip().HitWith(id, "Open", gfx.HitOptions{Role: gfx.RoleButton}).Children(func() {
				reveal.Label(name, overflowtext.Spec{Owner: id, Limit: 16})
			})
		})
	})
	if err := d.driver.Move(center(d.hit("Open").Bounds)); err != nil {
		t.Fatal(err)
	}
	for _, label := range d.driver.Snapshot().Texts {
		if label.Layer != uint16(ui.LayerPaneChrome) {
			continue
		}
		if label.Value != want || gfx.TextDirectionOf(label.Value) != gfx.DirectionRTL {
			t.Fatalf("preview %q direction %v, want %q in the label's right-to-left paragraph", label.Value, gfx.TextDirectionOf(label.Value), want)
		}
		return
	}
	t.Fatal("no preview painted")
}

func TestOverflowTextRestFadeMatchesRevealBackground(t *testing.T) {
	const name = "WorkspaceIndexControllerImplementation.go"
	reveal := overflowtext.New()
	d := openPage(t, func() {
		ui.Column().Pad(20).Children(func() {
			id := ui.ID()
			ui.Row().Size(84, 28).Items(ui.Center).Clip().HitWith(id, "Open", gfx.HitOptions{Role: gfx.RoleButton}).Children(func() {
				reveal.Label(name, overflowtext.Spec{Owner: id, Height: 28, Fade: 12})
			})
		})
	})
	bounds := d.hit("Open").Bounds
	extent := func() (top, bottom float32, ok bool) {
		for _, primitive := range d.driver.Snapshot().Primitives {
			if primitive.Layer != 0 || primitive.Kind != app.TrianglePrimitive {
				continue
			}
			for _, point := range primitive.Points {
				if !ok {
					top, bottom, ok = point.Y, point.Y, true
				}
				top, bottom = min(top, point.Y), max(bottom, point.Y)
			}
		}
		return top, bottom, ok
	}
	restTop, restBottom, ok := extent()
	if !ok || restBottom-restTop <= 0 {
		t.Fatal("resting fade painted nothing in the content layer")
	}
	if err := d.driver.Move(center(bounds)); err != nil {
		t.Fatal(err)
	}
	var fill gfx.Rect
	for _, primitive := range d.driver.Snapshot().Primitives {
		if primitive.Kind == app.RectanglePrimitive && primitive.Layer == uint16(ui.LayerPaneChrome) {
			fill = primitive.Bounds
		}
	}
	if fill.Height <= 0 || fill.Y != restTop || fill.Height != restBottom-restTop {
		t.Fatalf("resting fade spans %v..%v, reveal background is %+v", restTop, restBottom, fill)
	}
}

func TestWarmPaintAllocatesNothing(t *testing.T) {
	const name = "WorkspaceIndexControllerImplementation.go"
	reveal := overflowtext.New()
	var owner gfx.ID
	view := func() {
		ui.Column().Pad(20).Children(func() {
			id := ui.ID()
			owner = id
			ui.Row().Size(84, 28).Items(ui.Center).Clip().HitWith(id, "Open", gfx.HitOptions{Role: gfx.RoleButton}).Children(func() {
				reveal.Label(name, overflowtext.Spec{Owner: id, Height: 28, Fade: 12, Limit: 16})
			})
		})
	}
	theme := gfx.LightTheme()
	page := ui.NewPage(ui.PageConfig{View: view, Theme: &theme})
	canvas := &gfx.Canvas{}
	draw := func() {
		canvas.BeginFrame()
		canvas.Reset()
		canvas.SetInteraction(owner, gfx.ID{}, gfx.ID{}, false)
		page.Draw(canvas, gfx.Rect{Width: 480, Height: 480}, view)
		canvas.EndFrame()
	}
	draw()
	draw()
	if allocations := testing.AllocsPerRun(100, draw); allocations != 0 {
		t.Fatalf("warm paint allocated %v times, want 0", allocations)
	}
}

func BenchmarkViewPaint(b *testing.B) {
	const name = "WorkspaceIndexControllerImplementation.go"
	reveal := overflowtext.New()
	var owner gfx.ID
	view := func() {
		ui.Column().Pad(20).Children(func() {
			id := ui.ID()
			owner = id
			ui.Row().Size(84, 28).Items(ui.Center).Clip().HitWith(id, "Open", gfx.HitOptions{Role: gfx.RoleButton}).Children(func() {
				reveal.Label(name, overflowtext.Spec{Owner: id, Height: 28, Fade: 12, Limit: 16})
			})
		})
	}
	theme := gfx.LightTheme()
	page := ui.NewPage(ui.PageConfig{View: view, Theme: &theme})
	canvas := &gfx.Canvas{}
	b.ReportAllocs()
	for range b.N {
		canvas.BeginFrame()
		canvas.Reset()
		canvas.SetInteraction(owner, gfx.ID{}, gfx.ID{}, false)
		page.Draw(canvas, gfx.Rect{Width: 480, Height: 480}, view)
		canvas.EndFrame()
	}
}
