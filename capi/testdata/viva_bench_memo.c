/* Content-version benchmark plugin for capi/bench_memo_test.go.
 *
 * Declares a 333-row scene where every row is its own VIVA_OP_MEMO subtree
 * (ui.MemoOn) with a plugin content version. Bumping one row's version makes
 * only that row declare again; bumping all rows makes every row miss.
 *
 * Exports used only by the benchmark harness:
 *   viva_bench_memo_configure(instance, rows)
 *   viva_bench_memo_set_row(instance, row, version)
 *   viva_bench_memo_set_all(instance, version)
 *   viva_bench_memo_row_runs(instance, row)
 *   viva_bench_memo_total_runs(instance)
 */
#include "viva.h"

#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#define BENCH_MEMO_MAX_ROWS 1024u

typedef struct BenchMemo {
    VivaCall call;
    uint64_t owner;
    uint64_t generation;
    uint32_t rows;
    uint64_t version[BENCH_MEMO_MAX_ROWS];
    int32_t row_runs[BENCH_MEMO_MAX_ROWS];
    int32_t total_runs;
} BenchMemo;

typedef struct RowArgs {
    BenchMemo *bench;
    uint32_t row;
} RowArgs;

static VivaStatus VIVA_CALL bench_memo_row_children(VivaCtx ctx, void *user) {
    RowArgs *args = (RowArgs *)user;
    BenchMemo *b = args->bench;
    uint32_t n = args->row + 1u;
    uint64_t tick = b->version[args->row];
    char label[64];
    char detail[96];
    char action[64];
    uint32_t clicked = 0u;
    int len;
    VivaStatus st;

    if (args->row < BENCH_MEMO_MAX_ROWS) {
        b->row_runs[args->row]++;
    }
    b->total_runs++;

    len = snprintf(label, sizeof label, "Row %u: item", n);
    if (len < 0) {
        return VIVA_ERR_INTERNAL;
    }
    st = viva_text(b->call, ctx, 1u, label, (uint32_t)len);
    if (st != VIVA_OK) {
        return st;
    }
    len = snprintf(detail, sizeof detail, "Detail %u: tick %llu", n, (unsigned long long)tick);
    if (len < 0) {
        return VIVA_ERR_INTERNAL;
    }
    st = viva_text(b->call, ctx, 2u, detail, (uint32_t)len);
    if (st != VIVA_OK) {
        return st;
    }
    len = snprintf(action, sizeof action, "Mark done %u", n);
    if (len < 0) {
        return VIVA_ERR_INTERNAL;
    }
    return viva_button(b->call, ctx, 3u, action, (uint32_t)len, &clicked);
}

static VivaStatus VIVA_CALL bench_memo_body_children(VivaCtx ctx, void *user) {
    BenchMemo *b = (BenchMemo *)user;
    VivaStatus st;

    for (uint32_t i = 0; i < b->rows; i++) {
        RowArgs args;
        args.bench = b;
        args.row = i;
        st = viva_memo(b->call, ctx, 10u + i, 0.0f, 6.0f, b->version[i], bench_memo_row_children, &args);
        if (st != VIVA_OK) {
            return st;
        }
    }
    return VIVA_OK;
}

static VivaStatus VIVA_CALL bench_memo_draw(VivaCtx ctx, void *instance) {
    BenchMemo *b = (BenchMemo *)instance;
    if (b == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    return viva_column(b->call, ctx, 1u, 0.0f, 6.0f, bench_memo_body_children, b);
}

static VivaStatus VIVA_CALL bench_memo_stop(void *instance) {
    (void)instance;
    return VIVA_OK;
}

static VivaStatus VIVA_CALL bench_memo_destroy(void *instance) {
    free(instance);
    return VIVA_OK;
}

static VivaPlugin bench_memo_plugin = {
    VIVA_ABI_MAJOR,
    VIVA_ABI_MINOR,
    (uint32_t)sizeof(VivaPlugin),
    VIVA_BUILD_ID,
    0u,
    bench_memo_draw,
    bench_memo_stop,
    bench_memo_destroy,
};

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_plugin_open(VivaCall call, uint64_t host_abi, uint64_t owner,
                                               uint64_t generation, const VivaPlugin **out_plugin,
                                               void **out_instance) {
    uint32_t major = (uint32_t)(host_abi & 0xffffu);
    uint32_t minor = (uint32_t)((host_abi >> 16) & 0xffffu);
    uint32_t build = (uint32_t)((host_abi >> 32) & 0xffffu);
    BenchMemo *b;

    if (call == NULL || out_plugin == NULL || out_instance == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    if (major != VIVA_ABI_MAJOR || minor != VIVA_ABI_MINOR || build != VIVA_BUILD_ID) {
        return VIVA_ERR_INCOMPATIBLE;
    }
    b = (BenchMemo *)calloc(1, sizeof *b);
    if (b == NULL) {
        return VIVA_ERR_INTERNAL;
    }
    b->call = call;
    b->owner = owner;
    b->generation = generation;
    b->rows = 333u;
    for (uint32_t i = 0; i < BENCH_MEMO_MAX_ROWS; i++) {
        b->version[i] = 0u;
    }
    *out_plugin = &bench_memo_plugin;
    *out_instance = b;
    return VIVA_OK;
}

/* ---- benchmark controls ------------------------------------------------ */

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_bench_memo_configure(void *instance, uint32_t rows) {
    BenchMemo *b = (BenchMemo *)instance;
    if (b == NULL || rows == 0u || rows > BENCH_MEMO_MAX_ROWS) {
        return VIVA_ERR_INVALID_ARG;
    }
    b->rows = rows;
    return VIVA_OK;
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_bench_memo_set_row(void *instance, uint64_t row, uint64_t version) {
    BenchMemo *b = (BenchMemo *)instance;
    if (b == NULL || row >= b->rows) {
        return VIVA_ERR_INVALID_ARG;
    }
    b->version[row] = version;
    return VIVA_OK;
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_bench_memo_set_all(void *instance, uint64_t version) {
    BenchMemo *b = (BenchMemo *)instance;
    if (b == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    for (uint32_t i = 0; i < b->rows; i++) {
        b->version[i] = version;
    }
    return VIVA_OK;
}

VIVA_PLUGIN_EXPORT int32_t VIVA_CALL viva_bench_memo_row_runs(void *instance, uint32_t row) {
    BenchMemo *b = (BenchMemo *)instance;
    if (b == NULL || row >= b->rows) {
        return -1;
    }
    return b->row_runs[row];
}

VIVA_PLUGIN_EXPORT int32_t VIVA_CALL viva_bench_memo_total_runs(void *instance) {
    BenchMemo *b = (BenchMemo *)instance;
    return b == NULL ? -1 : b->total_runs;
}
