#include "viva.h"
#include <stdlib.h>

typedef struct Client {
    VivaCall call;
    uint64_t owner, generation, tree;
    uint32_t kind, mode, calls, bad;
} Client;
static VivaStatus VIVA_CALL paint(VivaCtx ctx, uint64_t owner, uint64_t generation, const VivaPaintInfo *info, void *user) {
    Client *c = user;
    (void)ctx; (void)owner; (void)generation;
    c->calls++;
    if (info->width != 200 || info->height != 90) c->bad++;
    return VIVA_OK;
}
static VivaStatus VIVA_CALL children(VivaCtx ctx, void *user) {
    Client *c = user;
    if ((c->mode == 2 || c->mode == 4)) return VIVA_OK;
    uint32_t clicked;
    return viva_button(c->call, ctx, 1, "child", 5, &clicked);
}
static VivaStatus VIVA_CALL row(VivaCtx ctx, void *user, uint32_t index, uint32_t key) {
    (void)index; (void)key;
    return children(ctx, user);
}
static VivaStatus VIVA_CALL layout(VivaCtx ctx, uint64_t owner, uint64_t generation, VivaLayoutInfo *info, void *user) {
    (void)ctx; (void)owner; (void)generation; (void)user;
    info->result = 0; return VIVA_OK;
}
static VivaStatus VIVA_CALL draw(VivaCtx ctx, void *user) {
    Client *c = user; VivaStatus st;
    if (c->kind == 2 && !c->tree) {
        VivaTreeCreateArgs a = {0}; a.size = sizeof a;
        st = viva_tree_create(c->call, ctx, &a, &c->tree); if (st) return st;
    }
    VivaLayoutArgs dims = {0}; dims.size = sizeof dims;
    dims.mask = VIVA_LAYOUT_WIDTH | VIVA_LAYOUT_HEIGHT; dims.width = 200; dims.height = 90;
    st = viva_layout(c->call, ctx, &dims); if (st) return st;
    if ((c->mode == 1 || c->mode == 4)) {

        st = viva_tooltip(c->call, ctx, 0, "tip", 3); if (st) return st;
    } else {
        VivaDrawArgs a = {0}; a.size = sizeof a; a.on_paint = paint; a.user = c; a.owner = c->owner; a.generation = c->generation;
        st = viva_draw(c->call, ctx, &a); if (st) return st;
    }
    if (c->kind == 0) {
        VivaScrollArgs a = {0}; a.size = c->mode == 3 ? 0 : sizeof a; a.key = 10; a.children = children; a.user = c;
        st = viva_scroll(c->call, ctx, &a, NULL);
    } else if (c->kind == 1) {
        VivaListArgs a = {0}; a.size = c->mode == 3 ? 0 : sizeof a; a.key = 10; a.row_count = 1; a.row_height = 30; a.row_callback = row; a.user = c;
        st = viva_list(c->call, ctx, &a);
    } else if (c->kind == 2) {
        VivaTreeState out = {0}; st = viva_tree_declare(c->call, ctx, 10, c->mode == 3 ? 0 : c->tree, &out);
    } else if (c->kind == 3) {
        VivaTableArgs a = {0}; a.size = c->mode == 3 ? 0 : sizeof a; a.key = 10; a.column_count = 1;
        st = viva_table_begin(c->call, ctx, &a);
        if (!st) {
            VivaTableColumnArgs col = {0}; col.size = sizeof col; col.key = 1; col.width = 100;
            st = viva_table_column(c->call, ctx, &col);
            if (!st) { VivaTableOut out = {0}; st = viva_table_end(c->call, ctx, &out); }
        }
    } else {
        VivaCustomLayoutArgs a = {0}; a.size = c->mode == 3 ? 0 : sizeof a; a.key = 10; a.children = children; a.children_user = c;
        a.on_layout = layout; a.owner = c->owner; a.generation = c->generation;
        st = viva_custom_layout(c->call, ctx, &a);
    }
    if (c->mode == 1 || c->mode == 3 || c->mode == 4) { if (st != VIVA_ERR_INVALID_ARG) return VIVA_ERR_INTERNAL; }
    else if (st) return st;
    uint32_t clicked;
    return viva_button(c->call, ctx, 20, "sibling", 7, &clicked);
}
static VivaStatus VIVA_CALL stop(void *user) { (void)user; return VIVA_OK; }
static VivaStatus VIVA_CALL destroy(void *user) { free(user); return VIVA_OK; }
VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_plugin_open(VivaCall call, uint64_t abi, uint64_t owner, uint64_t generation, const VivaPlugin **plugin, void **instance) {
    (void)abi; Client *c = calloc(1, sizeof *c); if (!c) return VIVA_ERR_INTERNAL;
    c->call = call; c->owner = owner; c->generation = generation;
    static VivaPlugin p = {VIVA_ABI_MAJOR, VIVA_ABI_MINOR, sizeof(VivaPlugin), VIVA_BUILD_ID, 0, draw, stop, destroy};
    *plugin = &p; *instance = c; return VIVA_OK;
}
VIVA_PLUGIN_EXPORT int32_t VIVA_CALL configure(void *user, uint32_t kind, uint64_t mode) { Client *c = user; c->kind = kind; c->mode = (uint32_t)mode; return 0; }
VIVA_PLUGIN_EXPORT int32_t VIVA_CALL result(void *user, uint32_t which, uint64_t unused) { Client *c = user; (void)unused; return which ? (int32_t)c->bad : (int32_t)c->calls; }
