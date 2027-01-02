/*
 * The self-drawn canvas acceptance client of viva.h (Roadmap 11): a control
 * whose paint callback draws rectangles, rounded rectangles, a path, text and
 * a registered image handle in element-local coordinates, clipped to the
 * element and hit-testable on the page. It also carries host test controls
 * for phase rejection, argument validation and stale paint contexts.
 *
 * Like the other clients it includes viva.h and nothing from Viva, links no
 * Viva code and goes through the single VivaCall entry. The exported
 * viva_canvas_* functions are host test controls, not part of the ABI.
 */

#include "viva.h"

#include <stdint.h>
#include <stdlib.h>
#include <string.h>

#define SPAN(literal) { (literal), (uint32_t)(sizeof(literal) - 1), 0u }

/* Pin the pre-extension wire layout independently of the generated header. */
_Static_assert(VIVA_OP_CONTROL == 66u && VIVA_OP_DRAW == 192u, "original opcodes");
_Static_assert(sizeof(VivaControlArgs) == 56 && offsetof(VivaControlArgs, label) == 16 &&
               offsetof(VivaControlArgs, on_key) == 24 && offsetof(VivaControlArgs, key_user) == 32 &&
               offsetof(VivaControlArgs, owner) == 40 && offsetof(VivaControlArgs, generation) == 48,
               "original control layout");
_Static_assert(sizeof(VivaKeyEvent) == 32 && offsetof(VivaKeyEvent, reserved) == 12 &&
               offsetof(VivaKeyEvent, text) == 16, "original key event layout");
_Static_assert(sizeof(VivaDrawArgs) == 40 && offsetof(VivaDrawArgs, on_paint) == 8 &&
               sizeof(VivaPaintInfo) == 24 && offsetof(VivaPaintInfo, reserved) == 20,
               "original draw layout");

/* A 4x4 RGBA PNG with four distinct colours, decoded by the host image
   resource and drawn by the paint callback. */
static const unsigned char canvas_png[] = {
    0x89,0x50,0x4e,0x47,0x0d,0x0a,0x1a,0x0a,0x00,0x00,0x00,0x0d,
    0x49,0x48,0x44,0x52,0x00,0x00,0x00,0x04,0x00,0x00,0x00,0x04,
    0x08,0x02,0x00,0x00,0x00,0x26,0x93,0x09,0x29,0x00,0x00,0x00,
    0x41,0x49,0x44,0x41,0x54,0x78,0x9c,0x00,0x34,0x00,0xcb,0xff,
    0x02,0xff,0x00,0x00,0x00,0xc8,0x00,0x00,0x00,0xff,0xff,0xc8,
    0x00,0x00,0xff,0xc8,0x00,0xff,0x00,0x00,0x00,0xc8,0x00,0x00,
    0x00,0xff,0x00,0x00,0x00,0xff,0xff,0xc8,0x00,0xff,0x00,0x00,
    0x00,0xc8,0x00,0x00,0x00,0xc8,0x00,0x00,0x00,0xff,0xff,0xc8,
    0x00,0xff,0x00,0x00,0x03,0x00,0xdd,0xef,0x12,0x37,0x15,0x6d,
    0x9b,0xf6,0x00,0x00,0x00,0x00,0x49,0x45,0x4e,0x44,0xae,0x42,
    0x60,0x82,
};

typedef struct Client {
    VivaCall call;
    uint64_t owner;
    uint64_t generation;

    uint32_t scene;
    uint32_t probe; /* bit 0 wrong-phase declaration probe, bit 1 paint probes,
                       bit 2 malformed draw probes, bit 3 duplicate pending draw,
                       bit 4 text and path command length limits, bit 5 grid */

    uint64_t image;
    uint64_t saved_paint_ctx;
    uint64_t saved_decl_ctx;

    VivaStatus declare_probe_status;
    VivaStatus paint_probe[13];
    VivaStatus draw_probe[6];
    int32_t grid_failure; /* first failing C assertion, by source line */
    uint32_t paint_calls;
    uint32_t paint_bad;
    uint32_t key_events;
} Client;

static VivaColor color_token(uint32_t token) {
    VivaColor c;
    memset(&c, 0, sizeof c);
    c.a = 255u;
    c.token = token;
    return c;
}

static VivaColor color_literal(uint8_t r, uint8_t g, uint8_t b, uint8_t a) {
    VivaColor c;
    memset(&c, 0, sizeof c);
    c.r = r;
    c.g = g;
    c.b = b;
    c.a = a;
    c.token = VIVA_COLOR_LITERAL;
    return c;
}

static VivaPaintRectArgs paint_rect_args(float x, float y, float width, float height, VivaColor color) {
    VivaPaintRectArgs a;
    memset(&a, 0, sizeof a);
    a.size = (uint32_t)sizeof a;
    a.x = x;
    a.y = y;
    a.width = width;
    a.height = height;
    a.color = color;
    return a;
}

static float float_bits(uint32_t bits) {
    float f;
    memcpy(&f, &bits, sizeof f);
    return f;
}

static VivaStatus VIVA_CALL on_paint(VivaCtx ctx, uint64_t owner, uint64_t generation,
                                     const VivaPaintInfo *info, void *user);

static VivaDrawArgs draw_args(Client *c) {
    VivaDrawArgs a;
    memset(&a, 0, sizeof a);
    a.size = (uint32_t)sizeof a;
    a.on_paint = on_paint;
    a.user = c;
    a.owner = c->owner;
    a.generation = c->generation;
    return a;
}

static int32_t VIVA_CALL on_key(uint64_t owner, uint64_t generation, const VivaKeyEvent *event, void *user) {
    Client *c = (Client *)user;
    if (c == NULL || event == NULL || event->size != sizeof(VivaKeyEvent) || event->reserved != 0u) {
        return 0;
    }
    if (owner != c->owner || generation != c->generation) {
        c->paint_bad = 1u;
        return 0;
    }
    c->key_events++;
    return 0;
}

/* Check the agreed layout independently of capigen's own assertions. */
_Static_assert(VIVA_OP_PAINT_GRID == 301u && VIVA_OP_MONO_CELL_SIZE == 284u, "paint opcodes");
_Static_assert(sizeof(VivaGridRun) == 28 && offsetof(VivaGridRun, color) == 16 &&
               offsetof(VivaGridRun, weight) == 24, "grid run layout");
_Static_assert(sizeof(VivaGridLine) == 56 && offsetof(VivaGridLine, text) == 24 &&
               offsetof(VivaGridLine, runs) == 40 && offsetof(VivaGridLine, run_count) == 48, "grid line layout");
_Static_assert(offsetof(VivaPaintGridArgs, lines) == 8 && offsetof(VivaPaintGridArgs, cell_width) == 20, "grid prefix");
_Static_assert(sizeof(VivaMonoCellArgs) == 16 && offsetof(VivaMonoCellArgs, size) == 0 &&
               offsetof(VivaMonoCellArgs, mono_face) == 4 && offsetof(VivaMonoCellArgs, font_size) == 8 &&
               offsetof(VivaMonoCellArgs, reserved) == 12, "opcode 284 input layout");
_Static_assert(offsetof(VivaMonoCellMetricsArgs, font_size) == 4 && offsetof(VivaMonoCellMetricsArgs, width) == 8 &&
               offsetof(VivaMonoCellMetricsArgs, height) == 12, "mono prefix");

#define GRID_CHECK(test) do { if (!(test)) { if (!c->grid_failure) c->grid_failure = __LINE__; return VIVA_ERR_CALLBACK; } } while (0)

static VivaStatus probe_grid(Client *c, VivaCtx ctx) {
    VivaMonoCellMetricsArgs cell = {0};
    VivaMonoCellSize out = {0};
    /* The raw 284 input used by already compiled clients. */
    VivaMonoCellArgs old = {16u, 0u, 15.0f, 0u};
    VivaPaintGridArgs grid = {0};
    VivaGridLine rows[2] = {0};
    VivaGridRun runs[3] = {0};
    char bytes[] = "->\xe7\x95\x8c";
    char tail[] = "Z";
    cell.size = sizeof cell;
    cell.font_size = old.font_size;
    GRID_CHECK(viva_mono_cell(c->call, ctx, &cell) == VIVA_OK && cell.width > 0 && cell.height > 0);
    out.size = sizeof out;
    GRID_CHECK(c->call(ctx, 284u, &old, &out) == VIVA_OK && cell.width == out.width && cell.height == out.height);
    cell.font_size = float_bits(0x7fc00000u);
    GRID_CHECK(viva_mono_cell(c->call, ctx, &cell) == VIVA_ERR_INVALID_ARG);
    GRID_CHECK(cell.width == out.width && cell.height == out.height);
    cell.size = 4u;
    cell.font_size = old.font_size;
    GRID_CHECK(viva_mono_cell(c->call, ctx, &cell) == VIVA_ERR_INVALID_ARG);

    grid.size = sizeof grid;
    grid.font_size = old.font_size;
    grid.line_count = 2;
    grid.lines = rows;
    runs[0].bytes = runs[0].cells = 2;
    runs[0].flags = VIVA_TEXT_RUN_ITALIC | VIVA_TEXT_RUN_LIGATURES;
    runs[0].color = color_literal(12, 34, 56, 128);
    runs[0].weight = 0.4f;
    runs[1].column = 5;
    runs[1].bytes = 3;
    runs[1].cells = 2;
    runs[1].flags = VIVA_TEXT_RUN_UNDERLINE | VIVA_TEXT_RUN_STRIKE;
    runs[1].color = color_token(VIVA_COLOR_PRIMARY);
    runs[2].bytes = runs[2].cells = 1;
    runs[2].color = color_token(VIVA_COLOR_FOREGROUND);
    rows[0].item = UINT64_C(0x123456789abcdef0);
    rows[0].x = 3;
    rows[0].y = 4;
    rows[0].width = 12 * cell.width;
    rows[0].height = cell.height;
    rows[0].text = (VivaStr)SPAN(bytes);
    rows[0].runs = runs;
    rows[0].run_count = 2;
    rows[1] = rows[0];
    rows[1].item = 0;
    rows[1].y += cell.height;
    rows[1].text = (VivaStr)SPAN(tail);
    rows[1].runs = &runs[2];
    rows[1].run_count = 1;

#define REJECT(status) GRID_CHECK(viva_paint_grid(c->call, ctx, &grid) == (status))
    grid.size = 4; REJECT(VIVA_ERR_INVALID_ARG); grid.size = sizeof grid;
    grid.lines = NULL; REJECT(VIVA_ERR_INVALID_ARG); grid.lines = rows;
    grid.line_count = UINT32_MAX; REJECT(VIVA_ERR_LIMIT); grid.line_count = 2;
    grid.cell_width = -1; REJECT(VIVA_ERR_INVALID_ARG); grid.cell_width = 0;
    grid.mono_face = UINT32_MAX; REJECT(VIVA_ERR_INVALID_ARG); grid.mono_face = 0;
    runs[0].bytes = 3; runs[1].bytes = 2; REJECT(VIVA_ERR_INVALID_ARG);
    runs[0].bytes = 2; runs[1].bytes = 3;
    runs[1].column = 1; REJECT(VIVA_ERR_INVALID_ARG); runs[1].column = 5;
    /* Row zero is valid in every remaining probe. No prefix may be painted. */
    rows[1].item = rows[0].item; REJECT(VIVA_ERR_INVALID_ARG); rows[1].item = 0;
    rows[1].width = float_bits(0x7f800000u); REJECT(VIVA_ERR_INVALID_ARG); rows[1].width = rows[0].width;
    rows[1].reserved = 1; REJECT(VIVA_ERR_INVALID_ARG); rows[1].reserved = 0;
    rows[1].text.reserved = 1; REJECT(VIVA_ERR_INVALID_ARG); rows[1].text.reserved = 0;
    rows[1].text.len = 65536; REJECT(VIVA_ERR_LIMIT); rows[1].text.len = 1;
    rows[1].text.data = NULL; REJECT(VIVA_ERR_INVALID_ARG); rows[1].text.data = tail;
    tail[0] = (char)0xff; REJECT(VIVA_ERR_INVALID_ARG); tail[0] = 'Z';
    rows[1].run_count = VIVA_GRID_MAX_RUNS; REJECT(VIVA_ERR_LIMIT); rows[1].run_count = 1;
    rows[1].runs = NULL; REJECT(VIVA_ERR_INVALID_ARG); rows[1].runs = &runs[2];
    runs[2].flags = 16; REJECT(VIVA_ERR_INVALID_ARG); runs[2].flags = 0;
    runs[2].color = color_token(UINT32_MAX); REJECT(VIVA_ERR_INVALID_ARG); runs[2].color = color_token(VIVA_COLOR_FOREGROUND);
    runs[2].weight = 1.1f; REJECT(VIVA_ERR_INVALID_ARG); runs[2].weight = 0;
    runs[2].column = UINT32_MAX; REJECT(VIVA_ERR_INVALID_ARG); runs[2].column = 0;
    runs[2].cells = UINT32_MAX; REJECT(VIVA_ERR_INVALID_ARG); runs[2].cells = 1;
    runs[2].bytes = UINT32_MAX; REJECT(VIVA_ERR_INVALID_ARG); runs[2].bytes = 1;
    GRID_CHECK(viva_paint_grid(c->call, ctx, &grid) == VIVA_OK);
    REJECT(VIVA_ERR_INVALID_ARG); /* same nonzero item twice in one callback */
    grid.line_count = VIVA_GRID_MAX_LINES; REJECT(VIVA_ERR_LIMIT);
#undef REJECT
    /* The host cannot retain even the UTF-8 span or the run style array. */
    memset(bytes, '!', sizeof bytes);
    tail[0] = '!';
    memset(runs, 0, sizeof runs);
    memset(rows, 0, sizeof rows);
    return VIVA_OK;
}

static VivaStatus VIVA_CALL on_paint(VivaCtx ctx, uint64_t owner, uint64_t generation,
                                     const VivaPaintInfo *info, void *user) {
    Client *c = (Client *)user;
    VivaStatus st;
    VivaPaintRectArgs r;
    VivaPaintRoundedArgs rr;
    VivaPaintPathArgs path;
    VivaPaintTextArgs text;
    VivaPaintImageArgs image;
    VivaPathCommand commands[7];
    VivaStr label;

    if (c == NULL || info == NULL || info->size != (uint32_t)sizeof(VivaPaintInfo) || info->reserved != 0u) {
        return VIVA_ERR_INVALID_ARG;
    }
    if (owner != c->owner || generation != c->generation || info->width != 220.0f || info->height != 140.0f) {
        c->paint_bad = 1u;
    }
    c->paint_calls++;
    c->saved_paint_ctx = ctx;
    if ((c->probe & 32u) != 0u) {
        return probe_grid(c, ctx);
    }

    if ((c->probe & 2u) != 0u) {
        /* Declaration ops called during paint, and malformed paint args. */
        VivaLayoutArgs probe_layout;
        memset(&probe_layout, 0, sizeof probe_layout);
        probe_layout.size = (uint32_t)sizeof probe_layout;
        probe_layout.mask = VIVA_LAYOUT_WIDTH;
        probe_layout.width = 10.0f;
        c->paint_probe[0] = viva_slot(c->call, ctx);
        c->paint_probe[8] = viva_layout(c->call, ctx, &probe_layout);

        r = paint_rect_args(0.0f, 0.0f, 10.0f, 10.0f, color_literal(1, 2, 3, 255));
        r.size = 4u;
        c->paint_probe[1] = viva_paint_rect(c->call, ctx, &r);
        r = paint_rect_args(0.0f, 0.0f, 10.0f, 10.0f, color_literal(1, 2, 3, 255));
        r.reserved = 1u;
        c->paint_probe[2] = viva_paint_rect(c->call, ctx, &r);
        r = paint_rect_args(0.0f, 0.0f, 10.0f, 10.0f, color_literal(1, 2, 3, 255));
        r.color.token = 99u;
        c->paint_probe[3] = viva_paint_rect(c->call, ctx, &r);
        r = paint_rect_args(0.0f, 0.0f, 10.0f, 10.0f, color_literal(1, 2, 3, 255));
        r.width = float_bits(0x7fc00000u);
        c->paint_probe[4] = viva_paint_rect(c->call, ctx, &r);
        c->paint_probe[5] = (VivaStatus)c->call(ctx, VIVA_OP_PAINT_RECT, NULL, NULL);

        memset(&path, 0, sizeof path);
        path.size = (uint32_t)sizeof path;
        path.command_count = 513u;
        path.fill_rule = VIVA_PATH_FILL_NONZERO;
        path.view_box = 24.0f;
        path.width = 24.0f;
        path.height = 24.0f;
        path.fill = color_token(VIVA_COLOR_PRIMARY);
        c->paint_probe[6] = viva_paint_path(c->call, ctx, &path);

        memset(&image, 0, sizeof image);
        image.size = (uint32_t)sizeof image;
        image.width = 10.0f;
        image.height = 10.0f;
        c->paint_probe[7] = viva_paint_image(c->call, ctx, &image);

        memset(&text, 0, sizeof text);
        text.size = (uint32_t)sizeof text;
        text.width = 10.0f;
        text.height = 10.0f;
        text.align = VIVA_ALIGN_BASELINE;
        label.data = "x";
        label.len = 1u;
        text.text = &label;
        text.color = color_token(VIVA_COLOR_FOREGROUND);
        c->paint_probe[9] = viva_paint_text(c->call, ctx, &text);
    }

    /* The element is a self-drawn edit area: an opaque themed body, blocks,
       a rounded chip, a vector path, text and a registered image handle. */
    r = paint_rect_args(0.0f, 0.0f, info->width, info->height, color_token(VIVA_COLOR_BACKGROUND));
    st = viva_paint_rect(c->call, ctx, &r);
    if (st != VIVA_OK) {
        return st;
    }
    r = paint_rect_args(8.0f, 8.0f, 120.0f, 64.0f, color_token(VIVA_COLOR_CARD));
    st = viva_paint_rect(c->call, ctx, &r);
    if (st != VIVA_OK) {
        return st;
    }
    memset(&rr, 0, sizeof rr);
    rr.size = (uint32_t)sizeof rr;
    rr.x = 16.0f;
    rr.y = 20.0f;
    rr.width = 80.0f;
    rr.height = 40.0f;
    rr.radius = 10.0f;
    rr.color = color_token(VIVA_COLOR_PRIMARY);
    st = viva_paint_rounded(c->call, ctx, &rr);
    if (st != VIVA_OK) {
        return st;
    }

    memset(commands, 0, sizeof commands);
    commands[0].kind = VIVA_PATH_MOVE;
    commands[0].x = 2.0f;  commands[0].y = 2.0f;
    commands[1].kind = VIVA_PATH_LINE;
    commands[1].x = 22.0f; commands[1].y = 2.0f;
    commands[2].kind = VIVA_PATH_LINE;
    commands[2].x = 22.0f; commands[2].y = 18.0f;
    commands[3].kind = VIVA_PATH_QUAD;
    commands[3].x = 12.0f;  commands[3].y = 22.0f;
    commands[3].c1x = 18.0f; commands[3].c1y = 22.0f;
    commands[4].kind = VIVA_PATH_CUBIC;
    commands[4].x = 4.0f;  commands[4].y = 16.0f;
    commands[4].c1x = 8.0f; commands[4].c1y = 20.0f;
    commands[4].c2x = 4.0f; commands[4].c2y = 20.0f;
    commands[5].kind = VIVA_PATH_CLOSE;
    memset(&path, 0, sizeof path);
    path.size = (uint32_t)sizeof path;
    path.command_count = 6u;
    path.flags = 0u;
    path.fill_rule = VIVA_PATH_FILL_NONZERO;
    path.cap = VIVA_CAP_ROUND;
    path.join = VIVA_JOIN_ROUND;
    path.x = 110.0f;
    path.y = 10.0f;
    path.width = 60.0f;
    path.height = 50.0f;
    path.view_box = 24.0f;
    path.view_height = 24.0f;
    path.stroke_width = 2.0f;
    path.fill = color_token(VIVA_COLOR_ACCENT);
    path.stroke = color_literal(20, 20, 20, 255);
    path.commands = commands;
    st = viva_paint_path(c->call, ctx, &path);
    if (st != VIVA_OK) {
        return st;
    }

    memset(&text, 0, sizeof text);
    text.size = (uint32_t)sizeof text;
    text.align = VIVA_ALIGN_START;
    text.x = 16.0f;
    text.y = 84.0f;
    text.width = 180.0f;
    text.height = 24.0f;
    text.font_size = 16.0f;
    text.weight = 0.4f;
    text.color = color_token(VIVA_COLOR_FOREGROUND);
    label.data = "Canvas: edit area";
    label.len = (uint32_t)(sizeof("Canvas: edit area") - 1);
    text.text = &label;
    st = viva_paint_text(c->call, ctx, &text);
    if (st != VIVA_OK) {
        return st;
    }

    memset(&image, 0, sizeof image);
    image.size = (uint32_t)sizeof image;
    image.handle = c->image;
    image.x = 150.0f;
    image.y = 84.0f;
    image.width = 24.0f;
    image.height = 24.0f;
    st = viva_paint_image(c->call, ctx, &image);
    if (st != VIVA_OK) {
        return st;
    }

    /* Overflowing draws clipped by the element's own rectangle. */
    memset(&rr, 0, sizeof rr);
    rr.size = (uint32_t)sizeof rr;
    rr.x = 180.0f;
    rr.y = 20.0f;
    rr.width = 80.0f;
    rr.height = 30.0f;
    rr.radius = 6.0f;
    rr.color = color_token(VIVA_COLOR_SUCCESS);
    st = viva_paint_rounded(c->call, ctx, &rr);
    if (st != VIVA_OK) {
        return st;
    }
    memset(&text, 0, sizeof text);
    text.size = (uint32_t)sizeof text;
    text.align = VIVA_ALIGN_START;
    text.x = 120.0f;
    text.y = 112.0f;
    text.width = 160.0f;
    text.height = 20.0f;
    text.font_size = 14.0f;
    text.weight = 0.0f;
    text.color = color_token(VIVA_COLOR_DANGER);
    label.data = "Clipped edge";
    label.len = (uint32_t)(sizeof("Clipped edge") - 1);
    text.text = &label;
    st = viva_paint_text(c->call, ctx, &text);
    if (st != VIVA_OK) {
        return st;
    }

    if ((c->probe & 16u) != 0u) {
        /* Length limits: an oversized text span and the per-callback command
           budget. Six commands are already spent by the path above, so seven
           more 512-command paths fit and the eighth is over the limit. */
        static VivaPathCommand budget_commands[512];
        VivaStatus last;
        uint32_t ok = 0u;
        uint32_t i;
        memset(budget_commands, 0, sizeof budget_commands);
        for (i = 0; i < 512u; i++) {
            budget_commands[i].kind = VIVA_PATH_LINE;
            budget_commands[i].x = 1.0f;
            budget_commands[i].y = 1.0f;
        }
        label.data = "x";
        label.len = 64u * 1024u + 1u;
        label.reserved = 0u;
        memset(&text, 0, sizeof text);
        text.size = (uint32_t)sizeof text;
        text.align = VIVA_ALIGN_START;
        text.width = 10.0f;
        text.height = 10.0f;
        text.color = color_token(VIVA_COLOR_FOREGROUND);
        text.text = &label;
        c->paint_probe[10] = viva_paint_text(c->call, ctx, &text);

        memset(&path, 0, sizeof path);
        path.size = (uint32_t)sizeof path;
        path.command_count = 512u;
        path.fill_rule = VIVA_PATH_FILL_NONZERO;
        path.view_box = 24.0f;
        path.width = 24.0f;
        path.height = 24.0f;
        path.fill = color_token(VIVA_COLOR_PRIMARY);
        path.commands = budget_commands;
        for (i = 0; i < 9u; i++) {
            last = viva_paint_path(c->call, ctx, &path);
            if (last == VIVA_OK) {
                ok++;
            }
        }
        c->paint_probe[11] = (VivaStatus)ok;
        c->paint_probe[12] = last;
    }
    return VIVA_OK;
}

static VivaStatus declare_canvas(Client *c, VivaCtx ctx) {
    VivaStr label = SPAN("Canvas Edit");
    VivaStr data;
    VivaImageRegisterArgs ir;
    VivaLayoutArgs l;
    VivaDrawArgs d;
    VivaControlArgs a;
    VivaStatus st;
    uint32_t state = 0u;

    if (c->image == 0u) {
        data.data = (const char *)canvas_png;
        data.len = (uint32_t)sizeof canvas_png;
        data.reserved = 0u;
        memset(&ir, 0, sizeof ir);
        ir.size = (uint32_t)sizeof ir;
        ir.kind = VIVA_IMAGE_BYTES;
        ir.data = &data;
        st = viva_image_register(c->call, ctx, &ir, &c->image);
        if (st != VIVA_OK) {
            return st;
        }
    }

    if ((c->probe & 4u) != 0u) {
        d = draw_args(c);
        d.size = 4u;
        c->draw_probe[0] = viva_draw(c->call, ctx, &d);
        d = draw_args(c);
        d.on_paint = NULL;
        c->draw_probe[1] = viva_draw(c->call, ctx, &d);
        d = draw_args(c);
        d.reserved = 1u;
        c->draw_probe[2] = viva_draw(c->call, ctx, &d);
    }
    if ((c->probe & 8u) != 0u) {
        d = draw_args(c);
        c->draw_probe[3] = viva_draw(c->call, ctx, &d);
        c->draw_probe[4] = viva_draw(c->call, ctx, &d);
    } else {
        d = draw_args(c);
        st = viva_draw(c->call, ctx, &d);
        if (st != VIVA_OK) {
            return st;
        }
    }

    memset(&l, 0, sizeof l);
    l.size = (uint32_t)sizeof l;
    l.mask = VIVA_LAYOUT_WIDTH | VIVA_LAYOUT_HEIGHT | VIVA_LAYOUT_CLIP;
    l.width = 220.0f;
    l.height = 140.0f;
    l.clip = 1u;
    st = viva_layout(c->call, ctx, &l);
    if (st != VIVA_OK) {
        return st;
    }

    memset(&a, 0, sizeof a);
    a.size = (uint32_t)sizeof a;
    a.key = 11u;
    a.role = VIVA_ROLE_BUTTON;
    a.flags = 0u;
    a.label = &label;
    a.on_key = on_key;
    a.key_user = c;
    a.owner = c->owner;
    a.generation = c->generation;
    st = viva_control(c->call, ctx, &a, &state);
    if (st != VIVA_OK) {
        return st;
    }
    return VIVA_OK;
}

static VivaStatus VIVA_CALL client_draw(VivaCtx ctx, void *instance) {
    Client *c = (Client *)instance;
    VivaPaintRectArgs r;
    VivaDrawArgs d;

    if (c == NULL || c->call == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->saved_decl_ctx = ctx;
    if ((c->probe & 32u) != 0u) {
        VivaMonoCellMetricsArgs cell = {0};
        VivaPaintGridArgs grid = {0};
        cell.size = sizeof cell;
        grid.size = sizeof grid;
        GRID_CHECK(viva_mono_cell(c->call, ctx, &cell) == VIVA_ERR_WRONG_PHASE);
        GRID_CHECK(viva_paint_grid(c->call, ctx, &grid) == VIVA_ERR_WRONG_PHASE);
    }
    if ((c->probe & 1u) != 0u) {
        r = paint_rect_args(0.0f, 0.0f, 10.0f, 10.0f, color_token(VIVA_COLOR_PRIMARY));
        c->declare_probe_status = viva_paint_rect(c->call, ctx, &r);
    }
    if (c->scene == 2u) {
        /* Leaves a pending draw with no element to consume it: the host must
           reject the frame and never call the paint callback. */
        d = draw_args(c);
        return viva_draw(c->call, ctx, &d);
    }
    return declare_canvas(c, ctx);
}

static VivaStatus VIVA_CALL client_stop(void *instance) {
    Client *c = (Client *)instance;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    return VIVA_OK;
}

static VivaStatus VIVA_CALL client_destroy(void *instance) {
    if (instance == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    free(instance);
    return VIVA_OK;
}

static VivaPlugin client_plugin;

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_plugin_open(VivaCall call, uint64_t host_abi, uint64_t owner,
                                               uint64_t generation, const VivaPlugin **out_plugin,
                                               void **out_instance) {
    uint32_t major = (uint32_t)(host_abi & 0xffffu);
    uint32_t minor = (uint32_t)((host_abi >> 16) & 0xffffu);
    uint32_t build = (uint32_t)((host_abi >> 32) & 0xffffu);
    Client *c;

    if (call == NULL || out_plugin == NULL || out_instance == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    if (major != VIVA_ABI_MAJOR || minor != VIVA_ABI_MINOR || build != VIVA_BUILD_ID) {
        return VIVA_ERR_INCOMPATIBLE;
    }
    c = (Client *)calloc(1, sizeof *c);
    if (c == NULL) {
        return VIVA_ERR_INTERNAL;
    }
    c->call = call;
    c->owner = owner;
    c->generation = generation;
    client_plugin = (VivaPlugin){
        VIVA_ABI_MAJOR,
        VIVA_ABI_MINOR,
        (uint32_t)sizeof(VivaPlugin),
        VIVA_BUILD_ID,
        0u,
        client_draw,
        client_stop,
        client_destroy,
    };
    *out_plugin = &client_plugin;
    *out_instance = c;
    return VIVA_OK;
}

/* ---- host test controls ------------------------------------------------- */

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_canvas_set_scene(void *instance, uint32_t scene, uint64_t unused) {
    Client *c = (Client *)instance;
    (void)unused;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->scene = scene;
    return VIVA_OK;
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_canvas_set_probe(void *instance, uint32_t probe, uint64_t unused) {
    Client *c = (Client *)instance;
    (void)unused;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->probe = probe;
    return VIVA_OK;
}

VIVA_PLUGIN_EXPORT int32_t VIVA_CALL viva_canvas_stat(void *instance, uint32_t which, uint64_t unused) {
    Client *c = (Client *)instance;
    (void)unused;
    if (c == NULL) {
        return -1;
    }
    switch (which) {
    case 0: return (int32_t)c->declare_probe_status;
    case 1: return (int32_t)c->paint_calls;
    case 2: return c->saved_paint_ctx != 0u ? 1 : 0;
    case 3: return (int32_t)c->key_events;
    case 4: return (int32_t)c->paint_bad;
    case 5: return c->image != 0u ? 1 : 0;
    case 6: return c->grid_failure;
    default:
        if (which >= 16u && which < 29u) {
            return (int32_t)c->paint_probe[which - 16u];
        }
        if (which >= 32u && which < 38u) {
            return (int32_t)c->draw_probe[which - 32u];
        }
        return -1;
    }
}

/* Calls a paint/declaration op with a context whose callback already
   returned. The host must answer VIVA_ERR_STALE_CTX and call nothing. */
VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_canvas_stale_probe(void *instance, uint32_t which, uint64_t unused) {
    Client *c = (Client *)instance;
    VivaPaintRectArgs r;
    (void)unused;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    r = paint_rect_args(0.0f, 0.0f, 10.0f, 10.0f, color_token(VIVA_COLOR_PRIMARY));
    switch (which) {
    case 0:
        return viva_paint_rect(c->call, (VivaCtx)c->saved_paint_ctx, &r);
    case 1:
        return viva_slot(c->call, (VivaCtx)c->saved_paint_ctx);
    case 2:
        return viva_paint_rect(c->call, (VivaCtx)c->saved_decl_ctx, &r);
    case 3: {
        VivaPaintGridArgs grid = {0};
        grid.size = sizeof grid;
        return viva_paint_grid(c->call, c->saved_paint_ctx, &grid);
    }
    case 4: {
        VivaMonoCellMetricsArgs cell = {0};
        cell.size = sizeof cell;
        return viva_mono_cell(c->call, c->saved_paint_ctx, &cell);
    }
    default:
        return VIVA_ERR_INVALID_ARG;
    }
}
