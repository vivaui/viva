//go:build darwin || linux || windows

package capi

import (
	"math"
	"unsafe"

	"github.com/vivaui/viva/ui"
)

type colorValue struct {
	r, g, b, a uint8
	token      uint32
}

// styleValues is one validated VivaStyleArgs copied into host memory. A set
// mask bit means the matching field was supplied; an unset bit keeps the
// element's default.
type styleValues struct {
	mask        uint32
	background  colorValue
	foreground  colorValue
	borderColor colorValue
	borderWidth float32
	radius      float32
}

const (
	maxStyleBorder = 1000
	maxStyleRadius = 10000
)

// apiStyle validates a grouped VivaStyleArgs and records it for the next
// element declared in the current scope.
func apiStyle(ctx uint64, argsPtr unsafe.Pointer, callerThread int64) int32 {
	s, code := lookupScope(ctx)
	if code != statusOK {
		stats.rejectedStale.Add(1)
		return code
	}
	if code = s.check(callerThread); code != statusOK {
		return code
	}
	if s.pendingTable != nil {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	style, code := readStyleArgs(argsPtr)
	if code != statusOK {
		stats.rejectedInvalid.Add(1)
		return code
	}
	if style.mask == 0 {
		return statusOK
	}
	if s.hasPendingStyle {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	s.pendingStyle = style
	s.hasPendingStyle = true
	stats.style.Add(1)
	return statusOK
}

func readStyleArgs(ptr unsafe.Pointer) (styleValues, int32) {
	var st styleValues
	if ptr == nil {
		return st, statusInvalidArg
	}
	size := *(*uint32)(ptr)
	if size < abiSizeVivaStyleArgs || size > maxArgsSize {
		return st, statusInvalidArg
	}
	mask := *(*uint32)(unsafe.Add(ptr, abiOffsetVivaStyleArgsMask))
	if mask&^styleMaskAll != 0 {
		return st, statusInvalidArg
	}
	st.mask = mask
	readColor := func(base uint32) (colorValue, bool) {
		return readColorAt(ptr, base)
	}
	var ok bool
	if mask&styleMaskBackground != 0 {
		if st.background, ok = readColor(abiOffsetVivaStyleArgsBackground); !ok {
			return st, statusInvalidArg
		}
	}
	if mask&styleMaskForeground != 0 {
		if st.foreground, ok = readColor(abiOffsetVivaStyleArgsForeground); !ok {
			return st, statusInvalidArg
		}
	}
	if mask&styleMaskBorderColor != 0 {
		if st.borderColor, ok = readColor(abiOffsetVivaStyleArgsBorderColor); !ok {
			return st, statusInvalidArg
		}
	}
	if mask&styleMaskBorderWidth != 0 {
		st.borderWidth = math.Float32frombits(*(*uint32)(unsafe.Add(ptr, abiOffsetVivaStyleArgsBorderWidth)))
		if !finiteInRange(st.borderWidth, 0, maxStyleBorder) {
			return st, statusInvalidArg
		}
	}
	if mask&styleMaskRadius != 0 {
		st.radius = math.Float32frombits(*(*uint32)(unsafe.Add(ptr, abiOffsetVivaStyleArgsRadius)))
		if !finiteInRange(st.radius, 0, maxStyleRadius) {
			return st, statusInvalidArg
		}
	}
	return st, statusOK
}

func resolveColor(c colorValue, theme *ui.Theme) ui.Color {
	if c.token != 0 {
		switch c.token {
		case 1:
			return theme.Background
		case 2:
			return theme.Foreground
		case 3:
			return theme.Card
		case 4:
			return theme.CardForeground
		case 5:
			return theme.CardElevated
		case 6:
			return theme.Popover
		case 7:
			return theme.PopoverForeground
		case 8:
			return theme.Muted
		case 9:
			return theme.MutedForeground
		case 10:
			return theme.Border
		case 11:
			return theme.Hover
		case 12:
			return theme.Input
		case 13:
			return theme.Primary
		case 14:
			return theme.PrimaryForeground
		case 15:
			return theme.Secondary
		case 16:
			return theme.SecondaryForeground
		case 17:
			return theme.Accent
		case 18:
			return theme.AccentForeground
		case 19:
			return theme.Ring
		case 20:
			return theme.Success
		case 21:
			return theme.Danger
		case 22:
			return theme.DangerForeground
		case 23:
			return theme.WarningColor()
		case 24:
			return theme.InfoColor()
		}
	}
	return ui.RGBA(c.r, c.g, c.b, float32(c.a)/255)
}

// readColorAt reads a VivaColor at a byte offset inside an argument struct. A
// semantic token past the highest one is rejected.
func readColorAt(ptr unsafe.Pointer, base uint32) (colorValue, bool) {
	var c colorValue
	c.r = *(*uint8)(unsafe.Add(ptr, base+abiOffsetVivaColorR))
	c.g = *(*uint8)(unsafe.Add(ptr, base+abiOffsetVivaColorG))
	c.b = *(*uint8)(unsafe.Add(ptr, base+abiOffsetVivaColorB))
	c.a = *(*uint8)(unsafe.Add(ptr, base+abiOffsetVivaColorA))
	c.token = *(*uint32)(unsafe.Add(ptr, base+abiOffsetVivaColorToken))
	if c.token > colorTokenMax {
		return c, false
	}
	return c, true
}

// currentTheme is the page's current theme, falling back to the light theme
// when no page is being declared.
func currentTheme() *ui.Theme {
	if theme := ui.PageTheme(); theme != nil {
		return theme
	}
	light := ui.LightTheme()
	return &light
}

// applyStyle applies the masked fields to one element using the page's current
// theme, so semantic tokens follow light/dark and custom themes.
func applyStyle(box ui.Box, st styleValues) ui.Box {
	theme := currentTheme()
	if st.mask&styleMaskBackground != 0 {
		box = box.Background(resolveColor(st.background, theme))
	}
	if st.mask&styleMaskForeground != 0 {
		box = box.Color(resolveColor(st.foreground, theme))
	}
	if st.mask&(styleMaskBorderWidth|styleMaskBorderColor) != 0 {
		width := float32(0)
		if st.mask&styleMaskBorderWidth != 0 {
			width = st.borderWidth
		}
		color := theme.Border
		if st.mask&styleMaskBorderColor != 0 {
			color = resolveColor(st.borderColor, theme)
		}
		box = box.Border(width, color)
	}
	if st.mask&styleMaskRadius != 0 {
		box = box.Radius(st.radius)
	}
	return box
}
