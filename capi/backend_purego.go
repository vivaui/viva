//go:build (darwin || linux || windows) && !capi_cgo

package capi

import (
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/ebitengine/purego"
)

// The default build. viva.h has one call entry, so purego needs exactly one
// process-level callback for every declaration of every plugin in every page,
// and no C is compiled or linked into the host at all.
type puregoBackend struct{}

var pure struct {
	once  sync.Once
	call  uintptr
	count atomic.Int64
}

func initPurego() {
	pure.once.Do(func() {
		pure.call = purego.NewCallback(pureDispatch)
		pure.count.Store(1)
	})
}

func (puregoBackend) Name() string { return "purego" }

func (puregoBackend) CallbackCount() int64 {
	initPurego()
	return pure.count.Load()
}

func init() {
	active = puregoBackend{}
}

func callOpen(fn uintptr, abi, owner, generation uint64, plugin, instanceOut *unsafe.Pointer) int32 {
	initPurego()
	r1, _, _ := purego.SyscallN(fn, pure.call, uintptr(abi), uintptr(owner), uintptr(generation), uintptr(unsafe.Pointer(plugin)), uintptr(unsafe.Pointer(instanceOut)))
	return int32(r1)
}

// SyscallN's variadic argument storage escapes. Each synchronous call owns
// its words until return, including while the plugin reenters the host.
// Only use this for integer handles and buffers already pinned by the caller.
type callWords [5]uintptr

var wordPool = sync.Pool{New: func() any { return new(callWords) }}

func (words *callWords) invoke(fn uintptr, count int) int32 {
	defer func() {
		clear(words[:])
		wordPool.Put(words)
	}()
	r1, _, _ := purego.SyscallN(fn, words[:count]...)
	return int32(r1)
}

func callDraw(fn uintptr, ctx uint64, instance uintptr) int32 {
	words := wordPool.Get().(*callWords)
	*words = callWords{uintptr(ctx), instance}
	return words.invoke(fn, 2)
}

func callChildren(fn uintptr, ctx uint64, user uintptr) int32 {
	return callDraw(fn, ctx, user)
}

func callLifecycle(fn, instance uintptr) int32 {
	r1, _, _ := purego.SyscallN(fn, instance)
	return int32(r1)
}

func callListRow(fn uintptr, ctx uint64, user uintptr, row, key uint32) int32 {
	words := wordPool.Get().(*callWords)
	*words = callWords{uintptr(ctx), user, uintptr(row), uintptr(key)}
	return words.invoke(fn, 4)
}

func callPaint(fn uintptr, ctx, owner, generation uint64, info *paintInfoC, user uintptr) int32 {
	r1, _, _ := purego.SyscallN(fn, uintptr(ctx), uintptr(owner), uintptr(generation), uintptr(unsafe.Pointer(info)), user)
	return int32(r1)
}

func callPaintEx(fn uintptr, ctx, owner, generation uint64, info *paintInfoExC, user uintptr) int32 {
	r1, _, _ := purego.SyscallN(fn, uintptr(ctx), uintptr(owner), uintptr(generation), uintptr(unsafe.Pointer(info)), user)
	return int32(r1)
}

func callLayout(fn uintptr, ctx, owner, generation uint64, info *layoutInfoC, user uintptr) int32 {
	// pluginLayout.invoke pins info until this synchronous call completes.
	words := wordPool.Get().(*callWords)
	*words = callWords{uintptr(ctx), uintptr(owner), uintptr(generation), uintptr(unsafe.Pointer(info)), user}
	return words.invoke(fn, 5)
}

func callKey(fn uintptr, owner, generation uint64, event *keyEventC, user uintptr) int32 {
	r1, _, _ := purego.SyscallN(fn, uintptr(owner), uintptr(generation), uintptr(unsafe.Pointer(event)), user)
	return int32(r1)
}

func callKeyEx(fn uintptr, owner, generation uint64, event *keyEventExC, user uintptr) int32 {
	r1, _, _ := purego.SyscallN(fn, uintptr(owner), uintptr(generation), uintptr(unsafe.Pointer(event)), user)
	return int32(r1)
}

func callPointer(fn uintptr, owner, generation uint64, event *pointerEventC, user uintptr) int32 {
	r1, _, _ := purego.SyscallN(fn, uintptr(owner), uintptr(generation), uintptr(unsafe.Pointer(event)), user)
	return int32(r1)
}

func callScroll(fn uintptr, owner, generation uint64, event *scrollEventC, user uintptr) int32 {
	r1, _, _ := purego.SyscallN(fn, uintptr(owner), uintptr(generation), uintptr(unsafe.Pointer(event)), user)
	return int32(r1)
}
func callText(fn uintptr, owner, generation uint64, event *textEventC, state *textStateC, user uintptr) int32 {
	r1, _, _ := purego.SyscallN(fn, uintptr(owner), uintptr(generation), uintptr(unsafe.Pointer(event)), uintptr(unsafe.Pointer(state)), user)
	return int32(r1)
}
func callPaste(fn uintptr, owner, generation uint64, event *pasteEventC, user uintptr) int32 {
	r1, _, _ := purego.SyscallN(fn, uintptr(owner), uintptr(generation), uintptr(unsafe.Pointer(event)), user)
	return int32(r1)
}

func callFocus(fn uintptr, owner, generation uint64, event *focusEventC, user uintptr) {
	purego.SyscallN(fn, uintptr(owner), uintptr(generation), uintptr(unsafe.Pointer(event)), user)
}

func callEdit(fn uintptr, owner, generation uint64, event *editEventC, user uintptr) {
	purego.SyscallN(fn, uintptr(owner), uintptr(generation), uintptr(unsafe.Pointer(event)), user)
}

func callDragAccept(fn uintptr, owner, generation uint64, event *dragEventC, user uintptr) int32 {
	r1, _, _ := purego.SyscallN(fn, uintptr(owner), uintptr(generation), uintptr(unsafe.Pointer(event)), user)
	return int32(r1)
}

func callDragDrop(fn uintptr, owner, generation uint64, event *dragEventC, user uintptr) {
	purego.SyscallN(fn, uintptr(owner), uintptr(generation), uintptr(unsafe.Pointer(event)), user)
}

func callDeferred(fn uintptr, owner, generation, token uint64, user uintptr) {
	purego.SyscallN(fn, uintptr(owner), uintptr(generation), uintptr(token), user)
}

func callAnimateCallback(fn uintptr, owner, generation, elapsed, duration uint64, user uintptr) {
	purego.SyscallN(fn, uintptr(owner), uintptr(generation), uintptr(elapsed), uintptr(duration), user)
}
