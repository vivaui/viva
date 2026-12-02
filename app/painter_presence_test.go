package app

import (
	"math"
	"testing"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/frametrace"
	"github.com/vivaui/viva/text"
)

// A leaving overlay keeps moving past the window edge. Its labels must take the
// same negative position as its panel; clamping them to zero leaves the words
// behind on the page the overlay is uncovering.
func TestPresenceExitPublishesLabelsPastTheWindowEdge(t *testing.T) {
	var canvas gfx.Canvas
	now := time.Duration(0)
	canvas.SetClock(func() time.Duration { return now })
	show := true
	config := Config{Title: "presence", Width: 200, Height: 100}
	config.Paint = func(canvas *gfx.Canvas, size gfx.Size) {
		if !show {
			return
		}
		canvas.BeginPresence(gfx.Item(1), 0, gfx.Presence{
			Motion:   gfx.Motion{Duration: 100 * time.Millisecond, Easing: gfx.EaseLinear},
			SlideIn:  gfx.Point{X: -101},
			SlideOut: gfx.Point{X: -101},
		}, gfx.Point{})
		canvas.Fill(gfx.Rect{X: 0, Y: 0, Width: 100, Height: 100}, gfx.Color{Alpha: 1})
		canvas.Label("drawer", gfx.Rect{X: 10, Y: 10, Width: 60, Height: 20}, gfx.TextStyle{Size: 12})
		canvas.EndPresence()
	}
	normalized, err := config.normalize()
	if err != nil {
		t.Fatal(err)
	}
	painter, err := newPainterWithClock(&canvas, &normalized, func() time.Duration { return now })
	if err != nil {
		t.Fatal(err)
	}

	now += 200 * time.Millisecond
	if _, err := painter.repaint(frametrace.Invalidate); err != nil {
		t.Fatal(err)
	}
	startPanelX := painter.frame.ClippedRectangles()[0].Bounds.X
	startLabelX := painter.frame.Labels()[0].X
	show = false
	now += 16 * time.Millisecond
	if _, err := painter.repaint(frametrace.Invalidate); err != nil {
		t.Fatal(err)
	}
	now += 50 * time.Millisecond
	frame, err := painter.repaint(frametrace.Invalidate)
	if err != nil {
		t.Fatal(err)
	}
	if len(frame.TextLabels) != 1 {
		t.Fatalf("leaving label count = %d, want 1", len(frame.TextLabels))
	}
	if frame.TextLabels[0].OriginX != 0 || frame.TextLabels[0].OriginY != 0 {
		t.Fatalf("moving label kept sub-pixel origin %v,%v", frame.TextLabels[0].OriginX, frame.TextLabels[0].OriginY)
	}
	movedPanelX, movedLabelX := painter.frame.ClippedRectangles()[0].Bounds.X, frame.TextLabels[0].X
	if movedPanelX >= startPanelX || movedLabelX >= startLabelX {
		t.Fatalf("leaving panel %v->%v and label %v->%v did not move left", startPanelX, movedPanelX, startLabelX, movedLabelX)
	}
	if delta := (movedLabelX - startLabelX) - (movedPanelX - startPanelX); delta < -1 || delta > 1 {
		t.Fatalf("label moved %v while its panel moved %v", movedLabelX-startLabelX, movedPanelX-startPanelX)
	}

	now += 100 * time.Millisecond
	frame, err = painter.repaint(frametrace.Invalidate)
	if err != nil {
		t.Fatal(err)
	}
	if len(frame.TextLabels) != 0 {
		t.Fatalf("settled frame still published leaving labels: %+v", frame.TextLabels)
	}
}

type presencePlacement struct {
	caret gfx.Rect
}

func (placement presencePlacement) OffsetAt(gfx.Point) (int, bool) { return 0, false }
func (placement presencePlacement) CaretBounds() (gfx.Rect, bool)  { return placement.caret, true }

// A text field focuses the moment its drawer opens, while the drawer is still
// outside the window. The native editor and its caret must take the drawer's
// slide, not appear at the place the field will occupy once it has arrived.
func TestPresenceCarriesNativeTextInputWithTheDrawer(t *testing.T) {
	var canvas gfx.Canvas
	now := time.Duration(0)
	canvas.SetClock(func() time.Duration { return now })
	field := gfx.Rect{X: 60, Y: 40, Width: 220, Height: 24}
	caret := gfx.Rect{X: 64, Y: 44, Width: 1, Height: 16}
	const slide = float32(-300)
	config := Config{Title: "presence field", Width: 400, Height: 200}
	config.Paint = func(canvas *gfx.Canvas, size gfx.Size) {
		canvas.BeginPresence(gfx.Item(1), 0, gfx.Presence{
			Motion:  gfx.Motion{Duration: 100 * time.Millisecond, Easing: gfx.EaseLinear},
			SlideIn: gfx.Point{X: slide}, SlideOut: gfx.Point{X: slide},
		}, gfx.Point{})
		canvas.HitWithOptions(gfx.Item(2), field, "Search", gfx.HitOptions{
			Role: gfx.RoleTextField, TextBounds: field, Autofocus: true, Placement: presencePlacement{caret: caret},
		})
		canvas.EndPresence()
	}
	editor := text.NewEditor("")
	config.TextInput = func(context TextInputContext) *TextInput {
		return &TextInput{Editor: editor}
	}
	normalized, err := config.normalize()
	if err != nil {
		t.Fatal(err)
	}
	painter, err := newPainterWithClock(&canvas, &normalized, func() time.Duration { return now })
	if err != nil {
		t.Fatal(err)
	}
	if _, err := painter.repaint(frametrace.Invalidate); err != nil {
		t.Fatal(err)
	}
	if painter.focus.Focused() != gfx.Item(2) {
		t.Fatalf("focused = %d, want the drawer's search field", painter.focus.Focused())
	}
	native := painter.nativeText
	if delta := native.X - (field.X + slide); math.Abs(float64(delta)) > 1 {
		t.Fatalf("native editor X = %v, want it %v offscreen with the drawer", native.X, slide)
	}
	if delta := native.CaretX - (caret.X + slide); math.Abs(float64(delta)) > 1 {
		t.Fatalf("native caret X = %v, want it %v offscreen with the drawer", native.CaretX, slide)
	}

	now += 100 * time.Millisecond
	if _, err := painter.repaint(frametrace.Invalidate); err != nil {
		t.Fatal(err)
	}
	if painter.nativeText.X != field.X || painter.nativeText.CaretX != caret.X {
		t.Fatalf("settled editor = %v caret %v, want %v and %v", painter.nativeText.X, painter.nativeText.CaretX, field.X, caret.X)
	}
}
