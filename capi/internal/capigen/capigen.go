// Package capigen renders the generated C ABI files from the explicit
// whitelist in capi/internal/abi. It type-checks every Go binding target with
// go/types before emitting anything; no exported Go method is frozen just
// because it exists.
package capigen

import (
	"bytes"
	"fmt"
	"go/format"
	"go/importer"
	"go/token"
	"go/types"
	"sort"
	"strings"

	"github.com/vivaui/viva/capi/internal/abi"
)

const (
	HeaderPath   = "capi/viva.h"
	DispatchPath = "capi/dispatch_generated.go"
	ABIPath      = "capi/abi_generated.go"
)

type layoutField struct {
	abi.Field
	Offset uint32
}

type layoutStruct struct {
	abi.Struct
	Fields []layoutField
	Align  uint32
}

func alignUp(n, align uint32) uint32 {
	if align <= 1 {
		return n
	}
	return (n + align - 1) &^ (align - 1)
}

// layout computes every field offset and checks that the whitelist's declared
// struct size is what its fields actually lay out to.
func layout(spec abi.Spec) ([]layoutStruct, error) {
	out := make([]layoutStruct, 0, len(spec.Structs))
	seen := map[string]bool{}
	for _, s := range spec.Structs {
		if s.Name == "" || s.GoName == "" {
			return nil, fmt.Errorf("struct has empty name or Go mirror: %+v", s)
		}
		if seen[s.Name] {
			return nil, fmt.Errorf("duplicate struct %s", s.Name)
		}
		seen[s.Name] = true
		if len(s.Fields) == 0 {
			return nil, fmt.Errorf("struct %s has no fields", s.Name)
		}
		if s.Ownership == "" {
			return nil, fmt.Errorf("struct %s has no ownership rule", s.Name)
		}
		if err := checkCommentText("struct "+s.Name, s.Doc, s.Ownership); err != nil {
			return nil, err
		}
		fieldNames := map[string]bool{}
		goNames := map[string]bool{}
		var offset, maxAlign uint32
		ls := layoutStruct{Struct: s}
		for _, f := range s.Fields {
			if f.Name == "" || f.GoName == "" || f.CDecl == "" || f.GoType == "" {
				return nil, fmt.Errorf("struct %s has an incomplete field %+v", s.Name, f)
			}
			if fieldNames[f.Name] || goNames[f.GoName] {
				return nil, fmt.Errorf("struct %s repeats field %s/%s", s.Name, f.Name, f.GoName)
			}
			fieldNames[f.Name], goNames[f.GoName] = true, true
			if f.Size == 0 || f.Align == 0 || f.Align&(f.Align-1) != 0 {
				return nil, fmt.Errorf("struct %s field %s has invalid size/align %d/%d", s.Name, f.Name, f.Size, f.Align)
			}
			if f.Ownership == "" {
				return nil, fmt.Errorf("struct %s field %s has no ownership rule", s.Name, f.Name)
			}
			if err := checkCommentText("struct "+s.Name+"."+f.Name, f.Doc, f.Ownership); err != nil {
				return nil, err
			}
			offset = alignUp(offset, f.Align)
			ls.Fields = append(ls.Fields, layoutField{Field: f, Offset: offset})
			offset += f.Size
			if f.Align > maxAlign {
				maxAlign = f.Align
			}
		}
		ls.Align = maxAlign
		size := alignUp(offset, maxAlign)
		if s.Size != size {
			return nil, fmt.Errorf("struct %s lays out to %d bytes, whitelist says %d", s.Name, size, s.Size)
		}
		out = append(out, ls)
	}
	return out, nil
}

// Validate checks the whitelist itself: unique names and opcodes, complete
// ownership and callback rules, known argument structs and a consistent layout.
func Validate(spec abi.Spec) error {
	if len(spec.Ops) == 0 {
		return fmt.Errorf("whitelist has no operations")
	}
	structs, err := layout(spec)
	if err != nil {
		return err
	}
	structNames := map[string]bool{}
	for _, s := range structs {
		structNames[s.Name] = true
	}
	opNames := map[string]bool{}
	constNames := map[string]bool{}
	opCodes := map[uint32]bool{}
	for _, op := range spec.Ops {
		if op.Name == "" || op.Const == "" || op.Code == 0 {
			return fmt.Errorf("operation has incomplete name/const/code: %+v", op)
		}
		if opNames[op.Name] || constNames[op.Const] || opCodes[op.Code] {
			return fmt.Errorf("operation %s repeats a name, const or opcode", op.Name)
		}
		opNames[op.Name], constNames[op.Const], opCodes[op.Code] = true, true, true
		if op.Args == "" || !structNames[op.Args] {
			return fmt.Errorf("operation %s names unknown argument struct %q", op.Name, op.Args)
		}
		switch op.Out {
		case "", "float *", "uint32_t *", "uint64_t *":
		default:
			name, pointer := strings.CutSuffix(op.Out, " *")
			if !pointer || !structNames[name] {
				return fmt.Errorf("operation %s names invalid output %q", op.Name, op.Out)
			}
		}
		if op.Ownership == "" || op.Callback == "" || op.Dispatch == "" {
			return fmt.Errorf("operation %s has an incomplete ownership/callback/dispatch rule", op.Name)
		}
		if err := checkCommentText("operation "+op.Name, op.Doc, op.Ownership, op.Callback); err != nil {
			return err
		}
		targets := op.Targets
		if len(targets) == 0 {
			targets = []abi.Target{op.Target}
		}
		for _, target := range targets {
			if target.Package == "" || target.Symbol == "" {
				return fmt.Errorf("operation %s has no Go binding target", op.Name)
			}
			if target.Method != "" && target.Symbol == "" {
				return fmt.Errorf("operation %s method target has no type symbol", op.Name)
			}
		}
	}
	goConstNames := map[string]bool{}
	for _, c := range spec.Consts {
		if c.Name == "" {
			return fmt.Errorf("constant has an empty name: %+v", c)
		}
		if constNames[c.Name] || (c.GoName != "" && goConstNames[c.GoName]) {
			return fmt.Errorf("constant %s repeats a name", c.Name)
		}
		constNames[c.Name] = true
		if c.GoName != "" {
			goConstNames[c.GoName] = true
		}
		if err := checkCommentText("constant "+c.Name, c.Doc); err != nil {
			return err
		}
	}
	if _, err := renderDeclarationHelpers(structs); err != nil {
		return err
	}
	return nil
}

func checkCommentText(where string, texts ...string) error {
	for _, t := range texts {
		if strings.Contains(t, "*/") {
			return fmt.Errorf("%s contains C comment terminator */", where)
		}
	}
	return nil
}

// CheckTargets resolves every binding target with go/types and compares its
// signature with the whitelist. The importer reads the module's Go sources, so
// it checks the real ui and capi packages without building binaries.
func CheckTargets(spec abi.Spec) error {
	fset := token.NewFileSet()
	imp := importer.ForCompiler(fset, "source", nil)
	pkgs := map[string]*types.Package{}
	importPkg := func(path string) (*types.Package, error) {
		if pkg, ok := pkgs[path]; ok {
			return pkg, nil
		}
		pkg, err := imp.Import(path)
		if err != nil {
			return nil, fmt.Errorf("import %s: %w", path, err)
		}
		pkgs[path] = pkg
		return pkg, nil
	}
	for _, op := range spec.Ops {
		targets := op.Targets
		if len(targets) == 0 {
			targets = []abi.Target{op.Target}
		}
		for _, target := range targets {
			if err := checkTarget(importPkg, op.Name, target); err != nil {
				return err
			}
		}
		if err := checkDispatch(importPkg, op); err != nil {
			return err
		}
	}
	return nil
}

func checkDispatch(importPkg func(string) (*types.Package, error), op abi.Op) error {
	fnName, argList, ok := strings.Cut(op.Dispatch, "(")
	fnName = strings.TrimSpace(fnName)
	if !ok || fnName == "" || !strings.HasSuffix(argList, ")") {
		return fmt.Errorf("operation %s: dispatch %q is not a function call", op.Name, op.Dispatch)
	}
	argsBody := strings.TrimSpace(strings.TrimSuffix(argList, ")"))
	wantArgs := 0
	if argsBody != "" {
		wantArgs = strings.Count(argsBody, ",") + 1
	}
	pkg, err := importPkg("github.com/vivaui/viva/capi")
	if err != nil {
		return fmt.Errorf("operation %s dispatch: %w", op.Name, err)
	}
	obj := pkg.Scope().Lookup(fnName)
	if obj == nil {
		return fmt.Errorf("operation %s: dispatch handler capi.%s not found", op.Name, fnName)
	}
	fn, ok := obj.(*types.Func)
	if !ok {
		return fmt.Errorf("operation %s: dispatch handler capi.%s is %s, not a function", op.Name, fnName, obj.Type())
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok {
		return fmt.Errorf("operation %s: dispatch handler capi.%s is not callable", op.Name, fnName)
	}
	if sig.Params().Len() != wantArgs {
		return fmt.Errorf("operation %s: dispatch handler capi.%s takes %d args, dispatch passes %d", op.Name, fnName, sig.Params().Len(), wantArgs)
	}
	if sig.Results().Len() != 1 || types.TypeString(sig.Results().At(0).Type(), nil) != "int32" {
		return fmt.Errorf("operation %s: dispatch handler capi.%s must return int32", op.Name, fnName)
	}
	return nil
}

func checkTarget(importPkg func(string) (*types.Package, error), op string, target abi.Target) error {
	pkg, err := importPkg(target.Package)
	if err != nil {
		return fmt.Errorf("operation %s: %w", op, err)
	}
	var sig *types.Signature
	if target.Method == "" {
		obj := pkg.Scope().Lookup(target.Symbol)
		if obj == nil {
			return fmt.Errorf("operation %s: %s has no symbol %s", op, target.Package, target.Symbol)
		}
		fn, ok := obj.(*types.Func)
		if !ok {
			return fmt.Errorf("operation %s: %s.%s is %s, not a function", op, target.Package, target.Symbol, obj.Type())
		}
		sig, ok = fn.Type().(*types.Signature)
		if !ok {
			return fmt.Errorf("operation %s: %s.%s is not callable", op, target.Package, target.Symbol)
		}
	} else {
		obj := pkg.Scope().Lookup(target.Symbol)
		if obj == nil {
			return fmt.Errorf("operation %s: %s has no type %s", op, target.Package, target.Symbol)
		}
		named, ok := types.Unalias(obj.Type()).(*types.Named)
		if !ok {
			return fmt.Errorf("operation %s: %s.%s is %s, not a named type", op, target.Package, target.Symbol, obj.Type())
		}
		sel := types.NewMethodSet(types.NewPointer(named)).Lookup(pkg, target.Method)
		if sel == nil {
			return fmt.Errorf("operation %s: %s.%s has no method %s", op, target.Package, target.Symbol, target.Method)
		}
		fn, ok := sel.Obj().(*types.Func)
		if !ok {
			return fmt.Errorf("operation %s: %s.%s.%s is not a method", op, target.Package, target.Symbol, target.Method)
		}
		sig, ok = fn.Type().(*types.Signature)
		if !ok {
			return fmt.Errorf("operation %s: %s.%s.%s is not callable", op, target.Package, target.Symbol, target.Method)
		}
	}
	if sig.Variadic() {
		return fmt.Errorf("operation %s: target %s.%s is variadic", op, target.Package, target.Symbol)
	}
	return checkSignature(op, sig, target)
}

func checkSignature(op string, sig *types.Signature, target abi.Target) error {
	gotParams := make([]string, sig.Params().Len())
	for i := range gotParams {
		gotParams[i] = types.TypeString(sig.Params().At(i).Type(), nil)
	}
	gotResults := make([]string, sig.Results().Len())
	for i := range gotResults {
		gotResults[i] = types.TypeString(sig.Results().At(i).Type(), nil)
	}
	if !equalStrings(gotParams, target.Params) {
		return fmt.Errorf("operation %s: target %s.%s params %v, whitelist expects %v", op, target.Package, target.Symbol, gotParams, target.Params)
	}
	if !equalStrings(gotResults, target.Results) {
		return fmt.Errorf("operation %s: target %s.%s results %v, whitelist expects %v", op, target.Package, target.Symbol, gotResults, target.Results)
	}
	return nil
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// Generate validates the whitelist, type-checks its binding targets and
// renders every generated file. The returned keys are relative to the
// repository root.
func Generate(spec abi.Spec) (map[string][]byte, error) {
	if err := Validate(spec); err != nil {
		return nil, err
	}
	if err := CheckTargets(spec); err != nil {
		return nil, err
	}
	return Render(spec)
}

// Render produces the generated files without touching disk or the type
// checker. It is deterministic: two calls on the same whitelist are identical.
func Render(spec abi.Spec) (map[string][]byte, error) {
	if err := Validate(spec); err != nil {
		return nil, err
	}
	structs, err := layout(spec)
	if err != nil {
		return nil, err
	}
	helpers, err := renderDeclarationHelpers(structs)
	if err != nil {
		return nil, err
	}
	header := renderHeader(spec, structs, helpers)
	dispatch, err := format.Source(renderDispatch(spec))
	if err != nil {
		return nil, fmt.Errorf("format dispatch: %w", err)
	}
	abiGo, err := format.Source(renderABI(spec, structs))
	if err != nil {
		return nil, fmt.Errorf("format abi: %w", err)
	}
	return map[string][]byte{
		HeaderPath:   header,
		DispatchPath: dispatch,
		ABIPath:      abiGo,
	}, nil
}

func renderHeader(spec abi.Spec, structs []layoutStruct, helpers string) []byte {
	var b strings.Builder
	b.WriteString(`/*
 * Viva experimental C ABI.
 *
 * Code generated by capi/cmd/capigen from capi/internal/abi; DO NOT EDIT.
 *
 * This header is the whole contract. A plugin is an ordinary shared library
 * that exports one entry point, viva_plugin_open, and declares Viva controls
 * by calling back into the host through the single VivaCall function pointer
 * it is handed. The plugin links nothing from Viva and never starts a second
 * Viva, a Go runtime or a window: every control it declares is an ordinary
 * Viva control in the page that mounts it.
 *
 * The host is built with one of two backends (purego by default, cgo with an
 * explicit build tag). A plugin is written against this header alone and does
 * not know or care which one the host uses.
 *
 * This is an experimental, same-build contract: host and plugin must agree on
 * VIVA_ABI_MAJOR, VIVA_ABI_MINOR and VIVA_BUILD_ID. No cross-version
 * compatibility is promised yet.
 *
 * Lifecycle:
 *   - viva_plugin_open is called once per activation with the host's call
 *     entry, the host ABI word, a stable owner token and a generation that
 *     changes on every disable/enable. It returns the plugin's own table and
 *     one instance pointer. A failed open leaves the slot retained and does
 *     not advance the generation; closing a slot retires its owner token
 *     permanently.
 *   - draw(ctx, instance) declares UI synchronously on the UI thread. ctx is
 *     borrowed for that call only: using it after draw returns is an error
 *     (VIVA_ERR_STALE_CTX), as is using it from another thread
 *     (VIVA_ERR_WRONG_THREAD) or after the plugin was disabled
 *     (VIVA_ERR_NOT_ACTIVE).
 *   - children(ctx, user) is called synchronously while the container is
 *     declared. When it returns, the host is back in the parent scope, even
 *     when it returned an error.
 *   - The paint callback registered with VIVA_OP_DRAW or VIVA_OP_DRAW_EX runs while the page
 *     paints the element, with a paint context borrowed for that call only.
 *     Paint operations are valid only during a paint callback and declaration
 *     or paint operations called in the other phase fail with
 *     VIVA_ERR_WRONG_PHASE; a context used after its callback returns is
 *     stale (VIVA_ERR_STALE_CTX). Coordinates are element-local logical
 *     pixels; the host translates them into the element's place on the page.
 *   - The layout callback registered with VIVA_OP_CUSTOM_LAYOUT runs while
 *     the page lays the container out, in the four phases named by
 *     VIVA_LAYOUT_PHASE_*, each with a layout context borrowed for that call
 *     only. Layout operations are valid only during a layout callback (and
 *     SetWidth, SetX, SetHeight, SetY only in the phases they name); any
 *     other phase fails with VIVA_ERR_WRONG_PHASE and a context used after
 *     its callback returns is stale (VIVA_ERR_STALE_CTX).
 *   - viva_request_redraw may be called from any thread. It never declares
 *     UI; it bumps the slot's revision so the host declares the slot again.
 *     Requests carrying a stale generation are rejected. A request accepted
 *     while the slot is active is drained before disable calls stop; a
 *     request from a disabled slot, or from stop, is refused.
 *   - On disable the host drains in-flight calls, then calls stop(instance)
 *     and destroy(instance). A stop or destroy error is reported by the
 *     host but does not skip the rest of teardown.
 *
 * Every struct argument is passed by pointer and starts with a size field so
 * the host can reject a truncated argument instead of reading past it.
 */

#ifndef VIVA_H
#define VIVA_H

#include <stdint.h>
#include <stddef.h>

#if defined(_WIN32)
#  define VIVA_CALL __cdecl
#  if defined(VIVA_BUILDING_HOST)
#    define VIVA_API __declspec(dllexport)
#  else
#    define VIVA_API
#  endif
#  define VIVA_PLUGIN_EXPORT __declspec(dllexport)
#else
#  define VIVA_CALL
#  if defined(__GNUC__) || defined(__clang__)
#    define VIVA_API __attribute__((visibility("default")))
#    define VIVA_PLUGIN_EXPORT __attribute__((visibility("default")))
#  else
#    define VIVA_API
#    define VIVA_PLUGIN_EXPORT
#  endif
#endif

typedef int32_t VivaStatus;
typedef uint64_t VivaCtx; /* opaque context borrowed only during its callback */

#define VIVA_OK ((VivaStatus)0)
#define VIVA_ERR_INVALID_ARG ((VivaStatus)1)
#define VIVA_ERR_STALE_CTX ((VivaStatus)2)
#define VIVA_ERR_WRONG_THREAD ((VivaStatus)3)
#define VIVA_ERR_LIMIT ((VivaStatus)4)
#define VIVA_ERR_CALLBACK ((VivaStatus)5)
#define VIVA_ERR_INCOMPATIBLE ((VivaStatus)6)
#define VIVA_ERR_NOT_ACTIVE ((VivaStatus)7)
#define VIVA_ERR_INTERNAL ((VivaStatus)8)
#define VIVA_ERR_WRONG_PHASE ((VivaStatus)9)

#define VIVA_ABI_MAJOR 1u
#define VIVA_ABI_MINOR 1u
#define VIVA_BUILD_ID 1u

/* The host ABI word passed to viva_plugin_open:
   major | minor << 16 | build id << 32 | features << 48. */
#define VIVA_HOST_ABI(major, minor, build, features) \
    ((uint64_t)(major) | ((uint64_t)(minor) << 16) | ((uint64_t)(build) << 32) | ((uint64_t)(features) << 48))

#define VIVA_FEATURE_REDRAW (1ull << 0)
#define VIVA_FEATURE_NATIVE_TEXTURES (1ull << 1)

/* Layout masks, alignment values and other named constants. */
`)
	for _, c := range spec.Consts {
		fmt.Fprintf(&b, "/* %s */\n#define %s %du\n", c.Doc, c.Name, c.Value)
	}
	b.WriteString("\n/* Operations of the single host call entry. */\n")
	for _, op := range spec.Ops {
		fmt.Fprintf(&b, "/* %s\n * Ownership: %s\n * Callback: %s */\n#define %s %du\n", op.Doc, op.Ownership, op.Callback, op.Const, op.Code)
	}
	b.WriteString(`
/* The one host entry: every declaration goes through it.
   out is the operation's result, or NULL. */
typedef VivaStatus (VIVA_CALL *VivaCall)(VivaCtx ctx, uint32_t op, const void *args, void *out);

/* A plugin callback the host calls while a container is declared. */
typedef VivaStatus (VIVA_CALL *VivaChildren)(VivaCtx ctx, void *user);

/* A plugin callback the host calls synchronously only while a virtualized
   List is declared: row is the zero-based index and key is the host's stable
   row key. Never retained, never called after VIVA_OP_LIST returns. */
typedef VivaStatus (VIVA_CALL *VivaListRowCallback)(VivaCtx ctx, void *user, uint32_t row, uint32_t key);

/* Interaction callbacks. Every callback carries the owner and generation it
   was registered with; the host drops stale generations and never calls an
   unloaded plugin. Drag callbacks receive a borrowed VivaDragEvent: the event
   and its data bytes remain valid only until the callback returns and must be
   copied to be retained.

   Deferred callbacks run on the UI thread after a draw, in token order.
   Callbacks scheduled while a drain is running wait for the next draw.
   Cancelling a token before the host claims it prevents that callback from
   running. Once the host has claimed a callback (or started it), cancel no
   longer stops it and does not wait for it: it may already be executing on
   the UI thread. Keep the callback's user pointer valid until the callback
   returns (or the slot is torn down); do not free user merely because
   viva_cancel_after returned VIVA_OK. Calling cancel from inside a deferred
   callback never waits for another callback and cannot deadlock. Pending
   callbacks are bounded per slot (VIVA_ERR_LIMIT on overflow) and cancelled
   when the slot drains or stops. */
typedef struct VivaKeyEvent VivaKeyEvent;
typedef struct VivaKeyEventEx VivaKeyEventEx;
typedef struct VivaFocusEvent VivaFocusEvent;
typedef struct VivaEditEvent VivaEditEvent;
typedef struct VivaDragEvent VivaDragEvent;
typedef struct VivaPointerEvent VivaPointerEvent;
typedef struct VivaScrollEvent VivaScrollEvent;
typedef struct VivaTextEvent VivaTextEvent;
typedef struct VivaTextState VivaTextState;
typedef struct VivaPasteEvent VivaPasteEvent;
typedef struct VivaPaintInfo VivaPaintInfo;
typedef struct VivaPaintInfoEx VivaPaintInfoEx;
typedef struct VivaLayoutInfo VivaLayoutInfo;
typedef int32_t (VIVA_CALL *VivaKeyCallback)(uint64_t owner, uint64_t generation, const VivaKeyEvent *event, void *user);
typedef int32_t (VIVA_CALL *VivaKeyCallbackEx)(uint64_t owner, uint64_t generation, const VivaKeyEventEx *event, void *user);
typedef void (VIVA_CALL *VivaFocusCallback)(uint64_t owner, uint64_t generation, const VivaFocusEvent *event, void *user);
typedef void (VIVA_CALL *VivaEditCallback)(uint64_t owner, uint64_t generation, const VivaEditEvent *event, void *user);
typedef void (VIVA_CALL *VivaDeferredCallback)(uint64_t owner, uint64_t generation, uint64_t token, void *user);
typedef void (VIVA_CALL *VivaAnimateCallback)(uint64_t owner, uint64_t generation, uint64_t elapsed_ns, uint64_t duration_ns, void *user);
typedef int32_t (VIVA_CALL *VivaDragAcceptCallback)(uint64_t owner, uint64_t generation, const VivaDragEvent *event, void *user);
typedef void (VIVA_CALL *VivaDragDropCallback)(uint64_t owner, uint64_t generation, const VivaDragEvent *event, void *user);
typedef int32_t (VIVA_CALL *VivaPointerCallback)(uint64_t owner, uint64_t generation, const VivaPointerEvent *event, void *user);
typedef int32_t (VIVA_CALL *VivaScrollCallback)(uint64_t owner, uint64_t generation, const VivaScrollEvent *event, void *user);
typedef int32_t (VIVA_CALL *VivaTextCallback)(uint64_t owner, uint64_t generation, const VivaTextEvent *event, VivaTextState *state, void *user);
typedef int32_t (VIVA_CALL *VivaPasteCallback)(uint64_t owner, uint64_t generation, const VivaPasteEvent *event, void *user);

/* Paint callbacks. ctx is a paint context valid only while the callback runs;
   paint operations reject it once it returns and reject any other phase. */
typedef VivaStatus (VIVA_CALL *VivaPaintCallback)(VivaCtx ctx, uint64_t owner, uint64_t generation,
                                                   const VivaPaintInfo *info, void *user);
typedef VivaStatus (VIVA_CALL *VivaPaintCallbackEx)(VivaCtx ctx, uint64_t owner, uint64_t generation,
                                                   const VivaPaintInfoEx *info, void *user);

/* Layout callbacks. ctx is a layout context valid only while the callback
   runs; info is filled by the host for the phase it names and the callback
   writes info->result in a measure phase. Returning a non-OK status makes the
   host treat the phase as a no-op (measured size 0). */
typedef VivaStatus (VIVA_CALL *VivaLayoutCallback)(VivaCtx ctx, uint64_t owner, uint64_t generation,
                                                    VivaLayoutInfo *info, void *user);

`)
	forwardDeclared := map[string]bool{
		"VivaKeyEvent":     true,
		"VivaKeyEventEx":   true,
		"VivaFocusEvent":   true,
		"VivaEditEvent":    true,
		"VivaDragEvent":    true,
		"VivaPointerEvent": true,
		"VivaScrollEvent":  true,
		"VivaTextEvent":    true,
		"VivaTextState":    true,
		"VivaPasteEvent":   true,
		"VivaPaintInfo":    true,
		"VivaPaintInfoEx":  true,
		"VivaLayoutInfo":   true,
	}
	for _, s := range structs {
		fmt.Fprintf(&b, "/* %s\n * Ownership: %s */\n", s.Doc, s.Ownership)
		if forwardDeclared[s.Name] {
			fmt.Fprintf(&b, "struct %s {\n", s.Name)
		} else {
			fmt.Fprintf(&b, "typedef struct %s {\n", s.Name)
		}
		for _, f := range s.Fields {
			comment := f.Doc
			if !strings.EqualFold(strings.TrimSpace(f.Ownership), strings.TrimSpace(f.Doc)) {
				comment = f.Doc + "; " + f.Ownership
			}
			fmt.Fprintf(&b, "    %s; /* %s */\n", f.CDecl, comment)
		}
		if forwardDeclared[s.Name] {
			b.WriteString("};\n\n")
		} else {
			fmt.Fprintf(&b, "} %s;\n\n", s.Name)
		}
	}
	b.WriteString(`/* The plugin's single entry point. */
typedef VivaStatus (VIVA_CALL *VivaPluginOpen)(VivaCall call, uint64_t host_abi, uint64_t owner,
                                               uint64_t generation, const VivaPlugin **out_plugin,
                                               void **out_instance);

/* Declaration helpers. They fill the argument structs above and call the host
   entry, so a plugin never writes an opcode by hand. */

`)
	b.WriteString(helpers)
	b.WriteString(`/* The ABI is checked at compile time: a plugin built against a different
   layout of these structs or a non-64-bit target does not compile. */
#if defined(__cplusplus) && (__cplusplus >= 201103L || (defined(_MSC_VER) && _MSC_VER >= 1600))
#  define VIVA_STATIC_ASSERT(condition, message) static_assert(condition, message)
#elif defined(__STDC_VERSION__) && __STDC_VERSION__ >= 201112L
#  define VIVA_STATIC_ASSERT(condition, message) _Static_assert(condition, message)
#else
#  define VIVA_STATIC_ASSERT_JOIN_(a, b) a##b
#  define VIVA_STATIC_ASSERT_JOIN(a, b) VIVA_STATIC_ASSERT_JOIN_(a, b)
#  define VIVA_STATIC_ASSERT(condition, message) \
       typedef char VIVA_STATIC_ASSERT_JOIN(viva_static_assert_line_, __LINE__)[(condition) ? 1 : -1]
#endif

VIVA_STATIC_ASSERT(sizeof(void *) == 8, "Viva experimental C ABI requires 64-bit pointers");
VIVA_STATIC_ASSERT(sizeof(uintptr_t) == 8, "Viva experimental C ABI requires 64-bit uintptr_t");
VIVA_STATIC_ASSERT(sizeof(size_t) == 8, "Viva experimental C ABI requires 64-bit size_t");

`)
	for _, s := range structs {
		fmt.Fprintf(&b, "VIVA_STATIC_ASSERT(sizeof(%s) == %d, \"%s size\");\n", s.Name, s.Size, s.Name)
		for _, f := range s.Fields {
			fmt.Fprintf(&b, "VIVA_STATIC_ASSERT(offsetof(%s, %s) == %d, \"%s.%s\");\n", s.Name, f.Name, f.Offset, s.Name, f.Name)
		}
	}
	b.WriteString(`
#endif /* VIVA_H */
`)
	return []byte(b.String())
}

func renderDispatch(spec abi.Spec) []byte {
	var b strings.Builder
	b.WriteString("// Code generated by capi/cmd/capigen; DO NOT EDIT.\n\n")
	b.WriteString("//go:build (darwin || linux || windows) && (amd64 || arm64 || loong64)\n\n")
	b.WriteString("package capi\n\n")
	b.WriteString("import \"unsafe\"\n\n")
	b.WriteString("// Operation numbers of the single host call entry.\nconst (\n")
	for _, op := range spec.Ops {
		fmt.Fprintf(&b, "\top%s = uint32(%d)\n", op.Name, op.Code)
	}
	b.WriteString(")\n\n")
	b.WriteString("// dispatchThread is the one entry a plugin calls for everything it declares. Both\n")
	b.WriteString("// backends end up here: purego through one process-level callback, cgo through\n")
	b.WriteString("// one exported trampoline. Nothing unwinds a Go panic across the C boundary.\n")
	b.WriteString("func dispatchThread(ctx uint64, op uint32, args, out unsafe.Pointer, callerThread int64) (status int32) {\n")
	b.WriteString("\tdefer guard(&status, \"dispatch\")\n")
	b.WriteString("\tif callerThread == 0 {\n\t\tcallerThread = appThreadID()\n\t}\n")
	b.WriteString("\tswitch op {\n")
	for _, op := range spec.Ops {
		fmt.Fprintf(&b, "\tcase op%s:\n\t\treturn %s\n", op.Name, op.Dispatch)
	}
	b.WriteString("\tdefault:\n\t\tstats.rejectedInvalid.Add(1)\n\t\treturn statusInvalidArg\n")
	b.WriteString("\t}\n}\n")
	return []byte(b.String())
}

func renderABI(spec abi.Spec, structs []layoutStruct) []byte {
	var b strings.Builder
	b.WriteString("// Code generated by capi/cmd/capigen; DO NOT EDIT.\n\n")
	b.WriteString("//go:build (darwin || linux || windows) && (amd64 || arm64 || loong64)\n\n")
	b.WriteString("package capi\n\n")
	b.WriteString("import \"unsafe\"\n\n")
	b.WriteString("// Named constants from the whitelist.\nconst (\n")
	for _, c := range spec.Consts {
		if c.GoName != "" {
			fmt.Fprintf(&b, "\t%s = uint32(%d)\n", c.GoName, c.Value)
		}
	}
	b.WriteString(")\n\n")
	b.WriteString("// Go mirrors of the ABI structs. The header asserts the C layout and the\n")
	b.WriteString("// assertions below assert that each Go mirror has the same size and offsets.\n")
	for _, s := range structs {
		fmt.Fprintf(&b, "type %s struct {\n", s.GoName)
		for _, f := range s.Fields {
			fmt.Fprintf(&b, "\t%s %s\n", f.GoName, f.GoType)
		}
		b.WriteString("}\n\n")
	}
	b.WriteString("const (\n")
	for _, s := range structs {
		fmt.Fprintf(&b, "\tabiSize%s = %d\n", s.Name, s.Size)
		for _, f := range s.Fields {
			fmt.Fprintf(&b, "\tabiOffset%s%s = %d\n", s.Name, f.GoName, f.Offset)
		}
	}
	b.WriteString(")\n\n")
	b.WriteString("// Compile-time size and offset assertions. A negative array length fails to\n")
	b.WriteString("// compile, so each pair holds only when the Go mirror matches the whitelist.\n")
	b.WriteString("var (\n")
	b.WriteString("\t_ [8 - int(unsafe.Sizeof(uintptr(0)))]struct{}\n")
	b.WriteString("\t_ [int(unsafe.Sizeof(uintptr(0))) - 8]struct{}\n")
	for _, s := range structs {
		fmt.Fprintf(&b, "\t_ [abiSize%s - int(unsafe.Sizeof(%s{}))]struct{}\n", s.Name, s.GoName)
		fmt.Fprintf(&b, "\t_ [int(unsafe.Sizeof(%s{})) - abiSize%s]struct{}\n", s.GoName, s.Name)
		for _, f := range s.Fields {
			fmt.Fprintf(&b, "\t_ [abiOffset%s%s - int(unsafe.Offsetof(%s{}.%s))]struct{}\n", s.Name, f.GoName, s.GoName, f.GoName)
			fmt.Fprintf(&b, "\t_ [int(unsafe.Offsetof(%s{}.%s)) - abiOffset%s%s]struct{}\n", s.GoName, f.GoName, s.Name, f.GoName)
		}
	}
	b.WriteString(")\n")
	return []byte(b.String())
}

// SortedPaths returns the generated paths in a stable order, for callers that
// compare or report stale files.
func SortedPaths(files map[string][]byte) []string {
	paths := make([]string, 0, len(files))
	for path := range files {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	return paths
}

// Equal reports whether two generated file sets are byte-identical.
func Equal(a, b map[string][]byte) bool {
	if len(a) != len(b) {
		return false
	}
	for path, want := range a {
		have, ok := b[path]
		if !ok || !bytes.Equal(want, have) {
			return false
		}
	}
	return true
}
