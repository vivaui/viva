package app

import "testing"

type stubStatusControl struct{}

func (*stubStatusControl) SetIcon(StatusIcon) error { return nil }
func (*stubStatusControl) SetTooltip(string)        {}
func (*stubStatusControl) Remove()                  {}

type titleStatusControl struct {
	stubStatusControl
	titles []string
}

func (item *titleStatusControl) SetTitle(title string) {
	item.titles = append(item.titles, title)
}

func TestStatusItemSetTitleForwardsAndGuardsRemoved(t *testing.T) {
	control := &titleStatusControl{}
	item := &StatusItem{control: control}

	item.SetTitle("12")
	item.SetTitle("")
	if len(control.titles) != 2 || control.titles[0] != "12" || control.titles[1] != "" {
		t.Fatalf("titles = %q, want [\"12\" \"\"]", control.titles)
	}

	item.Remove()
	item.SetTitle("99")
	if len(control.titles) != 2 {
		t.Fatalf("removed status item accepted title update: %q", control.titles)
	}

	var nilItem *StatusItem
	nilItem.SetTitle("ignored")

	// Hosts without status title support safely ignore SetTitle.
	unsupported := &StatusItem{control: &stubStatusControl{}}
	unsupported.SetTitle("ignored")
}
