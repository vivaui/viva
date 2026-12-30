package base

import (
	"math"
	"testing"

	"github.com/vivaui/viva/gfx"
)

func TestLayoutScrollAreaTrackInsetPositionsTracksAndThumbsWithinInsetBounds(t *testing.T) {
	bounds := gfx.Rect{X: 10, Y: 20, Width: 200, Height: 160}
	trackInset := gfx.Insets{Top: 30, Right: 12, Bottom: 24, Left: 16}

	t.Run("vertical only", func(t *testing.T) {
		g := LayoutScrollArea(bounds, gfx.Size{Width: 200, Height: 800}, ScrollAreaLayout{
			OffsetY: 160, BarSize: 10, TrackInset: trackInset,
		})
		wantTrack := gfx.Rect{X: bounds.Right() - trackInset.Right - 10, Y: 50, Width: 10, Height: 160 - 30 - 24}
		if g.VerticalTrack != wantTrack {
			t.Fatalf("VerticalTrack = %+v, want %+v", g.VerticalTrack, wantTrack)
		}
		if g.VerticalThumb.Y < g.VerticalTrack.Y+g.Inset || g.VerticalThumb.Bottom() > g.VerticalTrack.Bottom()-g.Inset {
			t.Fatalf("VerticalThumb %+v outside VerticalTrack %+v", g.VerticalThumb, g.VerticalTrack)
		}
		if got := g.VerticalOffsetForThumb(g.VerticalThumb.Y); math.Abs(float64(got-160)) > 0.01 {
			t.Fatalf("VerticalOffsetForThumb = %v, want 160", got)
		}
	})

	t.Run("horizontal only", func(t *testing.T) {
		g := LayoutScrollArea(bounds, gfx.Size{Width: 800, Height: 160}, ScrollAreaLayout{
			OffsetX: 200, BarSize: 10, TrackInset: trackInset,
		})
		wantTrack := gfx.Rect{X: 26, Y: bounds.Bottom() - trackInset.Bottom - 10, Width: 200 - 16 - 12, Height: 10}
		if g.HorizontalTrack != wantTrack {
			t.Fatalf("HorizontalTrack = %+v, want %+v", g.HorizontalTrack, wantTrack)
		}
		if g.HorizontalThumb.X < g.HorizontalTrack.X+g.Inset || g.HorizontalThumb.Right() > g.HorizontalTrack.Right()-g.Inset {
			t.Fatalf("HorizontalThumb %+v outside HorizontalTrack %+v", g.HorizontalThumb, g.HorizontalTrack)
		}
		if got := g.HorizontalOffsetForThumb(g.HorizontalThumb.X); math.Abs(float64(got-200)) > 0.01 {
			t.Fatalf("HorizontalOffsetForThumb = %v, want 200", got)
		}
	})

	t.Run("review scenario height 200 bottom 24 bar 10", func(t *testing.T) {
		r := gfx.Rect{Width: 300, Height: 200}
		g := LayoutScrollArea(r, gfx.Size{Width: 800, Height: 200}, ScrollAreaLayout{
			BarSize: 10, TrackInset: gfx.Insets{Bottom: 24},
		})
		if g.HorizontalTrack.Y != 166 || g.HorizontalTrack.Bottom() != 176 {
			t.Fatalf("HorizontalTrack Y=%v..%v, want 166..176", g.HorizontalTrack.Y, g.HorizontalTrack.Bottom())
		}
	})

	t.Run("both bars keep disjoint tracks and corner inside insets", func(t *testing.T) {
		g := LayoutScrollArea(bounds, gfx.Size{Width: 800, Height: 800}, ScrollAreaLayout{
			OffsetX: 120, OffsetY: 160, BarSize: 10, TrackInset: gfx.Insets{Top: 30, Right: 4, Bottom: 6, Left: 16},
		})
		wantCorner := gfx.Rect{X: 196, Y: 164, Width: 10, Height: 10}
		wantV := gfx.Rect{X: 196, Y: 50, Width: 10, Height: 164 - 50}
		wantH := gfx.Rect{X: 26, Y: 164, Width: 196 - 26, Height: 10}
		if g.Corner != wantCorner || g.VerticalTrack != wantV || g.HorizontalTrack != wantH {
			t.Fatalf("small inset: corner=%+v V=%+v H=%+v, want %+v %+v %+v", g.Corner, g.VerticalTrack, g.HorizontalTrack, wantCorner, wantV, wantH)
		}

		gLarge := LayoutScrollArea(bounds, gfx.Size{Width: 800, Height: 800}, ScrollAreaLayout{
			OffsetX: 120, OffsetY: 160, BarSize: 10, TrackInset: trackInset,
		})
		wantCornerLarge := gfx.Rect{X: 188, Y: 146, Width: 10, Height: 10}
		wantVLarge := gfx.Rect{X: 188, Y: 50, Width: 10, Height: 146 - 50}
		wantHLarge := gfx.Rect{X: 26, Y: 146, Width: 188 - 26, Height: 10}
		if gLarge.Corner != wantCornerLarge || gLarge.VerticalTrack != wantVLarge || gLarge.HorizontalTrack != wantHLarge {
			t.Fatalf("large inset: corner=%+v V=%+v H=%+v, want %+v %+v %+v", gLarge.Corner, gLarge.VerticalTrack, gLarge.HorizontalTrack, wantCornerLarge, wantVLarge, wantHLarge)
		}
	})

	t.Run("frozen", func(t *testing.T) {
		g := LayoutScrollArea(bounds, gfx.Size{Width: 800, Height: 800}, ScrollAreaLayout{
			OffsetX: 120, OffsetY: 160, BarSize: 10, Frozen: 60, TrackInset: trackInset,
		})
		if g.HorizontalTrack.X != bounds.X+60 || g.HorizontalTrack.Right() != g.Corner.X {
			t.Fatalf("Frozen 60 > Left 16: HorizontalTrack = %+v Corner = %+v", g.HorizontalTrack, g.Corner)
		}
		gLeftWins := LayoutScrollArea(bounds, gfx.Size{Width: 800, Height: 800}, ScrollAreaLayout{
			OffsetX: 120, OffsetY: 160, BarSize: 10, Frozen: 10, TrackInset: trackInset,
		})
		if gLeftWins.HorizontalTrack.X != bounds.X+trackInset.Left {
			t.Fatalf("Left 16 > Frozen 10: HorizontalTrack = %+v", gLeftWins.HorizontalTrack)
		}
	})

	t.Run("reserve bars", func(t *testing.T) {
		g := LayoutScrollArea(bounds, gfx.Size{Width: 800, Height: 800}, ScrollAreaLayout{
			OffsetX: 120, OffsetY: 160, BarSize: 10, ReserveBars: true, TrackInset: trackInset,
		})
		if g.Viewport != (gfx.Rect{X: 10, Y: 20, Width: 190, Height: 150}) {
			t.Fatalf("ReserveBars Viewport = %+v", g.Viewport)
		}
		if g.Corner != (gfx.Rect{X: 188, Y: 146, Width: 10, Height: 10}) {
			t.Fatalf("ReserveBars Corner = %+v", g.Corner)
		}
		if g.VerticalTrack != (gfx.Rect{X: 188, Y: 50, Width: 10, Height: 96}) {
			t.Fatalf("ReserveBars VerticalTrack = %+v", g.VerticalTrack)
		}
		if g.HorizontalTrack != (gfx.Rect{X: 26, Y: 146, Width: 162, Height: 10}) {
			t.Fatalf("ReserveBars HorizontalTrack = %+v", g.HorizontalTrack)
		}
	})

	t.Run("oversized inset clamps cleanly without negative dimensions", func(t *testing.T) {
		g := LayoutScrollArea(bounds, gfx.Size{Width: 800, Height: 800}, ScrollAreaLayout{
			BarSize: 10, TrackInset: gfx.Insets{Top: 100, Right: 120, Bottom: 100, Left: 120},
		})
		for _, r := range []gfx.Rect{g.VerticalTrack, g.HorizontalTrack, g.Corner, g.VerticalThumb, g.HorizontalThumb} {
			if r.Width < 0 || r.Height < 0 {
				t.Fatalf("negative geometry rect %+v in %+v", r, g)
			}
		}
	})

	t.Run("negative and NaN sanitize to zero", func(t *testing.T) {
		nan := float32(math.NaN())
		bad := LayoutScrollArea(bounds, gfx.Size{Width: 800, Height: 800}, ScrollAreaLayout{
			BarSize: 10, TrackInset: gfx.Insets{Top: -10, Right: nan, Bottom: -5, Left: nan},
		})
		plain := LayoutScrollArea(bounds, gfx.Size{Width: 800, Height: 800}, ScrollAreaLayout{BarSize: 10})
		if bad != plain {
			t.Fatalf("sanitized geometry = %+v, want %+v", bad, plain)
		}
	})
}

func TestScrollStateBarGeometryRespectsContentInset(t *testing.T) {
	var view View
	var canvas gfx.Canvas
	var area Box
	insets := gfx.Insets{Top: 56, Bottom: 24}
	view.Draw(&canvas, gfx.LightTheme(), gfx.Rect{Width: 200, Height: 200}, func(f *Frame) {
		f.Column().Fill().Children(func() {
			area = f.ScrollArea(listID).Fill().ContentInset(insets).Children(func() {
				f.Slot().Height(400)
			})
		})
	})
	state := view.ScrollState(listID)
	bounds := area.Rect()
	g := state.BarGeometry(bounds, 10)
	if g.MaxOffsetY != state.Max() {
		t.Fatalf("BarGeometry MaxOffsetY = %v, want state.Max() = %v", g.MaxOffsetY, state.Max())
	}
	if g.VerticalTrack != (gfx.Rect{X: 190, Y: 56, Width: 10, Height: 200 - 56 - 24}) {
		t.Fatalf("BarGeometry VerticalTrack = %+v", g.VerticalTrack)
	}
}

func TestContentInsetPanicsOnRawFrameScroll(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected ContentInset on raw Frame.Scroll without ScrollState to panic")
		}
	}()
	var view View
	view.Draw(testCanvas(), gfx.LightTheme(), gfx.Rect{Width: 100, Height: 100}, func(f *Frame) {
		f.Scroll(0).ContentInset(gfx.Insets{Top: 10})
	})
}
