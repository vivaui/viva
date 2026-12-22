package capigen

const treeHelpers = `static inline VivaStatus viva_tree_create(VivaCall call, VivaCtx ctx, const VivaTreeCreateArgs *args,
                                          uint64_t *handle) {
    return call(ctx, VIVA_OP_TREE_CREATE, args, handle);
}

static inline VivaStatus viva_tree_release(VivaCall call, VivaCtx ctx, uint64_t handle) {
    VivaTreeHandleArgs args = {{init VivaTreeHandleArgs size=(uint32_t)sizeof(VivaTreeHandleArgs), reserved=0u, handle=handle}};
    return call(ctx, VIVA_OP_TREE_RELEASE, &args, NULL);
}

static inline VivaStatus viva_tree_set_nodes(VivaCall call, VivaCtx ctx, uint64_t handle,
                                             const VivaTreeNode *nodes, uint32_t count) {
    VivaTreeSetNodesArgs args = {{init VivaTreeSetNodesArgs size=(uint32_t)sizeof(VivaTreeSetNodesArgs), reserved=0u, handle=handle, node_count=count, reserved2=0u, nodes=nodes}};
    return call(ctx, VIVA_OP_TREE_SET_NODES, &args, NULL);
}

static inline VivaStatus viva_tree_update_node(VivaCall call, VivaCtx ctx, const VivaTreeUpdateNodeArgs *args) {
    return call(ctx, VIVA_OP_TREE_UPDATE_NODE, args, NULL);
}

static inline VivaStatus viva_tree_set_expanded(VivaCall call, VivaCtx ctx, uint64_t handle,
                                                uint32_t key, uint32_t expanded) {
    VivaTreeSetExpandedArgs args = {{init VivaTreeSetExpandedArgs size=(uint32_t)sizeof(VivaTreeSetExpandedArgs), reserved=0u, handle=handle, key=key, expanded=expanded}};
    return call(ctx, VIVA_OP_TREE_SET_EXPANDED, &args, NULL);
}

static inline VivaStatus viva_tree_select(VivaCall call, VivaCtx ctx, uint64_t handle, uint32_t key) {
    VivaTreeSelectArgs args = {{init VivaTreeSelectArgs size=(uint32_t)sizeof(VivaTreeSelectArgs), reserved=0u, handle=handle, key=key}};
    return call(ctx, VIVA_OP_TREE_SELECT, &args, NULL);
}

static inline VivaStatus viva_tree_focus(VivaCall call, VivaCtx ctx, uint64_t handle,
                                         uint32_t key, uint32_t flags) {
    VivaTreeFocusArgs args = {{init VivaTreeFocusArgs size=(uint32_t)sizeof(VivaTreeFocusArgs), flags=flags, handle=handle, key=key, reserved=0u}};
    return call(ctx, VIVA_OP_TREE_FOCUS, &args, NULL);
}

static inline VivaStatus viva_tree_scroll_to(VivaCall call, VivaCtx ctx, uint64_t handle,
                                             uint32_t key, uint32_t align) {
    VivaTreeScrollToArgs args = {{init VivaTreeScrollToArgs size=(uint32_t)sizeof(VivaTreeScrollToArgs), align=align, handle=handle, key=key, reserved=0u}};
    return call(ctx, VIVA_OP_TREE_SCROLL_TO, &args, NULL);
}

static inline VivaStatus viva_tree_declare(VivaCall call, VivaCtx ctx, uint32_t key, uint64_t handle,
                                           VivaTreeState *state) {
    VivaTreeDeclareArgs args = {{init VivaTreeDeclareArgs size=(uint32_t)sizeof(VivaTreeDeclareArgs), key=key, handle=handle}};
    return call(ctx, VIVA_OP_TREE_DECLARE, &args, state);
}

static inline VivaStatus viva_tree_state(VivaCall call, VivaCtx ctx, uint64_t handle, VivaTreeState *state) {
    VivaTreeHandleArgs args = {{init VivaTreeHandleArgs size=(uint32_t)sizeof(VivaTreeHandleArgs), reserved=0u, handle=handle}};
    return call(ctx, VIVA_OP_TREE_STATE, &args, state);
}

`
