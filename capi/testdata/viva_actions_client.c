/*
 * The actions acceptance client of viva.h: page shortcuts declared by a plugin,
 * and drag gestures where a plugin element is both the drag source and the drop
 * target. The host owns the payload copy; the plugin only hands borrowed bytes
 * at declaration and reads a borrowed host copy in the callbacks. Callback
 * events and their data bytes are borrowed only for the duration of the
 * callback; this client copies what it keeps before returning.
 *
 * Like the other clients it includes viva.h and nothing from Viva, links no
 * Viva code and goes through the single VivaCall entry. The exported
 * viva_actions_* functions are host test controls, not part of the ABI.
 */

#include "viva.h"

#include <stdint.h>
#include <stdlib.h>
#include <string.h>

#define SPAN(literal) { (literal), (uint32_t)(sizeof(literal) - 1), 0u }

#define FLAG_NO_SHORTCUT 1u
#define FLAG_REJECT_DROP 2u
#define FLAG_EMPTY_PAYLOAD 4u /* VivaBytes{data=NULL, len=0} */
#define FLAG_NULL_PAYLOAD 8u  /* args->data == NULL */
#define FLAG_ANY_EMPTY (FLAG_EMPTY_PAYLOAD | FLAG_NULL_PAYLOAD)

/* A payload that is deliberately not valid UTF-8 and contains a NUL byte, so
   the test proves the host copies bytes rather than a C string or text. */
static const unsigned char kPayload[] = {
    'a', 'l', 'p', 'h', 'a', 0x00u, 0xffu, 'b', 'y', 't', 'e', 's', 0x80u,
};
#define PAYLOAD_LEN ((uint32_t)sizeof kPayload)

static unsigned char g_big[70000];

/* Callback totals live outside Client so a test can prove no late callback
   reaches any plugin instance after the slots are disabled and destroyed. */
static int g_shortcut_triggers;
static int g_accept_calls;
static int g_drop_calls;
static int g_draw_calls;

typedef struct Client {
    VivaCall call;
    uint64_t owner;
    uint64_t generation;
    uint32_t scene;
    uint32_t flags;

    uint32_t shortcut_status;
    uint32_t drag_source_status;
    uint32_t drag_target_status;
    int shortcut_triggers;
    int draw_calls;
    int accept_calls;
    int drop_calls;
    int accept_rejects;
    int accept_bad;
    int drop_bad;
    int drop_mismatch;
    uint32_t last_source_id;
    uint32_t last_target_id;
    uint32_t last_len;
    unsigned char last_data[64];
    unsigned char payload_buf[32];

    VivaCtx last_ctx;
    uint32_t probe_status[32];
} Client;

static uint32_t expected_payload_len(const Client *c) {
    return (c->flags & FLAG_ANY_EMPTY) != 0u ? 0u : PAYLOAD_LEN;
}

static int32_t VIVA_CALL target_accept(uint64_t owner, uint64_t generation, const VivaDragEvent *event, void *user) {
    Client *c = (Client *)user;
    uint32_t i;
    uint32_t want_len;

    g_accept_calls++;
    if (c == NULL) {
        return 0;
    }
    c->accept_calls++;
    if (owner != c->owner || generation != c->generation) {
        c->accept_bad++;
        return 0;
    }
    want_len = expected_payload_len(c);
    if (event == NULL || event->size != (uint32_t)sizeof(VivaDragEvent) || event->source_id != 101u ||
        event->target_id != 201u || event->data.len != want_len ||
        (want_len > 0u ? event->data.data == NULL : event->data.data != NULL)) {
        c->accept_bad++;
        return 0;
    }
    for (i = 0u; i < want_len; i++) {
        if ((unsigned char)event->data.data[i] != kPayload[i]) {
            c->accept_bad++;
            return 0;
        }
    }
    if ((c->flags & FLAG_REJECT_DROP) != 0u) {
        c->accept_rejects++;
        return 0;
    }
    return 1;
}

static void VIVA_CALL target_drop(uint64_t owner, uint64_t generation, const VivaDragEvent *event, void *user) {
    Client *c = (Client *)user;
    uint32_t i;
    uint32_t want_len;

    g_drop_calls++;
    if (c == NULL) {
        return;
    }
    c->drop_calls++;
    if (owner != c->owner || generation != c->generation) {
        c->drop_bad++;
        return;
    }
    want_len = expected_payload_len(c);
    if (event == NULL || event->size != (uint32_t)sizeof(VivaDragEvent) || event->source_id != 101u ||
        event->target_id != 201u || event->data.len != want_len ||
        (want_len > 0u ? event->data.data == NULL : event->data.data != NULL)) {
        c->drop_bad++;
        return;
    }
    c->last_source_id = event->source_id;
    c->last_target_id = event->target_id;
    c->last_len = event->data.len;
    memset(c->last_data, 0, sizeof c->last_data);
    for (i = 0u; i < want_len; i++) {
        c->last_data[i] = (unsigned char)event->data.data[i];
        if (c->last_data[i] != kPayload[i]) {
            c->drop_mismatch++;
        }
    }
}

static void target_args(Client *c, VivaDragTargetArgs *a) {
    memset(a, 0, sizeof *a);
    a->size = (uint32_t)sizeof *a;
    a->id = 201u;
    a->anchor_key = 11u;
    a->owner = c->owner;
    a->generation = c->generation;
    a->on_accept = target_accept;
    a->on_drop = target_drop;
    a->user = c;
}

static VivaStatus source_args(Client *c, VivaDragSourceArgs *a, VivaBytes *bytes, uint32_t anchor_key) {
    memset(bytes, 0, sizeof *bytes);
    if ((c->flags & FLAG_ANY_EMPTY) == 0u) {
        memcpy(c->payload_buf, kPayload, PAYLOAD_LEN);
        bytes->data = (const char *)c->payload_buf;
        bytes->len = PAYLOAD_LEN;
    }
    memset(a, 0, sizeof *a);
    a->size = (uint32_t)sizeof *a;
    a->id = 101u;
    a->anchor_key = anchor_key;
    a->owner = c->owner;
    a->generation = c->generation;
    a->data = (c->flags & FLAG_NULL_PAYLOAD) != 0u ? NULL : bytes;
    return VIVA_OK;
}

static void declare_shortcut(Client *c, VivaCtx ctx) {
    VivaStr chord = SPAN("s");
    VivaShortcutArgs a;
    uint32_t triggered = 0u;
    VivaStatus st;

    c->shortcut_status = (uint32_t)VIVA_OK;
    if ((c->flags & FLAG_NO_SHORTCUT) != 0u) {
        return;
    }
    memset(&a, 0, sizeof a);
    a.size = (uint32_t)sizeof a;
    a.key = 1u;
    a.modifiers = 0u;
    a.flags = VIVA_SHORTCUT_PRIMARY;
    a.owner = c->owner;
    a.generation = c->generation;
    a.chord = &chord;
    st = viva_shortcut(c->call, ctx, &a, &triggered);
    c->shortcut_status = (uint32_t)st;
    if (st == VIVA_OK && (triggered & VIVA_SHORTCUT_TRIGGERED) != 0u) {
        c->shortcut_triggers++;
        g_shortcut_triggers++;
    }
}

static VivaStatus run_probes(Client *c, VivaCtx ctx) {
    VivaStatus st;
    uint32_t clicked = 0u;
    uint32_t triggered = 0u;
    VivaStr chord = SPAN("s");
    VivaStr bad_chord = SPAN("nope");
    VivaBytes bytes;
    VivaStatus *p = (VivaStatus *)c->probe_status;

    /* Every probe records its raw status in probe_status[which]. A declared
       Anchor button gives the drag probes a real element to name. */
    st = viva_button(c->call, ctx, 10u, "Anchor", 6u, &clicked);
    if (st != VIVA_OK) {
        return st;
    }

    /* 0: shortcut with a NULL argument struct. */
    p[0] = c->call(ctx, VIVA_OP_SHORTCUT, NULL, &triggered);
    /* 1: shortcut with a truncated argument struct. */
    {
        VivaShortcutArgs a;
        memset(&a, 0, sizeof a);
        a.size = 8u;
        a.key = 1u;
        a.owner = c->owner;
        a.generation = c->generation;
        a.chord = &chord;
        p[1] = c->call(ctx, VIVA_OP_SHORTCUT, &a, &triggered);
    }
    /* 2: shortcut with unknown flag bits. */
    {
        VivaShortcutArgs a;
        memset(&a, 0, sizeof a);
        a.size = (uint32_t)sizeof a;
        a.key = 1u;
        a.flags = 1u << 5;
        a.owner = c->owner;
        a.generation = c->generation;
        a.chord = &chord;
        p[2] = viva_shortcut(c->call, ctx, &a, &triggered);
    }
    /* 3: shortcut with unknown modifier bits. */
    {
        VivaShortcutArgs a;
        memset(&a, 0, sizeof a);
        a.size = (uint32_t)sizeof a;
        a.key = 1u;
        a.modifiers = 1u << 7;
        a.owner = c->owner;
        a.generation = c->generation;
        a.chord = &chord;
        p[3] = viva_shortcut(c->call, ctx, &a, &triggered);
    }
    /* 4: shortcut with a chord name keymap.Parse does not know. */
    {
        VivaShortcutArgs a;
        memset(&a, 0, sizeof a);
        a.size = (uint32_t)sizeof a;
        a.key = 1u;
        a.owner = c->owner;
        a.generation = c->generation;
        a.chord = &bad_chord;
        p[4] = viva_shortcut(c->call, ctx, &a, &triggered);
    }
    /* 5: shortcut with a NULL out pointer. */
    {
        VivaShortcutArgs a;
        memset(&a, 0, sizeof a);
        a.size = (uint32_t)sizeof a;
        a.key = 1u;
        a.owner = c->owner;
        a.generation = c->generation;
        a.chord = &chord;
        p[5] = c->call(ctx, VIVA_OP_SHORTCUT, &a, NULL);
    }
    /* 6: shortcut with a NULL chord span. */
    {
        VivaShortcutArgs a;
        memset(&a, 0, sizeof a);
        a.size = (uint32_t)sizeof a;
        a.key = 1u;
        a.owner = c->owner;
        a.generation = c->generation;
        a.chord = NULL;
        p[6] = viva_shortcut(c->call, ctx, &a, &triggered);
    }
    /* 7: shortcut with the previous lifecycle generation. */
    {
        VivaShortcutArgs a;
        memset(&a, 0, sizeof a);
        a.size = (uint32_t)sizeof a;
        a.key = 1u;
        a.owner = c->owner;
        a.generation = c->generation - 1u;
        a.chord = &chord;
        p[7] = viva_shortcut(c->call, ctx, &a, &triggered);
    }
    /* 8: shortcut with an oversized argument size. */
    {
        VivaShortcutArgs a;
        memset(&a, 0, sizeof a);
        a.size = 5000u;
        a.key = 1u;
        a.owner = c->owner;
        a.generation = c->generation;
        a.chord = &chord;
        p[8] = c->call(ctx, VIVA_OP_SHORTCUT, &a, &triggered);
    }
    /* 9: drag source with id 0. */
    {
        VivaDragSourceArgs a;
        source_args(c, &a, &bytes, 10u);
        a.id = 0u;
        p[9] = viva_drag_source(c->call, ctx, &a);
        memset(c->payload_buf, 0, sizeof c->payload_buf);
    }
    /* 10: drag source anchored to an element that was not declared. */
    {
        VivaDragSourceArgs a;
        source_args(c, &a, &bytes, 999u);
        p[10] = viva_drag_source(c->call, ctx, &a);
        memset(c->payload_buf, 0, sizeof c->payload_buf);
    }
    /* 11: drag source with a truncated argument struct. */
    {
        VivaDragSourceArgs a;
        memset(&a, 0, sizeof a);
        a.size = 8u;
        a.id = 101u;
        a.anchor_key = 10u;
        a.owner = c->owner;
        a.generation = c->generation;
        p[11] = c->call(ctx, VIVA_OP_DRAG_SOURCE, &a, NULL);
    }
    /* 12: drag source with unknown flags. */
    {
        VivaDragSourceArgs a;
        source_args(c, &a, &bytes, 10u);
        a.flags = 1u;
        p[12] = viva_drag_source(c->call, ctx, &a);
        memset(c->payload_buf, 0, sizeof c->payload_buf);
    }
    /* 13: drag source with nonzero VivaBytes reserved. */
    {
        VivaDragSourceArgs a;
        source_args(c, &a, &bytes, 10u);
        bytes.reserved = 1u;
        p[13] = viva_drag_source(c->call, ctx, &a);
        memset(c->payload_buf, 0, sizeof c->payload_buf);
    }
    /* 14: drag source payload over the per-call byte budget. */
    {
        VivaBytes big;
        VivaDragSourceArgs a;
        memset(&big, 0, sizeof big);
        big.data = (const char *)g_big;
        big.len = (uint32_t)sizeof g_big;
        memset(&a, 0, sizeof a);
        a.size = (uint32_t)sizeof a;
        a.id = 101u;
        a.anchor_key = 10u;
        a.owner = c->owner;
        a.generation = c->generation;
        a.data = &big;
        p[14] = viva_drag_source(c->call, ctx, &a);
    }
    /* 15: drag source with the previous lifecycle generation. */
    {
        VivaDragSourceArgs a;
        source_args(c, &a, &bytes, 10u);
        a.generation = c->generation - 1u;
        p[15] = viva_drag_source(c->call, ctx, &a);
        memset(c->payload_buf, 0, sizeof c->payload_buf);
    }
    /* 16: drag source with an oversized argument size. */
    {
        VivaDragSourceArgs a;
        memset(&a, 0, sizeof a);
        a.size = 5000u;
        a.id = 101u;
        a.anchor_key = 10u;
        a.owner = c->owner;
        a.generation = c->generation;
        p[16] = c->call(ctx, VIVA_OP_DRAG_SOURCE, &a, NULL);
    }
    /* 17: drop target with id 0. */
    {
        VivaDragTargetArgs a;
        target_args(c, &a);
        a.id = 0u;
        p[17] = viva_drag_target(c->call, ctx, &a);
    }
    /* 18: drop target with a NULL on_drop callback. */
    {
        VivaDragTargetArgs a;
        target_args(c, &a);
        a.on_drop = NULL;
        p[18] = viva_drag_target(c->call, ctx, &a);
    }
    /* 19: drop target anchored to an element that was not declared. */
    {
        VivaDragTargetArgs a;
        target_args(c, &a);
        a.anchor_key = 999u;
        p[19] = viva_drag_target(c->call, ctx, &a);
    }
    /* 20: drop target with a truncated argument struct. */
    {
        VivaDragTargetArgs a;
        memset(&a, 0, sizeof a);
        a.size = 8u;
        a.id = 201u;
        a.anchor_key = 10u;
        a.owner = c->owner;
        a.generation = c->generation;
        p[20] = c->call(ctx, VIVA_OP_DROP_TARGET, &a, NULL);
    }
    /* 21: drop target with unknown flags. */
    {
        VivaDragTargetArgs a;
        target_args(c, &a);
        a.flags = 1u;
        p[21] = viva_drag_target(c->call, ctx, &a);
    }
    /* 22: drop target with the previous lifecycle generation. */
    {
        VivaDragTargetArgs a;
        target_args(c, &a);
        a.generation = c->generation - 1u;
        p[22] = viva_drag_target(c->call, ctx, &a);
    }
    /* 23: drop target with an oversized argument size. */
    {
        VivaDragTargetArgs a;
        target_args(c, &a);
        a.size = 5000u;
        p[23] = c->call(ctx, VIVA_OP_DROP_TARGET, &a, NULL);
    }
    /* 24: a valid non-primary shortcut is accepted. */
    {
        VivaShortcutArgs a;
        memset(&a, 0, sizeof a);
        a.size = (uint32_t)sizeof a;
        a.key = 50u;
        a.owner = c->owner;
        a.generation = c->generation;
        a.chord = &chord;
        p[24] = viva_shortcut(c->call, ctx, &a, &triggered);
    }
    /* 25: the same chord in the same paint under a different key conflicts. */
    {
        VivaShortcutArgs a;
        memset(&a, 0, sizeof a);
        a.size = (uint32_t)sizeof a;
        a.key = 51u;
        a.owner = c->owner;
        a.generation = c->generation;
        a.chord = &chord;
        p[25] = viva_shortcut(c->call, ctx, &a, &triggered);
    }
    /* 26: a payload span with len>0 but a NULL data pointer. */
    {
        VivaBytes empty;
        VivaDragSourceArgs a;
        memset(&empty, 0, sizeof empty);
        empty.data = NULL;
        empty.len = 4u;
        memset(&a, 0, sizeof a);
        a.size = (uint32_t)sizeof a;
        a.id = 101u;
        a.anchor_key = 10u;
        a.owner = c->owner;
        a.generation = c->generation;
        a.data = &empty;
        p[26] = viva_drag_source(c->call, ctx, &a);
    }
    return VIVA_OK;
}

static VivaStatus VIVA_CALL root_children(VivaCtx ctx, void *user) {
    Client *c = (Client *)user;
    VivaStatus st;
    uint32_t clicked = 0u;
    VivaDragSourceArgs sa;
    VivaBytes bytes;
    VivaDragTargetArgs ta;

    if (c->scene == 1u) {
        return run_probes(c, ctx);
    }

    declare_shortcut(c, ctx);

    st = viva_button(c->call, ctx, 10u, "Drag source", 11u, &clicked);
    if (st != VIVA_OK) {
        return st;
    }
    st = viva_button(c->call, ctx, 11u, "Drop target", 11u, &clicked);
    if (st != VIVA_OK) {
        return st;
    }

    source_args(c, &sa, &bytes, 10u);
    c->drag_source_status = (uint32_t)viva_drag_source(c->call, ctx, &sa);
    /* The plugin reuses its buffer at once: the host must have copied it. */
    memset(c->payload_buf, 0, sizeof c->payload_buf);

    target_args(c, &ta);
    c->drag_target_status = (uint32_t)viva_drag_target(c->call, ctx, &ta);
    return VIVA_OK;
}

static VivaStatus VIVA_CALL client_draw(VivaCtx ctx, void *instance) {
    Client *c = (Client *)instance;
    if (c == NULL || c->call == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->last_ctx = ctx;
    c->draw_calls++;
    g_draw_calls++;
    return viva_column(c->call, ctx, 1u, 1.0f, 8.0f, root_children, c);
}

static VivaStatus VIVA_CALL client_stop(void *instance) {
    if (instance == NULL) {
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

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_actions_set_scene(void *instance, uint32_t scene, uint32_t flags) {
    Client *c = (Client *)instance;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->scene = scene;
    c->flags = flags;
    return VIVA_OK;
}

VIVA_PLUGIN_EXPORT int32_t VIVA_CALL viva_actions_stat(void *instance, uint32_t which) {
    Client *c = (Client *)instance;
    if (c == NULL) {
        return -1;
    }
    switch (which) {
    case 0: return (int32_t)c->shortcut_status;
    case 1: return c->shortcut_triggers;
    case 2: return c->accept_calls;
    case 3: return c->drop_calls;
    case 4: return (int32_t)c->last_source_id;
    case 5: return (int32_t)c->last_target_id;
    case 6: return (int32_t)c->last_len;
    case 7: return c->accept_rejects;
    case 8: return (int32_t)c->drag_source_status;
    case 9: return (int32_t)c->drag_target_status;
    case 10: return c->draw_calls;
    case 11: return c->accept_bad;
    case 12: return c->drop_bad;
    case 13: return c->drop_mismatch;
    default: return -1;
    }
}

VIVA_PLUGIN_EXPORT int32_t VIVA_CALL viva_actions_global(void *instance, uint32_t which, uint64_t unused) {
    (void)instance;
    (void)unused;
    switch (which) {
    case 0: return g_shortcut_triggers;
    case 1: return g_accept_calls;
    case 2: return g_drop_calls;
    case 3: return g_draw_calls;
    default: return -1;
    }
}

VIVA_PLUGIN_EXPORT int32_t VIVA_CALL viva_actions_probe_status(void *instance, uint32_t which) {
    Client *c = (Client *)instance;
    if (c == NULL || which >= 32u) {
        return -1;
    }
    return (int32_t)c->probe_status[which];
}

VIVA_PLUGIN_EXPORT int32_t VIVA_CALL viva_actions_last_byte(void *instance, uint32_t index) {
    Client *c = (Client *)instance;
    if (c == NULL || index >= c->last_len || index >= (uint32_t)sizeof c->last_data) {
        return -1;
    }
    return (int32_t)c->last_data[index];
}

/* Replays a shortcut or drag call with the ctx of the last draw after the host
   has invalidated it; the host must refuse it with STALE_CTX. */
VIVA_PLUGIN_EXPORT int32_t VIVA_CALL viva_actions_replay(void *instance, uint32_t which) {
    Client *c = (Client *)instance;
    VivaCtx ctx;
    VivaStr chord = SPAN("s");
    uint32_t triggered = 0u;

    if (c == NULL || c->last_ctx == (VivaCtx)0) {
        return -1;
    }
    ctx = c->last_ctx;
    switch (which) {
    case 0: {
        VivaShortcutArgs a;
        memset(&a, 0, sizeof a);
        a.size = (uint32_t)sizeof a;
        a.key = 1u;
        a.flags = VIVA_SHORTCUT_PRIMARY;
        a.owner = c->owner;
        a.generation = c->generation;
        a.chord = &chord;
        return (int32_t)viva_shortcut(c->call, ctx, &a, &triggered);
    }
    case 1: {
        VivaDragSourceArgs a;
        VivaBytes bytes;
        memset(&bytes, 0, sizeof bytes);
        memset(&a, 0, sizeof a);
        a.size = (uint32_t)sizeof a;
        a.id = 101u;
        a.anchor_key = 10u;
        a.owner = c->owner;
        a.generation = c->generation;
        a.data = &bytes;
        return (int32_t)viva_drag_source(c->call, ctx, &a);
    }
    case 2: {
        VivaDragTargetArgs a;
        memset(&a, 0, sizeof a);
        a.size = (uint32_t)sizeof a;
        a.id = 201u;
        a.anchor_key = 11u;
        a.owner = c->owner;
        a.generation = c->generation;
        a.on_drop = target_drop;
        a.user = c;
        return (int32_t)viva_drag_target(c->call, ctx, &a);
    }
    default:
        return -1;
    }
}
