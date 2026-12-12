package components

import (
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/style"
)

func TestButtonVectorIconKeepsAccessibleLabel(t *testing.T) {
	icon := checkIcon
	for _, disabled := range []bool{false, true} {
		var canvas gfx.Canvas
		button := BeginButton(&canvas, gfx.DarkTheme(), gfx.Item(1), gfx.Rect{Width: 80}).WithIcon(icon).Icon()
		if disabled {
			button = button.Disabled()
		}
		button.Ghost("Edit panel")
		if len(canvas.Texts()) != 0 || len(canvas.Triangles()) == 0 {
			t.Fatal("icon-only button must draw the vector without visible label text")
		}
		hit := canvas.Hits()[0]
		if hit.Label != "Edit panel" || hit.Hint != hit.Label || hit.Disabled != disabled || hit.Bounds.Width != 32 {
			t.Fatalf("icon button semantics: %+v", hit)
		}
	}
}

func TestButtonIconAndTextFitTogether(t *testing.T) {
	var canvas gfx.Canvas
	button := BeginButton(&canvas, gfx.LightTheme(), gfx.Item(1), gfx.Rect{X: 10}).WithIcon(checkIcon).SizeToFit("Save")
	button.Default("Save")
	if len(canvas.Triangles()) == 0 || len(canvas.Texts()) != 1 || canvas.Texts()[0].Value != "Save" {
		t.Fatal("leading icon button must retain its visible text")
	}
	_, padding, _, _ := style.ButtonGeometry(gfx.LightTheme().Metrics, style.SizeDefault)
	want := canvas.TextWidthWeight("Save", gfx.LightTheme().Metrics.FontSizeM, gfx.WeightMedium) + 2*padding + 16 + 8
	if button.BoundsWidth() != want {
		t.Fatalf("icon and label fitted width = %v, want %v", button.BoundsWidth(), want)
	}
}

func TestNarrowIconButtonKeepsItsIconInside(t *testing.T) {
	bounds := gfx.Rect{X: 40, Y: 10, Width: 12}
	var canvas gfx.Canvas
	BeginButton(&canvas, gfx.LightTheme(), gfx.Item(1), bounds).WithIcon(checkIcon).Ghost("Edit panel")
	triangles := canvas.Triangles()
	if len(triangles) == 0 {
		t.Fatal("narrow icon button drew no icon")
	}
	for _, triangle := range triangles {
		for _, point := range triangle.Points {
			if point.X < bounds.X-.001 || point.X > bounds.X+bounds.Width+.001 {
				t.Fatalf("icon vertex X %.2f escaped %+v", point.X, bounds)
			}
		}
	}
}

func TestButtonOfficialVariants(t *testing.T) {
	theme := gfx.LightTheme()
	tests := [...]struct {
		variant    ButtonVariant
		background gfx.Color
		foreground gfx.Color
		rectangles int
	}{
		{ButtonPrimary, theme.Primary, theme.PrimaryForeground, 1},
		{ButtonDanger, withAlpha(theme.Danger, 0.10), theme.Danger, 1},
		{ButtonSecondary, theme.Secondary, theme.SecondaryForeground, 1},
		{ButtonDefault, theme.Background, theme.Foreground, 2},
		{ButtonGhost, gfx.Color{}, theme.Foreground, 0},
		{ButtonLink, gfx.Color{}, theme.Primary, 0},
	}
	for _, test := range tests {
		var canvas gfx.Canvas
		button := BeginButton(&canvas, theme, gfx.Item(1), gfx.Rect{Width: 120})
		button.paint("Action", test.variant)
		if len(canvas.Rectangles()) != test.rectangles {
			t.Fatalf("variant %d painted %d rectangles, want %d", test.variant, len(canvas.Rectangles()), test.rectangles)
		}
		if test.rectangles != 0 {
			fillIndex := len(canvas.Rectangles()) - 1
			if got := canvas.Rectangles()[fillIndex].Color; got != test.background {
				t.Fatalf("variant %d fill = %+v, want %+v", test.variant, got, test.background)
			}
		}
		if got := canvas.Texts()[0].Style.Color; got != test.foreground {
			t.Fatalf("variant %d foreground = %+v, want %+v", test.variant, got, test.foreground)
		}
	}
}

func TestButtonTextModifierPaintsNoSurface(t *testing.T) {
	theme := gfx.LightTheme()
	var plain gfx.Canvas
	BeginButton(&plain, theme, gfx.Item(1), gfx.Rect{Width: 100}).Text().Default("Plain")
	if got := len(plain.Rectangles()); got != 0 {
		t.Fatalf("text button painted %d fills or borders, want none", got)
	}
	if got := plain.Texts()[0].Style.Color; got != theme.Foreground {
		t.Fatalf("text button ink = %+v, want the neutral foreground %+v", got, theme.Foreground)
	}

	// Text combines with a variant: the ink follows it, the surface does not.
	var primary gfx.Canvas
	BeginButton(&primary, theme, gfx.Item(2), gfx.Rect{Width: 100}).Text().Primary("Go")
	if got := len(primary.Rectangles()); got != 0 {
		t.Fatalf("text primary painted %d fills or borders, want none", got)
	}
	if got := primary.Texts()[0].Style.Color; got != theme.Primary {
		t.Fatalf("text primary ink = %+v, want the primary color %+v", got, theme.Primary)
	}
}

func TestButtonOfficialSizes(t *testing.T) {
	theme := gfx.DarkTheme()
	tests := [...]struct {
		size   ButtonSize
		height float32
		icon   bool
	}{
		{ButtonSizeDefault, 32, false},
		{ButtonSizeXSmall, 24, false},
		{ButtonSizeSmall, 28, false},
		{ButtonSizeLarge, 36, false},
		{ButtonSizeIcon, 32, true},
		{ButtonSizeIconXSmall, 24, true},
		{ButtonSizeIconSmall, 28, true},
		{ButtonSizeIconLarge, 36, true},
	}
	for _, test := range tests {
		var canvas gfx.Canvas
		BeginButton(&canvas, theme, gfx.ID{}, gfx.Rect{Width: 100}).Size(test.size).Default("A")
		bounds := canvas.Rectangles()[0].Bounds
		if bounds.Height != test.height {
			t.Fatalf("size %d height = %v, want %v", test.size, bounds.Height, test.height)
		}
		if test.icon && bounds.Width != test.height {
			t.Fatalf("icon size %d width = %v, want %v", test.size, bounds.Width, test.height)
		}
	}
}

func TestButtonTypedHitAndZeroIDPreview(t *testing.T) {
	theme := gfx.DarkTheme()
	var canvas gfx.Canvas
	BeginButton(&canvas, theme, gfx.Item(7), gfx.Rect{Width: 100}).Default("Save")
	BeginButton(&canvas, theme, gfx.ID{}, gfx.Rect{X: 120, Width: 100}).Default("Preview")
	if len(canvas.Hits()) != 1 {
		t.Fatalf("buttons declared %d hits, want only live declaration", len(canvas.Hits()))
	}
	hit := canvas.Hits()[0]
	if hit.ID != gfx.Item(7) || hit.Label != "Save" || hit.Role != gfx.RoleButton || !hit.Focusable || hit.Disabled {
		t.Fatalf("typed button hit = %+v", hit)
	}
}

func TestButtonDisabledKeepsTypedSemanticsAtHalfOpacity(t *testing.T) {
	theme := gfx.DarkTheme()
	var canvas gfx.Canvas
	BeginButton(&canvas, theme, gfx.Item(9), gfx.Rect{Width: 100}).Disabled().Primary("Unavailable")
	if len(canvas.Hits()) != 1 || !canvas.Hits()[0].Disabled || canvas.Hits()[0].Focusable {
		t.Fatalf("disabled hit = %+v", canvas.Hits())
	}
	want := theme.Primary
	want.Alpha *= 0.50
	if got := canvas.Rectangles()[0].Color; got != want {
		t.Fatalf("disabled fill = %+v, want %+v", got, want)
	}
}

func TestButtonFocusAndInvalidRingsUseOfficialTokensInDark(t *testing.T) {
	theme := gfx.DarkTheme()
	var focused, invalid gfx.Canvas
	focused.SetInteraction(gfx.ID{}, gfx.ID{}, gfx.Item(1), true)
	BeginButton(&focused, theme, gfx.Item(1), gfx.Rect{X: 4, Y: 4, Width: 100}).Primary("Save")
	BeginButton(&invalid, theme, gfx.Item(2), gfx.Rect{X: 4, Y: 4, Width: 100}).Invalid().Default("Save")

	focusRing := focused.Rectangles()[0]
	wantFocus := theme.Ring
	wantFocus.Alpha *= 0.50
	if focusRing.Color != wantFocus || focusRing.Bounds != expand(gfx.Rect{X: 4, Y: 4, Width: 100, Height: theme.Metrics.ControlHeight}, theme.Metrics.FocusRing()) {
		t.Fatalf("focus ring = %+v, want Ring/50 expanded by the focus ring metric", focusRing)
	}
	// The dark outline's surface is a translucent input tint, so nothing covers the
	// middle of a ring disc: the invalid ring is the danger token drawn as a line, and
	// the border keeps its own token.
	ring := invalid.Triangles()
	wantInvalid := withAlpha(theme.Danger, 0.40)
	wantBorder := invalidBorder(&theme).Over(theme.Background)
	if len(ring) == 0 || ring[0].Color != wantInvalid {
		t.Fatalf("invalid ring = %+v, want the danger/40 line", ring)
	}
	if invalid.Rectangles()[0].Color != wantBorder {
		t.Fatalf("invalid border = %+v, want %+v", invalid.Rectangles()[0], wantBorder)
	}
}

func TestButtonSizeToFitUsesSelectedPadding(t *testing.T) {
	theme := gfx.DarkTheme()
	var canvas gfx.Canvas
	defaultButton := BeginButton(&canvas, theme, gfx.ID{}, gfx.Rect{}).SizeToFit("Download")
	xsmallButton := BeginButton(&canvas, theme, gfx.ID{}, gfx.Rect{}).XSmall().SizeToFit("Download")
	_, defaultPadding, _, _ := style.ButtonGeometry(theme.Metrics, style.SizeDefault)
	_, xsmallPadding, _, _ := style.ButtonGeometry(theme.Metrics, style.SizeXSmall)
	wantDefault := canvas.TextWidthWeight("Download", theme.Metrics.FontSizeM, gfx.WeightMedium) + 2*defaultPadding
	wantXSmall := canvas.TextWidthWeight("Download", theme.Metrics.FontSizeS, gfx.WeightMedium) + 2*xsmallPadding
	if defaultButton.BoundsWidth() != wantDefault || xsmallButton.BoundsWidth() != wantXSmall {
		t.Fatalf("fitted widths = %v and %v, want %v and %v", defaultButton.BoundsWidth(), xsmallButton.BoundsWidth(), wantDefault, wantXSmall)
	}
}

func TestButtonCentersInItsArea(t *testing.T) {
	var canvas gfx.Canvas
	area := gfx.Rect{X: 100, Y: 50, Width: 300, Height: 100}
	button := BeginButton(&canvas, gfx.DarkTheme(), gfx.ID{}, gfx.Rect{}).
		SizeToFit("Download").CenterIn(area)
	if want := area.X + (area.Width-button.bounds.Width)/2; button.bounds.X != want {
		t.Fatalf("centered X = %v, want %v", button.bounds.X, want)
	}
	if want := area.Y + (area.Height-button.bounds.Height)/2; button.bounds.Y != want {
		t.Fatalf("centered Y = %v, want %v", button.bounds.Y, want)
	}
}

func TestButtonRepeatedPaintReusesCanvasStorage(t *testing.T) {
	theme := gfx.DarkTheme()
	var canvas gfx.Canvas
	BeginButton(&canvas, theme, gfx.Item(1), gfx.Rect{Width: 100}).Default("Save")
	allocations := testing.AllocsPerRun(100, func() {
		canvas.Reset()
		BeginButton(&canvas, theme, gfx.Item(1), gfx.Rect{Width: 100}).Default("Save")
	})
	if allocations != 0 {
		t.Fatalf("repeated button paint allocated %v times", allocations)
	}
}

// A transform moves the button's glyph inside its square, not the button, its
// label or the region that receives clicks.
func TestButtonMovesOnlyItsIcon(t *testing.T) {
	theme := gfx.LightTheme()
	bounds := gfx.Rect{X: 20, Y: 10, Width: 120, Height: 40}
	paint := func(transform gfx.IconTransform) *gfx.Canvas {
		var canvas gfx.Canvas
		BeginButton(&canvas, theme, gfx.Item(1), bounds).
			WithIcon(checkIcon).
			IconTransform(transform).
			Default("Save")
		return &canvas
	}
	rest := paint(gfx.IconTransform{})
	moved := paint(gfx.IconTransform{Translate: gfx.Point{Y: -2}})
	if len(rest.Triangles()) == 0 || len(moved.Triangles()) != len(rest.Triangles()) {
		t.Fatalf("rest painted %d triangles, the moving icon %d", len(rest.Triangles()), len(moved.Triangles()))
	}
	restTop, movedTop := float32(1e9), float32(1e9)
	for _, triangle := range rest.Triangles() {
		for _, point := range triangle.Points {
			restTop = min(restTop, point.Y)
		}
	}
	for _, triangle := range moved.Triangles() {
		for _, point := range triangle.Points {
			movedTop = min(movedTop, point.Y)
		}
	}
	if movedTop >= restTop {
		t.Fatalf("the icon's top went from %v to %v, want it to rise", restTop, movedTop)
	}
	if got, want := rest.Rectangles()[0].Bounds, moved.Rectangles()[0].Bounds; got != want {
		t.Fatalf("the moving icon moved the button from %+v to %+v", want, got)
	}
	if got, want := moved.Hits()[0].Bounds, rest.Hits()[0].Bounds; got != want {
		t.Fatalf("the moving icon moved the hit region to %+v, want %+v", got, want)
	}
}

// A button in a row of its own height is painted that tall, its label centered in
// it, with the radius and text size of its size; without a height nothing changes.
func TestButtonHeightPaintsTheButtonThatTall(t *testing.T) {
	theme := gfx.LightTheme()
	paint := func(button Button) (*gfx.Canvas, gfx.Rect) {
		canvas := &gfx.Canvas{}
		button.canvas = canvas
		button.Default("Save")
		return canvas, canvas.Rectangles()[0].Bounds
	}
	plainCanvas, plain := paint(BeginButton(nil, theme, gfx.Item(1), gfx.Rect{Width: 80}))
	if plain.Height != theme.Metrics.ControlHeight {
		t.Fatalf("a button without a height is %v tall, want the size's %v", plain.Height, theme.Metrics.ControlHeight)
	}
	tallCanvas, tall := paint(BeginButton(nil, theme, gfx.Item(1), gfx.Rect{Y: 10, Width: 80}).Height(48))
	if tall.Height != 48 || tall.Y != 10 {
		t.Fatalf("a 48px button is %+v", tall)
	}
	if hit := tallCanvas.Hits()[0]; hit.Bounds.Height != 48 {
		t.Errorf("the hit region is %v tall, want 48", hit.Bounds.Height)
	}
	if got, want := tallCanvas.Rectangles()[0].Radius, plainCanvas.Rectangles()[0].Radius; got != want {
		t.Errorf("radius = %v, want the size's %v", got, want)
	}
	if got, want := tallCanvas.Texts()[0].Style.Size, plainCanvas.Texts()[0].Style.Size; got != want {
		t.Errorf("text size = %v, want the size's %v", got, want)
	}
	if label := tallCanvas.Texts()[0]; label.Bounds.Y+label.Bounds.Height/2 != 10+24 {
		t.Errorf("label %+v is not centered in the 48px button", label.Bounds)
	}
	// An icon button stays square, at the height.
	_, icon := paint(BeginButton(nil, theme, gfx.Item(1), gfx.Rect{Width: 10}).Icon().Height(44))
	if icon.Width != 44 || icon.Height != 44 {
		t.Errorf("a 44px icon button is %vx%v, want square", icon.Width, icon.Height)
	}
	// Zero or less is the size's own.
	if _, same := paint(BeginButton(nil, theme, gfx.Item(1), gfx.Rect{Width: 80}).Height(-5)); same != plain {
		t.Errorf("a negative height changed the button: %+v", same)
	}
}

// FontSize changes only the label's size: the button keeps the height and radius
// of its size, SizeToFit follows the label, and zero or less is the size's own.
func TestButtonFontSizeChangesOnlyTheLabel(t *testing.T) {
	theme := gfx.LightTheme()
	paint := func(button Button) *gfx.Canvas {
		canvas := &gfx.Canvas{}
		button.canvas = canvas
		button.Default("Save")
		return canvas
	}
	base := gfx.Rect{Width: 80}
	plain := paint(BeginButton(nil, theme, gfx.Item(1), base).Small())
	sized := paint(BeginButton(nil, theme, gfx.Item(1), base).Small().FontSize(13))
	if got := sized.Texts()[0].Style.Size; got != 13 {
		t.Errorf("label size = %v, want 13", got)
	}
	if sized.Rectangles()[0].Bounds != plain.Rectangles()[0].Bounds || sized.Rectangles()[0].Radius != plain.Rectangles()[0].Radius {
		t.Errorf("the box changed: %+v vs %+v", sized.Rectangles()[0], plain.Rectangles()[0])
	}
	if got, want := paint(BeginButton(nil, theme, gfx.Item(1), base).Small().FontSize(-1)).Texts()[0].Style.Size, plain.Texts()[0].Style.Size; got != want {
		t.Errorf("a negative size gave %v, want the size's %v", got, want)
	}
	small := BeginButton(&gfx.Canvas{}, theme, gfx.Item(1), base).Small().SizeToFit("Layout").BoundsWidth()
	large := BeginButton(&gfx.Canvas{}, theme, gfx.Item(1), base).Small().FontSize(20).SizeToFit("Layout").BoundsWidth()
	if large <= small {
		t.Errorf("a bigger label fit in %v, no wider than %v", large, small)
	}
}

// A focused button that paints no fill keeps its middle: the focus ring is a halo
// around the button, and a disc under it would show through the surface.
func TestFocusedButtonRingDoesNotFillAnUnpaintedSurface(t *testing.T) {
	theme := gfx.LightTheme()
	bounds := gfx.Rect{X: 20, Y: 20, Width: 40, Height: 32}
	center := gfx.Point{X: bounds.X + bounds.Width/2, Y: bounds.Y + bounds.Height/2}
	for _, variant := range []ButtonVariant{ButtonGhost, ButtonLink} {
		var canvas gfx.Canvas
		BeginButton(&canvas, theme, gfx.Item(1), bounds).WithState(ButtonState{Focused: true}).paint("Open", variant)
		if len(canvas.Triangles()) == 0 {
			t.Fatalf("%v: a focused button drew no ring", variant)
		}
		for _, rectangle := range canvas.Rectangles() {
			if rectangle.Color.Alpha <= 0 {
				continue
			}
			box := rectangle.Bounds
			if center.X > box.X && center.X < box.X+box.Width && center.Y > box.Y && center.Y < box.Y+box.Height {
				t.Fatalf("%v: the ring fills the button's middle: %+v", variant, rectangle)
			}
		}
	}
}

// testBitmapIcon is a raster-only icon: a Bitmap and no vector Commands.
func testBitmapIcon() gfx.Icon {
	bitmap := gfx.Bitmap{Width: 2, Height: 2, Stride: 8, Pix: []byte{
		255, 0, 0, 255, 0, 255, 0, 255,
		0, 0, 255, 255, 255, 255, 255, 255,
	}, ID: 1, Version: 1}
	return gfx.Icon{ViewBox: 2, Bitmap: &bitmap}
}

// A button whose icon is only a bitmap paints it and makes room for it exactly
// as it does for a vector icon.
func TestButtonPaintsABitmapOnlyIcon(t *testing.T) {
	theme := gfx.LightTheme()
	var vector, raster gfx.Canvas
	want := BeginButton(&vector, theme, gfx.Item(1), gfx.Rect{X: 10}).WithIcon(checkIcon).SizeToFit("Save")
	got := BeginButton(&raster, theme, gfx.Item(1), gfx.Rect{X: 10}).WithIcon(testBitmapIcon()).SizeToFit("Save")
	if got.BoundsWidth() != want.BoundsWidth() {
		t.Fatalf("bitmap icon button is %v wide, vector icon button %v", got.BoundsWidth(), want.BoundsWidth())
	}
	want.Default("Save")
	got.Default("Save")
	images := raster.Images()
	if len(images) != 1 {
		t.Fatalf("bitmap icon button painted %d images, want 1", len(images))
	}
	if len(raster.Texts()) != 1 || len(vector.Texts()) != 1 || raster.Texts()[0].Bounds.X != vector.Texts()[0].Bounds.X {
		t.Fatalf("label of the bitmap icon button is not where the vector icon button puts it: %+v, %+v", raster.Texts(), vector.Texts())
	}
	if label := raster.Texts()[0].Bounds; images[0].Bounds.X+images[0].Bounds.Width > label.X {
		t.Fatalf("bitmap icon %+v overlaps the label %+v", images[0].Bounds, label)
	}

	var iconOnly gfx.Canvas
	BeginButton(&iconOnly, theme, gfx.Item(1), gfx.Rect{Width: 80}).WithIcon(testBitmapIcon()).Icon().Ghost("Edit panel")
	if len(iconOnly.Images()) != 1 || len(iconOnly.Texts()) != 0 {
		t.Fatalf("icon-only bitmap button painted %d images and %d texts, want the icon alone", len(iconOnly.Images()), len(iconOnly.Texts()))
	}
	if hit := iconOnly.Hits()[0]; hit.Label != "Edit panel" || hit.Bounds.Width != 32 {
		t.Fatalf("icon-only bitmap button semantics: %+v", hit)
	}
}
