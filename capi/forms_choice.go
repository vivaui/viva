//go:build darwin || linux || windows

package capi

import (
	"unsafe"

	"github.com/vivaui/viva/ui"
)

const maxChoiceOptions = 256

type choiceValues struct {
	key         uint32
	flags       uint32
	value       int32
	label       string
	placeholder string
	options     []string
	hasValue    bool
	owner       uint64
	generation  uint64
}

func readChoiceArgs(s *scope, ptr unsafe.Pointer) (choiceValues, int32) {
	var a choiceValues
	if ptr == nil {
		stats.rejectedInvalid.Add(1)
		return a, statusInvalidArg
	}
	size := *(*uint32)(ptr)
	if size < abiSizeVivaChoiceArgs || size > maxArgsSize {
		stats.rejectedInvalid.Add(1)
		return a, statusInvalidArg
	}
	a.key = *(*uint32)(unsafe.Add(ptr, abiOffsetVivaChoiceArgsKey))
	a.flags = *(*uint32)(unsafe.Add(ptr, abiOffsetVivaChoiceArgsFlags))
	a.value = *(*int32)(unsafe.Add(ptr, abiOffsetVivaChoiceArgsValue))
	if *(*uint32)(unsafe.Add(ptr, abiOffsetVivaChoiceArgsReserved)) != 0 {
		stats.rejectedInvalid.Add(1)
		return a, statusInvalidArg
	}
	if a.flags&^choiceArgsMaskAll != 0 {
		stats.rejectedInvalid.Add(1)
		return a, statusInvalidArg
	}
	a.owner = *(*uint64)(unsafe.Add(ptr, abiOffsetVivaChoiceArgsOwner))
	a.generation = *(*uint64)(unsafe.Add(ptr, abiOffsetVivaChoiceArgsGeneration))
	if a.owner != s.inst.owner || a.generation != s.lifecycle {
		stats.rejectedStale.Add(1)
		return a, statusStaleCtx
	}
	var code int32
	if labelPtr := *(*unsafe.Pointer)(unsafe.Add(ptr, abiOffsetVivaChoiceArgsLabel)); labelPtr != nil {
		if a.label, code = readStr(labelPtr, s); code != statusOK {
			return a, code
		}
	}
	if phPtr := *(*unsafe.Pointer)(unsafe.Add(ptr, abiOffsetVivaChoiceArgsPlaceholder)); phPtr != nil {
		if a.placeholder, code = readStr(phPtr, s); code != statusOK {
			return a, code
		}
	}
	count := *(*uint32)(unsafe.Add(ptr, abiOffsetVivaChoiceArgsCount))
	optionsPtr := *(*unsafe.Pointer)(unsafe.Add(ptr, abiOffsetVivaChoiceArgsOptions))
	if count > maxChoiceOptions {
		stats.rejectedLimit.Add(1)
		return a, statusLimit
	}
	if count > 0 && optionsPtr == nil {
		stats.rejectedInvalid.Add(1)
		return a, statusInvalidArg
	}
	if count > 0 {
		a.options = make([]string, int(count))
		for i := range a.options {
			span := (*strC)(unsafe.Add(optionsPtr, uintptr(i)*abiSizeVivaStr))
			if a.options[i], code = readStr(unsafe.Pointer(span), s); code != statusOK {
				return a, code
			}
		}
	}
	a.hasValue = a.flags&choiceSetValue != 0
	return a, statusOK
}

func validateChoiceOut(out unsafe.Pointer) int32 {
	if out == nil {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	size := *(*uint32)(out)
	if size < abiSizeVivaChoiceState || size > maxArgsSize {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	return statusOK
}

func writeChoiceState(out unsafe.Pointer, flags uint32, value int32) {
	*(*uint32)(unsafe.Add(out, abiOffsetVivaChoiceStateFlags)) = flags
	*(*int32)(unsafe.Add(out, abiOffsetVivaChoiceStateValue)) = value
	*(*uint32)(unsafe.Add(out, abiOffsetVivaChoiceStateReserved)) = 0
}

// syncBoolValue mirrors the program value handshake Go's *bool bindings use:
// a user edit the host has not seen yet wins over a stale program value.
func syncBoolValue(cell *formCell, a choiceValues) {
	if cell.flag != cell.flagSynced {
		cell.flagSynced = cell.flag
		return
	}
	if a.hasValue {
		desired := a.value != 0
		if cell.flag != desired {
			cell.flag = desired
			cell.flagSynced = desired
		}
	}
}

// syncChoiceValue does the same for the host-owned int used by RadioGroup,
// Select and Combobox.
func syncChoiceValue(cell *formCell, a choiceValues, desired int) {
	if cell.choice != cell.choiceSynced {
		cell.choiceSynced = cell.choice
		return
	}
	if a.hasValue && cell.choice != desired {
		cell.choice = desired
		cell.choiceSynced = desired
	}
}

func apiCheckbox(ctx uint64, argsPtr, out unsafe.Pointer, callerThread int64) int32 {
	return apiChoice(ctx, argsPtr, out, callerThread, formCheckbox)
}

func apiSwitch(ctx uint64, argsPtr, out unsafe.Pointer, callerThread int64) int32 {
	return apiChoice(ctx, argsPtr, out, callerThread, formSwitch)
}

func apiRadioGroup(ctx uint64, argsPtr, out unsafe.Pointer, callerThread int64) int32 {
	return apiChoice(ctx, argsPtr, out, callerThread, formRadioGroup)
}

func apiSelect(ctx uint64, argsPtr, out unsafe.Pointer, callerThread int64) int32 {
	return apiChoice(ctx, argsPtr, out, callerThread, formSelect)
}

func apiCombobox(ctx uint64, argsPtr, out unsafe.Pointer, callerThread int64) int32 {
	return apiChoice(ctx, argsPtr, out, callerThread, formCombobox)
}

func apiChoice(ctx uint64, argsPtr, out unsafe.Pointer, callerThread int64, kind uint8) int32 {
	s, code := lookupScope(ctx)
	if code != statusOK {
		stats.rejectedStale.Add(1)
		return code
	}
	if code = s.check(callerThread); code != statusOK {
		return code
	}
	// Element modifiers belong to this declaration, including rejected inputs.
	defer s.dropElementInputs()
	tip, hasTip := s.takeTooltip()
	draw, hasDraw := s.takeDraw()
	layout, hasLayout := s.takeLayout()
	style, hasStyle := s.takeStyle()
	if kind == formRadioGroup && hasTip {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	if code = s.beginElement(); code != statusOK {
		return code
	}
	if code = validateChoiceOut(out); code != statusOK {
		return code
	}
	a, code := readChoiceArgs(s, argsPtr)
	if code != statusOK {
		return code
	}
	if a.hasValue {
		switch kind {
		case formCheckbox, formSwitch:
			if a.value != 0 && a.value != 1 {
				stats.rejectedInvalid.Add(1)
				return statusInvalidArg
			}
		default:
			if a.value < -1 || int(a.value) >= len(a.options) {
				stats.rejectedInvalid.Add(1)
				return statusInvalidArg
			}
		}
	}
	if kind == formCombobox && a.label == "" {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}

	stateKey := s.formKey(a.key)
	cell := s.inst.formCellFor(stateKey, kind)
	switch kind {
	case formCheckbox, formSwitch:
		syncBoolValue(cell, a)
	case formRadioGroup:
		syncChoiceValue(cell, a, int(a.value))
	case formSelect, formCombobox:
		desired := 0
		if a.value >= 0 {
			desired = int(a.value) + 1
		}
		syncChoiceValue(cell, a, desired)
	}

	groupPath := stateKey
	s.setKey(a.key)

	var box ui.Box
	var flags uint32
	var value int32
	var focused, changed bool

	switch kind {
	case formCheckbox, formSwitch:
		if kind == formCheckbox {
			box = ui.Checkbox(&cell.flag, a.label)
		} else {
			box = ui.Switch(&cell.flag, a.label)
		}
		if a.flags&choiceDisabled != 0 {
			box = box.Disabled(true)
		}
		if a.flags&choiceInvalid != 0 {
			box = box.Invalid(true)
		}
		if hasLayout {
			box = applyLayout(box, layout)
		}
		if hasStyle {
			box = applyStyle(box, style)
		}
		if box, code = s.applyTooltip(box, tip, hasTip); code != statusOK {
			return code
		}
		box = s.applyDraw(box, draw, hasDraw)
		if box, code = s.applyFocus(box, a.key); code != statusOK {
			return code
		}
		focused = box.State().Focused
		changed = box.Changed()
		value = 0
		if cell.flag {
			value = 1
			flags |= choiceChecked
		}

	case formRadioGroup:
		labels := a.options
		group := ui.RadioGroup()
		if a.label != "" {
			group = group.Label(a.label)
		}
		if a.flags&choiceDisabled != 0 {
			group = group.Disabled(true)
		}
		if a.flags&choiceInvalid != 0 {
			group = group.Invalid(true)
		}
		if hasLayout {
			group = applyLayout(group, layout)
		}
		if hasStyle {
			group = applyStyle(group, style)
		}
		group = s.applyDraw(group, draw, hasDraw)
		var target ui.Box
		hasTarget := false
		innerChanged := false
		innerFocused := false
		group = group.Children(func() {
			for i := range labels {
				s.setIdentityKey(groupPath + "/r:" + itoa(i))
				radio := ui.Radio(&cell.choice, i, labels[i])
				if radio.State().Focused {
					innerFocused = true
				}
				if radio.Changed() {
					innerChanged = true
				}
				if i == cell.choice || (cell.choice < 0 && i == 0) {
					target, hasTarget = radio, true
				}
			}
		})
		if !hasTarget {
			target = group
		}
		if target, code = s.applyFocus(target, a.key); code != statusOK {
			return code
		}
		focused = group.State().Focused || innerFocused
		changed = group.Changed() || innerChanged
		value = int32(cell.choice)

	case formSelect, formCombobox:
		labels := a.options
		choices := make([]int, len(labels))
		for i := range choices {
			choices[i] = i + 1
		}
		nameOf := func(code int) string {
			if code < 1 || code > len(labels) {
				return ""
			}
			return labels[code-1]
		}
		if kind == formSelect {
			box = ui.Select(&cell.choice, choices, nameOf)
			if a.label != "" {
				box = box.Label(a.label)
			}
		} else {
			box = ui.Combobox(&cell.choice, choices, nameOf, a.label)
			if a.flags&choiceClearable != 0 {
				box = box.Clearable()
			}
		}
		if a.placeholder != "" {
			box = box.Placeholder(a.placeholder)
		}
		if a.flags&choiceDisabled != 0 {
			box = box.Disabled(true)
		}
		if a.flags&choiceInvalid != 0 {
			box = box.Invalid(true)
		}
		if hasLayout {
			box = applyLayout(box, layout)
		}
		if hasStyle {
			box = applyStyle(box, style)
		}
		if box, code = s.applyTooltip(box, tip, hasTip); code != statusOK {
			return code
		}
		box = s.applyDraw(box, draw, hasDraw)
		if box, code = s.applyFocus(box, a.key); code != statusOK {
			return code
		}
		focused = box.State().Focused
		changed = box.Changed()
		if cell.choice > 0 {
			value = int32(cell.choice - 1)
		} else {
			value = -1
		}
	}

	if focused {
		flags |= choiceFocused
	}
	if changed {
		flags |= choiceChanged
	}
	writeChoiceState(out, flags, value)
	return statusOK
}

func itoa(value int) string {
	if value == 0 {
		return "0"
	}
	var buf [20]byte
	pos := len(buf)
	neg := value < 0
	if neg {
		value = -value
	}
	for value > 0 {
		pos--
		buf[pos] = byte('0' + value%10)
		value /= 10
	}
	if neg {
		pos--
		buf[pos] = '-'
	}
	return string(buf[pos:])
}
