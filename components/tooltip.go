package components

import (
	"math"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/style"
)

// TooltipAlign selects tooltip placement along the cross axis.
type TooltipAlign uint8

const (
	TooltipAlignCenter TooltipAlign = iota
	TooltipAlignStart
	TooltipAlignEnd
)

// TooltipState is caller-owned tooltip visibility. Its zero value is closed.
// Transitions are synchronous value operations and never schedule work.
type TooltipState bool

// IsOpen reports whether the tooltip should be painted.
func (state TooltipState) IsOpen() bool { return bool(state) }

// Open returns the open state.
func (TooltipState) Open() TooltipState { return true }

// Close returns the closed state.
func (TooltipState) Close() TooltipState { return false }

// Toggle returns the opposite visibility state.
func (state TooltipState) Toggle() TooltipState { return !state }

// Dismiss closes the tooltip after an application-owned dismiss action.
func (TooltipState) Dismiss() TooltipState { return false }

// Escape closes the tooltip after the runtime routes an Escape key press.
func (TooltipState) Escape() TooltipState { return false }

// OutsidePress closes the tooltip after the runtime identifies an outside press.
func (TooltipState) OutsidePress() TooltipState { return false }

// TooltipDelays defines caller-selected delays. The application remains
// responsible for scheduling and cancelling deadline delivery.
type TooltipDelays struct {
	Open  time.Duration
	Close time.Duration
}

// OpenDeadline returns the earliest time at which an open transition may run.
func (delays TooltipDelays) OpenDeadline(now time.Time) time.Time {
	return tooltipDeadline(now, delays.Open)
}

// CloseDeadline returns the earliest time at which a close transition may run.
func (delays TooltipDelays) CloseDeadline(now time.Time) time.Time {
	return tooltipDeadline(now, delays.Close)
}

func tooltipDeadline(now time.Time, delay time.Duration) time.Time {
	if delay <= 0 {
		return now
	}
	return now.Add(delay)
}

// TooltipDefaultSideOffset is the gap between a tooltip and the control it
// names when TooltipOptions.SideOffset is zero. The compact icon buttons of
// desktop toolbars read better with the tooltip clear of them.
const TooltipDefaultSideOffset = float32(10)

// TooltipOptions describes a synchronous tooltip popup. Opening policy and
// timing are application-owned; painting never starts a timer or worker.
type TooltipOptions struct {
	Layer uint16
	// ID names the tooltip for its entrance and exit, as HoverCardOptions.ID does.
	// Leave it zero for a tooltip that appears and disappears at once.
	ID          gfx.ID
	Side        TooltipSide
	Align       TooltipAlign
	SideOffset  float32
	AlignOffset float32
	MaxWidth    float32
	// SideOf is the side HoverTooltip opens the tooltip of the hit id on, where
	// Side has no say. Nil opens every one below its control.
	SideOf func(id gfx.ID) TooltipSide
}

// Tooltip is one noninteractive Vega tooltip declaration.
type Tooltip struct {
	canvas   *gfx.Canvas
	theme    gfx.Theme
	viewport gfx.Rect
	anchor   gfx.Rect
	options  TooltipOptions
	disabled bool
}

// BeginTooltip creates a tooltip declaration.
func BeginTooltip(canvas *gfx.Canvas, theme gfx.Theme, viewport, anchor gfx.Rect, options TooltipOptions) Tooltip {
	return Tooltip{canvas: canvas, theme: theme, viewport: viewport, anchor: anchor, options: options}
}

// Disabled suppresses the popup for a disabled trigger.
func (tooltip Tooltip) Disabled() Tooltip {
	tooltip.disabled = true
	return tooltip
}

// Paint renders the label and arrow on the caller-provided layer. A label wider
// than MaxWidth wraps. The tooltip opens on the opposite side when the requested
// one has no room, and its arrow follows.
func (tooltip Tooltip) Paint(label string) gfx.Rect {
	if tooltip.disabled || tooltip.canvas == nil || label == "" || tooltip.viewport.Width <= 0 || tooltip.viewport.Height <= 0 {
		return gfx.Rect{}
	}
	metrics := tooltip.theme.Metrics
	style := tooltip.theme.Tooltip
	padX, padY := float32(12), float32(6)
	if style.PadX > 0 {
		padX = style.PadX
	}
	if style.PadY > 0 {
		padY = style.PadY
	}
	fontSize := metrics.FontSizeS
	if style.FontSize > 0 {
		fontSize = style.FontSize
	}
	radius := metrics.RadiusControl
	if style.Radius > 0 {
		radius = style.Radius
	}
	background, text := tooltip.theme.Foreground, tooltip.theme.Background
	if style.Background != (gfx.Color{}) {
		background = style.Background
	}
	if style.Text != (gfx.Color{}) {
		text = style.Text
	}
	maxWidth := tooltip.options.MaxWidth
	if maxWidth <= 0 {
		maxWidth = 320
	}
	maxWidth = min(maxWidth, tooltip.viewport.Width-8)
	// A filename or another unbroken token has no natural short form: keep all
	// of it even when a bounded descriptive tooltip would use an ellipsis. Long
	// tokens already break at whole grapheme clusters in the text engine. The
	// viewport is a bound on excessive content, not an interactive text limit.
	// The lines live in a stack scratch: a tooltip that is painted every frame
	// must not allocate for wrapping that has not changed.
	var scratch [8]string
	lines := tooltip.canvas.WrapLines(scratch[:0], label, fontSize, gfx.WeightRegular, maxWidth-2*padX, int(tooltip.viewport.Height))
	// One line takes the width of its text; a wrapped label fills the whole
	// maximum, as a `w-fit max-w-xs` box does.
	textWidth := maxWidth - 2*padX
	if len(lines) == 1 {
		textWidth = tooltip.canvas.TextWidthWeight(lines[0], fontSize, gfx.WeightRegular)
	}
	lineHeight := fontSize + 5
	size := gfx.Size{Width: textWidth + 2*padX, Height: float32(len(lines))*lineHeight + 2*padY}
	offset := tooltip.options.SideOffset
	if offset == 0 {
		offset = TooltipDefaultSideOffset
	}
	content, side := PlaceOverlay(tooltip.anchor, size, tooltip.viewport, OverlayPlacement{
		Side: tooltipOverlaySide(tooltip.options.Side), Align: OverlayAlign(tooltip.options.Align),
		SideOffset: offset, AlignOffset: tooltip.options.AlignOffset, Margin: 4,
	})
	tooltip.canvas.PushLayer(tooltip.options.Layer)
	tooltip.canvas.BeginPresence(overlayKey(tooltip.options.ID), overlaySurfacePart,
		popupPresence(tooltip.theme, tooltipDuration, side), popupPivot(content, side, tooltip.anchor))
	arrowSide := tooltipSideOf(side)
	if style.BorderSize > 0 && style.Border != (gfx.Color{}) {
		// The border is a ring behind the body, so the body keeps its own corners.
		ring := gfx.Rect{
			X: content.X - style.BorderSize, Y: content.Y - style.BorderSize,
			Width: content.Width + style.BorderSize*2, Height: content.Height + style.BorderSize*2,
		}
		tooltip.canvas.Rounded(ring, radius+style.BorderSize, style.Border)
		// The arrow, filled with the body, covers the ring where it leaves the body,
		// so the border goes on around the arrow instead: the same arrow with its
		// slanted edges pushed out by the border width, painted before the body so
		// its base stays hidden under it.
		tooltip.paintArrow(content, arrowSide, radius, style.Border, style.BorderSize)
	}
	tooltip.canvas.Rounded(content, radius, background)
	overlayParagraph(tooltip.canvas, lines, gfx.Rect{X: content.X + padX, Y: content.Y + padY, Width: content.Width - 2*padX}, lineHeight, gfx.TextStyle{
		Size: fontSize, Weight: gfx.WeightRegular, Color: text,
	}, false)
	tooltip.paintArrow(content, arrowSide, radius, background, 0)
	tooltip.canvas.EndPresence()
	tooltip.canvas.PopLayer()
	return content
}

func tooltipOverlaySide(side TooltipSide) OverlaySide {
	switch side {
	case TooltipRight:
		return OverlayRight
	case TooltipBottom:
		return OverlayBottom
	case TooltipLeft:
		return OverlayLeft
	}
	return OverlayTop
}

func tooltipSideOf(side OverlaySide) TooltipSide {
	switch side {
	case OverlayRight:
		return TooltipRight
	case OverlayBottom:
		return TooltipBottom
	case OverlayLeft:
		return TooltipLeft
	}
	return TooltipTop
}

// The arrow is the visible half of shadcn's 45°-rotated 10px square: about ten
// points wide where it meets the body and four deep, so its tip reaches the
// default side offset. It is one filled triangle, which every renderer feathers
// along its outline over a device pixel, as it feathers an icon's edges: a
// staircase of snapped rectangles only lands on whole pixels at 2x, and at the
// 100% and 125% of most desktop displays it collapses into a coarse, uneven
// jaggie. The base sits one point inside the body rather than on its edge, so
// the feathered base edge blends arrow into arrow instead of opening a seam
// against the body's own feathered edge.
const (
	tooltipArrowBase  = float32(10)
	tooltipArrowDepth = float32(4)
	tooltipArrowInset = float32(1)
)

// tooltipArrowEdges marks all three edges as the arrow's outline, the ones the
// renderers feather; the triangle has no shared tessellation edges.
const tooltipArrowEdges = uint8(1<<3 - 1)

// paintArrow points the body at its trigger in fill, keeping the base clear of a corner
// of the given radius. grow moves the two slanted edges out by that distance, for the
// border under the arrow; the base stays on its line inside the body.
func (tooltip Tooltip) paintArrow(content gfx.Rect, side TooltipSide, radius float32, fill gfx.Color, grow float32) {
	// Center on the trigger, but keep the base on the flat part of the body so
	// it never straddles a rounded corner after the body was clamped on screen.
	half, depth := tooltipArrowBase/2, tooltipArrowDepth
	if grow > 0 {
		// An edge moved out by grow moves the tip out by grow over the sine of
		// the tip's half angle and the base end by grow over its cosine.
		height := tooltipArrowDepth + tooltipArrowInset
		edge := float32(math.Hypot(float64(half), float64(height)))
		half, depth = half+grow*edge/height, depth+grow*edge/half
	}
	var points [3]gfx.Point
	switch side {
	case TooltipRight:
		center := tooltipArrowCenter(tooltip.anchor.Y+tooltip.anchor.Height/2, content.Y, content.Height, radius)
		base := content.X + tooltipArrowInset
		points = [3]gfx.Point{
			{X: base, Y: center - half},
			{X: base, Y: center + half},
			{X: content.X - depth, Y: center},
		}
	case TooltipBottom:
		center := tooltipArrowCenter(tooltip.anchor.X+tooltip.anchor.Width/2, content.X, content.Width, radius)
		base := content.Y + tooltipArrowInset
		points = [3]gfx.Point{
			{X: center - half, Y: base},
			{X: center + half, Y: base},
			{X: center, Y: content.Y - depth},
		}
	case TooltipLeft:
		center := tooltipArrowCenter(tooltip.anchor.Y+tooltip.anchor.Height/2, content.Y, content.Height, radius)
		base := content.X + content.Width - tooltipArrowInset
		points = [3]gfx.Point{
			{X: base, Y: center - half},
			{X: base, Y: center + half},
			{X: content.X + content.Width + depth, Y: center},
		}
	default:
		center := tooltipArrowCenter(tooltip.anchor.X+tooltip.anchor.Width/2, content.X, content.Width, radius)
		base := content.Y + content.Height - tooltipArrowInset
		points = [3]gfx.Point{
			{X: center - half, Y: base},
			{X: center + half, Y: base},
			{X: center, Y: content.Y + content.Height + depth},
		}
	}
	tooltip.canvas.AppendTriangle(gfx.Triangle{
		Points:   points,
		Color:    fill,
		EdgeMask: tooltipArrowEdges,
	})
}

// tooltipArrowCenter clamps the trigger's center to the straight part of the
// body edge, or centers the arrow when the body is too short to hold it.
func tooltipArrowCenter(anchorCenter, start, length, radius float32) float32 {
	margin := radius + tooltipArrowBase/2
	if length < 2*margin {
		return start + length/2
	}
	return min(max(anchorCenter, start+margin), start+length-margin)
}

// HoverTooltipDelay is how long the pointer rests on a control before its
// tooltip appears. The pinned shadcn TooltipProvider uses delay 0, so a
// tooltip appears with the pointer; an application may pass a longer delay to
// Paint when it wants one.
const HoverTooltipDelay = 0

// HoverTooltip shows the Hint of whichever hit the pointer has rested on for a
// while, as a tooltip beside it. The application keeps one value, declares
// Hint on the hits that deserve a tooltip (an icon-only button is the usual
// case) and calls Paint last in each frame, after everything the tooltip may
// overlap. Holding no timer or goroutine, it asks the canvas for one frame at
// the moment a tooltip is due and for nothing while idle.
type HoverTooltip struct {
	target gfx.ID
	since  time.Duration
	// suppressed is the control a click just hid the tooltip of; it stays
	// hidden until the pointer leaves that control, as Base UI's closeOnClick
	// does.
	suppressed gfx.ID
	// focus shows the hint of the keyboard-focused control too, without a delay.
	focus bool
	// shown is the control whose tooltip the last Paint drew, so a press or an
	// explicit Dismiss can suppress that control until the pointer leaves.
	shown gfx.ID
	// held is the control a finger held and whose tooltip the hold opened, from heldSince
	// until TouchTooltipTime has passed or another finger touches.
	held      gfx.ID
	heldSince time.Duration
}

// TouchTooltipTime is how long the tooltip a held finger opened stays: a touch screen has
// no pointer to rest on a control, so a long press shows the hint, as Android's
// tooltipText and Material's long-press tooltip do, and it goes away by itself.
const TouchTooltipTime = 1500 * time.Millisecond

// Holding returns the control whose tooltip a held finger opened and that is still open, or zero.
func (hover *HoverTooltip) Holding() gfx.ID { return hover.held }

// Showing returns the control whose tooltip the last Paint drew, or zero.
func (hover *HoverTooltip) Showing() gfx.ID { return hover.shown }

// Dismiss hides the tooltip that is showing and keeps it hidden until the
// pointer leaves that control, returning whether anything was showing. The
// application calls it when Escape reaches the tooltip's control.
func (hover *HoverTooltip) Dismiss() bool {
	if hover.shown.IsZero() {
		return false
	}
	hover.suppressed, hover.target, hover.shown = hover.shown, gfx.ID{}, gfx.ID{}
	return true
}

// ShowOnFocus makes a keyboard-focused control with a Hint show its tooltip at
// once, as a web tooltip trigger does on focus-visible. It is off by default
// because some applications use Hint only as an accessibility description.
func (hover *HoverTooltip) ShowOnFocus() { hover.focus = true }

// Paint draws the tooltip of the hovered hit once it has been hovered for
// delay, and reports whether it did. The tooltip goes below the control, or on
// the side options.SideOf names, and on the opposite side when the viewport has
// no room there (see PlaceOverlay). It stays hidden while a button is pressed and
// for hits without a Hint.
func (hover *HoverTooltip) Paint(canvas *gfx.Canvas, theme gfx.Theme, viewport gfx.Rect, options TooltipOptions, delay time.Duration) bool {
	hovered := canvas.Hovered()
	// A disabled control is never hovered, but its Hint still describes it, as the
	// system's own controls show a tooltip while disabled.
	if disabled := canvas.HoveredDisabled(); !disabled.IsZero() {
		if _, ok := hoverHintHit(canvas.Hits(), disabled); ok {
			hovered = disabled
		}
	}
	hover.holdByFinger(canvas)
	if !canvas.Pressed().IsZero() && hover.held.IsZero() {
		if !hover.shown.IsZero() {
			hover.suppressed = hover.shown
		}
		hover.target, hover.shown = gfx.ID{}, gfx.ID{}
		return false
	}
	if !hover.suppressed.IsZero() {
		if hovered == hover.suppressed {
			hover.target, hover.shown = gfx.ID{}, gfx.ID{}
			return false
		}
		hover.suppressed = gfx.ID{}
	}
	id := hovered
	immediate := false
	if !hover.held.IsZero() {
		id, immediate = hover.held, true
		if remaining := TouchTooltipTime - (canvas.Now() - hover.heldSince); remaining > 0 {
			canvas.RequestFrameIn(remaining)
		} else {
			hover.held = gfx.ID{}
			id, immediate = hovered, false
		}
	}
	hits := canvas.Hits()
	var hit gfx.Hit
	found := false
	if hover.focus && hover.held.IsZero() {
		if focused := canvas.FocusVisible(); !focused.IsZero() {
			if focusHit, ok := hoverHintHit(hits, focused); ok {
				id, immediate = focused, true
				hit, found = focusHit, true
			}
		}
	}
	if !found {
		hit, found = hoverHintHit(hits, id)
	}
	if !found {
		hover.target, hover.shown = gfx.ID{}, gfx.ID{}
		return false
	}
	now := canvas.Now()
	if hover.target != id {
		hover.target, hover.since = id, now
	}
	if immediate {
		delay = 0
	}
	if remaining := delay - (now - hover.since); remaining > 0 {
		canvas.RequestFrameIn(remaining)
		hover.shown = gfx.ID{}
		return false
	}
	options.Side = TooltipBottom
	if options.SideOf != nil {
		options.Side = options.SideOf(id)
	}
	options.ID = id
	BeginTooltip(canvas, theme, viewport, hit.Bounds, options).Paint(hit.Hint)
	hover.shown = id
	return true
}

// hoverHintHit returns the front-most non-blocking hit for id that declares a
// non-empty Hint.
func hoverHintHit(hits []gfx.Hit, id gfx.ID) (gfx.Hit, bool) {
	if id.IsZero() {
		return gfx.Hit{}, false
	}
	for index := len(hits) - 1; index >= 0; index-- {
		if hits[index].ID == id && !hits[index].Block {
			return hits[index], hits[index].Hint != ""
		}
	}
	return gfx.Hit{}, false
}

// holdByFinger opens the tooltip of a control a finger held long enough to press it as a
// right click, when nothing took that press (a control with a context menu takes it, as
// on Android a long-click listener keeps the tooltip from showing).
func (hover *HoverTooltip) holdByFinger(canvas *gfx.Canvas) {
	event, consumed, ok := canvas.PointerPass()
	if !ok || event.Kind != gfx.PointerDown {
		return
	}
	if event.Button == gfx.PointerButtonPrimary {
		hover.held = gfx.ID{} // another touch: what a held finger opened is closed
		return
	}
	if consumed || event.Device != gfx.PointerTouch || event.Button != gfx.PointerButtonSecondary || event.Target.IsZero() {
		return
	}
	for _, hit := range canvas.Hits() {
		if hit.ID == event.Target && (hit.Role == gfx.RoleTextField || hit.Role == gfx.RoleTerminal) {
			return // a held finger selects the text of a field
		}
		if hit.ID == event.Target && !hit.Block && hit.Hint != "" {
			hover.held, hover.heldSince = event.Target, canvas.Now()
			return
		}
	}
}

// Aliases into the style vocabulary, kept for callers of this component.
type TooltipSide = style.TooltipSide

const (
	TooltipBottom = style.TooltipBottom
	TooltipLeft   = style.TooltipLeft
	TooltipRight  = style.TooltipRight
	TooltipTop    = style.TooltipTop
)
