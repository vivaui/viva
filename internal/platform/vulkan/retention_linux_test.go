package vulkan

import (
	"testing"

	"github.com/vivaui/viva/internal/platform"
)

func TestInactiveSlotsKeepOnlyLiveDescriptors(t *testing.T) {
	labels := resizeTestLabels(12, 90)
	var s vulkanText
	update := func(next []platform.TextLabel) {
		t.Helper()
		if err := s.update(nil, next); err != nil {
			t.Fatal(err)
		}
	}
	update(labels)
	for i := range s.labels {
		s.labels[i].set = uintptr(i + 1)
	}
	update(labels[8:])
	all := s.labels[:12]
	for i := 4; i < len(all); i++ {
		if all[i].label.Value != "" || all[i].runs != nil || all[i].label.Bitmap != nil || all[i].set == 0 {
			t.Errorf("retired slot %d retained a picture or lost its descriptor", i)
		}
	}
	more := resizeTestLabels(cap(s.labels)+5, 90)
	update(more)
	seen := map[uintptr]bool{}
	for _, l := range s.labels {
		if l.set != 0 {
			seen[l.set] = true
		}
	}
	if len(seen) != 12 {
		t.Errorf("lost pool descriptors on growth: %v", seen)
	}
	update(more[:1])
	s.release(&Renderer{})
	update(more)
	for i, l := range s.labels {
		if l.set != 0 {
			t.Fatalf("slot %d reused a descriptor of the lost device", i)
		}
	}
}

func TestDuplicateMissDoesNotHideANarrowerMatch(t *testing.T) {
	labels := resizeTestLabels(4, 80)
	for i := range labels[:3] {
		labels[i] = labels[0]
	}
	var s vulkanText
	if err := s.update(nil, labels); err != nil {
		t.Fatal(err)
	}
	for i := range s.labels {
		s.labels[i].view = uintptr(i + 1)
		s.labels[i].scale = 1
		s.labels[i].width = 80
	}
	labels[2], labels[3] = labels[3], labels[2]
	labels[0].Width, labels[1].Width, labels[3].Width = 110, 110, 70
	if err := s.update(nil, labels); err != nil {
		t.Fatal(err)
	}
	if s.labels[0].view != 0 || s.labels[1].view != 0 || s.labels[2].view != 4 || s.labels[3].view == 0 {
		t.Fatal("an incompatible width suppressed a reusable texture")
	}
}
