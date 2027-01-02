package capigen

const measureHelpers = `static inline VivaStatus viva_text_width(VivaCall call, VivaCtx ctx, const VivaTextWidthArgs *args, float *width) {
    return call(ctx, VIVA_OP_TEXT_WIDTH, args, width);
}

static inline VivaStatus viva_text_caret(VivaCall call, VivaCtx ctx, const VivaTextCaretArgs *args, float *x) {
    return call(ctx, VIVA_OP_TEXT_CARET, args, x);
}

static inline VivaStatus viva_text_hit(VivaCall call, VivaCtx ctx, const VivaTextHitArgs *args, VivaTextHit *out) {
    return call(ctx, VIVA_OP_TEXT_HIT, args, out);
}

static inline VivaStatus viva_text_selection(VivaCall call, VivaCtx ctx, const VivaTextSelectionArgs *args, VivaTextSpans *out) {
    return call(ctx, VIVA_OP_TEXT_SELECTION, args, out);
}

static inline VivaStatus viva_text_wrap(VivaCall call, VivaCtx ctx, const VivaTextWrapArgs *args, VivaTextList *out) {
    return call(ctx, VIVA_OP_TEXT_WRAP, args, out);
}

static inline VivaStatus viva_keymap_from_key(VivaCall call, VivaCtx ctx, const VivaKeymapKeyArgs *args, VivaChordResult *out) {
    return call(ctx, VIVA_OP_KEYMAP_FROM_KEY, args, out);
}

static inline VivaStatus viva_keymap_from_pointer(VivaCall call, VivaCtx ctx, const VivaKeymapPointerArgs *args, VivaChordResult *out) {
    return call(ctx, VIVA_OP_KEYMAP_FROM_POINTER, args, out);
}

static inline VivaStatus viva_keymap_parse(VivaCall call, VivaCtx ctx, const VivaKeymapParseArgs *args, VivaChordResult *out) {
    return call(ctx, VIVA_OP_KEYMAP_PARSE, args, out);
}

static inline VivaStatus viva_keymap_valid(VivaCall call, VivaCtx ctx, const VivaKeymapChordArgs *args, uint32_t *valid) {
    return call(ctx, VIVA_OP_KEYMAP_VALID, args, valid);
}

static inline VivaStatus viva_keymap_label(VivaCall call, VivaCtx ctx, const VivaKeymapTextArgs *args, VivaTextList *out) {
    return call(ctx, VIVA_OP_KEYMAP_LABEL, args, out);
}

static inline VivaStatus viva_keymap_name(VivaCall call, VivaCtx ctx, const VivaKeymapTextArgs *args, VivaTextList *out) {
    return call(ctx, VIVA_OP_KEYMAP_NAME, args, out);
}

static inline VivaStatus viva_keymap_keycaps(VivaCall call, VivaCtx ctx, const VivaKeymapTextArgs *args, VivaTextList *out) {
    return call(ctx, VIVA_OP_KEYMAP_KEYCAPS, args, out);
}

`
