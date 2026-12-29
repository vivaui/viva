package base

import "testing"

func TestLastMemoUnmountReleasesItsPaintBuffers(t *testing.T) {
	for _, explicit := range []bool{false, true} {
		p, canvas := identityPage()
		canvas.KeepPrevious(explicit)
		show := true
		view := func() {
			if show {
				Memo(func() { Text("Cached").Height(20) })
			}
		}
		paintIdentities(p, canvas, view)
		span := *p.memoRoots.first.previousSpan()
		if p.replayRetention == nil {
			t.Fatal("the page did not own its replay retention")
		}
		show = false
		paintIdentities(p, canvas, view)
		if p.replayRetention != nil {
			t.Fatal("the last Memo's buffers outlived its unmount")
		}
		if canvas.Kept(span) != explicit {
			t.Fatal("the page changed another user's explicit retention request")
		}
		p.keep(canvas, Rect{Width: 600, Height: 400})
		canvas.Reset()
		canvas.BeginFrame()
		canvas.SetHoverOnly(true)
		if !p.paintKept(canvas, Rect{Width: 600, Height: 400}) {
			t.Fatal("the empty declaration could not be reused")
		}
		canvas.EndFrame()
		canvas.SetHoverOnly(false)
		canvas.Reset()
		canvas.BeginFrame()
		start := canvas.Mark()
		p.Draw(canvas, Rect{Width: 600, Height: 400}, func() { Text("Uncached") })
		probe := canvas.SpanSince(start)
		canvas.EndFrame()
		paintIdentities(p, canvas, func() { Text("Uncached") })
		if canvas.Kept(probe) != explicit {
			t.Fatal("a reused paint made the page's previous-frame request permanent")
		}
		show = true
		paintIdentities(p, canvas, view)
		if p.replayRetention == nil {
			t.Fatal("a Memo could not remount after releasing buffers")
		}
		p.Close()
		p.Close()
		if p.replayRetention != nil {
			t.Fatal("closing the page kept replay retention")
		}
	}
}
