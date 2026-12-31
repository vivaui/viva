package windows

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
)

// TestSetClipboardWithSequenceMatchesRealClipboard verifies that with an active
// owner window the returned sequence matches GetClipboardSequenceNumber after
// CloseClipboard synthesizes legacy formats, and advances on each write.
func TestSetClipboardWithSequenceMatchesRealClipboard(t *testing.T) {
	_ = columnClipboardWindow(t)
	before := ClipboardSequence()
	textSeq, err := SetClipboardTextWithSequence("viva-sequence-test")
	if err != nil {
		t.Fatal(err)
	}
	if textSeq == 0 || textSeq == before || textSeq != ClipboardSequence() {
		t.Fatalf("textSeq = %d (before=%d, current=%d), want new matching sequence", textSeq, before, ClipboardSequence())
	}

	picture := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	picture.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 255})
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, picture); err != nil {
		t.Fatal(err)
	}
	imageSeq, err := SetClipboardImageWithSequence(encoded.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if imageSeq == 0 || imageSeq == textSeq || imageSeq != ClipboardSequence() {
		t.Fatalf("imageSeq = %d (textSeq=%d, current=%d), want new matching sequence", imageSeq, textSeq, ClipboardSequence())
	}

	// Without an owner window, a post-close sequence change cannot prove
	// ownership and must fail closed with 0.
	previous := active.Swap(nil)
	t.Cleanup(func() { active.Store(previous) })
	ownerlessSeq, err := SetClipboardTextWithSequence("viva-ownerless-test")
	if err != nil {
		t.Fatal(err)
	}
	if ownerlessSeq != 0 {
		t.Fatalf("ownerlessSeq = %d, want 0 when CloseClipboard moves sequence without an owner window", ownerlessSeq)
	}
}
