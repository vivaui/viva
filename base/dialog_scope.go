package base

import "github.com/vivaui/viva/gfx"

type dialogScope struct {
	owned []*dialogRoute
}

type dialogPartState struct {
	entry     *memoEntry
	node      int32
	used      bool
	first     gfx.ID
	previous  []declarationRoute
	recording []*memoEntry
}

// Dialog parts retain their existing layout nodes. The detached root owns
// their lifetimes without adding a container around any public callback. A
// Dialog keeps none of its caller's functions: it shows the caller's content,
// so the scope that declares it is declared in every paint while it shows
// (keptWithoutCaller), and its parts and root inputs are declared with it.
type dialogRoute struct {
	routeLife
	overlayRoot
	id             gfx.ID
	scope          gfx.Scope
	spec           DialogSpec
	box            Box
	parts          [3]dialogPartState
	set            bool
	node           Node
	extra          *Extra
	rootAnchor     *layoutAnchor
	attrs          bool
	declaring      bool
	checkOnly      bool
	inputRecording []*memoEntry
}

func (owner *identityOwner) dialogScope() *dialogScope {
	if owner.routes == nil {
		return nil
	}
	return owner.routes.dialogs
}

func (owner *identityOwner) makeDialogScope() *dialogScope {
	if owner.routes == nil {
		owner.routes = &routeScope{}
	}
	if owner.routes.dialogs == nil {
		owner.routes.dialogs = &dialogScope{}
	}
	return owner.routes.dialogs
}

func (owner *identityOwner) dialogCount() int {
	if scope := owner.dialogScope(); scope != nil {
		return len(scope.owned)
	}
	return 0
}

func (p *Page) declareDialog(spec DialogSpec) Box {
	id := p.ControlID(pkModal)
	if p.dialogRoutes == nil {
		p.dialogRoutes = make(map[gfx.ID]*dialogRoute)
	}
	r := p.dialogRoutes[id]
	if r == nil {
		r = &dialogRoute{id: id, scope: p.tree.Sub(id.Scope(), id.Name())}
		r.overlayRoot.init()
		p.dialogRoutes[id] = r
		p.dialogPeak = max(p.dialogPeak, len(p.dialogRoutes))
	}
	moved, fresh := r.declare(p)
	if moved {
		scope := r.owner.makeDialogScope()
		scope.owned = append(scope.owned, r)
	}
	parent := p.recording[len(p.recording)-1]
	checkOnly := p.checkingMemos() && parent.checkedCopy && (parent.routes == nil || p.memoRoutesUnchanged(parent))
	if checkOnly && r.set && r.spec != spec {
		panic("ui: MemoCheck: Dialog inputs changed with the same parent value (" + p.tree.Text(parent.id) + ")")
	}
	r.spec, r.set = spec, true
	if moved || fresh {
		p.recordDeclarations([]declarationRoute{{overlay: r}})
	}
	b := r.build(checkOnly)
	p.dialogPending = append(p.dialogPending, r)
	return b
}

func (r *dialogRoute) build(checkOnly bool) Box {
	c := current()

	p := r.page
	r.declaring, r.checkOnly = true, checkOnly
	p.overlay = true
	previous := r.begin(p, r.owner)
	defer r.restore(previous)
	b := c.f.Dialog(r.spec)
	d := &WidgetsOf(c.f).dialogs[b.N().Aux]
	d.route = r
	r.box = b
	nodes := [3]int32{d.header, d.body, d.footer}
	for i, node := range nodes {
		part := &r.parts[i]
		part.node, part.used = node, false
		p.SetScope(node, p.tree.Sub(r.scope, gfx.Index(i)))
		if part.entry != nil {
			r.preparePart(c.f, i)
		}
	}
	return b
}

func (r *dialogRoute) preparePart(f *Frame, kind int) {
	p, part := r.page, &r.parts[kind]
	id := r.scope.At(kind)
	entry := p.memos[id]
	if entry == nil {
		entry = &memoEntry{id: id, page: p}
		p.memos[id] = entry
	}
	part.entry = entry
	p.retainMemo(entry)
	canKeep := entry.active && !entry.invalid && !p.ctx.freshMemos && !p.holdsOpenComboList(entry) && !p.containsOpenCombo(entry) &&
		p.memoHit(entry, true, entry.previousSpan())
	check := p.checkingMemos() && canKeep && r.checkOnly
	clear(part.previous)
	part.previous = part.previous[:0]
	oldSpan, oldRect := *entry.previousSpan(), entry.Rect
	if check && entry.routes != nil {
		part.previous = append(part.previous, entry.routes.declarations...)
	}
	p.beginIdentityOwner(&entry.identityOwner)
	entry.reset()
	entry.checkedCopy = check
	if entry.shortcuts != nil {
		entry.shortcuts.begin()
	}
	f.Nodes[part.node].memo = p.memoBox(entry, part.node, false)
	if check && !oldSpan.Empty() {
		scope := entry.scrollScope()
		fixed := scope != nil && len(scope.routes) != 0 || entry.fixedOnMove()
		p.memoChecks = append(p.memoChecks, memoCheckOf{Span: oldSpan, at: oldRect, fixed: fixed})
		p.memoBoxes[len(p.memoBoxes)-1].check = int32(len(p.memoChecks))
	}
	entry.scale, entry.fonts = f.Surface.PixelScale(), f.Surface.FontGeneration()
	entry.epoch = p.epoch
}

func (r *dialogRoute) appendPart(kind int, fn func(), target Box) {
	part := &r.parts[kind]
	if part.entry == nil {
		r.mountPart(target.f, kind)
	}
	part.used = true
	r.runPart(kind, fn, target)
}

func (r *dialogRoute) mountPart(f *Frame, kind int) {
	previous := r.enterRoot()
	defer r.leaveInput(previous)
	r.preparePart(f, kind)
}

func (r *dialogRoute) declarationCount(kind int) int {
	entry := r.parts[kind].entry
	if entry.routes == nil {
		return 0
	}
	return len(entry.routes.declarations)
}

func (r *dialogRoute) runPart(kind int, fn func(), target Box) {
	p, part := r.page, &r.parts[kind]
	previous := p.recording
	p.recording = append(part.recording[:0], &r.root, part.entry)
	fresh := p.ctx.freshMemos
	parent := target.f.Parent
	p.ctx.freshMemos = fresh || part.entry.stale
	target.f.memoDepth++
	observation := target.f.Surface.BeginTimeObservation()
	defer func() {
		observed, transitions := target.f.Surface.EndTimeObservation(observation)
		part.entry.temporal = observed || part.entry.temporal
		part.entry.transitions = append(part.entry.transitions, transitions...)
		p.finishScopePopups(part.entry)
		target.f.Parent = parent
		target.f.memoDepth--
		p.ctx.freshMemos = fresh
		clear(p.recording[:cap(p.recording)])
		part.recording = trimFlexCapacity(p.recording)[:0]
		p.recording = previous
	}()
	target.Children(fn)
}

func (r *dialogRoute) finishDeclaration() {
	p := r.page
	n := r.box.N()
	if n.First != n.Last {
		panic("ui: content on a retained Dialog root is not retained; use Header, Body or Footer")
	}
	if r.declaring {
		if n.AnchorRef != 0 {
			target := Box{f: r.box.f, i: n.AnchorRef - 1, gen: r.box.gen}
			if r.checkOnly && r.attrs && (r.rootAnchor == nil || r.rootAnchor.id != target.N().ID) {
				panic("ui: MemoCheck: Dialog anchor changed with the same parent value")
			}
			if r.rootAnchor == nil {
				r.rootAnchor = new(layoutAnchor)
			}
			r.rootAnchor.bind(p, target)
			p.visitLayoutAnchor(r.rootAnchor)
			(PopupAnchor{retained: r.rootAnchor}).attach(r.box)
		} else if r.rootAnchor != nil {
			if r.checkOnly {
				panic("ui: MemoCheck: Dialog anchor changed with the same parent value")
			}
			r.rootAnchor.unlink(p)
			r.rootAnchor = nil
		}
	}
	r.node, r.attrs = *n, true
	if n.Ext != 0 {
		extra := &p.View.Frame.Exts[n.Ext]
		if extra.bind != 0 || n.memo != 0 || extra.gradient != 0 || extra.shadows != 0 || extra.States != 0 ||
			extra.Draws != 0 || extra.addons != 0 || extra.highlight != 0 || extra.links != 0 || extra.textArea != 0 {
			panic("ui: a frame-local decoration on a Dialog in a Memo is not yet retained")
		}
		if r.extra == nil {
			r.extra = new(Extra)
		}
		*r.extra = *extra
	} else {
		r.extra = nil
	}
	for i := range r.parts {
		part := &r.parts[i]
		if part.entry == nil {
			continue
		}
		if r.declaring && !part.used {
			p.View.Frame.Nodes[part.node].memo = 0
			p.retireMemo(part.entry)
			part.entry, part.first = nil, gfx.ID{}
			clear(part.previous)
			part.previous = nil
			continue
		}
		entry := part.entry
		if entry.checkedCopy && (entry.routes == nil || p.memoRoutesUnchanged(entry)) {
			var declarations []declarationRoute
			if entry.routes != nil {
				declarations = entry.routes.declarations
			}
			if !sameDeclarations(part.previous, declarations) {
				panic("ui: MemoCheck: Dialog part declarations changed with the same parent value (" + p.tree.Text(entry.id) + ")")
			}
		}
		entry.children.finish(p)
		p.finishMemoShortcuts(entry)
		part.first = p.View.Frame.FirstControl(part.node)
		part.previous = trimFlexCapacity(part.previous)
	}
	d := &WidgetsOf(p.View.Frame).dialogs[r.box.N().Aux]
	if r.spec.InitialFocusID.IsZero() {
		first := r.parts[dialogBodyPart].first
		if first.IsZero() {
			first = r.parts[dialogFooterPart].first
		}
		if first.IsZero() {
			first = r.spec.CloseID
		}
		d.spec.InitialFocusID = first
	}
	r.finish()
}

func (p *Page) finishDialogDeclarations() {
	for i, route := range p.dialogPending {
		route.finishDeclaration()
		p.dialogPending[i] = nil
	}
	p.dialogPending = trimFlexCapacity(p.dialogPending)[:0]
}

func (p *Page) finishDialogOwner(owner *identityOwner) {
	scope := owner.dialogScope()
	if scope == nil {
		return
	}
	owned := scope.owned[:0]
	for _, r := range scope.owned {
		p.identityWork.dialogs++
		if r.owner != owner {
			continue
		}
		if owner.holds(p, r.declared) {
			owned = append(owned, r)
		} else {
			r.stop()
			if r.rootAnchor != nil {
				r.rootAnchor.unlink(p)
				r.rootAnchor = nil
			}
			delete(p.dialogRoutes, r.id)
			r.owner, r.page, r.host, r.recording, r.inputRecording = nil, nil, nil, nil, nil
			r.extra = nil
		}
	}
	clear(scope.owned[len(owned):])
	scope.owned = trimFlexCapacity(owned)
	if len(scope.owned) == 0 {
		owner.routes.dialogs = nil
	}
}

func (b Box) retainedDialogRoot() *dialogRoute {
	n := b.N()
	if n.Flags&flagDialog != 0 && b.f.page != nil {
		return WidgetsOf(b.f).dialogs[n.Aux].route
	}
	return nil
}

// enterInput declares an input of the Dialog's root (a file drop, a drag) in
// the root's scope.
func (r *dialogRoute) enterInput() []*memoEntry { return r.enterRoot() }

func (r *dialogRoute) enterRoot() []*memoEntry {
	p := r.page
	previous := p.recording
	p.recording = append(r.inputRecording[:0], &r.root)
	return previous
}

func (r *dialogRoute) leaveInput(previous []*memoEntry) {
	p := r.page
	clear(p.recording[:cap(p.recording)])
	r.inputRecording = trimFlexCapacity(p.recording)[:0]
	p.recording = previous
}

func (p *Page) trimDialogRoutes() {
	if len(p.dialogRoutes) == 0 {
		p.dialogRoutes, p.dialogPeak = nil, 0
		return
	}
	if p.dialogPeak <= 128 || len(p.dialogRoutes) > p.dialogPeak/4 {
		return
	}
	next := make(map[gfx.ID]*dialogRoute, len(p.dialogRoutes))
	for id, route := range p.dialogRoutes {
		next[id] = route
	}
	p.dialogRoutes, p.dialogPeak = next, len(next)
}
