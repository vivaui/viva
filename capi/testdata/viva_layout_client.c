/*
 * The custom layout acceptance client of viva.h (Roadmap 11): a CustomLayout
 * container whose in-flow children are measured and placed by a plugin layout
 * callback through the VIVA_OP_CUSTOM_LAYOUT and VIVA_OP_LAYOUT_* operations.
 * The layout is the same two-column masonry as the native Go reference: each
 * child gets an equal column width, columns are chosen greedily by measured
 * height and each child is placed at its column position.
 *
 * It also carries host test controls for wrong-phase, malformed and stale
 * layout contexts, for a layout callback returning an error, and for a layout
 * callback retained after the slot is disabled.
 *
 * Like the other clients it includes viva.h and nothing from Viva, links no
 * Viva code and goes through the single VivaCall entry. The exported
 * viva_layout_* functions are host test controls, not part of the ABI.
 */

#include "viva.h"

#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#define CARD_COUNT 4u
#define COLUMN_COUNT 2u
#define COLUMN_GAP 8.0f
#define LAYOUT_WIDTH 200.0f

static const char *const card_labels[CARD_COUNT] = {"Card 0", "Card 1", "Card 2", "Card 3"};
static const float card_heights[CARD_COUNT] = {40.0f, 30.0f, 50.0f, 20.0f};
static const uint32_t card_color_tokens[CARD_COUNT] = {
    VIVA_COLOR_CARD,
    VIVA_COLOR_PRIMARY,
    VIVA_COLOR_SECONDARY,
    VIVA_COLOR_ACCENT,
};

typedef struct Client {
    VivaCall call;
    uint64_t owner;
    uint64_t generation;

    uint32_t scene; /* 0 normal, 1 measure height returns an error,
                       2 measure height returns a non-finite result */
    uint32_t probe; /* bit 0 phase probes, bit 1 malformed layout args,
                       bit 2 cross-context phase probes, bit 3 malformed
                       custom layout declaration args, bit 4 per-callback
                       operation budget */

    float column_height[COLUMN_COUNT];
    float placed_height[COLUMN_COUNT];
    uint32_t column_of[CARD_COUNT];
    float last_content_width;
    uint32_t cycle_phase;

    uint64_t saved_layout_ctx;
    uint64_t saved_decl_ctx;
    uint64_t saved_paint_ctx;

    uint32_t layout_calls;
    uint32_t layout_bad;
    uint32_t budget_ok;
    VivaStatus budget_last;
    uint32_t phase_counts[4];
    uint32_t key_events;
    uint32_t paint_calls;

    VivaStatus layout_probe[20];
    VivaStatus decl_probe[6];
    VivaStatus custom_probe[4];
    uint32_t form_seeded[3];
} Client;

static float float_bits(uint32_t bits) {
    float f;
    memcpy(&f, &bits, sizeof f);
    return f;
}

static VivaStatus VIVA_CALL on_layout(VivaCtx ctx, uint64_t owner, uint64_t generation,
                                       VivaLayoutInfo *info, void *user);
static VivaStatus VIVA_CALL on_paint(VivaCtx ctx, uint64_t owner, uint64_t generation,
                                     const VivaPaintInfo *info, void *user);
static VivaStatus VIVA_CALL declare_children(VivaCtx ctx, void *user);

static int32_t VIVA_CALL on_key(uint64_t owner, uint64_t generation, const VivaKeyEvent *event, void *user) {
    Client *c = (Client *)user;
    if (c == NULL || event == NULL || event->size != (uint32_t)sizeof(VivaKeyEvent)) {
        return 0;
    }
    if (owner != c->owner || generation != c->generation) {
        c->layout_bad = 1u;
        return 0;
    }
    c->key_events++;
    return 0;
}

static VivaColor color_token(uint32_t token) {
    VivaColor c;
    memset(&c, 0, sizeof c);
    c.a = 255u;
    c.token = token;
    return c;
}

static VivaLayoutSetArgs layout_set_args(uint32_t index, float value) {
    VivaLayoutSetArgs a;
    memset(&a, 0, sizeof a);
    a.size = (uint32_t)sizeof a;
    a.index = index;
    a.value = value;
    return a;
}

static VivaLayoutChildArgs layout_child_args(uint32_t index) {
    VivaLayoutChildArgs a;
    memset(&a, 0, sizeof a);
    a.size = (uint32_t)sizeof a;
    a.index = index;
    return a;
}

static VivaLayoutQueryArgs layout_query_args(void) {
    VivaLayoutQueryArgs a;
    memset(&a, 0, sizeof a);
    a.size = (uint32_t)sizeof a;
    return a;
}

/* Runs the probes that only make sense in one phase, when the probe bit is
   set. None of them may disturb the normal placement path. */
static void layout_phase_probes(Client *c, VivaCtx ctx, uint32_t phase) {
    float f = 0.0f;
    uint32_t count = 0u;

    if ((c->probe & 1u) != 0u) {
        switch (phase) {
        case VIVA_LAYOUT_PHASE_MEASURE_WIDTH:
            c->layout_probe[0] = viva_layout_set_width(c->call, ctx, 0u, 10.0f);
            c->layout_probe[1] = viva_layout_set_x(c->call, ctx, 0u, 10.0f);
            c->layout_probe[2] = viva_layout_set_height(c->call, ctx, 0u, 10.0f);
            c->layout_probe[3] = viva_layout_set_y(c->call, ctx, 0u, 10.0f);
            break;
        case VIVA_LAYOUT_PHASE_PLACE_WIDTH:
            c->layout_probe[4] = viva_layout_set_height(c->call, ctx, 0u, 10.0f);
            c->layout_probe[5] = viva_layout_set_y(c->call, ctx, 0u, 10.0f);
            break;
        case VIVA_LAYOUT_PHASE_MEASURE_HEIGHT:
            c->layout_probe[6] = viva_layout_set_width(c->call, ctx, 0u, 10.0f);
            c->layout_probe[7] = viva_layout_set_height(c->call, ctx, 0u, 10.0f);
            c->layout_probe[8] = viva_layout_set_x(c->call, ctx, 0u, 10.0f);
            break;
        case VIVA_LAYOUT_PHASE_PLACE_HEIGHT:
            c->layout_probe[9] = viva_layout_set_width(c->call, ctx, 0u, 10.0f);
            break;
        default:
            break;
        }
    }
    if ((c->probe & 2u) != 0u) {
        switch (phase) {
        case VIVA_LAYOUT_PHASE_MEASURE_WIDTH: {
            VivaLayoutQueryArgs q = layout_query_args();
            VivaLayoutChildArgs ca = layout_child_args(0u);
            VivaLayoutQueryArgs bad;
            /* Out pointer is required. */
            c->layout_probe[10] = (VivaStatus)c->call(ctx, VIVA_OP_LAYOUT_COUNT, &q, NULL);
            /* Reserved must be zero. */
            bad = layout_query_args();
            bad.reserved = 1u;
            c->layout_probe[11] = (VivaStatus)c->call(ctx, VIVA_OP_LAYOUT_COUNT, &bad, &count);
            /* Truncated child args. */
            ca.size = 4u;
            c->layout_probe[12] = (VivaStatus)c->call(ctx, VIVA_OP_LAYOUT_WIDTH, &ca, &f);
            /* Out of range child index. */
            c->layout_probe[13] = viva_layout_width(c->call, ctx, 99u, &f);
            break;
        }
        case VIVA_LAYOUT_PHASE_PLACE_WIDTH: {
            VivaLayoutSetArgs sa = layout_set_args(0u, 10.0f);
            sa.size = 4u;
            c->layout_probe[14] = (VivaStatus)c->call(ctx, VIVA_OP_LAYOUT_SET_WIDTH, &sa, NULL);
            c->layout_probe[15] = viva_layout_set_width(c->call, ctx, 99u, 10.0f);
            c->layout_probe[16] = viva_layout_set_width(c->call, ctx, 0u, float_bits(0x7fc00000u));
            break;
        }
        default:
            break;
        }
    }
    if ((c->probe & 4u) != 0u && phase == VIVA_LAYOUT_PHASE_MEASURE_WIDTH) {
        VivaPaintRectArgs r;
        VivaCustomLayoutArgs cl;
        memset(&r, 0, sizeof r);
        r.size = (uint32_t)sizeof r;
        r.width = 10.0f;
        r.height = 10.0f;
        r.color = color_token(VIVA_COLOR_PRIMARY);
        memset(&cl, 0, sizeof cl);
        cl.size = (uint32_t)sizeof cl;
        c->decl_probe[2] = viva_slot(c->call, ctx);
        c->decl_probe[3] = viva_paint_rect(c->call, ctx, &r);
        c->decl_probe[4] = viva_custom_layout(c->call, ctx, &cl);
    }
}

static VivaStatus VIVA_CALL on_layout(VivaCtx ctx, uint64_t owner, uint64_t generation,
                                       VivaLayoutInfo *info, void *user) {
    Client *c = (Client *)user;
    VivaStatus st;
    float content;
    uint32_t count;
    uint32_t i;
    uint32_t k;

    if (c == NULL || info == NULL || info->size != (uint32_t)sizeof(VivaLayoutInfo)) {
        return VIVA_ERR_INVALID_ARG;
    }
    if (owner != c->owner || generation != c->generation) {
        c->layout_bad = 1u;
    }
    c->layout_calls++;
    c->saved_layout_ctx = ctx;
    if (info->phase > VIVA_LAYOUT_PHASE_PLACE_HEIGHT) {
        c->layout_bad = 1u;
        return VIVA_ERR_INVALID_ARG;
    }
    if (info->child_count != CARD_COUNT || info->phase != c->cycle_phase) {
        c->layout_bad = 1u;
    }
    c->cycle_phase = (info->phase + 1u) % 4u;
    c->phase_counts[info->phase]++;

    if (c->scene == 1u && info->phase == VIVA_LAYOUT_PHASE_MEASURE_HEIGHT) {
        return VIVA_ERR_CALLBACK;
    }
    if (c->scene == 2u && info->phase == VIVA_LAYOUT_PHASE_MEASURE_HEIGHT) {
        info->result = float_bits(0x7fc00000u);
        return VIVA_OK;
    }

    switch (info->phase) {
    case VIVA_LAYOUT_PHASE_MEASURE_WIDTH: {
        float preferred = 0.0f;
        if (info->x != 0.0f || info->y != 0.0f || info->width != 0.0f || info->height != 0.0f ||
            info->content_width != 0.0f) {
            c->layout_bad = 1u;
        }
        if ((c->probe & 16u) != 0u) {
            uint32_t ok = 0u;
            uint32_t j;
            VivaStatus last = VIVA_OK;
            for (j = 0; j < 4096u + 1u; j++) {
                last = viva_layout_count(c->call, ctx, &count);
                if (last == VIVA_OK) {
                    ok++;
                }
            }
            c->budget_ok = ok;
            c->budget_last = last;
            info->result = 0.0f;
            return VIVA_OK;
        }
        layout_phase_probes(c, ctx, info->phase);
        st = viva_layout_count(c->call, ctx, &count);
        if (st != VIVA_OK || count != CARD_COUNT) {
            c->layout_bad = 1u;
            return st != VIVA_OK ? st : VIVA_ERR_INTERNAL;
        }
        st = viva_layout_width(c->call, ctx, 0u, &preferred);
        if (st != VIVA_OK) {
            c->layout_bad = 1u;
            return st;
        }
        info->result = 0.0f; /* the container has Width(200), so only the pref matters */
        return VIVA_OK;
    }
    case VIVA_LAYOUT_PHASE_PLACE_WIDTH: {
        float width;
        if (info->content_width != LAYOUT_WIDTH) {
            c->layout_bad = 1u;
        }
        layout_phase_probes(c, ctx, info->phase);
        st = viva_layout_count(c->call, ctx, &count);
        if (st != VIVA_OK) {
            c->layout_bad = 1u;
            return st;
        }
        st = viva_layout_content_width(c->call, ctx, &content);
        if (st != VIVA_OK) {
            c->layout_bad = 1u;
            return st;
        }
        c->last_content_width = content;
        if (content != LAYOUT_WIDTH || content != info->width || count != CARD_COUNT) {
            c->layout_bad = 1u;
        }
        width = (content - COLUMN_GAP * (float)(COLUMN_COUNT - 1u)) / (float)COLUMN_COUNT;
        for (i = 0; i < count && i < CARD_COUNT; i++) {
            st = viva_layout_set_width(c->call, ctx, i, width);
            if (st != VIVA_OK) {
                c->layout_bad = 1u;
                return st;
            }
            st = viva_layout_set_x(c->call, ctx, i, info->x);
            if (st != VIVA_OK) {
                c->layout_bad = 1u;
                return st;
            }
        }
        return VIVA_OK;
    }
    case VIVA_LAYOUT_PHASE_MEASURE_HEIGHT: {
        float tallest = 0.0f;
        if (info->content_width != LAYOUT_WIDTH) {
            c->layout_bad = 1u;
        }
        layout_phase_probes(c, ctx, info->phase);
        st = viva_layout_count(c->call, ctx, &count);
        if (st != VIVA_OK || count != CARD_COUNT) {
            c->layout_bad = 1u;
            return st != VIVA_OK ? st : VIVA_ERR_INTERNAL;
        }
        st = viva_layout_content_width(c->call, ctx, &content);
        if (st != VIVA_OK) {
            c->layout_bad = 1u;
            return st;
        }
        if (content != LAYOUT_WIDTH) {
            c->layout_bad = 1u;
        }
        for (k = 0; k < COLUMN_COUNT; k++) {
            c->column_height[k] = 0.0f;
        }
        for (i = 0; i < count; i++) {
            float height = 0.0f;
            uint32_t column = 0u;
            st = viva_layout_height(c->call, ctx, i, &height);
            if (st != VIVA_OK) {
                c->layout_bad = 1u;
                return st;
            }
            for (k = 1; k < COLUMN_COUNT; k++) {
                if (c->column_height[k] < c->column_height[column]) {
                    column = k;
                }
            }
            c->column_of[i] = column;
            c->column_height[column] += height + COLUMN_GAP;
        }
        for (k = 0; k < COLUMN_COUNT; k++) {
            float height = c->column_height[k] - COLUMN_GAP;
            if (height > tallest) {
                tallest = height;
            }
        }
        info->result = tallest;
        return VIVA_OK;
    }
    case VIVA_LAYOUT_PHASE_PLACE_HEIGHT: {
        float width;
        layout_phase_probes(c, ctx, info->phase);
        st = viva_layout_count(c->call, ctx, &count);
        if (st != VIVA_OK || count != CARD_COUNT) {
            c->layout_bad = 1u;
            return st != VIVA_OK ? st : VIVA_ERR_INTERNAL;
        }
        st = viva_layout_content_width(c->call, ctx, &content);
        if (st != VIVA_OK) {
            c->layout_bad = 1u;
            return st;
        }
        if (content != LAYOUT_WIDTH || info->content_width != LAYOUT_WIDTH) {
            c->layout_bad = 1u;
        }
        width = (content - COLUMN_GAP * (float)(COLUMN_COUNT - 1u)) / (float)COLUMN_COUNT;
        for (k = 0; k < COLUMN_COUNT; k++) {
            c->placed_height[k] = 0.0f;
        }
        for (i = 0; i < count; i++) {
            uint32_t column = c->column_of[i];
            float height = 0.0f;
            st = viva_layout_height(c->call, ctx, i, &height);
            if (st != VIVA_OK) {
                c->layout_bad = 1u;
                return st;
            }
            st = viva_layout_set_x(c->call, ctx, i,
                                   info->x + (float)column * (width + COLUMN_GAP));
            if (st != VIVA_OK) {
                c->layout_bad = 1u;
                return st;
            }
            st = viva_layout_set_height(c->call, ctx, i, height);
            if (st != VIVA_OK) {
                c->layout_bad = 1u;
                return st;
            }
            st = viva_layout_set_y(c->call, ctx, i, info->y + c->placed_height[column]);
            if (st != VIVA_OK) {
                c->layout_bad = 1u;
                return st;
            }
            c->placed_height[column] += height + COLUMN_GAP;
        }
        return VIVA_OK;
    }
    default:
        c->layout_bad = 1u;
        return VIVA_ERR_INVALID_ARG;
    }
}

static VivaStatus VIVA_CALL on_paint(VivaCtx ctx, uint64_t owner, uint64_t generation,
                                     const VivaPaintInfo *info, void *user) {
    Client *c = (Client *)user;
    VivaPaintRectArgs r;
    VivaStatus st;

    if (c == NULL || info == NULL || info->size != (uint32_t)sizeof(VivaPaintInfo)) {
        return VIVA_ERR_INVALID_ARG;
    }
    if (owner != c->owner || generation != c->generation) {
        c->layout_bad = 1u;
    }
    c->saved_paint_ctx = ctx;
    c->paint_calls++;
    if ((c->probe & 4u) != 0u) {
        uint32_t count = 0u;
        c->decl_probe[5] = viva_layout_count(c->call, ctx, &count);
    }
    memset(&r, 0, sizeof r);
    r.size = (uint32_t)sizeof r;
    r.x = 0.0f;
    r.y = 0.0f;
    r.width = info->width;
    r.height = info->height;
    r.color = color_token(VIVA_COLOR_MUTED);
    st = viva_paint_rect(c->call, ctx, &r);
    return st;
}

static VivaStatus VIVA_CALL declare_children(VivaCtx ctx, void *user) {
    Client *c = (Client *)user;
    uint32_t i;

    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    for (i = 0; i < CARD_COUNT; i++) {
        VivaLayoutArgs layout;
        VivaStyleArgs style;
        VivaControlArgs control;
        VivaStr label;
        VivaStatus st;
        uint32_t state = 0u;

        memset(&layout, 0, sizeof layout);
        layout.size = (uint32_t)sizeof layout;
        layout.mask = VIVA_LAYOUT_HEIGHT;
        layout.height = card_heights[i];
        st = viva_layout(c->call, ctx, &layout);
        if (st != VIVA_OK) {
            return st;
        }
        memset(&style, 0, sizeof style);
        style.size = (uint32_t)sizeof style;
        style.mask = VIVA_STYLE_BACKGROUND;
        style.background = color_token(card_color_tokens[i]);
        st = viva_style(c->call, ctx, &style);
        if (st != VIVA_OK) {
            return st;
        }
        label.data = card_labels[i];
        label.len = (uint32_t)strlen(card_labels[i]);
        label.reserved = 0u;
        memset(&control, 0, sizeof control);
        control.size = (uint32_t)sizeof control;
        control.key = 100u + i;
        control.role = VIVA_ROLE_BUTTON;
        control.flags = 0u;
        control.label = &label;
        control.on_key = on_key;
        control.key_user = c;
        control.owner = c->owner;
        control.generation = c->generation;
        st = viva_control(c->call, ctx, &control, &state);
        if (st != VIVA_OK) {
            return st;
        }
    }
    return VIVA_OK;
}

static VivaStatus declare_layout(Client *c, VivaCtx ctx) {
    VivaDrawArgs draw;
    VivaLayoutArgs layout;
    VivaCustomLayoutArgs custom;
    VivaStatus st;

    if ((c->probe & 4u) != 0u) {
        uint32_t count = 0u;
        c->decl_probe[0] = viva_layout_count(c->call, ctx, &count);
        c->decl_probe[1] = viva_layout_set_width(c->call, ctx, 0u, 10.0f);
    }
    if ((c->probe & 8u) != 0u) {
        memset(&custom, 0, sizeof custom);
        custom.size = 4u;
        custom.on_layout = on_layout;
        custom.owner = c->owner;
        custom.generation = c->generation;
        custom.children = declare_children;
        custom.children_user = c;
        c->custom_probe[0] = viva_custom_layout(c->call, ctx, &custom);

        memset(&custom, 0, sizeof custom);
        custom.size = (uint32_t)sizeof custom;
        custom.owner = c->owner;
        custom.generation = c->generation;
        c->custom_probe[1] = viva_custom_layout(c->call, ctx, &custom);

        memset(&custom, 0, sizeof custom);
        custom.size = (uint32_t)sizeof custom;
        custom.on_layout = on_layout;
        custom.owner = c->owner;
        custom.generation = c->generation + 1u;
        c->custom_probe[2] = viva_custom_layout(c->call, ctx, &custom);

        memset(&custom, 0, sizeof custom);
        custom.size = (uint32_t)sizeof custom;
        custom.on_layout = on_layout;
        custom.owner = c->owner + 1u;
        custom.generation = c->generation;
        c->custom_probe[3] = viva_custom_layout(c->call, ctx, &custom);
    }

    memset(&draw, 0, sizeof draw);
    draw.size = (uint32_t)sizeof draw;
    draw.on_paint = on_paint;
    draw.user = c;
    draw.owner = c->owner;
    draw.generation = c->generation;
    st = viva_draw(c->call, ctx, &draw);
    if (st != VIVA_OK) {
        return st;
    }

    memset(&layout, 0, sizeof layout);
    layout.size = (uint32_t)sizeof layout;
    layout.mask = VIVA_LAYOUT_WIDTH | VIVA_LAYOUT_CLIP;
    layout.width = LAYOUT_WIDTH;
    layout.clip = 1u;
    st = viva_layout(c->call, ctx, &layout);
    if (st != VIVA_OK) {
        return st;
    }

    memset(&custom, 0, sizeof custom);
    custom.size = (uint32_t)sizeof custom;
    custom.key = 21u;
    custom.children = declare_children;
    custom.children_user = c;
    custom.on_layout = on_layout;
    custom.layout_user = c;
    custom.owner = c->owner;
    custom.generation = c->generation;
    return viva_custom_layout(c->call, ctx, &custom);
}

static VivaStatus layout_form_input(Client *c, VivaCtx ctx, uint32_t slot_idx,
                                    const char *aria_label, const char *seed, const char *prefix) {
    VivaStr val;
    VivaStr lbl;
    VivaTextInputArgs a;
    VivaInputState st_out;
    VivaLayoutArgs lay;
    VivaStatus st;
    char label[128];
    int n;

    memset(&lay, 0, sizeof lay);
    lay.size = (uint32_t)sizeof lay;
    lay.mask = VIVA_LAYOUT_WIDTH | VIVA_LAYOUT_HEIGHT;
    lay.width = 180.0f;
    lay.height = 32.0f;
    st = viva_layout(c->call, ctx, &lay);
    if (st != VIVA_OK) {
        return st;
    }
    memset(&a, 0, sizeof a);
    a.size = (uint32_t)sizeof a;
    a.key = 1u; /* same local key across root and both CustomLayout containers */
    a.owner = c->owner;
    a.generation = c->generation;
    lbl.data = aria_label;
    lbl.len = (uint32_t)strlen(aria_label);
    lbl.reserved = 0u;
    a.label = &lbl;
    if (!c->form_seeded[slot_idx]) {
        val.data = seed;
        val.len = (uint32_t)strlen(seed);
        val.reserved = 0u;
        a.value = &val;
        c->form_seeded[slot_idx] = 1u;
    }
    memset(&st_out, 0, sizeof st_out);
    st_out.size = (uint32_t)sizeof st_out;
    st = viva_text_field(c->call, ctx, &a, &st_out);
    if (st != VIVA_OK) {
        return st;
    }
    n = snprintf(label, sizeof label, "%s%.*s", prefix, (int)st_out.value.len,
                 st_out.value.data ? st_out.value.data : "");
    if (n <= 0 || (size_t)n >= sizeof label) {
        return VIVA_ERR_INTERNAL;
    }
    return viva_text(c->call, ctx, 0u, label, (uint32_t)n);
}

static VivaStatus VIVA_CALL form_custom_layout_cb(VivaCtx ctx, uint64_t owner, uint64_t generation,
                                                  VivaLayoutInfo *info, void *user) {
    Client *c = (Client *)user;
    uint32_t count = 0u;
    uint32_t i;
    float y = 0.0f;
    VivaStatus st;

    (void)owner;
    (void)generation;
    if (c == NULL || info == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    st = viva_layout_count(c->call, ctx, &count);
    if (st != VIVA_OK) {
        return st;
    }
    switch (info->phase) {
    case VIVA_LAYOUT_PHASE_MEASURE_WIDTH:
        info->result = 200.0f;
        return VIVA_OK;
    case VIVA_LAYOUT_PHASE_PLACE_WIDTH:
        for (i = 0u; i < count; i++) {
            (void)viva_layout_set_width(c->call, ctx, i, 200.0f);
            (void)viva_layout_set_x(c->call, ctx, i, info->x);
        }
        return VIVA_OK;
    case VIVA_LAYOUT_PHASE_MEASURE_HEIGHT:
        for (i = 0u; i < count; i++) {
            float h = 0.0f;
            if (viva_layout_height(c->call, ctx, i, &h) == VIVA_OK) {
                y += h + 4.0f;
            }
        }
        info->result = y;
        return VIVA_OK;
    case VIVA_LAYOUT_PHASE_PLACE_HEIGHT:
        y = info->y;
        for (i = 0u; i < count; i++) {
            float h = 0.0f;
            if (viva_layout_height(c->call, ctx, i, &h) == VIVA_OK) {
                (void)viva_layout_set_height(c->call, ctx, i, h);
                (void)viva_layout_set_y(c->call, ctx, i, y);
                y += h + 4.0f;
            }
        }
        return VIVA_OK;
    default:
        return VIVA_ERR_INVALID_ARG;
    }
}

static VivaStatus VIVA_CALL custom_form_1_children(VivaCtx ctx, void *user) {
    return layout_form_input((Client *)user, ctx, 1u, "Layout 1 input", "L1", "l1:");
}

static VivaStatus VIVA_CALL custom_form_2_children(VivaCtx ctx, void *user) {
    return layout_form_input((Client *)user, ctx, 2u, "Layout 2 input", "L2", "l2:");
}

static VivaStatus declare_form_custom_layouts(Client *c, VivaCtx ctx) {
    VivaCustomLayoutArgs custom;
    VivaStatus st;

    st = layout_form_input(c, ctx, 0u, "Root layout input", "ROOT", "root:");
    if (st != VIVA_OK) {
        return st;
    }
    memset(&custom, 0, sizeof custom);
    custom.size = (uint32_t)sizeof custom;
    custom.key = 10u;
    custom.children = custom_form_1_children;
    custom.children_user = c;
    custom.on_layout = form_custom_layout_cb;
    custom.layout_user = c;
    custom.owner = c->owner;
    custom.generation = c->generation;
    st = viva_custom_layout(c->call, ctx, &custom);
    if (st != VIVA_OK) {
        return st;
    }
    custom.key = 20u;
    custom.children = custom_form_2_children;
    return viva_custom_layout(c->call, ctx, &custom);
}

static VivaStatus VIVA_CALL client_draw(VivaCtx ctx, void *instance) {
    Client *c = (Client *)instance;

    if (c == NULL || c->call == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->saved_decl_ctx = ctx;
    if (c->scene == 4u) {
        return declare_form_custom_layouts(c, ctx);
    }
    return declare_layout(c, ctx);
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

static VivaPlugin layout_plugin;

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
    layout_plugin = (VivaPlugin){
        VIVA_ABI_MAJOR,
        VIVA_ABI_MINOR,
        (uint32_t)sizeof(VivaPlugin),
        VIVA_BUILD_ID,
        0u,
        client_draw,
        client_stop,
        client_destroy,
    };
    *out_plugin = &layout_plugin;
    *out_instance = c;
    return VIVA_OK;
}

/* ---- host test controls ------------------------------------------------- */

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_layout_set_scene(void *instance, uint32_t scene, uint64_t unused) {
    Client *c = (Client *)instance;
    (void)unused;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->scene = scene;
    return VIVA_OK;
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_layout_set_probe(void *instance, uint32_t probe, uint64_t unused) {
    Client *c = (Client *)instance;
    (void)unused;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->probe = probe;
    return VIVA_OK;
}

VIVA_PLUGIN_EXPORT int32_t VIVA_CALL viva_layout_stat(void *instance, uint32_t which, uint64_t unused) {
    Client *c = (Client *)instance;
    (void)unused;
    if (c == NULL) {
        return -1;
    }
    switch (which) {
    case 0: return (int32_t)c->layout_calls;
    case 1: return (int32_t)c->layout_bad;
    case 2: return (int32_t)c->phase_counts[VIVA_LAYOUT_PHASE_MEASURE_WIDTH];
    case 3: return (int32_t)c->phase_counts[VIVA_LAYOUT_PHASE_PLACE_WIDTH];
    case 4: return (int32_t)c->phase_counts[VIVA_LAYOUT_PHASE_MEASURE_HEIGHT];
    case 5: return (int32_t)c->phase_counts[VIVA_LAYOUT_PHASE_PLACE_HEIGHT];
    case 6: return (int32_t)c->key_events;
    case 7: return (int32_t)c->paint_calls;
    case 8: return c->saved_layout_ctx != 0u ? 1 : 0;
    case 9: return (int32_t)c->budget_ok;
    case 10: return (int32_t)c->budget_last;
    default:
        if (which >= 16u && which < 36u) {
            return (int32_t)c->layout_probe[which - 16u];
        }
        if (which >= 40u && which < 46u) {
            return (int32_t)c->decl_probe[which - 40u];
        }
        if (which >= 48u && which < 52u) {
            return (int32_t)c->custom_probe[which - 48u];
        }
        return -1;
    }
}

/* Calls a layout or declaration op with a context whose callback already
   returned. The host must answer VIVA_ERR_STALE_CTX and call nothing. */
VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_layout_stale_probe(void *instance, uint32_t which, uint64_t unused) {
    Client *c = (Client *)instance;
    VivaPaintRectArgs r;
    uint32_t count = 0u;
    (void)unused;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    memset(&r, 0, sizeof r);
    r.size = (uint32_t)sizeof r;
    r.width = 10.0f;
    r.height = 10.0f;
    r.color = color_token(VIVA_COLOR_PRIMARY);
    switch (which) {
    case 0:
        return viva_layout_count(c->call, (VivaCtx)c->saved_layout_ctx, &count);
    case 1:
        return viva_slot(c->call, (VivaCtx)c->saved_layout_ctx);
    case 2:
        return viva_paint_rect(c->call, (VivaCtx)c->saved_layout_ctx, &r);
    case 3:
        return viva_layout_count(c->call, (VivaCtx)c->saved_decl_ctx, &count);
    case 4:
        return viva_layout_count(c->call, (VivaCtx)c->saved_paint_ctx, &count);
    default:
        return VIVA_ERR_INVALID_ARG;
    }
}
