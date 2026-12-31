package app

import (
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/fontfile"
	"github.com/vivaui/viva/internal/platform"
)

// FontFamilyInfo describes an installed font family using objective traits
// reported by the operating system.
type FontFamilyInfo struct {
	// Name is the family name accepted by [SetInterfaceFontFamily] and [gfx.MonoFamily].
	Name string
	// IsMonospace reports whether the family draws printable ASCII on a fixed-pitch
	// grid or declares itself monospaced, matching [MonospaceFamilies].
	IsMonospace bool
	// IsSymbol reports whether the family is classified as a symbol or icon font,
	// or lacks basic ASCII Latin glyphs.
	IsSymbol bool
	// SupportsCJK reports whether the family provides glyphs for common CJK
	// ideographs (U+4E2D, U+5B57, U+8A9E).
	SupportsCJK bool
}

var (
	fontFamilyCacheMu    sync.Mutex
	fontFamilyGeneration uint64
	cachedFamilies       []string
	familiesCached       bool
	cachedMono           []string
	monoCached           bool
	cachedInfos          []FontFamilyInfo
	infosCached          bool

	readFontFamilies      = nativeFontFamilies
	readMonospaceFamilies = nativeMonospaceFamilies
	readFontFamilyInfos   = nativeFontFamilyInfos
)

func convertFontFamilyInfos(entries []platform.FontFamilyInfo) []FontFamilyInfo {
	if len(entries) == 0 {
		return nil
	}
	infos := make([]FontFamilyInfo, len(entries))
	for i, entry := range entries {
		infos[i] = FontFamilyInfo{
			Name:        entry.Name,
			IsMonospace: entry.IsMonospace,
			IsSymbol:    entry.IsSymbol,
			SupportsCJK: entry.SupportsCJK,
		}
	}
	return infos
}

// RefreshFontFamilies clears the cached results of [FontFamilies],
// [MonospaceFamilies], and [FontFamilyInfos] so the next call to any of them
// queries the system again. Changes to the registered font set invalidate
// the cache automatically, including registrations made directly through
// the platform text engine's [gfx.FontRegistrar].
func RefreshFontFamilies() {
	fontFamilyCacheMu.Lock()
	resetFontFamiliesLocked(fontfile.Generation())
	fontFamilyCacheMu.Unlock()
}

// Sample the generation before enumeration. If a font changes during a scan,
// the next reader will discard that scan instead of treating it as current.
func lockFontFamilies() {
	fontFamilyCacheMu.Lock()
	if generation := fontfile.Generation(); generation != fontFamilyGeneration {
		resetFontFamiliesLocked(generation)
	}
}

func resetFontFamiliesLocked(generation uint64) {
	fontFamilyGeneration = generation
	cachedFamilies = nil
	familiesCached = false
	cachedMono = nil
	monoCached = false
	cachedInfos = nil
	infosCached = false
}

// MonospaceFamilies lists the fixed-pitch font families installed on this
// system, sorted and without duplicates. An application offers them to the user
// and gives the chosen one to [gfx.MonoFamily] to draw terminal text in it.
//
// What counts as monospace follows the platform. macOS, Windows and Linux
// measure each family and offer every one whose printable ASCII characters
// share one advance width, including coding families that do not set the
// fixed-pitch flag; Linux without Pango, and the other platforms, list what the
// system declares fixed-pitch.
//
// The first call reads the list from the system (which can take a moment, since
// a family is measured rather than taken at its word) and caches it; later
// calls return a fresh copy of the cached slice so callers cannot mutate the
// cache. [RefreshFontFamilies] and changes to the registered font set
// invalidate the cache. The list is empty where the platform cannot enumerate
// fonts (a browser, an unsupported target), in which case [gfx.MonoSystem]
// and [gfx.MonoClassic] remain the choices.
func MonospaceFamilies() []string {
	lockFontFamilies()
	defer fontFamilyCacheMu.Unlock()
	if !monoCached {
		cachedMono = slices.Clone(readMonospaceFamilies())
		monoCached = true
	}
	return slices.Clone(cachedMono)
}

// FontFamilies lists the font families installed on this system, sorted and
// without duplicates — every family, not only the fixed-pitch ones an
// application gives its terminal. An application offers them for the interface's
// own text and gives the chosen one to [SetInterfaceFontFamily].
//
// The list is what the system reports, symbol and icon families included
// (Wingdings, Apple Symbols): use [FontFamilyInfos] when a picker wants the
// objective traits reported by the operating system (monospace, symbol, CJK).
// Every name is one the platform's own text engine resolves: on Windows the
// families come from DirectWrite, not from GDI's typeface names, which name a
// family's styles ("Maple Mono Light") and draw in the fallback font when a
// text format is made from them. A style of a family is chosen by the family's
// name and the weight the text is drawn at, not by a name of its own.
//
// The first call reads the list from the system (which can take tens of
// milliseconds) and caches it; later calls return a fresh copy of the cached
// slice so callers cannot mutate the cache. [RefreshFontFamilies] and changes
// to the registered font set invalidate the cache. The list is empty where the
// platform cannot enumerate fonts (a browser, an unsupported target).
func FontFamilies() []string {
	lockFontFamilies()
	defer fontFamilyCacheMu.Unlock()
	if !familiesCached {
		cachedFamilies = slices.Clone(readFontFamilies())
		familiesCached = true
	}
	return slices.Clone(cachedFamilies)
}

// FontFamilyInfos lists the font families installed on this system together with
// objective OS-reported metadata ([FontFamilyInfo]), sorted and without
// duplicates, matching [FontFamilies].
//
// The first call queries the system and caches the result; later calls return a
// fresh copy of the cached slice so callers cannot mutate the cache.
// [RefreshFontFamilies] and changes to the registered font set invalidate
// the cache. It returns nil where the platform cannot enumerate fonts
// (a browser, an unsupported target).
func FontFamilyInfos() []FontFamilyInfo {
	lockFontFamilies()
	defer fontFamilyCacheMu.Unlock()
	if !infosCached {
		cachedInfos = slices.Clone(readFontFamilyInfos())
		infosCached = true
	}
	return slices.Clone(cachedInfos)
}

// RegisterFont makes the TrueType or OpenType font in data (a .ttf, .otf or .ttc, as an
// application embeds with //go:embed) available to this process, without installing it in the
// user's font library, and returns the family it names, ready for [gfx.MonoFamily],
// [gfx.MonoStack] and [SetInterfaceFontFamily], and a function that takes the registration away
// again. A collection registers every font in it and names the first one's family; the weights
// and styles of a family are separate files, each registered. Registering the same data again
// shares the registration, which ends with the last unregister.
//
// Register before the font is asked for: a family looked up while it was missing is drawn in the
// platform's stand-in until the next shaping. Text already shaped is forgotten, so the next paint
// draws it in the new font. Adding a font or removing its last registration invalidates
// the cache behind [FontFamilies], [MonospaceFamilies], and [FontFamilyInfos].
//
// It fails with [ErrUnsupported] where the platform cannot take a font at run time, and with an
// error for data that is not a font or that the engine refuses. WOFF data is not read. The Web
// target returns [ErrUnsupported] because FontFace loading is asynchronous; use
// [RegisterFontAsync] there.
func RegisterFont(data []byte) (family string, unregister func(), err error) {
	registrar, ok := PlatformTextEngine().(gfx.FontRegistrar)
	if !ok {
		return "", nil, fmt.Errorf("%w: registering fonts", ErrUnsupported)
	}
	return registrar.RegisterFont(data)
}

// maxInterfaceFamilyName bounds a family name; real ones are a few words long.
const maxInterfaceFamilyName = 96

// SetInterfaceFontFamily names the family the proportional text that Viva draws
// itself is shaped in — labels, text fields, the menus, popups and dialogs of the
// application's own windows, everything but the terminal's monospace face — or
// "" for the platform's own interface font, and draws it at the platform's own
// weights. SetInterfaceFont also chooses those weights.
//
// Text the operating system draws (native menus, status-item menus, file dialogs,
// alerts) keeps the system font. A name that is too long (96 bytes) or holds a
// control character is taken as "". It reports false where the platform's engine
// cannot follow a family (an unsupported target); the call has no effect there,
// and FontFamilies is empty too. The Web target follows the family through its
// document text engine.
//
// The change applies to everything shaped afterwards; what was shaped before is
// forgotten, and the next paint of a window lays out and draws its text in the
// new family, text that did not change included. A repaint is the application's
// to ask for: it is how the windows learn the family changed. The family is the
// process's: every window follows it. A name the system has no family for is
// drawn in the system font.
func SetInterfaceFontFamily(family string) bool {
	return SetInterfaceFont(family, 0, 0)
}

// SetInterfaceFontFallbacks names explicit fallback families (such as a bundled
// emoji font registered via RegisterFont) searched after the interface family and
// before the platform's own fallback chain for proportional text Viva draws.
// Calling it with no families clears the explicit fallbacks. Invalid names
// (empty, containing commas or control characters, or exceeding 96 bytes) are
// ignored. It reports whether the platform's text engine supports interface font
// fallbacks.
func SetInterfaceFontFallbacks(families ...string) bool {
	aware, ok := PlatformTextEngine().(gfx.FontFallbackAware)
	if !ok {
		return false
	}
	clean := make([]string, 0, len(families))
	seen := make(map[string]bool, len(families))
	for _, raw := range families {
		name := interfaceFamilyName(raw)
		if name == "" || strings.ContainsRune(name, ',') || seen[name] {
			continue
		}
		seen[name] = true
		clean = append(clean, name)
	}
	aware.SetFontFallbacks(clean...)
	return true
}

// SetFontThickening draws the text Viva itself rasterizes — labels, text fields, the terminal
// and its preedit — with a thicker stroke, and reports whether the platform has the choice.
// macOS applies it with CoreText's font smoothing, which is what the system's own text looks
// like. The process starts at the weight the platform's own text has — on macOS the user's
// font smoothing, elsewhere the font's own outlines — and this call is the application's
// explicit choice from then on, as a terminal with a font-thicken option makes.
// On Linux, thickening is off by default. Enabling it increases edge coverage on
// opaque single-color labels without changing layout. Windows and browser engines
// do not offer this option, so the call returns false and leaves rendering unchanged.
//
// The weight is the process's and shows on the next paint: shaped lines are kept, but the
// pictures of the labels and of the editor are made again, so the application asks for a
// redraw when the weight changes. Asking for the weight that is already in use changes
// nothing.
func SetFontThickening(on bool) bool {
	if thickener, ok := PlatformTextEngine().(gfx.FontThickener); ok {
		thickener.SetFontThickening(on)
		return true
	}
	return false
}

// interfaceFamilyName is family as the engines take it: trimmed, and "" when it
// cannot be a family name.
func interfaceFamilyName(family string) string {
	family = strings.TrimSpace(family)
	if len(family) > maxInterfaceFamilyName {
		return ""
	}
	for _, r := range family {
		if r < 0x20 || r == 0x7f {
			return ""
		}
	}
	return family
}
