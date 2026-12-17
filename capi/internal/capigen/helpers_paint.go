package capigen

const paintHelpers = `static inline VivaStatus viva_draw(VivaCall call, VivaCtx ctx, const VivaDrawArgs *draw) {
    return call(ctx, VIVA_OP_DRAW, draw, NULL);
}

static inline VivaStatus viva_paint_rect(VivaCall call, VivaCtx ctx, const VivaPaintRectArgs *rect) {
    return call(ctx, VIVA_OP_PAINT_RECT, rect, NULL);
}

static inline VivaStatus viva_paint_rounded(VivaCall call, VivaCtx ctx, const VivaPaintRoundedArgs *rounded) {
    return call(ctx, VIVA_OP_PAINT_ROUNDED, rounded, NULL);
}

static inline VivaStatus viva_paint_path(VivaCall call, VivaCtx ctx, const VivaPaintPathArgs *path) {
    return call(ctx, VIVA_OP_PAINT_PATH, path, NULL);
}

static inline VivaStatus viva_paint_text(VivaCall call, VivaCtx ctx, const VivaPaintTextArgs *text) {
    return call(ctx, VIVA_OP_PAINT_TEXT, text, NULL);
}

static inline VivaStatus viva_paint_image(VivaCall call, VivaCtx ctx, const VivaPaintImageArgs *image) {
    return call(ctx, VIVA_OP_PAINT_IMAGE, image, NULL);
}

`
