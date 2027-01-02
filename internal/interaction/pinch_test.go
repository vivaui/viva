package interaction

import (
	"testing"

	"github.com/vivaui/viva/gfx"
)

func TestPinchLocksTargetAtBeginAndDropsOrphans(t *testing.T) {
	var p Pinch
	if _, ok := p.Change(10, 20, 1.5, 0); ok {
		t.Fatal("orphan Change accepted without Begin")
	}
	if _, ok := p.End(); ok {
		t.Fatal("orphan End accepted without Begin")
	}
	if _, ok := p.Cancel(); ok {
		t.Fatal("Cancel on idle pinch reported active")
	}

	left := gfx.Item(1)
	if _, hadPrev := p.Begin(left, 30, 40, 1, gfx.ModifierControl); hadPrev {
		t.Fatal("first Begin reported a previous gesture")
	}
	if !p.Active() || p.Target() != left {
		t.Fatalf("active=%v target=%v, want true/%v", p.Active(), p.Target(), left)
	}
	target, ok := p.Change(150, 90, 1.75, 0)
	if !ok || target != left {
		t.Fatalf("Change target=%v ok=%v, want %v/true", target, ok, left)
	}
	target, ok = p.End()
	if !ok || target != left || p.Active() {
		t.Fatalf("End target=%v ok=%v active=%v", target, ok, p.Active())
	}
	if _, ok := p.End(); ok {
		t.Fatal("duplicate End accepted")
	}
}

func TestPinchCancelAndInterruptedBeginSynthesizeEnd(t *testing.T) {
	var p Pinch
	left, right := gfx.Item(1), gfx.Item(2)
	p.Begin(left, 10, 20, 1, 0)
	p.Change(35, 45, 2.25, gfx.ModifierShift)

	end, ok := p.Cancel()
	if !ok || p.Active() {
		t.Fatalf("Cancel ok=%v active=%v", ok, p.Active())
	}
	if end.Phase != gfx.PinchEnd || end.Target != left || end.X != 35 || end.Y != 45 || end.Scale != 2.25 || end.Delta != 1 || end.Modifiers != gfx.ModifierShift {
		t.Fatalf("Cancel event = %+v", end)
	}
	if _, ok := p.Change(40, 50, 2.5, 0); ok {
		t.Fatal("trailing Change after Cancel was not dropped")
	}
	if _, ok := p.End(); ok {
		t.Fatal("trailing End after Cancel was not dropped")
	}

	p.Begin(left, 12, 18, 1, 0)
	p.Change(14, 22, 1.4, 0)
	prev, hadPrev := p.Begin(right, 80, 90, 1, 0)
	if !hadPrev || prev.Phase != gfx.PinchEnd || prev.Target != left || prev.Scale != 1.4 || prev.Delta != 1 {
		t.Fatalf("interrupted Begin prev=%+v hadPrev=%v", prev, hadPrev)
	}
	if p.Target() != right {
		t.Fatalf("new Target = %v, want %v", p.Target(), right)
	}
}
