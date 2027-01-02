// Package abi is the explicit whitelist of the experimental C ABI.
// It names every operation, opcode, argument struct and stable field that
// is part of viva.h, together with its layout, ownership rule and callback
// lifetime. The generator in capi/internal/capigen type-checks the Go binding
// targets and emits the header, the dispatch switch and the layout assertions
// from this list. Nothing is frozen by scanning exported Go methods.
package abi

// Target names the Go binding an operation adapts. Package is an import path;
// Symbol is a function, or a type when Method is set. Params and Results are
// canonical go/types strings for the signature the whitelist expects.
type Target struct {
	Package string
	Symbol  string
	Method  string
	Params  []string
	Results []string
}

// Field is one stable field of a C ABI struct. CDecl is the complete C
// declaration without the trailing semicolon; GoName/GoType describe the
// mirror in package capi. Size and Align are in bytes for the supported 64-bit
// desktop targets.
type Field struct {
	Name      string
	CDecl     string
	GoName    string
	GoType    string
	Size      uint32
	Align     uint32
	Ownership string
	Doc       string
}

// Struct is one C ABI struct and its Go mirror. Size is the expected total
// size; the generator rejects a whitelist whose fields do not lay out to it.
type Struct struct {
	Name      string
	GoName    string
	Ownership string
	Doc       string
	Fields    []Field
	Size      uint32
}

// Op is one operation of the single host call entry. Args and Out name the C
// argument/result types; Dispatch is the hand-written handler expression the
// generated switch calls. Ownership and Callback record the lifetime rules the
// header documents and the tests enforce.
type Op struct {
	Name      string
	Const     string
	Code      uint32
	Args      string
	Out       string
	Ownership string
	Callback  string
	Dispatch  string
	Doc       string
	Target    Target
	// Targets lists every Go binding a grouped operation adapts. When it is
	// set, Target is not used.
	Targets []Target
}

// Const is one named numeric constant the header exposes to C plugins. GoName,
// when set, is the matching constant emitted into the generated Go file.
type Const struct {
	Name   string
	GoName string
	Value  uint32
	Doc    string
}

// Spec is the complete whitelist.
type Spec struct {
	Ops     []Op
	Structs []Struct
	Consts  []Const
}

// Whitelist follows declaration order, not opcode order. Historical additions
// interleave domains (e.g. TreeState followed the input operations). Keep these
// fragments in place and append new domains as a single Spec.
var Whitelist = assemble(
	base,
	layout,
	style,
	images,
	colors,
	containers,
	keys,
	memoArgs,
	paintTypes,
	controls,
	deferred,
	plugin,
	animationFlags,
	controlState,
	overlays,
	shortcutsAndDrag,
	memo,
	draw,
	treeOps,
	paint,
	inputs,
	treeState,
	scroll,
	animation,
	customLayout,
	tableBegin,
	layoutChildren,
	table,
	markdownSpec,
	pointer,
	paintExt,
	textInput,
	textMeasure,
	keymap,
	paintGrid,
)

func assemble(modules ...Spec) Spec {
	var spec Spec
	for _, m := range modules {
		spec.Ops = append(spec.Ops, m.Ops...)
		spec.Structs = append(spec.Structs, m.Structs...)
		spec.Consts = append(spec.Consts, m.Consts...)
	}
	return spec
}
