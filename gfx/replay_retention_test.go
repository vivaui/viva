package gfx

import "testing"

func TestPreviousPaintRetentionIsSharedAndReleased(t *testing.T) {
	var canvas Canvas
	first, second := canvas.RetainPrevious(), canvas.RetainPrevious()
	canvas.previous.lists.texts = make([]Text, 100)
	first.Release()
	first.Release()
	if !canvas.previous.keep || len(canvas.previous.lists.texts) != 100 {
		t.Fatal("one user released another user's replay data")
	}
	canvas.previous.lists.texts[99].Value = "kept alive"
	second.Release()
	texts := canvas.previous.lists.texts
	if canvas.previous.keep || len(texts) != 0 || canvas.previous.holders != 0 {
		t.Fatal("the last user did not release replay buffers")
	}
	if texts[:100][99].Value != "" {
		t.Fatal("released replay buffers still reference what they held")
	}
	// A page that takes a hold again in a later paint finds the room it had.
	again := canvas.RetainPrevious()
	if cap(canvas.previous.lists.texts) != 100 {
		t.Fatalf("a hold taken again grew new buffers: capacity %d", cap(canvas.previous.lists.texts))
	}
	again.Release()
}

// Room no hold keeps is given back like any list's: a large one by Trim, any
// above the shrink floor by Shrink.
func TestUnheldReplayBuffersAreGivenBack(t *testing.T) {
	var canvas Canvas
	hold := canvas.RetainPrevious()
	canvas.previous.lists.triangles = make([]Triangle, 0, 2*trimFloor)
	canvas.previous.lists.rectangles = make([]Rectangle, 0, 2*shrinkFloor)
	hold.Release()
	canvas.Trim()
	if cap(canvas.previous.lists.triangles) > trimFloor || cap(canvas.previous.lists.rectangles) != 2*shrinkFloor {
		t.Fatalf("Trim kept triangles %d and rectangles %d", cap(canvas.previous.lists.triangles), cap(canvas.previous.lists.rectangles))
	}
	canvas.Shrink()
	if cap(canvas.previous.lists.rectangles) > shrinkFloor {
		t.Fatalf("Shrink kept rectangles %d", cap(canvas.previous.lists.rectangles))
	}
}

func TestExplicitPreviousPaintRequestDoesNotBelongToALease(t *testing.T) {
	var canvas Canvas
	canvas.KeepPrevious(true)
	retention := canvas.RetainPrevious()
	retention.Release()
	if !canvas.previous.keep {
		t.Fatal("releasing a lease cleared the caller's explicit request")
	}
	retention = canvas.RetainPrevious()
	canvas.KeepPrevious(false)
	if !canvas.previous.keep {
		t.Fatal("clearing the explicit request released a live lease")
	}
	retention.Release()
	if canvas.previous.keep {
		t.Fatal("replay data outlived both kinds of request")
	}
}
