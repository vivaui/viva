package ui

import (
	"github.com/vivaui/viva/base"
	"github.com/vivaui/viva/components"
)

// draw paints the field.
func comboStateDraw(s *ComboState, d *DrawContext) {
	components.PaintSingleSelectField(d.Canvas, *d.Theme, d.Rect, s.ListPtr(), comboOptions(s))
}

// drawList paints the open list under the field, wherever the layout put it.
// The Combobox declares it on every paint, also when its caller is kept.
func comboListDraw(s *ComboState, d *DrawContext) {
	components.PaintSingleSelectList(d.Canvas, *d.Theme, s.FieldRect(s.GetF()), s.ListPtr(), comboOptions(s))
}

// comboOptions is what the field and the list are painted with.
func comboOptions(s *ComboState) base.SingleSelectOptions {
	ids := s.IDsPtr()
	options := base.SingleSelectOptions{
		InputID: ids.GetInput(), TriggerID: ids.GetTrigger(), DismissID: ids.GetDismiss(), Scope: ids.GetFocus(),
		ScrollID: ids.Scroll, OptionIDs: ids.GetOptions(),
		Label: s.Label, Placeholder: s.GetPlaceholder(), EmptyLabel: s.GetEmpty(), CreatePrefix: s.GetCreatePrefix(),
		Viewport: s.GetF().GetBounds(), Layer: max(s.GetLayer(), s.GetF().GetPopupLayer()), Disabled: s.GetDisabled(),
		Invalid: s.Invalid,
	}
	if s.GetClearable() {
		if s.GetClearLabelOf() != s.Label {
			s.SetClearLabel("Clear " + s.Label)
			s.SetClearLabelOf(s.Label)
		}
		options.ClearID, options.ClearLabel = ids.GetClear(), s.GetClearLabel()
	}
	return options
}
