//go:build darwin || linux || windows

package capi

import (
	"runtime"
	"strings"
	"testing"
	"unsafe"
)

func pinnedBytes(snapshot *borrowedSnapshot) string {
	if snapshot == nil {
		return ""
	}
	return string(snapshot.data)
}

func snapshotTypedAddress(snapshot *borrowedSnapshot) uintptr {
	if snapshot == nil || len(snapshot.data) == 0 {
		return 0
	}
	return uintptr(unsafe.Pointer(&snapshot.data[0]))
}

func TestBorrowArenaSnapshotSurvivesGCAndReleases(t *testing.T) {
	base := liveBorrowPins.Load()
	value := "Ada 你好 " + strings.Repeat("z", 64)
	var arena borrowArena
	defer arena.release()

	first, code := arena.snapshot(value)
	if code != statusOK || first == nil {
		t.Fatalf("first snapshot = %v, %s", first, Status(code))
	}
	firstPtr := first.ptr()
	firstTyped := snapshotTypedAddress(first)
	if firstPtr != firstTyped {
		t.Fatalf("first ABI address = %#x, typed slice address = %#x", firstPtr, firstTyped)
	}
	if first.length() != uint32(len(value)) || pinnedBytes(first) != value {
		t.Fatalf("first snapshot = len %d %q, want %q", first.length(), pinnedBytes(first), value)
	}
	if got := liveBorrowPins.Load(); got != base+1 {
		t.Fatalf("live pins after first snapshot = %d, want %d", got, base+1)
	}
	for i := 0; i < 16; i++ {
		runtime.GC()
		if first.ptr() != firstPtr || snapshotTypedAddress(first) != firstTyped {
			t.Fatalf("first snapshot moved after GC %d: ABI %#x -> %#x, typed %#x -> %#x",
				i, firstPtr, first.ptr(), firstTyped, snapshotTypedAddress(first))
		}
		if got := pinnedBytes(first); got != value {
			t.Fatalf("first snapshot after GC %d = %q, want %q", i, got, value)
		}
		runtime.KeepAlive(first)
	}

	second, code := arena.snapshot(value)
	if code != statusOK || second == nil {
		t.Fatalf("second snapshot = %v, %s", second, Status(code))
	}
	secondTyped := snapshotTypedAddress(second)
	if second.ptr() == 0 || second.ptr() != secondTyped || second.ptr() == firstPtr || secondTyped == firstTyped {
		t.Fatalf("repeated read did not get an independent snapshot: first=%#x/%#x second=%#x/%#x",
			firstPtr, firstTyped, second.ptr(), secondTyped)
	}
	runtime.GC()
	if got := pinnedBytes(first); got != value {
		t.Fatalf("first snapshot after second read and GC = %q, want %q", got, value)
	}
	if got := pinnedBytes(second); got != value {
		t.Fatalf("second snapshot = %q, want %q", got, value)
	}
	if got := liveBorrowPins.Load(); got != base+2 {
		t.Fatalf("live pins after two snapshots = %d, want %d", got, base+2)
	}

	arena.release()
	arena.release()
	if first.ptr() != 0 || first.length() != 0 || first.data != nil ||
		second.ptr() != 0 || second.length() != 0 || second.data != nil {
		t.Fatalf("released snapshots still expose data: first=%#x/%d/%v second=%#x/%d/%v",
			first.ptr(), first.length(), first.data != nil, second.ptr(), second.length(), second.data != nil)
	}
	if len(arena.spans) != 0 || arena.total != 0 {
		t.Fatalf("released arena retained spans=%d total=%d", len(arena.spans), arena.total)
	}
	if got := liveBorrowPins.Load(); got != base {
		t.Fatalf("live pins after release = %d, want %d", got, base)
	}
}

func TestBorrowArenaEmptyValueTakesNoSnapshot(t *testing.T) {
	base := liveBorrowPins.Load()
	var arena borrowArena
	defer arena.release()
	snapshot, code := arena.snapshot("")
	if code != statusOK || snapshot != nil {
		t.Fatalf("empty snapshot = %v, %s; want nil, ok", snapshot, Status(code))
	}
	if len(arena.spans) != 0 || arena.total != 0 {
		t.Fatalf("empty snapshot retained spans=%d total=%d", len(arena.spans), arena.total)
	}
	if got := liveBorrowPins.Load(); got != base {
		t.Fatalf("live pins after empty snapshot = %d, want %d", got, base)
	}
}

func TestBorrowArenaSnapshotCountLimit(t *testing.T) {
	base := liveBorrowPins.Load()
	var arena borrowArena
	defer arena.release()

	snapshots := make([]*borrowedSnapshot, 0, maxBorrowSpans)
	for i := 0; i < maxBorrowSpans; i++ {
		snapshot, code := arena.snapshot("x")
		if code != statusOK || snapshot == nil {
			t.Fatalf("snapshot %d = %v, %s; want ok", i+1, snapshot, Status(code))
		}
		snapshots = append(snapshots, snapshot)
	}
	if got := len(arena.spans); got != maxBorrowSpans {
		t.Fatalf("snapshot count at cap = %d, want %d", got, maxBorrowSpans)
	}
	if got := arena.total; got != maxBorrowSpans {
		t.Fatalf("borrowed bytes at snapshot cap = %d, want %d", got, maxBorrowSpans)
	}
	if got := liveBorrowPins.Load(); got != base+maxBorrowSpans {
		t.Fatalf("live pins at snapshot cap = %d, want %d", got, base+maxBorrowSpans)
	}

	// An empty read creates no snapshot and must stay free even at the cap.
	if empty, code := arena.snapshot(""); code != statusOK || empty != nil {
		t.Fatalf("empty snapshot at cap = %v, %s; want nil, ok", empty, Status(code))
	}

	rejected, code := arena.snapshot("y")
	if code != statusLimit || rejected != nil {
		t.Fatalf("snapshot past cap = %v, %s; want nil, limit", rejected, Status(code))
	}
	if got := len(arena.spans); got != maxBorrowSpans {
		t.Fatalf("snapshot count after rejection = %d, want %d", got, maxBorrowSpans)
	}
	if got := arena.total; got != maxBorrowSpans {
		t.Fatalf("borrowed bytes after rejection = %d, want %d", got, maxBorrowSpans)
	}
	if got := liveBorrowPins.Load(); got != base+maxBorrowSpans {
		t.Fatalf("live pins after rejection = %d, want %d", got, base+maxBorrowSpans)
	}
	for i, snapshot := range snapshots {
		if snapshot.ptr() == 0 || snapshot.ptr() != snapshotTypedAddress(snapshot) || pinnedBytes(snapshot) != "x" {
			t.Fatalf("snapshot %d corrupted at cap: ptr=%#x typed=%#x value=%q",
				i+1, snapshot.ptr(), snapshotTypedAddress(snapshot), pinnedBytes(snapshot))
		}
	}

	arena.release()
	arena.release()
	if got := liveBorrowPins.Load(); got != base {
		t.Fatalf("live pins after releasing %d snapshots = %d, want %d", maxBorrowSpans, got, base)
	}
	for i, snapshot := range snapshots {
		if snapshot.ptr() != 0 || snapshot.length() != 0 || snapshot.data != nil {
			t.Fatalf("released snapshot %d still exposes data: ptr=%#x len=%d data=%v",
				i+1, snapshot.ptr(), snapshot.length(), snapshot.data != nil)
		}
	}
}

func TestBorrowArenaByteBudgetLimits(t *testing.T) {
	base := liveBorrowPins.Load()
	var arena borrowArena
	defer arena.release()

	tooBig := strings.Repeat("a", maxBorrowBytes+1)
	if snapshot, code := arena.snapshot(tooBig); code != statusLimit || snapshot != nil {
		t.Fatalf("oversize snapshot = %v, %s; want nil, limit", snapshot, Status(code))
	}
	if len(arena.spans) != 0 || arena.total != 0 || liveBorrowPins.Load() != base {
		t.Fatalf("oversize snapshot left state: spans=%d total=%d pins=%d",
			len(arena.spans), arena.total, liveBorrowPins.Load())
	}

	chunks := maxScopeBorrowBytes / maxBorrowBytes
	value := strings.Repeat("b", maxBorrowBytes)
	first := ""
	for i := 0; i < chunks; i++ {
		snapshot, code := arena.snapshot(value)
		if code != statusOK || snapshot == nil {
			t.Fatalf("chunk %d = %v, %s; want ok", i+1, snapshot, Status(code))
		}
		if i == 0 {
			first = pinnedBytes(snapshot)
		}
	}
	if arena.total != maxScopeBorrowBytes {
		t.Fatalf("borrowed bytes = %d, want %d", arena.total, maxScopeBorrowBytes)
	}
	if got := liveBorrowPins.Load(); got != base+int64(chunks) {
		t.Fatalf("live pins at byte budget = %d, want %d", got, base+int64(chunks))
	}

	if snapshot, code := arena.snapshot("c"); code != statusLimit || snapshot != nil {
		t.Fatalf("snapshot over byte budget = %v, %s; want nil, limit", snapshot, Status(code))
	}
	if snapshot, code := arena.snapshot(""); code != statusOK || snapshot != nil {
		t.Fatalf("empty snapshot over byte budget = %v, %s; want nil, ok", snapshot, Status(code))
	}
	if first != value {
		t.Fatalf("first pinned chunk len = %d, want %d", len(first), len(value))
	}

	arena.release()
	if got := liveBorrowPins.Load(); got != base {
		t.Fatalf("live pins after byte-budget release = %d, want %d", got, base)
	}
}

func TestPinnedEditEventPinsAndReleases(t *testing.T) {
	base := liveBorrowPins.Load()
	value := "你好 Ada"
	pinned := newPinnedEditEvent(17, editSubmit, value)
	if pinned.ev == nil || pinned.ev.Size != abiSizeVivaEditEvent || pinned.ev.Key != 17 || pinned.ev.Action != editSubmit {
		t.Fatalf("edit event header = %+v", pinned.ev)
	}
	if pinned.value == nil {
		t.Fatal("edit event value snapshot is nil")
	}
	valueSnapshot := pinned.value
	valueTyped := snapshotTypedAddress(valueSnapshot)
	if pinned.ev.Value.Len != uint32(len(value)) || pinned.ev.Value.Len != uint32(len(valueSnapshot.data)) ||
		pinned.ev.Value.Data == 0 || pinned.ev.Value.Data != valueTyped {
		t.Fatalf("edit event value span = ABI %#x/%d typed %#x/%d, want %d bytes",
			pinned.ev.Value.Data, pinned.ev.Value.Len, valueTyped, len(valueSnapshot.data), len(value))
	}
	evPtr := uintptr(unsafe.Pointer(pinned.ev))
	valuePtr := pinned.ev.Value.Data
	if got := liveBorrowPins.Load(); got != base+2 {
		t.Fatalf("live pins with edit event and value = %d, want %d", got, base+2)
	}
	for i := 0; i < 16; i++ {
		runtime.GC()
		if uintptr(unsafe.Pointer(pinned.ev)) != evPtr || pinned.ev.Value.Data != valuePtr ||
			snapshotTypedAddress(pinned.value) != valueTyped {
			t.Fatalf("edit event moved after GC %d: event %#x->%#x value %#x->%#x typed %#x->%#x",
				i, evPtr, uintptr(unsafe.Pointer(pinned.ev)), valuePtr, pinned.ev.Value.Data,
				valueTyped, snapshotTypedAddress(pinned.value))
		}
		got := pinnedBytes(pinned.value)
		if got != value {
			t.Fatalf("edit event value after GC %d = %q, want %q", i, got, value)
		}
		if pinned.ev.Value.Len != uint32(len(pinned.value.data)) {
			t.Fatalf("edit event value length after GC %d = %d, typed len = %d",
				i, pinned.ev.Value.Len, len(pinned.value.data))
		}
		runtime.KeepAlive(pinned)
	}
	pinned.release()
	pinned.release()
	if pinned.ev != nil || pinned.value != nil || valueSnapshot.data != nil || valueSnapshot.ptr() != 0 {
		t.Fatalf("released edit event retained references: ev=%v value=%v data=%v ptr=%#x",
			pinned.ev, pinned.value, valueSnapshot.data != nil, valueSnapshot.ptr())
	}
	if got := liveBorrowPins.Load(); got != base {
		t.Fatalf("live pins after edit event release = %d, want %d", got, base)
	}

	empty := newPinnedEditEvent(5, editCancel, "")
	if empty.ev == nil || empty.ev.Value.Data != 0 || empty.ev.Value.Len != 0 {
		t.Fatalf("empty edit event value = %#x/%d, want zero span", empty.ev.Value.Data, empty.ev.Value.Len)
	}
	if got := liveBorrowPins.Load(); got != base+1 {
		t.Fatalf("live pins with empty edit event = %d, want %d", got, base+1)
	}
	empty.release()
	empty.release()
	if got := liveBorrowPins.Load(); got != base {
		t.Fatalf("live pins after empty edit event release = %d, want %d", got, base)
	}
}

func TestPinnedBorrowsReleaseOnEarlyExit(t *testing.T) {
	base := liveBorrowPins.Load()
	func() {
		var arena borrowArena
		defer arena.release()
		if _, code := arena.snapshot("early exit"); code != statusOK {
			t.Fatalf("snapshot on early-exit path: %s", Status(code))
		}
		pinned := newPinnedEditEvent(1, editCancel, "event")
		defer pinned.release()
		if liveBorrowPins.Load() != base+3 {
			t.Fatalf("live pins before early exit = %d, want %d", liveBorrowPins.Load(), base+3)
		}
		return
	}()
	if got := liveBorrowPins.Load(); got != base {
		t.Fatalf("live pins after early exit = %d, want %d", got, base)
	}
}

func TestPinnedBorrowsReleaseOnPanic(t *testing.T) {
	base := liveBorrowPins.Load()
	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("expected panic")
			}
		}()
		var arena borrowArena
		defer arena.release()
		if _, code := arena.snapshot("panic path"); code != statusOK {
			t.Fatalf("snapshot on panic path: %s", Status(code))
		}
		pinned := newPinnedEditEvent(1, editSubmit, "event")
		defer pinned.release()
		if liveBorrowPins.Load() != base+3 {
			t.Fatalf("live pins before panic = %d, want %d", liveBorrowPins.Load(), base+3)
		}
		panic("boom")
	}()
	if got := liveBorrowPins.Load(); got != base {
		t.Fatalf("live pins after panic = %d, want %d", got, base)
	}
}
