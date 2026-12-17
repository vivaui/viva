package capigen

const elementsHelpers = `static inline VivaStatus viva_column(VivaCall call, VivaCtx ctx, uint32_t key, float grow, float gap,
                                     VivaChildren children, void *user) {
    VivaBoxArgs args = {(uint32_t)sizeof(VivaBoxArgs), key, grow, gap, children, user};
    return call(ctx, VIVA_OP_COLUMN, &args, NULL);
}

static inline VivaStatus viva_row(VivaCall call, VivaCtx ctx, uint32_t key, float grow, float gap,
                                  VivaChildren children, void *user) {
    VivaBoxArgs args = {(uint32_t)sizeof(VivaBoxArgs), key, grow, gap, children, user};
    return call(ctx, VIVA_OP_ROW, &args, NULL);
}

static inline VivaStatus viva_text(VivaCall call, VivaCtx ctx, uint32_t key, const char *text, uint32_t len) {
    VivaStr str = {text, len, 0u};
    VivaTextArgs args = {(uint32_t)sizeof(VivaTextArgs), key, &str};
    return call(ctx, VIVA_OP_TEXT, &args, NULL);
}

static inline VivaStatus viva_button(VivaCall call, VivaCtx ctx, uint32_t key, const char *label, uint32_t len,
                                     uint32_t *clicked) {
    VivaStr str = {label, len, 0u};
    VivaButtonArgs args = {(uint32_t)sizeof(VivaButtonArgs), key, &str};
    return call(ctx, VIVA_OP_BUTTON, &args, clicked);
}

static inline VivaStatus viva_request_redraw(VivaCall call, uint64_t owner, uint64_t generation) {
    VivaRedrawArgs args = {(uint32_t)sizeof(VivaRedrawArgs), 0u, owner, generation};
    return call((VivaCtx)0, VIVA_OP_REDRAW, &args, NULL);
}

static inline VivaStatus viva_layout(VivaCall call, VivaCtx ctx, const VivaLayoutArgs *layout) {
    return call(ctx, VIVA_OP_LAYOUT, layout, NULL);
}

static inline VivaStatus viva_style(VivaCall call, VivaCtx ctx, const VivaStyleArgs *style) {
    return call(ctx, VIVA_OP_STYLE, style, NULL);
}

static inline VivaStatus viva_paragraph(VivaCall call, VivaCtx ctx, const VivaParagraphArgs *paragraph) {
    return call(ctx, VIVA_OP_PARAGRAPH, paragraph, NULL);
}

static inline VivaStatus viva_icon(VivaCall call, VivaCtx ctx, const VivaIconArgs *icon) {
    return call(ctx, VIVA_OP_ICON, icon, NULL);
}

static inline VivaStatus viva_button_variant(VivaCall call, VivaCtx ctx, uint32_t key, uint32_t variant,
                                             const char *label, uint32_t len, uint32_t *clicked) {
    VivaStr str = {label, len, 0u};
    VivaButtonVariantArgs args = {(uint32_t)sizeof(VivaButtonVariantArgs), key, variant, &str};
    return call(ctx, VIVA_OP_BUTTON_VARIANT, &args, clicked);
}

static inline VivaStatus viva_image_register(VivaCall call, VivaCtx ctx, const VivaImageRegisterArgs *args,
                                             uint64_t *handle) {
    return call(ctx, VIVA_OP_IMAGE_REGISTER, args, handle);
}

static inline VivaStatus viva_image(VivaCall call, VivaCtx ctx, uint64_t handle) {
    VivaImageArgs args = {(uint32_t)sizeof(VivaImageArgs), 0u, handle};
    return call(ctx, VIVA_OP_IMAGE, &args, NULL);
}

static inline VivaStatus viva_image_release(VivaCall call, VivaCtx ctx, uint64_t handle) {
    VivaImageReleaseArgs args = {(uint32_t)sizeof(VivaImageReleaseArgs), 0u, handle};
    return call(ctx, VIVA_OP_IMAGE_RELEASE, &args, NULL);
}

static inline VivaStatus viva_spacer(VivaCall call, VivaCtx ctx) {
    VivaLeafArgs args = {(uint32_t)sizeof(VivaLeafArgs), 0u};
    return call(ctx, VIVA_OP_SPACER, &args, NULL);
}

static inline VivaStatus viva_divider(VivaCall call, VivaCtx ctx) {
    VivaLeafArgs args = {(uint32_t)sizeof(VivaLeafArgs), 0u};
    return call(ctx, VIVA_OP_DIVIDER, &args, NULL);
}

static inline VivaStatus viva_flow(VivaCall call, VivaCtx ctx, uint32_t key, float grow, float gap,
                                   VivaChildren children, void *user) {
    VivaBoxArgs args = {(uint32_t)sizeof(VivaBoxArgs), key, grow, gap, children, user};
    return call(ctx, VIVA_OP_FLOW, &args, NULL);
}

static inline VivaStatus viva_stack(VivaCall call, VivaCtx ctx, uint32_t key, float grow, float gap,
                                    VivaChildren children, void *user) {
    VivaBoxArgs args = {(uint32_t)sizeof(VivaBoxArgs), key, grow, gap, children, user};
    return call(ctx, VIVA_OP_STACK, &args, NULL);
}

static inline VivaStatus viva_slot(VivaCall call, VivaCtx ctx) {
    VivaLeafArgs args = {(uint32_t)sizeof(VivaLeafArgs), 0u};
    return call(ctx, VIVA_OP_SLOT, &args, NULL);
}

`
