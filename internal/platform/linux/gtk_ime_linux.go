package linux

import (
	"sync"
	"unicode/utf8"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/text"
)

// gtkIME connects a window's focused text field to GTK's input method framework (GtkIMContext),
// which speaks to IBus, Fcitx, the compositor's text-input protocol or the built-in compose tables,
// whichever the desktop has. The keys the field would receive go to the context first; what it
// composes comes back as the text events a native editor produces, so the field shows marked text
// and commits the choice as it does on the other platforms. The input method owns the candidate
// window; this side says when the field has the keyboard and where its caret is.
type gtkIME struct {
	w            *gtkWindow
	g            *gtkLibrary
	ctx          uintptr
	clientWindow uintptr
	target       gfx.ID
	owner        text.CompositionIdentity
	tentative    bool
	// focused is whether the window has the keyboard; active is whether the context was told the
	// field does.
	focused bool
	active  bool
	// engineComposing is whether the context believes a composition is under way.
	engineComposing bool
	// session survives an empty native update until GTK supplies an end or result.
	session, ending bool
	discarding      bool
	nativeDepth     int
	// rootContext is the context of the outermost callContext, the call whose
	// deferred finishPreedit runs when the native depth returns to zero. A
	// synchronous end can use it to tell whether that defer already settles
	// the end without scheduling a second source.
	rootContext uintptr
	endTask     uintptr
	endSource   uint32
	cursor      [4]int32
	haveCursor  bool
	sources     surroundingState
	window      surrounding
	sent        bool
	hasSources  bool
	// A direct commit may be a shortcut; composition commits are always text.
	shortcutKey *platform.KeyEvent
}

func newGTKIME(w *gtkWindow) *gtkIME {
	ime := &gtkIME{w: w, g: w.g, target: w.text.input.Target,
		owner: w.text.state.CompositionIdentity, tentative: w.text.state.TentativeComposition}
	if !w.text.input.DisableIME {
		ime.open()
	}
	return ime
}

func (ime *gtkIME) open() {
	g, w := ime.g, ime.w
	ime.ctx = g.imMulticontextNew()
	cb := callbacks()
	g.connect(ime.ctx, "commit", cb.commit, w.id)
	g.connect(ime.ctx, "preedit-start", cb.preeditStart, w.id)
	g.connect(ime.ctx, "preedit-changed", cb.preedit, w.id)
	g.connect(ime.ctx, "preedit-end", cb.preeditEnd, w.id)
	g.connect(ime.ctx, "retrieve-surrounding", cb.surrounding, w.id)
	g.connect(ime.ctx, "delete-surrounding", cb.deleteSurrounding, w.id)
}

func (ime *gtkIME) sameOwner(input *platform.TextInput) bool {
	return input.Target == ime.target && input.State.CompositionIdentity == ime.owner && input.State.TentativeComposition == ime.tentative
}

// realized gives the context its window, which exists once the toplevel is realized.
func (ime *gtkIME) realized() {
	window := ime.g.widgetGetWindow(ime.w.toplevel)
	if window != 0 && ime.w.wl != nil {
		if ime.clientWindow == 0 {
			const gdkWindowChild, gdkInputOnly = 2, 1
			attrs := gdkWindowAttr{Width: 1, Height: 1, WindowType: gdkWindowChild, Class: gdkInputOnly}
			ime.clientWindow = ime.g.gdkWindowNew(window, &attrs, 0)
			if ime.clientWindow != 0 {
				ime.g.widgetRegisterWindow(ime.w.area, ime.clientWindow)
				empty := ime.g.cairoRegionRect(&[4]int32{})
				ime.g.gdkWindowInputShape(ime.clientWindow, empty, 0, 0)
				ime.g.cairoRegionDestroy(empty)
				ime.g.gdkWindowShow(ime.clientWindow)
			}
		}
		if ime.clientWindow != 0 {
			window = ime.clientWindow
		}
	}
	if window != 0 {
		ime.callContext(ime.ctx, func(context uintptr) { ime.g.imSetClientWindow(context, window) })
	}
}

func (ime *gtkIME) close() {
	context := ime.ctx
	if context == 0 {
		return
	}
	active := ime.active
	ime.clearEnd()
	ime.ctx, ime.active, ime.engineComposing = 0, false, false
	ime.session = false
	ime.haveCursor, ime.hasSources, ime.sent = false, false, false
	ime.shortcutKey = nil
	if active {
		ime.callContext(context, ime.g.imFocusOut)
	}
	ime.callContext(context, func(context uintptr) { ime.g.imSetClientWindow(context, 0) })
	if window := ime.clientWindow; window != 0 {
		ime.clientWindow = 0
		ime.g.widgetUnregisterWindow(ime.w.area, window)
		ime.g.gdkWindowDestroy(window)
	}
	ime.w.app.retireIME(context)
}

func (ime *gtkIME) callContext(context uintptr, call func(uintptr)) {
	if context == 0 {
		return
	}
	ime.g.objectRef(context)
	if ime.nativeDepth == 0 {
		ime.rootContext = context
	}
	ime.nativeDepth++
	defer func() {
		ime.nativeDepth--
		if ime.nativeDepth == 0 {
			ime.rootContext = 0
			ime.finishPreedit(context)
		}
		ime.g.objectUnref(context)
	}()
	call(context)
}

// setFocused records whether the window has the keyboard.
func (ime *gtkIME) setFocused(focused bool) {
	ime.focused = focused
	ime.sync()
}

// filtering reports whether keys should go to the context: a field has the keyboard.
func (ime *gtkIME) filtering() bool {
	return ime.ctx != 0 && ime.active && !ime.w.text.input.DisableIME
}

func (ime *gtkIME) composing() bool {
	return ime.engineComposing || ime.w.text.state.Composing || ime.session
}

func (ime *gtkIME) prepareKey() bool {
	context := ime.ctx
	// An end from an earlier signal batch cannot own the next independent key.
	if ime.nativeDepth == 0 {
		ime.finishPreedit(context)
	}
	return ime.current(context)
}

// filter gives a key event to the context and reports whether it took it. Whatever it composes
// arrives later as a commit or a preedit change.
func (ime *gtkIME) filter(event uintptr) bool {
	context := ime.ctx
	if context == 0 || ime.w.closed {
		return false
	}
	if !ime.prepareKey() {
		return true
	}
	handled := false
	ime.callContext(context, func(context uintptr) {
		handled = ime.g.imFilterKeypress(context, event) != 0
	})
	return handled
}

func (ime *gtkIME) filterShortcut(event uintptr, key platform.KeyEvent, directText string) bool {
	if !ime.prepareKey() {
		return true
	}
	if ime.composing() {
		return ime.filter(event)
	}
	key.Typed = directText
	ime.shortcutKey = &key
	defer func() { ime.shortcutKey = nil }()
	return ime.filter(event)
}

// sync brings the context's idea of focus and caret in line with the field. It runs after every
// frame, which is when the field changes, and does nothing when nothing has.
func (ime *gtkIME) sync() {
	if ime.w.closed {
		return
	}
	text := ime.w.text
	if text.input.DisableIME {
		ime.close()
		return
	}
	if ime.ctx == 0 {
		ime.target = text.input.Target
		ime.owner, ime.tentative = text.state.CompositionIdentity, text.state.TentativeComposition
		ime.open()
	}
	if !ime.sameOwner(&text.input) {
		ime.close()
		if ime.w.closed {
			return
		}
		ime.target = text.input.Target
		ime.owner, ime.tentative = text.state.CompositionIdentity, text.state.TentativeComposition
		ime.open()
	}
	context := ime.ctx
	want := ime.focused && text.enabled && !ime.w.nativeKeys
	switch {
	case want && !ime.active:
		ime.realized()
		if ime.ctx != context || ime.w.closed {
			return
		}
		ime.active, ime.haveCursor, ime.hasSources, ime.sent = true, false, false, false
		ime.callContext(context, ime.g.imFocusIn)
	case !want && ime.active:
		ime.active = false
		if !ime.focused && ime.composing() {
			ime.discardOnFocusOut(context)
			return
		}
		if ime.engineComposing || ime.session {
			ime.engineComposing = false
			ime.callContext(context, ime.g.imReset)
		}
		if ime.ctx != context || ime.w.closed || ime.focused && text.enabled && !ime.w.nativeKeys {
			return
		}
		ime.callContext(context, ime.g.imFocusOut)
	}
	if !ime.active || ime.ctx != context || ime.w.closed {
		return
	}
	// The field stopped composing without the context (a click moved the caret, the application
	// replaced the text): it must forget its composition or its next key continues one the user no
	// longer sees.
	if ime.engineComposing && !text.state.Composing {
		ime.engineComposing = false
		ime.callContext(context, ime.g.imReset)
		if ime.ctx != context || ime.w.closed {
			return
		}
	}
	ime.updateCursor()
	ime.updateSurrounding()
}

func (ime *gtkIME) discardOnFocusOut(context uintptr) {
	func() {
		ime.discarding = true
		defer func() { ime.discarding = false }()
		ime.callContext(context, ime.g.imReset)
		if ime.ctx == context && !ime.w.closed && !ime.active {
			ime.callContext(context, ime.g.imFocusOut)
		}
	}()
	if ime.current(context) && !ime.active {
		ime.ending = true
		ime.finishPreedit(context)
	}
}

// updateCursor tells the input method where the caret is in its client window.
func (ime *gtkIME) updateCursor() {
	w := ime.w
	x, y, width, height := ime.caretRectangle()
	left, top := int32(x*w.ratio), int32(y*w.ratio)
	w.g.widgetTranslate(w.area, w.toplevel, left, top, &left, &top)
	location := [4]int32{left, top, int32(width * w.ratio), int32(height * w.ratio)}
	if ime.haveCursor && location == ime.cursor {
		return
	}
	ime.cursor, ime.haveCursor = location, true
	ime.callContext(ime.ctx, func(context uintptr) { ime.g.imSetCursorRect(context, &location) })
}

// caretRectangle is the caret in window coordinates: the line the field draws, or for a terminal,
// which draws none, the cell where its input goes.
func (ime *gtkIME) caretRectangle() (x, y, width, height float32) {
	text := ime.w.text
	input := &text.input
	if input.Placed && input.CaretHeight > 0 {
		return input.CaretX, input.CaretY, input.CaretWidth, input.CaretHeight
	}
	if input.Terminal || text.caret.Bounds.Height == 0 {
		return input.X, input.Y, 1, input.Height
	}
	caret := text.caret.Bounds
	return caret.X, caret.Y, caret.Width, caret.Height
}

// updateSurrounding keeps the context's copy of the text around the caret current. A password, and
// a terminal whose text is not a document, tell it nothing.
func (ime *gtkIME) updateSurrounding() {
	text := ime.w.text
	var sources surroundingState
	if !text.input.Secure && !text.input.Terminal {
		sources = text.state
	}
	if ime.hasSources && sameSurrounding(&sources, &ime.sources) {
		return
	}
	ime.sources, ime.hasSources = sources, true
	ime.window = surroundingOf(sources)
	ime.sent = false
}

// retrieveSurrounding answers the context asking for the text around the caret.
func (ime *gtkIME) retrieveSurrounding() uintptr {
	if !ime.active || !ime.hasSources {
		return 0
	}
	window := ime.window
	bytesBefore := text.ByteOffsetOf(window.Text, window.Cursor)
	data := cString(window.Text)
	ime.sent = true
	ime.callContext(ime.ctx, func(context uintptr) {
		ime.g.imSetSurrounding(context, &data[0], int32(len(data)-1), int32(bytesBefore))
	})
	return 1
}

// deleteSurrounding deletes the text around the caret the context is about to convert again.
func (ime *gtkIME) deleteSurrounding(offset, count int) uintptr {
	if !ime.active || !ime.hasSources {
		return 0
	}
	r, ok := ime.window.fieldRange(offset, count)
	if !ok {
		return 0
	}
	ime.apply(platform.TextEvent{Kind: platform.TextInsert, Replacement: r, HasReplacement: true})
	return 1
}

func (ime *gtkIME) commit(value string) {
	if ime.discarding || !ime.current(ime.ctx) {
		return
	}
	context, revision := ime.ctx, ime.w.text.stateRevision
	composing := ime.composing()
	if key := ime.shortcutKey; key != nil && !composing && value == key.Typed {
		frameRevision := ime.w.text.inputRevision
		frame, handled, err := ime.w.config.OnShortcut(*key)
		if err != nil {
			ime.w.present(platform.Frame{}, err)
			return
		}
		if ime.ctx != context || ime.w.closed || ime.w.text.stateRevision != revision {
			return
		}
		// A geometry-only update invalidates the returned frame, not this key.
		if ime.w.text.inputRevision == frameRevision {
			ime.w.present(frame, nil)
		}
		if handled || ime.ctx != context || ime.w.closed || ime.w.text.stateRevision != revision {
			return
		}
	}
	result := ime.tentative && ime.session
	ime.clearEnd()
	ime.session = false
	ime.engineComposing = false
	event := platform.TextEvent{Kind: platform.TextInsert, Text: value}
	if result {
		event.CompositionPhase = text.CompositionResult
	}
	ime.apply(event)
}

func (ime *gtkIME) preeditStarted() {
	context := ime.ctx
	ime.finishPreedit(context)
	if ime.current(context) {
		ime.session, ime.engineComposing = true, true
	}
}

func (ime *gtkIME) preeditEnded() {
	if !ime.session {
		return
	}
	ime.ending, ime.engineComposing = true, false
	if ime.endTask != 0 {
		return
	}
	if ime.nativeDepth > 0 && ime.rootContext == ime.ctx {
		// The enclosing callContext settles this end in its deferred
		// finishPreedit when the native call returns. Scheduling a task and
		// an idle source here would allocate both and remove them again in
		// the same call, on every synchronous composition end.
		return
	}
	// GTK can emit end before commit in one native call. An idle fallback also
	// settles asynchronous ends after the current native signal batch returns.
	context := ime.ctx
	var task uintptr
	task = ime.w.app.tasks.add(func() {
		if ime.endTask != task {
			return
		}
		ime.endTask, ime.endSource = 0, 0
		ime.finishPreedit(context)
	})
	ime.endTask = task
	ime.endSource = ime.g.idleAdd(callbacks().task, task)
}

func (ime *gtkIME) current(context uintptr) bool {
	return context != 0 && ime.ctx == context && ime.w.ime == ime && !ime.w.closed &&
		!ime.w.app.stopping && ime.w.text.enabled && !ime.w.text.input.DisableIME && ime.sameOwner(&ime.w.text.input)
}

func (ime *gtkIME) clearEnd() {
	ime.ending = false
	if ime.endSource != 0 {
		ime.g.sourceRemove(ime.endSource)
		ime.endSource = 0
	}
	if ime.endTask != 0 {
		ime.w.app.tasks.take(ime.endTask)
		ime.endTask = 0
	}
}

func (ime *gtkIME) finishPreedit(context uintptr) {
	if context != ime.ctx || !ime.ending {
		return
	}
	ime.clearEnd()
	ime.session, ime.engineComposing = false, false
	if !ime.current(context) {
		return
	}
	event := platform.TextEvent{Kind: platform.TextCancelComposition}
	if ime.tentative {
		event.CompositionPhase = text.CompositionCancel
	} else if !ime.w.text.state.Composing {
		return
	}
	ime.apply(event)
}

// preeditChanged shows the text being composed as marked text, or removes it.
func (ime *gtkIME) preeditChanged() {
	context := ime.ctx
	if !ime.current(context) {
		return
	}
	ime.g.objectRef(context)
	defer ime.g.objectUnref(context)
	revision := ime.w.text.stateRevision
	var str, attrs uintptr
	var cursor int32
	ime.g.imGetPreedit(context, &str, &attrs, &cursor)
	value := goString(str)
	if str != 0 {
		ime.g.gFree(str)
	}
	selection := text.Range{}
	length := utf8.RuneCountInString(value)
	selection.Start = min(max(int(cursor), 0), length)
	selection.End = selection.Start
	if attrs != 0 {
		if clause, ok := ime.clause(attrs, value); ok {
			selection = clause
		}
		ime.g.attrListUnref(attrs)
	}
	if ime.ctx != context || ime.w.closed || ime.w.text.stateRevision != revision {
		return
	}
	ime.engineComposing = value != ""
	if value == "" && !ime.session {
		return
	}
	// A legacy context can report no preedit after the field already left the
	// composition: sync resets the context when the field stops composing on its
	// own, and that reset emits this update while the session is still open. The
	// editor is not composing, so there is no marked text to clear, and an empty
	// legacy marked update would replace the selection the click that ended the
	// composition just made. The pending end settles the session instead.
	if value == "" && !ime.tentative && !ime.w.text.state.Composing {
		return
	}
	ime.session = true
	event := platform.TextEvent{Kind: platform.TextSetMarked, Text: value, MarkedSelection: selection}
	if ime.tentative {
		event.CompositionPhase = text.CompositionUpdate
	}
	ime.apply(event)
}

const pangoAttrBackground = 10

type pangoClauseRange struct{ start, end uint32 }

var pangoClauseFilter = sync.OnceValue(func() uintptr {
	return purego.NewCallback(func(attribute uintptr, result *pangoClauseRange) int32 {
		if result.start == result.end {
			kind := *(*uint32)(unsafePointer(*(*uintptr)(unsafePointer(attribute))))
			start := *(*uint32)(unsafe.Add(unsafePointer(attribute), 8))
			end := *(*uint32)(unsafe.Add(unsafePointer(attribute), 12))
			if kind == pangoAttrBackground && start < end {
				*result = pangoClauseRange{start, end}
			}
		}
		// Inspect the original attributes without removing or copying them.
		return 0
	})
})

// clause is the part of the preedit the input method shows as selected: the clause being
// converted, which it marks with a background attribute (or, in some modules, a stronger
// underline). The underline an input method puts under the whole preedit is what marked text is
// already drawn with.
func (ime *gtkIME) clause(attrs uintptr, value string) (text.Range, bool) {
	var clause pangoClauseRange
	ime.g.attrListFilter(attrs, pangoClauseFilter(), &clause)
	if clause.start == clause.end {
		return text.Range{}, false
	}
	offsets := make([]int, 0, len(value)+1)
	for index := range value {
		offsets = append(offsets, index)
	}
	offsets = append(offsets, len(value))
	runeOf := func(byteIndex uint32) int {
		for rune, offset := range offsets {
			if uint32(offset) >= byteIndex {
				return rune
			}
		}
		return len(offsets) - 1
	}
	return text.Range{Start: runeOf(clause.start), End: runeOf(clause.end)}, true
}

// apply runs one text event through the field and presents the result.
func (ime *gtkIME) apply(event platform.TextEvent) {
	if ime.discarding {
		return
	}
	frame, err := ime.w.text.textEvent(event)
	ime.w.present(frame, err)
}
