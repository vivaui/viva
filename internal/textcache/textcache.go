// Package textcache holds what a backend's text engine has shaped for a line, so a
// width, a caret, a click and a draw of the same line shape it once.
//
// A working set within capacity stays warm without allocations. A Window TinyLFU
// admission policy keeps oversized scans from flushing every reused line: recent
// lines enter an LRU window and compete by frequency for the main cache's
// probationary segment. Reused main entries move to a protected LRU segment,
// so approximate frequency estimates cannot evict them before another main hit.
// Admission tracking starts only when the resident budget is exceeded. Frequency
// history is bounded and ages with requests, without background work.
// Lines are bounded by their text as well as their number: what a backend keeps
// for a line grows with its length, and typing in a long line shapes it whole
// for every key.
// Not safe for concurrent use; the owning engine serializes access.
package textcache

import (
	"hash/maphash"
	"math"
	"math/bits"
)

// textBudget is how many bytes of text the cached lines may add up to. It is
// above what a 4K screen full of small text shows, at two sizes when the display
// is scaled, so a page's own lines stay warm.
const textBudget = 256 << 10

// textFloor is how many lines stay whatever their length, so a few enormous ones
// in view are not shaped again for every frame.
const textFloor = 16

// FaceTabular marks OpenType tabular numerals (tnum) in Key.Face.
// Packing it into Face keeps Key and cacheKey at four fields so Go's SSA
// scalar-replaces both in Cache.Get without stack copies.
const FaceTabular uint32 = 1 << 16

// PackFace combines a 16-bit font face and the tabular-numerals flag into Key.Face.
func PackFace(face uint16, tabular bool) uint32 {
	if tabular {
		return uint32(face) | FaceTabular
	}
	return uint32(face)
}

// Key names one shaped line.
type Key struct {
	Value        string
	Size, Weight float32
	Face         uint32
}

type cacheKey struct {
	value        string
	size, weight uint32
	face         uint32
}

func (key Key) identity() cacheKey {
	size, weight := key.Size, key.Weight
	if size == 0 {
		size = 0
	}
	if weight == 0 {
		weight = 0
	}
	return cacheKey{value: key.Value, size: math.Float32bits(size), weight: math.Float32bits(weight), face: key.Face}
}

// Cache maps keys to a platform's shaped lines.
type Cache[V any] struct {
	// Buckets and collision links name slots, never caller-owned strings.
	// The resident bound is known at construction, so the index never grows.
	buckets   []int
	entries   []entry[V]
	window    queue
	main      queue
	protected queue
	free      int
	limit     int
	release   func(V)
	seed      maphash.Seed
	// hashTransform lets tests replay a captured collision distribution.
	hashTransform func(uint64) uint64
	frequency     frequencySketch
	admission     bool
	// text and windowText are the bytes of text in all entries and in the window.
	text, windowText int
}

type entry[V any] struct {
	text         []byte
	size, weight uint32
	face         uint32
	collision    int
	value        V
	hash         uint64
	prev, next   int
	window       bool
	protected    bool
	epoch        uint32
}

type queue struct {
	head, tail int
	length     int
}

// New returns a cache that keeps up to 2*limit entries, fewer when their text is
// long. release, when not nil, is
// called once for each value the cache drops, so a native handle is freed with it.
func New[V any](limit int, release func(V)) *Cache[V] {
	limit = max(limit, 1)
	cache := &Cache[V]{
		// Four buckets per slot keep hot lookups short even at full occupancy.
		buckets: make([]int, 1<<bits.Len(uint(8*limit-1))),
		entries: make([]entry[V], 2*limit+1),
		limit:   limit, release: release, seed: maphash.MakeSeed(),
	}
	cache.resetFree()
	return cache
}

// Get is the value stored for key.
func (cache *Cache[V]) Get(key Key) (V, bool) {
	identity := key.identity()
	hash := cache.hash(identity)
	if index := cache.find(identity, hash); index != 0 {
		stored := &cache.entries[index]
		if cache.admission {
			cache.frequency.record(stored.hash)
			stored.epoch = cache.frequency.epoch
		}
		cache.touch(index)
		return stored.value, true
	}
	if cache.admission {
		cache.frequency.record(hash)
	}
	var zero V
	return zero, false
}

// Put stores value for key. The key's string is copied, so the caller may pass text
// that aliases a buffer it reuses. A value already stored for key is released.
// The new value stays resident until another Put or Clear, even when admission
// rejects an older line; a backend can use the newly shaped line immediately.
func (cache *Cache[V]) Put(key Key, value V) {
	identity := key.identity()
	hash := cache.hash(identity)
	if index := cache.find(identity, hash); index != 0 {
		stored := &cache.entries[index]
		cache.drop(stored.value)
		stored.value = value
		stored.epoch = cache.frequency.epoch
		cache.touch(index)
		return
	}
	if cache.window.length == cache.limit {
		candidate := cache.window.tail
		if cache.main.length+cache.protected.length < cache.limit {
			cache.admit(candidate)
		} else {
			if !cache.admission {
				if cache.frequency.counters == nil {
					cache.frequency = newFrequencySketch(2 * cache.limit)
				}
				cache.admission = true
				cache.frequency.record(hash)
			}
			victim := cache.main.tail
			if cache.score(candidate) > cache.score(victim) {
				cache.evict(victim)
				cache.admit(candidate)
			} else {
				cache.evict(candidate)
			}
		}
	}
	index := cache.free
	cache.free = cache.entries[index].next
	// Reuse the evicted slot's storage, without pinning an exceptional
	// document-sized line after a return to ordinary short labels.
	buf := cache.entries[index].text
	if cap(buf) > 4*len(identity.value) && cap(buf) > 256 {
		buf = nil
	}
	bucket := hash & uint64(len(cache.buckets)-1)
	cache.entries[index] = entry[V]{
		text: append(buf[:0], identity.value...), size: identity.size, weight: identity.weight,
		face: identity.face, collision: cache.buckets[bucket],
		value: value, hash: hash, window: true,
		epoch: cache.frequency.epoch,
	}
	cache.buckets[bucket] = index
	cache.pushFront(&cache.window, index)
	cache.text += len(identity.value)
	cache.windowText += len(identity.value)
	cache.fitText()
}

// fitText drops lines until their text is within its budget. The segment holding
// more of it gives up its oldest line, so a run of long new lines does not flush
// the short reused ones, and never the line just stored.
func (cache *Cache[V]) fitText() {
	for cache.text > textBudget && cache.Len() > textFloor {
		switch {
		case cache.window.length > 1 && cache.windowText >= cache.text-cache.windowText:
			cache.evict(cache.window.tail)
		case cache.main.length > 0:
			cache.evict(cache.main.tail)
		case cache.protected.length > 0:
			cache.evict(cache.protected.tail)
		default:
			cache.evict(cache.window.tail)
		}
	}
}

// A hash narrows the search only. The full identity decides every hit,
// including face, signed-zero normalization and non-finite weights.
func (cache *Cache[V]) find(key cacheKey, hash uint64) int {
	for i := cache.buckets[hash&uint64(len(cache.buckets)-1)]; i != 0; {
		e := &cache.entries[i]
		if e.hash == hash && e.size == key.size && e.weight == key.weight && e.face == key.face && string(e.text) == key.value {
			return i
		}
		i = e.collision
	}
	return 0
}

func (cache *Cache[V]) hash(key cacheKey) uint64 {
	hash := maphash.Comparable(cache.seed, key)
	if cache.hashTransform != nil {
		return cache.hashTransform(hash)
	}
	return hash
}

func (cache *Cache[V]) score(index int) uint8 {
	stored := &cache.entries[index]
	if cache.frequency.epoch-stored.epoch >= frequencyBits {
		return 0
	}
	return cache.frequency.estimate(stored.hash)
}

func (cache *Cache[V]) touch(index int) {
	queue := &cache.main
	if cache.entries[index].window {
		queue = &cache.window
	} else if cache.entries[index].protected {
		queue = &cache.protected
	} else if protectedLimit := cache.limit * 4 / 5; protectedLimit > 0 {
		cache.remove(&cache.main, index)
		if cache.protected.length == protectedLimit {
			demoted := cache.protected.tail
			cache.remove(&cache.protected, demoted)
			cache.entries[demoted].protected = false
			cache.pushFront(&cache.main, demoted)
		}
		cache.entries[index].protected = true
		cache.pushFront(&cache.protected, index)
		return
	}
	if queue.head != index {
		cache.remove(queue, index)
		cache.pushFront(queue, index)
	}
}

func (cache *Cache[V]) admit(index int) {
	cache.remove(&cache.window, index)
	cache.entries[index].window = false
	cache.windowText -= len(cache.entries[index].text)
	cache.pushFront(&cache.main, index)
}

func (cache *Cache[V]) evict(index int) {
	stored := &cache.entries[index]
	queue := &cache.main
	cache.text -= len(stored.text)
	if stored.window {
		queue = &cache.window
		cache.windowText -= len(stored.text)
	} else if stored.protected {
		queue = &cache.protected
	}
	cache.remove(queue, index)
	link := &cache.buckets[stored.hash&uint64(len(cache.buckets)-1)]
	for *link != index {
		link = &cache.entries[*link].collision
	}
	*link = stored.collision
	cache.drop(stored.value)
	text := stored.text[:0]
	if cap(text) > 256 {
		text = nil // an empty slot may stay empty
	}
	*stored = entry[V]{next: cache.free, text: text}
	cache.free = index
}

func (cache *Cache[V]) pushFront(queue *queue, index int) {
	stored := &cache.entries[index]
	stored.prev = 0
	stored.next = queue.head
	if queue.head != 0 {
		cache.entries[queue.head].prev = index
	} else {
		queue.tail = index
	}
	queue.head = index
	queue.length++
}

func (cache *Cache[V]) remove(queue *queue, index int) {
	stored := &cache.entries[index]
	if stored.prev != 0 {
		cache.entries[stored.prev].next = stored.next
	} else {
		queue.head = stored.next
	}
	if stored.next != 0 {
		cache.entries[stored.next].prev = stored.prev
	} else {
		queue.tail = stored.prev
	}
	queue.length--
}

func (cache *Cache[V]) drop(value V) {
	if cache.release != nil {
		cache.release(value)
	}
}

// Clear releases every entry: the font set or the display scale changed and no
// shaped line is valid.
func (cache *Cache[V]) Clear() {
	for _, head := range cache.buckets {
		for i := head; i != 0; i = cache.entries[i].collision {
			cache.drop(cache.entries[i].value)
		}
	}
	clear(cache.buckets)
	clear(cache.entries)
	cache.window = queue{}
	cache.main = queue{}
	cache.protected = queue{}
	cache.text, cache.windowText = 0, 0
	cache.resetFree()
	cache.frequency.clear()
	cache.admission = false
}

func (cache *Cache[V]) resetFree() {
	cache.free = 1
	for index := 1; index < len(cache.entries)-1; index++ {
		cache.entries[index].next = index + 1
	}
}

// Len is the number of entries held.
func (cache *Cache[V]) Len() int {
	return cache.window.length + cache.main.length + cache.protected.length
}
