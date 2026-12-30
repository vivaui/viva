package components

import (
	"time"

	"github.com/vivaui/viva/base"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/style"
)

// PopoverAlign selects placement along the anchor's cross axis.
type PopoverAlign uint8

const (
	PopoverAlignCenter PopoverAlign = iota
	PopoverAlignStart
	PopoverAlignEnd
)

// PopoverState is caller-owned popup visibility. Its zero value is closed.
// Transitions are synchronous value operations and never schedule work.
type PopoverState bool

// IsOpen reports whether the popover should be painted.
func (state PopoverState) IsOpen() bool { return bool(state) }

// Open returns the open state.
func (PopoverState) Open() PopoverState { return true }

// Close returns the closed state.
func (PopoverState) Close() PopoverState { return false }

// Toggle returns the opposite visibility state.
func (state PopoverState) Toggle() PopoverState { return !state }

// Dismiss closes the popover after an application-owned dismiss action.
func (PopoverState) Dismiss() PopoverState { return false }

// Escape closes the popover after the runtime routes an Escape key press.
func (PopoverState) Escape() PopoverState { return false }

// OutsidePress closes the popover after the runtime identifies an outside press.
func (PopoverState) OutsidePress() PopoverState { return false }

// PopoverOptions contains stable overlay identities and positioning values.
type PopoverOptions struct {
	Layer uint16
	Scope gfx.ID
	// DismissID, when set, makes the popover dismiss on Escape and on a primary
	// or secondary press outside its surface. The outside press is passed on to
	// the control beneath, as a non-modal web popover's is. The surface itself is
	// opaque, so presses on its padding or header do not reach the trigger.
	DismissID gfx.ID
	// AnchorDismiss consumes a primary press on the anchor as a dismiss action,
	// rather than passing it through to a trigger that would reopen the popover.
	AnchorDismiss bool
	// ConsumeOutsidePress keeps the dismiss press from activating the page or
	// an enclosing dialog. Useful for a staged picker with confirmation actions.
	ConsumeOutsidePress bool
	Side                PopoverSide
	Align               PopoverAlign
	SideOffset          float32
	AlignOffset         float32
	// ContentSize.Width defaults to 288 (`w-72`). A zero ContentSize.Height sizes
	// the popover to its parts: the header (its description wraps to the width)
	// and, under it, BodyHeight, so no guessed height leaves a gap or cuts the
	// body off.
	ContentSize gfx.Size
	BodyHeight  float32
	// Headerless starts the body at the surface's padding: a caller whose
	// content names itself needs no title row above it.
	Headerless bool
	// NoPadding lets content reach the inside of the panel border even when Padding is set.
	// The gap between the header and the body stays at the theme's PadSurface.
	NoPadding bool
	// Padding insets the body from the surface edge. Zero uses the theme's
	// PadSurface; a menu-like popover passes DropdownMenuPadding so its rows
	// line up with the menus around it.
	Padding float32
	// Instant opens without the entrance motion. A list that appears under the
	// cursor as the user types has no travel of its own.
	Instant bool
	// TitleWeight defaults to WeightMedium; set it to emphasize this heading.
	TitleWeight float32
	// InitialFocusID, when set, takes keyboard focus when the popover opens.
	// A non-modal popover asks the runtime directly (Canvas.RequestFocus); the
	// request is honored once, so it does not steal focus back afterwards.
	InitialFocusID gfx.ID
	// Margin is the space the panel keeps from the edges of the viewport as it
	// is placed and flipped, 8 when zero.
	Margin float32
}

// PopoverLayout exposes the content and body slots.
type PopoverLayout struct {
	Content gfx.Rect
	Header  gfx.Rect
	Body    gfx.Rect
}

// Popover is a nonmodal anchored surface. It never schedules delayed work.
type Popover struct {
	canvas   *gfx.Canvas
	theme    gfx.Theme
	viewport gfx.Rect
	anchor   gfx.Rect
	options  PopoverOptions
	disabled bool
}

// BeginPopover creates one source-owned popover declaration.
func BeginPopover(canvas *gfx.Canvas, theme gfx.Theme, viewport, anchor gfx.Rect, options PopoverOptions) Popover {
	return Popover{canvas: canvas, theme: theme, viewport: viewport, anchor: anchor, options: options}
}

// Disabled prevents a disabled trigger from producing popup content.
func (popover Popover) Disabled() Popover {
	popover.disabled = true
	return popover
}

// Paint paints the standard title/description content and closes its layer.
func (popover Popover) Paint(title, description string) PopoverLayout {
	layout := popover.Begin(title, description)
	popover.End()
	return layout
}

// Begin paints the popup and keeps its layer/scope active for custom content.
func (popover Popover) Begin(title, description string) PopoverLayout {
	if popover.disabled || popover.canvas == nil || popover.viewport.Width <= 0 || popover.viewport.Height <= 0 {
		return PopoverLayout{}
	}
	popover.canvas.PushOverlayClip(popover.viewport)
	popover.canvas.PushLayer(popover.options.Layer)
	if !popover.options.Scope.IsZero() {
		popover.canvas.PushFocusScope(popover.options.Scope)
	}
	if !popover.options.InitialFocusID.IsZero() {
		popover.canvas.RequestFocus(popover.options.InitialFocusID)
	}
	if !popover.options.DismissID.IsZero() && popover.viewport.Width > 0 && popover.viewport.Height > 0 {
		popover.canvas.HitWithOptions(popover.options.DismissID, popover.viewport, "Dismiss popover", gfx.HitOptions{
			Role: gfx.RoleButton, SkipFocus: true, Backdrop: true, PassPrimary: !popover.options.ConsumeOutsidePress, PassSecondary: !popover.options.ConsumeOutsidePress,
		})
		if popover.options.AnchorDismiss {
			popover.canvas.HitWithOptions(popover.options.DismissID, popover.anchor, "Dismiss popover", gfx.HitOptions{
				Role: gfx.RoleButton, SkipFocus: true, Backdrop: true, PassSecondary: !popover.options.ConsumeOutsidePress,
			})
		}
	}
	metrics := popover.theme.Metrics
	padding := popover.options.Padding
	if popover.options.NoPadding {
		padding = popover.canvas.BorderWidth(1)
	} else if padding <= 0 {
		padding = metrics.PadSurface
	}
	var scratch overlayLines
	width := popover.contentWidth()
	headerHeight := float32(0)
	var lines []string
	if !popover.options.Headerless {
		lines = overlayWrap(popover.canvas, &scratch, description, metrics.FontSizeM, gfx.WeightRegular, width-2*padding)
		headerHeight = popoverHeaderHeight(metrics, len(lines))
	}
	content, side := popover.contentBounds(width, headerHeight, padding)
	if !popover.options.Instant {
		popover.canvas.BeginPresence(overlayKey(popover.options.DismissID, popover.options.Scope), overlaySurfacePart,
			popupPresence(popover.theme, overlayDuration, side), popupPivot(content, side, popover.anchor))
	}
	look := popoverRecipe(&popover.theme)
	paintPanel(popover.canvas, content, look)
	// The popup is inside the popover: a press on its padding or header must not
	// reach the trigger or the page underneath. Controls the caller paints into
	// the body follow and take their own presses.
	popover.canvas.Block(content)
	inner := content.Inset(gfx.All(padding))
	if popover.options.NoPadding {
		// Let custom painting reach the fill while leaving the snapped border and
		// the outside shadow intact. Floating children use their own overlay clip.
		clip := popover.canvas.SnapBox(content, look.Radius).Inset(gfx.All(padding))
		popover.canvas.ClipRounded(clip, max(look.Radius-padding, 0))
	}
	lineHeight := overlayLineHeight(metrics)
	if !popover.options.Headerless {
		titleWeight := popover.options.TitleWeight
		if titleWeight == 0 {
			titleWeight = gfx.WeightMedium
		}
		popover.canvas.Label(title, gfx.Rect{X: inner.X, Y: inner.Y, Width: inner.Width, Height: lineHeight}, gfx.TextStyle{
			Size: metrics.FontSizeM, Weight: titleWeight, Color: popover.theme.PopoverForeground,
		})
		overlayParagraph(popover.canvas, lines, gfx.Rect{X: inner.X, Y: inner.Y + lineHeight + popoverTitleGap, Width: inner.Width}, lineHeight, gfx.TextStyle{
			Size: metrics.FontSizeM, Weight: gfx.WeightRegular, Color: popover.theme.MutedForeground,
		}, false)
	}
	bodyY := inner.Y + headerHeight
	if headerHeight > 0 {
		bodyY += popoverBodyGap(metrics)
	}
	return PopoverLayout{
		Content: content,
		Header:  gfx.Rect{X: inner.X, Y: inner.Y, Width: inner.Width, Height: headerHeight},
		Body:    gfx.Rect{X: inner.X, Y: bodyY, Width: inner.Width, Height: max(0, inner.Y+inner.Height-bodyY)},
	}
}

// popoverTitleGap separates the title from the description (`gap-1`).
const popoverTitleGap = float32(4)

// popoverBodyGap separates the header from the body (`gap-4`).
func popoverBodyGap(metrics gfx.Metrics) float32 { return metrics.PadSurface }

// popoverHeaderHeight is the title and, under it, the description's lines.
func popoverHeaderHeight(metrics gfx.Metrics, descriptionLines int) float32 {
	height := overlayLineHeight(metrics)
	if descriptionLines > 0 {
		height += popoverTitleGap + float32(descriptionLines)*overlayLineHeight(metrics)
	}
	return height
}

// End closes the nonmodal scope and layer and routes Escape when requested. It
// also ends what the popover animates in and out.
func (popover Popover) End() {
	if popover.disabled || popover.canvas == nil || popover.viewport.Width <= 0 || popover.viewport.Height <= 0 {
		return
	}
	if popover.options.NoPadding {
		popover.canvas.Unclip()
	}
	if !popover.options.Instant {
		popover.canvas.EndPresence()
	}
	// Claim Escape while the popover's own scope is still pushed, so it stays
	// the target when painted inside a dialog.
	if !popover.options.DismissID.IsZero() {
		popover.canvas.SetEscapeTarget(popover.options.DismissID)
	}
	if !popover.options.Scope.IsZero() {
		popover.canvas.PopFocusScope()
	}
	popover.canvas.PopLayer()
	popover.canvas.PopOverlayClip()
}

func (popover Popover) contentWidth() float32 {
	if width := popover.options.ContentSize.Width; width > 0 {
		return width
	}
	return 288
}

// contentBounds places the popover beside its anchor, on the opposite side when
// the requested one has no room (see PlaceOverlay).
func (popover Popover) contentBounds(width, headerHeight, padding float32) (gfx.Rect, OverlaySide) {
	height := popover.options.ContentSize.Height
	if height <= 0 {
		height = 2*padding + headerHeight
		if popover.options.BodyHeight > 0 {
			if headerHeight > 0 {
				height += popoverBodyGap(popover.theme.Metrics)
			}
			height += popover.options.BodyHeight
		}
	}
	offset := popover.options.SideOffset
	if offset == 0 {
		offset = 4
	}
	margin := popover.options.Margin
	if margin <= 0 {
		margin = 8
	}
	return PlaceOverlay(popover.anchor, gfx.Size{Width: width, Height: height}, popover.viewport, OverlayPlacement{
		Side: OverlaySide(popover.options.Side), Align: OverlayAlign(popover.options.Align),
		SideOffset: offset, AlignOffset: popover.options.AlignOffset, Margin: margin,
	})
}

// OverlaySide is the edge of an anchor an overlay opens on.
type OverlaySide uint8

const (
	OverlayBottom OverlaySide = iota
	OverlayTop
	OverlayRight
	OverlayLeft
)

// OverlayAlign places an overlay along the anchor's edge it opened on.
type OverlayAlign uint8

const (
	OverlayAlignCenter OverlayAlign = iota
	OverlayAlignStart
	OverlayAlignEnd
)

// OverlayPlacement describes where an overlay goes relative to its anchor. It is
// the Positioner of Base UI's popups: side, align, and the two offsets.
type OverlayPlacement struct {
	Side  OverlaySide
	Align OverlayAlign
	// SideOffset is the gap between the anchor and the overlay; AlignOffset
	// shifts the overlay along the anchor's edge.
	SideOffset  float32
	AlignOffset float32
	// Margin is the distance the overlay keeps from the viewport's edges.
	Margin float32
	// Fit shortens the overlay to the room on the side it ends up on, as the
	// positioner's size step does for a list that scrolls, instead of shifting
	// it back over its anchor. The side is chosen first, by the same flip.
	Fit bool
}

// PlaceOverlay returns where an overlay of size goes beside anchor inside
// viewport, and the side it ended up on. It does what the Base UI positioner
// does on a collision: when the overlay does not fit on the requested side and
// fits better on the opposite one it flips, then it shifts along the edge and
// shrinks to stay inside the viewport less Margin. A menu opened at the pointer
// passes a zero-size anchor at the pointer with OverlayBottom and
// OverlayAlignStart, and so opens above it when there is no room below.
func PlaceOverlay(anchor gfx.Rect, size gfx.Size, viewport gfx.Rect, placement OverlayPlacement) (gfx.Rect, OverlaySide) {
	left, top := viewport.X+placement.Margin, viewport.Y+placement.Margin
	right, bottom := viewport.X+viewport.Width-placement.Margin, viewport.Y+viewport.Height-placement.Margin
	size.Width = min(size.Width, max(right-left, 0))
	size.Height = min(size.Height, max(bottom-top, 0))

	side := placement.Side
	bounds := overlayBeside(anchor, size, side, placement)
	opposite := overlayOpposite(side)
	if overlayOverflow(bounds, side, left, top, right, bottom) > 0 {
		flipped := overlayBeside(anchor, size, opposite, placement)
		if overlayOverflow(flipped, opposite, left, top, right, bottom) < overlayOverflow(bounds, side, left, top, right, bottom) {
			bounds, side = flipped, opposite
		}
	}
	if placement.Fit {
		switch side {
		case OverlayBottom:
			size.Height = min(size.Height, max(bottom-(anchor.Y+anchor.Height+placement.SideOffset), 1))
		case OverlayTop:
			size.Height = min(size.Height, max(anchor.Y-placement.SideOffset-top, 1))
		case OverlayRight:
			size.Width = min(size.Width, max(right-(anchor.X+anchor.Width+placement.SideOffset), 1))
		case OverlayLeft:
			size.Width = min(size.Width, max(anchor.X-placement.SideOffset-left, 1))
		}
		bounds = overlayBeside(anchor, size, side, placement)
	}
	return overlayClamp(bounds, viewport, placement.Margin), side
}

// placeList puts a select's or a combobox's list, of its own left and width and
// of height, under the trigger: flipped above when that has more room, and
// shortened to the room it has, so the list scrolls instead of covering the
// trigger. It is PlaceOverlay's rule, the one every popup of the theme follows.
func placeList(popup *gfx.Rect, trigger gfx.Rect, height float32, viewport gfx.Rect) {
	if viewport.Width <= 0 || viewport.Height <= 0 {
		return
	}
	anchor := gfx.Rect{X: popup.X, Y: trigger.Y, Width: popup.Width, Height: trigger.Height}
	*popup, _ = PlaceOverlay(anchor, gfx.Size{Width: popup.Width, Height: height}, viewport, OverlayPlacement{
		Side: OverlayBottom, Align: OverlayAlignStart, SideOffset: 6, Margin: 1, Fit: true,
	})
}

func overlayOpposite(side OverlaySide) OverlaySide {
	switch side {
	case OverlayTop:
		return OverlayBottom
	case OverlayRight:
		return OverlayLeft
	case OverlayLeft:
		return OverlayRight
	}
	return OverlayTop
}

// SubmenuPlacement places a submenu beside its trigger row, on the right, top
// aligned with the row (Base UI's align start and -3px align offset), flipping
// left or adjusting inside the viewport when there is no room. It is the shared
// placement a menu's submenu controller uses instead of hand-computed edges.
func SubmenuPlacement(trigger gfx.Rect, size gfx.Size, viewport gfx.Rect) gfx.Rect {
	bounds, _ := PlaceOverlay(trigger, size, viewport, OverlayPlacement{
		Side: OverlayRight, Align: OverlayAlignStart, AlignOffset: -3, Margin: 8,
	})
	return bounds
}

// overlayBeside positions the overlay on one side of the anchor, unclamped.
func overlayBeside(anchor gfx.Rect, size gfx.Size, side OverlaySide, placement OverlayPlacement) gfx.Rect {
	bounds := gfx.Rect{Width: size.Width, Height: size.Height}
	if side == OverlayTop || side == OverlayBottom {
		bounds.X = anchor.X + (anchor.Width-size.Width)/2
		switch placement.Align {
		case OverlayAlignStart:
			bounds.X = anchor.X
		case OverlayAlignEnd:
			bounds.X = anchor.X + anchor.Width - size.Width
		}
		bounds.X += placement.AlignOffset
		if side == OverlayTop {
			bounds.Y = anchor.Y - size.Height - placement.SideOffset
		} else {
			bounds.Y = anchor.Y + anchor.Height + placement.SideOffset
		}
		return bounds
	}
	bounds.Y = anchor.Y + (anchor.Height-size.Height)/2
	switch placement.Align {
	case OverlayAlignStart:
		bounds.Y = anchor.Y
	case OverlayAlignEnd:
		bounds.Y = anchor.Y + anchor.Height - size.Height
	}
	bounds.Y += placement.AlignOffset
	if side == OverlayLeft {
		bounds.X = anchor.X - size.Width - placement.SideOffset
	} else {
		bounds.X = anchor.X + anchor.Width + placement.SideOffset
	}
	return bounds
}

// overlayOverflow is how far the overlay sticks out of the box on the axis it
// opened along; zero when it fits.
func overlayOverflow(bounds gfx.Rect, side OverlaySide, left, top, right, bottom float32) float32 {
	switch side {
	case OverlayTop:
		return max(top-bounds.Y, 0)
	case OverlayLeft:
		return max(left-bounds.X, 0)
	case OverlayRight:
		return max(bounds.X+bounds.Width-right, 0)
	}
	return max(bounds.Y+bounds.Height-bottom, 0)
}

// popupSlide is a popup's `slide-in-from-*-2`, tooltipDuration the 150ms of the
// `animate-in` a tooltip has no duration class to override.
const (
	popupSlide      = float32(8)
	tooltipDuration = 150 * time.Millisecond
)

// popupPresence is a popup's `fade-in-0 slide-in-from-*-2`: it comes
// in from 8px back on the side of its anchor and leaves without sliding.
func popupPresence(theme gfx.Theme, duration time.Duration, side OverlaySide) gfx.Presence {
	if !moving(theme) {
		return gfx.Presence{}
	}
	presence := gfx.Presence{Motion: gfx.Motion{Duration: duration, Easing: gfx.EaseCSS}, Fade: true}
	switch side {
	case OverlayTop:
		presence.SlideIn.Y = popupSlide
	case OverlayRight:
		presence.SlideIn.X = -popupSlide
	case OverlayLeft:
		presence.SlideIn.X = popupSlide
	default:
		presence.SlideIn.Y = -popupSlide
	}
	return presence
}

// popupPivot is where a popup grows from (Base UI's --transform-origin): the
// middle of the edge facing its anchor, or the point of that edge level with the
// anchor's middle when the anchor is known and the popup is wider than it.
func popupPivot(content gfx.Rect, side OverlaySide, anchor gfx.Rect) gfx.Point {
	centerX, centerY := content.X+content.Width/2, content.Y+content.Height/2
	if anchor.Width > 0 || anchor.Height > 0 {
		centerX = min(max(anchor.X+anchor.Width/2, content.X), content.X+content.Width)
		centerY = min(max(anchor.Y+anchor.Height/2, content.Y), content.Y+content.Height)
	}
	switch side {
	case OverlayTop:
		return gfx.Point{X: centerX, Y: content.Y + content.Height}
	case OverlayRight:
		return gfx.Point{X: content.X, Y: centerY}
	case OverlayLeft:
		return gfx.Point{X: content.X + content.Width, Y: centerY}
	}
	return gfx.Point{X: centerX, Y: content.Y}
}

// PopupMotion is how a popup that the application placed at content, next to
// anchor, enters and leaves (fading, sliding a few pixels away from the anchor) and
// the point it grows from: what a menu or popover passes to Canvas.BeginPresence
// around its panel. The presence is empty when the theme turns transitions off.
func PopupMotion(theme gfx.Theme, content, anchor gfx.Rect) (gfx.Presence, gfx.Point) {
	side := popupSideOf(content, anchor)
	return popupPresence(theme, overlayDuration, side), popupPivot(content, side, anchor)
}

// popupSideOf is the edge of anchor a popup that the application placed sits on:
// under it, or over it when it is higher.
func popupSideOf(content, anchor gfx.Rect) OverlaySide {
	if content.Y+content.Height <= anchor.Y+anchor.Height/2 {
		return OverlayTop
	}
	return OverlayBottom
}

// Aliases into the style vocabulary, kept for callers of this component.
type PopoverSide = style.PopoverSide

const (
	PopoverBottom = style.PopoverBottom
	PopoverLeft   = style.PopoverLeft
	PopoverRight  = style.PopoverRight
	PopoverTop    = style.PopoverTop
)

func ClampOverlay(point gfx.Point, size gfx.Size, viewport gfx.Rect, margin float32) gfx.Rect {
	return base.ClampOverlay(point, size, viewport, margin)
}

func overlayClamp(bounds, viewport gfx.Rect, margin float32) gfx.Rect {
	return base.OverlayClamp(bounds, viewport, margin)
}
