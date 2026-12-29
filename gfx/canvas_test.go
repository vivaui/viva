package gfx

import (
	"math"
	"slices"
	"testing"
)

func TestCanvasSeparatesFocusFromFocusRing(t *testing.T) {
	var canvas Canvas
	canvas.SetInteraction(Item(7), Item(7), Item(7), false)
	if canvas.Focused() != Item(7) || !canvas.FocusVisible().IsZero() {
		t.Fatal("pointer focus was hidden from editing or exposed a keyboard ring")
	}
	canvas.SetInteraction(ID{}, ID{}, Item(8), true)
	if canvas.Focused() != Item(8) || canvas.FocusVisible() != Item(8) {
		t.Fatal("keyboard focus did not expose both focus and its ring")
	}
	canvas.SetInteraction(ID{}, ID{}, ID{}, true)
	if !canvas.Focused().IsZero() || !canvas.FocusVisible().IsZero() {
		t.Fatal("blur retained focus")
	}
}

func TestCanvasPreservesPaintOrder(t *testing.T) {
	var canvas Canvas
	canvas.Fill(Rect{Width: 10, Height: 10}, Color{Red: 1, Alpha: 1})
	canvas.Border(Rect{X: 2, Y: 2, Width: 8, Height: 8}, 1, Color{Blue: 1}, Color{Green: 1})
	canvas.Label("Viva", Rect{X: 4, Y: 4, Width: 20, Height: 10}, TextStyle{Size: 12})

	if len(canvas.Rectangles()) != 3 || canvas.Rectangles()[2].Color.Green != 1 {
		t.Fatalf("rectangles = %+v", canvas.Rectangles())
	}
	if len(canvas.Texts()) != 1 || canvas.Texts()[0].Value != "Viva" {
		t.Fatalf("texts = %+v", canvas.Texts())
	}
}

func TestCanvasResetClearsContentAndReusesBacking(t *testing.T) {
	var canvas Canvas
	canvas.Fill(Rect{Width: 10, Height: 10}, Color{Red: 1, Alpha: 1})
	canvas.Label("Viva", Rect{Width: 20, Height: 10}, TextStyle{Size: 12})
	rectangleCapacity, textCapacity := cap(canvas.rectangles), cap(canvas.texts)

	canvas.Reset()
	if len(canvas.Rectangles()) != 0 || len(canvas.Triangles()) != 0 || len(canvas.Texts()) != 0 {
		t.Fatalf("reset left %d rectangles, %d triangles, and %d texts", len(canvas.Rectangles()), len(canvas.Triangles()), len(canvas.Texts()))
	}

	canvas.Fill(Rect{Width: 5, Height: 5}, Color{Blue: 1, Alpha: 1})
	if cap(canvas.rectangles) != rectangleCapacity || cap(canvas.texts) != textCapacity {
		t.Fatal("repaint after reset reallocated the backing arrays")
	}
}

func TestCanvasCapturesNestedLayersAndResetRestoresBaseLayer(t *testing.T) {
	var canvas Canvas
	canvas.Fill(Rect{Width: 10, Height: 10}, Color{Alpha: 1})
	canvas.PushLayer(3)
	canvas.Fill(Rect{Width: 8, Height: 8}, Color{Red: 1, Alpha: 1})
	canvas.Label("overlay", Rect{Width: 40, Height: 12}, TextStyle{Size: 12})
	canvas.HitWithLabel(Item(1), Rect{Width: 8, Height: 8}, "overlay")
	canvas.PushLayer(7)
	canvas.Rounded(Rect{Width: 6, Height: 6}, 2, Color{Blue: 1, Alpha: 1})
	canvas.HitWithLabel(Item(2), Rect{Width: 6, Height: 6}, "nested")
	canvas.PopLayer()
	canvas.PopLayer()
	canvas.Label("base", Rect{Width: 40, Height: 12}, TextStyle{Size: 12})

	rectangles := canvas.Rectangles()
	if len(rectangles) != 3 || rectangles[0].Layer != 0 || rectangles[1].Layer != 3 || rectangles[2].Layer != 7 {
		t.Fatalf("rectangle layers = %+v", rectangles)
	}
	texts := canvas.Texts()
	if len(texts) != 2 || texts[0].Layer != 3 || texts[1].Layer != 0 {
		t.Fatalf("text layers = %+v", texts)
	}
	hits := canvas.Hits()
	if len(hits) != 2 || hits[0].Layer != 3 || hits[1].Layer != 7 {
		t.Fatalf("hit layers = %+v", hits)
	}

	canvas.PushLayer(9)
	canvas.Reset()
	canvas.Fill(Rect{Width: 4, Height: 4}, Color{Alpha: 1})
	if len(canvas.layers) != 0 || canvas.Rectangles()[0].Layer != 0 {
		t.Fatal("reset retained the previous compositing layer")
	}
}

func TestHitRegionsRespectNestedClipping(t *testing.T) {
	var canvas Canvas
	canvas.Clip(Rect{X: 10, Y: 20, Width: 100, Height: 80})
	canvas.Clip(Rect{X: 20, Y: 30, Width: 50, Height: 40})
	canvas.HitWithLabel(Item(1), Rect{X: 0, Y: 0, Width: 40, Height: 50}, "Partly visible")
	canvas.HitWithLabel(Item(2), Rect{X: 0, Y: 0, Width: 5, Height: 5}, "Hidden")
	if len(canvas.Hits()) != 1 || canvas.Hits()[0].Bounds != (Rect{X: 20, Y: 30, Width: 20, Height: 20}) {
		t.Fatalf("clipped hits = %+v", canvas.Hits())
	}
	canvas.Unclip()
	canvas.Unclip()
	canvas.Hit(Item(3), Rect{Width: 5, Height: 5})
	if len(canvas.Hits()) != 2 {
		t.Fatal("unclipping must restore normal hit declaration")
	}
}

// A control a scroll area scrolled out of view stays a stop of the keyboard,
// with no area the pointer reaches; one cut off by any other clip, and one the
// arrow keys reach instead of Tab, has no hit.
func TestAControlScrolledAwayStaysAKeyboardStop(t *testing.T) {
	var canvas Canvas
	view := Rect{X: 0, Y: 0, Width: 100, Height: 100}
	below := Rect{X: 10, Y: 300, Width: 50, Height: 20}
	canvas.ClipScroll(view, 0)
	canvas.HitWithLabel(Item(1), below, "Scrolled away")
	canvas.HitWithOptions(Item(2), below, "Option", HitOptions{Role: RoleOption, SkipTab: true})
	canvas.Clip(Rect{X: 0, Y: 0, Width: 5, Height: 100})
	canvas.HitWithLabel(Item(3), Rect{X: 20, Y: 10, Width: 20, Height: 20}, "Cut off")
	canvas.Unclip()
	canvas.Unclip()
	canvas.Clip(view)
	canvas.HitWithLabel(Item(4), below, "Cut off below")
	canvas.Unclip()
	hits := canvas.Hits()
	if len(hits) != 1 || hits[0].ID != Item(1) || !hits[0].Offscreen || hits[0].Bounds.Width != 0 || hits[0].Bounds.Height != 0 {
		t.Fatalf("hits = %+v, want only the scrolled-away control as an offscreen stop", hits)
	}
}

// A scroll area inside a clipped panel keeps a control it scrolled far away as
// a keyboard stop, though the control lies past the panel's own edge too: the
// scroll moved it there, and scrolling brings it into the panel with the list.
// The stop sits at the edge of what of the list the panel shows.
func TestAControlScrolledPastAClippedPanelStaysAKeyboardStop(t *testing.T) {
	var canvas Canvas
	panel := Rect{X: 180, Y: 140, Width: 140, Height: 100}
	list := Rect{X: 200, Y: 150, Width: 100, Height: 80}
	canvas.Clip(panel)
	canvas.ClipScroll(list, 0)
	canvas.HitWithLabel(Item(1), Rect{X: 220, Y: 900, Width: 40, Height: 20}, "Far below")
	canvas.HitWithLabel(Item(2), Rect{X: 220, Y: -500, Width: 40, Height: 20}, "Far above")
	// A row clipping its own content: the control it holds is moved with it.
	canvas.Clip(Rect{X: 200, Y: 600, Width: 100, Height: 30})
	canvas.HitWithLabel(Item(3), Rect{X: 220, Y: 605, Width: 40, Height: 20}, "In a clipped row")
	canvas.Unclip()
	canvas.Unclip()
	canvas.Unclip()
	hits := canvas.Hits()
	want := []Rect{{X: 220, Y: 230}, {X: 220, Y: 150}, {X: 220, Y: 230}}
	if len(hits) != len(want) {
		t.Fatalf("hits = %+v, want %d offscreen stops", hits, len(want))
	}
	for index, hit := range hits {
		if hit.ID != Item(index+1) || !hit.Offscreen || hit.Bounds != want[index] {
			t.Fatalf("hit %d = %+v, want an offscreen stop at %v", index, hit, want[index])
		}
	}
}

// What the allowance does not cover keeps no stop: a panel that misses the
// control across the way the list moves it, a panel that hides the list
// itself, a row clip inside the list that cuts the control off, and a control
// out of the list on both axes past the panel.
func TestAControlNoScrollOfTheListCanShowKeepsNoStop(t *testing.T) {
	var canvas Canvas
	canvas.Clip(Rect{Width: 50, Height: 300})
	canvas.ClipScroll(Rect{Width: 100, Height: 100}, 0)
	canvas.HitWithLabel(Item(1), Rect{X: 60, Y: 400, Width: 30, Height: 20}, "Right of the panel")
	canvas.Clip(Rect{X: 0, Y: 400, Width: 5, Height: 20})
	canvas.HitWithLabel(Item(2), Rect{X: 20, Y: 400, Width: 20, Height: 20}, "Cut off in its row")
	canvas.Unclip()
	canvas.HitWithLabel(Item(3), Rect{X: 300, Y: 400, Width: 20, Height: 20}, "Out on both axes")
	canvas.Unclip()
	canvas.Unclip()
	canvas.Clip(Rect{Width: 100, Height: 100})
	canvas.ClipScroll(Rect{Y: 400, Width: 100, Height: 100}, 0)
	canvas.HitWithLabel(Item(4), Rect{X: 10, Y: 900, Width: 50, Height: 20}, "In a hidden list")
	canvas.Unclip()
	canvas.Unclip()
	if hits := canvas.Hits(); len(hits) != 0 {
		t.Fatalf("hits = %+v, want none", hits)
	}
}

// A control two nested scroll areas both miss is left as it was: whether
// scrolling them together shows it is not decided from the clips, so it keeps
// no stop past a panel, and keeps one as before with no panel around.
func TestAControlPastTwoNestedScrollsIsLeftAsBefore(t *testing.T) {
	var canvas Canvas
	canvas.Clip(Rect{Width: 100, Height: 100})
	canvas.ClipScroll(Rect{Width: 100, Height: 100}, 0)
	canvas.ClipScroll(Rect{Y: 300, Width: 100, Height: 50}, 0)
	canvas.HitWithLabel(Item(1), Rect{X: 10, Y: 400, Width: 50, Height: 20}, "Past both, in a panel")
	canvas.Unclip()
	canvas.Unclip()
	canvas.Unclip()
	if hits := canvas.Hits(); len(hits) != 0 {
		t.Fatalf("hits = %+v, want none past a panel", hits)
	}
}

func TestOverlayClipEscapesScrollButRestoresItsOwner(t *testing.T) {
	var canvas Canvas
	page := Rect{Width: 400, Height: 300}
	body := Rect{X: 20, Y: 20, Width: 300, Height: 80}
	popup := Rect{X: 30, Y: 70, Width: 140, Height: 120}
	canvas.Clip(body)
	canvas.PushLayer(4)
	canvas.PushOverlayClip(page)
	canvas.Hit(Item(1), popup)
	canvas.Rounded(popup, 6, Color{Alpha: 1})
	canvas.Clip(Rect{X: 30, Y: 80, Width: 100, Height: 40})
	canvas.Hit(Item(2), popup)
	canvas.PushOverlayClip(Rect{X: 35, Y: 90, Width: 50, Height: 30})
	canvas.Hit(Item(3), popup)
	canvas.PopOverlayClip()
	canvas.Hit(Item(4), popup)
	canvas.Unclip()
	canvas.Hit(Item(5), popup) // the portal's viewport cannot be popped by Unclip
	canvas.PopOverlayClip()
	canvas.Hit(Item(6), popup)
	canvas.PopLayer()
	if hits := canvas.Hits(); len(hits) != 6 || hits[0].Bounds != popup ||
		hits[1].Bounds != (Rect{X: 30, Y: 80, Width: 100, Height: 40}) ||
		hits[2].Bounds != (Rect{X: 35, Y: 90, Width: 50, Height: 30}) ||
		hits[3].Bounds != hits[1].Bounds || hits[4].Bounds != popup ||
		hits[5].Bounds != (Rect{X: 30, Y: 70, Width: 140, Height: 30}) {
		t.Fatalf("popup and restored scroll hits = %+v", hits)
	}
	if r := canvas.Rectangles()[0]; !r.HasClip || r.ClipOf != page || r.Layer != 4 {
		t.Fatalf("popup paint inherited body clip: %+v", r)
	}
	if clips := canvas.Clips(); len(clips) != 1 || clips[0].Bounds != body {
		t.Fatalf("scroll owner lost its clip: %+v", clips)
	}
	canvas.PushOverlayClip(page)
	canvas.Reset()
	canvas.Hit(Item(7), popup)
	if canvas.Hits()[0].Bounds != popup || len(canvas.overlayClips) != 0 || len(canvas.Clips()) != 0 {
		t.Fatal("Reset retained an overlay clip")
	}
}

func TestTypedHitCapturesSemanticStateAndFocusScope(t *testing.T) {
	var canvas Canvas
	canvas.PushFocusScope(Item(42))
	canvas.HitWithOptions(Item(7), Rect{Width: 80, Height: 24}, "General", HitOptions{
		Role: RoleTab, Value: "general", Hint: "Settings section",
		Selected: true, Expanded: true, HideNativeOverlays: true,
	})
	canvas.PopFocusScope()
	canvas.TrapFocus(Item(42))
	canvas.SetEscapeTarget(Item(9))
	canvas.SetInitialFocus(Item(7))

	if len(canvas.Hits()) != 1 {
		t.Fatalf("hits = %+v", canvas.Hits())
	}
	hit := canvas.Hits()[0]
	if hit.Scope != Item(42) || hit.Role != RoleTab || hit.Value != "general" || !hit.Selected || !hit.Expanded || !hit.Focusable || !hit.HideNativeOverlays {
		t.Fatalf("typed hit = %+v", hit)
	}
	if canvas.TrappedFocusScope() != Item(42) || canvas.EscapeTarget() != Item(9) || canvas.InitialFocus() != Item(7) {
		t.Fatalf("scope = %d, escape = %d, initial = %d", canvas.TrappedFocusScope(), canvas.EscapeTarget(), canvas.InitialFocus())
	}

	canvas.Reset()
	if !canvas.TrappedFocusScope().IsZero() || !canvas.EscapeTarget().IsZero() || !canvas.InitialFocus().IsZero() || len(canvas.focusScopes) != 0 {
		t.Fatal("reset retained overlay interaction state")
	}
}

func TestOverlayClaimsRespectLayerBeforeScopeDepth(t *testing.T) {
	var canvas Canvas

	// Higher layer declared before lower layer: higher layer wins.
	canvas.PushLayer(30)
	canvas.PushFocusScope(Item(1))
	canvas.TrapFocus(Item(1))
	canvas.SetInitialFocus(Item(11))
	canvas.SetEscapeTarget(Item(21))
	canvas.PopFocusScope()
	canvas.PopLayer()

	canvas.PushLayer(15)
	canvas.PushFocusScope(Item(2))
	canvas.TrapFocus(Item(2))
	canvas.SetInitialFocus(Item(12))
	canvas.SetEscapeTarget(Item(22))
	canvas.PopFocusScope()
	canvas.PopLayer()

	if canvas.TrappedFocusScope() != Item(1) || canvas.InitialFocus() != Item(11) || canvas.EscapeTarget() != Item(21) {
		t.Fatalf("reverse layers: trap=%v initial=%v escape=%v, want 1/11/21",
			canvas.TrappedFocusScope(), canvas.InitialFocus(), canvas.EscapeTarget())
	}

	// Deeper focus scope on a lower layer must not steal claims from a higher layer.
	canvas.PushLayer(16)
	canvas.PushFocusScope(Item(100))
	canvas.PushFocusScope(Item(101))
	canvas.TrapFocus(Item(101))
	canvas.SetInitialFocus(Item(111))
	canvas.SetEscapeTarget(Item(121))
	canvas.PopFocusScope()
	canvas.PopFocusScope()
	canvas.PopLayer()

	if canvas.TrappedFocusScope() != Item(1) || canvas.InitialFocus() != Item(11) || canvas.EscapeTarget() != Item(21) {
		t.Fatalf("lower-layer deeper scope stole claims: trap=%v initial=%v escape=%v, want 1/11/21",
			canvas.TrappedFocusScope(), canvas.InitialFocus(), canvas.EscapeTarget())
	}

	// Equal layer, equal depth: later-declared overlay wins.
	canvas.PushLayer(30)
	canvas.PushFocusScope(Item(3))
	canvas.TrapFocus(Item(3))
	canvas.SetInitialFocus(Item(13))
	canvas.SetEscapeTarget(Item(23))
	canvas.PopFocusScope()
	canvas.PopLayer()

	if canvas.TrappedFocusScope() != Item(3) || canvas.InitialFocus() != Item(13) || canvas.EscapeTarget() != Item(23) {
		t.Fatalf("equal layer: trap=%v initial=%v escape=%v, want 3/13/23",
			canvas.TrappedFocusScope(), canvas.InitialFocus(), canvas.EscapeTarget())
	}

	// Higher layer declared after a deeper lower-layer claim wins.
	canvas.Reset()
	canvas.PushLayer(16)
	canvas.PushFocusScope(Item(200))
	canvas.PushFocusScope(Item(201))
	canvas.TrapFocus(Item(201))
	canvas.SetInitialFocus(Item(211))
	canvas.SetEscapeTarget(Item(221))
	canvas.PopFocusScope()
	canvas.PopFocusScope()
	canvas.PopLayer()

	canvas.PushLayer(30)
	canvas.PushFocusScope(Item(202))
	canvas.TrapFocus(Item(202))
	canvas.SetInitialFocus(Item(212))
	canvas.SetEscapeTarget(Item(222))
	canvas.PopFocusScope()
	canvas.PopLayer()

	if canvas.TrappedFocusScope() != Item(202) || canvas.InitialFocus() != Item(212) || canvas.EscapeTarget() != Item(222) {
		t.Fatalf("higher layer after deeper lower layer: trap=%v initial=%v escape=%v, want 202/212/222",
			canvas.TrappedFocusScope(), canvas.InitialFocus(), canvas.EscapeTarget())
	}

	// Same layer: deeper focus scope beats shallower scope even when outer ends later.
	canvas.Reset()
	canvas.PushLayer(15)
	canvas.PushFocusScope(Item(300))
	canvas.PushFocusScope(Item(301))
	canvas.TrapFocus(Item(301))
	canvas.SetInitialFocus(Item(311))
	canvas.SetEscapeTarget(Item(321))
	canvas.PopFocusScope()
	canvas.TrapFocus(Item(300))
	canvas.SetInitialFocus(Item(310))
	canvas.SetEscapeTarget(Item(320))
	canvas.PopFocusScope()
	canvas.PopLayer()

	if canvas.TrappedFocusScope() != Item(301) || canvas.InitialFocus() != Item(311) || canvas.EscapeTarget() != Item(321) {
		t.Fatalf("same-layer deeper scope: trap=%v initial=%v escape=%v, want 301/311/321",
			canvas.TrappedFocusScope(), canvas.InitialFocus(), canvas.EscapeTarget())
	}
}

func TestKeepFocusRoutingPreservesOverlayLayer(t *testing.T) {
	var canvas Canvas

	canvas.PushLayer(30)
	canvas.PushFocusScope(Item(1))
	canvas.TrapFocus(Item(1))
	canvas.SetInitialFocus(Item(11))
	canvas.SetEscapeTarget(Item(21))
	canvas.PopFocusScope()
	canvas.PopLayer()

	canvas.Reset()
	canvas.KeepFocusRouting()

	// A lower-layer claim after replay (even at a deeper scope) must not overwrite the replayed higher-layer claim.
	canvas.PushLayer(15)
	canvas.PushFocusScope(Item(2))
	canvas.TrapFocus(Item(2))
	canvas.SetInitialFocus(Item(12))
	canvas.SetEscapeTarget(Item(22))
	canvas.PopFocusScope()
	canvas.PopLayer()

	canvas.PushLayer(16)
	canvas.PushFocusScope(Item(4))
	canvas.PushFocusScope(Item(5))
	canvas.TrapFocus(Item(5))
	canvas.SetInitialFocus(Item(15))
	canvas.SetEscapeTarget(Item(25))
	canvas.PopFocusScope()
	canvas.PopFocusScope()
	canvas.PopLayer()

	if canvas.TrappedFocusScope() != Item(1) || canvas.InitialFocus() != Item(11) || canvas.EscapeTarget() != Item(21) {
		t.Fatalf("after KeepFocusRouting + lower layer: trap=%v initial=%v escape=%v, want 1/11/21",
			canvas.TrappedFocusScope(), canvas.InitialFocus(), canvas.EscapeTarget())
	}

	// An equal-layer claim after replay still wins by painting order.
	canvas.PushLayer(30)
	canvas.PushFocusScope(Item(3))
	canvas.TrapFocus(Item(3))
	canvas.SetInitialFocus(Item(13))
	canvas.SetEscapeTarget(Item(23))
	canvas.PopFocusScope()
	canvas.PopLayer()

	if canvas.TrappedFocusScope() != Item(3) || canvas.InitialFocus() != Item(13) || canvas.EscapeTarget() != Item(23) {
		t.Fatalf("after KeepFocusRouting + equal layer: trap=%v initial=%v escape=%v, want 3/13/23",
			canvas.TrappedFocusScope(), canvas.InitialFocus(), canvas.EscapeTarget())
	}
}

func TestTypedHitsAreFocusableByDefaultWithExplicitOptOut(t *testing.T) {
	var canvas Canvas
	canvas.HitWithOptions(Item(1), Rect{Width: 20, Height: 20}, "Link", HitOptions{Role: RoleLink})
	canvas.HitWithOptions(Item(2), Rect{X: 30, Width: 20, Height: 20}, "Disabled", HitOptions{Role: RoleButton, Disabled: true})
	canvas.HitWithOptions(Item(3), Rect{X: 60, Width: 20, Height: 20}, "Backdrop", HitOptions{Role: RoleButton, SkipFocus: true})

	hits := canvas.Hits()
	if !hits[0].Focusable || hits[1].Focusable || hits[2].Focusable {
		t.Fatalf("focus defaults = %+v", hits)
	}
}

func TestSecureHitNeverCarriesItsValue(t *testing.T) {
	var canvas Canvas
	canvas.HitWithOptions(Item(1), Rect{Width: 100, Height: 20}, "Password", HitOptions{
		Role: RoleTextField, Value: "hunter2", Secure: true,
	})
	canvas.HitWithOptions(Item(2), Rect{Y: 30, Width: 100, Height: 20}, "Name", HitOptions{
		Role: RoleTextField, Value: "alice",
	})
	secure, plain := canvas.Hits()[0], canvas.Hits()[1]
	if !secure.Secure || secure.Value != "" {
		t.Fatalf("secure hit = %+v, want Secure with no value", secure)
	}
	if plain.Secure || plain.Value != "alice" {
		t.Fatalf("plain hit = %+v", plain)
	}
}

// An icon keeps the weight it was drawn with at every display scale. A 16 point
// Lucide icon draws a 1.33 point stroke; rounding that to whole device pixels gave
// 1 point at 100% and 1.5 at 200%, so the same toolbar read a third fainter on a 1x
// display. A stroke rounds up to half a device pixel: never thinner than drawn, and
// no more than a fifth bolder.
func TestIconStrokeKeepsItsDrawnWeightAtEveryScale(t *testing.T) {
	icon := Icon{ViewBox: 24, Stroke: 2, Cap: CapRound, Join: JoinRound, Commands: []PathCommand{MoveTo(4, 12), LineTo(20, 12)}}
	const drawn = 2 * 16.0 / 24
	for _, scale := range []float32{1, 1.25, 1.5, 1.75, 2, 3} {
		var canvas Canvas
		canvas.SetPixelScale(scale)
		canvas.DrawIcon(icon, Rect{X: 3.2, Y: 7.1, Width: 16, Height: 16}, Color{Alpha: 1})
		triangles := canvas.Triangles()
		if len(triangles) == 0 {
			t.Fatalf("scale %v drew nothing", scale)
		}
		low, high := float32(1e9), float32(-1e9)
		for _, triangle := range triangles {
			for _, point := range triangle.Points {
				low, high = min(low, point.Y), max(high, point.Y)
			}
		}
		if weight := high - low; weight < drawn*0.99 || weight > drawn*1.21 {
			t.Errorf("scale %v: a %v point stroke renders %v point", scale, drawn, weight)
		}
	}
}

// The tessellation of an icon is cached per scale: one painted for 2x does not serve
// 1.5x with strokes rounded for the other.
func TestIconCacheDoesNotCrossPixelScales(t *testing.T) {
	icon := Icon{ViewBox: 24, Stroke: 2, Cap: CapRound, Join: JoinRound, Commands: []PathCommand{MoveTo(4, 12), LineTo(20, 12)}}
	var canvas Canvas
	span := func(scale float32) float32 {
		canvas.Reset()
		canvas.SetPixelScale(scale)
		canvas.DrawIcon(icon, Rect{Width: 16, Height: 16}, Color{Alpha: 1})
		low, high := float32(1e9), float32(-1e9)
		for _, triangle := range canvas.Triangles() {
			for _, point := range triangle.Points {
				low, high = min(low, point.Y), max(high, point.Y)
			}
		}
		return (high - low) * scale
	}
	if got := span(2); got < 2.99 || got > 3.01 {
		t.Fatalf("2x stroke spans %v device pixels, want 3", got)
	}
	if got := span(1.5); got < 1.99 || got > 2.01 {
		t.Fatalf("1.5x stroke spans %v device pixels after a 2x paint, want 2", got)
	}
}

func near(a, b float32) bool { return a-b < 1e-4 && b-a < 1e-4 }

// onGrid reports whether a logical coordinate is a whole number of device pixels at scale.
func onGrid(value, scale float32) bool {
	device := value * scale
	return near(device, float32(math.Round(float64(device))))
}

// A border is a whole number of device pixels, the same on all four sides, and its outer edge is on
// the pixel grid: 1 point at 150% is one pixel, not a pixel and a half blurred over two.
func TestBorderIsWholeDevicePixelsOnAllSides(t *testing.T) {
	for _, test := range []struct {
		scale, width float32
		pixels       float32 // the border's thickness in device pixels
	}{
		{1.5, 1, 1}, {1.25, 1, 1}, {1.75, 1, 1}, {2, 1, 2}, {1.5, 2, 3}, {1, 1, 1},
	} {
		var canvas Canvas
		canvas.SetPixelScale(test.scale)
		canvas.RoundedBorder(Rect{X: 10.4, Y: 20.2, Width: 100.3, Height: 40.6}, 6, test.width, Color{Alpha: 1}, Color{Red: 1, Alpha: 1})
		rectangles := canvas.Rectangles()
		if len(rectangles) != 2 {
			t.Fatalf("scale %v: %d rectangles", test.scale, len(rectangles))
		}
		outer, inner := rectangles[0].Bounds, rectangles[1].Bounds
		for _, edge := range []float32{outer.X, outer.Y, outer.X + outer.Width, outer.Y + outer.Height} {
			if !onGrid(edge, test.scale) {
				t.Errorf("scale %v: outer edge %v is between device pixels", test.scale, edge)
			}
		}
		sides := [4]float32{inner.X - outer.X, inner.Y - outer.Y, outer.X + outer.Width - inner.X - inner.Width, outer.Y + outer.Height - inner.Y - inner.Height}
		for _, side := range sides {
			if !near(side*test.scale, test.pixels) {
				t.Errorf("scale %v width %v: border sides %v device pixels, want %v on all four", test.scale, test.width, sides, test.pixels)
				break
			}
		}
	}
}

// A line a point thick is as thick at one position as at the next: rounding both of its edges made it
// one pixel here and two there.
func TestHairlineKeepsItsThicknessAtAnyPosition(t *testing.T) {
	const scale = 1.5
	var canvas Canvas
	canvas.SetPixelScale(scale)
	for step := range 20 {
		canvas.Fill(Rect{X: 5, Y: 10 + float32(step)*0.1, Width: 100, Height: 1}, Color{Alpha: 1})
	}
	for index, rectangle := range canvas.Rectangles() {
		if !near(rectangle.Bounds.Height*scale, 1) || !onGrid(rectangle.Bounds.Y, scale) {
			t.Fatalf("line %d is %v device pixels thick at y %v", index, rectangle.Bounds.Height*scale, rectangle.Bounds.Y)
		}
	}
}

// Rectangles that meet at a logical edge meet at a device edge, so a row of panels has no
// seam of the background between them and no pixel painted twice.
func TestNeighbouringRectanglesShareTheirSnappedEdge(t *testing.T) {
	for _, scale := range []float32{1.25, 1.5, 1.75} {
		var canvas Canvas
		canvas.SetPixelScale(scale)
		x := float32(3.3)
		for _, width := range []float32{33.3, 7.7, 101.1, 14.9, 5.5} {
			canvas.Fill(Rect{X: x, Y: 0, Width: width, Height: 20}, Color{Alpha: 1})
			x += width
		}
		rectangles := canvas.Rectangles()
		for index := 1; index < len(rectangles); index++ {
			previous, current := rectangles[index-1].Bounds, rectangles[index].Bounds
			if !near(previous.X+previous.Width, current.X) {
				t.Errorf("scale %v: rectangle %d ends at %v but the next starts at %v", scale, index-1, previous.X+previous.Width, current.X)
			}
		}
	}
}

// A canvas nobody told the scale keeps the exact geometry it was given.
func TestRectanglesAreExactWithoutAPixelScale(t *testing.T) {
	var canvas Canvas
	bounds := Rect{X: 10.4, Y: 20.2, Width: 100.3, Height: 40.6}
	canvas.Fill(bounds, Color{Alpha: 1})
	canvas.Border(bounds, 1, Color{Alpha: 1}, Color{Alpha: 1})
	rectangles := canvas.Rectangles()
	if rectangles[0].Bounds != bounds || rectangles[1].Bounds != bounds || rectangles[2].Bounds != (Rect{X: 11.4, Y: 21.2, Width: 98.3, Height: 38.6}) {
		t.Fatalf("rectangles = %+v", rectangles)
	}
}

// A circle stays a circle: its width and height are rounded to the same number of pixels, not
// each by the rounding of its own two edges.
func TestSnappedCircleStaysSquare(t *testing.T) {
	for _, scale := range []float32{1.25, 1.5, 1.75} {
		for step := range 12 {
			var canvas Canvas
			canvas.SetPixelScale(scale)
			canvas.Rounded(Rect{X: 3.3 + float32(step)*0.37, Y: 2.9 + float32(step)*0.21, Width: 14, Height: 14}, 7, Color{Alpha: 1})
			bounds := canvas.Rectangles()[0].Bounds
			if !near(bounds.Width, bounds.Height) {
				t.Fatalf("scale %v step %d: a 14 point circle is %v by %v", scale, step, bounds.Width, bounds.Height)
			}
		}
	}
}

func TestElevateCastsOneOrTwoShadowLayersInTheCurrentLayerAndClip(t *testing.T) {
	var canvas Canvas
	canvas.PushLayer(3)
	canvas.Clip(Rect{Width: 50, Height: 50})
	canvas.Elevate(Rect{X: 10, Y: 10, Width: 20, Height: 20}, 4, ShadowXS)
	canvas.Elevate(Rect{X: 10, Y: 10, Width: 20, Height: 20}, 4, ShadowMD)
	shadows := canvas.Shadows()
	if len(shadows) != 3 {
		t.Fatalf("got %d shadows, want 1 layer of ShadowXS and 2 of ShadowMD", len(shadows))
	}
	for _, shadow := range shadows {
		if shadow.Style.Blur <= 0 || shadow.Layer != 3 || !shadow.HasClip || shadow.Radius != 4 {
			t.Fatalf("shadow layer = %+v", shadow)
		}
		if shadow.Color.Red != 0 || shadow.Color.Alpha <= 0 || shadow.Color.Alpha > 0.2 {
			t.Fatalf("shadow color = %+v, want faint black", shadow.Color)
		}
	}
	if extent := shadows[2].Style.Extent(); extent < shadows[2].Style.Blur {
		t.Fatalf("extent %v is smaller than the blur %v", extent, shadows[2].Style.Blur)
	}
	if len(canvas.Rectangles()) != 0 {
		t.Fatal("a shadow is not a rectangle")
	}
}

func TestShadowsThatPaintNothingAreNotRecorded(t *testing.T) {
	var canvas Canvas
	canvas.Elevate(Rect{Width: 20, Height: 20}, 4, ShadowNone)
	canvas.Elevate(Rect{Width: 20, Height: 20}, 4, ShadowLevel(200))
	canvas.Shadow(Rect{Width: 20, Height: 20}, 4, ShadowStyle{OffsetY: 2}, Color{Alpha: 1})
	canvas.Shadow(Rect{Width: 20, Height: 20}, 4, ShadowStyle{Blur: 4}, Color{})
	canvas.Shadow(Rect{Width: 0, Height: 20}, 4, ShadowStyle{Blur: 4}, Color{Alpha: 1})
	if got := len(canvas.Shadows()); got != 0 {
		t.Fatalf("recorded %d shadows that paint nothing", got)
	}
}

// A shadow remembers how many rectangles and triangles came before it, which is
// what puts it back between them in paint order.
func TestShadowsRecordWhereTheyWerePainted(t *testing.T) {
	var canvas Canvas
	canvas.Fill(Rect{Width: 10, Height: 10}, Color{Alpha: 1})
	canvas.Shadow(Rect{Width: 10, Height: 10}, 0, ShadowStyle{Blur: 3}, Color{Alpha: 0.1})
	canvas.Fill(Rect{Width: 10, Height: 10}, Color{Alpha: 1})
	canvas.Fill(Rect{Width: 10, Height: 10}, Color{Alpha: 1})
	canvas.Shadow(Rect{Width: 10, Height: 10}, 0, ShadowStyle{Blur: 3}, Color{Alpha: 0.1})
	got := canvas.Shadows()
	rectangles := canvas.Rectangles()
	if len(got) != 2 || got[0].Order < rectangles[0].Order || got[0].Order > rectangles[1].Order || got[1].Order < rectangles[2].Order {
		t.Fatalf("shadows = %+v, want each between the rectangles it was painted among", got)
	}
	canvas.Reset()
	if len(canvas.Shadows()) != 0 {
		t.Fatal("Reset kept the shadows")
	}
}

func TestMoveRegionIsInertAndAllocatesNothingOnceWarm(t *testing.T) {
	var canvas Canvas
	canvas.MoveRegion(Rect{Width: 100, Height: 30})
	hits := canvas.Hits()
	if len(hits) != 1 || !hits[0].MovesWindow || !hits[0].ID.IsZero() || hits[0].Focusable || hits[0].Bounds != (Rect{Width: 100, Height: 30}) {
		t.Fatalf("hits = %+v, want one inert move region", hits)
	}
	canvas.MoveRegion(Rect{})
	if len(canvas.Hits()) != 1 {
		t.Fatal("an empty region was declared")
	}
	allocations := testing.AllocsPerRun(100, func() {
		canvas.Reset()
		canvas.MoveRegion(Rect{Width: 100, Height: 30})
	})
	if allocations != 0 {
		t.Fatalf("MoveRegion allocates %v times per frame", allocations)
	}
}

func TestTrimReleasesSpikeCapacityAndKeepsContent(t *testing.T) {
	var canvas Canvas
	for i := 0; i < 20000; i++ {
		canvas.Hit(Item(i+1), Rect{X: float32(i % 100), Y: float32(i / 100), Width: 1, Height: 1})
	}
	canvas.Reset()
	canvas.Fill(Rect{Width: 10, Height: 10}, Color{Red: 1, Alpha: 1})
	canvas.Hit(Item(1), Rect{Width: 10, Height: 10})
	canvas.Trim()
	if cap(canvas.hits) > 4096 {
		t.Fatalf("hits capacity after Trim = %d, want the spike released", cap(canvas.hits))
	}
	if len(canvas.Rectangles()) != 1 || len(canvas.Hits()) != 1 {
		t.Fatalf("Trim changed the content: %d rectangles, %d hits", len(canvas.Rectangles()), len(canvas.Hits()))
	}
}

func TestCanvasHoverCrossedReportsOnlyMovesBetweenHits(t *testing.T) {
	var canvas Canvas
	if canvas.HoverCrossed() {
		t.Fatal("a canvas the pointer never entered crossed")
	}
	canvas.Reset()
	canvas.SetInteraction(Item(1), ID{}, ID{}, false)
	if !canvas.HoverCrossed() {
		t.Fatal("the pointer reaching a hit was not a crossing")
	}
	canvas.Reset()
	canvas.SetInteraction(Item(1), ID{}, ID{}, false)
	if canvas.HoverCrossed() {
		t.Fatal("a resting pointer crossed again")
	}
	canvas.Reset()
	canvas.SetInteraction(Item(2), ID{}, ID{}, false)
	if !canvas.HoverCrossed() {
		t.Fatal("the pointer moving onto another hit was not a crossing")
	}
}

func TestSnapBorderWidthAndEdgeMatchCanvasSnapping(t *testing.T) {
	var unscaled Canvas
	if unscaled.SnapScale() != 0 || unscaled.BorderWidth(1) != 1 || SnapEdge(10.3, 0) != 10.3 || SnapBorderWidth(1, 0) != 1 || SnapBorderWidth(0, 1.5) != 0 {
		t.Fatalf("unscaled answers changed: scale=%v border=%v", unscaled.SnapScale(), unscaled.BorderWidth(1))
	}
	for _, scale := range []float32{1, 1.25, 1.5, 1.75, 2, 2.5} {
		var canvas Canvas
		canvas.SetPixelScale(scale)
		if canvas.SnapScale() != scale {
			t.Fatalf("SnapScale = %v, want %v", canvas.SnapScale(), scale)
		}
		canvas.Fill(Rect{X: 10.4, Y: 20, Width: 1, Height: 30}, Color{Alpha: 1})
		got := canvas.Rectangles()[0].Bounds
		if got.X != SnapEdge(10.4, scale) || got.Width != canvas.BorderWidth(1) || got.Width != SnapBorderWidth(1, scale) {
			t.Fatalf("scale %v: Fill hairline %+v != SnapEdge %v / BorderWidth %v", scale, got, SnapEdge(10.4, scale), canvas.BorderWidth(1))
		}
	}
}

func TestAControlPastTwoNestedScrollsAloneStaysAStop(t *testing.T) {
	var canvas Canvas
	canvas.ClipScroll(Rect{Width: 100, Height: 100}, 0)
	canvas.ClipScroll(Rect{Y: 300, Width: 100, Height: 50}, 0)
	canvas.HitWithLabel(Item(1), Rect{X: 10, Y: 400, Width: 50, Height: 20}, "Past both")
	canvas.Unclip()
	canvas.Unclip()
	hits := canvas.Hits()
	if len(hits) != 1 || !hits[0].Offscreen {
		t.Fatalf("hits = %+v, want the offscreen stop kept as before", hits)
	}
}

func TestAPanelAroundOneScrollIsTheOnlyAllowance(t *testing.T) {
	cases := []struct {
		name  string
		panel float32
		draw  func(*Canvas)
		want  []Rect
	}{
		{"a scroll inside the one that missed", 100, func(canvas *Canvas) {
			canvas.ClipScroll(Rect{Y: 105, Width: 100, Height: 40}, 0)
			canvas.HitWithLabel(Item(1), Rect{X: 10, Y: 110, Width: 20, Height: 20}, "Nested")
			canvas.Unclip()
		}, nil},
		{"rows that show none of it together", 100, func(canvas *Canvas) {
			canvas.Clip(Rect{Y: 105, Width: 100, Height: 5})
			canvas.Clip(Rect{Y: 115, Width: 100, Height: 5})
			canvas.HitWithLabel(Item(1), Rect{X: 10, Y: 105, Width: 20, Height: 15}, "Hidden")
			canvas.Unclip()
			canvas.Unclip()
		}, nil},
		{"beside a list that only moves up and down", 100, func(canvas *Canvas) {
			canvas.HitWithLabel(Item(1), Rect{X: 120, Y: 10, Width: 20, Height: 20}, "Beside")
		}, nil},
		{"with no height", 100, func(canvas *Canvas) {
			canvas.HitWithLabel(Item(1), Rect{X: 10, Y: 20, Width: 20}, "Flat")
		}, nil},
		{"a row showing it beside a narrow panel", 40, func(canvas *Canvas) {
			canvas.Clip(Rect{X: 50, Y: 99, Width: 50, Height: 50})
			canvas.HitWithLabel(Item(1), Rect{X: 10, Y: 110, Width: 60, Height: 10}, "Row")
			canvas.Unclip()
		}, nil},
		{"a row ending where a panel starts", -50.3, func(canvas *Canvas) {
			canvas.Clip(Rect{Y: 110, Width: 50.3, Height: 20})
			canvas.HitWithLabel(Item(1), Rect{X: 8.4, Y: 110, Width: 60, Height: 20}, "Edge")
			canvas.Unclip()
		}, nil},
		{"rows that meet at an edge", 100, func(canvas *Canvas) {
			canvas.Clip(Rect{Y: 110, Width: 50.3, Height: 20})
			canvas.Clip(Rect{X: 50.3, Y: 110, Width: 40, Height: 20})
			canvas.HitWithLabel(Item(1), Rect{X: 8.4, Y: 110, Width: 60, Height: 20}, "Between")
			canvas.Unclip()
			canvas.Unclip()
		}, nil},
		{"a row clip off to one side", 100, func(canvas *Canvas) {
			canvas.Clip(Rect{X: 50, Y: 99, Width: 50, Height: 50})
			canvas.HitWithLabel(Item(1), Rect{X: 10, Y: 110, Width: 60, Height: 10}, "Row")
			canvas.Unclip()
		}, []Rect{{X: 10, Y: 100}}},
	}
	for _, test := range cases {
		var canvas Canvas
		panel := Rect{Width: test.panel, Height: 100}
		if test.panel < 0 { // a panel of 40 starting at -panel
			panel = Rect{X: -test.panel, Width: 40, Height: 100}
		}
		canvas.Clip(panel)
		canvas.ClipScroll(Rect{Width: 100, Height: 100}, 0)
		test.draw(&canvas)
		canvas.Unclip()
		canvas.Unclip()
		hits := canvas.Hits()
		if len(hits) != len(test.want) {
			t.Fatalf("%s: hits = %+v, want %v", test.name, hits, test.want)
		}
		for index, hit := range hits {
			if !hit.Offscreen || hit.Bounds != test.want[index] {
				t.Fatalf("%s: hit = %+v, want an offscreen stop at %v", test.name, hit, test.want[index])
			}
		}
	}
}

func TestAListThePanelsHideKeepsNoStop(t *testing.T) {
	var canvas Canvas
	canvas.Clip(Rect{Y: 8.4, Width: 100, Height: 100})
	canvas.Clip(Rect{Y: 50.3, Width: 100, Height: 50})
	canvas.ClipScroll(Rect{Width: 100, Height: 50.3}, 0)
	canvas.HitWithLabel(Item(1), Rect{X: 10, Y: 110, Width: 20, Height: 20}, "Hidden list")
	canvas.Unclip()
	canvas.Unclip()
	canvas.Unclip()
	if hits := canvas.Hits(); len(hits) != 0 {
		t.Fatalf("hits = %+v, want none in a list out of sight", hits)
	}
}

func TestAStopPastAPanelSitsOnTheListsEdge(t *testing.T) {
	var canvas Canvas
	canvas.Clip(Rect{Width: 100, Height: 80})
	canvas.ClipScroll(Rect{Y: 8.1, Width: 100, Height: 42.7}, 0)
	canvas.HitWithLabel(Item(1), Rect{X: 10, Y: 75, Width: 20, Height: 20}, "Below")
	canvas.Unclip()
	canvas.Unclip()
	hits := canvas.Hits()
	if len(hits) != 1 || hits[0].Bounds != (Rect{X: 10, Y: float32(8.1) + float32(42.7)}) {
		t.Fatalf("hits = %+v, want a stop at the list's edge", hits)
	}
}

func TestAPanelCuttingIntoTheListKeepsNoStop(t *testing.T) {
	var canvas Canvas
	canvas.Clip(Rect{Width: 100, Height: 80})
	canvas.ClipScroll(Rect{Width: 100, Height: 100}, 0)
	canvas.HitWithLabel(Item(1), Rect{X: 10, Y: 100, Width: 20, Height: 20}, "Below")
	canvas.Unclip()
	canvas.Unclip()
	if hits := canvas.Hits(); len(hits) != 0 {
		t.Fatalf("hits = %+v, want none: Tab would bring it only under the panel", hits)
	}
}

func TestAListWithNoRoomOrATallControlKeepsNoStop(t *testing.T) {
	var canvas Canvas
	canvas.Clip(Rect{Width: 100, Height: 100})
	canvas.ClipScroll(Rect{Y: 50, Width: 100}, 0)
	canvas.HitWithLabel(Item(1), Rect{X: 10, Y: 120, Width: 20, Height: 20}, "No room")
	canvas.Unclip()
	canvas.Unclip()
	canvas.Clip(Rect{Width: 100, Height: 20})
	canvas.ClipScroll(Rect{Width: 100, Height: 20}, 0)
	canvas.Clip(Rect{Y: 48, Width: 100, Height: 12})
	canvas.HitWithLabel(Item(2), Rect{X: 10, Y: 24, Width: 20, Height: 36}, "Taller than the list")
	canvas.Unclip()
	canvas.Unclip()
	canvas.Unclip()
	if hits := canvas.Hits(); len(hits) != 0 {
		t.Fatalf("hits = %+v, want none", hits)
	}
}

func TestAControlAsTallAsTheListKeepsItsStop(t *testing.T) {
	var canvas Canvas
	canvas.Clip(Rect{Width: 120, Height: 40})
	canvas.ClipScroll(Rect{X: 10, Y: 8.1, Width: 100, Height: 24}, 0)
	canvas.HitWithLabel(Item(1), Rect{X: 20, Y: 48.1, Width: 40, Height: 24}, "Exact")
	canvas.Unclip()
	canvas.Unclip()
	if hits := canvas.Hits(); len(hits) != 1 || !hits[0].Offscreen {
		t.Fatalf("hits = %+v, want an offscreen stop", hits)
	}
}

func TestButtonHitsMatchFullOptions(t *testing.T) {
	var basic, full Canvas
	for _, c := range []*Canvas{&basic, &full} {
		c.PushFocusScope(Item(99))
		c.PushLayer(7)
	}
	for i := range 3 {
		if i == 1 {
			for _, c := range []*Canvas{&basic, &full} {
				c.Clip(Rect{Width: 8, Height: 8})
			}
		}
		if i == 2 {
			for _, c := range []*Canvas{&basic, &full} {
				c.Unclip()
			}
		}
		for _, id := range []ID{Item(1), {}} {
			r := Rect{X: 3, Y: 2, Width: 10, Height: 10}
			basic.HitWithLabel(id, r, "button")
			full.HitWithOptions(id, r, "button", HitOptions{Role: RoleButton})
			for _, disabled := range []bool{false, true} {
				basic.HitLabel(id, r, "name", disabled)
				if !id.IsZero() {
					full.HitWithOptions(id, r, "name", HitOptions{Role: RoleButton, SkipFocus: true, label: true, Disabled: disabled})
				}
			}
		}
	}
	if !slices.Equal(basic.Hits(), full.Hits()) {
		t.Fatal("button hit semantics changed")
	}
}

func TestClippedButtonMatchesGeneralHit(t *testing.T) {
	id := Item(21)
	for step := range 64 {
		draw := func(fast bool) []Hit {
			c := new(Canvas)
			if step&1 != 0 {
				c.SetInteraction(ID{}, ID{}, id, true)
			}
			c.PushLayer(3)
			c.PushFocusScope(Item(5))
			c.ClipScroll(Rect{X: 1, Y: 3, Width: 70, Height: 48}, 4)
			if step&2 != 0 {
				c.Clip(Rect{X: 5, Y: 7, Width: 38, Height: 40})
			}
			if step&4 != 0 {
				c.PushOverlayClip(Rect{Width: 80, Height: 60})
			}
			r := Rect{X: 8, Y: float32(step/16) * 24, Width: 50, Height: 24}
			label := step&8 != 0
			if fast {
				c.buttonHit(id, r, "Apply", false, label)
			} else {
				c.HitWithOptions(id, r, "Apply", HitOptions{Role: RoleButton, SkipFocus: label, label: label})
			}
			return c.Hits()
		}
		if a, b := draw(true), draw(false); !slices.Equal(a, b) {
			t.Fatalf("case %d: got %+v want %+v", step, a, b)
		}
	}
}

func TestSameLayerScopelessSiblingBeatsEarlierModalWhileNestedChildWinsOverParent(t *testing.T) {
	// 1. Sibling non-modal overlay (no PushFocusScope) painted after a modal
	// overlay on the same layer wins EscapeTarget while the modal keeps TrapFocus.
	var c Canvas
	c.BeginFrame()
	c.PushLayer(15)
	c.PushFocusScope(Item(10))
	c.TrapFocus(Item(10))
	c.SetEscapeTarget(Item(11))
	c.PopFocusScope()
	c.PopLayer()

	c.PushLayer(15)
	c.SetEscapeTarget(Item(21))
	c.PopLayer()
	c.EndFrame()

	if c.TrappedFocusScope() != Item(10) || c.TrappedFocusLayer() != 15 {
		t.Fatalf("trap = %v@%d, want Item(10)@15", c.TrappedFocusScope(), c.TrappedFocusLayer())
	}
	if c.EscapeTarget() != Item(21) {
		t.Fatalf("same-layer later sibling EscapeTarget = %v, want Item(21)", c.EscapeTarget())
	}

	// 2. Nested child popup inside a still-open parent dialog on the same layer
	// keeps both TrapFocus and EscapeTarget when the parent finishes its End.
	c.Reset()
	c.BeginFrame()
	c.PushLayer(15)
	c.PushFocusScope(Item(10))
	c.PushLayer(15)
	c.PushFocusScope(Item(30))
	c.TrapFocus(Item(30))
	c.SetEscapeTarget(Item(31))
	c.PopFocusScope()
	c.PopLayer()
	// Parent dialog End runs after child popped.
	c.TrapFocus(Item(10))
	c.SetEscapeTarget(Item(11))
	c.PopFocusScope()
	c.PopLayer()
	c.EndFrame()

	if c.TrappedFocusScope() != Item(30) || c.EscapeTarget() != Item(31) {
		t.Fatalf("nested child lost claim to enclosing parent: trap=%v esc=%v, want 30/31",
			c.TrappedFocusScope(), c.EscapeTarget())
	}
}
