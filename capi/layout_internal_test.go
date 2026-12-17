//go:build darwin || linux || windows

package capi

import (
	"testing"

	"github.com/vivaui/viva/base"
)

func TestLayoutAdapterIdentity(t *testing.T) {
	inst := new(Instance)
	node := layoutNode{callback: 1, user: 2, owner: 3, generation: 4}
	first := inst.layoutAdapter(node)
	if inst.layoutAdapter(node) != first || new(Instance).layoutAdapter(node) == first {
		t.Fatal("layout adapter must be shared only within its instance")
	}
	for _, change := range []func(*layoutNode){
		func(n *layoutNode) { n.user++ },
		func(n *layoutNode) { n.callback++ },
		func(n *layoutNode) { n.generation++ },
		func(n *layoutNode) { n.owner++ },
	} {
		original := inst.layoutAdapter(node)
		other := node
		change(&other)
		if got := inst.layoutAdapter(other); got == original || original.node != node || got.node != other {
			t.Fatal("cache reused or mutated a retained layout with different identity")
		}
	}
}

// A retained plugin layout whose slot is inactive, or whose owner or
// generation no longer matches, must never reach the plugin's callback
// address: invoke refuses before calling it and measures as zero.
func TestPluginLayoutRefusesInactiveAndStaleCallbacks(t *testing.T) {
	ctx := &base.LayoutContext{}
	const unreachable = uintptr(0x1) // calling this address would crash the test

	before := Stats().LayoutRejected
	leasesBefore := Stats().Leases
	inactive := &Instance{}
	inactive.owner = 7
	inactive.lifecycleGen.Store(9)
	retained := &pluginLayout{inst: inactive, node: layoutNode{callback: unreachable, owner: 7, generation: 9}}
	if got := retained.MeasureWidth(ctx); got != 0 {
		t.Fatalf("inactive MeasureWidth = %v, want 0", got)
	}
	retained.invoke(layoutPhasePlaceWidth, ctx, base.Rect{})
	retained.invoke(layoutPhaseMeasureHeight, ctx, base.Rect{})
	retained.invoke(layoutPhasePlaceHeight, ctx, base.Rect{})
	if got := Stats().LayoutRejected; got != before+4 {
		t.Fatalf("inactive layout rejections = %d, want %d", got-before, 4)
	}

	active := &Instance{}
	active.owner = 7
	active.lifecycleGen.Store(9)
	active.active.Store(true)
	wrongOwner := &pluginLayout{inst: active, node: layoutNode{callback: unreachable, owner: 8, generation: 9}}
	if got := wrongOwner.MeasureWidth(ctx); got != 0 {
		t.Fatalf("stale owner MeasureWidth = %v, want 0", got)
	}
	wrongGen := &pluginLayout{inst: active, node: layoutNode{callback: unreachable, owner: 7, generation: 8}}
	if got := wrongGen.MeasureWidth(ctx); got != 0 {
		t.Fatalf("stale generation MeasureWidth = %v, want 0", got)
	}
	if got := Stats().LayoutRejected; got != before+6 {
		t.Fatalf("stale layout rejections = %d, want %d", got-before, 6)
	}
	if got := Stats().Leases; got != leasesBefore {
		t.Fatalf("refused callbacks took a lease: leases=%d, want %d", got, leasesBefore)
	}

	// No callback or no context is a quiet no-op, not a call.
	quiet := &pluginLayout{inst: active, node: layoutNode{owner: 7, generation: 9}}
	if got := quiet.MeasureWidth(ctx); got != 0 {
		t.Fatalf("callback-less MeasureWidth = %v, want 0", got)
	}
	withCallback := &pluginLayout{inst: active, node: layoutNode{callback: unreachable, owner: 7, generation: 9}}
	if got := withCallback.MeasureWidth(nil); got != 0 {
		t.Fatalf("nil context MeasureWidth = %v, want 0", got)
	}
}

// Race a foreign observer against retirement and reuse of the very same
// storage. Do not depend on sync.Pool choosing a particular object.
func TestLayoutScopeConcurrentRetirement(t *testing.T) {
	ls := &layoutScope{thread: 1}
	requests := make(chan uint64)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for ctx := range requests {
			_ = layoutContextLive(ctx)
			got, code := lookupLayoutScope(ctx, 2)
			if got != nil || (code != statusWrongThread && code != statusStaleCtx) {
				t.Errorf("foreign lookup returned %v", Status(code))
			}
		}
	}()
	for n := 0; n < 1000; n++ {
		requests <- registerLayoutScope(ls)
		unregisterLayoutScope(ls)
	}
	close(requests)
	<-done
}

// A layout context is live only while its callback runs: once unregistered it
// is stale, while the same value used against another context kind is the
// wrong phase rather than stale.
func TestLayoutScopeLifecycleAndPhase(t *testing.T) {
	probe := &layoutScope{thread: 1}
	old := registerLayoutScope(probe)
	if got, code := lookupLayoutScope(old, 2); got != nil || code != statusWrongThread {
		t.Fatal("foreign caller obtained a recyclable scope")
	}
	unregisterLayoutScope(probe)
	newID := registerLayoutScope(probe)
	if newID == old || layoutContextLive(old) || !layoutContextLive(newID) {
		t.Fatal("recycled scope revived a stale handle")
	}
	unregisterLayoutScope(probe)

	scope := &layoutScope{thread: 1, lifecycle: 3}
	ctx := registerLayoutScope(scope)
	if ctx == 0 || !layoutContextLive(ctx) {
		t.Fatalf("registered layout scope not live: ctx=%d", ctx)
	}
	if got, code := lookupLayoutScope(ctx, 1); code != statusOK || got != scope {
		t.Fatalf("lookupLayoutScope = %v, %s", got, Status(code))
	}
	if _, code := lookupPaintScope(ctx); code != statusWrongPhase {
		t.Fatalf("paint lookup with live layout ctx = %s, want WRONG_PHASE", Status(code))
	}
	if _, code := lookupScope(ctx); code != statusWrongPhase {
		t.Fatalf("declaration lookup with live layout ctx = %s, want WRONG_PHASE", Status(code))
	}
	unregisterLayoutScope(scope)
	unregisterLayoutScope(scope) // idempotent
	if layoutContextLive(ctx) {
		t.Fatal("unregistered layout scope still live")
	}
	if _, code := lookupLayoutScope(ctx, 1); code != statusStaleCtx {
		t.Fatalf("lookup of returned layout ctx = %s, want STALE_CTX", Status(code))
	}
	if _, code := lookupLayoutCall(ctx, 1); code != statusStaleCtx {
		t.Fatalf("layout op with returned layout ctx = %s, want STALE_CTX", Status(code))
	}
}
