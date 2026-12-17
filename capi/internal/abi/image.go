package abi

var images = Spec{
	Ops: []Op{
		{
			Name:      "ImageRegister",
			Const:     "VIVA_OP_IMAGE_REGISTER",
			Code:      35,
			Args:      "VivaImageRegisterArgs",
			Out:       "uint64_t *",
			Ownership: "data is borrowed for the call only and copied while decoding; out receives an opaque handle owned by the plugin until it is released or the slot is disabled",
			Callback:  "none",
			Dispatch:  "apiImageRegister(ctx, args, out, callerThread)",
			Doc:       "Registers a decoded image resource from bytes or a file path and writes an opaque handle that belongs to the slot's lifecycle generation.",
			Target: Target{
				Package: "github.com/vivaui/viva/capi",
				Symbol:  "NewImage",
				Params:  []string{"[]byte"},
				Results: []string{"*github.com/vivaui/viva/capi.Image", "error"},
			},
		},
		{
			Name:      "Image",
			Const:     "VIVA_OP_IMAGE",
			Code:      36,
			Args:      "VivaImageArgs",
			Ownership: "the handle must name a live image resource registered in this slot generation; a stale or released handle is rejected",
			Callback:  "none",
			Dispatch:  "apiImage(ctx, args, callerThread)",
			Doc:       "Declares an Image from a live image resource handle.",
			Target: Target{
				Package: "github.com/vivaui/viva/ui",
				Symbol:  "Image",
				Params:  []string{"github.com/vivaui/viva/gfx.Bitmap"},
				Results: []string{"github.com/vivaui/viva/ui.Box"},
			},
		},
		{
			Name:      "ImageRelease",
			Const:     "VIVA_OP_IMAGE_RELEASE",
			Code:      37,
			Args:      "VivaImageReleaseArgs",
			Ownership: "the handle is retired on success and cannot be used or released again",
			Callback:  "none",
			Dispatch:  "apiImageRelease(ctx, args, callerThread)",
			Doc:       "Explicitly releases an image resource handle registered in this slot generation.",
			Target: Target{
				Package: "github.com/vivaui/viva/capi",
				Symbol:  "Image",
				Method:  "Release",
				Params:  []string{},
				Results: []string{},
			},
		},
	},
	Structs: []Struct{
		{
			Name:      "VivaImageRegisterArgs",
			GoName:    "imageRegisterArgsC",
			Ownership: "data is borrowed for the call only; the host copies and decodes it during the call",
			Doc:       "Arguments of VIVA_OP_IMAGE_REGISTER. kind selects whether data holds encoded image bytes or a UTF-8 file path.",
			Size:      16,
			Fields: []Field{
				{Name: "size", CDecl: "uint32_t size", GoName: "Size", GoType: "uint32", Size: 4, Align: 4, Ownership: "caller sets sizeof(VivaImageRegisterArgs)", Doc: "sizeof(VivaImageRegisterArgs)"},
				{Name: "kind", CDecl: "uint32_t kind", GoName: "Kind", GoType: "uint32", Size: 4, Align: 4, Ownership: "value; one of VIVA_IMAGE_BYTES or VIVA_IMAGE_PATH", Doc: "data format"},
				{Name: "data", CDecl: "const VivaStr *data", GoName: "Data", GoType: "uintptr", Size: 8, Align: 8, Ownership: "borrowed for the call only; host copies the bytes", Doc: "borrowed image bytes or UTF-8 path"},
			},
		},
		{
			Name:      "VivaImageArgs",
			GoName:    "imageArgsC",
			Ownership: "the handle names an image resource of the current slot generation",
			Doc:       "Arguments of VIVA_OP_IMAGE.",
			Size:      16,
			Fields: []Field{
				{Name: "size", CDecl: "uint32_t size", GoName: "Size", GoType: "uint32", Size: 4, Align: 4, Ownership: "caller sets sizeof(VivaImageArgs)", Doc: "sizeof(VivaImageArgs)"},
				{Name: "reserved", CDecl: "uint32_t reserved", GoName: "Reserved", GoType: "uint32", Size: 4, Align: 4, Ownership: "reserved and ignored", Doc: "reserved and ignored"},
				{Name: "handle", CDecl: "uint64_t handle", GoName: "Handle", GoType: "uint64", Size: 8, Align: 8, Ownership: "value; opaque handle returned by VIVA_OP_IMAGE_REGISTER", Doc: "image resource handle"},
			},
		},
		{
			Name:      "VivaImageReleaseArgs",
			GoName:    "imageReleaseArgsC",
			Ownership: "the handle is retired on success",
			Doc:       "Arguments of VIVA_OP_IMAGE_RELEASE.",
			Size:      16,
			Fields: []Field{
				{Name: "size", CDecl: "uint32_t size", GoName: "Size", GoType: "uint32", Size: 4, Align: 4, Ownership: "caller sets sizeof(VivaImageReleaseArgs)", Doc: "sizeof(VivaImageReleaseArgs)"},
				{Name: "reserved", CDecl: "uint32_t reserved", GoName: "Reserved", GoType: "uint32", Size: 4, Align: 4, Ownership: "reserved and ignored", Doc: "reserved and ignored"},
				{Name: "handle", CDecl: "uint64_t handle", GoName: "Handle", GoType: "uint64", Size: 8, Align: 8, Ownership: "value; opaque handle returned by VIVA_OP_IMAGE_REGISTER", Doc: "image resource handle"},
			},
		},
	},
	Consts: []Const{
		{Name: "VIVA_IMAGE_BYTES", GoName: "imageKindBytes", Value: 0, Doc: "encoded image bytes in VivaImageRegisterArgs.data"},
		{Name: "VIVA_IMAGE_PATH", GoName: "imageKindPath", Value: 1, Doc: "UTF-8 file path in VivaImageRegisterArgs.data"},
		{Name: "VIVA_IMAGE_KIND_MAX", GoName: "imageKindMax", Value: 1, Doc: "highest image register kind"},
	},
}
