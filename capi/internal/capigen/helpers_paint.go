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

static inline VivaStatus viva_paint_clip(VivaCall call, VivaCtx ctx, const VivaPaintClipArgs *clip) {
    return call(ctx, VIVA_OP_PAINT_CLIP, clip, NULL);
}

static inline VivaStatus viva_paint_unclip(VivaCall call, VivaCtx ctx, const VivaPaintClipArgs *clip) {
    return call(ctx, VIVA_OP_PAINT_UNCLIP, clip, NULL);
}

static inline VivaStatus viva_paint_text_runs(VivaCall call, VivaCtx ctx, const VivaPaintTextRunsArgs *runs) {
    return call(ctx, VIVA_OP_PAINT_TEXT_RUNS, runs, NULL);
}

static inline VivaStatus viva_mono_cell_size(VivaCall call, VivaCtx ctx, const VivaMonoCellArgs *args, VivaMonoCellSize *out) {
    return call(ctx, VIVA_OP_MONO_CELL_SIZE, args, out);
}

static inline VivaStatus viva_request_frame_in(VivaCall call, VivaCtx ctx, const VivaRequestFrameArgs *args) {
    return call(ctx, VIVA_OP_REQUEST_FRAME_IN, args, NULL);
}

static inline VivaStatus viva_theme(VivaCall call, VivaCtx ctx, const VivaThemeArgs *args, VivaThemeInfo *out) {
    return call(ctx, VIVA_OP_THEME, args, out);
}

static inline VivaStatus viva_paint_texture(VivaCall call, VivaCtx ctx, const VivaPaintTextureArgs *texture) {
    return call(ctx, VIVA_OP_PAINT_TEXTURE, texture, NULL);
}

`
