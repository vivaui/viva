package gallery

import (
	"runtime"
	"testing"
	"weak"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/componentdemo"
)

func TestCatalogDoesNotRetainRetiredExample(t *testing.T) {
	s := New()
	defer s.Close()
	retired := func() weak.Pointer[componentdemo.State] {
		if !s.Open("accordion") {
			t.Fatal("accordion missing")
		}
		var c gfx.Canvas
		s.Paint(&c, gfx.Size{Width: DefaultWidth, Height: DefaultHeight})
		ref := weak.Make(s.live[0].demo)
		s.openPage(0)
		return ref
	}()
	for range 3 {
		runtime.GC()
	}
	if retired.Value() != nil {
		t.Fatal("the closed example is still reachable")
	}
	runtime.KeepAlive(s)
}
