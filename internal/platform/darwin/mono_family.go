//go:build darwin

package darwin

/*
#include <stdlib.h>
#include "native.h"
*/
import "C"

import (
	"strconv"
	"strings"
	"sync"
	"unsafe"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/platform"
)

var (
	monoFamilyLock sync.Mutex
	monoFamilySent int
)

// syncMonoFamilies tells the native side what the faces the application registered
// with gfx.MonoFamily and gfx.MonoStack since the last call stand for. Faces are numbered
// in registration order, so only the new ones are sent.
func syncMonoFamilies() {
	count := gfx.MonoFaceCount()
	monoFamilyLock.Lock()
	defer monoFamilyLock.Unlock()
	for monoFamilySent < count {
		face := gfx.MonoFace(2 + monoFamilySent)
		name := C.CString(gfx.MonoFamilyName(face))
		fallbacks := C.CString(strings.Join(gfx.MonoFallbacks(face), "\n"))
		classic := C.int(0)
		if gfx.MonoIsClassic(face) {
			classic = 1
		}
		C.viva_register_mono_family(C.int(2+monoFamilySent), name, classic, fallbacks)
		C.free(unsafe.Pointer(name))
		C.free(unsafe.Pointer(fallbacks))
		monoFamilySent++
	}
}

// FontWeights lists the weights family is installed with, ascending, as OS/2
// usWeightClass values (the OpenType scale app.FontWeights uses), or nil when the
// family is unknown or has none it can read.
func FontWeights(family string) []int {
	if family == "" {
		return nil
	}
	name := C.CString(family)
	defer C.free(unsafe.Pointer(name))
	return parseFontWeights(C.viva_font_weights(name))
}

// MonoFaceWeights lists the weights of the primary font a fixed-pitch face draws
// in: the installed family's weights, or the built-in face's own.
func MonoFaceWeights(face gfx.MonoFace) []int {
	if family := gfx.MonoFamilyName(face); family != "" {
		return FontWeights(family)
	}
	classic := C.int(0)
	if gfx.MonoIsClassic(face) {
		classic = 1
	}
	return parseFontWeights(C.viva_builtin_mono_weights(classic))
}

// parseFontWeights reads the one-per-line list the native side returns.
func parseFontWeights(list *C.char) []int {
	if list == nil {
		return nil
	}
	defer C.free(unsafe.Pointer(list))
	value := C.GoString(list)
	if value == "" {
		return nil
	}
	lines := strings.Split(value, "\n")
	weights := make([]int, 0, len(lines))
	for _, line := range lines {
		if weight, err := strconv.Atoi(line); err == nil && weight > 0 {
			weights = append(weights, weight)
		}
	}
	return weights
}

// FontFamilies lists every installed font family, sorted.
func FontFamilies() []string {
	list := C.viva_list_font_families()
	if list == nil {
		return nil
	}
	defer C.free(unsafe.Pointer(list))
	value := C.GoString(list)
	if value == "" {
		return nil
	}
	return strings.Split(value, "\n")
}

// FontFamilyInfos lists every installed font family with objective OS-reported
// traits (monospace, symbol/non-Latin, CJK), sorted.
func FontFamilyInfos() []platform.FontFamilyInfo {
	list := C.viva_list_font_family_infos()
	if list == nil {
		return nil
	}
	defer C.free(unsafe.Pointer(list))
	value := C.GoString(list)
	if value == "" {
		return nil
	}
	lines := strings.Split(value, "\n")
	infos := make([]platform.FontFamilyInfo, 0, len(lines))
	for _, line := range lines {
		flagText, name, ok := strings.Cut(line, "\t")
		if !ok || name == "" {
			continue
		}
		flags, err := strconv.Atoi(flagText)
		if err != nil {
			continue
		}
		infos = append(infos, platform.FontFamilyInfo{
			Name:        name,
			IsMonospace: flags&1 != 0,
			IsSymbol:    flags&2 != 0,
			SupportsCJK: flags&4 != 0,
		})
	}
	return infos
}

// MonospaceFamilies lists the installed font families that draw on a character grid,
// sorted. A family counts when it says it is fixed-pitch or when its printable ASCII
// advances are measured to share one width; other platforms trust what the system
// declares.
func MonospaceFamilies() []string {
	list := C.viva_list_mono_families()
	if list == nil {
		return nil
	}
	defer C.free(unsafe.Pointer(list))
	value := C.GoString(list)
	if value == "" {
		return nil
	}
	return strings.Split(value, "\n")
}
