package gfx

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"reflect"
	"strings"
	"testing"
)

// notCarried are the fields a frame leaves out, and why.
var notCarried = map[string]string{
	"Image.Texture":  "a texture handle means nothing in another process",
	"Image.Bitmap":   "pictures travel in asset messages",
	"Text.Identity":  "the sender's identities mean nothing to the receiver",
	"Text.RunFirst":  "set below, to runs that exist",
	"Text.RunCount":  "set below, to runs that exist",
	"TextStyle.Face": "set below, to a registered family",
	// A paragraph's direction has three values.
	"TextStyle.Direction": "set below",
	"TextStyle.MonoFace":  "set below, to a registered family",
	"TextRun.Bytes":       "set below, to the length of the text",
}

// fill gives every field of value that a frame carries a value of its own.
func fill(value reflect.Value, next *float32) {
	*next++
	switch value.Kind() {
	case reflect.Struct:
		for index := range value.NumField() {
			field := value.Type().Field(index)
			if _, left := notCarried[value.Type().Name()+"."+field.Name]; !left {
				fill(value.Field(index), next)
			}
		}
	case reflect.Array:
		for index := range value.Len() {
			fill(value.Index(index), next)
		}
	case reflect.Pointer:
		value.Set(reflect.New(value.Type().Elem()))
		fill(value.Elem(), next)
	case reflect.Float32:
		value.SetFloat(float64(*next))
	case reflect.Bool:
		value.SetBool(true)
	case reflect.String:
		value.SetString(fmt.Sprintf("text %v 字", *next))
	case reflect.Uint8, reflect.Uint16, reflect.Uint32:
		value.SetUint(uint64(*next) % 200)
	case reflect.Int32:
		value.SetInt(int64(*next))
	default:
		panic("a primitive has a field of a kind the test does not know: " + value.Kind().String())
	}
}

func filled[Primitive any](next *float32, layer uint16) Primitive {
	var item Primitive
	value := reflect.ValueOf(&item).Elem()
	fill(value, next)
	if field := value.FieldByName("Layer"); field.IsValid() {
		field.SetUint(uint64(layer))
	}
	return item
}

// wireCanvas holds two of every primitive, on the page and floating above it.
func wireCanvas() *Canvas {
	canvas := &Canvas{}
	next := float32(0)
	for number, layer := range []uint16{0, 40} {
		canvas.rectangles = append(canvas.rectangles, filled[Rectangle](&next, layer))
		canvas.triangles = append(canvas.triangles, filled[Triangle](&next, layer))
		canvas.shadows = append(canvas.shadows, filled[Shadow](&next, layer))
		image := filled[Image](&next, layer)
		image.Bitmap = Bitmap{ID: uint64(number + 1), Version: 3, Width: 2, Height: 2, Stride: 12, Pix: make([]byte, 24)}
		for index := range image.Bitmap.Pix {
			image.Bitmap.Pix[index] = byte(index + number)
		}
		canvas.images = append(canvas.images, image)
		text := filled[Text](&next, layer)
		text.Style.Face = FontStack(FontFamily("Interface Family"), "Fallback")
		text.Style.MonoFace = MonoFamily(fmt.Sprintf("Mono Family %d", number))
		text.Style.Direction = DirectionRTL
		run := filled[TextRun](&next, 0)
		run.Bytes = int32(len(text.Value))
		text.RunFirst, text.RunCount = int32(len(canvas.runs)), 1
		canvas.runs = append(canvas.runs, run)
		canvas.texts = append(canvas.texts, text)
	}
	canvas.order = 900
	return canvas
}

func TestPaintTravelsWhole(t *testing.T) {
	sent := wireCanvas()
	var encoder PaintEncoder
	assets, frame := encoder.Encode(sent, nil, nil)
	decoder := PaintDecoder{Namespace: 7}
	if err := decoder.Assets(assets); err != nil {
		t.Fatal(err)
	}
	var base, over Canvas
	if err := decoder.Decode(frame, &base, &over); err != nil {
		t.Fatal(err)
	}
	for index, canvas := range []*Canvas{&base, &over} {
		check := func(name string, want, got any) {
			t.Helper()
			if !reflect.DeepEqual(want, got) {
				t.Errorf("%s of canvas %d:\nsent     %+v\nreceived %+v", name, index, want, got)
			}
		}
		check("rectangles", sent.rectangles[index:index+1], canvas.rectangles)
		check("triangles", sent.triangles[index:index+1], canvas.triangles)
		check("shadows", sent.shadows[index:index+1], canvas.shadows)
		check("runs", sent.runs, canvas.runs)
		check("texts", sent.texts[index:index+1], canvas.texts)
		check("order", sent.order, canvas.order)
		if len(canvas.images) != 1 {
			t.Fatalf("%d images", len(canvas.images))
		}
		want, got := sent.images[index], canvas.images[0]
		for row := range 2 {
			check("pixels", want.Bitmap.Pix[row*12:row*12+8], got.Bitmap.Pix[row*8:row*8+8])
		}
		want.Bitmap, got.Bitmap = Bitmap{}, Bitmap{}
		check("image", want, got)
	}
	if base.images[0].Bitmap.ID == over.images[0].Bitmap.ID {
		t.Error("two pictures share an identity")
	}

	// A second frame repeats no picture, and one that changed is sent again.
	if assets, _ = encoder.Encode(sent, nil, nil); len(assets) != 0 {
		t.Errorf("%d bytes of pictures the receiver has", len(assets))
	}
	sent.images[1].Bitmap.Version++
	assets, frame = encoder.Encode(sent, nil, nil)
	if err := errors.Join(decoder.Assets(assets), decoder.Decode(frame, &base, &over)); err != nil {
		t.Fatal(err)
	}
	if got := over.images[0].Bitmap.Version; got != sent.images[1].Bitmap.Version {
		t.Errorf("the picture is still version %d", got)
	}
}

func TestPaintDropsPicturesOutOfUse(t *testing.T) {
	sent := wireCanvas()
	var encoder PaintEncoder
	decoder := PaintDecoder{Namespace: 1}
	var base, over Canvas
	show := func() {
		t.Helper()
		assets, frame := encoder.Encode(sent, nil, nil)
		if err := errors.Join(decoder.Assets(assets), decoder.Decode(frame, &base, &over)); err != nil {
			t.Fatal(err)
		}
	}
	show()
	sent.images = sent.images[:1]
	for range 2 * pictureIdleFrames {
		show()
	}
	if len(decoder.pictures) != 1 || len(encoder.pictures) != 1 || decoder.pixels != 16 {
		t.Fatalf("the receiver keeps %d pictures of %d bytes, the sender %d", len(decoder.pictures), decoder.pixels, len(encoder.pictures))
	}
}

func TestRegionsTravelWhole(t *testing.T) {
	canvas := &Canvas{}
	canvas.Reset()
	canvas.HitWithOptions(Item(1), Rect{X: 1, Y: 2, Width: 30, Height: 40}, "Name", HitOptions{
		Role: RoleTextField, Cursor: PointerCursorText, Value: "值", Hint: "hint", TakesEdge: true, Multiline: true,
		Disabled: true, Checked: true, Selected: true, Invalid: true, Expandable: true, Expanded: true,
	})
	canvas.PushLayer(12)
	canvas.HitWithOptions(Item(2), Rect{Width: 5, Height: 5}, "Password", HitOptions{Role: RoleTextField, Secure: true, Value: "do not send"})
	canvas.PopLayer()
	canvas.MoveRegion(Rect{Width: 100, Height: 20})
	data := AppendRegions(nil, canvas)
	if strings.Contains(string(data), "do not send") {
		t.Error("a password field's text was sent")
	}
	var decoder PaintDecoder
	regions, rest, err := decoder.DecodeRegions(append(data, 1, 2), nil)
	if err != nil || len(rest) != 2 {
		t.Fatal(err, rest)
	}
	want := []Region{
		{Bounds: Rect{X: 1, Y: 2, Width: 30, Height: 40}, Role: RoleTextField, Cursor: PointerCursorText, Label: "Name", Value: "值", Hint: "hint",
			TakesEdge: true, Multiline: true, Disabled: true, Checked: true, Selected: true, Invalid: true, Expandable: true, Expanded: true},
		{Bounds: Rect{Width: 5, Height: 5}, Layer: 12, Role: RoleTextField, Label: "Password", Secure: true},
	}
	if len(regions) != 3 || !regions[2].Moves {
		t.Fatalf("%d regions, the last %+v", len(regions), regions[len(regions)-1])
	}
	for index := range want {
		got := regions[index]
		if got.Cursor != want[index].Cursor && index == 1 {
			got.Cursor = 0 // a field's own default
		}
		if got != want[index] {
			t.Errorf("sent     %+v\nreceived %+v", want[index], got)
		}
	}
}

// A frame comes from a program the receiver does not control: whatever its bytes, the
// receiver refuses it or shows it, and shows nothing of one it refused.
func TestMalformedPaintIsRefused(t *testing.T) {
	var encoder PaintEncoder
	assets, frame := encoder.Encode(wireCanvas(), nil, nil)
	regions := AppendRegions(nil, wireCanvas())
	decoder := PaintDecoder{}
	if err := decoder.Assets(assets); err != nil {
		t.Fatal(err)
	}
	var base, over Canvas
	for size := range len(frame) {
		if err := decoder.Decode(frame[:size], &base, &over); !errors.Is(err, ErrPaintWire) {
			t.Fatalf("%d of %d bytes: %v", size, len(frame), err)
		}
		if base.Painted() || over.Painted() {
			t.Fatalf("%d of %d bytes were painted", size, len(frame))
		}
	}
	for size := 1; size < len(assets)/2; size++ {
		if err := (&PaintDecoder{}).Assets(assets[:size]); !errors.Is(err, ErrPaintWire) {
			t.Fatalf("%d bytes of pictures: %v", size, err)
		}
	}
	random := rand.New(rand.NewPCG(1, 2))
	for range 20000 {
		damaged := append([]byte(nil), frame...)
		for range 1 + random.IntN(4) {
			damaged[random.IntN(len(damaged))] = byte(random.Uint32())
		}
		if err := decoder.Decode(damaged, &base, &over); err != nil && !errors.Is(err, ErrPaintWire) {
			t.Fatal(err)
		}
	}
	if _, _, err := decoder.DecodeRegions(regions[:2], nil); !errors.Is(err, ErrPaintWire) {
		t.Fatal(err)
	}
}

func BenchmarkPaintWire(b *testing.B) {
	canvas := &Canvas{}
	for row := range 1000 {
		y := float32(row * 20)
		canvas.Fill(Rect{Y: y, Width: 800, Height: 20}, Color{Red: 1, Alpha: 1})
		canvas.Label(fmt.Sprintf("Row %d of the list 行", row), Rect{Y: y, Width: 800, Height: 20}, TextStyle{Size: 13})
	}
	var encoder PaintEncoder
	_, frame := encoder.Encode(canvas, nil, nil)
	b.Run("encode", func(b *testing.B) {
		b.SetBytes(int64(len(frame)))
		b.ReportAllocs()
		for range b.N {
			_, frame = encoder.Encode(canvas, nil, frame[:0])
		}
	})
	b.Run("decode", func(b *testing.B) {
		b.SetBytes(int64(len(frame)))
		b.ReportAllocs()
		var decoder PaintDecoder
		var base, over Canvas
		for range b.N {
			if err := decoder.Decode(frame, &base, &over); err != nil {
				b.Fatal(err)
			}
		}
	})
}
