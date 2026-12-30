//go:build darwin || linux || windows

package capi_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vivaui/viva/capi"
	"github.com/vivaui/viva/capi/internal/abi"
	"github.com/vivaui/viva/capi/internal/capigen"
)

// TestGeneratedFilesAreDeterministicAndCurrent checks the two generation runs
// produce the same bytes, that the committed header/dispatch/assertions are
// those bytes, and that the whitelist's Go binding targets still type-check.
func TestGeneratedFilesAreDeterministicAndCurrent(t *testing.T) {
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	if err := capigen.Validate(abi.Whitelist); err != nil {
		t.Fatalf("whitelist: %v", err)
	}
	first, err := capigen.Render(abi.Whitelist)
	if err != nil {
		t.Fatalf("first render: %v", err)
	}
	second, err := capigen.Render(abi.Whitelist)
	if err != nil {
		t.Fatalf("second render: %v", err)
	}
	if !capigen.Equal(first, second) {
		t.Fatal("two generations produced different bytes")
	}
	if len(first) != 3 {
		t.Fatalf("generated %d files, want 3", len(first))
	}
	for _, rel := range capigen.SortedPaths(first) {
		have, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		if !bytes.Equal(have, first[rel]) {
			t.Fatalf("%s is stale; run `go run ./capi/cmd/capigen -root .`", rel)
		}
	}
	if err := capigen.CheckTargets(abi.Whitelist); err != nil {
		t.Fatalf("Go binding targets: %v", err)
	}
}

func TestWhitelistRejectsIncompleteLayout(t *testing.T) {
	bad := abi.Whitelist
	bad.Structs = append([]abi.Struct(nil), abi.Whitelist.Structs...)
	bad.Structs[1].Size++
	if err := capigen.Validate(bad); err == nil || !strings.Contains(err.Error(), "lays out to") {
		t.Fatalf("Validate accepted a mismatched struct size: %v", err)
	}

	bad = abi.Whitelist
	bad.Structs = append([]abi.Struct(nil), abi.Whitelist.Structs...)
	bad.Structs[0].Fields = append([]abi.Field(nil), abi.Whitelist.Structs[0].Fields...)
	bad.Structs[0].Fields[0].Ownership = ""
	if err := capigen.Validate(bad); err == nil || !strings.Contains(err.Error(), "ownership") {
		t.Fatalf("Validate accepted a field without an ownership rule: %v", err)
	}
}

func TestTypeCheckRejectsUnknownBindingTarget(t *testing.T) {
	bad := abi.Whitelist
	bad.Ops = append([]abi.Op(nil), abi.Whitelist.Ops...)
	bad.Ops[0].Target.Symbol = "NoSuchBindingTarget"
	if err := capigen.CheckTargets(bad); err == nil || !strings.Contains(err.Error(), "NoSuchBindingTarget") {
		t.Fatalf("CheckTargets accepted an unknown target: %v", err)
	}

	badDispatch := abi.Whitelist
	badDispatch.Ops = append([]abi.Op(nil), abi.Whitelist.Ops...)
	badDispatch.Ops[0].Dispatch = "apiNoSuchHandler(ctx, args)"
	if err := capigen.CheckTargets(badDispatch); err == nil || !strings.Contains(err.Error(), "apiNoSuchHandler") {
		t.Fatalf("CheckTargets accepted an unknown dispatch handler: %v", err)
	}
}

func setPluginHeader(t *testing.T, major, minor, build, size uint32) {
	t.Helper()
	abiWord := uint64(major) | uint64(minor)<<32
	buildSize := uint64(build) | uint64(size)<<32
	if st := callPlugin(clientSym(t, "viva_client_set_plugin_header"), 0, abiWord, buildSize); st != 0 {
		t.Fatalf("set plugin header: status %s", capi.Status(st))
	}
}

func setPluginFeatures(t *testing.T, features uint64) {
	t.Helper()
	if st := callPlugin(clientSym(t, "viva_client_set_plugin_features"), 0, features, 0); st != 0 {
		t.Fatalf("set plugin features: status %s", capi.Status(st))
	}
}

func resetPluginHeader(t *testing.T) {
	t.Helper()
	if st := callPlugin(clientSym(t, "viva_client_reset_plugin_header"), 0, 0, 0); st != 0 {
		t.Fatalf("reset plugin header: status %s", capi.Status(st))
	}
}

// TestIncompatiblePluginBuildRejected: the host refuses a plugin table whose
// ABI major/minor/build id, table size or required feature set does not match
// this build, and reports why.
func TestIncompatiblePluginBuildRejected(t *testing.T) {
	t.Cleanup(func() { resetPluginHeader(t) })
	for _, tc := range []struct {
		name     string
		major    uint32
		minor    uint32
		build    uint32
		size     uint32
		features uint64
		want     string
	}{
		{name: "major", major: 2, minor: 1, build: 3, size: 48, want: "ABI major"},
		{name: "minor", major: 1, minor: 2, build: 3, size: 48, want: "ABI minor"},
		{name: "ambiguous build 1 layouts", major: 1, minor: 1, build: 1, size: 48, want: "plugin build id 1, host 3"},
		{name: "read-only build 2 text", major: 1, minor: 1, build: 2, size: 48, want: "plugin build id 2, host 3"},
		{name: "truncated table", major: 1, minor: 1, build: 3, size: 40, want: "plugin table is 40 bytes"},
		{name: "feature", major: 1, minor: 1, build: 3, size: 48, features: 1 << 3, want: "host features"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resetPluginHeader(t)
			setPluginHeader(t, tc.major, tc.minor, tc.build, tc.size)
			setPluginFeatures(t, tc.features)
			slot, err := capi.Mount(clientLib.entry)
			if err == nil {
				_ = slot.Close()
				t.Fatal("Mount accepted an incompatible plugin build")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Mount error = %q, want it to mention %q", err, tc.want)
			}
		})
	}
}

// TestTruncatedArgsRejected: a plugin argument struct shorter than the
// operation's contract is refused with INVALID_ARG instead of being read as
// zeroes, and the slot keeps working afterwards.
func TestTruncatedArgsRejected(t *testing.T) {
	slot := mount(t, 1, 0)
	if st := callPlugin(clientSym(t, "viva_client_set_truncated_probe"), slot.InstancePointer(), 1, 0); st != 0 {
		t.Fatalf("set truncated probe: status %s", capi.Status(st))
	}
	h := &host{slots: []*capi.Instance{slot}}
	driver := openPage(t, h.View)
	snap := driver.Snapshot()
	if !hasLabel(snap, "C: tasks") {
		t.Fatalf("normal declaration missing: %v", labels(snap))
	}
	for i, name := range []string{"box", "text", "button", "redraw"} {
		got := callPlugin(clientSym(t, "viva_client_truncated_status"), slot.InstancePointer(), uint64(i), 0)
		if got != int32(capi.StatusInvalidArg) {
			t.Fatalf("truncated %s args returned %s, want INVALID_ARG", name, capi.Status(got))
		}
	}
	if !slot.Active() {
		t.Fatal("slot became inactive after rejected truncated args")
	}
}
