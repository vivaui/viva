package linux

import (
	"testing"

	"github.com/vivaui/viva/text"
)

func TestGTKPreeditClauseKeepsPangoAttributes(t *testing.T) {
	g, err := loadGTK()
	if err != nil {
		t.Skipf("GTK runtime unavailable: %v", err)
	}
	var newList func() uintptr
	var background func(uint16, uint16, uint16) uintptr
	var insert func(uintptr, uintptr)
	if !g.lookup(&newList, "pango_attr_list_new") ||
		!g.lookup(&background, "pango_attr_background_new") ||
		!g.lookup(&insert, "pango_attr_list_insert") {
		t.Fatal("Pango attribute constructors are missing")
	}
	attrs := newList()
	defer g.attrListUnref(attrs)
	ime := gtkIME{g: g}
	if _, ok := ime.clause(attrs, "银河"); ok {
		t.Fatal("an empty attribute list selected a preedit clause")
	}
	attribute := background(0xffff, 0xffff, 0xffff)
	indices := (*struct {
		class      uintptr
		start, end uint32
	})(unsafePointer(attribute))
	indices.start = uint32(len("银"))
	indices.end = uint32(len("银河"))
	insert(attrs, attribute)
	for i := 0; i < 2; i++ {
		if got, ok := ime.clause(attrs, "银河"); !ok || got != (text.Range{Start: 1, End: 2}) {
			t.Fatalf("reading clause %d: got %#v, present=%t", i+1, got, ok)
		}
	}
}
