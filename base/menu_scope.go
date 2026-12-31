package base

import (
	"unsafe"

	"github.com/vivaui/viva/gfx"
)

type menuDeclarationScope struct {
	owned []*menuDeclaration
}

type menuDeclarationKind uint8

const (
	menuAtDeclaration menuDeclarationKind = iota
	menuElementDeclaration
	menuContextDeclaration
	menuContextAtDeclaration
)

type menuDeclaration struct {
	routeLife
	overlayRoot
	open   *bool
	at     Rect
	anchor layoutAnchor
	menu   *MenuItems
	check  *menuAtCheck
	scope  gfx.Scope
	layer  uint16
	kind   menuDeclarationKind
	set    bool
}

type menuAtCheck struct {
	rows               []menuRowValue
	side               menuSide
	rowSize, fontSize  float32
	widthMin, widthMax float32
	unpainted, shown   bool
}

// Drawing functions remain explicit callbacks. Check mode compares their
// presence and all declarative row data without reflecting over functions.
type menuRowValue struct {
	kind                           MenuRowKind
	label, mnemonic, description   string
	icon                           menuIconValue
	modifiers                      gfx.Modifiers
	char                           byte
	key                            gfx.Key
	destructive, disabled, submenu bool
	trailingWidth, height          float32
	trailing, content, pageContent bool
	checked                        int8
}

type menuIconValue struct {
	viewBox, viewHeight, stroke float32
	cap                         gfx.StrokeCap
	join                        gfx.StrokeJoin
	commands                    *gfx.PathCommand
	layers                      *gfx.IconLayer
	commandCount, layerCount    int
}

func menuIconInputs(icon gfx.Icon) menuIconValue {
	value := menuIconValue{
		viewBox: icon.ViewBox, viewHeight: icon.ViewHeight, stroke: icon.Stroke,
		cap: icon.Cap, join: icon.Join, commandCount: len(icon.Commands), layerCount: len(icon.Layers),
	}
	// Compiled icons are immutable, as the renderer's icon cache requires.
	if len(icon.Commands) != 0 {
		value.commands = &icon.Commands[0]
	}
	if len(icon.Layers) != 0 {
		value.layers = &icon.Layers[0]
	}
	return value
}

func menuRowInputs(row *MenuRow) menuRowValue {
	return menuRowValue{
		kind: row.Kind, label: row.Label, mnemonic: row.mnemonic, description: row.description,
		icon: menuIconInputs(row.icon), modifiers: row.modifiers, char: row.char, key: row.key,
		destructive: row.destructive, disabled: row.disabled, submenu: row.submenu,
		trailingWidth: row.trailingWidth, height: row.height, trailing: row.trailing != nil,
		content: row.Content != nil, pageContent: row.pageContent != nil, checked: row.checked,
	}
}

func (owner *identityOwner) menuDeclarationScope() *menuDeclarationScope {
	if owner.routes == nil {
		return nil
	}
	return owner.routes.menuDeclarations
}

func (owner *identityOwner) makeMenuDeclarationScope() *menuDeclarationScope {
	if owner.routes == nil {
		owner.routes = &routeScope{}
	}
	if owner.routes.menuDeclarations == nil {
		owner.routes.menuDeclarations = &menuDeclarationScope{}
	}
	return owner.routes.menuDeclarations
}

func (owner *identityOwner) menuDeclarationCount() int {
	if scope := owner.menuDeclarationScope(); scope != nil {
		return len(scope.owned)
	}
	return 0
}

func (p *Page) declareMenuAt(open *bool, anchor Rect, body func(*MenuItems)) {
	scope := p.BoundScope(pkMenu, unsafe.Pointer(open))
	p.declareRetainedMenu(scope, open, Box{}, anchor, menuAtDeclaration, body)
}

func (p *Page) declareElementMenu(anchor Box, open *bool, body func(*MenuItems)) {
	scope := p.BoundScope(pkMenu, unsafe.Pointer(open))
	p.declareRetainedMenu(scope, open, anchor, Rect{}, menuElementDeclaration, body)
}

func (p *Page) declareContextMenu(anchor Box, open *bool, at Rect, body func(*MenuItems)) {
	id := anchor.N().ID
	if id.IsZero() {
		panic("ui: ContextMenu needs a target with an identity: a control, or a container given Hit")
	}
	scope := p.tree.Sub(id.Scope(), id.Name())
	kind := menuContextDeclaration
	if open != nil {
		scope = p.BoundScope(pkMenu, unsafe.Pointer(open))
		kind = menuContextAtDeclaration
	}
	p.declareRetainedMenu(scope, open, anchor, at, kind, body)
}

func (p *Page) declareRetainedMenu(scope gfx.Scope, open *bool, anchor Box, at Rect, kind menuDeclarationKind, body func(*MenuItems)) {
	c := current()

	if p.menuDeclarations == nil {
		p.menuDeclarations = make(map[gfx.Scope]*menuDeclaration)
	}
	r := p.menuDeclarations[scope]
	if r == nil {
		r = &menuDeclaration{scope: scope, menu: &MenuItems{sub: -1}}
		r.overlayRoot.init()
		p.menuDeclarations[scope] = r
		p.menuDeclarationPeak = max(p.menuDeclarationPeak, len(p.menuDeclarations))
	}
	moved, fresh := r.declare(p)
	if moved {
		owner := r.owner.makeMenuDeclarationScope()
		owner.owned = append(owner.owned, r)
	}
	parent := p.recording[len(p.recording)-1]
	checkOnly := p.checkingMemos() && parent.checkedCopy && (parent.routes == nil || p.memoRoutesUnchanged(parent))
	if checkOnly && r.set && (r.open != open || r.at != at || r.kind != kind ||
		r.layer != WidgetsOf(c.f).layer || kind != menuAtDeclaration && r.anchor.id != anchor.N().ID) {
		panic("ui: MemoCheck: Menu inputs changed with the same parent value (" + p.tree.Text(parent.id) + ")")
	}
	if kind != menuAtDeclaration {
		r.anchor.bind(p, anchor)
	} else {
		r.anchor.unlink(p)
	}
	r.open, r.at, r.kind, r.layer, r.set = open, at, kind, WidgetsOf(c.f).layer, true
	if moved || fresh {
		p.recordDeclarations([]declarationRoute{{overlay: r}})
	}
	r.render(checkOnly, body)
}

// render declares the menu as it is now, body being the caller's rows. A kept
// caller has none to give: it reports false when the menu shows, and the paint
// is taken again with the caller declared.
func (r *menuDeclaration) render(checkOnly bool, body func(*MenuItems)) bool {
	c := current()

	p, menu := r.page, r.menu
	menu.page, menu.f = p, c.f
	menu.context = r.kind == menuContextDeclaration || r.kind == menuContextAtDeclaration
	menu.anchor = nil
	scope := r.scope
	open := r.open
	if r.kind != menuAtDeclaration {
		p.visitLayoutAnchor(&r.anchor)
	}
	if menu.context {
		if r.kind == menuContextDeclaration || *open {
			p.contexts = append(p.contexts, contextTarget{ID: r.anchor.id, menu: menu, f: c.f, target: -1, anchor: &r.anchor})
		}
		p.ensureMenuRoutes()
		if r.kind == menuContextDeclaration {
			scope = p.tree.Sub(scope, p.menuName)
			open = &menu.shown
			if canvas := c.f.Surface; canvas != nil {
				if event, ok := canvas.PointerOn(r.anchor.id); ok && event.Kind == gfx.PointerDown && event.Button == gfx.PointerButtonSecondary {
					menu.shown, menu.at = true, Rect{X: event.X, Y: event.Y}
					canvas.Consume()
				}
			}
		} else {
			menu.at = r.at
		}
	} else if r.kind == menuElementDeclaration {
		menu.anchor = &r.anchor
	}
	menu.open, menu.scope = open, scope
	if !*open {
		r.stop()
		if menu.paintCheck != nil {
			menu.paintCheck.set = false
		}
		if r.check != nil {
			r.check.shown = false
		}
		return true
	}
	if body == nil {
		return false
	}
	unchanged := r.root.routes == nil || p.memoRoutesUnchanged(&r.root)
	previous := r.begin(p, r.owner)
	defer r.restore(previous)
	// The menus declared from here on are compared with their last paint when the
	// caller would have been kept: what it showed then is what a caller that was
	// not declared again would show now.
	outer, outerRetained := p.menuCompare, p.menuRetained
	p.menuCompare, p.menuRetained = p.checkingMemos() && checkOnly && unchanged, true
	defer func() { p.menuCompare, p.menuRetained = outer, outerRetained }()
	widgets := WidgetsOf(c.f)
	layer := widgets.layer
	widgets.layer = r.layer
	defer func() { widgets.layer = layer }()
	var origin *menuOrigin
	if r.kind == menuAtDeclaration {
		origin = &menuOrigin{open: open, at: r.at, anchored: true}
	}
	p.DeclareMenu(menu, scope, open, -1, origin, body)
	if p.checkingMemos() {
		r.checkRows(menu, checkOnly && unchanged && (r.root.routes == nil || p.memoRoutesUnchanged(&r.root)))
	}
	r.finish()
	return true
}

func (r *menuDeclaration) checkRows(menu *MenuItems, compare bool) {
	if r.check == nil {
		r.check = &menuAtCheck{}
	}
	check := r.check
	differs := len(check.rows) != len(menu.Items) || check.side != menu.side ||
		check.rowSize != menu.rowSize || check.fontSize != menu.fontSize || check.widthMin != menu.widthMin ||
		check.widthMax != menu.widthMax || check.unpainted != menu.unpainted
	if compare && check.shown && !differs {
		for i := range menu.Items {
			if check.rows[i] != menuRowInputs(&menu.Items[i]) {
				differs = true
				break
			}
		}
	}
	if compare && check.shown && differs {
		panic("ui: MemoCheck: Menu rows changed with the same parent value (" + r.page.tree.Text(r.scope.At(MenuFocus)) + ")")
	}
	clear(check.rows)
	check.rows = check.rows[:0]
	for i := range menu.Items {
		check.rows = append(check.rows, menuRowInputs(&menu.Items[i]))
	}
	check.rows = trimFlexCapacity(check.rows)
	check.side, check.rowSize, check.fontSize = menu.side, menu.rowSize, menu.fontSize
	check.widthMin, check.widthMax = menu.widthMin, menu.widthMax
	check.unpainted, check.shown = menu.unpainted, true
}

// menuBox names the popup's paint for MemoCheck, as a Memo's element names its box.
func (p *Page) menuBox(menu *MenuItems) int32 {
	p.menuPaints = append(p.menuPaints, menu)
	if p.ctx.f.menuFn == nil {
		p.ctx.f.menuFn = p.menuPaint // a method value: made once, not per Menu
	}
	return int32(len(p.menuPaints))
}

// menuPaint begins and ends the paint of a Menu's popup under MemoCheck. The
// rows a Menu draws are canvas primitives and its page rows are elements over
// them, declared by callbacks the row data does not describe: the whole popup,
// submenus included, is compared with what it painted last, as a Memo's part
// is.
//
// A paint is not compared when something else than the menu's inputs decides
// what it shows, or decided what the last paint showed: an event or the pointer
// is being delivered, the popup or the paint before it read the clock or held a
// transition in flight, the pointer, the press or the focus is or was on one of
// its controls, or its caller was declared again because a route of the caller
// changed. The popup records what it painted on every paint under MemoCheck,
// compared or not, so the next paint is compared with the one before it.
func (p *Page) menuPaint(f *Frame, i int32, before bool) bool {
	menu := p.menuPaints[f.Exts[f.Nodes[i].Ext].menu-1]
	check := menu.paintCheck
	canvas, rect := f.Surface, f.Nodes[i].Rect
	if before {
		check.mark = canvas.Mark()
		check.time = canvas.BeginTimeObservation()
		return false
	}
	observed, _ := canvas.EndTimeObservation(check.time)
	span := canvas.SpanSince(check.mark)
	held := false
	hovered, pressed, focused, _ := canvas.Interaction()
	for _, hit := range canvas.HitsSince(check.mark) {
		if !hit.ID.IsZero() && (hit.ID == hovered || hit.ID == pressed || hit.ID == focused) {
			held = true
			break
		}
	}
	moving := observed // the popup's own reading of the clock, in this paint or one inside it
	dx, dy := rect.X-check.at.X, rect.Y-check.at.Y
	compare := check.compare && check.set && check.epoch != p.epoch && !f.reusing && !check.held && !held && !check.moving && !moving &&
		!canvas.Delivering() && canvas.CanReplayAt(check.span, dx, dy)
	if compare && p.memoDiffers(span, memoCheckOf{Span: check.span, at: check.at}, rect) {
		panic("ui: MemoCheck: what a Menu shows changed with the same parent value (" + p.tree.Text(menu.scope.At(MenuFocus)) + ")")
	}
	check.span, check.at, check.set, check.held, check.moving, check.epoch = span, rect, true, held, moving, p.epoch
	return false
}

func (p *Page) finishMenuDeclarationOwner(owner *identityOwner) {
	scope := owner.menuDeclarationScope()
	if scope == nil {
		return
	}
	owned := scope.owned[:0]
	for _, r := range scope.owned {
		p.identityWork.menuDeclarations++
		if r.owner != owner {
			continue
		}
		if owner.holds(p, r.declared) {
			owned = append(owned, r)
		} else {
			r.stop()
			r.anchor.unlink(p)
			delete(p.menuDeclarations, r.scope)
			r.owner, r.page, r.host, r.open, r.recording, r.check = nil, nil, nil, nil, nil, nil
			r.menu = nil
		}
	}
	clear(scope.owned[len(owned):])
	scope.owned = trimFlexCapacity(owned)
	if len(scope.owned) == 0 {
		owner.routes.menuDeclarations = nil
	}
}

func (p *Page) trimMenuDeclarations() {
	if len(p.menuDeclarations) == 0 {
		p.menuDeclarations, p.menuDeclarationPeak = nil, 0
		return
	}
	if p.menuDeclarationPeak <= 128 || len(p.menuDeclarations) > p.menuDeclarationPeak/4 {
		return
	}
	next := make(map[gfx.Scope]*menuDeclaration, len(p.menuDeclarations))
	for scope, route := range p.menuDeclarations {
		next[scope] = route
	}
	p.menuDeclarations, p.menuDeclarationPeak = next, len(next)
}
