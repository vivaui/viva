//go:build capi_cgo && (darwin || linux || windows)

// The cgo side of the host's call entry. It compiles into the package: no
// shared library is built, loaded or shipped.
#include "abi.h"

#include "_cgo_export.h"
#ifdef __APPLE__
#include <pthread.h>
#endif

// cgo exports args as void *. Keep the plugin-facing VivaCall const-correct.
static VivaStatus VIVA_CALL hostDispatch(VivaCtx ctx, uint32_t op, const void *args, void *out) {
    int64_t caller = 0;
#ifdef __APPLE__
    // Read the calling pthread's kernel id here, never from plugin data.
    uint64_t tid;
    if (pthread_threadid_np(pthread_self(), &tid) == 0 && tid <= INT64_MAX)
        caller = (int64_t)tid;
#endif
    return vivaDispatch(ctx, op, (void *)args, out, caller);
}

// VivaPlugin.stop and .destroy have the same single-argument prototype.
typedef VivaStatus (VIVA_CALL *LifecycleCallback)(void *instance);

VivaStatus callOpen(uintptr_t fn, uint64_t abi, uint64_t owner, uint64_t generation,
    const VivaPlugin **plugin, void **instanceOut) {
    return ((VivaPluginOpen)fn)(hostDispatch, abi, owner, generation, plugin, instanceOut);
}

VivaStatus callDraw(uintptr_t fn, VivaCtx ctx, uintptr_t instance) {
    return ((VivaChildren)fn)(ctx, (void *)instance);
}

VivaStatus callChildren(uintptr_t fn, VivaCtx ctx, uintptr_t user) {
    return ((VivaChildren)fn)(ctx, (void *)user);
}

VivaStatus callLifecycle(uintptr_t fn, uintptr_t instance) {
    return ((LifecycleCallback)fn)((void *)instance);
}

VivaStatus callListRow(uintptr_t fn, VivaCtx ctx, uintptr_t user, uint32_t row, uint32_t key) {
    return ((VivaListRowCallback)fn)(ctx, (void *)user, row, key);
}

VivaStatus callPaint(uintptr_t fn, VivaCtx ctx, uint64_t owner, uint64_t generation,
    const VivaPaintInfo *info, uintptr_t user) {
    return ((VivaPaintCallback)fn)(ctx, owner, generation, info, (void *)user);
}

VivaStatus callPaintEx(uintptr_t fn, VivaCtx ctx, uint64_t owner, uint64_t generation,
    const VivaPaintInfoEx *info, uintptr_t user) {
    return ((VivaPaintCallbackEx)fn)(ctx, owner, generation, info, (void *)user);
}

VivaStatus callLayout(uintptr_t fn, VivaCtx ctx, uint64_t owner, uint64_t generation,
    VivaLayoutInfo *info, uintptr_t user) {
    return ((VivaLayoutCallback)fn)(ctx, owner, generation, info, (void *)user);
}

int32_t callKey(uintptr_t fn, uint64_t owner, uint64_t generation,
    const VivaKeyEvent *event, uintptr_t user) {
    return ((VivaKeyCallback)fn)(owner, generation, event, (void *)user);
}

int32_t callKeyEx(uintptr_t fn, uint64_t owner, uint64_t generation,
    const VivaKeyEventEx *event, uintptr_t user) {
    return ((VivaKeyCallbackEx)fn)(owner, generation, event, (void *)user);
}

int32_t callPointer(uintptr_t fn, uint64_t owner, uint64_t generation,
    const VivaPointerEvent *event, uintptr_t user) {
    return ((VivaPointerCallback)fn)(owner, generation, event, (void *)user);
}

int32_t callScroll(uintptr_t fn, uint64_t owner, uint64_t generation,
    const VivaScrollEvent *event, uintptr_t user) {
    return ((VivaScrollCallback)fn)(owner, generation, event, (void *)user);
}

int32_t callText(uintptr_t fn, uint64_t owner, uint64_t generation,
    const VivaTextEvent *event, VivaTextState *state, uintptr_t user) {
    return ((VivaTextCallback)fn)(owner, generation, event, state, (void *)user);
}

int32_t callPaste(uintptr_t fn, uint64_t owner, uint64_t generation,
    const VivaPasteEvent *event, uintptr_t user) {
    return ((VivaPasteCallback)fn)(owner, generation, event, (void *)user);
}

void callFocus(uintptr_t fn, uint64_t owner, uint64_t generation,
    const VivaFocusEvent *event, uintptr_t user) {
    ((VivaFocusCallback)fn)(owner, generation, event, (void *)user);
}

void callEdit(uintptr_t fn, uint64_t owner, uint64_t generation, const VivaEditEvent *event, uintptr_t user) {
    ((VivaEditCallback)fn)(owner, generation, event, (void *)user);
}

int32_t callDragAccept(uintptr_t fn, uint64_t owner, uint64_t generation,
    const VivaDragEvent *event, uintptr_t user) {
    return ((VivaDragAcceptCallback)fn)(owner, generation, event, (void *)user);
}

void callDragDrop(uintptr_t fn, uint64_t owner, uint64_t generation,
    const VivaDragEvent *event, uintptr_t user) {
    ((VivaDragDropCallback)fn)(owner, generation, event, (void *)user);
}

void callDeferred(uintptr_t fn, uint64_t owner, uint64_t generation, uint64_t token, uintptr_t user) {
    ((VivaDeferredCallback)fn)(owner, generation, token, (void *)user);
}

void callAnimate(uintptr_t fn, uint64_t owner, uint64_t generation, uint64_t elapsed,
    uint64_t duration, uintptr_t user) {
    ((VivaAnimateCallback)fn)(owner, generation, elapsed, duration, (void *)user);
}
