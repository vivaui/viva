package app

// BlurStyle selects the blur applied to what lies behind a window.
type BlurStyle struct {
	// Radius is the blur radius in points. Zero disables the blur and values
	// above BlurRadiusMax are clamped.
	Radius int
	// Dark asks for the dark appearance of the system material where the
	// platform picks one. Other platforms ignore it.
	Dark bool
}

// BlurRadiusMax is the largest blur radius a window can ask for.
const BlurRadiusMax = 100

func clampBlurRadius(radius int) int {
	return min(max(radius, 0), BlurRadiusMax)
}

// blurRadius turns the application's callback into the radius platform
// adapters read, with the range every platform shares.
func blurRadius(blur func() BlurStyle) func() int {
	if blur == nil {
		return nil
	}
	return func() int { return clampBlurRadius(blur().Radius) }
}
