package app

import (
	"strings"

	"github.com/vivaui/viva/gfx"
)

// PreferredLanguages lists the languages the user asked their system to speak,
// most preferred first, as BCP 47 tags such as "zh-Hans-CN" or "en-US". It is
// empty where the system does not say. An application uses it to pick the language
// of its own interface when the user has not chosen one: it follows the person's
// setting, which a time zone or a region does not (a Chinese time zone is common
// on an English system).
//
// macOS and Windows report the user's UI language list, the browser reports
// navigator.languages, and Linux reads LANGUAGE, LC_ALL, LC_MESSAGES and LANG.
func PreferredLanguages() []string { return normalizeLanguages(nativePreferredLanguages()) }

// normalizeLanguages turns whatever a platform reported into BCP 47 tags: POSIX
// names lose their encoding and modifier ("zh_CN.UTF-8" is "zh-CN"), the C and
// POSIX locales say nothing, and a tag appears once, where it first did.
func normalizeLanguages(reported []string) []string {
	var tags []string
	seen := make(map[string]bool, len(reported))
	for _, name := range reported {
		name = strings.TrimSpace(name)
		if cut := strings.IndexAny(name, ".@"); cut >= 0 {
			name = name[:cut]
		}
		name = strings.ReplaceAll(name, "_", "-")
		if name == "" || name == "C" || name == "POSIX" || seen[strings.ToLower(name)] {
			continue
		}
		seen[strings.ToLower(name)] = true
		tags = append(tags, name)
	}
	return tags
}

// languagesFromEnvironment is the POSIX answer: the LANGUAGE list when there is
// one, else the first locale variable that is set, in the order libc consults them.
func languagesFromEnvironment(getenv func(string) string) []string {
	var reported []string
	if list := getenv("LANGUAGE"); list != "" {
		reported = strings.Split(list, ":")
	}
	for _, variable := range [...]string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if value := getenv(variable); value != "" {
			reported = append(reported, value)
			break
		}
	}
	return reported
}

// maxTextLanguageTag bounds a language tag; BCP 47 tags for a language of an
// interface are a few subtags long.
const maxTextLanguageTag = 64

// SetTextLanguage names the language the text Viva shapes and draws is written
// in, as a BCP 47 tag such as "zh-TW", "zh-CN" or "en", or "" for the platform's
// own language, and reports whether the platform's text engine can follow it.
//
// The language chooses the platform's font fallback for the characters the
// interface font lacks and the shaping rules of that language: a Traditional
// Chinese interface draws Han characters in the system's Traditional Chinese
// faces even on a Simplified Chinese or English system, instead of borrowing
// whichever fallback the system locale happens to prefer for a few characters.
// The change applies to everything shaped afterwards; what was shaped before is
// forgotten and FontGeneration moves, and a repaint is the application's to ask
// for. A tag longer than 64 bytes, or holding anything but ASCII letters, digits
// and hyphens (underscores are read as hyphens), is taken as "". It returns false
// where the platform's engine has no such choice (the browser and unsupported
// targets), where the call has no effect.
func SetTextLanguage(language string) bool {
	aware, ok := PlatformTextEngine().(gfx.TextLanguageAware)
	if !ok {
		return false
	}
	aware.SetTextLanguage(textLanguageTag(language))
	return true
}

// textLanguageTag is language as the engines take it: trimmed, underscores read
// as hyphens, and "" when it cannot be a BCP 47 tag.
func textLanguageTag(language string) string {
	language = strings.TrimSpace(language)
	if language == "" || len(language) > maxTextLanguageTag {
		return ""
	}
	var tag strings.Builder
	for _, r := range language {
		switch {
		case r >= 'A' && r <= 'Z', r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			tag.WriteRune(r)
		case r == '-' || r == '_':
			tag.WriteByte('-')
		default:
			return ""
		}
	}
	return tag.String()
}
