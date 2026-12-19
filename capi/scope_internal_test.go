//go:build darwin || linux || windows

package capi

import (
	"runtime"
	"testing"
	"unsafe"

	"github.com/vivaui/viva/ui"
)

func TestDispatchRejectsForeignThread(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	s := &scope{thread: appThreadID()}
	ctx := registerScope(s)
	defer unregisterScope(s)
	result := make(chan [2]int32, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		result <- [2]int32{
			dispatchThread(ctx, opText, nil, nil, appThreadID()),
			dispatchThread(ctx, opText, nil, nil, 0),
		}
	}()
	if got := <-result; got != [2]int32{statusWrongThread, statusWrongThread} {
		t.Fatalf("explicit and fallback thread checks: %v", got)
	}
}

func TestAnchorTableLifetime(t *testing.T) {
	outer, inner := new(scope), new(scope)
	outer.recordAnchor(7, ui.Box{})
	inner.recordAnchor(9, ui.Box{})
	if _, ok := outer.anchor(9); ok {
		t.Fatal("nested declaration leaked into parent")
	}
	inner.releaseAnchors()
	if _, ok := outer.anchor(7); !ok {
		t.Fatal("nested release cleared parent")
	}
	outer.releaseAnchors()
	outer.recordAnchor(11, ui.Box{})
	defer outer.releaseAnchors()
	if len(outer.anchors) != 1 {
		t.Fatal("stale anchor survived release")
	}
}

func TestDisplayTextOwnershipAndLimits(t *testing.T) {
	i := new(Instance)
	s := &scope{inst: i}
	buf := []byte("label")
	span := struct {
		data *byte
		size uint32
	}{&buf[0], uint32(len(buf))}
	ptr := unsafe.Pointer(&span)
	if got, code := readStr(ptr, s); code != statusOK || got != "label" || s.displayText != nil {
		t.Fatalf("ordinary span cached or misread: %q, %d", got, code)
	}
	first, code := readDisplayStr(ptr, s)
	if code != statusOK || first != "label" {
		t.Fatalf("first display span: %q, %d", first, code)
	}
	for range len(displayTextCache{}) {
		if _, code := readDisplayStr(ptr, s); code != statusOK {
			t.Fatalf("overflow should still copy: %d", code)
		}
	}
	if s.displayCount != len(displayTextCache{}) {
		t.Fatal("display cache exceeded its bound or was not populated")
	}
	s.finishDisplayText()
	s = &scope{inst: i, displayText: i.displayText.Swap(nil)}
	got, code := readDisplayStr(ptr, s)
	buf[0] = 'L'
	if code != statusOK || first != "label" || got != first || s.textBytes != len(buf) {
		t.Fatalf("borrow retained or hit not charged: %q, %q, %d", first, got, s.textBytes)
	}
	s.finishDisplayText()
	cache := i.displayText.Swap(nil)
	if cache == nil || cache[1] != "" {
		t.Fatal("shorter draw retained stale text")
	}
	s = &scope{inst: i, displayText: cache}
	if text, code := readDisplayStr(ptr, s); code != statusOK || text != "Label" || first != "label" {
		t.Fatalf("changed span: %q, old %q", text, first)
	}
	buf[0] = 0xff
	if _, code := readDisplayStr(ptr, s); code != statusInvalidArg {
		t.Fatalf("invalid UTF-8: %d", code)
	}
	buf[0] = 'L'
	s = &scope{displayText: cache, textBytes: maxFrameTextBytes}
	if _, code := readDisplayStr(ptr, s); code != statusLimit {
		t.Fatalf("frame limit: %d", code)
	}
}

func TestElementKeyLabel(t *testing.T) {
	s := new(scope)
	for key, want := range map[uint32]string{0: "n:0", 9: "n:9", 10: "n:10", ^uint32(0): "n:4294967295"} {
		if got := s.elementKeyLabel(key); got != want {
			t.Fatalf("key %d: got %q, want %q", key, got, want)
		}
	}
	s.pushPath(s.elementKeyLabel(1))
	s.hasPendingKey, s.pendingKey = true, "2"
	if got := s.formKey(2); got != "n:1/k:1:2" {
		t.Fatalf("explicit key path: %q", got)
	}
	s.dropKey()
	s.pushPath(rowPathLabel(0))
	row0 := s.formKey(1)
	s.popPath()
	s.pushPath(rowPathLabel(1))
	row1 := s.formKey(1)
	s.popPath()
	if row0 != "n:1/r:0/n:1" || row1 != "n:1/r:1/n:1" {
		t.Fatalf("list row form keys = %q, %q", row0, row1)
	}
	if got := rowPathLabel(42); got != "r:42" {
		t.Fatalf("rowPathLabel(42) = %q, want r:42", got)
	}
}

// A Scroll's reveal target must be inside that area's own subtree: targets
// with the same string key elsewhere in the scope carry a different host path
// and must not match.
func TestPathHasPrefix(t *testing.T) {
	cases := []struct {
		path, prefix []uint32
		want         bool
	}{
		{[]uint32{1}, []uint32{1}, true},
		{[]uint32{1, 2, 3}, []uint32{1}, true},
		{[]uint32{1, 2, 3}, []uint32{1, 2}, true},
		{nil, nil, true},
		{[]uint32{2}, []uint32{1}, false},
		{[]uint32{1, 2}, []uint32{2}, false},
		{[]uint32{1}, []uint32{1, 2}, false},
		{nil, []uint32{1}, false},
	}
	for _, tc := range cases {
		if got := pathHasPrefix(tc.path, tc.prefix); got != tc.want {
			t.Fatalf("pathHasPrefix(%v, %v) = %v, want %v", tc.path, tc.prefix, got, tc.want)
		}
	}
}

// String keys are arbitrary UTF-8, including the path syntax. Different
// declaration paths must never bind the same host editor.
func TestFormKeySeparatesStringKeysFromNestedPaths(t *testing.T) {
	for _, key := range []string{"a", "a/b", "a/n:1", "a/k:1:b", "a/r:0", "a/dlg-body:1", "a%2Fb", "目录/字段", "1:a"} {
		t.Run(key, func(t *testing.T) {
			inst := new(Instance)
			root := scope{inst: inst, pendingKey: key + "/n:1", hasPendingKey: true}
			nested := scope{inst: inst, path: []string{elementKeyLabelValue(0, key, true)}}
			outerKey, innerKey := root.formKey(0), nested.formKey(1)
			if outerKey == innerKey {
				t.Fatalf("distinct paths share state key %q", outerKey)
			}
			outer := inst.formCellFor(outerKey, formTextField)
			inner := inst.formCellFor(innerKey, formTextField)
			outer.textField.SetText("outer")
			inner.textField.SetText("inner")
			if outer == inner || outer.textEditor.String() != "outer" || inner.textEditor.String() != "inner" {
				t.Fatal("distinct paths share editor state")
			}
			if inst.formCellFor(root.formKey(0), formTextField) != outer || inst.formCellFor(nested.formKey(1), formTextField) != inner {
				t.Fatal("unchanged declaration path lost its state")
			}
		})
	}
}

func BenchmarkFormKey(b *testing.B) {
	for _, stringKey := range []bool{false, true} {
		name := "numeric"
		if stringKey {
			name = "string"
		}
		b.Run(name, func(b *testing.B) {
			s := scope{path: []string{elementKeyLabelValue(1, "container/n:1", stringKey)}, hasPendingKey: stringKey, pendingKey: "field/n:1"}
			b.ReportAllocs()
			for b.Loop() {
				_ = s.formKey(1)
			}
		})
	}
}
