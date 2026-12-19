package components

import (
	"testing"

	"github.com/vivaui/viva/gfx"
)

func TestTextareaPaintLineAlsoPaintsSelectedText(t *testing.T) {
	var canvas gfx.Canvas
	theme := gfx.LightTheme()
	calls := 0
	PaintTextarea(&canvas, theme, gfx.Rect{Width: 200, Height: 80}, TextareaSnapshot{
		Value: "hello", SelectionStart: 0, SelectionEnd: 2,
		PaintLine: func(c *gfx.Canvas, value string, bounds gfx.Rect, style gfx.TextStyle) {
			calls++
			c.Label("custom:"+value, bounds, style)
		},
	})
	if calls != 2 {
		t.Fatalf("custom painter called %d times, want normal and selected passes", calls)
	}
	labels := canvas.Texts()
	if len(labels) != 2 || labels[0].Value != "custom:hello" || labels[1].Value != "custom:hello" {
		t.Fatalf("selected text bypassed the custom painter: %+v", labels)
	}
	_, selectedColor := selectionColors(theme)
	if labels[1].Style.Color != selectedColor || !labels[1].HasClip {
		t.Fatalf("selected painter lost selection color or clip: %+v", labels[1])
	}
}

// SingleLine tells the platform editor behind the textarea to send Enter as a key
// event, which the hit carries as Multiline false; the default textarea is multiline.
func TestTextareaSingleLineReachesTheHitAsNotMultiline(t *testing.T) {
	for _, tc := range []struct {
		name       string
		singleLine bool
		want       bool
	}{
		{"default is multiline", false, true},
		{"single line is not multiline", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var canvas gfx.Canvas
			PaintTextarea(&canvas, gfx.LightTheme(), gfx.Rect{Width: 200, Height: 80}, TextareaSnapshot{
				ID: gfx.Item(1), Value: "hello", SingleLine: tc.singleLine,
			})
			hits := canvas.Hits()
			if len(hits) != 1 {
				t.Fatalf("painting one textarea declared %d hits, want 1", len(hits))
			}
			if hits[0].Multiline != tc.want {
				t.Fatalf("SingleLine %v gave hit Multiline %v, want %v", tc.singleLine, hits[0].Multiline, tc.want)
			}
		})
	}
}
