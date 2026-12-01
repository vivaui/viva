//go:build darwin && !ios

package darwin

import "testing"

func TestMonitorsFromScreensOrdersAndConverts(t *testing.T) {
	monitors := monitorsFromScreens([]cocoaScreen{
		{X: 1440, Y: -200, Width: 1920, Height: 1080, Scale: 1},
		{X: -1280, Y: 0, Width: 1280, Height: 720, Scale: 1},
		{X: 0, Y: 0, Width: 1440, Height: 900, Scale: 2, Primary: true},
		{X: 0, Y: -720, Width: 1280, Height: 720, Scale: 1},
	})
	if len(monitors) != 4 {
		t.Fatalf("monitors = %d, want 4", len(monitors))
	}
	if !monitors[0].Primary || monitors[0].X != 0 || monitors[0].Y != 0 {
		t.Fatalf("first monitor = %+v, want the primary at the origin", monitors[0])
	}
	if monitors[0].Width != 2880 || monitors[0].Height != 1800 || monitors[0].Scale != 2 {
		t.Fatalf("primary = %+v, want device pixels of a 2x display", monitors[0])
	}
	for index := 1; index < len(monitors); index++ {
		if monitors[index].Primary {
			t.Fatalf("monitor %d is also primary", index)
		}
	}
	for index := 2; index < len(monitors); index++ {
		previous, current := monitors[index-1], monitors[index]
		if previous.X > current.X || previous.X == current.X && previous.Y > current.Y {
			t.Fatalf("monitors %d and %d are out of left-to-right, top-to-bottom order: %+v %+v", index-1, index, previous, current)
		}
	}
}

func TestMonitorsFromScreensNeverScalesByZero(t *testing.T) {
	monitors := monitorsFromScreens([]cocoaScreen{{Width: 800, Height: 600, Primary: true}})
	if len(monitors) != 1 || monitors[0].Width != 800 || monitors[0].Height != 600 || monitors[0].Scale != 1 {
		t.Fatalf("monitors = %+v, want one 800x600 display at scale 1", monitors)
	}
}

// NSScreen is only asked on the main thread, which the test main serves; no
// window is opened.
func TestListMonitorsDescribesTheDesktop(t *testing.T) {
	monitors := listMonitors()
	if len(monitors) == 0 {
		t.Skip("no display is attached")
	}
	if !monitors[0].Primary || monitors[0].X != 0 || monitors[0].Y != 0 {
		t.Fatalf("first monitor = %+v, want the primary at the origin", monitors[0])
	}
	for _, monitor := range monitors {
		if monitor.Width <= 0 || monitor.Height <= 0 || monitor.Scale <= 0 {
			t.Fatalf("monitor %+v has no size or scale", monitor)
		}
	}
}
