package abi

var memoArgs = Spec{
	Structs: []Struct{
		{
			Name:      "VivaMemoArgs",
			GoName:    "memoArgsC",
			Ownership: "args, children and user are borrowed for the call only; the host never retains them",
			Doc:       "Arguments of VIVA_OP_MEMO.",
			Size:      40,
			Fields: []Field{
				{Name: "size", CDecl: "uint32_t size", GoName: "Size", GoType: "uint32", Size: 4, Align: 4, Ownership: "caller sets sizeof(VivaMemoArgs)", Doc: "sizeof(VivaMemoArgs)"},
				{Name: "key", CDecl: "uint32_t key", GoName: "Key", GoType: "uint32", Size: 4, Align: 4, Ownership: "value; stable key among the parent scope's children", Doc: "stable key among the parent scope's children"},
				{Name: "grow", CDecl: "float grow", GoName: "Grow", GoType: "float32", Size: 4, Align: 4, Ownership: "value; finite and non-negative", Doc: "growth weight"},
				{Name: "gap", CDecl: "float gap", GoName: "Gap", GoType: "float32", Size: 4, Align: 4, Ownership: "value; finite and non-negative", Doc: "gap between children"},
				{Name: "version", CDecl: "uint64_t version", GoName: "Version", GoType: "uint64", Size: 8, Align: 8, Ownership: "value; the plugin's content version for this subtree", Doc: "content version; unchanged reuses the last declaration"},
				{Name: "children", CDecl: "VivaChildren children", GoName: "Children", GoType: "uintptr", Size: 8, Align: 8, Ownership: "borrowed synchronously for this call only; may be NULL", Doc: "synchronous children callback, or NULL"},
				{Name: "user", CDecl: "void *user", GoName: "User", GoType: "uintptr", Size: 8, Align: 8, Ownership: "borrowed synchronously for this call only; never retained", Doc: "opaque pointer passed to children"},
			},
		},
	},
}

var memo = Spec{
	Ops: []Op{
		{
			Name:      "Memo",
			Const:     "VIVA_OP_MEMO",
			Code:      224,
			Args:      "VivaMemoArgs",
			Ownership: "args, children and user are borrowed for the call only; the host never retains them",
			Callback:  "VivaChildren runs synchronously on a cache miss and is skipped while the content version is unchanged; a failure still restores the parent scope",
			Dispatch:  "apiMemo(ctx, args, callerThread)",
			Doc:       "Declares a Column subtree with a content version (ui.MemoOn); the host reuses its last declaration while version is unchanged.",
			Target: Target{
				Package: "github.com/vivaui/viva/ui",
				Symbol:  "MemoOn",
				Params:  []string{"V", "func()"},
				Results: []string{"github.com/vivaui/viva/ui.Box"},
			},
		},
	},
}
