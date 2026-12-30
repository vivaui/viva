#ifndef VIVA_LANGUAGE_FONT_H
#define VIVA_LANGUAGE_FONT_H

#import <Foundation/Foundation.h>
#import <CoreText/CoreText.h>

// viva_text_set_language names the language the text is written in as a BCP 47 tag,
// or "" for the system's own. CoreText draws the characters a face lacks with the
// default cascade list for that language, so a Traditional Chinese label gets the
// Traditional Chinese fallback faces. It returns whether the language changed.
int viva_text_set_language(const char *language);

// viva_text_set_interface_fallbacks names explicit fallback families prepended
// before the language/system cascade list for proportional interface fonts. It
// returns whether the fallback list changed.
int viva_text_set_interface_fallbacks(const char *const *names, int count);

// viva_interface_fallback_descriptors returns an autoreleased NSArray of
// CTFontDescriptors for the configured interface fallback families, or nil
// when none are set. Callers under MRC must have an active autorelease pool.
NSArray *viva_interface_fallback_descriptors(void);

// viva_language_cascade returns an autoreleased NSArray of the default fallback
// fonts CoreText picks for font's face at the application's text language, in
// preference order, or nil without a language or a cascade. Callers under MRC
// must have an active autorelease pool.
NSArray *viva_language_cascade(CTFontRef font);

// viva_apply_cascade_font copies base with cascade as its kCTFontCascadeListAttribute.
// It consumes base's reference and returns a retained font, or base unchanged when
// cascade is empty or copying fails.
CTFontRef viva_apply_cascade_font(CTFontRef base, NSArray *cascade);

// viva_language_font copies base with the cascade list for the application's text
// language as its font fallback, taking the application's language over the
// system's. It consumes base's reference and returns a retained font: the copy, or
// base when there is no language or no cascade.
CTFontRef viva_language_font(CTFontRef base);

// viva_interface_font is viva_language_font for proportional interface fonts,
// prepending any explicit interface fallback families before the language cascade.
CTFontRef viva_interface_font(CTFontRef base);

// viva_language_forget drops the cached cascades, for when the installed fonts may
// have changed.
void viva_language_forget(void);

#endif
