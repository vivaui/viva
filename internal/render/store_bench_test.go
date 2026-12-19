package render

import (
	"testing"

	"github.com/vivaui/viva/internal/scene"
)

// Appending one shape to a large scene must stay a suffix update, not a full
// rebuild of every instance.
func BenchmarkStoreAppendTail(b *testing.B) {
	graph := scene.NewWithCapacity(10_001)
	for index := 0; index < 10000; index++ {
		graph.AddRectangle(graph.Root(), scene.Rect{X: float32(index)}, scene.Color{Alpha: 1})
	}
	var store Store
	if _, err := store.Apply(graph.DrainChanges(nil)); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		graph.AddRectangle(graph.Root(), scene.Rect{X: 1}, scene.Color{Alpha: 1})
		update, err := store.Apply(graph.DrainChanges(nil))
		if err != nil || update.Rebuild {
			b.Fatalf("append update = %+v, err %v", update, err)
		}
	}
}

// Replace the tail of a large page without rebuilding it. The separate
// middle edit fixture exercises a shifting suffix on every iteration.
func BenchmarkStoreDeleteAndAppend(b *testing.B) {
	graph := scene.NewWithCapacity(10_001)
	var id scene.ID
	for index := 0; index < 10000; index++ {
		next, _ := graph.AddRectangle(graph.Root(), scene.Rect{X: float32(index)}, scene.Color{Alpha: 1})
		if index == 9999 {
			id = next
		}
	}
	var store Store
	if _, err := store.Apply(graph.DrainChanges(nil)); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if !graph.Remove(id) {
			b.Fatal("remove failed")
		}
		next, ok := graph.AddRectangle(graph.Root(), scene.Rect{X: 1}, scene.Color{Alpha: 1})
		if !ok {
			b.Fatal("add failed")
		}
		id = next
		update, err := store.Apply(graph.DrainChanges(nil))
		if err != nil || update.Rebuild {
			b.Fatalf("delete and append update = %+v, err %v", update, err)
		}
	}
}

// Deleting one instance from a large page compacts the retained list and
// publishes a suffix shrink instead of re-flattening it.
func BenchmarkStoreDeleteShrink(b *testing.B) {
	graph := scene.NewWithCapacity(10_001)
	for index := range 10000 {
		graph.AddRectangle(graph.Root(), scene.Rect{X: float32(index)}, scene.Color{Alpha: 1})
	}
	var store Store
	changes := graph.DrainChanges(nil)
	if _, err := store.Apply(changes); err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		b.StopTimer()
		if !graph.Remove(store.Rectangles()[5000].ID) {
			b.Fatal("remove failed")
		}
		changes = graph.DrainChanges(changes[:0])
		b.StartTimer()
		update, err := store.Apply(changes)
		if err != nil || update.Rebuild || !update.Shrink || update.First != 5000 {
			b.Fatalf("delete update = %+v, err %v", update, err)
		}
		b.StopTimer()
		if _, ok := graph.InsertRoundedRectangle(graph.Root(), store.Rectangles()[4999].ID, scene.Rect{X: 5000}, scene.Color{Alpha: 1}, 0); !ok {
			b.Fatal("insert failed")
		}
		changes = graph.DrainChanges(changes[:0])
		if _, err := store.Apply(changes); err != nil {
			b.Fatal(err)
		}
		b.StartTimer()
	}
}

// Keep removing the actual middle instance, including after the first
// iteration. Reuse the change buffer the way the frame builder does.
func BenchmarkStoreMiddleEdits(b *testing.B) {
	for _, insert := range []bool{false, true} {
		name := "append"
		if insert {
			name = "insert"
		}
		b.Run(name, func(b *testing.B) {
			const count = 10000
			graph := scene.NewWithCapacity(count + 2)
			for range count {
				graph.AddRectangle(graph.Root(), scene.Rect{}, scene.Color{Alpha: 1})
			}
			var store Store
			changes := graph.DrainChanges(nil)
			if _, err := store.Apply(changes); err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			for b.Loop() {
				rects := store.Rectangles()
				at := len(rects) / 2
				if !graph.Remove(rects[at].ID) {
					b.Fatal("remove failed")
				}
				previous := rects[len(rects)-1].ID
				if insert {
					previous = rects[at-1].ID
				}
				if _, ok := graph.InsertRoundedRectangle(graph.Root(), previous, scene.Rect{}, scene.Color{Alpha: 1}, 0); !ok {
					b.Fatal("insert failed")
				}
				changes = graph.DrainChanges(changes[:0])
				update, err := store.Apply(changes)
				if err != nil || update.Rebuild || update.First != at || len(store.Rectangles()) != count {
					b.Fatalf("middle edit: %+v, %v", update, err)
				}
			}
		})
	}
}
