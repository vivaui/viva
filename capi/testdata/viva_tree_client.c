/*
 * The acceptance client for the native ui.Tree operations of viva.h. It
 * includes viva.h and nothing from Viva, and declares everything through the
 * single call entry the host hands it.
 *
 * The exported viva_tree_client_* functions are host test controls, not part of
 * the ABI contract: they choose the scene or model variant, schedule one tree
 * operation for the next draw, run validation probes and read back the state
 * snapshot the host wrote through VivaTreeState.
 */

#include "viva.h"

#include <math.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#define TREE_PROBE_MAX 192

typedef struct TreeClient {
    VivaCall call;
    uint64_t owner;
    uint64_t generation;

    uint32_t scene;         /* 0 = empty, 1 = file tree */
    uint32_t model_variant; /* 0 = full file tree, 1 = reordered, 2 = long list */
    uint32_t need_model;
    uint32_t probe;
    VivaStatus probe_status[TREE_PROBE_MAX];
    VivaTreeState probe_state0;
    VivaTreeState probe_state1;
    VivaTreeState probe_state2;
    VivaTreeState probe_state3;
    uint64_t previous_handle;

    uint64_t handle;
    uint32_t do_not_create;
    uint32_t pending_op;
    uint32_t pending_key;
    uint32_t pending_arg;
    uint32_t pending_height_bits;
    char pending_label[128];
    VivaStatus last_action_status;
    VivaStatus last_declare_status;
    uint32_t last_toggled_event;
    uint32_t last_chosen_event;
    VivaTreeState last_state;
} TreeClient;

enum {
    ACTION_NONE = 0,
    ACTION_SET_EXPANDED,
    ACTION_SELECT,
    ACTION_FOCUS,
    ACTION_SCROLL_TO,
    ACTION_UPDATE_LABEL,
    ACTION_UPDATE_FLAGS,
    ACTION_UPDATE_HEIGHT,
    ACTION_RELEASE,
    ACTION_QUERY_STATE
};

static VivaLayoutArgs tree_layout(uint32_t mask) {
    VivaLayoutArgs l;
    memset(&l, 0, sizeof l);
    l.size = (uint32_t)sizeof l;
    l.mask = mask;
    return l;
}

static VivaStr tree_str(const char *text, uint32_t len) {
    VivaStr s = {text, len, 0u};
    return s;
}

#define TREE_STR(literal) tree_str((literal), (uint32_t)(sizeof(literal) - 1))

static VivaColor tree_color(uint8_t r, uint8_t g, uint8_t b, uint8_t a) {
    VivaColor c;
    memset(&c, 0, sizeof c);
    c.r = r;
    c.g = g;
    c.b = b;
    c.a = a;
    c.token = VIVA_COLOR_LITERAL;
    return c;
}

/* ---- file tree model ---------------------------------------------------- */

typedef struct NodeSpec {
    const char *label;
    uint32_t key;
    uint32_t parent;
    uint32_t flags;
    float height;
} NodeSpec;

static const NodeSpec file_tree_nodes[] = {
    {"src", 1u, 0u, VIVA_TREE_NODE_BRANCH | VIVA_TREE_NODE_EXPANDED, 0.0f},
    {"main.go", 2u, 1u, 0u, 0.0f},
    {"ui", 3u, 1u, VIVA_TREE_NODE_BRANCH | VIVA_TREE_NODE_EXPANDED, 0.0f},
    {"tree.go", 4u, 3u, VIVA_TREE_NODE_SELECTED, 0.0f},
    {"tree_paint.go", 5u, 3u, 0u, 0.0f},
    {"README.md", 6u, 0u, 0u, 32.0f},
    {"docs", 7u, 0u, VIVA_TREE_NODE_BRANCH, 0.0f},
    {"guide.md", 8u, 7u, 0u, 0.0f},
    {"disabled.txt", 9u, 0u, VIVA_TREE_NODE_DISABLED, 0.0f},
    {"loading", 10u, 0u, VIVA_TREE_NODE_BRANCH | VIVA_TREE_NODE_LOADING, 0.0f},
};

static const NodeSpec reordered_nodes[] = {
    {"loading", 10u, 0u, VIVA_TREE_NODE_BRANCH | VIVA_TREE_NODE_LOADING, 0.0f},
    {"docs", 7u, 0u, VIVA_TREE_NODE_BRANCH, 0.0f},
    {"src", 1u, 0u, VIVA_TREE_NODE_BRANCH | VIVA_TREE_NODE_EXPANDED, 0.0f},
    {"ui", 3u, 1u, VIVA_TREE_NODE_BRANCH | VIVA_TREE_NODE_EXPANDED, 0.0f},
    {"new.go", 11u, 3u, 0u, 0.0f},
    {"main.go", 2u, 1u, 0u, 0.0f},
    {"tree.go", 4u, 3u, VIVA_TREE_NODE_SELECTED, 0.0f},
    {"tree_paint.go", 5u, 3u, 0u, 0.0f},
    {"README.md", 6u, 0u, 0u, 32.0f},
    {"disabled.txt", 9u, 0u, VIVA_TREE_NODE_DISABLED, 0.0f},
};

static VivaStatus apply_model(TreeClient *c, VivaCtx ctx, uint32_t handle, uint32_t variant) {
    if (variant == 2u) {
        enum { LONG_COUNT = 60 };
        VivaTreeNode nodes[LONG_COUNT];
        VivaStr labels[LONG_COUNT];
        char texts[LONG_COUNT][20];
        uint32_t i;
        for (i = 0; i < LONG_COUNT; i++) {
            (void)snprintf(texts[i], sizeof texts[i], "item %u", i + 1u);
            labels[i] = tree_str(texts[i], (uint32_t)strlen(texts[i]));
            memset(&nodes[i], 0, sizeof nodes[i]);
            nodes[i].label = &labels[i];
            nodes[i].key = i + 1u;
            nodes[i].parent = 0u;
            nodes[i].flags = (i == 0u) ? VIVA_TREE_NODE_SELECTED : 0u;
        }
        return viva_tree_set_nodes(c->call, ctx, handle, nodes, LONG_COUNT);
    } else {
        const NodeSpec *specs = variant == 1u ? reordered_nodes : file_tree_nodes;
        size_t count = variant == 1u ? sizeof reordered_nodes / sizeof reordered_nodes[0]
                                     : sizeof file_tree_nodes / sizeof file_tree_nodes[0];
        VivaTreeNode nodes[16];
        VivaStr labels[16];
        size_t i;
        for (i = 0; i < count; i++) {
            labels[i] = tree_str(specs[i].label, (uint32_t)strlen(specs[i].label));
            memset(&nodes[i], 0, sizeof nodes[i]);
            nodes[i].label = &labels[i];
            nodes[i].key = specs[i].key;
            nodes[i].parent = specs[i].parent;
            nodes[i].flags = specs[i].flags;
            nodes[i].height = specs[i].height;
        }
        return viva_tree_set_nodes(c->call, ctx, handle, nodes, (uint32_t)count);
    }
}

static VivaStatus run_pending_action(TreeClient *c, VivaCtx ctx) {
    VivaStatus st = VIVA_OK;
    switch (c->pending_op) {
    case ACTION_SET_EXPANDED:
        st = viva_tree_set_expanded(c->call, ctx, c->handle, c->pending_key, c->pending_arg);
        break;
    case ACTION_SELECT:
        st = viva_tree_select(c->call, ctx, c->handle, c->pending_key);
        break;
    case ACTION_FOCUS:
        st = viva_tree_focus(c->call, ctx, c->handle, c->pending_key, c->pending_arg);
        break;
    case ACTION_SCROLL_TO:
        st = viva_tree_scroll_to(c->call, ctx, c->handle, c->pending_key, c->pending_arg);
        break;
    case ACTION_UPDATE_LABEL: {
        VivaTreeUpdateNodeArgs u;
        VivaStr label = tree_str(c->pending_label, (uint32_t)strlen(c->pending_label));
        memset(&u, 0, sizeof u);
        u.size = (uint32_t)sizeof u;
        u.mask = VIVA_TREE_UPDATE_LABEL;
        u.handle = c->handle;
        u.key = c->pending_key;
        u.label = &label;
        st = viva_tree_update_node(c->call, ctx, &u);
        break;
    }
    case ACTION_UPDATE_FLAGS: {
        VivaTreeUpdateNodeArgs u;
        memset(&u, 0, sizeof u);
        u.size = (uint32_t)sizeof u;
        u.mask = VIVA_TREE_UPDATE_FLAGS;
        u.handle = c->handle;
        u.key = c->pending_key;
        u.flags = c->pending_arg;
        st = viva_tree_update_node(c->call, ctx, &u);
        break;
    }
    case ACTION_UPDATE_HEIGHT: {
        VivaTreeUpdateNodeArgs u;
        float h = 0.0f;
        memcpy(&h, &c->pending_height_bits, sizeof h);
        memset(&u, 0, sizeof u);
        u.size = (uint32_t)sizeof u;
        u.mask = VIVA_TREE_UPDATE_HEIGHT;
        u.handle = c->handle;
        u.key = c->pending_key;
        u.height = h;
        st = viva_tree_update_node(c->call, ctx, &u);
        break;
    }
    case ACTION_RELEASE:
        st = viva_tree_release(c->call, ctx, c->handle);
        if (st == VIVA_OK) {
            c->handle = 0;
            c->do_not_create = 1u;
        }
        break;
    case ACTION_QUERY_STATE: {
        VivaTreeState state;
        memset(&state, 0, sizeof state);
        st = viva_tree_state(c->call, ctx, c->handle, &state);
        if (st == VIVA_OK) {
            c->last_state = state;
        }
        break;
    }
    default:
        break;
    }
    c->pending_op = ACTION_NONE;
    c->last_action_status = st;
    return st;
}

static VivaStatus VIVA_CALL file_tree_children(VivaCtx ctx, void *user) {
    TreeClient *c = (TreeClient *)user;
    VivaLayoutArgs l = tree_layout(VIVA_LAYOUT_GROW);
    VivaTreeState state;
    VivaStatus st;
    l.grow = 1.0f;
    if ((st = viva_layout(c->call, ctx, &l)) != VIVA_OK) {
        return st;
    }
    memset(&state, 0, sizeof state);
    st = viva_tree_declare(c->call, ctx, 1u, c->handle, &state);
    c->last_declare_status = st;
    if (st == VIVA_OK) {
        c->last_state = state;
        if ((state.flags & VIVA_TREE_STATE_TOGGLED) != 0u) {
            c->last_toggled_event = state.toggled_key;
        }
        if ((state.flags & VIVA_TREE_STATE_CHOSEN) != 0u) {
            c->last_chosen_event = state.chosen_key;
        }
    }
    return st;
}

static VivaStatus draw_file_tree(TreeClient *c, VivaCtx ctx) {
    VivaLayoutArgs l;
    VivaStatus st;
    if (c->handle == 0 && c->do_not_create == 0) {
        VivaTreeCreateArgs ca;
        memset(&ca, 0, sizeof ca);
        ca.size = (uint32_t)sizeof ca;
        ca.mask = VIVA_TREE_CREATE_ROW_HEIGHT | VIVA_TREE_CREATE_INDENT |
                  VIVA_TREE_CREATE_SELECTED_COLOR | VIVA_TREE_CREATE_SELECTED_FOREGROUND;
        ca.row_height = 24.0f;
        ca.indent = 18.0f;
        ca.selected_color = tree_color(50u, 100u, 200u, 255u);
        ca.selected_foreground = tree_color(255u, 255u, 255u, 255u);
        st = viva_tree_create(c->call, ctx, &ca, &c->handle);
        if (st != VIVA_OK) {
            c->last_action_status = st;
            return st;
        }
        c->need_model = 1u;
    }
    if (c->handle != 0 && c->need_model != 0) {
        st = apply_model(c, ctx, c->handle, c->model_variant);
        if (st != VIVA_OK) {
            c->last_action_status = st;
            return st;
        }
        c->need_model = 0u;
    }
    if (c->handle != 0 && c->pending_op != ACTION_NONE) {
        (void)run_pending_action(c, ctx);
    }
    if (c->handle == 0) {
        return VIVA_OK;
    }
    l = tree_layout(VIVA_LAYOUT_WIDTH | VIVA_LAYOUT_HEIGHT);
    l.width = 300.0f;
    l.height = 240.0f;
    if ((st = viva_layout(c->call, ctx, &l)) != VIVA_OK) {
        return st;
    }
    return viva_column(c->call, ctx, 1u, 0.0f, 0.0f, file_tree_children, c);
}

/* ---- validation probes -------------------------------------------------- */

static VivaStatus raw_create(TreeClient *c, VivaCtx ctx, VivaTreeCreateArgs *args, uint64_t *out) {
    return c->call(ctx, VIVA_OP_TREE_CREATE, args, out);
}

static void run_tree_probe(TreeClient *c, VivaCtx ctx) {
    uint32_t n = 0;
    VivaTreeCreateArgs ca;
    VivaTreeHandleArgs ha;
    VivaTreeSetNodesArgs sn;
    VivaTreeUpdateNodeArgs un;
    VivaTreeSetExpandedArgs ex;
    VivaTreeSelectArgs se;
    VivaTreeFocusArgs fo;
    VivaTreeScrollToArgs sc;
    VivaTreeNode nodes[160];
    VivaStr labels[160];
    static char big[4097];
    VivaTreeNode deep[33];
    VivaStr deep_labels[33];
    char deep_text[33][8];
    uint64_t h = 0;
    uint64_t handles[12];
    uint32_t i;

#define TREE_PROBE(expr)                                                       \
    do {                                                                       \
        VivaStatus probe_st = (VivaStatus)(expr);                              \
        if (n < TREE_PROBE_MAX) {                                              \
            c->probe_status[n++] = probe_st;                                   \
        }                                                                      \
    } while (0)

    if (c->probe == 2u) {
        uint64_t prev = c->previous_handle;
        VivaTreeState state;
        memset(&state, 0, sizeof state);
        ha = (VivaTreeHandleArgs){(uint32_t)sizeof ha, 0u, prev};
        TREE_PROBE(c->call(ctx, VIVA_OP_TREE_STATE, &ha, &state));
        nodes[0].label = &labels[0];
        labels[0] = TREE_STR("stale");
        memset(&nodes[0], 0, sizeof nodes[0]);
        nodes[0].label = &labels[0];
        nodes[0].key = 1u;
        sn = (VivaTreeSetNodesArgs){(uint32_t)sizeof sn, 0u, prev, 1u, 0u, nodes};
        TREE_PROBE(c->call(ctx, VIVA_OP_TREE_SET_NODES, &sn, NULL));
        TREE_PROBE(viva_tree_release(c->call, ctx, prev));
        TREE_PROBE(viva_tree_declare(c->call, ctx, 1u, prev, &state));
        memset(&ca, 0, sizeof ca);
        ca.size = (uint32_t)sizeof ca;
        TREE_PROBE(viva_tree_create(c->call, ctx, &ca, &h));
        TREE_PROBE(viva_tree_release(c->call, ctx, h));
        return;
    }

    memset(big, 'a', sizeof big);
    big[sizeof big - 1] = '\0';
    /* 0..6: create argument validation */
    TREE_PROBE(raw_create(c, ctx, NULL, &h));
    ca = (VivaTreeCreateArgs){0};
    ca.size = (uint32_t)(sizeof ca - 4);
    TREE_PROBE(raw_create(c, ctx, &ca, &h));
    ca.size = (uint32_t)sizeof ca;
    ca.mask = 1u << 31;
    TREE_PROBE(raw_create(c, ctx, &ca, &h));
    ca.mask = VIVA_TREE_CREATE_SELECTED_COLOR;
    ca.selected_color = tree_color(0u, 0u, 0u, 0u);
    ca.selected_color.token = VIVA_COLOR_TOKEN_MAX + 1u;
    TREE_PROBE(raw_create(c, ctx, &ca, &h));
    ca.mask = VIVA_TREE_CREATE_ROW_HEIGHT;
    ca.row_height = (float)NAN;
    TREE_PROBE(raw_create(c, ctx, &ca, &h));
    ca.mask = VIVA_TREE_CREATE_INDENT;
    ca.indent = -1.0f;
    TREE_PROBE(raw_create(c, ctx, &ca, &h));
    ca = (VivaTreeCreateArgs){0};
    ca.size = (uint32_t)sizeof ca;
    TREE_PROBE(raw_create(c, ctx, &ca, NULL));
    /* 7: valid create */
    TREE_PROBE(raw_create(c, ctx, &ca, &h));
    /* 8..13: release argument validation and handle checks */
    TREE_PROBE(c->call(ctx, VIVA_OP_TREE_RELEASE, NULL, NULL));
    ha = (VivaTreeHandleArgs){0};
    ha.size = (uint32_t)(sizeof ha - 4);
    TREE_PROBE(c->call(ctx, VIVA_OP_TREE_RELEASE, &ha, NULL));
    TREE_PROBE(viva_tree_release(c->call, ctx, 0u));
    ha = (VivaTreeHandleArgs){(uint32_t)sizeof ha, 3u, h};
    TREE_PROBE(c->call(ctx, VIVA_OP_TREE_RELEASE, &ha, NULL));
    TREE_PROBE(viva_tree_release(c->call, ctx, h));
    TREE_PROBE(viva_tree_release(c->call, ctx, h));
    /* 14..18: state argument validation and empty snapshot */
    TREE_PROBE(c->call(ctx, VIVA_OP_TREE_STATE, NULL, &c->probe_state0));
    TREE_PROBE(viva_tree_state(c->call, ctx, 0u, &c->probe_state0));
    ha = (VivaTreeHandleArgs){(uint32_t)sizeof ha, 0u, h};
    TREE_PROBE(c->call(ctx, VIVA_OP_TREE_STATE, &ha, &c->probe_state0));
    memset(&ca, 0, sizeof ca);
    ca.size = (uint32_t)sizeof ca;
    TREE_PROBE(raw_create(c, ctx, &ca, &h));
    ha = (VivaTreeHandleArgs){(uint32_t)sizeof ha, 0u, h};
    TREE_PROBE(c->call(ctx, VIVA_OP_TREE_STATE, &ha, NULL));
    TREE_PROBE(viva_tree_state(c->call, ctx, h, &c->probe_state0));

    /* 19..27: set_nodes argument validation and simple model */
    TREE_PROBE(c->call(ctx, VIVA_OP_TREE_SET_NODES, NULL, NULL));
    sn = (VivaTreeSetNodesArgs){0};
    sn.size = (uint32_t)(sizeof sn - 4);
    TREE_PROBE(c->call(ctx, VIVA_OP_TREE_SET_NODES, &sn, NULL));
    sn = (VivaTreeSetNodesArgs){(uint32_t)sizeof sn, 1u, h, 0u, 0u, NULL};
    TREE_PROBE(c->call(ctx, VIVA_OP_TREE_SET_NODES, &sn, NULL));
    sn = (VivaTreeSetNodesArgs){(uint32_t)sizeof sn, 0u, h, 0u, 1u, NULL};
    TREE_PROBE(c->call(ctx, VIVA_OP_TREE_SET_NODES, &sn, NULL));
    sn = (VivaTreeSetNodesArgs){(uint32_t)sizeof sn, 0u, 0u, 0u, 0u, NULL};
    TREE_PROBE(c->call(ctx, VIVA_OP_TREE_SET_NODES, &sn, NULL));
    sn = (VivaTreeSetNodesArgs){(uint32_t)sizeof sn, 0u, h, 1u, 0u, NULL};
    TREE_PROBE(c->call(ctx, VIVA_OP_TREE_SET_NODES, &sn, NULL));
    sn = (VivaTreeSetNodesArgs){(uint32_t)sizeof sn, 0u, h, VIVA_TREE_MAX_NODES + 1u, 0u, nodes};
    TREE_PROBE(c->call(ctx, VIVA_OP_TREE_SET_NODES, &sn, NULL));
    labels[0] = TREE_STR("root");
    labels[1] = TREE_STR("child");
    memset(nodes, 0, sizeof nodes[0] * 2);
    nodes[0].label = &labels[0];
    nodes[0].key = 1u;
    nodes[1].label = &labels[1];
    nodes[1].key = 2u;
    nodes[1].parent = 1u;
    TREE_PROBE(viva_tree_set_nodes(c->call, ctx, h, nodes, 2u));
    TREE_PROBE(viva_tree_state(c->call, ctx, h, &c->probe_state1));

    /* 28..42: model validation, atomicity and limits */
    nodes[1].key = 1u;
    TREE_PROBE(viva_tree_set_nodes(c->call, ctx, h, nodes, 2u));
    nodes[1].key = 2u;
    nodes[1].parent = 99u;
    TREE_PROBE(viva_tree_set_nodes(c->call, ctx, h, nodes, 2u));
    nodes[1].parent = 1u;
    nodes[0].parent = 1u;
    TREE_PROBE(viva_tree_set_nodes(c->call, ctx, h, nodes, 1u));
    nodes[0].parent = 2u;
    nodes[1].parent = 1u;
    TREE_PROBE(viva_tree_set_nodes(c->call, ctx, h, nodes, 2u));
    for (i = 0; i < 33; i++) {
        (void)snprintf(deep_text[i], sizeof deep_text[i], "d%u", i);
        deep_labels[i] = tree_str(deep_text[i], (uint32_t)strlen(deep_text[i]));
        memset(&deep[i], 0, sizeof deep[i]);
        deep[i].label = &deep_labels[i];
        deep[i].key = i + 1u;
        deep[i].parent = i;
    }
    TREE_PROBE(viva_tree_set_nodes(c->call, ctx, h, deep, 33u));
    deep[32].parent = 31u;
    TREE_PROBE(viva_tree_set_nodes(c->call, ctx, h, deep, 32u));
    labels[2] = tree_str(big, 4097u);
    nodes[0] = (VivaTreeNode){&labels[2], 1u, 0u, 0u, 0u, 0.0f};
    TREE_PROBE(viva_tree_set_nodes(c->call, ctx, h, nodes, 1u));
    for (i = 0; i < 129; i++) {
        labels[3 + i] = tree_str(big, 4096u);
        nodes[i] = (VivaTreeNode){&labels[3 + i], i + 1u, 0u, 0u, 0u, 0.0f};
    }
    TREE_PROBE(viva_tree_set_nodes(c->call, ctx, h, nodes, 129u));
    labels[2] = tree_str(big, 4096u);
    nodes[0] = (VivaTreeNode){&labels[2], 1u, 0u, 0u, 0u, 0.0f};
    TREE_PROBE(viva_tree_set_nodes(c->call, ctx, h, nodes, 1u));
    labels[2] = tree_str("\xff", 1u);
    nodes[0] = (VivaTreeNode){&labels[2], 1u, 0u, 0u, 0u, 0.0f};
    TREE_PROBE(viva_tree_set_nodes(c->call, ctx, h, nodes, 1u));
    labels[2] = TREE_STR("reserved");
    nodes[0] = (VivaTreeNode){&labels[2], 1u, 0u, 0u, 1u, 0.0f};
    TREE_PROBE(viva_tree_set_nodes(c->call, ctx, h, nodes, 1u));
    nodes[0].reserved = 0u;
    nodes[0].flags = 1u << 31;
    TREE_PROBE(viva_tree_set_nodes(c->call, ctx, h, nodes, 1u));
    nodes[0].flags = 0u;
    nodes[0].height = (float)NAN;
    TREE_PROBE(viva_tree_set_nodes(c->call, ctx, h, nodes, 1u));
    nodes[0].height = VIVA_TREE_MAX_HEIGHT + 1.0f;
    TREE_PROBE(viva_tree_set_nodes(c->call, ctx, h, nodes, 1u));
    nodes[0].height = 0.0f;
    labels[0] = TREE_STR("kept");
    nodes[0] = (VivaTreeNode){&labels[0], 1u, 0u, 0u, 0u, 0.0f};
    TREE_PROBE(viva_tree_set_nodes(c->call, ctx, h, nodes, 1u));
    labels[1] = TREE_STR("dup");
    nodes[1] = (VivaTreeNode){&labels[1], 1u, 0u, 0u, 0u, 0.0f};
    TREE_PROBE(viva_tree_set_nodes(c->call, ctx, h, nodes, 2u));
    TREE_PROBE(viva_tree_state(c->call, ctx, h, &c->probe_state2));

    /* 43..60: update_node validation and effects */
    TREE_PROBE(c->call(ctx, VIVA_OP_TREE_UPDATE_NODE, NULL, NULL));
    un = (VivaTreeUpdateNodeArgs){0};
    un.size = (uint32_t)(sizeof un - 4);
    TREE_PROBE(c->call(ctx, VIVA_OP_TREE_UPDATE_NODE, &un, NULL));
    un = (VivaTreeUpdateNodeArgs){0};
    un.size = (uint32_t)sizeof un;
    un.reserved = 7u;
    TREE_PROBE(c->call(ctx, VIVA_OP_TREE_UPDATE_NODE, &un, NULL));
    un.reserved = 0u;
    un.mask = 1u << 31;
    TREE_PROBE(c->call(ctx, VIVA_OP_TREE_UPDATE_NODE, &un, NULL));
    un.mask = VIVA_TREE_UPDATE_LABEL;
    un.handle = 0u;
    TREE_PROBE(c->call(ctx, VIVA_OP_TREE_UPDATE_NODE, &un, NULL));
    un.handle = h;
    un.key = 99u;
    TREE_PROBE(c->call(ctx, VIVA_OP_TREE_UPDATE_NODE, &un, NULL));
    un.key = 1u;
    un.label = NULL;
    TREE_PROBE(c->call(ctx, VIVA_OP_TREE_UPDATE_NODE, &un, NULL));
    labels[2] = tree_str(big, 4097u);
    un.label = &labels[2];
    TREE_PROBE(c->call(ctx, VIVA_OP_TREE_UPDATE_NODE, &un, NULL));
    labels[2] = TREE_STR("renamed");
    un.label = &labels[2];
    TREE_PROBE(viva_tree_update_node(c->call, ctx, &un));
    un.mask = VIVA_TREE_UPDATE_FLAGS;
    un.flags = 1u << 31;
    TREE_PROBE(viva_tree_update_node(c->call, ctx, &un));
    un.flags = VIVA_TREE_NODE_SELECTED;
    un.key = 1u;
    TREE_PROBE(viva_tree_update_node(c->call, ctx, &un));
    un.mask = VIVA_TREE_UPDATE_HEIGHT;
    un.height = (float)NAN;
    TREE_PROBE(viva_tree_update_node(c->call, ctx, &un));
    un.height = VIVA_TREE_MAX_HEIGHT + 1.0f;
    TREE_PROBE(viva_tree_update_node(c->call, ctx, &un));
    un.height = 30.0f;
    TREE_PROBE(viva_tree_update_node(c->call, ctx, &un));
    un.mask = 0u;
    TREE_PROBE(viva_tree_update_node(c->call, ctx, &un));

    /* 61..68: set_expanded validation and effects */
    TREE_PROBE(c->call(ctx, VIVA_OP_TREE_SET_EXPANDED, NULL, NULL));
    ex = (VivaTreeSetExpandedArgs){0};
    ex.size = (uint32_t)(sizeof ex - 4);
    TREE_PROBE(c->call(ctx, VIVA_OP_TREE_SET_EXPANDED, &ex, NULL));
    ex = (VivaTreeSetExpandedArgs){(uint32_t)sizeof ex, 1u, h, 1u, 1u};
    TREE_PROBE(c->call(ctx, VIVA_OP_TREE_SET_EXPANDED, &ex, NULL));
    ex = (VivaTreeSetExpandedArgs){(uint32_t)sizeof ex, 0u, h, 99u, 1u};
    TREE_PROBE(viva_tree_set_expanded(c->call, ctx, h, 99u, 1u));
    TREE_PROBE(viva_tree_set_expanded(c->call, ctx, h, 1u, 2u));
    TREE_PROBE(viva_tree_set_expanded(c->call, ctx, h, 0u, 1u));
    TREE_PROBE(viva_tree_set_expanded(c->call, ctx, h, 1u, 0u));

    /* 69..76: select validation and effects */
    TREE_PROBE(c->call(ctx, VIVA_OP_TREE_SELECT, NULL, NULL));
    se = (VivaTreeSelectArgs){0};
    se.size = (uint32_t)(sizeof se - 4);
    TREE_PROBE(c->call(ctx, VIVA_OP_TREE_SELECT, &se, NULL));
    se = (VivaTreeSelectArgs){(uint32_t)sizeof se, 1u, h, 1u};
    TREE_PROBE(c->call(ctx, VIVA_OP_TREE_SELECT, &se, NULL));
    se = (VivaTreeSelectArgs){(uint32_t)sizeof se, 0u, h, 99u};
    TREE_PROBE(c->call(ctx, VIVA_OP_TREE_SELECT, &se, NULL));
    TREE_PROBE(viva_tree_select(c->call, ctx, h, 99u));
    TREE_PROBE(viva_tree_select(c->call, ctx, h, 0u));
    TREE_PROBE(viva_tree_select(c->call, ctx, h, 2u));

    /* 77..86: focus validation and pending focus */
    TREE_PROBE(c->call(ctx, VIVA_OP_TREE_FOCUS, NULL, NULL));
    fo = (VivaTreeFocusArgs){0};
    fo.size = (uint32_t)(sizeof fo - 4);
    TREE_PROBE(c->call(ctx, VIVA_OP_TREE_FOCUS, &fo, NULL));
    fo = (VivaTreeFocusArgs){(uint32_t)sizeof fo, 1u << 31, h, 1u, 0u};
    TREE_PROBE(c->call(ctx, VIVA_OP_TREE_FOCUS, &fo, NULL));
    fo = (VivaTreeFocusArgs){(uint32_t)sizeof fo, 0u, h, 1u, 3u};
    TREE_PROBE(c->call(ctx, VIVA_OP_TREE_FOCUS, &fo, NULL));
    TREE_PROBE(viva_tree_focus(c->call, ctx, h, 0u, 1u));
    TREE_PROBE(viva_tree_focus(c->call, ctx, h, 99u, 0u));
    TREE_PROBE(viva_tree_focus(c->call, ctx, h, 1u, VIVA_TREE_FOCUS_SCROLL));
    TREE_PROBE(viva_tree_focus(c->call, ctx, h, 0u, 0u));

    /* 87..95: scroll validation and pending scroll */
    TREE_PROBE(c->call(ctx, VIVA_OP_TREE_SCROLL_TO, NULL, NULL));
    sc = (VivaTreeScrollToArgs){0};
    sc.size = (uint32_t)(sizeof sc - 4);
    TREE_PROBE(c->call(ctx, VIVA_OP_TREE_SCROLL_TO, &sc, NULL));
    sc = (VivaTreeScrollToArgs){(uint32_t)sizeof sc, 0u, h, 1u, 5u};
    TREE_PROBE(c->call(ctx, VIVA_OP_TREE_SCROLL_TO, &sc, NULL));
    sc = (VivaTreeScrollToArgs){(uint32_t)sizeof sc, 0u, h, 1u, VIVA_TREE_SCROLL_NEAREST + 1u};
    TREE_PROBE(c->call(ctx, VIVA_OP_TREE_SCROLL_TO, &sc, NULL));
    TREE_PROBE(viva_tree_scroll_to(c->call, ctx, h, 0u, VIVA_TREE_SCROLL_START));
    TREE_PROBE(viva_tree_scroll_to(c->call, ctx, h, 0u, VIVA_TREE_SCROLL_END));
    TREE_PROBE(viva_tree_scroll_to(c->call, ctx, h, 99u, VIVA_TREE_SCROLL_START));
    TREE_PROBE(viva_tree_scroll_to(c->call, ctx, h, 1u, VIVA_TREE_SCROLL_NEAREST));

    /* 96..101: declare validation, pending focus rejection and valid declare */
    {
        VivaFocusArgs f;
        memset(&f, 0, sizeof f);
        f.size = (uint32_t)sizeof f;
        f.mask = VIVA_FOCUS_REQUEST;
        f.owner = c->owner;
        f.generation = c->generation;
        TREE_PROBE(viva_focus(c->call, ctx, &f));
    }
    TREE_PROBE(c->call(ctx, VIVA_OP_TREE_DECLARE, NULL, &c->probe_state3));
    TREE_PROBE(viva_tree_declare(c->call, ctx, 1u, 0u, &c->probe_state3));
    TREE_PROBE(viva_tree_declare(c->call, ctx, 1u, h, NULL));
    {
        /* Rejected declarations consume their modifiers. Arm a fresh focus
           request for the valid declaration below instead of depending on a
           request surviving the malformed declarations above. */
        VivaFocusArgs f = {0};
        f.size = (uint32_t)sizeof f;
        f.mask = VIVA_FOCUS_REQUEST;
        f.owner = c->owner;
        f.generation = c->generation;
        VivaStatus armed = viva_focus(c->call, ctx, &f);
        TREE_PROBE(armed == VIVA_OK
                       ? viva_tree_declare(c->call, ctx, 1u, h, &c->probe_state3)
                       : VIVA_ERR_INTERNAL);
    }
    TREE_PROBE(viva_tree_declare(c->call, ctx, 2u, h, &c->probe_state3));

    /* 102..126: resource limit and release cleanup */
    for (i = 0; i < 12; i++) {
        handles[i] = 0u;
    }
    TREE_PROBE(viva_tree_release(c->call, ctx, h));
    for (i = 0; i < VIVA_TREE_MAX_TREES; i++) {
        VivaTreeCreateArgs a;
        memset(&a, 0, sizeof a);
        a.size = (uint32_t)sizeof a;
        TREE_PROBE(viva_tree_create(c->call, ctx, &a, &handles[i]));
    }
    {
        VivaTreeCreateArgs a;
        memset(&a, 0, sizeof a);
        a.size = (uint32_t)sizeof a;
        TREE_PROBE(viva_tree_create(c->call, ctx, &a, &handles[VIVA_TREE_MAX_TREES]));
    }
    for (i = 0; i < VIVA_TREE_MAX_TREES; i++) {
        TREE_PROBE(viva_tree_release(c->call, ctx, handles[i]));
    }
    {
        VivaTreeCreateArgs a;
        memset(&a, 0, sizeof a);
        a.size = (uint32_t)sizeof a;
        TREE_PROBE(viva_tree_create(c->call, ctx, &a, &handles[0]));
        TREE_PROBE(viva_tree_release(c->call, ctx, handles[0]));
    }
    {
        VivaTreeState tmpstate;
        memset(&tmpstate, 0, sizeof tmpstate);
        TREE_PROBE(viva_tree_state(c->call, ctx, 0u, &tmpstate));
    }

#undef TREE_PROBE
}

/* ---- plugin lifecycle --------------------------------------------------- */

static VivaStatus VIVA_CALL tree_draw(VivaCtx ctx, void *instance) {
    TreeClient *c = (TreeClient *)instance;
    if (c == NULL || c->call == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    if (c->probe != 0u) {
        run_tree_probe(c, ctx);
        return VIVA_OK;
    }
    switch (c->scene) {
    case 1u:
        return draw_file_tree(c, ctx);
    default:
        return VIVA_OK;
    }
}

static VivaStatus VIVA_CALL tree_stop(void *instance) {
    TreeClient *c = (TreeClient *)instance;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    return VIVA_OK;
}

static VivaStatus VIVA_CALL tree_destroy(void *instance) {
    TreeClient *c = (TreeClient *)instance;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    free(c);
    return VIVA_OK;
}

static VivaPlugin tree_plugin;

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_plugin_open(VivaCall call, uint64_t host_abi, uint64_t owner,
                                               uint64_t generation, const VivaPlugin **out_plugin,
                                               void **out_instance) {
    uint32_t major = (uint32_t)(host_abi & 0xffffu);
    uint32_t minor = (uint32_t)((host_abi >> 16) & 0xffffu);
    uint32_t build = (uint32_t)((host_abi >> 32) & 0xffffu);
    TreeClient *c;

    if (call == NULL || out_plugin == NULL || out_instance == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    if (major != VIVA_ABI_MAJOR || minor != VIVA_ABI_MINOR || build != VIVA_BUILD_ID) {
        return VIVA_ERR_INCOMPATIBLE;
    }
    c = (TreeClient *)calloc(1, sizeof *c);
    if (c == NULL) {
        return VIVA_ERR_INTERNAL;
    }
    c->call = call;
    c->owner = owner;
    c->generation = generation;
    tree_plugin = (VivaPlugin){
        VIVA_ABI_MAJOR,
        VIVA_ABI_MINOR,
        (uint32_t)sizeof(VivaPlugin),
        VIVA_BUILD_ID,
        0u,
        tree_draw,
        tree_stop,
        tree_destroy,
    };
    *out_plugin = &tree_plugin;
    *out_instance = c;
    return VIVA_OK;
}

/* ---- host test controls ------------------------------------------------- */

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_tree_client_set_scene(void *instance, uint32_t scene) {
    TreeClient *c = (TreeClient *)instance;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->scene = scene;
    c->probe = 0u;
    return viva_request_redraw(c->call, c->owner, c->generation);
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_tree_client_set_probe(void *instance, uint32_t probe) {
    TreeClient *c = (TreeClient *)instance;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->probe = probe;
    memset(c->probe_status, 0, sizeof c->probe_status);
    return viva_request_redraw(c->call, c->owner, c->generation);
}

VIVA_PLUGIN_EXPORT int32_t VIVA_CALL viva_tree_client_probe_status(void *instance, uint32_t index) {
    TreeClient *c = (TreeClient *)instance;
    if (c == NULL || index >= TREE_PROBE_MAX) {
        return (int32_t)VIVA_ERR_INVALID_ARG;
    }
    return (int32_t)c->probe_status[index];
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_tree_client_probe_state(void *instance, uint32_t which,
                                                           VivaTreeState *out) {
    TreeClient *c = (TreeClient *)instance;
    const VivaTreeState *src;
    if (c == NULL || out == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    switch (which) {
    case 0u:
        src = &c->probe_state0;
        break;
    case 1u:
        src = &c->probe_state1;
        break;
    case 2u:
        src = &c->probe_state2;
        break;
    default:
        src = &c->probe_state3;
        break;
    }
    *out = *src;
    return VIVA_OK;
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_tree_client_set_previous_handle(void *instance, uint64_t handle) {
    TreeClient *c = (TreeClient *)instance;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->previous_handle = handle;
    return VIVA_OK;
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_tree_client_set_model(void *instance, uint32_t variant) {
    TreeClient *c = (TreeClient *)instance;
    if (c == NULL || variant > 2u) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->model_variant = variant;
    c->need_model = 1u;
    return viva_request_redraw(c->call, c->owner, c->generation);
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_tree_client_set_expanded(void *instance, uint32_t key,
                                                            uint32_t expanded) {
    TreeClient *c = (TreeClient *)instance;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->pending_op = ACTION_SET_EXPANDED;
    c->pending_key = key;
    c->pending_arg = expanded;
    c->last_action_status = VIVA_OK;
    return viva_request_redraw(c->call, c->owner, c->generation);
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_tree_client_select(void *instance, uint32_t key) {
    TreeClient *c = (TreeClient *)instance;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->pending_op = ACTION_SELECT;
    c->pending_key = key;
    c->pending_arg = 0u;
    c->last_action_status = VIVA_OK;
    return viva_request_redraw(c->call, c->owner, c->generation);
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_tree_client_focus(void *instance, uint32_t key, uint32_t flags) {
    TreeClient *c = (TreeClient *)instance;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->pending_op = ACTION_FOCUS;
    c->pending_key = key;
    c->pending_arg = flags;
    c->last_action_status = VIVA_OK;
    return viva_request_redraw(c->call, c->owner, c->generation);
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_tree_client_scroll_to(void *instance, uint32_t key,
                                                         uint32_t align) {
    TreeClient *c = (TreeClient *)instance;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->pending_op = ACTION_SCROLL_TO;
    c->pending_key = key;
    c->pending_arg = align;
    c->last_action_status = VIVA_OK;
    return viva_request_redraw(c->call, c->owner, c->generation);
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_tree_client_update_label(void *instance, uint32_t key,
                                                            const char *label) {
    TreeClient *c = (TreeClient *)instance;
    if (c == NULL || label == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->pending_op = ACTION_UPDATE_LABEL;
    c->pending_key = key;
    c->pending_arg = 0u;
    (void)snprintf(c->pending_label, sizeof c->pending_label, "%s", label);
    c->last_action_status = VIVA_OK;
    return viva_request_redraw(c->call, c->owner, c->generation);
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_tree_client_update_flags(void *instance, uint32_t key,
                                                            uint32_t flags) {
    TreeClient *c = (TreeClient *)instance;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->pending_op = ACTION_UPDATE_FLAGS;
    c->pending_key = key;
    c->pending_arg = flags;
    c->last_action_status = VIVA_OK;
    return viva_request_redraw(c->call, c->owner, c->generation);
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_tree_client_update_height(void *instance, uint32_t key,
                                                             uint32_t height_bits) {
    TreeClient *c = (TreeClient *)instance;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->pending_op = ACTION_UPDATE_HEIGHT;
    c->pending_key = key;
    c->pending_arg = 0u;
    c->pending_height_bits = height_bits;
    c->last_action_status = VIVA_OK;
    return viva_request_redraw(c->call, c->owner, c->generation);
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_tree_client_release(void *instance) {
    TreeClient *c = (TreeClient *)instance;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->pending_op = ACTION_RELEASE;
    c->pending_key = 0u;
    c->pending_arg = 0u;
    c->last_action_status = VIVA_OK;
    return viva_request_redraw(c->call, c->owner, c->generation);
}

VIVA_PLUGIN_EXPORT uint64_t VIVA_CALL viva_tree_client_handle(void *instance) {
    TreeClient *c = (TreeClient *)instance;
    if (c == NULL) {
        return 0u;
    }
    return c->handle;
}

VIVA_PLUGIN_EXPORT int32_t VIVA_CALL viva_tree_client_last_action_status(void *instance) {
    TreeClient *c = (TreeClient *)instance;
    if (c == NULL) {
        return (int32_t)VIVA_ERR_INVALID_ARG;
    }
    return (int32_t)c->last_action_status;
}

VIVA_PLUGIN_EXPORT int32_t VIVA_CALL viva_tree_client_last_declare_status(void *instance) {
    TreeClient *c = (TreeClient *)instance;
    if (c == NULL) {
        return (int32_t)VIVA_ERR_INVALID_ARG;
    }
    return (int32_t)c->last_declare_status;
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_tree_client_state(void *instance, VivaTreeState *out) {
    TreeClient *c = (TreeClient *)instance;
    if (c == NULL || out == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    *out = c->last_state;
    return VIVA_OK;
}

VIVA_PLUGIN_EXPORT uint32_t VIVA_CALL viva_tree_client_last_toggled_event(void *instance) {
    TreeClient *c = (TreeClient *)instance;
    if (c == NULL) {
        return 0u;
    }
    return c->last_toggled_event;
}

VIVA_PLUGIN_EXPORT uint32_t VIVA_CALL viva_tree_client_last_chosen_event(void *instance) {
    TreeClient *c = (TreeClient *)instance;
    if (c == NULL) {
        return 0u;
    }
    return c->last_chosen_event;
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_tree_client_query_state(void *instance) {
    TreeClient *c = (TreeClient *)instance;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->pending_op = ACTION_QUERY_STATE;
    c->pending_key = 0u;
    c->pending_arg = 0u;
    c->last_action_status = VIVA_OK;
    return viva_request_redraw(c->call, c->owner, c->generation);
}
