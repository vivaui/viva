package base_test

import (
	"testing"
	"time"

	. "github.com/vivaui/viva/base"
	"github.com/vivaui/viva/gfx"
)

// Taking a row out of a list slides the rows below it up instead of letting them
// jump, and a row's place is measured without the scroll.
func TestListGlideSlidesRowsAfterOneIsRemoved(t *testing.T) {
	theme := gfx.LightTheme()
	page := NewPage(PageConfig{Theme: &theme})
	canvas := testCanvas()
	now := time.Duration(0)
	canvas.SetClock(func() time.Duration { return now })
	var list ListState
	list.Key = func(i int) int { return i + 1 }
	list.Glide = gfx.Motion{Duration: 100 * time.Millisecond, Easing: gfx.EaseLinear}
	rows := 3
	var second float32
	var secondID gfx.ID
	draw := func(c C) {
		Column(c).Fill().Children(func() {
			List(c, &list, rows, func(row ListRow) {
				row.Element.Height(40).Background(gfx.Color{Red: 1, Alpha: 1})
				if row.Key == 2 {
					secondID = row.ID
				}
			}).Grow(1).MinHeight(0)
		})
	}
	bounds := gfx.Rect{Width: 200, Height: 300}
	frame := func(at time.Duration) float32 {
		now = at
		canvas.Reset()
		canvas.BeginFrame()
		page.Draw(canvas, bounds, draw)
		canvas.EndFrame()
		second = 0
		for _, hit := range canvas.Hits() {
			if hit.ID == secondID {
				second = hit.Bounds.Y
			}
		}
		return second
	}
	frame(0)
	start := frame(10 * time.Millisecond)
	if start != 40 {
		t.Fatalf("second row at %v, want 40", start)
	}
	// Remove the first row: the old second row is now the first and the layout
	// puts it at 0, but the eye still sees it at 40.
	rows = 2
	list.Key = func(i int) int { return i + 2 }
	if got := frame(time.Second); got != 40 {
		t.Fatalf("frame after removal = %v, want the old place 40", got)
	}
	if got := frame(time.Second + 50*time.Millisecond); got <= 0 || got >= 40 || !canvas.Animating() {
		t.Fatalf("halfway = %v animating=%v, want between 0 and 40", got, canvas.Animating())
	}
	if got := frame(2 * time.Second); got != 0 || canvas.Animating() {
		t.Fatalf("arrived = %v animating=%v", got, canvas.Animating())
	}
}

// glideRig is a vertical list of 40 pixel rows that glides, painted at a clock the
// test moves. rows are the keys shown top to bottom.
type glideRig struct {
	page   *Page
	canvas *gfx.Canvas
	list   ListState
	keys   []int
	now    time.Duration
	ids    map[int]gfx.ID
}

func newGlideRig(keys ...int) *glideRig {
	theme := gfx.LightTheme()
	rig := &glideRig{page: NewPage(PageConfig{Theme: &theme}), canvas: testCanvas(), keys: keys, ids: map[int]gfx.ID{}}
	rig.canvas.SetClock(func() time.Duration { return rig.now })
	rig.list.Key = func(i int) int { return rig.keys[i] }
	rig.list.Glide = gfx.Motion{Duration: 100 * time.Millisecond, Easing: gfx.EaseLinear}
	return rig
}

// frame paints at time at and returns, for each key, the pixels of that row's
// background that are painted: the top and the bottom edge the eye sees.
func (rig *glideRig) frame(at time.Duration) map[int][2]float32 {
	rig.now = at
	rig.canvas.Reset()
	rig.canvas.BeginFrame()
	rig.page.Draw(rig.canvas, gfx.Rect{Width: 200, Height: 400}, func(c C) {
		Column(c).Fill().Children(func() {
			List(c, &rig.list, len(rig.keys), func(row ListRow) {
				row.Element.Height(40).Background(gfx.Color{Red: float32(row.Key) / 10, Alpha: 1})
				rig.ids[row.Key] = row.ID
			}).Grow(1).MinHeight(0)
		})
	})
	rig.canvas.EndFrame()
	// What the eye sees of a row is its background as painted, cut by the clip it
	// was painted under. Each row has its own colour, which names it.
	shown := map[int][2]float32{}
	for _, rectangle := range rig.canvas.Rectangles() {
		key := int(rectangle.Color.Red*10 + 0.5)
		if _, ours := rig.ids[key]; !ours || rectangle.Bounds.Height != 40 {
			continue
		}
		top, bottom := rectangle.Bounds.Y, rectangle.Bounds.Y+rectangle.Bounds.Height
		if rectangle.HasClip {
			top, bottom = max(top, rectangle.ClipOf.Y), min(bottom, rectangle.ClipOf.Y+rectangle.ClipOf.Height)
		}
		if bottom <= top {
			continue // cut away entirely: nothing of it is seen
		}
		shown[key] = [2]float32{top, bottom}
	}
	return shown
}

// A row that comes in above rows that are still sliding down must not be painted
// over them: it shows down to where the next row is, and grows as that row moves.
// This is a group opening in a list of groups and hosts.
func TestListGlideRevealsARowThatComesInInsteadOfRunningOverTheRowsBelow(t *testing.T) {
	rig := newGlideRig(1, 9)
	rig.frame(0)
	rig.frame(10 * time.Millisecond)
	// Rows 2 and 3 come in between: row 9 is laid out 80 below where it is seen.
	rig.keys = []int{1, 2, 3, 9}
	first := rig.frame(time.Second)
	if first[9][0] != 40 {
		t.Fatalf("row 9 starts at %v, want the old place 40", first[9][0])
	}
	for _, key := range []int{2, 3} {
		if seen, ok := first[key]; ok {
			t.Fatalf("row %d shows %v before anything has moved, want none of it", key, seen)
		}
	}
	// Half way through, row 9 is 40 down and has opened room for row 2 only.
	middle := rig.frame(time.Second + 50*time.Millisecond)
	if !rig.canvas.Animating() {
		t.Fatal("the slide is not animating")
	}
	if got := middle[2][1] - middle[2][0]; got <= 1 || got > 40.5 {
		t.Fatalf("row 2 shows %v pixels half way, want some of 40", got)
	}
	if _, ok := middle[3]; ok {
		t.Fatalf("row 3 shows %v before the room for it has opened", middle[3])
	}
	for _, key := range []int{2, 3} {
		if seen, ok := middle[key]; ok && seen[1] > middle[9][0]+0.5 {
			t.Fatalf("row %d reaches %v, over row 9 at %v", key, seen[1], middle[9][0])
		}
	}
	end := rig.frame(2 * time.Second)
	if rig.canvas.Animating() {
		t.Fatal("the slide did not end")
	}
	for key, want := range map[int][2]float32{1: {0, 40}, 2: {40, 80}, 3: {80, 120}, 9: {120, 160}} {
		if end[key] != want {
			t.Fatalf("row %d ends at %v, want %v", key, end[key], want)
		}
	}
}

// Rows that were already there slide with the rows around them and keep all of
// themselves: only a row that came in is held to the room that has opened.
func TestListGlideKeepsWholeTheRowsThatWereAlreadyThere(t *testing.T) {
	rig := newGlideRig(1, 2, 3)
	rig.frame(0)
	rig.frame(10 * time.Millisecond)
	rig.keys = []int{1, 3, 2} // 2 and 3 change places
	rig.frame(time.Second)
	middle := rig.frame(time.Second + 50*time.Millisecond)
	for _, key := range []int{2, 3} {
		if got := middle[key][1] - middle[key][0]; got != 40 {
			t.Fatalf("row %d shows %v pixels while it slides past its neighbour, want all 40", key, got)
		}
	}
}

// A list at rest, and one whose canvas has no clock, are not held to anything.
func TestListGlideHoldsNothingAtRestOrWithoutAClock(t *testing.T) {
	rig := newGlideRig(1, 2, 3)
	rig.frame(0)
	rest := rig.frame(time.Second)
	for key, want := range map[int][2]float32{1: {0, 40}, 2: {40, 80}, 3: {80, 120}} {
		if rest[key] != want {
			t.Fatalf("row %d at rest is %v, want %v", key, rest[key], want)
		}
	}
	rig.canvas.SetReduceMotion(true)
	rig.keys = []int{1, 5, 2, 3}
	jumped := rig.frame(2 * time.Second)
	if jumped[5] != [2]float32{40, 80} || jumped[3] != [2]float32{120, 160} {
		t.Fatalf("under reduced motion rows are %v and %v, want them where the layout puts them", jumped[5], jumped[3])
	}
}

// Folding a group is the other way: the rows below slide up under rows that are
// leaving, and the rows that stay are not cut.
func TestListGlideKeepsTheRowsThatStayWhenRowsAboveThemGoAway(t *testing.T) {
	rig := newGlideRig(1, 2, 3, 9)
	rig.frame(0)
	rig.frame(10 * time.Millisecond)
	rig.keys = []int{1, 9}
	rig.frame(time.Second)
	middle := rig.frame(time.Second + 50*time.Millisecond)
	for _, key := range []int{1, 9} {
		if got := middle[key][1] - middle[key][0]; got != 40 {
			t.Fatalf("row %d shows %v pixels while rows fold away, want all 40", key, got)
		}
	}
}
