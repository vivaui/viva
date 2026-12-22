//go:build darwin || linux || windows

package capi

import (
	"errors"
	"fmt"
	"sync/atomic"
)

// The experimental single-build ABI constants. They must match viva.h; the C
// side asserts the struct layouts at compile time and TestABISizes asserts the
// Go side agrees.
const (
	abiMajor  = 1
	abiMinor  = 1
	buildID   = 1
	minPlugin = abiSizeVivaPlugin
)

// Feature bits of the host ABI word.
const (
	featureRedraw         = uint64(1 << 0)
	featureNativeTextures = uint64(1 << 1)
)

// Status codes. Must match viva.h.
const (
	statusOK           = int32(0)
	statusInvalidArg   = int32(1)
	statusStaleCtx     = int32(2)
	statusWrongThread  = int32(3)
	statusLimit        = int32(4)
	statusCallback     = int32(5)
	statusIncompatible = int32(6)
	statusNotActive    = int32(7)
	statusInternal     = int32(8)
	statusWrongPhase   = int32(9)
)

// Per-call and per-frame budgets. They are deliberately small: a plugin
// declares controls, it does not build a data structure in C.
const (
	maxTextBytes        = 64 * 1024
	maxFrameTextBytes   = 1024 * 1024
	maxElementsPerFrame = 4096
	maxDepth            = 32
	maxArgsSize         = 4096
	maxDeferredPending  = 4096

	// maxAnimationsPerSlot bounds the callback/user entries retained for one
	// slot across paints. Like maxImagesPerInstance (256), an animation entry
	// is a retained resource rather than a transient element of one frame; the
	// per-frame element budget would allow 4096 retained callbacks per slot.
	maxAnimationsPerSlot = 256
)

// Status is a C ABI status code. A host that calls a plugin's own functions
// reads the codes it returns through these names.
type Status int32

// The status codes, by name.
const (
	StatusOK           = Status(statusOK)
	StatusInvalidArg   = Status(statusInvalidArg)
	StatusStaleCtx     = Status(statusStaleCtx)
	StatusWrongThread  = Status(statusWrongThread)
	StatusLimit        = Status(statusLimit)
	StatusCallback     = Status(statusCallback)
	StatusIncompatible = Status(statusIncompatible)
	StatusNotActive    = Status(statusNotActive)
	StatusInternal     = Status(statusInternal)
	StatusWrongPhase   = Status(statusWrongPhase)
)

func (s Status) String() string {
	switch int32(s) {
	case statusOK:
		return "OK"
	case statusInvalidArg:
		return "INVALID_ARG"
	case statusStaleCtx:
		return "STALE_CTX"
	case statusWrongThread:
		return "WRONG_THREAD"
	case statusLimit:
		return "LIMIT"
	case statusCallback:
		return "CALLBACK"
	case statusIncompatible:
		return "INCOMPATIBLE"
	case statusNotActive:
		return "NOT_ACTIVE"
	case statusInternal:
		return "INTERNAL"
	case statusWrongPhase:
		return "WRONG_PHASE"
	default:
		return fmt.Sprintf("STATUS(%d)", int32(s))
	}
}

// HostFeatures reports the features the host offers a plugin.
func HostFeatures() uint64 {
	features := featureRedraw
	if nativeTexturesSupported {
		features |= featureNativeTextures
	}
	return features
}

// hostABI packs the host contract into the word viva_plugin_open receives:
// major | minor<<16 | build id<<32 | features<<48.
func hostABI() uint64 {
	return uint64(abiMajor) | uint64(abiMinor)<<16 | uint64(buildID)<<32 | HostFeatures()<<48
}

// validatePluginHeader checks a plugin's own table against the host contract.
// Both backends call it, so a plugin is rejected the same way either way.
func validatePluginHeader(size, major, minor, reserved uint32, features uint64, hasCallbacks bool) error {
	if major != abiMajor {
		return fmt.Errorf("capi: plugin ABI major %d, host %d", major, abiMajor)
	}
	if minor != abiMinor {
		return fmt.Errorf("capi: plugin ABI minor %d, host %d", minor, abiMinor)
	}
	if reserved != buildID {
		return fmt.Errorf("capi: plugin build id %d, host %d", reserved, buildID)
	}
	if size < minPlugin {
		return fmt.Errorf("capi: plugin table is %d bytes, need %d", size, minPlugin)
	}
	if unsupported := features &^ HostFeatures(); unsupported != 0 {
		return fmt.Errorf("capi: plugin needs host features %#x the host does not offer", unsupported)
	}
	if !hasCallbacks {
		return errors.New("capi: plugin table has a null draw/stop/destroy callback")
	}
	return nil
}

// State is the lifecycle of one mounted plugin instance. The sequence is the
// same for both backends: loaded, active, draining, stopped, destroyed,
// retained.
type State int

const (
	StateLoaded State = iota
	StateActive
	StateDraining
	StateStopped
	StateDestroyed
	StateRetained
)

func (s State) String() string {
	switch s {
	case StateLoaded:
		return "loaded"
	case StateActive:
		return "active"
	case StateDraining:
		return "draining"
	case StateStopped:
		return "stopped"
	case StateDestroyed:
		return "destroyed"
	case StateRetained:
		return "retained"
	default:
		return fmt.Sprintf("state(%d)", int(s))
	}
}

// MountVersion is the slot-level MemoOn value of one plugin slot. Lifecycle
// generation and content version (revision) move independently: disable/enable
// moves Lifecycle, an accepted redraw moves Content. A slot is declared again
// exactly when this value changes; subtrees inside the slot carry their own
// content versions through VIVA_OP_MEMO.
type MountVersion struct {
	Lifecycle uint64
	Content   uint64
	Active    bool
}

// Counters is a snapshot of what the host observed.
type Counters struct {
	PluginOpen           int64
	PluginDraw           int64
	PluginStop           int64
	PluginDestroy        int64
	PluginErrors         int64
	Column               int64
	Row                  int64
	Text                 int64
	Button               int64
	Paragraph            int64
	Icon                 int64
	ImageRegister        int64
	Image                int64
	ImageRelease         int64
	ButtonVariant        int64
	Spacer               int64
	Divider              int64
	Flow                 int64
	Stack                int64
	Slot                 int64
	Layout               int64
	Style                int64
	Control              int64
	Key                  int64
	Focus                int64
	CustomLayout         int64
	LayoutCallbacks      int64
	LayoutRejected       int64
	LayoutCallbackErrors int64
	LayoutQueries        int64
	LayoutSets           int64
	Draw                 int64
	DrawCallbacks        int64
	DrawRejected         int64
	DrawCallbackErrors   int64
	PaintRect            int64
	PaintRounded         int64
	PaintClip            int64
	PaintUnclip          int64
	PaintTextRuns        int64
	PaintGrid            int64
	PaintGridLines       int64
	PaintGridRuns        int64
	MonoCell             int64
	RequestFrame         int64
	ThemeQuery           int64
	TextWidth            int64
	TextCaret            int64
	TextHit              int64
	TextSelection        int64
	TextWrap             int64
	KeymapFromKey        int64
	KeymapFromPointer    int64
	KeymapParse          int64
	KeymapValid          int64
	KeymapLabel          int64
	KeymapName           int64
	KeymapKeycaps        int64
	PaintPath            int64
	PaintText            int64
	PaintImage           int64
	PaintTexture         int64
	Memo                 int64
	MemoMiss             int64
	MemoHit              int64
	ChildCallbacks       int64
	RejectedStaleCtx     int64
	RejectedWrongThread  int64
	RejectedInactive     int64
	RejectedInvalid      int64
	RejectedLimit        int64
	RejectedWrongPhase   int64
	RedrawAccepted       int64
	RedrawCoalesced      int64
	RedrawStale          int64
	KeyCallbacks         int64
	PointerCallbacks     int64
	ScrollCallbacks      int64
	TextCallbacks        int64
	PasteCallbacks       int64
	FocusCallbacks       int64
	EditCallbacks        int64
	TextField            int64
	TextArea             int64
	AfterScheduled       int64
	AfterCancelled       int64
	AfterRan             int64
	AfterDropped         int64
	Animate              int64
	AnimateCallbacks     int64
	AnimateDropped       int64
	AnimateCancelled     int64
	Panics               int64
	MaxDepth             int64
	ActiveInstances      int64
	ActiveScopes         int64
	Leases               int64
	CallsAfterStop       int64
	ViewCalls            int64
	MemoRuns             int64
	Scroll               int64
	ScrollTo             int64
	ScrollToKey          int64
	ScrollRestores       int64
	List                 int64
	ListRows             int64
	TreeCreate           int64
	TreeRelease          int64
	TreeSetNodes         int64
	TreeUpdateNode       int64
	TreeSetExpanded      int64
	TreeSelect           int64
	TreeFocus            int64
	TreeScroll           int64
	TreeDeclare          int64
	TreeState            int64
	Table                int64
	TableColumn          int64
	TableRow             int64
	TableSelect          int64
	TableSort            int64
	TableFocus           int64
	TableChosen          int64
	TableStates          int64
}

type counters struct {
	pluginOpen           atomic.Int64
	pluginDraw           atomic.Int64
	pluginStop           atomic.Int64
	pluginDestroy        atomic.Int64
	pluginErrors         atomic.Int64
	column               atomic.Int64
	row                  atomic.Int64
	text                 atomic.Int64
	button               atomic.Int64
	paragraph            atomic.Int64
	icon                 atomic.Int64
	imageRegister        atomic.Int64
	image                atomic.Int64
	imageRelease         atomic.Int64
	buttonVariant        atomic.Int64
	spacer               atomic.Int64
	divider              atomic.Int64
	flow                 atomic.Int64
	stack                atomic.Int64
	slot                 atomic.Int64
	layout               atomic.Int64
	style                atomic.Int64
	control              atomic.Int64
	key                  atomic.Int64
	focus                atomic.Int64
	draw                 atomic.Int64
	drawCallbacks        atomic.Int64
	drawRejected         atomic.Int64
	drawCallbackErrors   atomic.Int64
	paintRect            atomic.Int64
	paintRounded         atomic.Int64
	paintClip            atomic.Int64
	paintUnclip          atomic.Int64
	paintTextRuns        atomic.Int64
	paintGrid            atomic.Int64
	paintGridLines       atomic.Int64
	paintGridRuns        atomic.Int64
	monoCell             atomic.Int64
	requestFrame         atomic.Int64
	themeQuery           atomic.Int64
	textWidth            atomic.Int64
	textCaret            atomic.Int64
	textHit              atomic.Int64
	textSelection        atomic.Int64
	textWrap             atomic.Int64
	keymapFromKey        atomic.Int64
	keymapFromPointer    atomic.Int64
	keymapParse          atomic.Int64
	keymapValid          atomic.Int64
	keymapLabel          atomic.Int64
	keymapName           atomic.Int64
	keymapKeycaps        atomic.Int64
	paintPath            atomic.Int64
	paintText            atomic.Int64
	paintImage           atomic.Int64
	paintTexture         atomic.Int64
	tooltip              atomic.Int64
	menu                 atomic.Int64
	contextMenu          atomic.Int64
	menuRow              atomic.Int64
	popover              atomic.Int64
	dialog               atomic.Int64
	shortcut             atomic.Int64
	dragSource           atomic.Int64
	dragTarget           atomic.Int64
	dragAccept           atomic.Int64
	dragDrop             atomic.Int64
	memo                 atomic.Int64
	memoMiss             atomic.Int64
	memoHit              atomic.Int64
	childCallbacks       atomic.Int64
	rejectedStale        atomic.Int64
	rejectedWrongThread  atomic.Int64
	rejectedInactive     atomic.Int64
	rejectedInvalid      atomic.Int64
	rejectedLimit        atomic.Int64
	rejectedWrongPhase   atomic.Int64
	redrawAccepted       atomic.Int64
	redrawCoalesced      atomic.Int64
	redrawStale          atomic.Int64
	keyCallbacks         atomic.Int64
	pointerCallbacks     atomic.Int64
	scrollCallbacks      atomic.Int64
	textCallbacks        atomic.Int64
	pasteCallbacks       atomic.Int64
	focusCallbacks       atomic.Int64
	editCallbacks        atomic.Int64
	textField            atomic.Int64
	textArea             atomic.Int64
	afterScheduled       atomic.Int64
	afterCancelled       atomic.Int64
	afterRan             atomic.Int64
	afterDropped         atomic.Int64
	animate              atomic.Int64
	animateCallbacks     atomic.Int64
	animateDropped       atomic.Int64
	animateCancelled     atomic.Int64
	panics               atomic.Int64
	maxDepth             atomic.Int64
	activeInstances      atomic.Int64
	activeScopes         atomic.Int64
	leases               atomic.Int64
	callsAfterStop       atomic.Int64
	viewCalls            atomic.Int64
	memoRuns             atomic.Int64
	scroll               atomic.Int64
	scrollTo             atomic.Int64
	scrollToKey          atomic.Int64
	scrollRestores       atomic.Int64
	list                 atomic.Int64
	listRows             atomic.Int64
	customLayout         atomic.Int64
	layoutCallbacks      atomic.Int64
	layoutRejected       atomic.Int64
	layoutCallbackErrors atomic.Int64
	layoutQueries        atomic.Int64
	layoutSets           atomic.Int64
	treeCreate           atomic.Int64
	treeRelease          atomic.Int64
	treeSetNodes         atomic.Int64
	treeUpdateNode       atomic.Int64
	treeSetExpanded      atomic.Int64
	treeSelect           atomic.Int64
	treeFocus            atomic.Int64
	treeScroll           atomic.Int64
	treeDeclare          atomic.Int64
	treeState            atomic.Int64
	table                atomic.Int64
	tableColumn          atomic.Int64
	tableRow             atomic.Int64
	tableSelect          atomic.Int64
	tableSort            atomic.Int64
	tableFocus           atomic.Int64
	tableChosen          atomic.Int64
	tableStates          atomic.Int64
}

var stats counters

// Stats returns a snapshot of the package counters.
func Stats() Counters {
	return Counters{
		PluginOpen:           stats.pluginOpen.Load(),
		PluginDraw:           stats.pluginDraw.Load(),
		PluginStop:           stats.pluginStop.Load(),
		PluginDestroy:        stats.pluginDestroy.Load(),
		PluginErrors:         stats.pluginErrors.Load(),
		Column:               stats.column.Load(),
		Row:                  stats.row.Load(),
		Text:                 stats.text.Load(),
		Button:               stats.button.Load(),
		Paragraph:            stats.paragraph.Load(),
		Icon:                 stats.icon.Load(),
		ImageRegister:        stats.imageRegister.Load(),
		Image:                stats.image.Load(),
		ImageRelease:         stats.imageRelease.Load(),
		ButtonVariant:        stats.buttonVariant.Load(),
		Spacer:               stats.spacer.Load(),
		Divider:              stats.divider.Load(),
		Flow:                 stats.flow.Load(),
		Stack:                stats.stack.Load(),
		Slot:                 stats.slot.Load(),
		Layout:               stats.layout.Load(),
		Style:                stats.style.Load(),
		Control:              stats.control.Load(),
		Key:                  stats.key.Load(),
		Focus:                stats.focus.Load(),
		Draw:                 stats.draw.Load(),
		DrawCallbacks:        stats.drawCallbacks.Load(),
		DrawRejected:         stats.drawRejected.Load(),
		DrawCallbackErrors:   stats.drawCallbackErrors.Load(),
		PaintRect:            stats.paintRect.Load(),
		PaintRounded:         stats.paintRounded.Load(),
		PaintClip:            stats.paintClip.Load(),
		PaintUnclip:          stats.paintUnclip.Load(),
		PaintTextRuns:        stats.paintTextRuns.Load(),
		PaintGrid:            stats.paintGrid.Load(),
		PaintGridLines:       stats.paintGridLines.Load(),
		PaintGridRuns:        stats.paintGridRuns.Load(),
		MonoCell:             stats.monoCell.Load(),
		RequestFrame:         stats.requestFrame.Load(),
		ThemeQuery:           stats.themeQuery.Load(),
		TextWidth:            stats.textWidth.Load(),
		TextCaret:            stats.textCaret.Load(),
		TextHit:              stats.textHit.Load(),
		TextSelection:        stats.textSelection.Load(),
		TextWrap:             stats.textWrap.Load(),
		KeymapFromKey:        stats.keymapFromKey.Load(),
		KeymapFromPointer:    stats.keymapFromPointer.Load(),
		KeymapParse:          stats.keymapParse.Load(),
		KeymapValid:          stats.keymapValid.Load(),
		KeymapLabel:          stats.keymapLabel.Load(),
		KeymapName:           stats.keymapName.Load(),
		KeymapKeycaps:        stats.keymapKeycaps.Load(),
		PaintPath:            stats.paintPath.Load(),
		PaintText:            stats.paintText.Load(),
		PaintImage:           stats.paintImage.Load(),
		PaintTexture:         stats.paintTexture.Load(),
		Memo:                 stats.memo.Load(),
		MemoMiss:             stats.memoMiss.Load(),
		MemoHit:              stats.memoHit.Load(),
		ChildCallbacks:       stats.childCallbacks.Load(),
		RejectedStaleCtx:     stats.rejectedStale.Load(),
		RejectedWrongThread:  stats.rejectedWrongThread.Load(),
		RejectedInactive:     stats.rejectedInactive.Load(),
		RejectedInvalid:      stats.rejectedInvalid.Load(),
		RejectedLimit:        stats.rejectedLimit.Load(),
		RejectedWrongPhase:   stats.rejectedWrongPhase.Load(),
		RedrawAccepted:       stats.redrawAccepted.Load(),
		RedrawCoalesced:      stats.redrawCoalesced.Load(),
		RedrawStale:          stats.redrawStale.Load(),
		KeyCallbacks:         stats.keyCallbacks.Load(),
		PointerCallbacks:     stats.pointerCallbacks.Load(),
		ScrollCallbacks:      stats.scrollCallbacks.Load(),
		TextCallbacks:        stats.textCallbacks.Load(),
		PasteCallbacks:       stats.pasteCallbacks.Load(),
		FocusCallbacks:       stats.focusCallbacks.Load(),
		EditCallbacks:        stats.editCallbacks.Load(),
		TextField:            stats.textField.Load(),
		TextArea:             stats.textArea.Load(),
		AfterScheduled:       stats.afterScheduled.Load(),
		AfterCancelled:       stats.afterCancelled.Load(),
		AfterRan:             stats.afterRan.Load(),
		AfterDropped:         stats.afterDropped.Load(),
		Animate:              stats.animate.Load(),
		AnimateCallbacks:     stats.animateCallbacks.Load(),
		AnimateDropped:       stats.animateDropped.Load(),
		AnimateCancelled:     stats.animateCancelled.Load(),
		Panics:               stats.panics.Load(),
		MaxDepth:             stats.maxDepth.Load(),
		ActiveInstances:      stats.activeInstances.Load(),
		ActiveScopes:         stats.activeScopes.Load(),
		Leases:               stats.leases.Load(),
		CallsAfterStop:       stats.callsAfterStop.Load(),
		ViewCalls:            stats.viewCalls.Load(),
		MemoRuns:             stats.memoRuns.Load(),
		Scroll:               stats.scroll.Load(),
		ScrollTo:             stats.scrollTo.Load(),
		ScrollToKey:          stats.scrollToKey.Load(),
		ScrollRestores:       stats.scrollRestores.Load(),
		List:                 stats.list.Load(),
		ListRows:             stats.listRows.Load(),
		CustomLayout:         stats.customLayout.Load(),
		LayoutCallbacks:      stats.layoutCallbacks.Load(),
		LayoutRejected:       stats.layoutRejected.Load(),
		LayoutCallbackErrors: stats.layoutCallbackErrors.Load(),
		LayoutQueries:        stats.layoutQueries.Load(),
		LayoutSets:           stats.layoutSets.Load(),
		TreeCreate:           stats.treeCreate.Load(),
		TreeRelease:          stats.treeRelease.Load(),
		TreeSetNodes:         stats.treeSetNodes.Load(),
		TreeUpdateNode:       stats.treeUpdateNode.Load(),
		TreeSetExpanded:      stats.treeSetExpanded.Load(),
		TreeSelect:           stats.treeSelect.Load(),
		TreeFocus:            stats.treeFocus.Load(),
		TreeScroll:           stats.treeScroll.Load(),
		TreeDeclare:          stats.treeDeclare.Load(),
		TreeState:            stats.treeState.Load(),
		Table:                stats.table.Load(),
		TableColumn:          stats.tableColumn.Load(),
		TableRow:             stats.tableRow.Load(),
		TableSelect:          stats.tableSelect.Load(),
		TableSort:            stats.tableSort.Load(),
		TableFocus:           stats.tableFocus.Load(),
		TableChosen:          stats.tableChosen.Load(),
		TableStates:          stats.tableStates.Load(),
	}
}
