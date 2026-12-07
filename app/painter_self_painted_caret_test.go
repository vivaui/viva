package app

import (
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/text"
)

func TestSelfPaintedFieldPlacesCaretAndDragInScrolledText(t *testing.T) {
	value := "host-name 副本"
	editor := text.NewEditor(value)
	id := gfx.Item(71)
	bounds := gfx.Rect{X: 12, Y: 8, Width: 80, Height: 28}
	style := gfx.TextStyle{Size: 14, Weight: gfx.WeightRegular}
	const scroll = float32(28)

	var canvas gfx.Canvas
	canvas.SetTextEngine(gfx.ReferenceTextEngine())
	painter := newTestPainter(t, &canvas, Config{
		Title: "self-painted field caret", Width: 140, Height: 60,
		Paint: func(canvas *gfx.Canvas, _ gfx.Size) {
			canvas.HitWithOptions(id, bounds, "Host name", gfx.HitOptions{
				Role: gfx.RoleTextField, Autofocus: true,
				TextBounds: bounds, TextSize: style.Size, TextWeight: style.Weight,
				TextAlignment: gfx.AlignLeft, TextScroll: scroll, HideNativeOverlays: true,
			})
		},
		TextInput: func(TextInputContext) *TextInput { return &TextInput{Editor: editor} },
	})

	pointAt := func(index int) float32 {
		return bounds.X + canvas.TextCaretStyle(value, style, editor.ByteOffset(index)) - scroll
	}
	press := func(kind platform.PointerEventKind, index int) {
		t.Helper()
		_, err := painter.pointerEvent(platform.PointerEvent{
			Kind: kind, X: pointAt(index), Y: bounds.Y + bounds.Height/2,
			Button: gfx.PointerButtonPrimary,
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	press(platform.PointerDown, 10) // just before 副本
	press(platform.PointerUp, 10)
	if got := editor.Selection(); got != (text.Range{Start: 10, End: 10}) {
		t.Fatalf("caret at the scrolled suffix = %+v, want 10", got)
	}

	press(platform.PointerDown, 10)
	press(platform.PointerMove, 12)
	press(platform.PointerUp, 12)
	if got := editor.Selection(); got != (text.Range{Start: 10, End: 12}) {
		t.Fatalf("drag selection over 副本 = %+v, want 10..12", got)
	}
}

func TestSamePlatformTextInputTracksPointerPlacement(t *testing.T) {
	input := platform.TextInput{
		Target: gfx.Item(72), X: 12, Y: 8, Width: 80, Height: 28, FontSize: 14,
		State: platform.TextState{Value: "host-name"},
	}
	other := input
	other.PointerPlacement = true
	if samePlatformTextInput(input, other) {
		t.Fatal("a field that changed pointer placement kept its native text input")
	}
}
