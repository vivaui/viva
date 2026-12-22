/*
 * The overlay acceptance client of viva.h: tooltips, menus, context menus,
 * popovers and dialogs declared through the C ABI from a tool-window style
 * set of controls.
 *
 * Like the other clients it includes viva.h and nothing from Viva, links no
 * Viva code and goes through the single VivaCall entry. The exported
 * viva_overlay_* functions are host test controls, not part of the ABI.
 */

#include "viva.h"

#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#define SPAN(literal) { (literal), (uint32_t)(sizeof(literal) - 1), 0u }

/* Callback totals live outside Client so a test can prove no late callback
   reaches the plugin after the slot is disabled and its instance destroyed. */
static int g_menu_rows;
static int g_context_rows;
static int g_popover_body;
static int g_dialog_body;
static int g_dialog_footer;

typedef struct Client {
    VivaCall call;
    uint64_t owner;
    uint64_t generation;
    uint32_t scene;
    uint32_t probe;

    uint32_t menu_open;
    uint32_t panel_open;
    uint32_t dialog_open;
    uint32_t menu_state;
    uint32_t popover_state;
    uint32_t dialog_state;
    int menu_dismissed;
    int popover_dismissed;
    int dialog_dismissed;

    int menu_rename;
    int menu_copy;
    int menu_delete;
    int menu_left;
    int menu_right;
    int menu_open_events;
    int context_connect;
    int panel_clicks;
    int dialog_clicks;
    int footer_clicks;
    int trigger_clicks;

    VivaCtx last_ctx;
    uint32_t probe_status[24];
    uint32_t form_seeded[5];
} Client;

static VivaStatus row_item(Client *c, VivaCtx ctx, const char *label, uint32_t len, uint32_t flags,
                           uint32_t *clicked) {
    VivaStr text = {label, len, 0u};
    VivaMenuRowArgs a;
    memset(&a, 0, sizeof a);
    a.size = (uint32_t)sizeof a;
    a.kind = VIVA_MENU_ROW_ITEM;
    a.flags = flags;
    a.label = &text;
    return viva_menu_row(c->call, ctx, &a, clicked);
}

static VivaStatus row_kind(Client *c, VivaCtx ctx, uint32_t kind, const char *label, uint32_t len) {
    VivaStr text = {label, len, 0u};
    VivaMenuRowArgs a;
    memset(&a, 0, sizeof a);
    a.size = (uint32_t)sizeof a;
    a.kind = kind;
    a.label = &text;
    return viva_menu_row(c->call, ctx, &a, NULL);
}

static VivaStatus VIVA_CALL move_submenu(VivaCtx ctx, void *user) {
    Client *c = (Client *)user;
    uint32_t clicked = 0u;
    VivaStatus st;

    st = row_item(c, ctx, "Left", 4u, 0u, &clicked);
    if (st != VIVA_OK) {
        return st;
    }
    if (clicked != 0u) {
        c->menu_left++;
    }
    st = row_item(c, ctx, "Right", 5u, 0u, &clicked);
    if (st != VIVA_OK) {
        return st;
    }
    if (clicked != 0u) {
        c->menu_right++;
    }
    return VIVA_OK;
}

static VivaStatus VIVA_CALL menu_rows(VivaCtx ctx, void *user) {
    Client *c = (Client *)user;
    uint32_t clicked = 0u;
    VivaStatus st;

    c->menu_open_events++;
    g_menu_rows++;
    st = row_kind(c, ctx, VIVA_MENU_ROW_LABEL, "Actions", 7u);
    if (st != VIVA_OK) {
        return st;
    }
    st = row_item(c, ctx, "Rename", 6u, 0u, &clicked);
    if (st != VIVA_OK) {
        return st;
    }
    if (clicked != 0u) {
        c->menu_rename++;
    }
    st = row_item(c, ctx, "Copy", 4u, (c->probe & 8u) != 0u ? VIVA_MENU_ITEM_DISABLED : 0u, &clicked);
    if (st != VIVA_OK) {
        return st;
    }
    if (clicked != 0u) {
        c->menu_copy++;
    }
    st = row_kind(c, ctx, VIVA_MENU_ROW_SEPARATOR, NULL, 0u);
    if (st != VIVA_OK) {
        return st;
    }
    {
        VivaStr text = SPAN("Move to");
        VivaMenuRowArgs a;
        memset(&a, 0, sizeof a);
        a.size = (uint32_t)sizeof a;
        a.kind = VIVA_MENU_ROW_ITEM;
        a.label = &text;
        a.submenu = move_submenu;
        a.user = c;
        st = viva_menu_row(c->call, ctx, &a, &clicked);
        if (st != VIVA_OK) {
            return st;
        }
    }
    st = row_item(c, ctx, "Delete", 6u, VIVA_MENU_ITEM_DESTRUCTIVE, &clicked);
    if (st != VIVA_OK) {
        return st;
    }
    if (clicked != 0u) {
        c->menu_delete++;
    }
    return VIVA_OK;
}

static VivaStatus VIVA_CALL context_rows(VivaCtx ctx, void *user) {
    Client *c = (Client *)user;
    uint32_t clicked = 0u;
    VivaStatus st;

    g_context_rows++;
    st = row_item(c, ctx, "Connect", 7u, 0u, &clicked);
    if (st != VIVA_OK) {
        return st;
    }
    if (clicked != 0u) {
        c->context_connect++;
    }
    return row_kind(c, ctx, VIVA_MENU_ROW_SEPARATOR, NULL, 0u);
}

static VivaStatus VIVA_CALL popover_body(VivaCtx ctx, void *user) {
    Client *c = (Client *)user;
    uint32_t clicked = 0u;
    VivaStatus st;

    g_popover_body++;
    st = viva_button(c->call, ctx, 20u, "Panel action", 12u, &clicked);
    if (st != VIVA_OK) {
        return st;
    }
    if (clicked != 0u) {
        c->panel_clicks++;
    }
    return VIVA_OK;
}

static VivaStatus VIVA_CALL dialog_body(VivaCtx ctx, void *user) {
    Client *c = (Client *)user;
    uint32_t clicked = 0u;
    VivaStatus st;

    g_dialog_body++;
    st = viva_button(c->call, ctx, 30u, "Dialog action", 13u, &clicked);
    if (st != VIVA_OK) {
        return st;
    }
    if (clicked != 0u) {
        c->dialog_clicks++;
    }
    return VIVA_OK;
}

static VivaStatus VIVA_CALL dialog_footer(VivaCtx ctx, void *user) {
    Client *c = (Client *)user;
    uint32_t clicked = 0u;
    VivaStatus st;

    g_dialog_footer++;
    st = viva_button(c->call, ctx, 31u, "Footer action", 13u, &clicked);
    if (st != VIVA_OK) {
        return st;
    }
    if (clicked != 0u) {
        c->footer_clicks++;
    }
    return VIVA_OK;
}

static VivaStatus declare_probe_tooltip(Client *c, VivaCtx ctx, uint32_t side, const char *text, uint32_t len,
                                        uint32_t *out) {
    *out = (uint32_t)viva_tooltip(c->call, ctx, side, text, len);
    return VIVA_OK;
}

static VivaStatus run_probes(Client *c, VivaCtx ctx) {
    VivaStatus st;
    uint32_t clicked = 0u;
    uint32_t state = 0u;

    /* 0: tooltip on a keyless Text is rejected. */
    st = declare_probe_tooltip(c, ctx, VIVA_TOOLTIP_SIDE_TOP, "tip", 3u, &c->probe_status[0]);
    if (st == VIVA_OK) {
        st = viva_text(c->call, ctx, 0u, "no identity", 11u);
        c->probe_status[0] = (uint32_t)st;
    }
    /* 1: tooltip with an unknown side. */
    c->probe_status[1] = (uint32_t)viva_tooltip(c->call, ctx, 99u, "tip", 3u);
    /* 2: tooltip with an empty string. */
    c->probe_status[2] = (uint32_t)viva_tooltip(c->call, ctx, 0u, "", 0u);
    /* 3: tooltip with a truncated argument struct. */
    {
        VivaStr str = SPAN("tip");
        VivaTooltipArgs a;
        memset(&a, 0, sizeof a);
        a.size = 4u;
        a.side = 0u;
        a.text = &str;
        c->probe_status[3] = (uint32_t)c->call(ctx, VIVA_OP_TOOLTIP, &a, NULL);
    }
    /* 4: tooltip on a container is rejected. */
    st = viva_tooltip(c->call, ctx, 0u, "tip", 3u);
    if (st == VIVA_OK) {
        st = viva_column(c->call, ctx, 0u, 0.0f, 0.0f, NULL, NULL);
        c->probe_status[4] = (uint32_t)st;
    } else {
        c->probe_status[4] = (uint32_t)st;
    }
    /* 5: menu with a truncated argument struct. */
    {
        VivaMenuArgs a;
        memset(&a, 0, sizeof a);
        a.size = 8u;
        a.key = 90u;
        a.anchor_key = 1u;
        a.items = menu_rows;
        a.user = c;
        c->probe_status[5] = (uint32_t)c->call(ctx, VIVA_OP_MENU, &a, &state);
    }
    /* 6: menu with unknown flags. */
    {
        VivaMenuArgs a;
        memset(&a, 0, sizeof a);
        a.size = (uint32_t)sizeof a;
        a.key = 91u;
        a.anchor_key = 10u;
        a.flags = 1u << 10;
        a.items = menu_rows;
        a.user = c;
        c->probe_status[6] = (uint32_t)viva_menu(c->call, ctx, &a, &state);
    }
    /* 7: menu anchored to an element that was not declared. */
    {
        VivaMenuArgs a;
        memset(&a, 0, sizeof a);
        a.size = (uint32_t)sizeof a;
        a.key = 92u;
        a.anchor_key = 999u;
        a.items = menu_rows;
        a.user = c;
        c->probe_status[7] = (uint32_t)viva_menu(c->call, ctx, &a, &state);
    }
    /* 8: menu with open outside {0,1}. */
    {
        VivaMenuArgs a;
        memset(&a, 0, sizeof a);
        a.size = (uint32_t)sizeof a;
        a.key = 93u;
        a.anchor_key = 1u;
        a.open = 2u;
        a.items = menu_rows;
        a.user = c;
        c->probe_status[8] = (uint32_t)viva_menu(c->call, ctx, &a, &state);
    }
    /* 9: menu row outside any menu. */
    c->probe_status[9] = (uint32_t)row_item(c, ctx, "Stray", 5u, 0u, &clicked);
    /* 10: popover with an unknown side. */
    {
        VivaPopoverArgs a;
        memset(&a, 0, sizeof a);
        a.size = (uint32_t)sizeof a;
        a.key = 94u;
        a.anchor_key = 1u;
        a.side = 9u;
        c->probe_status[10] = (uint32_t)viva_popover(c->call, ctx, &a, &state);
    }
    /* 11: popover with NaN width. */
    {
        float nan = __builtin_nanf("");
        VivaPopoverArgs a;
        memset(&a, 0, sizeof a);
        a.size = (uint32_t)sizeof a;
        a.key = 95u;
        a.anchor_key = 1u;
        a.width = nan;
        c->probe_status[11] = (uint32_t)viva_popover(c->call, ctx, &a, &state);
    }
    /* 12: popover anchored to an element that was not declared. */
    {
        VivaPopoverArgs a;
        memset(&a, 0, sizeof a);
        a.size = (uint32_t)sizeof a;
        a.key = 96u;
        a.anchor_key = 998u;
        c->probe_status[12] = (uint32_t)viva_popover(c->call, ctx, &a, &state);
    }
    /* 13: dialog with an empty title. */
    {
        VivaStr empty = SPAN("");
        VivaDialogArgs a;
        memset(&a, 0, sizeof a);
        a.size = (uint32_t)sizeof a;
        a.key = 97u;
        a.title = &empty;
        c->probe_status[13] = (uint32_t)viva_dialog(c->call, ctx, &a, &state);
    }
    /* 14: dialog with a truncated argument struct. */
    {
        VivaStr title = SPAN("Title");
        VivaDialogArgs a;
        memset(&a, 0, sizeof a);
        a.size = 8u;
        a.key = 98u;
        a.title = &title;
        c->probe_status[14] = (uint32_t)c->call(ctx, VIVA_OP_DIALOG, &a, &state);
    }
    /* 15: dialog with a nonzero reserved field. */
    {
        VivaStr title = SPAN("Title");
        VivaDialogArgs a;
        memset(&a, 0, sizeof a);
        a.size = (uint32_t)sizeof a;
        a.key = 99u;
        a.reserved = 1u;
        a.title = &title;
        c->probe_status[15] = (uint32_t)viva_dialog(c->call, ctx, &a, &state);
    }
    /* 16: context menu with an unknown target. */
    {
        VivaContextMenuArgs a;
        memset(&a, 0, sizeof a);
        a.size = (uint32_t)sizeof a;
        a.target_key = 997u;
        a.items = context_rows;
        a.user = c;
        c->probe_status[16] = (uint32_t)viva_context_menu(c->call, ctx, &a);
    }
    /* 17: context menu with a nonzero reserved field. */
    {
        VivaContextMenuArgs a;
        memset(&a, 0, sizeof a);
        a.size = (uint32_t)sizeof a;
        a.target_key = 1u;
        a.reserved = 1u;
        a.items = context_rows;
        a.user = c;
        c->probe_status[17] = (uint32_t)viva_context_menu(c->call, ctx, &a);
    }
    /* 18: a control with the previous lifecycle generation is rejected. */
    {
        VivaControlArgs a;
        memset(&a, 0, sizeof a);
        a.size = (uint32_t)sizeof a;
        a.key = 199u;
        a.role = VIVA_ROLE_BUTTON;
        a.owner = c->owner;
        a.generation = c->generation - 1u;
        c->probe_status[18] = (uint32_t)viva_control(c->call, ctx, &a, &state);
    }
    return VIVA_OK;
}

static VivaStatus VIVA_CALL root_children(VivaCtx ctx, void *user) {
    Client *c = (Client *)user;
    VivaStatus st;
    uint32_t clicked = 0u;
    uint32_t state = 0u;

    if (c->scene == 1u) {
        return run_probes(c, ctx);
    }
    {
        VivaLayoutArgs l;
        memset(&l, 0, sizeof l);
        l.size = (uint32_t)sizeof l;
        l.mask = VIVA_LAYOUT_HEIGHT;
        l.height = 150.0f;
        st = viva_layout(c->call, ctx, &l);
        if (st != VIVA_OK) {
            return st;
        }
        st = viva_spacer(c->call, ctx);
        if (st != VIVA_OK) {
            return st;
        }
    }
    st = viva_tooltip(c->call, ctx, VIVA_TOOLTIP_SIDE_TOP, "Tool actions tip", 16u);
    if (st != VIVA_OK) {
        return st;
    }
    st = viva_button(c->call, ctx, 10u, "Tools", 5u, &clicked);
    if (st != VIVA_OK) {
        return st;
    }
    if (clicked != 0u) {
        c->trigger_clicks++;
        c->menu_open = c->menu_open != 0u ? 0u : 1u;
    }
    st = viva_button(c->call, ctx, 11u, "Panel", 5u, &clicked);
    if (st != VIVA_OK) {
        return st;
    }
    if (clicked != 0u) {
        c->panel_open = c->panel_open != 0u ? 0u : 1u;
    }
    st = viva_button(c->call, ctx, 12u, "Dialog", 6u, &clicked);
    if (st != VIVA_OK) {
        return st;
    }
    if (clicked != 0u) {
        c->dialog_open = c->dialog_open != 0u ? 0u : 1u;
    }
    st = viva_button(c->call, ctx, 13u, "Surface", 7u, &clicked);
    if (st != VIVA_OK) {
        return st;
    }
    {
        VivaMenuArgs a;
        memset(&a, 0, sizeof a);
        a.size = (uint32_t)sizeof a;
        a.key = 1u;
        a.anchor_key = 10u;
        a.flags = 0u;
        a.align = VIVA_ALIGN_START;
        a.open = c->menu_open;
        a.items = menu_rows;
        a.user = c;
        st = viva_menu(c->call, ctx, &a, &state);
        if (st != VIVA_OK) {
            return st;
        }
        c->menu_state = state;
        if ((state & VIVA_OVERLAY_DISMISSED) != 0u) {
            c->menu_dismissed++;
        }
        c->menu_open = (state & VIVA_OVERLAY_OPEN) != 0u ? 1u : 0u;
    }
    {
        VivaContextMenuArgs a;
        memset(&a, 0, sizeof a);
        a.size = (uint32_t)sizeof a;
        a.target_key = 13u;
        a.items = context_rows;
        a.user = c;
        st = viva_context_menu(c->call, ctx, &a);
        if (st != VIVA_OK) {
            return st;
        }
    }
    {
        VivaStr title = SPAN("Panel");
        VivaStr desc = SPAN("Panel actions");
        VivaPopoverArgs a;
        memset(&a, 0, sizeof a);
        a.size = (uint32_t)sizeof a;
        a.key = 2u;
        a.anchor_key = 11u;
        a.side = VIVA_POPOVER_BOTTOM;
        a.align = VIVA_ALIGN_START;
        a.open = c->panel_open;
        a.offset = 4.0f;
        a.width = 220.0f;
        a.title = &title;
        a.description = &desc;
        a.body = popover_body;
        a.user = c;
        st = viva_popover(c->call, ctx, &a, &state);
        if (st != VIVA_OK) {
            return st;
        }
        c->popover_state = state;
        if ((state & VIVA_OVERLAY_DISMISSED) != 0u) {
            c->popover_dismissed++;
        }
        c->panel_open = (state & VIVA_OVERLAY_OPEN) != 0u ? 1u : 0u;
    }
    {
        VivaStr title = SPAN("Editor");
        VivaStr desc = SPAN("Dialog body");
        VivaDialogArgs a;
        memset(&a, 0, sizeof a);
        a.size = (uint32_t)sizeof a;
        a.key = 3u;
        a.width = 320.0f;
        a.height = 200.0f;
        a.open = c->dialog_open;
        a.title = &title;
        a.description = &desc;
        a.body = dialog_body;
        a.body_user = c;
        a.footer = dialog_footer;
        a.footer_user = c;
        st = viva_dialog(c->call, ctx, &a, &state);
        if (st != VIVA_OK) {
            return st;
        }
        c->dialog_state = state;
        if ((state & VIVA_OVERLAY_DISMISSED) != 0u) {
            c->dialog_dismissed++;
        }
        c->dialog_open = (state & VIVA_OVERLAY_OPEN) != 0u ? 1u : 0u;
    }
    return VIVA_OK;
}

static VivaStatus overlay_form_input(Client *c, VivaCtx ctx, uint32_t key, uint32_t slot_idx, uint32_t is_area,
                                     const char *aria_label, const char *seed, const char *prefix) {
    VivaStr val;
    VivaStr lbl;
    VivaTextInputArgs a;
    VivaInputState st_out;
    VivaLayoutArgs lay;
    VivaStatus st;
    char label[128];
    int n;

    memset(&lay, 0, sizeof lay);
    lay.size = (uint32_t)sizeof lay;
    lay.mask = VIVA_LAYOUT_WIDTH | VIVA_LAYOUT_HEIGHT;
    lay.width = 160.0f;
    lay.height = is_area ? 48.0f : 32.0f;
    st = viva_layout(c->call, ctx, &lay);
    if (st != VIVA_OK) {
        return st;
    }
    memset(&a, 0, sizeof a);
    a.size = (uint32_t)sizeof a;
    a.key = key;
    a.owner = c->owner;
    a.generation = c->generation;
    lbl.data = aria_label;
    lbl.len = (uint32_t)strlen(aria_label);
    lbl.reserved = 0u;
    a.label = &lbl;
    if (!c->form_seeded[slot_idx]) {
        val.data = seed;
        val.len = (uint32_t)strlen(seed);
        val.reserved = 0u;
        a.value = &val;
        c->form_seeded[slot_idx] = 1u;
    }
    memset(&st_out, 0, sizeof st_out);
    st_out.size = (uint32_t)sizeof st_out;
    st = is_area ? viva_text_area(c->call, ctx, &a, &st_out) : viva_text_field(c->call, ctx, &a, &st_out);
    if (st != VIVA_OK) {
        return st;
    }
    n = snprintf(label, sizeof label, "%s%.*s", prefix, (int)st_out.value.len,
                 st_out.value.data ? st_out.value.data : "");
    if (n <= 0 || (size_t)n >= sizeof label) {
        return VIVA_ERR_INTERNAL;
    }
    return viva_text(c->call, ctx, 0u, label, (uint32_t)n);
}

static VivaStatus VIVA_CALL form_popover_body(VivaCtx ctx, void *user) {
    return overlay_form_input((Client *)user, ctx, 0u, 1u, 0u, "Popover field", "POP", "pop:");
}

static VivaStatus VIVA_CALL form_dialog_body(VivaCtx ctx, void *user) {
    return overlay_form_input((Client *)user, ctx, 0u, 2u, 0u, "Dialog body field", "BODY", "body:");
}

static VivaStatus VIVA_CALL form_dialog_footer(VivaCtx ctx, void *user) {
    Client *c = (Client *)user;
    uint32_t key = c->probe == 3u ? 0u : 1u;
    return overlay_form_input(c, ctx, key, 3u, 0u, "Dialog footer field", "FOOTER", "footer:");
}

static VivaStatus VIVA_CALL form_overlay_root(VivaCtx ctx, void *user) {
    Client *c = (Client *)user;
    uint32_t clicked = 0u;
    uint32_t state = 0u;
    VivaStatus st;

    st = overlay_form_input(c, ctx, 0u, 0u, c->probe == 1u ? 1u : 0u, "Outer field", "OUTER", "outer:");
    if (st != VIVA_OK) {
        return st;
    }
    st = overlay_form_input(c, ctx, 1u, 4u, 0u, "Outer field 1", "OUTER1", "outer1:");
    if (st != VIVA_OK) {
        return st;
    }
    st = viva_button(c->call, ctx, 11u, "Anchor", 6u, &clicked);
    if (st != VIVA_OK) {
        return st;
    }
    {
        VivaStr title = SPAN("Pop");
        VivaPopoverArgs a;
        memset(&a, 0, sizeof a);
        a.size = (uint32_t)sizeof a;
        a.key = 2u;
        a.anchor_key = 11u;
        a.side = VIVA_POPOVER_BOTTOM;
        a.align = VIVA_ALIGN_START;
        a.open = c->panel_open;
        a.width = 200.0f;
        a.title = &title;
        a.body = form_popover_body;
        a.user = c;
        st = viva_popover(c->call, ctx, &a, &state);
        if (st != VIVA_OK) {
            return st;
        }
        c->panel_open = (state & VIVA_OVERLAY_OPEN) != 0u ? 1u : 0u;
    }
    {
        VivaStr title = SPAN("Dlg");
        VivaDialogArgs a;
        memset(&a, 0, sizeof a);
        a.size = (uint32_t)sizeof a;
        a.key = 3u;
        a.width = 280.0f;
        a.height = 240.0f;
        a.open = c->dialog_open;
        a.title = &title;
        if (c->probe != 3u) {
            a.body = form_dialog_body;
            a.body_user = c;
        }
        if (c->probe != 2u) {
            a.footer = form_dialog_footer;
            a.footer_user = c;
        }
        st = viva_dialog(c->call, ctx, &a, &state);
        if (st != VIVA_OK) {
            return st;
        }
        c->dialog_open = (state & VIVA_OVERLAY_OPEN) != 0u ? 1u : 0u;
    }
    return VIVA_OK;
}

static VivaStatus VIVA_CALL client_draw(VivaCtx ctx, void *instance) {
    Client *c = (Client *)instance;
    if (c == NULL || c->call == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->last_ctx = ctx;
    if (c->scene == 2u) {
        return viva_column(c->call, ctx, 1u, 1.0f, 8.0f, form_overlay_root, c);
    }
    return viva_column(c->call, ctx, 1u, 1.0f, 8.0f, root_children, c);
}

static VivaStatus VIVA_CALL client_stop(void *instance) {
    if (instance == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    return VIVA_OK;
}

static VivaStatus VIVA_CALL client_destroy(void *instance) {
    if (instance == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    free(instance);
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

/* ---- host test controls ------------------------------------------------- */

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_overlay_set_scene(void *instance, uint32_t scene, uint32_t probe) {
    Client *c = (Client *)instance;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->scene = scene;
    c->probe = probe;
    return VIVA_OK;
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_overlay_set_open(void *instance, uint32_t which, uint32_t open) {
    Client *c = (Client *)instance;
    if (c == NULL || which > 2u) {
        return VIVA_ERR_INVALID_ARG;
    }
    if (which == 0u) {
        c->menu_open = open != 0u ? 1u : 0u;
    } else if (which == 1u) {
        c->panel_open = open != 0u ? 1u : 0u;
    } else {
        c->dialog_open = open != 0u ? 1u : 0u;
    }
    return VIVA_OK;
}

VIVA_PLUGIN_EXPORT int32_t VIVA_CALL viva_overlay_stat(void *instance, uint32_t which) {
    Client *c = (Client *)instance;
    if (c == NULL) {
        return -1;
    }
    switch (which) {
    case 0: return (int32_t)c->menu_state;
    case 1: return (int32_t)c->popover_state;
    case 2: return (int32_t)c->dialog_state;
    case 3: return c->menu_rename;
    case 4: return c->menu_copy;
    case 5: return c->menu_delete;
    case 6: return c->menu_left;
    case 7: return c->menu_right;
    case 8: return c->menu_open_events;
    case 9: return c->context_connect;
    case 10: return c->panel_clicks;
    case 11: return c->dialog_clicks;
    case 12: return c->footer_clicks;
    case 13: return c->trigger_clicks;
    case 14: return c->menu_dismissed;
    case 15: return c->popover_dismissed;
    case 16: return c->dialog_dismissed;
    default: return -1;
    }
}

VIVA_PLUGIN_EXPORT int32_t VIVA_CALL viva_overlay_global(void *instance, uint32_t which, uint64_t unused) {
    (void)instance;
    (void)unused;
    switch (which) {
    case 0: return g_menu_rows;
    case 1: return g_context_rows;
    case 2: return g_popover_body;
    case 3: return g_dialog_body;
    case 4: return g_dialog_footer;
    default: return -1;
    }
}

VIVA_PLUGIN_EXPORT int32_t VIVA_CALL viva_overlay_probe_status(void *instance, uint32_t which) {
    Client *c = (Client *)instance;
    if (c == NULL || which >= 24u) {
        return -1;
    }
    return (int32_t)c->probe_status[which];
}

/* Replays an overlay call with the ctx of the last draw after the host has
   invalidated it; the host must refuse it with STALE_CTX. */
VIVA_PLUGIN_EXPORT int32_t VIVA_CALL viva_overlay_replay(void *instance, uint32_t which) {
    Client *c = (Client *)instance;
    VivaCtx ctx;
    uint32_t state = 0u;
    uint32_t clicked = 0u;

    if (c == NULL || c->last_ctx == (VivaCtx)0) {
        return -1;
    }
    ctx = c->last_ctx;
    switch (which) {
    case 0:
        return (int32_t)viva_tooltip(c->call, ctx, 0u, "tip", 3u);
    case 1: {
        VivaMenuArgs a;
        memset(&a, 0, sizeof a);
        a.size = (uint32_t)sizeof a;
        a.key = 1u;
        a.anchor_key = 10u;
        a.items = menu_rows;
        a.user = c;
        return (int32_t)viva_menu(c->call, ctx, &a, &state);
    }
    case 2: {
        VivaContextMenuArgs a;
        memset(&a, 0, sizeof a);
        a.size = (uint32_t)sizeof a;
        a.target_key = 13u;
        a.items = context_rows;
        a.user = c;
        return (int32_t)viva_context_menu(c->call, ctx, &a);
    }
    case 3:
        return (int32_t)row_item(c, ctx, "Rename", 6u, 0u, &clicked);
    case 4: {
        VivaPopoverArgs a;
        memset(&a, 0, sizeof a);
        a.size = (uint32_t)sizeof a;
        a.key = 2u;
        a.anchor_key = 11u;
        return (int32_t)viva_popover(c->call, ctx, &a, &state);
    }
    case 5: {
        VivaStr title = SPAN("Editor");
        VivaDialogArgs a;
        memset(&a, 0, sizeof a);
        a.size = (uint32_t)sizeof a;
        a.key = 3u;
        a.title = &title;
        return (int32_t)viva_dialog(c->call, ctx, &a, &state);
    }
    default:
        return -1;
    }
}
