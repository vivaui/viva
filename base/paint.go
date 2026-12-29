package base

import (
	"github.com/vivaui/viva/gfx"
	controlstyle "github.com/vivaui/viva/style"
	"strings"
)

// PaintChild paints element i and what it holds.
func (f *Frame) PaintChild(i int32) {
	n := &f.Nodes[i]
	if n.Parent >= 0 && n.Flags&flagDisabled == 0 && f.Disabled(n) {
		n.Flags |= flagDisabled
		defer func() { f.Nodes[i].Flags &^= flagDisabled }()
	}
	if f.Exts[f.Nodes[i].Ext].ellipsisTip != 0 {
		f.paintWithEllipsisTip(i)
		return
	}
	f.paintElement(i)
}

// paintWithEllipsisTip paints element i under the EllipsisTooltip and
// EllipsisTooltipOn it sets, for its subtree only. The setting is restored
// here, not by a deferred call in paintElement, whose other defers would stop
// being open-coded.
func (f *Frame) paintWithEllipsisTip(i int32) {
	was := f.setEllipsis(f.ellipsis.under(f.Exts[f.Nodes[i].Ext].ellipsisTip))
	f.paintElement(i)
	f.setEllipsis(was)
}

const plainLayoutFlags = flagSetPad | flagGrowSet | flagShrinkSet | flagBasis | flagWrap | flagDisabled
const plainTextFlags = plainLayoutFlags | flagHasColor | flagTextCenter | flagMono
const plainColumnFlags = (plainLayoutFlags | flagChildren) &^ flagDisabled

func plainSurface(n *Node) bool {
	return n.Ext == 0 && n.memo == 0 && n.Background.Alpha == 0 &&
		n.BorderWidth == 0 && n.Band == 0 && n.FocusScope.IsZero()
}

// placeLabelRow proved each column contains a single leaf. Share
// the clip while all pairs paint without changing the surface. Inspect
// each pair in paint order and resume normal traversal at the first
// decorated column. A custom painter can change the context for its siblings.
func (f *Frame) paintLabelColumns(first int32) int32 {
	var clip Rect
	clipped := false
	if !paintAll && f.noCull == 0 && f.Surface != nil && !f.Surface.Posing() {
		clip, clipped = f.Surface.ClipBounds()
	}
	for c := first; c >= 0; c = f.Nodes[c].Next {
		col := &f.Nodes[c]
		if !plainSurface(col) || col.Flags&^plainColumnFlags != 0 {
			return c
		}
		i := col.First
		label := &f.Nodes[i]
		if !plainSurface(label) || label.Flags&^plainTextFlags != 0 {
			return c
		}
		if !clipped || int(i) >= len(f.cull) || f.cull[i].keep || overlapping(f.cull[i].ink, clip) {
			f.paintText(label)
		}
	}
	return -1
}

func (f *Frame) paintElement(i int32) {
	n := &f.Nodes[i]
	// No surface, hooks, interactions or scope changes. Keep culling,
	// text layout and child traversal shared with the full painter.
	if (n.Kind == kindText || n.Kind == kindContainer) && plainSurface(n) &&
		f.area == nil && (n.Parent < 0 || f.Nodes[n.Parent].Flags&flagDisabled == 0) {
		if n.Kind == kindText && n.Flags&^plainTextFlags == 0 && n.First < 0 && n.OutOfFlow&absChildren == 0 &&
			f.Opacity == 1 && (!f.hasInherited || n.Flags&flagHasColor != 0) {
			if !f.culled(i) {
				f.paintText(n)
			}
			return
		}
		if n.Kind == kindContainer && n.Flags&^(plainLayoutFlags|flagChildren) == 0 && controlPainters[kindContainer] == nil {
			// With no surface or hooks the only ink belongs to the
			// label. Test its clip once and keep its normal painter.
			if n.singleLabel && n.Flags&flagDisabled == 0 {
				f.paintElement(n.First)
				return
			}
			if !f.culled(i) {
				f.paintDescendants(i, n, f.Surface)
			}
			return
		}
	}
	// A leaf button without extensions has no scope, child clipping,
	// decoration hooks or inherited state to push and unwind. Its
	// recipe, surface, hit and content still use the normal painters.
	if n.Kind == kindButton && plainButton(n) && f.Opacity == 1 && f.area == nil && (n.Parent < 0 || f.Nodes[n.Parent].Flags&flagDisabled == 0) {
		if !f.culled(i) {
			f.paintButtonLeaf(n)
		}
		return
	}
	// A control without a scope, extension or overlay can share the
	// normal style and content painters without setting up the stack
	// for menus, motion, selection, memoization and inherited state.
	if n.Ext == 0 && n.memo == 0 && n.Band == 0 && n.FocusScope.IsZero() &&
		n.Flags&(flagDialog|flagAlertDialog|flagDrawer|flagPopover) == 0 &&
		f.area == nil && (n.Parent < 0 || f.Nodes[n.Parent].Flags&flagDisabled == 0) {
		if !f.culled(i) {
			f.paintAppearance(i, n)
		}
		return
	}
	f.paintFullElement(i)
}

func plainButton(n *Node) bool {
	return n.Flags&^(flagSetPad|flagGrowSet|flagShrinkSet|flagBasis) == flagThemed|flagHasHit &&
		n.Ext == 0 && n.memo == 0 && n.First < 0 && n.OutOfFlow == 0 && n.Band == 0 && n.FocusScope.IsZero() &&
		!n.ID.IsZero() && n.ButtonSize < controlstyle.SizeIcon && !n.Loading && !n.HasOwnTheme()
}

// The built-in button recipe is a pure function of the palette, variant
// and interaction state. Keep one inactive look for adjacent leaf buttons,
// scoped to a single paint. Never memoize application recipes.
type leafButtonStyle struct {
	valid           bool
	epoch           uint32
	variant         controlstyle.Variant
	outline, asText bool
	look            controlstyle.ButtonLook
	style           resolved
}

func (f *Frame) paintButtonLeaf(n *Node) {
	surface := n.Rect
	if ControlSurfaceRect != nil {
		if own := ControlSurfaceRect(f, n); own.Width > 0 && own.Height > 0 {
			surface = own
		}
	}
	extra := &f.Exts[0]
	c := f.Surface
	var style resolved
	if (f.styles == nil || f.styles.Button == nil) && c != nil &&
		c.Hovered() != n.ID && c.Pressed() != n.ID && c.FocusVisible() != n.ID {
		cache := &f.scratch.button
		if cache.valid && cache.epoch == f.paletteEpoch && cache.variant == n.Variant && cache.outline == n.Outline && cache.asText == n.AsText {
			style, f.buttonPainted = cache.style, cache.look
		} else {
			style = f.resolve(n, extra)
			*cache = leafButtonStyle{valid: true, epoch: f.paletteEpoch, variant: n.Variant, outline: n.Outline, asText: n.AsText, look: f.buttonPainted, style: style}
		}
	} else {
		style = f.resolve(n, extra)
	}
	f.paintRing(surface, n.Radius, &style)
	f.paintSurface(n, surface, &style, extra)
	f.Surface.HitWithLabel(n.ID, n.Rect, n.Label)
	color := n.Color
	n.Color = style.Color
	f.paintControl(n, n.Rect)
	n.Color = color
}

func (f *Frame) paintFullElement(i int32) {
	n := &f.Nodes[i]
	if extra := &f.Exts[n.Ext]; extra.menu != 0 && f.menuFn != nil && f.Surface != nil {
		// A Menu's popup is painted whole under MemoCheck, whatever the cull says:
		// what the check compares is all of it, the rows the menu draws and the
		// page rows over them.
		f.menuFn(f, i, true)
		f.noCull++
		defer func() { f.noCull--; f.menuFn(f, i, false) }()
	}
	if f.culled(i) {
		if n.memo != 0 && f.page != nil {
			f.page.memoCulled(f, i)
		}
		return
	}
	// Keep declared flags local. During a subtree paint, inherit the parent's
	// effective disabled state so every component emits the same input state.
	if n.Parent >= 0 && n.Flags&flagDisabled == 0 && f.Nodes[n.Parent].Flags&flagDisabled != 0 {
		n.Flags |= flagDisabled
		defer func() { f.Nodes[i].Flags &^= flagDisabled }()
	}
	if !n.FocusScope.IsZero() {
		// A menu's page controls paint in the menu's focus scope, so a press on
		// them reaches them while the menu traps the pointer.
		f.Surface.PushFocusScope(n.FocusScope)
		defer f.Surface.PopFocusScope()
	}
	if n.Band != 0 {
		// An application overlay's subtree paints on its band, over the page and
		// under Viva's widgets. Hits declared in it capture the same layer, so the
		// band orders Tab and pointer routing with paint.
		f.Surface.PushLayer(n.Band)
		defer f.Surface.PopLayer()
	}
	if len(f.textAreas) > 0 {
		// The texts of a TextSelectionArea are collected as it is painted, in reading
		// order; a control inside it, or what Unselectable takes out, keeps its own.
		if extra := &f.Exts[n.Ext]; extra.textArea != 0 {
			area, skip := f.area, f.areaSkip
			f.area, f.areaSkip = f.textAreas[extra.textArea-1], 0
			f.beginTextArea(f.area)
			defer func() {
				f.endTextArea(f.area)
				f.area, f.areaSkip = area, skip
			}()
		} else if f.area != nil && (actsOnPress(n, extra) || extra.unselectable) {
			f.areaSkip++
			defer func() { f.areaSkip-- }()
		}
	}
	if n.Flags&flagDialog != 0 {
		f.paintDialog(n)
		return
	}
	if n.Flags&flagAlertDialog != 0 {
		f.paintAlertDialog(n)
		return
	}
	if n.Flags&flagDrawer != 0 {
		f.paintDrawerFn(f, n)
		return
	}
	if n.Flags&flagPopover != 0 {
		f.paintPopoverFn(f, i, n)
		return
	}
	if extra := &f.Exts[n.Ext]; extra.presenced && f.Surface != nil && !extra.glideIdentity(n).IsZero() {
		r := n.Rect
		f.Surface.BeginPresence(extra.glideIdentity(n), elementPresenceSlot, extra.presence, gfx.Point{X: r.X + r.Width/2, Y: r.Y + r.Height/2})
		defer f.Surface.EndPresence()
	}
	if extra := &f.Exts[n.Ext]; extra.posed && f.Surface != nil && !extra.glideIdentity(n).IsZero() {
		r := n.Rect
		f.Surface.BeginPose(extra.glideIdentity(n), elementPoseSlot, extra.pose, extra.poseMotion, gfx.Point{X: r.X + r.Width/2, Y: r.Y + r.Height/2})
		defer f.Surface.EndPose()
	}
	if extra := &f.Exts[n.Ext]; extra.glided && f.Surface != nil && !extra.glideIdentity(n).IsZero() {
		f.Surface.BeginGlide(extra.glideIdentity(n), 0, gfx.Point{X: n.Rect.X + extra.glideScroll.X, Y: n.Rect.Y + extra.glideScroll.Y}, extra.glide)
		defer f.Surface.EndPose()
		if extra.glideHeld {
			f.Surface.Clip(Rect{X: n.Rect.X, Y: n.Rect.Y, Width: n.Rect.Width, Height: extra.glideHold})
			defer f.Surface.Unclip()
		}
	}
	if memo := n.memo; memo != 0 && f.memoFn != nil {
		if f.memoFn(f, i, true) {
			return
		}
		// What the Memo records is what a later paint copies, wherever its part is
		// then: all of it is painted.
		f.noCull++
		defer func() { f.noCull--; f.memoFn(f, i, false) }()
	}
	f.paintAppearance(i, n)
}

func (f *Frame) paintAppearance(i int32, n *Node) {
	r := n.Rect
	// A themed control whose own surface is smaller than the element (a checkbox
	// with a caption, a switch's track) paints it at SurfaceRect. Its caption, an
	// element label in every state, paints before the surface as the control's
	// painter used to paint it.
	surface := r
	if n.Flags&flagThemed != 0 && ControlSurfaceRect != nil {
		if own := ControlSurfaceRect(f, n); own.Width > 0 && own.Height > 0 {
			surface = own
		}
	}
	// A stacked or stretched switch's track is a pill of its own height, which
	// the layout only knows once it has sized the element.
	if n.Flags&flagThemed != 0 && n.Kind == kindSwitch && n.Flags&flagHasRadius == 0 && surface.Height > 0 {
		n.Radius = surface.Height / 2
	}
	canvas := f.Surface
	extra := &f.Exts[n.Ext]
	if s := extra.scrollState; s != nil && canvas != nil {
		s.scope = canvas.FocusScope()
		f.registerScroll(i, s)
	}
	style := f.resolve(n, extra)
	if (n.Kind == kindButton || n.Kind == kindBadge || n.Kind == kindToggle || n.Kind == kindSelect) && n.Flags&flagChildren != 0 {
		defer func(color Color, has bool) { f.inherited, f.hasInherited = color, has }(f.inherited, f.hasInherited)
		f.inherited, f.hasInherited = style.Color, true
	}
	// What the element is drawn with fades with it and with what it is inside; the
	// controls inside it are painted with a theme faded the same way.
	parentOpacity := f.Opacity
	f.Opacity *= style.Opacity
	if style.Opacity < 1 {
		f.paintFaded(i, n, surface, &style)
	} else {
		f.paintStyled(i, n, surface, &style)
	}
	f.Opacity = parentOpacity
}

// Keep the large palette snapshot off the recursive path for opaque elements.
func (f *Frame) paintFaded(i int32, n *Node, surface Rect, style *resolved) {
	palette := f.Palette
	f.Palette = f.Palette.WithOpacity(style.Opacity)
	f.paletteEpoch++
	f.paintStyled(i, n, surface, style)
	f.Palette = palette
}

func (f *Frame) paintSurface(n *Node, surface Rect, style *resolved, extra *Extra) {
	canvas, r := f.Surface, n.Rect
	background, border := fade(style.Background, f.Opacity), fade(style.border, f.Opacity)
	if style.shadow != gfx.ShadowNone {
		canvas.ElevateFaded(surface, n.Radius, style.shadow, f.Opacity)
	}
	var hasInsetShadow bool
	if extra.shadows != 0 {
		hasInsetShadow = f.shadowSets[extra.shadows-1].hasInset
		f.paintShadows(surface, n.Radius, extra, false)
	}
	switch {
	case style.borderWidth > 0 && !style.dashed && !style.splitBorder && extra.gradient == 0 && !hasInsetShadow && f.Opacity >= 1 && background.Alpha >= 1:
		canvas.RoundedBorder(surface, n.Radius, style.borderWidth, border, background)
	default:
		// RoundedBorder paints the border color as a solid backing under the fill, which a
		// gradient or a faded fill would show through. For those the fill, then the
		// gradient, go down whole, as CSS's background reaches under its border, and the
		// border is only a line over them. An element that is neither keeps RoundedBorder,
		// so what an application painted before looks as it did.
		if background.Alpha > 0 {
			if n.Radius > 0 {
				canvas.Rounded(surface, n.Radius, background)
			} else {
				canvas.Fill(r, background)
			}
		}
		if extra.gradient != 0 {
			f.paintGradient(n, extra)
		}
		if hasInsetShadow {
			f.paintShadows(surface, n.Radius, extra, true)
		}
		if style.borderWidth > 0 {
			if style.dashed {
				canvas.DashedRoundedOutline(surface, n.Radius, style.borderWidth, border)
			} else {
				canvas.RoundedOutline(surface, n.Radius, style.borderWidth, border)
			}
		}
	}
}

func (f *Frame) paintStyled(i int32, n *Node, surface Rect, style *resolved) {
	canvas, r, extra := f.Surface, n.Rect, &f.Exts[n.Ext]
	if n.Flags&flagThemed != 0 && (n.Kind == kindCheckbox || n.Kind == kindSwitch) && n.Text != "" && f.captionFn != nil {
		f.captionFn(f, n, surface)
	}
	f.paintRing(surface, n.Radius, style) // outside the rectangle: before a Clip of the element's own
	if n.Flags&flagClip != 0 {
		// An element that clips and has a radius clips to its rounded shape, as overflow
		// hidden does in CSS. A scroll area's clip is its view, which scrolls
		// controls away rather than cutting them off.
		if n.Flags&flagScroll != 0 {
			canvas.ClipScroll(r, n.Radius)
		} else {
			canvas.ClipRounded(r, n.Radius)
		}
		defer canvas.Unclip()
	}

	hasHit := n.Flags&flagHasHit != 0 && !n.ID.IsZero()
	f.paintSurface(n, surface, style, extra)
	if extra.moves {
		canvas.MoveRegion(r)
	}
	if extra.nativeView != 0 {
		canvas.NativeView(extra.nativeView, r)
	}
	// Leaf painters own their hit regions unless the box supplies
	// one. No child paint, capture marks or clipping remain to do.
	if n.Ext == 0 && n.First < 0 && n.Flags&flagChildren == 0 && n.OutOfFlow&absChildren == 0 &&
		(!hasHit || !boxOwnsHit(n.Kind)) {
		f.paintControlColor(n, r, style)
		return
	}
	f.paintBoxContents(i, n, r, style, extra, canvas, hasHit)
}

func boxOwnsHit(k Kind) bool {
	switch k {
	case kindButton, kindBadge, kindToggle, kindContainer, kindText, kindIcon, kindSlot:
		return true
	}
	return false
}

func (f *Frame) paintControlColor(n *Node, r Rect, style *resolved) {
	// A Text and an Icon draw with their color, which is the one the looks give.
	color := n.Color
	n.Color = fade(style.Color, f.Opacity)
	if n.HasOwnTheme() {
		f.paintThemedControl(n, r)
	} else {
		f.paintControl(n, r)
	}
	n.Color = color
}

func (f *Frame) paintBoxContents(i int32, n *Node, r Rect, style *resolved, extra *Extra, canvas *gfx.Canvas, hasHit bool) {
	var hits gfx.Mark // where the element's own hits start, for its Tooltip
	if extra.tooltip != "" {
		hits = canvas.Mark()
	}
	var group gfx.Mark // where the hits of a FocusGroup start
	if extra.focusGroup != 0 && canvas != nil {
		group = canvas.Mark()
	}
	// A ColorSwatch declares its own hit, as a radio, under whatever id Hit gave it.
	if hasHit && !extra.swatch && boxOwnsHit(n.Kind) {
		h := extra.hitOut
		hit := Rect{X: r.X - h[3], Y: r.Y - h[0], Width: r.Width + h[1] + h[3], Height: r.Height + h[0] + h[2]}
		if n.Flags&flagLabelFor != 0 {
			text := n.Label
			if text == "" && n.Kind == kindText {
				text = n.Text
			}
			canvas.HitLabel(n.ID, hit, text, n.Flags&flagDisabled != 0)
		} else {
			options := extra.hit
			if n.Kind == kindContainer && n.Aux < 0 {
				options = f.scratch.options[-n.Aux-1].hit()
			}
			if n.Kind == kindButton || n.Kind == kindBadge || n.Kind == kindToggle {
				if options.Role == 0 {
					options.Role = gfx.RoleButton
				}
				if n.Kind == kindButton && options.Hint == "" && n.ButtonSize >= controlstyle.SizeIcon {
					options.Hint = n.Label
				}
				if n.Kind == kindToggle {
					if n.Flags&flagChecked != 0 {
						options.Checked, options.Selected = true, true
					}
					options.Invalid = options.Invalid || n.Flags&FlagInvalid != 0
				}
			}
			// Disabled on the element is the control's own: a Base that was told it is
			// unavailable says so to assistive technology and leaves the Tab order,
			// as the control with a look does.
			options.Disabled = options.Disabled || f.Disabled(n)
			name := n.Label
			if extra.accessibleName != "" {
				name = extra.accessibleName
			}
			canvas.HitWithOptions(n.ID, hit, name, options)
		}
	}

	if extra.overflowTip != "" && f.page != nil {
		canvas.HoverHint(f.page.root, r, extra.overflowTip, n.ID)
	}

	f.paintControlColor(n, r, style)
	disableContents := (n.Kind == kindButton || n.Kind == kindBadge || n.Kind == kindToggle || n.Kind == kindSelect) && n.Flags&flagChildren != 0 && f.Disabled(n)
	var contentsMark gfx.Mark
	if disableContents {
		contentsMark = canvas.Mark()
	}
	clipControl := (n.Kind == kindButton || n.Kind == kindBadge || n.Kind == kindToggle || n.Kind == kindSelect) && n.Flags&flagChildren != 0
	if extra.ClipInside {
		border := canvas.BorderWidth(style.borderWidth)
		clip := canvas.SnapBox(r, n.Radius).Inset(gfx.All(border))
		canvas.ClipRounded(clip, max(n.Radius-border, 0))
	} else if clipControl {
		canvas.Clip(f.ContentRect(n))
	}
	var hooks drawHooks
	if extra.Draws != 0 {
		hooks = f.Draws[extra.Draws-1]
	}
	if hooks.under != nil {
		f.runDraw(n, hooks.under)
	}
	f.paintDescendants(i, n, canvas)
	if hooks.over != nil {
		f.runDraw(n, hooks.over)
	}
	if extra.ClipInside || clipControl {
		canvas.Unclip()
	}
	if disableContents {
		canvas.DisableHitsSince(contentsMark)
	}
	if s := extra.scrollState; s != nil && s.bars && canvas != nil {
		f.paintBarsFn(f, n, s) // over the content, inside the area's clip
	}
	if extra.focusGroup != 0 && canvas != nil {
		if extra.focusGroup == dialogFooterButtons {
			canvas.DialogFooter(group)
		} else {
			f.groupFn(f, i, extra.focusGroup, group)
		}
	}
	if extra.tooltip != "" {
		// The element's hit, which a container, a control or its Draw declared.
		f.Surface.HintSince(hits, n.ID, extra.tooltip)
	}
}

func (f *Frame) paintDescendants(i int32, n *Node, canvas *gfx.Canvas) {
	if n.Kind == kindContainer && n.Aux > 0 && n.Flags&flagScroll != 0 && f.paintOptions(n, canvas) {
		return
	}
	clipsBelow := 0
	if run := f.runOf(i); run != nil && f.paintRun(run) {
		// The children were found by place; none of them is sticky.
	} else {
		f.paintChildren(n, canvas, &clipsBelow)
	}
	for ; clipsBelow > 0; clipsBelow-- {
		canvas.Unclip()
	}
	if n.OutOfFlow&absChildren != 0 {
		f.paintAbsolute(i)
	}
}

func (f *Frame) paintThemedControl(n *Node, r Rect) {
	saved := f.Palette
	f.Palette = f.OwnTheme(n)
	f.paletteEpoch++
	f.paintControl(n, r)
	f.Palette = saved
}

// The control painters, by Kind: the engine paints text, icons, images and slots
// itself; a layer above installs the controls' looks, so the engine lives below
// the styled controls and links only the painter a page uses.
const controlKindCount = int(KindPagination) + 1

var controlPainters [controlKindCount]func(f *Frame, n *Node, r Rect)

// SetControlPainter installs the look of one control kind. It is a bridge for
// the styled layer; callers of the page API never need it.
func SetControlPainter(kind Kind, painter func(f *Frame, n *Node, r Rect)) {
	if int(kind) < len(controlPainters) {
		controlPainters[kind] = painter
	}
}

// ControlBaseline is the label baseline of a button.
var ControlBaseline func(f *Frame, n *Node) float32

// paintControl paints what the element is: its text, icon, or control. The
// background and border of its box are already down.
func (f *Frame) paintControl(n *Node, r Rect) {
	canvas := f.Surface
	extra := &f.Exts[n.Ext]
	switch n.Kind {
	case kindText:
		f.paintText(n)
	case kindIcon:
		canvas.DrawIconTransformed(extra.icon, Rect{X: r.X, Y: r.Y, Width: n.Pref[AxisX], Height: n.Pref[AxisY]}, n.Color, extra.iconTransform)
	case kindImage:
		bitmap := f.Images[n.Aux]
		canvas.DrawBitmapShaded(bitmap, Rect{Width: float32(bitmap.Width), Height: float32(bitmap.Height)}, r, n.Radius, 1-f.Opacity)
	case kindSlot:
		if extra.swatch && f.paintSwatchFn != nil {
			f.paintSwatchFn(f, n, r)
		}
		if extra.picker != nil && f.paintPickerFn != nil {
			f.paintPickerFn(f, n)
		}
	default:
		if int(n.Kind) < len(controlPainters) {
			if painter := controlPainters[n.Kind]; painter != nil {
				painter(f, n, r)
				return
			}
		}
		requireInstall(n.Kind, "painter")
	}
}

// engineKind is a kind the engine paints, measures or lays out itself, so no
// layer above installs a painter or a measurer for it.
func engineKind(k Kind) bool {
	switch k {
	case kindContainer, kindText, kindSpacer, kindIcon, kindSlot, kindImage:
		return true
	}
	return false
}

// controlNames names the kinds a styled layer installs, in Kind order.
var controlNames = [...]string{
	KindContainer:   "Container",
	KindText:        "Text",
	KindSpacer:      "Spacer",
	KindButton:      "Button",
	KindCheckbox:    "Checkbox",
	KindSwitch:      "Switch",
	KindIcon:        "Icon",
	KindSlot:        "Slot",
	KindInput:       "Input",
	KindInputGroup:  "InputGroup",
	KindTextarea:    "Textarea",
	KindSegmented:   "Segmented",
	KindTable:       "Table",
	KindTabs:        "Tabs",
	KindSelect:      "Select",
	KindProgress:    "Progress",
	KindSpinner:     "Spinner",
	KindSplitter:    "Splitter",
	KindSlider:      "Slider",
	KindImage:       "Image",
	KindSplitButton: "SplitButton",
	KindBadge:       "Badge",
	KindToggle:      "Toggle",
	KindPagination:  "Pagination",
}

// controlName is the name a diagnostic calls the kind by.
func controlName(k Kind) string {
	if int(k) < len(controlNames) && controlNames[k] != "" {
		return controlNames[k]
	}
	return "Control"
}

// requireInstall stops a control that would otherwise paint or measure nothing:
// the styled layer installs each control kind as the page declares it, and a
// host that drives package base directly installs every one with
// ui.InstallPainters. A missing installation is a wiring bug, not an empty
// control, so it panics with the kind's name instead of drawing silence.
func requireInstall(k Kind, what string) {
	if engineKind(k) || int(k) >= len(controlPainters) {
		return
	}
	panic("ui: a " + controlName(k) + " has no " + what + " installed: a host that drives package base directly must call ui.InstallPainters(); a page that declares controls through ui.* functions installs each kind as it is declared")
}

func (f *Frame) paintText(n *Node) {
	if n.Text == "" {
		return
	}
	left, right := n.Inset(AxisX)
	top, bottom := n.Inset(AxisY)
	r := Rect{X: n.Rect.X + left, Y: n.Rect.Y + top, Width: max(n.Rect.Width-left-right, 0), Height: max(n.Rect.Height-top-bottom, 0)}
	style := n.textStyle()
	style.Color = n.Color
	style.Direction = n.TextDirection
	alignment := gfx.AlignStart
	switch {
	case n.Flags&flagTextCenter != 0:
		alignment = gfx.AlignCenter
	case n.TextEnd:
		alignment = gfx.AlignEnd
	}
	if n.Flags&flagWrap != 0 {
		// A paragraph has one direction: each of its lines follows it, not the first strong
		// character of the line.
		if style.Direction == gfx.DirectionAuto {
			style.Direction = gfx.TextDirectionOf(n.Text)
		}
		lh := n.leading()
		if f.area != nil && f.areaSkip == 0 {
			f.beginSelectableText(n, r, style, alignment)
			for k := int32(0); k < n.LineCount; k++ {
				bounds := Rect{X: r.X, Y: r.Y + float32(k)*lh, Width: r.Width, Height: lh}
				f.addSelectableLine(n, f.Lines[n.LineFirst+k], bounds, k == n.LineCount-1)
			}
			f.paintSelection()
		}
		set, linked := f.linkSet(n)
		if linked {
			f.beginLinks(set)
		}
		at := 0 // where the next line is looked for in n.Text, for a text with links
		for k := int32(0); k < n.LineCount; k++ {
			bounds := Rect{X: r.X, Y: r.Y + float32(k)*lh, Width: r.Width, Height: lh}
			line := f.Lines[n.LineFirst+k]
			if linked {
				// A line is a run of the text, but for the spaces a break drops and
				// the ellipsis a cut last line ends with; that line draws as text.
				if i := strings.Index(n.Text[at:], line); i >= 0 {
					f.paintLinkedLabel(n, set, line, at+i, bounds, style, alignment)
					at += i + len(line)
				} else {
					f.paintLabel(n, line, bounds, style, alignment)
				}
			} else {
				f.paintLabel(n, line, bounds, style, alignment)
			}
			if n.TextDecor&textStrike != 0 {
				f.paintStrike(line, bounds, style, alignment)
			}
		}
		if n.TextDecor&textTruncated != 0 && f.ellipsis.on && f.Exts[n.Ext].overflowTip == "" {
			r.Height = min(r.Height, float32(n.LineCount)*lh)
			f.Surface.HoverHint(f.page.root, r, n.Text)
		}
		return
	}
	height := max(n.Pref[AxisY]-top-bottom, 0)
	bounds := Rect{X: r.X, Y: r.Y + max((r.Height-height)/2, 0), Width: r.Width, Height: height}
	if n.Ext == 0 && f.area == nil && n.TextDecor&textStrike == 0 && r.Width >= f.naturalText(n) {
		f.Surface.LabelAligned(n.Text, bounds, style, alignment)
		return
	}
	clipped := r.Width < f.naturalText(n)
	if clipped {
		f.Surface.Clip(r)
	}
	if f.area != nil && f.areaSkip == 0 {
		f.beginSelectableText(n, r, style, alignment)
		f.addSelectableLine(n, n.Text, bounds, true)
		f.paintSelection()
	}
	if set, linked := f.linkSet(n); linked {
		f.beginLinks(set)
		f.paintLinkedLabel(n, set, n.Text, 0, bounds, style, alignment)
	} else {
		f.paintLabel(n, n.Text, bounds, style, alignment)
	}
	if n.TextDecor&textStrike != 0 {
		f.paintStrike(n.Text, bounds, style, alignment)
	}
	if clipped {
		f.Surface.Unclip()
	}
}

func (f *Frame) paintLabel(n *Node, value string, bounds Rect, style gfx.TextStyle, alignment gfx.Alignment) {
	if f.Exts[n.Ext].highlight != 0 && f.paintHighlightFn != nil {
		f.paintHighlightFn(f, n, value, bounds, style, alignment)
		return
	}
	f.Surface.LabelAligned(value, bounds, style, alignment)
}

// paintStrike draws the line a struck-through Text crosses: the one
// components.MarkdownView has drawn for ~~struck~~ text, one pixel high, in the
// text's color, across the middle of the line box. It runs from the left end the
// line is drawn at (Canvas.LabelOrigin, so a centered or right-aligned text is
// struck where its glyphs are) for the width the line is measured at
// (Canvas.TextWidthStyle, so a Mono line is struck across its cells), which is the
// text and not the box the text was given.
func (f *Frame) paintStrike(value string, bounds Rect, style gfx.TextStyle, alignment gfx.Alignment) {
	if value == "" {
		return
	}
	x := f.Surface.LabelOrigin(value, bounds, style, alignment)
	f.Surface.Fill(Rect{X: x, Y: bounds.Y + bounds.Height/2, Width: f.Surface.TextWidthStyle(value, style), Height: 1}, style.Color)
}

// elementPresenceSlot is the slot of an element's own presence among those the
// canvas keeps for its ID, apart from the parts of an overlay.
const elementPresenceSlot = 200

// elementPoseSlot is the slot of an element's Pose, apart from its Glide's.
const elementPoseSlot = 1

// glideIdentity is what a glided element is followed by: its own ID, or the one
// its list gave it when it has none.
func (x *Extra) glideIdentity(n *Node) gfx.ID {
	if !n.ID.IsZero() {
		return n.ID
	}
	return x.glideID
}

// paintChildren paints every child of n in order: PaintChild written out, as it
// does not inline and this loop paints nearly every element.
func (f *Frame) paintChildren(n *Node, canvas *gfx.Canvas, clipsBelow *int) {
	first := n.First
	if n.fixedLabels && n.OutOfFlow&stickyChildren == 0 && n.Flags&flagDisabled == 0 && f.area == nil &&
		f.Opacity == 1 && !f.hasInherited && controlPainters[kindContainer] == nil {
		first = f.paintLabelColumns(first)
	}
	for c := first; c >= 0; c = f.Nodes[c].Next {
		if f.Exts[f.Nodes[c].Ext].ellipsisTip != 0 {
			f.paintWithEllipsisTip(c)
		} else {
			f.paintElement(c)
		}
		if n.OutOfFlow&stickyChildren != 0 && canvas != nil {
			// What follows a held sticky child is cut off below it, in paint and in
			// hits, so the child covers its group without changing the paint order
			// Tab and reading follow.
			if below, held := f.stuckBelow(n, c); held {
				canvas.Clip(below)
				*clipsBelow++
			}
		}
	}
}
