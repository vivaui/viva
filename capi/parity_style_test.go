//go:build darwin || linux

package capi_test

import (
	"errors"
	"fmt"
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/capi"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

// The style parity harness declares the same styled scene two ways: through a
// real C plugin slot (capi/testdata/parity_style_client.c) and with the native
// Go Box API. Every step is driven identically on both pages; painted labels,
// hit rectangles, painted primitives (resolved colors, radii and bounds),
// keyboard focus and (when an offscreen renderer is available) the rendered
// pixels must match. The scene covers the grouped style operation: literal
// colors, every semantic theme color token, each style mask alone and with
// explicit zeros, and a styled Button whose semantic background follows state.

const styleParityEpsilon = 0.01

type styleParityLabel struct {
	Value    string
	Bounds   gfx.Rect
	FontSize float32
	Weight   float32
	Color    gfx.Color
}

type styleParityHit struct {
	Label     string
	Value     string
	Role      gfx.Role
	Bounds    gfx.Rect
	Focusable bool
	Disabled  bool
	SkipTab   bool
	Offscreen bool
}

type styleParityPrimitive struct {
	Kind   app.PrimitiveKind
	Bounds gfx.Rect
	Radius float32
	Color  gfx.Color
}

type styleParityFrame struct {
	Name       string
	Labels     []styleParityLabel
	Hits       []styleParityHit
	Primitives []styleParityPrimitive
	Focused    string
	Image      *image.RGBA
}

type styleParityPage struct {
	t       *testing.T
	session *headless.Session
	driver  *app.Driver
	noImage bool
}

func styleParityAppColor(c gfx.Color) app.Color {
	return app.Color{Red: float64(c.Red), Green: float64(c.Green), Blue: float64(c.Blue), Alpha: float64(c.Alpha)}
}

func openStyleParityPage(t *testing.T, view func(), theme gfx.Theme, width, height int, scale float64) *styleParityPage {
	t.Helper()
	page := ui.NewPage(ui.PageConfig{View: view, Theme: &theme})
	cfg := app.Config{
		Width: width, Height: height,
		ClearColor:  styleParityAppColor(theme.Background),
		Invalidator: new(app.Invalidator),
	}
	session, err := headless.Open(desktop.Configure(page, cfg), nil, headless.Options{Scale: scale, ReferenceText: true})
	if err != nil {
		t.Fatalf("headless.Open: %v", err)
	}
	t.Cleanup(session.Close)
	return &styleParityPage{t: t, session: session, driver: session.Driver()}
}

func (p *styleParityPage) observe(name string, wantPixels bool) styleParityFrame {
	p.t.Helper()
	snap := p.driver.Snapshot()
	frame := styleParityFrame{Name: name, Focused: focusedLabel(snap)}
	for _, label := range snap.Labels {
		frame.Labels = append(frame.Labels, styleParityLabel{
			Value: label.Value, Bounds: label.Bounds,
			FontSize: label.FontSize, Weight: label.Weight, Color: label.Color,
		})
	}
	for _, hit := range snap.Hits {
		if hit.IsLabel || hit.Backdrop || hit.Block || hit.ID.IsZero() {
			continue
		}
		frame.Hits = append(frame.Hits, styleParityHit{
			Label: hit.Label, Value: hit.Value, Role: hit.Role, Bounds: hit.Bounds,
			Focusable: hit.Focusable, Disabled: hit.Disabled, SkipTab: hit.SkipTab, Offscreen: hit.Offscreen,
		})
	}
	for _, prim := range snap.Primitives {
		frame.Primitives = append(frame.Primitives, styleParityPrimitive{
			Kind: prim.Kind, Bounds: prim.Bounds, Radius: prim.Radius, Color: prim.Color,
		})
	}
	if wantPixels && !p.noImage {
		picture, err := p.session.Image()
		switch {
		case errors.Is(err, headless.ErrNoRenderer):
			p.noImage = true
			p.t.Logf("style parity: pixel comparison unavailable in this build (%v)", err)
		case err != nil:
			p.t.Fatalf("style parity %s: Image: %v", name, err)
		default:
			frame.Image = picture
		}
	}
	return frame
}

type styleParityStep struct {
	Name       string
	Run        func(t *testing.T, p *styleParityPage)
	Pixels     bool
	WantFocus  string
	WantLabels []string
}

func (s styleParityStep) verify(t *testing.T, frame styleParityFrame) {
	t.Helper()
	if s.WantFocus != "" && frame.Focused != s.WantFocus {
		t.Fatalf("%s: focus = %q, want %q", s.Name, frame.Focused, s.WantFocus)
	}
	for _, want := range s.WantLabels {
		found := false
		for _, label := range frame.Labels {
			if label.Value == want {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("%s: missing label %q; have %v", s.Name, want, styleParityLabelValues(frame))
		}
	}
}

func styleParityLabelValues(frame styleParityFrame) []string {
	out := make([]string, 0, len(frame.Labels))
	for _, label := range frame.Labels {
		out = append(out, label.Value)
	}
	return out
}

func styleParityTab(t *testing.T, p *styleParityPage) {
	t.Helper()
	if err := p.driver.Key(gfx.KeyTab, 0); err != nil {
		t.Fatalf("Tab: %v", err)
	}
}

func styleParityEnter(t *testing.T, p *styleParityPage) {
	t.Helper()
	if err := p.driver.Key(gfx.KeyEnter, 0); err != nil {
		t.Fatalf("Enter: %v", err)
	}
}

func styleParityClick(label string) func(*testing.T, *styleParityPage) {
	return func(t *testing.T, p *styleParityPage) {
		t.Helper()
		clickLabel(t, p.driver, label)
	}
}

func styleParityResize(width, height int) func(*testing.T, *styleParityPage) {
	return func(t *testing.T, p *styleParityPage) {
		t.Helper()
		if err := p.driver.Resize(width, height); err != nil {
			t.Fatalf("Resize(%d,%d): %v", width, height, err)
		}
		if err := p.driver.Paint(); err != nil {
			t.Fatalf("Paint after Resize: %v", err)
		}
	}
}

func styleParityRunSteps(t *testing.T, page *styleParityPage, steps []styleParityStep) []styleParityFrame {
	t.Helper()
	frames := []styleParityFrame{page.observe("initial", true)}
	for _, step := range steps {
		step.Run(t, page)
		frame := page.observe(step.Name, step.Pixels)
		step.verify(t, frame)
		frames = append(frames, frame)
	}
	return frames
}

func styleParityCloseEnough(a, b float32) bool {
	d := a - b
	if d < 0 {
		d = -d
	}
	return d <= styleParityEpsilon
}

func styleParityColorNear(a, b gfx.Color) bool {
	const eps = 1e-4
	diff := func(x, y float32) bool {
		d := x - y
		if d < 0 {
			d = -d
		}
		return d <= eps
	}
	return diff(a.Red, b.Red) && diff(a.Green, b.Green) && diff(a.Blue, b.Blue) && diff(a.Alpha, b.Alpha)
}

func styleParityCompareRect(t *testing.T, where string, got, want gfx.Rect) {
	t.Helper()
	if !styleParityCloseEnough(got.X, want.X) || !styleParityCloseEnough(got.Y, want.Y) ||
		!styleParityCloseEnough(got.Width, want.Width) || !styleParityCloseEnough(got.Height, want.Height) {
		t.Fatalf("%s: rect %+v, want %+v (tolerance %g)", where, got, want, styleParityEpsilon)
	}
}

func styleParityCompareFrames(t *testing.T, goFrame, cFrame styleParityFrame) {
	t.Helper()
	stage := goFrame.Name
	if len(goFrame.Labels) != len(cFrame.Labels) {
		t.Fatalf("%s: %d painted labels in Go, %d in C\n  Go: %v\n  C:  %v",
			stage, len(goFrame.Labels), len(cFrame.Labels), styleParityLabelValues(goFrame), styleParityLabelValues(cFrame))
	}
	for i := range goFrame.Labels {
		g, c := goFrame.Labels[i], cFrame.Labels[i]
		if g.Value != c.Value {
			t.Fatalf("%s: label %d = %q in Go, %q in C", stage, i, g.Value, c.Value)
		}
		styleParityCompareRect(t, fmt.Sprintf("%s: label %q", stage, g.Value), c.Bounds, g.Bounds)
		if !styleParityCloseEnough(c.FontSize, g.FontSize) || !styleParityCloseEnough(c.Weight, g.Weight) {
			t.Fatalf("%s: label %q font size/weight = (%g,%g) in C, (%g,%g) in Go",
				stage, g.Value, c.FontSize, c.Weight, g.FontSize, g.Weight)
		}
		if !styleParityColorNear(c.Color, g.Color) {
			t.Fatalf("%s: label %q color = %+v in C, %+v in Go", stage, g.Value, c.Color, g.Color)
		}
	}
	if len(goFrame.Hits) != len(cFrame.Hits) {
		t.Fatalf("%s: %d hits in Go, %d in C\n  Go: %+v\n  C:  %+v",
			stage, len(goFrame.Hits), len(cFrame.Hits), goFrame.Hits, cFrame.Hits)
	}
	for i := range goFrame.Hits {
		g, c := goFrame.Hits[i], cFrame.Hits[i]
		if g.Label != c.Label || g.Value != c.Value || g.Role != c.Role {
			t.Fatalf("%s: hit %d = %q/%q/%v in Go, %q/%q/%v in C",
				stage, i, g.Label, g.Value, g.Role, c.Label, c.Value, c.Role)
		}
		styleParityCompareRect(t, fmt.Sprintf("%s: hit %q", stage, g.Label), c.Bounds, g.Bounds)
		if g.Focusable != c.Focusable || g.Disabled != c.Disabled || g.SkipTab != c.SkipTab || g.Offscreen != c.Offscreen {
			t.Fatalf("%s: hit %q flags differ: Go focusable=%v disabled=%v skipTab=%v offscreen=%v; C focusable=%v disabled=%v skipTab=%v offscreen=%v",
				stage, g.Label, g.Focusable, g.Disabled, g.SkipTab, g.Offscreen,
				c.Focusable, c.Disabled, c.SkipTab, c.Offscreen)
		}
	}
	if len(goFrame.Primitives) != len(cFrame.Primitives) {
		t.Fatalf("%s: %d primitives in Go, %d in C", stage, len(goFrame.Primitives), len(cFrame.Primitives))
	}
	for i := range goFrame.Primitives {
		g, c := goFrame.Primitives[i], cFrame.Primitives[i]
		if g.Kind != c.Kind {
			t.Fatalf("%s: primitive %d kind = %v in Go, %v in C", stage, i, g.Kind, c.Kind)
		}
		styleParityCompareRect(t, fmt.Sprintf("%s: primitive %d", stage, i), c.Bounds, g.Bounds)
		if !styleParityCloseEnough(c.Radius, g.Radius) {
			t.Fatalf("%s: primitive %d radius = %g in C, %g in Go", stage, i, c.Radius, g.Radius)
		}
		if !styleParityColorNear(c.Color, g.Color) {
			t.Fatalf("%s: primitive %d color = %+v in C, %+v in Go", stage, i, c.Color, g.Color)
		}
	}
	if goFrame.Focused != cFrame.Focused {
		t.Fatalf("%s: focus = %q in Go, %q in C", stage, goFrame.Focused, cFrame.Focused)
	}
	switch {
	case goFrame.Image == nil && cFrame.Image == nil:
	case goFrame.Image == nil || cFrame.Image == nil:
		t.Fatalf("%s: one page rendered pixels and the other did not", stage)
	default:
		compareImages(t, cFrame.Image, goFrame.Image)
	}
}

// styleParityClient compiles testdata/parity_style_client.c into its own
// shared library, independent of the main viva_client.c fixture.
func styleParityClient(t *testing.T) library {
	t.Helper()
	root, err := filepath.Abs(".")
	if err != nil {
		t.Fatal(err)
	}
	cc := os.Getenv("CC")
	if cc == "" {
		cc = "cc"
	}
	args := []string{"-O2", "-Wall", "-Wextra", "-Werror", "-std=c11", "-I", root}
	name := "libviva_style_parity.dylib"
	if runtime.GOOS == "darwin" {
		args = append(args, "-dynamiclib")
	} else {
		args = append(args, "-shared", "-fPIC")
		name = "libviva_style_parity.so"
	}
	path := filepath.Join(t.TempDir(), name)
	args = append(args, filepath.Join(root, "testdata", "parity_style_client.c"), "-o", path)
	if out, err := exec.Command(cc, args...).CombinedOutput(); err != nil {
		t.Fatalf("build style parity client: %v\n%s", err, out)
	}
	lib, err := openLibrary(path)
	if err != nil {
		t.Fatalf("load style parity client: %v", err)
	}
	t.Cleanup(lib.close)
	return lib
}

// styleParityTokens is the native Go spelling of the 24 semantic color tokens
// VivaColor names in viva.h.
func styleParityTokens(theme gfx.Theme) []gfx.Color {
	return []gfx.Color{
		theme.Background, theme.Foreground, theme.Card, theme.CardForeground,
		theme.CardElevated, theme.Popover, theme.PopoverForeground, theme.Muted,
		theme.MutedForeground, theme.Border, theme.Hover, theme.Input,
		theme.Primary, theme.PrimaryForeground, theme.Secondary, theme.SecondaryForeground,
		theme.Accent, theme.AccentForeground, theme.Ring, theme.Success,
		theme.Danger, theme.DangerForeground, theme.WarningColor(), theme.InfoColor(),
	}
}

// styleParityMirror declares in Go exactly what testdata/parity_style_client.c
// declares through the C ABI, with the same state transitions.
type styleParityMirror struct {
	on     bool
	clicks int
}

func (m *styleParityMirror) body() {
	theme := ui.PageTheme()
	tokens := styleParityTokens(*theme)
	ui.Column().Grow(1).Gap(8).PadSides(10, 10, 10, 10).
		Background(theme.Card).Border(1, theme.Border).Radius(10).Children(func() {
		ui.Text("SP: card title").Color(theme.CardForeground)
		ui.Row().Grow(0).Gap(6).Children(func() {
			ui.Column().Width(100).Height(30).Background(theme.Primary).Border(1, theme.Border).Radius(6).Children(func() {
				ui.Text("SP: primary").Color(theme.PrimaryForeground)
			})
			ui.Column().Width(100).Height(30).Background(theme.Secondary).Border(1, theme.Border).Radius(6).Children(func() {
				ui.Text("SP: secondary").Color(theme.SecondaryForeground)
			})
			ui.Column().Width(100).Height(30).Background(theme.Accent).Border(1, theme.Border).Radius(6).Children(func() {
				ui.Text("SP: accent").Color(theme.AccentForeground)
			})
		})
		ui.Text("SP: literal").Width(220).Height(30).
			Background(ui.RGBA(200, 30, 40, 1)).Color(ui.RGBA(255, 255, 255, 1)).
			Border(2, ui.RGBA(10, 20, 30, 1)).Radius(8)
		ui.Text("SP: alpha").Width(160).Height(24).
			Background(ui.RGBA(0, 128, 255, float32(128)/255)).
			Color(ui.RGBA(255, 255, 255, float32(192)/255)).
			Border(1, ui.RGBA(10, 20, 30, float32(64)/255)).Radius(3)
		ui.Text("SP: fg only").Color(theme.Danger)
		ui.Text("SP: border width only").Width(160).Height(24).Border(2, theme.Border)
		ui.Text("SP: border color only").Width(160).Height(24).Border(0, theme.Success)
		ui.Text("SP: radius only").Width(120).Height(24).Radius(12)
		ui.Text("SP: explicit zero").Width(120).Height(24).Border(0, theme.Border).Radius(0)
		background := theme.Primary
		if m.on {
			background = theme.Success
		}
		if ui.Button("SP: action").Background(background).Color(theme.PrimaryForeground).
			Border(1, theme.Border).Radius(6).Clicked() {
			m.on = !m.on
			m.clicks++
		}
		if m.on {
			ui.Text("SP: state on")
		} else {
			ui.Text("SP: state off")
		}
		for row := 0; row < 4; row++ {
			row := row
			ui.Row().Grow(0).Gap(4).Children(func() {
				for col := 0; col < 6; col++ {
					idx := row*6 + col
					ui.Text(fmt.Sprintf("T%02d", idx+1)).Width(44).Height(22).
						Background(tokens[idx]).Radius(4)
				}
			})
		}
	})
}

// styleParityHost is the Go page around the scene: the C slot or its Go mirror.
type styleParityHost struct {
	slot   *capi.Instance
	mirror *styleParityMirror
}

func (h *styleParityHost) View() {
	ui.Column().Fill().Pad(16).Gap(8).Children(func() {
		if h.mirror != nil {
			h.mirror.body()
		} else {
			h.slot.Draw()
		}
	})
}

func styleParitySteps() []styleParityStep {
	return []styleParityStep{
		{Name: "tab to styled button", Run: styleParityTab, WantFocus: "SP: action", Pixels: true},
		{Name: "enter toggles state on", Run: styleParityEnter, WantFocus: "SP: action",
			WantLabels: []string{"SP: state on"}, Pixels: true},
		{Name: "enter toggles state off", Run: styleParityEnter, WantFocus: "SP: action",
			WantLabels: []string{"SP: state off"}, Pixels: true},
		{Name: "click toggles state on", Run: styleParityClick("SP: action"),
			WantLabels: []string{"SP: state on"}, Pixels: true},
		{Name: "resize narrow", Run: styleParityResize(380, 560), Pixels: true},
		{Name: "resize wide", Run: styleParityResize(760, 640), Pixels: true},
	}
}

// styleParityCustomTheme has no Warning or Info field: the Warning and Info
// tokens must resolve the same way the native WarningColor/InfoColor helpers do.
func styleParityCustomTheme() gfx.Theme {
	custom := gfx.LightTheme().WithTextScale(1.25).WithPrimary(gfx.RGB(12, 34, 56), gfx.RGB(240, 240, 240))
	custom.Warning = gfx.Color{}
	custom.Info = gfx.Color{}
	return custom
}

func TestStyleParityMatchesGoReference(t *testing.T) {
	lib := styleParityClient(t)
	warmHeadless(t)
	viewports := []struct {
		name          string
		width, height int
	}{
		{"standard", 560, 620},
		{"narrow", 380, 560},
		{"wide", 760, 640},
	}
	themes := []struct {
		name  string
		theme gfx.Theme
	}{
		{"light", gfx.LightTheme()},
		{"dark", gfx.DarkTheme()},
		{"custom", styleParityCustomTheme()},
	}
	for _, viewport := range viewports {
		for _, themeChoice := range themes {
			viewport, themeChoice := viewport, themeChoice
			t.Run(viewport.name+"/"+themeChoice.name, func(t *testing.T) {
				steps := styleParitySteps()

				goHost := &styleParityHost{mirror: &styleParityMirror{}}
				goPage := openStyleParityPage(t, goHost.View, themeChoice.theme, viewport.width, viewport.height, 1)
				goFrames := styleParityRunSteps(t, goPage, steps)

				slot, err := capi.Mount(lib.entry)
				if err != nil {
					t.Fatalf("Mount style parity client: %v", err)
				}
				t.Cleanup(func() { _ = slot.Close() })
				cHost := &styleParityHost{slot: slot}
				cPage := openStyleParityPage(t, cHost.View, themeChoice.theme, viewport.width, viewport.height, 1)
				cFrames := styleParityRunSteps(t, cPage, steps)

				if len(goFrames) != len(cFrames) {
					t.Fatalf("captured %d Go frames and %d C frames", len(goFrames), len(cFrames))
				}
				for i := range goFrames {
					styleParityCompareFrames(t, goFrames[i], cFrames[i])
				}
				if err := slot.Close(); err != nil {
					t.Fatalf("slot.Close: %v", err)
				}
			})
		}
	}
}
