/*
 * Scroll acceptance client of viva.h: a host-owned Scroll area, programmatic
 * offsets, restoration across gaps and disable/enable, sideways scrolling and
 * scroll-to-key by a stable string key set with VIVA_OP_KEY.
 *
 * Like viva_client.c it includes viva.h and nothing from Viva, links no Viva
 * code and goes through the single VivaCall entry. The exported viva_scroll_*
 * functions are host test controls, not part of the ABI.
 */

#include "viva.h"

#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#define SCROLL_ACTION_NONE   0u
#define SCROLL_ACTION_TO     1u
#define SCROLL_ACTION_TO_KEY 2u

#define SCROLL_SCENE_ROWS   0u
#define SCROLL_SCENE_HIDDEN 1u

#define SPAN(literal) { (literal), (uint32_t)(sizeof(literal) - 1), 0u }

typedef struct Client {
    VivaCall call;
    uint64_t owner;
    uint64_t generation;

    uint32_t scene;
    uint32_t row_count;
    uint32_t row_height;
    uint32_t row_width;
    uint32_t direction;
    uint32_t flags;

    uint32_t action;
    uint32_t action_flags;
    int32_t action_offset;
    int32_t action_offset_x;
    uint32_t action_area;
    uint32_t target_index;
    char target[40];
    uint32_t target_len;

    uint32_t probe;
    VivaStatus last_status;
    VivaStatus action_status;
    uint32_t action_accepted;
    VivaStatus probe_statuses[9];
    VivaStatus stale_status;
    VivaCtx saved_ctx;

    VivaScrollState state;
    int32_t restored_seen;
    int32_t draw_calls;
    int32_t row_builds;
    uint32_t form_seeded[3];
} Client;

typedef struct RowUser {
    Client *client;
    uint32_t index;
} RowUser;

static VivaCall saved_call;
static uint64_t saved_owner;
static uint64_t saved_generation;
static int32_t global_draw_calls;
static int32_t global_row_builds;

static void reset_probe_statuses(Client *c) {
    uint32_t i;
    for (i = 0; i < 9u; i++) {
        c->probe_statuses[i] = VIVA_OK;
    }
}

static VivaStatus VIVA_CALL row_children(VivaCtx ctx, void *user) {
    RowUser *ru = (RowUser *)user;
    Client *c;
    VivaLayoutArgs layout;
    VivaControlArgs control;
    VivaStr label;
    char text[40];
    int n;
    uint32_t state = 0u;
    VivaStatus st;

    if (ru == NULL || ru->client == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c = ru->client;
    c->row_builds++;
    global_row_builds++;
    n = snprintf(text, sizeof text, "Row %u", (unsigned)ru->index);
    if (n <= 0 || (size_t)n >= sizeof text) {
        return VIVA_ERR_INTERNAL;
    }
    label.data = text;
    label.len = (uint32_t)n;
    label.reserved = 0u;

    memset(&layout, 0, sizeof layout);
    layout.size = (uint32_t)sizeof layout;
    layout.mask = VIVA_LAYOUT_WIDTH | VIVA_LAYOUT_HEIGHT;
    layout.width = 200.0f;
    layout.height = 32.0f;
    st = viva_layout(c->call, ctx, &layout);
    if (st != VIVA_OK) {
        return st;
    }
    memset(&control, 0, sizeof control);
    control.size = (uint32_t)sizeof control;
    control.key = 1000u + ru->index;
    control.role = VIVA_ROLE_BUTTON;
    control.flags = 0u;
    control.label = &label;
    control.on_key = NULL;
    control.key_user = NULL;
    control.owner = c->owner;
    control.generation = c->generation;
    return viva_control(c->call, ctx, &control, &state);
}

static VivaStatus VIVA_CALL scroll_children(VivaCtx ctx, void *user) {
    Client *c = (Client *)user;
    uint32_t i;
    VivaStatus st;

    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    for (i = 0; i < c->row_count; i++) {
        VivaLayoutArgs layout;
        RowUser ru;
        char key[32];
        int n;

        memset(&layout, 0, sizeof layout);
        layout.size = (uint32_t)sizeof layout;
        layout.mask = VIVA_LAYOUT_HEIGHT;
        layout.height = (float)c->row_height;
        if (c->row_width != 0u) {
            layout.mask |= VIVA_LAYOUT_WIDTH;
            layout.width = (float)c->row_width;
        }
        st = viva_layout(c->call, ctx, &layout);
        if (st != VIVA_OK) {
            return st;
        }
        n = snprintf(key, sizeof key, "row-%u", (unsigned)i);
        if (n <= 0 || (size_t)n >= sizeof key) {
            return VIVA_ERR_INTERNAL;
        }
        st = viva_key(c->call, ctx, key, (uint32_t)n);
        if (st != VIVA_OK) {
            return st;
        }
        ru.client = c;
        ru.index = i;
        st = viva_row(c->call, ctx, i + 1u, 0.0f, 0.0f, row_children, &ru);
        if (st != VIVA_OK) {
            return st;
        }
    }
    return VIVA_OK;
}

static VivaStatus scroll_form_input(Client *c, VivaCtx ctx, uint32_t slot_idx,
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
    a.key = 1u; /* same local key across root, scroll 1 and scroll 2 */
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

static VivaStatus VIVA_CALL scroll_form_1_children(VivaCtx ctx, void *user) {
    return scroll_form_input((Client *)user, ctx, 1u, "Scroll 1 input", "S1", "s1:");
}

static VivaStatus VIVA_CALL scroll_form_2_children(VivaCtx ctx, void *user) {
    return scroll_form_input((Client *)user, ctx, 2u, "Scroll 2 input", "S2", "s2:");
}

static VivaStatus draw_scroll_form_scene(Client *c, VivaCtx ctx) {
    VivaScrollArgs a;
    VivaLayoutArgs lay;
    VivaStatus st;

    st = scroll_form_input(c, ctx, 0u, "Root input", "ROOT", "root:");
    if (st != VIVA_OK) {
        return st;
    }
    memset(&lay, 0, sizeof lay);
    lay.size = (uint32_t)sizeof lay;
    lay.mask = VIVA_LAYOUT_WIDTH | VIVA_LAYOUT_HEIGHT;
    lay.width = 240.0f;
    lay.height = 80.0f;
    st = viva_layout(c->call, ctx, &lay);
    if (st != VIVA_OK) {
        return st;
    }
    memset(&a, 0, sizeof a);
    a.size = (uint32_t)sizeof a;
    a.key = 10u;
    a.direction = VIVA_SCROLL_DIRECTION_VERTICAL;
    a.children = scroll_form_1_children;
    a.user = c;
    st = viva_scroll(c->call, ctx, &a, NULL);
    if (st != VIVA_OK) {
        return st;
    }
    st = viva_layout(c->call, ctx, &lay);
    if (st != VIVA_OK) {
        return st;
    }
    a.key = 20u;
    a.children = scroll_form_2_children;
    return viva_scroll(c->call, ctx, &a, NULL);
}

static VivaStatus VIVA_CALL client_draw(VivaCtx ctx, void *instance) {
    Client *c = (Client *)instance;
    VivaStatus st = VIVA_OK;

    if (c == NULL || c->call == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->draw_calls++;
    global_draw_calls++;
    c->saved_ctx = ctx;
    reset_probe_statuses(c);

    if ((c->probe & 1u) != 0u) {
        VivaScrollArgs bad;
        VivaScrollState out = { (uint32_t)sizeof out, 0u, 0.0f, 0.0f, 0.0f, 0.0f, 0.0f, 0.0f };
        memset(&bad, 0, sizeof bad);
        bad.size = (uint32_t)sizeof bad - 4u;
        bad.key = 90u;
        bad.direction = VIVA_SCROLL_DIRECTION_VERTICAL;
        c->probe_statuses[0] = viva_scroll(c->call, ctx, &bad, &out);
    }
    if ((c->probe & 2u) != 0u) {
        VivaScrollArgs bad;
        VivaScrollState out = { (uint32_t)sizeof out, 0u, 0.0f, 0.0f, 0.0f, 0.0f, 0.0f, 0.0f };
        memset(&bad, 0, sizeof bad);
        bad.size = (uint32_t)sizeof bad;
        bad.key = 91u;
        bad.direction = 7u;
        c->probe_statuses[1] = viva_scroll(c->call, ctx, &bad, &out);
        bad.direction = VIVA_SCROLL_DIRECTION_VERTICAL;
        bad.flags = 0x80000000u;
        c->probe_statuses[2] = viva_scroll(c->call, ctx, &bad, &out);
        bad.flags = VIVA_SCROLL_FLAG_SET_OFFSET_X;
        bad.offset_x = 10.0f;
        c->probe_statuses[3] = viva_scroll(c->call, ctx, &bad, &out);
    }
    memset(&c->state, 0, sizeof c->state);
    c->state.size = (uint32_t)sizeof c->state;
    if ((c->probe & 4u) != 0u) {
        VivaScrollState small = { (uint32_t)sizeof small - 4u, 0u, 0.0f, 0.0f, 0.0f, 0.0f, 0.0f, 0.0f };
        VivaScrollArgs good;
        memset(&good, 0, sizeof good);
        good.size = (uint32_t)sizeof good;
        good.key = 92u;
        good.direction = VIVA_SCROLL_DIRECTION_VERTICAL;
        c->probe_statuses[4] = viva_scroll(c->call, ctx, &good, &small);
    }

    if (c->scene == 3u) {
        return draw_scroll_form_scene(c, ctx);
    }
    if (c->scene != SCROLL_SCENE_HIDDEN) {
        VivaScrollArgs a;
        memset(&a, 0, sizeof a);
        a.size = (uint32_t)sizeof a;
        a.key = 1u;
        a.flags = c->flags;
        a.direction = c->direction;
        a.grow = 1.0f;
        a.gap = 0.0f;
        a.offset = 0.0f;
        a.offset_x = 0.0f;
        a.children = scroll_children;
        a.user = c;
        st = viva_scroll(c->call, ctx, &a, &c->state);
        c->last_status = st;
        if (st != VIVA_OK) {
            return VIVA_OK;
        }
        if ((c->state.flags & VIVA_SCROLL_STATE_RESTORED) != 0u) {
            c->restored_seen = 1;
        }
    }

    if (c->action == SCROLL_ACTION_TO) {
        VivaScrollToArgs t;
        memset(&t, 0, sizeof t);
        t.size = (uint32_t)sizeof t;
        t.key = c->action_area == 0u ? 1u : c->action_area;
        t.flags = c->action_flags;
        t.reserved = 0u;
        t.offset = (float)c->action_offset;
        t.offset_x = (float)c->action_offset_x;
        c->action_status = viva_scroll_to(c->call, ctx, &t);
    } else if (c->action == SCROLL_ACTION_TO_KEY) {
        VivaScrollToKeyArgs k;
        VivaStr target;
        char text[40];
        int n;
        uint32_t accepted = 0u;
        if (c->target_len != 0u) {
            if (c->target_len >= sizeof c->target) {
                c->action_status = VIVA_ERR_INVALID_ARG;
                c->action = SCROLL_ACTION_NONE;
                return VIVA_OK;
            }
            memcpy(text, c->target, c->target_len);
            text[c->target_len] = '\0';
            n = (int)c->target_len;
        } else {
            n = snprintf(text, sizeof text, "row-%u", (unsigned)c->target_index);
            if (n <= 0 || (size_t)n >= sizeof text) {
                c->action_status = VIVA_ERR_INTERNAL;
                c->action = SCROLL_ACTION_NONE;
                return VIVA_OK;
            }
        }
        target.data = text;
        target.len = (uint32_t)n;
        target.reserved = 0u;
        memset(&k, 0, sizeof k);
        k.size = (uint32_t)sizeof k;
        k.key = c->action_area == 0u ? 1u : c->action_area;
        k.flags = 0u;
        k.reserved = 0u;
        k.target_key = &target;
        c->action_status = viva_scroll_to_key(c->call, ctx, &k, &accepted);
        c->action_accepted = accepted;
        /* The host must have copied the target key: poison the caller's
           buffer before the scroll area is painted. */
        memset(text, 0, sizeof text);
    }
    c->action = SCROLL_ACTION_NONE;

    if ((c->probe & 8u) != 0u) {
        VivaScrollToArgs bad;
        memset(&bad, 0, sizeof bad);
        bad.size = (uint32_t)sizeof bad - 4u;
        bad.key = 1u;
        bad.flags = VIVA_SCROLL_TO_Y;
        c->probe_statuses[5] = viva_scroll_to(c->call, ctx, &bad);
        bad.size = (uint32_t)sizeof bad;
        bad.flags = 0u;
        c->probe_statuses[5] = c->probe_statuses[5] != VIVA_OK ? c->probe_statuses[5]
                                                               : viva_scroll_to(c->call, ctx, &bad);
        bad.flags = VIVA_SCROLL_TO_X;
        bad.offset_x = 5.0f;
        if (c->direction != VIVA_SCROLL_DIRECTION_SIDEWAYS) {
            c->probe_statuses[5] = c->probe_statuses[5] != VIVA_OK ? c->probe_statuses[5]
                                                                   : viva_scroll_to(c->call, ctx, &bad);
        }
        bad.key = 999u;
        bad.flags = VIVA_SCROLL_TO_Y;
        bad.offset = 5.0f;
        c->probe_statuses[5] = c->probe_statuses[5] != VIVA_OK ? c->probe_statuses[5]
                                                               : viva_scroll_to(c->call, ctx, &bad);
    }
    if ((c->probe & 16u) != 0u) {
        VivaScrollToKeyArgs bad;
        VivaStr missing = SPAN("row-0");
        uint32_t accepted = 0u;
        memset(&bad, 0, sizeof bad);
        bad.size = (uint32_t)sizeof bad;
        bad.key = 999u;
        bad.target_key = &missing;
        c->probe_statuses[6] = viva_scroll_to_key(c->call, ctx, &bad, &accepted);
        bad.key = 1u;
        bad.target_key = NULL;
        c->probe_statuses[7] = viva_scroll_to_key(c->call, ctx, &bad, &accepted);
    }
    if ((c->probe & 32u) != 0u) {
        static char huge[65537];
        VivaStr big = {huge, 65537u, 0u};
        VivaScrollToKeyArgs bad;
        uint32_t accepted = 0u;
        memset(huge, 'a', sizeof huge);
        memset(&bad, 0, sizeof bad);
        bad.size = (uint32_t)sizeof bad;
        bad.key = 1u;
        bad.target_key = &big;
        c->probe_statuses[8] = viva_scroll_to_key(c->call, ctx, &bad, &accepted);
    }
    return VIVA_OK;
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
    c->scene = SCROLL_SCENE_ROWS;
    c->row_count = 60u;
    c->row_height = 48u;
    c->direction = VIVA_SCROLL_DIRECTION_VERTICAL;
    saved_call = call;
    saved_owner = owner;
    saved_generation = generation;
    global_draw_calls = 0;
    global_row_builds = 0;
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

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_scroll_configure(void *instance, uint32_t row_count,
                                                    uint32_t row_height, uint32_t direction,
                                                    uint32_t flags) {
    Client *c = (Client *)instance;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->row_count = row_count;
    c->row_height = row_height;
    c->direction = direction;
    c->flags = flags;
    return VIVA_OK;
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_scroll_set_row_width(void *instance, uint32_t width) {
    Client *c = (Client *)instance;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->row_width = width;
    return VIVA_OK;
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_scroll_set_scene(void *instance, uint32_t scene) {
    Client *c = (Client *)instance;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->scene = scene;
    return VIVA_OK;
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_scroll_set_probe(void *instance, uint32_t probe) {
    Client *c = (Client *)instance;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->probe = probe;
    return VIVA_OK;
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_scroll_request_to(void *instance, uint32_t flags,
                                                     int32_t offset, int32_t offset_x) {
    Client *c = (Client *)instance;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->action = SCROLL_ACTION_TO;
    c->action_flags = flags;
    c->action_offset = offset;
    c->action_offset_x = offset_x;
    c->action_area = 1u;
    c->action_status = VIVA_OK;
    c->action_accepted = 0u;
    return VIVA_OK;
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_scroll_request_key(void *instance, uint32_t area,
                                                      uint32_t target_index) {
    Client *c = (Client *)instance;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->action = SCROLL_ACTION_TO_KEY;
    c->action_area = area;
    c->target_index = target_index;
    c->target_len = 0u;
    c->action_status = VIVA_OK;
    c->action_accepted = 0u;
    return VIVA_OK;
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_scroll_request_key_text(void *instance, uint32_t area,
                                                           const char *text, uint32_t len) {
    Client *c = (Client *)instance;
    if (c == NULL || (len != 0u && text == NULL)) {
        return VIVA_ERR_INVALID_ARG;
    }
    if (len >= sizeof c->target) {
        return VIVA_ERR_LIMIT;
    }
    c->action = SCROLL_ACTION_TO_KEY;
    c->action_area = area;
    c->target_len = len;
    c->action_status = VIVA_OK;
    c->action_accepted = 0u;
    if (len != 0u) {
        memcpy(c->target, text, len);
    }
    return VIVA_OK;
}

VIVA_PLUGIN_EXPORT int32_t VIVA_CALL viva_scroll_state(void *instance, uint32_t which) {
    Client *c = (Client *)instance;
    float v;
    if (c == NULL) {
        return -1;
    }
    switch (which) {
    case 0: return (int32_t)c->state.flags;
    case 1: v = c->state.offset; break;
    case 2: v = c->state.offset_x; break;
    case 3: v = c->state.content; break;
    case 4: v = c->state.viewport; break;
    case 5: v = c->state.content_width; break;
    case 6: v = c->state.viewport_width; break;
    default: return -1;
    }
    {
        int32_t bits = 0;
        memcpy(&bits, &v, sizeof bits);
        return bits;
    }
}

VIVA_PLUGIN_EXPORT int32_t VIVA_CALL viva_scroll_stat(void *instance, uint32_t which) {
    Client *c = (Client *)instance;
    if (which == 0u) {
        return global_draw_calls;
    }
    if (which == 1u) {
        return global_row_builds;
    }
    if (c == NULL) {
        return -1;
    }
    switch (which) {
    case 2: return (int32_t)c->last_status;
    case 3: return (int32_t)c->action_status;
    case 4: return (int32_t)c->action_accepted;
    case 5: return (int32_t)c->probe_statuses[0];
    case 6: return (int32_t)c->probe_statuses[1];
    case 7: return (int32_t)c->probe_statuses[2];
    case 8: return (int32_t)c->probe_statuses[3];
    case 9: return (int32_t)c->probe_statuses[4];
    case 10: return (int32_t)c->probe_statuses[5];
    case 11: return (int32_t)c->probe_statuses[6];
    case 12: return (int32_t)c->probe_statuses[7];
    case 13: return (int32_t)c->stale_status;
    case 14: return c->restored_seen;
    case 15: return (int32_t)c->probe_statuses[8];
    default: return -1;
    }
}

/* Calls viva_scroll with the last draw's borrowed context after the draw has
   returned. The host must reject the stale context without declaring UI. */
VIVA_PLUGIN_EXPORT int32_t VIVA_CALL viva_scroll_stale_ctx_call(void *instance) {
    Client *c = (Client *)instance;
    VivaScrollArgs a;
    VivaScrollState out;
    if (c == NULL || saved_call == NULL) {
        return -1;
    }
    memset(&a, 0, sizeof a);
    a.size = (uint32_t)sizeof a;
    a.key = 77u;
    a.direction = VIVA_SCROLL_DIRECTION_VERTICAL;
    memset(&out, 0, sizeof out);
    out.size = (uint32_t)sizeof out;
    c->stale_status = viva_scroll(saved_call, c->saved_ctx, &a, &out);
    return (int32_t)c->stale_status;
}

/* Calls viva_scroll with a zero context from outside a draw. */
VIVA_PLUGIN_EXPORT int32_t VIVA_CALL viva_scroll_no_ctx_call(void *instance) {
    Client *c = (Client *)instance;
    VivaScrollArgs a;
    if (c == NULL || saved_call == NULL) {
        return -1;
    }
    memset(&a, 0, sizeof a);
    a.size = (uint32_t)sizeof a;
    a.key = 78u;
    a.direction = VIVA_SCROLL_DIRECTION_VERTICAL;
    c->stale_status = viva_scroll(saved_call, (VivaCtx)0, &a, NULL);
    return (int32_t)c->stale_status;
}

/* Calls viva_request_redraw with the saved owner and an explicit generation;
   used to check redraw requests from stale generations are refused. */
VIVA_PLUGIN_EXPORT int32_t VIVA_CALL viva_scroll_redraw_with(void *instance, uint64_t generation,
                                                   uint64_t unused) {
    uint64_t gen = generation;
    (void)instance;
    (void)unused;
    if (saved_call == NULL) {
        return -1;
    }
    if (gen == 0u) {
        gen = saved_generation;
    }
    return (int32_t)viva_request_redraw(saved_call, saved_owner, gen);
}
