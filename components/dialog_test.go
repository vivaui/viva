package components

import (
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/style"
)

func TestDialogPaintsCenteredModalLayerAndTypedActions(t *testing.T) {
	var canvas gfx.Canvas
	layout := BeginDialog(&canvas, gfx.LightTheme(), gfx.Rect{Width: 800, Height: 600}, DialogOptions{
		Layer: 7, Scope: gfx.Item(91), DismissID: gfx.Item(11), CloseID: gfx.Item(12), ContentSize: gfx.Size{Width: 400, Height: 220},
	}).Paint("Edit profile", "Make changes and save when finished.")
	if layout.Content != (gfx.Rect{X: 200, Y: 190, Width: 400, Height: 220}) {
		t.Fatalf("content = %+v", layout.Content)
	}
	for _, rectangle := range canvas.Rectangles() {
		if rectangle.Layer != 7 {
			t.Fatalf("rectangle layer = %d, want 7", rectangle.Layer)
		}
	}
	for _, text := range canvas.Texts() {
		if text.Layer != 7 {
			t.Fatalf("text layer = %d, want 7", text.Layer)
		}
	}
	hits := targets(&canvas)
	if len(hits) != 2 {
		t.Fatalf("hits = %+v", hits)
	}
	if blocks := blocks(&canvas); len(blocks) != 1 || blocks[0].Bounds != layout.Content || blocks[0].Scope != gfx.Item(91) {
		t.Fatalf("blocks = %+v, want one covering the dialog surface %+v", blocks, layout.Content)
	}
	if hits[0].ID != gfx.Item(11) || hits[0].Role != gfx.RoleButton || hits[0].Focusable || hits[0].Scope != gfx.Item(91) {
		t.Fatalf("backdrop hit = %+v", hits[0])
	}
	if hits[1].ID != gfx.Item(12) || hits[1].Role != gfx.RoleButton || !hits[1].Focusable || hits[1].Scope != gfx.Item(91) {
		t.Fatalf("close hit = %+v", hits[1])
	}
	if canvas.TrappedFocusScope() != gfx.Item(91) || canvas.EscapeTarget() != gfx.Item(11) {
		t.Fatalf("modal routing = scope %d escape %d", canvas.TrappedFocusScope(), canvas.EscapeTarget())
	}
}

func TestDialogBeginEndKeepsCallerContentInModalLayer(t *testing.T) {
	var canvas gfx.Canvas
	dialog := BeginDialog(&canvas, gfx.DarkTheme(), gfx.Rect{Width: 640, Height: 480}, DialogOptions{Layer: 4, Scope: gfx.Item(8), CloseID: gfx.Item(9)})
	layout := dialog.Begin("Title", "Description")
	canvas.Fill(layout.Body, gfx.DarkTheme().Accent)
	canvas.HitWithOptions(gfx.Item(44), layout.Body, "Custom action", gfx.HitOptions{Role: gfx.RoleButton})
	dialog.End()
	canvas.Fill(gfx.Rect{Width: 10, Height: 10}, gfx.DarkTheme().Primary)
	if got := canvas.Rectangles()[len(canvas.Rectangles())-2].Layer; got != 4 {
		t.Fatalf("caller body layer = %d, want 4", got)
	}
	if got := canvas.Rectangles()[len(canvas.Rectangles())-1].Layer; got != 0 {
		t.Fatalf("post-dialog layer = %d, want 0", got)
	}
	if hit := canvas.Hits()[len(canvas.Hits())-1]; hit.ID != gfx.Item(44) || hit.Scope != gfx.Item(8) {
		t.Fatalf("custom hit = %+v", hit)
	}
}

func TestDialogDisabledActionsRemainSemanticAndInert(t *testing.T) {
	var canvas gfx.Canvas
	BeginDialog(&canvas, gfx.LightTheme(), gfx.Rect{Width: 500, Height: 400}, DialogOptions{
		Layer: 2, Scope: gfx.Item(3), DismissID: gfx.Item(4), CloseID: gfx.Item(5),
	}).Disabled().Paint("Locked", "This dialog cannot be dismissed yet.")
	if !canvas.EscapeTarget().IsZero() {
		t.Fatalf("escape target = %d, want 0", canvas.EscapeTarget())
	}
	for _, hit := range targets(&canvas) {
		if !hit.Disabled || hit.Role != gfx.RoleButton {
			t.Fatalf("disabled hit = %+v", hit)
		}
	}
}

func TestDialogWithoutScopeDoesNotPopOrReplaceOuterFocusScope(t *testing.T) {
	var canvas gfx.Canvas
	canvas.PushFocusScope(gfx.Item(77))
	canvas.TrapFocus(gfx.Item(77))
	BeginDialog(&canvas, gfx.LightTheme(), gfx.Rect{Width: 500, Height: 400}, DialogOptions{
		Layer: 2, CloseID: gfx.Item(5),
	}).Paint("Nested", "No independent focus scope.")
	canvas.HitWithLabel(gfx.Item(9), gfx.Rect{Width: 10, Height: 10}, "Outer action")
	canvas.PopFocusScope()

	last := canvas.Hits()[len(canvas.Hits())-1]
	if last.Scope != gfx.Item(77) || canvas.TrappedFocusScope() != gfx.Item(77) {
		t.Fatalf("outer focus state was replaced: hit=%+v trap=%d", last, canvas.TrappedFocusScope())
	}
}

func TestDialogInitialFocusIsDeclaredOnlyForAnInteractiveModal(t *testing.T) {
	cases := []struct {
		name     string
		options  DialogOptions
		disabled bool
		want     int
	}{
		{"declared", DialogOptions{Layer: 2, Scope: gfx.Item(3), CloseID: gfx.Item(5), InitialFocusID: gfx.Item(40)}, false, 40},
		{"default keeps focus where it was", DialogOptions{Layer: 2, Scope: gfx.Item(3), CloseID: gfx.Item(5)}, false, 0},
		{"inert dialog does not take focus", DialogOptions{Layer: 2, Scope: gfx.Item(3), CloseID: gfx.Item(5), InitialFocusID: gfx.Item(40)}, true, 0},
		{"no trap, no modal focus", DialogOptions{Layer: 2, CloseID: gfx.Item(5), InitialFocusID: gfx.Item(40)}, false, 0},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			var canvas gfx.Canvas
			dialog := BeginDialog(&canvas, gfx.LightTheme(), gfx.Rect{Width: 500, Height: 400}, test.options)
			if test.disabled {
				dialog = dialog.Disabled()
			}
			dialog.Paint("Title", "Description")
			if got := canvas.InitialFocus(); got != gfx.Item(int(test.want)) {
				t.Fatalf("initial focus = %d, want %d", got, test.want)
			}
		})
	}
}

func footerActions(t *testing.T, theme gfx.Theme, disabled bool, width float32, actions ...ButtonAction) (*gfx.Canvas, DialogLayout) {
	t.Helper()
	var canvas gfx.Canvas
	dialog := BeginDialog(&canvas, theme, gfx.Rect{Width: 1200, Height: 800}, DialogOptions{
		Layer: 3, Scope: gfx.Item(20), CloseID: gfx.Item(21), ContentSize: gfx.Size{Width: width, Height: 240},
	})
	if disabled {
		dialog = dialog.Disabled()
	}
	layout := dialog.Begin("Title", "Description")
	dialog.Actions(layout, actions...)
	dialog.End()
	return &canvas, layout
}

func actionHits(canvas *gfx.Canvas, ids ...uint32) []gfx.Hit {
	var found []gfx.Hit
	for _, id := range ids {
		for _, hit := range canvas.Hits() {
			if hit.ID == gfx.Item(int(id)) {
				found = append(found, hit)
			}
		}
	}
	return found
}

func TestDialogActionsFitTheirLabelsAndSitAtTheFooterCorner(t *testing.T) {
	theme := gfx.LightTheme()
	canvas, layout := footerActions(t, theme, false, 460,
		ButtonAction{ID: gfx.Item(31), Label: "Cancel", Variant: ButtonSecondary},
		ButtonAction{ID: gfx.Item(32), Label: "Add Host"},
	)
	hits := actionHits(canvas, 31, 32)
	if len(hits) != 2 {
		t.Fatalf("action hits = %+v", hits)
	}
	cancel, add := hits[0].Bounds, hits[1].Bounds
	if got, want := add.X+add.Width, layout.Footer.X+layout.Footer.Width; got != want {
		t.Errorf("the last action ends at %v, want the footer's right edge %v", got, want)
	}
	if gap := add.X - (cancel.X + cancel.Width); gap != theme.Metrics.GapItem {
		t.Errorf("gap between actions = %v, want the theme's item gap %v", gap, theme.Metrics.GapItem)
	}
	for index, label := range []string{"Cancel", "Add Host"} {
		want := BeginButton(canvas, theme, gfx.ID{}, layout.Footer).SizeToFit(label).BoundsWidth()
		want = max(want, style.DialogButtonMinWidth)
		if got := hits[index].Bounds.Width; got != want {
			t.Errorf("%q button is %v wide, want %v: just its label and padding", label, got, want)
		}
	}
	if cancel.Width >= add.Width {
		t.Errorf("a short label is not narrower than a long one: %v vs %v", cancel.Width, add.Width)
	}
	for _, bounds := range []gfx.Rect{cancel, add} {
		if bounds.Height != layout.Footer.Height || bounds.Y != layout.Footer.Y {
			t.Errorf("button %+v does not fill the footer %+v exactly", bounds, layout.Footer)
		}
	}
	for _, hit := range hits {
		if hit.Role != gfx.RoleButton || !hit.Focusable || hit.Scope != gfx.Item(20) {
			t.Errorf("action hit %+v is not a focusable button inside the dialog's scope", hit)
		}
	}
}

func TestDialogActionsFollowTheLabelAcrossLanguagesAndDensities(t *testing.T) {
	for _, density := range []gfx.Density{gfx.DensityCompact, gfx.DensityRegular, gfx.DensityLarge} {
		theme := gfx.DarkTheme()
		theme.Metrics = theme.Metrics.WithDensity(density)
		for _, labels := range [][2]string{{"Cancel", "Add Host"}, {"取消", "添加主机"}, {"拒绝", "信任并保存"}} {
			canvas, layout := footerActions(t, theme, false, 460,
				ButtonAction{ID: gfx.Item(31), Label: labels[0], Variant: ButtonOutline}, ButtonAction{ID: gfx.Item(32), Label: labels[1]})
			hits := actionHits(canvas, 31, 32)
			if len(hits) != 2 {
				t.Fatalf("%v: hits = %+v", labels, hits)
			}
			for index, hit := range hits {
				want := BeginButton(canvas, theme, gfx.ID{}, layout.Footer).SizeToFit(labels[index]).BoundsWidth()
				want = max(want, style.DialogButtonMinWidth)
				if hit.Bounds.Width != want {
					t.Errorf("density %v, %q: width %v, want %v", density, labels[index], hit.Bounds.Width, want)
				}
				if hit.Bounds.Height > layout.Footer.Height {
					t.Errorf("density %v: a button %v high overflows the %v footer", density, hit.Bounds.Height, layout.Footer.Height)
				}
			}
		}
	}
}

func TestDialogActionsShrinkTogetherInANarrowFooterAndNeverOverflow(t *testing.T) {
	canvas, layout := footerActions(t, gfx.LightTheme(), false, 150,
		ButtonAction{ID: gfx.Item(31), Label: "A rather long cancel label", Variant: ButtonOutline},
		ButtonAction{ID: gfx.Item(32), Label: "An equally long confirm label"},
	)
	hits := actionHits(canvas, 31, 32)
	if len(hits) != 2 {
		t.Fatalf("hits = %+v", hits)
	}
	first, last := hits[0].Bounds, hits[1].Bounds
	if first.X < layout.Footer.X-0.01 || last.X+last.Width > layout.Footer.X+layout.Footer.Width+0.01 {
		t.Errorf("actions %+v %+v leave the footer %+v", first, last, layout.Footer)
	}
	if first.Width <= 0 || last.Width <= 0 {
		t.Errorf("a shrunk action vanished: %+v %+v", first, last)
	}
}

func TestDialogActionsVariantsDisabledAndDisabledDialogs(t *testing.T) {
	canvas, _ := footerActions(t, gfx.DarkTheme(), false, 460,
		ButtonAction{ID: gfx.Item(31), Label: "Cancel", Variant: ButtonOutline},
		ButtonAction{ID: gfx.Item(32), Label: "Delete", Variant: ButtonDestructive, Disabled: true},
	)
	hits := actionHits(canvas, 31, 32)
	if hits[0].Disabled || !hits[1].Disabled {
		t.Errorf("per-action Disabled not honored: %+v", hits)
	}
	if hits[0].DialogFooter != hits[0].ID || !hits[1].DialogFooter.IsZero() {
		t.Errorf("footer navigation includes the wrong buttons: %+v", hits)
	}
	canvas, _ = footerActions(t, gfx.DarkTheme(), true, 460, ButtonAction{ID: gfx.Item(31), Label: "Cancel"}, ButtonAction{ID: gfx.Item(32), Label: "OK"})
	for _, hit := range actionHits(canvas, 31, 32) {
		if !hit.Disabled {
			t.Errorf("a disabled dialog left %+v live", hit)
		}
	}
}

func TestDialogActionsWithNothingToPaintOrNowhereToPaintDoNothing(t *testing.T) {
	canvas, _ := footerActions(t, gfx.LightTheme(), false, 460)
	if len(actionHits(canvas, 31)) != 0 {
		t.Error("no actions painted a hit")
	}
	var empty gfx.Canvas
	BeginDialog(&empty, gfx.LightTheme(), gfx.Rect{}, DialogOptions{}).Actions(DialogLayout{}, ButtonAction{ID: gfx.Item(1), Label: "x"})
	BeginDialog(nil, gfx.LightTheme(), gfx.Rect{Width: 100, Height: 100}, DialogOptions{}).Actions(DialogLayout{Footer: gfx.Rect{Width: 50, Height: 30}}, ButtonAction{ID: gfx.Item(1), Label: "x"})
	if len(empty.Hits()) != 0 {
		t.Error("a dialog with no viewport painted something")
	}
}

func TestDialogActionsAllocateNothingOncePainted(t *testing.T) {
	var canvas gfx.Canvas
	theme := gfx.LightTheme()
	paint := func() {
		canvas.Reset()
		dialog := BeginDialog(&canvas, theme, gfx.Rect{Width: 1200, Height: 800}, DialogOptions{Layer: 3, Scope: gfx.Item(20), CloseID: gfx.Item(21)})
		layout := dialog.Begin("Title", "Description")
		dialog.Actions(layout,
			ButtonAction{ID: gfx.Item(31), Label: "Cancel", Variant: ButtonOutline},
			ButtonAction{ID: gfx.Item(32), Label: "Confirm"},
		)
		dialog.End()
	}
	paint()
	if allocs := testing.AllocsPerRun(50, paint); allocs != 0 {
		t.Errorf("painting a dialog with actions allocates %v times", allocs)
	}
}

func TestDialogFitBodyMakesTheBodyExactlyAsTallAsAsked(t *testing.T) {
	compact, large := gfx.LightTheme(), gfx.DarkTheme()
	compact.Metrics = compact.Metrics.WithDensity(gfx.DensityCompact)
	large.Metrics = large.Metrics.WithDensity(gfx.DensityLarge)
	for _, theme := range []gfx.Theme{gfx.LightTheme(), compact, large} {
		for _, description := range []string{"", "Something to say."} {
			var canvas gfx.Canvas
			layout := BeginDialog(&canvas, theme, gfx.Rect{Width: 1200, Height: 900}, DialogOptions{
				Layer: 3, Scope: gfx.Item(5), CloseID: gfx.Item(6), ContentSize: gfx.Size{Width: 460, Height: 999},
				FitBody: true, BodyHeight: 62,
			}).Paint("Title", description)
			if layout.Body.Height != 62 {
				t.Fatalf("description %q: body is %v tall, want 62", description, layout.Body.Height)
			}
			if layout.Content.Width != 460 || layout.Content.Height >= 999 {
				t.Fatalf("content = %+v: the guessed height was not replaced", layout.Content)
			}
			// Nothing is left between the body and the footer beyond the dialog's own gaps.
			gap := layout.Footer.Y - (layout.Body.Y + layout.Body.Height)
			if want := dialogGapsBelowBody * theme.Metrics.GapItem; gap != want {
				t.Fatalf("description %q: %v between body and footer, want %v", description, gap, want)
			}
		}
	}
}

func TestDialogFitBodyStillFitsTheViewport(t *testing.T) {
	var canvas gfx.Canvas
	layout := BeginDialog(&canvas, gfx.LightTheme(), gfx.Rect{Width: 300, Height: 200}, DialogOptions{
		FitBody: true, BodyHeight: 900,
	}).Paint("Title", "")
	if layout.Content.Height != 168 {
		t.Fatalf("content height = %v, want the viewport less its margins", layout.Content.Height)
	}
}

func TestDialogDescriptionWrapsAndTheHeaderGrowsWithItsLines(t *testing.T) {
	theme := gfx.LightTheme()
	paint := func(description string) DialogLayout {
		var canvas gfx.Canvas
		return BeginDialog(&canvas, theme, gfx.Rect{Width: 1200, Height: 900}, DialogOptions{
			Layer: 3, Scope: gfx.Item(5), CloseID: gfx.Item(6), ContentSize: gfx.Size{Width: 360}, FitBody: true, BodyHeight: 40,
		}).Paint("Delete host?", description)
	}
	one := paint("This cannot be undone.")
	many := paint("Every saved session, port forward and snippet of this host is deleted with it, and this cannot be undone afterwards.")
	if many.Header.Height <= one.Header.Height || many.Content.Height <= one.Content.Height {
		t.Fatalf("header %v / dialog %v for a long description, not taller than %v / %v", many.Header.Height, many.Content.Height, one.Header.Height, one.Content.Height)
	}
	if many.Body.Height != 40 {
		t.Fatalf("body = %v tall, want the 40 asked for however long the description is", many.Body.Height)
	}
	if got := BeginDialog(nil, theme, gfx.Rect{Width: 1200, Height: 900}, DialogOptions{ContentSize: gfx.Size{Width: 360}, FitBody: true}).Layout("x"); got.Header.Height == 0 {
		t.Fatal("Layout without a canvas lost the header")
	}
}

func TestOverlayButtonSizeSetsTheFooterAndTheButtonsInIt(t *testing.T) {
	theme := gfx.LightTheme()
	viewport := gfx.Rect{Width: 900, Height: 600}
	small := theme.Metrics.ControlHeight - 4
	def := theme.Metrics.ControlHeight

	fit := func(size ButtonSize) (gfx.Rect, gfx.Rect) {
		var canvas gfx.Canvas
		dialog := BeginDialog(&canvas, theme, viewport, DialogOptions{
			Layer: 3, Scope: gfx.Item(1), CloseID: gfx.Item(2),
			FitBody: true, BodyHeight: 100, ButtonSize: size,
		})
		layout := dialog.Begin("Edit", "")
		dialog.Actions(layout, ButtonAction{ID: gfx.Item(3), Label: "Save"})
		dialog.End()
		for _, hit := range canvas.Hits() {
			if hit.ID == gfx.Item(3) {
				return layout.Content, hit.Bounds
			}
		}
		t.Fatal("the action was not declared")
		return gfx.Rect{}, gfx.Rect{}
	}
	defaultContent, defaultButton := fit(ButtonSizeDefault)
	smallContent, smallButton := fit(ButtonSizeSmall)
	if defaultButton.Height != def || smallButton.Height != small {
		t.Fatalf("buttons are %v and %v high, want %v and %v", defaultButton.Height, smallButton.Height, def, small)
	}
	if got := defaultContent.Height - smallContent.Height; got != def-small {
		t.Errorf("a Small footer makes the fitted dialog %v shorter, want %v", got, def-small)
	}

	var canvas gfx.Canvas
	sheet := BeginSheet(&canvas, theme, viewport, SheetOptions{Layer: 3, Scope: gfx.Item(1), CloseID: gfx.Item(2), ButtonSize: ButtonSizeSmall})
	if footer := sheet.Begin("Edit", "").Footer; footer.Height != small {
		t.Errorf("sheet footer is %v high, want %v", footer.Height, small)
	}
	sheet.End()
	canvas.Reset()
	drawer := BeginDrawer(&canvas, theme, viewport, DrawerOptions{Layer: 3, Scope: gfx.Item(1), CloseID: gfx.Item(2), ButtonSize: ButtonSizeSmall})
	if footer := drawer.Begin("Edit", "").Footer; footer.Height != small {
		t.Errorf("drawer footer is %v high, want %v", footer.Height, small)
	}
	drawer.End()
	canvas.Reset()
	alert := BeginAlertDialog(&canvas, theme, viewport, AlertDialogOptions{Layer: 3, Scope: gfx.Item(1), ActionID: gfx.Item(3), CancelID: gfx.Item(4), ButtonSize: ButtonSizeSmall})
	alert.Begin("Delete?", "Gone for good.", "Delete", "Cancel")
	alert.End()
	for _, hit := range canvas.Hits() {
		if (hit.ID == gfx.Item(3) || hit.ID == gfx.Item(4)) && hit.Bounds.Height != small {
			t.Errorf("alert button %v is %v high, want %v", hit.ID, hit.Bounds.Height, small)
		}
	}
}

func TestDialogCloseHoverFillIsSmallerThanItsHitTarget(t *testing.T) {
	closeID := gfx.Item(12)
	for _, tc := range []struct {
		name    string
		density gfx.Density
		want    float32
	}{
		{"regular", gfx.DensityRegular, 24},
		{"compact", gfx.DensityCompact, 20},
		{"large", gfx.DensityLarge, 30},
	} {
		t.Run(tc.name, func(t *testing.T) {
			theme := gfx.DarkTheme()
			theme.Metrics = theme.Metrics.WithDensity(tc.density)
			var canvas gfx.Canvas
			canvas.SetInteraction(closeID, gfx.ID{}, gfx.ID{}, false)
			layout := BeginDialog(&canvas, theme, gfx.Rect{Width: 800, Height: 600}, DialogOptions{
				Layer: 1, CloseID: closeID, ContentSize: gfx.Size{Width: 400, Height: 220},
			}).Paint("Edit profile", "Make changes and save.")

			var fill *gfx.Rectangle
			for index := range canvas.Rectangles() {
				rectangle := &canvas.Rectangles()[index]
				if rectangle.Color != theme.Accent {
					continue
				}
				if rectangle.Bounds.X < layout.Close.X || rectangle.Bounds.Y < layout.Close.Y ||
					rectangle.Bounds.Right() > layout.Close.Right() || rectangle.Bounds.Bottom() > layout.Close.Bottom() {
					continue
				}
				fill = rectangle
			}
			if fill == nil {
				t.Fatal("no hover fill inside the close button")
			}
			if fill.Bounds.Width != tc.want || fill.Bounds.Height != tc.want {
				t.Fatalf("hover fill = %vx%v, want %vx%v", fill.Bounds.Width, fill.Bounds.Height, tc.want, tc.want)
			}
			if fill.Radius != theme.Metrics.RadiusItem() {
				t.Fatalf("hover fill radius = %v, want %v", fill.Radius, theme.Metrics.RadiusItem())
			}
			if got := fill.Bounds.X + fill.Bounds.Width/2; got != layout.Close.X+layout.Close.Width/2 {
				t.Fatalf("hover fill center x = %v, want %v", got, layout.Close.X+layout.Close.Width/2)
			}
			if got := fill.Bounds.Y + fill.Bounds.Height/2; got != layout.Close.Y+layout.Close.Height/2 {
				t.Fatalf("hover fill center y = %v, want %v", got, layout.Close.Y+layout.Close.Height/2)
			}

			// The hit target keeps the full control height, so the pointer still
			// gets the density's normal target.
			var hit *gfx.Hit
			for _, candidate := range canvas.Hits() {
				if candidate.ID == closeID {
					hit = &candidate
				}
			}
			if hit == nil || hit.Bounds != layout.Close || layout.Close.Width != theme.Metrics.ControlHeight {
				t.Fatalf("close hit = %+v, layout = %+v, control height = %v", hit, layout.Close, theme.Metrics.ControlHeight)
			}
		})
	}
}

func TestDialogCloseFillsOnFocusAsWellAsHover(t *testing.T) {
	theme := gfx.DarkTheme()
	closeID := gfx.Item(12)
	paint := func(hovered, focused gfx.ID) *gfx.Canvas {
		var canvas gfx.Canvas
		canvas.SetInteraction(hovered, gfx.ID{}, focused, true)
		BeginDialog(&canvas, theme, gfx.Rect{Width: 800, Height: 600}, DialogOptions{
			Layer: 1, CloseID: closeID, ContentSize: gfx.Size{Width: 400, Height: 220},
		}).Paint("Edit profile", "Make changes and save.")
		return &canvas
	}
	hasFill := func(canvas *gfx.Canvas) bool {
		for _, rectangle := range canvas.Rectangles() {
			if rectangle.Color == theme.Accent {
				return true
			}
		}
		return false
	}
	if hasFill(paint(gfx.ID{}, gfx.ID{})) {
		t.Fatal("close button painted a fill without hover or focus")
	}
	if !hasFill(paint(closeID, gfx.ID{})) {
		t.Fatal("close button has no fill while hovered")
	}
	if !hasFill(paint(gfx.ID{}, closeID)) {
		t.Fatal("close button has no fill while focused")
	}
}
