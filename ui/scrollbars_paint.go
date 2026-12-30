package ui

import (
	"github.com/vivaui/viva/base"
	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
)

// paintScrollbars draws the bars of a ScrollArea declared with Scrollbars over its
// edges, as the thin overlay bars of components.ScrollArea, and moves the area by a
// drag on them. The bars measure the area with its padding: the content and the
// viewport each with the area's insets, so the thumb travels the area's Max and MaxX.
func paintScrollbars(f *Frame, n *Node, s *ScrollState) {
	bounds := n.Rect
	var layout *base.TextareaLayout
	var content gfx.Size
	var trackInset gfx.Insets
	if n.Kind == KindTextarea {
		layout = base.WidgetsOf(f).GetTextareas()[n.Aux].Layout
		// Use the row viewport, including its right padding for the
		// scrollbar, keeping the count and any addons out of the track.
		bounds = layout.Content
		inner := f.ContentRect(n)
		bounds.Width += max(0, n.Rect.X+n.Rect.Width-n.BorderWidth-(inner.X+inner.Width))
		content.Height = float32(len(layout.Rows)) * layout.LineHeight
		s.Content, s.Viewport, s.ViewportWidth, s.Offset = content.Height, bounds.Height, bounds.Width, layout.Scroll
		if s.Max() == 0 {
			return
		}
	} else {
		xs, xe := n.Inset(AxisX)
		ys, ye := n.Inset(AxisY)
		trackInset = s.GetContentInset()
		xs += trackInset.Left
		xe += trackInset.Right
		ys += trackInset.Top
		ye += trackInset.Bottom
		content = gfx.Size{Width: s.ContentWidth + xs + xe, Height: s.Content + ys + ye}
	}
	parts := f.Surface.Tree().Sub(s.ID.Scope(), s.ID.Name())
	vertical, horizontal := parts.At(0), parts.At(1)
	if !s.GetVerticalID().IsZero() {
		vertical = s.GetVerticalID()
	}
	if !s.GetHorizontalID().IsZero() {
		horizontal = s.GetHorizontalID()
	}
	verticalLabel, horizontalLabel := "Vertical scrollbar", "Horizontal scrollbar"
	if s.GetVerticalLabel() != "" {
		verticalLabel = s.GetVerticalLabel()
	}
	if s.GetHorizontalLabel() != "" {
		horizontalLabel = s.GetHorizontalLabel()
	}
	size := s.GetBarSize()
	if size <= 0 && f.GetPage() != nil {
		size = f.GetPage().GetConfig().ScrollbarSize
	}
	barStyle := s.GetBarStyle()
	if f.GetPage() != nil {
		defaults := f.GetPage().GetConfig().BarStyle
		if barStyle.Size == 0 {
			barStyle.Size = defaults.Size
		}
		if barStyle.HoverSize == 0 {
			barStyle.HoverSize = defaults.HoverSize
		}
		if barStyle.Inset == 0 {
			barStyle.Inset = defaults.Inset
		}
		if barStyle.MinThumb == 0 {
			barStyle.MinThumb = defaults.MinThumb
		}
	}
	// A scroll area without a Page has no pointer to rest on it: a view's bars
	// stay revealed, as they did before pages tracked the pointer. With one, the
	// bars are revealed while the pointer is over the area or a bar is dragged,
	// and stay revealed for a moment after the pointer leaves or the view moves,
	// fading out as they go.
	theme, revealed := f.Palette, float32(1)
	if f.GetPage() != nil {
		if !s.GetBarSeen() {
			// An area first painted with an offset already set is not moving:
			// only a change seen across two paints lights the bars.
			s.SetBarSeenTime(true)
			s.SetBarOffset(s.Offset)
			s.SetBarOffsetXValue(s.OffsetX)
		}
		// The clock is read only while a view moves or a bar lingers: an area at
		// rest paints the same at any time, and a scope that holds it is cached.
		if s.Offset != s.GetBarOffset() || s.OffsetX != s.GetBarOffsetX() {
			now := f.Surface.Now()
			s.SetBarOffset(s.Offset)
			s.SetBarOffsetXValue(s.OffsetX)
			s.SetBarSinceTime(now)
			s.SetBarLit(true)
		}
		target := float32(0)
		switch {
		case s.GetBarsAlways() || s.GetDragging() || f.GetPage().PointerOver(bounds):
			target = 1
		case s.GetBarLit():
			if remaining := ScrollbarLinger - (f.Surface.Now() - s.GetBarSince()); remaining > 0 {
				target = 1
				f.Surface.RequestFrameIn(remaining)
			} else {
				s.SetBarLit(false)
			}
		}
		if target > 0 {
			// The bars appear at once; only their leaving is animated.
			revealed = f.Surface.Animate(vertical, SlotScrollbarFade, target, gfx.Motion{})
		} else {
			revealed = f.Surface.Animate(vertical, SlotScrollbarFade, target, gfx.DefaultMotion())
		}
		theme.Border.Alpha *= revealed
		theme.MutedForeground.Alpha *= revealed
	}
	area := components.BeginScrollArea(f.Surface, theme, bounds, content).
		Offset(s.OffsetX, s.Offset).
		Bars(barStyle).
		ScrollbarSize(size).
		TrackInset(trackInset).
		HoverScrollbars(revealed > 0.001).
		VerticalScrollbar(vertical, verticalLabel, s.GetVerticalValue()).
		HorizontalScrollbar(horizontal, horizontalLabel, s.GetHorizontalValue())
	geometry := area.Geometry()
	if geometry.MaxOffsetY > 0 {
		f.DragScrollbar(s, vertical, geometry, AxisY)
		if layout != nil {
			layout.ScrollBy(s.Offset - layout.Scroll)
		}
	}
	if geometry.MaxOffsetX > 0 {
		f.DragScrollbar(s, horizontal, geometry, AxisX)
	}
	area.EndContent()
}
