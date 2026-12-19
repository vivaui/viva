package textcache

import (
	"strings"
	"testing"
)

func TestOversizedScanReusesKeyStorage(t *testing.T) {
	cache := New[int](32, nil)
	keys := workingSet(256)
	for range 8 {
		queryLines(cache, keys)
	}
	if n := testing.AllocsPerRun(50, func() { queryLines(cache, keys) }); n != 0 {
		t.Fatalf("fixed-width key churn allocated %v objects per frame", n)
	}
}

func TestCollidingKeysStayDistinctAcrossEviction(t *testing.T) {
	var released [200]int
	c := New[int](4, func(v int) { released[v]++ })
	c.hashTransform = func(uint64) uint64 { return 1 }
	keys := workingSet(len(released))
	for i, key := range keys {
		if _, found := c.Get(key); found {
			t.Fatal("collision caused a false hit")
		}
		c.Put(key, i)
		for j := 0; j <= i; j++ {
			v, found := c.Get(keys[j])
			if found != (released[j] == 0) || found && v != j {
				t.Fatalf("key %d after insert %d: %d, %t", j, i, v, found)
			}
		}
	}
	c.Clear()
	for i, n := range released {
		if n != 1 {
			t.Fatalf("released %d %d times", i, n)
		}
	}
}

func TestKeyStorageReleasesLongLines(t *testing.T) {
	c := New[int](1, nil)
	for i := range 2 {
		c.Put(Key{Value: strings.Repeat("x", 1<<18) + string(rune('a'+i))}, i)
	}
	// A protected resident remains entitled to its bytes. Check the actual
	// replacement slot, independently of which long key won admission.
	c.Put(Key{Value: "short"}, 2)
	if slot := &c.entries[c.window.head]; string(slot.text) != "short" || cap(slot.text) > 1024 {
		t.Fatal("kept oversized key storage after eviction")
	}
	c.Clear()
	for i := range c.entries {
		if c.entries[i].text != nil {
			t.Fatal("cleared cache retained key storage")
		}
	}
}
