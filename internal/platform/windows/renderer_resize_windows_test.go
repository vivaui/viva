package windows

import "testing"

// The swap chain is the client's size after every present, in a drag as out of
// one: the desktop shows a window's new size only with a frame of that size.
func TestSwapChainResizeMatchesTheClient(t *testing.T) {
	cases := []struct {
		name                  string
		bufferWidth           int
		bufferHeight          int
		width                 int
		height                int
		hasTarget             bool
		wantResize            bool
		wantWidth, wantHeight int
	}{
		{"no chain yet", 0, 0, 800, 600, false, true, 800, 600},
		{"same size", 800, 600, 800, 600, true, false, 800, 600},
		{"grows", 800, 600, 900, 700, true, true, 900, 700},
		{"shrinks", 832, 640, 800, 600, true, true, 800, 600},
		{"one pixel narrower", 800, 600, 799, 600, true, true, 799, 600},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			resize, width, height := swapChainResize(c.bufferWidth, c.bufferHeight, c.width, c.height, c.hasTarget)
			if resize != c.wantResize || width != c.wantWidth || height != c.wantHeight {
				t.Fatalf("resize=%t size=%dx%d, want resize=%t size=%dx%d", resize, width, height, c.wantResize, c.wantWidth, c.wantHeight)
			}
		})
	}
}
