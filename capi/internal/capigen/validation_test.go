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

func TestHelperInitializersFollowWhitelistFieldOrder(t *testing.T) {
	spec := abi.Whitelist
	spec.Structs = append([]abi.Struct(nil), abi.Whitelist.Structs...)
	idx := -1
	for i, s := range spec.Structs {
		if s.Name == "VivaBoxArgs" {
			idx = i
			break
		}
	}
	if idx < 0 {
		t.Fatal("VivaBoxArgs not found")
	}
	// Swap grow and gap (same size and alignment) and verify the generated
	// C initializer follows the whitelist order instead of silently misaligning.
	fields := append([]abi.Field(nil), spec.Structs[idx].Fields...)
	fields[2], fields[3] = fields[3], fields[2]
	spec.Structs[idx].Fields = fields

	files, err := Render(spec)
	if err != nil {
		t.Fatalf("Render with reordered fields: %v", err)
	}
	header := string(files[HeaderPath])
	want := "VivaBoxArgs args = {(uint32_t)sizeof(VivaBoxArgs), key, gap, grow, children, user};"
	if !strings.Contains(header, want) {
		t.Fatalf("reordered VivaBoxArgs initializer not found; want %q", want)
	}
}

func TestHelperInitializersRejectFieldDriftAndRawInit(t *testing.T) {
	spec := abi.Whitelist
	spec.Structs = append([]abi.Struct(nil), abi.Whitelist.Structs...)
	for i, s := range spec.Structs {
		if s.Name == "VivaLeafArgs" {
			fields := append([]abi.Field(nil), s.Fields...)
			fields[1].Name = "renamed_reserved"
			spec.Structs[i].Fields = fields
			break
		}
	}
	if err := Validate(spec); err == nil || !strings.Contains(err.Error(), "renamed_reserved") {
		t.Fatalf("expected missing helper field error, got %v", err)
	}
	if _, err := expandHelperTemplate("VivaLeafArgs args = {8, 0};", map[string]layoutStruct{}); err == nil {
		t.Fatal("expected raw positional struct initializer to be rejected")
	}
}

func TestRenderedHeaderC99OwnershipAnd64BitConstraints(t *testing.T) {
	files, err := Render(abi.Whitelist)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	header := string(files[HeaderPath])
	for _, needle := range []string{
		"uint32_t build_id; /* build id; value; must equal VIVA_BUILD_ID */",
		"uint32_t reserved; /* reserved; must be zero */",
		" * Ownership: ",
		" * Callback: ",
		`VIVA_STATIC_ASSERT(sizeof(void *) == 8,`,
		"typedef char VIVA_STATIC_ASSERT_JOIN(",
		"struct VivaKeyEvent {",
	} {
		if !strings.Contains(header, needle) {
			t.Errorf("header missing %q", needle)
		}
	}
	if strings.Contains(header, "typedef struct VivaKeyEvent {") {
		t.Error("header redefines typedef VivaKeyEvent (breaks C99)")
	}
	const wantTag = "//go:build (darwin || linux || windows) && (amd64 || arm64 || loong64)"
	for _, path := range []string{ABIPath, DispatchPath} {
		if !strings.Contains(string(files[path]), wantTag) {
			t.Errorf("%s missing 64-bit build tag %q", path, wantTag)
		}
	}
}
