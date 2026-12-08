package app

import (
	"testing"

	"github.com/vivaui/viva/internal/platform"
)

func TestWindowBlurSelectsAcrylicForTheWindowsMaterial(t *testing.T) {
	style := BlurStyle{Radius: 35, Dark: true}
	materials := Config{WindowBlur: func() BlurStyle { return style }}.windowMaterials()
	if materials.WindowBackdrop == nil {
		t.Fatal("WindowBlur did not opt into a material")
	}
	got := materials.WindowBackdrop()
	if got.Kind != platform.BackdropAcrylic || !got.Dark {
		t.Fatalf("blur material = %+v, want dark acrylic", got)
	}
	for _, radius := range []int{0, -1} {
		style.Radius = radius
		if got := materials.WindowBackdrop(); got.Kind != platform.BackdropNone {
			t.Fatalf("radius %d selected material %+v", radius, got.Kind)
		}
	}
	style.Radius = BlurRadiusMax + 80
	if got := materials.WindowBackdrop(); got.Kind != platform.BackdropAcrylic {
		t.Fatalf("an over-range radius disabled the material: %+v", got)
	}
}

func TestExplicitBackdropWinsOverBlur(t *testing.T) {
	materials := Config{
		WindowBackdrop: func() BackdropStyle { return BackdropStyle{Kind: BackdropMica} },
		WindowBlur:     func() BlurStyle { return BlurStyle{Radius: 20} },
	}.windowMaterials()
	if got := materials.WindowBackdrop(); got.Kind != platform.BackdropMica {
		t.Fatalf("blur replaced the named material: %+v", got)
	}
}

func TestWindowBlurRadiusIsClamped(t *testing.T) {
	for _, pair := range []struct{ asked, want int }{{-5, 0}, {0, 0}, {35, 35}, {BlurRadiusMax, BlurRadiusMax}, {BlurRadiusMax + 1, BlurRadiusMax}} {
		radius := blurRadius(func() BlurStyle { return BlurStyle{Radius: pair.asked} })
		if got := radius(); got != pair.want {
			t.Fatalf("radius %d became %d, want %d", pair.asked, got, pair.want)
		}
	}
	if blurRadius(nil) != nil {
		t.Fatal("a zero config produced a blur callback")
	}
}

func TestWindowBlurPollingDoesNotAllocate(t *testing.T) {
	config := Config{WindowBlur: func() BlurStyle { return BlurStyle{Radius: 25, Dark: true} }}
	materials := config.windowMaterials()
	if got := testing.AllocsPerRun(100, func() { materials.WindowBackdrop() }); got != 0 {
		t.Fatalf("blur material polling allocated %g times", got)
	}
}
