package windows

import (
	"github.com/vivaui/viva/internal/platform"
	"sort"
	"sync"
	"syscall"
	"unsafe"
)

// enumLogFont is the front of ENUMLOGFONTEXW: a LOGFONTW, whose face name is the
// family.
type enumLogFont struct {
	Height, Width, Escapement, Orientation, Weight int32
	Italic, Underline, StrikeOut, CharSet          byte
	OutPrecision, ClipPrecision, Quality, Pitch    byte
	FaceName                                       [32]uint16
}

// newTextMetric is the front of NEWTEXTMETRICEXW: a TEXTMETRICW up to its pitch
// byte.
type newTextMetric struct {
	Height, Ascent, Descent, InternalLeading, ExternalLeading int32
	AveCharWidth, MaxCharWidth, Weight, Overhang              int32
	DigitizedAspectX, DigitizedAspectY                        int32
	FirstChar, LastChar, DefaultChar, BreakChar               uint16
	Italic, Underlined, StruckOut, PitchAndFamily             byte
}

const (
	defaultCharset = 1
	// Win32 wingdi.h charset values used for conservative GDI fallback metadata.
	symbolCharset      = 2
	shiftJISCharset    = 128
	hangeulCharset     = 129
	gb2312Charset      = 134
	chineseBig5Charset = 136
	// tmpfFixedPitch is set for fonts that are NOT fixed-pitch: the name is a
	// historical accident.
	tmpfFixedPitch = 1
	// vectorFonts excludes raster fonts, which cannot be scaled to a size.
	rasterFontType = 1
)

type gdiFamilyEntry struct {
	logFont      enumLogFont
	isMono       bool
	sawSymbol    bool
	sawNonSymbol bool
	supportsCJK  bool
}

var (
	gdi                = systemDLL("gdi32.dll")
	enumFontFamiliesEx = gdi.NewProc("EnumFontFamiliesExW")
	getCharWidth32     = gdi.NewProc("GetCharWidth32W")
	fontEnumMu         sync.Mutex
	fontEnumFound      map[string]struct{}
	// fontEnumMaybe holds the families the fixed-pitch flag does not vouch
	// for, with one LOGFONT each to measure them by before leaving them out.
	fontEnumMaybe       map[string]enumLogFont
	fontEnumInfos       map[string]*gdiFamilyEntry
	fontEnumCallbackPtr uintptr
	fontEnumMono        bool
)

func fontEnumCallback(logFont *enumLogFont, metric *newTextMetric, fontType uint32, _ uintptr, mono bool) (result uintptr) {
	defer func() {
		if recovered := recover(); recovered != nil {
			platform.ReportFault("font enumeration", recovered)
			result = 1
		}
	}()
	if logFont == nil || metric == nil || fontType&rasterFontType != 0 {
		return 1
	}
	units := 0
	for units < len(logFont.FaceName) && logFont.FaceName[units] != 0 {
		units++
	}
	if units >= len(logFont.FaceName)-1 {
		// The face name field holds 31 characters, and the system cuts a longer
		// name to fit: a name that fills it may be a cut one, which names no family.
		return 1
	}
	name := syscall.UTF16ToString(logFont.FaceName[:])
	if name == "" || name[0] == '@' { // @-names are the vertical writing variants
		return 1
	}
	if fontEnumInfos != nil {
		entry, ok := fontEnumInfos[name]
		if !ok {
			entry = &gdiFamilyEntry{logFont: *logFont}
			fontEnumInfos[name] = entry
		}
		if metric.PitchAndFamily&tmpfFixedPitch == 0 {
			entry.isMono = true
		}
		switch logFont.CharSet {
		case symbolCharset:
			entry.sawSymbol = true
		default:
			entry.sawNonSymbol = true
			switch logFont.CharSet {
			case shiftJISCharset, hangeulCharset, gb2312Charset, chineseBig5Charset:
				entry.supportsCJK = true
			}
		}
		return 1
	}
	if mono && metric.PitchAndFamily&tmpfFixedPitch != 0 {
		// The flag really says "proportional" (a historical accident of a
		// name), and it is wrong for some families a terminal wants — Nerd
		// Fonts among them (t8y2/motty#296). Keep one LOGFONT to measure the
		// family by before leaving it out.
		if _, seen := fontEnumMaybe[name]; !seen {
			fontEnumMaybe[name] = *logFont
		}
		return 1
	}
	fontEnumFound[name] = struct{}{}
	return 1
}

// fontMeasuresUniform creates the family and measures a spread of printable
// ASCII: one advance for all of them is what drawing on a character grid needs,
// and what the system's fixed-pitch flag fails to report for some families. A
// family that will not say (the call needs a scalable font) stays out, as it
// was before.
func fontMeasuresUniform(logFont *enumLogFont) bool {
	dc, _, _ := getDC.Call(0)
	if dc == 0 {
		return false
	}
	defer releaseDC.Call(0, dc)
	font, _, _ := gdiCreateFont.Call(uintptr(unsafe.Pointer(logFont)))
	if font == 0 {
		return false
	}
	defer deleteObject.Call(font)
	previous, _, _ := selectObject.Call(dc, font)
	defer selectObject.Call(dc, previous)
	// The fixed-pitch flag lies for some CJK and linked families, so measure
	// every printable ASCII advance in one range call and demand one shared
	// width — the same signal the darwin reader gets from its own measurement.
	var widths [0x7f - 0x20]int32
	if r1, _, _ := getCharWidth32.Call(dc, 0x20, 0x7e, uintptr(unsafe.Pointer(&widths[0]))); r1 == 0 {
		return false
	}
	for _, advance := range widths {
		if advance != widths[0] {
			return false
		}
	}
	return true
}

// MonospaceFamilies lists the installed fixed-pitch font families, sorted.
func MonospaceFamilies() []string { return fontFamilies(true) }

// FontFamilies lists every installed font family, sorted.
func FontFamilies() []string { return fontFamilies(false) }

// FontFamilyInfos lists every installed font family with objective OS-reported
// traits (monospace, symbol/non-Latin, CJK), sorted.
func FontFamilyInfos() []platform.FontFamilyInfo {
	if infos, ok := directFamilyInfos(); ok {
		return infos
	}
	return gdiFamilyInfos()
}

// fontFamilies lists the installed families, only the fixed-pitch ones when
// monospace is set. The names come from DirectWrite, whose families are the ones
// every format and layout in this package resolves a name through: a list from
// GDI would hold the typeface names of a family's styles ("Maple Mono Light",
// "Cascadia Mono SemiBold"), which CreateTextFormat does not know, and a name
// picked from it would silently draw in the fallback font. The GDI enumeration
// is kept for a machine without DirectWrite, where the lists are at least what
// the old code returned.
func fontFamilies(mono bool) []string {
	if names, ok := directFamilies(mono); ok {
		return names
	}
	return gdiFamilies(mono)
}

// gdiFamilies enumerates the installed families through GDI, only the fixed-pitch
// ones when monospace is set. Raster fonts and the vertical-writing variants are
// left out either way.
func gdiFamilies(mono bool) []string {
	fontEnumMu.Lock()
	defer fontEnumMu.Unlock()
	if fontEnumCallbackPtr == 0 {
		fontEnumCallbackPtr = syscall.NewCallback(func(logFont *enumLogFont, metric *newTextMetric, fontType uint32, extra uintptr) uintptr {
			return fontEnumCallback(logFont, metric, fontType, extra, fontEnumMono)
		})
	}
	fontEnumMono = mono
	fontEnumFound = make(map[string]struct{})
	fontEnumMaybe = make(map[string]enumLogFont)
	defer func() { fontEnumFound, fontEnumMaybe = nil, nil }()
	dc, _, _ := getDC.Call(0)
	if dc == 0 {
		return nil
	}
	defer releaseDC.Call(0, dc)
	var filter enumLogFont
	filter.CharSet = defaultCharset
	enumFontFamiliesEx.Call(dc, uintptr(unsafe.Pointer(&filter)), fontEnumCallbackPtr, 0, 0)
	names := make([]string, 0, len(fontEnumFound)+len(fontEnumMaybe))
	for name := range fontEnumFound {
		names = append(names, name)
	}
	for name, logFont := range fontEnumMaybe {
		if fontMeasuresUniform(&logFont) {
			names = append(names, name)
		}
	}
	sort.Slice(names, func(i, j int) bool { return lowerASCII(names[i]) < lowerASCII(names[j]) })
	return names
}

func gdiFamilyInfos() []platform.FontFamilyInfo {
	fontEnumMu.Lock()
	defer fontEnumMu.Unlock()
	if fontEnumCallbackPtr == 0 {
		fontEnumCallbackPtr = syscall.NewCallback(func(logFont *enumLogFont, metric *newTextMetric, fontType uint32, extra uintptr) uintptr {
			return fontEnumCallback(logFont, metric, fontType, extra, fontEnumMono)
		})
	}
	fontEnumMono = false
	fontEnumFound = nil
	fontEnumMaybe = nil
	fontEnumInfos = make(map[string]*gdiFamilyEntry)
	defer func() { fontEnumInfos = nil }()
	dc, _, _ := getDC.Call(0)
	if dc == 0 {
		return nil
	}
	defer releaseDC.Call(0, dc)
	var filter enumLogFont
	filter.CharSet = defaultCharset
	enumFontFamiliesEx.Call(dc, uintptr(unsafe.Pointer(&filter)), fontEnumCallbackPtr, 0, 0)
	infos := make([]platform.FontFamilyInfo, 0, len(fontEnumInfos))
	for name, entry := range fontEnumInfos {
		isMono := entry.isMono
		if !isMono {
			isMono = fontMeasuresUniform(&entry.logFont)
		}
		infos = append(infos, platform.FontFamilyInfo{
			Name:        name,
			IsMonospace: isMono,
			IsSymbol:    entry.sawSymbol && !entry.sawNonSymbol,
			SupportsCJK: entry.supportsCJK,
		})
	}
	sort.Slice(infos, func(i, j int) bool { return lowerASCII(infos[i].Name) < lowerASCII(infos[j].Name) })
	return infos
}

func lowerASCII(value string) string {
	bytes := []byte(value)
	for index, b := range bytes {
		if b >= 'A' && b <= 'Z' {
			bytes[index] = b + 'a' - 'A'
		}
	}
	return string(bytes)
}
