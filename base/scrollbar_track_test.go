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

func TestAPressOnTheScrollbarTrackPagesWhileItIsHeld(t *testing.T) {
	p, canvas, state, vertical, geometry := trackArea(t, 300)
	var at time.Duration
	canvas.SetClock(func() time.Duration { return at })
	x := geometry.VerticalTrack.X + 1
	bottom := geometry.VerticalTrack.Y + geometry.VerticalTrack.Height - 1
	target := geometry.VerticalOffsetForThumb(bottom)

	if !p.pointer(canvas, vertical, gfx.PointerDown, x, bottom) {
		t.Fatal("a press on the track was not taken")
	}
	if want := min(state.Viewport, target); !nearOffset(t, state.Offset, want) {
		t.Fatalf("the press paged to %v, want one page %v", state.Offset, want)
	}

	// The press is held: a page more after the delay, and the last page lands the
	// thumb on the pointer.
	canvas.SetInteraction(gfx.ID{}, vertical, gfx.ID{}, false)
	at = ScrollbarTrackDelay
	trackFrame(canvas, p)
	if want := min(2*state.Viewport, target); !nearOffset(t, state.Offset, want) {
		t.Fatalf("the first repeat paged to %v, want %v", state.Offset, want)
	}
	at += ScrollbarTrackInterval
	trackFrame(canvas, p)
	if !nearOffset(t, state.Offset, target) {
		t.Fatalf("the held press stopped at %v, want the thumb at the pointer, %v", state.Offset, target)
	}

	// Frames that follow a press which reached the pointer page no further.
	at += 10 * ScrollbarTrackInterval
	trackFrame(canvas, p)
	if !nearOffset(t, state.Offset, target) {
		t.Errorf("frames after the thumb reached the pointer moved the area to %v", state.Offset)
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
	target := geometry.HorizontalOffsetForThumb(x)

	if !p.pointer(canvas, horizontal, gfx.PointerDown, x, y) {
		t.Fatal("a press on the horizontal track was not taken")
	}
	if want := min(state.ViewportWidth, target); !nearOffset(t, state.OffsetX, want) {
		t.Fatalf("the press paged to %v across, want the area's width %v", state.OffsetX, want)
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
