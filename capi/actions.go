//go:build darwin || linux || windows

package capi

import (
	"runtime"
	"sync"
	"unsafe"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/keymap"
	"github.com/vivaui/viva/ui"
)

type shortcutChord struct {
	modifiers gfx.Modifiers
	char      byte
	key       gfx.Key
	button    gfx.PointerButton
}

type shortcutClaim struct {
	inst       *Instance
	generation uint64
	key        uint32
	draw       uint64
}

type shortcutClaimKey struct {
	page  *ui.Page
	chord shortcutChord
}

// shortcutClaims resolves conflicts between active plugin shortcut
// registrations in every page. The first active registration of a chord on a
// page keeps it; a later declaration of the same chord gets VIVA_ERR_LIMIT and
// is not registered. Viva's page shortcuts are outside this table: a chord the
// host page also declares follows Viva's own rule, where the page-wide shortcut
// declared first in the page's order acts.
var shortcutClaims = struct {
	sync.Mutex
	byChord map[shortcutClaimKey]shortcutClaim
}{}

func (i *Instance) claimShortcut(page *ui.Page, chord shortcutChord, key uint32, draw uint64) int32 {
	shortcutClaims.Lock()
	defer shortcutClaims.Unlock()
	if shortcutClaims.byChord == nil {
		shortcutClaims.byChord = make(map[shortcutClaimKey]shortcutClaim, 4)
	}
	k := shortcutClaimKey{page: page, chord: chord}
	gen := i.lifecycleGen.Load()
	if claim, ok := shortcutClaims.byChord[k]; ok {
		if claim.inst == i && claim.generation == gen {
			// The same paint may not name one chord with two different keys.
			if claim.draw == draw && claim.key != key {
				return statusLimit
			}
		} else if claim.inst.isActive() && claim.inst.lifecycleGen.Load() == claim.generation {
			return statusLimit
		}
	}
	shortcutClaims.byChord[k] = shortcutClaim{inst: i, generation: gen, key: key, draw: draw}
	return statusOK
}

// pruneShortcutClaims releases the chords this slot declared in an earlier
// draw and did not declare in draw. Called after a plugin draw returns.
func (i *Instance) pruneShortcutClaims(draw uint64) {
	shortcutClaims.Lock()
	defer shortcutClaims.Unlock()
	for k, claim := range shortcutClaims.byChord {
		if claim.inst == i && claim.draw != draw {
			delete(shortcutClaims.byChord, k)
		}
	}
}

// clearShortcutClaims releases every chord the slot holds, on disable/close.
func (i *Instance) clearShortcutClaims() {
	shortcutClaims.Lock()
	defer shortcutClaims.Unlock()
	for k, claim := range shortcutClaims.byChord {
		if claim.inst == i {
			delete(shortcutClaims.byChord, k)
		}
	}
}

func readShortcutArgs(ptr unsafe.Pointer) (key, modifiers, flags uint32, owner, generation uint64, chordPtr unsafe.Pointer, code int32) {
	if ptr == nil {
		return 0, 0, 0, 0, 0, nil, statusInvalidArg
	}
	if size := *(*uint32)(ptr); size < abiSizeVivaShortcutArgs || size > maxArgsSize {
		return 0, 0, 0, 0, 0, nil, statusInvalidArg
	}
	key = *(*uint32)(unsafe.Add(ptr, abiOffsetVivaShortcutArgsKey))
	modifiers = *(*uint32)(unsafe.Add(ptr, abiOffsetVivaShortcutArgsModifiers))
	flags = *(*uint32)(unsafe.Add(ptr, abiOffsetVivaShortcutArgsFlags))
	if flags&^shortcutMaskAll != 0 || modifiers&^uint32(modifierShift|modifierControl|modifierAlt|modifierMeta) != 0 {
		return 0, 0, 0, 0, 0, nil, statusInvalidArg
	}
	owner = *(*uint64)(unsafe.Add(ptr, abiOffsetVivaShortcutArgsOwner))
	generation = *(*uint64)(unsafe.Add(ptr, abiOffsetVivaShortcutArgsGeneration))
	chordPtr = *(*unsafe.Pointer)(unsafe.Add(ptr, abiOffsetVivaShortcutArgsChord))
	return key, modifiers, flags, owner, generation, chordPtr, statusOK
}

// apiShortcut declares a page-wide shortcut in the slot's current draw and
// reports in out whether this paint delivered it.
func apiShortcut(ctx uint64, argsPtr, out unsafe.Pointer, callerThread int64) int32 {
	s, code := lookupScope(ctx)
	if code != statusOK {
		stats.rejectedStale.Add(1)
		return code
	}
	if code = s.check(callerThread); code != statusOK {
		return code
	}
	if out == nil {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	if s.menu != nil {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	key, modifiers, flags, owner, generation, chordPtr, code := readShortcutArgs(argsPtr)
	if code != statusOK {
		stats.rejectedInvalid.Add(1)
		return code
	}
	if owner != s.inst.owner || generation != s.lifecycle {
		stats.rejectedStale.Add(1)
		return statusStaleCtx
	}
	name, code := readStr(chordPtr, s)
	if code != statusOK {
		return code
	}
	mods := gfx.Modifiers(modifiers)
	if flags&shortcutPrimary != 0 {
		mods |= ui.Primary
	}
	chord, ok := keymap.Parse(mods, name)
	if !ok {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	claim := shortcutChord{modifiers: chord.Modifiers, char: chord.Char, key: chord.Key, button: chord.Button}
	if code = s.inst.claimShortcut(s.page, claim, key, s.draw); code != statusOK {
		*(*uint32)(out) = 0
		return code
	}
	triggered := ui.Shortcut(mods, name)
	var bits uint32
	if triggered {
		bits = shortcutTriggered
	}
	*(*uint32)(out) = bits
	stats.shortcut.Add(1)
	return statusOK
}

type dragSourceRecord struct {
	id   uint32
	data []byte
	draw uint64
}

// readDragData copies an optional VivaBytes payload into host storage. The
// bytes are opaque: UTF-8 text and arbitrary binary data are both accepted.
func readDragData(ptr unsafe.Pointer, s *scope) ([]byte, int32) {
	if ptr == nil {
		return nil, statusOK
	}
	data := *(*unsafe.Pointer)(unsafe.Add(ptr, abiOffsetVivaBytesData))
	n := int(*(*uint32)(unsafe.Add(ptr, abiOffsetVivaBytesLen)))
	if *(*uint32)(unsafe.Add(ptr, abiOffsetVivaBytesReserved)) != 0 {
		stats.rejectedInvalid.Add(1)
		return nil, statusInvalidArg
	}
	if n > maxTextBytes {
		stats.rejectedLimit.Add(1)
		return nil, statusLimit
	}
	if n > 0 && data == nil {
		stats.rejectedInvalid.Add(1)
		return nil, statusInvalidArg
	}
	if s.textBytes+n > maxFrameTextBytes {
		stats.rejectedLimit.Add(1)
		return nil, statusLimit
	}
	var out []byte
	if n > 0 {
		out = make([]byte, n)
		copy(out, unsafe.Slice((*byte)(data), n))
	}
	s.textBytes += n
	return out, statusOK
}

type dragCallback struct {
	owner      uint64
	generation uint64
	targetID   uint32
	onAccept   uintptr
	onDrop     uintptr
	user       uintptr
}

func (i *Instance) dragGesture() *ui.DragState {
	i.dragMu.Lock()
	defer i.dragMu.Unlock()
	if i.dragState == nil {
		i.dragState = new(ui.DragState)
	}
	return i.dragState
}

func (i *Instance) dragSourceFor(ID gfx.ID) (uint32, []byte) {
	i.dragMu.Lock()
	defer i.dragMu.Unlock()
	rec, ok := i.dragSources[ID]
	if !ok {
		return 0, nil
	}
	return rec.id, rec.data
}

func (i *Instance) pruneDragSources(draw uint64) {
	i.dragMu.Lock()
	defer i.dragMu.Unlock()
	for ID, rec := range i.dragSources {
		if rec.draw != draw {
			delete(i.dragSources, ID)
		}
	}
}

func (i *Instance) clearDrag() {
	i.dragMu.Lock()
	i.dragSources = nil
	i.dragState = nil
	i.dragMu.Unlock()
}

func (i *Instance) dragCallAllowed(meta dragCallback) bool {
	return i.isActive() && i.owner == meta.owner && i.lifecycleGen.Load() == meta.generation
}

// newDragEvent builds the borrowed callback event and pins both the event and,
// when present, the backing bytes of its payload until pins.Unpin runs. C
// callbacks receive raw pointers to this Go memory, so neither may move or be
// freed for the duration of the call.
func newDragEvent(sourceID, targetID uint32, data []byte, pins *runtime.Pinner) *dragEventC {
	ev := new(dragEventC)
	ev.Size = abiSizeVivaDragEvent
	ev.SourceID = sourceID
	ev.TargetID = targetID
	pins.Pin(ev)
	if len(data) > 0 {
		dataPtr := unsafe.SliceData(data)
		pins.Pin(dataPtr)
		ev.Data.Data = uintptr(unsafe.Pointer(dataPtr))
		ev.Data.Len = uint32(len(data))
	}
	return ev
}

// invokeDragAccept asks a target's accept callback; a nil callback accepts
// every source.
func (i *Instance) invokeDragAccept(meta dragCallback, source gfx.ID) bool {
	if meta.onAccept == 0 {
		return true
	}
	if !i.dragCallAllowed(meta) || !i.enter() {
		return false
	}
	defer i.leave()
	if !i.dragCallAllowed(meta) {
		return false
	}
	sourceID, data := i.dragSourceFor(source)
	var pins runtime.Pinner
	defer pins.Unpin()
	ev := newDragEvent(sourceID, meta.targetID, data, &pins)
	stats.dragAccept.Add(1)
	result := callDragAccept(meta.onAccept, meta.owner, meta.generation, ev, meta.user)
	runtime.KeepAlive(data)
	return result != 0
}

// invokeDragDrop tells the plugin a drag was released over an accepted target.
func (i *Instance) invokeDragDrop(meta dragCallback, source gfx.ID) {
	if meta.onDrop == 0 {
		return
	}
	if !i.dragCallAllowed(meta) || !i.enter() {
		return
	}
	defer i.leave()
	if !i.dragCallAllowed(meta) {
		return
	}
	sourceID, data := i.dragSourceFor(source)
	var pins runtime.Pinner
	defer pins.Unpin()
	ev := newDragEvent(sourceID, meta.targetID, data, &pins)
	stats.dragDrop.Add(1)
	callDragDrop(meta.onDrop, meta.owner, meta.generation, ev, meta.user)
	runtime.KeepAlive(data)
}

func readDragSourceArgs(ptr unsafe.Pointer) (id, anchorKey, flags uint32, owner, generation uint64, dataPtr unsafe.Pointer, code int32) {
	if ptr == nil {
		return 0, 0, 0, 0, 0, nil, statusInvalidArg
	}
	if size := *(*uint32)(ptr); size < abiSizeVivaDragSourceArgs || size > maxArgsSize {
		return 0, 0, 0, 0, 0, nil, statusInvalidArg
	}
	id = *(*uint32)(unsafe.Add(ptr, abiOffsetVivaDragSourceArgsID))
	anchorKey = *(*uint32)(unsafe.Add(ptr, abiOffsetVivaDragSourceArgsAnchorKey))
	flags = *(*uint32)(unsafe.Add(ptr, abiOffsetVivaDragSourceArgsFlags))
	if flags != 0 {
		return 0, 0, 0, 0, 0, nil, statusInvalidArg
	}
	owner = *(*uint64)(unsafe.Add(ptr, abiOffsetVivaDragSourceArgsOwner))
	generation = *(*uint64)(unsafe.Add(ptr, abiOffsetVivaDragSourceArgsGeneration))
	dataPtr = *(*unsafe.Pointer)(unsafe.Add(ptr, abiOffsetVivaDragSourceArgsData))
	return id, anchorKey, flags, owner, generation, dataPtr, statusOK
}

// apiDragSource marks an element declared earlier in the same scope as a drag
// source and copies its payload bytes into host storage for the gesture.
func apiDragSource(ctx uint64, argsPtr unsafe.Pointer, callerThread int64) int32 {
	s, code := lookupScope(ctx)
	if code != statusOK {
		stats.rejectedStale.Add(1)
		return code
	}
	if code = s.check(callerThread); code != statusOK {
		return code
	}
	id, anchorKey, _, owner, generation, dataPtr, code := readDragSourceArgs(argsPtr)
	if code != statusOK {
		stats.rejectedInvalid.Add(1)
		return code
	}
	if owner != s.inst.owner || generation != s.lifecycle {
		stats.rejectedStale.Add(1)
		return statusStaleCtx
	}
	if s.menu != nil {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	box, ok := s.anchor(anchorKey)
	if !ok || box.N().ID.IsZero() || id == 0 {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	data, code := readDragData(dataPtr, s)
	if code != statusOK {
		return code
	}
	box.DragSource(s.inst.dragGesture())
	s.inst.dragMu.Lock()
	if s.inst.dragSources == nil {
		s.inst.dragSources = make(map[gfx.ID]dragSourceRecord, 4)
	}
	s.inst.dragSources[box.N().ID] = dragSourceRecord{id: id, data: data, draw: s.draw}
	s.inst.dragMu.Unlock()
	stats.dragSource.Add(1)
	return statusOK
}

func readDragTargetArgs(ptr unsafe.Pointer) (id, anchorKey, flags uint32, owner, generation uint64, onAccept, onDrop, user uintptr, code int32) {
	if ptr == nil {
		return 0, 0, 0, 0, 0, 0, 0, 0, statusInvalidArg
	}
	if size := *(*uint32)(ptr); size < abiSizeVivaDragTargetArgs || size > maxArgsSize {
		return 0, 0, 0, 0, 0, 0, 0, 0, statusInvalidArg
	}
	id = *(*uint32)(unsafe.Add(ptr, abiOffsetVivaDragTargetArgsID))
	anchorKey = *(*uint32)(unsafe.Add(ptr, abiOffsetVivaDragTargetArgsAnchorKey))
	flags = *(*uint32)(unsafe.Add(ptr, abiOffsetVivaDragTargetArgsFlags))
	if flags != 0 {
		return 0, 0, 0, 0, 0, 0, 0, 0, statusInvalidArg
	}
	owner = *(*uint64)(unsafe.Add(ptr, abiOffsetVivaDragTargetArgsOwner))
	generation = *(*uint64)(unsafe.Add(ptr, abiOffsetVivaDragTargetArgsGeneration))
	onAccept = *(*uintptr)(unsafe.Add(ptr, abiOffsetVivaDragTargetArgsOnAccept))
	onDrop = *(*uintptr)(unsafe.Add(ptr, abiOffsetVivaDragTargetArgsOnDrop))
	user = *(*uintptr)(unsafe.Add(ptr, abiOffsetVivaDragTargetArgsUser))
	return id, anchorKey, flags, owner, generation, onAccept, onDrop, user, statusOK
}

// apiDropTarget marks an element declared earlier in the same scope as a drop
// target whose accept and drop callbacks carry the host-copied source bytes.
func apiDropTarget(ctx uint64, argsPtr unsafe.Pointer, callerThread int64) int32 {
	s, code := lookupScope(ctx)
	if code != statusOK {
		stats.rejectedStale.Add(1)
		return code
	}
	if code = s.check(callerThread); code != statusOK {
		return code
	}
	id, anchorKey, _, owner, generation, onAccept, onDrop, user, code := readDragTargetArgs(argsPtr)
	if code != statusOK {
		stats.rejectedInvalid.Add(1)
		return code
	}
	if owner != s.inst.owner || generation != s.lifecycle {
		stats.rejectedStale.Add(1)
		return statusStaleCtx
	}
	if onDrop == 0 || id == 0 {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	if s.menu != nil {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	box, ok := s.anchor(anchorKey)
	if !ok || box.N().ID.IsZero() {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	meta := dragCallback{owner: owner, generation: generation, targetID: id, onAccept: onAccept, onDrop: onDrop, user: user}
	inst := s.inst
	accept := func(source, target gfx.ID) bool {
		return inst.invokeDragAccept(meta, source)
	}
	drop := func(source, target gfx.ID) {
		inst.invokeDragDrop(meta, source)
	}
	box.DropTarget(inst.dragGesture(), accept, drop)
	stats.dragTarget.Add(1)
	return statusOK
}
