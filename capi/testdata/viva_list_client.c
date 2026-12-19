/*
 * Virtualized List acceptance client of viva.h: a plugin gives row count and
 * row-height estimate; the host invokes the borrowed row callback synchronously
 * during declaration only for visible rows plus prefetch, with a stable row
 * key. Exported viva_list_client_* functions are host test controls, not ABI.
 */

#include "viva.h"

#include <math.h>
#include <stdatomic.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <time.h>

#define LIST_FLAG_FORCE_ALLOC_FAIL 1u
#define LIST_FLAG_PENDING_KEY      2u
#define LIST_FLAG_PROBES           4u
#define LIST_FLAG_PENDING_TOOLTIP  8u
#define LIST_FLAG_PENDING_DRAW     16u
#define LIST_FAIL_NONE             0xffffffffu
#define ROW_USER_MAGIC             0x6c697374u

typedef struct Client {
    VivaCall call;
    uint64_t owner;
    uint64_t generation;

    uint32_t row_count;
    float row_height;
    uint32_t fail_at;
    uint32_t flags;
    uint32_t probe_mask;
    uint32_t slow_row;
    uint32_t slow_ms;

    VivaCtx saved_ctx;
    VivaStatus last_status;
    VivaStatus stale_status;
    VivaStatus probe_statuses[16];

    uint32_t draws;
    uint32_t row_calls;
    uint32_t first_row;
    uint32_t last_row;
    uint32_t key_mismatch;
    uint32_t user_bad;
    uint32_t outstanding_allocs;
    uint32_t alloc_failures;
    uint32_t form_seeded[4];
} Client;

typedef struct RowUser {
    Client *client;
    uint32_t magic;
} RowUser;

/* Global copies survive the plugin instance destroy that follows a failed
   declaration, so a test can assert cleanup after the slot drained. */
static uint32_t g_draws;
static uint32_t g_row_calls;
static uint32_t g_first_row;
static uint32_t g_last_row;
static uint32_t g_key_mismatch;
static uint32_t g_user_bad;
static uint32_t g_outstanding_allocs;
static uint32_t g_alloc_failures;
static int32_t g_last_status;
static uint32_t g_outside_calls;
static atomic_int g_in_list_call;
static atomic_int g_in_row;

static void reset_globals(void) {
    g_draws = 0u;
    g_row_calls = 0u;
    g_first_row = 0u;
    g_last_row = 0u;
    g_key_mismatch = 0u;
    g_user_bad = 0u;
    g_outstanding_allocs = 0u;
    g_alloc_failures = 0u;
    g_last_status = 0;
    g_outside_calls = 0u;
    atomic_store(&g_in_list_call, 0);
    atomic_store(&g_in_row, 0);
}

static void sleep_ms(uint32_t ms) {
    clock_t end = clock() + (clock_t)((double)ms / 1000.0 * (double)CLOCKS_PER_SEC);
    while (clock() < end) {
    }
}

static VivaStatus VIVA_CALL noop_row(VivaCtx ctx, void *user, uint32_t row, uint32_t key) {
    (void)ctx;
    (void)user;
    (void)row;
    (void)key;
    return VIVA_OK;
}

static VivaStatus VIVA_CALL row_noop_paint(VivaCtx ctx, uint64_t owner, uint64_t generation,
                                            const VivaPaintInfo *info, void *user) {
    (void)ctx;
    (void)owner;
    (void)generation;
    (void)info;
    (void)user;
    return VIVA_OK;
}

static VivaStatus VIVA_CALL row_declare_inner(VivaCtx ctx, void *user, uint32_t row, uint32_t key) {
    RowUser *ru = (RowUser *)user;
    Client *c;
    VivaLayoutArgs layout;
    VivaControlArgs control;
    VivaStr label;
    char text[48];
    int n;
    uint32_t state = 0u;
    VivaStatus st;

    if (ru == NULL || ru->magic != ROW_USER_MAGIC || ru->client == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c = ru->client;
    if (ru->magic != ROW_USER_MAGIC) {
        c->user_bad++;
        g_user_bad++;
    }
    if (row >= c->row_count) {
        c->user_bad++;
        g_user_bad++;
        return VIVA_ERR_INVALID_ARG;
    }
    if (c->slow_row == row && c->slow_ms != 0u) {
        sleep_ms(c->slow_ms);
    }
    c->row_calls++;
    g_row_calls++;
    if (c->row_calls == 1u || row < c->first_row) {
        c->first_row = row;
    }
    if (g_row_calls == 1u || row < g_first_row) {
        g_first_row = row;
    }
    if (c->row_calls == 1u || row > c->last_row) {
        c->last_row = row;
    }
    if (g_row_calls == 1u || row > g_last_row) {
        g_last_row = row;
    }
    if (key != row) {
        c->key_mismatch++;
        g_key_mismatch++;
    }
    if ((c->flags & LIST_FLAG_PENDING_KEY) != 0u && row == 0u) {
        static const char leak[] = "pending-row-key";
        return viva_key(c->call, ctx, leak, (uint32_t)(sizeof leak - 1u));
    }
    if ((c->flags & LIST_FLAG_PENDING_TOOLTIP) != 0u && row == 0u) {
        static const char leak[] = "pending-row-tooltip";
        return viva_tooltip(c->call, ctx, VIVA_TOOLTIP_SIDE_DEFAULT, leak,
                            (uint32_t)(sizeof leak - 1u));
    }
    if ((c->flags & LIST_FLAG_PENDING_DRAW) != 0u && row == 0u) {
        VivaDrawArgs draw;
        memset(&draw, 0, sizeof draw);
        draw.size = (uint32_t)sizeof draw;
        draw.on_paint = row_noop_paint;
        draw.user = NULL;
        draw.owner = c->owner;
        draw.generation = c->generation;
        return viva_draw(c->call, ctx, &draw);
    }
    if (c->fail_at != LIST_FAIL_NONE && row == c->fail_at) {
        return VIVA_ERR_CALLBACK;
    }
    n = snprintf(text, sizeof text, "Row %u", (unsigned)row);
    if (n <= 0 || (size_t)n >= sizeof text) {
        return VIVA_ERR_INTERNAL;
    }
    label.data = text;
    label.len = (uint32_t)n;
    label.reserved = 0u;

    memset(&layout, 0, sizeof layout);
    layout.size = (uint32_t)sizeof layout;
    layout.mask = VIVA_LAYOUT_WIDTH | VIVA_LAYOUT_HEIGHT;
    layout.width = 320.0f;
    layout.height = c->row_height;
    st = viva_layout(c->call, ctx, &layout);
    if (st != VIVA_OK) {
        return st;
    }
    memset(&control, 0, sizeof control);
    control.size = (uint32_t)sizeof control;
    control.key = 1000u + key;
    control.role = VIVA_ROLE_BUTTON;
    control.flags = 0u;
    control.label = &label;
    control.on_key = NULL;
    control.key_user = NULL;
    control.owner = c->owner;
    control.generation = c->generation;
    return viva_control(c->call, ctx, &control, &state);
}

/* The borrowed row callback: the host may only invoke it synchronously while
   viva_list is still on the stack. A call outside that window is recorded and
   rejected instead of touching the borrowed user pointer. */
static VivaStatus VIVA_CALL row_declare(VivaCtx ctx, void *user, uint32_t row, uint32_t key) {
    VivaStatus st;
    if (atomic_load(&g_in_list_call) == 0) {
        g_outside_calls++;
        return VIVA_ERR_STALE_CTX;
    }
    atomic_store(&g_in_row, 1);
    st = row_declare_inner(ctx, user, row, key);
    atomic_store(&g_in_row, 0);
    return st;
}

static void run_probes(Client *c, VivaCtx ctx) {
    VivaListArgs a;
    uint32_t i;
    for (i = 0u; i < 16u; i++) {
        c->probe_statuses[i] = VIVA_OK;
    }
    if ((c->probe_mask & (1u << 0)) != 0u) {
        memset(&a, 0, sizeof a);
        a.size = (uint32_t)sizeof a - 4u;
        a.key = 90u;
        a.row_count = 1u;
        a.row_height = 24.0f;
        a.row_callback = noop_row;
        c->probe_statuses[0] = viva_list(c->call, ctx, &a);
    }
    if ((c->probe_mask & (1u << 1)) != 0u) {
        memset(&a, 0, sizeof a);
        a.size = (uint32_t)sizeof a;
        a.key = 91u;
        a.flags = 1u;
        a.row_count = 1u;
        a.row_height = 24.0f;
        a.row_callback = noop_row;
        c->probe_statuses[1] = viva_list(c->call, ctx, &a);
    }
    if ((c->probe_mask & (1u << 2)) != 0u) {
        memset(&a, 0, sizeof a);
        a.size = (uint32_t)sizeof a;
        a.key = 92u;
        a.reserved = 1u;
        a.row_count = 1u;
        a.row_height = 24.0f;
        a.row_callback = noop_row;
        c->probe_statuses[2] = viva_list(c->call, ctx, &a);
    }
    if ((c->probe_mask & (1u << 3)) != 0u) {
        memset(&a, 0, sizeof a);
        a.size = (uint32_t)sizeof a;
        a.key = 93u;
        a.row_count = 1u;
        a.row_height = 0.0f;
        a.row_callback = noop_row;
        c->probe_statuses[3] = viva_list(c->call, ctx, &a);
    }
    if ((c->probe_mask & (1u << 4)) != 0u) {
        memset(&a, 0, sizeof a);
        a.size = (uint32_t)sizeof a;
        a.key = 94u;
        a.row_count = 1u;
        a.row_height = NAN;
        a.row_callback = noop_row;
        c->probe_statuses[4] = viva_list(c->call, ctx, &a);
    }
    if ((c->probe_mask & (1u << 5)) != 0u) {
        memset(&a, 0, sizeof a);
        a.size = (uint32_t)sizeof a;
        a.key = 95u;
        a.row_count = VIVA_LIST_MAX_ROWS + 1u;
        a.row_height = 24.0f;
        a.row_callback = noop_row;
        c->probe_statuses[5] = viva_list(c->call, ctx, &a);
    }
    if ((c->probe_mask & (1u << 6)) != 0u) {
        memset(&a, 0, sizeof a);
        a.size = (uint32_t)sizeof a;
        a.key = 96u;
        a.row_count = 1u;
        a.row_height = 24.0f;
        a.row_callback = NULL;
        c->probe_statuses[6] = viva_list(c->call, ctx, &a);
    }
    if ((c->probe_mask & (1u << 7)) != 0u) {
        memset(&a, 0, sizeof a);
        a.size = (uint32_t)sizeof a;
        a.key = 97u;
        a.row_count = 1u;
        a.row_height = 24.0f;
        a.grow = -1.0f;
        a.row_callback = noop_row;
        c->probe_statuses[7] = viva_list(c->call, ctx, &a);
    }
    if ((c->probe_mask & (1u << 8)) != 0u) {
        memset(&a, 0, sizeof a);
        a.size = 4097u; /* beyond the host's maximum argument struct */
        a.key = 98u;
        a.row_count = 1u;
        a.row_height = 24.0f;
        a.row_callback = noop_row;
        c->probe_statuses[8] = viva_list(c->call, ctx, &a);
    }
    if ((c->probe_mask & (1u << 9)) != 0u) {
        memset(&a, 0, sizeof a);
        a.size = (uint32_t)sizeof a;
        a.key = 99u;
        a.row_count = 1u;
        a.row_height = (float)(VIVA_LIST_MAX_ROW_HEIGHT + 1u);
        a.row_callback = noop_row;
        c->probe_statuses[9] = viva_list(c->call, ctx, &a);
    }
    if ((c->probe_mask & (1u << 10)) != 0u) {
        memset(&a, 0, sizeof a);
        a.size = (uint32_t)sizeof a;
        a.key = 100u;
        a.row_count = 1u;
        a.row_height = INFINITY;
        a.row_callback = noop_row;
        c->probe_statuses[10] = viva_list(c->call, ctx, &a);
    }
    if ((c->probe_mask & (1u << 11)) != 0u) {
        memset(&a, 0, sizeof a);
        a.size = (uint32_t)sizeof a;
        a.key = 101u;
        a.row_count = 1u;
        a.row_height = 24.0f;
        a.grow = NAN;
        a.row_callback = noop_row;
        c->probe_statuses[11] = viva_list(c->call, ctx, &a);
    }
    if ((c->probe_mask & (1u << 12)) != 0u) {
        c->probe_statuses[12] = viva_list(c->call, ctx, NULL);
    }
    if ((c->probe_mask & (1u << 13)) != 0u) {
        /* An empty list with a NULL borrowed user is valid. */
        memset(&a, 0, sizeof a);
        a.size = (uint32_t)sizeof a;
        a.key = 102u;
        a.row_count = 0u;
        a.row_height = 24.0f;
        a.row_callback = noop_row;
        a.user = NULL;
        c->probe_statuses[13] = viva_list(c->call, ctx, &a);
    }
}

typedef struct ListFormUser {
    Client *client;
    uint32_t list_idx;
} ListFormUser;

static VivaStatus VIVA_CALL form_list_row_declare(VivaCtx ctx, void *user, uint32_t row, uint32_t key) {
    ListFormUser *lu = (ListFormUser *)user;
    Client *c;
    VivaStr lbl;
    VivaStr val;
    VivaTextInputArgs a;
    VivaInputState st_out;
    VivaLayoutArgs lay;
    VivaStatus st;
    char aria_buf[32];
    char seed_buf[16];
    char echo_buf[128];
    uint32_t slot_idx;
    int n;

    (void)key;
    if (lu == NULL || lu->client == NULL || row >= 2u || lu->list_idx >= 2u) {
        return VIVA_OK;
    }
    c = lu->client;
    slot_idx = lu->list_idx * 2u + row;
    memset(&lay, 0, sizeof lay);
    lay.size = (uint32_t)sizeof lay;
    lay.mask = VIVA_LAYOUT_WIDTH | VIVA_LAYOUT_HEIGHT;
    lay.width = 180.0f;
    lay.height = 28.0f;
    st = viva_layout(c->call, ctx, &lay);
    if (st != VIVA_OK) {
        return st;
    }
    n = snprintf(aria_buf, sizeof aria_buf, "L%uR%u input", lu->list_idx, row);
    lbl.data = aria_buf;
    lbl.len = (uint32_t)n;
    lbl.reserved = 0u;
    memset(&a, 0, sizeof a);
    a.size = (uint32_t)sizeof a;
    a.key = 1u; /* same local key across every list and every row */
    a.owner = c->owner;
    a.generation = c->generation;
    a.label = &lbl;
    if (!c->form_seeded[slot_idx]) {
        n = snprintf(seed_buf, sizeof seed_buf, "L%uR%u", lu->list_idx, row);
        val.data = seed_buf;
        val.len = (uint32_t)n;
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
    n = snprintf(echo_buf, sizeof echo_buf, "l%ur%u:%.*s", lu->list_idx, row,
                 (int)st_out.value.len, st_out.value.data ? st_out.value.data : "");
    if (n <= 0 || (size_t)n >= sizeof echo_buf) {
        return VIVA_ERR_INTERNAL;
    }
    return viva_text(c->call, ctx, 0u, echo_buf, (uint32_t)n);
}

static VivaStatus draw_two_form_lists(Client *c, VivaCtx ctx) {
    VivaLayoutArgs lay;
    VivaListArgs a;
    ListFormUser u0;
    ListFormUser u1;
    VivaStatus st;

    memset(&lay, 0, sizeof lay);
    lay.size = (uint32_t)sizeof lay;
    lay.mask = VIVA_LAYOUT_WIDTH | VIVA_LAYOUT_HEIGHT;
    lay.width = 240.0f;
    lay.height = 140.0f;
    st = viva_layout(c->call, ctx, &lay);
    if (st != VIVA_OK) {
        return st;
    }
    u0.client = c;
    u0.list_idx = 0u;
    memset(&a, 0, sizeof a);
    a.size = (uint32_t)sizeof a;
    a.key = 10u;
    a.row_count = 2u;
    a.row_height = 64.0f;
    a.row_callback = form_list_row_declare;
    a.user = &u0;
    st = viva_list(c->call, ctx, &a);
    if (st != VIVA_OK) {
        return st;
    }
    st = viva_layout(c->call, ctx, &lay);
    if (st != VIVA_OK) {
        return st;
    }
    u1.client = c;
    u1.list_idx = 1u;
    a.key = 20u;
    a.user = &u1;
    return viva_list(c->call, ctx, &a);
}

static VivaStatus VIVA_CALL client_draw(VivaCtx ctx, void *instance) {
    Client *c = (Client *)instance;
    RowUser *ru;
    VivaListArgs a;
    VivaStatus st;

    if (c == NULL || c->call == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->draws++;
    g_draws++;
    c->saved_ctx = ctx;
    if ((c->flags & 64u) != 0u) {
        return draw_two_form_lists(c, ctx);
    }
    if ((c->flags & LIST_FLAG_PROBES) != 0u) {
        run_probes(c, ctx);
    }
    if ((c->flags & LIST_FLAG_FORCE_ALLOC_FAIL) != 0u) {
        c->alloc_failures++;
        g_alloc_failures++;
        c->last_status = VIVA_ERR_INTERNAL;
        g_last_status = VIVA_ERR_INTERNAL;
        return VIVA_ERR_INTERNAL;
    }
    ru = (RowUser *)malloc(sizeof *ru);
    if (ru == NULL) {
        c->alloc_failures++;
        g_alloc_failures++;
        c->last_status = VIVA_ERR_INTERNAL;
        g_last_status = VIVA_ERR_INTERNAL;
        return VIVA_ERR_INTERNAL;
    }
    ru->client = c;
    ru->magic = ROW_USER_MAGIC;
    c->outstanding_allocs++;
    g_outstanding_allocs = c->outstanding_allocs;
    memset(&a, 0, sizeof a);
    a.size = (uint32_t)sizeof a;
    a.key = 7u;
    a.flags = 0u;
    a.row_count = c->row_count;
    a.grow = 1.0f;
    a.row_height = c->row_height;
    a.reserved = 0u;
    a.row_callback = row_declare;
    a.user = ru;
    atomic_store(&g_in_list_call, 1);
    st = viva_list(c->call, ctx, &a);
    atomic_store(&g_in_list_call, 0);
    ru->magic = 0u;
    free(ru);
    c->outstanding_allocs--;
    g_outstanding_allocs = c->outstanding_allocs;
    c->last_status = st;
    g_last_status = (int32_t)st;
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
    Client *c = (Client *)instance;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->outstanding_allocs = 0u;
    free(c);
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
    c->row_count = 60u;
    c->row_height = 32.0f;
    c->fail_at = LIST_FAIL_NONE;
    reset_globals();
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

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_list_client_configure(void *instance, uint32_t row_count,
                                                         uint32_t row_height, uint32_t fail_at,
                                                         uint32_t flags) {
    Client *c = (Client *)instance;
    if (c == NULL || row_height == 0u) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->row_count = row_count;
    c->row_height = (float)row_height;
    c->fail_at = fail_at;
    c->flags = flags;
    return VIVA_OK;
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_list_client_probe_mask(void *instance, uint32_t mask) {
    Client *c = (Client *)instance;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->probe_mask = mask;
    c->flags |= LIST_FLAG_PROBES;
    return VIVA_OK;
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_list_client_reset_stats(void *instance) {
    Client *c = (Client *)instance;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->draws = 0u;
    c->row_calls = 0u;
    c->first_row = 0u;
    c->last_row = 0u;
    c->key_mismatch = 0u;
    c->user_bad = 0u;
    c->alloc_failures = 0u;
    c->last_status = VIVA_OK;
    reset_globals();
    return VIVA_OK;
}

VIVA_PLUGIN_EXPORT int32_t VIVA_CALL viva_list_client_stat(void *instance, uint32_t which) {
    Client *c = (Client *)instance;
    if (c == NULL) {
        return -1;
    }
    switch (which) {
    case 0: return (int32_t)c->draws;
    case 1: return (int32_t)c->row_calls;
    case 2: return (int32_t)c->first_row;
    case 3: return (int32_t)c->last_row;
    case 4: return (int32_t)c->key_mismatch;
    case 5: return (int32_t)c->user_bad;
    case 6: return (int32_t)c->outstanding_allocs;
    case 7: return (int32_t)c->alloc_failures;
    case 8: return (int32_t)c->last_status;
    case 9: return (int32_t)c->stale_status;
    default: return -1;
    }
}

VIVA_PLUGIN_EXPORT int32_t VIVA_CALL viva_list_client_probe_status(void *instance, uint32_t which) {
    Client *c = (Client *)instance;
    if (c == NULL || which >= 16u) {
        return -1;
    }
    return (int32_t)c->probe_statuses[which];
}

/* Reads counters that survive the destroy of a failed slot. */
VIVA_PLUGIN_EXPORT int32_t VIVA_CALL viva_list_client_global(void *instance, uint32_t which) {
    (void)instance;
    switch (which) {
    case 0: return (int32_t)g_draws;
    case 1: return (int32_t)g_row_calls;
    case 2: return (int32_t)g_first_row;
    case 3: return (int32_t)g_last_row;
    case 4: return (int32_t)g_key_mismatch;
    case 5: return (int32_t)g_user_bad;
    case 6: return (int32_t)g_outstanding_allocs;
    case 7: return (int32_t)g_alloc_failures;
    case 8: return g_last_status;
    case 9: return (int32_t)g_outside_calls;
    default: return -1;
    }
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_list_client_slow_row(void *instance, uint32_t row, uint32_t millis) {
    Client *c = (Client *)instance;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->slow_row = row;
    c->slow_ms = millis;
    return VIVA_OK;
}

VIVA_PLUGIN_EXPORT int32_t VIVA_CALL viva_list_client_entered(void *instance, uint32_t unused) {
    (void)instance;
    (void)unused;
    return atomic_load(&g_in_row) != 0;
}

/* Calls viva_list with a previous draw's context after it returned; the host
   must reject it as stale without invoking row_declare. */
VIVA_PLUGIN_EXPORT int32_t VIVA_CALL viva_list_client_stale_call(void *instance) {
    Client *c = (Client *)instance;
    VivaListArgs a;
    if (c == NULL || c->call == NULL) {
        return -1;
    }
    memset(&a, 0, sizeof a);
    a.size = (uint32_t)sizeof a;
    a.key = 77u;
    a.row_count = 1u;
    a.row_height = 24.0f;
    a.row_callback = noop_row;
    c->stale_status = viva_list(c->call, c->saved_ctx, &a);
    return (int32_t)c->stale_status;
}

VIVA_PLUGIN_EXPORT int32_t VIVA_CALL viva_list_client_zero_ctx_call(void *instance) {
    Client *c = (Client *)instance;
    VivaListArgs a;
    if (c == NULL || c->call == NULL) {
        return -1;
    }
    memset(&a, 0, sizeof a);
    a.size = (uint32_t)sizeof a;
    a.key = 78u;
    a.row_count = 1u;
    a.row_height = 24.0f;
    a.row_callback = noop_row;
    c->stale_status = viva_list(c->call, (VivaCtx)0, &a);
    return (int32_t)c->stale_status;
}
