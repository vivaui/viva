//go:build darwin || linux || windows

package capi_test

import (
	"bytes"
	"errors"
	"image"
	"math"
	"strings"
	"sync"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/capi"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
	"github.com/vivaui/viva/window"
)

var headlessWarmOnce sync.Once
var headlessWarmErr error

// warmHeadless renders one small frame before pixel comparisons. On macOS the
// first offscreen frame in a process can rasterise text with different
// smoothing than later frames; warming once keeps C/Go image comparisons about
// what the plugin declared, not renderer start-up order.
func warmHeadless(t *testing.T) {
	t.Helper()
	headlessWarmOnce.Do(func() {
		page := ui.NewPage(ui.PageConfig{View: func() {
			ui.Column().Fill().Children(func() { ui.Text("warm") })
		}})
		cfg := app.Config{Width: 64, Height: 48, Invalidator: new(app.Invalidator)}
		session, err := headless.Open(desktop.Configure(page, cfg), nil, headless.Options{Scale: 1, ReferenceText: true})
		if err != nil {
			headlessWarmErr = err
			return
		}
		_, headlessWarmErr = session.Image()
		if errors.Is(headlessWarmErr, headless.ErrNoRenderer) {
			headlessWarmErr = nil
		}
		session.Close()
	})
	if headlessWarmErr != nil {
		t.Fatalf("warm headless renderer: %v", headlessWarmErr)
	}
}

func openHeadlessPage(t *testing.T, page *ui.Page, options headless.Options) *headless.Session {
	t.Helper()
	cfg := app.Config{Width: 300, Height: 240, Invalidator: new(app.Invalidator)}
	session, err := headless.Open(desktop.Configure(page, cfg), nil, options)
	if err != nil {
		t.Fatalf("headless.Open: %v", err)
	}
	t.Cleanup(session.Close)
	return session
}

func openHeadlessView(t *testing.T, view func(), config ui.PageConfig, options headless.Options) *headless.Session {
	t.Helper()
	config.View = view
	return openHeadlessPage(t, ui.NewPage(config), options)
}

func goStyleScene() {
	theme := ui.PageTheme()
	ui.Column().Width(240).Height(200).Gap(8).PadSides(10, 10, 10, 10).
		Background(theme.Card).Border(1, theme.Border).Radius(10).Children(func() {
		ui.Text("S: literal").Width(200).Height(32).
			Background(ui.RGBA(200, 30, 40, 1)).Color(ui.RGBA(255, 255, 255, 1)).
			Border(2, ui.RGBA(10, 20, 30, 1)).Radius(8)
		ui.Column().Width(200).Height(48).PadSides(8, 8, 8, 8).
			Background(theme.Primary).Border(1, theme.Border).Radius(6).Children(func() {
			ui.Text("S: semantic").Width(184).Height(20).Color(theme.PrimaryForeground)
		})
		ui.Row().Width(200).Height(36).Gap(6).Items(ui.Center).PadSides(4, 4, 4, 4).
			Background(theme.Muted).Border(1, theme.Border).Radius(4).Children(func() {
			ui.Text("S: muted").Width(80).Height(20).Color(theme.MutedForeground)
		})
		ui.Text("S: zero").Width(120).Height(24).Border(0, theme.Border).Radius(0)
	})
}

func mountStyleScene(t *testing.T) *capi.Instance {
	t.Helper()
	slot, err := capi.Mount(clientLib.entry)
	if err != nil {
		t.Fatalf("Mount: %v", err)
	}
	t.Cleanup(func() { _ = slot.Close() })
	if st := callPlugin(clientSym(t, "viva_client_set_scene"), slot.InstancePointer(), 3, 0); st != 0 {
		t.Fatalf("set scene: status %s", capi.Status(st))
	}
	return slot
}

func compareImages(t *testing.T, cImage, goImage *image.RGBA) {
	t.Helper()
	if cImage.Bounds() != goImage.Bounds() {
		t.Fatalf("image bounds: C=%v Go=%v", cImage.Bounds(), goImage.Bounds())
	}
	if bytes.Equal(cImage.Pix, goImage.Pix) {
		return
	}
	diff := 0
	minX, minY, maxX, maxY := 9999, 9999, -1, -1
	for i := 0; i < len(cImage.Pix); i += 4 {
		if cImage.Pix[i] != goImage.Pix[i] || cImage.Pix[i+1] != goImage.Pix[i+1] ||
			cImage.Pix[i+2] != goImage.Pix[i+2] || cImage.Pix[i+3] != goImage.Pix[i+3] {
			diff++
			x, y := (i/4)%cImage.Bounds().Dx(), (i/4)/cImage.Bounds().Dx()
			if x < minX {
				minX = x
			}
			if y < minY {
				minY = y
			}
			if x > maxX {
				maxX = x
			}
			if y > maxY {
				maxY = y
			}
		}
	}
	t.Fatalf("images differ in %d pixels, box %d,%d-%d,%d", diff, minX, minY, maxX, maxY)
}

func rgb8(c gfx.Color) (uint8, uint8, uint8) {
	return uint8(c.Red*255 + 0.5), uint8(c.Green*255 + 0.5), uint8(c.Blue*255 + 0.5)
}

func colorNear(a, b gfx.Color) bool {
	const eps = 1e-4
	return math.Abs(float64(a.Red-b.Red)) <= eps && math.Abs(float64(a.Green-b.Green)) <= eps &&
		math.Abs(float64(a.Blue-b.Blue)) <= eps && math.Abs(float64(a.Alpha-b.Alpha)) <= eps
}

func pixelNear(t *testing.T, picture *image.RGBA, x, y int, wantR, wantG, wantB uint8, what string) {
	t.Helper()
	r, g, b, _ := picture.RGBAAt(x, y).RGBA()
	got := [3]uint8{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8)}
	close := func(a, b uint8) bool { return int(a)-int(b) <= 2 && int(b)-int(a) <= 2 }
	if !close(got[0], wantR) || !close(got[1], wantG) || !close(got[2], wantB) {
		t.Fatalf("%s at (%d,%d) = %v, want (%d,%d,%d)", what, x, y, got, wantR, wantG, wantB)
	}
}

func sampleText(t *testing.T, snap app.Snapshot, value string) gfx.Text {
	t.Helper()
	text, ok := textMap(t, snap)[value]
	if !ok {
		t.Fatalf("text %q missing", value)
	}
	return text
}

func primitiveBounds(snap app.Snapshot, color gfx.Color) gfx.Rect {
	for _, p := range snap.Primitives {
		if colorNear(p.Color, color) {
			return p.Bounds
		}
	}
	return gfx.Rect{}
}

func compareStyleSnapshots(t *testing.T, cSnap, goSnap app.Snapshot) {
	t.Helper()
	compareScene(t, cSnap, goSnap)
	cTexts, goTexts := textMap(t, cSnap), textMap(t, goSnap)
	for value, cText := range cTexts {
		goText := goTexts[value]
		if !colorNear(cText.Style.Color, goText.Style.Color) {
			t.Errorf("text %q color: C=%v Go=%v", value, cText.Style.Color, goText.Style.Color)
		}
	}
	if len(cSnap.Primitives) != len(goSnap.Primitives) {
		t.Fatalf("primitive count: C=%d Go=%d", len(cSnap.Primitives), len(goSnap.Primitives))
	}
	for i, cPrim := range cSnap.Primitives {
		goPrim := goSnap.Primitives[i]
		if cPrim.Kind != goPrim.Kind || !approxRect(cPrim.Bounds, goPrim.Bounds) ||
			!approx(cPrim.Radius, goPrim.Radius) || !colorNear(cPrim.Color, goPrim.Color) {
			t.Errorf("primitive %d: C={%v %v %v %v} Go={%v %v %v %v}", i,
				cPrim.Kind, cPrim.Bounds, cPrim.Radius, cPrim.Color,
				goPrim.Kind, goPrim.Bounds, goPrim.Radius, goPrim.Color)
		}
	}
}

func checkStylePixels(t *testing.T, picture *image.RGBA, snap app.Snapshot, theme gfx.Theme, scale float64) {
	t.Helper()
	literalInner := primitiveBounds(snap, ui.RGBA(200, 30, 40, 1))
	literalOuter := primitiveBounds(snap, ui.RGBA(10, 20, 30, 1))
	if literalInner.Width == 0 || literalOuter.Width == 0 {
		t.Fatalf("literal primitives missing: inner=%v outer=%v", literalInner, literalOuter)
	}
	sx := func(v float32) int { return int(math.Round(float64(v) * scale)) }
	// Literal background at the right side of the literal box.
	pixelNear(t, picture, sx(literalInner.X+literalInner.Width-8), sx(literalInner.Y+literalInner.Height/2), 200, 30, 40, "literal background")
	// The rounded top-left corner shows the card behind, not the red fill.
	cardR, cardG, cardB := rgb8(theme.Card)
	pixelNear(t, picture, sx(literalOuter.X+1), sx(literalOuter.Y+1), cardR, cardG, cardB, "rounded corner")
	// The border pixel carries the literal border color.
	pixelNear(t, picture, sx(literalOuter.X+1), sx(literalOuter.Y+literalOuter.Height/2), 10, 20, 30, "literal border")
	// Semantic primary surface below the semantic text.
	primary := primitiveBounds(snap, theme.Primary)
	if primary.Width == 0 {
		t.Fatal("semantic primary primitive missing")
	}
	semR, semG, semB := rgb8(theme.Primary)
	pixelNear(t, picture, sx(primary.X+primary.Width-12), sx(primary.Y+primary.Height-6), semR, semG, semB, "semantic primary background")
}

// TestStyleMatchesGoReferenceAndPixels checks literal colors, semantic theme
// colors, borders, radius and explicit zero against the same Go scene, both in
// snapshot geometry/primitives and rendered pixels.
func TestStyleMatchesGoReferenceAndPixels(t *testing.T) {
	slot := mountStyleScene(t)
	config := ui.PageConfig{}
	warmHeadless(t)
	cSession := openHeadlessView(t, func() {
		ui.Column().Fill().Children(func() { slot.Draw() })
	}, config, headless.Options{Scale: 1, ReferenceText: true})
	goSession := openHeadlessView(t, func() {
		ui.Column().Fill().Children(goStyleScene)
	}, config, headless.Options{Scale: 1, ReferenceText: true})

	cSnap := cSession.Snapshot()
	goSnap := goSession.Snapshot()
	compareStyleSnapshots(t, cSnap, goSnap)

	cImage, err := cSession.Image()
	if err != nil {
		if errors.Is(err, headless.ErrNoRenderer) {
			t.Skip("headless renderer unavailable (macOS needs -tags vivahead for pixel screenshots)")
		}
		t.Fatalf("C Image: %v", err)
	}
	goImage, err := goSession.Image()
	if err != nil {
		t.Fatalf("Go Image: %v", err)
	}
	compareImages(t, cImage, goImage)
	checkStylePixels(t, cImage, cSnap, ui.LightTheme(), 1)
}

// TestStyleFollowsLightAndDarkTheme switches the page appearance on the same
// C plugin and checks that semantic colors follow while literal colors do not.
func TestStyleFollowsLightAndDarkTheme(t *testing.T) {
	slot := mountStyleScene(t)
	warmHeadless(t)
	current := window.AppearanceLight
	appearance := func() window.Appearance { return current }
	cPage := ui.NewPage(ui.PageConfig{
		View:       func() { ui.Column().Fill().Children(func() { slot.Draw() }) },
		Appearance: appearance,
	})
	goPage := ui.NewPage(ui.PageConfig{
		View:       func() { ui.Column().Fill().Children(goStyleScene) },
		Appearance: appearance,
	})
	options := headless.Options{Scale: 1, ReferenceText: true}
	cSession := openHeadlessPage(t, cPage, options)
	goSession := openHeadlessPage(t, goPage, options)

	appearances := []window.Appearance{window.AppearanceLight, window.AppearanceDark}
	themeFor := func(appearance window.Appearance) gfx.Theme {
		if appearance == window.AppearanceDark {
			return ui.DarkTheme()
		}
		return ui.LightTheme()
	}
	for _, next := range appearances {
		current = next
		cPage.MarkThemeStale()
		goPage.MarkThemeStale()
		if err := cSession.Frame(); err != nil {
			t.Fatalf("C Frame (%v): %v", next, err)
		}
		if err := goSession.Frame(); err != nil {
			t.Fatalf("Go Frame (%v): %v", next, err)
		}
		cSnap := cSession.Snapshot()
		goSnap := goSession.Snapshot()
		compareStyleSnapshots(t, cSnap, goSnap)
		theme := themeFor(next)
		cLiteral := sampleText(t, cSnap, "S: literal")
		if !colorNear(cLiteral.Style.Color, ui.RGBA(255, 255, 255, 1)) {
			t.Fatalf("literal foreground changed under %v: %v", next, cLiteral.Style.Color)
		}
		if got := primitiveBounds(cSnap, theme.Primary); got.Width == 0 {
			t.Fatalf("semantic primary does not match %v theme", next)
		}
		if got := primitiveBounds(cSnap, ui.RGBA(200, 30, 40, 1)); got.Width == 0 {
			t.Fatalf("literal red missing under %v", next)
		}
	}

	if _, err := cSession.Image(); err != nil {
		if errors.Is(err, headless.ErrNoRenderer) {
			t.Skip("headless renderer unavailable (macOS needs -tags vivahead for pixel screenshots)")
		}
		t.Fatalf("C Image: %v", err)
	}
	for _, next := range appearances {
		current = next
		cPage.MarkThemeStale()
		goPage.MarkThemeStale()
		if err := cSession.Frame(); err != nil {
			t.Fatalf("C Frame (%v): %v", next, err)
		}
		if err := goSession.Frame(); err != nil {
			t.Fatalf("Go Frame (%v): %v", next, err)
		}
		cImage, err := cSession.Image()
		if err != nil {
			t.Fatalf("C Image (%v): %v", next, err)
		}
		goImage, err := goSession.Image()
		if err != nil {
			t.Fatalf("Go Image (%v): %v", next, err)
		}
		compareImages(t, cImage, goImage)
		checkStylePixels(t, cImage, cSession.Snapshot(), themeFor(next), 1)
	}
}

// TestStyleScaleAndCustomTheme checks the same C scene against Go at 1x and
// 2x display scale, and under a custom theme with text scaling.
func TestStyleScaleAndCustomTheme(t *testing.T) {
	slot := mountStyleScene(t)
	light := ui.LightTheme()
	config := ui.PageConfig{Theme: &light}
	custom := gfx.LightTheme().WithTextScale(1.5).WithPrimary(gfx.RGB(12, 34, 56), gfx.RGB(240, 240, 240))
	customConfig := ui.PageConfig{Theme: &custom}
	warmHeadless(t)

	// Snapshot geometry and resolved colors first, so they are checked even on
	// builds without an offscreen renderer.
	for _, scale := range []float64{1, 2} {
		cSession := openHeadlessView(t, func() {
			ui.Column().Fill().Children(func() { slot.Draw() })
		}, config, headless.Options{Scale: scale, ReferenceText: true})
		goSession := openHeadlessView(t, func() {
			ui.Column().Fill().Children(goStyleScene)
		}, config, headless.Options{Scale: scale, ReferenceText: true})
		compareStyleSnapshots(t, cSession.Snapshot(), goSession.Snapshot())
	}
	customSession := openHeadlessView(t, func() {
		ui.Column().Fill().Children(func() { slot.Draw() })
	}, customConfig, headless.Options{Scale: 1, ReferenceText: true})
	customSnap := customSession.Snapshot()
	compareStyleSnapshots(t, customSnap, openHeadlessView(t, func() {
		ui.Column().Fill().Children(goStyleScene)
	}, customConfig, headless.Options{Scale: 1, ReferenceText: true}).Snapshot())
	if got := primitiveBounds(customSnap, gfx.RGB(12, 34, 56)); got.Width == 0 {
		t.Fatal("custom primary color was not resolved from the page theme")
	}
	if scaledFont := sampleText(t, customSnap, "S: literal").Style.Size; scaledFont <= light.Metrics.FontSizeM {
		t.Fatalf("custom text scale did not grow the label: %v", scaledFont)
	}

	for _, scale := range []float64{1, 2} {
		cSession := openHeadlessView(t, func() {
			ui.Column().Fill().Children(func() { slot.Draw() })
		}, config, headless.Options{Scale: scale, ReferenceText: true})
		goSession := openHeadlessView(t, func() {
			ui.Column().Fill().Children(goStyleScene)
		}, config, headless.Options{Scale: scale, ReferenceText: true})
		cImage, err := cSession.Image()
		if err != nil {
			if errors.Is(err, headless.ErrNoRenderer) {
				t.Skip("headless renderer unavailable (macOS needs -tags vivahead for pixel screenshots)")
			}
			t.Fatalf("C Image scale %g: %v", scale, err)
		}
		goImage, err := goSession.Image()
		if err != nil {
			t.Fatalf("Go Image scale %g: %v", scale, err)
		}
		compareImages(t, cImage, goImage)
		if cImage.Bounds().Dx() != int(300*scale) || cImage.Bounds().Dy() != int(240*scale) {
			t.Fatalf("scale %g image = %v, want %dx%d", scale, cImage.Bounds(), int(300*scale), int(240*scale))
		}
		checkStylePixels(t, cImage, cSession.Snapshot(), light, scale)
	}

	customImage, err := customSession.Image()
	if err != nil {
		t.Fatalf("C custom Image: %v", err)
	}
	goCustom := openHeadlessView(t, func() {
		ui.Column().Fill().Children(goStyleScene)
	}, customConfig, headless.Options{Scale: 1, ReferenceText: true})
	goImage, err := goCustom.Image()
	if err != nil {
		t.Fatalf("Go custom Image: %v", err)
	}
	compareImages(t, customImage, goImage)
	checkStylePixels(t, customImage, customSnap, custom, 1)
}

func TestStyleValidationProbes(t *testing.T) {
	slot := mountStyleScene(t)
	if st := callPlugin(clientSym(t, "viva_client_set_style_probe"), slot.InstancePointer(), 1, 0); st != 0 {
		t.Fatalf("set style probe: %s", capi.Status(st))
	}
	driver := openPageView(t, func() {
		ui.Column().Fill().Children(func() { slot.Draw() })
	})
	snap := driver.Snapshot()
	if !hasLabel(snap, "S: literal") || !hasLabel(snap, "S: probe pending") || !hasLabel(snap, "S: probe garbage") {
		t.Fatalf("style probe declarations missing: %v", labels(snap))
	}
	want := []capi.Status{
		capi.StatusInvalidArg, // 0 nil pointer
		capi.StatusInvalidArg, // 1 truncated size
		capi.StatusInvalidArg, // 2 illegal mask
		capi.StatusInvalidArg, // 3 invalid color token
		capi.StatusInvalidArg, // 4 token one past the maximum
		capi.StatusInvalidArg, // 5 negative border width
		capi.StatusInvalidArg, // 6 NaN radius
		capi.StatusInvalidArg, // 7 infinite radius
		capi.StatusInvalidArg, // 8 second pending style in a row
		capi.StatusOK,         // 9 declaration consumes the first pending style
		capi.StatusOK,         // 10 empty mask is a no-op
		capi.StatusInvalidArg, // 11 nested callback leaves a style pending
		capi.StatusOK,         // 12 unmasked garbage fields are ignored
		capi.StatusOK,         // 13 declaration consumes the valid style
	}
	for i, expect := range want {
		got := capi.Status(callPlugin(clientSym(t, "viva_client_style_status"), slot.InstancePointer(), uint64(i), 0))
		if got != expect {
			t.Errorf("style probe %d = %s, want %s", i, got, expect)
		}
	}
	if !slot.Active() {
		t.Fatal("slot became inactive after rejected style args")
	}
}

func TestDanglingStyleFailsDraw(t *testing.T) {
	slot := mountStyleScene(t)
	if st := callPlugin(clientSym(t, "viva_client_set_style_probe"), slot.InstancePointer(), 2, 0); st != 0 {
		t.Fatalf("set style probe: %s", capi.Status(st))
	}
	_ = openPageView(t, func() {
		ui.Column().Fill().Children(func() { slot.Draw() })
	})
	if slot.Active() {
		t.Fatal("slot stayed active after draw left a style pending")
	}
	if err := capi.LastError(); err == nil || !strings.Contains(err.Error(), "style") {
		t.Fatalf("LastError = %v, want pending style error", err)
	}
}
