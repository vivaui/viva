package platform

// DefaultClearColor is the opaque fill when an application leaves its color
// unset, including when the display cannot honor a transparency request.
func DefaultClearColor() Color {
	return Color{Red: 0.055, Green: 0.065, Blue: 0.09, Alpha: 1}
}

// WindowTransparency represents an opt-in clear and composition policy. A
// change is sampled only when opening or painting the window.
type WindowTransparency struct {
	wants  func() bool
	clear  Color
	active bool
}

func (config Config) DynamicTransparency() WindowTransparency {
	switch config.WindowMode {
	case WindowTitled, WindowCustomTitlebar:
		if config.WindowTransparency != nil {
			state := WindowTransparency{wants: config.WindowTransparency, clear: config.ClearColor}
			state.Update()
			return state
		}
	}
	return WindowTransparency{}
}

func (state WindowTransparency) Enabled() bool { return state.wants != nil }
func (state WindowTransparency) Active() bool  { return state.active }

// Opaque is the clear color while the window does not show the desktop through,
// including where the platform cannot composite it.
func (state WindowTransparency) Opaque() Color {
	color := state.clear
	color.Alpha = 1
	return color
}

func (state WindowTransparency) Clear() Color {
	if state.active {
		return Color{}
	}
	return state.Opaque()
}

func (state *WindowTransparency) Update() bool {
	if state.wants == nil {
		return false
	}
	active := state.wants()
	if state.active == active {
		return false
	}
	state.active = active
	return true
}
