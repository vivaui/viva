/*
 * The acceptance client for the Table operations of viva.h: one native
 * ui.Table declared in parts through the single host call entry, with copied
 * row/column keys, headers, sorting, selection and focus. Like the other
 * clients it includes viva.h and nothing from Viva.
 *
 * The exported viva_table_* functions are the host test's controls, not part
 * of the ABI contract: they let a test choose the scene, queue programmatic
 * operations, toggle row/column order, run status probes and read what the
 * client observed.
 */

#include "viva.h"

#include <math.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#define TABLE_PROBE_MAX 128
#define TABLE_ROWS 6
#define TABLE_COLS 3
#define TABLE_KEY 77u

static const uint64_t table_col_keys[TABLE_COLS] = {11u, 12u, 13u};
static const uint64_t table_row_keys[TABLE_ROWS] = {101u, 102u, 103u, 104u, 105u, 106u};
static const char *const table_titles[TABLE_COLS] = {"Name", "Role", "Score"};
static const char *const table_cells[TABLE_ROWS][TABLE_COLS] = {
    {"Ada", "Founder", "98"},
    {"Ben", "Builder", "85"},
    {"Cara", "Designer", "91"},
    {"Dan", "Driver", "77"},
    {"Eva", "Editor", "88"},
    {"Fay", "Analyst", "64"},
};

typedef struct TableClient {
    VivaCall call;
    uint64_t owner;
    uint64_t generation;

    uint32_t scene; /* 0 = empty, 1 = single table, 2 = multi with checkboxes,
                       4 = table left pending */
    uint32_t probe; /* 0 = off, 1 = error battery, 2 = pending cleanup */
    VivaStatus probe_status[TABLE_PROBE_MAX];
    uint32_t probe_count;
    uint32_t probe_out_ok;

    uint32_t reverse; /* reverse row and column declaration order */
    uint32_t tick;
    uint32_t sort_col_key; /* client-side row order derived from last out */
    uint32_t sort_desc;

    VivaTableOut out;
    VivaCtx saved_ctx;
    uint64_t seen_clicked_row_key;
    uint64_t seen_clicked_column_key;
    uint64_t seen_clicked_filter_key;
    uint32_t seen_sort_changed;
    uint32_t seen_changed;

    /* Queued programmatic operation, applied before the next declaration. */
    uint32_t pending_op; /* 0 none, 1 select, 2 sort, 3 focus */
    VivaTableSelectArgs pending_select;
    VivaTableSortArgs pending_sort;
    VivaTableFocusArgs pending_focus;
    int32_t pending_status;

    /* Chosen query evaluated after the table declaration each draw. */
    uint32_t query_enabled;
    uint64_t query_row_key;
    int32_t query_row_index;
    int32_t query_status;
    uint32_t query_chosen;
} TableClient;

static VivaLayoutArgs table_layout(uint32_t mask) {
    VivaLayoutArgs l;
    memset(&l, 0, sizeof l);
    l.size = (uint32_t)sizeof l;
    l.mask = mask;
    return l;
}

static VivaTableArgs table_args(uint32_t key, uint32_t flags, uint32_t rows, uint32_t cols) {
    VivaTableArgs a;
    memset(&a, 0, sizeof a);
    a.size = (uint32_t)sizeof a;
    a.key = key;
    a.flags = flags;
    a.row_count = rows;
    a.column_count = cols;
    a.row_height = 30.0f;
    a.font_size = 14.0f;
    a.cell_padding = 8.0f;
    return a;
}

static VivaStr table_str(const char *text) {
    VivaStr s = {text, (uint32_t)strlen(text), 0u};
    return s;
}

static void table_build_order(const TableClient *c, int col_order[TABLE_COLS], int row_order[TABLE_ROWS]) {
    int i, j;
    for (i = 0; i < TABLE_COLS; i++) {
        col_order[i] = i;
    }
    for (i = 0; i < TABLE_ROWS; i++) {
        row_order[i] = i;
    }
    if (c->reverse != 0u) {
        for (i = 0; i < TABLE_COLS / 2; i++) {
            int tmp = col_order[i];
            col_order[i] = col_order[TABLE_COLS - 1 - i];
            col_order[TABLE_COLS - 1 - i] = tmp;
        }
        for (i = 0; i < TABLE_ROWS / 2; i++) {
            int tmp = row_order[i];
            row_order[i] = row_order[TABLE_ROWS - 1 - i];
            row_order[TABLE_ROWS - 1 - i] = tmp;
        }
    }
    if (c->sort_col_key != 0u) {
        int src_col = -1;
        for (i = 0; i < TABLE_COLS; i++) {
            if (table_col_keys[i] == (uint64_t)c->sort_col_key) {
                src_col = i;
                break;
            }
        }
        if (src_col >= 0) {
            for (i = 1; i < TABLE_ROWS; i++) {
                int cur = row_order[i];
                const char *cur_text = table_cells[cur][src_col];
                j = i - 1;
                while (j >= 0) {
                    const char *prev_text = table_cells[row_order[j]][src_col];
                    int cmp = strcmp(prev_text, cur_text);
                    int after = cmp > 0;
                    if (c->sort_desc != 0u) {
                        after = cmp < 0;
                    }
                    if (cmp == 0) {
                        after = table_row_keys[row_order[j]] > table_row_keys[cur];
                    }
                    if (after) {
                        row_order[j + 1] = row_order[j];
                        j--;
                    } else {
                        break;
                    }
                }
                row_order[j + 1] = cur;
            }
        }
    }
}

static VivaStatus draw_table_decl(TableClient *c, VivaCtx ctx, uint32_t scene) {
    VivaLayoutArgs l;
    VivaTableArgs a;
    VivaTableOut out;
    VivaTableColumnArgs col;
    VivaTableRowArgs row;
    VivaStr title;
    VivaStr cells[TABLE_COLS];
    VivaStatus st;
    int col_order[TABLE_COLS];
    int row_order[TABLE_ROWS];
    int i, d;
    uint32_t flags;

    table_build_order(c, col_order, row_order);

    l = table_layout(VIVA_LAYOUT_WIDTH | VIVA_LAYOUT_HEIGHT);
    l.width = 420.0f;
    l.height = 260.0f;
    if ((st = viva_layout(c->call, ctx, &l)) != VIVA_OK) {
        return st;
    }
    flags = VIVA_TABLE_STRIPED;
    if (scene == 2u) {
        flags |= VIVA_TABLE_MULTI_SELECT | VIVA_TABLE_CHECKBOXES;
    }
    a = table_args(TABLE_KEY, flags, TABLE_ROWS, TABLE_COLS);
    if ((st = viva_table_begin(c->call, ctx, &a)) != VIVA_OK) {
        return st;
    }
    for (d = 0; d < TABLE_COLS; d++) {
        int src = col_order[d];
        memset(&col, 0, sizeof col);
        col.size = (uint32_t)sizeof col;
        col.key = table_col_keys[src];
        col.alignment = src == 2 ? VIVA_TABLE_ALIGN_RIGHT : VIVA_TABLE_ALIGN_LEFT;
        col.flags = VIVA_TABLE_COLUMN_SORTABLE;
        if (src == 1) {
            col.flags |= VIVA_TABLE_COLUMN_FILTERABLE;
        }
        col.width = src == 0 ? 120.0f : (src == 1 ? 100.0f : 0.0f);
        col.inset = 0.0f;
        col.end_inset = 0.0f;
        title = table_str(table_titles[src]);
        col.title = &title;
        if ((st = viva_table_column(c->call, ctx, &col)) != VIVA_OK) {
            return st;
        }
    }
    for (i = 0; i < TABLE_ROWS; i++) {
        int src_row = row_order[i];
        memset(&row, 0, sizeof row);
        row.size = (uint32_t)sizeof row;
        row.key = table_row_keys[src_row];
        row.cell_count = TABLE_COLS;
        for (d = 0; d < TABLE_COLS; d++) {
            cells[d] = table_str(table_cells[src_row][col_order[d]]);
        }
        row.cells = cells;
        if ((st = viva_table_row(c->call, ctx, &row)) != VIVA_OK) {
            return st;
        }
    }
    memset(&out, 0, sizeof out);
    out.size = (uint32_t)sizeof out;
    st = viva_table_end(c->call, ctx, &out);
    if (st != VIVA_OK) {
        return st;
    }
    c->out = out;
    if ((out.flags & VIVA_TABLE_OUT_CLICKED_ROW) != 0u) {
        c->seen_clicked_row_key = out.clicked_row_key;
    }
    if ((out.flags & VIVA_TABLE_OUT_CLICKED_HEADER) != 0u) {
        c->seen_clicked_column_key = out.clicked_column_key;
    }
    if ((out.flags & VIVA_TABLE_OUT_CLICKED_FILTER) != 0u) {
        c->seen_clicked_filter_key = out.clicked_filter_key;
    }
    if ((out.flags & VIVA_TABLE_OUT_SORT_CHANGED) != 0u) {
        c->seen_sort_changed = 1u;
    }
    if ((out.flags & VIVA_TABLE_OUT_CHANGED) != 0u) {
        c->seen_changed = 1u;
    }
    c->sort_col_key = (uint32_t)out.sort_column_key;
    c->sort_desc = out.sort_direction == VIVA_TABLE_SORT_DESCENDING ? 1u : 0u;
    if (c->query_enabled != 0u) {
        VivaTableChosenArgs q;
        uint32_t chosen = 99u;
        memset(&q, 0, sizeof q);
        q.size = (uint32_t)sizeof q;
        q.key = TABLE_KEY;
        q.row_key = c->query_row_key;
        q.row_index = c->query_row_index;
        c->query_status = viva_table_chosen(c->call, ctx, &q, &chosen);
        c->query_chosen = chosen;
    }
    return VIVA_OK;
}

static VivaStatus VIVA_CALL table_children(VivaCtx ctx, void *user) {
    TableClient *c = (TableClient *)user;
    VivaStatus st;
    char tickbuf[64];
    int n;

    if ((st = draw_table_decl(c, ctx, c->scene)) != VIVA_OK) {
        return st;
    }
    n = snprintf(tickbuf, sizeof tickbuf, "Tick: %u", (unsigned)c->tick);
    if (n < 0) {
        return VIVA_ERR_INTERNAL;
    }
    st = viva_text(c->call, ctx, 2u, tickbuf, (uint32_t)n);
    if (st != VIVA_OK) {
    }
    return st;
}

static VivaStatus draw_table_scene(TableClient *c, VivaCtx ctx) {
    VivaLayoutArgs l = table_layout(VIVA_LAYOUT_WIDTH | VIVA_LAYOUT_HEIGHT | VIVA_LAYOUT_GAP |
                                    VIVA_LAYOUT_PAD_TOP | VIVA_LAYOUT_PAD_RIGHT |
                                    VIVA_LAYOUT_PAD_BOTTOM | VIVA_LAYOUT_PAD_LEFT);
    VivaStatus st;
    l.width = 440.0f;
    l.height = 340.0f;
    l.gap = 8.0f;
    l.pad_top = 10.0f;
    l.pad_right = 10.0f;
    l.pad_bottom = 10.0f;
    l.pad_left = 10.0f;
    if ((st = viva_layout(c->call, ctx, &l)) != VIVA_OK) {
        return st;
    }
    return viva_column(c->call, ctx, 1u, 0.0f, 8.0f, table_children, c);
}

static void table_execute_pending(TableClient *c, VivaCtx ctx) {
    switch (c->pending_op) {
    case 1u:
        c->pending_status = viva_table_select(c->call, ctx, &c->pending_select);
        break;
    case 2u:
        c->pending_status = viva_table_sort(c->call, ctx, &c->pending_sort);
        break;
    case 3u:
        c->pending_status = viva_table_focus(c->call, ctx, &c->pending_focus);
        break;
    default:
        break;
    }
    c->pending_op = 0u;
}

/* ---- error and cleanup probes ------------------------------------------ */

static void probe_record(TableClient *c, VivaStatus st) {
    if (c->probe_count < TABLE_PROBE_MAX) {
        c->probe_status[c->probe_count++] = st;
    }
}

static int probe_out_untouched(const VivaTableOut *out) {
    const unsigned char *p = (const unsigned char *)out;
    size_t i;
    for (i = 0; i < sizeof *out; i++) {
        if (p[i] != 0xA5u) {
            return 0;
        }
    }
    return 1;
}

static void probe_sentinel_end(TableClient *c, VivaCtx ctx, const VivaTableEndArgs *end, VivaTableOut *out,
                               VivaStatus expected) {
    VivaStatus st;
    memset(out, 0xA5, sizeof *out);
    st = c->call(ctx, VIVA_OP_TABLE_END, end, out);
    if (st == expected) {
        if (!probe_out_untouched(out)) {
            c->probe_out_ok = 0u;
        }
    }
    probe_record(c, st);
}

static void run_probe_errors(TableClient *c, VivaCtx ctx) {
    VivaTableArgs a;
    VivaTableColumnArgs col;
    VivaTableRowArgs row;
    VivaTableEndArgs end;
    VivaTableSelectArgs sel;
    VivaTableSortArgs sort;
    VivaTableFocusArgs focus;
    VivaTableChosenArgs q;
    VivaStr title;
    VivaStr cell;
    VivaStr cells[1];
    VivaTableOut out;
    uint32_t chosen = 0u;
    const char *bad_title = "\xff";

    c->probe_count = 0u;
    c->probe_out_ok = 1u;

    /* 0..7: null argument pointers. */
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_BEGIN, NULL, NULL));
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_COLUMN, NULL, NULL));
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_ROW, NULL, NULL));
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_END, NULL, NULL));
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_SELECT, NULL, NULL));
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_SORT, NULL, NULL));
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_FOCUS, NULL, NULL));
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_CHOSEN, NULL, NULL));

    /* 8..17: begin validation. */
    a = table_args(900u, 0u, 0u, 1u);
    a.size = 4u;
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_BEGIN, &a, NULL));

    a = table_args(900u, 0u, 0u, 1u);
    a.reserved = 1u;
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_BEGIN, &a, NULL));

    a = table_args(900u, 0x100u, 0u, 1u);
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_BEGIN, &a, NULL));

    a = table_args(900u, 0u, 0u, 0u);
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_BEGIN, &a, NULL));

    a = table_args(900u, 0u, 0u, 2u);
    a.frozen_columns = 3u;
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_BEGIN, &a, NULL));

    a = table_args(900u, 0u, 0u, VIVA_TABLE_MAX_COLUMNS + 1u);
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_BEGIN, &a, NULL));

    a = table_args(900u, 0u, VIVA_TABLE_MAX_ROWS + 1u, 1u);
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_BEGIN, &a, NULL));

    a = table_args(900u, 0u, VIVA_TABLE_MAX_ROWS, 32u);
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_BEGIN, &a, NULL));

    a = table_args(900u, 0u, 0u, 1u);
    a.row_height = (float)NAN;
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_BEGIN, &a, NULL));

    a = table_args(900u, 0u, 0u, 1u);
    a.font_size = (float)INFINITY;
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_BEGIN, &a, NULL));

    /* 18..21: column validation and builder abort cleanup. */
    a = table_args(901u, 0u, 0u, 1u);
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_BEGIN, &a, NULL));
    memset(&col, 0, sizeof col);
    col.size = (uint32_t)sizeof col;
    col.key = 0u;
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_COLUMN, &col, NULL));
    memset(&end, 0, sizeof end);
    end.size = (uint32_t)sizeof end;
    memset(&out, 0, sizeof out);
    out.size = (uint32_t)sizeof out;
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_END, &end, &out));

    memset(&col, 0, sizeof col);
    col.size = (uint32_t)sizeof col;
    col.alignment = VIVA_TABLE_ALIGN_MAX + 1u;
    col.key = 902u;
    a = table_args(902u, 0u, 0u, 1u);
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_BEGIN, &a, NULL));
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_COLUMN, &col, NULL));

    memset(&col, 0, sizeof col);
    col.size = (uint32_t)sizeof col;
    col.key = 903u;
    col.reserved = 1u;
    a = table_args(903u, 0u, 0u, 1u);
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_BEGIN, &a, NULL));
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_COLUMN, &col, NULL));

    memset(&col, 0, sizeof col);
    col.size = (uint32_t)sizeof col;
    col.key = 904u;
    col.width = (float)INFINITY;
    a = table_args(904u, 0u, 0u, 1u);
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_BEGIN, &a, NULL));
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_COLUMN, &col, NULL));

    /* 22..25: duplicate column key aborts a 2-column builder. */
    a = table_args(905u, 0u, 0u, 2u);
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_BEGIN, &a, NULL));
    memset(&col, 0, sizeof col);
    col.size = (uint32_t)sizeof col;
    col.key = 906u;
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_COLUMN, &col, NULL));
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_COLUMN, &col, NULL));
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_END, &end, &out));
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_COLUMN, &col, NULL));

    /* 26..33: row validation and builder abort cleanup. */
    a = table_args(907u, 0u, 1u, 1u);
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_BEGIN, &a, NULL));
    memset(&col, 0, sizeof col);
    col.size = (uint32_t)sizeof col;
    col.key = 908u;
    title = table_str("P");
    col.title = &title;
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_COLUMN, &col, NULL));
    memset(&row, 0, sizeof row);
    row.size = (uint32_t)sizeof row;
    row.key = 909u;
    row.cell_count = 2u;
    cell = table_str("v");
    cells[0] = cell;
    row.cells = cells;
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_ROW, &row, NULL));
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_END, &end, &out));

    a = table_args(910u, 0u, 1u, 1u);
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_BEGIN, &a, NULL));
    col.key = 911u;
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_COLUMN, &col, NULL));
    row.key = 0u;
    row.cell_count = 1u;
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_ROW, &row, NULL));

    a = table_args(912u, 0u, 1u, 1u);
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_BEGIN, &a, NULL));
    col.key = 913u;
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_COLUMN, &col, NULL));
    row.key = 914u;
    row.cell_count = 1u;
    row.cells = NULL;
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_ROW, &row, NULL));

    a = table_args(915u, 0u, 1u, 1u);
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_BEGIN, &a, NULL));
    col.key = 916u;
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_COLUMN, &col, NULL));
    cell.data = "x";
    cell.len = 65537u;
    cells[0] = cell;
    row.key = 917u;
    row.cell_count = 1u;
    row.cells = cells;
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_ROW, &row, NULL));

    /* 34..36: non-UTF-8 title, NULL out and sentinel out on failed end. */
    a = table_args(918u, 0u, 0u, 1u);
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_BEGIN, &a, NULL));
    title = table_str(bad_title);
    title.len = 1u;
    col.key = 919u;
    col.title = &title;
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_COLUMN, &col, NULL));

    a = table_args(920u, 0u, 1u, 1u);
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_BEGIN, &a, NULL));
    title = table_str("P2");
    col.key = 921u;
    col.title = &title;
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_COLUMN, &col, NULL));
    cell = table_str("v");
    cells[0] = cell;
    row.key = 922u;
    row.cell_count = 1u;
    row.cells = cells;
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_ROW, &row, NULL));
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_END, &end, NULL));

    a = table_args(923u, 0u, 1u, 1u);
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_BEGIN, &a, NULL));
    col.key = 924u;
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_COLUMN, &col, NULL));
    row.key = 925u;
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_ROW, &row, NULL));
    end.size = 4u;
    probe_sentinel_end(c, ctx, &end, &out, VIVA_ERR_INVALID_ARG);

    a = table_args(926u, 0u, 1u, 1u);
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_BEGIN, &a, NULL));
    col.key = 927u;
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_COLUMN, &col, NULL));
    row.key = 928u;
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_ROW, &row, NULL));
    end.size = (uint32_t)sizeof end;
    end.reserved = 1u;
    probe_sentinel_end(c, ctx, &end, &out, VIVA_ERR_INVALID_ARG);

    /* Count mismatch end keeps the sentinel out untouched. */
    a = table_args(929u, 0u, 2u, 1u);
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_BEGIN, &a, NULL));
    col.key = 930u;
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_COLUMN, &col, NULL));
    row.key = 931u;
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_ROW, &row, NULL));
    end.reserved = 0u;
    probe_sentinel_end(c, ctx, &end, &out, VIVA_ERR_INVALID_ARG);

    /* 40..: state operations with bad keys, modes or rows. */
    memset(&sel, 0, sizeof sel);
    sel.size = (uint32_t)sizeof sel;
    sel.key = 9999u;
    sel.mode = VIVA_TABLE_SELECT_REPLACE;
    sel.row_index = 0;
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_SELECT, &sel, NULL));
    sel.key = TABLE_KEY;
    sel.mode = 99u;
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_SELECT, &sel, NULL));
    sel.mode = VIVA_TABLE_SELECT_REPLACE;
    sel.row_key = 99999u;
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_SELECT, &sel, NULL));

    memset(&sort, 0, sizeof sort);
    sort.size = (uint32_t)sizeof sort;
    sort.key = TABLE_KEY;
    sort.direction = 99u;
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_SORT, &sort, NULL));
    sort.direction = VIVA_TABLE_SORT_ASCENDING;
    sort.column_key = 99999u;
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_SORT, &sort, NULL));

    memset(&focus, 0, sizeof focus);
    focus.size = (uint32_t)sizeof focus;
    focus.key = TABLE_KEY;
    focus.mode = 99u;
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_FOCUS, &focus, NULL));
    focus.mode = VIVA_TABLE_FOCUS_ROW;
    focus.row_key = 99999u;
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_FOCUS, &focus, NULL));

    memset(&q, 0, sizeof q);
    q.size = (uint32_t)sizeof q;
    q.key = 9999u;
    q.row_index = 0;
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_CHOSEN, &q, &chosen));
    q.key = TABLE_KEY;
    q.row_key = 99999u;
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_CHOSEN, &q, &chosen));
}

static void run_probe_cleanup(TableClient *c, VivaCtx ctx) {
    VivaTableArgs a;
    VivaTableColumnArgs col;
    VivaTableRowArgs row;
    VivaTableEndArgs end;
    VivaTableSelectArgs sel;
    VivaStr title;
    VivaStr cells[2];
    VivaTableOut out;
    VivaLayoutArgs l;

    c->probe_count = 0u;
    c->probe_out_ok = 1u;

    memset(&end, 0, sizeof end);
    end.size = (uint32_t)sizeof end;
    memset(&out, 0, sizeof out);
    out.size = (uint32_t)sizeof out;
    memset(&col, 0, sizeof col);
    col.size = (uint32_t)sizeof col;
    title = table_str("Probe");
    col.title = &title;

    /* 0..7: interleaved declarations are rejected without losing the builder. */
    a = table_args(998u, 0u, 0u, 1u);
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_BEGIN, &a, NULL));
    col.key = 31u;
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_COLUMN, &col, NULL));
    l = table_layout(VIVA_LAYOUT_WIDTH | VIVA_LAYOUT_HEIGHT);
    l.width = 200.0f;
    l.height = 80.0f;
    probe_record(c, viva_layout(c->call, ctx, &l));
    probe_record(c, viva_text(c->call, ctx, 3u, "nope", 4u));
    {
        VivaStyleArgs s;
        memset(&s, 0, sizeof s);
        s.size = (uint32_t)sizeof s;
        s.mask = VIVA_STYLE_RADIUS;
        s.radius = 2.0f;
        probe_record(c, viva_style(c->call, ctx, &s));
    }
    probe_record(c, viva_key(c->call, ctx, "k", 1u));
    probe_record(c, viva_table_end(c->call, ctx, &out));
    probe_record(c, viva_table_end(c->call, ctx, &out));

    /* 8..11: duplicate table key in one draw is rejected at end. */
    a = table_args(998u, 0u, 0u, 1u);
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_BEGIN, &a, NULL));
    col.key = 31u;
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_COLUMN, &col, NULL));
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_END, &end, &out));
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_END, &end, &out));

    /* 12..15: a failed row aborts and clears the pending builder. */
    a = table_args(999u, 0u, 1u, 1u);
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_BEGIN, &a, NULL));
    col.key = 32u;
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_COLUMN, &col, NULL));
    memset(&row, 0, sizeof row);
    row.size = (uint32_t)sizeof row;
    row.key = 40u;
    row.cell_count = 2u;
    cells[0] = table_str("a");
    cells[1] = table_str("b");
    row.cells = cells;
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_ROW, &row, NULL));
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_END, &end, &out));

    /* 16..19: the same key can then start a fresh valid builder. */
    a = table_args(999u, 0u, 0u, 1u);
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_BEGIN, &a, NULL));
    col.key = 33u;
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_COLUMN, &col, NULL));
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_END, &end, &out));

    memset(&sel, 0, sizeof sel);
    sel.size = (uint32_t)sizeof sel;
    sel.key = 999u;
    sel.mode = VIVA_TABLE_SELECT_REPLACE;
    sel.row_index = 0;
    probe_record(c, c->call(ctx, VIVA_OP_TABLE_SELECT, &sel, NULL));
}

static VivaStatus VIVA_CALL table_draw(VivaCtx ctx, void *instance) {
    TableClient *c = (TableClient *)instance;
    VivaStatus st;

    if (c == NULL || ctx == 0u) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->saved_ctx = ctx;
    if (c->pending_op != 0u) {
        table_execute_pending(c, ctx);
    }
    if (c->scene == 4u) {
        VivaTableArgs a = table_args(991u, 0u, 1u, 1u);
        /* Deliberately left pending when draw returns. */
        return viva_table_begin(c->call, ctx, &a);
    }
    if (c->scene == 1u || c->scene == 2u) {
        if ((st = draw_table_scene(c, ctx)) != VIVA_OK) {
            return st;
        }
    }
    if (c->probe == 1u) {
        run_probe_errors(c, ctx);
    } else if (c->probe == 2u) {
        run_probe_cleanup(c, ctx);
    }
    return VIVA_OK;
}

static VivaStatus VIVA_CALL table_stop(void *instance) {
    TableClient *c = (TableClient *)instance;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->sort_col_key = 0u;
    c->sort_desc = 0u;
    memset(&c->out, 0, sizeof c->out);
    c->pending_op = 0u;
    c->seen_clicked_row_key = 0u;
    c->seen_clicked_column_key = 0u;
    c->seen_clicked_filter_key = 0u;
    c->seen_sort_changed = 0u;
    c->seen_changed = 0u;
    return VIVA_OK;
}

static VivaStatus VIVA_CALL table_destroy(void *instance) {
    TableClient *c = (TableClient *)instance;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    free(c);
    return VIVA_OK;
}

static VivaPlugin table_plugin;

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_plugin_open(VivaCall call, uint64_t host_abi, uint64_t owner,
                                               uint64_t generation, const VivaPlugin **out_plugin,
                                               void **out_instance) {
    uint32_t major = (uint32_t)(host_abi & 0xffffu);
    uint32_t minor = (uint32_t)((host_abi >> 16) & 0xffffu);
    uint32_t build = (uint32_t)((host_abi >> 32) & 0xffffu);
    TableClient *c;

    if (call == NULL || out_plugin == NULL || out_instance == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    if (major != VIVA_ABI_MAJOR || minor != VIVA_ABI_MINOR || build != VIVA_BUILD_ID) {
        return VIVA_ERR_INCOMPATIBLE;
    }
    c = (TableClient *)calloc(1, sizeof *c);
    if (c == NULL) {
        return VIVA_ERR_INTERNAL;
    }
    c->call = call;
    c->owner = owner;
    c->generation = generation;
    table_plugin = (VivaPlugin){
        VIVA_ABI_MAJOR,
        VIVA_ABI_MINOR,
        (uint32_t)sizeof(VivaPlugin),
        VIVA_BUILD_ID,
        0u,
        table_draw,
        table_stop,
        table_destroy,
    };
    *out_plugin = &table_plugin;
    *out_instance = c;
    return VIVA_OK;
}

/* ---- host test controls ------------------------------------------------- */

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_table_set_scene(void *instance, uint32_t scene) {
    TableClient *c = (TableClient *)instance;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->scene = scene;
    return viva_request_redraw(c->call, c->owner, c->generation);
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_table_set_probe(void *instance, uint32_t probe) {
    TableClient *c = (TableClient *)instance;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->probe = probe;
    memset(c->probe_status, 0, sizeof c->probe_status);
    c->probe_count = 0u;
    return viva_request_redraw(c->call, c->owner, c->generation);
}

VIVA_PLUGIN_EXPORT int32_t VIVA_CALL viva_table_probe_count(void *instance) {
    TableClient *c = (TableClient *)instance;
    if (c == NULL) {
        return -1;
    }
    return (int32_t)c->probe_count;
}

VIVA_PLUGIN_EXPORT int32_t VIVA_CALL viva_table_probe_status(void *instance, uint32_t index) {
    TableClient *c = (TableClient *)instance;
    if (c == NULL || index >= TABLE_PROBE_MAX) {
        return -1;
    }
    return (int32_t)c->probe_status[index];
}

VIVA_PLUGIN_EXPORT uint32_t VIVA_CALL viva_table_probe_out_ok(void *instance) {
    TableClient *c = (TableClient *)instance;
    if (c == NULL) {
        return 0u;
    }
    return c->probe_out_ok;
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_table_set_reverse(void *instance, uint32_t reverse) {
    TableClient *c = (TableClient *)instance;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->reverse = reverse != 0u ? 1u : 0u;
    return VIVA_OK;
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_table_set_tick(void *instance, uint32_t tick) {
    TableClient *c = (TableClient *)instance;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->tick = tick;
    return VIVA_OK;
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_table_request_redraw(void *instance) {
    TableClient *c = (TableClient *)instance;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    return viva_request_redraw(c->call, c->owner, c->generation);
}

VIVA_PLUGIN_EXPORT uint64_t VIVA_CALL viva_table_out(void *instance, uint32_t which) {
    TableClient *c = (TableClient *)instance;
    if (c == NULL) {
        return 0u;
    }
    switch (which) {
    case 0u:
        return c->out.flags;
    case 1u:
        return c->out.selected_count;
    case 2u:
        return (uint64_t)(int64_t)c->out.selected_row;
    case 3u:
        return c->out.selected_key;
    case 4u:
        return (uint64_t)(int64_t)c->out.focused_row;
    case 5u:
        return c->out.focused_key;
    case 6u:
        return (uint64_t)(int64_t)c->out.sort_column;
    case 7u:
        return c->out.sort_column_key;
    case 8u:
        return c->out.sort_direction;
    case 9u:
        return (uint64_t)(int64_t)c->out.clicked_row;
    case 10u:
        return c->out.clicked_row_key;
    case 11u:
        return (uint64_t)(int64_t)c->out.clicked_column;
    case 12u:
        return c->out.clicked_column_key;
    case 13u:
        return (uint64_t)(int64_t)c->out.clicked_filter;
    case 14u:
        return c->out.clicked_filter_key;
    default:
        return 0u;
    }
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_table_queue_select(void *instance, uint32_t mode, uint64_t row_key,
                                                      int32_t row_index) {
    TableClient *c = (TableClient *)instance;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    if (c->pending_op != 0u) {
        return VIVA_ERR_INVALID_ARG;
    }
    memset(&c->pending_select, 0, sizeof c->pending_select);
    c->pending_select.size = (uint32_t)sizeof c->pending_select;
    c->pending_select.key = TABLE_KEY;
    c->pending_select.mode = mode;
    c->pending_select.row_key = row_key;
    c->pending_select.row_index = row_index;
    c->pending_op = 1u;
    return viva_request_redraw(c->call, c->owner, c->generation);
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_table_queue_sort(void *instance, uint32_t direction, uint64_t column_key,
                                                    int32_t column_index) {
    TableClient *c = (TableClient *)instance;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    if (c->pending_op != 0u) {
        return VIVA_ERR_INVALID_ARG;
    }
    memset(&c->pending_sort, 0, sizeof c->pending_sort);
    c->pending_sort.size = (uint32_t)sizeof c->pending_sort;
    c->pending_sort.key = TABLE_KEY;
    c->pending_sort.direction = direction;
    c->pending_sort.column_key = column_key;
    c->pending_sort.column_index = column_index;
    c->pending_op = 2u;
    return viva_request_redraw(c->call, c->owner, c->generation);
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_table_queue_focus(void *instance, uint32_t mode, uint64_t row_key,
                                                     int32_t row_index) {
    TableClient *c = (TableClient *)instance;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    if (c->pending_op != 0u) {
        return VIVA_ERR_INVALID_ARG;
    }
    memset(&c->pending_focus, 0, sizeof c->pending_focus);
    c->pending_focus.size = (uint32_t)sizeof c->pending_focus;
    c->pending_focus.key = TABLE_KEY;
    c->pending_focus.mode = mode;
    c->pending_focus.row_key = row_key;
    c->pending_focus.row_index = row_index;
    c->pending_op = 3u;
    return viva_request_redraw(c->call, c->owner, c->generation);
}

VIVA_PLUGIN_EXPORT uint64_t VIVA_CALL viva_table_seen(void *instance, uint32_t which) {
    TableClient *c = (TableClient *)instance;
    if (c == NULL) {
        return 0u;
    }
    switch (which) {
    case 0u:
        return c->seen_clicked_row_key;
    case 1u:
        return c->seen_clicked_column_key;
    case 2u:
        return c->seen_clicked_filter_key;
    case 3u:
        return c->seen_sort_changed;
    case 4u:
        return c->seen_changed;
    default:
        return 0u;
    }
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_table_reset_seen(void *instance) {
    TableClient *c = (TableClient *)instance;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->seen_clicked_row_key = 0u;
    c->seen_clicked_column_key = 0u;
    c->seen_clicked_filter_key = 0u;
    c->seen_sort_changed = 0u;
    c->seen_changed = 0u;
    return VIVA_OK;
}

VIVA_PLUGIN_EXPORT int32_t VIVA_CALL viva_table_pending_status(void *instance) {
    TableClient *c = (TableClient *)instance;
    if (c == NULL) {
        return -1;
    }
    return c->pending_status;
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_table_set_query(void *instance, uint64_t row_key, int32_t row_index) {
    TableClient *c = (TableClient *)instance;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->query_enabled = 1u;
    c->query_row_key = row_key;
    c->query_row_index = row_index;
    c->query_status = VIVA_ERR_INTERNAL;
    c->query_chosen = 99u;
    return viva_request_redraw(c->call, c->owner, c->generation);
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_table_clear_query(void *instance) {
    TableClient *c = (TableClient *)instance;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->query_enabled = 0u;
    return viva_request_redraw(c->call, c->owner, c->generation);
}

VIVA_PLUGIN_EXPORT int32_t VIVA_CALL viva_table_query_status(void *instance) {
    TableClient *c = (TableClient *)instance;
    if (c == NULL) {
        return -1;
    }
    return c->query_status;
}

VIVA_PLUGIN_EXPORT uint32_t VIVA_CALL viva_table_query_chosen(void *instance) {
    TableClient *c = (TableClient *)instance;
    if (c == NULL) {
        return 0u;
    }
    return c->query_chosen;
}

VIVA_PLUGIN_EXPORT int32_t VIVA_CALL viva_table_stale_op(void *instance, uint32_t which) {
    TableClient *c = (TableClient *)instance;
    VivaTableSelectArgs sel;
    VivaTableSortArgs sort;
    VivaTableFocusArgs focus;
    VivaTableChosenArgs q;
    uint32_t chosen = 0u;
    if (c == NULL) {
        return (int32_t)VIVA_ERR_INVALID_ARG;
    }
    switch (which) {
    case 0u:
        memset(&sel, 0, sizeof sel);
        sel.size = (uint32_t)sizeof sel;
        sel.key = TABLE_KEY;
        sel.mode = VIVA_TABLE_SELECT_REPLACE;
        sel.row_index = 0;
        return (int32_t)viva_table_select(c->call, c->saved_ctx, &sel);
    case 1u:
        memset(&sort, 0, sizeof sort);
        sort.size = (uint32_t)sizeof sort;
        sort.key = TABLE_KEY;
        sort.direction = VIVA_TABLE_SORT_ASCENDING;
        sort.column_index = 0;
        return (int32_t)viva_table_sort(c->call, c->saved_ctx, &sort);
    case 2u:
        memset(&focus, 0, sizeof focus);
        focus.size = (uint32_t)sizeof focus;
        focus.key = TABLE_KEY;
        focus.mode = VIVA_TABLE_FOCUS_ROW;
        focus.row_index = 0;
        return (int32_t)viva_table_focus(c->call, c->saved_ctx, &focus);
    case 3u:
        memset(&q, 0, sizeof q);
        q.size = (uint32_t)sizeof q;
        q.key = TABLE_KEY;
        q.row_index = 0;
        return (int32_t)viva_table_chosen(c->call, c->saved_ctx, &q, &chosen);
    default:
        return (int32_t)VIVA_ERR_INVALID_ARG;
    }
}
