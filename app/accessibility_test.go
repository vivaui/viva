package app

import (
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/frametrace"
	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/text"
)

// presented collects the frames a request hands to the platform.
type presented struct{ frames []platform.Frame }

func (p *presented) present(frame platform.Frame) error {
	p.frames = append(p.frames, frame)
	return nil
}

func TestTerminalPublishesSelectedTextAndItsChangingBounds(t *testing.T) {
	var canvas gfx.Canvas
	selection := &gfx.TextSelection{Text: "界a", Start: 7, End: 9, Bounds: []gfx.Rect{{X: 8, Y: 12, Width: 24, Height: 16}}}
	secure := false
	config := Config{Width: 200, Height: 100}
	config.Paint = func(canvas *gfx.Canvas, size gfx.Size) {
		canvas.HitWithOptions(gfx.Item(1), gfx.Rect{Width: size.Width, Height: size.Height}, "Terminal",
			gfx.HitOptions{Role: gfx.RoleTerminal, Autofocus: true, Secure: secure, Value: "before 界a after", TextSelection: selection})
	}
	p := newTestPainter(t, &canvas, config)
	first := p.accessibility[0]
	if first.Value != "before 界a after" || !first.ReadOnly || first.TextSelection != selection ||
		first.Selection != (platform.AccessibilitySelection{Start: 7, End: 9, Valid: true}) {
		t.Fatalf("selected terminal text = %+v", first)
	}
	selection = &gfx.TextSelection{Text: "界a", Start: 7, End: 9, Bounds: []gfx.Rect{{X: 8, Y: 44, Width: 24, Height: 16}}}
	frame, err := p.repaint(frametrace.Invalidate)
	if err != nil || len(frame.Accessibility) == 0 || frame.Accessibility[0].TextSelection != selection ||
		platform.DiffAccessibility(first, frame.Accessibility[0])&platform.ChangedSelection == 0 {
		t.Fatalf("moving the selection to the same word on another line did not publish it: %v, %v", frame.Accessibility, err)
	}
	secure = true
	frame, err = p.repaint(frametrace.Invalidate)
	if err != nil || len(frame.Accessibility) == 0 || frame.Accessibility[0].TextSelection != nil ||
		frame.Accessibility[0].Value != "" || frame.Accessibility[0].Selection.Valid {
		t.Fatalf("secure terminal exposed a selection: %v, %v", frame.Accessibility, err)
	}
}

func TestReadOnlyControlPublishesCustomTextSelection(t *testing.T) {
	var canvas gfx.Canvas
	selection := &gfx.TextSelection{Text: "hello 世界", Start: 7, End: 15, Bounds: []gfx.Rect{{X: 12, Y: 18, Width: 64, Height: 18}}}
	secure := false
	config := Config{Width: 200, Height: 100}
	config.Paint = func(canvas *gfx.Canvas, size gfx.Size) {
		canvas.HitWithOptions(gfx.Item(1), gfx.Rect{Width: size.Width, Height: size.Height}, "Message",
			gfx.HitOptions{Role: gfx.RoleGroup, SkipTab: true, Secure: secure, Value: "prefix hello 世界 suffix", TextSelection: selection})
	}
	p := newTestPainter(t, &canvas, config)
	first := p.accessibility[0]
	if first.Value != "prefix hello 世界 suffix" || !first.ReadOnly || first.TextSelection != selection ||
		first.Selection != (platform.AccessibilitySelection{Start: 7, End: 15, Valid: true}) ||
		!first.Patterns().Has(platform.PatternText) {
		t.Fatalf("read-only custom text selection = %+v", first)
	}
	selection = &gfx.TextSelection{Text: "世界", Start: 15, End: 13, Bounds: []gfx.Rect{{X: 48, Y: 18, Width: 28, Height: 18}}}
	frame, err := p.repaint(frametrace.Invalidate)
	if err != nil || len(frame.Accessibility) == 0 || frame.Accessibility[0].TextSelection != selection ||
		platform.DiffAccessibility(first, frame.Accessibility[0])&platform.ChangedSelection == 0 {
		t.Fatalf("updating read-only text selection did not publish change: %v, %v", frame.Accessibility, err)
	}
	secure = true
	frame, err = p.repaint(frametrace.Invalidate)
	if err != nil || len(frame.Accessibility) == 0 || frame.Accessibility[0].TextSelection != nil ||
		frame.Accessibility[0].Value != "" || frame.Accessibility[0].Selection.Valid ||
		frame.Accessibility[0].Patterns().Has(platform.PatternText) {
		t.Fatalf("secure control exposed a selection: %v, %v", frame.Accessibility, err)
	}
	secure = false
	selection = nil
	frame, err = p.repaint(frametrace.Invalidate)
	if err != nil || len(frame.Accessibility) == 0 || frame.Accessibility[0].TextSelection != nil ||
		frame.Accessibility[0].Selection.Valid || frame.Accessibility[0].Patterns().Has(platform.PatternText) {
		t.Fatalf("clearing custom text selection left stale state: %v, %v", frame.Accessibility, err)
	}
}

func TestReadOnlySelectionUsesSelectedTextWhenValueIsEmpty(t *testing.T) {
	var canvas gfx.Canvas
	config := Config{Width: 100, Height: 40}
	config.Paint = func(canvas *gfx.Canvas, size gfx.Size) {
		canvas.HitWithOptions(gfx.Item(1), gfx.Rect{Width: size.Width, Height: size.Height}, "Message", gfx.HitOptions{
			Role: gfx.RoleGroup, Value: "", TextSelection: &gfx.TextSelection{Text: "世界", Start: 5, End: 7},
		})
	}
	painter := newTestPainter(t, &canvas, config)
	node := painter.accessibility[0]
	if node.Value != "世界" || node.Selection != (platform.AccessibilitySelection{Start: 0, End: 2, Valid: true}) {
		t.Fatalf("empty value fallback = value %q selection %+v", node.Value, node.Selection)
	}
}

func TestAccessibilityNodesCarryWhatAssistiveTechnologyNeeds(t *testing.T) {
	var canvas gfx.Canvas
	config := Config{Title: "a11y", Width: 200, Height: 120}
	config.Paint = func(canvas *gfx.Canvas, size gfx.Size) {
		canvas.ContainerWithOptions(gfx.Rect{Width: 100, Height: 20}, gfx.RoleHeading, "Settings", gfx.HitOptions{Level: 2})
		canvas.HitWithOptions(gfx.Item(1), gfx.Rect{Y: 30, Width: 100, Height: 16}, "Volume", gfx.HitOptions{
			Role: gfx.RoleSlider, Value: "30 percent", Range: gfx.ValueRange{Now: 30, Min: 0, Max: 100, Step: 5, Set: true},
			Description: "Output level", PosInSet: 2, SetSize: 4,
		})
		canvas.HitWithOptions(gfx.Item(2), gfx.Rect{Y: 60, Width: 100, Height: 20}, "Details", gfx.HitOptions{Expandable: true})
	}
	painter := newTestPainter(t, &canvas, config)
	nodes := painter.accessibility
	if len(nodes) != 3 {
		t.Fatalf("nodes = %d", len(nodes))
	}
	if nodes[0].Level != 2 || nodes[0].ID != (gfx.ID{}) {
		t.Errorf("heading = %+v", nodes[0])
	}
	slider := nodes[1]
	if slider.ID != gfx.Item(1) || !slider.Range.Set || slider.Range.Now != 30 || slider.Range.Step != 5 ||
		slider.Description != "Output level" || slider.PosInSet != 2 || slider.SetSize != 4 || !slider.Focusable {
		t.Errorf("slider = %+v", slider)
	}
	if !nodes[2].Expandable || nodes[2].Expanded {
		t.Errorf("collapsed disclosure = %+v", nodes[2])
	}
}

func TestAccessibilityNodesCarryInvalid(t *testing.T) {
	var canvas gfx.Canvas
	config := Config{Title: "invalid", Width: 200, Height: 120}
	config.Paint = func(canvas *gfx.Canvas, size gfx.Size) {
		canvas.HitWithOptions(gfx.Item(1), gfx.Rect{Width: 100, Height: 24}, "Email", gfx.HitOptions{
			Role: gfx.RoleTextField, Invalid: true,
		})
	}
	painter := newTestPainter(t, &canvas, config)
	if len(painter.accessibility) != 1 || !painter.accessibility[0].Invalid {
		t.Fatalf("accessibility = %+v", painter.accessibility)
	}
}

func TestAccessibilityPressClicksOnceAndIgnoresDisabledControls(t *testing.T) {
	var canvas gfx.Canvas
	var clicks []gfx.ID
	config := Config{Title: "press", Width: 200, Height: 80}
	config.Paint = func(canvas *gfx.Canvas, size gfx.Size) {
		canvas.HitWithLabel(gfx.Item(1), gfx.Rect{Width: 80, Height: 20}, "Save")
		canvas.HitWithOptions(gfx.Item(2), gfx.Rect{Y: 30, Width: 80, Height: 20}, "Delete", gfx.HitOptions{Disabled: true})
	}
	onClick(&config, func(id gfx.ID) { clicks = append(clicks, id) })
	painter := newTestPainter(t, &canvas, config)
	var out presented

	if ok, err := painter.accessibilityRequest(platform.AccessibilityRequest{Node: gfx.Item(1), Action: platform.AccessibilityPress}, out.present); !ok || err != nil {
		t.Fatalf("press = %v, %v", ok, err)
	}
	if len(clicks) != 1 || clicks[0] != gfx.Item(1) {
		t.Fatalf("clicks = %v", clicks)
	}
	if ok, _ := painter.accessibilityRequest(platform.AccessibilityRequest{Node: gfx.Item(2), Action: platform.AccessibilityPress}, out.present); ok {
		t.Error("a disabled control was pressed")
	}
	if ok, _ := painter.accessibilityRequest(platform.AccessibilityRequest{Node: gfx.Item(9), Action: platform.AccessibilityPress}, out.present); ok {
		t.Error("a node that is not there was pressed")
	}
	if len(clicks) != 1 {
		t.Fatalf("clicks = %v", clicks)
	}
}

func TestAccessibilityFocusMovesTheKeyboard(t *testing.T) {
	var canvas gfx.Canvas
	config := Config{Title: "focus", Width: 200, Height: 80}
	config.Paint = func(canvas *gfx.Canvas, size gfx.Size) {
		canvas.HitWithLabel(gfx.Item(1), gfx.Rect{Width: 80, Height: 20}, "A")
		canvas.HitWithLabel(gfx.Item(2), gfx.Rect{Y: 30, Width: 80, Height: 20}, "B")
	}
	painter := newTestPainter(t, &canvas, config)
	var out presented
	if ok, err := painter.accessibilityRequest(platform.AccessibilityRequest{Node: gfx.Item(2), Action: platform.AccessibilityFocus}, out.present); !ok || err != nil {
		t.Fatalf("focus = %v, %v", ok, err)
	}
	if painter.focus.Focused() != gfx.Item(2) {
		t.Fatalf("focused = %v", painter.focus.Focused())
	}
	last := out.frames[len(out.frames)-1]
	if last.Accessibility == nil {
		t.Fatal("the focus change did not reach the accessibility tree")
	}
}

func TestAccessibilitySliderSteps(t *testing.T) {
	var canvas gfx.Canvas
	var keys []gfx.Key
	value := 30.0
	config := Config{Title: "slider", Width: 200, Height: 80}
	config.Paint = func(canvas *gfx.Canvas, size gfx.Size) {
		canvas.HitWithOptions(gfx.Item(1), gfx.Rect{Width: 100, Height: 16}, "Volume", gfx.HitOptions{
			Role: gfx.RoleSlider, Range: gfx.ValueRange{Now: value, Min: 0, Max: 100, Step: 5, Set: true},
		})
	}
	config.OnKey = func(event gfx.KeyEvent) gfx.EventResult {
		keys = append(keys, event.Key)
		switch event.Key {
		case gfx.KeyUp:
			value += 5
		case gfx.KeyDown:
			value -= 5
		case gfx.KeyEnd:
			value = 100
		}
		return gfx.EventResult{Handled: true, Repaint: true}
	}
	painter := newTestPainter(t, &canvas, config)
	var out presented
	request := func(action platform.AccessibilityAction, number float64) {
		t.Helper()
		keys = nil
		ok, err := painter.accessibilityRequest(platform.AccessibilityRequest{Node: gfx.Item(1), Action: action, Number: number}, out.present)
		if !ok || err != nil {
			t.Fatalf("action %d = %v, %v", action, ok, err)
		}
	}
	request(platform.AccessibilityIncrement, 0)
	if len(keys) != 1 || keys[0] != gfx.KeyUp || value != 35 {
		t.Fatalf("increment: keys %v value %v", keys, value)
	}
	request(platform.AccessibilitySetNumber, 50)
	if value != 50 || len(keys) != 3 {
		t.Fatalf("set 50: keys %v value %v", keys, value)
	}
	request(platform.AccessibilitySetNumber, 1000)
	if value != 100 || len(keys) != 1 || keys[0] != gfx.KeyEnd {
		t.Fatalf("set past the maximum: keys %v value %v", keys, value)
	}
	if len(out.frames) < 3 {
		t.Fatalf("each step must be presented, got %d frames", len(out.frames))
	}
}

func TestAccessibilitySetTextReplacesTheFieldAndTellsThePlatformEditor(t *testing.T) {
	var canvas gfx.Canvas
	editor := text.NewEditor("old name")
	config := Config{Title: "text", Width: 200, Height: 80}
	config.Paint = func(canvas *gfx.Canvas, size gfx.Size) {
		canvas.HitWithOptions(gfx.Item(1), gfx.Rect{Width: 150, Height: 24}, "Name", gfx.HitOptions{Role: gfx.RoleTextField, Value: editor.String()})
	}
	config.TextInput = func(TextInputContext) *TextInput {
		return &TextInput{Editor: editor, Bounds: gfx.Rect{Width: 150, Height: 24}, FontSize: 13}
	}
	painter := newTestPainter(t, &canvas, config)
	var out presented
	ok, err := painter.accessibilityRequest(platform.AccessibilityRequest{Node: gfx.Item(1), Action: platform.AccessibilitySetText, Text: "new name"}, out.present)
	if !ok || err != nil {
		t.Fatalf("set text = %v, %v", ok, err)
	}
	if editor.String() != "new name" {
		t.Fatalf("editor = %q", editor.String())
	}
	last := out.frames[len(out.frames)-1]
	if !last.TextInput.Changed || last.TextInput.Input == nil || last.TextInput.Input.State.Value != "new name" {
		t.Fatalf("the platform editor was not given the new text: %+v", last.TextInput)
	}

	ok, err = painter.accessibilityRequest(platform.AccessibilityRequest{Node: gfx.Item(1), Action: platform.AccessibilitySetSelection, Start: 4, End: 8}, out.present)
	if !ok || err != nil {
		t.Fatalf("set selection = %v, %v", ok, err)
	}
	if selection := editor.Selection(); selection.Start != 4 || selection.End != 8 {
		t.Fatalf("selection = %+v", selection)
	}
	node := painter.accessibility[0]
	if !node.Selection.Valid || node.Selection.Start != 4 || node.Selection.End != 8 {
		t.Fatalf("the node does not report the selection: %+v", node.Selection)
	}
}

func TestAccessibilityDoesNotEditReadOnlyOrSecureFields(t *testing.T) {
	var canvas gfx.Canvas
	config := Config{Title: "text", Width: 200, Height: 80}
	config.Paint = func(canvas *gfx.Canvas, size gfx.Size) {
		canvas.HitWithOptions(gfx.Item(1), gfx.Rect{Width: 150, Height: 24}, "Id", gfx.HitOptions{Role: gfx.RoleTextField, ReadOnly: true})
		canvas.HitWithOptions(gfx.Item(2), gfx.Rect{Y: 30, Width: 150, Height: 24}, "Password", gfx.HitOptions{Role: gfx.RoleTextField, Secure: true})
	}
	painter := newTestPainter(t, &canvas, config)
	var out presented
	for _, id := range []gfx.ID{gfx.Item(1), gfx.Item(2)} {
		if ok, _ := painter.accessibilityRequest(platform.AccessibilityRequest{Node: id, Action: platform.AccessibilitySetText, Text: "x"}, out.present); ok {
			t.Errorf("%v was edited", id)
		}
	}
}

func TestRegionsNeverReportTheKeyboard(t *testing.T) {
	var canvas gfx.Canvas
	config := Config{Title: "regions", Width: 200, Height: 80}
	config.Paint = func(canvas *gfx.Canvas, size gfx.Size) {
		canvas.ContainerWithOptions(gfx.Rect{Width: 100, Height: 20}, gfx.RoleStatus, "Saved", gfx.HitOptions{Live: gfx.LivePolite})
		canvas.HitWithLabel(gfx.Item(1), gfx.Rect{Y: 30, Width: 80, Height: 20}, "Save")
	}
	painter := newTestPainter(t, &canvas, config)
	// Nothing has the keyboard, and a region has no identity to have it with.
	for _, node := range painter.accessibility {
		if node.Focused {
			t.Errorf("%+v claims the keyboard", node)
		}
	}
	if !painter.accessibility[0].ID.IsZero() || painter.accessibility[0].Live != gfx.LivePolite {
		t.Errorf("region = %+v", painter.accessibility[0])
	}
}

func TestSyncSemanticsUpdatesZeroIDContainerOnIncrementalPaint(t *testing.T) {
	var canvas gfx.Canvas
	width := float32(912)
	role := gfx.RoleStatus
	label := "Loading"
	config := Config{
		Title:  "a11y-container-incremental",
		Width:  960,
		Height: 200,
		Paint: func(canvas *gfx.Canvas, _ gfx.Size) {
			canvas.ContainerWithOptions(gfx.Rect{Width: width, Height: 24}, role, label, gfx.HitOptions{Level: 1})
			canvas.HitWithLabel(gfx.Item(1), gfx.Rect{Y: 40, Width: 80, Height: 24}, "Save")
		},
	}
	driver, err := NewDriver(config, &canvas)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()

	// Frame 2: only the zero-ID container changes bounds, role and label; hit count and IDs stay identical.
	width = 904
	role = gfx.RoleGroup
	label = "Article A"
	if err := driver.redraw(frametrace.Invalidate); err != nil {
		t.Fatal(err)
	}
	nodes := driver.Accessibility()
	if len(nodes) == 0 || nodes[0].Bounds.Width != 904 || nodes[0].Role != gfx.RoleGroup || nodes[0].Label != "Article A" {
		t.Fatalf("stale zero-ID container accessibility node: %+v", nodes)
	}
}

// A pointer region over painted words (a selectable text's) is no node of its own and
// takes no focus, while the control it belongs to stays one.
func TestPresentationalHitsAreNoAccessibilityNodes(t *testing.T) {
	var canvas gfx.Canvas
	config := Config{Title: "presentational", Width: 200, Height: 120}
	config.Paint = func(canvas *gfx.Canvas, size gfx.Size) {
		canvas.HitWithOptions(gfx.Item(1), gfx.Rect{Width: 200, Height: 100}, "", gfx.HitOptions{Role: gfx.RoleGroup, SkipTab: true})
		canvas.HitWithOptions(gfx.Item(2), gfx.Rect{Y: 10, Width: 120, Height: 16}, "", gfx.HitOptions{
			Role: gfx.RoleGroup, Cursor: gfx.PointerCursorText, Presentational: true,
		})
	}
	painter := newTestPainter(t, &canvas, config)
	if len(painter.accessibility) != 1 || painter.accessibility[0].ID != gfx.Item(1) {
		t.Fatalf("accessibility = %+v", painter.accessibility)
	}
	for _, hit := range canvas.Hits() {
		if hit.ID == gfx.Item(2) && (hit.Focusable || hit.Cursor != gfx.PointerCursorText) {
			t.Fatalf("the pointer region is %+v", hit)
		}
	}
}
