//go:build !android

package linux

import (
	"sort"
	"strings"
	"sync/atomic"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/vivaui/viva/gfx"
)

// The weights the application chose for the interface's and the fixed-pitch text,
// as Pango/OpenType weights (100..900), or 0 for the platform's own. They are the
// process's: every textServices instance (the engine, each window's rasterizer and
// the measurers) reads them, and textEngine.SetFontWeights and SetMonoWeights set
// them and move the generation on.
var (
	interfaceMainWeight atomic.Int32
	interfaceBoldWeight atomic.Int32
	monoMainWeight      atomic.Int32
	monoBoldWeight      atomic.Int32
)

func clampChosenWeight(weight int) int32 {
	if weight <= 0 {
		return 0
	}
	return int32(min(weight, 999))
}

func setInterfaceWeights(main, bold int) bool {
	nextMain, nextBold := clampChosenWeight(main), clampChosenWeight(bold)
	previousMain := interfaceMainWeight.Swap(nextMain)
	previousBold := interfaceBoldWeight.Swap(nextBold)
	return previousMain != nextMain || previousBold != nextBold
}

func setMonoWeights(main, bold int) bool {
	nextMain, nextBold := clampChosenWeight(main), clampChosenWeight(bold)
	previousMain := monoMainWeight.Swap(nextMain)
	previousBold := monoBoldWeight.Swap(nextBold)
	return previousMain != nextMain || previousBold != nextBold
}

// chosenWeight is the weight text at Viva weight is drawn at under the application's
// main and bold choices: main for regular, medium and lighter text, bold for
// semibold and bold text, and pangoWeight's own answer for a band the application
// did not name.
func chosenWeight(weight float32, main, bold int32) int32 {
	native := pangoWeight(weight)
	switch {
	case native <= 500 && main != 0:
		return main
	case native >= 600 && bold != 0:
		return bold
	}
	return native
}

func chosenInterfaceWeight(weight float32) int32 {
	return chosenWeight(weight, interfaceMainWeight.Load(), interfaceBoldWeight.Load())
}

func chosenMonoWeight(weight float32) int32 {
	return chosenWeight(weight, monoMainWeight.Load(), monoBoldWeight.Load())
}

// fontWeights asks fontconfig for the upright faces of family and lists their
// weights as OpenType weights, ascending.
func FontWeights(family string) []int {
	family = strings.TrimSpace(family)
	if family == "" {
		return nil
	}
	fontConfigMu.RLock()
	defer fontConfigMu.RUnlock()
	library, err := purego.Dlopen("libfontconfig.so.1", purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		return nil
	}
	var (
		init              func() int32
		patternCreate     func() uintptr
		patternDestroy    func(uintptr)
		patternAddString  func(uintptr, *byte, *byte) int32
		objectSetCreate   func() uintptr
		objectSetDestroy  func(uintptr)
		objectSetAdd      func(uintptr, *byte) int32
		fontList          func(uintptr, uintptr, uintptr) *fcFontSet
		fontSetDestroy    func(*fcFontSet)
		patternGetString  func(uintptr, *byte, int32, **byte) int32
		patternGetInteger func(uintptr, *byte, int32, *int32) int32
		weightToOpenType  func(int32) int32
	)
	if symbol, err := purego.Dlsym(library, "FcInit"); err == nil && symbol != 0 {
		purego.RegisterFunc(&init, symbol)
	}
	purego.RegisterLibFunc(&patternCreate, library, "FcPatternCreate")
	purego.RegisterLibFunc(&patternDestroy, library, "FcPatternDestroy")
	purego.RegisterLibFunc(&patternAddString, library, "FcPatternAddString")
	purego.RegisterLibFunc(&objectSetCreate, library, "FcObjectSetCreate")
	purego.RegisterLibFunc(&objectSetDestroy, library, "FcObjectSetDestroy")
	purego.RegisterLibFunc(&objectSetAdd, library, "FcObjectSetAdd")
	purego.RegisterLibFunc(&fontList, library, "FcFontList")
	purego.RegisterLibFunc(&fontSetDestroy, library, "FcFontSetDestroy")
	purego.RegisterLibFunc(&patternGetString, library, "FcPatternGetString")
	purego.RegisterLibFunc(&patternGetInteger, library, "FcPatternGetInteger")
	if symbol, err := purego.Dlsym(library, "FcWeightToOpenType"); err == nil && symbol != 0 {
		purego.RegisterFunc(&weightToOpenType, symbol)
	}
	if init != nil {
		init()
	}

	familyKey, weightKey := []byte("family\x00"), []byte("weight\x00")
	pattern := patternCreate()
	if pattern == 0 {
		return nil
	}
	defer patternDestroy(pattern)
	familyName := append([]byte(family), 0)
	if patternAddString(pattern, &familyKey[0], &familyName[0]) == 0 {
		return nil
	}
	set := objectSetCreate()
	if set == 0 {
		return nil
	}
	defer objectSetDestroy(set)
	if objectSetAdd(set, &familyKey[0]) == 0 || objectSetAdd(set, &weightKey[0]) == 0 {
		return nil
	}
	fonts := fontList(0, pattern, set)
	if fonts == nil {
		return nil
	}
	defer fontSetDestroy(fonts)

	seen := make(map[int]bool)
	for index := int32(0); index < fonts.count; index++ {
		font := *(*uintptr)(unsafe.Add(fonts.fonts, uintptr(index)*unsafe.Sizeof(uintptr(0))))
		if font == 0 {
			continue
		}
		var name *byte
		if patternGetString(font, &familyKey[0], 0, &name) != 0 || name == nil || !strings.EqualFold(cStringAt(name), family) {
			continue
		}
		var fcWeight int32
		if patternGetInteger(font, &weightKey[0], 0, &fcWeight) != 0 {
			continue
		}
		weight := fcWeightToOpenType(fcWeight, weightToOpenType)
		if weight > 0 {
			seen[weight] = true
		}
	}
	if len(seen) == 0 {
		return nil
	}
	weights := make([]int, 0, len(seen))
	for weight := range seen {
		weights = append(weights, weight)
	}
	sort.Ints(weights)
	return weights
}

// fcWeightToOpenType converts a fontconfig FC_WEIGHT to an OpenType weight, using
// fontconfig's own conversion where it has one and the table of its constants
// otherwise.
func fcWeightToOpenType(weight int32, convert func(int32) int32) int {
	if convert != nil {
		return int(convert(weight))
	}
	switch {
	case weight <= 0:
		return 100
	case weight <= 40:
		return 200
	case weight <= 55:
		return 300
	case weight <= 75:
		return 400
	case weight <= 100:
		return 500
	case weight <= 180:
		return 600
	case weight <= 200:
		return 700
	case weight <= 205:
		return 800
	}
	return 900
}

// fontconfigFamily resolves a family name or a generic alias ("monospace") to the
// installed family fontconfig matches it with, or "".
func fontconfigFamily(family string) string {
	fontConfigMu.RLock()
	defer fontConfigMu.RUnlock()
	library, err := purego.Dlopen("libfontconfig.so.1", purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		return ""
	}
	var (
		init              func() int32
		patternCreate     func() uintptr
		patternDestroy    func(uintptr)
		patternAddString  func(uintptr, *byte, *byte) int32
		substitute        func(uintptr, uintptr, int32) int32
		defaultSubstitute func(uintptr)
		fontMatch         func(uintptr, uintptr, *int32) uintptr
		patternGetString  func(uintptr, *byte, int32, **byte) int32
	)
	if symbol, err := purego.Dlsym(library, "FcInit"); err == nil && symbol != 0 {
		purego.RegisterFunc(&init, symbol)
	}
	purego.RegisterLibFunc(&patternCreate, library, "FcPatternCreate")
	purego.RegisterLibFunc(&patternDestroy, library, "FcPatternDestroy")
	purego.RegisterLibFunc(&patternAddString, library, "FcPatternAddString")
	purego.RegisterLibFunc(&substitute, library, "FcConfigSubstitute")
	purego.RegisterLibFunc(&defaultSubstitute, library, "FcDefaultSubstitute")
	purego.RegisterLibFunc(&fontMatch, library, "FcFontMatch")
	purego.RegisterLibFunc(&patternGetString, library, "FcPatternGetString")
	if init != nil {
		init()
	}
	pattern := patternCreate()
	if pattern == 0 {
		return ""
	}
	familyKey := []byte("family\x00")
	name := append([]byte(family), 0)
	if patternAddString(pattern, &familyKey[0], &name[0]) == 0 {
		patternDestroy(pattern)
		return ""
	}
	substitute(0, pattern, 0) // FcMatchPattern
	defaultSubstitute(pattern)
	var result int32
	match := fontMatch(0, pattern, &result)
	patternDestroy(pattern)
	if match == 0 {
		return ""
	}
	defer patternDestroy(match)
	var value *byte
	if patternGetString(match, &familyKey[0], 0, &value) != 0 || value == nil {
		return ""
	}
	return cStringAt(value)
}

// MonoFaceWeights lists the weights of the primary font a fixed-pitch face draws
// in: the installed family's weights, or the built-in face's own resolved through
// fontconfig's aliases.
func MonoFaceWeights(face gfx.MonoFace) []int {
	if family := gfx.MonoFamilyName(face); family != "" {
		return FontWeights(family)
	}
	if gfx.MonoIsClassic(face) {
		if resolved := fontconfigFamily("DejaVu Sans Mono"); resolved != "" {
			return FontWeights(resolved)
		}
		return FontWeights("DejaVu Sans Mono")
	}
	if resolved := fontconfigFamily("monospace"); resolved != "" {
		return FontWeights(resolved)
	}
	return nil
}
