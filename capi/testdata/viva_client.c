/*
 * A minimal real client of viva.h: a task list whose state lives in C.
 *
 * It is the acceptance client for both host backends. It includes viva.h and
 * nothing from Viva, links no Viva code, and starts no window, no Go runtime
 * and no second Viva: everything it shows is declared through the single call
 * entry the host hands it.
 *
 * The exported viva_client_* functions are the host test's controls, not part
 * of the ABI contract: they let a test set the scene and read what the client
 * observed.
 */

#include "viva.h"

#include <math.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#define CLIENT_MAX_TASKS 16
#define CLIENT_BADGE 64

/* The host entry is the same for every instance in a process; keep it so a
   test can request a redraw for an owner/generation after its instance is
   gone. */
static VivaCall client_call;
static VivaStatus client_open_status = VIVA_OK;
static VivaStatus client_stop_redraw_status = VIVA_OK;

/* Defaults of the mutable plugin table; tests can override the header to
   prove an incompatible build is refused by the host. */
static uint32_t client_plugin_major = VIVA_ABI_MAJOR;
static uint32_t client_plugin_minor = VIVA_ABI_MINOR;
static uint32_t client_plugin_build = VIVA_BUILD_ID;
static uint32_t client_plugin_size = (uint32_t)sizeof(VivaPlugin);
static uint64_t client_plugin_features = 0u;

/* The length of a string literal, without its terminator: a plugin declares a
   span, and a span that includes the terminator is a different string. */
#define CLIENT_SPAN(literal) (literal), (uint32_t)(sizeof(literal) - 1)

typedef struct Client {
    VivaCall call;
    uint64_t owner;
    uint64_t generation;

    uint32_t tasks;
    uint32_t fail_row; /* 1-based row whose children callback fails; 0 = none */
    VivaStatus stop_status;
    VivaStatus destroy_status;
    int done[CLIENT_MAX_TASKS];
    int clicks;

    int draw_count;
    uint32_t clicked_last_frame;
    VivaStatus stale_status;  /* status of replaying the previous draw's context */
    VivaStatus redraw_status; /* status of the last redraw request */

    int probe_truncated;
    VivaStatus truncated_status[4]; /* box, text, button, redraw */

    uint32_t scene;          /* 0 = task list, 1 = layout, 2 = explicit zero, 3 = style */
    int probe_layout;        /* 0 = off, 1 = status probes, 2 = dangling layout */
    VivaStatus layout_status[16];
    int probe_style;         /* 0 = off, 1 = status probes, 2 = dangling style */
    VivaStatus style_status[14];

    VivaCtx last_ctx; /* kept only to prove the host refuses it afterwards */

    char badge[CLIENT_BADGE];
    uint32_t badge_len;
} Client;

/* One row's children: the row itself is declared by the host, this declares
   what is inside it. `user` points at the caller's stack frame, which is alive
   because the host calls this synchronously. */
typedef struct RowArgs {
    Client *client;
    uint32_t row; /* 0-based */
} RowArgs;

static VivaStatus VIVA_CALL row_children(VivaCtx ctx, void *user);
static VivaStatus VIVA_CALL body_children(VivaCtx ctx, void *user);
static VivaStatus VIVA_CALL badge_children(VivaCtx ctx, void *user);

static VivaStatus VIVA_CALL row_children(VivaCtx ctx, void *user) {
    RowArgs *args = (RowArgs *)user;
    Client *c = args->client;
    char label[64];
    uint32_t clicked = 0;
    int n;
    VivaStatus st;

    if (c->fail_row == args->row + 1) {
        /* Declare one control and then fail. The host must still close the row
           it is inside, so the parent scope comes back for the next sibling. */
        viva_text(c->call, ctx, 1, CLIENT_SPAN("C: failing row"));
        return VIVA_ERR_CALLBACK;
    }

    n = snprintf(label, sizeof label, "%s %u", c->done[args->row] ? "Undo" : "Mark done", args->row + 1);
    if (n < 0) {
        return VIVA_ERR_INTERNAL;
    }
    st = viva_button(c->call, ctx, 1, label, (uint32_t)n, &clicked);
    if (st != VIVA_OK) {
        return st;
    }
    if (clicked) {
        c->done[args->row] = !c->done[args->row];
        c->clicks++;
        c->clicked_last_frame = 1;
        /* The client changed what it shows. A memoised slot is declared again
           only when its revision moves, so ask the host to move it. */
        c->redraw_status = viva_request_redraw(c->call, c->owner, c->generation);
    }
    return VIVA_OK;
}

/* A nested column: depth two under the root column. */
static VivaStatus VIVA_CALL badge_children(VivaCtx ctx, void *user) {
    Client *c = (Client *)user;
    char text[CLIENT_BADGE + 8];
    int n;
    VivaStatus st;

    n = snprintf(text, sizeof text, "Badge: %.*s", (int)c->badge_len, c->badge);
    if (n < 0) {
        return VIVA_ERR_INTERNAL;
    }
    st = viva_text(c->call, ctx, 1, text, (uint32_t)n);
    if (st != VIVA_OK) {
        return st;
    }
    return VIVA_OK;
}

static VivaStatus VIVA_CALL body_children(VivaCtx ctx, void *user) {
    Client *c = (Client *)user;
    char summary[96];
    uint32_t done = 0;
    int n;
    VivaStatus st;

    st = viva_text(c->call, ctx, 1, CLIENT_SPAN("C: tasks"));
    if (st != VIVA_OK) {
        return st;
    }

    for (uint32_t i = 0; i < c->tasks; i++) {
        RowArgs args;
        args.client = c;
        args.row = i;
        st = viva_row(c->call, ctx, 10u + i, 0.0f, 6.0f, row_children, &args);
        if (st != VIVA_OK) {
            return st;
        }
    }

    for (uint32_t i = 0; i < c->tasks && i < CLIENT_MAX_TASKS; i++) {
        if (c->done[i]) {
            done++;
        }
    }
    n = snprintf(summary, sizeof summary, "Completed: %u / Clicks: %d", done, c->clicks);
    if (n < 0) {
        return VIVA_ERR_INTERNAL;
    }
    st = viva_text(c->call, ctx, 2, summary, (uint32_t)n);
    if (st != VIVA_OK) {
        return st;
    }

    st = viva_column(c->call, ctx, 3, 0.0f, 4.0f, badge_children, c);
    if (st != VIVA_OK) {
        return st;
    }
    return VIVA_OK;
}

/* ---- grouped layout scenes ---------------------------------------------- */

static VivaLayoutArgs new_layout(uint32_t mask) {
    VivaLayoutArgs l;
    memset(&l, 0, sizeof l);
    l.size = (uint32_t)sizeof l;
    l.mask = mask;
    return l;
}

static VivaStatus VIVA_CALL layout_clip_children(VivaCtx ctx, void *user) {
    Client *c = (Client *)user;
    VivaLayoutArgs l = new_layout(VIVA_LAYOUT_WIDTH | VIVA_LAYOUT_HEIGHT);
    VivaStatus st;
    l.width = 300.0f;
    l.height = 20.0f;
    st = viva_layout(c->call, ctx, &l);
    if (st != VIVA_OK) {
        return st;
    }
    return viva_text(c->call, ctx, 1, CLIENT_SPAN("L: clipped long text that overflows"));
}

static VivaStatus VIVA_CALL layout_row_children(VivaCtx ctx, void *user) {
    Client *c = (Client *)user;
    VivaLayoutArgs l;
    VivaStatus st;
    uint32_t clicked = 0;

    l = new_layout(VIVA_LAYOUT_WIDTH | VIVA_LAYOUT_HEIGHT);
    l.width = 40.0f;
    l.height = 20.0f;
    if ((st = viva_layout(c->call, ctx, &l)) != VIVA_OK) {
        return st;
    }
    if ((st = viva_text(c->call, ctx, 1, CLIENT_SPAN("L: a"))) != VIVA_OK) {
        return st;
    }
    l = new_layout(VIVA_LAYOUT_WIDTH | VIVA_LAYOUT_HEIGHT);
    l.width = 80.0f;
    l.height = 24.0f;
    if ((st = viva_layout(c->call, ctx, &l)) != VIVA_OK) {
        return st;
    }
    if ((st = viva_button(c->call, ctx, 2, CLIENT_SPAN("L: btn"), &clicked)) != VIVA_OK) {
        return st;
    }
    l = new_layout(VIVA_LAYOUT_WIDTH | VIVA_LAYOUT_HEIGHT);
    l.width = 60.0f;
    l.height = 20.0f;
    if ((st = viva_layout(c->call, ctx, &l)) != VIVA_OK) {
        return st;
    }
    return viva_text(c->call, ctx, 3, CLIENT_SPAN("L: b"));
}

static VivaStatus VIVA_CALL layout_root_children(VivaCtx ctx, void *user) {
    Client *c = (Client *)user;
    VivaLayoutArgs l;
    VivaStatus st;

    l = new_layout(VIVA_LAYOUT_WIDTH | VIVA_LAYOUT_HEIGHT);
    l.width = 180.0f;
    l.height = 28.0f;
    if ((st = viva_layout(c->call, ctx, &l)) != VIVA_OK) {
        return st;
    }
    if ((st = viva_text(c->call, ctx, 1, CLIENT_SPAN("L: fixed"))) != VIVA_OK) {
        return st;
    }

    l = new_layout(VIVA_LAYOUT_WIDTH | VIVA_LAYOUT_HEIGHT | VIVA_LAYOUT_GAP | VIVA_LAYOUT_ITEMS |
                   VIVA_LAYOUT_JUSTIFY | VIVA_LAYOUT_PAD_TOP | VIVA_LAYOUT_PAD_RIGHT |
                   VIVA_LAYOUT_PAD_BOTTOM | VIVA_LAYOUT_PAD_LEFT);
    l.width = 280.0f;
    l.height = 56.0f;
    l.gap = 10.0f;
    l.items = VIVA_ALIGN_CENTER;
    l.justify = VIVA_ALIGN_BETWEEN;
    l.pad_top = 4.0f;
    l.pad_right = 6.0f;
    l.pad_bottom = 8.0f;
    l.pad_left = 10.0f;
    if ((st = viva_layout(c->call, ctx, &l)) != VIVA_OK) {
        return st;
    }
    if ((st = viva_row(c->call, ctx, 2, 0.0f, 0.0f, layout_row_children, c)) != VIVA_OK) {
        return st;
    }

    l = new_layout(VIVA_LAYOUT_WIDTH | VIVA_LAYOUT_HEIGHT | VIVA_LAYOUT_CLIP | VIVA_LAYOUT_GROW |
                   VIVA_LAYOUT_SHRINK | VIVA_LAYOUT_MIN_WIDTH | VIVA_LAYOUT_MAX_WIDTH |
                   VIVA_LAYOUT_MIN_HEIGHT | VIVA_LAYOUT_MAX_HEIGHT | VIVA_LAYOUT_BASIS);
    l.width = 120.0f;
    l.height = 48.0f;
    l.clip = 1u;
    l.grow = 1.0f;
    l.shrink = 2.0f;
    l.min_width = 100.0f;
    l.max_width = 200.0f;
    l.min_height = 40.0f;
    l.max_height = 120.0f;
    l.basis = 90.0f;
    if ((st = viva_layout(c->call, ctx, &l)) != VIVA_OK) {
        return st;
    }
    if ((st = viva_column(c->call, ctx, 3, 0.0f, 0.0f, layout_clip_children, c)) != VIVA_OK) {
        return st;
    }

    l = new_layout(VIVA_LAYOUT_WIDTH | VIVA_LAYOUT_HEIGHT | VIVA_LAYOUT_SELF);
    l.width = 70.0f;
    l.height = 24.0f;
    l.self = VIVA_ALIGN_END;
    if ((st = viva_layout(c->call, ctx, &l)) != VIVA_OK) {
        return st;
    }
    if ((st = viva_text(c->call, ctx, 4, CLIENT_SPAN("L: self"))) != VIVA_OK) {
        return st;
    }
    return viva_text(c->call, ctx, 5, CLIENT_SPAN("L: tail"));
}

static VivaStatus VIVA_CALL layout_zero_row_children(VivaCtx ctx, void *user) {
    Client *c = (Client *)user;
    VivaLayoutArgs l;
    VivaStatus st;
    l = new_layout(VIVA_LAYOUT_WIDTH | VIVA_LAYOUT_HEIGHT);
    l.width = 50.0f;
    l.height = 18.0f;
    if ((st = viva_layout(c->call, ctx, &l)) != VIVA_OK) {
        return st;
    }
    if ((st = viva_text(c->call, ctx, 1, CLIENT_SPAN("L: row a"))) != VIVA_OK) {
        return st;
    }
    if ((st = viva_layout(c->call, ctx, &l)) != VIVA_OK) {
        return st;
    }
    return viva_text(c->call, ctx, 2, CLIENT_SPAN("L: row b"));
}

static VivaStatus VIVA_CALL layout_zero_children(VivaCtx ctx, void *user) {
    Client *c = (Client *)user;
    VivaLayoutArgs l;
    VivaStatus st;
    uint32_t clicked = 0;

    if ((st = viva_button(c->call, ctx, 1, CLIENT_SPAN("L: default"), &clicked)) != VIVA_OK) {
        return st;
    }
    l = new_layout(VIVA_LAYOUT_PAD_TOP | VIVA_LAYOUT_PAD_RIGHT | VIVA_LAYOUT_PAD_BOTTOM | VIVA_LAYOUT_PAD_LEFT);
    if ((st = viva_layout(c->call, ctx, &l)) != VIVA_OK) {
        return st;
    }
    if ((st = viva_button(c->call, ctx, 2, CLIENT_SPAN("L: zero pad"), &clicked)) != VIVA_OK) {
        return st;
    }
    l = new_layout(VIVA_LAYOUT_PAD_LEFT);
    if ((st = viva_layout(c->call, ctx, &l)) != VIVA_OK) {
        return st;
    }
    if ((st = viva_button(c->call, ctx, 3, CLIENT_SPAN("L: zero left"), &clicked)) != VIVA_OK) {
        return st;
    }
    if ((st = viva_text(c->call, ctx, 4, CLIENT_SPAN("L: auto"))) != VIVA_OK) {
        return st;
    }
    l = new_layout(VIVA_LAYOUT_WIDTH);
    l.width = 0.0f;
    if ((st = viva_layout(c->call, ctx, &l)) != VIVA_OK) {
        return st;
    }
    if ((st = viva_text(c->call, ctx, 5, CLIENT_SPAN("L: zero width"))) != VIVA_OK) {
        return st;
    }
    l = new_layout(VIVA_LAYOUT_GROW | VIVA_LAYOUT_SHRINK | VIVA_LAYOUT_GAP);
    if ((st = viva_layout(c->call, ctx, &l)) != VIVA_OK) {
        return st;
    }
    return viva_row(c->call, ctx, 6, 0.0f, 0.0f, layout_zero_row_children, c);
}

/* ---- grouped style scenes ----------------------------------------------- */

static VivaColor literal_color(uint8_t r, uint8_t g, uint8_t b, uint8_t a) {
    VivaColor c;
    c.r = r;
    c.g = g;
    c.b = b;
    c.a = a;
    c.token = VIVA_COLOR_LITERAL;
    return c;
}

static VivaColor token_color(uint32_t token) {
    VivaColor c;
    memset(&c, 0, sizeof c);
    c.token = token;
    return c;
}

static VivaStyleArgs new_style(uint32_t mask) {
    VivaStyleArgs s;
    memset(&s, 0, sizeof s);
    s.size = (uint32_t)sizeof s;
    s.mask = mask;
    return s;
}

static VivaStatus VIVA_CALL style_semantic_children(VivaCtx ctx, void *user) {
    Client *c = (Client *)user;
    VivaLayoutArgs l = new_layout(VIVA_LAYOUT_WIDTH | VIVA_LAYOUT_HEIGHT);
    VivaStyleArgs s = new_style(VIVA_STYLE_FOREGROUND);
    VivaStatus st;
    l.width = 184.0f;
    l.height = 20.0f;
    if ((st = viva_layout(c->call, ctx, &l)) != VIVA_OK) {
        return st;
    }
    s.foreground = token_color(VIVA_COLOR_PRIMARY_FOREGROUND);
    if ((st = viva_style(c->call, ctx, &s)) != VIVA_OK) {
        return st;
    }
    return viva_text(c->call, ctx, 1, CLIENT_SPAN("S: semantic"));
}

static VivaStatus VIVA_CALL style_row_children(VivaCtx ctx, void *user) {
    Client *c = (Client *)user;
    VivaLayoutArgs l = new_layout(VIVA_LAYOUT_WIDTH | VIVA_LAYOUT_HEIGHT);
    VivaStyleArgs s = new_style(VIVA_STYLE_FOREGROUND);
    VivaStatus st;
    l.width = 80.0f;
    l.height = 20.0f;
    if ((st = viva_layout(c->call, ctx, &l)) != VIVA_OK) {
        return st;
    }
    s.foreground = token_color(VIVA_COLOR_MUTED_FOREGROUND);
    if ((st = viva_style(c->call, ctx, &s)) != VIVA_OK) {
        return st;
    }
    return viva_text(c->call, ctx, 1, CLIENT_SPAN("S: muted"));
}

static VivaStatus VIVA_CALL style_root_children(VivaCtx ctx, void *user) {
    Client *c = (Client *)user;
    VivaLayoutArgs l;
    VivaStyleArgs s;
    VivaStatus st;

    l = new_layout(VIVA_LAYOUT_WIDTH | VIVA_LAYOUT_HEIGHT);
    l.width = 200.0f;
    l.height = 32.0f;
    if ((st = viva_layout(c->call, ctx, &l)) != VIVA_OK) {
        return st;
    }
    s = new_style(VIVA_STYLE_BACKGROUND | VIVA_STYLE_FOREGROUND | VIVA_STYLE_BORDER_WIDTH |
                  VIVA_STYLE_BORDER_COLOR | VIVA_STYLE_RADIUS);
    s.background = literal_color(200, 30, 40, 255);
    s.foreground = literal_color(255, 255, 255, 255);
    s.border_width = 2.0f;
    s.border_color = literal_color(10, 20, 30, 255);
    s.radius = 8.0f;
    if ((st = viva_style(c->call, ctx, &s)) != VIVA_OK) {
        return st;
    }
    if ((st = viva_text(c->call, ctx, 1, CLIENT_SPAN("S: literal"))) != VIVA_OK) {
        return st;
    }

    l = new_layout(VIVA_LAYOUT_WIDTH | VIVA_LAYOUT_HEIGHT | VIVA_LAYOUT_PAD_TOP |
                   VIVA_LAYOUT_PAD_RIGHT | VIVA_LAYOUT_PAD_BOTTOM | VIVA_LAYOUT_PAD_LEFT);
    l.width = 200.0f;
    l.height = 48.0f;
    l.pad_top = 8.0f;
    l.pad_right = 8.0f;
    l.pad_bottom = 8.0f;
    l.pad_left = 8.0f;
    if ((st = viva_layout(c->call, ctx, &l)) != VIVA_OK) {
        return st;
    }
    s = new_style(VIVA_STYLE_BACKGROUND | VIVA_STYLE_BORDER_WIDTH | VIVA_STYLE_BORDER_COLOR | VIVA_STYLE_RADIUS);
    s.background = token_color(VIVA_COLOR_PRIMARY);
    s.border_width = 1.0f;
    s.border_color = token_color(VIVA_COLOR_BORDER);
    s.radius = 6.0f;
    if ((st = viva_style(c->call, ctx, &s)) != VIVA_OK) {
        return st;
    }
    if ((st = viva_column(c->call, ctx, 2, 0.0f, 0.0f, style_semantic_children, c)) != VIVA_OK) {
        return st;
    }

    l = new_layout(VIVA_LAYOUT_WIDTH | VIVA_LAYOUT_HEIGHT | VIVA_LAYOUT_GAP | VIVA_LAYOUT_ITEMS |
                   VIVA_LAYOUT_PAD_TOP | VIVA_LAYOUT_PAD_RIGHT | VIVA_LAYOUT_PAD_BOTTOM |
                   VIVA_LAYOUT_PAD_LEFT);
    l.width = 200.0f;
    l.height = 36.0f;
    l.gap = 6.0f;
    l.items = VIVA_ALIGN_CENTER;
    l.pad_top = 4.0f;
    l.pad_right = 4.0f;
    l.pad_bottom = 4.0f;
    l.pad_left = 4.0f;
    if ((st = viva_layout(c->call, ctx, &l)) != VIVA_OK) {
        return st;
    }
    s = new_style(VIVA_STYLE_BACKGROUND | VIVA_STYLE_BORDER_WIDTH | VIVA_STYLE_BORDER_COLOR | VIVA_STYLE_RADIUS);
    s.background = token_color(VIVA_COLOR_MUTED);
    s.border_width = 1.0f;
    s.border_color = token_color(VIVA_COLOR_BORDER);
    s.radius = 4.0f;
    if ((st = viva_style(c->call, ctx, &s)) != VIVA_OK) {
        return st;
    }
    if ((st = viva_row(c->call, ctx, 3, 0.0f, 0.0f, style_row_children, c)) != VIVA_OK) {
        return st;
    }

    l = new_layout(VIVA_LAYOUT_WIDTH | VIVA_LAYOUT_HEIGHT);
    l.width = 120.0f;
    l.height = 24.0f;
    if ((st = viva_layout(c->call, ctx, &l)) != VIVA_OK) {
        return st;
    }
    s = new_style(VIVA_STYLE_BORDER_WIDTH | VIVA_STYLE_RADIUS);
    s.border_width = 0.0f;
    s.radius = 0.0f;
    if ((st = viva_style(c->call, ctx, &s)) != VIVA_OK) {
        return st;
    }
    return viva_text(c->call, ctx, 4, CLIENT_SPAN("S: zero"));
}

static VivaStatus draw_style_scene(Client *c, VivaCtx ctx) {
    VivaLayoutArgs l = new_layout(VIVA_LAYOUT_WIDTH | VIVA_LAYOUT_HEIGHT | VIVA_LAYOUT_GAP |
                                  VIVA_LAYOUT_PAD_TOP | VIVA_LAYOUT_PAD_RIGHT |
                                  VIVA_LAYOUT_PAD_BOTTOM | VIVA_LAYOUT_PAD_LEFT);
    VivaStyleArgs s = new_style(VIVA_STYLE_BACKGROUND | VIVA_STYLE_BORDER_WIDTH |
                                VIVA_STYLE_BORDER_COLOR | VIVA_STYLE_RADIUS);
    VivaStatus st;
    l.width = 240.0f;
    l.height = 200.0f;
    l.gap = 8.0f;
    l.pad_top = 10.0f;
    l.pad_right = 10.0f;
    l.pad_bottom = 10.0f;
    l.pad_left = 10.0f;
    if ((st = viva_layout(c->call, ctx, &l)) != VIVA_OK) {
        return st;
    }
    s.background = token_color(VIVA_COLOR_CARD);
    s.border_width = 1.0f;
    s.border_color = token_color(VIVA_COLOR_BORDER);
    s.radius = 10.0f;
    if ((st = viva_style(c->call, ctx, &s)) != VIVA_OK) {
        return st;
    }
    return viva_column(c->call, ctx, 1, 0.0f, 0.0f, style_root_children, c);
}

static VivaStatus VIVA_CALL style_dangling_children(VivaCtx ctx, void *user) {
    Client *c = (Client *)user;
    VivaStyleArgs s = new_style(VIVA_STYLE_RADIUS);
    s.radius = 4.0f;
    if (viva_style(c->call, ctx, &s) != VIVA_OK) {
        return VIVA_ERR_INTERNAL;
    }
    return VIVA_OK;
}

static void run_style_probe(Client *c, VivaCtx ctx) {
    VivaStyleArgs s;
    VivaLayoutArgs l;

    c->style_status[0] = viva_style(c->call, ctx, NULL);

    memset(&s, 0, sizeof s);
    s.size = (uint32_t)(sizeof s - 4);
    c->style_status[1] = viva_style(c->call, ctx, &s);

    s = new_style(1u << 31);
    c->style_status[2] = viva_style(c->call, ctx, &s);

    s = new_style(VIVA_STYLE_BACKGROUND);
    s.background = token_color(99u);
    c->style_status[3] = viva_style(c->call, ctx, &s);

    s = new_style(VIVA_STYLE_BACKGROUND);
    s.background = token_color(VIVA_COLOR_TOKEN_MAX + 1u);
    c->style_status[4] = viva_style(c->call, ctx, &s);

    s = new_style(VIVA_STYLE_BORDER_WIDTH);
    s.border_width = -1.0f;
    c->style_status[5] = viva_style(c->call, ctx, &s);

    s = new_style(VIVA_STYLE_RADIUS);
    s.radius = (float)NAN;
    c->style_status[6] = viva_style(c->call, ctx, &s);

    s = new_style(VIVA_STYLE_RADIUS);
    s.radius = (float)INFINITY;
    c->style_status[7] = viva_style(c->call, ctx, &s);

    s = new_style(VIVA_STYLE_BACKGROUND);
    s.background = literal_color(1, 2, 3, 255);
    c->style_status[8] = viva_style(c->call, ctx, &s);
    s = new_style(VIVA_STYLE_RADIUS);
    s.radius = 2.0f;
    c->style_status[8] = viva_style(c->call, ctx, &s);
    c->style_status[9] = viva_text(c->call, ctx, 93, CLIENT_SPAN("S: probe pending"));

    s = new_style(0u);
    c->style_status[10] = viva_style(c->call, ctx, &s);

    l = new_layout(VIVA_LAYOUT_WIDTH);
    l.width = 10.0f;
    if (viva_layout(c->call, ctx, &l) == VIVA_OK) {
        c->style_status[11] = viva_row(c->call, ctx, 94, 0.0f, 0.0f, style_dangling_children, c);
    } else {
        c->style_status[11] = VIVA_ERR_INTERNAL;
    }

    s = new_style(VIVA_STYLE_BACKGROUND);
    s.background = literal_color(4, 5, 6, 255);
    s.foreground = token_color(99u);
    s.border_width = (float)NAN;
    s.radius = -1.0f;
    c->style_status[12] = viva_style(c->call, ctx, &s);
    c->style_status[13] = viva_text(c->call, ctx, 95, CLIENT_SPAN("S: probe garbage"));
}

static VivaStatus draw_layout_scene(Client *c, VivaCtx ctx) {
    VivaLayoutArgs l;
    VivaStatus st;
    if (c->scene == 1) {
        l = new_layout(VIVA_LAYOUT_WIDTH | VIVA_LAYOUT_HEIGHT | VIVA_LAYOUT_GAP | VIVA_LAYOUT_ITEMS |
                       VIVA_LAYOUT_JUSTIFY | VIVA_LAYOUT_PAD_TOP | VIVA_LAYOUT_PAD_RIGHT |
                       VIVA_LAYOUT_PAD_BOTTOM | VIVA_LAYOUT_PAD_LEFT);
        l.width = 320.0f;
        l.height = 240.0f;
        l.gap = 6.0f;
        l.items = VIVA_ALIGN_START;
        l.justify = VIVA_ALIGN_START;
        l.pad_top = 12.0f;
        l.pad_right = 16.0f;
        l.pad_bottom = 8.0f;
        l.pad_left = 20.0f;
        if ((st = viva_layout(c->call, ctx, &l)) != VIVA_OK) {
            return st;
        }
        return viva_column(c->call, ctx, 1, 0.0f, 0.0f, layout_root_children, c);
    }
    l = new_layout(VIVA_LAYOUT_WIDTH | VIVA_LAYOUT_HEIGHT | VIVA_LAYOUT_GAP | VIVA_LAYOUT_PAD_TOP |
                   VIVA_LAYOUT_PAD_RIGHT | VIVA_LAYOUT_PAD_BOTTOM | VIVA_LAYOUT_PAD_LEFT);
    l.width = 220.0f;
    l.height = 220.0f;
    l.gap = 4.0f;
    l.pad_top = 8.0f;
    l.pad_right = 8.0f;
    l.pad_bottom = 8.0f;
    l.pad_left = 8.0f;
    if ((st = viva_layout(c->call, ctx, &l)) != VIVA_OK) {
        return st;
    }
    return viva_column(c->call, ctx, 1, 0.0f, 0.0f, layout_zero_children, c);
}

static VivaStatus VIVA_CALL layout_dangling_children(VivaCtx ctx, void *user) {
    Client *c = (Client *)user;
    VivaLayoutArgs l = new_layout(VIVA_LAYOUT_WIDTH);
    l.width = 10.0f;
    if (viva_layout(c->call, ctx, &l) != VIVA_OK) {
        return VIVA_ERR_INTERNAL;
    }
    return VIVA_OK;
}

static void run_layout_probe(Client *c, VivaCtx ctx) {
    VivaLayoutArgs l;
    uint32_t clicked = 0;

    c->layout_status[0] = viva_layout(c->call, ctx, NULL);

    memset(&l, 0, sizeof l);
    l.size = (uint32_t)(sizeof l - 4);
    c->layout_status[1] = viva_layout(c->call, ctx, &l);

    l = new_layout(1u << 31);
    c->layout_status[2] = viva_layout(c->call, ctx, &l);

    l = new_layout(VIVA_LAYOUT_WIDTH);
    l.width = -1.0f;
    c->layout_status[3] = viva_layout(c->call, ctx, &l);

    l = new_layout(VIVA_LAYOUT_HEIGHT);
    l.height = (float)NAN;
    c->layout_status[4] = viva_layout(c->call, ctx, &l);

    l = new_layout(VIVA_LAYOUT_GAP);
    l.gap = (float)INFINITY;
    c->layout_status[5] = viva_layout(c->call, ctx, &l);

    l = new_layout(VIVA_LAYOUT_GROW);
    l.grow = 1001.0f;
    c->layout_status[6] = viva_layout(c->call, ctx, &l);

    l = new_layout(VIVA_LAYOUT_ITEMS);
    l.items = 99u;
    c->layout_status[7] = viva_layout(c->call, ctx, &l);

    l = new_layout(VIVA_LAYOUT_JUSTIFY);
    l.justify = VIVA_ALIGN_BASELINE;
    c->layout_status[8] = viva_layout(c->call, ctx, &l);

    l = new_layout(VIVA_LAYOUT_CLIP);
    l.clip = 2u;
    c->layout_status[9] = viva_layout(c->call, ctx, &l);

    l = new_layout(VIVA_LAYOUT_WIDTH);
    l.width = 10.0f;
    c->layout_status[10] = viva_layout(c->call, ctx, &l);
    l = new_layout(VIVA_LAYOUT_HEIGHT);
    l.height = 10.0f;
    c->layout_status[10] = viva_layout(c->call, ctx, &l);
    /* The first layout is still pending; this declaration consumes it. */
    c->layout_status[11] = viva_text(c->call, ctx, 90, CLIENT_SPAN("L: probe pending"));

    l = new_layout(0u);
    c->layout_status[12] = viva_layout(c->call, ctx, &l);

    c->layout_status[13] = viva_row(c->call, ctx, 91, 0.0f, 0.0f, layout_dangling_children, c);

    l = new_layout(VIVA_LAYOUT_WIDTH);
    l.width = 10.0f;
    l.height = (float)NAN;
    l.gap = (float)INFINITY;
    l.items = 99u;
    l.clip = 7u;
    c->layout_status[14] = viva_layout(c->call, ctx, &l);
    c->layout_status[15] = viva_text(c->call, ctx, 92, CLIENT_SPAN("L: probe garbage"));
    (void)clicked;
}

static VivaStatus VIVA_CALL client_draw(VivaCtx ctx, void *instance) {
    Client *c = (Client *)instance;
    VivaStatus st;

    if (c == NULL || c->call == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->draw_count++;
    c->clicked_last_frame = 0;

    if (c->probe_layout == 1) {
        run_layout_probe(c, ctx);
    }
    if (c->probe_style == 1) {
        run_style_probe(c, ctx);
    }
    if (c->scene == 3) {
        st = draw_style_scene(c, ctx);
        if (st != VIVA_OK) {
            return st;
        }
    } else if (c->scene != 0) {
        st = draw_layout_scene(c, ctx);
        if (st != VIVA_OK) {
            return st;
        }
    } else {
        st = viva_column(c->call, ctx, 1, 1.0f, 8.0f, body_children, c);
        if (st != VIVA_OK) {
            return st;
        }
    }
    if (c->probe_layout == 2) {
        VivaLayoutArgs dangling = new_layout(VIVA_LAYOUT_WIDTH);
        dangling.width = 10.0f;
        (void)viva_layout(c->call, ctx, &dangling);
    }
    if (c->probe_style == 2) {
        VivaStyleArgs dangling = new_style(VIVA_STYLE_RADIUS);
        dangling.radius = 4.0f;
        (void)viva_style(c->call, ctx, &dangling);
    }

    if (c->probe_truncated) {
        uint32_t short_box[4] = {(uint32_t)sizeof short_box, 1u, 0u, 0u};
        uint32_t short_text[2] = {(uint32_t)sizeof short_text, 1u};
        uint32_t short_button[2] = {(uint32_t)sizeof short_button, 1u};
        uint32_t short_redraw[4] = {(uint32_t)sizeof short_redraw, 0u, 0u, 0u};
        uint32_t clicked = 0;
        c->truncated_status[0] = c->call(ctx, VIVA_OP_COLUMN, short_box, NULL);
        c->truncated_status[1] = c->call(ctx, VIVA_OP_TEXT, short_text, NULL);
        c->truncated_status[2] = c->call(ctx, VIVA_OP_BUTTON, short_button, &clicked);
        c->truncated_status[3] = c->call((VivaCtx)0, VIVA_OP_REDRAW, short_redraw, NULL);
    }

    /* The context is borrowed for this call only. Replaying the previous
       draw's context must be refused, and the host must keep declaring after
       the refusal. */
    if (c->last_ctx != 0) {
        c->stale_status = viva_text(c->call, c->last_ctx, 900, CLIENT_SPAN("C: stale"));
    }
    c->last_ctx = ctx;
    return VIVA_OK;
}

static VivaStatus VIVA_CALL client_stop(void *instance) {
    Client *c = (Client *)instance;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    /* The context of the last draw is dead by now, and so is the entry. A
       stop callback that asks for a redraw is a reentrant host call while the
       slot is draining; it must be refused without deadlocking. */
    c->last_ctx = 0;
    client_stop_redraw_status = viva_request_redraw(c->call, c->owner, c->generation);
    return c->stop_status;
}

static VivaStatus VIVA_CALL client_destroy(void *instance) {
    Client *c = (Client *)instance;
    VivaStatus status;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    status = c->destroy_status;
    free(instance);
    return status;
}

static VivaPlugin client_plugin;

static void reset_plugin_header(void) {
    client_plugin_major = VIVA_ABI_MAJOR;
    client_plugin_minor = VIVA_ABI_MINOR;
    client_plugin_build = VIVA_BUILD_ID;
    client_plugin_size = (uint32_t)sizeof(VivaPlugin);
    client_plugin_features = 0u;
}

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
    if (client_open_status != VIVA_OK) {
        return client_open_status;
    }
    if (major != VIVA_ABI_MAJOR || minor != VIVA_ABI_MINOR || build != VIVA_BUILD_ID) {
        return VIVA_ERR_INCOMPATIBLE;
    }
    c = (Client *)calloc(1, sizeof *c);
    if (c == NULL) {
        return VIVA_ERR_INTERNAL;
    }
    client_call = call;
    c->call = call;
    c->owner = owner;
    c->generation = generation;
    c->tasks = 3;
    c->badge_len = 2;
    memcpy(c->badge, "on", 2);
    client_plugin = (VivaPlugin){
        client_plugin_major,
        client_plugin_minor,
        client_plugin_size,
        client_plugin_build,
        client_plugin_features,
        client_draw,
        client_stop,
        client_destroy,
    };
    *out_plugin = &client_plugin;
    *out_instance = c;
    return VIVA_OK;
}

/* ---- host test controls ------------------------------------------------- */

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_client_configure(void *instance, uint32_t tasks, uint32_t fail_row) {
    Client *c = (Client *)instance;
    if (c == NULL || tasks > CLIENT_MAX_TASKS) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->tasks = tasks;
    c->fail_row = fail_row;
    return VIVA_OK;
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_client_set_badge(void *instance, const char *text, uint32_t len) {
    Client *c = (Client *)instance;
    if (c == NULL || text == NULL || len > CLIENT_BADGE) {
        return VIVA_ERR_INVALID_ARG;
    }
    memcpy(c->badge, text, len);
    c->badge_len = len;
    c->redraw_status = viva_request_redraw(c->call, c->owner, c->generation);
    return c->redraw_status;
}

VIVA_PLUGIN_EXPORT int32_t VIVA_CALL viva_client_draw_count(void *instance) {
    Client *c = (Client *)instance;
    return c == NULL ? -1 : (int32_t)c->draw_count;
}

VIVA_PLUGIN_EXPORT int32_t VIVA_CALL viva_client_stale_status(void *instance) {
    Client *c = (Client *)instance;
    return c == NULL ? -1 : (int32_t)c->stale_status;
}

VIVA_PLUGIN_EXPORT int32_t VIVA_CALL viva_client_redraw_status(void *instance) {
    Client *c = (Client *)instance;
    return c == NULL ? -1 : (int32_t)c->redraw_status;
}

VIVA_PLUGIN_EXPORT int32_t VIVA_CALL viva_client_clicked(void *instance) {
    Client *c = (Client *)instance;
    return c == NULL ? -1 : (int32_t)c->clicked_last_frame;
}

VIVA_PLUGIN_EXPORT int32_t VIVA_CALL viva_client_generation(void *instance) {
    Client *c = (Client *)instance;
    return c == NULL ? -1 : (int32_t)c->generation;
}

/* Requests a redraw for an explicit owner and generation, without going
   through an instance that may already have been destroyed. */
VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_client_request_redraw(void *instance, uint64_t owner, uint64_t generation) {
    (void)instance;
    if (client_call == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    return viva_request_redraw(client_call, owner, generation);
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_client_set_open_status(void *instance, int32_t status) {
    (void)instance;
    client_open_status = (VivaStatus)status;
    return VIVA_OK;
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_client_set_callback_status(void *instance, int32_t stop_status, int32_t destroy_status) {
    Client *c = (Client *)instance;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->stop_status = (VivaStatus)stop_status;
    c->destroy_status = (VivaStatus)destroy_status;
    return VIVA_OK;
}

VIVA_PLUGIN_EXPORT int32_t VIVA_CALL viva_client_stop_redraw_status(void *instance) {
    (void)instance;
    return (int32_t)client_stop_redraw_status;
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_client_set_plugin_header(void *instance, uint64_t abi, uint64_t build_and_size) {
    (void)instance;
    client_plugin_major = (uint32_t)(abi & 0xffffffffu);
    client_plugin_minor = (uint32_t)(abi >> 32);
    client_plugin_build = (uint32_t)(build_and_size & 0xffffffffu);
    client_plugin_size = (uint32_t)(build_and_size >> 32);
    return VIVA_OK;
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_client_set_plugin_features(void *instance, uint64_t features) {
    (void)instance;
    client_plugin_features = features;
    return VIVA_OK;
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_client_reset_plugin_header(void *instance) {
    (void)instance;
    reset_plugin_header();
    return VIVA_OK;
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_client_set_truncated_probe(void *instance, int32_t enabled) {
    Client *c = (Client *)instance;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->probe_truncated = enabled != 0;
    return VIVA_OK;
}

VIVA_PLUGIN_EXPORT int32_t VIVA_CALL viva_client_truncated_status(void *instance, uint32_t which) {
    Client *c = (Client *)instance;
    if (c == NULL || which >= 4u) {
        return -1;
    }
    return (int32_t)c->truncated_status[which];
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_client_set_scene(void *instance, uint32_t scene) {
    Client *c = (Client *)instance;
    if (c == NULL || scene > 3u) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->scene = scene;
    return VIVA_OK;
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_client_set_layout_probe(void *instance, int32_t mode) {
    Client *c = (Client *)instance;
    if (c == NULL || mode < 0 || mode > 2) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->probe_layout = mode;
    return VIVA_OK;
}

VIVA_PLUGIN_EXPORT int32_t VIVA_CALL viva_client_layout_status(void *instance, uint32_t which) {
    Client *c = (Client *)instance;
    if (c == NULL || which >= 16u) {
        return -1;
    }
    return (int32_t)c->layout_status[which];
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_client_set_style_probe(void *instance, int32_t mode) {
    Client *c = (Client *)instance;
    if (c == NULL || mode < 0 || mode > 2) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->probe_style = mode;
    return VIVA_OK;
}

VIVA_PLUGIN_EXPORT int32_t VIVA_CALL viva_client_style_status(void *instance, uint32_t which) {
    Client *c = (Client *)instance;
    if (c == NULL || which >= 14u) {
        return -1;
    }
    return (int32_t)c->style_status[which];
}
