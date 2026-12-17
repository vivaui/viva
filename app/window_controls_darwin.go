//go:build darwin && !ios

package app

// controlsDrawnByViva is false on macOS: the system draws the traffic lights.
const controlsDrawnByViva = false

// capabilityWindowControls is the capability of a platform where the
// application draws the window buttons itself. macOS draws them.
const capabilityWindowControls = Capability(0)

// platformTitlebarInsets is how much of a WindowCustomTitlebar's strip the
// window buttons cover while they show: leading at the start of the strip,
// trailing at its end, in logical pixels. On macOS the traffic lights are the system's, at the leading end.
func platformTitlebarInsets() (leading, trailing float32) { return 70, 0 }
