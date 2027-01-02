#ifndef VIVA_CAPI_CGOABI_H
#define VIVA_CAPI_CGOABI_H

#include "../../viva.h"

VivaStatus callOpen(uintptr_t fn, uint64_t abi, uint64_t owner, uint64_t generation,
    const VivaPlugin **plugin, void **instanceOut);
VivaStatus callDraw(uintptr_t fn, VivaCtx ctx, uintptr_t instance);
VivaStatus callChildren(uintptr_t fn, VivaCtx ctx, uintptr_t user);
VivaStatus callLifecycle(uintptr_t fn, uintptr_t instance);
VivaStatus callListRow(uintptr_t fn, VivaCtx ctx, uintptr_t user, uint32_t row, uint32_t key);
VivaStatus callPaint(uintptr_t fn, VivaCtx ctx, uint64_t owner, uint64_t generation,
    const VivaPaintInfo *info, uintptr_t user);
VivaStatus callPaintEx(uintptr_t fn, VivaCtx ctx, uint64_t owner, uint64_t generation,
    const VivaPaintInfoEx *info, uintptr_t user);
VivaStatus callLayout(uintptr_t fn, VivaCtx ctx, uint64_t owner, uint64_t generation,
    VivaLayoutInfo *info, uintptr_t user);
int32_t callKey(uintptr_t fn, uint64_t owner, uint64_t generation,
    const VivaKeyEvent *event, uintptr_t user);
int32_t callKeyEx(uintptr_t fn, uint64_t owner, uint64_t generation,
    const VivaKeyEventEx *event, uintptr_t user);
int32_t callPointer(uintptr_t fn, uint64_t owner, uint64_t generation,
    const VivaPointerEvent *event, uintptr_t user);
int32_t callScroll(uintptr_t fn, uint64_t owner, uint64_t generation,
    const VivaScrollEvent *event, uintptr_t user);
int32_t callText(uintptr_t fn, uint64_t owner, uint64_t generation,
    const VivaTextEvent *event, VivaTextState *state, uintptr_t user);
int32_t callPaste(uintptr_t fn, uint64_t owner, uint64_t generation,
    const VivaPasteEvent *event, uintptr_t user);
void callFocus(uintptr_t fn, uint64_t owner, uint64_t generation,
    const VivaFocusEvent *event, uintptr_t user);
void callEdit(uintptr_t fn, uint64_t owner, uint64_t generation, const VivaEditEvent *event, uintptr_t user);
int32_t callDragAccept(uintptr_t fn, uint64_t owner, uint64_t generation,
    const VivaDragEvent *event, uintptr_t user);
void callDragDrop(uintptr_t fn, uint64_t owner, uint64_t generation,
    const VivaDragEvent *event, uintptr_t user);
void callDeferred(uintptr_t fn, uint64_t owner, uint64_t generation, uint64_t token, uintptr_t user);
void callAnimate(uintptr_t fn, uint64_t owner, uint64_t generation, uint64_t elapsed,
    uint64_t duration, uintptr_t user);

#endif /* VIVA_CAPI_CGOABI_H */
