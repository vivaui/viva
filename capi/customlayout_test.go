//go:build darwin || linux || windows

package capi_test

import (
	"errors"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/capi"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

// The custom layout acceptance harness: testdata/viva_layout_client.c declares
// a CustomLayout container whose children are measured and placed by a plugin
// layout callback, and the native Go Box API declares the same two-column
// masonry scene. Child bounds, hits, accessibility and rendered pixels (at
// scale 1 and 2 when an offscreen renderer is available) must match, while
// wrong-phase, malformed and stale layout calls are rejected and a layout
// callback is never invoked after its slot is disabled.

var layoutCardLabels = []string{"Card 0", "Card 1", "Card 2", "Card 3"}

var layoutCardHeights = []float32{40, 30, 50, 20}

func openLayoutLibrary(t *testing.T) library {
	t.Helper()
	lib, err := openLibrary(layoutClientPath)
	if err != nil {
		t.Fatalf("open layout client: %v", err)
	}
	t.Cleanup(lib.close)
	return lib
}

func layoutSym(t *testing.T, lib library, name string) uintptr {
	t.Helper()
	sym, err := lib.symbol(name)
	if err != nil {
		t.Fatalf("layout client symbol %s: %v", name, err)
	}
	return sym
}

func layoutCall(t *testing.T, lib library, name string, instance uintptr, a, b uint64) int32 {
	t.Helper()
	return callPlugin(layoutSym(t, lib, name), instance, a, b)
}

func mountLayout(t *testing.T, lib library, scene, probe uint32) *capi.Instance {
	t.Helper()
	slot, err := capi.Mount(lib.entry)
	if err != nil {
		t.Fatalf("Mount layout client: %v", err)
	}
	t.Cleanup(func() { _ = slot.Close() })
	if st := layoutCall(t, lib, "viva_layout_set_scene", slot.InstancePointer(), uint64(scene), 0); st != 0 {
		t.Fatalf("layout set scene: %s", capi.Status(st))
	}
	if st := layoutCall(t, lib, "viva_layout_set_probe", slot.InstancePointer(), uint64(probe), 0); st != 0 {
		t.Fatalf("layout set probe: %s", capi.Status(st))
	}
	return slot
}

func layoutStat(t *testing.T, lib library, instance uintptr, which uint32) int32 {
	t.Helper()
	return layoutCall(t, lib, "viva_layout_stat", instance, uint64(which), 0)
}

// capiMasonry is the native Go spelling of viva_layout_client.c's layout
// callback: two equal columns, each card put in the shortest column and
// stacked by the heights the page measured at the column width.
type capiMasonry struct {
	columns      int
	gap          float32
	columnHeight []float32
	columnOf     []int
	placedHeight []float32
}

func (m *capiMasonry) MeasureWidth(*ui.LayoutContext) float32 { return 0 }

func (m *capiMasonry) PlaceWidth(ctx *ui.LayoutContext, bounds ui.Rect) {
	width := (bounds.Width - m.gap*float32(m.columns-1)) / float32(m.columns)
	for i := 0; i < ctx.Count(); i++ {
		ctx.SetWidth(i, width)
		ctx.SetX(i, bounds.X)
	}
}

func (m *capiMasonry) MeasureHeight(ctx *ui.LayoutContext) float32 {
	for i := range m.columnHeight {
		m.columnHeight[i] = 0
	}
	for i := 0; i < ctx.Count(); i++ {
		column := 0
		for c := 1; c < m.columns; c++ {
			if m.columnHeight[c] < m.columnHeight[column] {
				column = c
			}
		}
		m.columnOf[i] = column
		m.columnHeight[column] += ctx.Height(i) + m.gap
	}
	var tallest float32
	for _, height := range m.columnHeight {
		tallest = max(tallest, height-m.gap)
	}
	return tallest
}

func (m *capiMasonry) PlaceHeight(ctx *ui.LayoutContext, bounds ui.Rect) {
	width := (bounds.Width - m.gap*float32(m.columns-1)) / float32(m.columns)
	for i := range m.placedHeight {
		m.placedHeight[i] = 0
	}
	for i := 0; i < ctx.Count(); i++ {
		column := m.columnOf[i]
		height := ctx.Height(i)
		ctx.SetX(i, bounds.X+float32(column)*(width+m.gap))
		ctx.SetHeight(i, height)
		ctx.SetY(i, bounds.Y+m.placedHeight[column])
		m.placedHeight[column] += height + m.gap
	}
}

func layoutGoView() func() {
	return func() {
		theme := ui.PageTheme()
		colors := []gfx.Color{theme.Card, theme.Primary, theme.Secondary, theme.Accent}
		m := &capiMasonry{
			columns:      2,
			gap:          8,
			columnHeight: make([]float32, 2),
			columnOf:     make([]int, len(layoutCardHeights)),
			placedHeight: make([]float32, 2),
		}
		ui.Column().Fill().Children(func() {
			ui.CustomLayout(m).Width(200).Clip().
				Draw(func(d *ui.DrawContext) {
					d.Canvas.Fill(gfx.Rect{X: d.Rect.X, Y: d.Rect.Y, Width: d.Rect.Width, Height: d.Rect.Height}, d.Theme.Muted)
				}).
				Children(func() {
					for i, height := range layoutCardHeights {
						ui.Control(layoutCardLabels[i], &ui.Handlers{
							Role: gfx.RoleButton,
							Key:  func(gfx.KeyEvent) gfx.EventResult { return gfx.EventResult{} },
						}).Height(height).Background(colors[i])
					}
				})
		})
	}
}

// layoutExpectedBounds returns the bounds the two-column masonry produces for
// a 200 wide container at (0,0): column width 96, gap 8.
func layoutExpectedBounds() map[string]gfx.Rect {
	return map[string]gfx.Rect{
		"Card 0": {X: 0, Y: 0, Width: 96, Height: 40},
		"Card 1": {X: 104, Y: 0, Width: 96, Height: 30},
		"Card 2": {X: 104, Y: 38, Width: 96, Height: 50},
		"Card 3": {X: 0, Y: 48, Width: 96, Height: 20},
	}
}

func assertLayoutGeometry(t *testing.T, snap app.Snapshot) {
	t.Helper()
	origin := hitOf(t, snap, "Card 0").Bounds
	ox, oy := origin.X, origin.Y
	for label, want := range layoutExpectedBounds() {
		got := hitOf(t, snap, label).Bounds
		want.X += ox
		want.Y += oy
		if !rectClose(got, want) {
			t.Fatalf("%s bounds = %v, want %v (container origin %v,%v)", label, got, want, ox, oy)
		}
	}
	foundContainer := false
	for _, prim := range snap.Primitives {
		if colorNear(prim.Color, ui.LightTheme().Muted) && approx(prim.Bounds.Width, 200) && approx(prim.Bounds.Height, 88) {
			foundContainer = true
		}
	}
	if !foundContainer {
		t.Fatalf("container background primitive 200x88 missing; primitives: %+v", snap.Primitives)
	}
}

func compareLayoutSnapshots(t *testing.T, cSnap, goSnap app.Snapshot) {
	t.Helper()
	if len(cSnap.Primitives) != len(goSnap.Primitives) {
		t.Fatalf("custom layout primitive count: C=%d Go=%d", len(cSnap.Primitives), len(goSnap.Primitives))
	}
	for i := range cSnap.Primitives {
		c, g := cSnap.Primitives[i], goSnap.Primitives[i]
		if c.Kind != g.Kind || !rectClose(c.Bounds, g.Bounds) || !approx(c.Radius, g.Radius) ||
			!colorNear(c.Color, g.Color) || c.Clipped != g.Clipped || !rectClose(c.Clip, g.Clip) {
			t.Fatalf("custom layout primitive %d: C={%v %v r=%v %v clipped=%v %v} Go={%v %v r=%v %v clipped=%v %v}",
				i, c.Kind, c.Bounds, c.Radius, c.Color, c.Clipped, c.Clip,
				g.Kind, g.Bounds, g.Radius, g.Color, g.Clipped, g.Clip)
		}
	}
	if len(cSnap.Texts) != len(goSnap.Texts) {
		t.Fatalf("custom layout text count: C=%d Go=%d", len(cSnap.Texts), len(goSnap.Texts))
	}
	for _, label := range layoutCardLabels {
		cHit, goHit := hitOf(t, cSnap, label), hitOf(t, goSnap, label)
		if !rectClose(cHit.Bounds, goHit.Bounds) || cHit.Role != goHit.Role || cHit.Focusable != goHit.Focusable {
			t.Fatalf("custom layout hit %q: C={%v %v focusable=%v} Go={%v %v focusable=%v}",
				label, cHit.Bounds, cHit.Role, cHit.Focusable, goHit.Bounds, goHit.Role, goHit.Focusable)
		}
	}
}

func TestCustomLayoutMatchesGoReferenceAndPixels(t *testing.T) {
	lib := openLayoutLibrary(t)
	slot := mountLayout(t, lib, 0, 0)
	instance := slot.InstancePointer()
	warmHeadless(t)

	config := ui.PageConfig{}
	for _, scale := range []float64{1, 2} {
		options := headless.Options{Scale: scale, ReferenceText: true}
		cSession := openHeadlessView(t, func() {
			ui.Column().Fill().Children(func() { slot.Draw() })
		}, config, options)
		goSession := openHeadlessView(t, layoutGoView(), config, options)

		cSnap := cSession.Snapshot()
		goSnap := goSession.Snapshot()
		compareLayoutSnapshots(t, cSnap, goSnap)
		assertLayoutGeometry(t, cSnap)
		for _, label := range layoutCardLabels {
			hit := hitOf(t, cSnap, label)
			if !hit.Focusable || hit.Role != gfx.RoleButton {
				t.Fatalf("%s hit = %+v, want focusable button", label, hit)
			}
		}
		if got := layoutStat(t, lib, instance, 1); got != 0 {
			t.Fatalf("layout callback saw a bad phase or argument: %d", got)
		}
		calls := layoutStat(t, lib, instance, 0)
		for phase, which := range []uint32{2, 3, 4, 5} {
			if got := layoutStat(t, lib, instance, which); got*4 != calls {
				t.Fatalf("phase %d count = %d, want calls/4=%d (calls=%d)", phase, got, calls/4, calls)
			}
		}
		if got := layoutStat(t, lib, instance, 7); got <= 0 {
			t.Fatalf("container paint callback calls = %d, want > 0", got)
		}

		cImage, err := cSession.Image()
		if err != nil {
			if errors.Is(err, headless.ErrNoRenderer) {
				t.Logf("custom layout pixels unavailable at scale %g without -tags vivahead: %v", scale, err)
				continue
			}
			t.Fatalf("C custom layout image: %v", err)
		}
		goImage, err := goSession.Image()
		if err != nil {
			t.Fatalf("Go custom layout image: %v", err)
		}
		compareImages(t, cImage, goImage)
		if scale == 1 {
			theme := ui.LightTheme()
			at := func(x, y float32) (int, int) {
				return int(x*float32(scale) + 0.5), int(y*float32(scale) + 0.5)
			}
			for _, check := range []struct {
				x, y float32
				c    gfx.Color
				what string
			}{
				{48, 20, theme.Card, "Card 0 fill"},
				{152, 15, theme.Primary, "Card 1 fill"},
				{152, 63, theme.Secondary, "Card 2 fill"},
				{48, 58, theme.Accent, "Card 3 fill"},
				{100, 50, theme.Muted, "column gap shows container background"},
			} {
				px, py := at(check.x, check.y)
				r, g, b := rgb8(check.c)
				pixelNear(t, cImage, px, py, r, g, b, check.what)
			}
		}
	}
}

func TestCustomLayoutHitFocusKeyboard(t *testing.T) {
	lib := openLayoutLibrary(t)
	slot := mountLayout(t, lib, 0, 0)
	instance := slot.InstancePointer()
	page := ui.NewPage(ui.PageConfig{View: func() {
		ui.Column().Fill().Children(func() { slot.Draw() })
	}})
	cfg := app.Config{Width: 320, Height: 260, Invalidator: new(app.Invalidator)}
	driver, err := app.NewDriver(desktop.Configure(page, cfg), nil)
	if err != nil {
		t.Fatalf("NewDriver: %v", err)
	}
	t.Cleanup(driver.Close)

	snap := driver.Snapshot()
	assertLayoutGeometry(t, snap)
	for _, label := range layoutCardLabels {
		node := accessNodeByLabel(t, driver.Accessibility(), label)
		if node.Role != gfx.RoleButton || !node.Focusable {
			t.Fatalf("%s accessibility = %+v", label, node)
		}
	}
	hit := hitOf(t, snap, "Card 2")
	cx, cy := hit.Bounds.X+hit.Bounds.Width/2, hit.Bounds.Y+hit.Bounds.Height/2
	if err := driver.Move(cx, cy); err != nil {
		t.Fatalf("Move: %v", err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint after move: %v", err)
	}
	if err := driver.Press(cx, cy, gfx.PointerButtonPrimary); err != nil {
		t.Fatalf("Press: %v", err)
	}
	if err := driver.Release(cx, cy, gfx.PointerButtonPrimary); err != nil {
		t.Fatalf("Release: %v", err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint after click: %v", err)
	}
	if node := accessNodeByLabel(t, driver.Accessibility(), "Card 2"); !node.Focused {
		t.Fatalf("Card 2 not focused after click: %+v", node)
	}
	if got := focusedLabel(driver.Snapshot()); got != "Card 2" {
		t.Fatalf("focused label = %q, want Card 2", got)
	}
	if got := layoutStat(t, lib, instance, 6); got != 0 {
		t.Fatalf("key events before key = %d", got)
	}
	if err := driver.Key(gfx.KeySpace, 0); err != nil {
		t.Fatalf("Key: %v", err)
	}
	if got := layoutStat(t, lib, instance, 6); got < 1 {
		t.Fatalf("Card 2 got no key event after focus: %d", got)
	}
	if got := layoutStat(t, lib, instance, 1); got != 0 {
		t.Fatalf("layout callback saw an unexpected phase or argument: %d", got)
	}
}

func TestCustomLayoutPhaseMalformedAndStaleRejection(t *testing.T) {
	lib := openLayoutLibrary(t)
	// Probe bits: 1 phase probes, 2 malformed layout args, 4 cross-context
	// wrong phase probes, 8 malformed custom layout declaration args.
	slot := mountLayout(t, lib, 0, 1|2|4|8)
	instance := slot.InstancePointer()
	warmHeadless(t)
	session := openHeadlessView(t, func() {
		ui.Column().Fill().Children(func() { slot.Draw() })
	}, ui.PageConfig{}, headless.Options{Scale: 1, ReferenceText: true})
	_ = session.Snapshot()

	want := func(which uint32, status capi.Status, what string) {
		t.Helper()
		got := capi.Status(layoutStat(t, lib, instance, which))
		if got != status {
			t.Fatalf("%s = %s, want %s", what, got, status)
		}
	}
	// Wrong-phase layout writes: SetWidth/SetHeight only in their place phase,
	// SetX/SetY only in the place phases.
	for _, index := range []uint32{0, 1, 2, 3, 4, 5, 6, 7, 8, 9} {
		want(16+index, capi.StatusWrongPhase, "wrong-phase layout write probe")
	}
	// Malformed layout query and write arguments.
	for _, index := range []uint32{10, 11, 12, 13, 14, 15, 16} {
		want(16+index, capi.StatusInvalidArg, "malformed layout args probe")
	}
	// Layout ops in a live declaration context; declaration and paint ops in a
	// live layout context; a layout op in a live paint context.
	for _, index := range []uint32{0, 1, 2, 3, 4, 5} {
		want(40+index, capi.StatusWrongPhase, "cross-context phase probe")
	}
	// Malformed and stale CustomLayout declarations.
	want(48, capi.StatusInvalidArg, "truncated custom layout args")
	want(49, capi.StatusInvalidArg, "custom layout without callback")
	want(50, capi.StatusStaleCtx, "custom layout with stale generation")
	want(51, capi.StatusStaleCtx, "custom layout with stale owner")

	if got := layoutStat(t, lib, instance, 1); got != 0 {
		t.Fatalf("layout callback saw a bad phase or argument: %d", got)
	}
	before := layoutStat(t, lib, instance, 0)
	if before <= 0 {
		t.Fatalf("layout callback never ran: %d", before)
	}

	for which, what := range []string{
		"layout op with returned layout ctx",
		"declaration op with returned layout ctx",
		"paint op with returned layout ctx",
		"layout op with returned declaration ctx",
		"layout op with returned paint ctx",
	} {
		st := capi.Status(layoutCall(t, lib, "viva_layout_stale_probe", instance, uint64(which), 0))
		if st != capi.StatusStaleCtx {
			t.Fatalf("%s = %s, want STALE_CTX", what, st)
		}
	}
	if after := layoutStat(t, lib, instance, 0); after != before {
		t.Fatalf("stale probe called the layout callback: before=%d after=%d", before, after)
	}
	stats := capi.Stats()
	if stats.RejectedWrongPhase == 0 || stats.CustomLayout == 0 || stats.LayoutCallbacks == 0 ||
		stats.LayoutQueries == 0 || stats.LayoutSets == 0 {
		t.Fatalf("custom layout counters not recorded: %+v", stats)
	}
}

// One layout callback may run at most the documented number of layout
// operations; the next one is rejected with LIMIT without disturbing the
// following phase.
func TestCustomLayoutOperationLimit(t *testing.T) {
	lib := openLayoutLibrary(t)
	slot := mountLayout(t, lib, 0, 16)
	instance := slot.InstancePointer()
	warmHeadless(t)
	session := openHeadlessView(t, func() {
		ui.Column().Fill().Children(func() { slot.Draw() })
	}, ui.PageConfig{}, headless.Options{Scale: 1, ReferenceText: true})
	_ = session.Snapshot()

	if got := layoutStat(t, lib, instance, 9); got != 4096 {
		t.Fatalf("layout operations within the budget = %d, want 4096", got)
	}
	if got := capi.Status(layoutStat(t, lib, instance, 10)); got != capi.StatusLimit {
		t.Fatalf("layout operation over the budget = %s, want LIMIT", got)
	}
	if got := layoutStat(t, lib, instance, 1); got != 0 {
		t.Fatalf("budget probe upset the layout callback: %d", got)
	}
	if stats := capi.Stats(); stats.RejectedLimit == 0 {
		t.Fatalf("operation budget rejection not counted: %+v", stats)
	}
}

func TestCustomLayoutCallbackErrorAndDisable(t *testing.T) {
	lib := openLayoutLibrary(t)
	slot := mountLayout(t, lib, 1, 0)
	instance := slot.InstancePointer()
	generation := slot.Generation()
	page := ui.NewPage(ui.PageConfig{View: func() {
		ui.Column().Fill().Children(func() { slot.Draw() })
	}})
	cfg := app.Config{Width: 320, Height: 260, Invalidator: new(app.Invalidator)}
	driver, err := app.NewDriver(desktop.Configure(page, cfg), nil)
	if err != nil {
		t.Fatalf("NewDriver: %v", err)
	}
	t.Cleanup(driver.Close)

	// A layout callback returning a non-OK status is counted and treated as a
	// zero measured height; the slot stays active and the page still draws.
	errorsBefore := capi.Stats().LayoutCallbackErrors
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint with failing layout callback: %v", err)
	}
	if got := capi.Stats().LayoutCallbackErrors; got <= errorsBefore {
		t.Fatalf("layout callback errors = %d, want > %d", got, errorsBefore)
	}
	if slot.State() != capi.StateActive {
		t.Fatalf("slot state after layout callback error = %v, want active", slot.State())
	}
	if got := layoutStat(t, lib, instance, 1); got != 0 {
		t.Fatalf("failing measure phase upset the phase sequence: %d", got)
	}

	// A non-finite measured size is rejected the same way: counted as a layout
	// callback error and treated as a zero measurement, not a poisoned layout.
	if st := layoutCall(t, lib, "viva_layout_set_scene", instance, 2, 0); st != 0 {
		t.Fatalf("set non-finite scene: %s", capi.Status(st))
	}
	errorsBefore = capi.Stats().LayoutCallbackErrors
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint with non-finite layout result: %v", err)
	}
	if got := capi.Stats().LayoutCallbackErrors; got <= errorsBefore {
		t.Fatalf("non-finite layout result errors = %d, want > %d", got, errorsBefore)
	}
	if slot.State() != capi.StateActive {
		t.Fatalf("slot state after non-finite layout result = %v, want active", slot.State())
	}

	// With the callback succeeding again the same slot lays out normally.
	if st := layoutCall(t, lib, "viva_layout_set_scene", instance, 0, 0); st != 0 {
		t.Fatalf("clear scene: %s", capi.Status(st))
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint after clearing scene: %v", err)
	}
	assertLayoutGeometry(t, driver.Snapshot())

	// Disabling is idempotent, drains the slot (no callback may run while the
	// plugin is stopped and destroyed) and a retained layout callback never
	// runs on a later paint.
	callbacksBefore := capi.Stats().LayoutCallbacks
	if err := slot.Disable(); err != nil {
		t.Fatalf("Disable: %v", err)
	}
	if err := slot.Disable(); err != nil {
		t.Fatalf("second Disable: %v", err)
	}
	if slot.Active() || slot.InstancePointer() != 0 {
		t.Fatalf("slot still active after Disable: active=%v instance=%#x", slot.Active(), slot.InstancePointer())
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint after disable: %v", err)
	}
	if after := capi.Stats().LayoutCallbacks; after != callbacksBefore {
		t.Fatalf("layout callback ran after disable: before=%d after=%d", callbacksBefore, after)
	}

	// A fresh generation is a new instance with its own layout callback.
	if err := slot.Enable(); err != nil {
		t.Fatalf("Enable: %v", err)
	}
	newInstance := slot.InstancePointer()
	if newGeneration := slot.Generation(); newGeneration == generation {
		t.Fatalf("Enable kept generation %d", newGeneration)
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint after enable: %v", err)
	}
	if got := layoutStat(t, lib, newInstance, 0); got <= 0 {
		t.Fatalf("new generation layout callback calls = %d, want > 0", got)
	}
	if got := layoutStat(t, lib, newInstance, 1); got != 0 {
		t.Fatalf("new generation layout callback saw a bad phase: %d", got)
	}
}

// TestCustomLayoutPathIsolatesFormState verifies that a root form control and
// form controls inside two sibling CustomLayout containers sharing local key 1
// map to distinct host form cells and edit independently.
func TestCustomLayoutPathIsolatesFormState(t *testing.T) {
	lib := openLayoutLibrary(t)
	slot := mountLayout(t, lib, 4, 0)
	page := ui.NewPage(ui.PageConfig{View: func() {
		ui.Column().Fill().Pad(16).Gap(8).Children(func() { slot.Draw() })
	}})
	cfg := app.Config{Width: 360, Height: 420, Invalidator: new(app.Invalidator)}
	driver, err := app.NewDriver(desktop.Configure(page, cfg), nil)
	if err != nil {
		t.Fatalf("NewDriver: %v", err)
	}
	t.Cleanup(driver.Close)

	snap := driver.Snapshot()
	for _, want := range []string{"root:ROOT", "l1:L1", "l2:L2"} {
		if !hasLabel(snap, want) {
			t.Fatalf("initial custom layout form labels missing %q: %v", want, labels(snap))
		}
	}
	l1 := hitOf(t, snap, "Layout 1 input")
	if err := driver.Click(l1.Bounds.X+l1.Bounds.Width/2, l1.Bounds.Y+l1.Bounds.Height/2); err != nil {
		t.Fatalf("click Layout 1 input: %v", err)
	}
	if err := driver.Type("A"); err != nil {
		t.Fatalf("type Layout 1: %v", err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("paint after Layout 1 edit: %v", err)
	}
	snap = driver.Snapshot()
	if !hasLabel(snap, "l1:L1A") || !hasLabel(snap, "root:ROOT") || !hasLabel(snap, "l2:L2") {
		t.Fatalf("Layout 1 edit leaked across custom layout scopes: %v", labels(snap))
	}

	l2 := hitOf(t, snap, "Layout 2 input")
	if err := driver.Click(l2.Bounds.X+l2.Bounds.Width/2, l2.Bounds.Y+l2.Bounds.Height/2); err != nil {
		t.Fatalf("click Layout 2 input: %v", err)
	}
	if err := driver.Type("B"); err != nil {
		t.Fatalf("type Layout 2: %v", err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("paint after Layout 2 edit: %v", err)
	}
	snap = driver.Snapshot()
	if !hasLabel(snap, "l1:L1A") || !hasLabel(snap, "l2:L2B") || !hasLabel(snap, "root:ROOT") {
		t.Fatalf("Layout 2 edit leaked across custom layout scopes: %v", labels(snap))
	}
}
