package capigen

const tableHelpers = `static inline VivaStatus viva_table_begin(VivaCall call, VivaCtx ctx, const VivaTableArgs *table) {
    return call(ctx, VIVA_OP_TABLE_BEGIN, table, NULL);
}

static inline VivaStatus viva_table_column(VivaCall call, VivaCtx ctx, const VivaTableColumnArgs *column) {
    return call(ctx, VIVA_OP_TABLE_COLUMN, column, NULL);
}

static inline VivaStatus viva_table_row(VivaCall call, VivaCtx ctx, const VivaTableRowArgs *row) {
    return call(ctx, VIVA_OP_TABLE_ROW, row, NULL);
}

static inline VivaStatus viva_table_end(VivaCall call, VivaCtx ctx, VivaTableOut *state) {
    VivaTableEndArgs args = {{init VivaTableEndArgs size=(uint32_t)sizeof(VivaTableEndArgs), reserved=0u}};
    return call(ctx, VIVA_OP_TABLE_END, &args, state);
}

static inline VivaStatus viva_table_select(VivaCall call, VivaCtx ctx, const VivaTableSelectArgs *select) {
    return call(ctx, VIVA_OP_TABLE_SELECT, select, NULL);
}

static inline VivaStatus viva_table_sort(VivaCall call, VivaCtx ctx, const VivaTableSortArgs *sort) {
    return call(ctx, VIVA_OP_TABLE_SORT, sort, NULL);
}

static inline VivaStatus viva_table_focus(VivaCall call, VivaCtx ctx, const VivaTableFocusArgs *focus) {
    return call(ctx, VIVA_OP_TABLE_FOCUS, focus, NULL);
}

static inline VivaStatus viva_table_chosen(VivaCall call, VivaCtx ctx, const VivaTableChosenArgs *query, uint32_t *chosen) {
    return call(ctx, VIVA_OP_TABLE_CHOSEN, query, chosen);
}

`
