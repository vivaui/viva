package capigen

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vivaui/viva/capi/internal/abi"
)

func TestRegisteredModules(t *testing.T) {
	first, err := Render(abi.Whitelist)
	if err != nil {
		t.Fatal(err)
	}
	second, err := Render(abi.Whitelist)
	if err != nil {
		t.Fatal(err)
	}
	if !Equal(first, second) {
		t.Fatal("module rendering is not deterministic")
	}
	// The checked-in ABI fixes all three declaration orders and helper order.
	for _, path := range []string{HeaderPath, ABIPath, DispatchPath} {
		want, err := os.ReadFile(filepath.Join("../../..", path))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(first[path], want) {
			t.Errorf("registered modules do not reproduce %s", path)
		}
	}
	for _, op := range abi.Whitelist.Ops {
		if n := strings.Count(declarationHelpers, op.Const+","); n != 1 {
			t.Errorf("%s has %d helper calls, want one", op.Const, n)
		}
	}
}

func TestDuplicateDeclarations(t *testing.T) {
	w := abi.Whitelist
	for _, kind := range []string{"operation", "struct", "constant"} {
		spec := w
		switch kind {
		case "operation":
			spec.Ops = []abi.Op{w.Ops[0], w.Ops[0]}
		case "struct":
			spec.Structs = []abi.Struct{w.Structs[0], w.Structs[0]}
		case "constant":
			spec.Consts = []abi.Const{w.Consts[0], w.Consts[0]}
		}
		if err := Validate(spec); err == nil || !strings.Contains(err.Error(), kind) {
			t.Errorf("expected duplicate %s error, got %v", kind, err)
		}
	}
}
