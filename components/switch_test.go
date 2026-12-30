package components

import (
	"reflect"
	"testing"

	"github.com/vivaui/viva/base"
	"github.com/vivaui/viva/gfx"
)

func TestSwitchDefaultAndSmallGeometry(t *testing.T) {
	theme := gfx.DarkTheme()
	var defaultCanvas, smallCanvas gfx.Canvas
	BeginSwitch(&defaultCanvas, theme, gfx.ID{}, gfx.Rect{}, false).Paint()
	BeginSwitch(&smallCanvas, theme, gfx.ID{}, gfx.Rect{}, false).Small().Paint()
	defaultWidth, defaultHeight := SwitchExtent(theme, false)
	smallWidth, smallHeight := SwitchExtent(theme, true)
	defaultTrack := defaultCanvas.Rectangles()[0].Bounds
	smallTrack := smallCanvas.Rectangles()[0].Bounds
	if defaultTrack.Width != defaultWidth || defaultTrack.Height != defaultHeight {
		t.Fatalf("default switch geometry = %+v, want %vx%v", defaultTrack, defaultWidth, defaultHeight)
	}
	if smallTrack.Width != smallWidth || smallTrack.Height != smallHeight {
		t.Fatalf("small switch geometry = %+v, want %vx%v", smallTrack, smallWidth, smallHeight)
	}
	if !(smallTrack.Height < defaultTrack.Height && smallTrack.Width < defaultTrack.Width) {
		t.Fatalf("a small switch is not smaller: %+v / %+v", smallTrack, defaultTrack)
	}
	thumb, smallThumb := defaultCanvas.Rectangles()[1].Bounds, smallCanvas.Rectangles()[1].Bounds
	if smallThumb.Width >= thumb.Width || thumb.Width >= defaultHeight {
		t.Fatalf("thumb sizes = %v / %v in tracks %v / %v high", thumb.Width, smallThumb.Width, defaultHeight, smallHeight)
	}
}

func TestSwitchCheckedPaintAndTypedState(t *testing.T) {
	theme := gfx.DarkTheme()
	var off, on gfx.Canvas
	BeginSwitch(&off, theme, gfx.Item(1), gfx.Rect{X: 20, Y: 20}, false).Label("Notifications").Paint()
	BeginSwitch(&on, theme, gfx.Item(1), gfx.Rect{X: 20, Y: 20}, true).Label("Notifications").Paint()
	if on.Rectangles()[0].Color != theme.Primary {
		t.Fatalf("checked track = %+v, want Primary", on.Rectangles()[0].Color)
	}
	if on.Rectangles()[1].Bounds.X <= off.Rectangles()[1].Bounds.X {
		t.Fatalf("checked thumb did not move: %+v / %+v", off.Rectangles()[1].Bounds, on.Rectangles()[1].Bounds)
	}
	hit := on.Hits()[0]
	if hit.Role != gfx.RoleSwitch || !hit.Checked || hit.Label != "Notifications" || !hit.Focusable {
		t.Fatalf("typed switch hit = %+v", hit)
	}
	width, height := SwitchHitExtent(theme, false)
	if hit.Bounds.Width != width || hit.Bounds.Height != height {
		t.Fatalf("switch hit bounds = %+v, want %vx%v", hit.Bounds, width, height)
	}
}

// The thumb is white in both themes and the track is a gray that is lighter than the page's
// foreground: a dark theme does not invert the knob.
func TestSwitchThumbIsWhiteAndTrackIsGray(t *testing.T) {
	white := gfx.Color{Red: 1, Green: 1, Blue: 1, Alpha: 1}
	for name, theme := range map[string]gfx.Theme{"light": gfx.LightTheme(), "dark": gfx.DarkTheme()} {
		var canvas gfx.Canvas
		BeginSwitch(&canvas, theme, gfx.ID{}, gfx.Rect{}, false).Paint()
		if got := canvas.Rectangles()[1].Color; got != white {
			t.Fatalf("%s thumb = %+v, want white", name, got)
		}
		track := canvas.Rectangles()[0].Color
		if track == theme.Primary || track == theme.Background {
			t.Fatalf("%s off track = %+v is not a gray apart from the page and the on color", name, track)
		}
	}
}

// A disabled switch is a pale tint of its colors, not a faded copy, and it keeps its semantic hit.
func TestSwitchDisabledIsAPaleTintAndKeepsItsHit(t *testing.T) {
	theme := gfx.DarkTheme()
	var canvas gfx.Canvas
	BeginSwitch(&canvas, theme, gfx.Item(1), gfx.Rect{}, true).Disabled().Paint()
	if len(canvas.Hits()) != 1 || !canvas.Hits()[0].Disabled || canvas.Hits()[0].Focusable || !canvas.Hits()[0].Checked {
		t.Fatalf("disabled switch hit = %+v", canvas.Hits())
	}
	track := canvas.Rectangles()[0].Color
	if track == theme.Primary || track.Alpha != 1 {
		t.Fatalf("disabled track = %+v, want an opaque tint that is not the primary color", track)
	}
}

// The keyboard's ring is two units wide around the track, gray when off, and a preview has no hit.
func TestSwitchFocusRingAndPreviewHasNoHit(t *testing.T) {
	theme := gfx.DarkTheme()
	var focused, preview gfx.Canvas
	focused.SetInteraction(gfx.ID{}, gfx.ID{}, gfx.Item(1), true)
	BeginSwitch(&focused, theme, gfx.Item(1), gfx.Rect{X: 4, Y: 4}, false).Paint()
	BeginSwitch(&preview, theme, gfx.ID{}, gfx.Rect{}, false).Paint()
	width, height := SwitchExtent(theme, false)
	if ring := focused.Rectangles()[0]; ring.Bounds != expand(gfx.Rect{X: 4, Y: 4, Width: width, Height: height}, 2) {
		t.Fatalf("focus ring = %+v", ring)
	}
	if len(preview.Hits()) != 0 {
		t.Fatalf("preview switch declared %d hits", len(preview.Hits()))
	}
}

func TestSwitchRepeatedPaintReusesCanvasStorage(t *testing.T) {
	theme := gfx.DarkTheme()
	var canvas gfx.Canvas
	BeginSwitch(&canvas, theme, gfx.Item(1), gfx.Rect{}, true).Paint()
	allocations := testing.AllocsPerRun(100, func() {
		canvas.Reset()
		BeginSwitch(&canvas, theme, gfx.Item(1), gfx.Rect{}, true).Paint()
	})
	if allocations != 0 {
		t.Fatalf("repeated switch paint allocated %v times", allocations)
	}
}

// The thumb is the same distance from the track's end in both positions: the gap it keeps
// from every edge.
func TestSwitchThumbIsInsetEvenlyAtBothEnds(t *testing.T) {
	theme := gfx.LightTheme()
	var rest gfx.Canvas
	BeginSwitch(&rest, theme, gfx.ID{}, gfx.Rect{X: 10, Y: 10}, false).Paint()
	gap := rest.Rectangles()[1].Bounds.X - rest.Rectangles()[0].Bounds.X
	for _, checked := range []bool{false, true} {
		var canvas gfx.Canvas
		BeginSwitch(&canvas, theme, gfx.ID{}, gfx.Rect{X: 10, Y: 10}, checked).Paint()
		track, thumb := canvas.Rectangles()[0].Bounds, canvas.Rectangles()[1].Bounds
		leading, trailing := thumb.X-track.X, track.X+track.Width-(thumb.X+thumb.Width)
		top, bottom := thumb.Y-track.Y, track.Y+track.Height-(thumb.Y+thumb.Height)
		if (checked && trailing != gap) || (!checked && leading != gap) || top != gap || bottom != gap {
			t.Fatalf("checked=%v: thumb %+v in track %+v is %v from the left and %v from the right, want %v", checked, thumb, track, leading, trailing, gap)
		}
	}
}

func TestSwitchInvalidPaintsTheDangerRing(t *testing.T) {
	theme := gfx.LightTheme()
	var canvas gfx.Canvas
	BeginSwitch(&canvas, theme, gfx.Item(1), gfx.Rect{}, false).Invalid().Paint()
	if canvas.Rectangles()[0].Color != invalidRing(&theme) {
		t.Fatalf("invalid switch rectangles = %+v", canvas.Rectangles())
	}
}

// HitBounds replaces the enlarged target with the caller's enclosing slot, as
// Checkbox.HitBounds does.
func TestSwitchHitBoundsReplacesTheTarget(t *testing.T) {
	theme := gfx.DarkTheme()
	var canvas gfx.Canvas
	slot := gfx.Rect{X: 10, Y: 20, Width: 52, Height: 32}
	BeginSwitch(&canvas, theme, gfx.Item(1), gfx.Rect{X: 20, Y: 27}, false).HitBounds(slot).Paint()
	if got := canvas.Hits()[0].Bounds; got != slot {
		t.Fatalf("switch hit %v, want the slot %v", got, slot)
	}
}

func TestSwitchCursorAppliesToItsHit(t *testing.T) {
	var canvas gfx.Canvas
	BeginSwitch(&canvas, gfx.LightTheme(), gfx.Item(1), gfx.Rect{}, false).Cursor(gfx.PointerCursorHand).Paint()
	if got := canvas.Hits()[0].Cursor; got != gfx.PointerCursorHand {
		t.Fatalf("switch cursor = %v, want the hand pointer", got)
	}
}

// A round switch has the corners of a small control and a square thumb; a line switch is a thin
// line with a thumb that stands out of it.
func TestSwitchTypesChangeTheShape(t *testing.T) {
	theme := gfx.LightTheme()
	var round, line, circle gfx.Canvas
	BeginSwitch(&circle, theme, gfx.ID{}, gfx.Rect{}, false).Paint()
	BeginSwitch(&round, theme, gfx.ID{}, gfx.Rect{}, false).Type(SwitchTypeRound).Paint()
	BeginSwitch(&line, theme, gfx.ID{}, gfx.Rect{}, false).Type(SwitchTypeLine).Paint()
	circleTrack, roundTrack := circle.Rectangles()[0], round.Rectangles()[0]
	if roundTrack.Radius >= circleTrack.Radius || round.Rectangles()[1].Radius >= circle.Rectangles()[1].Radius {
		t.Fatalf("round switch track %v and thumb %v radii are not smaller than the circle's %v and %v",
			roundTrack.Radius, round.Rectangles()[1].Radius, circleTrack.Radius, circle.Rectangles()[1].Radius)
	}
	track, thumb := line.Rectangles()[0].Bounds, line.Rectangles()[1].Bounds
	if track.Height >= thumb.Height || thumb.Y >= track.Y {
		t.Fatalf("line track %+v and thumb %+v: the thumb must stand out of the line", track, thumb)
	}
}

// Text in the track widens it past the kind's minimum, and the text of the state is the one shown.
func TestSwitchTextWidensTheTrackAndFollowsTheState(t *testing.T) {
	theme := gfx.LightTheme()
	var plain, off, on gfx.Canvas
	BeginSwitch(&plain, theme, gfx.ID{}, gfx.Rect{}, false).Paint()
	BeginSwitch(&off, theme, gfx.ID{}, gfx.Rect{}, false).Text("ON", "OFFLINE").Paint()
	BeginSwitch(&on, theme, gfx.ID{}, gfx.Rect{}, true).Text("ON", "OFFLINE").Paint()
	if off.Rectangles()[0].Bounds.Width <= plain.Rectangles()[0].Bounds.Width {
		t.Fatal("the text did not widen the track")
	}
	if len(off.Texts()) != 1 || off.Texts()[0].Value != "OFFLINE" || len(on.Texts()) != 1 || on.Texts()[0].Value != "ON" {
		t.Fatalf("texts shown: off %+v on %+v", off.Texts(), on.Texts())
	}
}

// A loading switch ignores the pointer and the keyboard, and is not announced as disabled.
func TestSwitchLoadingIsBusyButNotDisabled(t *testing.T) {
	var canvas gfx.Canvas
	result := BeginSwitch(&canvas, gfx.LightTheme(), gfx.Item(1), gfx.Rect{}, true).Loading().Paint()
	hit := canvas.Hits()[0]
	if hit.Disabled || !hit.SkipTab || result.Clicked() || len(canvas.Triangles()) == 0 {
		t.Fatalf("loading switch hit = %+v, spinner triangles %d", hit, len(canvas.Triangles()))
	}
}

func TestSwitchContentMatchesBuilder(t *testing.T) {
	theme := gfx.DarkTheme()
	id := gfx.Item(7)
	bounds := gfx.Rect{X: 18, Y: 7, Width: 75, Height: 28}
	target := gfx.Rect{Width: 110, Height: 45}
	for _, kind := range []SwitchType{SwitchTypeCircle, SwitchTypeLine, SwitchTypeRound} {
		for flags := range 64 {
			var direct, fluent gfx.Canvas
			direct.SetInteraction(id, gfx.ID{}, id, true)
			fluent.SetInteraction(id, gfx.ID{}, id, true)
			direct.BeginFrame()
			fluent.BeginFrame()
			checked, loading := flags&1 != 0, flags&2 != 0
			v := base.ControlView{ID: id, Rect: target, Label: "Power", HasHit: true, Exact: true, SwitchKind: kind, SwitchTexts: [2]string{"on", "off"}}
			v.Hit.Cursor = gfx.PointerCursorHand
			build := BeginSwitch(&fluent, theme, id, bounds, checked).Type(kind).Text("on", "off").Label(v.Label).Cursor(v.Hit.Cursor).HitBounds(target)
			if checked {
				v.Flags |= base.FlagChecked
			}
			if loading {
				build = build.Loading()
			}
			if flags&4 != 0 {
				v.Disabled = true
				build = build.Disabled()
			}
			if flags&8 != 0 {
				v.Flags |= base.FlagThemed
				build = build.UnpaintedSurface().ThumbColor(theme.Danger)
			}
			if flags&16 != 0 {
				v.Flags |= base.FlagSmall | base.FlagInvalid
				build = build.Small().Invalid()
			}
			if flags&32 != 0 {
				v.SwitchRecipe = func(th gfx.Theme, state gfx.State, progress float32) SwitchLook {
					look := SwitchRecipe(th, state, progress)
					look.Thumb, look.Track = th.Success, th.Selection
					return look
				}
				build = build.Recipe(v.SwitchRecipe)
			}
			a, b := PaintSwitchContent(&direct, &theme, bounds, &v, loading, theme.Danger), build.Paint()
			direct.EndFrame()
			fluent.EndFrame()
			if a.Thumb != b.Thumb || a.Clicked() != b.Clicked() || !reflect.DeepEqual(direct.Hits(), fluent.Hits()) || !reflect.DeepEqual(direct.Rectangles(), fluent.Rectangles()) || !reflect.DeepEqual(direct.Texts(), fluent.Texts()) || !reflect.DeepEqual(direct.Triangles(), fluent.Triangles()) || !reflect.DeepEqual(direct.Shadows(), fluent.Shadows()) {
				t.Fatalf("switch kind %d flags %d differs from builder", kind, flags)
			}
		}
	}
}
