package capigen

const eventsHelpers = `static inline VivaStatus viva_after(VivaCall call, uint64_t owner, uint64_t generation,
                                    VivaDeferredCallback callback, void *user, uint64_t *token) {
    VivaAfterArgs args = {{init VivaAfterArgs size=(uint32_t)sizeof(VivaAfterArgs), reserved=0u, owner=owner, generation=generation, callback=callback, user=user}};
    return call((VivaCtx)0, VIVA_OP_AFTER, &args, token);
}

static inline VivaStatus viva_cancel_after(VivaCall call, uint64_t owner, uint64_t generation, uint64_t token) {
    VivaCancelAfterArgs args = {{init VivaCancelAfterArgs size=(uint32_t)sizeof(VivaCancelAfterArgs), reserved=0u, owner=owner, generation=generation, token=token}};
    return call((VivaCtx)0, VIVA_OP_CANCEL_AFTER, &args, NULL);
}

static inline VivaStatus viva_tooltip(VivaCall call, VivaCtx ctx, uint32_t side, const char *text, uint32_t len) {
    VivaStr str = {{init VivaStr data=text, len=len, reserved=0u}};
    VivaTooltipArgs args = {{init VivaTooltipArgs size=(uint32_t)sizeof(VivaTooltipArgs), side=side, text=&str}};
    return call(ctx, VIVA_OP_TOOLTIP, &args, NULL);
}

static inline VivaStatus viva_menu(VivaCall call, VivaCtx ctx, const VivaMenuArgs *args, uint32_t *state) {
    return call(ctx, VIVA_OP_MENU, args, state);
}

static inline VivaStatus viva_context_menu(VivaCall call, VivaCtx ctx, const VivaContextMenuArgs *args) {
    return call(ctx, VIVA_OP_CONTEXT_MENU, args, NULL);
}

static inline VivaStatus viva_menu_row(VivaCall call, VivaCtx ctx, const VivaMenuRowArgs *args, uint32_t *clicked) {
    return call(ctx, VIVA_OP_MENU_ROW, args, clicked);
}

static inline VivaStatus viva_popover(VivaCall call, VivaCtx ctx, const VivaPopoverArgs *args, uint32_t *state) {
    return call(ctx, VIVA_OP_POPOVER, args, state);
}

static inline VivaStatus viva_dialog(VivaCall call, VivaCtx ctx, const VivaDialogArgs *args, uint32_t *state) {
    return call(ctx, VIVA_OP_DIALOG, args, state);
}

static inline VivaStatus viva_shortcut(VivaCall call, VivaCtx ctx, const VivaShortcutArgs *args, uint32_t *triggered) {
    return call(ctx, VIVA_OP_SHORTCUT, args, triggered);
}

static inline VivaStatus viva_drag_source(VivaCall call, VivaCtx ctx, const VivaDragSourceArgs *args) {
    return call(ctx, VIVA_OP_DRAG_SOURCE, args, NULL);
}

static inline VivaStatus viva_drag_target(VivaCall call, VivaCtx ctx, const VivaDragTargetArgs *args) {
    return call(ctx, VIVA_OP_DROP_TARGET, args, NULL);
}

static inline VivaStatus viva_memo(VivaCall call, VivaCtx ctx, uint32_t key, float grow, float gap,
                                   uint64_t version, VivaChildren children, void *user) {
    VivaMemoArgs args = {{init VivaMemoArgs size=(uint32_t)sizeof(VivaMemoArgs), key=key, grow=grow, gap=gap, version=version, children=children, user=user}};
    return call(ctx, VIVA_OP_MEMO, &args, NULL);
}

static inline VivaStatus viva_animate(VivaCall call, VivaCtx ctx, uint32_t key, uint32_t mode,
                                      uint64_t version, uint64_t duration_ns,
                                      VivaAnimateCallback callback, void *user) {
    VivaAnimateArgs args = {{init VivaAnimateArgs size=(uint32_t)sizeof(VivaAnimateArgs), key=key, mode=mode, reserved=0u, version=version, duration_ns=duration_ns, callback=callback, user=user}};
    return call(ctx, VIVA_OP_ANIMATE, &args, NULL);
}

`
