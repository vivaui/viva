package ui_test

import (
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// A page Dialog keeps the identities, scope and layer the application gave it,
// and reports its dismissal as Frame.Dialog does.
func TestPageDialogKeepsItsExplicitTargets(t *testing.T) {
	var tree gfx.Tree
	root := tree.Feature("dialog-page")
	scope := tree.Sub(root, tree.Name("scope"))
	closeID := scope.ID(tree.Name("close"))
	dismissID := scope.ID(tree.Name("dismiss"))
	open := true

	config := ui.PageConfig{
		Tree: &tree, Root: "dialog-page", Theme: &pageTheme,
		View: func() {
			if !open {
				return
			}
			dialog := ui.Dialog(ui.DialogSpec{
				Title: "Delete host?", Scope: scope.ID(tree.Name("scope")),
				DismissID: dismissID, CloseID: closeID, Width: 320,
			})
			dialog.Header(func() { ui.Text("Header slot") })
			dialog.Body(func() { ui.Text("Body text") })
			if dialog.Dismissed() {
				open = false
			}
		},
	}
	d := openPageWith(t, config, app.Config{})
	if !d.page.Overlay() {
		t.Fatal("an open Dialog does not report an overlay")
	}
	if !hasText(d, "Body text") || !hasText(d, "Header slot") {
		t.Fatal("the Dialog body or header is not painted")
	}
	d.click("Close dialog")
	if open || d.page.Overlay() || hasText(d, "Body text") {
		t.Fatalf("close: open=%v overlay=%v", open, d.page.Overlay())
	}
}

func TestPageDialogCloseAccessibleName(t *testing.T) {
	closeID := gfx.Item(902)
	open := true
	label := ""
	d := openPage(t, func() {
		if open {
			dialog := ui.Dialog(ui.DialogSpec{
				Title: "Settings", Scope: gfx.Item(900), CloseID: closeID, CloseLabel: label,
			})
			if dialog.Dismissed() {
				open = false
			}
		}
	})
	checkClose := func(want string) {
		t.Helper()
		for _, node := range d.driver.Accessibility() {
			if node.ID == closeID {
				if node.Label != want || node.Role != gfx.RoleButton || !node.Focusable {
					t.Fatalf("close = %+v, want a focusable button named %q", node, want)
				}
				return
			}
		}
		t.Fatal("close button missing from accessibility tree")
	}
	checkClose("Close dialog")
	label = "关闭对话框"
	d.repaint()
	checkClose(label)
	handled, err := d.driver.PerformAccess(app.AccessRequest{Node: closeID, Action: app.AccessPress})
	if err != nil || !handled || open {
		t.Fatalf("press close: handled=%v open=%v err=%v", handled, open, err)
	}
}

func hasText(d *pageDriver, Value string) bool {
	for _, text := range d.driver.Snapshot().Texts {
		if text.Value == Value {
			return true
		}
	}
	return false
}
