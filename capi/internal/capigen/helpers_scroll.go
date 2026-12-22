package capigen

const scrollHelpers = `static inline VivaStatus viva_scroll(VivaCall call, VivaCtx ctx, const VivaScrollArgs *scroll, VivaScrollState *state) {
    return call(ctx, VIVA_OP_SCROLL, scroll, state);
}

static inline VivaStatus viva_scroll_to(VivaCall call, VivaCtx ctx, const VivaScrollToArgs *scroll_to) {
    return call(ctx, VIVA_OP_SCROLL_TO, scroll_to, NULL);
}

static inline VivaStatus viva_scroll_to_key(VivaCall call, VivaCtx ctx, const VivaScrollToKeyArgs *scroll_to_key,
                                            uint32_t *accepted) {
    return call(ctx, VIVA_OP_SCROLL_TO_KEY, scroll_to_key, accepted);
}

static inline VivaStatus viva_list(VivaCall call, VivaCtx ctx, const VivaListArgs *list) {
    return call(ctx, VIVA_OP_LIST, list, NULL);
}

`
