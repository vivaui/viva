package app

import (
	"cmp"
	"fmt"
	"slices"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/frametrace"
	"github.com/vivaui/viva/internal/platform"
)

// controlsFixture is a painter that draws window buttons whatever the platform
// it runs on, with actions that count what they are asked to do.
type controlsFixture struct {
	painter                  *painter
	canvas                   *gfx.Canvas
	minimizes, toggles, shut int
	maximized                bool
	clicks                   []gfx.ID
}

func newControlsFixture(t testing.TB, mutate func(*Config)) *controlsFixture {
	t.Helper()
	fixture := &controlsFixture{canvas: &gfx.Canvas{}}
	config := Config{Title: "controls", Width: 600, Height: 300, WindowMode: WindowCustomTitlebar, TitlebarHeight: 36}
	config.Paint = func(canvas *gfx.Canvas, size gfx.Size) {
		canvas.Fill(gfx.Rect{Width: size.Width, Height: 36}, gfx.Color{Red: 0.1, Green: 0.1, Blue: 0.12, Alpha: 1})
		canvas.HitWithLabel(gfx.Item(1), gfx.Rect{X: 10, Y: 4, Width: 80, Height: 28}, "Tab")
		canvas.HitWithLabel(gfx.Item(2), gfx.Rect{X: 10, Y: 100, Width: 80, Height: 28}, "Content")
	}
	if mutate != nil {
		mutate(&config)
	}
	onClick(&config, func(id gfx.ID) { fixture.clicks = append(fixture.clicks, id) })
	normalized, err := config.normalize()
	if err != nil {
		t.Fatal(err)
	}
	painter, err := newPainter(fixture.canvas, &normalized)
	if err != nil {
		t.Fatal(err)
	}
	painter.controls = newWindowControls(&normalized)
	actions := painter.windowActions()
	actions.Minimize = func() { fixture.minimizes++ }
	actions.ToggleMaximize = func() { fixture.toggles++; fixture.maximized = !fixture.maximized }
	actions.RequestClose = func() { fixture.shut++ }
	actions.Maximized = func() bool { return fixture.maximized }
	if _, err := painter.repaint(frametrace.Invalidate); err != nil {
		t.Fatal(err)
	}
	fixture.painter = painter
	return fixture
}

func (fixture *controlsFixture) click(t testing.TB, x, y float32) {
	t.Helper()
	for _, kind := range []platform.PointerEventKind{platform.PointerMove, platform.PointerDown, platform.PointerUp} {
		if _, err := fixture.painter.pointerEvent(platform.PointerEvent{Kind: kind, Button: gfx.PointerButtonPrimary, X: x, Y: y}); err != nil {
			t.Fatal(err)
		}
	}
}

func (fixture *controlsFixture) hit(button int) (gfx.Hit, bool) {
	for _, hit := range fixture.canvas.Hits() {
		if hit.ID == fixture.painter.controls.ids[button] {
			return hit, true
		}
	}
	return gfx.Hit{}, false
}

func TestWindowButtonsSitAtTheTrailingEndOfTheStripAndAreAsTallAsIt(t *testing.T) {
	fixture := newControlsFixture(t, nil)
	for index, want := range []struct {
		id   int
		name string
	}{{windowControlMinimize, "Minimize"}, {windowControlMaximize, "Maximize"}, {windowControlClose, "Close"}} {
		hit, ok := fixture.hit(want.id)
		if !ok {
			t.Fatalf("button %q has no hit", want.name)
		}
		wantX := float32(600 - (3-index)*WindowControlWidth)
		if hit.Label != want.name || hit.Role != gfx.RoleButton || hit.Bounds != (gfx.Rect{X: wantX, Width: WindowControlWidth, Height: 36}) {
			t.Fatalf("%s = %+v", want.name, hit)
		}
		if hit.Layer != windowControlsLayer {
			t.Fatalf("%s is on layer %d, want the top one", want.name, hit.Layer)
		}
	}
	if leading, trailing := fixture.canvas.TitlebarInsets(); trailing != 0 && trailing != 3*WindowControlWidth || leading != 0 && leading != 70 {
		t.Fatalf("insets = %v, %v", leading, trailing)
	}
}

func TestWindowChromeHidesAndRestoresControlsOverContent(t *testing.T) {
	var chrome WindowChrome
	fixture := newControlsFixture(t, func(config *Config) {
		config.WindowChrome = func() WindowChrome { return chrome }
		config.Paint = func(canvas *gfx.Canvas, size gfx.Size) {
			canvas.HitWithLabel(gfx.Item(1), gfx.Rect{Width: size.Width, Height: size.Height}, "Content")
			canvas.MoveRegion(gfx.Rect{X: 100, Y: 10, Width: 80, Height: 20})
		}
	})
	p := fixture.painter
	maxX := float32(600 - 2*WindowControlWidth + 10)
	for _, hidden := range []bool{true, false} {
		chrome = WindowChrome{HideControls: hidden, HideBorder: true}
		if _, err := p.repaint(frametrace.Pointer); err != nil {
			t.Fatal(err)
		}
		leading, trailing := fixture.canvas.TitlebarInsets()
		if (leading+trailing == 0) != hidden || (fixture.canvas.TitlebarHeight() == 0) != hidden {
			t.Fatalf("hidden=%t: insets %v, %v, height %v", hidden, leading, trailing, fixture.canvas.TitlebarHeight())
		}
		for button, id := range p.controls.ids {
			_, hit := fixture.hit(button)
			node := slices.ContainsFunc(p.accessibility, func(n platform.AccessibilityNode) bool { return n.ID == id })
			if hit == hidden || node == hidden {
				t.Fatalf("hidden=%t: button %d hit=%t, accessible=%t", hidden, button, hit, node)
			}
		}
		if p.maxButtonAt(maxX, 18, 600, 36) == hidden || p.pressAt(120, 18) != platform.PressMove {
			t.Fatalf("hidden=%t: wrong snap or move region", hidden)
		}
		fixture.click(t, maxX, 18)
		fixture.click(t, 580, 18)
	}
	if fixture.toggles != 1 || fixture.shut != 1 || !slices.Equal(fixture.clicks, []gfx.ID{gfx.Item(1), gfx.Item(1)}) {
		t.Fatalf("maximize=%d close=%d content=%v", fixture.toggles, fixture.shut, fixture.clicks)
	}
}

func TestHiddenWindowControlsLeaveTopEdgeResizable(t *testing.T) {
	hidden := false
	fixture := newControlsFixture(t, func(config *Config) {
		config.WindowChrome = func() WindowChrome { return WindowChrome{HideControls: hidden} }
		config.Paint = func(canvas *gfx.Canvas, size gfx.Size) {
			canvas.HitWithLabel(gfx.Item(1), gfx.Rect{Width: size.Width, Height: size.Height}, "Content")
			canvas.HitWithOptions(gfx.Item(2), gfx.Rect{X: 100, Width: 40, Height: 20}, "Grip", gfx.HitOptions{TakesEdge: true})
		}
	})
	p := fixture.painter
	if _, err := p.pointerEvent(platform.PointerEvent{Kind: platform.PointerMove, X: 300, Y: 2}); err != nil {
		t.Fatal(err)
	}
	for _, hidden = range []bool{true, false} {
		if _, err := p.repaint(frametrace.Invalidate); err != nil {
			t.Fatal(err)
		}
		if (p.pressAt(300, 2) == platform.PressClient) != hidden || (p.edge == platform.EdgeTop) != hidden {
			t.Fatalf("hidden=%t: top press=%d, cursor edge=%d", hidden, p.pressAt(300, 2), p.edge)
		}
		if p.pressAt(300, platform.EdgeBorder) != platform.PressControl || p.pressAt(110, 2) != platform.PressControl {
			t.Fatal("lost content away from the edge or a control that claims it")
		}
		p.maximized = true
		p.trackEdge(true)
		if p.pressAt(300, 2) != platform.PressControl || p.edge != platform.EdgeNone {
			t.Fatal("a maximized window must leave the top edge to the content")
		}
		p.maximized = false
	}
}

func TestWindowChromeCancelsAPressOnDisappearingButtons(t *testing.T) {
	var chrome WindowChrome
	fixture := newControlsFixture(t, func(config *Config) {
		config.WindowChrome = func() WindowChrome { return chrome }
	})
	p := fixture.painter
	event := platform.PointerEvent{Kind: platform.PointerDown, Button: gfx.PointerButtonPrimary, X: 580, Y: 18}
	if _, err := p.pointerEvent(event); err != nil {
		t.Fatal(err)
	}
	if !p.isWindowControl(p.pointer.PressTarget()) {
		t.Fatal("expected an active press on the close button")
	}
	for _, hidden := range []bool{true, false} {
		chrome.HideControls = hidden
		if _, err := p.repaint(frametrace.Invalidate); err != nil {
			t.Fatal(err)
		}
	}
	event.Kind = platform.PointerUp
	if _, err := p.pointerEvent(event); err != nil {
		t.Fatal(err)
	}
	if fixture.shut != 0 || len(fixture.clicks) != 0 {
		t.Fatal("a cancelled press clicked after the controls reappeared")
	}
}

func TestClickingAWindowButtonActsAndNeverReachesTheApplication(t *testing.T) {
	fixture := newControlsFixture(t, nil)
	fixture.click(t, 600-3*WindowControlWidth+20, 18)
	fixture.click(t, 600-2*WindowControlWidth+20, 18)
	fixture.click(t, 600-WindowControlWidth+20, 18)
	if fixture.minimizes != 1 || fixture.toggles != 1 || fixture.shut != 1 {
		t.Fatalf("minimize %d, maximize %d, close %d; want one each", fixture.minimizes, fixture.toggles, fixture.shut)
	}
	if len(fixture.clicks) != 0 {
		t.Fatalf("the application's OnClick saw %v", fixture.clicks)
	}
	// The application's own hits still work next to them.
	fixture.click(t, 20, 18)
	fixture.click(t, 20, 110)
	if len(fixture.clicks) != 2 || fixture.clicks[0] != gfx.Item(1) || fixture.clicks[1] != gfx.Item(2) {
		t.Fatalf("application clicks = %v", fixture.clicks)
	}
	// Pressing a button and letting go elsewhere is not a click.
	before := fixture.minimizes
	x := float32(600 - 3*WindowControlWidth + 20)
	for _, event := range []platform.PointerEvent{
		{Kind: platform.PointerMove, X: x, Y: 18}, {Kind: platform.PointerDown, Button: gfx.PointerButtonPrimary, X: x, Y: 18},
		{Kind: platform.PointerMove, X: 200, Y: 200}, {Kind: platform.PointerUp, Button: gfx.PointerButtonPrimary, X: 200, Y: 200},
	} {
		if _, err := fixture.painter.pointerEvent(event); err != nil {
			t.Fatal(err)
		}
	}
	if fixture.minimizes != before {
		t.Fatal("releasing the pointer away from the button still minimized")
	}
}

func TestMaximizeButtonShowsTheOppositeActionAndFollowsTheWindowState(t *testing.T) {
	fixture := newControlsFixture(t, nil)
	if hit, _ := fixture.hit(windowControlMaximize); hit.Label != "Maximize" {
		t.Fatalf("label = %q", hit.Label)
	}
	idle := len(fixture.canvas.Triangles()) + len(fixture.canvas.Rectangles())
	fixture.maximized = true
	if _, err := fixture.painter.repaint(frametrace.Invalidate); err != nil {
		t.Fatal(err)
	}
	if hit, _ := fixture.hit(windowControlMaximize); hit.Label != "Restore" {
		t.Fatalf("label = %q after the window maximized", hit.Label)
	}
	if got := len(fixture.canvas.Triangles()) + len(fixture.canvas.Rectangles()); got == idle {
		t.Fatal("the glyph did not change")
	}
}

func TestWindowButtonsPaintHoverPressedAndTheCloseColor(t *testing.T) {
	fixture := newControlsFixture(t, nil)
	close := float32(600 - WindowControlWidth + 20)
	fill := func() (gfx.Color, bool) {
		for _, rectangle := range fixture.canvas.Rectangles() {
			if rectangle.Bounds.X >= 600-WindowControlWidth && (rectangle.Bounds.Width == WindowControlWidth || rectangle.Radius > 0) {
				return rectangle.Color, true
			}
		}
		return gfx.Color{}, false
	}
	if _, ok := fill(); ok {
		t.Fatal("a resting button has a background")
	}
	fixture.painter.pointerEvent(platform.PointerEvent{Kind: platform.PointerMove, X: close, Y: 18})
	hover, ok := fill()
	if !ok || hover.Red < 0.7 || hover.Alpha != 1 {
		t.Fatalf("hovered close background = %+v, %t, want the red one", hover, ok)
	}
	fixture.painter.pointerEvent(platform.PointerEvent{Kind: platform.PointerDown, Button: gfx.PointerButtonPrimary, X: close, Y: 18})
	if pressed, _ := fill(); pressed.Alpha >= hover.Alpha {
		t.Fatalf("pressed close %+v is not fainter than hover %+v", pressed, hover)
	}
}

func TestDesktopThemeDetection(t *testing.T) {
	tests := []struct {
		desktop string
		want    desktopTheme
	}{
		{"KDE", desktopBreeze},
		{"plasma", desktopBreeze},
		{"kde-plasma", desktopBreeze},
		{"GNOME", desktopAdwaita},
		{"ubuntu:GNOME", desktopAdwaita},
		{"pop:GNOME", desktopAdwaita},
		{"Pantheon", desktopAdwaita},
		{"Unity:Unity7", desktopAdwaita},
		{"XFCE", desktopDefault},
		{"MATE", desktopDefault},
		{"LXQt", desktopDefault},
		{"", desktopDefault},
	}
	for _, test := range tests {
		if got := detectDesktopTheme(test.desktop); got != test.want {
			t.Errorf("detectDesktopTheme(%q) = %v, want %v", test.desktop, got, test.want)
		}
	}
}

func TestDesktopThemeStyling(t *testing.T) {
	fixture := newControlsFixture(t, nil)
	closeX := float32(600 - WindowControlWidth + 20)

	// Default theme produces rectangular buttons with 0 radius.
	fixture.painter.controls.theme = desktopDefault
	if _, err := fixture.painter.pointerEvent(platform.PointerEvent{Kind: platform.PointerMove, X: closeX, Y: 18}); err != nil {
		t.Fatal(err)
	}
	var defaultRect *gfx.Rectangle
	for _, rect := range fixture.canvas.Rectangles() {
		if rect.Bounds.X >= 600-WindowControlWidth && rect.Bounds.Width == WindowControlWidth {
			r := rect
			defaultRect = &r
			break
		}
	}
	if defaultRect == nil || defaultRect.Radius != 0 {
		t.Fatalf("desktopDefault close button rect = %+v, want radius 0 and full width", defaultRect)
	}

	// Adwaita theme produces circular rounded buttons.
	fixture.painter.controls.theme = desktopAdwaita
	if _, err := fixture.painter.repaint(frametrace.Invalidate); err != nil {
		t.Fatal(err)
	}
	var adwaitaRect *gfx.Rectangle
	for _, rect := range fixture.canvas.Rectangles() {
		if rect.Bounds.X >= 600-WindowControlWidth && rect.Radius > 0 {
			r := rect
			adwaitaRect = &r
			break
		}
	}
	if adwaitaRect == nil || adwaitaRect.Bounds.Width >= WindowControlWidth || adwaitaRect.Radius != adwaitaRect.Bounds.Width/2 {
		t.Fatalf("desktopAdwaita close button rect = %+v, want circular button with radius width/2", adwaitaRect)
	}

	// Breeze theme also produces circular rounded buttons.
	fixture.painter.controls.theme = desktopBreeze
	if _, err := fixture.painter.repaint(frametrace.Invalidate); err != nil {
		t.Fatal(err)
	}
	var breezeRect *gfx.Rectangle
	for _, rect := range fixture.canvas.Rectangles() {
		if rect.Bounds.X >= 600-WindowControlWidth && rect.Radius > 0 {
			r := rect
			breezeRect = &r
			break
		}
	}
	if breezeRect == nil || breezeRect.Bounds.Width >= WindowControlWidth || breezeRect.Radius != breezeRect.Bounds.Width/2 {
		t.Fatalf("desktopBreeze close button rect = %+v, want circular button with radius width/2", breezeRect)
	}
}

func TestWindowControlsStyleIsReadAtEveryPaintAndDefaultsFollowTheClearColor(t *testing.T) {
	dark := true
	fixture := newControlsFixture(t, func(config *Config) {
		config.WindowControls = func() WindowControlsStyle {
			if dark {
				return WindowControlsStyle{Foreground: gfx.Color{Red: 1, Green: 0, Blue: 0, Alpha: 1}}
			}
			return WindowControlsStyle{Foreground: gfx.Color{Red: 0, Green: 0, Blue: 1, Alpha: 1}}
		}
	})
	glyphColor := func() gfx.Color {
		for _, triangle := range fixture.canvas.Triangles() {
			if triangle.Points[0].X >= 600-3*WindowControlWidth {
				return triangle.Color
			}
		}
		for _, rectangle := range fixture.canvas.Rectangles() {
			if rectangle.Bounds.X >= 600-3*WindowControlWidth && rectangle.Bounds.Width < WindowControlWidth {
				return rectangle.Color
			}
		}
		return gfx.Color{}
	}
	if got := glyphColor(); got.Red != 1 {
		t.Fatalf("glyph color = %+v, want the first style", got)
	}
	dark = false
	if _, err := fixture.painter.repaint(frametrace.Invalidate); err != nil {
		t.Fatal(err)
	}
	if got := glyphColor(); got.Blue != 1 {
		t.Fatalf("glyph color = %+v after the style changed", got)
	}

	light := (WindowControlsStyle{}).withDefaults(Color{Red: 1, Green: 1, Blue: 1, Alpha: 1})
	night := (WindowControlsStyle{}).withDefaults(Color{Red: 0.05, Green: 0.06, Blue: 0.09, Alpha: 1})
	if light.Foreground.Red >= 0.5 || night.Foreground.Red <= 0.5 {
		t.Fatalf("default ink on light %+v and on dark %+v", light.Foreground, night.Foreground)
	}
	named := (WindowControlsStyle{Close: gfx.Color{Red: 1, Alpha: 1}, Restore: "还原"}).withDefaults(Color{})
	if named.Close.Red != 1 || named.Close.Green != 0 || named.Restore != "还原" || named.Minimize != "Minimize" {
		t.Fatalf("explicit fields were overwritten or defaults missing: %+v", named)
	}
}

// A dialog traps focus in its own scope and blocks what lies under its scrim;
// the buttons must stay usable, and the dialog's content must still be too.
func TestWindowButtonsStayUsableUnderAModalDialog(t *testing.T) {
	fixture := newControlsFixture(t, func(config *Config) {
		paint := config.Paint
		config.Paint = func(canvas *gfx.Canvas, size gfx.Size) {
			paint(canvas, size)
			canvas.PushLayer(600)
			canvas.PushFocusScope(gfx.Item(9))
			canvas.Block(gfx.Rect{Width: size.Width, Height: size.Height})
			canvas.HitWithLabel(gfx.Item(9), gfx.Rect{X: 200, Y: 100, Width: 100, Height: 30}, "OK")
			canvas.PopFocusScope()
			canvas.TrapFocus(gfx.Item(9))
			canvas.PopLayer()
		}
	})
	fixture.click(t, 600-WindowControlWidth+20, 18)
	if fixture.shut != 1 {
		t.Fatal("the close button did not work under a modal dialog")
	}
	fixture.click(t, 20, 18) // the application's tab, under the scrim
	if len(fixture.clicks) != 0 {
		t.Fatalf("a click under the scrim reached the application: %v", fixture.clicks)
	}
	fixture.click(t, 250, 110)
	if len(fixture.clicks) != 1 || fixture.clicks[0] != gfx.Item(9) {
		t.Fatalf("the dialog's own button stopped working: %v", fixture.clicks)
	}
}

func TestHigherLayerNonModalOverlayStaysClickableWithCustomTitlebarControlsAndLowerModal(t *testing.T) {
	modalScope, modalBtn, topNonModalBtn := gfx.Item(9), gfx.Item(10), gfx.Item(30)
	fixture := newControlsFixture(t, func(config *Config) {
		paint := config.Paint
		config.Paint = func(canvas *gfx.Canvas, size gfx.Size) {
			paint(canvas, size)
			// Layer 15 modal overlay.
			canvas.PushLayer(15)
			canvas.PushFocusScope(modalScope)
			canvas.Block(gfx.Rect{Y: 36, Width: size.Width, Height: size.Height - 36})
			canvas.HitWithLabel(modalBtn, gfx.Rect{X: 200, Y: 100, Width: 100, Height: 30}, "ModalOK")
			canvas.TrapFocus(modalScope)
			canvas.PopFocusScope()
			canvas.PopLayer()
			// Layer 30 non-modal overlay covering ModalOK.
			canvas.PushLayer(30)
			canvas.Block(gfx.Rect{X: 180, Y: 80, Width: 180, Height: 120})
			canvas.HitWithLabel(topNonModalBtn, gfx.Rect{X: 200, Y: 100, Width: 100, Height: 30}, "TopAction")
			canvas.PopLayer()
		}
	})
	fixture.click(t, 600-WindowControlWidth+20, 18)
	if fixture.shut != 1 {
		t.Fatal("window close button stopped working")
	}
	fixture.click(t, 250, 110)
	if !slices.Equal(fixture.clicks, []gfx.ID{topNonModalBtn}) {
		t.Fatalf("overlapping layer-30 non-modal button was blocked by windowControlsLayer: clicks=%v", fixture.clicks)
	}
}

func TestWindowButtonsDoNothingUntilTheAdapterFillsItsActions(t *testing.T) {
	fixture := newControlsFixture(t, nil)
	*fixture.painter.controls.actions = platform.WindowActions{}
	fixture.click(t, 600-WindowControlWidth+20, 18)
	fixture.painter.controls.actions = nil
	fixture.click(t, 600-WindowControlWidth+20, 18)
	if fixture.shut != 0 {
		t.Fatal("a button acted with no action behind it")
	}
}

func TestWindowActionsExistOnlyWhereVivaDrawsTheButtons(t *testing.T) {
	var canvas gfx.Canvas
	painter := newTestPainter(t, &canvas, Config{Title: "plain", Width: 100, Height: 100, WindowMode: WindowCustomTitlebar})
	if (painter.windowActions() != nil) != controlsDrawnByViva {
		t.Fatalf("actions %v, controlsDrawnByViva %t", painter.windowActions(), controlsDrawnByViva)
	}
	painter = newTestPainter(t, &canvas, Config{Title: "titled", Width: 100, Height: 100})
	if painter.windowActions() != nil {
		t.Fatal("an ordinary window got window-button actions")
	}
}

// trafficLightsFixture is a window whose buttons ask for the macOS traffic
// lights.
func trafficLightsFixture(t testing.TB) *controlsFixture {
	t.Helper()
	return newControlsFixture(t, func(config *Config) {
		config.WindowControls = func() WindowControlsStyle {
			return WindowControlsStyle{Appearance: WindowControlsAppearanceTrafficLights}
		}
	})
}

// trafficLights returns the circles the traffic-light appearance paints, left to
// right.
func trafficLights(canvas *gfx.Canvas) []gfx.Rectangle {
	var lights []gfx.Rectangle
	for _, rectangle := range canvas.Rectangles() {
		bounds := rectangle.Bounds
		if rectangle.Radius > 0 && rectangle.Radius == bounds.Width/2 && bounds.Width == bounds.Height && bounds.Width == trafficLightDiameter && bounds.Y < 36 {
			lights = append(lights, rectangle)
		}
	}
	slices.SortFunc(lights, func(a, b gfx.Rectangle) int {
		return cmp.Compare(a.Bounds.X, b.Bounds.X)
	})
	return lights
}

// trafficLightGlyphs returns the primitives a traffic light draws inside itself:
// the glyph, which is smaller than the light and dark.
func trafficLightGlyphs(canvas *gfx.Canvas) []gfx.Color {
	var glyphs []gfx.Color
	dark := func(color gfx.Color) bool {
		return color.Red <= 0.25 && color.Green <= 0.25 && color.Blue <= 0.25
	}
	for _, rectangle := range canvas.Rectangles() {
		if rectangle.Bounds.Width < trafficLightDiameter && dark(rectangle.Color) {
			glyphs = append(glyphs, rectangle.Color)
		}
	}
	for _, triangle := range canvas.Triangles() {
		if dark(triangle.Color) {
			glyphs = append(glyphs, triangle.Color)
		}
	}
	return glyphs
}

func TestTrafficLightsDrawThreeColoredCirclesAtTheTrailingEnd(t *testing.T) {
	fixture := trafficLightsFixture(t)
	lights := trafficLights(fixture.canvas)
	if len(lights) != 3 {
		t.Fatalf("painted %d traffic lights, want 3: %+v", len(lights), lights)
	}
	minimize, maximize, close := lights[0], lights[1], lights[2]
	// Yellow minimize, green maximize, red close, left to right: the order the
	// window buttons keep, in the colors macOS gives each one.
	if !(minimize.Color.Red > 0.9 && minimize.Color.Green > 0.6 && minimize.Color.Blue < 0.4) {
		t.Fatalf("minimize light = %+v, want yellow", minimize.Color)
	}
	if !(maximize.Color.Green > 0.7 && maximize.Color.Green > maximize.Color.Red && maximize.Color.Green > maximize.Color.Blue) {
		t.Fatalf("maximize light = %+v, want green", maximize.Color)
	}
	if !(close.Color.Red > 0.9 && close.Color.Red > close.Color.Green && close.Color.Red > close.Color.Blue) {
		t.Fatalf("close light = %+v, want red", close.Color)
	}
	// The group is at the trailing end, inside the strip, clear of the window's
	// edge, and none of the lights overlap.
	for _, light := range lights {
		if light.Bounds.Y < 0 || light.Bounds.Y+light.Bounds.Height > 36 {
			t.Fatalf("light %+v leaves the strip", light.Bounds)
		}
		center := light.Bounds.Y + light.Bounds.Height/2
		if center != 18 {
			t.Fatalf("light %+v is not centered in the strip", light.Bounds)
		}
	}
	if minimize.Bounds.X+minimize.Bounds.Width > maximize.Bounds.X || maximize.Bounds.X+maximize.Bounds.Width > close.Bounds.X {
		t.Fatalf("lights overlap: %+v %+v %+v", minimize.Bounds, maximize.Bounds, close.Bounds)
	}
	if right := close.Bounds.X + close.Bounds.Width; right >= 600 || right < 600-trafficLightMargin-1 {
		t.Fatalf("the group ends at %v, want it clear of the window's edge %d", right, 600)
	}
	// The page is told to keep clear of the whole group, and no more than it.
	_, trailing := fixture.canvas.TitlebarInsets()
	if trailing >= 3*WindowControlWidth {
		t.Fatalf("trailing inset = %v, want the traffic lights' narrower group", trailing)
	}
	if minimize.Bounds.X < 600-trailing || 600-trailing-minimize.Bounds.X > 1 {
		t.Fatalf("trailing inset %v does not match the group starting at %v", trailing, minimize.Bounds.X)
	}
}

func TestTrafficLightsActOnClickAndTheirHitsCoverTheCircle(t *testing.T) {
	fixture := trafficLightsFixture(t)
	lights := trafficLights(fixture.canvas)
	if len(lights) != 3 {
		t.Fatalf("painted %d traffic lights, want 3", len(lights))
	}
	for index, light := range lights {
		hit, ok := fixture.hit(index)
		if !ok {
			t.Fatalf("light %d has no hit", index)
		}
		if hit.Role != gfx.RoleButton || hit.Bounds.X > light.Bounds.X || hit.Bounds.Y > light.Bounds.Y ||
			hit.Bounds.X+hit.Bounds.Width < light.Bounds.X+light.Bounds.Width || hit.Bounds.Y+hit.Bounds.Height < light.Bounds.Y+light.Bounds.Height {
			t.Fatalf("light %d hit %+v does not cover its circle %+v", index, hit.Bounds, light.Bounds)
		}
	}
	for _, light := range lights {
		fixture.click(t, light.Bounds.X+light.Bounds.Width/2, light.Bounds.Y+light.Bounds.Height/2)
	}
	if fixture.minimizes != 1 || fixture.toggles != 1 || fixture.shut != 1 {
		t.Fatalf("minimize %d, maximize %d, close %d; want one each", fixture.minimizes, fixture.toggles, fixture.shut)
	}
	if len(fixture.clicks) != 0 {
		t.Fatalf("the application's OnClick saw %v", fixture.clicks)
	}
	// The strip the old slots covered but the lights do not is the page's.
	fixture.click(t, 600-3*WindowControlWidth+20, 18)
	fixture.click(t, 600-3*WindowControlWidth+60, 18)
	if len(fixture.clicks) != 0 || fixture.minimizes != 1 || fixture.toggles != 1 || fixture.shut != 1 {
		t.Fatalf("a click beside the lights reached a button: clicks %v, actions %d %d %d", fixture.clicks, fixture.minimizes, fixture.toggles, fixture.shut)
	}
}

func TestTrafficLightGlyphsShowOnlyUnderThePointer(t *testing.T) {
	fixture := trafficLightsFixture(t)
	if glyphs := trafficLightGlyphs(fixture.canvas); len(glyphs) != 0 {
		t.Fatalf("a resting traffic light shows a glyph: %+v", glyphs)
	}
	lights := trafficLights(fixture.canvas)
	if len(lights) != 3 {
		t.Fatalf("painted %d traffic lights, want 3", len(lights))
	}
	close := lights[2]
	x, y := close.Bounds.X+close.Bounds.Width/2, close.Bounds.Y+close.Bounds.Height/2
	if _, err := fixture.painter.pointerEvent(platform.PointerEvent{Kind: platform.PointerMove, X: x, Y: y}); err != nil {
		t.Fatal(err)
	}
	glyphs := trafficLightGlyphs(fixture.canvas)
	if len(glyphs) == 0 {
		t.Fatal("hovering a traffic light shows no glyph")
	}
	for _, glyph := range glyphs {
		if glyph.Alpha >= 1 {
			t.Fatalf("the glyph's ink %+v is not a shade of the light", glyph)
		}
	}
	// Only the hovered light shows its glyph.
	if rest := trafficLights(fixture.canvas); len(rest) != 3 {
		t.Fatalf("hovering changed the lights: %+v", rest)
	}
	hovered := trafficLights(fixture.canvas)[2].Color
	if _, err := fixture.painter.pointerEvent(platform.PointerEvent{Kind: platform.PointerDown, Button: gfx.PointerButtonPrimary, X: x, Y: y}); err != nil {
		t.Fatal(err)
	}
	if pressed := trafficLights(fixture.canvas)[2].Color; pressed.Red >= hovered.Red || pressed.Green >= hovered.Green || pressed.Blue >= hovered.Blue {
		t.Fatalf("pressed light %+v is not darker than the hovered light %+v", pressed, hovered)
	}
	// Letting go and leaving the light hides its glyph again.
	for _, event := range []platform.PointerEvent{
		{Kind: platform.PointerUp, Button: gfx.PointerButtonPrimary, X: x, Y: y},
		{Kind: platform.PointerMove, X: 200, Y: 200},
	} {
		if _, err := fixture.painter.pointerEvent(event); err != nil {
			t.Fatal(err)
		}
	}
	if glyphs := trafficLightGlyphs(fixture.canvas); len(glyphs) != 0 {
		t.Fatalf("leaving the light left its glyph behind: %+v", glyphs)
	}
}

// Windows shows its snap layouts over the maximize button the window names, so
// that answer has to follow wherever the layout draws the button.
func TestMaximizeButtonAtFollowsTheButtonLayout(t *testing.T) {
	for _, appearance := range []WindowControlsAppearance{WindowControlsAppearanceDesktop, WindowControlsAppearanceTrafficLights} {
		fixture := newControlsFixture(t, func(config *Config) {
			config.WindowControls = func() WindowControlsStyle { return WindowControlsStyle{Appearance: appearance} }
		})
		center := func(button int) (float32, float32) {
			hit, ok := fixture.hit(button)
			if !ok {
				t.Fatalf("appearance %d: button %d has no hit", appearance, button)
			}
			return hit.Bounds.X + hit.Bounds.Width/2, hit.Bounds.Y + hit.Bounds.Height/2
		}
		x, y := center(windowControlMaximize)
		if !fixture.painter.maxButtonAt(x, y, 600, 36) {
			t.Errorf("appearance %d: the maximize button's center %v, %v is not on the maximize button", appearance, x, y)
		}
		for _, button := range []int{windowControlMinimize, windowControlClose} {
			if x, y := center(button); fixture.painter.maxButtonAt(x, y, 600, 36) {
				t.Errorf("appearance %d: button %d counts as the maximize button", appearance, button)
			}
		}
		if fixture.painter.maxButtonAt(200, 18, 600, 36) {
			t.Errorf("appearance %d: the middle of the strip counts as the maximize button", appearance)
		}
	}
	// The desktop appearance keeps the built-in layout the Windows adapter
	// shipped with.
	fixture := newControlsFixture(t, nil)
	if !fixture.painter.maxButtonAt(600-2*WindowControlWidth+10, 18, 600, 36) ||
		!platform.MaximizeButtonAt(600-2*WindowControlWidth+10, 18, 600, 36) ||
		fixture.painter.maxButtonAt(600-2*WindowControlWidth-1, 18, 600, 36) {
		t.Error("the desktop appearance does not follow the built-in maximize button layout")
	}
}

func TestSteadyStatePaintOfTheWindowButtonsDoesNotAllocate(t *testing.T) {
	fixture := newControlsFixture(t, nil)
	for _, appearance := range []WindowControlsAppearance{WindowControlsAppearanceDesktop, WindowControlsAppearanceTrafficLights} {
		fixture.painter.controls.style = func() WindowControlsStyle { return WindowControlsStyle{Appearance: appearance} }
		if _, err := fixture.painter.repaint(frametrace.Invalidate); err != nil {
			t.Fatal(err)
		}
		allocations := testing.AllocsPerRun(200, func() {
			fixture.canvas.Reset()
			fixture.painter.controls.paint(fixture.canvas, gfx.Size{Width: 600, Height: 300})
		})
		if allocations != 0 {
			t.Fatalf("painting the buttons with appearance %d allocated %.1f objects", appearance, allocations)
		}
	}
}

func BenchmarkWindowControlsPaint(b *testing.B) {
	for _, appearance := range []WindowControlsAppearance{WindowControlsAppearanceDesktop, WindowControlsAppearanceTrafficLights} {
		b.Run(fmt.Sprintf("appearance%d", appearance), func(b *testing.B) {
			fixture := newControlsFixture(b, nil)
			fixture.painter.controls.style = func() WindowControlsStyle { return WindowControlsStyle{Appearance: appearance} }
			b.ReportAllocs()
			for b.Loop() {
				fixture.canvas.Reset()
				fixture.painter.controls.paint(fixture.canvas, gfx.Size{Width: 600, Height: 300})
			}
		})
	}
}

// A window whose frame Viva draws has resize edges; the pointer over one shows
// the cursor that says so, and leaving it restores the usual one.
func TestPointerOverAWindowEdgeShowsTheResizeCursor(t *testing.T) {
	fixture := newControlsFixture(t, nil)
	var cursors []Cursor
	fixture.painter.setCursor = func(cursor Cursor) error { cursors = append(cursors, cursor); return nil }
	move := func(x, y float32) {
		t.Helper()
		if _, err := fixture.painter.pointerEvent(platform.PointerEvent{Kind: platform.PointerMove, X: x, Y: y}); err != nil {
			t.Fatal(err)
		}
	}
	last := func() Cursor {
		if len(cursors) == 0 {
			return CursorArrow
		}
		return cursors[len(cursors)-1]
	}
	for _, test := range []struct {
		name string
		x, y float32
		want Cursor
	}{
		{"left", 2, 150, CursorResizeHorizontal},
		{"right", 597, 150, CursorResizeHorizontal},
		{"bottom", 300, 297, CursorResizeVertical},
		{"bottom right", 597, 297, CursorResizeNWSE},
		{"bottom left", 2, 297, CursorResizeNESW},
		{"top edge of the empty strip", 300, 2, CursorResizeVertical},
		{"interior", 300, 150, CursorArrow},
	} {
		move(test.x, test.y)
		if last() != test.want {
			t.Errorf("%s: cursor = %d, want %d", test.name, last(), test.want)
		}
	}

	// The top edge yields to any control: the close button keeps its own cursor.
	// The sides and the bottom yield only to a control that keeps the edge for
	// itself, so an ordinary control over them still shows the resize cursor.
	move(600-20, 2)
	if last() == CursorResizeVertical {
		t.Error("the top edge over a window button showed the resize cursor")
	}

	// Leaving the window clears it.
	move(2, 150)
	fixture.painter.pointerEvent(platform.PointerEvent{Kind: platform.PointerExit})
	if last() != CursorArrow {
		t.Errorf("after the pointer left, cursor = %d", last())
	}

	// A maximized window has no edges.
	fixture.maximized = true
	move(2, 150)
	if last() == CursorResizeHorizontal {
		t.Error("a maximized window showed a resize cursor")
	}
}

// A control on a side edge keeps the resize edge only when it asks for it: an
// ordinary control covering the pane leaves the side resizing, while a control
// that keeps the edge takes the press and the pointer shows its own cursor.
func TestAControlOnASideEdgeKeepsTheResizeOnlyWhenItAsks(t *testing.T) {
	for _, test := range []struct {
		name      string
		takesEdge bool
		want      Cursor
	}{
		{"an ordinary control leaves the edge resizing", false, CursorResizeHorizontal},
		{"a control that keeps the edge takes it", true, CursorArrow},
	} {
		t.Run(test.name, func(t *testing.T) {
			fixture := newControlsFixture(t, func(config *Config) {
				config.Paint = func(canvas *gfx.Canvas, size gfx.Size) {
					canvas.Fill(gfx.Rect{Width: size.Width, Height: 36}, gfx.Color{Red: 0.1, Green: 0.1, Blue: 0.12, Alpha: 1})
					canvas.HitWithOptions(gfx.Item(9), gfx.Rect{X: size.Width - 30, Y: 36, Width: 30, Height: size.Height - 36}, "Pane",
						gfx.HitOptions{Role: gfx.RoleGroup, TakesEdge: test.takesEdge})
				}
			})
			var cursors []Cursor
			fixture.painter.setCursor = func(cursor Cursor) error { cursors = append(cursors, cursor); return nil }
			if _, err := fixture.painter.pointerEvent(platform.PointerEvent{Kind: platform.PointerMove, X: 597, Y: 150}); err != nil {
				t.Fatal(err)
			}
			got := CursorArrow
			if len(cursors) > 0 {
				got = cursors[len(cursors)-1]
			}
			if got != test.want {
				t.Errorf("cursor = %d, want %d", got, test.want)
			}
		})
	}
}

func TestMovingAlongAnEdgeDoesNotRepaint(t *testing.T) {
	fixture := newControlsFixture(t, nil)
	fixture.painter.setCursor = func(Cursor) error { return nil }
	fixture.painter.pointerEvent(platform.PointerEvent{Kind: platform.PointerMove, X: 2, Y: 120})
	frame, err := fixture.painter.pointerEvent(platform.PointerEvent{Kind: platform.PointerMove, X: 2, Y: 140})
	if err != nil {
		t.Fatal(err)
	}
	if len(frame.Rectangles) != 0 || len(frame.TextLabels) != 0 {
		t.Fatalf("a move along the edge produced a frame: %+v", frame)
	}
}
