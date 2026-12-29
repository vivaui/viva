package base

import (
	"math"
	"runtime"
	"time"
	"unsafe"

	"github.com/vivaui/viva/gfx"
)

// ListState is what a List knows of its rows between paints: the height of each row
// it has laid out, from which it places the rows it has not, and the row the user
// chose. Keep one per list in the model; the zero value is an empty list.
type ListState struct {
	// Passive virtualizes content whose rows are not choices, such as a
	// transcript. Rows have no option role, focus stop, or selection of their
	// own. Controls declared inside them keep their own input and semantics.
	// Set this before first declaring the list.
	Passive bool
	// Key names row i, so a row keeps its focus and state as rows are inserted
	// above it: an item's ID, unique among the rows and from 0 to 2^31-1, the item
	// numbers gfx.Index names. Nil names a row by its index. Number the items rather
	// than hash them: a 32-bit hash is past 2^31-1 half the time, and a key outside
	// that range panics, since every such key would name the same row.
	Key func(i int) int
	// Glide, when it has a duration, slides a row to the place the list gives it
	// after rows were added, removed or moved above or among them, instead of
	// letting it jump: rows must have a Key to keep their identity, and a scroll is
	// not a move. A row that comes in is revealed as the rows below it slide down to
	// make room, so it never runs over them. The zero Motion keeps the rows where the
	// list puts them.
	Glide gfx.Motion
	// Label is the text of row i: typing the first letters of a row's text while
	// the list has the keyboard focus chooses it. It is also the row's name for
	// assistive technology unless Name says otherwise. Nil leaves the rows unnamed
	// and turns typing to the list off.
	Label func(i int) string
	// Name is the name of row i for assistive technology, when the spoken name is
	// more than what typing matches: a log row whose Label is its message is named
	// by its time, level and message. Nil names the row by Label.
	Name func(i int) string
	// NoTypeahead leaves the keys typed in the list to the page, so that its first
	// letters choose nothing: a list whose rows are typed into for something else,
	// or one whose Label is a whole sentence rather than a first letter to jump by.
	NoTypeahead bool
	// Selection, when set, lets the user choose several rows, which it holds by
	// their keys (Key), or their indices without one: a click chooses one, Primary
	// (Command on macOS, Control elsewhere) with a click adds a row or takes it out,
	// Shift with a click or the keys chooses those from the row last chosen, and
	// Primary+A chooses all. On Linux and Windows Control with the keys moves
	// without choosing, and Control+Space adds the row there or takes it out.
	// Selected, set as well, is the row last chosen, where the keys move from.
	Selection *Selection
	// Header, when set, reports whether row i heads a section: the header of the
	// section at the top of the list stays there while the rows of its section scroll
	// under it, until the next header pushes it away. Give headers a Background, and
	// keep them to display (a state kept in a header is declared twice while it is
	// pinned). Headers are not chosen, focused, typed to or counted by the keys; they
	// are found by looking back from the first row shown, so a list with a header
	// every few hundred rows costs a few hundred calls a paint.
	Header func(i int) bool
	// Reorder, when set, lets the user drag rows to another place in the list:
	// the rows chosen, when the row dragged is one of them, else that row, which the
	// list passes in ascending order, and the row they go before (the number of
	// rows for the end). Move them there: the list shows where they would go as
	// they are dragged and scrolls near its edges, Escape lets go of the drag, and
	// a drop that changes nothing calls nothing. The drag starts on the row itself;
	// a press on a control in it (a button) is that control's. Alt with Up or Down on
	// a row does the same for the keyboard, one place at a time.
	Reorder func(rows []int, to int)
	// Handle, when set, makes a drag start only on a press on the row's handle:
	// a hit the application names in this scope by the row's index, as a reorder
	// list's grip, so the row body keeps its clicks. Zero starts the drag on the
	// row itself (see Reorder).
	Handle gfx.Scope
	// RowWidth, when positive, makes the rows at least that wide: where they are
	// wider than the list it scrolls sideways too (the horizontal wheel, or the
	// wheel with Shift), and where they are not they grow to its width, as the
	// columns of a table do. A header above the list goes with the rows through
	// Box.ScrollWith. Use RowWidth or Box.Sideways, not both: together they carry
	// two independent horizontal offsets.
	RowWidth float32

	heights       []float32 // the measured height of each row, zero when not measured
	tree          listTree
	total         float64 // the sum of the measured heights
	count         int     // how many rows are measured
	heightVersion uint64
	list          listInternals
}

// listInternals is the part of ListState the list keeps for itself.
type listInternals struct {
	n            int
	passive      bool
	scope        gfx.Scope // the list's place in the page
	rows         gfx.Scope // the identities of its rows, rows.At(key)
	choice       rowChoice // the row the keys are on, and the anchor of a Shift range
	changed      bool
	changedAt    uint32 // the paint Changed is reported in
	submitted    bool
	submittedRow int32
	submittedAt  uint32
	entered      bool // the submission is Enter's, which the runtime delivers as a click on the row
	First, Last  int  // the rows the last paint showed, last below first when none
	laidOut      bool
	Scroll       *ScrollState
	pending      listScroll // where the application asked to scroll
	pendingRow   int32      // 1 + the row it asked to show
	pendingAt    float32    // where the last paint of it left the offset
	pendingFrame uint8      // the paints it has been applied in, counted to a bound
	followFrame  uint8      // the paints a following list asked for to reach its end, counted to a bound
	declared     []listDeclRow
	f            *Frame
	typeahead    MenuTypeahead
	paint        func(*DrawContext) // the area's Draw, made once
	over         func(*DrawContext) // its DrawOver, made once
	block        func(*DrawContext) // what keeps the pinned header's rows from the pointer
	area         int32              // the area's element in f
	tab          int                // the row Tab reaches, as of this paint
	pinning      bool               // the pinned header is being declared
	pinned       int32              // the pinned header's element, or -1
	pinnedRow    int
	scrollX      float32 // how far the rows are scrolled sideways, as the user left it
	View         Rect    // the area as painted, for the drag and the width of the rows
	drag         listDrag
	lifetime     *listLifetime
	// anchorRow is 1 + the row at the top of the viewport in the last paint, or 0, and
	// anchorAt where that paint chose the offset for it to start. Measuring rows above it
	// changes where the list computes it to start; the next paint moves the offset by
	// as much, so what the user is reading stays where it was (see keepAnchor).
	anchorRow int32
	anchorAt  float32
}

// listDeclRow is a row a List or a Tree declared in the last paint: its element
// too, for the geometry of a drag.
type listDeclRow struct {
	index int
	key   int
	ID    gfx.ID
	Node  int32
}

// listDrag is a press on a row of a List with Reorder, and once the pointer has
// moved far enough with it, a drag: the rows it carries and where they would go.
type listDrag struct {
	pressed, active bool
	from            int   // the row pressed
	rows            []int // the rows dragged, ascending; kept to reuse its room
	start, at       gfx.Point
	to, Next        int // where the rows would go as of the last promoted paint, and the one this paint finds
	valid, nextOK   bool
	handle          bool          // the drag started on the row's handle
	scrolled        time.Duration // the last step of the scroll at an edge
}

func (d *listDrag) reset() { *d = listDrag{rows: d.rows[:0]} }

// ListAlign is where ScrollTo puts a row in the list.
type ListAlign uint8

const (
	ListStart  ListAlign = iota // at the top (or the left)
	ListCenter                  // in the middle
	ListEnd                     // at the bottom (or the right)
)

// listScroll is a scroll the application asked for, applied at the next declaration.
type listScroll uint8

const (
	listScrollNone listScroll = iota
	listScrollStart
	listScrollCenter
	listScrollEnd
	listScrollNear
	listScrollToEnd
)

// Selected is the row the user chose last, or the keys are on, or -1.
func (s *ListState) Selected() int { return s.list.choice.Selected() }

// Select makes row the selected row, where the keys move from and a Shift range
// starts; a negative row clears it. It leaves the Selection of a list that
// chooses several to the application, selecting the row it is on already
// changes nothing, it does not report Changed, and it scrolls nothing: see
// ScrollIntoView. The next List declaration checks the row against its current
// count, clearing it when it is out of bounds. This also allows selecting a row
// before the first declaration or immediately after adding rows to the model.
func (s *ListState) Select(row int) {
	// rowChoice stores one-based positions in int32, like the row identities.
	if row >= math.MaxInt32 {
		row = -1
	}
	s.list.choice.set(row)
}

// choiceRows is what the list's choice is made over.
func (s *ListState) choiceRows() choiceRows {
	return choiceRows{n: s.list.n, selection: s.Selection, key: s.Key, header: s.Header}
}

// Chosen reports whether row is in the choice: in the Selection when the list has
// one, else the selected row.
func (s *ListState) Chosen(row int) bool {
	return s.list.choice.chosen(s.choiceRows(), row)
}

// Changed reports whether the paint that declared the list delivered a choice the
// user made: a click, a key, typing a row's first letters. It is true in the paint
// that delivers it, and in the one after a key between paints, and false again in
// the next.
func (s *ListState) Changed() bool { return s.list.changed }

// Submitted reports the row Enter or a double click submitted, and whether this
// paint delivered one. Both are delivered as a click on the row, so the paint that
// reports them is that click's event pass, where Ctx.After runs a handler that
// changes the list outside the paint.
func (s *ListState) Submitted() (int, bool) {
	return int(s.list.submittedRow) - 1, s.list.submitted
}

// HasFocus reports whether the keyboard focus is on one of the list's rows, as of
// the last paint, so a list can answer for the keys it takes without a visible row
// at hand. It is true whether or not the focus is drawn; ListRow.Focused reports that
// of the row it is called on.
func (s *ListState) HasFocus() bool {
	in := &s.list
	if in.f == nil || in.f.Surface == nil || in.rows.IsZero() {
		return false
	}
	return in.f.Surface.Focused().Scope() == in.rows
}

// ScrollTo scrolls the list to row at align, at its next declaration. A row the
// list has not laid out is placed at the average height of the rows it has, so the
// request stays for the paints that show the rows around the target and measure
// them, and goes once the offset no longer moves; the list asks for those paints
// itself, and lets the request go if anything else moves the list first. On a list
// that follows its end, a row away from the end leaves the end, as a scroll by the
// user does; ScrollToEnd follows it again.
func (s *ListState) ScrollTo(row int, align ListAlign) {
	kind := listScrollStart
	switch align {
	case ListCenter:
		kind = listScrollCenter
	case ListEnd:
		kind = listScrollEnd
	}
	s.requestScroll(kind, row)
}

// ScrollIntoView scrolls the list as little as shows row whole, at its next
// declaration, settling as ScrollTo does.
func (s *ListState) ScrollIntoView(row int) {
	s.requestScroll(listScrollNear, row)
}

// ScrollToEnd scrolls the list to its end, settling as ScrollTo does.
func (s *ListState) ScrollToEnd() {
	s.requestScroll(listScrollToEnd, -1)
}

// Visible returns the first and the last row the list showed in the last paint,
// last below first when it showed none: a list nearing the end of what was loaded
// loads more.
func (s *ListState) Visible() (First, Last int) {
	if !s.list.laidOut {
		return 0, -1
	}
	return s.list.First, s.list.Last
}

// AtEnd reports whether the list showed its end in the last paint.
func (s *ListState) AtEnd() bool {
	scroll := s.list.Scroll
	return scroll != nil && scroll.AtEnd()
}

// key is row i's key: its index without a Key. A key outside 0 to 2^31-1 panics:
// gfx.Index names every such number as it names item 0, so those rows would share
// one identity and a click on any of them would reach them all. A paint asks it of
// every row it declares, so it stays within the inliner's budget, which a message
// naming the key would exceed.
func (s *ListState) key(i int) int { return rowKey(s.Key, i) }

// markChanged records a choice the user made in epoch, the paint its reader sees
// it in.
func (s *ListState) markChanged(epoch uint32) {
	s.list.changed, s.list.changedAt = true, epoch
}

// submit records that Enter or a double click submitted row in epoch.
func (s *ListState) submit(row int, epoch uint32) {
	s.list.submitted, s.list.submittedRow, s.list.submittedAt = true, int32(row+1), epoch
}

// chooseRow makes row the choice, alone, and shows it.
func (s *ListState) chooseRow(row int, epoch uint32) {
	if s.list.choice.choose(s.choiceRows(), row) {
		s.markChanged(epoch)
	}
	s.revealRow(row)
}

// toggleRow adds row to the choice or takes it out, and shows it.
func (s *ListState) toggleRow(row int, epoch uint32) {
	if s.list.choice.toggle(s.choiceRows(), row) {
		s.markChanged(epoch)
	}
	s.revealRow(row)
}

// selectAll chooses every row, and reports whether that changed the choice.
func (s *ListState) selectAll(epoch uint32) bool {
	changed := s.list.choice.selectAll(s.choiceRows())
	if changed {
		s.markChanged(epoch)
	}
	return changed
}

// revealRow scrolls the list so that row shows; the next paint declares it.
func (s *ListState) revealRow(row int) {
	scroll := s.list.Scroll
	if scroll == nil || scroll.Viewport <= 0 || row < 0 || row >= s.list.n {
		return
	}
	top, bottom := s.top(row), s.top(row+1)
	hh := s.pinnedHeightFor(row) // the header of its section covers the top of the list
	switch {
	case top < scroll.Offset+hh:
		scroll.ScrollTo(top - hh)
	case bottom > scroll.Offset+scroll.Viewport:
		scroll.ScrollTo(bottom - scroll.Viewport)
	}
}

// isHeader reports whether row i heads a section.
func (s *ListState) isHeader(i int) bool {
	return s.Header != nil && i >= 0 && i < s.list.n && s.Header(i)
}

// sectionHeader is the header of the section row i is in, i itself when it is
// one, or -1.
func (s *ListState) sectionHeader(i int) int {
	if s.Header == nil {
		return -1
	}
	for ; i >= 0; i-- {
		if s.Header(i) {
			return i
		}
	}
	return -1
}

// rowHeight is row i's height as the list knows it.
func (s *ListState) rowHeight(i int) float32 {
	if i >= 0 && i < len(s.heights) && s.heights[i] > 0 {
		return s.heights[i]
	}
	return s.estimate()
}

// RowHeightAt returns the height of visible row i as the last paint laid it out;
// before the first paint it is the list's estimate. A TreeState has it through
// its ListState. It is for a drag or a drop indicator the application paints
// itself; the List's own Reorder and Tree's CanDrop use the same heights.
func (s *ListState) RowHeightAt(i int) float32 { return s.rowHeight(i) }

// RowOffset is the top of row i in content space, as of the last layout, for
// an application that anchors on a row while content above it changes.
func (s *ListState) RowOffset(i int) float32 { return s.top(i) }

// RowID is the identity of visible row i as the last paint named it, by Key when
// one is set: the target to give the focus (Canvas.RequestFocus), to look up in a
// pointer event or to find among the hits. It is the zero ID before the list has
// been declared, and for a row the list has not declared, so that Selected() can
// be passed before anything is chosen. A TreeState has its own RowID, since its
// rows are named in the tree's scope. Passive rows have no ID.
func (s *ListState) RowID(i int) gfx.ID {
	if s.Passive || s.list.f == nil || s.list.rows.IsZero() || i < 0 || i >= s.list.n {
		return gfx.ID{}
	}
	return s.list.rows.At(s.key(i))
}

// pinnedHeightFor is the height of the header that stays at the top of the list
// above row, which is not itself a header: what a row has to clear to be seen.
func (s *ListState) pinnedHeightFor(row int) float32 {
	if s.Header == nil || s.isHeader(row) {
		return 0
	}
	if h := s.sectionHeader(row); h >= 0 {
		return s.rowHeight(h)
	}
	return 0
}

// step is the first row from i on, by d (1 or -1), that is not a header, or -1.
func (s *ListState) step(i, d int) int {
	for i += d; i >= 0 && i < s.list.n; i += d {
		if !s.isHeader(i) {
			return i
		}
	}
	return -1
}

// ScrollX is how far the rows are scrolled sideways, within what RowWidth leaves to
// scroll: where a header above the list puts its content (Box.ScrollWith).
func (s *ListState) ScrollX() float32 { return s.clampX(s.list.scrollX) }

// ScrollToX scrolls the rows sideways to x, kept within what RowWidth leaves to
// scroll.
func (s *ListState) ScrollToX(x float32) { s.list.scrollX = s.clampX(x) }

func (s *ListState) scrollViewportWidth() float32 {
	if scroll := s.list.Scroll; scroll != nil {
		return scroll.ViewportWidth
	}
	return 0
}

func (s *ListState) clampX(x float32) float32 {
	return min(max(x, 0), max(s.RowWidth-s.scrollViewportWidth(), 0))
}

// indexOf is the row a row identity names in the last paint, or -1.
func (s *ListState) indexOf(ID gfx.ID) int {
	key, ok := ID.In(s.list.rows)
	if !ok {
		return -1
	}
	for i := range s.list.declared {
		if s.list.declared[i].key == key {
			return s.list.declared[i].index
		}
	}
	for i := 0; i < s.list.n; i++ { // scrolled out of sight
		if s.key(i) == key {
			return i
		}
	}
	return -1
}

// requestScroll makes kind of scroll to row the one the next paints apply, as a new
// request rather than the continuation of one still settling.
func (s *ListState) requestScroll(Kind listScroll, row int) {
	in := &s.list
	in.pending, in.pendingRow = Kind, int32(row+1)
	in.pendingAt, in.pendingFrame = 0, 0
}

// clearScrollRequest forgets the scroll the application asked for.
func (s *ListState) clearScrollRequest() {
	in := &s.list
	in.pending, in.pendingRow = listScrollNone, 0
	in.pendingAt, in.pendingFrame = 0, 0
}

// listScrollSlack is how far a request may land from its target, in pixels, before
// the list applies it again: the rows the target was estimated from are measured as
// they show, so the paints that follow correct it until it moves no more.
const listScrollSlack = 0.5

// listScrollFrames bounds the paints one request may be applied in. A list of rows
// of different heights places a row it has not measured by the average of those it
// has, which settles in a few paints; the bound keeps one that never settles from
// asking for frames forever.
const listScrollFrames = 6

// applyScrollRequest applies the scroll the application asked for, before the list
// places its rows, and reports whether it moved the offset. A request is one offset
// computed from the heights the list knows, and the rows it shows then are measured at
// the end of the paint: a target that depended on rows it had not measured moves, so
// the request is applied again in the next paint, which the list asks for, until the
// offset it asks for is where the list already is.
func (s *ListState) applyScrollRequest(f *Frame) bool {
	in := &s.list
	scroll := in.Scroll
	if in.pending == listScrollNone || scroll == nil {
		return false
	}
	viewport := scroll.Viewport
	if viewport <= 0 {
		viewport = f.bounds.Height
	}
	kind, row := in.pending, int(in.pendingRow)-1
	if in.pendingFrame > 0 &&
		(scroll.Offset < in.pendingAt-listScrollSlack || scroll.Offset > in.pendingAt+listScrollSlack) {
		// The offset is not where the request left it: the user or the application
		// scrolled in between, and the request gives way instead of pulling the list
		// back from under them.
		s.clearScrollRequest()
		return false
	}
	target, toEnd, ok := s.scrollTarget(kind, row, viewport, scroll)
	if ok {
		scroll.wheel = wheelGlide{}
	}
	if !ok || in.pendingFrame >= listScrollFrames {
		s.clearScrollRequest()
		return false
	}
	if !toEnd && scroll.Content > 0 && target > scroll.Max() {
		// The row is near enough the end that it cannot be put where it was asked
		// for: the end is as far as the list goes, and where a layout would clamp
		// the offset to anyway.
		target = scroll.Max()
	}
	if toEnd && target < 0 {
		// A list shorter than the viewport sits at its end already, at offset
		// zero, where the target past the top of the content would never land
		// and the request would idle for its frame limit instead.
		target = 0
	}
	settled := target >= scroll.Offset-listScrollSlack && target <= scroll.Offset+listScrollSlack
	// A pin moves the offset at the end of a layout, so the paint that follows the
	// request still shows the rows the list was at: the end is where it should be
	// only once a paint has laid it out and the heights put it there.
	if settled && (!toEnd || (in.laidOut && in.Last >= in.n-1)) {
		s.clearScrollRequest()
		return false
	}
	before := scroll.Offset
	if toEnd {
		// The pin puts the area at its end only at the end of the layout; the offset
		// says which rows to place for it in this paint.
		scroll.ScrollToEnd()
		scroll.Offset = target
	} else {
		scroll.ScrollTo(target)
	}
	in.pendingFrame++
	if f.Surface != nil {
		f.Surface.RequestFrame()
	}
	return scroll.Offset != before
}

// afterLayout records where a pending request left the list, so the next paint can
// tell an offset the request moved from one something else moved, and asks for the
// paint a following list needs when this one did not place its last row: the first
// paint of a list that starts following, whose rows were placed before Follow said
// so, or one whose estimated heights fell short of the end.
func (s *ListState) afterLayout() {
	in := &s.list
	if in.pending != listScrollNone && in.Scroll != nil {
		in.pendingAt = in.Scroll.Offset
	}
	if in.Scroll == nil || !in.Scroll.pinned() || in.Last >= in.n-1 {
		in.followFrame = 0
		return
	}
	if in.followFrame < listScrollFrames && in.f != nil && in.f.Surface != nil {
		in.followFrame++
		in.f.Surface.RequestFrame()
	}
}

// keepAnchor moves the offset by as much as the row at the top of the viewport in the
// last paint moved in content space since: rows above it measured at other heights
// than the list estimated, or the estimate of the rows still unmeasured changing with
// them. Without it, a wheel that brings rows in from above (a log opened at its end
// and read upward) makes the rows on screen jump by the difference, sometimes by
// more than the viewport. A scroll by the wheel or the keys between the paints moved
// the offset itself and stays in it. A request to scroll (ScrollTo) places the offset
// where it asks instead, and a scrollbar drag puts it under the pointer.
func (s *ListState) keepAnchor(scroll *ScrollState) {
	in := &s.list
	row := int(in.anchorRow) - 1
	if row < 0 || row >= in.n || in.pending != listScrollNone || scroll.Dragging() {
		return
	}
	scroll.Offset += s.top(row) - in.anchorAt
}

// scrollTarget is where the request kind puts row as the list knows the heights now:
// the offset to scroll to, and whether the end of the content is what it scrolls to,
// which only a layout can place.
func (s *ListState) scrollTarget(Kind listScroll, row int, viewport float32, Scroll *ScrollState) (target float32, toEnd, ok bool) {
	if Kind == listScrollToEnd {
		return s.top(s.list.n) - viewport, true, s.list.n > 0
	}
	if row < 0 || row >= s.list.n {
		return 0, false, false
	}
	switch Kind {
	case listScrollStart:
		return s.top(row), false, true
	case listScrollCenter:
		return (s.top(row)+s.top(row+1))/2 - viewport/2, false, true
	case listScrollEnd:
		return s.top(row+1) - viewport, false, true
	case listScrollNear:
		top, bottom := s.top(row), s.top(row+1)
		if top < Scroll.Offset {
			return top, false, true
		}
		if bottom > Scroll.Offset+viewport {
			return bottom - viewport, false, true
		}
	}
	return 0, false, false
}

// estimate is the height a row not yet measured is taken to have: the average of
// the measured ones, or a line of text before any is.
func (s *ListState) estimate() float32 {
	if s.count == 0 {
		return 32
	}
	return float32(s.total / float64(s.count))
}

// resize keeps the heights of the rows that remain when the list has n rows.
// Growth appends unmeasured rows, which the tree holds as zeros: a list that
// gains rows every frame, as a stream does, extends the arrays instead of
// rebuilding the tree over all of them. Shrinking truncates the arrays and
// reads the totals of the rows that remain back from the tree.
func (s *ListState) resize(n int) {
	if n == len(s.heights) {
		return
	}
	if n < len(s.heights) {
		s.heights = s.heights[:n]
		s.tree.sum = s.tree.sum[:n+1]
		s.tree.known = s.tree.known[:n+1]
		total, count := s.tree.prefix(n)
		s.total, s.count = total, int(count)
		return
	}
	// The tree is indexed from one, so it holds a slot beyond the last row.
	s.heights = append(s.heights, make([]float32, n-len(s.heights))...)
	s.tree.extend(n)
}

// measured records row i's height after a layout.
func (s *ListState) measured(i int, h float32) {
	if i >= len(s.heights) || h <= 0 || s.heights[i] == h {
		return
	}
	old := s.heights[i]
	s.heights[i] = h
	known := int32(0)
	if old == 0 {
		known, s.count = 1, s.count+1
	}
	s.total += float64(h - old)
	s.tree.Add(i, float64(h-old), known)
	s.heightVersion++
}

// top is where row i starts.
func (s *ListState) top(i int) float32 {
	sum, known := s.tree.prefix(i)
	return float32(sum + float64(int32(i)-known)*float64(s.estimate()))
}

// rowAt is the row at offset y.
func (s *ListState) rowAt(y float32) int {
	return s.tree.find(float64(y), float64(s.estimate()), len(s.heights))
}

// listTree is a Fenwick tree of the measured heights and of how many rows are
// measured, so the start of a row and the row at an offset are found in log n
// steps in a list of millions.
type listTree struct {
	sum   []float64
	known []int32
}

func (t *listTree) Add(i int, dh float64, dk int32) {
	for j := i + 1; j < len(t.sum); j += j & -j {
		t.sum[j] += dh
		t.known[j] += dk
	}
}

// extend allocates the rows in one step. Most new Fenwick entries
// describe only new, unmeasured rows and start at zero. Only ancestors
// of the last old row straddle the boundary, including on a large jump.
func (t *listTree) extend(n int) {
	old := len(t.sum) - 1
	if n <= old {
		return
	}
	extra := n - old
	t.sum = append(t.sum, make([]float64, extra)...)
	t.known = append(t.known, make([]int32, extra)...)
	if old <= 0 {
		return
	}
	total, count := t.prefix(old)
	for j := old + (old & -old); j > 0 && j <= n; j += j & -j {
		low := j - (j & -j)
		below, measured := t.prefix(low)
		t.sum[j], t.known[j] = total-below, count-measured
	}
}

// prefix sums rows [0, i).
func (t *listTree) prefix(i int) (float64, int32) {
	var sum float64
	var known int32
	for j := i; j > 0; j -= j & -j {
		sum += t.sum[j]
		known += t.known[j]
	}
	return sum, known
}

// find returns the last row that starts at or above y.
func (t *listTree) find(y, estimate float64, n int) int {
	if n == 0 {
		return 0
	}
	at := 0
	var sum float64
	var known int32
	step := 1
	for step*2 <= n {
		step *= 2
	}
	for ; step > 0; step /= 2 {
		next := at + step
		if next > n {
			continue
		}
		s, k := sum+t.sum[next], known+t.known[next]
		if s+float64(int32(next)-k)*estimate <= y {
			at, sum, known = next, s, k
		}
	}
	return min(at, n-1)
}

type listDecl struct {
	state        *ListState
	First        int
	rows, until  int32 // the List's rows in Page.listRows
	pinned       int32 // the element of the pinned header, or -1
	pinnedRow    int
	anchor       int     // the row at the top of the viewport, or -1 when the list does not keep one
	anchorAt     float32 // where the offset was chosen for the anchor to start, in content space
	spacer       float32 // the height above the first row declared: where the list placed it
	contentInset gfx.Insets
}

// listOverscan is how many rows a List declares beyond what is visible each way, so
// a small scroll shows rows already laid out.
const listOverscan = 2

// ListRow is what a List tells of one of its visible rows, to the row builder: its
// index, key and identity, and the row's element to style.
type ListRow struct {
	Index int
	Key   int
	ID    gfx.ID
	// Element is the row's container, a Row: style it (Background, PadY, Gap, Items
	// ...), give it a ContextMenu, and declare what is in it, side by side.
	Element Box
	// Header says the row heads a section (ListState.Header): it has no identity,
	// and is neither chosen nor focused.
	Header bool
	state  *ListState
}

// Selected reports whether the row is in the choice: see ListState.Chosen.
func (r ListRow) Selected() bool { return r.state.Chosen(r.Index) }

// Current reports whether the row is the one the keys are on.
func (r ListRow) Current() bool { return r.state.Selected() == r.Index }

// Focused reports whether the keyboard focus is visibly on the row.
func (r ListRow) Focused() bool {
	return !r.ID.IsZero() && r.Element.f.Surface != nil && r.Element.f.Surface.FocusVisible() == r.ID
}

// List is a scrolling list of n rows of which it declares only the ones on screen:
// a list of a million rows costs what its visible rows cost. Rows may be of any
// content and height; a row's height is measured as it shows and the others are
// estimated from the measured ones. A click chooses a row; the arrows move between
// rows, Home and End to the first and last, Page Up and Down by a screen; Enter or a
// double click submits one (Submitted); typing a row's first letters moves to it
// (Label, unless NoTypeahead). Name is what assistive technology reads for a row
// whose spoken name is more than the text typing matches. With a Selection the user
// chooses several (see ListState). Header makes sections whose heading stays at the
// top, Reorder lets the user drag rows to another place, and RowWidth makes the rows
// wider than the list, scrolled sideways.
//
// The rows are one stop of Tab, on the row chosen last or the first shown. Give the
// list a name for assistive technology with Box.Label after it:
//
//	ui.List(&m.fileList, len(m.files), func(row ui.ListRow) {
//		row.Element.PadX(8).Gap(8).Items(ui.Center).Children(func() {
//			ui.Icon(iconOf(m.files[row.Index]))
//			ui.Text(m.files[row.Index].Name)
//		})
//	}).Label("Files").Grow(1)
//	if row, ok := m.fileList.Submitted(); ok { m.open(row) }
func List(state *ListState, n int, row func(ListRow)) Box {
	c := current()

	p := c.page
	in := &state.list
	in.n, in.f, in.passive = n, c.f, state.Passive
	in.declared = in.declared[:0]
	in.choice.clamp(n)
	if in.changedAt != p.epoch {
		in.changed = false
	}
	if in.submittedAt != p.epoch {
		in.submitted, in.entered = false, false
	}
	if in.paint == nil {
		in.paint, in.over, in.block = in.draw, in.drawOver, blockBehind // made once: a method value made in each paint allocates
	}
	scope := p.BoundScope(pkList, unsafe.Pointer(state))
	if scope != in.scope {
		in.scope, in.rows = scope, p.tree.Sub(scope, gfx.Index(0))
	}
	if !state.Passive {
		state.reorderPointer(c.f.Surface)
	}
	area := p.ListArea(state, n, true, func(i int, Box Box) {
		in.declareRow(state, i, Box, row)
	})
	var over func(*DrawContext)
	if !state.Passive && state.Reorder != nil {
		over = in.over
	}
	area.drawInert(in.paint, over)
	if !state.Passive && state.Header == nil && state.Glide.Duration == 0 && state.Reorder == nil && c.f.memoDepth == 0 {
		work := &c.f.scratch
		if work.optionCount == len(work.optionPaints) {
			work.optionPaints = append(work.optionPaints, optionPaint{})
		}
		work.optionCount++
		area.N().Aux = int32(work.optionCount)
	}
	p.keepList(state)
	if !state.Passive && p.listRoute == nil {
		p.keyRoute, p.listRoute = (*Page).RouteKey, (*Page).ListKey
	}
	if !state.Passive && p.typeRoute == nil {
		p.typeRoute = (*Page).TypeKey
	}
	if state.RowWidth > 0 && p.wheelXRoute == nil {
		p.wheelXRoute = (*Page).ListWheelX
	}
	return area
}

// listRowScope is the scope of the rows of the List or Tree whose area is area,
// so a Shortcut on the box List or Tree returns covers them as well as the
// area's own scope.
func (p *Page) listRowScope(area int32) gfx.Scope {
	for _, state := range p.listStates {
		if state.list.area == area && state.list.lifetime != nil && state.list.lifetime.declared == p.epoch {
			return state.list.rows
		}
	}
	for _, state := range p.trees {
		// Only a Tree this paint declared answers for an element: the area of a
		// retained one is the node index of the paint it was last declared in,
		// which another element may have taken since.
		if state.list.area == area && state.route != nil && state.route.declared == p.epoch {
			return state.rows
		}
	}
	return 0
}

// blockBehind keeps the pointer from the rows under a pinned header.
func blockBehind(d *DrawContext) { d.Canvas.Block(d.Rect) }

// listArea declares the scroll area a List (or a Tree) shows: rows [first, last) laid
// out at their offsets, with spacers for what is above and below them, and, for a List
// with Header, the header of the section at the top pinned over them. row fills row
// i's element.
func (p *Page) ListArea(state *ListState, n int, horizontal bool, row func(i int, Box Box)) Box {
	c := current()

	at, _ := p.Name(pkContainer)
	id := p.ID(at)
	// Follow is declared on the area the List returns, after its rows: whether the area
	// keeps to its end is what the paint before left it, as ScrollState.Pinned says.
	// ScrollArea forgets whether it follows until that declaration, so it is kept here.
	prev := c.f.Scrolls.get(id)
	pinned, followed, contentInset := prev.pinned(), prev.follow, prev.contentInset
	area := c.f.ScrollArea(id)
	p.SetNode(area.i, at)
	in := &state.list
	in.n, in.area, in.pinned = n, area.i, -1
	state.resize(n)
	scroll := c.f.Exts[c.f.Nodes[area.i].Ext].scrollState
	in.Scroll = scroll
	// The request settles against the follow the paint before declared: a ScrollTo
	// away from the end of a following list leaves the end, as a scroll by the user
	// does, instead of the Follow(true) after the rows pulling the list back to it.
	scroll.follow = followed
	if state.applyScrollRequest(c.f) {
		pinned = scroll.pinned()
	}
	scroll.follow = false
	viewport := scroll.Viewport
	if viewport <= 0 {
		viewport = c.f.bounds.Height
	}
	atEnd := pinned || scroll.pinned()
	if atEnd {
		// The layout puts the area at its end, which the rows that arrived since the
		// last paint moved: the rows are placed for that end, not for the offset the
		// area had, which would leave the paint that adds them blank.
		scroll.Offset = max(state.top(n)-viewport, 0)
	} else {
		state.keepAnchor(scroll)
		// Measuring the previous paint can shorten the estimated content. Choose
		// rows against that extent before layout clamps the old offset; otherwise
		// the rows declared at the old end are outside the new viewport.
		scroll.Offset = min(max(scroll.Offset, 0), max(state.top(n)-viewport, 0))
	}
	in.anchorRow = 0
	// The rows are placed and hit-tested on whole logical pixels, as the layout
	// applies them, so a label's native texture survives a fractional scroll.
	offset := snapScroll(scroll.Offset)
	topRow := state.rowAt(offset)
	clipTop := max(offset-contentInset.Top, 0)
	first := max(state.rowAt(clipTop)-listOverscan, 0)
	anchor := -1
	if in.n != 0 && !atEnd {
		anchor = topRow
	}
	last := state.visibleEnd(first, offset+viewport+contentInset.Bottom)
	in.First, in.Last, in.laidOut = first, last-1, true
	if !in.passive {
		in.tab = state.tabRow()
	}
	scrollX := state.clampX(in.scrollX)
	in.scrollX = scrollX
	// The header of the section at the top, when its own place has scrolled away:
	// pinned below ContentInset.Top, and pushed up by the next header as it arrives.
	pin, pinTop := -1, contentInset.Top
	if state.Header != nil && in.n > 0 {
		r0 := topRow
		if h := state.sectionHeader(r0); h >= 0 && state.top(h) < offset-0.5 {
			pin = h
			hh := state.rowHeight(h)
			for j := r0 + 1; j < last; j++ {
				if state.Header(j) {
					if gap := state.top(j) - offset; gap < hh {
						pinTop = contentInset.Top + gap - hh
					}
					break
				}
			}
		}
	}
	start := len(p.listRows)
	pinnedNode := int32(-1)
	area.Children(func() {
		if top := state.top(first); top > 0 {
			c.f.Slot().Height(top)
		}
		for i := first; i < last; i++ {
			KeyInt(state.key(i))
			box := listRowBox(horizontal)
			row(i, box)
			if state.Glide.Duration > 0 {
				scrolled := gfx.Point{Y: offset}
				if horizontal {
					scrolled = gfx.Point{X: offset}
				}
				box.Glide(state.Glide, scrolled)
			}
			if extra := &c.f.Exts[box.N().Ext]; extra.glided || extra.presenced || extra.posed {
				extra.glideID = state.list.rows.At(state.key(i))
			}
			if state.RowWidth > 0 {
				box.MinWidth(state.RowWidth)
				box.N().Margin[3] = -scrollX
			}
			p.listRows = append(p.listRows, box.i)
		}
		if rest := state.top(in.n) - state.top(last); rest > 0 {
			c.f.Slot().Height(rest)
		}
		if pin >= 0 {
			// Absolute: against the area, not scrolled with its rows.
			Part("pinned")
			outer := Column().Absolute().Top(pinTop).Draw(in.block)
			if state.RowWidth > 0 {
				outer.Left(contentInset.Left - scrollX).Width(max(state.RowWidth, scroll.ViewportWidth))
			} else {
				outer.Left(contentInset.Left).Right(contentInset.Right)
			}
			outer.Children(func() {
				Part("row")
				inner := listRowBox(horizontal)
				in.pinning = true
				row(pin, inner)
				in.pinning = false
			})
			pinnedNode = outer.i
		}
	})
	in.pinned, in.pinnedRow = pinnedNode, pin
	p.lists = append(p.lists, listDecl{state: state, First: first, rows: int32(start), until: int32(len(p.listRows)), pinned: pinnedNode, pinnedRow: pin,
		anchor: anchor, anchorAt: state.top(max(anchor, 0)), spacer: state.top(first), contentInset: contentInset})
	return area
}

// visibleEnd finds the exclusive end without a prefix sum for every
// visible row. Both the first row and the row touching the bottom need
// their full overscan. Check the resulting edge in layout precision:
// rowAt uses float64 sums, while top rounds to a float32 coordinate.
func (s *ListState) visibleEnd(first int, bottom float32) int {
	n := len(s.heights)
	last := min(n, max(first, s.rowAt(bottom))+listOverscan+1)
	for last < n && !(s.top(last) >= bottom) {
		last++
	}
	return last
}

// listRowBox is the container of one row: a Row, so that an icon, a name and a size
// lie side by side, or for a Tree, whose rows hold a Row of their own, a Column.
func listRowBox(horizontal bool) Box {
	if horizontal {
		return Row().Shrink(0)
	}
	return Column().Shrink(0)
}

// tabRow is the row Tab reaches: the one the keys are on when it shows, else the
// first one shown that is not a header.
func (s *ListState) tabRow() int {
	in := &s.list
	if cur := in.choice.Selected(); cur >= in.First && cur <= in.Last && !s.isHeader(cur) {
		return cur
	}
	for i := in.First; i <= in.Last; i++ {
		if !s.isHeader(i) {
			return i
		}
	}
	return in.First
}

// draw marks the list as the listbox its rows are options of, named by the area's
// label, and keeps where the area is for the drag and the width of the rows.
func (in *listInternals) draw(d *DrawContext) {
	in.View = d.Rect
	if !in.passive {
		d.Canvas.Container(d.Rect, gfx.RoleListBox, d.Label)
	} else if d.Label != "" {
		d.Canvas.Container(d.Rect, gfx.RoleGroup, d.Label)
	}
}

// rowName is row i's name for assistive technology: Name when it is set, else Label.
func (s *ListState) rowName(i int) string {
	if s.Name != nil {
		return s.Name(i)
	}
	if s.Label != nil {
		return s.Label(i)
	}
	return ""
}

// A plain option needs only these fields. Materialize its full hit
// options in Frame.Extra if the caller decorates the row.
type listOption struct {
	position, count   int32
	selected, skipTab bool
}

func (o listOption) hit() gfx.HitOptions {
	return gfx.HitOptions{Role: gfx.RoleOption, PosInSet: o.position, SetSize: o.count, Selected: o.selected, SkipTab: o.skipTab}
}

// declareRow declares row i of a List: its whole rectangle is a pointer target and a
// stop of the keyboard, and a click delivered to it chooses, extends or toggles the
// choice before the row shows it. A header is none of that.
func (in *listInternals) declareRow(s *ListState, i int, Box Box, row func(ListRow)) {
	c := current()

	key := s.key(i)
	if s.isHeader(i) {
		Box.Children(func() {
			row(ListRow{Index: i, Key: key, Element: Box, Header: true, state: s})
		})
		if !in.pinning {
			in.declared = append(in.declared, listDeclRow{index: i, key: key, Node: Box.i})
		}
		return
	}
	if in.passive {
		Box.Children(func() {
			row(ListRow{Index: i, Key: key, Element: Box, state: s})
		})
		return
	}
	id := in.rows.At(key)
	label := s.rowName(i)
	if canvas := c.f.Surface; canvas != nil && !id.IsZero() && canvas.Clicked(id) {
		if in.entered && int(in.submittedRow) == i+1 {
			in.entered = false // Enter's click: the row is submitted, the choice stays
		} else {
			info, _ := canvas.ClickInfo()
			s.clickRow(c.page, i, info)
		}
	}
	option := listOption{int32(i + 1), int32(in.n), s.Chosen(i), i != in.tab}
	if n := Box.N(); n.Ext == 0 {
		c.f.scratch.options = append(c.f.scratch.options, option)
		n.Aux = -int32(len(c.f.scratch.options))
		Box.Hit(id, label)
	} else {
		Box.HitWith(id, label, option.hit())
	}
	if in.drag.active && in.drag.carries(i) {
		Box.Opacity(0.4) // where the rows were, as they move with the pointer
	}
	Box.Children(func() {
		row(ListRow{Index: i, Key: key, ID: id, Element: Box, state: s})
	})
	in.declared = append(in.declared, listDeclRow{index: i, key: key, ID: id, Node: Box.i})
}

// clickRow chooses row as a click with info does.
func (s *ListState) clickRow(p *Page, row int, info gfx.ClickInfo) {
	epoch := p.epoch
	if info.DoubleClick() {
		s.submit(row, epoch)
	}
	if s.list.choice.click(s.choiceRows(), row, info.Modifiers) {
		s.markChanged(epoch)
	}
	s.revealRow(row)
}

// listKey moves through a List from the row that has the focus: the arrows and
// Home, End, Page Up and Down choose another row (Shift extends, Primary moves
// without choosing), Enter submits the row, and in a list that chooses several
// Space is kept from activating the row, which would replace the choice; Control
// with Space on Linux and Windows toggles it.
func (p *Page) ListKey(event gfx.KeyEvent) (gfx.EventResult, bool) {
	if event.Release {
		return gfx.EventResult{}, false
	}
	if event.Key == gfx.KeyEscape {
		for _, s := range p.listStates {
			if s.list.drag.active { // Escape lets go of a drag without dropping it
				s.list.drag.reset()
				return gfx.EventResult{Handled: true, Repaint: true}, true
			}
		}
	}
	for _, s := range p.listStates {
		if !s.Handle.IsZero() && s.Reorder != nil && event.Modifiers == 0 {
			if row, inside := event.Target.In(s.Handle); inside && row >= 0 && row < s.list.n && !s.isHeader(row) {
				switch event.Key {
				case gfx.KeyUp, gfx.KeyDown:
					return s.reorderByHandle(row, event.Key == gfx.KeyUp)
				case gfx.KeyHome, gfx.KeyEnd:
					return s.reorderHandleToEdge(row, event.Key == gfx.KeyHome)
				}
			}
		}
		if _, inside := event.Target.In(s.list.rows); !inside {
			continue
		}
		row := s.indexOf(event.Target)
		if row < 0 {
			continue
		}
		n := s.list.n
		if event.Key == gfx.KeyEnter && event.Modifiers == 0 {
			// Enter is a click on the row, as on a focused button: the runtime
			// paints its event pass next, the paint that reports Submitted, so a
			// handler deferred with Ctx.After runs. A host that runs no event pass
			// reports it in the next paint all the same.
			s.submit(row, p.epoch+1)
			s.list.entered = true
			return gfx.EventResult{Handled: true, Repaint: true, Activate: event.Target}, true
		}
		if event.Key == gfx.KeySpace {
			if s.Selection == nil {
				return gfx.EventResult{}, false // the runtime activates the row
			}
			if runtime.GOOS != "darwin" && event.Modifiers == gfx.ModifierControl {
				s.toggleRow(row, p.epoch+1)
				return listFocus(s, row), true
			}
			return gfx.EventResult{Handled: true}, true // not the row's activation
		}
		if n == 0 {
			return gfx.EventResult{}, false
		}
		if s.Reorder != nil && event.Modifiers == gfx.ModifierAlt && (event.Key == gfx.KeyUp || event.Key == gfx.KeyDown) {
			return s.reorderByKey(row, event.Key == gfx.KeyUp)
		}
		how, ok := moveOf(event, s.Selection != nil)
		if !ok {
			return gfx.EventResult{}, false
		}
		target, d := row, 1
		switch event.Key {
		case gfx.KeyUp:
			target, d = target-1, -1
		case gfx.KeyDown:
			target++
		case gfx.KeyHome:
			target = 0
		case gfx.KeyEnd:
			target, d = n-1, -1
		case gfx.KeyPageUp:
			target, d = target-max(s.list.Last-s.list.First+1, 1), -1
		case gfx.KeyPageDown:
			target += max(s.list.Last-s.list.First+1, 1)
		default:
			return gfx.EventResult{}, false
		}
		target = min(max(target, 0), n-1)
		if s.isHeader(target) { // past the heading to the first row of its section, else back to where it was
			if j := s.step(target, d); j >= 0 {
				target = j
			} else if j := s.step(target, -d); j >= 0 {
				target = j
			} else {
				target = row
			}
		}
		if s.list.choice.move(s.choiceRows(), how, target) {
			s.markChanged(p.epoch + 1)
		}
		s.revealRow(target)
		return listFocus(s, target), true
	}
	return gfx.EventResult{}, false
}

// ListWheelX scrolls the rows of the List with RowWidth under the pointer sideways,
// by the horizontal wheel or by the wheel with Shift, within the panel under the
// pointer when there is one. It reports whether it moved a list, and whether the
// event was a sideways one alone, left with nothing to scroll down.
func (p *Page) ListWheelX(event gfx.ScrollEvent) (moved, only bool) {
	dx, only := event.DeltaX, event.DeltaY == 0
	if dx == 0 && event.Modifiers&gfx.ModifierShift != 0 {
		// The vertical wheel turned sideways: its page is sideways too.
		event.DeltaX, event.DeltaY = event.DeltaY, 0
		dx, only = event.DeltaX, true
	}
	if dx == 0 {
		return false, false
	}
	panel := int32(-1)
	if f := p.View.Frame; f != nil {
		panel = f.wheelPanel(event.X, event.Y)
	}
	step := wheelStep(dx, event.Precise) // a notch moves at least a line, as down the list
	for _, s := range p.listStates {
		in := &s.list
		if s.RowWidth <= 0 || in.f == nil {
			continue
		}
		route := in.f.scrollRouteFor(in.Scroll)
		if route == nil || !pointInRect(event.X, event.Y, route.visible) || panel >= 0 && route.root != panel || !in.f.rootAvailable(route.root) {
			continue
		}
		viewport := s.scrollViewportWidth()
		if s.RowWidth <= viewport {
			continue
		}
		// A page step moves by the width left for the rows.
		dx := step
		if event.Pages != 0 {
			dx = event.StepXIn(1, viewport)
		}
		before := s.ScrollX()
		s.ScrollToX(before + dx)
		return in.scrollX != before, only
	}
	return false, false
}

// listFocus is the result that moves the keyboard focus to row, visibly.
func listFocus(s *ListState, row int) gfx.EventResult {
	return gfx.EventResult{Handled: true, Repaint: true, Focus: s.list.rows.At(s.key(row)), FocusVisible: true}
}

// typeKey is the OnShortcut handler for printable keys no field is typing in: an
// open Menu's typeahead, then a Tree's, then a List's and its Primary+A, then a
// Table's Primary+A.
func (p *Page) TypeKey(event gfx.KeyEvent) (gfx.EventResult, bool) {
	if result, ok := p.TreeType(event); ok {
		return result, true
	}
	if result, ok := p.ListType(event); ok {
		return result, true
	}
	return p.tableType(event)
}

// rowSlotHeight is the room a row takes in the list: its rectangle and the
// vertical margins the layout puts around it. A row that sets one carries it
// between itself and the next, so measuring only the rectangle would leave the
// content the list scrolls to shorter than the rows it places, and the last
// rows could never be scrolled into view.
func rowSlotHeight(node *Node) float32 {
	return node.Rect.Height + node.Margin[0] + node.Margin[2]
}

// measureLists records the heights the layout gave the rows the Lists declared.
func (p *Page) measureLists() {
	for _, list := range p.lists {
		in := &list.state.list
		at := list.spacer // where the layout placed each row, from the first declared
		for k, node := range p.listRows[list.rows:list.until] {
			h := rowSlotHeight(&p.ctx.f.Nodes[node])
			if list.First+k == list.anchor {
				// The paint after this one keeps the anchor where the offset was chosen
				// for it, not where the rows above it measured in this paint put it.
				in.anchorRow, in.anchorAt = int32(list.anchor+1), list.anchorAt
				if moved := at - list.anchorAt; moved > 0.5 || moved < -0.5 {
					// Rows declared above it to fill the overscan measured at other
					// heights than estimated, so this paint shows it moved: paint
					// again with the offset kept rather than show that for a frame.
					p.retry = true
				}
			}
			at += h
			list.state.measured(list.First+k, h)
		}
		if list.pinned >= 0 {
			list.state.measured(list.pinnedRow, rowSlotHeight(&p.ctx.f.Nodes[list.pinned]))
		}
		if in.Scroll != nil && in.Scroll.contentInset != list.contentInset {
			// ContentInset is chained after List/Tree returns; retry so this
			// paint declares rows and pins the header for the active inset.
			p.retry = true
		}
		if list.state.clampX(in.scrollX) != in.scrollX {
			// The viewport widened after declaring the rows and their offset.
			p.retry = true
		}
		list.state.afterLayout() // the offset is the layout's now, not the request's
	}
	clear(p.lists)
	p.lists = p.lists[:0]
	p.listRows = p.listRows[:0]
}

// listForSelectAll returns the multi-select List whose row or area event targets.
func (p *Page) listForSelectAll(event gfx.KeyEvent) *ListState {
	for _, list := range p.listStates {
		in := &list.list
		if list.Selection == nil || in.f == nil || in.f.Surface == nil {
			continue
		}
		_, onRow := event.Target.In(in.rows)
		onArea := !event.Target.IsZero() && in.area >= 0 && int(in.area) < len(in.f.Nodes) && event.Target == in.f.Nodes[in.area].ID
		if onRow || onArea {
			return list
		}
	}
	return nil
}

// listType moves to the row whose name begins with the letters typed, from the row
// the keys are on, choosing it; and chooses every row on Primary+A in a list that
// chooses several.
func (p *Page) ListType(event gfx.KeyEvent) (gfx.EventResult, bool) {
	text := event.Text
	if text == "" && event.Key == gfx.KeySpace {
		text = " "
	}
	if text == "" {
		return gfx.EventResult{}, false
	}
	if isSelectAll(event) {
		if list := p.listForSelectAll(event); list != nil {
			list.selectAll(p.epoch + 1)
			return gfx.EventResult{Handled: true, Repaint: true}, true
		}
	}
	for _, s := range p.listStates {
		in := &s.list
		if in.f == nil || in.f.Surface == nil {
			continue
		}
		if _, onRow := event.Target.In(in.rows); !onRow {
			continue
		}
		if s.Label == nil || s.NoTypeahead || event.Modifiers&^gfx.ModifierShift != 0 {
			return gfx.EventResult{}, false
		}
		epoch := p.epoch + 1
		rows := MenuTypeaheadRows{
			N: s.list.n, ID: func(i int) gfx.ID { return s.list.rows.At(s.key(i)) }, Label: s.Label,
		}
		if s.Header != nil {
			rows.Disabled = s.isHeader
		}
		now := ClockEpoch.Add(s.list.f.Surface.Now())
		typing := text == " " && s.list.typeahead.Typing(now)
		if id, ok := s.list.typeahead.TypeRows(text, now, rows, event.Target); ok {
			if row := s.indexOf(id); row >= 0 {
				s.chooseRow(row, epoch)
				s.revealRow(row)
			}
			return gfx.EventResult{Handled: true, Repaint: true, Focus: id, FocusVisible: true}, true
		}
		if typing {
			return gfx.EventResult{Handled: true}, true
		}
		return gfx.EventResult{}, false
	}
	return gfx.EventResult{}, false
}

// holdGlidedRows works out, before the page paints, how much of each row of a
// list that glides may show. A row that came in is placed where the layout
// puts it at once, while the rows below it are still sliding down from where they
// were: it would be painted over them. It shows down to the top of the highest of
// those rows, which grows to the full row as they arrive, so the rows open like a
// folder rather than land on the ones below. A row that is itself sliding is left
// alone: two rows that change places pass each other, and both are seen to. It runs
// in the layout's frame, after the rows are placed and before they are painted, on
// the places the canvas shows, and costs a lookup of each visible row in the
// canvas's glides.
func (p *Page) holdGlidedRows() {
	f := p.ctx.f
	canvas := f.Surface
	if canvas == nil {
		return
	}
	for _, list := range p.lists {
		if list.state.Glide.Duration <= 0 {
			continue
		}
		below := float32(math.MaxFloat32) // the top of the highest row after this one that is shown above where it will be
		rows := p.listRows[list.rows:list.until]
		for k := len(rows) - 1; k >= 0; k-- {
			n := &f.Nodes[rows[k]]
			extra := &f.Exts[n.Ext]
			if !extra.glided {
				continue
			}
			layout := n.Rect.Y + extra.glideScroll.Y
			shown, known := layout, false
			if id := extra.glideIdentity(n); !id.IsZero() {
				if at, ok := canvas.GlideShown(id); ok {
					shown, known = at.Y, true
				}
			}
			resting := !known || shown-layout < 0.01 && layout-shown < 0.01
			if resting && below < layout+n.Rect.Height-0.01 {
				extra.glideHold, extra.glideHeld = max(below-shown, 0), true
			}
			below = min(below, shown)
		}
	}
}
