//go:build darwin || linux || windows

package capi_test

import (
	"path/filepath"
	"runtime"
	"testing"

	"github.com/vivaui/viva/capi"
	"github.com/vivaui/viva/ui"
)

// Every declaration consumes its own modifiers before invoking child callbacks.
// The C callback checks the decorated element's dimensions, so drawing a child
// or the following sibling cannot satisfy the assertion.
func TestDataViewsConsumeDeclarationInputs(t *testing.T) {
	root, err := filepath.Abs(".")
	if err != nil {
		t.Fatal(err)
	}
	name := "inputs.so"
	if runtime.GOOS == "darwin" {
		name = "inputs.dylib"
	} else if runtime.GOOS == "windows" {
		name = "inputs.dll"
	}
	path, err := compileClient(root, t.TempDir(), "viva_declaration_inputs_client.c", name)
	if err != nil {
		t.Fatal(err)
	}
	lib, err := openLibrary(path)
	if err != nil {
		t.Fatal(err)
	}
	defer lib.close()
	configure, err := lib.symbol("configure")
	if err != nil {
		t.Fatal(err)
	}
	result, err := lib.symbol("result")
	if err != nil {
		t.Fatal(err)
	}
	for kind, label := range []string{"scroll", "list", "tree", "table", "custom-layout"} {
		for mode, suffix := range []string{"draw-with-child", "tooltip-rejected", "draw-empty-children", "draw-malformed-declaration", "tooltip-empty-children"} {
			t.Run(label+"/"+suffix, func(t *testing.T) {
				slot, err := capi.Mount(lib.entry)
				if err != nil {
					t.Fatal(err)
				}
				defer slot.Close()
				callPlugin(configure, slot.InstancePointer(), uint64(kind), uint64(mode))
				_ = openPageView(t, func() { ui.Column().Fill().Children(func() { slot.Draw() }) })
				if !slot.Active() {
					t.Fatal("declaration failed or leaked a pending input")
				}
				if mode == 1 || mode == 3 || mode == 4 {
					if got := callPlugin(result, slot.InstancePointer(), 0, 0); got != 0 {
						t.Fatalf("rejected declaration leaked draw: %d", got)
					}
				} else {
					if got := callPlugin(result, slot.InstancePointer(), 0, 0); got <= 0 {
						t.Fatal("draw callback did not run")
					}
					if got := callPlugin(result, slot.InstancePointer(), 1, 0); got != 0 {
						t.Fatalf("draw applied to child/sibling: %d", got)
					}
				}
			})
		}
	}
}
