package ui_test

import (
	"strings"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// A Popover's Title and Description head the body, the description wrapped to the
// panel's width, and a body with a Height of its own fixes the panel's height.
func TestPopoverHeaderAndFixedBody(t *testing.T) {
	open := true
	long := "A description long enough that it has to wrap onto a second line inside a narrow panel."
	var body ui.Box
	d := openPage(t, func() {
		more := ui.Button("More")
		ui.Popover(more, &open, ui.PopoverSpec{Width: 200, Title: "Transfers", Description: long}, func() {
			body = ui.Column().FillWidth().Height(120).Children(func() { ui.Text("Body") })
		})
	})
	var title, first, last gfx.Text
	for _, tx := range d.driver.Snapshot().Texts {
		switch {
		case tx.Value == "Transfers":
			title = tx
		case tx.Value == "Body":
			last = tx
		case strings.Contains(long, strings.TrimSuffix(tx.Value, "…")) && tx.Value != "Body":
			if first.Value == "" {
				first = tx
			}
		}
	}
	if title.Value == "" || first.Value == "" || last.Value == "" {
		t.Fatalf("title %q, description %q, body %q: not all painted", title.Value, first.Value, last.Value)
	}
	if !(title.Bounds.Y < first.Bounds.Y && first.Bounds.Y < last.Bounds.Y) {
		t.Fatalf("order: title %v, description %v, body %v", title.Bounds, first.Bounds, last.Bounds)
	}
	if first.Value == long {
		t.Fatal("the description did not wrap to the panel's width")
	}
	if got := body.Rect().Height; got != 120 {
		t.Fatalf("a Height on the body made the panel's body %v tall, not 120", got)
	}
}

// The body starts a surface padding under the header, as components.Popover leaves
// it: the space between description and body follows the theme's PadSurface, not
// the panel's item gap.
func TestPopoverHeaderToBodyFollowsSurfacePadding(t *testing.T) {
	gapFor := func(pad float32, spec ui.PopoverSpec) float32 {
		theme := pageTheme
		theme.Metrics.PadSurface = pad
		spec.Width, spec.Title, spec.Description = 300, "Transfers", "Active transfers"
		open := true
		var body ui.Box
		d := openPageWith(t, ui.PageConfig{Theme: &theme, View: func() {
			more := ui.Button("More")
			ui.Popover(more, &open, spec, func() {
				body = ui.Column().FillWidth().Height(40).Children(func() { ui.Text("Body") })
			})
		}}, app.Config{})
		var description gfx.Text
		for _, tx := range d.driver.Snapshot().Texts {
			if tx.Value == "Active transfers" {
				description = tx
			}
		}
		if description.Value == "" {
			t.Fatal("the description is not painted")
		}
		return body.Rect().Y - (description.Bounds.Y + description.Bounds.Height)
	}
	small, large := gapFor(16, ui.PopoverSpec{}), gapFor(24, ui.PopoverSpec{})
	if large-small < 7.5 || large-small > 8.5 {
		t.Fatalf("raising PadSurface by 8 moved the body %v away from the description", large-small)
	}
	if flush := gapFor(16, ui.PopoverSpec{NoPadding: true, Padding: 4}); flush != small {
		t.Fatalf("NoPadding changed the header-to-body gap from %v to %v", small, flush)
	}
}

// AlignOffset moves a Popover along its anchor from where Align put it, as the
// hover-card option of the same name does.
func TestPopoverAlignOffset(t *testing.T) {
	x := func(shift float32) float32 {
		open := true
		var body ui.Box
		d := openPage(t, func() {
			ui.Column().Pad(20).Children(func() {
				more := ui.Button("More").Width(200)
				ui.Popover(more, &open, ui.PopoverSpec{Side: components.PopoverBottom, Align: ui.Start, AlignOffset: shift, Width: 100}, func() {
					body = ui.Column().FillWidth().Height(40)
				})
			})
		})
		_ = d
		return body.Rect().X
	}
	base, shifted := x(0), x(40)
	if shifted != base+40 {
		t.Fatalf("an AlignOffset of 40 moved the panel from %v to %v, want %v", base, shifted, base+40)
	}
}

// A hover preview can leave out the dismiss target: no press-outside hit and no
// Escape target, as a hand-painted hover card had. Radius is how it keeps the
// popup recipe's corners rather than a popover's.
func TestPopoverCanBeAHoverPreview(t *testing.T) {
	open := true
	d := openPage(t, func() {
		anchor := ui.Button("Anchor")
		ui.Popover(anchor, &open, ui.PopoverSpec{Title: "Details", Width: 200, Radius: 10, NoDismiss: true}, func() {
			ui.Text("Body")
		})
	})
	for _, hit := range d.driver.Snapshot().Hits {
		if hit.Label == "Dismiss popover" {
			t.Fatal("a hover preview declared a dismiss target")
		}
	}
	if err := d.driver.Key(gfx.KeyEscape, 0); err != nil {
		t.Fatal(err)
	}
	if !open {
		t.Fatal("Escape closed a hover preview")
	}
}

// Margin is the room the panel keeps from the window's edges as it shifts to fit:
// a page that does not own the title strip asks for more than the default 8.
func TestPopoverMarginKeepsClearOfTheWindowEdge(t *testing.T) {
	x := func(margin float32) float32 {
		open := true
		var body ui.Box
		openPage(t, func() {
			ui.Row().FillWidth().Justify(ui.End).Children(func() {
				anchor := ui.Button("Anchor").Width(100)
				ui.Popover(anchor, &open, ui.PopoverSpec{Side: components.PopoverBottom, Align: ui.Start, Width: 200, Margin: margin}, func() {
					body = ui.Column().FillWidth().Height(40)
				})
			})
		})
		return body.Rect().X
	}
	if tight, roomy := x(8), x(40); roomy != tight-32 {
		t.Fatalf("a margin of 40 put the panel at %v against %v at 8, want 32 to the left", roomy, tight)
	}
}

// Padding insets the panel's content from its surface: a menu-like panel gives a
// smaller one so its rows line up with the menus around it.
func TestPopoverPaddingInsetsTheBody(t *testing.T) {
	x := func(padding float32) float32 {
		open := true
		var body ui.Box
		openPage(t, func() {
			anchor := ui.Button("Anchor")
			ui.Popover(anchor, &open, ui.PopoverSpec{Width: 200, Padding: padding}, func() {
				body = ui.Column().FillWidth().Height(40)
			})
		})
		return body.Rect().X
	}
	if tight, roomy := x(4), x(20); roomy != tight+16 {
		t.Fatalf("a padding of 20 put the body at %v against %v at 4, want 16 further in", roomy, tight)
	}
}

func TestPopoverNoPaddingFillsThePanel(t *testing.T) {
	open := true
	var body ui.Box
	d := openPage(t, func() {
		anchor := ui.Button("Anchor")
		ui.Popover(anchor, &open, ui.PopoverSpec{Width: 200, Padding: 4, NoPadding: true, Instant: true}, func() {
			body = ui.Column().FillWidth().Height(40)
		})
	})
	// Only the panel's one-pixel border separates the body from the outside.
	if got, want := body.Rect(), panel(t, d).Inset(gfx.All(1)); got != want {
		t.Fatalf("body = %+v, want the full panel interior %+v", got, want)
	}
}

// Instant only removes the entrance motion: the panel and its body keep the same
// geometry as an animated one.
func TestPopoverInstantKeepsTheLayout(t *testing.T) {
	rect := func(instant bool) gfx.Rect {
		open := true
		var body ui.Box
		openPage(t, func() {
			anchor := ui.Button("Anchor")
			ui.Popover(anchor, &open, ui.PopoverSpec{Width: 200, Instant: instant}, func() {
				body = ui.Column().FillWidth().Height(40)
			})
		})
		return body.Rect()
	}
	if animated, instant := rect(false), rect(true); instant != animated {
		t.Fatalf("instant body %+v, animated %+v", instant, animated)
	}
}

// A Select in a Popover opens above the panel, not under it: the panel declares
// its body on its own layer, so the list takes the layer above, as a Select in a
// Dialog does. The panel at the same layer as its body would otherwise paint over
// the list.
func TestPopoverBodySelectOpensAbovePanel(t *testing.T) {
	open := true
	size := "S"
	d := openPage(t, func() {
		more := ui.Button("More")
		ui.Popover(more, &open, ui.PopoverSpec{Width: 240, Title: "Panel", NoPadding: true}, func() {
			ui.Select(&size, []string{"S", "M", "L"}, nil).Placeholder("Size")
		})
	})
	d.click("Size")
	panelLayer := uint16(0)
	for _, text := range d.driver.Snapshot().Texts {
		if text.Value == "Panel" {
			panelLayer = max(panelLayer, text.Layer)
		}
	}
	if panelLayer == 0 {
		t.Fatal("the popover title was not painted")
	}
	option, found := gfx.Hit{}, false
	for _, hit := range d.driver.Snapshot().Hits {
		if hit.Role == gfx.RoleOption && hit.Label == "M" && !hit.IsLabel {
			option, found = hit, true
		}
	}
	if !found {
		t.Fatal("the open select shows no option hit")
	}
	if option.Layer <= panelLayer {
		t.Fatalf("the option is on layer %d, not above the panel on %d", option.Layer, panelLayer)
	}
}

// PopoverSpec is the explicit restyle path for a page Popover's surface: Fill,
// Border, Radius and Shadow override the popover recipe, and zero values keep
// the recipe's values.
func TestPopoverSurfaceOverrides(t *testing.T) {
	fill := gfx.Color{Red: 0.11, Green: 0.22, Blue: 0.33, Alpha: 1}
	border := gfx.Color{Red: 0.44, Green: 0.55, Blue: 0.66, Alpha: 1}
	open := true
	var body ui.Box
	d := openPage(t, func() {
		more := ui.Button("More")
		ui.Popover(more, &open, ui.PopoverSpec{
			Width: 200, Instant: true, Fill: fill, Border: border, Radius: 3, Shadow: gfx.ShadowXS,
		}, func() {
			body = ui.Column().FillWidth().Height(40).Children(func() { ui.Text("Body") })
		})
	})
	panel := body.Rect()
	_ = panel
	snapshot := d.driver.Snapshot()
	var fillRect, borderRect *app.Primitive
	for i := range snapshot.Primitives {
		p := &snapshot.Primitives[i]
		if p.Kind != app.RectanglePrimitive {
			continue
		}
		if p.Color == fill {
			fillRect = p
		}
		if p.Color == border {
			borderRect = p
		}
	}
	if fillRect == nil || borderRect == nil {
		t.Fatalf("override surface painted: fill=%v border=%v", fillRect != nil, borderRect != nil)
	}
	if borderRect.Radius != 3 {
		t.Fatalf("override border radius = %v, want 3", borderRect.Radius)
	}
	borderWidth := fillRect.Bounds.X - borderRect.Bounds.X
	if borderWidth <= 0 || fillRect.Radius != borderRect.Radius-borderWidth {
		t.Fatalf("fill rect %+v does not follow border rect %+v", *fillRect, *borderRect)
	}
	shadowStyles := func(spec ui.PopoverSpec) []gfx.ShadowStyle {
		open := true
		d := openPage(t, func() {
			anchor := ui.Button("Anchor")
			ui.Popover(anchor, &open, spec, func() { ui.Text("Body") })
		})
		var styles []gfx.ShadowStyle
		for _, p := range d.driver.Snapshot().Primitives {
			if p.Kind == app.ShadowPrimitive {
				styles = append(styles, p.Shadow)
			}
		}
		return styles
	}
	md := shadowStyles(ui.PopoverSpec{Instant: true})
	xs := shadowStyles(ui.PopoverSpec{Instant: true, Shadow: gfx.ShadowXS})
	if len(md) == 0 || len(xs) == 0 {
		t.Fatalf("default shadow layers = %d, XS shadow layers = %d", len(md), len(xs))
	}
	if len(xs) >= len(md) {
		t.Fatalf("ShadowXS painted %d shadow layers, default MD painted %d", len(xs), len(md))
	}
}
