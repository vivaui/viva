package abi

// paintGrid adds batched rows. The in-place measurement helper adapts the
// original MonoCellSize operation, whose wire input stays 16 bytes.
var paintGrid = Spec{
	Ops: []Op{
		{
			Name:      "PaintGrid",
			Const:     "VIVA_OP_PAINT_GRID",
			Code:      301,
			Args:      "VivaPaintGridArgs",
			Ownership: "arrays and text are borrowed for this call only; the host copies the text and run styles",
			Callback:  "paint only; validates the entire batch before drawing any row",
			Dispatch:  "apiPaintGrid(ctx, args, callerThread)",
			Doc:       "Paints fixed-pitch rows in element-local logical pixels. Per paint callback: VIVA_GRID_MAX_LINES rows, VIVA_GRID_MAX_RUNS runs and 64 KiB of text shared with other paint operations.",
			Targets: []Target{
				{Package: "github.com/vivaui/viva/gfx", Symbol: "Canvas", Method: "LabelRunsWithIdentity", Params: []string{
					"github.com/vivaui/viva/gfx.TextIdentity", "string", "github.com/vivaui/viva/gfx.Rect",
					"github.com/vivaui/viva/gfx.TextStyle", "float32", "[]github.com/vivaui/viva/gfx.TextRun",
				}},
				{Package: "github.com/vivaui/viva/gfx", Symbol: "Canvas", Method: "MonoCellSize", Params: []string{"float32", "github.com/vivaui/viva/gfx.MonoFace"}, Results: []string{"float32", "float32"}},
			},
		},
	},
	Structs: []Struct{
		{
			Name:      "VivaMonoCellMetricsArgs",
			GoName:    "monoCellMetricsArgsC",
			Ownership: "caller-owned; width and height are written only on success",
			Doc:       "Paint-only viva_mono_cell arguments. For raw opcode 284 use VivaMonoCellArgs and a separate VivaMonoCellSize result.",
			Size:      24,
			Fields: []Field{
				{Name: "size", CDecl: "uint32_t size", GoName: "Size", GoType: "uint32", Size: 4, Align: 4, Ownership: "caller sets sizeof(VivaMonoCellMetricsArgs)", Doc: "sizeof(VivaMonoCellMetricsArgs)"},
				{Name: "font_size", CDecl: "float font_size", GoName: "FontSize", GoType: "float32", Size: 4, Align: 4, Ownership: "value; 0 to 512", Doc: "0 uses the theme body size"},
				{Name: "width", CDecl: "float width", GoName: "Width", GoType: "float32", Size: 4, Align: 4, Ownership: "output", Doc: "cell advance in logical pixels"},
				{Name: "height", CDecl: "float height", GoName: "Height", GoType: "float32", Size: 4, Align: 4, Ownership: "output", Doc: "cell height in logical pixels"},
				{Name: "mono_face", CDecl: "uint32_t mono_face", GoName: "MonoFace", GoType: "uint32", Size: 4, Align: 4, Ownership: "value; VIVA_MONO_* or registered family", Doc: "0 selects the system mono face"},
				{Name: "reserved", CDecl: "uint32_t reserved", GoName: "Reserved", GoType: "uint32", Size: 4, Align: 4, Ownership: "must be zero", Doc: "reserved"},
			},
		},
		{
			Name:      "VivaGridRun",
			GoName:    "gridRunC",
			Ownership: "value; read during viva_paint_grid only",
			Doc:       "Consecutive UTF-8 bytes starting at column. Runs must not overlap; gaps need no padding in the text.",
			Size:      28,
			Fields: []Field{
				{Name: "column", CDecl: "uint32_t column", GoName: "Column", GoType: "uint32", Size: 4, Align: 4, Ownership: "value", Doc: "zero-based start column"},
				{Name: "bytes", CDecl: "uint32_t bytes", GoName: "Bytes", GoType: "uint32", Size: 4, Align: 4, Ownership: "value; positive", Doc: "byte length of a complete UTF-8 span"},
				{Name: "cells", CDecl: "uint32_t cells", GoName: "Cells", GoType: "uint32", Size: 4, Align: 4, Ownership: "value; positive", Doc: "column + cells must not exceed VIVA_GRID_MAX_COLUMNS"},
				{Name: "flags", CDecl: "uint32_t flags", GoName: "Flags", GoType: "uint32", Size: 4, Align: 4, Ownership: "value; VIVA_TEXT_RUN_* bits", Doc: "italic 1, underline 2, strike 4, ligatures 8"},
				{Name: "color", CDecl: "VivaColor color", GoName: "Color", GoType: "colorC", Size: 8, Align: 4, Ownership: "value", Doc: "literal or semantic theme color"},
				{Name: "weight", CDecl: "float weight", GoName: "Weight", GoType: "float32", Size: 4, Align: 4, Ownership: "value; 0 to 1", Doc: "font weight (0 regular, 0.40 bold)"},
			},
		},
		{
			Name:      "VivaGridLine",
			GoName:    "gridLineC",
			Ownership: "borrowed for this call only",
			Doc:       "One row. Nonzero items must be unique per plugin instance per frame. The host supplies a stable owner for the instance.",
			Size:      56,
			Fields: []Field{
				{Name: "item", CDecl: "uint64_t item", GoName: "Item", GoType: "uint64", Size: 8, Align: 8, Ownership: "value", Doc: "stable row ID; 0 disables identity"},
				{Name: "x", CDecl: "float x", GoName: "X", GoType: "float32", Size: 4, Align: 4, Ownership: "value; finite", Doc: "local left edge"},
				{Name: "y", CDecl: "float y", GoName: "Y", GoType: "float32", Size: 4, Align: 4, Ownership: "value; finite", Doc: "local top edge"},
				{Name: "width", CDecl: "float width", GoName: "Width", GoType: "float32", Size: 4, Align: 4, Ownership: "value; 0 to 1000000", Doc: "row width"},
				{Name: "height", CDecl: "float height", GoName: "Height", GoType: "float32", Size: 4, Align: 4, Ownership: "value; 0 to 1000000", Doc: "row height"},
				{Name: "text", CDecl: "VivaStr text", GoName: "Text", GoType: "strC", Size: 16, Align: 8, Ownership: "borrowed; host copies the bytes", Doc: "concatenated run text, covered exactly"},
				{Name: "runs", CDecl: "const VivaGridRun *runs", GoName: "Runs", GoType: "*gridRunC", Size: 8, Align: 8, Ownership: "borrowed; NULL only if empty", Doc: "runs in column order"},
				{Name: "run_count", CDecl: "uint32_t run_count", GoName: "RunCount", GoType: "uint32", Size: 4, Align: 4, Ownership: "value", Doc: "number of runs"},
				{Name: "reserved", CDecl: "uint32_t reserved", GoName: "Reserved", GoType: "uint32", Size: 4, Align: 4, Ownership: "must be zero", Doc: "reserved"},
			},
		},
		{
			Name:      "VivaPaintGridArgs",
			GoName:    "paintGridArgsC",
			Ownership: "borrowed for the call only",
			Doc:       "Arguments of VIVA_OP_PAINT_GRID. Zero-initialize before use.",
			Size:      32,
			Fields: []Field{
				{Name: "size", CDecl: "uint32_t size", GoName: "Size", GoType: "uint32", Size: 4, Align: 4, Ownership: "caller sets sizeof(VivaPaintGridArgs)", Doc: "sizeof(VivaPaintGridArgs)"},
				{Name: "line_count", CDecl: "uint32_t line_count", GoName: "LineCount", GoType: "uint32", Size: 4, Align: 4, Ownership: "value", Doc: "number of rows"},
				{Name: "lines", CDecl: "const VivaGridLine *lines", GoName: "Lines", GoType: "*gridLineC", Size: 8, Align: 8, Ownership: "borrowed; NULL only if empty", Doc: "rows in paint order"},
				{Name: "font_size", CDecl: "float font_size", GoName: "FontSize", GoType: "float32", Size: 4, Align: 4, Ownership: "value; 0 to 512", Doc: "0 uses the theme body size"},
				{Name: "cell_width", CDecl: "float cell_width", GoName: "CellWidth", GoType: "float32", Size: 4, Align: 4, Ownership: "value; 0 to 1000000", Doc: "0 measures the selected face"},
				{Name: "mono_face", CDecl: "uint32_t mono_face", GoName: "MonoFace", GoType: "uint32", Size: 4, Align: 4, Ownership: "value; VIVA_MONO_* or registered family", Doc: "0 selects the system mono face"},
				{Name: "reserved", CDecl: "uint32_t reserved", GoName: "Reserved", GoType: "uint32", Size: 4, Align: 4, Ownership: "must be zero", Doc: "reserved"},
			},
		},
	},
	Consts: []Const{
		{Name: "VIVA_GRID_MAX_LINES", GoName: "gridMaxLines", Value: 4096, Doc: "grid rows per paint callback"},
		{Name: "VIVA_GRID_MAX_RUNS", GoName: "gridMaxRuns", Value: 32768, Doc: "grid runs per paint callback"},
		{Name: "VIVA_GRID_MAX_COLUMNS", GoName: "gridMaxColumns", Value: 65536, Doc: "maximum exclusive end column"},
	},
}
