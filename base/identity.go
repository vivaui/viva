package base

import (
	"slices"

	"github.com/vivaui/viva/gfx"
)

// Identity records belong to the declaration that created them, not to a paint.
// An unchanged descendant stays live through its retained parent.
type identityOwner struct {
	parent                          *identityOwner
	epoch, priorEpoch, previousSeen uint32
	lastAlive                       uint32
	touched                         int
	Bound                           []boundKey
	named                           *identityNames
	States                          []protoStateKey
	routes                          *routeScope
	visited, queued                 uint32
	active                          bool
	invalid                         bool
	reconcile                       bool
}

// Ordinary positional rows have no caller keys or bound names.
// Allocate these lists only when a name actually enters this scope.
type identityNames struct {
	names   []gfx.ID
	keys    []keyKey
	intKeys []intKey
}

func (o *identityOwner) nameLists() *identityNames {
	if o.named == nil {
		o.named = new(identityNames)
	}
	return o.named
}
func (o *identityOwner) nameCount() int {
	if o.named == nil {
		return 0
	}
	return len(o.named.keys) + len(o.named.intKeys) + len(o.named.names)
}

type identityWork struct {
	owners, keys, bounds, names, states, controls, scrolls, lists, fields, numeric, roving, groups, drops, drags, trees, tables, forms, modals, drawers, alerts, focusBindings, effects, dialogs, menuDeclarations, popovers, combos, textSelections, pickers, toasts, selects, memos, expired int
}

type identityExpiry struct {
	seen  uint32
	name  gfx.ID
	state protoStateKey
	memo  *memoEntry
	kind  uint8
}

const (
	expireName uint8 = iota
	expireState
	expireMemo
)

func (p *Page) identityOwner() *identityOwner {
	if n := len(p.recording); n != 0 {
		return &p.recording[n-1].identityOwner
	}
	if p.paintingMemo != nil {
		return &p.paintingMemo.identityOwner
	}
	return &p.identities
}

func (p *Page) queueIdentityOwner(owner *identityOwner) {
	if owner.queued != p.epoch {
		owner.queued = p.epoch
		p.identityDirty = append(p.identityDirty, owner)
	}
}

func (p *Page) beginIdentityOwner(owner *identityOwner) {
	if scope := owner.tableScope(); scope != nil {
		scope.next = 0
	}
	if owner.routes != nil && len(owner.routes.popups) != 0 {
		clear(owner.routes.popups)
		owner.routes.popups = owner.routes.popups[:0]
	}
	owner.priorEpoch = owner.epoch
	owner.previousSeen = owner.lastAlive
	if owner.active {
		owner.previousSeen = p.epoch - 1
	}
	owner.epoch, owner.active = p.epoch, true
	owner.touched = 0
	owner.invalid = false
	p.queueIdentityOwner(owner)
}

func invalidateIdentityOwner(owner *identityOwner) {
	if owner != nil {
		owner.reconcile = true
	}
	for owner != nil {
		owner.invalid = true
		owner = owner.parent
	}
}

func (owner *identityOwner) current(epoch uint32) bool {
	if !owner.active {
		return false
	}
	if owner.parent == nil {
		return true
	}
	if owner.parent.epoch == epoch {
		return owner.visited == epoch
	}
	return owner.parent.current(epoch)
}

// holds reports whether a record of the owner's, last declared in epoch, is
// still its own. An owner that ran in this paint holds what it declared in it.
// A scope the paint keeps holds what it declared in the paint it ran, until
// another scope takes the record from it: it is reconciled for that record
// alone, not as a scope that declared in this paint and left the rest behind.
func (owner *identityOwner) holds(p *Page, epoch uint32) bool {
	return owner.active && (owner.epoch != p.epoch || epoch == p.epoch)
}

// A record from the last declaration was seen in every retained paint. Once
// its owner reruns, the same record was last seen in the preceding paint.
func (p *Page) identityEpoch(seen uint32, owner *identityOwner) uint32 {
	if owner == nil {
		return seen
	}
	if seen == owner.epoch {
		if !owner.active {
			return owner.lastAlive
		}
		if owner.current(p.epoch) {
			return p.epoch
		}
		return p.epoch - 1
	}
	if owner.epoch == p.epoch && seen == owner.priorEpoch {
		return owner.previousSeen
	}
	return seen
}

func (p *Page) expireIdentity(item identityExpiry) {
	delay := uint32(3)
	if item.kind == expireMemo {
		delay = 1
	}
	if p.epoch-item.seen >= delay {
		p.dropIdentity(item)
		return
	}
	due := item.seen + delay
	p.identityExpiry[due%uint32(len(p.identityExpiry))] = append(p.identityExpiry[due%uint32(len(p.identityExpiry))], item)
}

func (p *Page) dropIdentity(item identityExpiry) {
	switch item.kind {
	case expireName:
		if entry, ok := p.names[item.name]; ok && entry.owner == nil && entry.seen == item.seen {
			delete(p.names, item.name)
			p.dropBoundText(item.name)
		}
	case expireState:
		if entry, ok := p.States[item.state]; ok && entry.owner == nil && entry.epoch == item.seen {
			delete(p.States, item.state)
		}
	case expireMemo:
		m := item.memo
		if !m.active && m.retired == item.seen && p.memos[m.id] == m {
			delete(p.memos, m.id)
		}
	}
}

// finishIdentityOwner reconciles what an owner holds with what it declared in
// this paint or, for a scope the paint keeps, with what is still its own: a
// record another scope took from it is given up, and the rest stays as it was.
func (p *Page) finishIdentityOwner(owner *identityOwner) {
	p.identityWork.owners++
	if owner.active && !owner.reconcile && owner.touched ==
		owner.nameCount()+len(owner.Bound)+len(owner.States)+
			owner.controlCount()+owner.scrollCount()+owner.listCount()+owner.fieldCount()+
			owner.numericCount()+owner.rovingCount()+owner.focusGroupCount()+owner.fileDropCount()+
			owner.dragCount()+owner.treeCount()+owner.tableCount()+owner.formCount()+
			owner.modalCount()+owner.drawerCount()+owner.alertCount()+owner.focusBindingCount()+
			owner.effectCount()+owner.dialogCount()+owner.menuDeclarationCount()+owner.popoverCount()+
			owner.comboCount()+owner.textSelectionCount()+owner.pickerCount()+owner.toastCount()+owner.selectCount()+owner.popupCount() {
		return
	}
	owner.reconcile = false
	if named := owner.named; named != nil {
		keys := named.keys[:0]
		for _, key := range named.keys {
			p.identityWork.keys++
			entry, ok := p.keys[key]
			if !ok || entry.owner != owner {
				continue
			}
			if owner.holds(p, entry.epoch) {
				keys = append(keys, key)
			} else {
				delete(p.keys, key)
				p.record(key.Parent).keys.give(entry.slot, p.epoch)
			}
		}
		clear(named.keys[len(keys):])
		named.keys = keys
		intKeys := named.intKeys[:0]
		for _, key := range named.intKeys {
			p.identityWork.keys++
			entry, ok := p.intKeys[key]
			if !ok || entry.owner != owner {
				continue
			}
			if owner.holds(p, entry.epoch) {
				intKeys = append(intKeys, key)
			} else {
				delete(p.intKeys, key)
				p.record(key.Parent).keys.give(entry.slot, p.epoch)
			}
		}
		named.intKeys = intKeys
	}
	bounds := owner.Bound[:0]
	for _, key := range owner.Bound {
		p.identityWork.bounds++
		entry, ok := p.Bound[key]
		if !ok || entry.owner != owner {
			continue
		}
		if owner.holds(p, entry.epoch) {
			bounds = append(bounds, key)
		} else {
			delete(p.Bound, key)
			if entry.ID.Scope() == p.freshAt {
				slot, _ := entry.ID.Name().Index()
				p.fresh.give(uint32(slot), p.epoch)
			}
		}
	}
	clear(owner.Bound[len(bounds):])
	owner.Bound = bounds
	if named := owner.named; named != nil {
		names := named.names[:0]
		for _, id := range named.names {
			p.identityWork.names++
			entry, ok := p.names[id]
			if !ok || entry.owner != owner {
				continue
			}
			if owner.holds(p, entry.seen) {
				names = append(names, id)
			} else {
				entry.seen, entry.owner = p.identityEpoch(entry.seen, owner), nil
				p.names[id] = entry
				p.expireIdentity(identityExpiry{kind: expireName, name: id, seen: entry.seen})
			}
		}
		named.names = names
		if !owner.active && owner.nameCount() == 0 {
			owner.named = nil
		}
	}
	states := owner.States[:0]
	for _, key := range owner.States {
		p.identityWork.states++
		entry, ok := p.States[key]
		if !ok || entry.owner != owner {
			continue
		}
		if owner.holds(p, entry.epoch) {
			states = append(states, key)
		} else {
			entry.epoch, entry.owner = p.identityEpoch(entry.epoch, owner), nil
			p.States[key] = entry
			p.expireIdentity(identityExpiry{kind: expireState, state: key, seen: entry.epoch})
		}
	}
	clear(owner.States[len(states):])
	owner.States = states
	if routes := owner.routes; routes != nil {
		controls := routes.controls[:0]
		for _, id := range routes.controls {
			p.identityWork.controls++
			entry, ok := p.controls[id]
			if !ok || entry.owner != owner {
				continue
			}
			if owner.holds(p, entry.epoch) {
				controls = append(controls, id)
			} else {
				if p.pinchRoute == pinchRouteControl && p.pinchControl == id {
					p.dropPinch()
				}
				delete(p.controls, id)
				if entry.claimed {
					p.claims = slices.DeleteFunc(p.claims, func(claimed gfx.ID) bool { return claimed == id })
				}
			}
		}
		routes.controls = trimFlexCapacity(controls)
	}
	if scope := owner.scrollScope(); scope != nil {
		store := &p.View.Frame.Scrolls
		ids := scope.ids[:0]
		for _, id := range scope.ids {
			p.identityWork.scrolls++
			slot := store.slots[id]
			if slot == nil || slot.owner != owner {
				continue
			}
			if owner.holds(p, slot.declared) {
				ids = append(ids, id)
			} else {
				store.release(slot)
			}
		}
		scope.ids = trimFlexCapacity(ids)
		if !owner.active {
			clear(scope.routes)
			scope.routes = nil
		}
		if len(scope.ids) == 0 && len(scope.routes) == 0 {
			owner.routes.scrolls = nil
		}
	}
	p.finishListOwner(owner)
	p.finishFieldOwner(owner)
	p.finishNumericOwner(owner)
	p.finishRovingOwner(owner)
	p.finishFocusOwner(owner)
	p.finishFileDropOwner(owner)
	p.finishDragOwner(owner)
	p.finishTreeOwner(owner)
	p.finishTableOwner(owner)
	p.finishFormOwner(owner)
	p.finishModalOwner(owner)
	p.finishDrawerOwner(owner)
	p.finishAlertOwner(owner)
	p.finishFocusBindingOwner(owner)
	p.finishEffectOwner(owner)
	p.finishDialogOwner(owner)
	p.finishMenuDeclarationOwner(owner)
	p.finishPopoverOwner(owner)
	p.finishComboOwner(owner)
	p.finishTextSelectionOwner(owner)
	p.finishPickerOwner(owner)
	p.finishToastOwner(owner)
	p.finishSelectOwner(owner)
	if owner.routes != nil && !owner.active {
		clear(owner.routes.declarations)
		owner.routes.declarations = nil
	}
	if owner.routes != nil && len(owner.routes.controls) == 0 && owner.routes.scrolls == nil && owner.routes.lists == nil && owner.routes.fields == nil && owner.routes.numeric == nil && owner.routes.roving == nil && owner.routes.groups == nil && owner.routes.drops == nil && owner.routes.drags == nil && owner.routes.trees == nil && owner.routes.tables == nil && owner.routes.forms == nil && owner.routes.modals == nil && owner.routes.drawers == nil && owner.routes.alerts == nil && owner.routes.focusBindings == nil && owner.routes.effects == nil && owner.routes.dialogs == nil && len(owner.routes.declarations) == 0 && owner.routes.anchor == nil && len(owner.routes.popups) == 0 &&
		owner.routes.pickers == nil && owner.routes.toasts == nil && owner.routes.selects == nil &&
		owner.routes.menuDeclarations == nil && owner.routes.combos == nil && owner.routes.textSelections == nil &&
		owner.routes.popovers == nil && len(owner.routes.deriveds) == 0 {
		owner.routes = nil
	}
}

func (p *Page) sweepIdentities() {
	for i := 0; i < len(p.identityDirty); i++ {
		owner := p.identityDirty[i]
		p.finishIdentityOwner(owner)
		owner.queued = 0
		p.identityDirty[i] = nil
	}
	p.identityDirty = trimFlexCapacity(p.identityDirty)[:0]
	p.trimControlRoutes()
	p.trimFieldRoutes()
	p.trimRovingRoutes()
	p.trimFocusGroups()
	p.trimDragRoutes()
	p.trimModalRoutes()
	p.trimDrawerRoutes()
	p.trimAlertRoutes()
	p.trimDialogRoutes()
	p.trimMenuDeclarations()
	p.trimPopoverRoutes()
	p.trimToastRoutes()
	p.trimAnchorNames()
	if p.View.Frame != nil {
		p.View.Frame.Scrolls.trim()
	}
	if p.unswept {
		// The declaration before this one was a click's and swept nothing: what
		// was due in it is due now, or a page that only gets clicks never drops it.
		p.unswept = false
		p.expireIdentities(p.epoch - 1)
	}
	p.expireIdentities(p.epoch)
	p.trimBoundTexts()
}

// expireIdentities drops what was to be looked at in the declaration epoch and
// has not been seen since.
func (p *Page) expireIdentities(epoch uint32) {
	index := epoch % uint32(len(p.identityExpiry))
	bucket := p.identityExpiry[index]
	kept := bucket[:0]
	for _, item := range bucket {
		p.identityWork.expired++
		delay := uint32(3)
		if item.kind == expireMemo {
			delay = 1
		}
		if p.epoch-item.seen >= delay {
			p.dropIdentity(item)
		} else {
			kept = append(kept, item)
		}
	}
	clear(bucket[len(kept):])
	p.identityExpiry[index] = trimFlexCapacity(kept)
}

// closeOverlayRoots retires the roots overlays declared their contents on. They
// hang off their callers rather than off the page's list of Memos, so closing
// the page has to end them itself: what they own would otherwise stay live and
// keep routing input for a page that is closed.
func (p *Page) closeOverlayRoots() {
	for _, r := range p.modalRoutes {
		r.stop()
	}
	for _, r := range p.drawerRoutes {
		r.stop()
	}
	for _, r := range p.dialogRoutes {
		r.stop()
	}
	for _, r := range p.menuDeclarations {
		r.stop()
	}
	for _, r := range p.popoverRoutes {
		r.stop()
	}
	clear(p.modalRoutes)
	clear(p.drawerRoutes)
	clear(p.dialogRoutes)
	clear(p.menuDeclarations)
	clear(p.popoverRoutes)
	p.modalRoutes, p.drawerRoutes, p.dialogRoutes, p.menuDeclarations, p.popoverRoutes = nil, nil, nil, nil, nil
	p.modalPeak, p.drawerPeak, p.dialogPeak, p.menuDeclarationPeak, p.popoverPeak = 0, 0, 0, 0, 0
	p.dialogPending = nil
	p.detachedRoots = 0
	clear(p.toastRoutes)
	p.toastRoutes, p.toastPeak = nil, 0
}

func (p *Page) closeIdentities() {
	p.replayRetention.Release()
	p.replayRetention = nil
	p.rootScope.dropDeps()
	p.rootScope.routes = nil
	p.closeOverlayRoots()
	p.memoRoots.begin()
	p.memoRoots.finish(p)
	if p.identities.active {
		p.identities.active = false
		p.identities.lastAlive = p.epoch - 1
		p.queueIdentityOwner(&p.identities)
	}
	p.sweepIdentities()
	for i, bucket := range p.identityExpiry {
		for _, item := range bucket {
			p.dropIdentity(item)
		}
		clear(bucket)
		p.identityExpiry[i] = nil
	}
	p.trimBoundTexts()
	p.kept.ok = false
	clear(p.listStates)
	p.listStates = nil
	clear(p.fields)
	p.fields = nil
	clear(p.sliders)
	clear(p.splitters)
	p.sliders, p.splitters = nil, nil
	clear(p.rovers)
	p.rovers = nil
	clear(p.groups)
	clear(p.groupIDs)
	p.groups, p.groupIDs = nil, nil
	clear(p.fileDrops)
	p.fileDrops = nil
	clear(p.drags)
	p.drags = nil
	clear(p.trees)
	p.trees = nil
	clear(p.tables)
	p.tables = nil
	clear(p.menus)
	clear(p.contexts)
	p.menus, p.contexts = nil, nil
	clear(p.combos)
	p.combos = nil
	clear(p.pickers)
	p.pickers = nil
	clear(p.selects)
	p.selects = nil
	clear(p.openCombos)
	p.openCombos = nil
	clear(p.focusPaint)
	p.focusPaint = nil
	clear(p.layoutAnchors)
	p.layoutAnchors = nil
	p.popupAnchors, p.anchorNames = nil, nil
	p.popupAnchorPeak, p.anchorNamePeak = 0, 0
	p.clearPinch()
	p.trimFocusFields()
	if p.View.Frame != nil {
		p.View.Frame.Scrolls.close()
		clear(p.View.Frame.scrollRoutes)
		p.View.Frame.scrollRoutes = nil
	}
}
