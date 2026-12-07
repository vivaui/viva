package base

import "github.com/vivaui/viva/gfx"

// An element changes with the pointer and the keyboard through three looks, each a
// Look listing only what differs from how the element is drawn at rest:
//
//	f.Row().Pad(8).Radius(8).Hit(id, "Open").Transition().
//		Hover(ui.Look{}.Background(theme.Hover)).
//		Pressed(ui.Look{}.Background(theme.Muted)).
//		Focus(ui.Look{}.Ring(theme.Metrics.FocusRing(), ring))
//
// Hover applies while the pointer is over the element, Pressed while it is held
// down, Focused while the keyboard has it however it got there, and Focus while the keyboard has it and the focus is to be seen (the way
// :focus-visible does, so a click does not draw a ring). The element must have
// the identity those states are tracked by (Hit, or a control that has one), which
// is also what makes it focusable unless HitWith says gfx.HitOptions.SkipFocus. A
// look on an element with no identity changes nothing.
//
// Looks combine field by field in the order Focus, Hover, Pressed, so a focused row
// that is also hovered shows the ring of the one and the fill of the other, and
// Pressed wins over Hover where both say something about the same field.
//
// StateFrom makes an element follow the state of another instead of its own, so
// a pencil that appears when its row is hovered, or an icon that takes the row's
// color, is declared on the pencil and the icon. The row's state takes in what it
// holds, so the pencil stays while the pointer is on it:
//
//	row := f.Row().Hit(id, "Host")
//	row.Children(func() {
//		f.Text(name)
//		f.Icon(edit).Opacity(0).StateFrom(row).Hover(ui.Look{}.Opacity(1))
//	})
//
// Transition fades between the looks over the theme's motion (TransitionWith takes
// another), the way a control does; without it they change at once. A reversed
// transition starts from what is shown. The elements that follow one element share
// its timeline, so give them the same motion.

// Look is how an element differs from its resting look in one state. The zero Look
// changes nothing; each method sets one thing, and what was not set is left as it
// is. A Look is a small value to build where it is used.
type Look struct {
	set                        lookFields
	lookBackground, lookBorder Color
	lookColor, lookRing        Color
	lookRingWidth, lookOpacity float32
	lookShadow                 gfx.ShadowLevel
	lookDashed                 bool
}

type lookFields uint8

const (
	lookBackground lookFields = 1 << iota
	lookBorder
	lookDashed
	lookColor
	lookRing
	lookShadow
	lookOpacity
)

// Background replaces the fill of the element. A gradient is painted over the fill,
// so a Look that changes the fill of an element that has one changes only what
// shows through the gradient.
func (l Look) Background(c Color) Look {
	l.set, l.lookBackground = l.set|lookBackground, c
	return l
}

// Border replaces the color of the element's border, which must have been given a
// width by Border; a border of Color{} at rest is one that appears.
func (l Look) Border(c Color) Look {
	l.set, l.lookBorder = l.set|lookBorder, c
	return l
}

// Dashed switches between the dashed and solid border when this look applies.
// Unlike colors and opacity, a pattern does not blend part way through a transition;
// it changes when the transition is half done.
func (l Look) Dashed(dashed bool) Look {
	l.set, l.lookDashed = l.set|lookDashed, dashed
	return l
}

// Color replaces the color of a Text or the tint of an Icon.
func (l Look) Color(c Color) Look {
	l.set, l.lookColor = l.set|lookColor, c
	return l
}

// Ring draws a line of the given width around the outside of the element, as Ring
// does for the element at rest. Over an element with no ring it fades in.
func (l Look) Ring(width float32, c Color) Look {
	l.set, l.lookRingWidth, l.lookRing = l.set|lookRing, width, c
	return l
}

// Shadow replaces the element's shadow with that level of the elevation scale.
// Shadows do not blend: during a Transition the new one appears halfway.
func (l Look) Shadow(level gfx.ShadowLevel) Look {
	l.set, l.lookShadow = l.set|lookShadow, level
	return l
}

// Opacity replaces the element's opacity, 0 to 1, as Box.Opacity does.
func (l Look) Opacity(v float32) Look {
	l.set, l.lookOpacity = l.set|lookOpacity, min(max(v, 0), 1)
	return l
}

// stateLooks is what Hover, Pressed, Focus, StateFrom and Transition declared on
// one element.
type stateLooks struct {
	hover, pressed, focus, Focused Look
	follow                         int32 // 1 + the element whose state is followed, or 0 for its own
	motion                         gfx.Motion
	animated                       bool
}

// The slots of the transitions of an element's states, among the animated values
// the canvas keeps for its identity. They are far from the small numbers the
// components use for the controls that share an identity with an element.
const (
	slotHover uint8 = 250 + iota
	slotPressed
	slotFocus
	slotFocused
)

func (b Box) States() *stateLooks {
	b.N()
	extra := b.f.Extra(b.i)
	if extra.States == 0 {
		b.f.States = append(b.f.States, stateLooks{})
		extra.States = int32(len(b.f.States))
	}
	return &b.f.States[extra.States-1]
}

// Hover is how the element looks while the pointer is over it.
func (b Box) Hover(look Look) Box { b.States().hover = look; return b }

// Pressed is how the element looks while it is held down.
func (b Box) Pressed(look Look) Box { b.States().pressed = look; return b }

// Focus is how the element looks while the keyboard has it and the focus is
// visible, which is after the keyboard moved it there and not after a click.
func (b Box) Focus(look Look) Box { b.States().focus = look; return b }

// AutoFocus gives the element the keyboard focus in the paint it first appears
// in: the search field of a page as it opens, the first field of a form when it is
// shown. It is asked once: when the user moves the focus away it stays away, and the
// element takes it again only after it was gone for a paint and came back. One
// element of a page asks for it at a time (the last declared wins). The element
// needs an identity: a control, or a container after Hit. Not inside a Memo, whose
// copies are not declared.
//
//	ui.TextField(c, &m.query, "Search", "").AutoFocus()
//
// A request made while handling a click or a shortcut takes effect in the
// repaint that follows it, as Canvas.RequestFocus says.
//
// In a page embedded with gfx.Embed, the request stays on the view's canvas; the
// host adopts it with gfx.Canvas.AdoptEmbedded when the view should take the
// keyboard for the host.
func (b Box) AutoFocus() Box {
	if b.f.memoDepth > 0 {
		panic("ui: AutoFocus in a Memo: a copied part is not declared, so it would take the focus again when it is; declare it outside the Memo")
	}
	id := b.N().ID
	if id.IsZero() {
		panic("ui: AutoFocus needs an element with an identity: a control, or a container given Hit before AutoFocus")
	}
	if b.f.Surface != nil {
		b.f.Surface.RequestFocus(id)
	}
	return b
}

// RequestFocus asks to focus this element for the current action, even if its
// AutoFocus declaration was already honored. Call it only in an event handler
// or when consuming state set by one, not on every paint.
func (b Box) RequestFocus() Box {
	if b.f.memoDepth > 0 {
		panic("ui: RequestFocus in a Memo: a copied part cannot request focus")
	}
	id := b.N().ID
	if id.IsZero() {
		panic("ui: RequestFocus needs an element with an identity")
	}
	if b.f.Surface != nil {
		b.f.Surface.RequestFocusOnce(id)
	}
	return b
}

// Focused is how the element looks while the keyboard has it, however it got there: a click
// on a text field focuses it without making the focus visible, and a field that is being typed
// into still reads as the one with the keyboard (CSS's :focus, where Focus is :focus-visible).
// A container that takes its look from the field inside it follows that field with StateFrom.
// Focused applies first, so a Focus look, which is the stronger statement, wins over it where
// both say something about the same field.
func (b Box) Focused(look Look) Box { b.States().Focused = look; return b }

// StateFrom makes the element take its Hover, Pressed and Focus looks, and the
// timeline of its Transition, from the state of container instead of its own, so
// that what is inside a row changes with the row. The container's state takes in
// what it holds, as StateWithin says: a row stays hovered while the pointer is on
// a button in it, and focused while the keyboard is. The container needs an
// identity to be followed; HitWith with gfx.HitOptions.Presentational gives a row
// one that only takes the pointer.
func (b Box) StateFrom(container Box) Box { b.States().follow = container.i + 1; return b }

// Transition fades the element between its looks over the theme's Transition
// motion; TransitionWith does it over another. An idle element schedules nothing.
func (b Box) Transition() Box {
	b.N()
	return b.TransitionWith(b.f.Palette.Transition)
}

func (b Box) TransitionWith(motion gfx.Motion) Box {
	states := b.States()
	states.motion, states.animated = motion, true
	return b
}

// Glide makes the element, with everything inside it, slide to a new place when
// the layout moves it, over motion: a tab whose neighbour closed, a row dropped
// into a list. The layout is not animated and the element is hit where it is
// painted, which the last frame's place is until it arrives. An element needs a
// stable ID to glide, as a Transition does; one painted for the first time is
// simply there, and a canvas without a frame clock, or under reduced motion,
// places it at once. An idle element schedules nothing.
//
// scrolled is how far the content around the element is scrolled by something
// the framework does not own, such as tabs the application shifts sideways: a
// scroll is not a move, so the element's place is measured less it. Pass the
// zero Point where nothing scrolls.
func (b Box) Glide(motion gfx.Motion, scrolled gfx.Point) Box {
	b.N()
	extra := b.f.Extra(b.i)
	extra.glide, extra.glided, extra.glideScroll = motion, true, scrolled
	return b
}

// Pose moves, scales, turns and fades the element, with everything inside it, to
// pose about its centre, over motion: a card lifted by the pointer, a chevron
// turned half way round, a row set a few pixels aside. The layout is not
// changed and the frames that move it only paint; the element is hit where it is
// drawn. The zero Pose is the element as laid out. It starts at its first pose,
// so one that appears does not move in, and keeps the velocity of a pose that
// changes on the way. The element needs a stable ID (a Hit, or a Key in a List);
// a canvas without a frame clock and a session under reduced motion show the
// pose at once. See gfx.Pose for what turning does to each kind of paint.
func (b Box) Pose(pose gfx.Pose, motion gfx.Motion) Box {
	b.N()
	extra := b.f.Extra(b.i)
	extra.pose, extra.poseMotion, extra.posed = pose, motion, true
	return b
}

// Presence gives the element an entrance and an exit, as a dialog has: it fades
// and moves in the first time it is painted, and when it is no longer painted
// the canvas keeps drawing its last frame, fading and moving it out, until it is
// gone. The leaving element is only a picture: it has no hit regions, focus or
// accessibility node, and the layout no longer gives it room, so the elements
// after it close up at once, or glide if they have Glide. The element needs a
// stable ID (a Hit, or a Key in a List); one without has no exit. A canvas
// without a frame clock and a session under reduced motion paint it and drop it
// without motion.
func (b Box) Presence(presence gfx.Presence) Box {
	b.N()
	extra := b.f.Extra(b.i)
	extra.presence, extra.presenced = presence, true
	return b
}

// Opacity draws the element and everything inside it with its colors' opacity
// multiplied by v, 0 to 1: its fill, border, shadow, ring, text, icons and the
// controls inside it, which are painted with a theme faded the same way. The
// opacity of an element inside one is the product of both. Each color is faded,
// not the picture they make, so where two of them overlap one shows through the
// other. A faded element is still laid out, hit and focused: an element at 0 is
// invisible and clickable. An Image is not faded.
func (b Box) Opacity(v float32) Box {
	b.N()
	b.f.Extra(b.i).fade = 1 - min(max(v, 0), 1)
	return b
}

// Ring draws a line of the given width around the outside of the element, hugging
// its rounded corners, without taking room: a focus ring for a control that has no
// ring of its own, the way a 3 pixel ring-ring/50 is drawn. It is painted outside
// the element's rectangle, so a Clip on a container around it cuts it, and not
// inside it as Stroke is.
func (b Box) Ring(width float32, c Color) Box {
	b.N()
	extra := b.f.Extra(b.i)
	extra.ringWidth, extra.ring = width, c
	return b
}

// Angle is a direction of a gradient, in degrees clockwise from pointing up, as in
// CSS: ToRight runs from the left edge to the right one. The diagonals are
// 45 degree angles: on an element that is not square the gradient line is still
// at that angle, not toward the corner.
type Angle float32

const (
	ToTop         Angle = 0
	ToTopRight    Angle = 45
	ToRight       Angle = 90
	ToBottomRight Angle = 135
	ToBottom      Angle = 180
	ToBottomLeft  Angle = 225
	ToLeft        Angle = 270
	ToTopLeft     Angle = 315
)

// gradient is a gradient of an element: stops[first:first+count] of the frame.
type gradient struct {
	angle        Angle
	First, count int32
}

// Gradient fills the element, with its corners, with a gradient from one color to
// another in the direction given. It is painted over the Background and under the
// Border, as CSS paints a background image.
func (b Box) Gradient(angle Angle, from, to Color) Box {
	return b.GradientStops(angle, gfx.Stop(0, from), gfx.Stop(1, to))
}

// GradientStops is Gradient through any number of colors, each at a position along
// the line from 0 to 1 (see gfx.Canvas.FillGradient). The stops are copied.
//
//	f.Row().Radius(12).GradientStops(ui.ToBottomRight, gfx.Stop(0, a), gfx.Stop(0.6, b), gfx.Stop(1, c))
func (b Box) GradientStops(angle Angle, Stops ...gfx.GradientStop) Box {
	b.N()
	if len(Stops) == 0 {
		return b
	}
	f := b.f
	f.Gradients = append(f.Gradients, gradient{angle: angle, First: int32(len(f.Stops)), count: int32(len(Stops))})
	f.Stops = append(f.Stops, Stops...)
	f.Extra(b.i).gradient = int32(len(f.Gradients))
	return b
}

// resolved is how an element is drawn this frame: what it is at rest with its
// looks applied.
type resolved struct {
	Background, border, Color, ring Color
	ringWidth, Opacity              float32
	shadow                          gfx.ShadowLevel
	dashed                          bool
	// borderWidth is the width the border is drawn at: the element's own, or a themed
	// control's recipe's, which never takes room. splitBorder says to paint the fill
	// and then the line over it even where one shape could paint both.
	borderWidth float32
	splitBorder bool
	// ringFilled paints the ring as a disc under an element whose opaque background
	// covers its middle rather than as a line around it, and a nonzero ringLine is the
	// width the line is drawn at: how a control's recipe draws its focus ring over an
	// opaque page and over a translucent one.
	ringFilled bool
	ringLine   float32
	// ringRadius is the outer corner radius of the ring when its recipe gives one, as a
	// round halo around a small square box needs; zero follows the element's radius.
	ringRadius float32
}

func (f *Frame) resolve(n *Node, Extra *Extra) resolved {
	s := resolved{
		Background: n.Background, border: Extra.border, Color: n.Color, ring: Extra.ring,
		ringWidth: Extra.ringWidth, Opacity: 1 - Extra.fade, shadow: Extra.shadow, dashed: Extra.borderDashed,
		borderWidth: n.BorderWidth,
	}
	if n.Flags&flagThemed != 0 {
		f.themedDefaults(n, Extra, &s)
	} else if f.hasInherited && n.Flags&flagHasColor == 0 && (n.Kind == kindText || n.Kind == kindIcon) {
		// What a themed button holds takes the color its recipe gives its label, in every
		// state, unless the content has a color of its own.
		s.Color = f.inherited
	}
	if Extra.States == 0 {
		return s
	}
	looks := &f.States[Extra.States-1]
	source := n.ID
	if looks.follow != 0 {
		source = f.Nodes[looks.follow-1].ID
	}
	if source.IsZero() {
		return s
	}
	canvas := f.Surface
	focus, hover, pressed := target(canvas.FocusVisible() == source), target(canvas.Hovered() == source), target(canvas.Pressed() == source)
	focused := target(canvas.Focused() == source)
	if looks.follow != 0 {
		// A followed container is hovered, pressed or focused while anything in it is.
		within := f.stateWithin(looks.follow - 1)
		focus, hover, pressed = target(within.FocusVisible), target(within.Hovered), target(within.Pressed)
		focused = target(within.Focused)
	}
	if f.Disabled(n) {
		hover, pressed = 0, 0
		if !Extra.hit.FocusableWhenDisabled {
			focus, focused = 0, 0
		}
	}
	if looks.animated {
		focused = canvas.Animate(source, slotFocused, focused, looks.motion)
		focus = canvas.Animate(source, slotFocus, focus, looks.motion)
		hover = canvas.Animate(source, slotHover, hover, looks.motion)
		pressed = canvas.Animate(source, slotPressed, pressed, looks.motion)
	}
	s.apply(&looks.Focused, focused)
	s.apply(&looks.focus, focus)
	s.apply(&looks.hover, hover)
	s.apply(&looks.pressed, pressed)
	return s
}

func target(on bool) float32 {
	if on {
		return 1
	}
	return 0
}

// apply moves what look sets toward it by progress, 0 to 1.
func (s *resolved) apply(look *Look, progress float32) {
	if progress <= 0 || look.set == 0 {
		return
	}
	if look.set&lookBackground != 0 {
		s.Background = s.Background.Mix(look.lookBackground, progress)
	}
	if look.set&lookBorder != 0 {
		s.border = s.border.Mix(look.lookBorder, progress)
	}
	if look.set&lookDashed != 0 && progress >= 0.5 {
		s.dashed = look.lookDashed
	}
	if look.set&lookColor != 0 {
		s.Color = s.Color.Mix(look.lookColor, progress)
	}
	if look.set&lookRing != 0 {
		if s.ringWidth <= 0 {
			s.ring, s.ringWidth = Color{}, look.lookRingWidth // a ring that was not there fades in at its width
		}
		s.ring = s.ring.Mix(look.lookRing, progress)
		s.ringWidth = gfx.Lerp(s.ringWidth, look.lookRingWidth, progress)
	}
	if look.set&lookShadow != 0 && progress >= 0.5 {
		s.shadow = look.lookShadow
	}
	if look.set&lookOpacity != 0 {
		s.Opacity = gfx.Lerp(s.Opacity, look.lookOpacity, progress)
	}
}

func fade(c Color, Opacity float32) Color {
	c.Alpha *= Opacity
	return c
}

// paintRing draws the ring around r, outside it.
func (f *Frame) paintRing(r Rect, Radius float32, s *resolved) {
	color := fade(s.ring, f.Opacity)
	if s.ringWidth <= 0 || color.Alpha <= 0 {
		return
	}
	w := s.ringWidth
	outer := Rect{X: r.X - w, Y: r.Y - w, Width: r.Width + 2*w, Height: r.Height + 2*w}
	if s.ringRadius > 0 {
		Radius = s.ringRadius
	} else if Radius > 0 {
		Radius += w
	}
	switch {
	case s.ringFilled && s.Background.Alpha*f.Opacity >= 1:
		// The surface covers the middle of the disc, leaving the halo outside it.
		f.Surface.Rounded(outer, Radius, color)
	case s.ringLine > 0:
		f.Surface.RoundedOutline(outer, Radius, s.ringLine, color)
	default:
		// Nothing over the middle (a ghost or link button's transparent surface, or a
		// disabled one) would cover a disc: the halo is only its line.
		f.Surface.RoundedOutline(outer, Radius, w, color)
	}
}

// paintGradient draws the gradient of an element over its whole rectangle.
func (f *Frame) paintGradient(n *Node, Extra *Extra) {
	g := f.Gradients[Extra.gradient-1]
	stops := f.Stops[g.First : g.First+g.count]
	if f.Opacity < 1 {
		stops = append(f.paintStops[:0], stops...)
		f.paintStops = stops
		for i := range stops {
			stops[i].Color = fade(stops[i].Color, f.Opacity)
		}
	}
	f.Surface.FillGradient(n.Rect, n.Radius, float32(g.angle), stops)
}
