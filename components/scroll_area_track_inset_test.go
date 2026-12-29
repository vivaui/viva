package components

import (
	"testing"

	"github.com/vivaui/viva/gfx"
)

func TestScrollAreaTrackInsetMatchesLayout(t *testing.T) {
	bounds := gfx.Rect{X: 10, Y: 20, Width: 200, Height: 160}
	insets := gfx.Insets{Top: 40, Right: 14, Bottom: 24, Left: 12}
	g := BeginScrollArea(nil, gfx.LightTheme(), bounds, gfx.Size{Width: 600, Height: 600}).
		Offset(50, 80).
		TrackInset(insets).
		Geometry()
	if g.Corner != (gfx.Rect{X: 186, Y: 146, Width: 10, Height: 10}) {
		t.Fatalf("Corner = %+v", g.Corner)
	}
	if g.VerticalTrack != (gfx.Rect{X: 186, Y: 60, Width: 10, Height: 86}) {
		t.Fatalf("VerticalTrack = %+v", g.VerticalTrack)
	}
	if g.HorizontalTrack != (gfx.Rect{X: 22, Y: 146, Width: 164, Height: 10}) {
		t.Fatalf("HorizontalTrack = %+v", g.HorizontalTrack)
	}
}
