//go:build darwin || linux || windows

//go:generate go run ./cmd/capigen -root ..

// Package capi implements an experimental in-process C ABI for Viva: a shared
// library written in C can declare ordinary Viva controls in a Viva page.
//
// The ABI is experimental and requires 64-bit hosts and plugins. Host and
// plugin must be built from the same source version and agree on
// VIVA_ABI_MAJOR, VIVA_ABI_MINOR and VIVA_BUILD_ID; no cross-version
// compatibility is promised. Plugins are trusted code on the UI thread: a
// plugin that crashes takes the process with it. The host owns the shared
// library mapping; this package never dlopens or unloads it.
//
// viva_control and viva_draw retain their original argument and callback
// layouts. For pointer, scroll, text input and extended key events, use
// viva_control_ex with VivaControlArgsEx and VivaKeyEventEx. For paint flags
// and the frame timestamp use viva_draw_ex with VivaDrawArgsEx and
// VivaPaintInfoEx. Use the matching callback type for each entry point.
// Older hosts reject the new opcodes with VIVA_ERR_INVALID_ARG.
//
// The contract is the single header viva.h next to this file. A plugin exports
// viva_plugin_open and is handed one function pointer, through which every
// declaration it makes goes: Column, Row, Text and Button, Paragraph for styled
// wrapped or truncated text, Icon for compiled vector paths, Image for
// image resources registered from bytes or a path and released explicitly,
// ButtonVariant for themed buttons, Spacer, Divider, Flow, Stack and Slot for
// containers, Scroll for a host-scrolled area, ScrollTo and ScrollToKey for
// programmatic offsets and revealing an element by stable string key, List
// for a virtualized list whose row callback is borrowed for the declaration
// only, Layout for a grouped set of layout properties and Style for grouped
// colors, border and radius on the next element, plus a redraw request it may
// raise from any thread. Semantic colors follow the page's current light/dark
// theme. Nothing in C builds a tree, keeps a window or starts a Go runtime;
// what the plugin declares is declared by the page that mounts it, in that
// page's own layout and paint.
//
// Two builds of this package implement the same contract, and a plugin is
// written against viva.h alone:
//
//	sh capi/test.sh                    # purego and cgo acceptance runs
//	go test ./capi/...                 # purego: one process-level callback
//	go test -tags capi_cgo ./capi/...  # cgo: one exported C trampoline
//
// Both share every rule: the same declarations, the same borrowed-context
// checks, the same limits, the same lifecycle. The build only decides how C
// reaches the shared dispatch function. The purego build compiles no C and
// needs no C compiler to build the package; the acceptance tests build the C
// clients in testdata with CC. The cgo build compiles the small trampoline in
// internal/cgoabi into the package itself, so neither build ships a shim
// library to load.
//
// Validation covers 64-bit macOS arm64, Linux arm64 and Windows amd64; see
// PLATFORMS.md for toolchains, prerequisites and untested targets. Benchmark
// scenes, results and commands are in BENCHMARKS.md. 32-bit targets are not
// supported.
//
// What a host does:
//
//	// sym is the resolved viva_plugin_open. Loading the shared library is the
//	// host's business: this package never dlopens.
//	slot, err := capi.Mount(sym)
//	if err != nil { ... }
//	defer slot.Close()
//
//	// in the page's View:
//	ui.Column().Children(func() {
//		ui.Text("Go: header")
//		slot.View()
//		ui.Text("Go: tail")
//	})
//
// View gives the slot a stable element key and wraps it in
// ui.MemoOn(slot.Version()): a slot whose lifecycle generation and content
// version have not moved is not declared again, while the Go siblings around
// it still are. A plugin moves its own content version by calling
// viva_request_redraw; the host can do the same with Instance.Invalidate. The
// slot's content version is separate from per-subtree content versions:
// VIVA_OP_MEMO declares a ui.MemoOn subtree whose children callback is not
// called again while its version is unchanged. Set Instance.Wake to have an
// accepted request wake the window (an app.Invalidator).
//
// VIVA_OP_ANIMATE declares a frame callback for the next painted frame or a
// duration-based animation, driven by View's paint hook while the slot is
// actually painted. A paused frame, a hidden or culled slot, an inactive or
// minimized window and a disabled slot call no callback and ask for no frame;
// a duration animation advances on the host frame clock and stops at its
// duration. Callback and user are borrowed until the animation finishes, its
// version changes, the slot stops declaring it, or the slot is disabled, and
// the host never frees them. A slot retains at most 256 animation keys; a new
// key past that returns VIVA_ERR_LIMIT while existing keys can still update,
// and pruning, version changes or disable release the retained entries.
//
// During a paint callback, zero-initialize VivaMonoCellMetricsArgs, set size and
// font_size, then call viva_mono_cell. On success width and height are the
// canvas cell metrics in logical pixels. The helper uses the same operation as
// viva_mono_cell_size. Opcode 284 retains its original 16-byte
// VivaMonoCellArgs input and separate VivaMonoCellSize output.
//
// viva_paint_grid (301) paints VivaGridLine rows in array order. Both helpers
// default mono_face to VIVA_MONO_SYSTEM and font_size 0 to the theme body
// size (otherwise at most 512). cell_width 0 measures the same face and size.
// All positions are finite, element-local logical pixels; extents and run end
// positions are bounded by 1,000,000. A row's text is the concatenation of
// its runs, not padded for skipped columns. Each run spans positive cells and
// complete UTF-8 bytes, starts at or past the previous end and ends at or
// before column 65536. Supply the glyph cell counts, not rune counts. Use
// VIVA_TEXT_RUN_* for style, weight in [0,1] and a literal or theme color.
// The host resolves colors with paint opacity and copies text and styles
// before returning. All reserved fields must be zero.
//
// Nonzero item values identify rows across frames, even when scrolled or
// reordered. Keep them unique across all grids of the instance in a frame;
// duplicates in a paint callback are rejected. Zero disables the hint. Each
// activation has its own host-assigned owner in the upper half of uint32;
// keep native and VIVA_OP_PAINT_TEXT_RUNS identity owners in the lower half.
// A new activation after Disable/Enable gets a fresh owner.
//
// Per paint callback: 4096 grid rows, 32768 grid runs, 64 KiB of UTF-8 shared
// with other paint ops and 16384 operations (one per row, minimum one per
// call). A rejected batch paints no prefix and consumes only the dispatch
// operation. Stats counts successful batches, rows and runs separately in
// PaintGrid, PaintGridLines and PaintGridRuns; explicit measurement uses MonoCell.
//
// Contexts, strings and arrays passed through viva.h are borrowed for the call
// that receives them; retained callbacks and user pointers are borrowed until
// the host releases them (for example on animation completion, version change
// or disable, or deferred run, cancellation or disable). See viva.h for the
// ownership rule of each operation.
//
// Mount opens a plugin with a fresh lifecycle generation. Disable takes the
// slot out of service, cancels pending callbacks, drains in-flight calls and
// redraw acceptance, then calls stop and destroy; the slot stays retained and
// can be enabled again. Enable opens a fresh instance on the same mount key
// with a new lifecycle generation; a failed Enable leaves the generation
// unchanged and the slot retained for retry. Close disables the slot, retires
// its owner token permanently and is terminal. The plugin's shared-library
// mapping stays loaded for the process lifetime, so a later Enable never races
// an old call into unmapped code.
//
// What the host rejects, with the same status codes in both builds:
//
//	VIVA_ERR_STALE_CTX      a context used after its draw returned, or from
//	                        another page
//	VIVA_ERR_WRONG_THREAD   a declaration from a thread that does not own the
//	                        draw
//	VIVA_ERR_NOT_ACTIVE     a declaration from a slot that was disabled, or
//	                        after a disable/enable moved its generation
//	VIVA_ERR_INVALID_ARG    a null or truncated argument, an illegal layout or
//	                        style mask, an invalid color token, a non-finite or
//	                        out-of-range layout or style value, a pending
//	                        layout or style left by a callback, invalid UTF-8
//
//	VIVA_ERR_LIMIT          past the per-string, per-frame text, element,
//	                        nesting, VIVA_LIST_MAX_ROWS or pending
//	                        deferred-callback budget
//	VIVA_ERR_CALLBACK       the plugin's own callback returned an error, or
//	                        panicked the host
//
// A plugin's children callback that fails does not escape into the page: the
// container it was declared in still closes normally, so the parent scope is
// restored for whatever the plugin declares next and for the Go controls after
// it.
//
// The header, operation numbers, dispatch switch and layout assertions are
// generated from the explicit whitelist in internal/abi by
//
//	go run ./capi/cmd/capigen -root .   # or: go generate ./capi
//
// and sh capi/test.sh fails if the generated files are stale. Only whitelisted
// operations and stable fields are part of the ABI; exported Go methods are
// not frozen by scanning them.
package capi
