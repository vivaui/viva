package base

import "testing"

func TestPageDrawReportsAndRepeatsARetry(t *testing.T) {
	retries := 0
	page := NewPage(PageConfig{OnRetry: func() { retries++ }})
	paints := 0
	page.Draw(testCanvas(), Rect{Width: 100, Height: 40}, func(C) {
		paints++
		if paints == 1 {
			page.retry = true
		}
	})
	if paints != 2 {
		t.Fatalf("page painted %d times, want one retry", paints)
	}
	if retries != 1 {
		t.Fatalf("OnRetry called %d times, want once", retries)
	}
}
