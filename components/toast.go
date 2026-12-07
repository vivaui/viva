package components

import (
	"time"

	"github.com/vivaui/viva/base"

	"github.com/vivaui/viva/gfx"
)

// ToastQueueTimeout and ToastQueueLimit are Base UI's default toast lifetime
// (5 seconds) and visible limit.
const (
	ToastQueueTimeout = 5 * time.Second
	ToastQueueLimit   = 3
)

// ToastOptions contains stable action and overlay identities.
type ToastOptions struct {
	// Layer is the canvas layer the toast is painted on.
	Layer uint16
	// Scope groups the toast's identities and its focus.
	Scope gfx.ID
	// DismissID names the close button and the Escape target. Zero paints no
	// close button and leaves Escape to the page.
	DismissID gfx.ID
	// ActionID names the action button; zero paints none.
	ActionID gfx.ID
	// ActionLabel is the action button's text; empty paints none.
	ActionLabel string
	// Disabled dims the toast and disables its action and close button.
	Disabled bool
	// Position is where the toast sits; the zero value is the bottom right.
	Position ToastPosition

	// width is the shared width of a stack, set by PaintSonner so its cards line
	// up behind one another; zero lets the toast size itself to its content.
	width float32
}

// ToastLayout exposes deterministic geometry for pointer routing and tests.
type ToastLayout struct {
	Bounds gfx.Rect
	Icon   gfx.Rect
	Body   gfx.Rect
	Action gfx.Rect
	Close  gfx.Rect
}

// Toast geometry: a compact message bar, as Arco's Message and react-hot-toast:
// 10px above and below, 16px at the ends, an icon and text 8px apart, and a
// stack that peeks 10px per toast behind the front one. The width follows the
// text up to 384px; past that the title and the description wrap, as Sonner's
// do, and the description sits under the title as a smaller line. A small close
// button sits at the end of the row and keeps its room.
const (
	toastMaxWidth  = float32(384)
	toastInset     = float32(16)
	toastPaddingX  = float32(16)
	toastPaddingY  = float32(10)
	toastItemGap   = float32(8)
	toastTextGap   = float32(2)
	toastPeek      = float32(10)
	toastStackGap  = float32(10)
	toastIconSize  = float32(16)
	toastCloseSize = float32(20)
	// A string's measured width and the sum of its clusters can differ by a
	// fraction; the slack keeps a line that was measured to fit from wrapping.
	toastTextSlack = float32(1)
	// Each card behind the front of a collapsed stack is 5% smaller, down to a
	// floor so a stack deeper than the visible limit cannot vanish.
	toastStackScale    = float32(0.05)
	toastStackMinScale = float32(0.80)
)

// toastLines is the scratch space for the wrapped title and description of a
// toast. The wrapped lines are slices of it, so a caller keeps it on its stack
// for as long as it uses the geometry.
type toastLines struct{ title, description overlayLines }

// toastGeometry measures a toast without painting it: the width, the wrapped
// title and description, the actions' room and the height those make.
type toastGeometry struct {
	width, height float32
	text          float32 // height of the title and description lines
	titleHeight   float32 // height of the title lines, which an empty title keeps one of
	bodyWidth     float32
	actionWidth   float32
	actionHeight  float32
	hasIcon       bool
	title         []string // the title's lines; none for an empty title
	description   []string // the description's lines; none for an empty one
}

func toastMeasure(canvas *gfx.Canvas, theme gfx.Theme, viewport gfx.Rect, snapshot ToastSnapshot, options ToastOptions, scratch *toastLines) toastGeometry {
	var geometry toastGeometry
	limit := min(toastMaxWidth, viewport.Width-2*toastInset)
	if limit <= 0 {
		return geometry
	}
	metrics := theme.Metrics
	geometry.hasIcon = snapshot.Type != ToastDefault
	// Everything the width has to hold besides the text: the padding, the close
	// button, and the icon and action when there are any.
	chrome := 2 * toastPaddingX
	if !options.DismissID.IsZero() {
		chrome += toastCloseSize + toastItemGap
	}
	if geometry.hasIcon {
		chrome += toastIconSize + toastItemGap
	}
	if !options.ActionID.IsZero() && options.ActionLabel != "" {
		button := BeginButton(canvas, theme, gfx.ID{}, gfx.Rect{}).Small().SizeToFit(options.ActionLabel)
		geometry.actionWidth, geometry.actionHeight = button.BoundsWidth(), button.BoundsHeight()
		chrome += geometry.actionWidth + toastItemGap
	}
	bodyLimit := max(limit-chrome, 0)
	// The body takes the width its own text asks for, so a short title stays a
	// compact bar, and the title and the description wrap once that would pass the
	// limit. A stack hands every card the same width instead, so its peeks line up.
	var bodyWidth float32
	if options.width > 0 {
		bodyWidth = options.width - chrome
	} else {
		var titleWidth, descriptionWidth float32
		if canvas != nil {
			titleWidth = canvas.TextWidthWeight(snapshot.Title, metrics.FontSizeM, gfx.WeightMedium)
			descriptionWidth = canvas.TextWidthWeight(snapshot.Description, metrics.FontSizeS, gfx.WeightRegular)
		}
		bodyWidth = max(titleWidth, descriptionWidth) + toastTextSlack
	}
	geometry.bodyWidth = min(max(bodyWidth, 0), bodyLimit)
	geometry.width = min(chrome+geometry.bodyWidth, limit)
	geometry.title = overlayWrap(canvas, &scratch.title, snapshot.Title, metrics.FontSizeM, gfx.WeightMedium, geometry.bodyWidth)
	geometry.description = overlayWrap(canvas, &scratch.description, snapshot.Description, metrics.FontSizeS, gfx.WeightRegular, geometry.bodyWidth)
	// A title with no text still keeps its line, so the toast does not collapse
	// onto its description.
	geometry.titleHeight = float32(max(len(geometry.title), 1)) * overlayLineHeight(metrics)
	geometry.text = geometry.titleHeight
	if len(geometry.description) > 0 {
		geometry.text += toastTextGap + float32(len(geometry.description))*toastDescriptionLineHeight(metrics)
	}
	rowHeight := max(max(geometry.text, toastCloseSize), geometry.actionHeight)
	geometry.height = rowHeight + 2*toastPaddingY
	return geometry
}

// toastDescriptionLineHeight is the leading of the smaller description line.
func toastDescriptionLineHeight(metrics gfx.Metrics) float32 { return metrics.FontSizeS + 6 }

// ToastHeight is how tall PaintToast makes the toast, for a caller that stacks
// toasts itself.
func ToastHeight(canvas *gfx.Canvas, theme gfx.Theme, viewport gfx.Rect, snapshot ToastSnapshot, options ToastOptions) float32 {
	var scratch toastLines
	return toastMeasure(canvas, theme, viewport, snapshot, options, &scratch).height
}

// PaintToast paints one toast snapshot at the viewport position the options
// name, bottom right by default. Its width follows its text, up to 384px, and
// its height follows the title and the description, which wrap at that width.
// It schedules no work and retains no lifetime state, except that a loading
// toast asks for a frame every 100ms to turn its spinner, until it is no longer
// painted.
func PaintToast(canvas *gfx.Canvas, theme gfx.Theme, viewport gfx.Rect, snapshot ToastSnapshot, options ToastOptions) ToastLayout {
	if canvas == nil || viewport.Width <= 0 || viewport.Height <= 0 || snapshot.Limited {
		return ToastLayout{}
	}
	var scratch toastLines
	geometry := toastMeasure(canvas, theme, viewport, snapshot, options, &scratch)
	if geometry.width <= 0 {
		return ToastLayout{}
	}
	metrics := theme.Metrics
	width, height := geometry.width, geometry.height
	var x, y float32
	switch options.Position {
	case ToastBottomLeft, ToastTopLeft:
		x = viewport.X + toastInset
	case ToastBottomCenter, ToastTopCenter:
		x = viewport.X + (viewport.Width-width)/2
	default:
		x = viewport.X + viewport.Width - width - toastInset
	}
	stack := float32(0)
	if snapshot.Expanded {
		stack = float32(snapshot.Index) * (height + toastStackGap)
	}
	top := options.Position >= ToastTopRight
	if top {
		y = viewport.Y + toastInset + stack
	} else {
		y = viewport.Y + viewport.Height - height - toastInset - stack
	}
	x += snapshot.SwipeX
	y += snapshot.OffsetY + snapshot.SwipeY
	bounds := gfx.Rect{X: x, Y: y, Width: width, Height: height}
	// A toast that is not the front of a collapsed stack sits back from the
	// edge, smaller: the scale and lift are what make the cards behind the
	// front one visible and give the stack its depth.
	pose, pivot := gfx.Pose{}, gfx.Point{}
	if !snapshot.Expanded && snapshot.Index > 0 {
		scale := max(1-float32(snapshot.Index)*toastStackScale, toastStackMinScale)
		lift := float32(snapshot.Index) * toastPeek
		pivot = gfx.Point{X: bounds.X + bounds.Width/2, Y: bounds.Y}
		pose = gfx.Pose{Offset: gfx.Point{Y: lift}, Scale: scale}
		if !top {
			pivot.Y = bounds.Y + bounds.Height
			pose.Offset.Y = -lift
		}
	}
	posed := pose != (gfx.Pose{})
	layout := ToastLayout{Bounds: bounds}
	canvas.PushLayer(options.Layer)
	if posed {
		canvas.BeginPose(options.DismissID, 0, pose, theme.Transition, pivot)
	}
	if !options.DismissID.IsZero() {
		// A toast may still be shown while a dialog or menu is open. Claim
		// Escape at the outer depth so the overlay the user is working in keeps
		// it; a focused toast is not modelled here.
		canvas.SetEscapeTarget(options.DismissID)
	}
	if !options.Scope.IsZero() {
		canvas.PushFocusScope(options.Scope)
	}
	canvas.BeginPresence(overlayKey(options.DismissID, options.Scope), overlaySurfacePart, toastPresence(theme, options.Position), centerOf(bounds))
	// Two soft layers instead of a border: one wide and one tight, close to
	// sonner's 0 4px 12px rgb(0 0 0 / 10%) with a crisper edge under it.
	canvas.Shadow(bounds, metrics.RadiusSurface, gfx.ShadowStyle{OffsetY: 4, Blur: 12}, gfx.Color{Alpha: 0.10})
	canvas.Shadow(bounds, metrics.RadiusSurface, gfx.ShadowStyle{OffsetY: 2, Blur: 4}, gfx.Color{Alpha: 0.06})
	if fill, edge, tinted := toastTint(theme, snapshot.Type); tinted {
		canvas.RoundedBorder(bounds, metrics.RadiusSurface, 1, edge, fill)
	} else {
		canvas.Rounded(bounds, metrics.RadiusSurface, theme.Popover)
	}

	// The text and the action are centered on the row the padding leaves. The icon
	// and the close button belong to the title: they center on its first line,
	// which is the whole row until a second title line or a description puts more
	// text under it.
	row := gfx.Rect{X: bounds.X + toastPaddingX, Y: bounds.Y + toastPaddingY, Width: bounds.Width - 2*toastPaddingX, Height: bounds.Height - 2*toastPaddingY}
	textX := row.X
	titleLine, descriptionLine := overlayLineHeight(metrics), toastDescriptionLineHeight(metrics)
	titleTop := row.Y + (row.Height-geometry.text)/2
	if geometry.hasIcon {
		layout.Icon = gfx.Rect{X: row.X, Y: titleTop + (titleLine-toastIconSize)/2, Width: toastIconSize, Height: toastIconSize}
		paintToastIcon(canvas, theme, layout.Icon, snapshot.Type)
		textX += toastIconSize + toastItemGap
	}
	layout.Close = gfx.Rect{X: row.X + row.Width - toastCloseSize, Y: titleTop + (titleLine-toastCloseSize)/2, Width: toastCloseSize, Height: toastCloseSize}
	// The body ends where the room measured for it ends: at the close button, or
	// at the row's end when there is none, which keeps no room for one.
	right := row.X + row.Width
	if !options.DismissID.IsZero() {
		right = layout.Close.X - toastItemGap
	}
	if geometry.actionWidth > 0 {
		button := BeginButton(canvas, theme, options.ActionID, gfx.Rect{X: right - geometry.actionWidth, Y: row.Y, Width: geometry.actionWidth}).Small()
		layout.Action = gfx.Rect{X: right - geometry.actionWidth, Y: row.Y + (row.Height-button.BoundsHeight())/2, Width: geometry.actionWidth, Height: button.BoundsHeight()}
		button.bounds = layout.Action
		if options.Disabled {
			button = button.Disabled()
		}
		button.paint(options.ActionLabel, ButtonOutline)
		right = layout.Action.X - toastItemGap
	}
	// The close button is always there, small and quiet, and takes the accent
	// while the pointer or the focus is on it.
	if !options.DismissID.IsZero() {
		closeColor := theme.MutedForeground
		if options.Disabled {
			closeColor.Alpha *= 0.50
		}
		if !options.Disabled && (canvas.Hovered() == options.DismissID || canvas.Focused() == options.DismissID) {
			canvas.Rounded(layout.Close, toastCloseSize/2, theme.Accent)
			closeColor = theme.AccentForeground
		}
		paintCross(canvas, layout.Close, 14, closeColor)
		canvas.HitWithOptions(options.DismissID, layout.Close, "Close toast", gfx.HitOptions{Role: gfx.RoleButton, Disabled: options.Disabled})
	}

	layout.Body = gfx.Rect{X: textX, Y: titleTop, Width: max(0, right-textX), Height: geometry.text}
	overlayParagraph(canvas, geometry.title, gfx.Rect{X: layout.Body.X, Y: layout.Body.Y, Width: layout.Body.Width}, titleLine, gfx.TextStyle{
		Size: metrics.FontSizeM, Weight: gfx.WeightMedium, Color: theme.PopoverForeground,
	}, false)
	overlayParagraph(canvas, geometry.description, gfx.Rect{X: layout.Body.X, Y: layout.Body.Y + geometry.titleHeight + toastTextGap, Width: layout.Body.Width}, descriptionLine, gfx.TextStyle{
		Size: metrics.FontSizeS, Weight: gfx.WeightRegular, Color: theme.MutedForeground,
	}, false)
	canvas.EndPresence()
	if posed {
		canvas.EndPose()
	}
	if !options.Scope.IsZero() {
		canvas.PopFocusScope()
	}
	canvas.PopLayer()
	if posed {
		layout = toastPoseLayout(layout, pose, pivot)
	}
	return layout
}

// toastPoseLayout places the parts of a toast where the stack's pose puts them,
// so a caller's layout and hit testing agree with what was painted.
func toastPoseLayout(layout ToastLayout, pose gfx.Pose, pivot gfx.Point) ToastLayout {
	layout.Bounds = toastPoseRect(layout.Bounds, pose, pivot)
	layout.Icon = toastPoseRect(layout.Icon, pose, pivot)
	layout.Body = toastPoseRect(layout.Body, pose, pivot)
	layout.Action = toastPoseRect(layout.Action, pose, pivot)
	layout.Close = toastPoseRect(layout.Close, pose, pivot)
	return layout
}

func toastPoseRect(rect gfx.Rect, pose gfx.Pose, pivot gfx.Point) gfx.Rect {
	if rect == (gfx.Rect{}) {
		return rect
	}
	scale := pose.Scale
	if scale <= 0 {
		scale = 1
	}
	return gfx.Rect{
		X:      pivot.X + (rect.X-pivot.X)*scale + pose.Offset.X,
		Y:      pivot.Y + (rect.Y-pivot.Y)*scale + pose.Offset.Y,
		Width:  rect.Width * scale,
		Height: rect.Height * scale,
	}
}

// toastPresence is how a toast comes and goes: it grows from 95% with a short
// lift from its edge of the window and fades in, over 220ms. That is a lighter
// arrival than Base UI's 150%-height slide, and the scale and fade are what make
// it read as a notification rather than a panel.
func toastPresence(theme gfx.Theme, position ToastPosition) gfx.Presence {
	if !moving(theme) {
		return gfx.Presence{}
	}
	slide := gfx.Point{Y: 16}
	if position >= ToastTopRight {
		slide.Y = -slide.Y
	}
	return gfx.Presence{
		Motion:  gfx.Motion{Duration: toastDuration, Easing: gfx.EaseEmphasized},
		Fade:    true,
		Scale:   0.95,
		SlideIn: slide, SlideOut: slide,
	}
}

// toastSpinnerStep is how long a loading toast's spinner holds each of its eight spokes.
const toastSpinnerStep = 100 * time.Millisecond

// paintToastIcon draws the icon of a toast type in the 16px box, as Base UI's
// toastInfoColor is the info icon's color: the primary color, lightened on a dark surface where
// the primary is too deep to read against its own tint.
func toastInfoColor(theme gfx.Theme) gfx.Color {
	if isDark(&theme) {
		return theme.Primary.Mix(gfx.Color{Red: 1, Green: 1, Blue: 1, Alpha: 1}, 0.45)
	}
	return theme.Primary
}

// toastTint is the surface of a toast that reports an outcome: the popover surface with
// a little of the outcome's color mixed in, and a hairline of that color around it, so the
// kind reads before the icon does. A plain or loading toast has none.
func toastTint(theme gfx.Theme, kind ToastType) (fill, edge gfx.Color, tinted bool) {
	var hue gfx.Color
	switch kind {
	case ToastSuccess:
		hue = theme.Success
	case ToastInfo:
		hue = theme.Primary
	case ToastWarning:
		hue = theme.WarningColor()
	case ToastError:
		hue = theme.Danger
	default:
		return gfx.Color{}, gfx.Color{}, false
	}
	strength := float32(0.09)
	if isDark(&theme) {
		strength = 0.16
	}
	fill = theme.Popover.Mix(hue, strength)
	edge = theme.Popover.Mix(hue, strength*2.6)
	return fill, edge, true
}

// ToastIcon does: Lucide's circle-check, info, triangle-alert and circle-x, in
// the outcome's color, and a spinner for a
// loading toast, which turns with the frame clock and asks for the next step.
func paintToastIcon(canvas *gfx.Canvas, theme gfx.Theme, bounds gfx.Rect, kind ToastType) {
	switch kind {
	case ToastLoading:
		phase := SpinnerPhase(0)
		if !canvas.ReduceMotion() && canvas.WindowActive() {
			phase = SpinnerPhase(canvas.Now() / toastSpinnerStep % 8)
			canvas.RequestFrameIn(toastSpinnerStep)
		}
		PaintSpinner(canvas, theme, bounds, phase)
	case ToastSuccess:
		canvas.DrawIcon(circleCheckIcon, bounds, theme.Success)
	case ToastInfo:
		canvas.DrawIcon(infoIcon, bounds, toastInfoColor(theme))
	case ToastWarning:
		canvas.DrawIcon(triangleAlertIcon, bounds, theme.WarningColor())
	case ToastError:
		canvas.DrawIcon(circleXIcon, bounds, theme.Danger)
	}
}

// Lucide's status icons, on the 24 unit grid with a 2 unit stroke. The circle is
// four cubic arcs; the triangle's rounded corners are quadratic curves. Each is
// a literal so the linker keeps it as data and no package initializer builds it.
var (
	circleCheckIcon = gfx.Icon{ViewBox: 24, Stroke: 2, Cap: gfx.CapRound, Join: gfx.JoinRound, Commands: []gfx.PathCommand{
		gfx.MoveTo(22, 12),
		gfx.CubicTo(22, 17.523, 17.523, 22, 12, 22), gfx.CubicTo(6.477, 22, 2, 17.523, 2, 12),
		gfx.CubicTo(2, 6.477, 6.477, 2, 12, 2), gfx.CubicTo(17.523, 2, 22, 6.477, 22, 12),
		gfx.ClosePath(),
		gfx.MoveTo(9, 12), gfx.LineTo(11, 14), gfx.LineTo(15, 10),
	}}
	infoIcon = gfx.Icon{ViewBox: 24, Stroke: 2, Cap: gfx.CapRound, Join: gfx.JoinRound, Commands: []gfx.PathCommand{
		gfx.MoveTo(22, 12),
		gfx.CubicTo(22, 17.523, 17.523, 22, 12, 22), gfx.CubicTo(6.477, 22, 2, 17.523, 2, 12),
		gfx.CubicTo(2, 6.477, 6.477, 2, 12, 2), gfx.CubicTo(17.523, 2, 22, 6.477, 22, 12),
		gfx.ClosePath(),
		gfx.MoveTo(12, 16), gfx.LineTo(12, 12), gfx.MoveTo(12, 8), gfx.LineTo(12.01, 8),
	}}
	circleXIcon = gfx.Icon{ViewBox: 24, Stroke: 2, Cap: gfx.CapRound, Join: gfx.JoinRound, Commands: []gfx.PathCommand{
		gfx.MoveTo(22, 12),
		gfx.CubicTo(22, 17.523, 17.523, 22, 12, 22), gfx.CubicTo(6.477, 22, 2, 17.523, 2, 12),
		gfx.CubicTo(2, 6.477, 6.477, 2, 12, 2), gfx.CubicTo(17.523, 2, 22, 6.477, 22, 12),
		gfx.ClosePath(),
		gfx.MoveTo(15, 9), gfx.LineTo(9, 15), gfx.MoveTo(9, 9), gfx.LineTo(15, 15),
	}}
	triangleAlertIcon = gfx.Icon{ViewBox: 24, Stroke: 2, Cap: gfx.CapRound, Join: gfx.JoinRound, Commands: []gfx.PathCommand{
		gfx.MoveTo(21.73, 18), gfx.LineTo(13.73, 4), gfx.QuadTo(12, 1.97, 10.25, 4), gfx.LineTo(2.27, 18),
		gfx.QuadTo(0.56, 21, 4, 21), gfx.LineTo(20, 21), gfx.QuadTo(23.44, 21, 21.73, 18), gfx.ClosePath(),
		gfx.MoveTo(12, 9), gfx.LineTo(12, 13), gfx.MoveTo(12, 17), gfx.LineTo(12.01, 17),
	}}
)

// toastDuration is how long a toast takes to arrive or leave. It is shorter than
// Base UI's 500ms so a notification settles before it is read.
const toastDuration = 220 * time.Millisecond

// Aliases into the style vocabulary.
type ToastQueue = base.ToastQueue
type ToastSnapshot = base.ToastSnapshot
type ToastQueueEntry = base.ToastQueueEntry
type ToastType = base.ToastKind
type ToastPosition = base.ToastPosition

const (
	ToastBottomCenter = base.ToastBottomCenter
	ToastBottomLeft   = base.ToastBottomLeft
	ToastBottomRight  = base.ToastBottomRight
	ToastDefault      = base.ToastDefault
	ToastError        = base.ToastError
	ToastInfo         = base.ToastInfo
	ToastLoading      = base.ToastLoading
	ToastSuccess      = base.ToastSuccess
	ToastTopCenter    = base.ToastTopCenter
	ToastTopLeft      = base.ToastTopLeft
	ToastTopRight     = base.ToastTopRight
	ToastWarning      = base.ToastWarning
)
