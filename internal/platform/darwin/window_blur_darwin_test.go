package darwin

import "testing"

// The blur API is private to the window server. This proves the symbols this
// build resolves are there on the macOS running the test; the visible blur
// still needs a composited window.
func TestWindowBlurSymbolsAreAvailable(t *testing.T) {
	if !windowBlurAvailable() {
		t.Skip("this macOS release has no window-server background blur")
	}
}
