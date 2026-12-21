/*
 * The interaction acceptance client of viva.h: stable string keys, focus
 * requests and focus-change callbacks, keyboard callbacks with a handled
 * return, hover/press/focus state, accessibility role/label and cancellable
 * deferred callbacks.
 *
 * Like viva_client.c it includes viva.h and nothing from Viva, links no Viva
 * code and goes through the single VivaCall entry. The exported
 * viva_interact_* functions are host test controls, not part of the ABI.
 */

#include "viva.h"

#include <stdint.h>
#include <stdlib.h>
#include <string.h>

#define INTERACT_TOKEN_SLOTS 8
#define INTERACT_ORDER_MAX 32

#define INTERACT_DEFER_LOG 0u
#define INTERACT_DEFER_CANCEL_TARGET 1u
#define INTERACT_DEFER_RESCHEDULE 2u
#define INTERACT_DEFER_SELF_CANCEL 3u

#define SPAN(literal) { (literal), (uint32_t)(sizeof(literal) - 1), 0u }

typedef struct Client Client;

typedef struct DeferredUser {
    Client *client;
    uint32_t slot;
    uint32_t mode;
    uint32_t target_slot;
    uint32_t next_slot;
    int released;
} DeferredUser;

struct Client {
    VivaCall call;
    uint64_t owner;
    uint64_t generation;

    uint32_t scene;
    uint32_t key_mode;   /* 0 = unhandled, 1 = handled */
    uint32_t probe;      /* bit 0 = stale focus/control probe */
    uint32_t draw_after; /* 0 = off, else token slot + 1 */
    uint32_t cursor;     /* VIVA_CURSOR_* for the declared controls */

    VivaStatus paint_ext[16];
    uint32_t paint_calls;
    uint32_t paint_bad;
    uint32_t paint_info_flags;
    int64_t paint_now_ns;
    float cell_w;
    float cell_h;
    uint32_t theme_flags;
    VivaColor theme_bg;
    VivaColor theme_fg;
    VivaColor theme_primary;

    VivaStatus stale_focus_status;
    VivaStatus stale_control_status;
    VivaStatus last_status;
    uint64_t tokens[INTERACT_TOKEN_SLOTS];
    uint32_t state[2];
    uint32_t deferred_mode[INTERACT_TOKEN_SLOTS];
    uint32_t deferred_target[INTERACT_TOKEN_SLOTS];
    uint32_t deferred_next[INTERACT_TOKEN_SLOTS];
    DeferredUser deferred_users[INTERACT_TOKEN_SLOTS];
};

static VivaCall saved_call;
static uint64_t saved_owner;
static uint64_t saved_generation;

static int focus_gained;
static int focus_lost;
static int focus_last_key;
static int focus_owner_ok = 1;
static int focus_generation_ok = 1;
static int focus_bad;

static int key_events;
static int key_last_code;
static int key_last_modifiers;
static int key_text_len;
static int key_first_text;
static int key_last_flags;
static int key_typed_len;
static int key_first_typed;
static int key_owner_ok = 1;
static int key_generation_ok = 1;

static int pointer_events;
static int pointer_last_kind;
static int pointer_last_button;
static int pointer_last_modifiers;
static int pointer_last_flags;
static int pointer_last_click_count;
static int pointer_last_device;
static int pointer_last_pointer_id;
static int pointer_last_x_milli;
static int pointer_last_y_milli;
static int pointer_last_viewport_w_milli;
static int pointer_last_viewport_h_milli;
static int pointer_owner_ok = 1;
static int pointer_generation_ok = 1;
static int pointer_bad;

static int scroll_events;
static int scroll_last_phase;
static int scroll_last_modifiers;
static int scroll_last_flags;
static int scroll_last_delta_x_milli;
static int scroll_last_delta_y_milli;
static int scroll_last_pages_milli;
static int scroll_owner_ok = 1;
static int scroll_generation_ok = 1;
static int scroll_bad;

static int deferred_runs;
static int deferred_owner_ok = 1;
static int deferred_generation_ok = 1;
static int deferred_token_ok = 1;
static int deferred_released_runs;
static int deferred_bad;
static int deferred_order[INTERACT_ORDER_MAX];
static int deferred_order_len;
static VivaStatus deferred_last_cancel_status;
static VivaStatus deferred_reenter_status;
static VivaStatus deferred_self_cancel_status;

static void reset_stats(void) {
    focus_gained = 0;
    focus_lost = 0;
    focus_last_key = 0;
    focus_owner_ok = 1;
    focus_generation_ok = 1;
    focus_bad = 0;
    key_events = 0;
    key_last_code = 0;
    key_last_modifiers = 0;
    key_text_len = 0;
    key_first_text = 0;
    key_last_flags = 0;
    key_typed_len = 0;
    key_first_typed = 0;
    key_owner_ok = 1;
    key_generation_ok = 1;
    pointer_events = 0;
    pointer_last_kind = 0;
    pointer_last_button = 0;
    pointer_last_modifiers = 0;
    pointer_last_flags = 0;
    pointer_last_click_count = 0;
    pointer_last_device = 0;
    pointer_last_pointer_id = 0;
    pointer_last_x_milli = 0;
    pointer_last_y_milli = 0;
    pointer_last_viewport_w_milli = 0;
    pointer_last_viewport_h_milli = 0;
    pointer_owner_ok = 1;
    pointer_generation_ok = 1;
    pointer_bad = 0;
    scroll_events = 0;
    scroll_last_phase = 0;
    scroll_last_modifiers = 0;
    scroll_last_flags = 0;
    scroll_last_delta_x_milli = 0;
    scroll_last_delta_y_milli = 0;
    scroll_last_pages_milli = 0;
    scroll_owner_ok = 1;
    scroll_generation_ok = 1;
    scroll_bad = 0;
    deferred_runs = 0;
    deferred_owner_ok = 1;
    deferred_generation_ok = 1;
    deferred_token_ok = 1;
    deferred_released_runs = 0;
    deferred_bad = 0;
    deferred_order_len = 0;
    deferred_last_cancel_status = VIVA_OK;
    deferred_reenter_status = VIVA_OK;
    deferred_self_cancel_status = VIVA_OK;
}

static void VIVA_CALL on_focus(uint64_t owner, uint64_t generation, const VivaFocusEvent *event, void *user) {
    (void)user;
    if (event == NULL || event->size != sizeof(VivaFocusEvent)) {
        focus_bad = 1;
        return;
    }
    if (owner != saved_owner) {
        focus_owner_ok = 0;
    }
    if (generation != saved_generation) {
        focus_generation_ok = 0;
    }
    focus_last_key = (int)event->key;
    if (event->focused != 0) {
        focus_gained++;
    } else {
        focus_lost++;
    }
}

static int32_t VIVA_CALL on_key(uint64_t owner, uint64_t generation, const VivaKeyEvent *event, void *user) {
    Client *c = (Client *)user;
    if (c == NULL || event == NULL || event->size != sizeof(VivaKeyEvent)) {
        return 0;
    }
    key_events++;
    key_last_code = (int)event->key;
    key_last_modifiers = (int)event->modifiers;
    key_last_flags = (int)event->flags;
    key_text_len = (int)event->text.len;
    if (event->text.len > 0 && event->text.data != NULL) {
        key_first_text = (unsigned char)event->text.data[0];
    }
    key_typed_len = (int)event->typed.len;
    if (event->typed.len > 0 && event->typed.data != NULL) {
        key_first_typed = (unsigned char)event->typed.data[0];
    }
    if (owner != c->owner) {
        key_owner_ok = 0;
    }
    if (generation != c->generation) {
        key_generation_ok = 0;
    }
    return c->key_mode != 0 ? 1 : 0;
}

static int32_t VIVA_CALL on_pointer(uint64_t owner, uint64_t generation, const VivaPointerEvent *event, void *user) {
    Client *c = (Client *)user;
    if (c == NULL || event == NULL || event->size != sizeof(VivaPointerEvent)) {
        pointer_bad = 1;
        return 0;
    }
    pointer_events++;
    pointer_last_kind = (int)event->kind;
    pointer_last_button = (int)event->button;
    pointer_last_modifiers = (int)event->modifiers;
    pointer_last_flags = (int)event->flags;
    pointer_last_click_count = (int)event->click_count;
    pointer_last_device = (int)event->device;
    pointer_last_pointer_id = (int)event->pointer_id;
    pointer_last_x_milli = (int)(event->x * 1000.0f);
    pointer_last_y_milli = (int)(event->y * 1000.0f);
    pointer_last_viewport_w_milli = (int)(event->viewport_width * 1000.0f);
    pointer_last_viewport_h_milli = (int)(event->viewport_height * 1000.0f);
    if (owner != c->owner) {
        pointer_owner_ok = 0;
    }
    if (generation != c->generation) {
        pointer_generation_ok = 0;
    }
    return c->key_mode != 0 ? 1 : 0;
}

static int32_t VIVA_CALL on_scroll(uint64_t owner, uint64_t generation, const VivaScrollEvent *event, void *user) {
    Client *c = (Client *)user;
    if (c == NULL || event == NULL || event->size != sizeof(VivaScrollEvent)) {
        scroll_bad = 1;
        return 0;
    }
    scroll_events++;
    scroll_last_phase = (int)event->phase;
    scroll_last_modifiers = (int)event->modifiers;
    scroll_last_flags = (int)event->flags;
    scroll_last_delta_x_milli = (int)(event->delta_x * 1000.0f);
    scroll_last_delta_y_milli = (int)(event->delta_y * 1000.0f);
    scroll_last_pages_milli = (int)(event->pages * 1000.0f);
    if (owner != c->owner) {
        scroll_owner_ok = 0;
    }
    if (generation != c->generation) {
        scroll_generation_ok = 0;
    }
    return c->key_mode != 0 ? 1 : 0;
}

static void VIVA_CALL on_deferred(uint64_t owner, uint64_t generation, uint64_t token, void *user) {
    (void)user;
    deferred_runs++;
    if (owner != saved_owner) {
        deferred_owner_ok = 0;
    }
    if (generation != saved_generation) {
        deferred_generation_ok = 0;
    }
    if (token == 0) {
        deferred_token_ok = 0;
    }
}

static VivaStatus schedule_deferred_user(Client *c, uint32_t slot, uint64_t generation);

static void VIVA_CALL on_deferred_user(uint64_t owner, uint64_t generation, uint64_t token, void *user) {
    DeferredUser *u = (DeferredUser *)user;
    Client *c;

    if (u == NULL || u->client == NULL) {
        deferred_bad = 1;
        return;
    }
    c = u->client;
    deferred_runs++;
    if (owner != saved_owner) {
        deferred_owner_ok = 0;
    }
    if (generation != saved_generation) {
        deferred_generation_ok = 0;
    }
    if (token == 0) {
        deferred_token_ok = 0;
    }
    if (u->released != 0) {
        deferred_released_runs++;
    }
    if (deferred_order_len >= INTERACT_ORDER_MAX) {
        deferred_bad = 1;
    } else {
        deferred_order[deferred_order_len++] = (int)u->slot;
    }
    switch (u->mode) {
    case INTERACT_DEFER_LOG:
        break;
    case INTERACT_DEFER_CANCEL_TARGET:
        if (u->target_slot >= INTERACT_TOKEN_SLOTS) {
            deferred_bad = 1;
            break;
        }
        deferred_last_cancel_status = viva_cancel_after(c->call, owner, generation,
                                                        c->tokens[u->target_slot]);
        /* Model the plugin releasing the target's user as soon as cancel
           reports success. A late callback must not touch this user again. */
        c->deferred_users[u->target_slot].released = 1;
        break;
    case INTERACT_DEFER_RESCHEDULE:
        if (u->next_slot >= INTERACT_TOKEN_SLOTS) {
            deferred_bad = 1;
            break;
        }
        deferred_reenter_status = schedule_deferred_user(c, u->next_slot, generation);
        break;
    case INTERACT_DEFER_SELF_CANCEL:
        deferred_self_cancel_status = viva_cancel_after(c->call, owner, generation, token);
        break;
    default:
        deferred_bad = 1;
        break;
    }
}

static VivaStatus schedule_deferred_user(Client *c, uint32_t slot, uint64_t generation) {
    DeferredUser *u;
    uint64_t token = 0u;
    VivaStatus st;

    if (c == NULL || slot >= INTERACT_TOKEN_SLOTS) {
        return VIVA_ERR_INVALID_ARG;
    }
    u = &c->deferred_users[slot];
    u->client = c;
    u->slot = slot;
    u->mode = c->deferred_mode[slot];
    u->target_slot = c->deferred_target[slot];
    u->next_slot = c->deferred_next[slot];
    u->released = 0;
    st = viva_after(c->call, c->owner, generation, on_deferred_user, u, &token);
    c->tokens[slot] = st == VIVA_OK ? token : 0u;
    return st;
}

static VivaLayoutArgs control_layout(void) {
    VivaLayoutArgs l;
    memset(&l, 0, sizeof l);
    l.size = (uint32_t)sizeof(VivaLayoutArgs);
    l.mask = VIVA_LAYOUT_WIDTH | VIVA_LAYOUT_HEIGHT;
    l.width = 240.0f;
    l.height = 36.0f;
    return l;
}

static VivaStatus declare_control(Client *c, VivaCtx ctx, uint32_t key, uint32_t role, const VivaStr *label,
                                  uint32_t state_slot) {
    VivaLayoutArgs l = control_layout();
    VivaFocusArgs f = { (uint32_t)sizeof(VivaFocusArgs), 0u, 0u, 0u, on_focus, NULL, c->owner, c->generation };
    VivaControlArgs a;
    VivaStatus st;

    memset(&a, 0, sizeof a);
    a.size = (uint32_t)sizeof(VivaControlArgs);
    a.key = key;
    a.role = role;
    a.cursor = c->cursor;
    a.label = label;
    a.on_key = on_key;
    a.key_user = c;
    a.on_pointer = on_pointer;
    a.pointer_user = c;
    a.on_scroll = on_scroll;
    a.scroll_user = c;
    a.owner = c->owner;
    a.generation = c->generation;

    st = viva_layout(c->call, ctx, &l);
    if (st != VIVA_OK) {
        return st;
    }
    st = viva_focus(c->call, ctx, &f);
    if (st != VIVA_OK) {
        return st;
    }
    st = viva_key(c->call, ctx, label->data, label->len);
    if (st != VIVA_OK) {
        return st;
    }
    return viva_control(c->call, ctx, &a, &c->state[state_slot]);
}

static VivaStatus VIVA_CALL on_paint(VivaCtx ctx, uint64_t owner, uint64_t generation,
                                     const VivaPaintInfo *info, void *user) {
    Client *c = (Client *)user;
    VivaMonoCellArgs mc;
    VivaMonoCellSize cs;
    VivaThemeArgs ta;
    VivaThemeInfo ti;
    VivaPaintClipArgs clip;
    VivaPaintTextRunsArgs tr;
    VivaTextRun runs[3];
    VivaRequestFrameArgs rf;
    VivaLayoutArgs pl;
    VivaStr text = SPAN("ab\xE4\xB8\xAD");
    uint32_t i;

    if (c == NULL || info == NULL || info->size != (uint32_t)sizeof(VivaPaintInfo)) {
        return VIVA_ERR_INVALID_ARG;
    }
    if (owner != c->owner || generation != c->generation) {
        c->paint_bad = 1u;
    }
    c->paint_calls++;
    c->paint_info_flags = info->flags;
    c->paint_now_ns = info->now_ns;
    if ((c->probe & 1u) == 0u) {
        return VIVA_OK;
    }

    memset(&mc, 0, sizeof mc);
    mc.size = (uint32_t)sizeof mc;
    mc.mono_face = VIVA_MONO_SYSTEM;
    mc.font_size = 14.0f;
    memset(&cs, 0, sizeof cs);
    cs.size = (uint32_t)sizeof cs;
    c->paint_ext[0] = viva_mono_cell_size(c->call, ctx, &mc, &cs);
    c->cell_w = cs.width;
    c->cell_h = cs.height;
    mc.reserved = 1u;
    c->paint_ext[1] = viva_mono_cell_size(c->call, ctx, &mc, &cs);

    memset(&ta, 0, sizeof ta);
    ta.size = (uint32_t)sizeof ta;
    memset(&ti, 0, sizeof ti);
    ti.size = (uint32_t)sizeof ti;
    c->paint_ext[2] = viva_theme(c->call, ctx, &ta, &ti);
    c->theme_flags = ti.flags;
    c->theme_bg = ti.background;
    c->theme_fg = ti.foreground;
    c->theme_primary = ti.primary;
    ta.size = 4u;
    c->paint_ext[3] = viva_theme(c->call, ctx, &ta, &ti);

    memset(&clip, 0, sizeof clip);
    clip.size = (uint32_t)sizeof clip;
    clip.width = 100.0f;
    clip.height = 50.0f;
    c->paint_ext[4] = viva_paint_clip(c->call, ctx, &clip);
    c->paint_ext[5] = viva_paint_unclip(c->call, ctx, &clip);
    clip.flags = VIVA_CLIP_ROUNDED;
    clip.radius = 6.0f;
    c->paint_ext[6] = viva_paint_clip(c->call, ctx, &clip);
    c->paint_ext[7] = viva_paint_unclip(c->call, ctx, &clip);
    c->paint_ext[8] = viva_paint_unclip(c->call, ctx, &clip);
    c->paint_ext[9] = viva_paint_unclip(c->call, ctx, &clip);
    clip.radius = 99999.0f;
    c->paint_ext[10] = viva_paint_clip(c->call, ctx, &clip);

    memset(runs, 0, sizeof runs);
    runs[0].column = 0;
    runs[0].bytes = 2;
    runs[0].cells = 2;
    runs[0].flags = VIVA_TEXT_RUN_UNDERLINE;
    runs[0].weight = 0.0f;
    runs[0].color.token = VIVA_COLOR_FOREGROUND;
    runs[0].color.a = 255u;
    runs[1].column = 2;
    runs[1].bytes = 3;
    runs[1].cells = 2;
    runs[1].flags = 0u;
    runs[1].weight = 0.4f;
    runs[1].color.token = VIVA_COLOR_PRIMARY;
    runs[1].color.a = 255u;
    memset(&tr, 0, sizeof tr);
    tr.size = (uint32_t)sizeof tr;
    tr.flags = VIVA_TEXT_MONO;
    tr.mono_face = VIVA_MONO_SYSTEM;
    tr.run_count = 2u;
    tr.text = &text;
    tr.runs = runs;
    tr.identity_owner = 7u;
    tr.identity_item = 1u;
    tr.width = 4.0f * c->cell_w;
    tr.height = c->cell_h;
    tr.font_size = 14.0f;
    tr.color.token = VIVA_COLOR_FOREGROUND;
    tr.color.a = 255u;
    c->paint_ext[11] = viva_paint_text_runs(c->call, ctx, &tr);
    tr.run_count = 1u;
    tr.runs = runs;
    c->paint_ext[12] = viva_paint_text_runs(c->call, ctx, &tr);

    memset(&rf, 0, sizeof rf);
    rf.size = (uint32_t)sizeof rf;
    rf.delay_ns = 16000000LL;
    c->paint_ext[13] = viva_request_frame_in(c->call, ctx, &rf);
    rf.delay_ns = -1LL;
    c->paint_ext[14] = viva_request_frame_in(c->call, ctx, &rf);

    memset(&pl, 0, sizeof pl);
    pl.size = (uint32_t)sizeof pl;
    pl.mask = VIVA_LAYOUT_WIDTH;
    pl.width = 10.0f;
    c->paint_ext[15] = viva_layout(c->call, ctx, &pl);
    (void)i;
    return VIVA_OK;
}

static VivaStatus declare_paint_ext(Client *c, VivaCtx ctx) {
    VivaStr label = SPAN("Interact Paint");
    VivaLayoutArgs l;
    VivaDrawArgs d;
    VivaControlArgs a;
    VivaStatus st;
    uint32_t state = 0u;

    memset(&d, 0, sizeof d);
    d.size = (uint32_t)sizeof d;
    d.on_paint = on_paint;
    d.user = c;
    d.owner = c->owner;
    d.generation = c->generation;
    st = viva_draw(c->call, ctx, &d);
    if (st != VIVA_OK) {
        return st;
    }
    memset(&l, 0, sizeof l);
    l.size = (uint32_t)sizeof l;
    l.mask = VIVA_LAYOUT_WIDTH | VIVA_LAYOUT_HEIGHT;
    l.width = 240.0f;
    l.height = 80.0f;
    st = viva_layout(c->call, ctx, &l);
    if (st != VIVA_OK) {
        return st;
    }
    memset(&a, 0, sizeof a);
    a.size = (uint32_t)sizeof a;
    a.key = 21u;
    a.role = VIVA_ROLE_BUTTON;
    a.label = &label;
    a.on_key = on_key;
    a.key_user = c;
    a.on_pointer = on_pointer;
    a.pointer_user = c;
    a.on_scroll = on_scroll;
    a.scroll_user = c;
    a.owner = c->owner;
    a.generation = c->generation;
    return viva_control(c->call, ctx, &a, &state);
}

static VivaStatus VIVA_CALL client_draw(VivaCtx ctx, void *instance) {
    Client *c = (Client *)instance;
    VivaStr label_a = SPAN("Interact A");
    VivaStr label_b = SPAN("Interact B");
    VivaStatus st;

    if (c == NULL || c->call == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    if (c->scene == 1u) {
        return declare_paint_ext(c, ctx);
    }
    if ((c->probe & 1u) != 0u) {
        VivaFocusArgs sf = { (uint32_t)sizeof(VivaFocusArgs), 0u, 0u, 0u, on_focus, c, c->owner,
                             c->generation - 1u };
        VivaControlArgs sc;
        uint32_t unused = 0u;
        memset(&sc, 0, sizeof sc);
        sc.size = (uint32_t)sizeof(VivaControlArgs);
        sc.key = 99u;
        sc.role = VIVA_ROLE_BUTTON;
        sc.on_key = on_key;
        sc.key_user = c;
        sc.owner = c->owner;
        sc.generation = c->generation - 1u;
        c->stale_focus_status = viva_focus(c->call, ctx, &sf);
        c->stale_control_status = viva_control(c->call, ctx, &sc, &unused);
    }
    if (c->scene == 0u) {
        st = declare_control(c, ctx, 11u, VIVA_ROLE_BUTTON, &label_a, 0u);
        if (st != VIVA_OK) {
            return st;
        }
        st = declare_control(c, ctx, 12u, VIVA_ROLE_SLIDER, &label_b, 1u);
        if (st != VIVA_OK) {
            return st;
        }
    }
    if (c->draw_after != 0u) {
        uint32_t slot = c->draw_after - 1u;
        c->draw_after = 0u;
        if (slot < INTERACT_TOKEN_SLOTS) {
            c->last_status = viva_after(c->call, c->owner, c->generation, on_deferred, NULL, &c->tokens[slot]);
        } else {
            c->last_status = VIVA_ERR_INVALID_ARG;
        }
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
    saved_call = call;
    saved_owner = owner;
    saved_generation = generation;
    reset_stats();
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

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_interact_set_scene(void *instance, uint32_t scene) {
    Client *c = (Client *)instance;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->scene = scene;
    return VIVA_OK;
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_interact_set_key_mode(void *instance, uint32_t mode) {
    Client *c = (Client *)instance;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->key_mode = mode;
    return VIVA_OK;
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_interact_set_probe(void *instance, uint32_t probe) {
    Client *c = (Client *)instance;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->probe = probe;
    return VIVA_OK;
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_interact_set_draw_after(void *instance, uint32_t slot) {
    Client *c = (Client *)instance;
    if (c == NULL || slot >= INTERACT_TOKEN_SLOTS) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->draw_after = slot + 1u;
    return VIVA_OK;
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_interact_set_cursor(void *instance, uint32_t cursor) {
    Client *c = (Client *)instance;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->cursor = cursor;
    return VIVA_OK;
}

/* Configure one deferred-callback user slot. packed carries mode in bits
   0..7, target_slot in bits 8..15 and next_slot in bits 16..23. */
VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_interact_set_deferred_user(void *instance, uint64_t slot,
                                                                         uint64_t packed) {
    Client *c = (Client *)instance;
    if (c == NULL || slot >= INTERACT_TOKEN_SLOTS) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->deferred_mode[slot] = (uint32_t)(packed & 0xffu);
    c->deferred_target[slot] = (uint32_t)((packed >> 8) & 0xffu);
    c->deferred_next[slot] = (uint32_t)((packed >> 16) & 0xffu);
    return VIVA_OK;
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_interact_after_user(void *instance, uint64_t slot,
                                                                  uint64_t generation) {
    Client *c = (Client *)instance;
    uint64_t gen;

    if (c == NULL || slot >= INTERACT_TOKEN_SLOTS) {
        return VIVA_ERR_INVALID_ARG;
    }
    gen = generation == 0u ? c->generation : generation;
    return schedule_deferred_user(c, (uint32_t)slot, gen);
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_interact_reset_stats(void *instance) {
    (void)instance;
    reset_stats();
    return VIVA_OK;
}

VIVA_PLUGIN_EXPORT int32_t VIVA_CALL viva_interact_stat(void *instance, uint32_t which) {
    Client *c = (Client *)instance;
    switch (which) {
    case 0: return focus_gained;
    case 1: return focus_lost;
    case 2: return focus_last_key;
    case 3: return focus_owner_ok;
    case 4: return focus_generation_ok;
    case 5: return key_events;
    case 6: return key_last_code;
    case 7: return key_last_modifiers;
    case 8: return key_text_len;
    case 9: return key_first_text;
    case 10: return key_owner_ok;
    case 11: return key_generation_ok;
    case 12: return deferred_runs;
    case 13: return deferred_owner_ok;
    case 14: return deferred_generation_ok;
    case 15: return deferred_token_ok;
    case 16: return c != NULL ? (int32_t)c->stale_focus_status : -1;
    case 17: return c != NULL ? (int32_t)c->stale_control_status : -1;
    case 18: return c != NULL ? (int32_t)c->last_status : -1;
    case 19: return focus_bad;
    case 20: return deferred_released_runs;
    case 21: return deferred_order_len;
    case 22: return (int32_t)deferred_last_cancel_status;
    case 23: return (int32_t)deferred_reenter_status;
    case 24: return (int32_t)deferred_self_cancel_status;
    case 25: return deferred_bad;
    case 26: return pointer_events;
    case 27: return pointer_last_kind;
    case 28: return pointer_last_button;
    case 29: return pointer_last_modifiers;
    case 30: return pointer_last_flags;
    case 31: return pointer_last_click_count;
    case 32: return pointer_last_device;
    case 33: return pointer_last_pointer_id;
    case 34: return pointer_last_x_milli;
    case 35: return pointer_last_y_milli;
    case 36: return pointer_last_viewport_w_milli;
    case 37: return pointer_last_viewport_h_milli;
    case 38: return pointer_owner_ok;
    case 39: return pointer_generation_ok;
    case 40: return pointer_bad;
    case 41: return scroll_events;
    case 42: return scroll_last_phase;
    case 43: return scroll_last_modifiers;
    case 44: return scroll_last_flags;
    case 45: return scroll_last_delta_x_milli;
    case 46: return scroll_last_delta_y_milli;
    case 47: return scroll_last_pages_milli;
    case 48: return scroll_owner_ok;
    case 49: return scroll_generation_ok;
    case 50: return scroll_bad;
    case 51: return key_last_flags;
    case 52: return key_typed_len;
    case 53: return key_first_typed;
    default: return -1;
    }
}

VIVA_PLUGIN_EXPORT int32_t VIVA_CALL viva_interact_order_at(void *instance, uint32_t index) {
    (void)instance;
    if (index >= (uint32_t)deferred_order_len) {
        return -1;
    }
    return deferred_order[index];
}

VIVA_PLUGIN_EXPORT int32_t VIVA_CALL viva_interact_state(void *instance, uint32_t which) {
    Client *c = (Client *)instance;
    if (c == NULL || which >= 2u) {
        return -1;
    }
    return (int32_t)c->state[which];
}

VIVA_PLUGIN_EXPORT int32_t VIVA_CALL viva_interact_has_token(void *instance, uint32_t slot) {
    Client *c = (Client *)instance;
    if (c == NULL || slot >= INTERACT_TOKEN_SLOTS) {
        return 0;
    }
    return c->tokens[slot] != 0u ? 1 : 0;
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_interact_after(void *instance, uint64_t slot, uint64_t generation) {
    Client *c = (Client *)instance;
    uint64_t gen;
    uint64_t token = 0u;
    VivaStatus st;

    if (c == NULL || slot >= INTERACT_TOKEN_SLOTS) {
        return VIVA_ERR_INVALID_ARG;
    }
    gen = generation == 0u ? c->generation : generation;
    st = viva_after(c->call, c->owner, gen, on_deferred, NULL, &token);
    if (st == VIVA_OK) {
        c->tokens[slot] = token;
    }
    return st;
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_interact_cancel(void *instance, uint64_t slot, uint64_t generation) {
    Client *c = (Client *)instance;
    uint64_t gen;

    if (c == NULL || slot >= INTERACT_TOKEN_SLOTS) {
        return VIVA_ERR_INVALID_ARG;
    }
    gen = generation == 0u ? c->generation : generation;
    return viva_cancel_after(c->call, c->owner, gen, c->tokens[slot]);
}

/* Calls viva_after with the last opened slot's call/owner even after it was
   closed: the host must refuse a stale owner without calling anything. */
VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_interact_after_after_close(void *instance, uint64_t generation, uint64_t unused) {
    uint64_t gen;
    uint64_t token = 0u;
    (void)instance;
    (void)unused;
    if (saved_call == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    gen = generation == 0u ? saved_generation : generation;
    return viva_after(saved_call, saved_owner, gen, on_deferred, NULL, &token);
}

static uint32_t pack_color(VivaColor c) {
    return ((uint32_t)c.r << 24) | ((uint32_t)c.g << 16) | ((uint32_t)c.b << 8) | (uint32_t)c.a;
}

VIVA_PLUGIN_EXPORT int32_t VIVA_CALL viva_interact_paint_ext(void *instance, uint64_t which, uint64_t unused) {
    Client *c = (Client *)instance;
    (void)unused;
    if (c == NULL) {
        return -1;
    }
    if (which < 16u) {
        return (int32_t)c->paint_ext[which];
    }
    switch (which) {
    case 16: return (int32_t)c->paint_calls;
    case 17: return (int32_t)c->paint_bad;
    case 18: return (int32_t)c->paint_info_flags;
    case 19: return (int32_t)(c->cell_w * 1000.0f);
    case 20: return (int32_t)(c->cell_h * 1000.0f);
    case 21: return (int32_t)c->theme_flags;
    case 22: return (int32_t)pack_color(c->theme_bg);
    case 23: return (int32_t)pack_color(c->theme_fg);
    case 24: return (int32_t)pack_color(c->theme_primary);
    case 25: return c->paint_now_ns >= 0 ? 1 : 0;
    default: return -1;
    }
}
