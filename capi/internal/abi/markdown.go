package abi

var markdownSpec = Spec{
	Consts: []Const{
		{
			Name:   "VIVA_MARKDOWN_LINK_CLICKED",
			GoName: "markdownFlagLinkClicked",
			Value:  1 << 0,
			Doc:    "VivaMarkdownState.flags bit: the user clicked a safe http(s) link since the last draw; clicked_link holds the URL.",
		},
		{
			Name:   "VIVA_MARKDOWN_HAS_SELECTION",
			GoName: "markdownFlagHasSelection",
			Value:  1 << 1,
			Doc:    "VivaMarkdownState.flags bit: the Markdown view currently has a non-empty text selection.",
		},
	},
	Structs: []Struct{
		{
			Name:      "VivaMarkdownArgs",
			GoName:    "markdownArgsC",
			Ownership: "args, source and label are borrowed for the call only; the host never retains them",
			Doc:       "Arguments of VIVA_OP_MARKDOWN.",
			Size:      40,
			Fields: []Field{
				{Name: "size", CDecl: "uint32_t size", GoName: "Size", GoType: "uint32", Size: 4, Align: 4, Ownership: "caller sets sizeof(VivaMarkdownArgs)", Doc: "sizeof(VivaMarkdownArgs)"},
				{Name: "flags", CDecl: "uint32_t flags", GoName: "Flags", GoType: "uint32", Size: 4, Align: 4, Ownership: "value; reserved, must be 0", Doc: "reserved flags, must be 0"},
				{Name: "key", CDecl: "uint32_t key", GoName: "Key", GoType: "uint32", Size: 4, Align: 4, Ownership: "value; stable key among the parent scope's children", Doc: "stable key among the parent scope's children"},
				{Name: "font_size", CDecl: "float font_size", GoName: "FontSize", GoType: "float32", Size: 4, Align: 4, Ownership: "value; 0 uses theme default FontSizeS", Doc: "base font size in px, or 0 for theme default"},
				{Name: "line_height", CDecl: "float line_height", GoName: "LineHeight", GoType: "float32", Size: 4, Align: 4, Ownership: "value; 0 uses font_size * 1.5", Doc: "line height in px, or 0 for 1.5x font_size"},
				{Name: "reserved", CDecl: "uint32_t reserved", GoName: "Reserved", GoType: "uint32", Size: 4, Align: 4, Ownership: "value; must be 0", Doc: "reserved padding, must be 0"},
				{Name: "source", CDecl: "const VivaStr *source", GoName: "Source", GoType: "uintptr", Size: 8, Align: 8, Ownership: "borrowed for this call only; UTF-8 Markdown text", Doc: "pointer to UTF-8 Markdown source"},
				{Name: "label", CDecl: "const VivaStr *label", GoName: "Label", GoType: "uintptr", Size: 8, Align: 8, Ownership: "borrowed for this call only; may be NULL", Doc: "optional accessibility label"},
			},
		},
		{
			Name:      "VivaMarkdownState",
			GoName:    "markdownStateC",
			Ownership: "out is written by the host; clicked_link is borrowed until the current draw returns",
			Doc:       "Interaction state returned by VIVA_OP_MARKDOWN.",
			Size:      24,
			Fields: []Field{
				{Name: "size", CDecl: "uint32_t size", GoName: "Size", GoType: "uint32", Size: 4, Align: 4, Ownership: "caller sets sizeof(VivaMarkdownState)", Doc: "sizeof(VivaMarkdownState)"},
				{Name: "flags", CDecl: "uint32_t flags", GoName: "Flags", GoType: "uint32", Size: 4, Align: 4, Ownership: "output bitmask of VIVA_MARKDOWN_* flags", Doc: "VIVA_MARKDOWN_* state flags"},
				{Name: "clicked_link", CDecl: "VivaStr clicked_link", GoName: "ClickedLink", GoType: "strC", Size: 16, Align: 8, Ownership: "host-owned UTF-8 URL borrowed until the current draw returns", Doc: "clicked http(s) URL when VIVA_MARKDOWN_LINK_CLICKED is set"},
			},
		},
	},
	Ops: []Op{
		{
			Name:      "Markdown",
			Const:     "VIVA_OP_MARKDOWN",
			Code:      280,
			Args:      "VivaMarkdownArgs",
			Out:       "VivaMarkdownState *",
			Ownership: "args, source and label are borrowed for the call only; clicked_link in out is borrowed until the current draw returns",
			Callback:  "none",
			Dispatch:  "apiMarkdown(ctx, args, out, callerThread)",
			Doc:       "Declares a native Markdown view (components.MarkdownView) with drag selection, double/triple-click, Cmd/Ctrl+A/C copy and safe http(s) link hit-testing.",
			Target: Target{
				Package: "github.com/vivaui/viva/components",
				Symbol:  "MarkdownView",
				Method:  "Layout",
				Params: []string{
					"*github.com/vivaui/viva/gfx.Canvas",
					"github.com/vivaui/viva/components.MarkdownStyle",
					"*github.com/vivaui/viva/markdown.Document",
					"float32",
				},
				Results: []string{"float32"},
			},
		},
	},
}
