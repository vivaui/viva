package base

import (
	"slices"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/window"
)

type fieldScope struct {
	ids    []gfx.ID
	routes []*fieldEntry
}

type fieldInputs struct {
	editor                 *text.Editor
	value, model, hint     string
	selection, composition text.Range
	caret, maxRunes        int
	alignment              gfx.Alignment
	scroll, areaScroll     float32
	flags                  uint8
}

type fieldSelections struct {
	painted, scratch []text.Range
}

type fieldCache struct {
	bound           *boundText
	painted         fieldInputs
	selections      *fieldSelections
	bounds, visible Rect
	root            int32
}

func (entry *fieldEntry) inputs() fieldInputs {
	field := entry.field
	inputs := fieldInputs{
		editor: field.editor, hint: field.Hint, alignment: field.Alignment,
		maxRunes: field.maxRunes, scroll: field.scroll.Offset(),
	}
	if entry.cache.bound != nil {
		inputs.model = *entry.cache.bound.value
	}
	if editor := field.editor; editor != nil {
		inputs.value = editor.String()
		inputs.selection, inputs.caret = editor.Selection(), editor.Caret()
		var composing bool
		inputs.composition, composing = editor.Composition()
		if composing {
			inputs.flags |= 1 << 6
		}
	}
	if field.area != nil && entry.area {
		inputs.areaScroll = field.area.Scroll
	}
	for i, set := range [...]bool{
		field.Secure, field.Invalid, field.Warning, field.Disabled,
		field.ReadOnly, field.secret,
	} {
		if set {
			inputs.flags |= 1 << i
		}
	}
	return inputs
}

func (owner *identityOwner) fieldScope() *fieldScope {
	if owner.routes == nil {
		return nil
	}
	return owner.routes.fields
}

func (owner *identityOwner) makeFieldScope() *fieldScope {
	if owner.routes == nil {
		owner.routes = &routeScope{}
	}
	if owner.routes.fields == nil {
		owner.routes.fields = &fieldScope{}
	}
	return owner.routes.fields
}

func (owner *identityOwner) fieldCount() int {
	if scope := owner.fieldScope(); scope != nil {
		return len(scope.ids)
	}
	return 0
}

func (p *Page) keepField(id gfx.ID, field *Field, box int32, area bool) *fieldEntry {
	if p.fieldRoutes == nil {
		p.fieldRoutes = make(map[gfx.ID]*fieldEntry)
	}
	entry := p.fieldRoutes[id]
	if entry == nil {
		entry = &fieldEntry{ID: id}
		p.fieldRoutes[id] = entry
		p.fieldPeak = max(p.fieldPeak, len(p.fieldRoutes))
	}
	// Preserve the existing first-declaration route for a repeated identity.
	if entry.epoch == p.epoch {
		return entry
	}
	owner := p.identityOwner()
	if entry.owner != owner {
		if entry.owner != nil {
			invalidateIdentityOwner(entry.owner)
			p.queueIdentityOwner(entry.owner)
		}
		owner.makeFieldScope().ids = append(owner.fieldScope().ids, id)
		entry.owner = owner
	}
	if entry.field != nil && entry.field != field {
		entry.detach()
	}
	entry.field, entry.box, entry.area, entry.epoch = field, box, area, p.epoch
	entry.key, entry.paste, entry.editMenu = nil, nil, false
	field.mount, field.ID = entry, id
	if entry.cache == nil {
		entry.cache = &fieldCache{}
	}
	cache := entry.cache
	cache.bound = p.texts[id]
	cache.painted = entry.inputs()
	if field.editor != nil && field.editor.SelectionCount() > 1 {
		if cache.selections == nil {
			cache.selections = &fieldSelections{}
		}
		cache.selections.painted = field.editor.SelectionsInto(cache.selections.painted)
	} else {
		cache.selections = nil
	}
	owner.touched++
	p.appendFieldRoutes([]*fieldEntry{entry})
	return entry
}

func (p *Page) appendFieldRoutes(entries []*fieldEntry) {
	p.fields = append(p.fields, entries...)
	for _, memo := range p.routeScopes() {
		scope := memo.makeFieldScope()
		scope.routes = append(scope.routes, entries...)
	}
}

func (p *Page) keepMemoFields(memo *memoEntry) {
	if scope := memo.fieldScope(); scope != nil {
		p.appendFieldRoutes(scope.routes)
	}
}

func (p *Page) liveField(id gfx.ID) *fieldEntry {
	if id.IsZero() {
		return nil
	}
	if entry := p.fieldRoutes[id]; entry != nil && entry.owner.current(p.epoch) {
		return entry
	}
	return nil
}

func (p *Page) memoFieldsUnchanged(memo *memoEntry) bool {
	if scope := memo.fieldScope(); scope != nil {
		for _, entry := range scope.routes {
			cache := entry.cache
			if !entry.owner.current(p.epoch) || cache == nil || cache.painted != entry.inputs() || entry.field.changed {
				return false
			}
			if editor := entry.field.editor; editor != nil {
				if cache.selections == nil {
					if editor.SelectionCount() != 1 {
						return false
					}
				} else {
					selected := cache.selections
					selected.scratch = editor.SelectionsInto(selected.scratch)
					if !slices.Equal(selected.painted, selected.scratch) {
						return false
					}
				}
			}
		}
	}
	return true
}

func (entry *fieldEntry) detach() {
	if field := entry.field; field != nil && field.mount == entry {
		field.mount, field.ID = nil, gfx.ID{}
		field.input = window.TextInput{}
		field.blink.Rest()
		if field.area != nil {
			field.area.Painted, field.area.CaretShown = false, false
		}
	}
}

func (p *Page) finishFieldOwner(owner *identityOwner) {
	scope := owner.fieldScope()
	if scope == nil {
		return
	}
	ids := scope.ids[:0]
	for _, id := range scope.ids {
		p.identityWork.fields++
		entry := p.fieldRoutes[id]
		if entry == nil || entry.owner != owner {
			continue
		}
		if owner.holds(p, entry.epoch) {
			ids = append(ids, id)
		} else {
			entry.detach()
			delete(p.fieldRoutes, id)
		}
	}
	scope.ids = trimFlexCapacity(ids)
	if !owner.active {
		clear(scope.routes)
		scope.routes = nil
	}
	if len(scope.ids) == 0 && len(scope.routes) == 0 {
		owner.routes.fields = nil
	}
}

func (p *Page) trimFieldRoutes() {
	if len(p.fieldRoutes) == 0 {
		p.fieldRoutes, p.fieldPeak = nil, 0
		return
	}
	if p.fieldPeak <= 128 || len(p.fieldRoutes) > p.fieldPeak/4 {
		return
	}
	next := make(map[gfx.ID]*fieldEntry, len(p.fieldRoutes))
	for id, entry := range p.fieldRoutes {
		next[id] = entry
	}
	p.fieldRoutes, p.fieldPeak = next, len(next)
}

func (p *Page) finishFieldOptions() {
	f := p.View.Frame
	for _, entry := range p.fields {
		if entry.epoch != p.epoch || entry.box < 0 {
			continue
		}
		if entry.cache != nil {
			// Secure is chained after registration; later menu edits must not
			// replace the text snapshot that was actually declared.
			entry.cache.painted.flags &^= 1 << 5
			if entry.field.secret {
				entry.cache.painted.flags |= 1 << 5
			}
		}
		if !entry.editMenu {
			continue
		}
		n := &f.Nodes[entry.box]
		switch n.Kind {
		case kindInput:
			snapshot := &WidgetsOf(f).inputs[n.Aux]
			entry.readOnly, entry.disabled, entry.secure = snapshot.ReadOnly, snapshot.Disabled, snapshot.Secure
		case kindTextarea:
			snapshot := &WidgetsOf(f).textareas[n.Aux]
			entry.readOnly, entry.disabled, entry.secure = snapshot.ReadOnly, snapshot.Disabled, snapshot.Secure
		}
		entry.disabled = entry.disabled || f.Disabled(n)
	}
}

func (p *Page) finishFieldPaint() {
	f := p.View.Frame
	for _, entry := range p.fields {
		if entry.epoch != p.epoch || entry.box < 0 || entry.cache == nil {
			continue
		}
		entry.readGeometry(f)
		cache := entry.cache
		cache.painted.scroll = entry.field.scroll.Offset()
		if entry.area && entry.field.area != nil {
			cache.painted.areaScroll = entry.field.area.Scroll
		}
	}
}

// readGeometry reads where the field is now from the frame: its rectangle,
// what of it is visible, and the root it is in.
func (entry *fieldEntry) readGeometry(f *Frame) {
	n := &f.Nodes[entry.box]
	cache := entry.cache
	cache.bounds, cache.visible, cache.root = n.Rect, n.Rect, f.rootOf(entry.box)
	for parent := n.Parent; parent >= 0; parent = f.Nodes[parent].Parent {
		if clip := &f.Nodes[parent]; clip.Flags&flagClip != 0 {
			cache.visible = intersect(cache.visible, clip.Rect)
		}
	}
}

func (memo *memoEntry) fixedFields() bool {
	if scope := memo.fieldScope(); scope != nil {
		for _, entry := range scope.routes {
			if entry.area {
				return true
			}
		}
	}
	return false
}

func (p *Page) replayFieldGeometry(memo *memoEntry, node int32, dx, dy float32) {
	if scope := memo.fieldScope(); scope != nil {
		root := p.View.Frame.rootOf(node)
		for _, entry := range scope.routes {
			cache := entry.cache
			cache.bounds.X, cache.bounds.Y = cache.bounds.X+dx, cache.bounds.Y+dy
			cache.visible.X, cache.visible.Y = cache.visible.X+dx, cache.visible.Y+dy
			cache.root = root
		}
	}
}
