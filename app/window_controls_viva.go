//go:build (windows || linux) && !android

package app

// controlsDrawnByViva is true where the system draws no minimize, maximize or
// close buttons for a window without a titlebar, so Viva draws them.
const controlsDrawnByViva = true

// capabilityWindowControls is the capability of a platform where the
// application draws the window buttons itself.
const capabilityWindowControls = CapabilityWindowControls

// platformTitlebarInsets is how much of a WindowCustomTitlebar's strip the
// window buttons cover while they show: leading at the start of the strip,
// trailing at its end, in logical pixels. Here the buttons are Viva's, at the trailing end.
func platformTitlebarInsets() (leading, trailing float32) { return 0, 3 * WindowControlWidth }
