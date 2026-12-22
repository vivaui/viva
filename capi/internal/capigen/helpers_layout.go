package capigen

const layoutHelpers = `static inline VivaStatus viva_custom_layout(VivaCall call, VivaCtx ctx, const VivaCustomLayoutArgs *layout) {
    return call(ctx, VIVA_OP_CUSTOM_LAYOUT, layout, NULL);
}

static inline VivaStatus viva_layout_count(VivaCall call, VivaCtx ctx, uint32_t *count) {
    VivaLayoutQueryArgs args = {{init VivaLayoutQueryArgs size=(uint32_t)sizeof(VivaLayoutQueryArgs), reserved=0u}};
    return call(ctx, VIVA_OP_LAYOUT_COUNT, &args, count);
}

static inline VivaStatus viva_layout_width(VivaCall call, VivaCtx ctx, uint32_t index, float *width) {
    VivaLayoutChildArgs args = {{init VivaLayoutChildArgs size=(uint32_t)sizeof(VivaLayoutChildArgs), index=index}};
    return call(ctx, VIVA_OP_LAYOUT_WIDTH, &args, width);
}

static inline VivaStatus viva_layout_height(VivaCall call, VivaCtx ctx, uint32_t index, float *height) {
    VivaLayoutChildArgs args = {{init VivaLayoutChildArgs size=(uint32_t)sizeof(VivaLayoutChildArgs), index=index}};
    return call(ctx, VIVA_OP_LAYOUT_HEIGHT, &args, height);
}

static inline VivaStatus viva_layout_content_width(VivaCall call, VivaCtx ctx, float *width) {
    VivaLayoutQueryArgs args = {{init VivaLayoutQueryArgs size=(uint32_t)sizeof(VivaLayoutQueryArgs), reserved=0u}};
    return call(ctx, VIVA_OP_LAYOUT_CONTENT_WIDTH, &args, width);
}

static inline VivaStatus viva_layout_set_width(VivaCall call, VivaCtx ctx, uint32_t index, float width) {
    VivaLayoutSetArgs args = {{init VivaLayoutSetArgs size=(uint32_t)sizeof(VivaLayoutSetArgs), index=index, value=width}};
    return call(ctx, VIVA_OP_LAYOUT_SET_WIDTH, &args, NULL);
}

static inline VivaStatus viva_layout_set_x(VivaCall call, VivaCtx ctx, uint32_t index, float x) {
    VivaLayoutSetArgs args = {{init VivaLayoutSetArgs size=(uint32_t)sizeof(VivaLayoutSetArgs), index=index, value=x}};
    return call(ctx, VIVA_OP_LAYOUT_SET_X, &args, NULL);
}

static inline VivaStatus viva_layout_set_height(VivaCall call, VivaCtx ctx, uint32_t index, float height) {
    VivaLayoutSetArgs args = {{init VivaLayoutSetArgs size=(uint32_t)sizeof(VivaLayoutSetArgs), index=index, value=height}};
    return call(ctx, VIVA_OP_LAYOUT_SET_HEIGHT, &args, NULL);
}

static inline VivaStatus viva_layout_set_y(VivaCall call, VivaCtx ctx, uint32_t index, float y) {
    VivaLayoutSetArgs args = {{init VivaLayoutSetArgs size=(uint32_t)sizeof(VivaLayoutSetArgs), index=index, value=y}};
    return call(ctx, VIVA_OP_LAYOUT_SET_Y, &args, NULL);
}

`
