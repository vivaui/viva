package base

import (
	"github.com/vivaui/viva/gfx"
)

// TextLink is a run of a Text, Paragraph or Wrap that is a link: From and To are
// byte offsets into the text the element shows, From inclusive and To exclusive.
// Label is where the link goes (an address), which assistive technology reads as
// the link's description; the run's own words are its name.
type TextLink struct {
	From, To int
	Label    string
}

// textLinkSet is what one text's Links declared: the runs, and the scope their
// identities are numbered in (Scope.At(i) is link i; zero outside a page).
type textLinkSet struct {
	links []TextLink
	scope gfx.Scope
}

// linkSpan is the part of a link one displayed line shows, where it is drawn.
type linkSpan struct {
	link int
	rect Rect
}

// Links makes runs of a Text, Paragraph or Wrap links, as a mail's or a chat's
// prose carries them: each is drawn in the theme's primary color and underlined,
// takes the pointer as a link does (the hand), is a link to assistive technology,
// and is a stop of the Tab order where Enter or Space follows it, in the order
// of the runs. A run that wraps onto several lines is one link. LinkClicked
// reports the link a click or a key followed; what following it means (opening
// an address in the browser) is the application's.
//
//	ui.Wrap(body).Links(m.links)
//	if i, ok := text.LinkClicked(); ok { app.OpenURL(m.links[i].Label) }
//
// The runs are read in the paint that declares them and must not overlap. A run
// outside the text, or empty, is left as text. The words keep their wrapping,
// their selection in a TextSelectionArea and their measure: a link changes how a
// run is drawn, not where. Calling it again replaces the runs; nil removes them.
func (b Box) Links(links []TextLink) Box {
	n := b.N()
	if n.Kind != kindText {
		panic("ui: Links is for a Text, Paragraph or Wrap")
	}
	if len(links) == 0 {
		if n.Ext != 0 {
			b.f.Exts[n.Ext].links = 0
		}
		return b
	}
	set := textLinkSet{links: links}
	if p := b.f.page; p != nil {
		id := p.ControlID(pkLinks)
		set.scope = p.tree.Sub(id.Scope(), id.Name())
	}
	extra := b.f.Extra(b.i)
	if extra.links == 0 {
		b.f.textLinks = append(b.f.textLinks, textLinkSet{})
		extra.links = int32(len(b.f.textLinks))
	}
	b.f.textLinks[extra.links-1] = set
	return b
}

// LinkClicked reports which of the text's Links this paint delivers a click on,
// by the pointer or by Enter or Space on the focused link, and false in every
// other paint. Declare Links before asking.
func (b Box) LinkClicked() (int, bool) {
	set, ok := b.f.linkSet(b.N())
	if !ok || set.scope.IsZero() || b.f.Surface == nil {
		return 0, false
	}
	i, ok := b.f.Surface.ClickedIn(set.scope)
	return i, ok && i < len(set.links)
}

func (f *Frame) linkSet(n *Node) (textLinkSet, bool) {
	if n.Ext == 0 || f.Exts[n.Ext].links == 0 {
		return textLinkSet{}, false
	}
	return f.textLinks[f.Exts[n.Ext].links-1], true
}

// beginLinks starts the paint of a text with links: no link has declared its
// hit yet, so the first line each appears on is its Tab stop.
func (f *Frame) beginLinks(set textLinkSet) {
	f.linkStops = f.linkStops[:0]
	for range set.links {
		f.linkStops = append(f.linkStops, false)
	}
}

// paintLinkedLabel draws one displayed line of a text with links: offset is
// where the line starts in n.Text. The words outside the links are drawn as the
// text is, those inside in the link color with an underline, and each link's
// part of the line is its hit.
func (f *Frame) paintLinkedLabel(n *Node, set textLinkSet, value string, offset int, bounds Rect, style gfx.TextStyle, alignment gfx.Alignment) {
	c := f.Surface
	end := offset + len(value)
	origin := c.LabelOrigin(value, bounds, style, alignment)
	spans := f.linkSpans[:0]
	var storage [4]gfx.TextSpan
	for i, l := range set.links {
		from, to := max(l.From, offset, 0), min(l.To, end, len(n.Text))
		if from >= to {
			continue
		}
		for _, s := range c.TextSelectionStyle(storage[:0], value, style, from-offset, to-offset) {
			spans = append(spans, linkSpan{link: i, rect: Rect{X: origin + s.X, Y: bounds.Y, Width: s.Width, Height: bounds.Height}})
		}
	}
	f.linkSpans = spans
	if len(spans) == 0 {
		c.LabelAligned(value, bounds, style, alignment)
		return
	}
	// Left to right, so the words between the links are the gaps between them.
	for i := 1; i < len(spans); i++ {
		for j := i; j > 0 && spans[j].rect.X < spans[j-1].rect.X; j-- {
			spans[j], spans[j-1] = spans[j-1], spans[j]
		}
	}
	// A glyph that overhangs its advance (an italic) is drawn by both sides of a
	// boundary, each clipped to its own: no part of it is drawn twice.
	reach := bounds.Height + style.Size
	left := min(bounds.X, origin) - reach
	for _, s := range spans {
		if s.rect.X > left {
			c.Clip(Rect{X: left, Y: bounds.Y, Width: s.rect.X - left, Height: bounds.Height})
			c.LabelAligned(value, bounds, style, alignment)
			c.Unclip()
		}
		left = max(left, s.rect.X+s.rect.Width)
	}
	if right := max(bounds.X+bounds.Width, origin+c.TextWidthStyle(value, style)) + reach; right > left {
		c.Clip(Rect{X: left, Y: bounds.Y, Width: right - left, Height: bounds.Height})
		c.LabelAligned(value, bounds, style, alignment)
		c.Unclip()
	}
	color := fade(f.Palette.Primary, f.Opacity)
	underline := c.LabelBaseline(bounds, style) + max(1, style.Size/14)
	for _, s := range spans {
		id := gfx.ID{}
		if !set.scope.IsZero() {
			id = set.scope.At(s.link)
		}
		look := color
		if !id.IsZero() && c.Hovered() == id {
			look = color.Mix(fade(f.Palette.Foreground, f.Opacity), 0.25)
		}
		linked := style
		linked.Color = look
		c.Clip(s.rect)
		c.LabelAligned(value, bounds, linked, alignment)
		c.Unclip()
		c.Fill(Rect{X: s.rect.X, Y: underline, Width: s.rect.Width, Height: 1}, look)
		if id.IsZero() {
			continue
		}
		l := set.links[s.link]
		// A link that wraps is one link: its first part is the Tab stop and the
		// name assistive technology reads; the others only take the pointer.
		first := !f.linkStops[s.link]
		f.linkStops[s.link] = true
		name := n.Text[max(l.From, 0):min(l.To, len(n.Text))]
		c.HitWithOptions(id, s.rect, name, gfx.HitOptions{
			Role: gfx.RoleLink, Cursor: gfx.PointerCursorHand, Description: l.Label,
			SkipTab: !first, Presentational: !first,
		})
		if first && c.FocusVisible() == id {
			ring := f.Palette.Ring.WithAlpha(0.6)
			c.RoundedBorder(Rect{X: s.rect.X - 2, Y: s.rect.Y, Width: s.rect.Width + 4, Height: s.rect.Height}, 3, 2, fade(ring, f.Opacity), Color{})
		}
	}
}
