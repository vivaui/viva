//go:build darwin && !ios && vivahead

package app

import (
	"os"
	"testing"

	"github.com/vivaui/viva/internal/platform/darwin/mainpump"
	"github.com/vivaui/viva/leaks"
)

type offscreenTests struct{ *testing.M }

func (tests offscreenTests) Run() int { return mainpump.Run(tests.M) }

// Preparing the first Metal frame asks AppKit for accessibility settings.
// Serve the main queue even when the Go test runs on a background thread.
func TestMain(m *testing.M) {
	if os.Getenv(wrongStartupThreadSubprocess) == "1" {
		// This subprocess specifically checks startup with no main loop.
		os.Exit(leaks.Main(m))
	}
	os.Exit(leaks.Main(offscreenTests{m}))
}
