package gfx

import (
	"reflect"
	"testing"
)

func TestSpanWithOnlyAmbientStateChangesIsEmpty(t *testing.T) {
	var canvas Canvas
	canvas.Reset()
	start := canvas.Mark()
	canvas.Clip(Rect{Width: 100, Height: 100})
	canvas.PushLayer(2)
	canvas.PushFocusScope(Item(1))
	if !canvas.SpanSince(start).Empty() {
		t.Fatal("changing clip, layer or focus without recording anything made a nonempty span")
	}
	canvas.PopFocusScope()
	canvas.PopLayer()
	canvas.Unclip()
}

func TestCanReplayAtChecksClippingWithoutPainting(t *testing.T) {
	var canvas Canvas
	canvas.KeepPrevious(true)
	var span Span
	paintPage(&canvas, 0, func(c *Canvas) {
		c.Clip(Rect{Width: 100, Height: 100})
		from := c.Mark()
		c.Fill(Rect{X: 20, Y: 20, Width: 10, Height: 10}, RGB(10, 20, 30))
		span = c.SpanSince(from)
		c.Unclip()
	})
	paintPage(&canvas, 0, func(c *Canvas) {
		c.Clip(Rect{Width: 100, Height: 100})
		before := c.Mark()
		if !c.CanReplayAt(span, 10, 0) || c.CanReplayAt(span, 100, 0) {
			t.Fatal("the replay precondition ignored the moved extent under its clip")
		}
		if c.Mark() != before {
			t.Fatal("checking replay eligibility changed the paint")
		}
		if _, ok := c.ReplayAt(span, 100, 0); ok || c.Mark() != before {
			t.Fatal("the rejected replay disagreed with its precondition")
		}
		c.Unclip()
	})
}

// paintPart paints a part with every kind of primitive whose indexes refer across
// lists: a fill, a shadow, a triangle path, text with runs, an image, a hit and a
// native view.
func paintPart(canvas *Canvas, y float32) { paintPartNamed(canvas, y, int(y)+1) }

// paintPartNamed is paintPart with identities that do not follow its place.
func paintPartNamed(canvas *Canvas, y float32, name int) {
	canvas.Elevate(Rect{X: 10, Y: y, Width: 80, Height: 30}, 6, ShadowSM)
	canvas.Rounded(Rect{X: 10, Y: y, Width: 80, Height: 30}, 6, RGB(240, 240, 240))
	canvas.FillLinearGradient(Rect{X: 100, Y: y, Width: 20, Height: 20}, LinearGradient{Start: Point{X: 100, Y: y}, End: Point{X: 120, Y: y}, From: RGB(10, 20, 30), To: RGB(30, 40, 50)})
	canvas.Label("Hello, 世界", Rect{X: 14, Y: y + 4, Width: 72, Height: 20}, TextStyle{Size: 13})
	canvas.LabelRuns("ab", Rect{X: 14, Y: y + 16, Width: 72, Height: 14}, TextStyle{Size: 12, Mono: true}, 7,
		[]TextRun{{Column: 0, Bytes: 1, Cells: 1, Color: RGB(200, 0, 0)}, {Column: 1, Bytes: 1, Cells: 1, Color: RGB(0, 0, 200)}})
	canvas.DrawBitmap(Bitmap{}, Rect{X: 130, Y: y, Width: 16, Height: 16})
	canvas.HitWithOptions(Item(name), Rect{X: 10, Y: y, Width: 80, Height: 30}, "row", HitOptions{Role: RoleButton})
	canvas.NativeView(NativeViewID(name), Rect{X: 150, Y: y, Width: 40, Height: 30})
}

// paintPage paints a part before and after the cached one, so the copy lands at
// different offsets from where it was recorded.
func paintPage(canvas *Canvas, before int, cached func(*Canvas)) {
	canvas.Reset()
	canvas.BeginFrame()
	for i := range before {
		paintPart(canvas, float32(200+40*i))
	}
	canvas.PushLayer(1)
	cached(canvas)
	canvas.PopLayer()
	paintPart(canvas, 400)
	canvas.EndFrame()
}

type paintedLists struct {
	Rectangles  []Rectangle
	Triangles   []Triangle
	Shadows     []Shadow
	Images      []Image
	Texts       []Text
	Runs        []TextRun
	Hits        []Hit
	NativeViews []NativeView
}

func listsOf(canvas *Canvas) paintedLists {
	lists := paintedLists{
		append([]Rectangle(nil), canvas.Rectangles()...), append([]Triangle(nil), canvas.Triangles()...),
		append([]Shadow(nil), canvas.Shadows()...), append([]Image(nil), canvas.Images()...),
		append([]Text(nil), canvas.Texts()...), append([]TextRun(nil), canvas.AllTextRuns()...),
		append([]Hit(nil), canvas.Hits()...), append([]NativeView(nil), canvas.NativeViews()...),
	}
	rerankOrders(&lists)
	return lists
}

// rerankOrders replaces each primitive's absolute paint order with its rank in
// the frame. A replay hands out its own numbers, so two paints that put the
// same primitives in the same order need not carry the same values.
func rerankOrders(lists *paintedLists) {
	ri, ti, si, ii, xi := 0, 0, 0, 0, 0
	rank := uint32(0)
	for {
		kind, best := 0, ^uint32(0)
		if ri < len(lists.Rectangles) && lists.Rectangles[ri].Order < best {
			kind, best = 1, lists.Rectangles[ri].Order
		}
		if ti < len(lists.Triangles) && lists.Triangles[ti].Order < best {
			kind, best = 2, lists.Triangles[ti].Order
		}
		if si < len(lists.Shadows) && lists.Shadows[si].Order < best {
			kind, best = 3, lists.Shadows[si].Order
		}
		if ii < len(lists.Images) && lists.Images[ii].Order < best {
			kind, best = 4, lists.Images[ii].Order
		}
		if xi < len(lists.Texts) && lists.Texts[xi].Order < best {
			kind = 5
		}
		if kind == 0 {
			return
		}
		rank++
		switch kind {
		case 1:
			lists.Rectangles[ri].Order = rank
			ri++
		case 2:
			lists.Triangles[ti].Order = rank
			ti++
		case 3:
			lists.Shadows[si].Order = rank
			si++
		case 4:
			lists.Images[ii].Order = rank
			ii++
		case 5:
			lists.Texts[xi].Order = rank
			xi++
		}
	}
}

// A replayed part is exactly what painting it again gives, wherever in the paint
// order it lands.
func TestReplayEqualsRepaint(t *testing.T) {
	part := func(canvas *Canvas) { paintPart(canvas, 20) }

	var direct Canvas
	paintPage(&direct, 3, part)
	want := listsOf(&direct)

	var cached Canvas
	cached.KeepPrevious(true)
	var span Span
	paintPage(&cached, 1, func(canvas *Canvas) {
		from := canvas.Mark()
		part(canvas)
		span = canvas.SpanSince(from)
	})
	paintPage(&cached, 3, func(canvas *Canvas) {
		var ok bool
		if span, ok = canvas.Replay(span); !ok {
			t.Fatal("a span of the previous paint could not be replayed")
		}
	})
	if got := listsOf(&cached); !reflect.DeepEqual(got, want) {
		t.Fatalf("replay differs from a repaint:\n got %+v\nwant %+v", got, want)
	}
	// And again from the copy: a part unchanged for many paints is replayed each time.
	paintPage(&cached, 2, func(canvas *Canvas) {
		var ok bool
		if span, ok = canvas.Replay(span); !ok {
			t.Fatal("the copy could not be replayed in the next paint")
		}
	})
	var again Canvas
	paintPage(&again, 2, part)
	if got := listsOf(&cached); !reflect.DeepEqual(got, listsOf(&again)) {
		t.Fatal("a replay of a replay differs from a repaint")
	}
}

func TestReplayOnlyFromThePreviousPaint(t *testing.T) {
	var canvas Canvas
	canvas.KeepPrevious(true)
	var span Span
	paintPage(&canvas, 0, func(c *Canvas) {
		from := c.Mark()
		paintPart(c, 20)
		span = c.SpanSince(from)
	})
	paintPage(&canvas, 0, func(*Canvas) {})
	paintPage(&canvas, 0, func(c *Canvas) {
		if _, ok := c.Replay(span); ok {
			t.Fatal("a span two paints old was replayed")
		}
	})

	var plain Canvas // does not keep the previous paint
	paintPage(&plain, 0, func(c *Canvas) {
		from := c.Mark()
		paintPart(c, 20)
		span = c.SpanSince(from)
	})
	paintPage(&plain, 0, func(c *Canvas) {
		if _, ok := c.Replay(span); ok {
			t.Fatal("a canvas that keeps nothing replayed")
		}
	})
}

func TestRebaseSpanKeepsANestedReplayAcrossParentCopies(t *testing.T) {
	var canvas Canvas
	canvas.KeepPrevious(true)
	var parent, child Span
	paintPage(&canvas, 1, func(c *Canvas) {
		start := c.Mark()
		paintPart(c, 10)
		nested := c.Mark()
		paintPartNamed(c, 50, 42)
		child = c.SpanSince(nested)
		paintPart(c, 90)
		parent = c.SpanSince(start)
	})
	origin := parent
	for before := 2; before < 5; before++ {
		paintPage(&canvas, before, func(c *Canvas) {
			previous := parent
			var ok bool
			parent, ok = c.ReplayAt(previous, 0, 5)
			if !ok {
				t.Fatal("the parent could not be replayed")
			}
		})
	}
	paintPage(&canvas, 0, func(c *Canvas) {
		var ok bool
		if child, ok = c.RebaseSpan(child, origin, parent); !ok {
			t.Fatal("the child could not resolve its span after several parent copies")
		}
		if _, ok := c.Replay(child); !ok {
			t.Fatal("the nested cache could not replay without its parent")
		}
	})
	var direct Canvas
	paintPage(&direct, 0, func(c *Canvas) { paintPartNamed(c, 65, 42) })
	if got, want := listsOf(&canvas), listsOf(&direct); !reflect.DeepEqual(got, want) {
		t.Fatalf("a rebased child differs from a direct paint:\n got %+v\nwant %+v", got, want)
	}
}

func TestRebaseSpanRejectsAChildOutsideTheCopiedParent(t *testing.T) {
	var canvas Canvas
	canvas.KeepPrevious(true)
	var parent, outside Span
	paintPage(&canvas, 0, func(c *Canvas) {
		start := c.Mark()
		paintPart(c, 10)
		parent = c.SpanSince(start)
		start = c.Mark()
		paintPart(c, 50)
		outside = c.SpanSince(start)
	})
	paintPage(&canvas, 0, func(c *Canvas) {
		replayed, ok := c.Replay(parent)
		if !ok {
			t.Fatal("the parent could not be replayed")
		}
		if _, ok := c.RebaseSpan(outside, parent, replayed); ok {
			t.Fatal("a span outside the copied parent was rebased")
		}
		if _, ok := c.RebaseSpan(parent, parent, Span{}); ok {
			t.Fatal("a span was rebased into an unrecorded copy")
		}
	})
}

func TestReplayPreservesOrderGapsAndTies(t *testing.T) {
	for _, prefix := range []bool{false, true} {
		var canvas Canvas
		canvas.KeepPrevious(true)
		canvas.Reset()
		canvas.BeginFrame()
		start := canvas.Mark()
		canvas.Fill(Rect{Width: 10, Height: 10}, RGB(10, 20, 30))
		canvas.order += 7
		canvas.Fill(Rect{X: 20, Width: 10, Height: 10}, RGB(30, 20, 10))
		canvas.FillLinearGradient(Rect{Y: 20, Width: 20, Height: 20}, LinearGradient{
			Start: Point{Y: 20}, End: Point{X: 20, Y: 20}, From: RGB(0, 0, 0), To: RGB(255, 255, 255),
		})
		span := canvas.SpanSince(start)
		a, b := canvas.Rectangles()[0].Order, canvas.Rectangles()[1].Order
		triangleOrders := make([]uint32, len(canvas.Triangles()))
		for i, triangle := range canvas.Triangles() {
			triangleOrders[i] = triangle.Order
		}
		canvas.EndFrame()

		canvas.Reset()
		canvas.BeginFrame()
		rectStart := 0
		if prefix {
			canvas.Fill(Rect{X: 100, Width: 10, Height: 10}, RGB(1, 2, 3))
			rectStart = 1
		}
		before := canvas.Mark()
		replayed, ok := canvas.Replay(span)
		if !ok {
			t.Fatal("the recorded span did not replay")
		}
		rectangles := canvas.Rectangles()
		offset := before.order - start.order
		if rectangles[rectStart].Order != a+offset || rectangles[rectStart+1].Order != b+offset {
			t.Fatal("replay changed the span's relative order or removed an order gap")
		}
		for i, triangle := range canvas.Triangles() {
			if triangle.Order != triangleOrders[i]+offset {
				t.Fatal("replay changed the original ordering of tied primitives")
			}
		}
		if replayed.to.order-replayed.from.order != span.to.order-span.from.order {
			t.Fatal("a copied span lost its order range")
		}
		canvas.Fill(Rect{X: 200, Width: 10, Height: 10}, RGB(3, 2, 1))
		if canvas.Rectangles()[len(canvas.Rectangles())-1].Order <= replayed.to.order {
			t.Fatal("painting after a replay did not advance past its order range")
		}
		canvas.EndFrame()
	}
}

func TestSpanEmptyIgnoresAnUnusedOrderRange(t *testing.T) {
	var canvas Canvas
	canvas.Reset()
	canvas.BeginFrame()
	start := canvas.Mark()
	canvas.order += 7
	if !canvas.SpanSince(start).Empty() {
		t.Fatal("an order range with no painted contents made an empty span nonempty")
	}
	canvas.EndFrame()
}

func TestReplayIsFreeOfAllocationsOnceWarm(t *testing.T) {
	var canvas Canvas
	canvas.KeepPrevious(true)
	var span Span
	paintPage(&canvas, 2, func(c *Canvas) {
		from := c.Mark()
		for i := range 20 {
			paintPart(c, float32(i*10))
		}
		span = c.SpanSince(from)
	})
	replay := func() {
		paintPage(&canvas, 2, func(c *Canvas) { span, _ = c.Replay(span) })
	}
	replay()
	if allocs := testing.AllocsPerRun(20, replay); allocs != 0 {
		t.Fatalf("a warm replay allocates %v times", allocs)
	}
}

func BenchmarkPaintPart20(b *testing.B) {
	var canvas Canvas
	b.ReportAllocs()
	for b.Loop() {
		paintPage(&canvas, 0, func(c *Canvas) {
			for i := range 20 {
				paintPart(c, float32(i*10))
			}
		})
	}
}

func BenchmarkReplayPart20(b *testing.B) {
	var canvas Canvas
	canvas.KeepPrevious(true)
	var span Span
	paintPage(&canvas, 0, func(c *Canvas) {
		from := c.Mark()
		for i := range 20 {
			paintPart(c, float32(i*10))
		}
		span = c.SpanSince(from)
	})
	b.ReportAllocs()
	for b.Loop() {
		paintPage(&canvas, 0, func(c *Canvas) { span, _ = c.Replay(span) })
	}
}

func TestReplayNeedsTheSameClipAndLayer(t *testing.T) {
	var canvas Canvas
	canvas.KeepPrevious(true)
	var span Span
	paintPage(&canvas, 0, func(c *Canvas) {
		from := c.Mark()
		paintPart(c, 20)
		span = c.SpanSince(from)
	})
	paintPage(&canvas, 0, func(c *Canvas) {
		c.Clip(Rect{Width: 50, Height: 50})
		if c.CanReplay(span) {
			t.Error("a span was replayable under another clip")
		}
		c.Unclip()
		c.PushLayer(5)
		if c.CanReplay(span) {
			t.Error("a span was replayable on another layer")
		}
		c.PopLayer()
		if !c.CanReplay(span) {
			t.Error("a span was not replayable where it was recorded")
		}
	})
}

func TestReplayAtMovesAndRewindTakesBack(t *testing.T) {
	var direct Canvas
	paintPage(&direct, 1, func(c *Canvas) { paintPartNamed(c, 60, 7) })
	want := listsOf(&direct)

	var canvas Canvas
	canvas.KeepPrevious(true)
	var span Span
	paintPage(&canvas, 1, func(c *Canvas) {
		from := c.Mark()
		paintPartNamed(c, 20, 7)
		span = c.SpanSince(from)
	})
	paintPage(&canvas, 1, func(c *Canvas) {
		mark := c.Mark()
		paintPart(c, 999) // a guess that turns out wrong
		if !c.Rewind(mark) {
			t.Fatal("rewind refused a mark of this paint")
		}
		var ok bool
		if span, ok = c.ReplayAt(span, 0, 40); !ok {
			t.Fatal("an unclipped span could not be moved")
		}
	})
	if got := listsOf(&canvas); !reflect.DeepEqual(got, want) {
		t.Fatalf("moved replay differs from painting there:\n got %+v\nwant %+v", got, want)
	}
}

func TestReplayAtMovesTerminalSelectionWithItsHit(t *testing.T) {
	var canvas Canvas
	canvas.KeepPrevious(true)
	row := Rect{X: 4, Y: 8, Width: 20, Height: 16}
	selection := &TextSelection{Text: "run", Start: 4, End: 7, Bounds: []Rect{row}}
	var span Span
	paintPage(&canvas, 0, func(c *Canvas) {
		from := c.Mark()
		c.HitWithOptions(Item(1), row, "Terminal", HitOptions{Role: RoleTerminal, TextSelection: selection})
		span = c.SpanSince(from)
	})
	paintPage(&canvas, 0, func(c *Canvas) {
		if _, ok := c.ReplayAt(span, 8, 32); !ok {
			t.Fatal("could not replay terminal")
		}
		got := c.Hits()[0].TextSelection
		if got.Bounds[0] != row.Offset(8, 32) || selection.Bounds[0] != row || got.Start != 4 || got.End != 7 {
			t.Fatalf("replayed selection = %+v, original = %+v", got, selection)
		}
	})
}

func TestReplayAtRefusesToMoveAcrossAClip(t *testing.T) {
	var canvas Canvas
	canvas.KeepPrevious(true)
	var span Span
	clipped := func(c *Canvas, body func(*Canvas)) {
		c.Clip(Rect{Width: 300, Height: 100})
		body(c)
		c.Unclip()
	}
	paintPage(&canvas, 0, func(c *Canvas) {
		clipped(c, func(c *Canvas) {
			from := c.Mark()
			paintPart(c, 20)
			span = c.SpanSince(from)
		})
	})
	paintPage(&canvas, 0, func(c *Canvas) {
		clipped(c, func(c *Canvas) {
			if _, ok := c.ReplayAt(span, 0, 60); ok {
				t.Error("a part moved partly out of its clip was replayed")
			}
			if _, ok := c.ReplayAt(span, 0, 10); !ok {
				t.Error("a part moved within its clip was not replayed")
			}
		})
	})
}

func TestSameAsPreviousSeesADifference(t *testing.T) {
	var canvas Canvas
	canvas.KeepPrevious(true)
	var prev Span
	paintPage(&canvas, 0, func(c *Canvas) {
		from := c.Mark()
		paintPart(c, 20)
		prev = c.SpanSince(from)
	})
	paintPage(&canvas, 0, func(c *Canvas) {
		from := c.Mark()
		paintPart(c, 20)
		same := c.SpanSince(from)
		if !c.SameAsPrevious(same, prev, 0, 0) {
			t.Error("the same part painted again is reported different")
		}
		from = c.Mark()
		paintPartNamed(c, 21, 21)
		if c.SameAsPrevious(c.SpanSince(from), prev, 0, 0) {
			t.Error("a part painted a pixel lower is reported the same")
		}
		from = c.Mark()
		paintPartNamed(c, 21, 21)
		if !c.SameAsPrevious(c.SpanSince(from), prev, 0, 1) {
			t.Error("a part painted a pixel lower is not the previous one moved by a pixel")
		}
	})
}

// An invalid control's hit is part of what a copied span declared: a memo
// cannot replay the previous paint's hit list when only the invalid state
// changed.
func TestSameAsPreviousSeesInvalidChange(t *testing.T) {
	var canvas Canvas
	canvas.KeepPrevious(true)
	var prev Span
	paintPage(&canvas, 0, func(c *Canvas) {
		from := c.Mark()
		paintInvalidPart(c, 20, false)
		prev = c.SpanSince(from)
	})
	paintPage(&canvas, 0, func(c *Canvas) {
		from := c.Mark()
		paintInvalidPart(c, 20, true)
		if c.SameAsPrevious(c.SpanSince(from), prev, 0, 0) {
			t.Error("a hit that became invalid is reported as the previous paint")
		}
	})
}

func paintInvalidPart(canvas *Canvas, y float32, invalid bool) {
	canvas.Rounded(Rect{X: 10, Y: y, Width: 80, Height: 30}, 6, RGB(240, 240, 240))
	canvas.HitWithOptions(Item(int(y)+1), Rect{X: 10, Y: y, Width: 80, Height: 30}, "row", HitOptions{
		Role: RoleButton, Invalid: invalid,
	})
}

// TestMoveSinceMovesAQuadLabel pins that replaying a span at another place
// carries the label's quad, not only its rasterisation box.
func TestMoveSinceMovesAQuadLabel(t *testing.T) {
	var canvas Canvas
	quad := quadCorners()
	from := canvas.Mark()
	canvas.LabelQuad("moved", Rect{X: 4, Y: 5, Width: 60, Height: 18}, quad, TextStyle{Size: 12})
	canvas.moveSince(from, 40, -7)

	texts := canvas.Texts()
	if len(texts) != 1 {
		t.Fatalf("texts = %d, want 1", len(texts))
	}
	for corner, point := range quad.Points {
		want := Point{X: point.X + 40, Y: point.Y - 7}
		if !pointNear(texts[0].Quad[corner], want) {
			t.Fatalf("corner %d = %+v, want %+v", corner, texts[0].Quad[corner], want)
		}
	}
}

// The geometry and color a hit gives the platform text service are part of the
// span too: a memo cannot replay the previous hit texts when only that
// geometry changed.
func TestSameAsPreviousSeesHitTextChange(t *testing.T) {
	var canvas Canvas
	canvas.KeepPrevious(true)
	var prev Span
	paintPage(&canvas, 0, func(c *Canvas) {
		from := c.Mark()
		paintHitTextPart(c, 20, RGB(200, 0, 0))
		prev = c.SpanSince(from)
	})
	paintPage(&canvas, 0, func(c *Canvas) {
		from := c.Mark()
		paintHitTextPart(c, 20, RGB(0, 0, 200))
		if c.SameAsPrevious(c.SpanSince(from), prev, 0, 0) {
			t.Error("a hit whose text bounds changed is reported as the previous paint")
		}
	})
}

func paintHitTextPart(canvas *Canvas, y float32, color Color) {
	canvas.Rounded(Rect{X: 10, Y: y, Width: 80, Height: 30}, 6, RGB(240, 240, 240))
	canvas.HitWithOptions(Item(int(y)+1), Rect{X: 10, Y: y, Width: 80, Height: 30}, "row", HitOptions{
		Role: RoleTextField, TextBounds: Rect{X: 10, Y: y, Width: 80, Height: 20}, TextSize: 13, TextColor: color,
	})
}

// A replayed hit keeps the position-dependent pointer picture it declared: the
// sparse table it indexes into moves with the copy, past whatever the paint
// declared before it.
func TestReplayKeepsAPositionDependentCursorPicture(t *testing.T) {
	picture, err := NewCursorImage(1, 1, 0, 0, 1, []byte{0, 0, 0, 255})
	if err != nil {
		t.Fatal(err)
	}
	filler, err := NewCursorImage(1, 1, 0, 0, 1, []byte{255, 255, 255, 255})
	if err != nil {
		t.Fatal(err)
	}
	var canvas Canvas
	canvas.KeepPrevious(true)
	var span Span
	paintPage(&canvas, 0, func(c *Canvas) {
		from := c.Mark()
		c.HitWithOptions(Item(1), Rect{Width: 10, Height: 10}, "picture", HitOptions{
			Cursor: PointerCursorImage, CursorImageAt: func(Point) *CursorImage { return picture },
		})
		span = c.SpanSince(from)
	})
	paintPage(&canvas, 0, func(c *Canvas) {
		c.HitWithOptions(Item(2), Rect{Width: 10, Height: 10}, "filler", HitOptions{
			Cursor: PointerCursorImage, CursorImageAt: func(Point) *CursorImage { return filler },
		})
		if _, ok := c.Replay(span); !ok {
			t.Fatal("the hit could not be replayed")
		}
	})
	hits := canvas.Hits()
	for index := range hits {
		hit := &hits[index]
		imageAt := canvas.CursorImageAt(hit)
		switch hit.ID {
		case Item(1):
			if imageAt == nil || imageAt(Point{X: 4}) != picture {
				t.Fatalf("the replayed picture = %v, want the one it declared", imageAt)
			}
			return
		case Item(2):
			if imageAt == nil || imageAt(Point{}) != filler {
				t.Fatalf("the filler picture = %v", imageAt)
			}
		}
	}
	t.Fatal("the replayed hit is gone")
}

// A replayed hit keeps its own text geometry and pointer picture when what it
// replays did not start the paint: Hit.Text and Hit.CursorImageAt index the
// whole paint's lists, so a copy moves them by where the span began there and
// where it lands now, not by where it lands alone.
func TestReplayKeepsTheTextOfAHitAfterOthers(t *testing.T) {
	picture, err := NewCursorImage(1, 1, 0, 0, 1, []byte{0, 0, 0, 255})
	if err != nil {
		t.Fatal(err)
	}
	other, err := NewCursorImage(1, 1, 0, 0, 1, []byte{255, 255, 255, 255})
	if err != nil {
		t.Fatal(err)
	}
	before := func(c *Canvas) { // a field with text geometry and a pointer picture of its own
		c.HitWithOptions(Item(9), Rect{Width: 10, Height: 10}, "before", HitOptions{
			TextBounds: Rect{X: 1, Width: 1, Height: 1}, TextSize: 11,
			Cursor: PointerCursorImage, CursorImageAt: func(Point) *CursorImage { return other },
		})
	}
	var canvas Canvas
	canvas.KeepPrevious(true)
	var span Span
	paintPage(&canvas, 0, func(c *Canvas) {
		before(c)
		from := c.Mark()
		c.HitWithOptions(Item(1), Rect{X: 20, Width: 10, Height: 10}, "field", HitOptions{
			TextBounds: Rect{X: 22, Width: 5, Height: 5}, TextSize: 13,
			Cursor: PointerCursorImage, CursorImageAt: func(Point) *CursorImage { return picture },
		})
		span = c.SpanSince(from)
	})
	paintPage(&canvas, 0, func(c *Canvas) {
		before(c)
		before(c) // the copy lands later than it was painted
		if _, ok := c.Replay(span); !ok {
			t.Fatal("the hit could not be replayed")
		}
	})
	for index := range canvas.Hits() {
		hit := &canvas.Hits()[index]
		if hit.ID != Item(1) {
			continue
		}
		text, ok := canvas.HitText(hit)
		if !ok || text.Size != 13 || text.Bounds.X != 22 {
			t.Fatalf("the replayed hit's text = %+v (%v), want the one it declared", text, ok)
		}
		if imageAt := canvas.CursorImageAt(hit); imageAt == nil || imageAt(Point{}) != picture {
			t.Fatal("the replayed hit's pointer picture is not the one it declared")
		}
		return
	}
	t.Fatal("the replayed hit is missing")
}

func TestReplayPlainRowsPreservesMarks(t *testing.T) {
	var canvas Canvas
	canvas.KeepPrevious(true)
	bounds := Rect{X: 1, Y: 2, Width: 80, Height: 27}
	start := func(prefix bool) Mark {
		canvas.Reset()
		canvas.BeginFrame()
		canvas.Clip(Rect{Width: 120, Height: 90})
		canvas.PushLayer(2)
		canvas.PushFocusScope(Item(70))
		if prefix {
			canvas.Fill(bounds, RGB(1, 2, 3))
			canvas.HitWithLabel(Item(4), bounds, "prefix")
		} else {
			canvas.Label("prefix", bounds, TextStyle{Size: 12})
		}
		return canvas.Mark()
	}
	finish := func() { canvas.PopFocusScope(); canvas.PopLayer(); canvas.Unclip(); canvas.EndFrame() }
	first := start(false)
	canvas.Fill(bounds, RGB(10, 20, 30))
	canvas.order += 3
	canvas.Label("replay", bounds, TextStyle{Size: 13})
	canvas.HitWithLabel(Item(7), bounds, "row")
	part := canvas.SpanSince(first)
	finish()
	for i := range 5 {
		prefix := i%2 == 0
		from := start(prefix)
		if from.order != part.from.order {
			t.Fatal("test requires matching paint order")
		}
		next, ok := canvas.Replay(part)
		if !ok || next.from != from || next.to != canvas.Mark() || next.to.order-next.from.order != part.to.order-part.from.order {
			t.Fatal("incorrect origin or end of a copied row")
		}
		if canvas.Texts()[from.texts].Value != "replay" || canvas.Hits()[from.hits].ID != Item(7) || canvas.Rectangles()[from.rectangles].Color != RGB(10, 20, 30) {
			t.Fatal("row copied at wrong offset")
		}
		canvas.Fill(bounds, RGB(5, 5, 5))
		if canvas.Rectangles()[next.to.rectangles].Order <= canvas.Texts()[from.texts].Order {
			t.Fatal("paint order did not advance")
		}
		finish()
		part = next
	}
}

func BenchmarkReplayPlainRows(b *testing.B) {
	var c Canvas
	c.KeepPrevious(true)
	c.Reset()
	c.BeginFrame()
	var rows [32]Span
	for i := range rows {
		r := Rect{Y: float32(i * 32), Width: 160, Height: 32}
		start := c.Mark()
		c.Fill(r, RGB(1, 2, 3))
		c.Label("item", r, TextStyle{Size: 13})
		c.HitWithLabel(Item(i+1), r, "item")
		rows[i] = c.SpanSince(start)
	}
	c.EndFrame()
	for pass := 0; pass < 2; pass++ {
		n := 1
		if pass == 1 {
			b.ReportAllocs()
			b.ResetTimer()
			n = b.N
		}
		for range n {
			c.Reset()
			c.BeginFrame()
			for i := range rows {
				next, ok := c.Replay(rows[i])
				if !ok {
					b.Fatal("lost row")
				}
				rows[i] = next
			}
			c.EndFrame()
		}
	}
}
