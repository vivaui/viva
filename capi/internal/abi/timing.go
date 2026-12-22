package abi

var deferred = Spec{
	Ops: []Op{
		{
			Name:      "After",
			Const:     "VIVA_OP_AFTER",
			Code:      67,
			Args:      "VivaAfterArgs",
			Out:       "uint64_t *",
			Ownership: "owner, generation, callback and user are values; safe from any thread with ctx == 0; out receives the cancellation token on success; a slot keeps at most 4096 pending callbacks and rejects overflow with VIVA_ERR_LIMIT",
			Callback:  "callback runs on the UI thread after a draw in token order, carrying the owner and generation it was registered with; callbacks scheduled during a drain run in the next draw; once claimed, cancellation no longer prevents the callback and user must stay valid until it returns; pending callbacks are cancelled when the slot drains or stops and never call an unloaded plugin",
			Dispatch:  "apiAfter(args, out)",
			Doc:       "Schedules a cancellable deferred callback and returns its token; VIVA_ERR_LIMIT when too many are pending.",
			Target: Target{
				Package: "github.com/vivaui/viva/capi",
				Symbol:  "Instance",
				Method:  "scheduleDeferred",
				Params:  []string{"uint64", "uint64", "uintptr", "uintptr"},
				Results: []string{"uint64", "int32"},
			},
		},
		{
			Name:      "CancelAfter",
			Const:     "VIVA_OP_CANCEL_AFTER",
			Code:      68,
			Args:      "VivaCancelAfterArgs",
			Ownership: "owner, generation and token are values; safe from any thread with ctx == 0",
			Callback:  "none; cancelling a pending token prevents it from running; cancelling a token already claimed, running, cancelled or unknown is a successful no-op; once claimed or running, cancel does not wait for the callback and user must stay valid until it returns; a stale generation is rejected",
			Dispatch:  "apiCancelAfter(args)",
			Doc:       "Cancels a deferred callback by token; idempotent.",
			Target: Target{
				Package: "github.com/vivaui/viva/capi",
				Symbol:  "Instance",
				Method:  "cancelDeferred",
				Params:  []string{"uint64", "uint64", "uint64"},
				Results: []string{"int32"},
			},
		},
	},
	Structs: []Struct{
		{
			Name:      "VivaAfterArgs",
			GoName:    "afterArgsC",
			Ownership: "owner, generation, callback and user are values; safe to call from any thread with ctx == 0",
			Doc:       "Arguments of VIVA_OP_AFTER.",
			Size:      40,
			Fields: []Field{
				{Name: "size", CDecl: "uint32_t size", GoName: "Size", GoType: "uint32", Size: 4, Align: 4, Ownership: "caller sets sizeof(VivaAfterArgs)", Doc: "sizeof(VivaAfterArgs)"},
				{Name: "reserved", CDecl: "uint32_t reserved", GoName: "Reserved", GoType: "uint32", Size: 4, Align: 4, Ownership: "must be zero", Doc: "reserved"},
				{Name: "owner", CDecl: "uint64_t owner", GoName: "Owner", GoType: "uint64", Size: 8, Align: 8, Ownership: "value; the stable token given to viva_plugin_open", Doc: "stable owner token"},
				{Name: "generation", CDecl: "uint64_t generation", GoName: "Generation", GoType: "uint64", Size: 8, Align: 8, Ownership: "value; the generation given to viva_plugin_open", Doc: "lifecycle generation"},
				{Name: "callback", CDecl: "VivaDeferredCallback callback", GoName: "Callback", GoType: "uintptr", Size: 8, Align: 8, Ownership: "value; retained until the callback runs or is cancelled", Doc: "deferred callback"},
				{Name: "user", CDecl: "void *user", GoName: "User", GoType: "uintptr", Size: 8, Align: 8, Ownership: "passed back unchanged; must stay valid until the callback runs, is cancelled or the slot is disabled", Doc: "opaque pointer passed to callback; keep valid until run/cancel/disable"},
			},
		},
		{
			Name:      "VivaCancelAfterArgs",
			GoName:    "cancelAfterArgsC",
			Ownership: "owner, generation and token are values; safe to call from any thread with ctx == 0",
			Doc:       "Arguments of VIVA_OP_CANCEL_AFTER.",
			Size:      32,
			Fields: []Field{
				{Name: "size", CDecl: "uint32_t size", GoName: "Size", GoType: "uint32", Size: 4, Align: 4, Ownership: "caller sets sizeof(VivaCancelAfterArgs)", Doc: "sizeof(VivaCancelAfterArgs)"},
				{Name: "reserved", CDecl: "uint32_t reserved", GoName: "Reserved", GoType: "uint32", Size: 4, Align: 4, Ownership: "must be zero", Doc: "reserved"},
				{Name: "owner", CDecl: "uint64_t owner", GoName: "Owner", GoType: "uint64", Size: 8, Align: 8, Ownership: "value; the stable token given to viva_plugin_open", Doc: "stable owner token"},
				{Name: "generation", CDecl: "uint64_t generation", GoName: "Generation", GoType: "uint64", Size: 8, Align: 8, Ownership: "value; the generation given to viva_plugin_open", Doc: "lifecycle generation"},
				{Name: "token", CDecl: "uint64_t token", GoName: "Token", GoType: "uint64", Size: 8, Align: 8, Ownership: "value; token returned by VIVA_OP_AFTER", Doc: "deferred callback token"},
			},
		},
	},
}

var animationFlags = Spec{
	Consts: []Const{
		{Name: "VIVA_ANIMATE_NEXT_FRAME", GoName: "animateNextFrame", Value: 0, Doc: "one callback on the next painted frame"},
		{Name: "VIVA_ANIMATE_DURATION", GoName: "animateDuration", Value: 1, Doc: "callback on every painted frame until duration_ns elapses"},
		{Name: "VIVA_ANIMATION_LIMIT", GoName: "animationLimit", Value: 256, Doc: "most animation keys retained per slot"},
	},
}

var animation = Spec{
	Ops: []Op{
		{
			Name:      "Animate",
			Const:     "VIVA_OP_ANIMATE",
			Code:      225,
			Args:      "VivaAnimateArgs",
			Ownership: "args is borrowed for the call only; callback and user are borrowed values that must stay valid until the animation finishes, its version changes, the slot stops declaring it, or the slot is disabled; the host never frees them",
			Callback:  "VivaAnimateCallback is called on the UI thread from the slot's paint hook, with the owner and generation it was declared with; for VIVA_ANIMATE_NEXT_FRAME it runs once on the next painted frame, and for VIVA_ANIMATE_DURATION it runs on each painted frame until elapsed_ns reaches duration_ns; it never runs while the slot is hidden, culled, disabled or the window is inactive, and a stale generation or unloaded plugin is never called",
			Dispatch:  "apiAnimate(ctx, args, callerThread)",
			Doc:       "Registers a frame callback for the next painted frame or a duration-based animation driven by the host frame loop; omitting it from a later draw cancels it, and hidden, inactive and disabled slots are never woken.",
			Target: Target{
				Package: "github.com/vivaui/viva/capi",
				Symbol:  "Instance",
				Method:  "registerAnimation",
				Params:  []string{"uint64", "github.com/vivaui/viva/capi.animateArgs"},
				Results: []string{"int32"},
			},
		},
	},
	Structs: []Struct{
		{
			Name:      "VivaAnimateArgs",
			GoName:    "animateArgsC",
			Ownership: "args is borrowed for the call only; callback and user are borrowed values that must stay valid until the animation finishes, its version changes, the slot stops declaring it, or the slot is disabled; the host never frees them and drops them on completion, version change, pruning or disable; a new key past the per-slot limit of 256 returns VIVA_ERR_LIMIT while existing keys remain updatable and pruned or disabled entries free capacity",
			Doc:       "Arguments of VIVA_OP_ANIMATE. mode selects a next-frame callback or a duration animation; version identifies the animation instance. The host keeps callback and user while the animation is active, never after it finishes, its version changes, the slot stops declaring it, or the slot is disabled.",
			Size:      48,
			Fields: []Field{
				{Name: "size", CDecl: "uint32_t size", GoName: "Size", GoType: "uint32", Size: 4, Align: 4, Ownership: "caller sets sizeof(VivaAnimateArgs)", Doc: "sizeof(VivaAnimateArgs)"},
				{Name: "key", CDecl: "uint32_t key", GoName: "Key", GoType: "uint32", Size: 4, Align: 4, Ownership: "value; animation slot key within the slot", Doc: "animation slot key; the same key resumes one animation"},
				{Name: "mode", CDecl: "uint32_t mode", GoName: "Mode", GoType: "uint32", Size: 4, Align: 4, Ownership: "value; VIVA_ANIMATE_NEXT_FRAME or VIVA_ANIMATE_DURATION", Doc: "VIVA_ANIMATE_NEXT_FRAME fires once on the next painted frame; VIVA_ANIMATE_DURATION fires on each painted frame until duration_ns"},
				{Name: "reserved", CDecl: "uint32_t reserved", GoName: "Reserved", GoType: "uint32", Size: 4, Align: 4, Ownership: "must be zero; non-zero is rejected", Doc: "reserved; must be zero"},
				{Name: "version", CDecl: "uint64_t version", GoName: "Version", GoType: "uint64", Size: 8, Align: 8, Ownership: "value; changing it starts a fresh animation for this key", Doc: "animation version; the same version keeps its progress, a different version restarts it"},
				{Name: "duration_ns", CDecl: "uint64_t duration_ns", GoName: "DurationNS", GoType: "uint64", Size: 8, Align: 8, Ownership: "value; required in 1..INT64_MAX for VIVA_ANIMATE_DURATION, ignored for VIVA_ANIMATE_NEXT_FRAME", Doc: "duration in nanoseconds for VIVA_ANIMATE_DURATION"},
				{Name: "callback", CDecl: "VivaAnimateCallback callback", GoName: "Callback", GoType: "uintptr", Size: 8, Align: 8, Ownership: "borrowed; must remain mapped until the animation finishes, its version changes, the slot stops declaring it, or the slot is disabled; the host never calls it after that", Doc: "frame/animation callback; NULL is rejected"},
				{Name: "user", CDecl: "void *user", GoName: "User", GoType: "uintptr", Size: 8, Align: 8, Ownership: "borrowed; passed to callback; must stay valid for the animation's lifetime and is never freed by the host", Doc: "opaque pointer passed to callback"},
			},
		},
	},
}
