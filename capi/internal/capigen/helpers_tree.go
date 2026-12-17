package capigen

const treeHelpers = `static inline VivaStatus viva_tree_create(VivaCall call, VivaCtx ctx, const VivaTreeCreateArgs *args,
                                          uint64_t *handle) {
    return call(ctx, VIVA_OP_TREE_CREATE, args, handle);
}

static inline VivaStatus viva_tree_release(VivaCall call, VivaCtx ctx, uint64_t handle) {
    VivaTreeHandleArgs args = {(uint32_t)sizeof(VivaTreeHandleArgs), 0u, handle};
    return call(ctx, VIVA_OP_TREE_RELEASE, &args, NULL);
}

static inline VivaStatus viva_tree_set_nodes(VivaCall call, VivaCtx ctx, uint64_t handle,
                                             const VivaTreeNode *nodes, uint32_t count) {
    VivaTreeSetNodesArgs args = {(uint32_t)sizeof(VivaTreeSetNodesArgs), 0u, handle, count, 0u, nodes};
    return call(ctx, VIVA_OP_TREE_SET_NODES, &args, NULL);
}

static inline VivaStatus viva_tree_update_node(VivaCall call, VivaCtx ctx, const VivaTreeUpdateNodeArgs *args) {
    return call(ctx, VIVA_OP_TREE_UPDATE_NODE, args, NULL);
}

static inline VivaStatus viva_tree_set_expanded(VivaCall call, VivaCtx ctx, uint64_t handle,
                                                uint32_t key, uint32_t expanded) {
    VivaTreeSetExpandedArgs args = {(uint32_t)sizeof(VivaTreeSetExpandedArgs), 0u, handle, key, expanded};
    return call(ctx, VIVA_OP_TREE_SET_EXPANDED, &args, NULL);
}

static inline VivaStatus viva_tree_select(VivaCall call, VivaCtx ctx, uint64_t handle, uint32_t key) {
    VivaTreeSelectArgs args = {(uint32_t)sizeof(VivaTreeSelectArgs), 0u, handle, key};
    return call(ctx, VIVA_OP_TREE_SELECT, &args, NULL);
}

static inline VivaStatus viva_tree_focus(VivaCall call, VivaCtx ctx, uint64_t handle,
                                         uint32_t key, uint32_t flags) {
    VivaTreeFocusArgs args = {(uint32_t)sizeof(VivaTreeFocusArgs), flags, handle, key, 0u};
    return call(ctx, VIVA_OP_TREE_FOCUS, &args, NULL);
}

static inline VivaStatus viva_tree_scroll_to(VivaCall call, VivaCtx ctx, uint64_t handle,
                                             uint32_t key, uint32_t align) {
    VivaTreeScrollToArgs args = {(uint32_t)sizeof(VivaTreeScrollToArgs), align, handle, key, 0u};
    return call(ctx, VIVA_OP_TREE_SCROLL_TO, &args, NULL);
}

static inline VivaStatus viva_tree_declare(VivaCall call, VivaCtx ctx, uint32_t key, uint64_t handle,
                                           VivaTreeState *state) {
    VivaTreeDeclareArgs args = {(uint32_t)sizeof(VivaTreeDeclareArgs), key, handle};
    return call(ctx, VIVA_OP_TREE_DECLARE, &args, state);
}

static inline VivaStatus viva_tree_state(VivaCall call, VivaCtx ctx, uint64_t handle, VivaTreeState *state) {
    VivaTreeHandleArgs args = {(uint32_t)sizeof(VivaTreeHandleArgs), 0u, handle};
    return call(ctx, VIVA_OP_TREE_STATE, &args, state);
}

`
