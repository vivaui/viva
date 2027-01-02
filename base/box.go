package base

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/style"
)

// Box is a handle to one element of the page being declared. It is two words
// and every method returns it, so a declaration reads as a chain; the element it
// names lives in the frame. A Box is valid until the next Begin on its frame:
// Rect and Content stay readable after End, but keeping a Box across paints is a
// mistake, caught where it is used. Keep a gfx.ID or the *ui.Page's name instead.
type Box struct {
	f   *Frame
	i   int32
	gen uint32
}

// Valid reports whether the Box names an element of its frame's current paint.
// The zero value is not valid.
func (b Box) Valid() bool {
	return b.f != nil && b.gen == b.f.gen && b.i >= 0 && int(b.i) < len(b.f.Nodes)
}

func (b Box) N() *Node {
	if b.f == nil || b.gen != b.f.gen {
		panic("ui: a Box is used after its paint; a Box is valid until the next Begin: keep a gfx.ID or the *ui.Page's name across paints")
	}
	return &b.f.Nodes[b.i]
}

// The sides of Pad a caller set, as Node.PadSet holds them.
const (
	padTop uint8 = 1 << iota
	padRight
	padBottom
	padLeft
)

// Children declares what is inside the element. fn runs at once, and is not kept.
//
// A Button given Children holds what they declare in place of its label and icon: it is
// the button's row, with the theme's look, its focus and its keyboard, around content of
// the caller's own, and Pad, Gap, Items and the rest are the row's.
func (b Box) Children(fn func()) Box {
	n := b.N()
	saved := b.f.Parent
	b.f.Parent = b.i
	n.Flags |= flagChildren
	fn()
	b.f.Parent = saved
	return b
}

// Row and Column change the direction a Row or a Column lays its children out
// in: what a responsive change (From) does to turn a narrow column into a wide
// row. Other elements keep the direction they were made with.
func (b Box) Row() Box    { b.setDirection(row); return b }
func (b Box) Column() Box { b.setDirection(column); return b }

func (b Box) setDirection(d direction) {
	n := b.N()
	if n.Kind != kindContainer || n.Dir != row && n.Dir != column {
		panic("ui: Row and Column change the direction of a Row or a Column, not of another element")
	}
	n.Dir = d
}

// Rect is where the element ended up: valid once the page has been laid out
// (inside a Draw, after End; or from a Begin/End pair).
func (b Box) Rect() Rect { return b.N().Rect }

// Content is the natural height of a Scroll's children, valid after End.
func (b Box) Content() float32 { return b.N().Content }

// Clicked reports whether this paint is delivering a click on the element, which
// needs an ID: a Button, Checkbox or Switch has one, any other element takes one
// with Hit.
func (b Box) Clicked() bool {
	n := b.N()
	if n.Ext != 0 && b.f.Exts[n.Ext].bind != 0 {
		b.f.settleFn(b.f, b.i) // a bound value is written before the caller reads it
	}
	return b.f.Surface != nil && n.Flags&flagVeto == 0 && !n.Loading && b.f.Surface.Clicked(n.ID) && !b.f.Disabled(n)
}

// Hit makes the element's whole rectangle a pointer target named id, with the
// accessibility label given, so a row or a card can be clicked or hovered. On a
// Splitter it renames the divider, and the arrow keys of the focused divider
// follow the new name.
func (b Box) Hit(ID gfx.ID, Label string) Box {
	n := b.N()
	n.ID, n.Label = ID, Label
	if n.Kind == kindSplitter {
		WidgetsOf(b.f).splits[n.Aux].state.ID = ID
	}
	n.Flags = n.Flags&^flagLabelFor | flagHasHit
	n.markAttr(attrHit)
	return b
}

// AccessibleName overrides the name exposed to assistive technology by a Button
// or another element whose own interaction region is declared with Hit. It leaves
// the element's displayed text and layout alone. An empty name uses the usual
// name from the control or Hit.
func (b Box) AccessibleName(name string) Box {
	n := b.N()
	if name != "" || n.Ext != 0 {
		b.f.Extra(b.i).accessibleName = name
	}
	return b
}

// MovesWindow makes the element a drag region of a custom-titlebar or
// notification window. Double-clicking zooms a custom-titlebar window.
// Controls inside the element take their own presses (see gfx.Canvas.MoveRegion).
func (b Box) MovesWindow() Box {
	b.N()
	b.f.Extra(b.i).moves = true
	return b
}

// HitWith is Hit with the role, cursor and other options of gfx.HitOptions.
func (b Box) HitWith(ID gfx.ID, Label string, options gfx.HitOptions) Box {
	b.N()
	b.f.Extra(b.i).hit = options
	return b.Hit(ID, Label)
}

// LabelFor makes the element's rectangle a label of the control named id, as HTML's
// <label for> is (see gfx.Canvas.HitLabel): a click on it is the control's click, it
// is hovered and pressed as the control is, and it is no tab stop and no node of its
// own for assistive technology. A ContextMenu given the element opens on the control
// too, so what a component declares inside one of its rows, such as a Tree's name, can
// carry the row's menu without taking the row's clicks. The element's Label, or a
// Text's words, names the control in place of its own label; a label without
// words names nothing, and the control keeps its own name. Declare LabelFor
// before HitWith when the element needs the options too: after it, Hit restores
// the element's own control semantics, and LabelFor would leave them unclaimed.
//
//	name := ui.Text(file.Name).LabelFor(m.files.RowID(i))
//	ui.ContextMenu(name, func(menu *ui.MenuItems) { ... })
func (b Box) LabelFor(ID gfx.ID) Box {
	n := b.N()
	n.ID = ID
	n.Flags |= flagHasHit | flagLabelFor
	n.markAttr(attrHit)
	return b
}

// Width, Height and Size fix a size in pixels. FillWidth, FillHeight and Fill take
// all the room the container has across, or share what is left along it.
func (b Box) Width(v float32) Box  { b.N().Size[AxisX] = Dimension{dimPx, v}; return b }
func (b Box) Height(v float32) Box { b.N().Size[AxisY] = Dimension{dimPx, v}; return b }
func (b Box) Size(w, h float32) Box {
	return b.Width(w).Height(h)
}

// WidthPercent and HeightPercent size an element as a percentage of the room its
// container has (its content box). Basis is the size an element starts from before
// free room is shared, instead of its content's: with Grow it is how proportions are set.
func (b Box) WidthPercent(p float32) Box  { b.N().Size[AxisX] = Dimension{dimPercent, p}; return b }
func (b Box) HeightPercent(p float32) Box { b.N().Size[AxisY] = Dimension{dimPercent, p}; return b }
func (b Box) Basis(v float32) Box {
	n := b.N()
	n.Basis = v
	n.Flags |= flagBasis
	return b
}
func (b Box) FillWidth() Box  { b.N().Size[AxisX] = Dimension{Kind: dimFill}; return b }
func (b Box) FillHeight() Box { b.N().Size[AxisY] = Dimension{Kind: dimFill}; return b }
func (b Box) Fill() Box       { return b.FillWidth().FillHeight() }

// MinWidth, MaxWidth, MinHeight and MaxHeight bound the size the layout gives.
func (b Box) MinWidth(v float32) Box  { b.N().MinS[AxisX] = v; return b }
func (b Box) MaxWidth(v float32) Box  { b.N().MaxS[AxisX] = v; return b }
func (b Box) MinHeight(v float32) Box { b.N().MinS[AxisY] = v; return b }
func (b Box) MaxHeight(v float32) Box { b.N().MaxS[AxisY] = v; return b }

// MaxWidthPercent and MaxHeightPercent cap an element at a share of the room its
// container has (its content box), whatever its content wants: a chat bubble that is at
// most 70% of its row is `MaxWidthPercent(70)`, and a paragraph inside it wraps to what is
// left. They combine with MaxWidth by taking the smaller, and apply to the children of a
// Row, Column or Stack.
func (b Box) MaxWidthPercent(p float32) Box {
	b.N()
	b.f.Extra(b.i).maxPct[AxisX] = p
	return b
}
func (b Box) MaxHeightPercent(p float32) Box {
	b.N()
	b.f.Extra(b.i).maxPct[AxisY] = p
	return b
}

// Grow shares the free room along the container between the elements that grow,
// in proportion to the numbers given. Shrink does the same for a shortage.
func (b Box) Grow(v float32) Box {
	n := b.N()
	n.Grow = v
	n.Flags |= flagGrowSet
	return b
}
func (b Box) Shrink(v float32) Box {
	n := b.N()
	n.Shrink = v
	n.Flags |= flagShrinkSet
	return b
}

// Pad is space inside the element, Margin outside it. The one-argument forms
// give all four sides; the X and Y forms give two; Top, Right, Bottom and Left
// give one; Sides gives them in the order top, right, bottom, left. A later call
// sets the sides it names, so Pad(4).PadTop(8) pads the top by 8 and the other
// sides by 4.
func (b Box) Pad(v float32) Box { return b.PadSides(v, v, v, v) }
func (b Box) PadX(v float32) Box {
	n := b.N()
	n.Pad[1], n.Pad[3], n.Flags, n.PadSet = v, v, n.Flags|flagSetPad, n.PadSet|padRight|padLeft
	return b
}
func (b Box) PadY(v float32) Box {
	n := b.N()
	n.Pad[0], n.Pad[2], n.Flags, n.PadSet = v, v, n.Flags|flagSetPad, n.PadSet|padTop|padBottom
	return b
}
func (b Box) PadTop(v float32) Box {
	n := b.N()
	n.Pad[0] = v
	n.Flags, n.PadSet = n.Flags|flagSetPad, n.PadSet|padTop
	return b
}
func (b Box) PadRight(v float32) Box {
	n := b.N()
	n.Pad[1] = v
	n.Flags, n.PadSet = n.Flags|flagSetPad, n.PadSet|padRight
	return b
}
func (b Box) PadBottom(v float32) Box {
	n := b.N()
	n.Pad[2] = v
	n.Flags, n.PadSet = n.Flags|flagSetPad, n.PadSet|padBottom
	return b
}
func (b Box) PadLeft(v float32) Box {
	n := b.N()
	n.Pad[3] = v
	n.Flags, n.PadSet = n.Flags|flagSetPad, n.PadSet|padLeft
	return b
}
func (b Box) Margin(v float32) Box  { return b.MarginSides(v, v, v, v) }
func (b Box) MarginX(v float32) Box { n := b.N(); n.Margin[1], n.Margin[3] = v, v; return b }
func (b Box) MarginY(v float32) Box { n := b.N(); n.Margin[0], n.Margin[2] = v, v; return b }
func (b Box) MarginTop(v float32) Box {
	b.N().Margin[0] = v
	return b
}
func (b Box) MarginRight(v float32) Box {
	b.N().Margin[1] = v
	return b
}
func (b Box) MarginBottom(v float32) Box {
	b.N().Margin[2] = v
	return b
}
func (b Box) MarginLeft(v float32) Box {
	b.N().Margin[3] = v
	return b
}
func (b Box) PadSides(top, right, bottom, left float32) Box {
	n := b.N()
	n.Pad, n.Flags, n.PadSet = [4]float32{top, right, bottom, left}, n.Flags|flagSetPad, padTop|padRight|padBottom|padLeft
	return b
}
func (b Box) MarginSides(top, right, bottom, left float32) Box {
	b.N().Margin = [4]float32{top, right, bottom, left}
	return b
}

// Gap is the space between the children of a Row, a Column or a Flow, and between
// the lines of a Flow unless LineGap sets them apart.
func (b Box) Gap(v float32) Box {
	n := b.N()
	n.Gap = v
	n.markAttr(attrGap)
	return b
}

// LineGap is the space between the lines of a Flow, when it is not its Gap. It has
// no effect on any other container.
func (b Box) LineGap(v float32) Box {
	n := b.N()
	n.markAttr(attrLineGap)
	if n.Dir == flow {
		n.GridMin = max(v, 0)
	}
	return b
}

// Items places the children across the container (Start, Center, End or
// Stretch, the default); Self does it for this element alone; Justify places
// them along it when none grows (Start, Center, End or Between).
func (b Box) Items(a Align) Box {
	n := b.N()
	n.Items = a
	n.markAttr(attrItems)
	return b
}
func (b Box) Self(a Align) Box { b.N().Self = a; return b }
func (b Box) Justify(a Align) Box {
	n := b.N()
	n.Justify = a
	n.markAttr(attrJustify)
	return b
}

// Center centers the children both ways.
func (b Box) Center() Box { return b.Items(Center).Justify(Center) }

// Background fills the element's rectangle; Radius rounds it; Border draws a
// line of the given width inside it. How the element looks while the pointer is
// over it, pressed or focused is declared with Hover, Pressed and Focus (see
// style.go). On a control (an Input, a Select, a Button), Radius is also the
// radius of the control's own corners in place of the theme's.
//
// Which controls take these calls as their look: Input and Textarea do (what is set replaces
// the recipe's value, the rest stays), and every Base (InputBase, ButtonBase, CheckboxBase...)
// is dressed by them alone. A Button, Checkbox, Switch, Select, Tabs, Segmented, Slider or
// InputGroup with the theme's look paints its own surface over the element's, so to give one
// a look of your own use its Base, or the items it is made of (see bases.go); the recipes in
// package components (ButtonRecipe, CheckboxRecipe...) give the theme's values to start from.
func (b Box) Background(c Color) Box {
	n := b.N()
	n.Background, n.Flags = c, n.Flags|flagSetBackground
	return b
}
func (b Box) Radius(v float32) Box {
	n := b.N()
	n.Radius, n.Flags = v, n.Flags|flagHasRadius
	return b
}
func (b Box) Border(width float32, c Color) Box {
	n := b.N()
	n.BorderWidth, n.Flags = width, n.Flags|flagSetBorder
	b.f.Extra(b.i).border = c
	return b
}

// Dashed gives the element's Border or Stroke a repeating dash pattern,
// continuing around rounded corners. It has no effect without a line width;
// calling it again switches back to a solid line.
func (b Box) Dashed() Box {
	b.N()
	extra := b.f.Extra(b.i)
	extra.borderDashed = !extra.borderDashed
	return b
}

// shadowSet is a custom shadow list of an element: shadowLayers[first:first+count] of the frame.
type shadowSet struct {
	first, count int32
	hasInset     bool
	maxExtent    float32
}

// Shadow casts the shadow of that level of the elevation scale (gfx.ShadowXS to
// gfx.ShadowLG) around the element's rounded rectangle, under its fill.
func (b Box) Shadow(level gfx.ShadowLevel) Box {
	b.f.Extra(b.i).shadow = level
	b.N().Flags |= flagSetShadow
	return b
}

// Shadows replaces the element's custom shadow layers. Outer shadows (!Inset)
// paint before the element's fill; inset shadows (Inset) paint after its fill
// and gradient and before its children and border.
func (b Box) Shadows(layers ...gfx.BoxShadow) Box {
	n := b.N()
	if len(layers) == 0 {
		if n.Ext != 0 {
			b.f.Exts[n.Ext].shadows = 0
		}
		return b
	}
	f := b.f
	set := shadowSet{first: int32(len(f.shadowLayers)), count: int32(len(layers))}
	for _, layer := range layers {
		if layer.Style.Inset {
			set.hasInset = true
		} else if extent := layer.Style.Extent(); extent > set.maxExtent {
			set.maxExtent = extent
		}
	}
	f.shadowLayers = append(f.shadowLayers, layers...)
	f.shadowSets = append(f.shadowSets, set)
	f.Extra(b.i).shadows = int32(len(f.shadowSets))
	b.N().Flags |= flagSetShadow
	return b
}

// InsetShadow adds an inset shadow layer clipped strictly inside the element's
// rounded rectangle, painted after its fill and gradient and before its children
// and border.
func (b Box) InsetShadow(style gfx.ShadowStyle, color gfx.Color) Box {
	style.Inset = true
	b.N()
	f := b.f
	extra := f.Extra(b.i)
	layer := gfx.BoxShadow{Style: style, Color: color}
	if extra.shadows == 0 {
		return b.Shadows(layer)
	}
	idx := extra.shadows - 1
	if idx == int32(len(f.shadowSets)-1) && f.shadowSets[idx].first+f.shadowSets[idx].count == int32(len(f.shadowLayers)) {
		f.shadowLayers = append(f.shadowLayers, layer)
		f.shadowSets[idx].count++
		f.shadowSets[idx].hasInset = true
		b.N().Flags |= flagSetShadow
		return b
	}
	prev := f.shadowSets[idx]
	first := int32(len(f.shadowLayers))
	f.shadowLayers = append(f.shadowLayers, f.shadowLayers[prev.first:prev.first+prev.count]...)
	f.shadowLayers = append(f.shadowLayers, layer)
	f.shadowSets = append(f.shadowSets, shadowSet{
		first:     first,
		count:     prev.count + 1,
		hasInset:  true,
		maxExtent: prev.maxExtent,
	})
	extra.shadows = int32(len(f.shadowSets))
	b.N().Flags |= flagSetShadow
	return b
}

// paintShadows emits either the outer (!inset) or inset layers of extra.shadows.
func (f *Frame) paintShadows(bounds Rect, radius float32, extra *Extra, inset bool) {
	set := f.shadowSets[extra.shadows-1]
	layers := f.shadowLayers[set.first : set.first+set.count]
	for _, layer := range layers {
		if layer.Style.Inset != inset {
			continue
		}
		f.Surface.Shadow(bounds, radius, layer.Style, fade(layer.Color, f.Opacity))
	}
}

// Clip keeps what is drawn inside the element to its rectangle.
func (b Box) Clip() Box { b.N().Flags |= flagClip; return b }

// Reveal shows the top share of the element's height, a fraction from 0 to 1: its
// children are laid out at their natural size and the element is only that share as tall,
// clipping what is below. It is how a panel opens and closes with motion, the caller
// passing the progress of its own animation (gfx.Canvas.Animate) frame by frame. At 1
// nothing is hidden, and at 0 the element has no height. A caller declares children of
// a fully hidden element only if it wants them reachable: they are not hidden from the
// keyboard or assistive technology.
//
//	panel := f.Column().Reveal(canvas.Animate(id, 0, open, motion))
func (b Box) Reveal(share float32) Box {
	n := b.N()
	n.Concealed = 1 - min(max(share, 0), 1)
	n.Flags |= flagClip
	return b
}

// Text: FontSize, Bold, Weight, Italic, Strike, Color, Muted and Mono style a
// Text; TextCenter centers it in its rectangle. On a control, FontSize is the
// size of its text in place of the theme's body size.
func (b Box) FontSize(v float32) Box {
	n := b.N()
	n.FontSize, n.FontSet = v, v > 0
	if n.Kind == kindSelect {
		b.f.sizeSelectList(n)
	}
	return b
}
func (b Box) Weight(v float32) Box {
	n := b.N()
	n.Weight, n.WeightSet = v, true
	return b
}

// LineHeight sets the height of each line of a Text or Paragraph, in pixels: the
// default is the font size plus seven, as in the components.
func (b Box) LineHeight(v float32) Box { b.N().LineH = v; return b }
func (b Box) Bold() Box                { return b.Weight(gfx.WeightSemibold) }
func (b Box) Color(c Color) Box {
	n := b.N()
	n.Color = c
	n.Flags |= flagHasColor
	return b
}

// PlaceholderColor colors the placeholder of an Input or TextArea, as Color
// colors its value text. A zero color keeps the theme's muted foreground.
func (b Box) PlaceholderColor(c Color) Box {
	extra := b.f.Extra(b.i)
	extra.placeholder, extra.placeholderOn = c, true
	return b
}
func (b Box) Muted() Box {
	b.N()
	return b.Color(b.f.Palette.MutedForeground)
}
func (b Box) Mono() Box { b.N().Flags |= flagMono; return b }

// Italic draws a Text in the italic face of its font: the face
// gfx.StyledTextEngine shapes for a gfx.TextStyle whose Italic is set, which the
// width its lines are laid out by is measured in too (Canvas.TextWidthStyle). A
// text is never slanted by a synthetic transform, so a font whose family has no
// italic face and whose engine shapes none stays upright rather than sheared.
func (b Box) Italic() Box { b.N().TextDecor |= textItalic; return b }

// Strike draws a Text with a line through it: one pixel, in the text's color,
// across the middle of each line's box, from the first glyph to the last. It is
// the line components.MarkdownView has drawn for ~~struck~~ text since it learned
// inline styles: a Text keeps its own width and wrapping, so nothing about the
// layout moves when a text is struck. A strike covers the text, not the box the
// text was laid out in, so a Text stretched by its container is struck across its
// glyphs only.
func (b Box) Strike() Box { b.N().TextDecor |= textStrike; return b }

// TabularNums draws a Text with OpenType tabular numerals (gfx.TextStyle.TabularNums)
// so digits share a uniform advance width and numeric columns stay aligned.
// Measurement and wrapping use the same tabular style as painting.
func (b Box) TabularNums() Box { b.N().TextDecor |= textTabularNums; return b }

// IconTransform draws the icon scaled, turned and moved from the box it was laid
// out in, without moving the layout or the hit region: a row keeps its size and
// its target while the glyph moves inside it. Components use it to play the
// short motion a press asks for; see gfx.IconTransform for what it costs to turn
// an icon off the pixel grid.
func (b Box) IconTransform(transform gfx.IconTransform) Box {
	b.N()
	b.f.Extra(b.i).iconTransform = transform
	return b
}

// BindIconHover advances a caller-owned hover gesture for this icon element. The
// element needs a hit region from Hit (or an enclosing interactive row); the
// returned value is the transform the current frame's progress asks for. The
// zero binding, or one without a state, changes nothing.
func (b Box) BindIconHover(hover IconHover) Box {
	b.N()
	return b.IconTransform(hover.Transform(b.f))
}

// MonoFace picks the fixed-pitch family a Mono text is drawn in (gfx.MonoClassic,
// or one installed family named by gfx.MonoFamily); the default is the system's.
func (b Box) MonoFace(Face gfx.MonoFace) Box {
	n := b.N()
	n.Face = Face
	n.Flags |= flagMono
	return b
}

// FontFace picks the proportional font family or stack ([gfx.FontFamily],
// [gfx.FontStack]) a [Frame.Text], [Frame.Wrap] or [Frame.Paragraph] is drawn
// in without changing the interface font; zero follows the interface font.
// Unlike [Box.MonoFace], it does not enable fixed-pitch mode: if [Box.Mono] or
// [Box.MonoFace] is also set, fixed-pitch mode wins and draws in [Node.Face].
// Only Text, Wrap and Paragraph accept FontFace; other elements report it in
// dev builds.
func (b Box) FontFace(face gfx.FontFace) Box {
	b.N().FontFace = face
	return b
}

// Ellipsis keeps a Text to one line and ends it with an ellipsis when it does not
// fit the width it gets, instead of clipping it. It is Paragraph(value, 1).
// A page with EllipsisTooltips, or an EllipsisTooltip on the Text or around it,
// shows the complete value in a tooltip while the pointer rests on the text.
func (b Box) Ellipsis() Box {
	n := b.N()
	n.Flags |= flagWrap
	n.MaxLines = 1
	return b
}
func (b Box) TextCenter() Box { b.N().Flags |= flagTextCenter; return b }

// TextEnd aligns a Text to the end of its direction instead of the start: the right
// edge for left-to-right text, the left edge for Hebrew, Arabic and other right-to-left
// text. A Text starts at its start edge by default, so Hebrew is right-aligned without
// being asked to.
func (b Box) TextEnd() Box { b.N().TextEnd = true; return b }

// TextStart puts a Button's label at the start of the room inside its Pad instead of
// centering it, so a link or a ghost button in a table cell lines up with the text
// around it: the left edge for left-to-right text, the right edge for right-to-left
// text. An icon goes with the label, the pair starting there. A Text is already
// start-aligned, so only a Button needs it.
func (b Box) TextStart() Box { b.N().TextStart = true; return b }

// TextDirection sets the paragraph direction of a Text or Paragraph instead of taking it
// from its first strong character (UAX #9). A paragraph has one direction: every line of
// it, wrapped, is aligned and ordered by it, including a line that starts with a word of
// the other direction.
func (b Box) TextDirection(direction gfx.TextDirection) Box {
	b.N().TextDirection = direction
	return b
}

// Variant gives a button its look among the theme's variants, for one chosen at
// run time; Primary, Secondary, Ghost, Link, Danger, Warning, Success, Info and
// Text name each one. A button has one variant: the last one set replaces the
// ones before it, so a default can be given first and replaced by a condition.
// Outline is a modifier that combines with any variant.
func (b Box) Variant(v style.Variant) Box { return b.setVariant(v) }

// Button variants and sizes.
func (b Box) Primary() Box   { return b.setVariant(style.VariantPrimary) }
func (b Box) Secondary() Box { return b.setVariant(style.VariantSecondary) }
func (b Box) Ghost() Box     { return b.setVariant(style.VariantGhost) }
func (b Box) Link() Box      { return b.setVariant(style.VariantLink) }
func (b Box) Text() Box {
	b.N().AsText = true
	return b
}
func (b Box) Danger() Box  { return b.setVariant(style.VariantDanger) }
func (b Box) Success() Box { return b.setVariant(style.VariantSuccess) }
func (b Box) Info() Box    { return b.setVariant(style.VariantInfo) }
func (b Box) DangerOutline() Box {
	b.setVariant(style.VariantDanger)
	b.N().Outline = true
	return b
}
func (b Box) Outline() Box                   { b.N().Outline = true; return b }
func (b Box) setVariant(v style.Variant) Box { b.N().Variant = v; return b }
func (b Box) XSmall() Box                    { b.N().ButtonSize = style.SizeXSmall; return b }
func (b Box) Small() Box {
	n := b.N()
	n.ButtonSize = style.SizeSmall
	n.Flags |= flagSmall
	return b
}
func (b Box) Large() Box    { b.N().ButtonSize = style.SizeLarge; return b }
func (b Box) IconOnly() Box { b.N().ButtonSize = style.SizeIcon; return b }

// Loading marks a Button or a Switch as busy with what pressing it started: on a button
// a spinner takes the place of its icon, or stands before its label when it has none; on
// a switch it turns on the thumb. Presses are not delivered, and a bound value is not
// flipped, while it is on, so a second press cannot start the work twice. The control
// keeps its look, unlike Disabled, which dims it. Loading(false) is the ordinary control.
//
//	ui.Button("Connect").Loading(m.connecting).Clicked()
//	ui.Switch(&m.forwarding, "Forwarding").Loading(m.applying)
func (b Box) Loading(loading bool) Box {
	n := b.N()
	if n.Kind != KindButton && n.Kind != kindSwitch {
		panic("ui: Loading is for a Button or a Switch")
	}
	n.Loading = loading
	return b
}

// SwitchRecipe gives one Switch its own look, as ButtonRecipe does a Button,
// winning over the page's Styles.Switch. Start from components.SwitchRecipe.
// Other elements ignore it.
//
//	ui.Switch(&m.on, "Running").SwitchRecipe(components.SwitchRecipe)
func (b Box) SwitchRecipe(recipe func(gfx.Theme, gfx.State, float32) style.SwitchLook) Box {
	if n := b.N(); n.Kind == kindSwitch {
		b.f.Extra(b.i).switchRecipe = recipe
	}
	return b
}

// SwitchType shapes a Switch: style.SwitchTypeCircle, the default pill, SwitchTypeRound, a
// rounded rectangle with a square thumb, or SwitchTypeLine, a thin line with a thumb that
// stands out of it. Other elements ignore it.
//
//	ui.Switch(&m.on, "Running").SwitchType(ui.SwitchTypeLine)
func (b Box) SwitchType(kind style.SwitchType) Box {
	if n := b.N(); n.Kind == kindSwitch {
		b.f.Extra(b.i).switchKind = kind
	}
	return b
}

// SwitchText shows checked in a Switch's track while it is on and unchecked while it is off, on
// the side away from the thumb. The track grows to hold it. Other elements ignore it.
//
//	ui.Switch(&m.on, "Running").SwitchText("ON", "OFF")
func (b Box) SwitchText(checked, unchecked string) Box {
	if n := b.N(); n.Kind == kindSwitch {
		extra := b.f.Extra(b.i)
		extra.switchTexts = [2]string{checked, unchecked}
	}
	return b
}

// SwitchIcons draws checked in a Switch's thumb while it is on and unchecked while it is off.
// Other elements ignore it.
func (b Box) SwitchIcons(checked, unchecked gfx.Icon) Box {
	if n := b.N(); n.Kind == kindSwitch {
		b.f.Extra(b.i).switchIcons = [2]gfx.Icon{checked, unchecked}
	}
	return b
}

// ButtonRecipe gives one Button its own look: the function is asked for the colors, radius
// and ring of the button in each state, as PageConfig.Styles.Button is for every button of a
// page, and wins over it. Start from components.ButtonRecipe and change what differs:
//
//	ui.Button("Save").ButtonRecipe(func(t gfx.Theme, v style.Variant, s gfx.State) style.ButtonLook {
//		t.Primary, t.PrimaryForeground = dark, light
//		return components.ButtonRecipe(t, v, s)
//	})
//
// It is for a button whose look is not the theme's; a page that dresses all of them uses Styles,
// and a control with no theme look at all uses ButtonBase. Declare the function once (a
// package-level func or a method value kept in the model), as a closure made in each paint
// allocates. Other elements ignore it.
func (b Box) ButtonRecipe(recipe func(gfx.Theme, style.Variant, gfx.State) style.ButtonLook) Box {
	if n := b.N(); n.Kind == kindButton {
		b.f.Extra(b.i).buttonRecipe = recipe
	}
	return b
}

// Disabled(true) makes a Button, Checkbox, Switch or Tabs inert and dimmed, and an element
// given Hit or HitWith (a Base among them) unavailable to the pointer, the keyboard and
// assistive technology, with the look left to you; Disabled(false)
// makes it enabled again, so a condition is written in the call: `.Disabled(m.count <= 0)`.
func (b Box) Disabled(disabled bool) Box {
	if disabled {
		b.N().Flags |= flagDisabled
	} else {
		b.N().Flags &^= flagDisabled
	}
	return b
}

// Label names a Checkbox or Switch for accessibility.
func (b Box) Label(v string) Box { b.N().Label = v; return b }

// At places a Popup with its top left corner at (x, y), moved if need be to stay
// inside the frame: where a context menu opens, at the pointer.
func (b Box) At(x, y float32) Box {
	n := b.N()
	n.Place, n.Anchor = placeAt, Rect{X: x, Y: y}
	return b
}

// Below places a Popup under anchor, gap pixels away, its left (Start), middle
// (Center) or right (End) edge on the anchor's; if it does not fit under it and fits
// above, it opens above. Above is the same the other way round.
func (b Box) Below(Anchor Rect, Gap float32, align Align) Box {
	n := b.N()
	n.Place, n.Anchor, n.PlaceGap, n.PlaceAlign = placeBelow, Anchor, Gap, align
	return b
}

func (b Box) Above(Anchor Rect, Gap float32, align Align) Box {
	n := b.N()
	n.Place, n.Anchor, n.PlaceGap, n.PlaceAlign = placeAbove, Anchor, Gap, align
	return b
}

// Beside places a Popup to the right of anchor, gap pixels away, its top (Start) or
// bottom (End) edge on the anchor's; it opens on the anchor's left when there is no
// room on the right. It is for a submenu that opens from a row.
func (b Box) Beside(Anchor Rect, Gap float32, align Align) Box {
	n := b.N()
	n.Place, n.Anchor, n.PlaceGap, n.PlaceAlign = placeBeside, Anchor, Gap, align
	return b
}

// Stroke draws a line of the given width around the element without taking any
// room: unlike Border, which is inside the box and eats into the padding, the
// content is laid out as if there were no line.
func (b Box) Stroke(width float32, c Color) Box {
	n := b.N()
	n.BorderWidth = width
	n.Flags |= flagOutline
	b.f.Extra(b.i).border = c
	return b
}

// HitOutset makes the element's pointer region reach beyond its rectangle by the
// given amounts (top, right, bottom, left; negative shrinks it), so a row with an
// inset rounded fill can still be clicked all the way across.
func (b Box) HitOutset(top, right, bottom, left float32) Box {
	b.N()
	b.f.Extra(b.i).hitOut = [4]float32{top, right, bottom, left}
	return b
}

// HitExact makes a styled control's pointer target its laid-out rectangle
// instead of the enlarged desktop target its component paints: a Checkbox in a
// 22x24 slot is clicked across the whole slot, not a 40x32 region around it. The
// painted geometry is unchanged, and it has no effect on controls whose target
// is already their rectangle.
func (b Box) HitExact() Box {
	b.N()
	b.f.Extra(b.i).hitExact = true
	return b
}

// Chosen reports which item this paint is delivering a click on: the option of a
// Segmented control, or the page item of a Pagination. It is false in every other
// paint, like Clicked for the whole control:
//
//	seg := f.Segmented(options, m.theme)
//	if id, ok := seg.Chosen(); ok { m.theme = id }
func (b Box) Chosen() (gfx.ID, bool) {
	n := b.N()
	if b.f.Surface == nil {
		return gfx.ID{}, false
	}
	if n.Flags&flagAlertDialog != 0 {
		spec := &WidgetsOf(b.f).alertDialogs[n.Aux].spec
		for _, id := range [2]gfx.ID{spec.ActionID, spec.CancelID} {
			if !id.IsZero() && b.f.Surface.Clicked(id) {
				return id, true
			}
		}
		return gfx.ID{}, false
	}
	switch n.Kind {
	case kindSegmented:
		for _, option := range WidgetsOf(b.f).segmented[n.Aux].options {
			if b.f.Surface.Clicked(option.ID) {
				return option.ID, true
			}
		}
	case kindPagination:
		for _, item := range b.f.PaginationItems(n) {
			if !item.ID.IsZero() && b.f.Surface.Clicked(item.ID) {
				return item.ID, true
			}
		}
	case kindSplitButton:
		d := &WidgetsOf(b.f).splitButtons[n.Aux]
		for _, id := range [2]gfx.ID{d.primary, d.menu} {
			if !id.IsZero() && b.f.Surface.Clicked(id) {
				return id, true
			}
		}
	}
	return gfx.ID{}, false
}

// BelowBox, AboveBox and BesideBox are Below, Above and Beside for a Popup that hangs
// off another element of the page: the element's rectangle is read when the page is
// laid out, which is the only time it is known (Box.Rect before End is zero).
//
//	filter := f.Button(filterID, "Filter").Outline()
//	f.Popup().BelowBox(filter, 6, ui.End).Children(func() { ... })
func (b Box) BelowBox(Anchor Box, Gap float32, align Align) Box {
	Anchor.N()
	b.Below(Rect{}, Gap, align)
	b.N().AnchorRef = Anchor.i + 1
	return b
}

func (b Box) AboveBox(Anchor Box, Gap float32, align Align) Box {
	Anchor.N()
	b.Above(Rect{}, Gap, align)
	b.N().AnchorRef = Anchor.i + 1
	return b
}

func (b Box) BesideBox(Anchor Box, Gap float32, align Align) Box {
	Anchor.N()
	b.Beside(Rect{}, Gap, align)
	b.N().AnchorRef = Anchor.i + 1
	return b
}

// ChosenIndex is Chosen for a control made by Choice: the index of the clicked label.
func (b Box) ChosenIndex() (int, bool) {
	if b.N().Kind != kindSegmented {
		return 0, false
	}
	id, ok := b.Chosen()
	if !ok {
		return 0, false
	}
	n := b.N()
	for index, option := range WidgetsOf(b.f).segmented[n.Aux].options {
		if option.ID == id {
			return index, true
		}
	}
	return 0, false
}

// ClickModifiers returns the modifier keys held on the click this paint delivers
// on the element: Primary (Command on macOS, Control elsewhere) distinguishes a
// multi-selection click, Shift one that extends it. It is zero outside the paint
// that delivers the click, and for Enter or Space on the element, which are not
// pointer clicks.
func (b Box) ClickModifiers() gfx.Modifiers {
	info, _ := b.clickInfo()
	return info.Modifiers
}

// DoubleClicked reports whether the click this paint delivers on the element was
// the second of a double click.
func (b Box) DoubleClicked() bool {
	info, ok := b.clickInfo()
	return ok && info.DoubleClick()
}

func (b Box) clickInfo() (gfx.ClickInfo, bool) {
	if b.f.Surface == nil || !b.f.Surface.Clicked(b.N().ID) {
		return gfx.ClickInfo{}, false
	}
	return b.f.Surface.ClickInfo()
}

// ScrollWith makes the element's content follow the sideways scroll of the rows of
// list (ListState.RowWidth): a header above the list, whose columns line up with the
// rows. The element is taken out of the flow and placed at the top left of its
// container, moved left by the list's offset; give it the rows' width, and put it in
// a container with the header's height that clips. It follows the rows exactly: a
// negative margin would widen the header instead of moving it.
//
//	ui.Row().Clip().Height(28).Children(func() {
//		ui.Row().Width(m.files.RowWidth).ScrollWith(&m.files).Children(m.columnTitles)
//	})
func (b Box) ScrollWith(list *ListState) Box {
	return b.Absolute().Top(0).Left(-list.ScrollX())
}
