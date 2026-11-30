package base_test

import (
	"testing"
	"time"

	. "github.com/vivaui/viva/base"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
)

// trackArea is a window 100 by 100 holding a vertical ScrollArea of content 300
// tall, so it has one page and a half of travel: two pages of 100 and a last
// part page that lands the thumb on the pointer.
func trackArea(t *testing.T, content float32) (*wideArea, *gfx.Canvas, *ScrollState, gfx.ID, components.ScrollAreaGeometry) {
	t.Helper()
	p := &wideArea{area: func(b Box) Box { return b.Scrollbars() }, children: func(f *Frame) {
		f.Slot().Width(100).Height(content)
	}}
	canvas := testCanvas()
	p.paint(canvas, gfx.Size{})
	p.paint(canvas, gfx.Size{})
	state := p.View.ScrollState(listID)
	vertical := tree.Sub(listID.Scope(), listID.Name()).At(0)
	geometry := components.BeginScrollArea(nil, gfx.LightTheme(), gfx.Rect{Width: 100, Height: 100}, gfx.Size{Width: 100, Height: content}).
		HoverScrollbars(true).Geometry()
	return p, canvas, state, vertical, geometry
}

// trackFrame paints a frame that delivers no pointer event, as the frames a held
// track press asks for do.
func trackFrame(canvas *gfx.Canvas, p *wideArea) {
	canvas.Reset()
	p.paint(canvas, gfx.Size{})
}

// thumbLimit is the farthest the area may be scrolled with the pointer at x along
// a bar's track while paging towards the end: past it the thumb's end would be
// beyond the pointer.
func thumbLimit(geometry components.ScrollAreaGeometry, pointer float32, vertical bool) float32 {
	if vertical {
		return geometry.VerticalOffsetForThumb(pointer - geometry.VerticalThumb.Height)
	}
	return geometry.HorizontalOffsetForThumb(pointer - geometry.HorizontalThumb.Width)
}

func TestAPressOnTheScrollbarTrackPagesWhileItIsHeld(t *testing.T) {
	p, canvas, state, vertical, geometry := trackArea(t, 300)
	var at time.Duration
	canvas.SetClock(func() time.Duration { return at })
	x := geometry.VerticalTrack.X + 1
	bottom := geometry.VerticalTrack.Y + geometry.VerticalTrack.Height - 1
	limit := thumbLimit(geometry, bottom, true)

	if !p.pointer(canvas, vertical, gfx.PointerDown, x, bottom) {
		t.Fatal("a press on the track was not taken")
	}
	if state.Offset <= 0 || state.Offset > state.Viewport+0.01 {
		t.Fatalf("the press paged to %v, want a move of at most one page (%v)", state.Offset, state.Viewport)
	}

	// The press is held: the area only moves towards the pointer, never passes
	// where the thumb's end meets it, and ends there.
	canvas.SetInteraction(gfx.ID{}, vertical, gfx.ID{}, false)
	last := state.Offset
	for i := 0; i < 6; i++ {
		at += ScrollbarTrackDelay
		trackFrame(canvas, p)
		if state.Offset < last-0.01 || state.Offset > limit+0.01 {
			t.Fatalf("frame %d moved the area from %v to %v, want forward and within %v", i, last, state.Offset, limit)
		}
		last = state.Offset
	}
	if !nearOffset(t, state.Offset, limit) {
		t.Fatalf("the held press stopped at %v, want the thumb's end at the pointer, %v", state.Offset, limit)
	}
}

func TestAHeldTrackPressEndsOnReleaseWithoutPagingAgain(t *testing.T) {
	p, canvas, state, vertical, geometry := trackArea(t, 1000)
	var at time.Duration
	canvas.SetClock(func() time.Duration { return at })
	x := geometry.VerticalTrack.X + 1
	bottom := geometry.VerticalTrack.Y + geometry.VerticalTrack.Height - 1

	p.pointer(canvas, vertical, gfx.PointerDown, x, bottom)
	canvas.SetInteraction(gfx.ID{}, vertical, gfx.ID{}, false)
	// The release arrives after the repeat is due: it must not take one more page.
	at = 10 * ScrollbarTrackDelay
	held := state.Offset
	if !p.pointer(canvas, vertical, gfx.PointerUp, x, bottom) {
		t.Error("the release of a track press was not taken")
	}
	if state.Offset != held {
		t.Errorf("the release paged the area from %v to %v", held, state.Offset)
	}
	canvas.SetInteraction(gfx.ID{}, gfx.ID{}, gfx.ID{}, false)
	at += 10 * ScrollbarTrackDelay
	trackFrame(canvas, p)
	if state.Offset != held {
		t.Errorf("a frame after the release moved the area from %v to %v", held, state.Offset)
	}
	if state.Dragging() {
		t.Error("the area still reports a held bar after the release")
	}
}

func TestAHeldTrackPressRestsOverTheThumbAndResumesWhenThePointerLeavesIt(t *testing.T) {
	p, canvas, state, vertical, geometry := trackArea(t, 300)
	var at time.Duration
	canvas.SetClock(func() time.Duration { return at })
	x := geometry.VerticalTrack.X + 1
	bottom := geometry.VerticalTrack.Y + geometry.VerticalTrack.Height - 1
	top := geometry.VerticalTrack.Y + 1
	limit := thumbLimit(geometry, bottom, true)

	p.pointer(canvas, vertical, gfx.PointerDown, x, bottom)
	canvas.SetInteraction(gfx.ID{}, vertical, gfx.ID{}, false)
	for i := 0; i < 4; i++ {
		at += ScrollbarTrackDelay
		trackFrame(canvas, p)
	}
	if !nearOffset(t, state.Offset, limit) {
		t.Fatalf("the press did not bring the thumb to the pointer: %v, want %v", state.Offset, limit)
	}

	// The thumb is under the pointer: moving within it, and the frames that follow,
	// leave the area where it is.
	at += ScrollbarTrackDelay
	p.pointer(canvas, vertical, gfx.PointerMove, x, bottom-1)
	trackFrame(canvas, p)
	if !nearOffset(t, state.Offset, limit) {
		t.Errorf("a pointer over the thumb moved the area to %v", state.Offset)
	}

	// The pointer goes far up the track while the press is still held: it pages back.
	p.pointer(canvas, vertical, gfx.PointerMove, x, top)
	back := state.Offset
	if back >= limit-0.01 {
		t.Fatalf("a held press whose pointer left the thumb did not resume: offset %v", back)
	}
	for i := 0; i < 4; i++ {
		at += ScrollbarTrackDelay
		trackFrame(canvas, p)
		if state.Offset > back+0.01 {
			t.Fatalf("paging towards the start moved the area forward, %v to %v", back, state.Offset)
		}
		back = state.Offset
	}
	if !nearOffset(t, state.Offset, 0) {
		t.Errorf("the thumb did not reach the pointer at the start: offset %v", state.Offset)
	}

	// And down again: the press is still held, so it pages forwards once more.
	p.pointer(canvas, vertical, gfx.PointerMove, x, bottom)
	if state.Offset <= 0 {
		t.Errorf("the held press did not resume towards the end: offset %v", state.Offset)
	}
}

func TestAHeldTrackPressTurnsAroundWhenThePointerCrossesTheThumb(t *testing.T) {
	p, canvas, state, vertical, geometry := trackArea(t, 1000)
	var at time.Duration
	canvas.SetClock(func() time.Duration { return at })
	x := geometry.VerticalTrack.X + 1
	bottom := geometry.VerticalTrack.Y + geometry.VerticalTrack.Height - 1

	p.pointer(canvas, vertical, gfx.PointerDown, x, bottom)
	canvas.SetInteraction(gfx.ID{}, vertical, gfx.ID{}, false)
	if state.Offset == 0 {
		t.Fatal("the press did not page at all")
	}

	// The pointer moves above the thumb: the paging turns around and the thumb goes
	// back to it.
	if !p.pointer(canvas, vertical, gfx.PointerMove, x, geometry.VerticalTrack.Y+1) {
		t.Fatal("the move over the track was not taken")
	}
	if !nearOffset(t, state.Offset, 0) {
		t.Errorf("with the pointer above the thumb the area is at %v, want its start", state.Offset)
	}

	// And a frame after that pages no further, the thumb being at the pointer.
	at += 10 * ScrollbarTrackInterval
	trackFrame(canvas, p)
	if !nearOffset(t, state.Offset, 0) {
		t.Errorf("a frame after the turnaround moved the area to %v", state.Offset)
	}
}

func TestAHeldTrackPressEndsWhenThePressGoesAway(t *testing.T) {
	p, canvas, state, vertical, geometry := trackArea(t, 1000)
	var at time.Duration
	canvas.SetClock(func() time.Duration { return at })
	x := geometry.VerticalTrack.X + 1
	bottom := geometry.VerticalTrack.Y + geometry.VerticalTrack.Height - 1

	p.pointer(canvas, vertical, gfx.PointerDown, x, bottom)
	canvas.SetInteraction(gfx.ID{}, vertical, gfx.ID{}, false)
	at = ScrollbarTrackDelay
	trackFrame(canvas, p)
	if state.Offset <= 0 {
		t.Fatalf("the held press did not page: offset %v", state.Offset)
	}

	// The runtime stops reporting the press: a release that reached another
	// control, or a window that deactivated and forgot it. The paging ends with it.
	held := state.Offset
	canvas.SetInteraction(gfx.ID{}, gfx.ID{}, gfx.ID{}, false)
	at += 10 * ScrollbarTrackInterval
	trackFrame(canvas, p)
	if !nearOffset(t, state.Offset, held) {
		t.Errorf("a press that went away kept paging, from %v to %v", held, state.Offset)
	}
}

// nearOffset is the float comparison the scrollbar tests share.
func nearOffset(t *testing.T, got, want float32) bool {
	t.Helper()
	d := got - want
	return d < 0.01 && d > -0.01
}

// sidewaysTrack is a window 100 by 100 with content 300 by 300, so both bars
// overflow: the two of them share one ScrollState.
func sidewaysTrack(t *testing.T) (*wideArea, *gfx.Canvas, *ScrollState, gfx.ID, gfx.ID, components.ScrollAreaGeometry) {
	t.Helper()
	p := &wideArea{area: func(b Box) Box { return b.Sideways().Scrollbars() }, children: func(f *Frame) {
		f.Slot().Width(300).Height(300)
	}}
	canvas := testCanvas()
	p.paint(canvas, gfx.Size{})
	p.paint(canvas, gfx.Size{})
	state := p.View.ScrollState(listID)
	parts := tree.Sub(listID.Scope(), listID.Name())
	geometry := components.BeginScrollArea(nil, gfx.LightTheme(), gfx.Rect{Width: 100, Height: 100}, gfx.Size{Width: 300, Height: 300}).
		HoverScrollbars(true).Geometry()
	return p, canvas, state, parts.At(0), parts.At(1), geometry
}

func TestAPressOnTheTrackPagesByThePageOfItsOwnAxis(t *testing.T) {
	p, canvas, state, _, horizontal, geometry := sidewaysTrack(t)
	var at time.Duration
	canvas.SetClock(func() time.Duration { return at })
	x := geometry.HorizontalTrack.X + geometry.HorizontalTrack.Width - 1
	y := geometry.HorizontalTrack.Y + geometry.HorizontalTrack.Height/2
	limit := thumbLimit(geometry, x, false)

	if !p.pointer(canvas, horizontal, gfx.PointerDown, x, y) {
		t.Fatal("a press on the horizontal track was not taken")
	}
	if state.OffsetX <= 0 || state.OffsetX > state.ViewportWidth+0.01 || state.Offset != 0 {
		t.Fatalf("the press paged to %v across and %v down, want at most the area's width %v across only", state.OffsetX, state.Offset, state.ViewportWidth)
	}

	// Held: it keeps paging across, only forwards, and stops where the thumb's end
	// meets the pointer.
	canvas.SetInteraction(gfx.ID{}, horizontal, gfx.ID{}, false)
	last := state.OffsetX
	for i := 0; i < 6; i++ {
		at += ScrollbarTrackDelay
		trackFrame(canvas, p)
		if state.OffsetX < last-0.01 || state.OffsetX > limit+0.01 {
			t.Fatalf("frame %d moved the area across from %v to %v, want forward within %v", i, last, state.OffsetX, limit)
		}
		last = state.OffsetX
	}
	if !nearOffset(t, state.OffsetX, limit) || state.Offset != 0 {
		t.Errorf("the held press stopped at %v across and %v down, want %v across", state.OffsetX, state.Offset, limit)
	}
}

func TestAHeldTrackPressIsNotEndedByTheAreasOtherBar(t *testing.T) {
	p, canvas, state, vertical, _, geometry := sidewaysTrack(t)
	var at time.Duration
	canvas.SetClock(func() time.Duration { return at })
	x := geometry.VerticalTrack.X + 1
	bottom := geometry.VerticalTrack.Y + geometry.VerticalTrack.Height - 1

	p.pointer(canvas, vertical, gfx.PointerDown, x, bottom)
	if state.Offset == 0 {
		t.Fatal("the press did not page at all")
	}
	canvas.SetInteraction(gfx.ID{}, vertical, gfx.ID{}, false)
	paged := state.Offset
	at = ScrollbarTrackDelay
	trackFrame(canvas, p)
	if state.Offset <= paged {
		t.Errorf("the area's other bar ended the held press: offset stayed at %v", state.Offset)
	}
}
