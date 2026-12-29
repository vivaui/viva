package ui

import (
	"github.com/vivaui/viva/base"
	"time"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/style"
)

// checkboxSurfaceRect is the box a Checkbox paints inside its element: beside
// its caption at the element's start, centered in the element when it has none.
// An explicit pixel Size sizes the box itself; a non-square box is allowed and
// its mark is drawn for the shorter side.
func checkboxSurfaceRect(f *Frame, n *Node) Rect {
	side := components.CheckboxExtent(f.Palette)
	width, height := side, side
	if d := n.Size[AxisX]; d.Kind == DimPx {
		width = d.Value
	}
	if d := n.Size[AxisY]; d.Kind == DimPx {
		height = d.Value
	}
	r := n.Rect
	x := r.X + (r.Width-width)/2
	if n.Text != "" {
		x = r.X
	}
	return Rect{X: x, Y: r.Y + (r.Height-height)/2, Width: width, Height: height}
}

// switchSurfaceRect is the track a Switch paints inside its element; an explicit
// Width or Height sizes the track, as it does every other control's surface.
func switchSurfaceRect(f *Frame, n *Node) Rect {
	width, height := switchTrackExtent(f, n)
	r := n.Rect
	// An explicit pixel size, and a Fill or Percent size the layout resolved,
	// both size the track. A track stretched across a row keeps its caption, so
	// the caption's width and the gap after it come out of the element's width.
	stretched := func(d Dimension) bool { return d.Kind == DimFill || d.Kind == DimPercent }
	if d := n.Size[AxisX]; d.Kind == DimPx {
		width = d.Value
	} else if stretched(d) {
		width = max(r.Width-captionWidth(f, n)-base.CaptionGap, 0)
	}
	if d := n.Size[AxisY]; d.Kind == DimPx {
		height = d.Value
	} else if stretched(d) {
		height = r.Height
	}
	x := r.X + (r.Width-width)/2
	if n.Text != "" {
		x = r.X
	}
	return Rect{X: x, Y: r.Y + (r.Height-height)/2, Width: width, Height: height}
}

// switchTrackExtent is the size of a Switch's track: its kind's, widened for the text of the
// state it is in.
func switchTrackExtent(f *Frame, n *Node) (width, height float32) {
	extra := &f.Exts[n.Ext]
	text := extra.GetSwitchTexts()[1]
	if n.Flags&FlagChecked != 0 {
		text = extra.GetSwitchTexts()[0]
	}
	return components.SwitchTrackExtent(f.Surface, f.Palette, n.Flags&FlagSmall != 0, extra.GetSwitchKind(), text)
}

// captionWidth is the width a Switch's caption takes at the element's text
// style, the same measurement measureSwitchNode adds to the element.
func captionWidth(f *Frame, n *Node) float32 {
	if n.Text == "" {
		return 0
	}
	weight := gfx.WeightMedium
	if n.WeightSet || n.Weight != 0 {
		weight = n.Weight
	}
	return f.Surface.TextWidthWeight(n.Text, f.CaptionSize(n), weight)
}

// controlSurfaceRect is where a themed control's own surface paints when it is
// smaller than the element: a Checkbox's box, a Switch's track.
func controlSurfaceRect(f *Frame, n *Node) Rect {
	switch n.Kind {
	case KindCheckbox:
		return checkboxSurfaceRect(f, n)
	case KindSwitch:
		return switchSurfaceRect(f, n)
	}
	return n.Rect
}

// frameCheckboxLook is the look a Checkbox's box is dressed with: the page's
// Styles.Checkbox when it set one, else the theme's.
func frameCheckboxLook(f *Frame, n *Node, Palette *Theme, state gfx.State) style.CheckboxLook {
	if f.GetStyles() != nil && f.GetStyles().Checkbox != nil {
		return f.GetStyles().Checkbox(*Palette, state)
	}
	return components.CheckboxRecipe(*Palette, state)
}

// frameSwitchLook is the look a Switch's track and thumb are dressed with: the
// page's Styles.Switch when it set one, else the theme's.
func frameSwitchLook(f *Frame, n *Node, Palette *Theme, state gfx.State, progress float32) style.SwitchLook {
	if f.GetStyles() != nil && f.GetStyles().Switch != nil {
		return f.GetStyles().Switch(*Palette, state, progress)
	}
	return components.SwitchRecipe(*Palette, state, progress)
}

func paintCheckbox(f *Frame, n *Node) {
	bounds := checkboxSurfaceRect(f, n)
	if n.Flags&FlagThemed != 0 {
		// The engine has already resolved the current state and painted the
		// surface. Reusing that look also avoids running a second recipe.
		label := n.Label
		if label == "" {
			label = "checkbox"
		}
		var target Rect
		if f.Exts[n.Ext].GetHitExact() {
			target = n.Rect
		}
		if bounds.Width <= 0 || bounds.Height <= 0 {
			bounds.Width = components.CheckboxExtent(f.Palette)
			bounds.Height = bounds.Width
		}
		state := gfx.State{Checked: n.Flags&FlagChecked != 0, Mixed: n.Flags&FlagMixed != 0, Invalid: n.Flags&FlagInvalid != 0, Disabled: f.Disabled(n)}
		components.PaintCheckboxContent(f.Surface, &f.Palette, n.ID, bounds, target, label, state, f.GetCheckboxLook().Mark)
		return
	}
	v := base.ViewOf(f, n)
	if v.Text != "" {
		f.PaintCaptionView(v, bounds)
	}
	checkbox := components.BeginCheckbox(f.Surface, f.Palette, v.ID, bounds, v.Flags&FlagChecked != 0)
	if v.Exact {
		checkbox = checkbox.HitBounds(v.Rect)
	}
	if n.Size[AxisX].Kind != DimAuto || n.Size[AxisY].Kind != DimAuto {
		checkbox = checkbox.ExplicitBounds()
	}
	if v.Flags&FlagMixed != 0 {
		checkbox = checkbox.Indeterminate()
	}
	if v.Flags&FlagInvalid != 0 {
		checkbox = checkbox.Invalid()
	}
	if f.GetStyles() != nil && f.GetStyles().Checkbox != nil {
		checkbox = checkbox.Recipe(f.GetStyles().Checkbox)
	}
	if v.Label != "" {
		checkbox = checkbox.Label(v.Label)
	}
	if v.Disabled {
		checkbox = checkbox.Disabled()
	}
	checkbox.Paint()
}

func paintSwitch(f *Frame, v ControlView, n *Node) {
	canvas := f.Surface
	bounds := switchSurfaceRect(f, n)
	themed := v.Flags&FlagThemed != 0
	if v.Text != "" && !themed {
		f.PaintCaptionView(v, bounds)
	}
	control := components.BeginSwitch(canvas, f.Palette, v.ID, bounds, v.Flags&FlagChecked != 0).
		Type(v.SwitchKind).Text(v.SwitchTexts[0], v.SwitchTexts[1]).Icons(v.SwitchIcons[0], v.SwitchIcons[1])
	if v.Exact {
		control = control.HitBounds(v.Rect)
	}
	if v.HasHit {
		control = control.Cursor(v.Hit.Cursor)
	}
	if themed {
		control = control.UnpaintedSurface().ThumbColor(f.GetSwitchLook().Thumb)
	}
	if recipe := v.SwitchRecipe; recipe != nil {
		control = control.Recipe(recipe)
	} else if f.GetStyles() != nil && f.GetStyles().Switch != nil {
		control = control.Recipe(f.GetStyles().Switch)
	}
	if v.Flags&FlagSmall != 0 {
		control = control.Small()
	}
	if v.Flags&FlagInvalid != 0 {
		control = control.Invalid()
	}
	if v.Label != "" {
		control = control.Label(v.Label)
	}
	disabled := v.Disabled
	if themed {
		disabled = f.Disabled(n)
	}
	if disabled {
		control = control.Disabled()
	}
	if n.Loading {
		control = control.Loading()
	}
	control.Paint()
}

func paintInputGroup(f *Frame, v ControlView) {
	components.PaintInputGroup(f.Surface, f.Palette, v.Rect, base.WidgetsOf(f).GetGroups()[v.Aux])
}

func paintSegmented(f *Frame, v ControlView) {
	choice := base.WidgetsOf(f).GetSegmented()[v.Aux]
	control := components.BeginSegmentedControl(f.Surface, f.Palette, v.Rect, choice.GetOptions(), choice.GetSelected()).Style(choice.Style)
	if v.Flags&FlagDisabled != 0 {
		control = control.Disabled()
	}
	control.Paint()
}

// measureButtonNode sizes a button that paints its own label and icon.
func measureButtonNode(f *Frame, n *Node) { n.Pref = measureButton(f, n) }

// measureBadgeNode gives a badge its chip's height and its label's width inside
// the element's Pad, which the recipe set to the chip's padding unless the
// caller said otherwise. An explicit Height or FontSize replaces the size's.
func measureBadgeNode(f *Frame, n *Node) {
	height, _, _, fontSize := style.BadgeGeometry(f.Palette.Metrics)
	if n.FontSize > 0 {
		fontSize = n.FontSize
	}
	if d := n.Size[AxisY]; d.Kind == DimPx {
		height = d.Value
	}
	weight := gfx.WeightMedium
	if n.WeightSet || n.Weight != 0 {
		weight = n.Weight
	}
	label := n.Text
	if label == "" {
		label = n.Label
	}
	width := n.PadX() + f.Surface.TextWidthWeight(label, fontSize, weight)
	leading := fontSize + 7
	if n.LineH > 0 {
		leading = n.LineH
	}
	height = max(height, leading+n.PadY())
	n.Pref = [2]float32{width, height}
}

// measurePaginationNode gives a Pagination the extent its items want.
func measurePaginationNode(f *Frame, n *Node) {
	w, h := components.PaginationExtent(f.Surface, f.Palette, f.PaginationItems(n))
	n.Pref = [2]float32{w, h}
}

// measureSplitButtonNode gives a SplitButton its label's width and its trigger.
func measureSplitButtonNode(f *Frame, n *Node) {
	button := components.BeginButton(f.Surface, f.Palette, gfx.ID{}, Rect{}).Size(n.ButtonSize).SizeToFit(n.Label)
	trigger := base.WidgetsOf(f).GetSplitButtons()[n.Aux].GetTriggerWidth()
	if trigger <= 0 {
		trigger = SplitButtonTrigger
	}
	n.Pref = [2]float32{button.BoundsWidth() + trigger, button.BoundsHeight()}
}

func measureCheckboxNode(f *Frame, n *Node) {
	w, h := components.CheckboxHitExtent(f.Palette)
	n.Pref = [2]float32{w, h}
	if n.Text != "" {
		weight := gfx.WeightMedium
		if n.WeightSet || n.Weight != 0 {
			weight = n.Weight
		}
		n.Pref[AxisX] = components.CheckboxExtent(f.Palette) + CaptionGap + f.Surface.TextWidthWeight(n.Text, f.CaptionSize(n), weight)
	}
}

func measureSwitchNode(f *Frame, n *Node) {
	control, trackHeight := switchTrackExtent(f, n)
	n.Pref = [2]float32{control + 24, trackHeight + 16}
	if n.Text != "" {
		weight := gfx.WeightMedium
		if n.WeightSet || n.Weight != 0 {
			weight = n.Weight
		}
		n.Pref[AxisX] = control + CaptionGap + f.Surface.TextWidthWeight(n.Text, f.CaptionSize(n), weight)
	}
}

// measureToggleNode gives a toggle its size's height (or the caller's) and its
// label's width inside the element's Pad; the recipe's MinS keeps it at least
// as wide as it is tall.
func measureToggleNode(f *Frame, n *Node) {
	height, _, fontSize := style.ToggleGeometry(f.Palette.Metrics, n.ButtonSize)
	if n.FontSize > 0 {
		fontSize = n.FontSize
	}
	if d := n.Size[AxisY]; d.Kind == DimPx {
		height = d.Value
	}
	weight := gfx.WeightMedium
	if n.WeightSet || n.Weight != 0 {
		weight = n.Weight
	}
	label := n.Text
	if label == "" {
		label = n.Label
	}
	width := n.PadX() + f.Surface.TextWidthWeight(label, fontSize, weight)
	leading := fontSize + 7
	if n.LineH > 0 {
		leading = n.LineH
	}
	height = max(height, leading+n.PadY())
	n.Pref = [2]float32{width, height}
}

func measureSegmentedNode(f *Frame, n *Node) {
	options := base.WidgetsOf(f).GetSegmented()[n.Aux].GetOptions()
	width := components.SegmentedControlWidth(f.Surface, f.Palette, options)
	n.Pref = [2]float32{width, f.Palette.Metrics.ControlHeight}
}

func measureInputNode(f *Frame, n *Node) {
	n.Pref = [2]float32{n.PadX(), f.InputLine(n) + n.PadY()}
	if n.Flags&FlagThemed != 0 {
		// A themed field is a control tall, or taller when its text needs more
		// room (a larger FontSize); it has no width of its own, it fills its row.
		height := max(f.Palette.Metrics.ControlHeight, f.InputLine(n)+n.PadY())
		n.Pref = [2]float32{0, height}
	}
}

func measureInputGroupNode(f *Frame, n *Node) {
	n.Pref = [2]float32{0, f.Palette.Metrics.ControlHeight}
	if base.WidgetsOf(f).GetGroups()[n.Aux].Multiline {
		n.Pref[AxisY] = 64
	}
}

func measureTextareaNode(f *Frame, n *Node) {
	snapshot := &base.WidgetsOf(f).GetTextareas()[n.Aux]
	textSize := snapshot.TextSize
	if textSize <= 0 {
		textSize = f.Palette.Metrics.FontSizeM
	}
	if n.FontSize > 0 {
		textSize = n.FontSize
	}
	line := textSize + 7
	if n.LineH > 0 {
		line = n.LineH
	}
	n.Pref = [2]float32{n.PadX(), line + n.PadY()}
	insets := snapshot.InsetTop + snapshot.BottomInset(f.Palette)
	if n.Flags&FlagThemed != 0 {
		n.Pref = [2]float32{0, line + n.PadY() + insets}
		if n.MaxLines == 0 {
			return
		}
	}
	if n.MaxLines > 0 {
		// AutoGrow: the rows measured by the same layout the paint will use,
		// capped at n.MaxLines rows. The control's minimum height (the theme's
		// 64 pixels unless the element asked for its own MinHeight) is applied by
		// the layout clamp, not here, so a compact composer can be shorter.
		// The width is the one the last layout gave the box, which the first
		// paint records and then asks for before it is shown.
		if layout := snapshot.Layout; layout != nil {
			if width := layout.BoxWidth(); width > 0 {
				maxRows := int(n.MaxLines)
				weight := snapshot.TextWeight
				if n.WeightSet || n.Weight != 0 {
					weight = n.Weight
				}
				style := gfx.TextStyle{Size: textSize, Weight: weight}
				inset := n.PadX()
				if n.Flags&(FlagThemed|FlagSetPad) == FlagThemed {
					var theme gfx.Theme
					inset = 2 * f.RecipeTheme(n, &theme).Metrics.TextInsetX()
				}
				if n.Flags&FlagMono != 0 || snapshot.Mono {
					style.Mono = true
					style.MonoFace = snapshot.MonoFace
					if n.Flags&FlagMono != 0 {
						style.MonoFace = n.Face
					}
				}
				width = max(0, width-inset-snapshot.InsetRight)
				if style.Mono {
					layout.Conceal(snapshot.Secure)
				}
				rows := layout.RowCountUpToStyle(f.Surface, snapshot.LayoutText(), style, width, snapshot.NoWrap, maxRows)
				height := float32(rows)*line + 2*base.TextareaPadY
				maxHeight := float32(maxRows)*line + 2*base.TextareaPadY
				n.Pref[AxisY] = min(height, maxHeight)
			}
		}
	}
}

// measureWidgetNode gives a Table, Tabs or Select the size its widget wants.
func measureWidgetNode(f *Frame, n *Node) { f.MeasureWidget(n) }

func measureProgressNode(f *Frame, n *Node) {
	n.Pref = [2]float32{ProgressWidth, ProgressHeight}
	if n.Text != "" && !n.Circle {
		n.Pref[AxisY] = f.Palette.Metrics.FontSizeS + 8
	}
	if n.Circle {
		n.Pref = [2]float32{ProgressRing, ProgressRing}
	}
}

func measureSpinnerNode(f *Frame, n *Node) { n.Pref = [2]float32{16, 16} }

func measureSplitterNode(f *Frame, n *Node) { f.MeasureSplitter(n) }

func measureSliderNode(f *Frame, n *Node) { f.MeasureSlider(n) }

// buttonWeight is the weight of a button's label: the one the element asks for, or the
// medium weight the control has.
func buttonWeight(n *Node) float32 {
	if n.WeightSet || n.Weight != 0 {
		return n.Weight
	}
	return gfx.WeightMedium
}

// measureButton is the size a button that paints its own label and icon is laid out at:
// its size's height, and its content's width inside the element's Pad (which is the
// recipe's, the size's padding, unless the caller set it). A Height of the element's
// is the button's height, and an icon alone is as wide as it is tall. Padded down the
// side by the caller, it grows to hold its label and the padding.
func measureButton(f *Frame, n *Node) [2]float32 {
	height, _, fontSize, _ := style.ButtonGeometry(f.Palette.Metrics, n.ButtonSize)
	if n.FontSize > 0 {
		fontSize = n.FontSize
	}
	if d := n.Size[AxisY]; d.Kind == DimPx {
		height = d.Value
	}
	if n.ButtonSize >= components.ButtonSizeIcon {
		return [2]float32{height, height} // an icon button is as wide as it is tall
	}
	width := n.PadX() + f.Surface.TextWidthWeight(n.Label, fontSize, buttonWeight(n))
	if icon := f.Exts[n.Ext].GetIcon(); icon.HasContent() || n.Loading {
		width += style.ButtonIconExtent(height)
		if n.Label != "" {
			width += n.Gap
		}
	}
	leading := fontSize + 7
	if n.LineH > 0 {
		leading = n.LineH
	}
	height = max(height, leading+n.PadY())
	return [2]float32{width, height}
}

// buttonContentArea is the room a button's content is centered in: the height inside its
// Pad and Border, and across, the widest span centered where the content is, which is
// the whole button when it is padded the same on both sides. The padding is not taken out
// of a label's width, so a label wider than a narrow button still centers on it.
func buttonContentArea(f *Frame, n *Node) Rect {
	content := f.ContentRect(n)
	center := content.X + content.Width/2
	half := min(center-n.Rect.X, n.Rect.X+n.Rect.Width-center)
	return Rect{X: center - half, Y: content.Y, Width: 2 * half, Height: content.Height}
}

// paintButton paints the content of a button that paints its own: its icon and its label,
// in the room its Pad and Border leave. The surface is the element's, dressed by the
// button's recipe before this runs, and the label takes the color the recipe gives it in
// the state the button is in unless the element has one of its own. Content the caller
// makes wider than the room inside the padding is cut at the content edge.
func paintButton(f *Frame, n *Node) {
	if n.Flags&FlagChildren != 0 {
		return
	}
	extra := &f.Exts[n.Ext]
	_, _, fontSize, iconOnly := style.ButtonGeometry(f.Palette.Metrics, n.ButtonSize)
	if n.FontSize > 0 {
		fontSize = n.FontSize
	}
	area := buttonContentArea(f, n)
	room := f.ContentRect(n)
	if n.TextStart {
		// Started at one edge, the content is placed in the room itself: an area centered
		// on the middle of unequal padding would move it off the edge it starts at.
		area = room
	}
	need := f.Surface.TextWidthWeight(n.Label, fontSize, buttonWeight(n))
	if icon := extra.GetIcon(); icon.HasContent() || n.Loading {
		need += style.ButtonIconExtent(n.Rect.Height)
		if n.Label != "" {
			need += n.Gap
		}
	}
	if room.Width > 0 && need > room.Width {
		f.Surface.Clip(room)
		defer f.Surface.Unclip()
	}
	components.PaintButtonContent(f.Surface, area, components.ButtonContent{
		Label: n.Label, Icon: extra.GetIcon(), IconTransform: extra.GetIconTransform(),
		FontSize: fontSize, Weight: buttonWeight(n), Color: n.Color, Gap: n.Gap, Height: n.Rect.Height,
		IconOnly: iconOnly, Underlined: f.GetButtonLook().Underlined, Start: n.TextStart,
		PaintLoading: buttonLoading(n), Phase: buttonSpinnerPhase(f, n), Theme: &f.Palette,
	})
}

// buttonSpinnerPhase is the frame of the indicator of a busy button: it turns while the
// button is on screen and holds still when the system asks for reduced motion.
func buttonSpinnerPhase(f *Frame, n *Node) float32 {
	if !n.Loading || f.Surface.ReduceMotion() {
		return 0
	}
	if f.Visible(n) {
		f.Surface.RequestFrameIn(buttonSpinnerStep)
	}
	// The fraction of one turn, not one of eight frames: the indicator rotates
	// continuously, as the reference framework's does.
	turns := f.Surface.Now() % buttonSpinnerCycle
	return float32(turns) / float32(buttonSpinnerCycle)
}

const (
	buttonSpinnerStep  = 16 * time.Millisecond
	buttonSpinnerCycle = 800 * time.Millisecond
)

// buttonLoading is the painter of a busy button's indicator, nil for an idle one.
func buttonLoading(n *Node) components.ButtonLoadingPainter {
	if !n.Loading {
		return nil
	}
	return paintButtonSpinner
}

// paintButtonSpinner is the Spinner of package components, in the color of the button's
// label.
func paintButtonSpinner(canvas *gfx.Canvas, theme *gfx.Theme, bounds gfx.Rect, color gfx.Color, turns float32) {
	spinner := *theme
	spinner.Foreground = color
	components.PaintSpinnerAt(canvas, spinner, bounds, turns)
}

func paintInput(f *Frame, n *Node) {
	// What the element says of its text (FontSize, Weight, Color) is the field's text style,
	// over the snapshot's own: the one value the glyphs, the caret and the platform follow.
	// What it says of its alignment is the same, but a field is start-aligned unless it says
	// otherwise, so the snapshot's own declaration is left alone only by an alignment it
	// declares. What the snapshot leaves at AlignLeft the element's TextEnd() takes.
	snapshot := base.WidgetsOf(f).GetInputs()[n.Aux]
	// Disabled and read-only are the declaration's as well as the field's: Disabled
	// comes from the Box, so a condition written after the field is still obeyed.
	if n.Flags&FlagDisabled != 0 {
		snapshot.Disabled = true
	}
	if snapshot.Disabled || snapshot.ReadOnly {
		snapshot.ShowCaret = false
	}
	if n.TextEnd {
		if snapshot.Alignment == gfx.AlignLeft || snapshot.Alignment == gfx.AlignStart {
			snapshot.Alignment = gfx.AlignEnd
		}
	}
	if n.FontSize > 0 {
		snapshot.Text.Size = n.FontSize
	}
	if n.Weight > 0 {
		snapshot.Text.Weight = n.Weight
	}
	if n.Flags&FlagHasColor != 0 {
		snapshot.Text.Color = n.Color
	}
	if n.Ext != 0 {
		if color, set := f.Exts[n.Ext].GetPlaceholderColor(); set {
			snapshot.PlaceholderColor = color
		}
	}
	if n.Flags&FlagMono != 0 {
		snapshot.Text.Mono, snapshot.Text.MonoFace = true, n.Face
	}
	if a := f.Exts[n.Ext].GetAddons(); a != 0 {
		f.PaintAddonsFn(f, n, snapshot, &f.GetAddons()[a-1])
		return
	}
	components.PaintInputContent(f.Surface, f.Palette, n.Rect, f.ContentRect(n), snapshot)
}

// paintTextarea paints the rows of a Textarea or TextareaBase inside the element's Pad and
// Border, as paintInput does for a line.
func paintTextarea(f *Frame, n *Node) {
	snapshot := base.WidgetsOf(f).GetTextareas()[n.Aux]
	if n.Flags&FlagDisabled != 0 {
		snapshot.Disabled = true
	}
	if snapshot.Disabled || snapshot.ReadOnly {
		snapshot.ShowCaret = false
	}
	if n.FontSize > 0 {
		snapshot.TextSize = n.FontSize
	}
	if n.WeightSet || n.Weight != 0 {
		snapshot.TextWeight = n.Weight
	}
	if n.LineH > 0 {
		snapshot.LineHeight = n.LineH
	}
	if n.Ext != 0 {
		if color, set := f.Exts[n.Ext].GetPlaceholderColor(); set {
			snapshot.PlaceholderColor = color
		}
	}
	if n.Flags&FlagMono != 0 {
		snapshot.Mono, snapshot.MonoFace = true, n.Face
	}
	if n.MaxLines > 0 {
		if layout := snapshot.Layout; layout != nil {
			// AutoGrow measured the last width the layout gave this box. The
			// first time the box is laid out there is no such width yet: record
			// it and ask the page to lay out once more so the displayed frame is
			// already the right height.
			if layout.BoxWidth() != n.Rect.Width {
				f.RequestRelayout()
			}
			layout.SetBoxWidth(n.Rect.Width)
		}
	}
	theme := f.Palette
	if n.Flags&FlagHasColor != 0 {
		theme.Foreground = n.Color
	}
	components.PaintTextareaContent(f.Surface, theme, n.Rect, f.ContentRect(n), snapshot)
	// The field may already have been rebound by another control. Only
	// the layout captured at declaration owns this frame's wrapped rows.
	if layout := snapshot.Layout; layout != nil && layout.Painted && !snapshot.Disabled {
		if bar := layout.GetScrollbar(); bar != nil && bar.GetBars() && base.PaintScrollbars != nil {
			base.PaintScrollbars(f, n, bar)
		}
	}
}
