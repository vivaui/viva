package abi

import (
	"reflect"
	"testing"
)

func TestAssemblyPreservesRegistrationOrder(t *testing.T) {
	// Neither names nor opcodes are sorted. Preserve duplicates for Validate.
	z := Spec{Ops: []Op{{Name: "Z", Code: 9}}, Structs: []Struct{{Name: "Z"}}, Consts: []Const{{Name: "Z"}}}
	a := Spec{Ops: []Op{{Name: "A", Code: 1}}, Structs: []Struct{{Name: "A"}}, Consts: []Const{{Name: "A"}}}
	want := Spec{
		Ops:     []Op{z.Ops[0], a.Ops[0], z.Ops[0]},
		Structs: []Struct{z.Structs[0], a.Structs[0], z.Structs[0]},
		Consts:  []Const{z.Consts[0], a.Consts[0], z.Consts[0]},
	}
	if got := assemble(z, a, z); !reflect.DeepEqual(got, want) {
		t.Fatalf("unexpected assembly: %+v", got)
	}
}
