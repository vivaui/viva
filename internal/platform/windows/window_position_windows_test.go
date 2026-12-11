//go:build windows

package windows

import "testing"

func TestPositionMonitorPointUsesCurrentDisplayProjection(t *testing.T) {
	bounds := rect{Left: 100, Top: 200, Right: 900, Bottom: 600}
	got := positionMonitorPoint(300, 100, 1.5, bounds)
	if got != (point{X: 850, Y: 350}) {
		t.Fatalf("candidate monitor point = %+v, want {X:850 Y:350}", got)
	}
}
