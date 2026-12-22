/*
 * The identity acceptance client of viva.h: VIVA_OP_KEY string keys on Flow,
 * Stack and ButtonVariant, keyless elements dropping a pending key and
 * rejecting a pending focus, and Flow, Stack and ButtonVariant taking focus.
 *
 * Like viva_client.c it includes viva.h and nothing from Viva, links no Viva
 * code and goes through the single VivaCall entry. The exported
 * viva_identity_* functions are host test controls, not part of the ABI.
 */

#include "viva.h"

#include <stdint.h>
#include <stdlib.h>
#include <string.h>

#define ID_MAX_STATUS 96
#define ID_FOCUS_TAGS 4

#define STR(literal) ((VivaStr){(literal), (uint32_t)(sizeof(literal) - 1), 0u})

typedef struct Client {
    VivaCall call;
    uint64_t owner;
    uint64_t generation;

    uint32_t scene;
    uint32_t phase;

    uint32_t status_count;
    VivaStatus status[ID_MAX_STATUS];

    uint64_t image_handle;
    uint32_t image_handle_set;
} Client;

static VivaCall saved_call;
static uint64_t saved_owner;
static uint64_t saved_generation;

static int focus_tag_store[ID_FOCUS_TAGS];
static int focus_gained[ID_FOCUS_TAGS];
static int focus_lost[ID_FOCUS_TAGS];
static int focus_key[ID_FOCUS_TAGS];
static int focus_owner_ok = 1;
static int focus_generation_ok = 1;
static int focus_bad = 0;
static int focus_total = 0;

/* A valid 1x1 RGBA PNG, registered once for the Image keyless scene. */
static const unsigned char TINY_PNG[] = {
    0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x00, 0x00, 0x0d,
    0x49, 0x48, 0x44, 0x52, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
    0x08, 0x06, 0x00, 0x00, 0x00, 0x1f, 0x15, 0xc4, 0x89, 0x00, 0x00, 0x00,
    0x0d, 0x49, 0x44, 0x41, 0x54, 0x78, 0xda, 0x63, 0x64, 0x60, 0xf8, 0x5f,
    0x0f, 0x00, 0x02, 0x87, 0x01, 0x80, 0xeb, 0x47, 0xba, 0x92, 0x00, 0x00,
    0x00, 0x00, 0x49, 0x45, 0x4e, 0x44, 0xae, 0x42, 0x60, 0x82,
};

static void reset_stats(void) {
    int i;
    for (i = 0; i < ID_FOCUS_TAGS; i++) {
        focus_gained[i] = 0;
        focus_lost[i] = 0;
        focus_key[i] = 0;
    }
    focus_owner_ok = 1;
    focus_generation_ok = 1;
    focus_bad = 0;
    focus_total = 0;
}

static int focus_tag(void *user) {
    int i;
    for (i = 0; i < ID_FOCUS_TAGS; i++) {
        if (user == (void *)&focus_tag_store[i]) {
            return i;
        }
    }
    return -1;
}

static void VIVA_CALL on_focus(uint64_t owner, uint64_t generation, const VivaFocusEvent *event, void *user) {
    int tag = focus_tag(user);
    focus_total++;
    if (event == NULL || event->size != sizeof(VivaFocusEvent) || tag < 0) {
        focus_bad = 1;
        return;
    }
    if (owner != saved_owner) {
        focus_owner_ok = 0;
    }
    if (generation != saved_generation) {
        focus_generation_ok = 0;
    }
    focus_key[tag] = (int)event->key;
    if (event->focused != 0) {
        focus_gained[tag]++;
    } else {
        focus_lost[tag]++;
    }
}

static VivaStatus rec(Client *c, VivaStatus st) {
    if (c->status_count < ID_MAX_STATUS) {
        c->status[c->status_count] = st;
    }
    c->status_count++;
    return st;
}

static VivaFocusArgs focus_args(Client *c, uint32_t mask, uint32_t tag) {
    VivaFocusArgs f;
    memset(&f, 0, sizeof f);
    f.size = (uint32_t)sizeof(VivaFocusArgs);
    f.mask = mask;
    f.on_focus = on_focus;
    f.user = (tag < ID_FOCUS_TAGS) ? (void *)&focus_tag_store[tag] : NULL;
    f.owner = c->owner;
    f.generation = c->generation;
    return f;
}

static VivaStatus set_size(Client *c, VivaCtx ctx, float width, float height) {
    VivaLayoutArgs l;
    memset(&l, 0, sizeof l);
    l.size = (uint32_t)sizeof(VivaLayoutArgs);
    l.mask = VIVA_LAYOUT_WIDTH | VIVA_LAYOUT_HEIGHT;
    l.width = width;
    l.height = height;
    return viva_layout(c->call, ctx, &l);
}

static VivaStatus set_key(Client *c, VivaCtx ctx, const char *key) {
    return viva_key(c->call, ctx, key, (uint32_t)strlen(key));
}

static VivaStatus declare_button(Client *c, VivaCtx ctx, uint32_t key, VivaStr label) {
    uint32_t clicked = 0u;
    VivaStatus st = set_size(c, ctx, 180.0f, 26.0f);
    if (st != VIVA_OK) {
        return st;
    }
    return viva_button_variant(c->call, ctx, key, VIVA_BUTTON_DEFAULT, label.data, label.len, &clicked);
}

static VivaStatus declare_text(Client *c, VivaCtx ctx, VivaStr text) {
    return viva_text(c->call, ctx, 0u, text.data, text.len);
}

/* ---- scene 0: string keys on Flow, Stack and ButtonVariant -------------- */

static VivaStatus VIVA_CALL flow_children(VivaCtx ctx, void *user) {
    Client *c = (Client *)user;
    VivaStatus st = declare_text(c, ctx, STR("Flow text"));
    if (st != VIVA_OK) {
        return st;
    }
    return declare_button(c, ctx, 40u, STR("Flow inner"));
}

static VivaStatus VIVA_CALL stack_children(VivaCtx ctx, void *user) {
    Client *c = (Client *)user;
    VivaStatus st = declare_text(c, ctx, STR("Stack text"));
    if (st != VIVA_OK) {
        return st;
    }
    return declare_button(c, ctx, 41u, STR("Stack inner"));
}

static VivaStatus declare_keyed_flow(Client *c, VivaCtx ctx, uint32_t number, const char *key) {
    VivaStatus st = set_key(c, ctx, key);
    if (st != VIVA_OK) {
        return st;
    }
    st = set_size(c, ctx, 260.0f, 70.0f);
    if (st != VIVA_OK) {
        return st;
    }
    return viva_flow(c->call, ctx, number, 0.0f, 4.0f, flow_children, c);
}

static VivaStatus declare_keyed_stack(Client *c, VivaCtx ctx, uint32_t number, const char *key) {
    VivaStatus st = set_key(c, ctx, key);
    if (st != VIVA_OK) {
        return st;
    }
    st = set_size(c, ctx, 260.0f, 70.0f);
    if (st != VIVA_OK) {
        return st;
    }
    return viva_stack(c->call, ctx, number, 0.0f, 4.0f, stack_children, c);
}

static VivaStatus declare_keyed_button(Client *c, VivaCtx ctx, uint32_t number, const char *key, VivaStr label) {
    VivaStatus st = set_key(c, ctx, key);
    if (st != VIVA_OK) {
        return st;
    }
    return declare_button(c, ctx, number, label);
}

static VivaStatus scene_keyed(Client *c, VivaCtx ctx) {
    const char *flow_key = c->phase == 3u ? "flow-key-alt" : "flow-key";
    const char *stack_key = c->phase == 3u ? "stack-key-alt" : "stack-key";
    const char *button_key = c->phase == 3u ? "button-key-alt" : "button-key";
    uint32_t flow_number = c->phase == 2u ? 110u : 10u;
    uint32_t stack_number = c->phase == 2u ? 111u : 11u;
    uint32_t button_number = c->phase == 2u ? 130u : 30u;
    VivaStatus st;

    if (c->phase == 1u) {
        st = declare_keyed_button(c, ctx, button_number, button_key, STR("Identity button"));
        if (st != VIVA_OK) {
            return st;
        }
        st = declare_keyed_stack(c, ctx, stack_number, stack_key);
        if (st != VIVA_OK) {
            return st;
        }
        return declare_keyed_flow(c, ctx, flow_number, flow_key);
    }
    st = declare_keyed_flow(c, ctx, flow_number, flow_key);
    if (st != VIVA_OK) {
        return st;
    }
    st = declare_keyed_stack(c, ctx, stack_number, stack_key);
    if (st != VIVA_OK) {
        return st;
    }
    return declare_keyed_button(c, ctx, button_number, button_key, STR("Identity button"));
}

/* ---- keyless elements --------------------------------------------------- */

static VivaStatus ensure_image(Client *c, VivaCtx ctx) {
    VivaImageRegisterArgs reg;
    VivaStr bytes;
    VivaStatus st;
    if (c->image_handle_set != 0u) {
        return VIVA_OK;
    }
    memset(&reg, 0, sizeof reg);
    reg.size = (uint32_t)sizeof(VivaImageRegisterArgs);
    reg.kind = VIVA_IMAGE_BYTES;
    bytes = (VivaStr){(const char *)TINY_PNG, (uint32_t)sizeof(TINY_PNG), 0u};
    reg.data = &bytes;
    st = viva_image_register(c->call, ctx, &reg, &c->image_handle);
    if (st != VIVA_OK) {
        return st;
    }
    c->image_handle_set = 1u;
    return VIVA_OK;
}

/* declare_keyless declares one of Text, Paragraph, Icon, Image, Spacer,
   Divider or Slot in that order. */
static VivaStatus declare_keyless(Client *c, VivaCtx ctx, uint32_t which) {
    switch (which) {
    case 0u:
        return viva_text(c->call, ctx, 0u, "Keyless text", 12u);
    case 1u: {
        VivaParagraphArgs a;
        VivaStr text = STR("Keyless paragraph");
        memset(&a, 0, sizeof a);
        a.size = (uint32_t)sizeof(VivaParagraphArgs);
        a.mask = 0u;
        a.text = &text;
        return viva_paragraph(c->call, ctx, &a);
    }
    case 2u: {
        VivaIconArgs a;
        VivaPathCommand cmds[2];
        memset(&a, 0, sizeof a);
        memset(cmds, 0, sizeof cmds);
        cmds[0].kind = VIVA_PATH_MOVE;
        cmds[0].x = 4.0f;
        cmds[0].y = 12.0f;
        cmds[1].kind = VIVA_PATH_LINE;
        cmds[1].x = 20.0f;
        cmds[1].y = 12.0f;
        a.size = (uint32_t)sizeof(VivaIconArgs);
        a.view_box = 24.0f;
        a.stroke = 2.0f;
        a.command_count = 2u;
        a.commands = cmds;
        return viva_icon(c->call, ctx, &a);
    }
    case 3u: {
        VivaStatus st = ensure_image(c, ctx);
        if (st != VIVA_OK) {
            return st;
        }
        return viva_image(c->call, ctx, c->image_handle);
    }
    case 4u:
        return viva_spacer(c->call, ctx);
    case 5u:
        return viva_divider(c->call, ctx);
    default:
        return viva_slot(c->call, ctx);
    }
}

static VivaStatus scene_keyless_keys(Client *c, VivaCtx ctx) {
    static const char *const keys[7] = {"k-text", "k-paragraph", "k-icon", "k-image", "k-spacer", "k-divider", "k-slot"};
    uint32_t i;
    VivaStatus st;

    for (i = 0u; i < 7u; i++) {
        st = set_key(c, ctx, keys[i]);
        rec(c, st);
        if (st != VIVA_OK) {
            return st;
        }
        st = declare_keyless(c, ctx, i);
        rec(c, st);
        if (st != VIVA_OK) {
            return st;
        }
    }
    st = set_key(c, ctx, "tail");
    rec(c, st);
    if (st != VIVA_OK) {
        return st;
    }
    st = declare_button(c, ctx, 77u, STR("Tail button"));
    rec(c, st);
    return st;
}

static VivaStatus scene_keyless_focus(Client *c, VivaCtx ctx) {
    uint32_t pass;
    uint32_t i;

    for (pass = 0u; pass < 2u; pass++) {
        for (i = 0u; i < 7u; i++) {
            VivaFocusArgs f = focus_args(c, VIVA_FOCUS_AUTO, 1u);
            VivaStatus st = viva_focus(c->call, ctx, &f);
            rec(c, st);
            if (pass == 1u) {
                st = set_key(c, ctx, "kf-key");
                rec(c, st);
            }
            st = declare_keyless(c, ctx, i);
            rec(c, st);
        }
    }
    {
        VivaFocusArgs f = focus_args(c, VIVA_FOCUS_AUTO, 2u);
        VivaStatus st = viva_focus(c->call, ctx, &f);
        rec(c, st);
        st = set_key(c, ctx, "focus-sink");
        rec(c, st);
        st = declare_button(c, ctx, 91u, STR("Focus sink"));
        rec(c, st);
    }
    return VIVA_OK;
}

/* ---- focus on Flow, Stack and ButtonVariant ----------------------------- */

static VivaStatus VIVA_CALL flow_focus_children(VivaCtx ctx, void *user) {
    Client *c = (Client *)user;
    VivaStatus st = declare_text(c, ctx, STR("Flow focus text"));
    if (st != VIVA_OK) {
        return st;
    }
    return declare_button(c, ctx, 50u, STR("Flow focus child"));
}

static VivaStatus VIVA_CALL stack_focus_children(VivaCtx ctx, void *user) {
    Client *c = (Client *)user;
    VivaStatus st = declare_text(c, ctx, STR("Stack focus text"));
    if (st != VIVA_OK) {
        return st;
    }
    return declare_button(c, ctx, 52u, STR("Stack focus child"));
}

static VivaStatus declare_mover(Client *c, VivaCtx ctx) {
    VivaFocusArgs mv = focus_args(c, VIVA_FOCUS_REQUEST, 1u);
    VivaStatus st = viva_focus(c->call, ctx, &mv);
    rec(c, st);
    if (st != VIVA_OK) {
        return st;
    }
    st = declare_button(c, ctx, 51u, STR("Mover button"));
    rec(c, st);
    return st;
}

static VivaStatus scene_focus_flow(Client *c, VivaCtx ctx) {
    VivaFocusArgs f = focus_args(c, VIVA_FOCUS_AUTO, 0u);
    VivaStatus st = viva_focus(c->call, ctx, &f);
    rec(c, st);
    if (st != VIVA_OK) {
        return st;
    }
    st = set_key(c, ctx, "focus-flow");
    rec(c, st);
    if (st != VIVA_OK) {
        return st;
    }
    st = set_size(c, ctx, 260.0f, 80.0f);
    if (st != VIVA_OK) {
        return st;
    }
    st = viva_flow(c->call, ctx, 21u, 0.0f, 4.0f, flow_focus_children, c);
    rec(c, st);
    if (st != VIVA_OK) {
        return st;
    }
    if (c->phase == 1u) {
        return declare_mover(c, ctx);
    }
    return VIVA_OK;
}

static VivaStatus scene_focus_stack(Client *c, VivaCtx ctx) {
    VivaFocusArgs f = focus_args(c, VIVA_FOCUS_AUTO, 0u);
    VivaStatus st = viva_focus(c->call, ctx, &f);
    rec(c, st);
    if (st != VIVA_OK) {
        return st;
    }
    st = set_key(c, ctx, "focus-stack");
    rec(c, st);
    if (st != VIVA_OK) {
        return st;
    }
    st = set_size(c, ctx, 260.0f, 80.0f);
    if (st != VIVA_OK) {
        return st;
    }
    st = viva_stack(c->call, ctx, 22u, 0.0f, 4.0f, stack_focus_children, c);
    rec(c, st);
    if (st != VIVA_OK) {
        return st;
    }
    if (c->phase == 1u) {
        return declare_mover(c, ctx);
    }
    return VIVA_OK;
}

static VivaStatus scene_focus_button(Client *c, VivaCtx ctx) {
    VivaFocusArgs f = focus_args(c, VIVA_FOCUS_AUTO, 0u);
    VivaStatus st = viva_focus(c->call, ctx, &f);
    rec(c, st);
    if (st != VIVA_OK) {
        return st;
    }
    st = set_key(c, ctx, "focus-button");
    rec(c, st);
    if (st != VIVA_OK) {
        return st;
    }
    st = declare_button(c, ctx, 23u, STR("Focus button"));
    rec(c, st);
    if (st != VIVA_OK) {
        return st;
    }
    if (c->phase == 1u) {
        return declare_mover(c, ctx);
    }
    return VIVA_OK;
}

/* ---- plugin table and draw ---------------------------------------------- */

static VivaStatus VIVA_CALL client_draw(VivaCtx ctx, void *instance) {
    Client *c = (Client *)instance;

    if (c == NULL || c->call == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->status_count = 0u;
    switch (c->scene) {
    case 0u:
        return scene_keyed(c, ctx);
    case 10u:
        return scene_keyless_keys(c, ctx);
    case 11u:
        return scene_keyless_focus(c, ctx);
    case 20u:
        return scene_focus_flow(c, ctx);
    case 21u:
        return scene_focus_stack(c, ctx);
    case 22u:
        return scene_focus_button(c, ctx);
    default:
        return VIVA_OK;
    }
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

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_identity_set_scene(void *instance, uint32_t scene) {
    Client *c = (Client *)instance;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->scene = scene;
    return VIVA_OK;
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_identity_set_phase(void *instance, uint32_t phase) {
    Client *c = (Client *)instance;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->phase = phase;
    return VIVA_OK;
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_identity_reset_stats(void *instance) {
    (void)instance;
    reset_stats();
    return VIVA_OK;
}

VIVA_PLUGIN_EXPORT int32_t VIVA_CALL viva_identity_status_count(void *instance) {
    Client *c = (Client *)instance;
    if (c == NULL) {
        return -1;
    }
    return (int32_t)(c->status_count < ID_MAX_STATUS ? c->status_count : ID_MAX_STATUS);
}

VIVA_PLUGIN_EXPORT int32_t VIVA_CALL viva_identity_status(void *instance, uint32_t index) {
    Client *c = (Client *)instance;
    if (c == NULL || index >= c->status_count || index >= ID_MAX_STATUS) {
        return -1;
    }
    return (int32_t)c->status[index];
}

VIVA_PLUGIN_EXPORT int32_t VIVA_CALL viva_identity_stat(void *instance, uint32_t which) {
    (void)instance;
    if (which == 0u) {
        return focus_total;
    }
    if (which <= 12u) {
        uint32_t rest = which - 1u;
        uint32_t tag = rest / 3u;
        switch (rest % 3u) {
        case 0u:
            return focus_gained[tag];
        case 1u:
            return focus_lost[tag];
        default:
            return focus_key[tag];
        }
    }
    switch (which) {
    case 13u:
        return focus_owner_ok;
    case 14u:
        return focus_generation_ok;
    case 15u:
        return focus_bad;
    default:
        return -1;
    }
}
