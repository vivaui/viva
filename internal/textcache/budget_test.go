package textcache

import (
	"fmt"
	"strings"
	"testing"
)

func textHeld(cache *Cache[int]) int {
	total := 0
	for i := range cache.entries {
		total += cap(cache.entries[i].text)
	}
	return total
}

// Typing in a long line stores the whole line again for every key.
func TestTypingInALongLineKeepsABoundedAmountOfText(t *testing.T) {
	live := 0
	cache := New(512, func(int) { live-- })
	label := Key{Value: "a label in view"}
	cache.Put(label, 0)
	live++
	line := strings.Repeat("x", 4000)
	for range 5000 {
		line += "y"
		cache.Put(Key{Value: line}, 0)
		live++
		if _, ok := cache.Get(Key{Value: line}); !ok {
			t.Fatal("the line just stored was dropped")
		}
		if _, ok := cache.Get(label); !ok {
			t.Fatal("the label in view was dropped")
		}
	}
	if held := textHeld(cache); held > 2*textBudget {
		t.Fatalf("%d bytes of text held", held)
	}
	if live != cache.Len() {
		t.Fatalf("%d values live for %d entries", live, cache.Len())
	}
}

func TestLongLinesDoNotFlushTheReusedOnes(t *testing.T) {
	cache := New[int](64, nil)
	reused := make([]Key, 32)
	for i := range reused {
		reused[i] = Key{Value: fmt.Sprintf("reused %d", i)}
		cache.Put(reused[i], i)
	}
	for i := range 64 { // push the labels out of the window, into the main cache
		cache.Put(Key{Value: fmt.Sprintf("filler %d", i)}, i)
	}
	for _, key := range reused {
		cache.Get(key)
	}
	for i := range 500 {
		cache.Put(Key{Value: fmt.Sprintf("%d%s", i, strings.Repeat("z", 40000))}, i)
	}
	for _, key := range reused {
		if _, ok := cache.Get(key); !ok {
			t.Fatalf("%q was flushed by long lines", key.Value)
		}
	}
}

func TestAFewEnormousLinesStayWarm(t *testing.T) {
	cache := New[int](512, nil)
	keys := make([]Key, textFloor)
	for i := range keys {
		keys[i] = Key{Value: fmt.Sprintf("%d%s", i, strings.Repeat("w", textBudget))}
		cache.Put(keys[i], i)
	}
	for _, key := range keys {
		if _, ok := cache.Get(key); !ok {
			t.Fatal("a line in view has to be shaped again for every frame")
		}
	}
}
