#ifndef VIVA_LANGUAGE_FONT_H
#define VIVA_LANGUAGE_FONT_H

#import <Foundation/Foundation.h>
#import <CoreText/CoreText.h>

// viva_text_set_language names the language the text is written in as a BCP 47 tag,
// or "" for the system's own. CoreText draws the characters a face lacks with the
// default cascade list for that language, so a Traditional Chinese label gets the
// Traditional Chinese fallback faces. It returns whether the language changed.
int viva_text_set_language(const char *language);

// viva_language_cascade returns the default fallback fonts CoreText picks for
// font's face at the application's text language, in preference order, or nil
// without a language or a cascade. The list is retained by the cache: the caller
// does not release it.
NSArray *viva_language_cascade(CTFontRef font);

// viva_language_font copies base with the cascade list for the application's text
// language as its font fallback, taking the application's language over the
// system's. It consumes base's reference and returns a retained font: the copy, or
// base when there is no language or no cascade.
CTFontRef viva_language_font(CTFontRef base);

// viva_language_forget drops the cached cascades, for when the installed fonts may
// have changed.
void viva_language_forget(void);

#endif
