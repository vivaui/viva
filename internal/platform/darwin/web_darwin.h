//go:build !ios

#ifndef VIVA_INTERNAL_PLATFORM_DARWIN_WEB_H
#define VIVA_INTERNAL_PLATFORM_DARWIN_WEB_H

#include <stddef.h>
#include <stdint.h>

// viva_application_window_view is the content view of a window opened by
// viva_application_open_window, or NULL.
void *viva_application_window_view(void *token);

// viva_web_open puts a page over the view and returns it, or NULL with error (a malloc'd message)
// set. The page is owned by the view's hierarchy until viva_web_close. main_frame_only says the
// bridge script is for the main frame alone (WebKit is also told to inject it there only). An
// ephemeral page keeps its data in a store in memory, which goes with the page. partition, when not
// NULL, is the UUID of the persistent store the page keeps its cookies and storage in: pages of one
// identifier share it, pages of another do not. A named partition needs macOS 14, and is refused
// with an error on an older system rather than opened in the default store.
void *viva_web_open(void *view, uint32_t id, uintptr_t handle, const char *url, const char *html,
                    const char *base, const char *script, int main_frame_only, const char *scheme, int ephemeral, int direct,
                    const char *user_agent_suffix, const char *partition, char **error);
int viva_web_direct_supported(void);
// viva_web_partition_supported answers whether this system can name the persistent store a partition uses.
int viva_web_partition_supported(void);
void viva_web_load(void *web, const char *url);
void viva_web_load_html(void *web, const char *html, const char *base);
void viva_web_reload(void *web);
void viva_web_back(void *web);
void viva_web_forward(void *web);
void viva_web_eval(void *web, const char *script);
void viva_web_focus(void *web);
// viva_web_show_dev_tools makes the page inspectable and opens Web Inspector for it: 1 when it was
// opened, 0 when this WebKit has no way to open it from the application.
int viva_web_show_dev_tools(void *web);
// viva_web_cookies asynchronously reads all cookies from the page's data store and delivers them as
// a JSON array through vivaWebCookies on the main thread.
void viva_web_cookies(void *web, uint64_t request);
// viva_web_decode_charset converts legacy non-UTF-8 bytes (GB18030/GBK/Big5) to a malloc'd UTF-8
// string using CoreFoundation, or NULL when unsupported/invalid.
char *viva_web_decode_charset(const unsigned char *data, size_t length, const char *charset);
// viva_web_title is the title of the page's current document, as a malloc'd UTF-8 string which the
// caller frees, and an empty string when it has none. viva_web_can_go_back,
// viva_web_can_go_forward and viva_web_is_loading answer the page's history and its loading, 1 or 0.
char *viva_web_title(void *web);
int viva_web_can_go_back(void *web);
int viva_web_can_go_forward(void *web);
int viva_web_is_loading(void *web);
void viva_web_set_top_corner_radius(void *web, double radius);
// viva_web_close closes the page. Its unanswered scheme requests are let go too.
void viva_web_close(void *web);

// viva_web_cancel_scheme_tasks lets go of a page's unanswered scheme requests, for a page that goes
// away with its window before Close.
void viva_web_cancel_scheme_tasks(void *web);

// viva_web_place puts the page at a place in the view's top-left logical pixels. The first
// visible_count of the count rectangles (x, y, width, height each) are cut out of its picture, where
// Viva's drawing shows through; all of them refuse the pointer, so Viva gets it.
void viva_web_place(void *web, int shown, double x, double y, double width, double height,
                    const double *cuts, size_t visible_count, size_t count);

// viva_web_ready_later calls vivaWebReady(handle) from the main loop once it is idle.
void viva_web_ready_later(uintptr_t handle);

// viva_web_scheme_answer finishes an asynchronous scheme request from any thread. The buffers are
// malloc'd and are freed here, whether the answer is used or the request has gone away.
void viva_web_scheme_answer(uint64_t request, int status, char *headers, unsigned char *data, size_t length);

#endif
