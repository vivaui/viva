package capigen

import (
	"strings"
	"testing"

	"github.com/vivaui/viva/capi/internal/abi"
)

func TestValidateConstantCollision(t *testing.T) {
	spec := abi.Whitelist
	spec.Consts = []abi.Const{{Name: spec.Ops[0].Const}}
	if err := Validate(spec); err == nil || !strings.Contains(err.Error(), spec.Ops[0].Const) {
		t.Fatalf("expected conflicting constant, got %v", err)
	}
}

func TestValidateOutputPointer(t *testing.T) {
	for _, out := range []string{"VivaUnknown *", "VivaInputState", "VivaInputState **", "uint32_t", "int32_t *", "void *"} {
		spec := abi.Whitelist
		spec.Ops = []abi.Op{spec.Ops[0]}
		spec.Ops[0].Out = out
		if err := Validate(spec); err == nil || !strings.Contains(err.Error(), out) {
			t.Errorf("expected invalid output %q, got %v", out, err)
		}
	}
}
