/*
 * The content-version and partial-invalidation acceptance client of viva.h:
 * VIVA_OP_MEMO declares a subtree with a plugin content version (ui.MemoOn),
 * its children callback is not called again while the version is unchanged,
 * and bumping one subtree's version makes only that subtree declare again.
 *
 * Like viva_client.c it includes viva.h and nothing from Viva, links no Viva
 * code and goes through the single VivaCall entry. The exported viva_inv_*
 * functions are host test controls, not part of the ABI.
 */

#include "viva.h"

#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#define INV_MAX_STATUS 32

typedef struct Client {
    VivaCall call;
    uint64_t owner;
    uint64_t generation;

    uint32_t scene;
    VivaCtx last_ctx;

    uint64_t version_a;
    uint64_t version_b;

    int32_t draw_calls;
    int32_t children_a;
    int32_t children_b;
    int32_t plain_calls;
    int32_t clicked_b;
    int32_t error_memo_children;

    VivaStatus memo_error_status;
    VivaStatus after_error_status;
    VivaStatus probe_nil_status;
    VivaStatus probe_truncated_status;
    VivaStatus probe_oversized_status;
    VivaStatus probe_grow_status;
    VivaStatus probe_gap_status;
    VivaStatus stale_memo_status;
    VivaStatus probe_tip_nochild_status;
    VivaStatus probe_tip_child_status;
    VivaStatus probe_draw_empty_status;
    VivaStatus probe_draw_child_status;
    int32_t tip_child_calls;
    int32_t draw_empty_paints;
    int32_t draw_child_paints;
    uint32_t form_seeded_inner;
    uint32_t form_seeded_outer;

    VivaStatus status_count;
    VivaStatus status[INV_MAX_STATUS];
} Client;

static VivaStatus rec(Client *c, VivaStatus st) {
    if (c->status_count >= 0 && c->status_count < INV_MAX_STATUS) {
        c->status[c->status_count] = st;
        c->status_count++;
    }
    return st;
}

static VivaStatus declare_label(Client *c, VivaCtx ctx, const char *fmt, uint64_t value) {
    char buf[64];
    int n = snprintf(buf, sizeof buf, fmt, (unsigned long long)value);
    if (n <= 0 || (size_t)n >= sizeof buf) {
        return VIVA_ERR_INTERNAL;
    }
    return viva_text(c->call, ctx, 0u, buf, (uint32_t)n);
}

static VivaStatus VIVA_CALL memo_a_children(VivaCtx ctx, void *user) {
    Client *c = (Client *)user;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->children_a++;
    return declare_label(c, ctx, "A version %llu", c->version_a);
}

static VivaStatus VIVA_CALL memo_b_children(VivaCtx ctx, void *user) {
    Client *c = (Client *)user;
    VivaStatus st;
    uint32_t clicked = 0u;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->children_b++;
    st = declare_label(c, ctx, "B version %llu", c->version_b);
    if (st != VIVA_OK) {
        return st;
    }
    st = viva_button(c->call, ctx, 21u, "B button", 8u, &clicked);
    if (st != VIVA_OK) {
        return st;
    }
    if (clicked != 0u) {
        c->clicked_b++;
    }
    return VIVA_OK;
}

static VivaStatus VIVA_CALL plain_children(VivaCtx ctx, void *user) {
    Client *c = (Client *)user;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->plain_calls++;
    return viva_text(c->call, ctx, 0u, "Plain", 5u);
}

static VivaStatus VIVA_CALL root_children(VivaCtx ctx, void *user) {
    Client *c = (Client *)user;
    VivaStatus st;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    st = viva_text(c->call, ctx, 0u, "Header", 6u);
    if (st != VIVA_OK) {
        return st;
    }
    st = viva_memo(c->call, ctx, 10u, 0.0f, 4.0f, c->version_a, memo_a_children, c);
    if (st != VIVA_OK) {
        rec(c, st);
        return st;
    }
    st = viva_memo(c->call, ctx, 20u, 0.0f, 4.0f, c->version_b, memo_b_children, c);
    if (st != VIVA_OK) {
        rec(c, st);
        return st;
    }
    return viva_column(c->call, ctx, 30u, 0.0f, 4.0f, plain_children, c);
}

static VivaStatus VIVA_CALL bad_memo_children(VivaCtx ctx, void *user) {
    Client *c = (Client *)user;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->error_memo_children++;
    /* Leave a pending string key dangling: the host must reject the children
       callback, clear the pending key, and restore the parent scope. */
    (void)viva_key(c->call, ctx, "dangling", 8u);
    return VIVA_OK;
}

static VivaStatus VIVA_CALL scene_error_children(VivaCtx ctx, void *user) {
    Client *c = (Client *)user;
    VivaStatus st;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->memo_error_status = viva_memo(c->call, ctx, 61u, 0.0f, 0.0f, 1u, bad_memo_children, c);
    st = viva_text(c->call, ctx, 0u, "After memo error", 16u);
    c->after_error_status = st;
    return st;
}

static void run_probes(Client *c, VivaCtx ctx) {
    union {
        uint32_t bits;
        float value;
    } nan;
    VivaMemoArgs m;
    VivaMemoArgs bad;
    VivaStatus st;

    nan.bits = 0x7fc00000u;
    memset(&m, 0, sizeof m);
    m.size = (uint32_t)sizeof(VivaMemoArgs);
    m.key = 50u;
    m.version = 1u;

    c->probe_nil_status = c->call(ctx, VIVA_OP_MEMO, NULL, NULL);

    bad = m;
    bad.size = (uint32_t)(sizeof(VivaMemoArgs) - 4u);
    c->probe_truncated_status = c->call(ctx, VIVA_OP_MEMO, &bad, NULL);

    bad = m;
    bad.size = 4097u;
    c->probe_oversized_status = c->call(ctx, VIVA_OP_MEMO, &bad, NULL);

    bad = m;
    bad.grow = -1.0f;
    c->probe_grow_status = c->call(ctx, VIVA_OP_MEMO, &bad, NULL);

    bad = m;
    bad.gap = nan.value;
    c->probe_gap_status = c->call(ctx, VIVA_OP_MEMO, &bad, NULL);

    /* A valid memo with no children still declares its subtree. */
    st = c->call(ctx, VIVA_OP_MEMO, &m, NULL);
    rec(c, st);
}

static VivaStatus VIVA_CALL tip_should_not_run(VivaCtx ctx, void *user) {
    Client *c = (Client *)user;
    uint32_t clicked = 0u;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->tip_child_calls++;
    return viva_button(c->call, ctx, 71u, "Inner tip btn", 13u, &clicked);
}

static VivaStatus VIVA_CALL empty_memo_children(VivaCtx ctx, void *user) {
    (void)ctx;
    (void)user;
    return VIVA_OK;
}

static VivaStatus VIVA_CALL draw_memo_children(VivaCtx ctx, void *user) {
    Client *c = (Client *)user;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    return viva_text(c->call, ctx, 0u, "Memo with draw", 14u);
}

static VivaStatus VIVA_CALL memo_paint_empty(VivaCtx ctx, uint64_t owner, uint64_t generation,
                                             const VivaPaintInfo *info, void *user) {
    Client *c = (Client *)user;
    (void)ctx;
    (void)owner;
    (void)generation;
    (void)info;
    if (c != NULL) {
        c->draw_empty_paints++;
    }
    return VIVA_OK;
}

static VivaStatus VIVA_CALL memo_paint_child(VivaCtx ctx, uint64_t owner, uint64_t generation,
                                             const VivaPaintInfo *info, void *user) {
    Client *c = (Client *)user;
    (void)ctx;
    (void)owner;
    (void)generation;
    (void)info;
    if (c != NULL) {
        c->draw_child_paints++;
    }
    return VIVA_OK;
}

static VivaStatus VIVA_CALL scene_pending_ops_children(VivaCtx ctx, void *user) {
    Client *c = (Client *)user;
    VivaDrawArgs d;
    VivaLayoutArgs lay;
    uint32_t clicked = 0u;
    VivaStatus st;

    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    /* Pending tooltip must be consumed and rejected by memo (no children), not leaked to next button. */
    st = viva_tooltip(c->call, ctx, VIVA_TOOLTIP_SIDE_TOP, "leaked-tip", 10u);
    if (st != VIVA_OK) {
        return st;
    }
    c->probe_tip_nochild_status = viva_memo(c->call, ctx, 80u, 0.0f, 0.0f, 1u, NULL, NULL);
    st = viva_button(c->call, ctx, 81u, "After tip nochild", 17u, &clicked);
    if (st != VIVA_OK) {
        return st;
    }

    /* Pending tooltip before memo with children must also be rejected without leaking into children. */
    st = viva_tooltip(c->call, ctx, VIVA_TOOLTIP_SIDE_TOP, "leaked-tip-2", 12u);
    if (st != VIVA_OK) {
        return st;
    }
    c->probe_tip_child_status = viva_memo(c->call, ctx, 82u, 0.0f, 0.0f, 1u, tip_should_not_run, c);

    /* Pending draw before memo with empty children must attach to memo box, not fail dangling check. */
    memset(&lay, 0, sizeof lay);
    lay.size = (uint32_t)sizeof lay;
    lay.mask = VIVA_LAYOUT_WIDTH | VIVA_LAYOUT_HEIGHT;
    lay.width = 40.0f;
    lay.height = 20.0f;
    st = viva_layout(c->call, ctx, &lay);
    if (st != VIVA_OK) {
        return st;
    }
    memset(&d, 0, sizeof d);
    d.size = (uint32_t)sizeof d;
    d.owner = c->owner;
    d.generation = c->generation;
    d.on_paint = memo_paint_empty;
    d.user = c;
    st = viva_draw(c->call, ctx, &d);
    if (st != VIVA_OK) {
        return st;
    }
    c->probe_draw_empty_status = viva_memo(c->call, ctx, 83u, 0.0f, 0.0f, c->version_a, empty_memo_children, c);

    /* Pending draw before memo with non-empty children must attach to memo box. */
    st = viva_layout(c->call, ctx, &lay);
    if (st != VIVA_OK) {
        return st;
    }
    d.on_paint = memo_paint_child;
    st = viva_draw(c->call, ctx, &d);
    if (st != VIVA_OK) {
        return st;
    }
    c->probe_draw_child_status = viva_memo(c->call, ctx, 84u, 0.0f, 0.0f, c->version_b, draw_memo_children, c);
    return VIVA_OK;
}

static VivaStatus declare_memo_input(Client *c, VivaCtx ctx, uint32_t key, uint32_t is_area,
                                     const char *aria_label, const char *seed, uint32_t *seeded, const char *prefix) {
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
    lay.height = is_area ? 60.0f : 32.0f;
    st = viva_layout(c->call, ctx, &lay);
    if (st != VIVA_OK) {
        return st;
    }

    memset(&a, 0, sizeof a);
    a.size = (uint32_t)sizeof a;
    a.key = key;
    a.owner = c->owner;
    a.generation = c->generation;
    lbl.data = aria_label;
    lbl.len = (uint32_t)strlen(aria_label);
    lbl.reserved = 0u;
    a.label = &lbl;
    if (!*seeded) {
        val.data = seed;
        val.len = (uint32_t)strlen(seed);
        val.reserved = 0u;
        a.value = &val;
        *seeded = 1u;
    }
    memset(&st_out, 0, sizeof st_out);
    st_out.size = (uint32_t)sizeof st_out;
    if (is_area) {
        st = viva_text_area(c->call, ctx, &a, &st_out);
    } else {
        st = viva_text_field(c->call, ctx, &a, &st_out);
    }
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

static VivaStatus VIVA_CALL memo_form_children(VivaCtx ctx, void *user) {
    Client *c = (Client *)user;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    return declare_memo_input(c, ctx, 1u, 0u, "Memo inner", "INNER", &c->form_seeded_inner, "memo-in:");
}

static VivaStatus VIVA_CALL scene_memo_form_children(VivaCtx ctx, void *user) {
    Client *c = (Client *)user;
    VivaStatus st;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    st = viva_memo(c->call, ctx, 10u, 0.0f, 4.0f, c->version_a, memo_form_children, c);
    if (st != VIVA_OK) {
        return st;
    }
    return declare_memo_input(c, ctx, 1u, c->version_b == 1u ? 1u : 0u, "Memo outer", "OUTER", &c->form_seeded_outer, "memo-out:");
}

static VivaStatus VIVA_CALL client_draw(VivaCtx ctx, void *instance) {
    Client *c = (Client *)instance;
    VivaStatus st;

    if (c == NULL || c->call == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->status_count = 0;
    c->last_ctx = ctx;
    c->draw_calls++;
    if (c->scene == 2u) {
        run_probes(c, ctx);
        st = viva_column(c->call, ctx, 60u, 1.0f, 4.0f, scene_error_children, c);
        return rec(c, st);
    }
    if (c->scene == 3u) {
        st = viva_column(c->call, ctx, 60u, 1.0f, 4.0f, scene_pending_ops_children, c);
        return rec(c, st);
    }
    if (c->scene == 4u) {
        st = viva_column(c->call, ctx, 60u, 1.0f, 8.0f, scene_memo_form_children, c);
        return rec(c, st);
    }
    st = viva_column(c->call, ctx, 1u, 1.0f, 8.0f, root_children, c);
    rec(c, st);
    return st;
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
    c->version_a = 7u;
    c->version_b = 8u;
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

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_inv_set_scene(void *instance, uint32_t scene) {
    Client *c = (Client *)instance;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->scene = scene;
    return VIVA_OK;
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_inv_set_versions(void *instance, uint64_t version_a, uint64_t version_b) {
    Client *c = (Client *)instance;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->version_a = version_a;
    c->version_b = version_b;
    return VIVA_OK;
}

/* Bumps subtree A's content version and asks the host for a redraw through the
   plugin's own thread-safe request, so the host declares the slot again. */
VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_inv_bump_a(void *instance, uint64_t version_a) {
    Client *c = (Client *)instance;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->version_a = version_a;
    return viva_request_redraw(c->call, c->owner, c->generation);
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_inv_bump_b(void *instance, uint64_t version_b) {
    Client *c = (Client *)instance;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->version_b = version_b;
    return viva_request_redraw(c->call, c->owner, c->generation);
}

/* Calls VIVA_OP_MEMO with the context of the last draw after that draw has
   returned: the host must refuse it as a stale context. */
VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_inv_stale_memo(void *instance) {
    Client *c = (Client *)instance;
    VivaMemoArgs m;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    memset(&m, 0, sizeof m);
    m.size = (uint32_t)sizeof(VivaMemoArgs);
    m.key = 70u;
    m.version = 99u;
    c->stale_memo_status = viva_memo(c->call, c->last_ctx, 70u, 0.0f, 0.0f, 99u, NULL, NULL);
    return c->stale_memo_status;
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_inv_reset_stats(void *instance) {
    Client *c = (Client *)instance;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->draw_calls = 0;
    c->children_a = 0;
    c->children_b = 0;
    c->plain_calls = 0;
    c->clicked_b = 0;
    c->memo_error_status = VIVA_OK;
    c->after_error_status = VIVA_OK;
    c->status_count = 0;
    return VIVA_OK;
}

VIVA_PLUGIN_EXPORT int32_t VIVA_CALL viva_inv_stat(void *instance, uint32_t which) {
    Client *c = (Client *)instance;
    if (c == NULL) {
        return -1;
    }
    switch (which) {
    case 0u: return c->draw_calls;
    case 1u: return c->children_a;
    case 2u: return c->children_b;
    case 3u: return c->plain_calls;
    case 4u: return c->clicked_b;
    case 5u: return c->error_memo_children;
    case 6u: return (int32_t)c->probe_nil_status;
    case 7u: return (int32_t)c->probe_truncated_status;
    case 8u: return (int32_t)c->probe_oversized_status;
    case 9u: return (int32_t)c->probe_grow_status;
    case 10u: return (int32_t)c->probe_gap_status;
    case 11u: return (int32_t)c->memo_error_status;
    case 12u: return (int32_t)c->after_error_status;
    case 13u: return (int32_t)c->stale_memo_status;
    case 14u: return (int32_t)c->probe_tip_nochild_status;
    case 15u: return (int32_t)c->probe_tip_child_status;
    case 16u: return (int32_t)c->probe_draw_empty_status;
    case 17u: return (int32_t)c->probe_draw_child_status;
    case 18u: return c->tip_child_calls;
    case 19u: return c->draw_empty_paints;
    case 20u: return c->draw_child_paints;
    default: return -1;
    }
}

VIVA_PLUGIN_EXPORT int32_t VIVA_CALL viva_inv_status_count(void *instance) {
    Client *c = (Client *)instance;
    if (c == NULL) {
        return -1;
    }
    return (int32_t)(c->status_count < INV_MAX_STATUS ? c->status_count : INV_MAX_STATUS);
}

VIVA_PLUGIN_EXPORT int32_t VIVA_CALL viva_inv_status(void *instance, uint32_t index) {
    Client *c = (Client *)instance;
    if (c == NULL || index >= INV_MAX_STATUS || index >= (uint32_t)c->status_count) {
        return -1;
    }
    return (int32_t)c->status[index];
}
