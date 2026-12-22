#include "viva.h"
#include <stdlib.h>
#include <string.h>

typedef struct Client {
    VivaCall call;
    uint64_t owner, generation;
    uint32_t phase, selected, clicks;
} Client;

static VivaStatus VIVA_CALL draw(VivaCtx ctx, void *user) {
    Client *c = user;
    char text[] = "Hello **world** [Safe](https://example.org/path) [Bad](javascript:alert) [File](file:///tmp/a) [Mail](mailto:a@example.org) [Empty](https:///path) [HTTP](http://example.org/)";
    VivaStr source = {text, sizeof text - 1, 0};
    VivaStr label = {"C document", 10, 0};
    VivaMarkdownArgs args = {.size = sizeof args, .key = 1, .source = &source, .label = &label};
    VivaMarkdownState state = {.size = sizeof state, .flags = UINT32_MAX, .clicked_link = {"old", 3, 1}};
    VivaStatus st;

    if (c->phase == 1) return VIVA_OK; /* undeclare all entries */
    if (c->phase == 2) {
        source.len = 1;
        for (args.key = 1; args.key <= 256; ++args.key) {
            st = viva_markdown(c->call, ctx, &args, NULL);
            if (st) return st;
        }
        return viva_markdown(c->call, ctx, &args, NULL) == VIVA_ERR_LIMIT ? VIVA_OK : VIVA_ERR_INTERNAL;
    }
    if (c->phase == 3) {
        args.key = 257;
        VivaFocusArgs focus = {.size = sizeof focus, .mask = VIVA_FOCUS_REQUEST,
                               .owner = c->owner, .generation = c->generation};
        st = viva_focus(c->call, ctx, &focus);
        if (st) return st;
    }
    st = viva_tooltip(c->call, ctx, 0, "Read", 4);
    if (st) return st;
    if (c->phase == 4) return viva_markdown(c->call, ctx, &args, NULL);
    st = viva_markdown(c->call, ctx, &args, &state);
    if (st) return st;
    memset(text, 'x', sizeof text); /* borrowed only for the call */
    if (state.size != sizeof state || state.clicked_link.reserved ||
        (state.flags & ~(VIVA_MARKDOWN_HAS_SELECTION | VIVA_MARKDOWN_LINK_CLICKED))) return VIVA_ERR_INTERNAL;
    c->selected = !!(state.flags & VIVA_MARKDOWN_HAS_SELECTION);
    /* A later host call must not invalidate the borrowed link. */
    st = viva_text(c->call, ctx, 2, "After", 5);
    if (st) return st;
    if (state.flags & VIVA_MARKDOWN_LINK_CLICKED) {
        const char *want = c->clicks == 0 ? "https://example.org/path" : "http://example.org/";
        if (!state.clicked_link.data || state.clicked_link.len != strlen(want) ||
            memcmp(state.clicked_link.data, want, strlen(want))) return VIVA_ERR_INTERNAL;
        c->clicks++;
    } else if (state.clicked_link.data || state.clicked_link.len) {
        return VIVA_ERR_INTERNAL;
    }
    return VIVA_OK;
}

static VivaStatus VIVA_CALL stop(void *user) { (void)user; return VIVA_OK; }
static VivaStatus VIVA_CALL destroy(void *user) { free(user); return VIVA_OK; }

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_plugin_open(VivaCall call, uint64_t abi, uint64_t owner,
        uint64_t generation, const VivaPlugin **plugin, void **instance) {
    (void)abi;
    static VivaPlugin p = {VIVA_ABI_MAJOR, VIVA_ABI_MINOR, sizeof(VivaPlugin), VIVA_BUILD_ID, 0, draw, stop, destroy};
    Client *c = calloc(1, sizeof *c);
    if (!c) return VIVA_ERR_INTERNAL;
    c->call = call;
    c->owner = owner;
    c->generation = generation;
    *plugin = &p;
    *instance = c;
    return VIVA_OK;
}

VIVA_PLUGIN_EXPORT int32_t VIVA_CALL markdown_probe(void *user, uint64_t which, uint64_t phase) {
    Client *c = user;
    if (which == 0) return (int32_t)c->selected;
    if (which == 1) return (int32_t)c->clicks;
    c->phase = (uint32_t)phase;
    return VIVA_OK;
}
