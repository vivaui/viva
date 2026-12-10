//go:build !js

package reloadwire

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"testing"

	"github.com/vivaui/viva/gfx"
)

func TestProportionalFaceWireUsesDefinitionsAcrossProcesses(t *testing.T) {
	const primary, fallback = "Wire Parent Prose", "Wire Parent CJK"
	if os.Getenv("VIVA_FONT_FACE_WIRE_CHILD") == "1" {
		for index := range 64 {
			gfx.FontFamily(fmt.Sprintf("Child font %d", index))
		}
		data, err := io.ReadAll(os.Stdin)
		if err != nil {
			t.Fatal(err)
		}
		decoded, err := decodeCanvas(data)
		if err != nil {
			t.Fatal(err)
		}
		var canvas gfx.Canvas
		ApplyCanvas(&canvas, decoded)
		text, ok := canvas.HitText(&canvas.Hits()[0])
		for _, face := range []gfx.FontFace{canvas.Texts()[0].Style.Face, text.Face} {
			if !ok || gfx.FontFamilyName(face) != primary || !slices.Equal(gfx.FontFallbacks(face), []string{fallback}) {
				t.Fatalf("receiver interpreted the sender's registry ID: name=%q fallbacks=%q", gfx.FontFamilyName(face), gfx.FontFallbacks(face))
			}
		}
		return
	}
	face := gfx.FontStack(gfx.FontFamily(primary), fallback)
	var canvas gfx.Canvas
	canvas.Label("prose", gfx.Rect{Width: 100, Height: 20}, gfx.TextStyle{Size: 14, Face: face})
	canvas.HitWithOptions(gfx.Item(1), gfx.Rect{Width: 100, Height: 20}, "prose", gfx.HitOptions{Role: gfx.RoleTextField, TextFace: face})
	data, err := encodeCanvas(CaptureCanvas(&canvas))
	if err != nil {
		t.Fatal(err)
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	child := exec.Command(executable, "-test.run=^TestProportionalFaceWireUsesDefinitionsAcrossProcesses$", "-test.count=1")
	child.Env = append(os.Environ(), "VIVA_FONT_FACE_WIRE_CHILD=1")
	child.Stdin = bytes.NewReader(data)
	if output, err := child.CombinedOutput(); err != nil {
		t.Fatalf("independent receiver: %v\n%s", err, output)
	}
}
