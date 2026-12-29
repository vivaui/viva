package base_test

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/base"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

// Compare the pressed frame as well as the frame presented after delivery.
// In particular, View may read a plain variable before the button writes it.
func TestRepeatedPressAndListPaintMatchFullDeclaration(t *testing.T) {
	defer base.DeclareEveryPaint(false)
	for _, dependency := range []string{"none", "pressed", "page", "pointer"} {
		run := func(full bool) ([]shown, int) {
			base.DeclareEveryPaint(full)
			var list ui.ListState
			var clicks, downs int
			var names [80]string
			for i := range names {
				names[i] = fmt.Sprintf("Line %d", i)
			}
			list.Name = func(i int) string { return names[i] }
			var decorate, changeVariant bool
			page := ui.NewPage(ui.PageConfig{View: func() {
				ui.Column().Fill().Children(func() {
					ui.Text(fmt.Sprint(clicks, downs))
					b := ui.Button("Add").Size(94, 32)
					if dependency == "pressed" && ui.Canvas().Pressed() == b.N().ID || dependency == "page" && ui.CurrentPage().PointerDown() {
						ui.Text("Holding")
					}
					if b.Clicked() {
						clicks++
						names[1] = fmt.Sprintf("Changed %d", clicks)
					}
					ui.List(&list, len(names), func(r ui.ListRow) {
						if decorate && r.Index == 1 {
							r.Element.HitOutset(1, 2, 3, 4).Background(ui.RGB(120, 10, 70))
						}
						if r.Index%2 == 0 {
							ui.Text(names[r.Index]).Height(29)
							return
						}
						b := ui.Button(names[r.Index]).Size(130, 31)
						if changeVariant {
							b.Primary()
						}
					}).Fill()
				})
			}})
			cfg := app.Config{Width: 380, Height: 360}
			if dependency == "pointer" {
				cfg.OnPointer = func(e gfx.PointerEvent) gfx.EventResult {
					if e.Kind == gfx.PointerDown {
						downs++
					}
					return gfx.EventResult{}
				}
			}
			d, err := app.NewDriver(desktop.Configure(page, cfg), nil)
			if err != nil {
				t.Fatal(err)
			}
			defer d.Close()
			var frames []shown
			step := func(err error) {
				if err != nil {
					t.Fatal(err)
				}
				frames = append(frames, shownBy(d))
			}
			find := func(name string) (float32, float32) {
				for _, hit := range d.Snapshot().Hits {
					if hit.Label == name && hit.Role == gfx.RoleButton {
						return hit.Bounds.X + 8, hit.Bounds.Y + 8
					}
				}
				t.Fatalf("missing %q", name)
				return 0, 0
			}
			x, y := find("Add")
			step(d.Click(x, y))
			before := base.ReusedPaints(page)
			step(d.Press(x, y, gfx.PointerButtonPrimary))
			reused := base.ReusedPaints(page) - before
			step(d.Release(x, y, gfx.PointerButtonPrimary))
			if clicks != 2 {
				t.Fatalf("clicks %d", clicks)
			}
			step(d.Paint())
			x, y = find("Changed 2")
			step(d.Move(x, y))
			step(d.Click(x, y))
			step(d.Key(gfx.KeyTab, 0))
			changeVariant = true
			step(d.Paint())
			decorate = true
			step(d.Paint())
			decorate = false
			step(d.Resize(280, 260))
			list.Select(5)
			step(d.Paint())
			list.ScrollTo(57, ui.ListStart)
			step(d.Paint())
			names[57] = "updated in place"
			step(d.Paint())
			step(d.Paint())
			return frames, reused
		}
		want, _ := run(true)
		got, reused := run(false)
		if (reused > 0) != (dependency == "none") {
			t.Fatalf("%s: press reused %d times", dependency, reused)
		}
		for i := range want {
			if !reflect.DeepEqual(want[i], got[i]) {
				t.Fatalf("%s: frame %d differs", dependency, i)
			}
		}
	}
}

func TestMemoRestoresOnlyRequiredPointerPasses(t *testing.T) {
	for _, raw := range []bool{false, true} {
		var presses, rawPasses, clicks int
		page := ui.NewPage(ui.PageConfig{View: func() {
			if !ui.Canvas().PointerTarget().IsZero() {
				rawPasses++
			}
			ui.Memo(func() {
				ui.Memo(func() {
					b := ui.Button("Target").Size(100, 36)
					if b.Clicked() {
						clicks++
					}
					if raw {
						if event, ok := ui.Canvas().PointerOn(b.N().ID); ok && event.Kind == gfx.PointerDown {
							presses++
						}
					}
				})
			})
			ui.Button("Second").Size(100, 36).Clicked()
		}})
		d, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 160, Height: 180}), nil)
		if err != nil {
			t.Fatal(err)
		}
		for range 4 {
			if err := d.Paint(); err != nil {
				t.Fatal(err)
			}
		}
		if err := d.Click(10, 48); err != nil {
			t.Fatal(err)
		}
		if (rawPasses > 0) != raw {
			t.Fatalf("raw %v: unrelated click took %d pointer passes", raw, rawPasses)
		}
		if err := d.ClickButton(10, 10, gfx.PointerButtonSecondary); err != nil {
			t.Fatal(err)
		}
		if err := d.Click(10, 10); err != nil {
			t.Fatal(err)
		}
		d.Close()
		if clicks != 1 || raw && presses != 2 || !raw && presses != 0 {
			t.Fatalf("raw %v: presses %d, clicks %d", raw, presses, clicks)
		}
	}
}
