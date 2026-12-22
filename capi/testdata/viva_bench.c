/* Benchmark plugin for capi/bench_test.go.
 *
 * Declares the same 333-row scene the pure Go benchmark declares: one column,
 * each row holding two texts and one button. Every declaration goes through
 * viva.h and the host's single call entry, exactly like viva_client.c; nothing
 * here knows which host backend is in use.
 *
 * Exports used only by the benchmark harness:
 *   viva_bench_configure(instance, rows)
 *   viva_bench_set_tick(instance, tick)
 *   viva_bench_draw_count(instance)
 */
#include "viva.h"

#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#define BENCH_MAX_ROWS 1024u

typedef struct Bench {
    VivaCall call;
    uint64_t owner;
    uint64_t generation;
    uint32_t rows;
    uint32_t tick;
    int32_t draw_count;
} Bench;

typedef struct RowArgs {
    Bench *bench;
    uint32_t row; /* 0-based */
} RowArgs;

static VivaStatus VIVA_CALL bench_row_children(VivaCtx ctx, void *user);
static VivaStatus VIVA_CALL bench_body_children(VivaCtx ctx, void *user);

static VivaStatus VIVA_CALL bench_row_children(VivaCtx ctx, void *user) {
    RowArgs *args = (RowArgs *)user;
    Bench *b = args->bench;
    uint32_t n = args->row + 1u;
    char label[64];
    char detail[96];
    char action[64];
    uint32_t clicked = 0;
    int len;
    VivaStatus st;

    len = snprintf(label, sizeof label, "Row %u: item", n);
    if (len < 0) {
        return VIVA_ERR_INTERNAL;
    }
    st = viva_text(b->call, ctx, 1, label, (uint32_t)len);
    if (st != VIVA_OK) {
        return st;
    }

    len = snprintf(detail, sizeof detail, "Detail %u: tick %u", n, b->tick);
    if (len < 0) {
        return VIVA_ERR_INTERNAL;
    }
    st = viva_text(b->call, ctx, 2, detail, (uint32_t)len);
    if (st != VIVA_OK) {
        return st;
    }

    len = snprintf(action, sizeof action, "Mark done %u", n);
    if (len < 0) {
        return VIVA_ERR_INTERNAL;
    }
    return viva_button(b->call, ctx, 3, action, (uint32_t)len, &clicked);
}

static VivaStatus VIVA_CALL bench_body_children(VivaCtx ctx, void *user) {
    Bench *b = (Bench *)user;
    VivaStatus st;

    for (uint32_t i = 0; i < b->rows; i++) {
        RowArgs args;
        args.bench = b;
        args.row = i;
        st = viva_row(b->call, ctx, 10u + i, 0.0f, 6.0f, bench_row_children, &args);
        if (st != VIVA_OK) {
            return st;
        }
    }
    return VIVA_OK;
}

static VivaStatus VIVA_CALL bench_draw(VivaCtx ctx, void *instance) {
    Bench *b = (Bench *)instance;
    if (b == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    b->draw_count++;
    return viva_column(b->call, ctx, 1u, 0.0f, 6.0f, bench_body_children, b);
}

static VivaStatus VIVA_CALL bench_stop(void *instance) {
    (void)instance;
    return VIVA_OK;
}

static VivaStatus VIVA_CALL bench_destroy(void *instance) {
    free(instance);
    return VIVA_OK;
}

static VivaPlugin bench_plugin = {
    VIVA_ABI_MAJOR,
    VIVA_ABI_MINOR,
    (uint32_t)sizeof(VivaPlugin),
    VIVA_BUILD_ID,
    0u,
    bench_draw,
    bench_stop,
    bench_destroy,
};

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_plugin_open(VivaCall call, uint64_t host_abi, uint64_t owner,
                                               uint64_t generation, const VivaPlugin **out_plugin,
                                               void **out_instance) {
    uint32_t major = (uint32_t)(host_abi & 0xffffu);
    uint32_t minor = (uint32_t)((host_abi >> 16) & 0xffffu);
    uint32_t build = (uint32_t)((host_abi >> 32) & 0xffffu);
    Bench *b;

    if (call == NULL || out_plugin == NULL || out_instance == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    if (major != VIVA_ABI_MAJOR || minor != VIVA_ABI_MINOR || build != VIVA_BUILD_ID) {
        return VIVA_ERR_INCOMPATIBLE;
    }
    b = (Bench *)calloc(1, sizeof *b);
    if (b == NULL) {
        return VIVA_ERR_INTERNAL;
    }
    b->call = call;
    b->owner = owner;
    b->generation = generation;
    b->rows = 333u;
    b->tick = 0u;
    *out_plugin = &bench_plugin;
    *out_instance = b;
    return VIVA_OK;
}

/* ---- benchmark controls ------------------------------------------------ */

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_bench_configure(void *instance, uint32_t rows) {
    Bench *b = (Bench *)instance;
    if (b == NULL || rows > BENCH_MAX_ROWS) {
        return VIVA_ERR_INVALID_ARG;
    }
    b->rows = rows;
    return VIVA_OK;
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_bench_set_tick(void *instance, uint32_t tick) {
    Bench *b = (Bench *)instance;
    if (b == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    b->tick = tick;
    return VIVA_OK;
}

VIVA_PLUGIN_EXPORT int32_t VIVA_CALL viva_bench_draw_count(void *instance) {
    Bench *b = (Bench *)instance;
    return b == NULL ? -1 : b->draw_count;
}
