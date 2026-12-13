package components

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/style"
)

type ButtonLook = style.ButtonLook

// ButtonVariant is the button's look: the neutral default, the emphasized
// primary action, and the quiet or semantic treatments. Outline and Text are
// modifiers that combine with any of them, not variants of their own.
type ButtonVariant = style.Variant

const (
	ButtonDefault   = style.VariantDefault
	ButtonPrimary   = style.VariantPrimary
	ButtonSecondary = style.VariantSecondary
	ButtonDanger    = style.VariantDanger
	ButtonWarning   = style.VariantWarning
	ButtonSuccess   = style.VariantSuccess
	ButtonInfo      = style.VariantInfo
	ButtonGhost     = style.VariantGhost
	ButtonLink      = style.VariantLink
)

// ButtonSize selects one of the official shadcn button sizes.
type ButtonSize = style.Size

const (
	ButtonSizeMedium     = style.SizeMedium
	ButtonSizeXSmall     = style.SizeXSmall
	ButtonSizeSmall      = style.SizeSmall
	ButtonSizeLarge      = style.SizeLarge
	ButtonSizeIcon       = style.SizeIcon
	ButtonSizeIconXSmall = style.SizeIconXSmall
	ButtonSizeIconSmall  = style.SizeIconSmall
	ButtonSizeIconLarge  = style.SizeIconLarge
)

// ButtonState carries transient pointer, focus, and validation state for
// painting fixed previews or tests.
type ButtonState struct {
	Hovered bool
	Pressed bool
	Focused bool
	Invalid bool
}

// Button is one allocation-free in-flight button declaration.
type Button struct {
	canvas *gfx.Canvas
	theme  gfx.Theme
	id     gfx.ID
	bounds gfx.Rect
	state  ButtonState
	size   ButtonSize
	icon   gfx.Icon
	// iconTransform moves the icon inside its square. A caller sets it through
	// IconTransform, usually from IconHover.Progress, and the button does not
	// infer a motion of its own.
	iconTransform gfx.IconTransform
	height        float32
	fontSize      float32
	disabled      bool
	// outline draws the variant's color on a rim with the background through
	// it, the modifier gpui calls outline(); it combines with any variant.
	outline bool
	// text draws the button as ordinary text: no fill, no rim, no shadow, and
	// the variant's color as the ink. It is a Button-level modifier, not a
	// Variant, because no other control in this vocabulary has that look.
	text bool
	// recipe, when set, replaces ButtonRecipe for this button: a page whose
	// application has a look of its own hands one down instead of painting
	// every button from a Base.
	recipe func(gfx.Theme, ButtonVariant, gfx.State) ButtonLook
}

// BeginButton starts a button declaration. Hit ID zero paints a static preview
// without adding an interaction region.
func BeginButton(canvas *gfx.Canvas, theme gfx.Theme, id gfx.ID, bounds gfx.Rect) Button {
	state := ButtonState{}
	if canvas != nil && !id.IsZero() {
		state.Hovered = canvas.Hovered() == id
		state.Pressed = canvas.Pressed() == id
		state.Focused = canvas.FocusVisible() == id
	}
	return Button{canvas: canvas, theme: theme, id: id, bounds: bounds, state: state}
}

// Recipe replaces the theme's button recipe for this button: the fill, label,
// border, corners, shadow and ring come from recipe instead of ButtonRecipe.
// The metrics (height, padding, text size) still come from the size and the
// theme, so a recipe changes the look without changing what the button
// measures. A nil recipe keeps the theme's.
func (button Button) Recipe(recipe func(gfx.Theme, ButtonVariant, gfx.State) ButtonLook) Button {
	button.recipe = recipe
	return button
}

// WithState pins a visual state, overriding canvas-derived interaction state.
func (button Button) WithState(state ButtonState) Button {
	button.state = state
	return button
}

// WithIcon adds a leading vector icon. At an icon size the label is hidden
// visually and retained as the accessible name and hover hint.
func (button Button) WithIcon(icon gfx.Icon) Button {
	button.icon = icon
	return button
}

// IconTransform moves the button's vector icon inside its box without moving
// the button, its label or its hit region. It is how an icon-only control plays
// the short motion a hover asks for; a zero transform paints the still icon.
func (button Button) IconTransform(transform gfx.IconTransform) Button {
	button.iconTransform = transform
	return button
}

func (button Button) hasIcon() bool {
	return button.icon.HasContent()
}

// Size selects an official size variant.
func (button Button) Size(size ButtonSize) Button {
	button.size = size
	return button
}

// Height paints the button height pixels tall instead of the height its size gives,
// for a button that sits in a row of its own height. The padding, the text size and
// the corner radius stay those of the size, and an icon size stays as wide as it is
// tall. A height of zero or less is the size's own.
func (button Button) Height(height float32) Button {
	button.height = max(height, 0)
	return button
}

// FontSize paints the label size points instead of the size the button's size
// gives, for a button that sits among text of its own size. The padding and
// corner radius stay the size's; its natural height grows if the label needs it.
// An explicit Height stays fixed. A size of zero or less is the size's own.
func (button Button) FontSize(size float32) Button {
	button.fontSize = max(size, 0)
	return button
}

// XSmall selects the 24px compact size at default density.
func (button Button) XSmall() Button { return button.Size(ButtonSizeXSmall) }

// Small selects the 32px size at default density.
func (button Button) Small() Button { return button.Size(ButtonSizeSmall) }

// Large selects the 40px size at default density.
func (button Button) Large() Button { return button.Size(ButtonSizeLarge) }

// Icon selects the square default icon size.
func (button Button) Icon() Button { return button.Size(ButtonSizeIcon) }

// IconXSmall selects the square 24px icon size at default density.
func (button Button) IconXSmall() Button { return button.Size(ButtonSizeIconXSmall) }

// IconSmall selects the square 32px icon size at default density.
func (button Button) IconSmall() Button { return button.Size(ButtonSizeIconSmall) }

// IconLarge selects the square 40px icon size at default density.
func (button Button) IconLarge() Button { return button.Size(ButtonSizeIconLarge) }

// Invalid applies the official destructive validation ring.
func (button Button) Invalid() Button {
	button.state.Invalid = true
	return button
}

// Disabled paints the official 50% opacity state and exposes disabled typed
// semantics when the declaration has a nonzero ID.
func (button Button) Disabled() Button {
	button.disabled = true
	return button
}

// Outline draws the variant on a rim with the theme background through it,
// combining with whatever variant the label method then paints.
func (button Button) Outline() Button {
	button.outline = true
	return button
}

// The leading icon keeps one square, one gap and one vertical inset in every
// size (package style), so SizeToFit and paint agree and a narrow control shrinks
// the icon instead of drawing it past its own edge.
const (
	buttonIconSize  = style.ButtonIconSize
	buttonIconGap   = style.ButtonIconGap
	buttonIconInset = style.ButtonIconInset
)

func buttonIconExtent(height float32) float32 { return style.ButtonIconExtent(height) }

// SizeToFit widens the button to its label plus the selected size padding.
func (button Button) SizeToFit(label string) Button {
	height, padding, fontSize, iconOnly := button.geometry()
	button.bounds.Width = button.canvas.TextWidthWeight(label, fontSize, gfx.WeightMedium) + padding*2
	if button.hasIcon() {
		if iconOnly {
			button.bounds.Width = height
		} else {
			button.bounds.Width += buttonIconExtent(height)
			if label != "" {
				button.bounds.Width += buttonIconGap
			}
		}
	}
	button.bounds.Height = height
	return button
}

// CenterIn centers the button's current bounds within area. Call it after
// SizeToFit when an empty state or dialog action needs a centered control.
func (button Button) CenterIn(area gfx.Rect) Button {
	button.bounds.X = area.X + (area.Width-button.bounds.Width)/2
	button.bounds.Y = area.Y + (area.Height-button.bounds.Height)/2
	return button
}

// ButtonResult is what painting a button reports back. Clicked is true in the
// event pass of a click on that button (see gfx.Canvas.Clicked), so the code that
// declares a button is the code that handles it:
//
//	if components.BeginButton(canvas, theme, save, bounds).Default("Save").Clicked() {
//		model.save()
//	}
type ButtonResult struct {
	canvas *gfx.Canvas
	id     gfx.ID
}

// Clicked reports whether this paint is delivering a click on the button.
func (result ButtonResult) Clicked() bool {
	return result.canvas != nil && result.canvas.Clicked(result.id)
}

// BoundsWidth exposes the fitted width for callers laying out neighbors.
func (button Button) BoundsWidth() float32 { return button.bounds.Width }

// BoundsHeight exposes the height the selected size paints at.
func (button Button) BoundsHeight() float32 {
	height, _, _, _ := button.geometry()
	return height
}

// LabelFontSize reports the size of the label the button paints at: the size
// its variant and theme give, or the one FontSize set.
func (button Button) LabelFontSize() float32 {
	_, _, fontSize, _ := button.geometry()
	return fontSize
}

// Default paints the standard neutral button: the plain push button.
func (button Button) Default(label string) ButtonResult { return button.paint(label, ButtonDefault) }

// Primary paints the emphasized action.
func (button Button) Primary(label string) ButtonResult { return button.paint(label, ButtonPrimary) }

// Secondary paints the quiet filled variant.
func (button Button) Secondary(label string) ButtonResult {
	return button.paint(label, ButtonSecondary)
}

// Danger paints the danger-tinted variant.
func (button Button) Danger(label string) ButtonResult { return button.paint(label, ButtonDanger) }

// Warning paints the warning-tinted variant.
func (button Button) Warning(label string) ButtonResult { return button.paint(label, ButtonWarning) }

// Success paints the success-tinted variant.
func (button Button) Success(label string) ButtonResult { return button.paint(label, ButtonSuccess) }

// Info paints the informational variant.
func (button Button) Info(label string) ButtonResult { return button.paint(label, ButtonInfo) }

// Ghost paints the borderless variant.
func (button Button) Ghost(label string) ButtonResult { return button.paint(label, ButtonGhost) }

// Link paints the link-colored button variant.
func (button Button) Link(label string) ButtonResult { return button.paint(label, ButtonLink) }

// Text draws the button as ordinary text: no fill, no rim, no shadow, and the
// variant's color as the ink. It is a modifier like Outline, not a variant, and
// it combines with the label method that paints.
func (button Button) Text() Button {
	button.text = true
	return button
}

// ButtonAction is one button of a ButtonRow. ID is the application's stable hit
// identity. The zero Variant is the neutral Default button; ask for Primary to
// emphasize the confirming action.
type ButtonAction struct {
	ID       gfx.ID
	Label    string
	Variant  ButtonVariant
	Disabled bool
	// Outline draws the variant on a rim, as components.Button.Outline does.
	Outline bool
	// Text draws the button as ordinary text, as components.Button.Text does.
	Text bool
}

// ButtonRow is a row of buttons against the right edge of an area: the footer
// of a card, a panel or a dialog.
type ButtonRow struct {
	canvas   *gfx.Canvas
	theme    gfx.Theme
	area     gfx.Rect
	size     ButtonSize
	sized    bool
	disabled bool
}

// BeginButtonRow declares a row of small buttons inside area. The buttons are
// vertically centered in it.
func BeginButtonRow(canvas *gfx.Canvas, theme gfx.Theme, area gfx.Rect) ButtonRow {
	return ButtonRow{canvas: canvas, theme: theme, area: area}
}

// Disabled keeps every button in the semantic tree while making them inert.
func (row ButtonRow) Disabled() ButtonRow {
	row.disabled = true
	return row
}

// Size picks the buttons' size instead of the small default, for a row that has
// to fit a bar shorter than a footer: XSmall is 24px at default density.
func (row ButtonRow) Size(size ButtonSize) ButtonRow {
	row.size, row.sized = size, true
	return row
}

func (row ButtonRow) button(id gfx.ID, bounds gfx.Rect) Button {
	button := BeginButton(row.canvas, row.theme, id, bounds)
	if row.sized {
		return button.Size(row.size)
	}
	return button.Small()
}

// Paint paints the buttons in the order given, so the last one sits at the
// corner. Each is as wide as its own label needs (the button's padding
// included) and neighbours are one item gap apart; when they cannot all fit
// they shrink together.
//
//	components.BeginButtonRow(canvas, theme, footer).Paint(
//		components.ButtonAction{ID: cancelID, Label: "Cancel", Variant: components.ButtonOutline},
//		components.ButtonAction{ID: saveID, Label: "Save"},
//	)
func (row ButtonRow) Paint(actions ...ButtonAction) {
	area := row.area
	if row.canvas == nil || len(actions) == 0 || area.Width <= 0 || area.Height <= 0 {
		return
	}
	gaps := row.theme.Metrics.GapItem * float32(len(actions)-1)
	fitted := func(action ButtonAction) float32 {
		return max(row.button(gfx.ID{}, area).SizeToFit(action.Label).BoundsWidth(), style.DialogButtonMinWidth)
	}
	var labels float32
	for _, action := range actions {
		labels += fitted(action)
	}
	scale := float32(1)
	if labels+gaps > area.Width {
		scale = max((area.Width-gaps)/labels, 0)
	}
	x := area.X + area.Width - (labels*scale + gaps)
	for _, action := range actions {
		width := fitted(action) * scale
		button := row.button(action.ID, gfx.Rect{X: x, Y: area.Y, Width: width})
		height, _, _, _ := button.geometry()
		button.bounds.Y = area.Y + (area.Height-height)/2
		if action.Disabled || row.disabled {
			button = button.Disabled()
		}
		button.outline = action.Outline
		button.text = action.Text
		button.paint(action.Label, action.Variant)
		x += width + row.theme.Metrics.GapItem
	}
}

func (button Button) paint(label string, variant ButtonVariant) ButtonResult {
	result := ButtonResult{canvas: button.canvas, id: button.id}
	if button.canvas == nil || button.bounds.Width <= 0 {
		return result
	}
	height, _, fontSize, iconOnly := button.geometry()
	button.bounds.Height = height
	if iconOnly {
		button.bounds.Width = height
	}
	look := buttonRecipe(&button.theme, variant, button.outline, gfx.State{
		Hovered: button.state.Hovered, Pressed: button.state.Pressed, FocusVisible: button.state.Focused,
		Invalid: button.state.Invalid, Disabled: button.disabled,
	})
	if button.recipe != nil {
		look = button.recipe(button.theme, variant, gfx.State{
			Hovered: button.state.Hovered, Pressed: button.state.Pressed, FocusVisible: button.state.Focused,
			Invalid: button.state.Invalid, Disabled: button.disabled,
		})
	}
	if button.text {
		look = TextButtonLook(button.theme, variant, look)
	}
	PaintButtonSurface(button.canvas, button.theme, button.bounds, look)
	area := button.bounds
	_, padding, _, _ := button.geometry()
	if !iconOnly && padding > 0 {
		content := gfx.Rect{X: area.X + padding, Y: area.Y, Width: max(area.Width-2*padding, 0), Height: area.Height}
		need := button.canvas.TextWidthWeight(label, fontSize, gfx.WeightMedium)
		if button.hasIcon() {
			need += buttonIconExtent(height)
			if label != "" {
				need += buttonIconGap
			}
		}
		if content.Width > 0 && need > content.Width {
			button.canvas.Clip(content)
			defer button.canvas.Unclip()
		}
	}
	hint := PaintButtonContent(button.canvas, area, ButtonContent{
		Label: label, Icon: button.icon, IconTransform: button.iconTransform,
		FontSize: fontSize, Weight: gfx.WeightMedium, Color: look.Foreground,
		Gap: buttonIconGap, Height: height, IconOnly: iconOnly, Underlined: look.Underlined,
	})
	if !button.id.IsZero() {
		button.canvas.HitWithOptions(button.id, button.bounds, label, gfx.HitOptions{
			Role: gfx.RoleButton, Disabled: button.disabled, Hint: hint, Invalid: button.state.Invalid,
		})
	}
	return result
}

func (button Button) geometry() (height, padding, fontSize float32, iconOnly bool) {
	height, padding, fontSize, iconOnly = style.ButtonGeometry(button.theme.Metrics, button.size)
	if button.height > 0 {
		height = button.height
	}
	if button.fontSize > 0 {
		fontSize = button.fontSize
	}
	if button.height <= 0 && !iconOnly {
		height = max(height, fontSize+7)
	}
	return height, padding, fontSize, iconOnly
}

// buttonStyle is what one variant looks like in one pointer state. Button and
// ButtonGroup both take their colors from buttonStyleFor, so the two cannot
// drift apart.
type buttonStyle struct {
	background, foreground, border gfx.Color
	// filled paints background; bordered paints a 1px border; underlined
	// underlines the label (a hovered link).
	filled, bordered, underlined bool
}

// paintBordered paints a shape with a 1px border. Canvas.RoundedBorder lays the
// border color down as a solid backing shape under the fill, so a translucent or
// empty fill would show it through the whole interior; both colors are flattened
// onto the page (the theme's Background) first, as the Input recipe does. A fill
// with no alpha therefore leaves the page showing.
func paintBordered(canvas *gfx.Canvas, theme gfx.Theme, bounds gfx.Rect, radius float32, border, fill gfx.Color) {
	paintBorderedWidth(canvas, theme, bounds, radius, 1, border, fill)
}

// paintBorderedWidth is paintBordered with a line width of its own.
func paintBorderedWidth(canvas *gfx.Canvas, theme gfx.Theme, bounds gfx.Rect, radius, width float32, border, fill gfx.Color) {
	if theme.Background.Alpha < 1 {
		canvas.Rounded(bounds, radius, fill)
		canvas.RoundedOutline(bounds, radius, width, border)
		return
	}
	canvas.RoundedBorder(bounds, radius, width, border.Over(theme.Background), fill.Over(theme.Background))
}

// isDark reports whether the theme is a dark appearance. Viva's Theme has no
// explicit mode, so every component that needs one asks the background.
func isDark(theme *gfx.Theme) bool { return theme.Background.Red < 0.5 }

// withAlpha is color at alpha, as a translucent color to be laid over whatever
// is behind it (shadcn's bg-destructive/10).
func withAlpha(color gfx.Color, alpha float32) gfx.Color {
	color.Alpha = alpha
	return color
}

// scaledAlpha is color with its own alpha multiplied by factor (bg-input/30).
func scaledAlpha(color gfx.Color, factor float32) gfx.Color {
	color.Alpha *= factor
	return color
}

// outlineBorder is the border of an outline button: border-border in a light
// theme, border-input in a dark one.
func outlineBorder(theme *gfx.Theme) gfx.Color {
	if isDark(theme) {
		return theme.Input
	}
	return theme.Border
}

// invalidRing is the ring around a control that fails validation:
// ring-destructive/20, /40 in a dark theme.
func invalidRing(theme *gfx.Theme) gfx.Color {
	if isDark(theme) {
		return withAlpha(theme.Danger, 0.40)
	}
	return withAlpha(theme.Danger, 0.20)
}

// invalidBorder is the border of an invalid control: border-destructive, /50 in a
// dark theme.
func invalidBorder(theme *gfx.Theme) gfx.Color {
	if isDark(theme) {
		return withAlpha(theme.Danger, 0.50)
	}
	return theme.Danger
}

// buttonRing is the ring and the border a focused or invalid button wears.
// Focus is ring-ring/50 around a ring-colored border; the destructive variant
// uses the danger color for both, as shadcn's does.
func buttonRing(theme *gfx.Theme, variant ButtonVariant, invalid bool) (ring, border gfx.Color) {
	switch {
	case invalid:
		return invalidRing(theme), invalidBorder(theme)
	case variant == ButtonDanger:
		return invalidRing(theme), withAlpha(theme.Danger, 0.40)
	}
	return scaledAlpha(theme.Ring, 0.50), theme.Ring
}

// buttonStyleFor is the Vega recipe of a variant: its colors at rest, under the
// pointer, and held down. Vega has no pressed state; a press goes one step past
// hover, because a desktop control needs the answer.
func buttonStyleFor(theme *gfx.Theme, variant ButtonVariant, outline, hovered, pressed bool) buttonStyle {
	dark := isDark(theme)
	style := buttonStyle{
		background: theme.Primary, foreground: theme.PrimaryForeground,
		border: outlineBorder(theme), filled: true,
	}
	switch variant {
	case ButtonPrimary:
		switch {
		case pressed:
			style.background.Alpha *= 0.70
		case hovered:
			style.background.Alpha *= 0.80
		}
	case ButtonSecondary:
		style.background = theme.Secondary
		style.foreground = theme.SecondaryForeground
		switch {
		case pressed:
			style.background = blend(theme.Secondary, theme.Foreground, 0.10)
		case hovered:
			style.background = blend(theme.Secondary, theme.Foreground, 0.05)
		}
	case ButtonDefault:
		style.foreground = theme.Foreground
		style.bordered = true
		if dark {
			style.background = scaledAlpha(theme.Input, 0.30)
			switch {
			case pressed:
				style.background = scaledAlpha(theme.Input, 0.70)
			case hovered:
				style.background = scaledAlpha(theme.Input, 0.50)
			}
		} else {
			style.background = theme.Background
			switch {
			case pressed:
				style.background = blend(theme.Muted, theme.Foreground, 0.05)
			case hovered:
				style.background = theme.Muted
			}
		}
	case ButtonDanger:
		tintSemanticButton(&style, theme.Danger, dark, hovered, pressed)
	case ButtonWarning:
		tintSemanticButton(&style, theme.WarningColor(), dark, hovered, pressed)
	case ButtonSuccess:
		tintSemanticButton(&style, theme.Success, dark, hovered, pressed)
	case ButtonInfo:
		tintSemanticButton(&style, theme.InfoColor(), dark, hovered, pressed)
	case ButtonGhost:
		style.foreground = theme.Foreground
		style.filled = pressed || hovered
		switch {
		case dark && pressed:
			style.background = scaledAlpha(theme.Muted, 0.80)
		case dark:
			style.background = scaledAlpha(theme.Muted, 0.50)
		case pressed:
			style.background = blend(theme.Muted, theme.Foreground, 0.05)
		default:
			style.background = theme.Muted
		}
	case ButtonLink:
		style.foreground = theme.Primary
		style.filled = false
		style.bordered = false
		style.underlined = hovered || pressed
	}
	if outline && variant != ButtonDefault {
		applyOutlineButton(theme, &style, variant, hovered, pressed)
	}
	return style
}

// applyOutlineButton turns a filled variant into its outlined form.
func applyOutlineButton(theme *gfx.Theme, style *buttonStyle, variant ButtonVariant, hovered, pressed bool) {
	accent := theme.Foreground
	switch variant {
	case ButtonPrimary:
		accent = theme.Primary
	case ButtonDanger:
		accent = theme.Danger
	case ButtonWarning:
		accent = theme.WarningColor()
	case ButtonSuccess:
		accent = theme.Success
	case ButtonInfo:
		accent = theme.InfoColor()
	}
	style.foreground = accent
	style.background = theme.Background
	style.border = accent
	style.filled = true
	style.bordered = true
	switch {
	case pressed:
		style.background = tinted(accent, 0.18, theme.Background)
	case hovered:
		style.background = tinted(accent, 0.10, theme.Background)
	}
}

// tintSemanticButton paints a semantic variant as a quiet tint of its color.
func tintSemanticButton(style *buttonStyle, color gfx.Color, dark, hovered, pressed bool) {
	rest, over, held := float32(0.10), float32(0.20), float32(0.30)
	if dark {
		rest, over, held = 0.20, 0.30, 0.40
	}
	style.foreground = color
	style.background = withAlpha(color, rest)
	switch {
	case pressed:
		style.background = withAlpha(color, held)
	case hovered:
		style.background = withAlpha(color, over)
	}
}

// ButtonContent is what a button holds when it paints its own content: a leading icon, a
// label, or an icon alone. The button's surface is not part of it; whoever painted the
// surface paints this inside the area the button leaves for its content.
type ButtonContent struct {
	Label string
	// Icon is the leading icon; an icon with no commands or layers is none. IconTransform
	// moves it inside its square without moving the square.
	Icon          gfx.Icon
	IconTransform gfx.IconTransform
	// FontSize, Weight and Color style the label, and the icon takes Color.
	FontSize float32
	Weight   float32
	Color    gfx.Color
	// Gap is the room between the icon and the label.
	Gap float32
	// Height is the height of the button the content is in, which the icon's square follows.
	Height float32
	// IconOnly says the button holds the icon alone: the label is then its accessible hint.
	IconOnly bool
	// Underlined underlines the label, as a hovered link is.
	Underlined bool
	// Start puts the content at the start of the area, the icon and label together,
	// instead of centering it.
	Start bool
	// PaintLoading, when set, paints the loading indicator in the place of the icon (or
	// before the label when there is none), at Phase and in Color, with Theme. The
	// button does not know what the indicator looks like: a page gives the one of
	// package components' Spinner, so the recipe does not depend on its file.
	PaintLoading ButtonLoadingPainter
	Phase        float32
	Theme        *gfx.Theme
}

// ButtonLoadingPainter paints a button's loading indicator in bounds. Give it a
// function, not a closure made in each paint, which would allocate.
type ButtonLoadingPainter func(canvas *gfx.Canvas, theme *gfx.Theme, bounds gfx.Rect, color gfx.Color, turns float32)

// PaintButtonSurface paints a button's surface in bounds: its shadow, its focus
// ring, its fill and its border, for a look the caller resolved itself with
// ButtonRecipe or with a recipe of its own. It is the surface half of the paint
// BeginButton does, so a control that draws content of its own on a button's
// surface paints the same surface as a declared button; PaintButtonContent is
// the content half.
//
// The focus ring is a halo that reaches RingWidth beyond bounds. Under an opaque
// fill only the part outside the bounds can be seen, so the whole halo is painted
// with the fill over it; a button that paints no opaque fill (ghost or link, or
// one that is disabled) gets the halo as a line, since nothing would cover the
// middle of the disc.
func PaintButtonSurface(canvas *gfx.Canvas, theme gfx.Theme, bounds gfx.Rect, look ButtonLook) {
	if canvas == nil || bounds.Width <= 0 || bounds.Height <= 0 {
		return
	}
	radius := look.Radius
	if look.Shadow != gfx.ShadowNone {
		canvas.Elevate(bounds, radius, look.Shadow) // shadow-xs
	}
	if look.RingWidth > 0 {
		halo := expand(bounds, look.RingWidth)
		switch {
		case look.RingOutline:
			canvas.RoundedOutline(halo, look.RingRadius, 2, look.Ring)
		case look.Filled && look.Background.Alpha >= 1:
			canvas.Rounded(halo, look.RingRadius, look.Ring)
		default:
			canvas.RoundedOutline(halo, look.RingRadius, look.RingWidth, look.Ring)
		}
	}
	switch {
	case look.Bordered && look.Filled:
		paintBordered(canvas, theme, bounds, radius, look.Border, look.Background)
	case look.Filled:
		canvas.Rounded(bounds, radius, look.Background)
	}
}

// PaintButtonContent paints a button's icon and label centered in area and returns the
// hint an icon-only button gives assistive technology, which is its label. It is the
// content half of the paint the Button does: the same placement, the same shrinking of
// the icon when the area is too narrow for it.
func PaintButtonContent(canvas *gfx.Canvas, area gfx.Rect, content ButtonContent) (hint string) {
	if canvas == nil || area.Width <= 0 {
		return ""
	}
	look := buttonStyle{foreground: content.Color, underlined: content.Underlined}
	label := content.Label
	loading := content.PaintLoading != nil
	if !content.Icon.HasContent() && !loading {
		paintButtonLabel(canvas, label, area, content.FontSize, content.Weight, look, content.Start)
		return ""
	}
	size := min(buttonIconExtent(content.Height), area.Width)
	width := size
	if !content.IconOnly && label != "" {
		width = min(area.Width, width+content.Gap+canvas.TextWidthWeight(label, content.FontSize, content.Weight))
	}
	x := area.X + (area.Width-width)/2
	if content.Start {
		x = area.X
	}
	if size > 0 && loading {
		content.PaintLoading(canvas, content.Theme, gfx.Rect{X: x, Y: area.Y + (area.Height-size)/2, Width: size, Height: size}, content.Color, content.Phase)
	} else if size > 0 {
		canvas.DrawIconTransformed(
			content.Icon,
			gfx.Rect{X: x, Y: area.Y + (area.Height-size)/2, Width: size, Height: size},
			content.Color,
			content.IconTransform,
		)
	}
	if content.IconOnly {
		return label
	}
	if label != "" {
		text := gfx.Rect{X: x + size + content.Gap, Y: area.Y, Width: max(0, width-size-content.Gap), Height: area.Height}
		paintButtonLabel(canvas, label, text, content.FontSize, content.Weight, look, content.Start)
	}
	return ""
}

// paintButtonLabel places a button's label, centered or, for start, at the start of
// bounds, and underlines it for a hovered link.
func paintButtonLabel(canvas *gfx.Canvas, label string, bounds gfx.Rect, fontSize, weight float32, style buttonStyle, start bool) {
	text := gfx.TextStyle{Size: fontSize, Weight: weight, Color: style.foreground}
	if start {
		canvas.Label(label, bounds, text)
	} else {
		canvas.LabelCenter(label, bounds, text)
	}
	if !style.underlined {
		return
	}
	width := min(canvas.TextWidthWeight(label, fontSize, weight), bounds.Width)
	x := bounds.X + (bounds.Width-width)/2
	if start {
		x = bounds.X
		if gfx.TextDirectionOf(label) == gfx.DirectionRTL {
			x = bounds.X + bounds.Width - width
		}
	}
	canvas.Fill(gfx.Rect{X: x, Y: bounds.Y + bounds.Height/2 + fontSize*0.6, Width: width, Height: 1}, style.foreground)
}

func blend(color, overlay gfx.Color, amount float32) gfx.Color {
	if amount < 0 {
		amount = 0
	}
	if amount > 1 {
		amount = 1
	}
	return gfx.Color{
		Red:   color.Red + (overlay.Red-color.Red)*amount,
		Green: color.Green + (overlay.Green-color.Green)*amount,
		Blue:  color.Blue + (overlay.Blue-color.Blue)*amount,
		Alpha: color.Alpha,
	}
}

func expand(bounds gfx.Rect, amount float32) gfx.Rect {
	return gfx.Rect{
		X: bounds.X - amount, Y: bounds.Y - amount,
		Width: bounds.Width + amount*2, Height: bounds.Height + amount*2,
	}
}

// tinted is color laid over base at alpha, as an opaque color.
func tinted(color gfx.Color, alpha float32, base gfx.Color) gfx.Color {
	color.Alpha = alpha
	return color.Over(base)
}

// ButtonLook is the look of a button of one variant in one state.

// ButtonRecipe resolves the look of a button. Hovered and Pressed of state are read only
// when the button is not Disabled; FocusVisible and Invalid add the halo and take the
// border over, and Disabled dims the surface, the label and the line.
func ButtonRecipe(theme gfx.Theme, variant ButtonVariant, state gfx.State) ButtonLook {
	return buttonRecipe(&theme, variant, false, state)
}

// ButtonRecipeOutlined is ButtonRecipe for a button whose outline modifier is
// set: the variant's color on a rim, with the background through it.
func ButtonRecipeOutlined(theme gfx.Theme, variant ButtonVariant, state gfx.State) ButtonLook {
	return buttonRecipe(&theme, variant, true, state)
}

// TextButtonLook turns a resolved look into the button's text form: no fill, no
// rim, no shadow, and the variant's accent as the ink (the primary color for
// Primary, the danger color for Danger, the body ink for the neutral ones). It
// is what the Text modifier paints.
func TextButtonLook(theme gfx.Theme, variant ButtonVariant, look ButtonLook) ButtonLook {
	look.Filled = false
	look.Bordered = false
	look.Shadow = 0
	look.Background = gfx.Color{}
	look.Underlined = false
	look.Foreground = textButtonInk(&theme, variant)
	return look
}

// textButtonInk is the color a text button writes in: the variant's accent, or
// the body ink when the variant has none of its own.
func textButtonInk(theme *gfx.Theme, variant ButtonVariant) gfx.Color {
	switch variant {
	case ButtonPrimary:
		return theme.Primary
	case ButtonDanger:
		return theme.Danger
	case ButtonWarning:
		return theme.WarningColor()
	case ButtonSuccess:
		return theme.Success
	case ButtonInfo:
		return theme.InfoColor()
	}
	return theme.Foreground
}

// buttonRecipe is the recipe for a theme that is not to be copied: the controls paint every frame,
// and a Theme is large.
func buttonRecipe(theme *gfx.Theme, variant ButtonVariant, outline bool, state gfx.State) ButtonLook {
	enabled := !state.Disabled
	style := buttonStyleFor(theme, variant, outline, enabled && state.Hovered, enabled && state.Pressed)
	look := ButtonLook{
		Background: style.background, Foreground: style.foreground, Border: style.border,
		Filled: style.filled, Bordered: style.bordered, Underlined: style.underlined,
		Radius: theme.Metrics.RadiusControl,
	}
	if state.FocusVisible || state.Invalid {
		ring, border := buttonRing(theme, variant, state.Invalid)
		focus := theme.Metrics.FocusRing()
		look.Ring, look.RingWidth, look.RingRadius = ring, focus, look.Radius+focus
		look.RingOutline = theme.Background.Alpha < 1
		look.Border, look.Bordered = border, true
	}
	if state.Disabled {
		look.Background.Alpha *= 0.50
		look.Foreground.Alpha *= 0.50
		look.Border.Alpha *= 0.50
	}
	return look
}
