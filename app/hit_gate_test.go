package app

import (
	"slices"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/frametrace"
	"github.com/vivaui/viva/internal/input"
	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/text"
)

// hitGatePage is a small page whose one label and bounds come from variables,
// so a test can change what the paint declares without changing its shape.
type hitGatePage struct {
	label  string
	bounds gfx.Rect
}

func (page *hitGatePage) paint(canvas *gfx.Canvas, _ gfx.Size) {
	canvas.HitWithLabel(gfx.Item(1), page.bounds, page.label)
}

func TestRepaintReusesRegionsAndSemanticsWhenTheHitsAreUnchanged(t *testing.T) {
	page := &hitGatePage{label: "Save", bounds: gfx.Rect{Width: 80, Height: 20}}
	config := Config{Title: "gate", Width: 200, Height: 80, Paint: page.paint}
	var canvas gfx.Canvas
	painter := newTestPainter(t, &canvas, config)
	reused := painter.reusedHits

	frame, err := painter.repaint(frametrace.Invalidate)
	if err != nil {
		t.Fatal(err)
	}
	if painter.reusedHits != reused+1 {
		t.Fatalf("reused hits = %d, want %d", painter.reusedHits, reused+1)
	}
	if frame.Accessibility != nil {
		t.Error("an unchanged repaint republished the accessibility payload")
	}
	if got := painter.accessibility[0].Label; got != "Save" {
		t.Fatalf("label = %q", got)
	}
}

func TestRepaintReusesRegionsButPublishesAChangedLabel(t *testing.T) {
	page := &hitGatePage{label: "Save", bounds: gfx.Rect{Width: 80, Height: 20}}
	config := Config{Title: "gate", Width: 200, Height: 80, Paint: page.paint}
	var canvas gfx.Canvas
	painter := newTestPainter(t, &canvas, config)
	reused := painter.reusedHits
	regions := append([]input.Region(nil), painter.focus.Router().Regions()...)

	page.label = "Save and close"
	frame, err := painter.repaint(frametrace.Invalidate)
	if err != nil {
		t.Fatal(err)
	}
	if painter.reusedHits != reused+1 {
		t.Fatal("a changed label rebuilt the input regions")
	}
	if got := painter.accessibility[0].Label; got != "Save and close" {
		t.Fatalf("label = %q", got)
	}
	if frame.Accessibility == nil {
		t.Fatal("the changed label did not reach the accessibility payload")
	}
	if !slices.Equal(regions, painter.focus.Router().Regions()) {
		t.Fatal("a changed label changed the routed regions")
	}
}

func TestRepaintPublishesABoundsChangeAfterTheGateOpens(t *testing.T) {
	page := &hitGatePage{label: "Save", bounds: gfx.Rect{Width: 80, Height: 20}}
	config := Config{Title: "gate", Width: 200, Height: 80, Paint: page.paint}
	var canvas gfx.Canvas
	painter := newTestPainter(t, &canvas, config)

	page.bounds = gfx.Rect{X: 100, Width: 80, Height: 20}
	if _, err := painter.repaint(frametrace.Invalidate); err != nil {
		t.Fatal(err)
	}
	if target, ok := painter.focus.Router().HitTest(140, 10); !ok || target != gfx.Item(1) {
		t.Fatalf("new bounds not routed: %v, %v", target, ok)
	}
	if _, ok := painter.focus.Router().HitTest(10, 10); ok {
		t.Fatal("old bounds still routed")
	}
}

func TestRepaintPublishesAFocusChangeAfterTheGateOpens(t *testing.T) {
	var canvas gfx.Canvas
	config := Config{Title: "gate", Width: 200, Height: 80}
	config.Paint = func(canvas *gfx.Canvas, _ gfx.Size) {
		canvas.HitWithLabel(gfx.Item(1), gfx.Rect{Width: 80, Height: 20}, "A")
		canvas.HitWithLabel(gfx.Item(2), gfx.Rect{Y: 30, Width: 80, Height: 20}, "B")
	}
	painter := newTestPainter(t, &canvas, config)
	if painter.accessibility[0].Focused || painter.accessibility[1].Focused {
		t.Fatalf("unexpected initial focus: %+v", painter.accessibility)
	}

	frame, err := painter.key(platform.KeyEvent{Key: input.KeyTab})
	if err != nil {
		t.Fatal(err)
	}
	if painter.focus.Focused().IsZero() {
		t.Fatal("Tab did not focus anything")
	}
	if frame.Accessibility == nil {
		t.Fatal("a focus change did not republish accessibility")
	}
	focused := false
	for _, node := range painter.accessibility {
		if node.Focused && node.ID == painter.focus.Focused() {
			focused = true
		}
	}
	if !focused {
		t.Fatal("no node is focused after Tab")
	}
}

func TestRepaintPublishesATextSelectionChangeAfterTheGateOpens(t *testing.T) {
	editor := text.NewEditor("hello")
	var canvas gfx.Canvas
	config := Config{Title: "gate", Width: 200, Height: 80}
	config.Paint = func(canvas *gfx.Canvas, _ gfx.Size) {
		canvas.HitWithOptions(gfx.Item(1), gfx.Rect{Width: 150, Height: 24}, "Name", gfx.HitOptions{
			Role: gfx.RoleTextField, Value: editor.String(), Autofocus: true,
		})
	}
	config.TextInput = func(TextInputContext) *TextInput {
		return &TextInput{Editor: editor, Bounds: gfx.Rect{Width: 150, Height: 24}, FontSize: 13}
	}
	painter := newTestPainter(t, &canvas, config)
	if painter.activeText == nil {
		t.Fatal("the text field did not take the keyboard")
	}
	if selection := painter.accessibility[0].Selection; !selection.Valid || selection.Start != 5 || selection.End != 5 {
		t.Fatalf("initial selection = %+v", selection)
	}
	var out presented
	if ok, err := painter.accessibilityRequest(platform.AccessibilityRequest{
		Node: gfx.Item(1), Action: platform.AccessibilitySetSelection, Start: 1, End: 3,
	}, out.present); !ok || err != nil {
		t.Fatalf("set selection = %v, %v", ok, err)
	}
	if selection := painter.accessibility[0].Selection; !selection.Valid || selection.Start != 1 || selection.End != 3 {
		t.Fatalf("selection = %+v", selection)
	}
	last := out.frames[len(out.frames)-1]
	if last.Accessibility == nil {
		t.Fatal("a selection change did not republish accessibility")
	}
}

// A paint can take focus away without changing a hit. That routing change must
// still reach Focus.Sync even when the hit list itself is untouched.
func TestRepaintReleasesFocusWhenThePaintAsksWithoutChangingHits(t *testing.T) {
	release := false
	var canvas gfx.Canvas
	config := Config{Title: "gate", Width: 200, Height: 80}
	config.Paint = func(canvas *gfx.Canvas, _ gfx.Size) {
		canvas.HitWithLabel(gfx.Item(1), gfx.Rect{Width: 80, Height: 20}, "A")
		if release {
			canvas.ReleaseFocus(gfx.Item(1))
		}
	}
	painter := newTestPainter(t, &canvas, config)
	if _, err := painter.key(platform.KeyEvent{Key: input.KeyTab}); err != nil {
		t.Fatal(err)
	}
	if painter.focus.Focused() != gfx.Item(1) {
		t.Fatalf("focused = %v, want the only control", painter.focus.Focused())
	}
	release = true
	if _, err := painter.repaint(frametrace.Invalidate); err != nil {
		t.Fatal(err)
	}
	if !painter.focus.Focused().IsZero() {
		t.Fatalf("focused = %v, want the focus released", painter.focus.Focused())
	}
}

// A page that formats its labels every frame declares the same text in a new
// allocation each time: that is an unchanged hit list, which keeps the repaint on
// the path that skips the semantic mirror. Changed words still reach it.
func TestRepaintComparesLabelsByText(t *testing.T) {
	page := &hitGatePage{label: "Clicked 3 times", bounds: gfx.Rect{Width: 80, Height: 20}}
	fresh := func(text string) string { return string([]byte(text)) }
	config := Config{Title: "gate", Width: 200, Height: 80, Paint: page.paint}
	var canvas gfx.Canvas
	painter := newTestPainter(t, &canvas, config)

	page.label = fresh("Clicked 3 times")
	frame, err := painter.repaint(frametrace.Invalidate)
	if err != nil {
		t.Fatal(err)
	}
	if frame.Accessibility != nil {
		t.Fatal("the same label in a new allocation republished the accessibility payload")
	}

	page.label = fresh("Clicked 4 times")
	frame, err = painter.repaint(frametrace.Invalidate)
	if err != nil {
		t.Fatal(err)
	}
	if frame.Accessibility == nil || painter.accessibility[0].Label != "Clicked 4 times" {
		t.Fatal("a changed label compared as unchanged")
	}
}
