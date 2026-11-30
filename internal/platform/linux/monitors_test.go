package linux

import (
	"slices"
	"testing"

	"github.com/vivaui/viva/internal/platform"
)

func TestListedMonitorsPutThePrimaryFirstAtTheOrigin(t *testing.T) {
	// A left monitor, the primary in the middle (not at the server's origin) and one above-right.
	monitors := []monitorGeometry{
		{X: 1920, Y: 0, Width: 1280, Height: 1024},
		{X: 0, Y: 0, Width: 1920, Height: 1080},
		{X: 3200, Y: 0, Width: 1920, Height: 1080},
		{X: 1920, Y: 1024, Width: 800, Height: 600},
	}
	monitors[0].Primary = true
	listed := listedMonitors(monitors, nil)
	if len(listed) != len(monitors) {
		t.Fatalf("%d monitors listed, want %d", len(listed), len(monitors))
	}
	if !listed[0].Primary || listed[0].X != 0 || listed[0].Y != 0 || listed[0].Width != 1280 {
		t.Fatalf("the primary is not first at the origin: %+v", listed)
	}
	primaries := 0
	for index, monitor := range listed {
		if monitor.Primary {
			primaries++
		}
		if index < 2 {
			continue
		}
		previous := listed[index-1]
		if monitor.X < previous.X || monitor.X == previous.X && monitor.Y < previous.Y {
			t.Fatalf("monitors %d and %d are out of order: %+v", index-1, index, listed)
		}
	}
	if primaries != 1 {
		t.Fatalf("%d primaries: %+v", primaries, listed)
	}
	// The monitor that was left of the primary is now at a negative X.
	if !slices.ContainsFunc(listed, func(m platform.Monitor) bool { return m.X < 0 }) {
		t.Fatalf("no monitor left of the primary has a negative X: %+v", listed)
	}
}

func TestListedMonitorsWithoutAPrimaryUseTheMonitorAtTheOrigin(t *testing.T) {
	monitors := []monitorGeometry{
		{X: 1920, Width: 1920, Height: 1080},
		{X: 0, Width: 1920, Height: 1080},
	}
	listed := listedMonitors(monitors, nil)
	if !listed[0].Primary || listed[0].X != 0 || listed[1].X != 1920 || listed[1].Primary {
		t.Fatalf("the monitor at the origin is not the primary: %+v", listed)
	}
	if listedMonitors(nil, nil) != nil {
		t.Fatal("no monitors listed as some")
	}
}

func TestListedMonitorsCarryEachMonitorsScale(t *testing.T) {
	monitors := []monitorGeometry{
		{Width: 1920, Height: 1080, Primary: true},
		{X: 1920, Width: 3840, Height: 2160},
	}
	// The first is unknown (zero): a scale is never zero.
	listed := listedMonitors(monitors, []float32{0, 2})
	if listed[0].Scale != 1 || listed[1].Scale != 2 {
		t.Fatalf("scales %v and %v, want 1 and 2", listed[0].Scale, listed[1].Scale)
	}
}

func TestFullscreenEdgesFollowTheBoundingBox(t *testing.T) {
	cases := []struct {
		name     string
		monitors []monitorGeometry
		want     [4]uint32 // top, bottom, left, right
	}{
		{"one", []monitorGeometry{{Width: 1920, Height: 1080}}, [4]uint32{0, 0, 0, 0}},
		{"side by side", []monitorGeometry{
			{Width: 1920, Height: 1080}, {X: 1920, Width: 1920, Height: 1080},
		}, [4]uint32{0, 0, 0, 1}},
		{"different heights and order", []monitorGeometry{
			{X: 1920, Y: 100, Width: 1280, Height: 1024}, // right, lower top, bottom 1124
			{Width: 1920, Height: 1080},                  // left, top 0, bottom 1080
			{X: 3200, Y: -200, Width: 1024, Height: 768}, // far right, highest top
		}, [4]uint32{2, 0, 1, 2}},
		{"stacked", []monitorGeometry{
			{Width: 1920, Height: 1080}, {Y: 1080, Width: 1920, Height: 1080}, {X: -1280, Y: 500, Width: 1280, Height: 800},
		}, [4]uint32{0, 1, 2, 0}},
	}
	for _, c := range cases {
		got, ok := fullscreenEdges(c.monitors)
		if !ok || got != c.want {
			t.Errorf("%s: edges %v ok=%v, want %v", c.name, got, ok, c.want)
		}
		// The four named monitors must span exactly the bounding box.
		box := boundingBox(c.monitors)
		spanned := boundingBox([]monitorGeometry{c.monitors[got[0]], c.monitors[got[1]], c.monitors[got[2]], c.monitors[got[3]]})
		if box != spanned {
			t.Errorf("%s: edge monitors span %v, the screen is %v", c.name, spanned, box)
		}
	}
	if _, ok := fullscreenEdges(nil); ok {
		t.Error("edges of no monitors")
	}
	if _, ok := fullscreenEdges([]monitorGeometry{{}}); ok {
		t.Error("edges of an empty monitor")
	}
}

func TestSingleMonitorEdgesNameOneMonitorFourTimes(t *testing.T) {
	if got := singleMonitorEdges(3); got != [4]uint32{3, 3, 3, 3} {
		t.Fatalf("edges %v", got)
	}
}

func TestMonitorIndexAtFallsBackToThePrimary(t *testing.T) {
	monitors := []monitorGeometry{
		{X: 0, Width: 1920, Height: 1080},
		{X: 1920, Width: 1920, Height: 1080, Primary: true},
	}
	if got := monitorIndexAt(monitors, 100, 100); got != 0 {
		t.Fatalf("point on the first monitor: %d", got)
	}
	if got := monitorIndexAt(monitors, 2000, 500); got != 1 {
		t.Fatalf("point on the second monitor: %d", got)
	}
	if got := monitorIndexAt(monitors, 9000, 9000); got != 1 {
		t.Fatalf("point off every monitor: %d, want the primary", got)
	}
}

// boundingBox is left, top, right, bottom of the monitors.
func boundingBox(monitors []monitorGeometry) [4]int {
	box := [4]int{monitors[0].X, monitors[0].Y, monitors[0].X + monitors[0].Width, monitors[0].Y + monitors[0].Height}
	for _, monitor := range monitors[1:] {
		box[0], box[1] = min(box[0], monitor.X), min(box[1], monitor.Y)
		box[2], box[3] = max(box[2], monitor.X+monitor.Width), max(box[3], monitor.Y+monitor.Height)
	}
	return box
}
