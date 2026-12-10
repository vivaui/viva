package text_test

import (
	"fmt"

	"github.com/vivaui/viva/text"
)

func ExampleEditor_ReplaceRangesWith() {
	editor := text.NewEditor("old title\nbody")
	err := editor.ReplaceRangesWith([]text.Replacement{
		{Range: text.Range{Start: 0, End: 3}, Text: "new"},
	}, text.ReplaceRangesOptions{RequireUndo: true})
	if err != nil {
		// ErrUndoBudget means the original text and history are unchanged.
		fmt.Println(err)
		return
	}
	fmt.Println(editor.String())
	editor.Undo()
	fmt.Println(editor.String())
	// Output:
	// new title
	// body
	// old title
	// body
}
