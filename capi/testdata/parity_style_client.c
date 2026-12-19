/* A C plugin for capi/parity_style_test.go: the same styled scene the Go
   mirror declares with the native Box API. It exercises the grouped style
   operation (literal and semantic colors, border width/color, radius, mask
   defaults and explicit zeros, a styled Button) and every semantic theme
   color token. The parity test compares labels, hit rectangles, primitives,
   focus and pixels against the Go declaration on both host backends. */

#include "viva.h"

#include <stdlib.h>
#include <string.h>

#define STYLE_PARITY_SPAN(s) (s), (uint32_t)(sizeof(s) - 1u)

typedef struct StyleParityInstance {
    VivaCall call;
    VivaPlugin table;
    int32_t on; /* toggled by the styled button */
    int32_t clicks;
} StyleParityInstance;

static VivaColor style_literal_color(uint8_t r, uint8_t g, uint8_t b, uint8_t a) {
    VivaColor c;
    c.r = r;
    c.g = g;
    c.b = b;
    c.a = a;
    c.token = VIVA_COLOR_LITERAL;
    return c;
}

static VivaColor style_token_color(uint32_t token) {
    VivaColor c;
    memset(&c, 0, sizeof c);
    c.token = token;
    return c;
}

static VivaStyleArgs style_new(uint32_t mask) {
    VivaStyleArgs s;
    memset(&s, 0, sizeof s);
    s.size = (uint32_t)sizeof s;
    s.mask = mask;
    return s;
}

static VivaLayoutArgs style_new_layout(uint32_t mask) {
    VivaLayoutArgs l;
    memset(&l, 0, sizeof l);
    l.size = (uint32_t)sizeof l;
    l.mask = mask;
    return l;
}

/* The 24 semantic color tokens, named by their VIVA_COLOR_* numbers. */
static const char *const style_token_names[24] = {
    "T01", "T02", "T03", "T04", "T05", "T06",
    "T07", "T08", "T09", "T10", "T11", "T12",
    "T13", "T14", "T15", "T16", "T17", "T18",
    "T19", "T20", "T21", "T22", "T23", "T24",
};

typedef struct StyleSwatch {
    StyleParityInstance *p;
    uint32_t fg_token;
    const char *label;
    uint32_t len;
} StyleSwatch;

static VivaStatus VIVA_CALL style_swatch_children(VivaCtx ctx, void *user) {
    StyleSwatch *w = (StyleSwatch *)user;
    VivaStyleArgs s = style_new(VIVA_STYLE_FOREGROUND);
    VivaStatus st;

    s.foreground = style_token_color(w->fg_token);
    if ((st = viva_style(w->p->call, ctx, &s)) != VIVA_OK) {
        return st;
    }
    return viva_text(w->p->call, ctx, 1, w->label, w->len);
}

static VivaStatus style_declare_swatch(StyleParityInstance *p, VivaCtx ctx, uint32_t key,
                                       uint32_t bg_token, uint32_t fg_token,
                                       const char *label, uint32_t len, StyleSwatch *w) {
    VivaLayoutArgs l = style_new_layout(VIVA_LAYOUT_WIDTH | VIVA_LAYOUT_HEIGHT);
    VivaStyleArgs s = style_new(VIVA_STYLE_BACKGROUND | VIVA_STYLE_BORDER_WIDTH |
                                VIVA_STYLE_BORDER_COLOR | VIVA_STYLE_RADIUS);
    VivaStatus st;

    l.width = 100.0f;
    l.height = 30.0f;
    if ((st = viva_layout(p->call, ctx, &l)) != VIVA_OK) {
        return st;
    }
    s.background = style_token_color(bg_token);
    s.border_width = 1.0f;
    s.border_color = style_token_color(VIVA_COLOR_BORDER);
    s.radius = 6.0f;
    if ((st = viva_style(p->call, ctx, &s)) != VIVA_OK) {
        return st;
    }
    w->p = p;
    w->fg_token = fg_token;
    w->label = label;
    w->len = len;
    return viva_column(p->call, ctx, key, 0.0f, 0.0f, style_swatch_children, w);
}

typedef struct StyleSwatchRow {
    StyleParityInstance *p;
    StyleSwatch primary;
    StyleSwatch secondary;
    StyleSwatch accent;
} StyleSwatchRow;

static VivaStatus VIVA_CALL style_swatch_row_children(VivaCtx ctx, void *user) {
    StyleSwatchRow *row = (StyleSwatchRow *)user;
    VivaStatus st;

    if ((st = style_declare_swatch(row->p, ctx, 1, VIVA_COLOR_PRIMARY,
                                   VIVA_COLOR_PRIMARY_FOREGROUND, "SP: primary", 11u,
                                   &row->primary)) != VIVA_OK) {
        return st;
    }
    if ((st = style_declare_swatch(row->p, ctx, 2, VIVA_COLOR_SECONDARY,
                                   VIVA_COLOR_SECONDARY_FOREGROUND, "SP: secondary", 13u,
                                   &row->secondary)) != VIVA_OK) {
        return st;
    }
    return style_declare_swatch(row->p, ctx, 3, VIVA_COLOR_ACCENT,
                                VIVA_COLOR_ACCENT_FOREGROUND, "SP: accent", 10u,
                                &row->accent);
}

typedef struct StyleTokenRow {
    StyleParityInstance *p;
    int base;
} StyleTokenRow;

static VivaStatus VIVA_CALL style_token_row_children(VivaCtx ctx, void *user) {
    StyleTokenRow *row = (StyleTokenRow *)user;
    int i;

    for (i = 0; i < 6; i++) {
        int idx = row->base + i;
        VivaLayoutArgs l = style_new_layout(VIVA_LAYOUT_WIDTH | VIVA_LAYOUT_HEIGHT);
        VivaStyleArgs s = style_new(VIVA_STYLE_BACKGROUND | VIVA_STYLE_RADIUS);
        VivaStatus st;

        l.width = 44.0f;
        l.height = 22.0f;
        if ((st = viva_layout(row->p->call, ctx, &l)) != VIVA_OK) {
            return st;
        }
        s.background = style_token_color((uint32_t)(idx + 1));
        s.radius = 4.0f;
        if ((st = viva_style(row->p->call, ctx, &s)) != VIVA_OK) {
            return st;
        }
        if ((st = viva_text(row->p->call, ctx, (uint32_t)(idx + 1),
                            style_token_names[idx], 3u)) != VIVA_OK) {
            return st;
        }
    }
    return VIVA_OK;
}

static VivaStatus VIVA_CALL style_root_children(VivaCtx ctx, void *user) {
    StyleParityInstance *p = (StyleParityInstance *)user;
    StyleSwatchRow swatches;
    StyleTokenRow token_rows[4];
    VivaLayoutArgs l;
    VivaStyleArgs s;
    VivaStatus st;
    uint32_t clicked;
    int row;

    /* Title text: semantic foreground. */
    s = style_new(VIVA_STYLE_FOREGROUND);
    s.foreground = style_token_color(VIVA_COLOR_CARD_FOREGROUND);
    if ((st = viva_style(p->call, ctx, &s)) != VIVA_OK) {
        return st;
    }
    if ((st = viva_text(p->call, ctx, 1, STYLE_PARITY_SPAN("SP: card title"))) != VIVA_OK) {
        return st;
    }

    /* Three semantic swatches: styled containers with styled text children. */
    swatches.p = p;
    if ((st = viva_row(p->call, ctx, 2, 0.0f, 6.0f, style_swatch_row_children, &swatches)) != VIVA_OK) {
        return st;
    }

    /* Literal colors, every style field set. */
    l = style_new_layout(VIVA_LAYOUT_WIDTH | VIVA_LAYOUT_HEIGHT);
    l.width = 220.0f;
    l.height = 30.0f;
    if ((st = viva_layout(p->call, ctx, &l)) != VIVA_OK) {
        return st;
    }
    s = style_new(VIVA_STYLE_BACKGROUND | VIVA_STYLE_FOREGROUND | VIVA_STYLE_BORDER_WIDTH |
                  VIVA_STYLE_BORDER_COLOR | VIVA_STYLE_RADIUS);
    s.background = style_literal_color(200, 30, 40, 255);
    s.foreground = style_literal_color(255, 255, 255, 255);
    s.border_width = 2.0f;
    s.border_color = style_literal_color(10, 20, 30, 255);
    s.radius = 8.0f;
    if ((st = viva_style(p->call, ctx, &s)) != VIVA_OK) {
        return st;
    }
    if ((st = viva_text(p->call, ctx, 3, STYLE_PARITY_SPAN("SP: literal"))) != VIVA_OK) {
        return st;
    }

    /* Translucent literal colors: 8-bit alpha maps to the same opacity. */
    l = style_new_layout(VIVA_LAYOUT_WIDTH | VIVA_LAYOUT_HEIGHT);
    l.width = 160.0f;
    l.height = 24.0f;
    if ((st = viva_layout(p->call, ctx, &l)) != VIVA_OK) {
        return st;
    }
    s = style_new(VIVA_STYLE_BACKGROUND | VIVA_STYLE_FOREGROUND | VIVA_STYLE_BORDER_WIDTH |
                  VIVA_STYLE_BORDER_COLOR | VIVA_STYLE_RADIUS);
    s.background = style_literal_color(0, 128, 255, 128);
    s.foreground = style_literal_color(255, 255, 255, 192);
    s.border_width = 1.0f;
    s.border_color = style_literal_color(10, 20, 30, 64);
    s.radius = 3.0f;
    if ((st = viva_style(p->call, ctx, &s)) != VIVA_OK) {
        return st;
    }
    if ((st = viva_text(p->call, ctx, 11, STYLE_PARITY_SPAN("SP: alpha"))) != VIVA_OK) {
        return st;
    }

    /* Mask with only foreground: everything else keeps the element default. */
    s = style_new(VIVA_STYLE_FOREGROUND);
    s.foreground = style_token_color(VIVA_COLOR_DANGER);
    if ((st = viva_style(p->call, ctx, &s)) != VIVA_OK) {
        return st;
    }
    if ((st = viva_text(p->call, ctx, 4, STYLE_PARITY_SPAN("SP: fg only"))) != VIVA_OK) {
        return st;
    }

    /* Mask with only border width: border color defaults to theme.Border. */
    l = style_new_layout(VIVA_LAYOUT_WIDTH | VIVA_LAYOUT_HEIGHT);
    l.width = 160.0f;
    l.height = 24.0f;
    if ((st = viva_layout(p->call, ctx, &l)) != VIVA_OK) {
        return st;
    }
    s = style_new(VIVA_STYLE_BORDER_WIDTH);
    s.border_width = 2.0f;
    if ((st = viva_style(p->call, ctx, &s)) != VIVA_OK) {
        return st;
    }
    if ((st = viva_text(p->call, ctx, 5, STYLE_PARITY_SPAN("SP: border width only"))) != VIVA_OK) {
        return st;
    }

    /* Mask with only border color: width defaults to zero. */
    l = style_new_layout(VIVA_LAYOUT_WIDTH | VIVA_LAYOUT_HEIGHT);
    l.width = 160.0f;
    l.height = 24.0f;
    if ((st = viva_layout(p->call, ctx, &l)) != VIVA_OK) {
        return st;
    }
    s = style_new(VIVA_STYLE_BORDER_COLOR);
    s.border_color = style_token_color(VIVA_COLOR_SUCCESS);
    if ((st = viva_style(p->call, ctx, &s)) != VIVA_OK) {
        return st;
    }
    if ((st = viva_text(p->call, ctx, 6, STYLE_PARITY_SPAN("SP: border color only"))) != VIVA_OK) {
        return st;
    }

    /* Mask with only radius. */
    l = style_new_layout(VIVA_LAYOUT_WIDTH | VIVA_LAYOUT_HEIGHT);
    l.width = 120.0f;
    l.height = 24.0f;
    if ((st = viva_layout(p->call, ctx, &l)) != VIVA_OK) {
        return st;
    }
    s = style_new(VIVA_STYLE_RADIUS);
    s.radius = 12.0f;
    if ((st = viva_style(p->call, ctx, &s)) != VIVA_OK) {
        return st;
    }
    if ((st = viva_text(p->call, ctx, 7, STYLE_PARITY_SPAN("SP: radius only"))) != VIVA_OK) {
        return st;
    }

    /* Explicit zeros: width 0 and radius 0 differ from leaving them unset. */
    l = style_new_layout(VIVA_LAYOUT_WIDTH | VIVA_LAYOUT_HEIGHT);
    l.width = 120.0f;
    l.height = 24.0f;
    if ((st = viva_layout(p->call, ctx, &l)) != VIVA_OK) {
        return st;
    }
    s = style_new(VIVA_STYLE_BORDER_WIDTH | VIVA_STYLE_RADIUS);
    s.border_width = 0.0f;
    s.radius = 0.0f;
    if ((st = viva_style(p->call, ctx, &s)) != VIVA_OK) {
        return st;
    }
    if ((st = viva_text(p->call, ctx, 8, STYLE_PARITY_SPAN("SP: explicit zero"))) != VIVA_OK) {
        return st;
    }

    /* A styled Button: its background token changes with the state it toggles. */
    s = style_new(VIVA_STYLE_BACKGROUND | VIVA_STYLE_FOREGROUND | VIVA_STYLE_BORDER_WIDTH |
                  VIVA_STYLE_BORDER_COLOR | VIVA_STYLE_RADIUS);
    s.background = style_token_color(p->on ? VIVA_COLOR_SUCCESS : VIVA_COLOR_PRIMARY);
    s.foreground = style_token_color(VIVA_COLOR_PRIMARY_FOREGROUND);
    s.border_width = 1.0f;
    s.border_color = style_token_color(VIVA_COLOR_BORDER);
    s.radius = 6.0f;
    if ((st = viva_style(p->call, ctx, &s)) != VIVA_OK) {
        return st;
    }
    clicked = 0;
    if ((st = viva_button(p->call, ctx, 9, STYLE_PARITY_SPAN("SP: action"), &clicked)) != VIVA_OK) {
        return st;
    }
    if (clicked) {
        p->on = !p->on;
        p->clicks++;
    }
    if (p->on) {
        st = viva_text(p->call, ctx, 10, STYLE_PARITY_SPAN("SP: state on"));
    } else {
        st = viva_text(p->call, ctx, 10, STYLE_PARITY_SPAN("SP: state off"));
    }
    if (st != VIVA_OK) {
        return st;
    }

    /* One styled Text per semantic color token, six per row. */
    for (row = 0; row < 4; row++) {
        token_rows[row].p = p;
        token_rows[row].base = row * 6;
        if ((st = viva_row(p->call, ctx, (uint32_t)(20 + row), 0.0f, 4.0f,
                           style_token_row_children, &token_rows[row])) != VIVA_OK) {
            return st;
        }
    }
    return VIVA_OK;
}

static VivaStatus VIVA_CALL style_draw(VivaCtx ctx, void *instance) {
    StyleParityInstance *p = (StyleParityInstance *)instance;
    VivaLayoutArgs l;
    VivaStyleArgs s;
    VivaStatus st;

    if (p == NULL || p->call == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    l = style_new_layout(VIVA_LAYOUT_PAD_TOP | VIVA_LAYOUT_PAD_RIGHT |
                         VIVA_LAYOUT_PAD_BOTTOM | VIVA_LAYOUT_PAD_LEFT);
    l.pad_top = 10.0f;
    l.pad_right = 10.0f;
    l.pad_bottom = 10.0f;
    l.pad_left = 10.0f;
    if ((st = viva_layout(p->call, ctx, &l)) != VIVA_OK) {
        return st;
    }
    s = style_new(VIVA_STYLE_BACKGROUND | VIVA_STYLE_BORDER_WIDTH |
                  VIVA_STYLE_BORDER_COLOR | VIVA_STYLE_RADIUS);
    s.background = style_token_color(VIVA_COLOR_CARD);
    s.border_width = 1.0f;
    s.border_color = style_token_color(VIVA_COLOR_BORDER);
    s.radius = 10.0f;
    if ((st = viva_style(p->call, ctx, &s)) != VIVA_OK) {
        return st;
    }
    return viva_column(p->call, ctx, 1, 1.0f, 8.0f, style_root_children, p);
}

static VivaStatus VIVA_CALL style_stop(void *instance) {
    return instance == NULL ? VIVA_ERR_INVALID_ARG : VIVA_OK;
}

static VivaStatus VIVA_CALL style_destroy(void *instance) {
    if (instance == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    free(instance);
    return VIVA_OK;
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_plugin_open(VivaCall call, uint64_t host_abi, uint64_t owner,
                                               uint64_t generation, const VivaPlugin **out_plugin,
                                               void **out_instance) {
    uint32_t major = (uint32_t)(host_abi & 0xffffu);
    uint32_t minor = (uint32_t)((host_abi >> 16) & 0xffffu);
    uint32_t build = (uint32_t)((host_abi >> 32) & 0xffffu);
    StyleParityInstance *p;

    (void)owner;
    (void)generation;
    if (call == NULL || out_plugin == NULL || out_instance == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    if (major != VIVA_ABI_MAJOR || minor != VIVA_ABI_MINOR || build != VIVA_BUILD_ID) {
        return VIVA_ERR_INCOMPATIBLE;
    }
    p = (StyleParityInstance *)calloc(1, sizeof *p);
    if (p == NULL) {
        return VIVA_ERR_INTERNAL;
    }
    p->call = call;
    p->table = (VivaPlugin){
        VIVA_ABI_MAJOR,
        VIVA_ABI_MINOR,
        (uint32_t)sizeof(VivaPlugin),
        VIVA_BUILD_ID,
        0u,
        style_draw,
        style_stop,
        style_destroy,
    };
    *out_plugin = &p->table;
    *out_instance = p;
    return VIVA_OK;
}
