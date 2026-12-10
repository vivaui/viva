package gfx

// FontFace names a proportional font family and its fallback families. The zero
// value follows the interface font. Faces share the bounded MonoFace registry;
// they change neither that font nor a monospace line's cell metrics.
type FontFace uint16

// FontFamily returns an immutable face for an installed family. Empty or invalid
// names use the interface font. The platform resolves a missing family.
func FontFamily(name string) FontFace { return FontFace(MonoFamily(name)) }

// FontStack replaces base's explicit fallback families, using the same bounds,
// name validation and deduplication as MonoStack. Platform fallback remains last.
func FontStack(base FontFace, fallbacks ...string) FontFace {
	return FontFace(MonoStack(MonoFace(base), fallbacks...))
}

// FontFamilyName is face's primary family, or "" for the interface font.
func FontFamilyName(face FontFace) string { return MonoFamilyName(MonoFace(face)) }

// FontFallbacks lists face's explicit fallback families. Do not change the slice.
func FontFallbacks(face FontFace) []string { return MonoFallbacks(MonoFace(face)) }
