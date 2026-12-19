//go:build darwin || linux || windows

package capi

import (
	"unicode/utf8"
	"unsafe"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
)

// formCell is the host-owned state of one form control declared by a plugin.
// Viva binds its controls to Go values by address, so the host keeps a stable
// cell per (slot, control path) and copies the plugin's borrowed strings in.
type formCell struct {
	kind uint8

	// Text input cells.
	textField  ui.Field
	textEditor *text.Editor
	textSynced string

	// Choice cells.
	flag         bool
	flagSynced   bool
	choice       int
	choiceSynced int
}

const (
	formTextField uint8 = iota + 1
	formTextArea
	formCheckbox
	formSwitch
	formRadioGroup
	formSelect
	formCombobox
)

func newFormCell(kind uint8) *formCell {
	cell := &formCell{kind: kind}
	switch kind {
	case formTextField, formTextArea:
		editor := text.NewEditor("")
		cell.textEditor = editor
		cell.textField.Bind(editor)
		cell.textField.SetText("")
	case formRadioGroup:
		cell.choice, cell.choiceSynced = -1, -1
	}
	return cell
}

// formCellFor returns the cell for one control path, replacing it when the
// path is now used by another kind of control.
func (i *Instance) formCellFor(key string, kind uint8) *formCell {
	i.formMu.Lock()
	defer i.formMu.Unlock()
	if i.forms == nil {
		i.forms = make(map[string]*formCell)
	}
	cell := i.forms[key]
	if cell == nil || cell.kind != kind {
		cell = newFormCell(kind)
		i.forms[key] = cell
	}
	return cell
}

func (i *Instance) resetForms() {
	i.formMu.Lock()
	i.forms = nil
	i.formMu.Unlock()
}

// editNode is one text field's submit or cancel edit callback.
type editNode struct {
	key        uint32
	callback   uintptr
	user       uintptr
	owner      uint64
	generation uint64
}

// invokeEdit calls an edit callback with a pinned snapshot of the current
// field text. The event struct and value bytes stay fixed only for the
// callback and are released on every return path; stale generations and
// unloaded plugins are never called.
func (i *Instance) invokeEdit(node editNode, action uint32, value string) {
	if node.callback == 0 {
		return
	}
	if !i.isActive() || i.lifecycleGen.Load() != node.generation || i.owner != node.owner {
		return
	}
	if !i.enter() {
		return
	}
	defer i.leave()
	if !i.isActive() || i.lifecycleGen.Load() != node.generation || i.owner != node.owner {
		return
	}
	pinned := newPinnedEditEvent(node.key, action, value)
	defer pinned.release()
	stats.editCallbacks.Add(1)
	callEdit(node.callback, node.owner, node.generation, pinned.ev, node.user)
}

type textInputValues struct {
	key         uint32
	flags       uint32
	label       string
	placeholder string
	value       string
	hasValue    bool
	selStart    uint32
	selEnd      uint32
	onSubmit    uintptr
	submitUser  uintptr
	onCancel    uintptr
	cancelUser  uintptr
	owner       uint64
	generation  uint64
}

func readTextInputArgs(s *scope, ptr unsafe.Pointer, callbacks bool) (textInputValues, int32) {
	var a textInputValues
	if ptr == nil {
		stats.rejectedInvalid.Add(1)
		return a, statusInvalidArg
	}
	size := *(*uint32)(ptr)
	if size < abiSizeVivaTextInputArgs || size > maxArgsSize {
		stats.rejectedInvalid.Add(1)
		return a, statusInvalidArg
	}
	a.key = *(*uint32)(unsafe.Add(ptr, abiOffsetVivaTextInputArgsKey))
	a.flags = *(*uint32)(unsafe.Add(ptr, abiOffsetVivaTextInputArgsFlags))
	a.selStart = *(*uint32)(unsafe.Add(ptr, abiOffsetVivaTextInputArgsSelectionStart))
	a.selEnd = *(*uint32)(unsafe.Add(ptr, abiOffsetVivaTextInputArgsSelectionEnd))
	if *(*uint32)(unsafe.Add(ptr, abiOffsetVivaTextInputArgsReserved)) != 0 {
		stats.rejectedInvalid.Add(1)
		return a, statusInvalidArg
	}
	if a.flags&^inputArgsMaskAll != 0 {
		stats.rejectedInvalid.Add(1)
		return a, statusInvalidArg
	}
	a.owner = *(*uint64)(unsafe.Add(ptr, abiOffsetVivaTextInputArgsOwner))
	a.generation = *(*uint64)(unsafe.Add(ptr, abiOffsetVivaTextInputArgsGeneration))
	if a.owner != s.inst.owner || a.generation != s.lifecycle {
		stats.rejectedStale.Add(1)
		return a, statusStaleCtx
	}
	var code int32
	if labelPtr := *(*unsafe.Pointer)(unsafe.Add(ptr, abiOffsetVivaTextInputArgsLabel)); labelPtr != nil {
		if a.label, code = readStr(labelPtr, s); code != statusOK {
			return a, code
		}
	}
	if phPtr := *(*unsafe.Pointer)(unsafe.Add(ptr, abiOffsetVivaTextInputArgsPlaceholder)); phPtr != nil {
		if a.placeholder, code = readStr(phPtr, s); code != statusOK {
			return a, code
		}
	}
	if valuePtr := *(*unsafe.Pointer)(unsafe.Add(ptr, abiOffsetVivaTextInputArgsValue)); valuePtr != nil {
		if a.value, code = readStr(valuePtr, s); code != statusOK {
			return a, code
		}
		a.hasValue = true
	}
	a.onSubmit = *(*uintptr)(unsafe.Add(ptr, abiOffsetVivaTextInputArgsOnSubmit))
	a.submitUser = *(*uintptr)(unsafe.Add(ptr, abiOffsetVivaTextInputArgsSubmitUser))
	a.onCancel = *(*uintptr)(unsafe.Add(ptr, abiOffsetVivaTextInputArgsOnCancel))
	a.cancelUser = *(*uintptr)(unsafe.Add(ptr, abiOffsetVivaTextInputArgsCancelUser))
	if !callbacks && (a.onSubmit != 0 || a.onCancel != 0) {
		stats.rejectedInvalid.Add(1)
		return a, statusInvalidArg
	}
	return a, statusOK
}

func validateInputOut(out unsafe.Pointer) int32 {
	if out == nil {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	size := *(*uint32)(out)
	if size < abiSizeVivaInputState || size > maxArgsSize {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	return statusOK
}

func writeInputStateText(out unsafe.Pointer, value *borrowedSnapshot) {
	dataOff := abiOffsetVivaInputStateValue + abiOffsetVivaStrData
	lenOff := abiOffsetVivaInputStateValue + abiOffsetVivaStrLen
	reservedOff := abiOffsetVivaInputStateValue + abiOffsetVivaStrReserved
	*(*uintptr)(unsafe.Add(out, dataOff)) = 0
	*(*uint32)(unsafe.Add(out, lenOff)) = 0
	*(*uint32)(unsafe.Add(out, reservedOff)) = 0
	if value != nil && value.length() > 0 {
		*(*uintptr)(unsafe.Add(out, dataOff)) = value.ptr()
		*(*uint32)(unsafe.Add(out, lenOff)) = value.length()
	}
}

// applyInputValue syncs the plugin's program value and optional selection into
// the host-owned field before declaring it.
func applyInputValue(cell *formCell, a textInputValues) int32 {
	typed := cell.textField.Text()
	switch {
	case typed != cell.textSynced:
		// The user edited the field since the host last saw it; the user's
		// text wins over a program value the plugin has not refreshed yet.
		cell.textSynced = typed
	case a.hasValue && a.value != cell.textSynced:
		cell.textField.SetText(a.value)
		cell.textSynced = a.value
	}
	if a.flags&inputSetSelection != 0 {
		current := cell.textField.Text()
		start, end := int(a.selStart), int(a.selEnd)
		boundary := func(off int) bool {
			return off == 0 || off == len(current) || (off < len(current) && utf8.RuneStart(current[off]))
		}
		if start > end || end > len(current) || !boundary(start) || !boundary(end) {
			stats.rejectedInvalid.Add(1)
			return statusInvalidArg
		}
		cell.textEditor.SetSelection(text.Range{
			Start: cell.textEditor.RuneIndex(start),
			End:   cell.textEditor.RuneIndex(end),
		})
	}
	return statusOK
}

func apiTextField(ctx uint64, argsPtr, out unsafe.Pointer, callerThread int64) int32 {
	return apiTextInput(ctx, argsPtr, out, callerThread, false)
}

func apiTextArea(ctx uint64, argsPtr, out unsafe.Pointer, callerThread int64) int32 {
	return apiTextInput(ctx, argsPtr, out, callerThread, true)
}

func apiTextInput(ctx uint64, argsPtr, out unsafe.Pointer, callerThread int64, multiline bool) int32 {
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
	if code = s.beginElement(); code != statusOK {
		return code
	}
	if code = validateInputOut(out); code != statusOK {
		return code
	}
	a, code := readTextInputArgs(s, argsPtr, !multiline)
	if code != statusOK {
		return code
	}
	kind := formTextField
	if multiline {
		kind = formTextArea
	}
	stateKey := s.formKey(a.key)
	cell := s.inst.formCellFor(stateKey, kind)
	if code = applyInputValue(cell, a); code != statusOK {
		return code
	}
	// Check the output budget before declaring the widget, so a value too large
	// for a pinned snapshot fails without leaving a half-declared control.
	value := cell.textEditor.String()
	if code = s.borrows.check(len(value)); code != statusOK {
		return code
	}
	s.setKey(a.key)
	var box ui.Box
	if multiline {
		box = ui.TextArea(&cell.textField, a.label, a.placeholder)
		stats.textArea.Add(1)
	} else {
		box = ui.TextField(&cell.textField, a.label, a.placeholder)
		stats.textField.Add(1)
		if a.onSubmit != 0 || a.onCancel != 0 {
			inst := s.inst
			submit := editNode{key: a.key, callback: a.onSubmit, user: a.submitUser, owner: a.owner, generation: a.generation}
			cancel := editNode{key: a.key, callback: a.onCancel, user: a.cancelUser, owner: a.owner, generation: a.generation}
			box = box.OnKey(func(event gfx.KeyEvent) gfx.EventResult {
				if event.Release || event.Text != "" || event.Modifiers != 0 {
					return gfx.EventResult{}
				}
				switch event.Key {
				case gfx.KeyEnter:
					if submit.callback != 0 {
						inst.invokeEdit(submit, editSubmit, cell.textField.Text())
					}
					return gfx.EventResult{}
				case gfx.KeyEscape:
					if cancel.callback != 0 {
						inst.invokeEdit(cancel, editCancel, cell.textField.Text())
						return gfx.EventResult{Handled: true, Repaint: true}
					}
				}
				return gfx.EventResult{}
			})
		}
	}
	if a.flags&inputDisabled != 0 {
		box = box.Disabled(true)
	}
	if a.flags&inputReadOnly != 0 {
		box = box.ReadOnly(true)
	}
	if a.flags&inputSecure != 0 {
		box = box.Secure()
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

	var flags uint32
	state := box.State()
	if state.Focused {
		flags |= inputFocused
	}
	if box.Changed() {
		flags |= inputChanged
	}
	if !multiline && box.Submitted() {
		flags |= inputSubmitted
	}
	editor := cell.textEditor
	selection := editor.Selection()
	compositionStart, compositionEnd := uint32(0), uint32(0)
	if marked, composing := editor.Composition(); composing {
		flags |= inputComposing
		compositionStart = uint32(editor.ByteOffset(marked.Start))
		compositionEnd = uint32(editor.ByteOffset(marked.End))
	}
	*(*uint32)(unsafe.Add(out, abiOffsetVivaInputStateFlags)) = flags
	*(*uint32)(unsafe.Add(out, abiOffsetVivaInputStateSelectionStart)) = uint32(editor.ByteOffset(selection.Start))
	*(*uint32)(unsafe.Add(out, abiOffsetVivaInputStateSelectionEnd)) = uint32(editor.ByteOffset(selection.End))
	*(*uint32)(unsafe.Add(out, abiOffsetVivaInputStateCaret)) = uint32(editor.ByteOffset(editor.Caret()))
	*(*uint32)(unsafe.Add(out, abiOffsetVivaInputStateCompositionStart)) = compositionStart
	*(*uint32)(unsafe.Add(out, abiOffsetVivaInputStateCompositionEnd)) = compositionEnd
	*(*uint32)(unsafe.Add(out, abiOffsetVivaInputStateReserved)) = 0
	valueSnapshot, code := s.borrows.snapshot(value)
	if code != statusOK {
		return code
	}
	writeInputStateText(out, valueSnapshot)
	return statusOK
}
