#ifndef VIVA_SYSTEM_DARWIN_H
#define VIVA_SYSTEM_DARWIN_H

#include <stddef.h>
#include <stdint.h>

typedef struct {
    char **items;
    size_t count;
} viva_system_string_array;

uint32_t viva_system_pasteboard_sequence(const char *pasteboard);
int viva_system_clipboard_text(char **text, char **error_message);
int viva_system_set_clipboard_text(const char *text, uint32_t expected, uint32_t *sequence, char **error_message);
// Clipboard images. A NULL pasteboard name is the general pasteboard (main
// thread); a name selects a private one, which the tests use.
int viva_system_clipboard_has_image(const char *pasteboard);
// Status: 0 PNG returned in *data (free with viva_system_free), 1 no image,
// 2 too large, -1 failure with *error_message.
int viva_system_clipboard_image_png(const char *pasteboard, size_t max_png, size_t max_raw, uint8_t **data, size_t *length, char **error_message);
// Puts an image (PNG bytes) on a named pasteboard, as TIFF when as_tiff is set.
int viva_system_pasteboard_put_image(const char *pasteboard, const uint8_t *png, size_t length, int as_tiff);
// Puts an image (PNG bytes) on a named pasteboard as public.png beside its
// public.tiff conversion, the pair a copy leaves for readers that know only one
// of them; NULL is the general pasteboard (main thread). Status: 0 written,
// -1 the bytes are not a picture AppKit can convert.
int viva_system_pasteboard_put_image_flavours(const char *pasteboard, const uint8_t *png, size_t length, uint32_t expected, uint32_t *sequence);
// Copied files. A NULL pasteboard name is the general pasteboard (main thread).
// Status: 0 paths returned in *paths (free with viva_system_free_string_array),
// 1 no files, -1 failure with *error_message. At most max paths are returned.
int viva_system_clipboard_files(const char *pasteboard, size_t max, viva_system_string_array *paths, char **error_message);
// Puts file URLs on a named pasteboard, as Finder does after a copy. names is
// the text a file manager also leaves there (the file names, one per line).
int viva_system_pasteboard_put_files(const char *pasteboard, const char *const *paths, size_t count, const char *names);
// Writes html as public.html beside alt as public.utf8-plain-text on a named
// pasteboard; NULL is the general one (main thread).
int viva_system_pasteboard_put_html(const char *pasteboard, const char *html, const char *alt);
// Reads a named pasteboard's public.html as UTF-8 into *value (free with
// viva_system_free); "" when it holds none.
int viva_system_pasteboard_html(const char *pasteboard, char **value, char **error_message);
// Reads a named pasteboard's plain text the same way.
int viva_system_pasteboard_text(const char *pasteboard, char **value, char **error_message);
// Writes secret text with NSPasteboardContentsCurrentHostOnly,
// org.nspasteboard.ConcealedType and org.nspasteboard.TransientType, and stores
// the resulting changeCount in *change_count; NULL is the general pasteboard.
int viva_system_pasteboard_put_sensitive_text(const char *pasteboard, const char *text, long *change_count, char **error_message);
// Clears a named pasteboard (NULL for general) only when its changeCount still
// equals change_count, setting *cleared to 1 when cleared and 0 when unchanged.
int viva_system_pasteboard_clear_if_count(const char *pasteboard, long change_count, int *cleared, char **error_message);
// Reports whether a named pasteboard currently advertises uti (1 yes, 0 no).
int viva_system_pasteboard_has_type(const char *pasteboard, const char *uti);
// Shows a modal alert. It must run on the main thread; elsewhere it returns -1.
int viva_system_show_fatal_error(const char *title, const char *message);
int viva_system_set_cursor(uint8_t shape, char **error_message);
int viva_system_set_cursor_image(int width, int height, int hot_x, int hot_y, double scale, const uint8_t *pixels, char **error_message);
int viva_system_open_files(
    const char *title,
    const char *initial_directory,
    const char *const *extensions,
    size_t extension_count,
    int allow_multiple,
    int choose_directories,
    int show_hidden_files,
    viva_system_string_array *paths,
    char **error_message
);
int viva_system_save_file(
    const char *title,
    const char *suggested_name,
    const char *default_extension,
    const char *const *extensions,
    size_t extension_count,
    char **path,
    char **error_message
);
int viva_system_save_file_with_checkbox(
    const char *title,
    const char *suggested_name,
    const char *default_extension,
    const char *const *extensions,
    size_t extension_count,
    const char *checkbox_label,
    int checkbox_initial,
    int *checkbox_checked,
    char **path,
    char **error_message
);
int viva_system_open_url(const char *target, char **error_message);
int viva_system_reveal_path(const char *path, char **error_message);
int viva_system_move_to_trash(const char *path, char **trashed_path, char **error_message);
// Whether any application is registered for the URL scheme (no trailing colon):
// 1 yes, 0 no, -1 failure with *error_message.
int viva_system_scheme_handler(const char *scheme, char **error_message);
// The application that handles the URL scheme (no trailing colon): 0 with
// *handler set ("" when none) and *this_app 1 when it is this application,
// -1 failure with *error_message.
int viva_system_scheme_route(const char *scheme, char **handler, int *this_app, char **error_message);
// Makes this application the scheme's handler: 0 success, -1 failure.
int viva_system_scheme_claim(const char *scheme, char **error_message);
// Puts previous back as the scheme's handler. When previous names no other
// application, hands the scheme to another registered application instead,
// since macOS cannot clear a handler this application declares. Fails only when
// no other application can open the scheme: 0 success, -1 failure.
int viva_system_scheme_release(const char *scheme, const char *previous, char **error_message);
// The application https links open in, the default browser: 1 with *path set,
// 0 when there is none, -1 failure with *error_message.
int viva_system_default_browser(char **path, char **error_message);
int viva_system_reduce_motion(void);
char *viva_system_preferred_languages(void);
int viva_system_dark_appearance(void);
int viva_system_effective_dark(void);
void viva_system_set_appearance(int mode);
void viva_system_watch_appearance(void);
// Starts (1) or stops (0) polling the pasteboard; each change calls vivaSystemClipboardChanged.
void viva_system_watch_clipboard(int enable);
int viva_system_play_sound(uint8_t sound, char **error_message);
int viva_system_send_notification(
    const char *title,
    const char *body,
    char **error_message
);

int viva_system_show_interactive_notification(const char *identifier, const char *title, const char *body, char **error_message);
void viva_system_remove_notification(const char *identifier);

void viva_system_free(void *memory);
void viva_system_free_string_array(viva_system_string_array values);

#endif
