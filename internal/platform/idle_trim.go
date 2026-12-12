package platform

import "time"

// IdleTrimDelay is how long a window goes without presenting before its
// renderer gives back the memory only drawing needs: the driver's caches on
// Windows, the presentation buffers the CPU renderer keeps off screen and the
// Metal layer's third drawable on macOS, and its packing buffer on Linux. Each platform waits for it with a one-shot
// timer or deadline that a burst of painting arms once; an idle window does
// nothing further. It is longer than a caret blink, so a blinking caret, which
// presents twice a second, keeps its buffers.
const IdleTrimDelay = 2 * time.Second
