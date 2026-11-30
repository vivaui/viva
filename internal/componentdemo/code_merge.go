package componentdemo

import (
	"strings"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
)

var (
	codeMergeUI       = tree.Feature("code-merge")
	codeMergeEditor   = tree.ID(codeMergeUI, "result")
	codeMergeVertical = tree.ID(codeMergeUI, "vertical-scrollbar")
	codeMergeAccept   = tree.ID(codeMergeUI, "accept-incoming")
)

const (
	codeMergeCurrent  = "head\nlocal\ntail"
	codeMergeIncoming = "head\nremote\ntail"
	codeMergeResult   = codeMergeCurrent
	codeMergeAccepted = codeMergeIncoming
)

type codeMergeDemoState struct {
	component components.CodeMerge
	rows      []components.CodeMergeRow
	current   []string
	incoming  []string
	actions   [1]components.CodeMergeAction
	conflicts [1]components.CodeMergeConflict
	value     string
	accepted  bool
}

var codeMergeComponent = Component{
	ID: "code-merge", Title: "Code Merge", Category: "Forms",
	Summary: "并排查看 Current、可编辑的 Result 与 Incoming，标出未解决的冲突，操作含义由应用决定。",
	initialize: func(state *State) {
		state.codeMerge = &codeMergeDemoState{
			current: strings.Split(codeMergeCurrent, "\n"), incoming: strings.Split(codeMergeIncoming, "\n"),
		}
	},
	paint: (*State).paintCodeMerge,
	pointer: func(state *State, event gfx.PointerEvent) gfx.EventResult {
		return state.codeMerge.component.Pointer(event)
	},
	scroll: func(state *State, event gfx.ScrollEvent) gfx.EventResult {
		return state.codeMerge.component.Scroll(event)
	},
	editable: func(string) (editableField, bool) {
		return editableField{ID: codeMergeEditor, Initial: codeMergeResult}, true
	},
	editor: func(*State) *text.Editor {
		return text.NewEditor(codeMergeResult)
	},
	Examples: []Example{{
		ID: "default", Title: "三方对齐", Description: "中栏可编辑；接受 Incoming 或改写冲突行后，由调用方把冲突记为已解决。",
		Height: 310,
		Snippet: `merge.Paint(canvas, theme, bounds, components.CodeMergeSnapshot{
    Current: currentLines, Incoming: incomingLines,
    Rows: alignedRows,
    Conflicts: []components.CodeMergeConflict{{Start: 1, End: 2, Resolved: accepted}},
    Editor: components.CodeDiffSnapshot{ID: resultID, Value: result},
    Actions: []components.CodeMergeAction{{Row: 1, Incoming: true, ID: acceptID, Label: "Accept"}},
})`,
		PageSnippet: `current := []string{"head", "local", "tail"}
incoming := []string{"head", "remote", "tail"}
result := "head\nlocal\ntail"
type mergeRow struct {
    CurrentLine, ResultLine, IncomingLine int
    CurrentChanged, IncomingChanged       bool
}
rows := []mergeRow{
    {CurrentLine: 0, ResultLine: 0, IncomingLine: 0},
    {CurrentLine: 1, ResultLine: 1, IncomingLine: 1, CurrentChanged: true, IncomingChanged: true},
    {CurrentLine: 2, ResultLine: 2, IncomingLine: 2},
}
type mergeAction struct {
    Row      int
    Incoming bool
    ID       gfx.ID
    Label    string
}
m.merge.Snapshot.Current = current
m.merge.Snapshot.Incoming = incoming
m.merge.Snapshot.Rows = rows
type mergeConflict struct {
    Start, End int
    Resolved   bool
}
m.merge.Snapshot.Conflicts = []mergeConflict{{Start: 1, End: 2, Resolved: m.accepted}}
m.merge.Snapshot.Editor.Value = result
m.merge.Snapshot.Editor.VerticalScrollbarID = codeeditor.Shown
// m.acceptID is the caller's stable hit ID for the Accept action.
m.merge.Snapshot.Actions = []mergeAction{{Row: 1, Incoming: true, ID: m.acceptID, Label: "Accept"}}
codeeditor.MergeView(c, "Merge result", &m.merge).Fill()
// Next and previous: from the caret's row to an unresolved conflict.
row, _ := m.merge.Code.RowOfOffset(m.caret)
if index, ok := m.merge.Snapshot.NextConflict(row, true); ok {
    m.merge.Code.RevealRow(m.merge.Snapshot.Conflicts[index].Start)
}`,
		PageSnippetZh: `current := []string{"head", "local", "tail"}
incoming := []string{"head", "remote", "tail"}
result := "head\nlocal\ntail"
type mergeRow struct {
    CurrentLine, ResultLine, IncomingLine int
    CurrentChanged, IncomingChanged       bool
}
rows := []mergeRow{
    {CurrentLine: 0, ResultLine: 0, IncomingLine: 0},
    {CurrentLine: 1, ResultLine: 1, IncomingLine: 1, CurrentChanged: true, IncomingChanged: true},
    {CurrentLine: 2, ResultLine: 2, IncomingLine: 2},
}
type mergeAction struct {
    Row      int
    Incoming bool
    ID       gfx.ID
    Label    string
}
m.merge.Snapshot.Current = current
m.merge.Snapshot.Incoming = incoming
m.merge.Snapshot.Rows = rows
type mergeConflict struct {
    Start, End int
    Resolved   bool
}
m.merge.Snapshot.Conflicts = []mergeConflict{{Start: 1, End: 2, Resolved: m.accepted}}
m.merge.Snapshot.Editor.Value = result
m.merge.Snapshot.Editor.VerticalScrollbarID = codeeditor.Shown
// m.acceptID 是调用方为“接受”操作分配的稳定命中 ID。
m.merge.Snapshot.Actions = []mergeAction{{Row: 1, Incoming: true, ID: m.acceptID, Label: "接受"}}
codeeditor.MergeView(c, "合并结果", &m.merge).Fill()
// 上一个/下一个：从光标所在行找未解决的冲突。
row, _ := m.merge.Code.RowOfOffset(m.caret)
if index, ok := m.merge.Snapshot.NextConflict(row, true); ok {
    m.merge.Code.RevealRow(m.merge.Snapshot.Conflicts[index].Start)
}`,
	}},
}

func (state *State) paintCodeMerge(canvas *gfx.Canvas, theme gfx.Theme, size gfx.Size) {
	demo := state.codeMerge
	value := state.fieldValue(codeMergeResult)
	if !state.editing && demo.accepted {
		value = codeMergeAccepted
	}
	if demo.value != value {
		alignment := components.DiffCodeLines(codeMergeCurrent, value)
		demo.rows = demo.rows[:0]
		for _, row := range alignment.Rows {
			incomingLine := row.LeftLine
			demo.rows = append(demo.rows, components.CodeMergeRow{
				CurrentLine: row.LeftLine, ResultLine: row.RightLine, IncomingLine: incomingLine,
				CurrentChanged:  row.Kind != components.CodeDiffUnchanged,
				IncomingChanged: incomingLine == 1,
			})
		}
		demo.value = value
	}
	focused := state.editing && canvas.Focused() == codeMergeEditor
	snapshot := components.CodeDiffSnapshot{
		ID: codeMergeEditor, Label: state.Text("合并结果", "Merge result"), Value: value,
		ReadOnly: !state.editing, Focused: focused, ShowCaret: focused,
		VerticalScrollbarID: codeMergeVertical,
	}
	if state.editing {
		selection := state.editor.Selection()
		snapshot.SelectionStart = byteOffsetOfRune(value, selection.Start)
		snapshot.SelectionEnd = byteOffsetOfRune(value, selection.End)
		snapshot.Caret = byteOffsetOfRune(value, state.editor.Caret())
		snapshot.ShowCaret = focused && selection.Start == selection.End
		if marked, composing := state.editor.Composition(); composing {
			snapshot.CompositionStart = byteOffsetOfRune(value, marked.Start)
			snapshot.CompositionEnd = byteOffsetOfRune(value, marked.End)
		}
	}
	// The demo's one conflict is the row of the second line; it is resolved once
	// Incoming is accepted or the result no longer holds Current's line there.
	var conflicts []components.CodeMergeConflict
	var actions []components.CodeMergeAction
	for rowIndex, row := range demo.rows {
		if row.CurrentLine != 1 && row.IncomingLine != 1 {
			continue
		}
		resolved := demo.accepted || row.ResultLine < 0 || state.editing && !codeMergeLineIs(value, row.ResultLine, demo.current[1])
		demo.conflicts[0] = components.CodeMergeConflict{Start: rowIndex, End: rowIndex + 1, Resolved: resolved}
		conflicts = demo.conflicts[:]
		if !resolved {
			demo.actions[0] = components.CodeMergeAction{Row: rowIndex, Incoming: true, ID: codeMergeAccept, Label: state.Text("接受", "Accept")}
			actions = demo.actions[:]
		}
		break
	}
	merge := components.CodeMergeSnapshot{
		Current: demo.current, Incoming: demo.incoming, Rows: demo.rows, Conflicts: conflicts, Editor: snapshot, Actions: actions,
	}
	remaining := state.Text("冲突已全部解决", "All conflicts resolved")
	if merge.Unresolved() > 0 {
		remaining = state.Text("剩余 1 个冲突", "1 conflict remaining")
	}
	var stage ui.Box
	state.drawPage(canvas, theme, size, 750, state.Text("Code Merge · 三方对比", "Code Merge · Three-way comparison"), func(c ui.C) {
		ui.Text(c, remaining).FontSize(theme.Metrics.FontSizeS).Muted()
		stage = ui.Slot(c).FillWidth().Height(min(float32(230), max(size.Height-105, 120)))
	})
	demo.component.Paint(canvas, theme, stage.Rect(), merge)
	if canvas.Clicked(codeMergeAccept) {
		if state.editing {
			if offset, ok := demo.component.RowOffset(demo.conflicts[0].Start); ok {
				start := state.editor.RuneIndex(offset)
				state.editor.ReplaceRange(text.Range{Start: start, End: start + len([]rune(demo.current[1]))}, demo.incoming[1])
			}
		}
		demo.accepted = true
	}
}

// codeMergeLineIs reports whether line index of value is want, without
// splitting the value.
func codeMergeLineIs(value string, index int, want string) bool {
	for ; index > 0; index-- {
		newline := strings.IndexByte(value, '\n')
		if newline < 0 {
			return false
		}
		value = value[newline+1:]
	}
	if newline := strings.IndexByte(value, '\n'); newline >= 0 {
		value = value[:newline]
	}
	return value == want
}
