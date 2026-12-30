package base

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/style"
)

// A row builder can read arbitrary Go data. Run it on every declaration,
// then compare the resulting paint inputs, including the accessible option
// and the leaf's actual placement. Only a run of pure, unadorned options
// is eligible. Each run owns one span, never one display list per row.
type optionInk struct {
	face                                  gfx.FontFace
	option                                listOption
	id, child                             gfx.ID
	name, label                           string
	row, rect                             Rect
	padding                               [4]float32
	height, natural, weight, size, radius float32
	color                                 Color
	kind                                  Kind
	variant                               style.Variant
	button                                style.Size
	start, outline, asText, weightSet     bool
}

type optionPaint struct {
	span    gfx.Span
	rows    []optionInk
	surface *gfx.Canvas
	env     rowEnvironment
	gen     uint32
}

func (cache *optionPaint) discard() {
	clear(cache.rows)
	*cache = optionPaint{rows: trimFlexCapacity(cache.rows[:0])}
}

func (f *Frame) paintOptions(area *Node, c *gfx.Canvas) bool {
	cache := &f.scratch.optionPaints[area.Aux-1]
	if c == nil || f.page == nil || f.area != nil || f.noCull != 0 || f.hasInherited || f.Opacity != 1 ||
		area.Flags&flagDisabled != 0 || area.OutOfFlow != 0 || controlPainters[kindContainer] != nil ||
		c.Posing() || c.ClipRadius() != 0 || f.ellipsis.on || f.styles != nil && f.styles.Button != nil ||
		f.page.checkingMemos() || paintAll || declareEveryPaint {
		cache.discard()
		return false
	}
	env := rowEnvironment{area.Rect, f.page.themeEpoch, c.PixelScale(), c.FontGeneration()}
	same := cache.surface == c && env == cache.env
	hovered, pressed, focused, _ := c.Interaction()
	kept := same && f.reusing && cache.gen == f.gen && len(cache.rows) > 0
	if kept {
		for i := range cache.rows {
			r := &cache.rows[i]
			if r.id == focused || r.id == pressed || r.id == hovered ||
				!r.child.IsZero() && (r.child == focused || r.child == pressed || r.child == hovered) {
				cache.discard()
				return false
			}
		}
	} else {
		count := 0
		for i := area.First; i >= 0; i = f.Nodes[i].Next {
			n := &f.Nodes[i]
			if n.Kind == kindSlot && n.First < 0 && n.Flags == 0 && plainSurface(n) && n.OutOfFlow == 0 {
				continue
			}
			if n.Kind != kindContainer || n.Aux >= 0 || n.First < 0 || n.First != n.Last || n.OutOfFlow != 0 || !plainSurface(n) ||
				n.Flags&^(flagSetPad|flagGrowSet|flagShrinkSet|flagBasis) != flagHasHit|flagChildren ||
				n.ID == hovered || n.ID == pressed || n.ID == focused {
				cache.discard()
				return false
			}
			l := &f.Nodes[n.First]
			switch l.Kind {
			case kindButton:
				if !plainButton(l) || l.ID == hovered || l.ID == pressed || l.ID == focused {
					cache.discard()
					return false
				}
			case kindText:
				if !plainSurface(l) || l.First >= 0 || l.Flags&^(flagSetPad|flagGrowSet|flagShrinkSet|flagBasis|flagHasColor) != 0 ||
					l.OutOfFlow != 0 || l.TextDecor != 0 || l.TextEnd || l.TextDirection != gfx.DirectionAuto || l.Face != 0 {
					cache.discard()
					return false
				}
			default:
				cache.discard()
				return false
			}
			label := l.Label
			if l.Kind == kindText {
				label = l.Text
			}
			value := optionInk{face: l.FontFace, option: f.scratch.options[-n.Aux-1], id: n.ID, child: l.ID, name: n.Label, label: label,
				row: n.Rect, rect: l.Rect, padding: l.Pad, height: l.Pref[AxisY], natural: l.Natural, weight: l.Weight, size: l.FontSize, radius: l.Radius,
				color: l.Color, kind: l.Kind, variant: l.Variant, button: l.ButtonSize, start: l.TextStart, outline: l.Outline, asText: l.AsText, weightSet: l.WeightSet}
			if count == len(cache.rows) {
				cache.rows = append(cache.rows, value)
				same = false
			} else if cache.rows[count] != value {
				cache.rows[count] = value
				same = false
			}
			count++
		}
		if count < len(cache.rows) {
			clear(cache.rows[count:])
			cache.rows = trimFlexCapacity(cache.rows[:count])
			same = false
		}
		if count == 0 {
			cache.discard()
			return false
		}
	}
	f.scratch.keepOptions = true
	cache.env, cache.surface, cache.gen = env, c, f.gen
	if same {
		if span, ok := c.Replay(cache.span); ok {
			cache.span = span
			return true
		}
	}
	start := c.Mark()
	clips := 0
	f.paintChildren(area, c, &clips)
	cache.span = c.SpanSince(start)
	return true
}
