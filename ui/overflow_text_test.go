package ui_test

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/overflowtext"
	"testing"
	"time"
)

func TestOverflowText(t *testing.T) {
	const name = "WorkspaceIndex👩🏽‍💻ControllerImplementation.go"
	for _, duration := range []time.Duration{0, 200 * time.Millisecond, 400 * time.Millisecond} {
		t.Run(duration.String(), func(t *testing.T) {
			width := float32(84)
			clicks := 0
			d := openPage(t, func() {
				ui.Column().Pad(20).Children(func() {
					id := ui.ID()
					if ui.Row().Size(width, 28).Items(ui.Center).Clip().HitWith(id, "Open", gfx.HitOptions{Role: gfx.RoleButton}).Children(func() {
						overflowtext.Label(name, overflowtext.Options{Owner: id, Height: 28, Fade: 12, Limit: 16, Duration: duration})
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
