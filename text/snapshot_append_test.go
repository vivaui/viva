package text

import (
	"strings"
	"testing"
)

// Reading the immutable snapshot after every append should not add another
// allocation per key over recording the edits themselves.
func TestAppendSnapshotsAmortizeCopies(t *testing.T) {
	base := strings.Repeat("界", 8192)
	measure := func(read bool) float64 {
		e := NewEditor(base)
		return testing.AllocsPerRun(100, func() {
			e.Insert("文")
			if read && !strings.HasSuffix(e.String(), "文") {
				t.Fatal("snapshot lost appended text")
			}
		})
	}
	edits, withSnapshots := measure(false), measure(true)
	if withSnapshots > edits {
		t.Fatalf("reading each append allocated %g per key, editing alone %g", withSnapshots, edits)
	}
}

func TestPublishedSnapshotsSurviveEditsAndFollow(t *testing.T) {
	e := NewEditor("a")
	var held, expected []string
	check := func(want string) {
		t.Helper()
		held = append(held, e.String())
		expected = append(expected, want)
		for i, got := range held {
			if got != expected[i] {
				t.Fatalf("snapshot %d = %q, want %q", i, got, expected[i])
			}
		}
	}
	check("a")
	e.Insert("中")
	check("a中")
	e.Insert("😄")
	check("a中😄")
	e.DeleteBackward()
	check("a中")
	e.Insert("😺")
	check("a中😺")
	e.SetMarkedText("pin", Range{Start: 3, End: 3})
	check("a中😺pin")
	if e.CommittedString() != "a中😺" || !e.CancelComposition() {
		t.Fatal("preedit changed committed text")
	}
	check("a中😺")
	e.Insert("e\u0301")
	check("a中😺e\u0301")
	if !e.Follow("b中😺e\u0301") {
		t.Fatal("Follow failed")
	}
	e.MoveTo(e.RuneCount(), false)
	e.Insert("!")
	check("b中😺e\u0301!")
	if !e.Undo() {
		t.Fatal("Undo failed")
	}
	check("b中😺e\u0301")
	if !e.Redo() {
		t.Fatal("Redo failed")
	}
	check("b中😺e\u0301!")
	e.MoveTo(1, false)
	e.Insert("xyz")
	e.MoveTo(e.RuneCount(), false)
	e.Insert("。")
	check("bxyz中😺e\u0301!。")
	e.Wipe()
	check("")
}

// A reader keeps snapshots until the end of a burst. Include the first copy.
func BenchmarkAppendSnapshots(b *testing.B) {
	base := strings.Repeat("a中", 1<<18)
	e := NewEditor(base)
	var snapshots [32]string
	b.ReportAllocs()
	for b.Loop() {
		for i := range snapshots {
			e.Insert("文")
			snapshots[i] = e.String()
		}
		if len(snapshots[0]) != len(base)+3 || len(snapshots[31]) != len(base)+96 {
			b.Fatal("lost text")
		}
		b.StopTimer()
		if !e.Follow(base) {
			b.Fatal("restore")
		}
		b.StartTimer()
	}
}

// Keep previously returned strings live while the editor appends, shrinks,
// replaces, and crosses its leaf and builder capacity boundaries.
func FuzzPublishedSnapshots(f *testing.F) {
	f.Add([]byte{0, 0, 0, 1, 0, 0, 2, 0, 3, 0, 5, 0, 4, 6, 0, 0})
	f.Add([]byte{0, 6, 0, 7, 1, 2, 3, 4, 0, 0, 5})
	f.Fuzz(func(t *testing.T, ops []byte) {
		if len(ops) > 100 {
			return
		}
		e := NewEditor(strings.Repeat("x", 2047))
		var held, expected []string
		for _, op := range ops {
			switch op % 8 {
			case 0:
				e.MoveTo(e.RuneCount(), false)
				e.Insert("中")
			case 1:
				e.DeleteBackward()
			case 2:
				e.Undo()
			case 3:
				e.Redo()
			case 4:
				e.MoveTo(0, false)
				e.Insert("a")
			case 5:
				e.SetMarkedText("😺", Range{})
				e.CancelComposition()
			case 6:
				e.Follow("é" + strings.Repeat("a", int(op)*8))
			case 7:
				e.Paste(strings.Repeat("x", 513))
			}
			if op&8 == 0 {
				held = append(held, e.String())
				expected = append(expected, e.runes.String())
			}
		}
		for i, snapshot := range held {
			if snapshot != expected[i] {
				t.Fatalf("snapshot %d changed after %x", i, ops)
			}
		}
	})
}
