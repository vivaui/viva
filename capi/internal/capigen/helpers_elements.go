package capigen

const elementsHelpers = `static inline VivaStatus viva_column(VivaCall call, VivaCtx ctx, uint32_t key, float grow, float gap,
                                     VivaChildren children, void *user) {
    VivaBoxArgs args = {{init VivaBoxArgs size=(uint32_t)sizeof(VivaBoxArgs), key=key, grow=grow, gap=gap, children=children, user=user}};
    return call(ctx, VIVA_OP_COLUMN, &args, NULL);
}

static inline VivaStatus viva_row(VivaCall call, VivaCtx ctx, uint32_t key, float grow, float gap,
                                  VivaChildren children, void *user) {
    VivaBoxArgs args = {{init VivaBoxArgs size=(uint32_t)sizeof(VivaBoxArgs), key=key, grow=grow, gap=gap, children=children, user=user}};
    return call(ctx, VIVA_OP_ROW, &args, NULL);
}

static inline VivaStatus viva_text(VivaCall call, VivaCtx ctx, uint32_t key, const char *text, uint32_t len) {
    VivaStr str = {{init VivaStr data=text, len=len, reserved=0u}};
    VivaTextArgs args = {{init VivaTextArgs size=(uint32_t)sizeof(VivaTextArgs), key=key, text=&str}};
    return call(ctx, VIVA_OP_TEXT, &args, NULL);
}

static inline VivaStatus viva_button(VivaCall call, VivaCtx ctx, uint32_t key, const char *label, uint32_t len,
                                     uint32_t *clicked) {
    VivaStr str = {{init VivaStr data=label, len=len, reserved=0u}};
    VivaButtonArgs args = {{init VivaButtonArgs size=(uint32_t)sizeof(VivaButtonArgs), key=key, label=&str}};
    return call(ctx, VIVA_OP_BUTTON, &args, clicked);
}

static inline VivaStatus viva_request_redraw(VivaCall call, uint64_t owner, uint64_t generation) {
    VivaRedrawArgs args = {{init VivaRedrawArgs size=(uint32_t)sizeof(VivaRedrawArgs), reserved=0u, owner=owner, generation=generation}};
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

static inline VivaStatus viva_markdown(VivaCall call, VivaCtx ctx, const VivaMarkdownArgs *markdown,
                                       VivaMarkdownState *state) {
    return call(ctx, VIVA_OP_MARKDOWN, markdown, state);
}

static inline VivaStatus viva_icon(VivaCall call, VivaCtx ctx, const VivaIconArgs *icon) {
    return call(ctx, VIVA_OP_ICON, icon, NULL);
}

static inline VivaStatus viva_button_variant(VivaCall call, VivaCtx ctx, uint32_t key, uint32_t variant,
                                             const char *label, uint32_t len, uint32_t *clicked) {
    VivaStr str = {{init VivaStr data=label, len=len, reserved=0u}};
    VivaButtonVariantArgs args = {{init VivaButtonVariantArgs size=(uint32_t)sizeof(VivaButtonVariantArgs), key=key, variant=variant, label=&str}};
    return call(ctx, VIVA_OP_BUTTON_VARIANT, &args, clicked);
}

static inline VivaStatus viva_image_register(VivaCall call, VivaCtx ctx, const VivaImageRegisterArgs *args,
                                             uint64_t *handle) {
    return call(ctx, VIVA_OP_IMAGE_REGISTER, args, handle);
}

static inline VivaStatus viva_image(VivaCall call, VivaCtx ctx, uint64_t handle) {
    VivaImageArgs args = {{init VivaImageArgs size=(uint32_t)sizeof(VivaImageArgs), reserved=0u, handle=handle}};
    return call(ctx, VIVA_OP_IMAGE, &args, NULL);
}

static inline VivaStatus viva_image_release(VivaCall call, VivaCtx ctx, uint64_t handle) {
    VivaImageReleaseArgs args = {{init VivaImageReleaseArgs size=(uint32_t)sizeof(VivaImageReleaseArgs), reserved=0u, handle=handle}};
    return call(ctx, VIVA_OP_IMAGE_RELEASE, &args, NULL);
}

static inline VivaStatus viva_spacer(VivaCall call, VivaCtx ctx) {
    VivaLeafArgs args = {{init VivaLeafArgs size=(uint32_t)sizeof(VivaLeafArgs), reserved=0u}};
    return call(ctx, VIVA_OP_SPACER, &args, NULL);
}

static inline VivaStatus viva_divider(VivaCall call, VivaCtx ctx) {
    VivaLeafArgs args = {{init VivaLeafArgs size=(uint32_t)sizeof(VivaLeafArgs), reserved=0u}};
    return call(ctx, VIVA_OP_DIVIDER, &args, NULL);
}

static inline VivaStatus viva_flow(VivaCall call, VivaCtx ctx, uint32_t key, float grow, float gap,
                                   VivaChildren children, void *user) {
    VivaBoxArgs args = {{init VivaBoxArgs size=(uint32_t)sizeof(VivaBoxArgs), key=key, grow=grow, gap=gap, children=children, user=user}};
    return call(ctx, VIVA_OP_FLOW, &args, NULL);
}

static inline VivaStatus viva_stack(VivaCall call, VivaCtx ctx, uint32_t key, float grow, float gap,
                                    VivaChildren children, void *user) {
    VivaBoxArgs args = {{init VivaBoxArgs size=(uint32_t)sizeof(VivaBoxArgs), key=key, grow=grow, gap=gap, children=children, user=user}};
    return call(ctx, VIVA_OP_STACK, &args, NULL);
}

static inline VivaStatus viva_slot(VivaCall call, VivaCtx ctx) {
    VivaLeafArgs args = {{init VivaLeafArgs size=(uint32_t)sizeof(VivaLeafArgs), reserved=0u}};
    return call(ctx, VIVA_OP_SLOT, &args, NULL);
}

`
