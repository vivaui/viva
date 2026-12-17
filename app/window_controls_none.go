//go:build !windows && !linux && !darwin

package app

// controlsDrawnByViva is false where there is no native window to give controls.
const controlsDrawnByViva = false

// capabilityWindowControls is the capability of a platform where the
// application draws the window buttons itself. There is no window here.
const capabilityWindowControls = Capability(0)

// platformTitlebarInsets is how much of a WindowCustomTitlebar's strip the
// window buttons cover while they show: leading at the start of the strip,
// trailing at its end, in logical pixels. There is none here.
func platformTitlebarInsets() (leading, trailing float32) { return 0, 0 }
