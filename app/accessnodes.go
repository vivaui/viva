package app

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/internal/semantic"
)

// AccessNode is what assistive technology sees of one control in a frame: the
// same information the platform adapters send to the system, without the
// platform. Driver.Accessibility returns the last frame's tree.
type AccessNode struct {
	// ID names the control, as the hit it was made from does.
	ID gfx.ID
	// Role is the control's role; zero when it is a text without one.
	Role gfx.Role
	// Bounds is where the control was drawn, in logical pixels.
	Bounds gfx.Rect

	// Label is the accessible name, Value the control's value and Hint the
	// short instruction usually read after the name.
	Label string
	Value string
	Hint  string
	// Description is a longer explanation than Hint.
	Description string

	Focused   bool
	Disabled  bool
	Checked   bool
	Mixed     bool
	Selected  bool
	Expanded  bool
	Multiline bool
	ReadOnly  bool
	// Invalid marks a control whose value failed validation.
	Invalid   bool
	Secure    bool
	Focusable bool
	// Expandable marks a control that opens and closes something, whatever its
	// state now.
	Expandable bool
	// MultiSelectable marks a list whose items can be chosen several at once.
	MultiSelectable bool
	// Sort is how a column header orders the rows of its table.
	Sort gfx.SortDirection

	// Level is a heading's level or a tree item's depth; zero when not stated.
	Level uint8
	// PosInSet and SetSize place the node among its siblings, counting from 1.
	PosInSet, SetSize int32
	// Live marks a region that announces changes to its content.
	Live gfx.LiveRegion
	// Range is a slider's or progress bar's number.
	Range gfx.ValueRange
	// Selection is the selected span of a focused text field's Value.
	Selection AccessSelection
}

// AccessSelection is a span of a text node's Value in Unicode code points:
// Start and End are the anchor and the caret, so End < Start for a selection
// made backwards. Valid is false when the node has no caret.
type AccessSelection struct {
	Start, End int32
	Valid      bool
}

// Accessibility returns the accessibility tree of the last painted frame, in
// reading order. It is safe to call from the goroutine that drives the Driver
// (the main thread in a test), as Snapshot is.
func (driver *Driver) Accessibility() []AccessNode {
	if driver == nil || driver.painter == nil {
		return nil
	}
	nodes := driver.painter.accessibility
	if len(nodes) == 0 {
		return nil
	}
	out := make([]AccessNode, len(nodes))
	for index, node := range nodes {
		out[index] = AccessNode{
			ID: node.ID, Role: accessRole(semantic.Role(node.Role)),
			Bounds: gfx.Rect{X: node.X, Y: node.Y, Width: node.Width, Height: node.Height},
			Label:  node.Label, Value: node.Value, Hint: node.Hint, Description: node.Description,
			Focused: node.Focused, Disabled: node.Disabled, Checked: node.Checked, Mixed: node.Mixed,
			Selected: node.Selected, Expanded: node.Expanded, Multiline: node.Multiline,
			ReadOnly: node.ReadOnly, Invalid: node.Invalid, Secure: node.Secure, Focusable: node.Focusable,
			Expandable: node.Expandable, Level: node.Level, PosInSet: node.PosInSet, SetSize: node.SetSize,
			Live: node.Live, Range: node.Range, Sort: node.Sort, MultiSelectable: node.MultiSelectable,
			Selection: AccessSelection{Start: node.Selection.Start, End: node.Selection.End, Valid: node.Selection.Valid},
		}
	}
	return out
}

// AccessAction is something assistive technology asks a node to do: the
// actions every platform adapter (UI Automation patterns, AT-SPI actions and
// values, NSAccessibility actions) turns its own requests into.
type AccessAction uint8

const (
	// AccessPress is the node's default action: click a button or a link,
	// toggle a checkbox or a switch, choose a radio, a tab, an option or a menu
	// item, open or close a disclosure; on a text field it places the caret.
	AccessPress AccessAction = iota + 1
	// AccessFocus gives the node the keyboard.
	AccessFocus
	// AccessIncrement and AccessDecrement move a slider by one step.
	AccessIncrement
	AccessDecrement
	// AccessSetNumber moves a slider to AccessRequest.Number.
	AccessSetNumber
	// AccessSetText replaces the text of a text field with AccessRequest.Text.
	AccessSetText
	// AccessSetSelection selects the span AccessRequest.Start..End (code
	// points) of a text field's text, a caret when they are equal.
	AccessSetSelection
)

// AccessRequest is one request from assistive technology to the node Node
// names (AccessNode.ID).
type AccessRequest struct {
	Node   gfx.ID
	Action AccessAction
	// Number is the value of AccessSetNumber.
	Number float64
	// Text is the value of AccessSetText.
	Text string
	// Start and End are the span of AccessSetSelection, in code points.
	Start, End int32
}

// platformAction is the request's action as the platform adapters deliver it.
func (action AccessAction) platformAction() (platform.AccessibilityAction, bool) {
	switch action {
	case AccessPress:
		return platform.AccessibilityPress, true
	case AccessFocus:
		return platform.AccessibilityFocus, true
	case AccessIncrement:
		return platform.AccessibilityIncrement, true
	case AccessDecrement:
		return platform.AccessibilityDecrement, true
	case AccessSetNumber:
		return platform.AccessibilitySetNumber, true
	case AccessSetText:
		return platform.AccessibilitySetText, true
	case AccessSetSelection:
		return platform.AccessibilitySetSelection, true
	}
	return 0, false
}

// accessAction is platformAction's inverse.
func accessAction(action platform.AccessibilityAction) (AccessAction, bool) {
	for known := AccessPress; known <= AccessSetSelection; known++ {
		if at, _ := known.platformAction(); at == action {
			return known, true
		}
	}
	return 0, false
}

// PerformAccess carries out request as a screen reader or another assistive
// technology would: it is handed to the same handler a window's platform
// adapter calls, so a modal that hides the node, a disabled control, a
// read-only or secure field and a role that does not take the action refuse it
// as they do on every platform. handled is false when the node is gone or
// refused; err is a failure of the repaint it caused. Background work posted
// before it is applied first, as for any other input.
func (driver *Driver) PerformAccess(request AccessRequest) (handled bool, err error) {
	if err := driver.Pump(); err != nil {
		return false, err
	}
	action, ok := request.Action.platformAction()
	if !ok {
		return false, nil
	}
	handler := driver.painter.accessibilityHandler(&driver.config)
	if handler == nil {
		return false, nil
	}
	// A window hands each repaint to the screen; the driver keeps only the
	// painter's state, as it does for a key or a click.
	return handler(platform.AccessibilityRequest{
		Node: request.Node, Action: action, Number: request.Number,
		Text: request.Text, Start: request.Start, End: request.End,
	}, func(platform.Frame) error { return nil })
}

// accessRole maps the semantic role the platform adapters receive back to the
// gfx.Role the application declared. Roles that have no gfx counterpart (a
// text, an image, the application itself) are zero.
func accessRole(role semantic.Role) gfx.Role {
	switch role {
	case semantic.RoleButton:
		return gfx.RoleButton
	case semantic.RoleLink:
		return gfx.RoleLink
	case semantic.RoleCheckbox:
		return gfx.RoleCheckbox
	case semantic.RoleRadio:
		return gfx.RoleRadio
	case semantic.RoleTab:
		return gfx.RoleTab
	case semantic.RoleMenuItem:
		return gfx.RoleMenuItem
	case semantic.RoleCombobox:
		return gfx.RoleCombobox
	case semantic.RoleSwitch:
		return gfx.RoleSwitch
	case semantic.RoleTextField:
		return gfx.RoleTextField
	case semantic.RoleSlider:
		return gfx.RoleSlider
	case semantic.RoleGroup:
		return gfx.RoleGroup
	case semantic.RoleMenu:
		return gfx.RoleMenu
	case semantic.RoleMenubar:
		return gfx.RoleMenubar
	case semantic.RoleListBox:
		return gfx.RoleListBox
	case semantic.RoleOption:
		return gfx.RoleOption
	case semantic.RoleGrid:
		return gfx.RoleGrid
	case semantic.RoleGridCell:
		return gfx.RoleGridCell
	case semantic.RoleHeading:
		return gfx.RoleHeading
	case semantic.RoleStatus:
		return gfx.RoleStatus
	case semantic.RoleSeparator:
		return gfx.RoleSeparator
	case semantic.RoleProgress:
		return gfx.RoleProgressBar
	case semantic.RoleColumnHeader:
		return gfx.RoleColumnHeader
	}
	return 0
}
