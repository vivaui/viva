#include "watermark_darwin.h"
#ifndef VIVA_INTERNAL_PLATFORM_DARWIN_NATIVE_H
#define VIVA_INTERNAL_PLATFORM_DARWIN_NATIVE_H

/* How far below the middle of a label's line box its baseline sits, in font sizes.
 * The same constant as platform.BaselineBelowCenter, which every backend places its
 * text by; internal/platform/baseline_test.go keeps the two equal. */
#define VIVA_BASELINE_BELOW_CENTER 0.378

#include <stddef.h>
#include <stdint.h>

typedef struct {
    float x;
    float y;
    float width;
    float height;
    float red;
    float green;
    float blue;
    float alpha;
    float corner_radius;
    float reserved0;
    float reserved1;
    float reserved2;
    // The colors of a triangle's second and third corner. A triangle's first
    // is red..alpha; a flat triangle repeats it here. Zero for a rectangle.
    float shade1_red;
    float shade1_green;
    float shade1_blue;
    float shade1_alpha;
    float shade2_red;
    float shade2_green;
    float shade2_blue;
    float shade2_alpha;
} viva_rectangle;

typedef struct {
    double width;
    double height;
    double ascent;
    double descent;
    double leading;
} viva_text_metrics;

// viva_text_line is one line of text the platform shaped once: the CoreText
// line, the string it was made from (for cluster boundaries) and its metrics. The
// engine's cache, the label drawing and the native editor all hold the same one. It is
// reference counted: the creator owns one reference.
typedef struct viva_text_line {
    void *line;   // CTLineRef
    void *string; // CFStringRef
    double width;
    double ascent;
    double descent;
    int references;
    // italic says the line was asked for in italics: glyphs of a font that has no italic
    // face (the CJK fallback, say) are slanted when it is drawn.
    int italic;
} viva_text_line;

typedef struct {
    const unsigned char *utf8;
    size_t utf8_length;
    int copy_override;
    float x;
    float y;
    float width;
    float height;
    float font_size;
    float font_weight;
    int alignment;
    float red;
    float green;
    float blue;
    float alpha;
    size_t selected_start;
    size_t selected_length;
    size_t marked_start;
    size_t marked_length;
    int has_marked_text;
    int tentative_composition;
    int multiline;
    int enabled;
    int secure;
    // A character-cell terminal's preedit surface: fixed-pitch font, no caret
    // or selection, raw key delivery.
    int terminal;
    // A component paints the multi-line caret and selection itself. Keep the
    // platform editor's single-line overlays hidden while retaining input, IME
    // and clipboard behavior.
    int hide_native_overlays;
    // The application places the caret from the painted text geometry.
    int pointer_placement;
	int mono_face;
    int face;
    // The width of one terminal cell, which a terminal's preedit text is laid on.
    float cell_width;
    // The row of a terminal's field, counted from its top, on which the preedit's glyphs
    // stand (platform.TextInput.Baseline); 0 for every other field.
    float baseline;
    // Printable Option chords become raw key events carrying their base
    // character, so terminal encoders can send Escape-prefixed Meta input.
    int alt_sends_escape;
    // Presses and releases of every key, modifier keys included.
    int key_releases;
    // The host's input method stays off the surface: no key is offered to it
    // and no composition session is opened, so the keys that switch and feed
    // a method belong to the machine on the other side of the surface.
    int disable_ime;
    // Navigation keys (Up, Down, PageUp, PageDown) reach the application raw.
    int navigation_keys;
    // Return reaches the application raw while the field stays multi-line: a
    // completion popup open over it takes Return to choose a candidate.
    int enter_routing;
    // The field lays its rows out itself: the pointer places its caret, row
    // movement keys reach the application raw, and input-method windows go to
    // the caret rectangle (top-left origin, like x and y).
    int placed;
    float caret_x;
    float caret_y;
    float caret_width;
    float caret_height;
    // The canvas layer the editor draws in: a surface on a higher layer (a
    // popup over the field) covers its caret and text.
    uint16_t layer;
} viva_text_input_config;

// viva_text_run colors a stretch of a fixed-pitch label: the next `bytes` bytes
// of its text, starting at cell `column` and spanning `cells` columns.
typedef struct {
    uint32_t column;
    uint32_t bytes;
    uint32_t cells;
    uint32_t flags;
    float weight;
    float red;
    float green;
    float blue;
    float alpha;
} viva_text_run;

enum {
    VIVA_RUN_ITALIC = 1,
    VIVA_RUN_UNDERLINE = 2,
    VIVA_RUN_STRIKE = 4,
    // Shape the run as one line and fit it to its cell span, so the font's
    // ligatures appear instead of one glyph per cell.
    VIVA_RUN_LIGATURES = 8,
};

enum {
    VIVA_LABEL_MONO = 1,
    VIVA_LABEL_BITMAP = 2,
    // The label may only paint inside clip_x/clip_y/clip_width/clip_height.
    VIVA_LABEL_CLIPPED = 8,
    VIVA_LABEL_ITALIC = 16,
    // The label draws a GPU texture a media engine decoded into, addressed by
    // texture_handle, rather than pixels or text.
    VIVA_LABEL_TEXTURE = 32,
};

typedef struct {
    const unsigned char *utf8;
    size_t utf8_length;
    float x;
    float y;
    float width;
    float height;
    float font_size;
    float font_weight;
    float red;
    float green;
    float blue;
    float alpha;
    uint16_t layer;
    // mono_face is the gfx.MonoFace of a fixed-pitch label: 0 system, 1 classic,
    // or a family registered with viva_register_mono_family.
    uint16_t mono_face;
    // The generation of the interface font the proportional text was laid out in
    // (platform.TextLabel.FontGeneration): a label picture made in another one is stale.
    uint32_t font_generation;
    // Fixed-pitch grid lines: flags (VIVA_LABEL_MONO), the column pitch and the
    // per-run colors. run_count is 0 for an ordinary label.
    const viva_text_run *runs;
    size_t run_count;
    float cell_width;
    uint32_t flags;
    const unsigned char *bitmap;
    size_t bitmap_length;
    uint32_t bitmap_width;
    uint32_t bitmap_height;
    uint32_t bitmap_stride;
    uint64_t bitmap_id;
    uint32_t bitmap_version;
    // image_radius rounds a bitmap label's corners, and image_fade is how much
    // of it is transparent (1-opacity); zero draws the plain square, opaque image.
    float image_radius;
    float image_fade;
    // bitmap_upload is nonzero when bitmap carries pixels to compare or upload.
    uint32_t bitmap_upload;
    float clip_x;
    float clip_y;
    float clip_width;
    float clip_height;
    // Where layout put the text, less x and y, in logical pixels (platform.TextLabel.OriginX).
    float origin_x;
    float origin_y;
    // baseline is the row a fixed-pitch label's glyphs stand on, counted from the top of
    // the label in logical pixels (platform.TextLabel.Baseline); 0 for every other label,
    // which stands on the row all proportional text shares.
    float baseline;
    // When quad holds any value other than all zeros the label paints that
    // shape instead of x, y, width, height: the four corners in the order
    // top-left, top-right, bottom-left, bottom-right, in logical pixels, and the
    // straight RGBA colour multiplied into the pixels at each corner
    // (platform.TextLabel.Quad). x, y, width and height stay the rasterisation
    // box, so the picture of the label is what the quad places.
    float quad[8];
    float tint[16];
    // shapes_before is how many shape instances the frame painted before this
    // label (platform.TextLabel.ShapesBefore): the composite plan interleaves
    // text and shapes at that index.
    uint32_t shapes_before;
    // A shared-texture label (VIVA_LABEL_TEXTURE) draws the texture a media
    // engine decoded into: texture_handle is its IOSurface, texture_id names
    // the engine's ring slot, and texture_version counts the contents'
    // changes. texture_width and texture_height are its size in pixels; the
    // label's own width and height are the size it is drawn at.
    uint64_t texture_handle;
    uint64_t texture_id;
    uint32_t texture_version;
    uint32_t texture_width;
    uint32_t texture_height;
    uint16_t face;
} viva_text_label;

// viva_label_texture_rebuild_count counts label textures drawn since launch.
extern uint64_t viva_label_texture_rebuild_count;

// viva_clip is the region, in logical pixels, that one rectangle or triangle
// instance may paint. clipped is 0 for an instance no clip cuts; its other fields
// are then ignored.
typedef struct {
    float x;
    float y;
    float width;
    float height;
    uint32_t clipped;
} viva_clip;

// A rectangle command draws the instances first..first+count-1, which share a
// layer and a clip; clipped, clip_x.. say which (see viva_clip).
typedef struct {
    uint16_t layer;
    uint16_t kind;
    uint32_t first;
    uint32_t count;
    uint32_t clipped;
    float clip_x;
    float clip_y;
    float clip_width;
    float clip_height;
    // sequence is where this command falls in the frame's paint order. Commands
    // are drawn layer by layer, and in sequence order within a layer.
    uint32_t sequence;
} viva_composite_command;

enum {
    VIVA_COMPOSITE_RECTANGLES = 0,
    VIVA_COMPOSITE_TEXT = 1,
};

typedef struct {
    float x;
    float y;
    float width;
    float height;
} viva_accessibility_rect;

typedef struct {
    uint8_t role;
    float x;
    float y;
    float width;
    float height;
    const char *label;
    size_t label_length;
    const char *value;
    size_t value_length;
    const char *hint;
    size_t hint_length;
    int focused;
    int disabled;
    int checked;
    int mixed;
    int selected;
    int expanded;
    int multiline;
    int read_only;
    int secure;
    // The control's identity (gfx.ID.Bits), echoed back by an accessibility action.
    uint64_t id;
    int focusable;
    int expandable;
    const char *description;
    size_t description_length;
    int level;
    int pos_in_set;
    int set_size;
    // 0 off, 1 polite, 2 assertive.
    int live;
    int range_set;
    double range_now;
    double range_min;
    double range_max;
    double range_step;
    // The selected span of a text field in UTF-16 units, as AppKit counts.
    int selection_valid;
    int selection_start;
    int selection_end;
    int text_length;
    const viva_accessibility_rect *selection_bounds;
    size_t selection_bounds_count;
    // A column header's sort: 0 none, 1 ascending, 2 descending (gfx.SortDirection).
    int sort_direction;
} viva_accessibility_node;

// What an accessibility client asks of a node (vivaAccessibilityAction).
enum {
    VIVA_AX_PRESS = 1,
    VIVA_AX_FOCUS = 2,
    VIVA_AX_INCREMENT = 3,
    VIVA_AX_DECREMENT = 4,
    VIVA_AX_SET_NUMBER = 5,
    VIVA_AX_SET_TEXT = 6,
    VIVA_AX_SET_SELECTION = 7,
};

typedef struct {
    const char *title;
    viva_watermark watermark;
    int width;
    int height;
    int min_width;
    int min_height;
    double clear_red;
    double clear_green;
    double clear_blue;
    double clear_alpha;
    int dynamic_transparency;
    const unsigned char *shader_library;
    size_t shader_library_length;
    const viva_rectangle *rectangles;
    // One clip per rectangle, or NULL when there are no rectangles.
    const viva_clip *rectangle_clips;
    size_t rectangle_count;
    const viva_text_label *text_labels;
    size_t text_label_count;
    const viva_accessibility_node *accessibility;
    size_t accessibility_count;
    viva_text_input_config text_input;
    int pointer_events_enabled;
    int resize_events_enabled;
    // Nonzero reports every move and size change of the content area through
    // vivaFrameChanged.
    int frame_events_enabled;
    // Nonzero reports the window being minimized and restored through
    // vivaWindowMinimized.
    int minimize_events_enabled;
    // Nonzero reports the window becoming visible or occluded (covered, minimized,
    // hidden, on another space) through vivaWindowOccluded.
    int visibility_events_enabled;
    int key_events_enabled;
    int scroll_events_enabled;
    int modifier_taps_enabled;
    // Nonzero makes the window a target for files dragged from Finder.
    int file_drop_enabled;
    int redraw_events_enabled;
    int dynamic_text_input;
    int window_mode;
    float titlebar_height;
    float traffic_light_scale;
    int close_intercept_enabled;
    uintptr_t callback_handle;
    // Where a panel opens: the screen rectangle of its status item, in the
    // bottom-left-origin coordinates of Cocoa.
    int has_anchor;
    float anchor_x;
    float anchor_y;
    float anchor_width;
    float anchor_height;
    // Where the content area's top-left opens, in screen coordinates (y down
    // from the primary display's top edge).
    int has_origin;
    float origin_x;
    float origin_y;
} viva_window_config;

int viva_fragment_blends_premultiplied(const char *fragment_name);
void *viva_offscreen_create(
    const unsigned char *shader_library,
    size_t shader_library_length,
    double width,
    double height,
    double scale,
    double red,
    double green,
    double blue,
    double alpha
);
int viva_reference_text(const unsigned char *utf8, size_t length, double size, double weight, double scale,
                       size_t width, size_t height, unsigned char *pixels);
void viva_override_default_integer(const char *key, int value, int remove);
void viva_probe_type(const char *utf8);
void viva_probe_front(void);
void viva_probe_close(void);
int viva_offscreen_set_rectangles(void *offscreen, const viva_rectangle *rectangles, const viva_clip *clips, size_t count);
int viva_offscreen_set_labels(void *offscreen, const viva_text_label *labels, size_t count);
size_t viva_offscreen_label_texture_bytes(void *offscreen);
int viva_offscreen_set_text_input(void *offscreen, viva_text_input_config config);
int viva_offscreen_render(
    void *offscreen,
    unsigned char *pixels,
    size_t capacity,
    size_t *width,
    size_t *height
);
void viva_offscreen_release(void *offscreen);
int viva_run(viva_window_config config);
enum { VIVA_APPLICATION_NOT_MAIN_THREAD = 10 };
int viva_application_check_thread(void);
int viva_application_begin(void);
int viva_application_last_status(void);
/* The content view of an open window, for the per-frame view functions. */
void *viva_application_window_view(void *window);
/* Blurs what lies behind the window by radius points; 0 removes it. Returns 0
 * when applied, 1 when the window server's private symbols are unavailable, and
 * 2 for a window that is not open. */
int viva_application_set_window_blur(void *window, int radius);
/* Reports whether the window server's blur symbols can be resolved. */
int viva_window_blur_available(void);
/* Keeps the window's rounded corner mask clipping the window server's blur,
 * which a fully clear background disables: while radius is positive a
 * near-transparent background replaces the clear one, and zero restores it. */
void viva_window_blur_apply_background(void *window, int radius);
void *viva_application_open_window(viva_window_config config);
/* Writes x, y, width, height of the window's content area in top-left screen
 * coordinates and returns 1, or returns 0 when there is no such window. Safe from
 * any thread; off the main thread it waits for it. */
int viva_application_window_frame(void *window, double *out);
/* Puts the window's content area at x, y in top-left screen coordinates. */
void viva_application_move_window(void *window, double x, double y);
/* Posts a content resize to the AppKit event loop. */
void viva_application_set_window_size(void *window, double width, double height);
/* Posts a content origin move to the AppKit event loop. */
void viva_application_set_window_position(void *window, double x, double y);
/* Starts an interactive move (edge 0) or resize of the window with the pointer,
 * from the press that is down. */
void viva_application_begin_move(void *window, int edge);
int viva_application_set_fullscreen(void *window, int fullscreen);
/* Makes the window fullscreen over every screen. Returns 1 when accepted, 0 when
 * there is no such window, -1 for a panel and -2 when the screens are separate
 * Spaces, where one window cannot cover them; the window is then untouched. */
int viva_application_set_fullscreen_all_monitors(void *window);
/* One display of the desktop in Cocoa points with the origin at the top-left of
 * the primary display (y down), and the display's pixels per point. */
typedef struct {
    double x;
    double y;
    double width;
    double height;
    double scale;
    int primary;
} viva_monitor;
/* Writes up to capacity displays, the primary first, and returns how many there
 * are. Safe from any thread; off the main thread it waits for it. */
int viva_monitors(viva_monitor *out, int capacity);
int viva_application_set_title(void *window, const char *title);
int viva_application_minimize_window(void *window);
int viva_application_set_document_identity(void *window, const char *path, int edited);
int viva_application_fullscreen(void *window);
int viva_application_set_always_on_top(void *window, int enabled);
int viva_application_change_decoration(void *window, int decorated);
int viva_application_run(void);
/* viva_set_idle_trim sets how long a window goes without drawing before its
 * layer gives back the drawable only a burst of frames needs. */
void viva_set_idle_trim(double seconds);
void viva_application_close_all(void);
void viva_application_close_window(void *window);
void viva_application_hide_window(void *window);
void viva_application_show_window(void *window);
void viva_application_quit(void);
void viva_application_post_status_remove(void *item);
void viva_request_redraw(uintptr_t callback_handle);
int viva_view_update_rectangles(
    void *view,
    const viva_rectangle *rectangles,
    const viva_clip *clips,
    size_t total_count,
    size_t first,
    size_t count,
    int rebuild,
    int render
);
/* Makes the window's Metal device, pipelines and textures again after the
 * renderer lost its resources; the scene must be sent again as a rebuild.
 * Returns 0 on success. */
int viva_view_recover(void *view);
/* Sets the custom-titlebar edge color. Non-opaque colors hide the inner edge;
 * visible controls whether the edge is shown during fullscreen transitions. */
int viva_view_set_window_border_color(
    void *view,
    double red,
    double green,
    double blue,
    double alpha,
    int visible
);
int viva_view_update_labels(
    void *view,
    const viva_text_label *labels,
    size_t count
);

/* The instance slots the renderer's rectangle buffers need for count
 * instances, given the slots they already hold: the same capacity while it
 * covers the count, doubled until it does otherwise. */
size_t viva_rectangle_capacity(size_t capacity, size_t count);
int viva_plan_composite(
    const viva_rectangle *rectangles,
    const viva_clip *clips,
    size_t rectangle_count,
    const uint16_t *text_layers,
    const uint32_t *text_shapes_before,
    size_t text_count,
    viva_composite_command *commands,
    size_t command_capacity,
    size_t *command_count
);
int viva_plan_label_reuse(
    const uint64_t *old_hashes,
    size_t old_count,
    const uint64_t *new_hashes,
    size_t new_count,
    int64_t *source
);
int viva_view_update_accessibility(
    void *view,
    const viva_accessibility_node *nodes,
    size_t count, size_t first, size_t total, uint64_t version
);
void viva_view_render(void *view);
void viva_view_render_sync(void *view);
void viva_view_set_clear_composition(void *view, double red, double green, double blue, double alpha);
/* The CPU renderer's window: the Go side paints the canvas, width by height
 * device pixels of premultiplied BGRA, and the view shows it through a few
 * IOSurfaces it sets as its layer's contents in turn. VIVA_CPU_SURFACES is how
 * many a view keeps; the Go side remembers, for each, what changed in the
 * canvas since it was last filled. */
#define VIVA_CPU_SURFACES 3
typedef struct viva_cpu_rect {
    size_t x;
    size_t y;
    size_t width;
    size_t height;
} viva_cpu_rect;
/* Picks the surface the next frame is written to: one the window server is
 * done with, other than the one shown, made for width by height pixels. fresh
 * is set when the surface holds nothing of the canvas -- new, resized, or
 * emptied by the system while it was purgeable -- and must be filled whole.
 * Returns the surface's index, or -1 when none can be made. */
int viva_view_cpu_acquire(void *view, size_t width, size_t height, int *fresh);
/* Copies the rectangles of the canvas into the surface acquire returned and
 * shows it; returns 0 when it is shown. Once no frame has come for trim_after
 * seconds, the surfaces off screen become purgeable. */
int viva_view_cpu_present(
    void *view,
    int index,
    const unsigned char *pixels,
    size_t stride,
    const viva_cpu_rect *rects,
    size_t count,
    double trim_after
);
/* The view's content size in logical pixels and its device scale; 1 when the
 * view draws with the CPU renderer, 0 otherwise. */
int viva_view_cpu_geometry(void *view, double *width, double *height, double *scale);
/* Reports the view's content size and display scale to the application, as a
 * resize does, so it can repaint the frame it laid out before the window existed. */
void viva_view_report_size(void *view);
/* viva_text_input_bitmap_c is the native editor's picture from plain C values:
 * the offscreen CPU renderer has no view to ask. The caller frees pixels. */
int viva_text_input_bitmap_c(
    double scale,
    const unsigned char *utf8,
    size_t utf8_length,
    double font_size,
    double font_weight,
    double red,
    double green,
    double blue,
    double alpha,
    double width,
    double height,
    size_t selected_start,
    size_t selected_length,
    size_t marked_start,
    size_t marked_length,
    int has_marked_text,
    int caret_visible,
    int terminal,
    int hide_native_overlays,
    int mono_face,
    int face,
    double cell_width,
    double cell_baseline,
    int alignment,
    unsigned char **pixels,
    size_t *pixel_width,
    size_t *pixel_height
);
/* The native editor's picture at scale, in a new buffer the caller frees;
 * 0 when it was drawn, nonzero when no editor is shown or it cannot be. */
int viva_view_text_input_bitmap(
    void *view,
    double scale,
    unsigned char **pixels,
    size_t *width,
    size_t *height
);
/* The native editor's frame in logical pixels and the layer it draws in;
 * 0 when no editor is shown. */
int viva_view_text_input_frame(
    void *view,
    double *x,
    double *y,
    double *width,
    double *height,
    int *layer
);
void viva_view_close(void *view);
// viva_view_popup_text_menu shows a menu of count rows at (x, y) of the view, in
// the view's top-left coordinates, and returns once it has closed: the command of
// the row chosen, or 0. A row with command 0 is a separator.
int viva_view_popup_text_menu(void *view, int count, const int *commands, const char *const *titles,
                              const int *disabled, double x, double y);
void viva_view_close_confirmed(void *view);
int viva_view_update_text(
    void *view,
    const unsigned char *utf8,
    size_t utf8_length,
    size_t selected_start,
    size_t selected_length,
    size_t marked_start,
    size_t marked_length,
    int has_marked_text,
    int tentative_composition,
    int ends_composition,
    int render
);
int viva_view_update_text_input(void *view, viva_text_input_config text_input);
// viva_view_update_text_input_keeping_composition mirrors the same editor
// again after its frame, caret or style moved, without ending the input
// method's composition. The application has already acknowledged the text and
// selection it passes, so a field that grows a row or is scrolled under the
// pointer keeps the pinyin, kana or hangul being composed.
int viva_view_update_text_input_keeping_composition(void *view, viva_text_input_config text_input);
int viva_text_input_caret_should_blink(
    int enabled,
    size_t selected_length,
    int has_marked_text,
    int terminal,
    int hide_native_overlays
);
// viva_text_input_should_interpret_key says whether a key goes to the text
// system instead of the application. A composing input method owns Enter,
// Escape and Tab. Outside composition Tab traverses application focus.
int viva_text_input_should_interpret_key(int enabled, int multiline, int composing, int key);
// viva_text_input_should_interpret_key_ex adds the Enter-routing policy: a field
// that asked for it sends Return to the application as a raw key event while it
// stays multi-line and nothing is composing.
int viva_text_input_should_interpret_key_ex(int enabled, int multiline, int composing, int enter_routing, int key);
// viva_text_input_direct_command maps editing keys on a non-terminal field
// with DisableIME enabled directly to a text command (0 if none), so keys like
// Backspace, Delete, arrows, Home and End work without calling interpretKeyEvent:
// or consulting the host input method.
int viva_text_input_direct_command(int enabled, int multiline, int enter_routing, int modifiers, int key);
// viva_text_input_row_key_is_raw says whether a key typed into a field that lays
// its rows out itself goes to the application as a raw key event (1) rather than
// to the text system, which knows one line: the keys that move between rows, and
// Command with Left and Right, which move to the ends of the row.
int viva_text_input_row_key_is_raw(int placed, int composing, int key, int command);
// viva_text_input_navigation_key_is_raw says whether a key typed into a field
// that asked for navigation keys reaches the application as a raw key event
// (1): Up, Down, PageUp and PageDown.
int viva_text_input_navigation_key_is_raw(int navigation_keys, int composing, int key);
// viva_terminal_key_routes_raw says whether a key typed into a terminal goes to
// the application as a raw key event (1) or to the text system (0).
int viva_terminal_key_routes_raw(
    int composing,
    int named_key,
    int control,
    int command,
    int alt,
    int alt_sends_escape
);
// viva_terminal_key_code names the key a character stands for, or 0 for text.
int viva_terminal_key_code(unsigned short character);
// viva_view_move_text_input moves the editor surface without disturbing a
// composition in progress.
int viva_view_move_text_input(void *view, float x, float y, float width, float height);
int viva_measure_text(
    const unsigned char *utf8,
    size_t utf8_length,
    double font_size,
    double font_weight,
    viva_text_metrics *metrics
);
// viva_text_line_create shapes UTF-8 text in the system font at a size and weight, with
// the font fallback CoreText picks per character; NULL when the text is not valid UTF-8.
// viva_text_set_family names the family viva_text_line_create shapes in, or "" (or
// NULL) for the system font. It copies the name; call it before any line is shaped.
void viva_text_set_family(const char *family);
// viva_text_set_language names the language the text is written in as a BCP 47 tag,
// or "" for the system's own. CoreText draws the characters the face lacks with the
// default cascade list for that language, so a Traditional Chinese label gets the
// Traditional Chinese fallback faces. It returns whether the language changed.
int viva_text_set_language(const char *language);
// viva_text_set_interface_fallbacks names explicit fallback families prepended
// before the language/system cascade list for proportional interface fonts.
int viva_text_set_interface_fallbacks(const char *const *names, int count);
// viva_text_set_interface_weights names the OS/2 weights the interface's main and bold
// text are drawn at (0 for the platform's own); it returns whether either changed.
int viva_text_set_interface_weights(int main, int bold);
// viva_text_set_mono_weights is the same for the fixed-pitch text; the cell the terminal is
// laid out on follows it.
int viva_text_set_mono_weights(int main, int bold);
// viva_font_weights lists the OS/2 weights family is installed with, ascending, one per
// line in memory the caller frees, or NULL when the family is unknown or unreadable.
char *viva_font_weights(const char *family);
// viva_builtin_mono_weights lists the weights of a built-in fixed-pitch face (classic zero
// for the system mono, nonzero for the classic one), in the same form as viva_font_weights.
char *viva_builtin_mono_weights(int classic);
// viva_forget_font_faces drops the faces resolved for families, after the installed fonts
// or their registration changed.
void viva_forget_font_faces(void);
// viva_text_set_thickening draws Viva's text with a thicker stroke (nonzero, CoreText's
// font smoothing) or with the font's own outlines (zero). It returns whether the weight
// changed, so a caller can leave everything drawn with the old one alone.
int viva_text_set_thickening(int thickening);
// viva_text_system_thickening reports whether the user leaves the system's own font
// smoothing on (AppleFontSmoothing absent or nonzero; zero, or a value that is not a
// number, off). The engine starts its weight there, as AppKit's own text does.
int viva_text_system_thickening(void);

viva_text_line *viva_text_line_create(const unsigned char *utf8, size_t length, double font_size, double font_weight);
viva_text_line *viva_text_line_create_style(const unsigned char *utf8, size_t length, double font_size, double font_weight, int italic);
viva_text_line *viva_text_line_create_face(const unsigned char *utf8, size_t length, double font_size, double font_weight, int italic, int face);
void viva_text_line_retain(viva_text_line *line);
void viva_text_line_release(viva_text_line *line);
// Offsets are UTF-16 units of the string, as CoreText counts them; an offset inside a
// cluster stands for the start of that cluster. viva_text_line_caret is the x of the
// caret there, and viva_text_line_index_at the cluster boundary nearest x.
double viva_text_line_caret(const viva_text_line *line, size_t offset);
size_t viva_text_line_index_at(const viva_text_line *line, double x);
typedef struct {
    size_t index;
    double x;
} viva_text_hit;
viva_text_hit viva_text_line_hit_at(const viva_text_line *line, double x);
typedef struct {
    size_t index;
    double leading, trailing;
} viva_fitted_mono_caret;
int viva_fitted_mono_carets(const unsigned char *bytes, size_t length, double size, double weight,
                          int face, double span, viva_fitted_mono_caret *carets, size_t count);
// viva_text_line_selection writes the extents of [start, end) as (x, width) pairs, left
// to right, and returns how many it wrote (at most capacity): one, or several where the
// selection crosses a change of direction.
size_t viva_text_line_selection(const viva_text_line *line, size_t start, size_t end, double *spans, size_t capacity);
int viva_text_line_rasterize(
    const viva_text_line *line,
    double font_size,
    double scale,
    size_t width,
    size_t height,
    double red,
    double green,
    double blue,
    double alpha,
    unsigned char *pixels
);

// viva_measure_mono reports the system fixed-pitch font's cell at a size: the advance of
// one character, the ascent, descent and leading of its line box, and the thickness of
// the strokes it draws its light and heavy box drawing lines with.
int viva_measure_mono(double font_size, int mono_face, double *advance, double *ascent, double *descent, double *leading, double *rule, double *heavy);
// viva_register_mono_family teaches what a mono_face number (2 and up) stands for: the
// installed family it draws in first (empty for a stack over a built-in face), whether
// that built-in face is the classic one, and the families that draw the characters the
// primary lacks, one name per line, in order. viva_list_mono_families returns every
// installed fixed-pitch family, one per line, in memory the caller frees: a family
// that advances every printable ASCII character by one width, whatever its own
// metadata claims.
void viva_register_mono_family(int face, const char *utf8, int classic, const char *fallbacks);
char *viva_list_mono_families(void);
// viva_list_font_families is the same for every installed family, fixed-pitch or not.
char *viva_list_font_families(void);
// viva_list_font_family_infos returns "<flags>\t<family>" lines for every installed
// family (bit 1: monospace, bit 2: symbol/non-Latin, bit 4: supports CJK).
char *viva_list_font_family_infos(void);

// viva_drag_item is one file of a promised drag: the name offered to the
// target, whether it is a folder, and the value the application uses to produce
// its content when the target asks.
typedef struct {
    const char *name;
    int directory;
    int item;
} viva_drag_item;

// viva_start_file_drag begins a dragging session of the files that already
// exist at paths, from the window handling the current press, offering the
// effects in allowed (the platform.DragEffect bits: 1 copy, 2 move, 4 link).
// It returns 0, or a negative code when no session could start.
int viva_start_file_drag(const char *const *paths, size_t count, unsigned allowed);

// viva_start_file_promise_drag begins a dragging session of promised files:
// the target asks for each one's content through vivaFilePromiseContent, with
// the drag and item it was given here. It returns 0, or a negative code.
int viva_start_file_promise_drag(intptr_t drag, const viva_drag_item *items, size_t count);

#endif
