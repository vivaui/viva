package capigen

const controlsHelpers = `static inline VivaStatus viva_key(VivaCall call, VivaCtx ctx, const char *key, uint32_t len) {
    VivaStr str = {{init VivaStr data=key, len=len, reserved=0u}};
    VivaKeyArgs args = {{init VivaKeyArgs size=(uint32_t)sizeof(VivaKeyArgs), reserved=0u, key=&str}};
    return call(ctx, VIVA_OP_KEY, &args, NULL);
}

static inline VivaStatus viva_focus(VivaCall call, VivaCtx ctx, const VivaFocusArgs *focus) {
    return call(ctx, VIVA_OP_FOCUS, focus, NULL);
}

static inline VivaStatus viva_control(VivaCall call, VivaCtx ctx, const VivaControlArgs *control, uint32_t *state) {
    return call(ctx, VIVA_OP_CONTROL, control, state);
}

static inline VivaStatus viva_control_ex(VivaCall call, VivaCtx ctx, const VivaControlArgsEx *control, uint32_t *state) {
    return call(ctx, VIVA_OP_CONTROL_EX, control, state);
}

static inline VivaStatus viva_text_field(VivaCall call, VivaCtx ctx, const VivaTextInputArgs *input, VivaInputState *state) {
    return call(ctx, VIVA_OP_TEXT_FIELD, input, state);
}

static inline VivaStatus viva_text_area(VivaCall call, VivaCtx ctx, const VivaTextInputArgs *input, VivaInputState *state) {
    return call(ctx, VIVA_OP_TEXT_AREA, input, state);
}

static inline VivaStatus viva_checkbox(VivaCall call, VivaCtx ctx, const VivaChoiceArgs *input, VivaChoiceState *state) {
    return call(ctx, VIVA_OP_CHECKBOX, input, state);
}

static inline VivaStatus viva_switch(VivaCall call, VivaCtx ctx, const VivaChoiceArgs *input, VivaChoiceState *state) {
    return call(ctx, VIVA_OP_SWITCH, input, state);
}

static inline VivaStatus viva_radio_group(VivaCall call, VivaCtx ctx, const VivaChoiceArgs *input, VivaChoiceState *state) {
    return call(ctx, VIVA_OP_RADIO_GROUP, input, state);
}

static inline VivaStatus viva_select(VivaCall call, VivaCtx ctx, const VivaChoiceArgs *input, VivaChoiceState *state) {
    return call(ctx, VIVA_OP_SELECT, input, state);
}

static inline VivaStatus viva_combobox(VivaCall call, VivaCtx ctx, const VivaChoiceArgs *input, VivaChoiceState *state) {
    return call(ctx, VIVA_OP_COMBOBOX, input, state);
}

static inline VivaStatus viva_clipboard_set(VivaCall call, VivaCtx ctx, const VivaClipboardArgs *clip) {
    return call(ctx, VIVA_OP_CLIPBOARD_SET, clip, NULL);
}

static inline VivaStatus viva_clipboard_get(VivaCall call, VivaCtx ctx, const VivaClipboardArgs *clip, VivaClipboardText *out) {
    return call(ctx, VIVA_OP_CLIPBOARD_GET, clip, out);
}

static inline VivaStatus viva_clipboard_image(VivaCall call, VivaCtx ctx, const VivaClipboardImageArgs *clip, VivaClipboardImage *out) {
    return call(ctx, VIVA_OP_CLIPBOARD_IMAGE, clip, out);
}

`
