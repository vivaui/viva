package base

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/style"
)

// DialogSpec declares a Dialog. The identities are the application's, as with
// components.DialogOptions.
type DialogSpec struct {
	Title, Description string
	// Width is the surface's width, 448 when zero (kept 32 pixels inside the frame).
	// Height is its height; zero fits the body.
	Width, Height float32
	// BodyHeight is the height of a body the application paints rather than
	// declares, such as a form whose own scrolling area sizes it; zero fits the
	// body to the children declared in it. A dialog given a BodyHeight is as
	// tall as components.Dialog's FitBody layout makes it, with its body
	// exactly that tall between the header and the footer.
	BodyHeight float32
	// Layer is the compositing layer of the scrim and surface; zero is two above the
	// layer the Dialog is declared in, so a Select opened inside a dialog is over it.
	Layer uint16
	// Scope is the focus scope Tab stays inside; DismissID is the target of the
	// scrim, so a press outside the surface reports it (and Escape does); CloseID is
	// the close button's, and Escape's target when there is no DismissID.
	// InitialFocusID takes focus when the dialog opens.
	Scope, DismissID, CloseID, InitialFocusID gfx.ID
	// CloseLabel is the close button's accessible name. Empty uses "Close dialog".
	CloseLabel string
	// NoClose leaves out the close button in the corner.
	NoClose bool
	// Draggable lets the user move the dialog within the viewport by dragging
	// its title bar. Off by default; the offset resets when the dialog closes.
	Draggable bool
	// Header is the title's metrics; zero keeps the overlay dialog's.
	// components.AlertDialogHeader gives a confirmation the alert dialog's.
	Header DialogHeader
}

// dialogEdgeMargin matches Dialog's 16px viewport margin on every side so a
// dragged dialog stays reachable inside the frame.
const dialogEdgeMargin = float32(16)

// DialogDragState exposes a draggable dialog's drag handle ID, clamped offset,
// and active drag state to the styled painting layer.
type DialogDragState struct {
	ID       gfx.ID
	Offset   gfx.Point
	Dragging bool
}

type dialogDrag struct {
	id          gfx.ID
	offset      gfx.Point
	startOffset gfx.Point
	grab        gfx.Point
	viewport    gfx.Rect
	size        gfx.Size
	dragging    bool
	seen        bool
}

// ClampDialogOffset keeps a centered dialog surface offset by offset inside
// viewport with a 16px margin on every side. When the viewport is smaller than
// the surface plus margins on an axis, that axis centers at zero.
func ClampDialogOffset(viewport gfx.Rect, size gfx.Size, offset gfx.Point) gfx.Point {
	return gfx.Point{
		X: clampDialogAxis(viewport.X, viewport.Width, size.Width, offset.X),
		Y: clampDialogAxis(viewport.Y, viewport.Height, size.Height, offset.Y),
	}
}

func clampDialogAxis(origin, span, size, offset float32) float32 {
	base := origin + (span-size)/2
	lo := origin + dialogEdgeMargin - base
	hi := origin + span - dialogEdgeMargin - size - base
	if lo > hi {
		return 0
	}
	return max(lo, min(offset, hi))
}

// dialogOverlayKey matches components.overlayKey so drag state, layout, and
// painting always share the same identity (and never diverge before route is set).
func dialogOverlayKey(spec *DialogSpec) gfx.ID {
	switch {
	case !spec.DismissID.IsZero():
		return spec.DismissID
	case !spec.CloseID.IsZero():
		return spec.CloseID
	default:
		return spec.Scope
	}
}

func (f *Frame) dialogDragFor(d *DialogDecl) *dialogDrag {
	if f == nil || f.page == nil || !d.spec.Draggable {
		return nil
	}
	key := dialogOverlayKey(&d.spec)
	if key.IsZero() {
		return nil
	}
	drag := f.page.ensureDialogDrag(key)
	drag.seen = true
	return drag
}

// DialogDrag returns the drag state for a draggable Dialog declared on a Page,
// creating it on first use and marking it active for this paint. Non-draggable
// dialogs and dialogs without an overlay identity return the zero value.
func (f *Frame) DialogDrag(d *DialogDecl) DialogDragState {
	drag := f.dialogDragFor(d)
	if drag == nil {
		return DialogDragState{}
	}
	if drag.size.Width > 0 && drag.size.Height > 0 {
		drag.offset = ClampDialogOffset(f.GetBounds(), drag.size, drag.offset)
	}
	return DialogDragState{ID: drag.id, Offset: drag.offset, Dragging: drag.dragging}
}

// UpdateDialogDrag records the laid-out viewport and surface size for a
// draggable dialog and returns its updated drag state for painting.
func (f *Frame) UpdateDialogDrag(d *DialogDecl, viewport gfx.Rect, size gfx.Size) DialogDragState {
	drag := f.dialogDragFor(d)
	if drag == nil {
		return DialogDragState{}
	}
	drag.viewport = viewport
	drag.size = size
	drag.offset = ClampDialogOffset(viewport, size, drag.offset)
	return DialogDragState{ID: drag.id, Offset: drag.offset, Dragging: drag.dragging}
}

func (d *dialogDrag) moveTo(x, y float32) {
	if d.viewport.Width <= 0 || d.size.Width <= 0 {
		return
	}
	next := gfx.Point{
		X: d.startOffset.X + (x - d.grab.X),
		Y: d.startOffset.Y + (y - d.grab.Y),
	}
	d.offset = ClampDialogOffset(d.viewport, d.size, next)
}

func (p *Page) ensureDialogDrag(key gfx.ID) *dialogDrag {
	if p.dialogDrags == nil {
		p.dialogDrags = make(map[gfx.ID]*dialogDrag)
	}
	drag := p.dialogDrags[key]
	if drag == nil {
		drag = &dialogDrag{
			id: p.tree.Sub(key.Scope(), key.Name()).ID(p.tree.Name("drag")),
		}
		p.dialogDrags[key] = drag
	}
	return drag
}

func (p *Page) activeDialogDrag() *dialogDrag {
	for _, drag := range p.dialogDrags {
		if drag.dragging {
			return drag
		}
	}
	return nil
}

func (p *Page) cancelDialogDrags() bool {
	cancelled := false
	for _, drag := range p.dialogDrags {
		if drag.dragging {
			drag.dragging = false
			cancelled = true
		}
	}
	return cancelled
}

func (p *Page) finishDialogDrags() {
	if len(p.dialogDrags) == 0 {
		return
	}
	for key, drag := range p.dialogDrags {
		if !drag.seen {
			delete(p.dialogDrags, key)
			continue
		}
		drag.seen = false
	}
	if len(p.dialogDrags) == 0 {
		p.dialogDrags = nil
	}
}

func (p *Page) dialogDragPointer(event gfx.PointerEvent) (gfx.EventResult, bool) {
	if len(p.dialogDrags) == 0 {
		return gfx.EventResult{}, false
	}
	switch event.Kind {
	case gfx.PointerDown:
		if event.Button > gfx.PointerButtonPrimary || event.Target.IsZero() {
			return gfx.EventResult{}, false
		}
		for _, drag := range p.dialogDrags {
			if drag.id == event.Target {
				drag.dragging = true
				drag.grab = gfx.Point{X: event.X, Y: event.Y}
				drag.startOffset = drag.offset
				return gfx.EventResult{Handled: true, Repaint: true}, true
			}
		}
	case gfx.PointerMove:
		drag := p.activeDialogDrag()
		if drag == nil {
			return gfx.EventResult{}, false
		}
		if !event.Captured {
			drag.dragging = false
			return gfx.EventResult{Repaint: true}, true
		}
		drag.moveTo(event.X, event.Y)
		return gfx.EventResult{Handled: true, Repaint: true}, true
	case gfx.PointerUp:
		drag := p.activeDialogDrag()
		if drag == nil {
			return gfx.EventResult{}, false
		}
		if event.Captured || event.Target == drag.id {
			drag.moveTo(event.X, event.Y)
		}
		drag.dragging = false
		return gfx.EventResult{Handled: true, Repaint: true}, true
	}
	return gfx.EventResult{}, false
}

type DialogDecl struct {
	spec                 DialogSpec
	header, body, footer int32
	layer                uint16
	route                *dialogRoute
}

// resolveDialogFocus gives each dialog that names no InitialFocusID the first
// control of its body, else of its footer, else its close button, as a modal
// dialog takes the keyboard as it opens. Its body and footer are declared after
// it, so this waits for the whole declaration.
func (f *Frame) resolveDialogFocus() {
	decls := WidgetsOf(f).dialogs
	for i := range decls {
		if decls[i].spec.InitialFocusID.IsZero() {
			f.focusFirstControlOf(&decls[i])
		}
	}
}

// Dialog declares a dialog on a page whose targets and layer the application
// names itself: DialogSpec.Scope, DismissID, CloseID and Layer keep the
// identities the application dispatches, as they do for frame.Dialog. Most
// dialogs use Modal; use Dialog when the application owns those
// targets and the dialog's layer. Header declares controls in the title row,
// Body the content and Footer the buttons; each runs before its call returns
// and is not kept, so they may be written inline. A Memo or an Each row that
// declares a Dialog is declared in every paint while the Dialog shows.
func Dialog(spec DialogSpec) Box {
	c := current()

	if c == nil || c.page == nil || c.f == nil {
		panic("ui: Dialog is for a page")
	}
	p := c.page
	p.overlay = true
	p.rootKeepsState()
	if len(p.recording) != 0 {
		return p.declareDialog(spec)
	}
	return c.f.Dialog(spec)
}

// Header declares content in a Dialog's header slot, under the title when the
// Dialog has one. It lets a page put its own controls in the title row, as a
// command palette puts its filter switch there; the title remains the
// accessible name.
func (b Box) Header(fn func()) Box { return b.dialogPart(fn, dialogHeaderPart) }

// Body declares the content of a Dialog between its header and its footer.
func (b Box) Body(fn func()) Box { return b.dialogPart(fn, dialogBodyPart) }

// Footer declares the buttons of a Dialog, laid out against its right edge in the
// order given, so the last one sits in the corner. Left and Right cycle through the
// enabled buttons and Home and End go to the first and last. Each remains a Tab stop.
func (b Box) Footer(fn func()) Box { return b.dialogPart(fn, dialogFooterPart) }

const (
	dialogHeaderPart = iota
	dialogBodyPart
	dialogFooterPart
)

func (b Box) dialogPart(fn func(), partKind int) Box {
	if b.N().Flags&flagDialog == 0 {
		return b
	}
	d := &WidgetsOf(b.f).dialogs[b.N().Aux]
	saved := WidgetsOf(b.f).layer
	WidgetsOf(b.f).layer = d.layer
	defer func() { WidgetsOf(b.f).layer = saved }()
	part := d.body
	switch partKind {
	case dialogHeaderPart:
		part = d.header
	case dialogFooterPart:
		part = d.footer
		b.f.Extra(part).focusGroup = dialogFooterButtons
	}
	target := Box{f: b.f, i: part, gen: b.f.gen}
	if d.route != nil {
		d.route.appendPart(partKind, fn, target)
	} else {
		target.Children(fn)
	}
	if partKind == dialogFooterPart {
		b.f.minFooterButtons(part)
	}
	return b
}

// Dismissed reports whether this paint is delivering a click that closes a Dialog
// or a Drawer: on its scrim (DismissID, which Escape reports too) or on its close
// button; or a Popover: a press outside it or on its anchor, or Escape.
func (b Box) Dismissed() bool {
	n := b.N()
	if n.Flags&flagPopover != 0 && b.f.Surface != nil {
		return b.f.Surface.Clicked(WidgetsOf(b.f).popovers[n.Aux].spec.DismissID)
	}
	if n.Flags&flagDrawer != 0 && b.f.Surface != nil {
		spec := WidgetsOf(b.f).drawers[n.Aux].SpecPtr()
		return b.f.Surface.Clicked(spec.dismiss) || b.f.Surface.Clicked(spec.close)
	}
	if n.Flags&flagDialog == 0 || b.f.Surface == nil {
		return false
	}
	spec := &WidgetsOf(b.f).dialogs[n.Aux].spec
	return b.f.Surface.Clicked(spec.DismissID) || b.f.Surface.Clicked(spec.CloseID)
}

// minFooterButtons gives every button under a dialog's footer, however deeply a
// page nested it, the footer's minimum width unless the page set a width or a floor of its own.
func (f *Frame) minFooterButtons(parent int32) {
	for i := f.Nodes[parent].First; i >= 0; i = f.Nodes[i].Next {
		n := &f.Nodes[i]
		if n.Kind == KindButton && n.MinS[AxisX] == 0 && n.Size[AxisX].Kind == dimAuto {
			n.MinS[AxisX] = style.DialogButtonMinWidth
		}
		f.minFooterButtons(i)
	}
}
