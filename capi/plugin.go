//go:build darwin || linux || windows

package capi

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// Instance is one mounted C plugin slot in a Viva page.
//
// The slot owns a stable mount key, so Viva keeps the slot's identity (its
// focus, its control state, its Memo entry) across paints and across a
// disable/enable. It owns a lifecycle generation that changes on every
// activation, and a revision that moves when a redraw is accepted. Those two
// numbers are what View hands to ui.MemoOn.
//
// The host loads the shared library and resolves viva_plugin_open; Mount takes
// the resolved address. Nothing here dlopens, and nothing here closes the
// mapping: the plugin's code stays mapped for the life of the process, which is
// what lets a later Enable open a fresh instance without a race against a
// thread that may still be inside the old one.
type Instance struct {
	lastLayout atomic.Pointer[pluginLayout] // immutable, cleared after drain

	owner     uint64
	gridOwner uint32 // assigned on open, immutable until this instance drains
	mountKey  string
	openSym   uintptr

	plugin, inst              uintptr
	drawFn, stopFn, destroyFn uintptr

	lifecycleGen atomic.Uint64
	revision     atomic.Uint64
	drawEpoch    atomic.Uint64
	pending      atomic.Bool // a redraw was accepted and not yet declared

	active atomic.Bool

	animationDraw func(*ui.DrawContext)
	displayText   atomic.Pointer[displayTextCache]
	iconCache     atomic.Pointer[iconCommandCache]

	// leaseMu guards active and inFlight together, so Disable cannot miss a
	// call that is just taking its lease, and acceptRedraw cannot move the
	// revision after Disable has drained and stopped the plugin.
	leaseMu  sync.Mutex
	inFlight int32

	// Wake, when set, is called once per accepted redraw batch. It may be
	// called from any thread, so it must be safe from any thread (an
	// app.Invalidator is). It is called outside the lease, so a Wake that
	// disables the slot does not deadlock the request that woke it.
	Wake func()

	mu          sync.Mutex
	state       State
	transitions []State
	closed      bool
	drainDone   chan struct{} // non-nil while one caller owns the drain and teardown

	// focusMu guards the focus-change registrations of the controls declared
	// in the last draw and the focus state seen in the last paint. The UI
	// thread writes them during View/Draw; Disable clears them from any thread.
	focusMu    sync.Mutex
	focusNodes map[gfx.ID]focusNode

	// textMu guards the text-service registrations of the controls declared in
	// the last draw, keyed by control key. The UI thread writes them during
	// View/Draw; Disable clears them from any thread.
	textMu        sync.Mutex
	textNodes     map[uint32]*textNode
	nextFocus     map[gfx.ID]focusNode
	lastFocus     gfx.ID
	lastFocusNode focusNode
	focusSeen     bool

	// deferredMu guards callbacks scheduled with VIVA_OP_AFTER. They may be
	// scheduled and cancelled from any thread; they run on the UI thread after
	// a draw and are cancelled when the slot drains.
	deferredMu sync.Mutex
	deferred   map[uint64]*deferredEntry

	// animMu guards animations declared with VIVA_OP_ANIMATE. The UI thread
	// registers them during draw and runs them from the slot's paint hook;
	// Disable clears them from any thread.
	animMu       sync.Mutex
	animations   map[uint32]*animationEntry
	animDrawSeq  uint64
	animPaintSeq uint64

	// formMu guards the host-owned editors and values of the form controls the
	// plugin declares. They are UI-thread state during a draw and cleared when
	// the slot drains, so a disabled plugin never keeps an editor or its text.
	formMu sync.Mutex
	forms  map[string]*formCell

	// overlayMu guards the host-owned open bools of this slot's menus,
	// popovers and dialogs. Viva keeps the pointer across paints, so the bool
	// lives here instead of in the plugin.
	overlayMu sync.Mutex
	overlays  map[overlayKey]*overlayState

	// dragMu guards the host copies of this slot's drag payloads, keyed by the
	// source element's identity in the last draw. dragState is the gesture the
	// slot's sources and targets share across paints.
	dragMu      sync.Mutex
	dragSources map[gfx.ID]dragSourceRecord
	dragState   *ui.DragState

	// tableMu guards the host-owned table states of this instance. A state
	// keeps a stable *ui.TableState and row/column keys across paints; Disable
	// releases every state after in-flight calls drain.
	tableMu sync.Mutex
	tables  map[uint32]*tableEntry

	// The fields below are touched only on the UI thread while a slot is
	// active. scrolls keeps host-owned scroll bookkeeping per stable element
	// identity across gaps, disable and enable. drawTargets maps explicit
	// string keys to the Boxes and host paths of the current draw and is
	// cleared each draw.
	drawSeq         uint64
	scrolls         map[string]*scrollEntry
	lists           map[string]*listEntry
	markdowns       map[string]*markdownEntry
	markdownMeasure *gfx.Canvas
	drawTargets     map[string][]drawTarget
}

// drawTarget is one explicit string-keyed element of the current draw. path
// is the element keys of its enclosing scopes from the slot root, so a
// Scroll-to-key resolves only keys declared inside that Scroll area.
type drawTarget struct {
	box  ui.Box
	path []uint32
}

type overlayKind uint8

const (
	overlayMenu overlayKind = iota
	overlayPopover
	overlayDialog
)

type overlayKey struct {
	kind overlayKind
	key  uint32
}

type overlayState struct {
	open bool
}

var (
	ownerRegistry sync.Map // owner token -> *Instance
	nextOwner     atomic.Uint64
	nextMount     atomic.Uint64
)

// Mount opens a plugin instance from a resolved viva_plugin_open address and
// makes it active. The library stays loaded: the host owns the mapping.
func Mount(openSym uintptr) (*Instance, error) {
	if openSym == 0 {
		return nil, errors.New("capi: Mount needs a resolved viva_plugin_open")
	}
	inst := &Instance{
		owner:       nextOwner.Add(1),
		mountKey:    fmt.Sprintf("capi-%d", nextMount.Add(1)),
		openSym:     openSym,
		state:       StateLoaded,
		transitions: []State{StateLoaded},
	}
	// Retained paints need only the instance, never a particular draw scope.
	inst.animationDraw = inst.paintAnimations
	inst.mu.Lock()
	err := inst.open(1)
	inst.mu.Unlock()
	if err != nil {
		return nil, err
	}
	ownerRegistry.Store(inst.owner, inst)
	return inst, nil
}

// Owner is the stable token the plugin was given. A plugin quotes it back when
// it asks for a redraw.
func (i *Instance) Owner() uint64 { return i.owner }

// MountKey is the stable element key of the slot in its page.
func (i *Instance) MountKey() string { return i.mountKey }

// InstancePointer is the pointer the plugin returned from viva_plugin_open. A
// host that also drives the plugin's own exported functions passes it as their
// first argument. It is 0 once the slot is disabled.
func (i *Instance) InstancePointer() uintptr {
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.inst
}

// Generation is the current lifecycle generation.
func (i *Instance) Generation() uint64 { return i.lifecycleGen.Load() }

// Revision is the current redraw revision.
func (i *Instance) Revision() uint64 { return i.revision.Load() }

// Active reports whether the slot currently declares UI.
func (i *Instance) Active() bool { return i.active.Load() }

// Version is the value View hands to ui.MemoOn: the slot is declared again
// exactly when this changes.
func (i *Instance) Version() MountVersion {
	return MountVersion{
		Lifecycle: i.lifecycleGen.Load(),
		Content:   i.revision.Load(),
		Active:    i.active.Load(),
	}
}

// State is the lifecycle state of the slot.
func (i *Instance) State() State {
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.state
}

// Transitions is the lifecycle path the slot has taken, oldest first.
func (i *Instance) Transitions() []State {
	i.mu.Lock()
	defer i.mu.Unlock()
	return append([]State(nil), i.transitions...)
}

func (i *Instance) setState(s State) {
	i.state = s
	i.transitions = append(i.transitions, s)
}

// open calls the plugin's entry point with the host's single call pointer, the
// host ABI word, the stable owner and the current generation, then checks the
// table the plugin returned against the same contract both backends use. The
// caller holds i.mu.
func (i *Instance) open(gen uint64) error {
	// Keep grid identities out of the low-numbered application owner space.
	// Never recycle one, even when a retained slot opens a new instance.
	id := nextGridOwner.Add(1)
	if id >= gridOwnerBit {
		return errors.New("capi: grid identity owners exhausted")
	}
	i.gridOwner = gridOwnerBit | uint32(id)

	// The plugin writes its two out-parameters through pointers the host hands
	// it as raw addresses. They live on the heap, which does not move, so a
	// stack growth inside the call cannot leave the plugin writing into a copy
	// the host no longer reads.
	pluginOut := new(unsafe.Pointer)
	instanceOut := new(unsafe.Pointer)
	// KeepAlive alone does not prevent stack relocation during foreign calls.
	var pins runtime.Pinner
	pins.Pin(pluginOut)
	pins.Pin(instanceOut)
	defer pins.Unpin()
	stats.pluginOpen.Add(1)
	status := callOpen(i.openSym, hostABI(), i.owner, gen, pluginOut, instanceOut)
	runtime.KeepAlive(pluginOut)
	runtime.KeepAlive(instanceOut)
	if status != statusOK {
		return fmt.Errorf("capi: viva_plugin_open returned %s", Status(status))
	}
	if *pluginOut == nil || *instanceOut == nil {
		return errors.New("capi: viva_plugin_open returned a null plugin table or instance")
	}
	plugin, instance := uintptr(*pluginOut), uintptr(*instanceOut)
	size, major, minor, reserved, features, draw, stop, destroy, ok := readPluginTable(*pluginOut)
	if !ok {
		return errors.New("capi: plugin table is not readable")
	}
	if err := validatePluginHeader(size, major, minor, reserved, features, draw != 0 && stop != 0 && destroy != 0); err != nil {
		return err
	}
	i.leaseMu.Lock()
	i.plugin, i.inst = plugin, instance
	i.drawFn, i.stopFn, i.destroyFn = draw, stop, destroy
	i.pending.Store(false)
	i.lifecycleGen.Store(gen)
	i.setState(StateActive)
	i.active.Store(true)
	i.leaseMu.Unlock()
	stats.activeInstances.Add(1)
	return nil
}

// readPluginTable reads VivaPlugin out of the plugin's own memory. The host
// never copies the table: the plugin owns it until destroy.
func readPluginTable(raw unsafe.Pointer) (size, major, minor, buildID uint32, features uint64, draw, stop, destroy uintptr, ok bool) {
	if raw == nil {
		return 0, 0, 0, 0, 0, 0, 0, 0, false
	}
	major = *(*uint32)(raw)
	minor = *(*uint32)(unsafe.Add(raw, 4))
	size = *(*uint32)(unsafe.Add(raw, 8))
	buildID = *(*uint32)(unsafe.Add(raw, 12))
	if size < 24 {
		return size, major, minor, buildID, 0, 0, 0, 0, true
	}
	features = *(*uint64)(unsafe.Add(raw, 16))
	if size < minPlugin {
		return size, major, minor, buildID, features, 0, 0, 0, true
	}
	draw = *(*uintptr)(unsafe.Add(raw, 24))
	stop = *(*uintptr)(unsafe.Add(raw, 32))
	destroy = *(*uintptr)(unsafe.Add(raw, 40))
	return size, major, minor, buildID, features, draw, stop, destroy, true
}

// enter takes a call lease. The plugin's callbacks run inside it, so Disable
// can wait for them to come back before it calls stop. Checking active and
// taking the lease are one step under leaseMu: a call either gets a lease
// before Disable deactivates the slot or is refused.
func (i *Instance) enter() bool {
	i.leaseMu.Lock()
	defer i.leaseMu.Unlock()
	if !i.active.Load() {
		return false
	}
	i.inFlight++
	stats.leases.Add(1)
	return true
}

func (i *Instance) leave() {
	i.leaseMu.Lock()
	i.inFlight--
	i.leaseMu.Unlock()
	stats.leases.Add(-1)
}

// View declares the slot in the page being painted: a stable key, then
// ui.MemoOn over the slot's version, so a slot whose lifecycle and revision
// did not move is not declared at all and costs one lookup.
func (i *Instance) View() {
	stats.viewCalls.Add(1)
	i.checkFocus()
	ui.Key(i.mountKey)
	ui.MemoOn(i.Version(), func() {
		stats.memoRuns.Add(1)
		i.declare()
	}).Grow(1).Draw(i.animationDraw)
	if i.animationLive() {
		// An animation callback changes the plugin's content on the next
		// frame. Reading the frame clock while the page declares marks this
		// declaration as time-dependent, so the host declares the slot again
		// on the next frame instead of replaying the last paint. Once every
		// animation is done or dropped this stops and the slot is reused.
		_ = ui.Canvas().Now()
	}
}

// Draw declares the slot without the Memo wrapper, for a host that caches the
// part itself. View is what a page normally calls. Animation callbacks are
// driven from View's paint hook, so a host that wants animation scheduling
// should mount the slot with View.
func (i *Instance) Draw() {
	stats.viewCalls.Add(1)
	i.checkFocus()
	i.declare()
}

func (i *Instance) declare() {
	if !i.isActive() {
		return
	}
	i.pending.Store(false)
	if err := i.draw(); err != nil {
		noteError(err)
		_ = i.Disable()
	}
}

// draw runs one plugin draw: a fresh borrowed context, the plugin's draw
// callback, and the context retired the moment the callback returns.
func (i *Instance) draw() error {
	if !i.isActive() {
		return errors.New("capi: slot is not active")
	}
	page, ok := currentPage()
	if !ok {
		return errors.New("capi: a plugin slot can only declare inside a page")
	}
	if !i.enter() {
		stats.rejectedInactive.Add(1)
		stats.callsAfterStop.Add(1)
		return errors.New("capi: slot was disabled while it was being declared")
	}
	defer i.leave()
	lifecycle := i.lifecycleGen.Load()
	epoch := i.drawEpoch.Add(1)
	i.drawSeq++
	i.drawTargets = nil // recordTarget allocates only for explicit string keys.
	i.beginFocusDraw()
	s := &scope{
		inst:      i,
		page:      page,
		thread:    appThreadID(),
		lifecycle: lifecycle,
		draw:      epoch,
	}
	// A nested draw must not share writable slots. Failed draws discard them.
	s.displayText = i.displayText.Swap(nil)
	s.iconCache = i.iconCache.Swap(nil)
	s.path = s.inlinePath[:0]
	s.keyPath = s.inlineKeys[:0]
	ctx := registerScope(s)
	defer unregisterScope(s)
	defer s.borrows.release()
	stats.pluginDraw.Add(1)
	drawSeq := i.beginAnimationDraw()
	status := callDraw(i.drawFn, ctx, i.inst)
	// The plugin's outer draw callback has returned; every borrowed output
	// snapshot is out of contract from here, so unpin it before validation and
	// before any later host work can run.
	s.borrows.release()
	i.pruneShortcutClaims(epoch)
	i.pruneDragSources(epoch)
	i.pruneMarkdowns()
	if s.rejectPendingTable() {
		return errors.New("capi: table was left pending when draw returned")
	}
	if s.rejectPendingLayout() {
		return errors.New("capi: layout was left pending when draw returned")
	}
	if s.rejectPendingStyle() {
		return errors.New("capi: style was left pending when draw returned")
	}
	if s.rejectPendingKey() {
		return errors.New("capi: key was left pending when draw returned")
	}
	if s.rejectPendingFocus() {
		return errors.New("capi: focus was left pending when draw returned")
	}
	if s.rejectPendingTooltip() {
		return errors.New("capi: tooltip was left pending when draw returned")
	}
	if s.rejectPendingDraw() {
		return errors.New("capi: draw was left pending when draw returned")
	}
	if status != statusOK {
		return fmt.Errorf("capi: plugin draw returned %s", Status(status))
	}
	i.pruneAnimations(drawSeq)
	i.pruneTables(s.tableKeys)
	i.commitFocusDraw(lifecycle)
	i.drainDeferred(lifecycle)
	s.finishDisplayText()
	s.finishIconCache()
	return nil
}

// acceptRedraw is the host side of viva_request_redraw. It moves the slot's
// revision once per pending batch and wakes the page once; a request from an
// old generation, or for a slot that is not active, is refused.
func (i *Instance) acceptRedraw(generation uint64) int32 {
	if !i.enter() {
		stats.redrawStale.Add(1)
		return statusStaleCtx
	}
	if i.lifecycleGen.Load() != generation {
		i.leave()
		stats.redrawStale.Add(1)
		return statusStaleCtx
	}
	if !i.pending.CompareAndSwap(false, true) {
		i.leave()
		stats.redrawCoalesced.Add(1)
		return statusOK
	}
	i.revision.Add(1)
	stats.redrawAccepted.Add(1)
	wake := i.Wake
	i.leave()
	if wake != nil && i.isActive() && i.lifecycleGen.Load() == generation {
		wake()
	}
	return statusOK
}

// Invalidate bumps the revision from the host side, as a plugin's own redraw
// request would.
func (i *Instance) Invalidate() {
	i.acceptRedraw(i.lifecycleGen.Load())
}

// Disable stops the slot: it takes the entry away, drains the callbacks in
// flight, then calls stop and destroy. The slot's controls leave the page on
// the next paint; the plugin's mapping stays loaded. A callback that returns an
// error is recorded and reported, but the lifecycle still completes.
func (i *Instance) Disable() error {
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.disableLocked()
}

func (i *Instance) disableLocked() error {
	// Serialize Disable and Close without holding mu across foreign calls.
	// A timed-out attempt leaves StateDraining available for a retry.
	for i.drainDone != nil {
		done := i.drainDone
		i.mu.Unlock()
		<-done
		i.mu.Lock()
	}
	switch i.state {
	case StateActive, StateLoaded:
		i.setState(StateDraining)
	case StateDraining:
	default:
		return nil
	}
	i.leaseMu.Lock()
	i.active.Store(false)
	i.leaseMu.Unlock()
	i.drainDone = make(chan struct{})
	i.mu.Unlock()
	defer func() {
		i.mu.Lock()
		close(i.drainDone)
		i.drainDone = nil
	}()
	return i.drainAndDestroy()
}

func (i *Instance) drainAndDestroy() error {
	deadline := time.Now().Add(2 * time.Second)
	for {
		i.leaseMu.Lock()
		n := i.inFlight
		i.leaseMu.Unlock()
		if n == 0 {
			break
		}
		if time.Now().After(deadline) {
			err := errors.New("capi: timed out draining in-flight calls")
			noteError(err)
			return err
		}
		time.Sleep(time.Millisecond)
	}
	// A leased draw may publish state even after admission closes. Only
	// now is cleanup final. Keep scroll and list offsets for Enable.
	i.lastLayout.Store(nil)
	i.displayText.Store(nil)
	i.iconCache.Store(nil)
	i.cancelAllDeferred()
	i.cancelAllAnimations()
	i.clearOverlays()
	i.clearShortcutClaims()
	i.clearDrag()
	i.resetFocus()
	i.resetTextInputs()
	i.resetForms()
	releaseImageResources(i)
	releaseTreeResources(i)
	releaseTableStates(i)
	var firstErr error
	stats.pluginStop.Add(1)
	if st := invokeLifecycle(i.stopFn, i.inst); st != statusOK {
		err := fmt.Errorf("capi: plugin stop returned %s", Status(st))
		noteError(err)
		firstErr = err
	}
	i.mu.Lock()
	i.setState(StateStopped)
	inst := i.inst
	i.inst = 0 // InstancePointer must not hand out a pointer being destroyed.
	i.mu.Unlock()
	stats.pluginDestroy.Add(1)
	if st := invokeLifecycle(i.destroyFn, inst); st != statusOK {
		err := fmt.Errorf("capi: plugin destroy returned %s", Status(st))
		noteError(err)
		if firstErr == nil {
			firstErr = err
		}
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	i.setState(StateDestroyed)
	i.plugin, i.drawFn, i.stopFn, i.destroyFn = 0, 0, 0, 0
	stats.activeInstances.Add(-1)
	i.setState(StateRetained)
	return firstErr
}

// Enable opens a fresh plugin instance on the same mount key with a new
// lifecycle generation. Redraw requests quoting the previous generation are
// refused from then on. The slot's Memo value moves, so the next paint declares
// it again. A failed open does not move the generation and leaves the slot
// retained for a later retry.
func (i *Instance) Enable() error {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.closed {
		return errors.New("capi: cannot enable a closed slot")
	}
	if i.drainDone != nil || i.state != StateRetained {
		return fmt.Errorf("capi: cannot enable a slot in state %s", i.state)
	}
	return i.open(i.lifecycleGen.Load() + 1)
}

// Close disables the slot and retires its owner token, so a late redraw
// request cannot find it at all. Close is terminal: Enable refuses a closed
// slot.
func (i *Instance) Close() error {
	i.mu.Lock()
	defer i.mu.Unlock()
	err := i.disableLocked()
	i.closed = true
	ownerRegistry.Delete(i.owner)
	return err
}

func (i *Instance) isActive() bool { return i.active.Load() }

var (
	errMu   sync.Mutex
	lastErr error
)

// noteError records a host-side error a page should not crash on.
func noteError(err error) {
	if err == nil {
		return
	}
	stats.pluginErrors.Add(1)
	errMu.Lock()
	lastErr = err
	errMu.Unlock()
}

// LastError is the last error the host recorded, for a status line or a test.
func LastError() error {
	errMu.Lock()
	defer errMu.Unlock()
	return lastErr
}
