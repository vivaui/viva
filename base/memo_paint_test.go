package base

import (
	"testing"

	"github.com/vivaui/viva/gfx"
)

func TestMemoPaintSlotTransfer(t *testing.T) {
	var p Page
	var a, b memoEntry
	c := testCanvas()
	c.Reset()
	mark := c.Mark()
	c.Label("before", Rect{Width: 55, Height: 20}, gfx.TextStyle{Size: 12})
	span := c.SpanSince(mark)
	p.recordPaint(&a, span)
	slot := a.paint
	p.releasePaint(&a)
	if a.paint != nil || !a.previousSpan().Empty() {
		t.Fatal("culled row still has paint")
	}
	p.clearPaintLists(c)
	p.recordPaint(&b, span)
	if b.paint != slot || *b.previousSpan() != span || b.paint.next != nil {
		t.Fatal("slot not transferred")
	}
	p.recordPaint(&a, span)
	if a.paint == b.paint {
		t.Fatal("paint shared by two live rows")
	}
	p.releasePaint(&a)
	p.releasePaint(&b)
	p.clearPaintLists(c)
	p.clearPaintLists(c)
	if p.sparePaint != nil || p.recycledPaint != nil {
		t.Fatal("unused paint retained")
	}
}
