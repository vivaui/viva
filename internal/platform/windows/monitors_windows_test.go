package windows

import (
	"testing"

	"github.com/vivaui/viva/internal/platform"
)

func TestOrderMonitorsPutsThePrimaryFirstThenReadsLeftToRight(t *testing.T) {
	monitors := []platform.Monitor{
		{X: 1920, Width: 1280, Height: 1024},
		{X: -1280, Width: 1280, Height: 1024},
		{Width: 1920, Height: 1080, Primary: true},
		{X: 0, Y: 1080, Width: 1920, Height: 1080},
	}
	orderMonitors(monitors)
	if !monitors[0].Primary {
		t.Fatalf("the primary monitor is not first: %+v", monitors)
	}
	for index := 2; index < len(monitors); index++ {
		previous, current := monitors[index-1], monitors[index]
		if current.X < previous.X || current.X == previous.X && current.Y < previous.Y {
			t.Fatalf("monitors %d and %d are out of order: %+v", index-1, index, monitors)
		}
	}
}

func TestListedMonitorsAreWithinTheVirtualScreen(t *testing.T) {
	monitors, err := listMonitors()
	if err != nil {
		t.Skipf("no desktop to list: %v", err)
	}
	box, ok := virtualScreen()
	if !ok || len(monitors) == 0 {
		t.Skip("the session reports no monitors")
	}
	primaries := 0
	for _, monitor := range monitors {
		if monitor.Primary {
			primaries++
			if monitor.X != 0 || monitor.Y != 0 {
				t.Fatalf("the primary monitor is not at the origin: %+v", monitor)
			}
		}
		if monitor.Scale <= 0 || monitor.Width <= 0 || monitor.Height <= 0 {
			t.Fatalf("empty monitor %+v", monitor)
		}
		if int32(monitor.X) < box.Left || int32(monitor.Y) < box.Top ||
			int32(monitor.X+monitor.Width) > box.Right || int32(monitor.Y+monitor.Height) > box.Bottom {
			t.Fatalf("monitor %+v is outside the virtual screen %+v", monitor, box)
		}
	}
	if primaries != 1 {
		t.Fatalf("%d primary monitors", primaries)
	}
}
