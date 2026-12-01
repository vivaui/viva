package ui_test

import (
	"fmt"
	"os"
	"os/exec"
	"testing"

	"github.com/vivaui/viva/ui"
)

// A Tree is a scroll area, and Scrollbars draws its bars. A page whose first
// scroll area is a Tree has no scrollbar painter unless the Tree installs it, and
// then a list longer than its room is cut off with no bar to reach the rest.
//
// The painters install once per process, so this runs in a child process: by the
// time it would run in this one, the other tests here have already installed the
// painter through a List or a Scroll, and the Tree's omission would not show.
func TestATreePaintsItsOwnScrollbars(t *testing.T) {
	if os.Getenv("VIVA_TREE_SCROLLBAR_CHILD") == "" {
		cmd := exec.Command(os.Args[0], "-test.run=^TestATreePaintsItsOwnScrollbars$")
		cmd.Env = append(os.Environ(), "VIVA_TREE_SCROLLBAR_CHILD=1")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("a page that only declares a Tree painted no scrollbar: %v\n%s", err, out)
		}
		return
	}
	var state ui.TreeState
	state.Node = func(i int) ui.TreeNode { return ui.TreeNode{Height: 32} }
	d := openPage(t, func(c ui.C) {
		ui.Tree(c, &state, 10, func(i int) string { return fmt.Sprintf("row %d", i) }, nil).
			Size(200, 96).AlwaysScrollbars()
	})
	if !d.has("Vertical scrollbar") {
		t.Fatal("the Tree painted no scrollbar over its clipped rows")
	}
}
