package framebuild

import (
	"math/rand/v2"
	"reflect"
	"slices"
	"strconv"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/internal/render"
)

// patchItem is one primitive of a made-up page.
type patchItem struct {
	kind   int
	x, y   float32
	color  float32
	value  string
	clip   bool
	radius float32
}

func paintItems(canvas *gfx.Canvas, items []patchItem) {
	canvas.Reset()
	for i := range items {
		item := &items[i]
		if item.clip {
			canvas.Clip(gfx.Rect{X: 20, Y: 20, Width: 160, Height: 120})
		}
		bounds, color := gfx.Rect{X: item.x, Y: item.y, Width: 40, Height: 16}, gfx.Color{Red: item.color, Alpha: 1}
		switch item.kind {
		case 0:
			canvas.Rounded(bounds, item.radius, color)
		case 1:
			canvas.Label(item.value, bounds, gfx.TextStyle{Size: 12, Color: color})
		case 2:
			canvas.RoundedBorder(bounds, item.radius, 1, color, gfx.Color{Blue: 1, Alpha: 1})
		case 3:
			canvas.Elevate(bounds, item.radius, gfx.ShadowSM)
		case 4:
			canvas.FillGradient(bounds, 0, 45, []gfx.GradientStop{{Color: color}, {Color: gfx.Color{Green: 1, Alpha: 1}, At: 1}})
		}
		if item.clip {
			canvas.Unclip()
		}
	}
}

func randomItem(random *rand.Rand) patchItem {
	return patchItem{
		kind: random.IntN(5), x: float32(random.IntN(220) - 20), y: float32(random.IntN(180) - 20),
		color: float32(random.IntN(4)) / 4, value: strconv.Itoa(random.IntN(3)), clip: random.IntN(2) == 0, radius: float32(random.IntN(3) * 2),
	}
}

// shown is what a frame draws, without the identities the scene gives it.
func shown(rectangles []render.Rectangle) []render.Rectangle {
	out := slices.Clone(rectangles)
	for i := range out {
		out[i].ID = 0
	}
	return out
}

// platformCopy is a renderer that uploads only what an update names.
type platformCopy struct {
	rectangles []render.Rectangle
	labels     []platform.TextLabel
}

func (p *platformCopy) consume(frame platform.Frame) {
	if frame.Update.Rebuild || len(p.rectangles) != len(frame.Rectangles) && frame.Update.Count == 0 {
		p.rectangles = slices.Clone(frame.Rectangles)
	} else {
		p.rectangles = append(p.rectangles, make([]render.Rectangle, max(0, len(frame.Rectangles)-len(p.rectangles)))...)[:len(frame.Rectangles)]
		copy(p.rectangles[frame.Update.First:], frame.Rectangles[frame.Update.First:frame.Update.First+frame.Update.Count])
	}
	if frame.TextLabels != nil {
		p.labels = slices.Clone(frame.TextLabels)
	}
}

// A frame patched from the paint before it is the frame built in full, and
// tells the platform everything that changed.
func TestPatchedFrameIsTheFrameBuiltInFull(t *testing.T) {
	patched := 0
	for seed := range uint64(60) {
		random := rand.New(rand.NewPCG(seed, 1))
		kept, plain := new(gfx.Canvas), new(gfx.Canvas)
		kept.KeepPrevious(true)
		patching, full := New(kept), New(plain)
		var screen platformCopy
		var items []patchItem
		for range 5 + random.IntN(20) {
			items = append(items, randomItem(random))
		}
		for step := range 120 {
			for range random.IntN(3) {
				if at := random.IntN(len(items)); random.IntN(3) == 0 {
					items[at] = randomItem(random)
				} else {
					items[at].color, items[at].value = float32(random.IntN(4))/4, strconv.Itoa(random.IntN(30))
				}
			}
			switch random.IntN(24) {
			case 0:
				items = append(items, randomItem(random))
			case 1:
				if len(items) > 1 {
					at := random.IntN(len(items))
					items = slices.Delete(items, at, at+1)
				}
			case 2:
				kept.SetPixelScale(float32(1 + step%2))
				plain.SetPixelScale(float32(1 + step%2))
			case 3:
				paintItems(kept, items[:len(items)/2]) // a paint that is not published
			case 4:
				kept.KeepPrevious(false)
				kept.KeepPrevious(true)
			}
			paintItems(kept, items)
			paintItems(plain, items)
			if _, _, ok := New(kept).patchPaint(); ok {
				t.Fatal("a builder that built nothing patched")
			}
			resyncs := patching.fullBuilds
			got, err := patching.Build()
			if err != nil {
				t.Fatal(err)
			}
			if patching.fullBuilds == resyncs {
				patched++
			}
			want, err := full.Build()
			if err != nil {
				t.Fatal(err)
			}
			screen.consume(got)
			if a, b := shown(got.Rectangles), shown(want.Rectangles); !reflect.DeepEqual(a, b) {
				t.Fatalf("seed %d step %d: shapes differ\n%v\n%v", seed, step, a, b)
			}
			if !slices.EqualFunc(patching.labels, full.labels, func(a, b platform.TextLabel) bool { return reflect.DeepEqual(a, b) }) {
				t.Fatalf("seed %d step %d: labels differ", seed, step)
			}
			if !reflect.DeepEqual(shown(screen.rectangles), shown(want.Rectangles)) {
				t.Fatalf("seed %d step %d: the update leaves a changed shape out: %+v", seed, step, got.Update)
			}
			if len(screen.labels) != len(full.labels) || len(full.labels) != 0 && !reflect.DeepEqual(screen.labels, full.labels) {
				t.Fatalf("seed %d step %d: a changed label was not sent", seed, step)
			}
			for i, source := range patching.clippedTexts {
				if source.Value != "" && sameLabelStorage(screen.labels[i].Value, source.Value) {
					t.Fatalf("seed %d step %d: retained label %d aliases its source", seed, step, i)
				}
			}
			patching.Trim()
			full.Trim()
		}
	}
	if patched < 1000 {
		t.Fatalf("only %d of 7200 frames were patched: the test covers little", patched)
	}
}

func BenchmarkBuildOneChange(b *testing.B) {
	for _, keep := range []bool{false, true} {
		b.Run("keep="+strconv.FormatBool(keep), func(b *testing.B) {
			random := rand.New(rand.NewPCG(1, 1))
			var items []patchItem
			for i := range 120 {
				item := randomItem(random)
				item.kind, item.clip = i%2, i > 20
				items = append(items, item)
			}
			canvas := new(gfx.Canvas)
			canvas.KeepPrevious(keep)
			builder := New(canvas)
			b.ReportAllocs()
			for i := 0; b.Loop(); i++ {
				items[0].color = float32(i&1) / 2
				b.StopTimer()
				paintItems(canvas, items)
				b.StartTimer()
				if _, err := builder.Build(); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
