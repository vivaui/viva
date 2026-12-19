/*
 * The animation-scheduling acceptance client of viva.h:
 * VIVA_OP_ANIMATE registers a frame callback (next painted frame) or a
 * duration-based animation driven by the host's frame loop. The callback
 * receives the owner, generation, elapsed time, duration and the borrowed
 * user pointer; it is never called while the slot is hidden, culled, disabled
 * or the window is inactive.
 *
 * Like the other clients it includes viva.h and nothing from Viva, links no
 * Viva code and goes through the single VivaCall entry. The exported
 * viva_anim_* functions are host test controls, not part of the ABI.
 */

#include "viva.h"

#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#define ANIM_MAX_ELAPSED 128
#define ANIM_MAGIC 0x414e494du /* "ANIM" */

typedef struct Client {
    uint32_t magic;
    VivaCall call;
    uint64_t owner;
    uint64_t generation;
    VivaCtx last_ctx;

    /* Animation declaration configured by the host before the draw. */
    uint32_t enabled;
    uint32_t mode;
    uint32_t key;
    uint32_t probe;
    uint32_t bulk_first;
    uint32_t bulk_count;
    uint32_t bulk_skip;
    uint64_t version;
    uint64_t duration_ns;

    /* Plugin state and callback observations. */
    int32_t draw_calls;
    int32_t animate_calls;
    int32_t callbacks;
    int32_t tick;
    int32_t bad_identity;
    int32_t bad_duration;
    int32_t bad_elapsed;
    int32_t elapsed_log_count;
    uint64_t last_elapsed_ns;
    uint64_t last_duration_ns;
    uint64_t elapsed_log[ANIM_MAX_ELAPSED];

    VivaStatus last_animate_status;
    VivaStatus last_draw_status;

    VivaStatus probe_nil;
    VivaStatus probe_truncated;
    VivaStatus probe_oversized;
    VivaStatus probe_reserved;
    VivaStatus probe_null_callback;
    VivaStatus probe_bad_mode;
    VivaStatus probe_zero_duration;
    VivaStatus probe_huge_duration;
    VivaStatus stale_status;
    int32_t bulk_ok;
    int32_t bulk_limit;
    int32_t bulk_other;
} Client;

/* An animation callback's user pointer is borrowed for the animation's
   lifetime. It stays valid here until the host drops the callback on finish,
   prune or disable, before the plugin is destroyed. */
static void VIVA_CALL on_animation(uint64_t owner, uint64_t generation,
                                   uint64_t elapsed_ns, uint64_t duration_ns,
                                   void *user) {
    Client *c = (Client *)user;
    if (c == NULL || c->magic != ANIM_MAGIC) {
        return;
    }
    if (owner != c->owner || generation != c->generation) {
        c->bad_identity++;
    }
    c->callbacks++;
    c->tick++;
    if (c->mode == VIVA_ANIMATE_DURATION) {
        if (duration_ns != c->duration_ns) {
            c->bad_duration++;
        }
        if (elapsed_ns > duration_ns) {
            c->bad_elapsed++;
        }
        if (c->callbacks > 1 && elapsed_ns < c->last_elapsed_ns) {
            c->bad_elapsed++;
        }
    } else {
        if (duration_ns != 0u) {
            c->bad_duration++;
        }
        if (elapsed_ns != 0u) {
            c->bad_elapsed++;
        }
    }
    c->last_elapsed_ns = elapsed_ns;
    c->last_duration_ns = duration_ns;
    if (c->elapsed_log_count < ANIM_MAX_ELAPSED) {
        c->elapsed_log[c->elapsed_log_count++] = elapsed_ns;
    }
}

static VivaStatus declare_tick(Client *c, VivaCtx ctx) {
    char buf[48];
    int n = snprintf(buf, sizeof buf, "Tick %d", c->tick);
    if (n <= 0 || (size_t)n >= sizeof buf) {
        return VIVA_ERR_INTERNAL;
    }
    return viva_text(c->call, ctx, 0u, buf, (uint32_t)n);
}

static VivaStatus VIVA_CALL root_children(VivaCtx ctx, void *user) {
    Client *c = (Client *)user;
    VivaStatus st;
    uint32_t clicked = 0u;
    VivaFocusArgs focus;

    if (c == NULL || c->magic != ANIM_MAGIC) {
        return VIVA_ERR_INVALID_ARG;
    }
    st = viva_text(c->call, ctx, 0u, "Header", 6u);
    if (st != VIVA_OK) {
        return st;
    }
    st = declare_tick(c, ctx);
    if (st != VIVA_OK) {
        return st;
    }
    memset(&focus, 0, sizeof focus);
    focus.size = (uint32_t)sizeof(VivaFocusArgs);
    focus.mask = VIVA_FOCUS_AUTO;
    focus.user = c;
    focus.owner = c->owner;
    focus.generation = c->generation;
    st = viva_focus(c->call, ctx, &focus);
    if (st != VIVA_OK) {
        return st;
    }
    st = viva_button(c->call, ctx, 2u, "Anim button", 11u, &clicked);
    if (st != VIVA_OK) {
        return st;
    }
    if (c->bulk_count != 0u) {
        c->bulk_ok = 0;
        c->bulk_limit = 0;
        c->bulk_other = 0;
        for (uint32_t i = 0u; i < c->bulk_count; i++) {
            uint32_t key = c->bulk_first + i;
            if (key == c->bulk_skip) {
                continue;
            }
            c->animate_calls++;
            c->last_animate_status = viva_animate(c->call, ctx, key, c->mode,
                                                  c->version, c->duration_ns,
                                                  on_animation, c);
            if (c->last_animate_status == VIVA_OK) {
                c->bulk_ok++;
            } else if (c->last_animate_status == VIVA_ERR_LIMIT) {
                /* A plugin can keep going after a per-slot limit refusal. */
                c->bulk_limit++;
            } else {
                c->bulk_other++;
                return c->last_animate_status;
            }
        }
    } else if (c->enabled != 0u) {
        c->animate_calls++;
        c->last_animate_status = viva_animate(c->call, ctx, c->key, c->mode,
                                              c->version, c->duration_ns,
                                              on_animation, c);
        if (c->last_animate_status != VIVA_OK) {
            return c->last_animate_status;
        }
    }
    return VIVA_OK;
}

static void run_probes(Client *c, VivaCtx ctx) {
    VivaAnimateArgs a;
    VivaAnimateArgs bad;

    memset(&a, 0, sizeof a);
    a.size = (uint32_t)sizeof(VivaAnimateArgs);
    a.key = 90u;
    a.mode = VIVA_ANIMATE_NEXT_FRAME;
    a.version = 1u;
    a.callback = on_animation;
    a.user = c;

    c->probe_nil = c->call(ctx, VIVA_OP_ANIMATE, NULL, NULL);

    bad = a;
    bad.size = (uint32_t)(sizeof(VivaAnimateArgs) - 4u);
    c->probe_truncated = c->call(ctx, VIVA_OP_ANIMATE, &bad, NULL);

    bad = a;
    bad.size = 4097u;
    c->probe_oversized = c->call(ctx, VIVA_OP_ANIMATE, &bad, NULL);

    bad = a;
    bad.reserved = 1u;
    c->probe_reserved = c->call(ctx, VIVA_OP_ANIMATE, &bad, NULL);

    bad = a;
    bad.callback = NULL;
    c->probe_null_callback = c->call(ctx, VIVA_OP_ANIMATE, &bad, NULL);

    bad = a;
    bad.mode = 2u;
    c->probe_bad_mode = c->call(ctx, VIVA_OP_ANIMATE, &bad, NULL);

    bad = a;
    bad.mode = VIVA_ANIMATE_DURATION;
    bad.duration_ns = 0u;
    c->probe_zero_duration = c->call(ctx, VIVA_OP_ANIMATE, &bad, NULL);

    bad = a;
    bad.mode = VIVA_ANIMATE_DURATION;
    bad.duration_ns = UINT64_C(0x8000000000000000);
    c->probe_huge_duration = c->call(ctx, VIVA_OP_ANIMATE, &bad, NULL);
}

static VivaStatus VIVA_CALL client_draw(VivaCtx ctx, void *instance) {
    Client *c = (Client *)instance;
    VivaStatus st;

    if (c == NULL || c->magic != ANIM_MAGIC || c->call == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->last_ctx = ctx;
    c->draw_calls++;
    if (c->probe != 0u) {
        run_probes(c, ctx);
    }
    st = viva_column(c->call, ctx, 1u, 1.0f, 8.0f, root_children, c);
    c->last_draw_status = st;
    return st;
}

static VivaStatus VIVA_CALL client_stop(void *instance) {
    Client *c = (Client *)instance;
    if (c == NULL || c->magic != ANIM_MAGIC) {
        return VIVA_ERR_INVALID_ARG;
    }
    return VIVA_OK;
}

static VivaStatus VIVA_CALL client_destroy(void *instance) {
    Client *c = (Client *)instance;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->magic = 0u;
    free(c);
    return VIVA_OK;
}

static VivaPlugin animation_plugin;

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
    c->magic = ANIM_MAGIC;
    c->call = call;
    c->owner = owner;
    c->generation = generation;
    c->key = 5u;
    c->version = 1u;
    c->mode = VIVA_ANIMATE_NEXT_FRAME;
    animation_plugin = (VivaPlugin){
        VIVA_ABI_MAJOR,
        VIVA_ABI_MINOR,
        (uint32_t)sizeof(VivaPlugin),
        VIVA_BUILD_ID,
        0u,
        client_draw,
        client_stop,
        client_destroy,
    };
    *out_plugin = &animation_plugin;
    *out_instance = c;
    return VIVA_OK;
}

/* ---- host test controls ------------------------------------------------- */

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_anim_set_enabled(void *instance, uint32_t enabled) {
    Client *c = (Client *)instance;
    if (c == NULL || c->magic != ANIM_MAGIC) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->enabled = enabled;
    return VIVA_OK;
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_anim_set_mode(void *instance, uint32_t mode, uint64_t duration_ns) {
    Client *c = (Client *)instance;
    if (c == NULL || c->magic != ANIM_MAGIC) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->mode = mode;
    c->duration_ns = duration_ns;
    return VIVA_OK;
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_anim_set_version(void *instance, uint64_t version) {
    Client *c = (Client *)instance;
    if (c == NULL || c->magic != ANIM_MAGIC) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->version = version;
    return VIVA_OK;
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_anim_set_key(void *instance, uint32_t key) {
    Client *c = (Client *)instance;
    if (c == NULL || c->magic != ANIM_MAGIC) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->key = key;
    return VIVA_OK;
}

/* Configures a bulk declaration loop: keys first_key .. first_key+count-1,
   all with the current mode, version and duration. A refused new key past the
   slot limit is counted and the loop continues. */
VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_anim_set_bulk(void *instance, uint32_t first_key, uint32_t count) {
    Client *c = (Client *)instance;
    if (c == NULL || c->magic != ANIM_MAGIC) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->bulk_first = first_key;
    c->bulk_count = count;
    return VIVA_OK;
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_anim_set_bulk_skip(void *instance, uint32_t key) {
    Client *c = (Client *)instance;
    if (c == NULL || c->magic != ANIM_MAGIC) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->bulk_skip = key;
    return VIVA_OK;
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_anim_set_probe(void *instance, uint32_t probe) {
    Client *c = (Client *)instance;
    if (c == NULL || c->magic != ANIM_MAGIC) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->probe = probe;
    return VIVA_OK;
}

/* Calls VIVA_OP_ANIMATE with the context of the last draw after that draw
   returned; the host must refuse it as a stale context. */
VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_anim_stale_animate(void *instance) {
    Client *c = (Client *)instance;
    if (c == NULL || c->magic != ANIM_MAGIC) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->stale_status = viva_animate(c->call, c->last_ctx, c->key,
                                   VIVA_ANIMATE_NEXT_FRAME, c->version, 0u,
                                   on_animation, c);
    return c->stale_status;
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_anim_reset_stats(void *instance) {
    Client *c = (Client *)instance;
    if (c == NULL || c->magic != ANIM_MAGIC) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->draw_calls = 0;
    c->animate_calls = 0;
    c->callbacks = 0;
    c->bad_identity = 0;
    c->bad_duration = 0;
    c->bad_elapsed = 0;
    c->elapsed_log_count = 0;
    c->last_elapsed_ns = 0u;
    c->last_duration_ns = 0u;
    c->last_animate_status = VIVA_OK;
    c->last_draw_status = VIVA_OK;
    c->bulk_ok = 0;
    c->bulk_limit = 0;
    c->bulk_other = 0;
    return VIVA_OK;
}

VIVA_PLUGIN_EXPORT int32_t VIVA_CALL viva_anim_stat(void *instance, uint32_t which) {
    Client *c = (Client *)instance;
    if (c == NULL || c->magic != ANIM_MAGIC) {
        return -1;
    }
    switch (which) {
    case 0u: return c->draw_calls;
    case 1u: return c->animate_calls;
    case 2u: return c->callbacks;
    case 3u: return c->tick;
    case 4u: return c->bad_identity;
    case 5u: return c->bad_duration;
    case 6u: return c->bad_elapsed;
    case 7u: return c->elapsed_log_count;
    case 8u: return (int32_t)c->last_animate_status;
    case 9u: return (int32_t)c->last_draw_status;
    case 10u: return (int32_t)c->probe_nil;
    case 11u: return (int32_t)c->probe_truncated;
    case 12u: return (int32_t)c->probe_oversized;
    case 13u: return (int32_t)c->probe_reserved;
    case 14u: return (int32_t)c->probe_null_callback;
    case 15u: return (int32_t)c->probe_bad_mode;
    case 16u: return (int32_t)c->probe_zero_duration;
    case 17u: return (int32_t)c->probe_huge_duration;
    case 18u: return (int32_t)c->stale_status;
    case 19u: return c->bulk_ok;
    case 20u: return c->bulk_limit;
    case 21u: return c->bulk_other;
    default: return -1;
    }
}

VIVA_PLUGIN_EXPORT uint64_t VIVA_CALL viva_anim_last_elapsed(void *instance) {
    Client *c = (Client *)instance;
    if (c == NULL || c->magic != ANIM_MAGIC) {
        return 0u;
    }
    return c->last_elapsed_ns;
}

VIVA_PLUGIN_EXPORT uint64_t VIVA_CALL viva_anim_last_duration(void *instance) {
    Client *c = (Client *)instance;
    if (c == NULL || c->magic != ANIM_MAGIC) {
        return 0u;
    }
    return c->last_duration_ns;
}

VIVA_PLUGIN_EXPORT uint64_t VIVA_CALL viva_anim_elapsed_at(void *instance, uint32_t index) {
    Client *c = (Client *)instance;
    if (c == NULL || c->magic != ANIM_MAGIC || index >= (uint32_t)c->elapsed_log_count ||
        index >= ANIM_MAX_ELAPSED) {
        return 0u;
    }
    return c->elapsed_log[index];
}
