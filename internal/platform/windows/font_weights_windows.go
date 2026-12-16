package windows

import (
	"slices"
	"syscall"
	"unsafe"

	"github.com/vivaui/viva/gfx"
)

// Method slots of IDWriteFontList and IDWriteFont (checked against dwrite.h).
const (
	writeFontListGetFontCount = 4
	writeFontListGetFont      = 5
	writeFontGetWeight        = 4
)

// FontWeights lists the weights family is installed with, ascending: the weights a
// text format of the family may ask for, as DWRITE_FONT_WEIGHT values. A family the
// collection does not have lists none.
func FontWeights(family string) []int {
	services := &textServices{}
	if err := services.initializeWrite(); err != nil {
		return nil
	}
	defer services.close()
	collection, unlock, ok := openCollection(services)
	if !ok {
		return nil
	}
	defer unlock()
	name, err := syscall.UTF16PtrFromString(family)
	if err != nil {
		return nil
	}
	var index, exists uint32
	if err := hresult(comCall3(collection, writeCollectionFindFamilyName, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&index)), uintptr(unsafe.Pointer(&exists)))); err != nil || exists == 0 {
		return nil
	}
	var list uintptr
	if err := hresult(comCall2(collection, writeCollectionGetFontFamily, uintptr(index), uintptr(unsafe.Pointer(&list)))); err != nil || list == 0 {
		return nil
	}
	defer release(&list)
	// GetFontCount returns the count itself, as GetFontFamilyCount does.
	count := uint32(comCall0(list, writeFontListGetFontCount))
	weights := make([]int, 0, count)
	for face := uint32(0); face < count; face++ {
		var font uintptr
		if err := hresult(comCall2(list, writeFontListGetFont, uintptr(face), uintptr(unsafe.Pointer(&font)))); err != nil || font == 0 {
			continue
		}
		// GetWeight returns the DWRITE_FONT_WEIGHT itself.
		weight := int(uint32(comCall0(font, writeFontGetWeight)))
		release(&font)
		if !slices.Contains(weights, weight) {
			weights = append(weights, weight)
		}
	}
	slices.Sort(weights)
	return weights
}

// MonoFaceWeights lists the weights of the primary font a fixed-pitch face draws
// in: the installed family's weights, or the built-in face's own (Consolas, or
// Courier New for the classic face).
func MonoFaceWeights(face gfx.MonoFace) []int {
	return FontWeights(monoFamily(face))
}
