package textcache

import "testing"

func TestTabularKeyIsDistinctAndZeroAlloc(t *testing.T) {
	cache := New[int](8, nil)
	prop := Key{Value: "11111", Size: 14, Weight: 0, Face: PackFace(0, false)}
	tab := Key{Value: "11111", Size: 14, Weight: 0, Face: PackFace(0, true)}
	faceProp := Key{Value: "11111", Size: 14, Weight: 0, Face: PackFace(2, false)}
	faceTab := Key{Value: "11111", Size: 14, Weight: 0, Face: PackFace(2, true)}
	cache.Put(prop, 1)
	cache.Put(tab, 2)
	cache.Put(faceProp, 3)
	cache.Put(faceTab, 4)
	for _, tc := range []struct {
		name string
		key  Key
		want int
	}{
		{"proportional", prop, 1},
		{"tabular", tab, 2},
		{"face proportional", faceProp, 3},
		{"face tabular", faceTab, 4},
	} {
		if v, ok := cache.Get(tc.key); !ok || v != tc.want {
			t.Fatalf("%s entry = (%d, %v), want (%d, true)", tc.name, v, ok, tc.want)
		}
	}
	if allocs := testing.AllocsPerRun(100, func() {
		if _, ok := cache.Get(tab); !ok {
			t.Fatal("missing tabular entry")
		}
		if _, ok := cache.Get(faceTab); !ok {
			t.Fatal("missing face tabular entry")
		}
	}); allocs != 0 {
		t.Fatalf("tabular hit allocated %v times", allocs)
	}
}
