/*
 * The form-control acceptance client of viva.h: text fields (single-line and
 * multi-line), input state, submit/cancel edit callbacks, selection controls
 * and clipboard access.
 *
 * Like the other acceptance clients it includes viva.h and nothing from Viva,
 * links no Viva code and goes through the single VivaCall entry. The exported
 * viva_forms_* functions are host test controls, not part of the ABI.
 */

#include "viva.h"

#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#define SPAN(literal) { (literal), (uint32_t)(sizeof(literal) - 1), 0u }

#define FORMS_FIELD_SLOTS 4
#define FORMS_TEXT_CAP 512
#define FORMS_CHOICE_SLOTS 5

typedef struct FieldOut {
    uint32_t flags;
    uint32_t selection_start;
    uint32_t selection_end;
    uint32_t caret;
    uint32_t composition_start;
    uint32_t composition_end;
    uint32_t len;
    char text[FORMS_TEXT_CAP];
} FieldOut;

typedef struct FormsTextDesc {
    uint32_t slot;
    uint32_t cap;
    char *buf;
    uint32_t len;
    uint32_t reserved;
} FormsTextDesc;

typedef struct FormsClipDesc {
    uint32_t cap;
    uint32_t len;
    char *buf;
    uint32_t reserved;
} FormsClipDesc;

typedef struct Client {
    VivaCall call;
    uint64_t owner;
    uint64_t generation;

    uint32_t scene;
    uint32_t probe;
    VivaStatus last_status;
    VivaStatus probe_status;
    VivaStatus probe_status2;

    FieldOut fields[FORMS_FIELD_SLOTS];
    uint32_t field_declared;
    uint32_t sel_pending[FORMS_FIELD_SLOTS];
    uint32_t sel_start[FORMS_FIELD_SLOTS];
    uint32_t sel_end[FORMS_FIELD_SLOTS];
    int32_t choice_program[FORMS_CHOICE_SLOTS];
    int32_t choice_out_value[FORMS_CHOICE_SLOTS];
    uint32_t choice_out_flags[FORMS_CHOICE_SLOTS];
    uint32_t choice_declared;
    uint32_t choice_changed_seen;

    uint32_t clip_action;
    uint32_t clip_len;
    char clip_text[512];
    VivaStatus clip_status;
    uint32_t clip_result_len;
    char clip_result[512];

    VivaStatus borrow_status;
    uint32_t borrow_distinct;
    uint32_t borrow_first_ok;
    uint32_t borrow_second_ok;
    uint32_t borrow_count;

    uint32_t list_row_seeded[2];
    uint32_t list_row_checked[2];
    uint32_t list_row_sel_start[2];
    uint32_t list_row_sel_end[2];
    char list_row_text[2][64];
} Client;

static int submit_events;
static int submit_key;
static int submit_len;
static int cancel_events;
static int cancel_key;
static int cancel_len;
static int edit_action;
static int edit_owner_ok;
static int edit_generation_ok;
static int edit_bad;
static int saw_submitted;
static char edit_text[FORMS_TEXT_CAP];

static void reset_events(void) {
    submit_events = 0;
    submit_key = 0;
    submit_len = 0;
    cancel_events = 0;
    cancel_key = 0;
    cancel_len = 0;
    edit_action = 0;
    edit_owner_ok = 1;
    edit_generation_ok = 1;
    edit_bad = 0;
    saw_submitted = 0;
    edit_text[0] = '\0';
}

static void copy_span(char *dst, size_t cap, VivaStr value) {
    uint32_t n = value.len;
    if (n >= cap) {
        n = (uint32_t)(cap - 1);
    }
    if (n > 0 && value.data != NULL) {
        memcpy(dst, value.data, n);
    }
    dst[n] = '\0';
}

static void VIVA_CALL on_edit(uint64_t owner, uint64_t generation, const VivaEditEvent *event, void *user) {
    Client *c = (Client *)user;
    if (c == NULL || event == NULL || event->size != sizeof(VivaEditEvent)) {
        edit_bad = 1;
        return;
    }
    if (owner != c->owner) {
        edit_owner_ok = 0;
    }
    if (generation != c->generation) {
        edit_generation_ok = 0;
    }
    edit_action = (int)event->action;
    edit_text[0] = '\0';
    copy_span(edit_text, sizeof edit_text, event->value);
    if (event->action == VIVA_EDIT_SUBMIT) {
        submit_events++;
        submit_key = (int)event->key;
        submit_len = (int)event->value.len;
    } else if (event->action == VIVA_EDIT_CANCEL) {
        cancel_events++;
        cancel_key = (int)event->key;
        cancel_len = (int)event->value.len;
    }
}

static void record_out(Client *c, uint32_t slot, const VivaInputState *out) {
    FieldOut *f;
    if (slot >= FORMS_FIELD_SLOTS) {
        return;
    }
    f = &c->fields[slot];
    f->flags = out->flags;
    f->selection_start = out->selection_start;
    f->selection_end = out->selection_end;
    f->caret = out->caret;
    f->composition_start = out->composition_start;
    f->composition_end = out->composition_end;
    f->len = out->value.len;
    copy_span(f->text, sizeof f->text, out->value);
    if ((out->flags & VIVA_INPUT_SUBMITTED) != 0u) {
        saw_submitted = 1;
    }
    c->field_declared |= 1u << slot;
}

static VivaStatus declare_text(Client *c, VivaCtx ctx, uint32_t slot, uint32_t key, int multiline,
                               const VivaStr *label, const VivaStr *placeholder, int callbacks) {
    VivaTextInputArgs a;
    VivaInputState out;
    VivaStr value;
    VivaStatus st;

    memset(&a, 0, sizeof a);
    memset(&out, 0, sizeof out);
    out.size = (uint32_t)sizeof out;
    a.size = (uint32_t)sizeof a;
    a.key = key;
    a.flags = 0u;
    if (slot < FORMS_FIELD_SLOTS && c->sel_pending[slot] != 0u) {
        a.flags |= VIVA_INPUT_SET_SELECTION;
        a.selection_start = c->sel_start[slot];
        a.selection_end = c->sel_end[slot];
        c->sel_pending[slot] = 0u;
    }
    a.label = label;
    a.placeholder = placeholder;
    if (slot < FORMS_FIELD_SLOTS && c->fields[slot].len > 0) {
        value.data = c->fields[slot].text;
        value.len = c->fields[slot].len;
        value.reserved = 0u;
        a.value = &value;
    } else {
        a.value = NULL;
    }
    if (callbacks != 0) {
        a.on_submit = on_edit;
        a.submit_user = c;
        a.on_cancel = on_edit;
        a.cancel_user = c;
    }
    a.owner = c->owner;
    a.generation = c->generation;
    st = multiline ? viva_text_area(c->call, ctx, &a, &out) : viva_text_field(c->call, ctx, &a, &out);
    if (st == VIVA_OK) {
        record_out(c, slot, &out);
    }
    return st;
}

static VivaStatus declare_choice(Client *c, VivaCtx ctx, uint32_t slot, uint32_t key, int api,
                                 const VivaStr *label, const VivaStr *placeholder,
                                 const VivaStr *options, uint32_t count, uint32_t flags) {
    VivaChoiceArgs a;
    VivaChoiceState out;
    VivaStatus st;

    if (slot >= FORMS_CHOICE_SLOTS) {
        return VIVA_ERR_INVALID_ARG;
    }
    memset(&a, 0, sizeof a);
    memset(&out, 0, sizeof out);
    out.size = (uint32_t)sizeof out;
    a.size = (uint32_t)sizeof a;
    a.key = key;
    a.flags = flags | VIVA_CHOICE_SET_VALUE;
    a.value = c->choice_program[slot];
    a.label = label;
    a.placeholder = placeholder;
    a.options = options;
    a.count = count;
    a.owner = c->owner;
    a.generation = c->generation;
    switch (api) {
    case 0: st = viva_checkbox(c->call, ctx, &a, &out); break;
    case 1: st = viva_switch(c->call, ctx, &a, &out); break;
    case 2: st = viva_radio_group(c->call, ctx, &a, &out); break;
    case 3: st = viva_select(c->call, ctx, &a, &out); break;
    case 4: st = viva_combobox(c->call, ctx, &a, &out); break;
    default: return VIVA_ERR_INVALID_ARG;
    }
    if (st == VIVA_OK) {
        c->choice_out_value[slot] = out.value;
        c->choice_out_flags[slot] = out.flags;
        c->choice_program[slot] = out.value;
        c->choice_declared |= 1u << slot;
        if ((out.flags & VIVA_CHOICE_CHANGED) != 0u) {
            c->choice_changed_seen |= 1u << slot;
        }
    }
    return st;
}

static int span_equal(VivaStr a, VivaStr b) {
    if (a.len != b.len || a.data == NULL || b.data == NULL) {
        return 0;
    }
    if (a.len == 0u) {
        return 1;
    }
    return memcmp(a.data, b.data, a.len) == 0;
}

static int span_is(VivaStr span, const char *expected, uint32_t len) {
    return span.len == len && span.data != NULL && memcmp(span.data, expected, len) == 0;
}

static VivaStatus run_probe(Client *c, VivaCtx ctx) {
    VivaStr label = SPAN("Probe");
    VivaStr value = SPAN("abc");
    VivaTextInputArgs a;
    VivaInputState out;
    VivaStatus st = VIVA_OK;

    memset(&a, 0, sizeof a);
    memset(&out, 0, sizeof out);
    out.size = (uint32_t)sizeof out;
    a.size = (uint32_t)sizeof a;
    a.key = 40u;
    a.label = &label;
    a.value = &value;
    a.owner = c->owner;
    a.generation = c->generation;

    if ((c->probe & 1u) != 0u) {
        a.size = (uint32_t)sizeof a - 1u;
        st = viva_text_field(c->call, ctx, &a, &out);
    } else if ((c->probe & 2u) != 0u) {
        out.size = (uint32_t)sizeof out - 1u;
        st = viva_text_field(c->call, ctx, &a, &out);
    } else if ((c->probe & 4u) != 0u) {
        a.size = 1u << 20;
        st = viva_text_field(c->call, ctx, &a, &out);
    } else if ((c->probe & 8u) != 0u) {
        a.generation = c->generation - 1u;
        st = viva_text_field(c->call, ctx, &a, &out);
    } else if ((c->probe & 16u) != 0u) {
        a.flags = 1u << 30;
        st = viva_text_field(c->call, ctx, &a, &out);
    } else if ((c->probe & 32u) != 0u) {
        a.flags = VIVA_INPUT_SET_SELECTION;
        a.selection_start = 0u;
        a.selection_end = 100u;
        st = viva_text_field(c->call, ctx, &a, &out);
    } else if ((c->probe & 64u) != 0u) {
        a.on_submit = on_edit;
        a.submit_user = c;
        st = viva_text_area(c->call, ctx, &a, &out);
    } else if ((c->probe & 128u) != 0u) {
        out.size = 1u << 20;
        a.size = 1u << 20;
        st = viva_text_field(c->call, ctx, &a, &out);
    } else if ((c->probe & 256u) != 0u) {
        a.reserved = 1u;
        st = viva_text_field(c->call, ctx, &a, &out);
    } else if ((c->probe & 512u) != 0u) {
        st = viva_text_field(c->call, ctx, &a, NULL);
    } else if ((c->probe & 1024u) != 0u) {
        st = viva_text_field(c->call, ctx, NULL, &out);
    } else if ((c->probe & 1048576u) != 0u) {
        VivaClipboardArgs ca;
        memset(&ca, 0, sizeof ca);
        ca.size = (uint32_t)sizeof ca - 1u;
        st = viva_clipboard_set(c->call, ctx, &ca);
    } else if ((c->probe & 2097152u) != 0u) {
        VivaClipboardArgs ca;
        memset(&ca, 0, sizeof ca);
        ca.size = (uint32_t)sizeof ca;
        ca.reserved = 1u;
        st = viva_clipboard_set(c->call, ctx, &ca);
    } else if ((c->probe & 4194304u) != 0u) {
        VivaClipboardArgs ca;
        VivaClipboardText co;
        memset(&ca, 0, sizeof ca);
        memset(&co, 0, sizeof co);
        ca.size = (uint32_t)sizeof ca;
        co.size = (uint32_t)sizeof co - 1u;
        st = viva_clipboard_get(c->call, ctx, &ca, &co);
    } else if ((c->probe & 8388608u) != 0u) {
        VivaClipboardArgs ca;
        memset(&ca, 0, sizeof ca);
        ca.size = (uint32_t)sizeof ca;
        st = viva_clipboard_get(c->call, ctx, &ca, NULL);
    } else if ((c->probe & 16777216u) != 0u) {
        VivaClipboardArgs ca;
        VivaStr huge = SPAN("x");
        memset(&ca, 0, sizeof ca);
        ca.size = (uint32_t)sizeof ca;
        huge.len = 65536u + 1u;
        ca.text = &huge;
        st = viva_clipboard_set(c->call, ctx, &ca);
    } else if ((c->probe & 33554432u) != 0u) {
        VivaClipboardArgs ca;
        VivaClipboardText first;
        VivaClipboardText second;
        VivaStatus st1;
        VivaStatus st2;
        memset(&ca, 0, sizeof ca);
        memset(&first, 0, sizeof first);
        memset(&second, 0, sizeof second);
        ca.size = (uint32_t)sizeof ca;
        first.size = (uint32_t)sizeof first;
        second.size = (uint32_t)sizeof second;
        st1 = viva_clipboard_get(c->call, ctx, &ca, &first);
        st2 = viva_clipboard_get(c->call, ctx, &ca, &second);
        c->borrow_status = st1 != VIVA_OK ? st1 : st2;
        c->borrow_distinct = st1 == VIVA_OK && st2 == VIVA_OK &&
            first.value.data != NULL && second.value.data != NULL &&
            first.value.data != second.value.data;
        c->borrow_first_ok = st1 == VIVA_OK && st2 == VIVA_OK &&
            first.value.len > 0u && span_equal(first.value, second.value);
        c->borrow_second_ok = st1 == VIVA_OK && st2 == VIVA_OK;
        st = c->borrow_status;
    } else if ((c->probe & 67108864u) != 0u) {
        VivaClipboardArgs ca;
        VivaClipboardText co;
        memset(&ca, 0, sizeof ca);
        memset(&co, 0, sizeof co);
        ca.size = (uint32_t)sizeof ca;
        co.size = (uint32_t)sizeof co;
        st = viva_clipboard_get(c->call, ctx, &ca, &co);
        c->borrow_first_ok = st == VIVA_OK && co.value.len > 0u;
        if (st == VIVA_OK) {
            st = VIVA_ERR_INTERNAL;
        }
    } else if ((c->probe & 134217728u) != 0u) {
        VivaTextInputArgs ta;
        VivaInputState to;
        VivaClipboardArgs ca;
        VivaClipboardText co;
        memset(&ta, 0, sizeof ta);
        memset(&to, 0, sizeof to);
        memset(&ca, 0, sizeof ca);
        memset(&co, 0, sizeof co);
        ta.size = (uint32_t)sizeof ta;
        ta.key = 43u;
        ta.label = &label;
        ta.value = &value;
        ta.owner = c->owner;
        ta.generation = c->generation;
        to.size = (uint32_t)sizeof to;
        ca.size = (uint32_t)sizeof ca;
        co.size = (uint32_t)sizeof co;
        st = viva_text_field(c->call, ctx, &ta, &to);
        if (st == VIVA_OK) {
            VivaStr first = to.value;
            VivaStatus st2 = viva_clipboard_get(c->call, ctx, &ca, &co);
            c->borrow_status = st2;
            c->borrow_first_ok = st2 == VIVA_OK && span_is(first, "abc", 3u);
            c->borrow_distinct = first.data != NULL && co.value.data != NULL &&
                first.data != co.value.data;
            c->borrow_second_ok = st2 == VIVA_OK && co.value.len > 0u;
            if (st2 != VIVA_OK) {
                st = st2;
            }
        }
    } else if ((c->probe & 268435456u) != 0u) {
        VivaClipboardArgs ca;
        VivaClipboardText co;
        uint32_t i;
        memset(&ca, 0, sizeof ca);
        ca.size = (uint32_t)sizeof ca;
        c->borrow_count = 0u;
        st = VIVA_OK;
        for (i = 0u; i < 257u; i++) {
            memset(&co, 0, sizeof co);
            co.size = (uint32_t)sizeof co;
            st = viva_clipboard_get(c->call, ctx, &ca, &co);
            if (st != VIVA_OK) {
                break;
            }
            c->borrow_count++;
        }
        c->borrow_status = st;
    } else {
        VivaChoiceArgs ca;
        VivaChoiceState cout;
        VivaStr labels[2] = {SPAN("One"), SPAN("Two")};
        memset(&ca, 0, sizeof ca);
        memset(&cout, 0, sizeof cout);
        cout.size = (uint32_t)sizeof cout;
        ca.size = (uint32_t)sizeof ca;
        ca.key = 41u;
        ca.label = &label;
        ca.owner = c->owner;
        ca.generation = c->generation;
        ca.options = labels;
        ca.count = 2u;
        if ((c->probe & 2048u) != 0u) {
            ca.size = (uint32_t)sizeof ca - 1u;
            st = viva_checkbox(c->call, ctx, &ca, &cout);
        } else if ((c->probe & 4096u) != 0u) {
            cout.size = (uint32_t)sizeof cout - 1u;
            st = viva_checkbox(c->call, ctx, &ca, &cout);
        } else if ((c->probe & 8192u) != 0u) {
            ca.generation = c->generation - 1u;
            st = viva_checkbox(c->call, ctx, &ca, &cout);
        } else if ((c->probe & 16384u) != 0u) {
            ca.flags = 1u << 30;
            st = viva_checkbox(c->call, ctx, &ca, &cout);
        } else if ((c->probe & 32768u) != 0u) {
            ca.flags = VIVA_CHOICE_SET_VALUE;
            ca.value = 5;
            st = viva_radio_group(c->call, ctx, &ca, &cout);
        } else if ((c->probe & 65536u) != 0u) {
            ca.flags = VIVA_CHOICE_SET_VALUE;
            ca.value = 2;
            st = viva_checkbox(c->call, ctx, &ca, &cout);
        } else if ((c->probe & 131072u) != 0u) {
            ca.label = NULL;
            st = viva_combobox(c->call, ctx, &ca, &cout);
        } else if ((c->probe & 262144u) != 0u) {
            ca.options = NULL;
            ca.count = 2u;
            st = viva_select(c->call, ctx, &ca, &cout);
        } else if ((c->probe & 524288u) != 0u) {
            st = viva_radio_group(c->call, ctx, &ca, NULL);
        }
    }
    return st;
}

static void run_clipboard(Client *c, VivaCtx ctx) {
    VivaClipboardArgs a;
    VivaStr text;
    if (c->clip_action == 0u) {
        return;
    }
    memset(&a, 0, sizeof a);
    a.size = (uint32_t)sizeof a;
    if (c->clip_action == 1u) {
        text.data = c->clip_text;
        text.len = c->clip_len;
        text.reserved = 0u;
        a.text = &text;
        c->clip_status = viva_clipboard_set(c->call, ctx, &a);
    } else if (c->clip_action == 2u) {
        VivaClipboardText out;
        memset(&out, 0, sizeof out);
        out.size = (uint32_t)sizeof out;
        c->clip_status = viva_clipboard_get(c->call, ctx, &a, &out);
        if (c->clip_status == VIVA_OK) {
            uint32_t n = out.value.len;
            uint32_t copy = n;
            if (copy > (uint32_t)sizeof c->clip_result - 1u) {
                copy = (uint32_t)sizeof c->clip_result - 1u;
            }
            if (copy > 0u && out.value.data != NULL) {
                memcpy(c->clip_result, out.value.data, copy);
            }
            c->clip_result[copy] = '\0';
            c->clip_result_len = n;
        }
    }
    c->clip_action = 0u;
}

static VivaStatus VIVA_CALL forms_list_row(VivaCtx ctx, void *user, uint32_t row, uint32_t key) {
    Client *c = (Client *)user;
    VivaStr lbl;
    VivaStr val;
    VivaStr chk_lbl;
    VivaTextInputArgs ta;
    VivaInputState ts;
    VivaChoiceArgs ca;
    VivaChoiceState cs;
    VivaLayoutArgs lay;
    VivaStatus st;
    char name_buf[32];
    char chk_buf[32];
    char seed_buf[16];
    char echo_buf[128];
    int n;

    (void)key;
    if (c == NULL || row >= 2u) {
        return VIVA_OK;
    }
    memset(&lay, 0, sizeof lay);
    lay.size = (uint32_t)sizeof lay;
    lay.mask = VIVA_LAYOUT_WIDTH | VIVA_LAYOUT_HEIGHT;
    lay.width = 180.0f;
    lay.height = 32.0f;
    st = viva_layout(c->call, ctx, &lay);
    if (st != VIVA_OK) {
        return st;
    }
    n = snprintf(name_buf, sizeof name_buf, "Row %u input", row);
    lbl.data = name_buf;
    lbl.len = (uint32_t)n;
    lbl.reserved = 0u;
    memset(&ta, 0, sizeof ta);
    ta.size = (uint32_t)sizeof ta;
    ta.key = 1u; /* same local key across every row */
    ta.owner = c->owner;
    ta.generation = c->generation;
    ta.label = &lbl;
    if (!c->list_row_seeded[row]) {
        n = snprintf(seed_buf, sizeof seed_buf, "row%u", row);
        val.data = seed_buf;
        val.len = (uint32_t)n;
        val.reserved = 0u;
        ta.value = &val;
        c->list_row_seeded[row] = 1u;
    }
    memset(&ts, 0, sizeof ts);
    ts.size = (uint32_t)sizeof ts;
    st = viva_text_field(c->call, ctx, &ta, &ts);
    if (st != VIVA_OK) {
        return st;
    }
    {
        uint32_t copy_len = ts.value.len < sizeof(c->list_row_text[row]) - 1u ? ts.value.len : (uint32_t)(sizeof(c->list_row_text[row]) - 1u);
        if (copy_len > 0u && ts.value.data != NULL) {
            memcpy(c->list_row_text[row], ts.value.data, copy_len);
        }
        c->list_row_text[row][copy_len] = '\0';
        c->list_row_sel_start[row] = ts.selection_start;
        c->list_row_sel_end[row] = ts.selection_end;
    }
    n = snprintf(chk_buf, sizeof chk_buf, "Row %u check", row);
    chk_lbl.data = chk_buf;
    chk_lbl.len = (uint32_t)n;
    chk_lbl.reserved = 0u;
    memset(&ca, 0, sizeof ca);
    ca.size = (uint32_t)sizeof ca;
    ca.key = 2u; /* same local key across every row */
    ca.owner = c->owner;
    ca.generation = c->generation;
    ca.label = &chk_lbl;
    memset(&cs, 0, sizeof cs);
    cs.size = (uint32_t)sizeof cs;
    st = viva_checkbox(c->call, ctx, &ca, &cs);
    if (st != VIVA_OK) {
        return st;
    }
    c->list_row_checked[row] = (cs.flags & VIVA_CHOICE_CHECKED) != 0u ? 1u : 0u;
    n = snprintf(echo_buf, sizeof echo_buf, "r%u:%s|s:%u-%u|c:%u", row, c->list_row_text[row],
                 c->list_row_sel_start[row], c->list_row_sel_end[row], c->list_row_checked[row]);
    if (n <= 0 || (size_t)n >= sizeof echo_buf) {
        return VIVA_ERR_INTERNAL;
    }
    return viva_text(c->call, ctx, 0u, echo_buf, (uint32_t)n);
}

static VivaStatus VIVA_CALL form_modifier_paint(VivaCtx ctx, uint64_t owner, uint64_t generation,
                                               const VivaPaintInfo *info, void *user) {
    Client *c = (Client *)user;
    (void)ctx; (void)owner; (void)generation;
    c->probe_status2 = (VivaStatus)info->width;
    return VIVA_OK;
}

static VivaStatus VIVA_CALL client_draw(VivaCtx ctx, void *instance) {
    Client *c = (Client *)instance;
    VivaStr display = SPAN("Display name");
    VivaStr display_ph = SPAN("Your name");
    VivaStr bio = SPAN("Bio");
    VivaStr bio_ph = SPAN("Say hi");
    VivaStatus st;

    if (c == NULL || c->call == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    if (c->probe != 0u) {
        c->probe_status = run_probe(c, ctx);
        if ((c->probe & 67108864u) != 0u) {
            return c->probe_status;
        }
        return VIVA_OK;
    }
    if (c->scene >= 10u && c->scene < 27u) {
        uint32_t kind = (c->scene - 10u) % 10u;
        int invalid = c->scene >= 20u;
        if (kind >= 2u) c->choice_program[kind - 2u] = 0;
        VivaDrawArgs d;
        VivaStr label = SPAN("Modifier target");
        VivaStr options[2] = {SPAN("One"), SPAN("Two")};
        uint32_t clicked = 0;
        memset(&d, 0, sizeof d);
        d.size = (uint32_t)sizeof d;
        d.owner = c->owner; d.generation = c->generation;
        d.on_paint = form_modifier_paint; d.user = c;
        if (kind < 4u || invalid) {
            st = viva_tooltip(c->call, ctx, VIVA_TOOLTIP_SIDE_TOP, "Form tip", 8u);
            if (st != VIVA_OK) return st;
        }
        VivaLayoutArgs layout;
        memset(&layout, 0, sizeof layout); layout.size = sizeof layout; layout.mask = VIVA_LAYOUT_WIDTH; layout.width = 240;
        st = viva_layout(c->call, ctx, &layout);
        if (st != VIVA_OK) return st;
        st = viva_draw(c->call, ctx, &d);
        if (st != VIVA_OK) return st;
        if (invalid) {
            uint32_t ops[7] = {VIVA_OP_TEXT_FIELD, VIVA_OP_TEXT_AREA, VIVA_OP_CHECKBOX, VIVA_OP_SWITCH, VIVA_OP_RADIO_GROUP, VIVA_OP_SELECT, VIVA_OP_COMBOBOX};
            uint32_t bad_size = 0;
            st = c->call(ctx, ops[kind], &bad_size, NULL);
        } else if (kind < 2u) st = declare_text(c, ctx, 0u, 1u, kind == 1u, &label, NULL, 0);
        else st = declare_choice(c, ctx, kind - 2u, 1u, (int)(kind - 2u), &label, NULL, options, 2u, 0u);
        c->probe_status = st;
        if (st != (invalid ? VIVA_ERR_INVALID_ARG : VIVA_OK)) return VIVA_ERR_INTERNAL;
        layout.width = 77;
        st = viva_layout(c->call, ctx, &layout);
        if (st != VIVA_OK) return st;
        return viva_button(c->call, ctx, 99u, "Following", 9u, &clicked);
    }
    run_clipboard(c, ctx);
    if (c->scene == 0u) {
        st = declare_text(c, ctx, 0u, 1u, 0, &display, &display_ph, 1);
        if (st != VIVA_OK) {
            return st;
        }
        st = declare_text(c, ctx, 1u, 2u, 1, &bio, &bio_ph, 0);
        if (st != VIVA_OK) {
            return st;
        }
    } else if (c->scene == 1u) {
        VivaStr enable = SPAN("Enable sync");
        VivaStr auto_save = SPAN("Auto save");
        VivaStr appearance = SPAN("Appearance");
        VivaStr theme = SPAN("Theme");
        VivaStr interval = SPAN("Interval");
        VivaStr pick = SPAN("Pick one");
        VivaStr radio_opts[3] = {SPAN("Light"), SPAN("Dark"), SPAN("System")};
        VivaStr select_opts[3] = {SPAN("Daily"), SPAN("Weekly"), SPAN("Monthly")};
        VivaStr combo_opts[3] = {SPAN("Follow system"), SPAN("Always light"), SPAN("Always dark")};
        st = declare_choice(c, ctx, 0u, 1u, 0, &enable, NULL, NULL, 0u, 0u);
        if (st != VIVA_OK) return st;
        st = declare_choice(c, ctx, 1u, 2u, 1, &auto_save, NULL, NULL, 0u, 0u);
        if (st != VIVA_OK) return st;
        st = declare_choice(c, ctx, 2u, 3u, 2, &appearance, NULL, radio_opts, 3u, 0u);
        if (st != VIVA_OK) return st;
        st = declare_choice(c, ctx, 3u, 4u, 3, &interval, &pick, select_opts, 3u, 0u);
        if (st != VIVA_OK) return st;
        st = declare_choice(c, ctx, 4u, 5u, 4, &theme, &pick, combo_opts, 3u, 0u);
        if (st != VIVA_OK) return st;
    } else if (c->scene == 2u) {
        VivaStr name = SPAN("Display name");
        VivaStr name_ph = SPAN("Your name");
        VivaStr bio = SPAN("Bio");
        VivaStr bio_ph = SPAN("Say hi");
        VivaStr enable = SPAN("Enable sync");
        VivaStr auto_save = SPAN("Auto save");
        VivaStr appearance = SPAN("Appearance");
        VivaStr interval = SPAN("Interval");
        VivaStr theme = SPAN("Theme");
        VivaStr pick = SPAN("Pick one");
        VivaStr pick_theme = SPAN("Pick theme");
        VivaStr radio_opts[3] = {SPAN("Light"), SPAN("Dark"), SPAN("System")};
        VivaStr select_opts[3] = {SPAN("Daily"), SPAN("Weekly"), SPAN("Monthly")};
        VivaStr combo_opts[3] = {SPAN("Follow system"), SPAN("Always light"), SPAN("Always dark")};
        st = declare_text(c, ctx, 0u, 1u, 0, &name, &name_ph, 1);
        if (st != VIVA_OK) return st;
        st = declare_text(c, ctx, 1u, 2u, 1, &bio, &bio_ph, 0);
        if (st != VIVA_OK) return st;
        st = declare_choice(c, ctx, 0u, 3u, 0, &enable, NULL, NULL, 0u, 0u);
        if (st != VIVA_OK) return st;
        st = declare_choice(c, ctx, 1u, 4u, 1, &auto_save, NULL, NULL, 0u, 0u);
        if (st != VIVA_OK) return st;
        st = declare_choice(c, ctx, 2u, 5u, 2, &appearance, NULL, radio_opts, 3u, 0u);
        if (st != VIVA_OK) return st;
        st = declare_choice(c, ctx, 3u, 6u, 3, &interval, &pick, select_opts, 3u, 0u);
        if (st != VIVA_OK) return st;
        st = declare_choice(c, ctx, 4u, 7u, 4, &theme, &pick_theme, combo_opts, 3u, 0u);
        if (st != VIVA_OK) return st;
    } else if (c->scene == 3u) {
        VivaListArgs la;
        memset(&la, 0, sizeof la);
        la.size = (uint32_t)sizeof la;
        la.key = 10u;
        la.row_count = 2u;
        la.grow = 1.0f;
        la.row_height = 96.0f;
        la.row_callback = forms_list_row;
        la.user = c;
        st = viva_list(c->call, ctx, &la);
        if (st != VIVA_OK) return st;
    }
    return VIVA_OK;
}

static VivaStatus VIVA_CALL client_stop(void *instance) {
    Client *c = (Client *)instance;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    return VIVA_OK;
}

static VivaStatus VIVA_CALL client_destroy(void *instance) {
    (void)instance;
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
    reset_events();
    memcpy(c->fields[0].text, "Ada", 4u);
    c->fields[0].len = 3u;
    memcpy(c->fields[1].text, "Hello", 6u);
    c->fields[1].len = 5u;
    c->choice_program[0] = 1;
    c->choice_program[1] = 0;
    c->choice_program[2] = 1;
    c->choice_program[3] = 1;
    c->choice_program[4] = 0;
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

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_forms_set_scene(void *instance, uint32_t scene) {
    Client *c = (Client *)instance;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->scene = scene;
    return VIVA_OK;
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_forms_set_probe(void *instance, uint32_t probe) {
    Client *c = (Client *)instance;
    if (c == NULL) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->probe = probe;
    c->borrow_status = VIVA_OK;
    c->borrow_distinct = 0u;
    c->borrow_first_ok = 0u;
    c->borrow_second_ok = 0u;
    c->borrow_count = 0u;
    return VIVA_OK;
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_forms_set_selection(void *instance, uint64_t packed, uint64_t slot) {
    Client *c = (Client *)instance;
    if (c == NULL || slot >= FORMS_FIELD_SLOTS) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->sel_start[slot] = (uint32_t)(packed & 0xffffffffu);
    c->sel_end[slot] = (uint32_t)(packed >> 32);
    c->sel_pending[slot] = 1u;
    return VIVA_OK;
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_forms_set_choice(void *instance, uint64_t packed, uint64_t slot) {
    Client *c = (Client *)instance;
    if (c == NULL || slot >= FORMS_CHOICE_SLOTS) {
        return VIVA_ERR_INVALID_ARG;
    }
    c->choice_program[slot] = (int32_t)(packed & 0xffffffffu);
    return VIVA_OK;
}

VIVA_PLUGIN_EXPORT int32_t VIVA_CALL viva_forms_choice(void *instance, uint32_t which, uint32_t sub) {
    Client *c = (Client *)instance;
    if (c == NULL || which >= FORMS_CHOICE_SLOTS) {
        return -1;
    }
    switch (sub) {
    case 0: return (int32_t)c->choice_out_flags[which];
    case 1: return c->choice_out_value[which];
    case 2: return (int32_t)((c->choice_declared >> which) & 1u);
    case 3: return (int32_t)((c->choice_changed_seen >> which) & 1u);
    default: return -1;
    }
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_forms_clipboard_request(void *instance, uint32_t action, void *desc_ptr) {
    Client *c = (Client *)instance;
    FormsClipDesc *d = (FormsClipDesc *)desc_ptr;
    if (c == NULL || action < 1u || action > 2u) {
        return VIVA_ERR_INVALID_ARG;
    }
    if (action == 1u) {
        if (d == NULL || d->len > (uint32_t)sizeof c->clip_text) {
            return VIVA_ERR_INVALID_ARG;
        }
        if (d->len > 0u && d->buf == NULL) {
            return VIVA_ERR_INVALID_ARG;
        }
        if (d->len > 0u) {
            memcpy(c->clip_text, d->buf, d->len);
        }
        c->clip_len = d->len;
    }
    c->clip_status = VIVA_OK;
    c->clip_result_len = 0u;
    c->clip_result[0] = '\0';
    c->clip_action = action;
    return VIVA_OK;
}

VIVA_PLUGIN_EXPORT int32_t VIVA_CALL viva_forms_clipboard_result(void *instance, void *desc_ptr) {
    Client *c = (Client *)instance;
    FormsClipDesc *d = (FormsClipDesc *)desc_ptr;
    uint32_t copy;
    if (c == NULL) {
        return (int32_t)VIVA_ERR_INVALID_ARG;
    }
    if (d != NULL) {
        copy = c->clip_result_len;
        if (copy > (uint32_t)sizeof c->clip_result - 1u) {
            copy = (uint32_t)sizeof c->clip_result - 1u;
        }
        if (d->buf != NULL && d->cap > 0u) {
            if (copy >= d->cap) {
                copy = d->cap - 1u;
            }
            if (copy > 0u) {
                memcpy(d->buf, c->clip_result, copy);
            }
            d->buf[copy] = '\0';
        }
        d->len = c->clip_result_len;
    }
    return (int32_t)c->clip_status;
}

VIVA_PLUGIN_EXPORT VivaStatus VIVA_CALL viva_forms_reset_stats(void *instance) {
    Client *c = (Client *)instance;
    if (c != NULL) {
        c->choice_changed_seen = 0u;
        c->borrow_status = VIVA_OK;
        c->borrow_distinct = 0u;
        c->borrow_first_ok = 0u;
        c->borrow_second_ok = 0u;
        c->borrow_count = 0u;
    }
    reset_events();
    return VIVA_OK;
}

VIVA_PLUGIN_EXPORT int32_t VIVA_CALL viva_forms_stat(void *instance, uint32_t which) {
    Client *c = (Client *)instance;
    if (c == NULL) {
        return -1;
    }
    switch (which) {
    case 0: return submit_events;
    case 1: return submit_key;
    case 2: return submit_len;
    case 3: return cancel_events;
    case 4: return cancel_key;
    case 5: return cancel_len;
    case 6: return edit_action;
    case 7: return edit_owner_ok;
    case 8: return edit_generation_ok;
    case 9: return edit_bad;
    case 10: return (int32_t)c->last_status;
    case 11: return (int32_t)c->probe_status;
    case 12: return (int32_t)c->probe_status2;
    case 13: return (int32_t)c->field_declared;
    case 14: return saw_submitted;
    case 15: return (int32_t)c->borrow_status;
    case 16: return (int32_t)c->borrow_distinct;
    case 17: return (int32_t)c->borrow_first_ok;
    case 18: return (int32_t)c->borrow_second_ok;
    case 19: return (int32_t)c->borrow_count;
    default: return -1;
    }
}

VIVA_PLUGIN_EXPORT int32_t VIVA_CALL viva_forms_field(void *instance, uint32_t which, uint32_t sub) {
    Client *c = (Client *)instance;
    FieldOut *f;
    if (c == NULL || which >= FORMS_FIELD_SLOTS) {
        return -1;
    }
    f = &c->fields[which];
    switch (sub) {
    case 0: return (int32_t)f->flags;
    case 1: return (int32_t)f->selection_start;
    case 2: return (int32_t)f->selection_end;
    case 3: return (int32_t)f->caret;
    case 4: return (int32_t)f->composition_start;
    case 5: return (int32_t)f->composition_end;
    case 6: return (int32_t)f->len;
    default: return -1;
    }
}

VIVA_PLUGIN_EXPORT int32_t VIVA_CALL viva_forms_text(void *instance, void *desc_ptr) {
    Client *c = (Client *)instance;
    FormsTextDesc *d = (FormsTextDesc *)desc_ptr;
    FieldOut *f;
    uint32_t n;
    if (c == NULL || d == NULL || d->slot >= FORMS_FIELD_SLOTS) {
        return -1;
    }
    f = &c->fields[d->slot];
    n = f->len;
    if (n > (uint32_t)FORMS_TEXT_CAP - 1u) {
        n = (uint32_t)FORMS_TEXT_CAP - 1u;
    }
    if (d->buf != NULL && d->cap > 0u) {
        uint32_t copy = n;
        if (copy >= d->cap) {
            copy = d->cap - 1u;
        }
        if (copy > 0u) {
            memcpy(d->buf, f->text, copy);
        }
        d->buf[copy] = '\0';
    }
    d->len = n;
    return (int32_t)n;
}

VIVA_PLUGIN_EXPORT int32_t VIVA_CALL viva_forms_modifier_stat(void *instance, uint32_t which) {
    Client *c = (Client *)instance;
    return which == 0 ? c->probe_status : c->probe_status2;
}
