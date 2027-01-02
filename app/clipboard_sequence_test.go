//go:build darwin || windows || linux

package app

import "testing"

func TestSetClipboardWithSequenceReturnsDriverSequence(t *testing.T) {
	driver, err := NewDriver(Config{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()

	before := ClipboardSequence()
	textSeq, err := SetClipboardTextWithSequence("hello")
	if err != nil {
		t.Fatal(err)
	}
	if textSeq == 0 || textSeq == before || textSeq != ClipboardSequence() {
		t.Fatalf("textSeq = %d (before=%d, current=%d), want new matching sequence", textSeq, before, ClipboardSequence())
	}

	if seq, err := SetClipboardTextWithSequence("bad\x00text"); err == nil || seq != 0 {
		t.Fatalf("NUL text returned seq=%d, err=%v; want 0 and error", seq, err)
	}

	picture := clipboardPicturePNG(t, 2, 2)
	imageSeq, err := SetClipboardImageWithSequence(picture)
	if err != nil {
		t.Fatal(err)
	}
	if imageSeq == 0 || imageSeq == textSeq || imageSeq != ClipboardSequence() {
		t.Fatalf("imageSeq = %d (textSeq=%d, current=%d), want new matching sequence", imageSeq, textSeq, ClipboardSequence())
	}

	if seq, err := SetClipboardImageWithSequence([]byte("not a png")); err == nil || seq != 0 {
		t.Fatalf("invalid PNG returned seq=%d, err=%v; want 0 and error", seq, err)
	}

	if seq, wrote, err := SetClipboardTextIfSequence("stale", imageSeq-1); err != nil || wrote || seq != 0 {
		t.Fatalf("stale text write returned seq=%d, wrote=%v, err=%v; want 0, false, nil", seq, wrote, err)
	}
	if got := driver.ClipboardImage(); len(got) != len(picture) {
		t.Fatalf("stale text write replaced image: got %d bytes, want %d", len(got), len(picture))
	}
	if seq, wrote, err := SetClipboardTextIfSequence("fresh", imageSeq); err != nil || !wrote || seq == 0 || seq != ClipboardSequence() {
		t.Fatalf("matching text write returned seq=%d, wrote=%v, err=%v (current=%d)", seq, wrote, err, ClipboardSequence())
	}
	if seq, wrote, err := SetClipboardImageIfSequence(picture, textSeq); err != nil || wrote || seq != 0 {
		t.Fatalf("stale image write returned seq=%d, wrote=%v, err=%v; want 0, false, nil", seq, wrote, err)
	}
	if got := driver.Clipboard(); got != "fresh" {
		t.Fatalf("stale image write replaced text: got %q, want %q", got, "fresh")
	}
	if seq, wrote, err := SetClipboardImageIfSequence(picture, ClipboardSequence()); err != nil || !wrote || seq == 0 || seq != ClipboardSequence() {
		t.Fatalf("matching image write returned seq=%d, wrote=%v, err=%v (current=%d)", seq, wrote, err, ClipboardSequence())
	}
}
