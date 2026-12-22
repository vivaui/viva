//go:build darwin || linux || windows

package capi

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestDisableClearsStateRecreatedBeforeDrain(t *testing.T) {
	for _, tc := range []struct {
		name    string
		timeout bool
	}{
		{"drain", false},
		{"retry", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) { testDisableDrain(t, tc.timeout) })
		})
	}
}

func testDisableDrain(t *testing.T, timeout bool) {
	i := &Instance{owner: nextOwner.Add(1), plugin: 1, inst: 2, stopFn: 3, destroyFn: 4, state: StateActive}
	i.lifecycleGen.Store(17)
	i.active.Store(true)
	stats.activeInstances.Add(1)
	defer func() {
		i.clearShortcutClaims()
		if i.inst != 0 {
			stats.activeInstances.Add(-1)
		}
	}()
	original := invokeLifecycle
	defer func() { invokeLifecycle = original }()
	var calls []uintptr
	invokeLifecycle = func(fn, inst uintptr) int32 {
		calls = append(calls, fn)
		if inst != 2 || len(i.forms) != 0 || len(i.animations) != 0 || len(i.deferred) != 0 {
			t.Errorf("callback %d received instance %d or observed stale state", fn, inst)
		}
		if !i.mu.TryLock() {
			t.Errorf("callback %d ran under lifecycle lock", fn)
		} else {
			i.mu.Unlock()
			if err := i.Enable(); err == nil {
				t.Errorf("Enable succeeded during callback %d", fn)
			}
		}
		if !i.leaseMu.TryLock() {
			t.Errorf("callback %d ran under lease lock", fn)
		} else {
			i.leaseMu.Unlock()
		}
		return statusOK
	}

	scroll := &scrollEntry{offset: 123, hasSaved: true, lifecycle: 17}
	list := &listEntry{offset: 45, hasSaved: true, lifecycle: 17}
	i.scrolls = map[string]*scrollEntry{"scroll": scroll}
	i.lists = map[string]*listEntry{"list": list}
	page := new(ui.Page)
	chord := shortcutChord{char: 'k'}
	id := gfx.IDFromBits(0x00000001_00000002)

	if !i.enter() {
		t.Fatal("could not take draw lease")
	}
	done := make(chan error, 1)
	go func() { done <- i.Disable() }()
	// Disable is blocked in its drain loop. Virtual time cannot advance
	// while this goroutine finishes the draw that already passed s.check.
	synctest.Wait()
	if i.Active() || len(done) != 0 || len(calls) != 0 {
		i.leave()
		t.Fatal("Disable did not stop admission and wait for the draw")
	}
	if code := i.claimShortcut(page, chord, 23, 7); code != statusOK {
		t.Errorf("claimShortcut: %s", Status(code))
	}
	if _, code := i.overlayState(overlayMenu, 9); code != statusOK {
		t.Errorf("overlayState: %s", Status(code))
	}
	i.formCellFor("drain-form", formTextField)
	i.dragGesture()
	i.dragSources = map[gfx.ID]dragSourceRecord{id: {id: 5, data: []byte("payload"), draw: 7}}
	node := focusNode{id: id, key: 1, callback: 1, owner: i.owner, generation: 17}
	i.focusNodes = map[gfx.ID]focusNode{id: node}
	i.nextFocus = map[gfx.ID]focusNode{id: node}
	i.lastFocus, i.lastFocusNode, i.focusSeen = id, node, true
	i.animations = map[uint32]*animationEntry{
		1: {key: 1, version: 1, mode: animateNextFrame, callback: 1, owner: i.owner, generation: 17},
	}
	i.deferred = map[uint64]*deferredEntry{
		1: {token: 1, owner: i.owner, generation: 17, callback: 1},
	}
	var closed chan error
	if !timeout {
		// A mutex wait is not durably blocked for synctest. Diagnose a
		// locked drain directly rather than hanging a concurrent Close.
		if !i.mu.TryLock() {
			t.Error("Disable held lifecycle lock while waiting for draw")
		} else {
			i.mu.Unlock()
			closed = make(chan error, 1)
			go func() { closed <- i.Close() }()
			synctest.Wait()
			if len(closed) != 0 {
				t.Error("concurrent Close returned before drain")
			}
		}
		i.leave()
	}
	var err error
	select {
	case err = <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Disable did not finish")
	}
	if timeout {
		i.leave()
		if err == nil || i.State() != StateDraining || i.InstancePointer() != 2 || len(calls) != 0 {
			t.Fatalf("timeout: err=%v state=%s calls=%v", err, i.State(), calls)
		}
		err = i.Disable()
	} else if closed != nil {
		select {
		case closeErr := <-closed:
			if closeErr != nil {
				t.Errorf("concurrent Close: %v", closeErr)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("concurrent Close did not finish")
		}
	}
	if err != nil || i.Active() || i.State() != StateRetained || i.InstancePointer() != 0 {
		t.Fatalf("after drain: err=%v state=%s active=%v instance=%#x", err, i.State(), i.Active(), i.InstancePointer())
	}
	if len(i.forms) != 0 || len(i.overlays) != 0 || i.dragState != nil || len(i.dragSources) != 0 {
		t.Errorf("retained forms=%d overlays=%d drag=%v sources=%d", len(i.forms), len(i.overlays), i.dragState != nil, len(i.dragSources))
	}
	shortcutClaims.Lock()
	_, claimed := shortcutClaims.byChord[shortcutClaimKey{page: page, chord: chord}]
	shortcutClaims.Unlock()
	if claimed {
		t.Error("old-generation shortcut claim survived drain")
	}
	if len(i.focusNodes) != 0 || len(i.nextFocus) != 0 || !i.lastFocus.IsZero() || i.lastFocusNode != (focusNode{}) || i.focusSeen {
		t.Error("focus state survived drain")
	}
	if len(i.animations) != 0 || len(i.deferred) != 0 {
		t.Errorf("retained animations=%d deferred=%d", len(i.animations), len(i.deferred))
	}
	if i.scrolls["scroll"] != scroll || scroll.offset != 123 || !scroll.hasSaved ||
		i.lists["list"] != list || list.offset != 45 || !list.hasSaved {
		t.Error("lost scroll or list restoration state")
	}
	if err := i.Disable(); err != nil {
		t.Fatalf("second Disable: %v", err)
	}
	if len(calls) != 2 || calls[0] != 3 || calls[1] != 4 {
		t.Fatalf("lifecycle calls = %v, want stop and destroy once", calls)
	}
}
