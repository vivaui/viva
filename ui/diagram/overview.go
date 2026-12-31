package diagram

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// overview is the small picture of the whole diagram.
type overview struct {
	ui.Handlers
	draw   func(*ui.DrawContext)
	colors OverviewColors
	// scale is that of the picture, and origin where the diagram begins in it.
	scale   float32
	origin  gfx.Point
	holding bool
}

// OverviewColors are the colors of the boxes, and of the part that is not in view.
type OverviewColors struct {
	Node, Shade gfx.Color
}

// Overview declares a picture of the whole diagram with the part in view. A press or a drag
// on it moves the view there, and the wheel zooms. Declare it after the diagram, and give it
// a size and a background.
func (d *Diagram) Overview(label string, colors OverviewColors) ui.Box {
	o := &d.chart
	if o.draw == nil {
		o.draw = d.drawOverview
		o.Pointer, o.Scroll = d.pressOverview, d.wheelOverview
	}
	o.colors = colors
	return ui.Control(label, &o.Handlers).TabStop(false).Draw(o.draw)
}

func (d *Diagram) drawOverview(context *ui.DrawContext) {
	o, r := &d.chart, context.Rect
	if d.spec == nil || d.scroll == nil {
		return
	}
	size, zoom := d.spec.size(), d.Zoom()
	size.Width, size.Height = max(size.Width, d.scroll.ViewportWidth/zoom), max(size.Height, d.scroll.Viewport/zoom)
	o.scale = min(r.Width/size.Width, r.Height/size.Height)
	o.origin = gfx.Point{X: r.X + (r.Width-size.Width*o.scale)/2, Y: r.Y + (r.Height-size.Height*o.scale)/2}
	canvas := context.Canvas
	canvas.Clip(r)
	for i, node := range d.spec.Nodes {
		color := o.colors.Node
		if i+1 == d.chosen {
			color = d.spec.ChosenColor
		}
		b := node.Bounds
		canvas.Fill(gfx.Rect{X: o.origin.X + b.X*o.scale, Y: o.origin.Y + b.Y*o.scale, Width: max(b.Width*o.scale, 1), Height: max(b.Height*o.scale, 1)}, color)
	}
	left, top := o.origin.X+d.scroll.OffsetX/zoom*o.scale, o.origin.Y+d.scroll.Offset/zoom*o.scale
	right, bottom := left+d.scroll.ViewportWidth/zoom*o.scale, top+d.scroll.Viewport/zoom*o.scale
	for _, shade := range []gfx.Rect{
		{X: r.X, Y: r.Y, Width: r.Width, Height: top - r.Y}, {X: r.X, Y: bottom, Width: r.Width, Height: r.Y + r.Height - bottom},
		{X: r.X, Y: top, Width: left - r.X, Height: bottom - top}, {X: right, Y: top, Width: r.X + r.Width - right, Height: bottom - top},
	} {
		if shade.Width > 0 && shade.Height > 0 {
			canvas.Fill(shade, o.colors.Shade)
		}
	}
	canvas.Unclip()
}

func (d *Diagram) pressOverview(event gfx.PointerEvent) gfx.EventResult {
	o := &d.chart
	switch {
	case event.Kind == gfx.PointerDown && event.Button == gfx.PointerButtonPrimary:
		o.holding = true
	case event.Kind == gfx.PointerMove && o.holding:
	case (event.Kind == gfx.PointerUp || event.Kind == gfx.PointerExit) && o.holding:
		o.holding = false
		return gfx.EventResult{Handled: true, Repaint: true}
	default:
		return gfx.EventResult{}
	}
	if d.scroll == nil || o.scale <= 0 {
		return gfx.EventResult{}
	}
	zoom := d.Zoom()
	d.scroll.ScrollToX(min(max((event.X-o.origin.X)/o.scale*zoom-d.scroll.ViewportWidth/2, 0), d.scroll.MaxX()))
	d.scroll.ScrollTo(min(max((event.Y-o.origin.Y)/o.scale*zoom-d.scroll.Viewport/2, 0), d.scroll.Max()))
	return gfx.EventResult{Handled: true, Repaint: true}
}

func (d *Diagram) wheelOverview(event gfx.ScrollEvent) gfx.EventResult {
	d.ZoomTo(d.Zoom() * wheelFactor(event))
	return gfx.EventResult{Handled: true, Repaint: true}
}
