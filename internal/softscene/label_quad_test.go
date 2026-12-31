package softscene

import (
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/internal/render"
	"github.com/vivaui/viva/internal/scene"
)

type trackingText struct {
	calls    int
	allowLCD []bool
}

func (r *trackingText) Rasterize(label platform.TextLabel, scale float32, skip, width, height int, allowLCD bool, dst []byte) ([]byte, bool, error) {
	r.calls++
	r.allowLCD = append(r.allowLCD, allowLCD)
	for i := 0; i < len(dst); i += 4 {
		dst[i], dst[i+1], dst[i+2], dst[i+3] = 255, 255, 255, 255
	}
	return dst, allowLCD, nil
}

func (r *trackingText) Spans() []Span { return nil }

func TestLabelQuadDisablesLCDAndSkipsRebuildOnAnimation(t *testing.T) {
	text := &trackingText{}
	white := platform.Color{Red: 1, Green: 1, Blue: 1, Alpha: 1}
	label := platform.TextLabel{
		Value: "Hi", X: 0, Y: 0, Width: 20, Height: 10, FontSize: 12, Color: white,
	}
	s, err := New(text, 120, 120, 1, scene.Color{Alpha: 1}, nil, []platform.TextLabel{label})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.Paint()
	if text.calls != 1 || !text.allowLCD[0] {
		t.Fatalf("initial unwarped label: calls=%d allowLCD=%v, want 1 call with true", text.calls, text.allowLCD)
	}

	// Switching to HasQuad must force grayscale rasterization.
	label.HasQuad = true
	label.Quad = [4]gfx.Point{{X: 50, Y: 20}, {X: 90, Y: 50}, {X: 20, Y: 60}, {X: 60, Y: 90}}
	label.Tint = [4]platform.Color{
		{Red: 1, Alpha: 1},
		{Green: 1, Alpha: 1},
		{Blue: 1, Alpha: 1},
		{Red: 1, Green: 1, Blue: 1, Alpha: 1},
	}
	if _, err := s.Apply(platform.Frame{TextLabels: []platform.TextLabel{label}}); err != nil {
		t.Fatal(err)
	}
	s.Paint()
	if text.calls != 2 || text.allowLCD[1] {
		t.Fatalf("warped label: calls=%d allowLCD=%v, want 2nd call with false", text.calls, text.allowLCD)
	}
	// Axis-aligned source box stays blank; rotated quad gets red/green/blue/white corners.
	if px := overlayPixel(t, s, 5, 5); px[0] != 0 || px[1] != 0 || px[2] != 0 {
		t.Fatalf("unwarped source box painted %v, want black", px)
	}
	if px := overlayPixel(t, s, 50, 26); px[2] < 180 || px[1] > 80 || px[0] > 80 {
		t.Fatalf("TL corner = %v, want red", px)
	}
	if px := overlayPixel(t, s, 84, 50); px[1] < 180 || px[2] > 80 || px[0] > 80 {
		t.Fatalf("TR corner = %v, want green", px)
	}
	if px := overlayPixel(t, s, 26, 60); px[0] < 180 || px[2] > 80 || px[1] > 80 {
		t.Fatalf("BL corner = %v, want blue", px)
	}
	if box := LabelBox(&s.labels[0].placed); box != (render.Scissor{Left: 20, Top: 20, Right: 90, Bottom: 90}) {
		t.Fatalf("LabelBox = %+v, want quad bounds {20 20 90 90}", box)
	}

	// Animating quad and tint must damage and redraw without re-rasterizing the label.
	callsBefore := text.calls
	label.Quad = [4]gfx.Point{{X: 40, Y: 10}, {X: 80, Y: 10}, {X: 40, Y: 40}, {X: 80, Y: 40}}
	label.Tint = [4]platform.Color{white, white, white, white}
	if _, err := s.Apply(platform.Frame{TextLabels: []platform.TextLabel{label}}); err != nil {
		t.Fatal(err)
	}
	s.Paint()
	if text.calls != callsBefore {
		t.Fatalf("animating quad re-rasterized text: calls %d -> %d", callsBefore, text.calls)
	}
	if px := overlayPixel(t, s, 26, 60); px[0] != 0 || px[1] != 0 || px[2] != 0 {
		t.Fatalf("old quad pixel %v was not damaged/cleared after move", px)
	}
	if px := overlayPixel(t, s, 60, 25); px[0] != 255 || px[1] != 255 || px[2] != 255 {
		t.Fatalf("new quad pixel %v, want white", px)
	}

	// Warm Paint after quad animation allocates zero bytes.
	labels := []platform.TextLabel{label}
	allocs := testing.AllocsPerRun(50, func() {
		label.Quad[0].X = 40 + float32(int(label.Quad[0].X-39)%2)
		labels[0] = label
		_, err := s.Apply(platform.Frame{TextLabels: labels})
		if err != nil {
			t.Fatal(err)
		}
		s.Paint()
	})
	if allocs != 0 {
		t.Fatalf("warm Apply+Paint allocations = %.1f, want 0", allocs)
	}
}

func TestWideQuadUsesDestinationVisibility(t *testing.T) {
	w := platform.Color{Red: 1, Green: 1, Blue: 1, Alpha: 1}
	l := platform.TextLabel{
		Value: "H", X: 500, Width: 20000, Height: 24, FontSize: 16, Color: w, HasQuad: true,
		Quad: [4]gfx.Point{{X: 10, Y: 10}, {X: 110, Y: 10}, {X: 10, Y: 34}, {X: 110, Y: 34}},
		Tint: [4]platform.Color{w, w, w, w},
	}
	text := &trackingText{}
	_, ok, err := PrepareLabel(text, l, 1, 120, 120, false)
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatalf("visible quad dropped before rasterization, Rasterize calls=%d", text.calls)
	}
}
