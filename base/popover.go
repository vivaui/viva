package base

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/style"
)

// PopoverSpec declares a Popover: its identities, which are the application's, and
// where it goes.
type PopoverSpec struct {
	// Scope is the focus scope of the panel: Tab moves among its controls, and the
	// focus goes back to where it was when the panel closes. DismissID is the target
	// of a press outside the panel, of Escape and, unless KeepOpenOnAnchor, of a press
	// on the anchor: Dismissed reports it.
	Scope, DismissID gfx.ID
	// Layer is the compositing layer of the popover surface. Zero chooses two
	// above the surrounding widget or popup layer, matching [DialogSpec.Layer], so
	// a Popover opened inside a Dialog or Drawer stays above it.
	Layer uint16
	// InitialFocusID, when set, takes the keyboard as the panel opens. It is asked
	// once, as AutoFocus is, and not again while the panel stays open, so the user
	// can move the focus inside it without the next paint pulling it back.
	InitialFocusID gfx.ID
	// Side is the edge of the anchor the panel opens on (below it unless set); it
	// flips to the opposite edge when there is no room. Align lines the panel up with
	// the anchor along that edge (Auto is Center). Offset is the gap to the anchor,
	// 4 when zero.
	Side   style.PopoverSide
	Align  Align
	Offset float32
	// AlignOffset moves the panel along the anchor from where Align put it, as
	// components.HoverCardOptions.AlignOffset does: positive toward the end.
	AlignOffset float32
	// Title and Description, when set, head the panel as shadcn's PopoverHeader
	// does: the title in the popover foreground, medium weight, and under it the
	// description in the muted color, wrapped to the width. The body follows.
	Title, Description string
	// TitleWeight is the title's font weight, medium when zero, as
	// components.PopoverOptions.TitleWeight is.
	TitleWeight float32
	// Width is the panel's width, 288 when zero; its height fits what is in it
	// (give the body a Height to fix it).
	Width float32
	// MatchAnchorWidth makes the panel as wide as the anchor instead of Width, as a
	// select's list is as wide as its field: the two line up on both edges however the
	// anchor is sized, and keep lined up when its window changes. Width is what the
	// panel keeps until the anchor has a width of its own.
	MatchAnchorWidth bool
	// NoPadding lets content reach the inside of the panel border even when Padding is set.
	// The gap between the header and the body stays at the theme's PadSurface.
	NoPadding bool
	// Padding insets the panel's content from its surface, the theme's PadSurface
	// when zero. A menu-like panel gives components.DropdownMenuPadding so its rows
	// line up with the menus around it.
	Padding float32
	// Margin is the space the panel keeps from the edges of the window as it
	// flips and shifts to stay inside it, 8 when zero. A panel that must stay
	// clear of a title strip the page does not own gives a larger margin.
	Margin float32
	// Instant opens the panel without the entrance motion, as a list that
	// appears under the cursor as the user types has no travel of its own. The
	// layout is the animated panel's.
	Instant bool
	// Radius overrides the panel's corner radius; zero keeps the popover recipe's.
	// A hover card, painted with components.PopupRecipe, is rounder than a popover.
	Radius float32
	// Fill and Border override the panel's surface colors; a zero color keeps
	// the popover recipe's. They are the explicit restyle of the panel, like
	// Box.Background and Box.Border on an ordinary element: the recipe still
	// supplies every field left zero.
	Fill, Border gfx.Color
	// Shadow overrides the panel's elevation; ShadowNone (zero) keeps the
	// popover recipe's ShadowMD. Use ShadowXS through ShadowLG for another step
	// of the elevation scale.
	Shadow gfx.ShadowLevel
	// NoDismiss leaves the panel without a press-outside target and without an
	// Escape target: a hover preview the pointer keeps open. Dismissed then never
	// reports it.
	NoDismiss bool
	// ConsumeOutsidePress keeps the press that closes the panel from also reaching
	// the control under it, which it does by default, as a web popover's does.
	ConsumeOutsidePress bool
	// KeepOpenOnAnchor lets a press on the anchor through to it instead of closing
	// the panel, for an anchor that is not the panel's toggle.
	KeepOpenOnAnchor bool
}

type PopoverDecl struct {
	spec   PopoverSpec
	Anchor int32
	layer  uint16 // the layer the Popover paints and declares its header and body on
	anchor *layoutAnchor
}

func (d *PopoverDecl) AnchorBounds(f *Frame) Rect {
	return (PopupAnchor{node: d.Anchor, retained: d.anchor}).bounds(f)
}

// HasModalOverlay reports whether the frame or its canvas has an active modal
// focus trap, independent of the order in which floating overlays paint.
func HasModalOverlay(f *Frame) bool {
	if f == nil {
		return false
	}
	if f.Surface != nil && !f.Surface.TrappedFocusScope().IsZero() {
		return true
	}
	if w, _ := f.controls.(*Widgets); w != nil {
		for _, i := range f.Floats {
			n := &f.Nodes[i]
			switch {
			case n.Flags&flagDialog != 0:
				d := &w.dialogs[n.Aux]
				if !d.spec.Scope.IsZero() && n.Rect.Width > 0 && n.Rect.Height > 0 {
					return true
				}
			case n.Flags&flagAlertDialog != 0:
				d := &w.alertDialogs[n.Aux]
				if !d.spec.Scope.IsZero() && n.Rect.Width > 0 && n.Rect.Height > 0 {
					return true
				}
			case n.Flags&flagDrawer != 0:
				d := &w.drawers[n.Aux]
				bounds := d.viewport
				if bounds.Width <= 0 || bounds.Height <= 0 {
					bounds = n.Rect
				}
				if !d.spec.NonModal && !d.spec.scope.IsZero() && bounds.Width > 0 && bounds.Height > 0 {
					return true
				}
			}
		}
		for i := range w.selects {
			if w.selects[i].popup >= 0 && len(w.selects[i].labels) > 0 {
				return true
			}
		}
	}
	if p := f.page; p != nil {
		for _, m := range p.menus {
			if m.open != nil && *m.open {
				if _, h := m.Size(); h > 0 {
					return true
				}
			}
		}
		for _, s := range p.combos {
			if s.list.Open && !s.disabled {
				return true
			}
		}
		for _, r := range p.pickers {
			s := r.state
			if s == nil || !s.open || s.live {
				continue
			}
			if s.placeNode >= 0 && int(s.placeNode) < len(f.Nodes) && f.Disabled(&f.Nodes[s.placeNode]) {
				continue
			}
			if tr := s.triggerRect(f); tr.Width <= 0 || tr.Height <= 0 {
				continue
			}
			return true
		}
		for _, s := range p.selects {
			if s.Open && len(s.labels) > 0 {
				return true
			}
		}
	}
	return false
}

// popoverPart declares fn on the Popover's layer, as dialogPart does for a Dialog:
// a Select, Combobox or Menu in the panel then opens one layer above it, over the
// panel, instead of under it.
func (b Box) popoverPart(fn func()) {
	d := &WidgetsOf(b.f).popovers[b.N().Aux]
	saved := WidgetsOf(b.f).layer
	WidgetsOf(b.f).layer = d.layer
	defer func() { WidgetsOf(b.f).layer = saved }()
	b.Children(fn)
}
