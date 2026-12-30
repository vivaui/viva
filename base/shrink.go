package base

import "github.com/vivaui/viva/gfx"

// A page that grew and then shrank must give the memory back. The engine keeps
// its element, scope and identity storage on the page between paints, so a list
// that once held thousands of rows would otherwise keep that room for the life
// of the window. Shrinking is not done on every paint: it happens only when a
// paint ended quiet and the room kept is many times what is still live.
const (
	shrinkRatio = 8
	shrinkFloor = 256
	// shrinkWindow is how many quiet paints the page must hold far less than
	// it once did before its room is given back: a page that changes size from
	// one paint to the next (a window being resized, two views shown in turn)
	// keeps what it uses, and is not rebuilt only to grow again.
	shrinkWindow = 32
)

// shrinkSlice returns s with room for what it holds, when it holds many times
// less than its capacity.
func shrinkSlice[T any](s []T) []T {
	if cap(s) <= shrinkFloor || cap(s) <= shrinkRatio*len(s) {
		return s
	}
	small := make([]T, len(s))
	copy(small, s)
	return small
}

// shrinkMap returns m rebuilt to the size it holds, when it once held many
// times more. Go maps keep their buckets after a delete; a page that showed a
// large list and then a small one would keep them otherwise.
func shrinkMap[K comparable, V any](m map[K]V, peak int) map[K]V {
	if m == nil || peak <= shrinkFloor || len(m)*shrinkRatio >= peak {
		return m
	}
	small := make(map[K]V, len(m))
	for key, value := range m {
		small[key] = value
	}
	return small
}

// shrinkPeaks is the most each page-owned collection held since the last
// shrink, so a small live set can be told from a big earlier one.
type shrinkPeaks struct {
	nodes, scopes, keys, intKeys, bound, names, memos, states, stateSeq int
}

// notePeaks records what the paint just declared, in the peaks since the last
// shrink and in those of the window of quiet paints under way.
func (p *Page) notePeaks() {
	now := shrinkPeaks{
		nodes: len(p.Nodes), scopes: len(p.scopes), keys: len(p.keys), intKeys: len(p.intKeys),
		bound: len(p.Bound), names: len(p.names), memos: len(p.memos), states: len(p.States),
		stateSeq: len(p.ctx.stateSeq),
	}
	p.peaks.raise(now)
	p.recent.raise(now)
}

func (peaks *shrinkPeaks) raise(now shrinkPeaks) {
	peaks.nodes = max(peaks.nodes, now.nodes)
	peaks.scopes = max(peaks.scopes, now.scopes)
	peaks.keys = max(peaks.keys, now.keys)
	peaks.intKeys = max(peaks.intKeys, now.intKeys)
	peaks.bound = max(peaks.bound, now.bound)
	peaks.names = max(peaks.names, now.names)
	peaks.memos = max(peaks.memos, now.memos)
	peaks.states = max(peaks.states, now.states)
	peaks.stateSeq = max(peaks.stateSeq, now.stateSeq)
}

// wasteful reports whether anything the page keeps is many times larger than
// the most it held in the window of quiet paints just ended. A page that stayed
// the same size, or that came back to its size within the window, is left
// alone: the check is cheap, but rebuilding its storage would not be.
func (p *Page) wasteful() bool {
	r := &p.recent
	waste := func(recent, peak int) bool {
		return peak > shrinkFloor && recent*shrinkRatio < peak
	}
	return waste(r.nodes, p.peaks.nodes) ||
		waste(r.scopes, p.peaks.scopes) ||
		waste(r.keys, p.peaks.keys) ||
		waste(r.intKeys, p.peaks.intKeys) ||
		waste(r.bound, p.peaks.bound) ||
		waste(r.names, p.peaks.names) ||
		waste(r.memos, p.peaks.memos) ||
		waste(r.states, p.peaks.states) ||
		waste(r.stateSeq, p.peaks.stateSeq)
}

// shrinkIfWasteful gives back the room a paint no longer needs. It runs at the
// end of a quiet declaration, so the sizes it reads are the ones the window is
// showing.
func (p *Page) shrinkIfWasteful(Surface *gfx.Canvas) {
	if p.quietPaints++; p.quietPaints < shrinkWindow {
		return
	}
	p.mixedCounts = shrinkSlice(p.mixedCounts)
	wasteful := p.wasteful()
	p.quietPaints, p.recent = 0, shrinkPeaks{}
	if !wasteful {
		return
	}
	p.Nodes = shrinkSlice(p.Nodes)
	// Only consecutive declarations can move a held button. Once a scope
	// has missed a paint its guard has no history to contribute. Key slots,
	// including quarantined ones, belong to the scope independently.
	for i, s := range p.scopes {
		if s == nil || s.epoch == p.epoch {
			continue
		}
		if s.keys.Next == 0 && s.keySub == 0 {
			p.scopes[i] = nil
		} else {
			s.labels, s.prev, s.ids = nil, nil, nil
		}
	}
	for len(p.scopes) > 0 && p.scopes[len(p.scopes)-1] == nil {
		p.scopes = p.scopes[:len(p.scopes)-1]
	}
	p.scopes = shrinkSlice(p.scopes)
	p.keys = shrinkMap(p.keys, p.peaks.keys)
	p.intKeys = shrinkMap(p.intKeys, p.peaks.intKeys)
	p.Bound = shrinkMap(p.Bound, p.peaks.bound)
	p.names = shrinkMap(p.names, p.peaks.names)
	p.memos = shrinkMap(p.memos, p.peaks.memos)
	p.States = shrinkMap(p.States, p.peaks.states)
	if p.ctx.stateSeq != nil && p.peaks.stateSeq > shrinkFloor && len(p.ctx.stateSeq)*shrinkRatio < p.peaks.stateSeq {
		p.ctx.stateSeq = make(map[stateName]uint32, len(p.ctx.stateSeq))
	}
	p.memoBoxes = shrinkSlice(p.memoBoxes)
	p.memoCaptures = shrinkSlice(p.memoCaptures)
	p.memoChecks = shrinkSlice(p.memoChecks)
	p.fields = shrinkSlice(p.fields)
	p.listStates = shrinkSlice(p.listStates)
	p.openCombos = shrinkSlice(p.openCombos)
	p.labels = shrinkSlice(p.labels)
	p.contexts = shrinkSlice(p.contexts)
	p.combos = shrinkSlice(p.combos)
	p.trees = shrinkSlice(p.trees)
	p.drags = shrinkSlice(p.drags)
	p.tables = shrinkSlice(p.tables)
	p.selects = shrinkSlice(p.selects)
	p.layoutAnchors = shrinkSlice(p.layoutAnchors)
	p.lists = shrinkSlice(p.lists)
	p.listRows = shrinkSlice(p.listRows)
	p.containers = shrinkSlice(p.containers)
	p.containerWidths = shrinkSlice(p.containerWidths)
	p.answers = shrinkSlice(p.answers)
	p.focusPaint = shrinkSlice(p.focusPaint)
	for _, scope := range p.scopes {
		if scope == nil {
			continue
		}
		scope.labels = shrinkSlice(scope.labels)
		scope.ids = shrinkSlice(scope.ids)
		scope.prev = shrinkSlice(scope.prev)
	}
	if f := p.View.Frame; f != nil {
		f.Nodes = shrinkSlice(f.Nodes)
		f.Exts = shrinkSlice(f.Exts)
		f.cull = shrinkSlice(f.cull)
	}
	if Surface != nil {
		Surface.Shrink()
	}
	p.peaks = shrinkPeaks{
		nodes: len(p.Nodes), scopes: len(p.scopes), keys: len(p.keys), intKeys: len(p.intKeys),
		bound: len(p.Bound), names: len(p.names), memos: len(p.memos), states: len(p.States),
		stateSeq: len(p.ctx.stateSeq),
	}
}
