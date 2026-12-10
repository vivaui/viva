package platform

import "testing"

func TestEdgeAtFindsEdgesAndCornersAndLeavesTheInteriorAlone(t *testing.T) {
	for _, test := range []struct {
		name string
		x, y float32
		want WindowEdge
	}{
		{"top left corner", 2, 2, EdgeTopLeft},
		{"top right corner", 797, 2, EdgeTopRight},
		{"bottom left corner", 2, 597, EdgeBottomLeft},
		{"bottom right corner", 797, 597, EdgeBottomRight},
		{"left", 2, 300, EdgeLeft},
		{"right", 797, 300, EdgeRight},
		{"top", 400, 2, EdgeTop},
		{"bottom", 400, 597, EdgeBottom},
		{"left edge near the top is a corner", 2, 10, EdgeTopLeft},
		{"top edge near the corner is a corner", 10, 2, EdgeTopLeft},
		{"interior", 400, 300, EdgeNone},
		{"just inside the border", 6, 300, EdgeNone},
		{"fractional position on the border", 5.9, 300, EdgeLeft},
	} {
		if got := EdgeAt(test.x, test.y, 800, 600, false, false); got != test.want {
			t.Errorf("%s: got %d, want %d", test.name, got, test.want)
		}
	}
}

// TestEdgeAtYieldsOnlyTheTopToAnOrdinaryControl pins what a control that leaves
// the edge alone means: the top edge yields to it so a titlebar button works up
// to the strip, while the sides and the bottom keep resizing, so a terminal
// covering the whole pane still resizes from every border.
func TestEdgeAtYieldsOnlyTheTopToAnOrdinaryControl(t *testing.T) {
	for _, test := range []struct {
		name string
		x, y float32
		want WindowEdge
	}{
		{"top under a control", 400, 2, EdgeNone},
		{"top right corner under a control", 790, 2, EdgeNone},
		{"right edge beside a control", 799, 300, EdgeRight},
		{"left edge under a control", 2, 300, EdgeLeft},
		{"bottom edge under a control", 400, 599, EdgeBottom},
		{"bottom right corner zone under a control", 790, 597, EdgeBottomRight},
		{"bottom left corner zone under a control", 10, 597, EdgeBottomLeft},
		{"right edge in the corner zone", 799, 10, EdgeTopRight},
		{"interior stays interior", 400, 300, EdgeNone},
	} {
		if got := EdgeAt(test.x, test.y, 800, 600, true, false); got != test.want {
			t.Errorf("%s: got %d, want %d", test.name, got, test.want)
		}
	}
}

// TestEdgeAtYieldsEveryEdgeToAControlThatKeepsIt pins what a control that keeps
// the window edge for itself means, as a scrollbar drawn to the frame does: the
// edge under it belongs to the control, since a press there is the only way to
// reach it, while the corners keep resizing so a full-height control cannot take
// the window's last grip.
func TestEdgeAtYieldsEveryEdgeToAControlThatKeepsIt(t *testing.T) {
	for _, test := range []struct {
		name string
		x, y float32
		want WindowEdge
	}{
		{"top under a control", 400, 2, EdgeNone},
		{"top right corner under a control", 790, 2, EdgeNone},
		{"right edge beside a control", 799, 300, EdgeNone},
		{"left edge under a control", 2, 300, EdgeNone},
		{"bottom edge under a control", 400, 599, EdgeNone},
		{"bottom right corner zone under a control", 790, 597, EdgeNone},
		{"bottom left corner zone under a control", 10, 597, EdgeNone},
		{"right edge in the corner zone still resizes", 799, 10, EdgeTopRight},
		{"bottom right corner still resizes", 797, 597, EdgeBottomRight},
		{"interior stays interior", 400, 300, EdgeNone},
	} {
		if got := EdgeAt(test.x, test.y, 800, 600, true, true); got != test.want {
			t.Errorf("%s: got %d, want %d", test.name, got, test.want)
		}
	}
}

func TestEdgesRunClockwiseFromTheTopLeftLikeXMoveResizeDirections(t *testing.T) {
	// _NET_WM_MOVERESIZE: 0 top left, 1 top, 2 top right, 3 right, 4 bottom
	// right, 5 bottom, 6 bottom left, 7 left.
	for direction, edge := range []WindowEdge{EdgeTopLeft, EdgeTop, EdgeTopRight, EdgeRight, EdgeBottomRight, EdgeBottom, EdgeBottomLeft, EdgeLeft} {
		if int(edge)-1 != direction {
			t.Errorf("edge %d is direction %d, want %d", edge, int(edge)-1, direction)
		}
	}
}

func BenchmarkEdgeAt(b *testing.B) {
	b.ReportAllocs()
	var edge WindowEdge
	for i := 0; b.Loop(); i++ {
		edge = EdgeAt(float32(i%800), float32(i%600), 800, 600, i%3 == 0, i%2 == 0)
	}
	_ = edge
}
