package componentdemo

import (
	"fmt"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/buttongroup"
)

type Example struct {
	ID, Title, Description string
	// Snippet is the call-site code shown beside the example on the
	// documentation site. Empty means the page omits the usage block.
	Snippet string
	// PageSnippet, when set, is the example's page-first code: ui.* calls with
	// this example's data and state. It takes the place of Snippet on the site.
	PageSnippet string
	// PageSnippetZh is the Chinese site's page-first code for the same example.
	PageSnippetZh string
	// Height is the preview height in pixels. Zero uses the page default.
	Height int
}

type Component struct {
	ID, Title, Category, Summary string
	// PageUsage is the page-first call site shown above the examples, when this
	// component has one. Empty means it is a canvas recipe, used inside
	// ui.Control/Draw or copied by viva add.
	PageUsage string
	// PageSource is where PageUsage is implemented; empty keeps Source.
	PageSource string
	// Source is the Go file the example calls, relative to the repository root, when
	// the control is not one of the components package: a page-layer control such as
	// ui.List. Empty means components/<ID>.go, the component's own file.
	Source     string
	Examples   []Example
	paint      func(*State, *gfx.Canvas, gfx.Theme, gfx.Size)
	pointer    func(*State, gfx.PointerEvent) gfx.EventResult
	key        func(*State, gfx.KeyEvent) gfx.EventResult
	scroll     func(*State, gfx.ScrollEvent) gfx.EventResult
	initialize func(*State)
	// editable names the one text field of an example that a platform text
	// service may edit (see EnableTextEditing); examples that are fixed
	// snapshots report false.
	editable func(exampleID string) (editableField, bool)
	editor   func(*State) *text.Editor
}

// editableField describes an example's editable text field. Accept and
// MaxRunes, when set, restrict what can be typed into it.
type editableField struct {
	ID       gfx.ID
	Initial  string
	Accept   func(rune) bool
	MaxRunes int
	// Overwrite makes typing replace the text after the caret, as a fixed-width
	// field does (see text.Editor.SetOverwrite).
	Overwrite bool
}

var coreComponents = []Component{
	buttonComponent, badgeComponent, checkboxComponent, colorSwatchComponent, colorPickerComponent,
	switchComponent, inputComponent, dialogComponent,
	codeEditorComponent, codeDiffComponent, codeMergeComponent, splitButtonComponent, imageViewComponent,
	reorderListComponent, reorderGridComponent,
}

var catalog = buildCatalog()

func buildCatalog() []Component {
	result := make([]Component, 0, len(coreComponents)+len(groupAComponents)+len(groupBComponents)+len(groupCComponents)+len(groupDComponents))
	result = append(result, coreComponents...)
	result = append(result, groupAComponents...)
	result = append(result, groupBComponents...)
	result = append(result, groupCComponents...)
	result = append(result, groupDComponents...)
	for index := 1; index < len(result); index++ {
		for current := index; current > 0 && componentLess(result[current], result[current-1]); current-- {
			result[current], result[current-1] = result[current-1], result[current]
		}
	}
	for i := range result {
		result[i].PageUsage = pageUsage[result[i].ID]
		result[i].PageSource = pageSource[result[i].ID]
	}
	return result
}

func componentLess(left, right Component) bool {
	if left.Category != right.Category {
		return left.Category < right.Category
	}
	return left.ID < right.ID
}

func Catalog() []Component { return catalog }

type State struct {
	example *exampleModels
	// alertOpen is whether the alert dialog example is open: the bool a page
	// gives ui.AlertDialog lives in the model, as an application's does.
	alertOpen   bool
	componentID string
	exampleID   string
	descriptor  *Component
	dark        bool
	english     bool
	density     gfx.Density
	// knobs are the preview's story controls: the size, disabled and loading
	// switches the Options panel in a preview can set.
	knobs     buttonKnobs
	button    buttonState
	iconHover components.IconHover
	checkbox  checkboxState
	switches  switchState
	// editor is the Go-owned text behind the example's editable field once a
	// runner has called EnableTextEditing; fieldID is the hit that edits it.
	editor *text.Editor
	// blink is the caret phase of the single-line fields this demo paints itself
	// (see HideEditorText in components.InputSnapshot).
	blink        components.CaretBlink
	multiSelect  *components.MultiSelectState
	singleSelect *components.SingleSelectState
	fieldID      gfx.ID
	editing      bool
	// textarea keeps the rows and scroll of the Textarea example.
	textarea     *components.TextareaLayout
	codeEditor   *components.CodeEditor
	codeDiff     *codeDiffDemoState
	codeMerge    *codeMergeDemoState
	reorder      *reorderDemoState
	reorderGrid  *reorderGridDemoState
	imageBitmap  *gfx.Bitmap
	avatarEditor *avatarEditorDemoState
	buttonGroup  *buttongroup.Group
	dialog       dialogState
	dialogMode   string
	drawerMode   string
	menuMode     string
	popoverMode  string
	slider       sliderDemoState
	picker       *colorPickerDemoState
	// chart keeps the hover and label caches of the chart examples.
	chart *chartDemoState
	// graph keeps the simulation, viewport and pointer bookkeeping of the
	// graph examples.
	graph *graphDemoState
	// list is the page-layer List example: its rows, choice and page.
	list *listDemo
	// page keeps the memory and identities of the demo's Page (see drawPage).
	// It is a pointer so a State stays comparable.
	page *ui.Page
	// theme is the appearance and density the demo was last drawn with. The
	// Page reads it through a pointer, so it is updated in place each paint.
	theme gfx.Theme
	// keep holds the functions the overlay examples declare once: a Dialog, a
	// Drawer, a Popover and a Menu keep their parts for a later paint, so a
	// function made in each paint would allocate once per paint.
	keep  *keptDecls
	flags uint64
	// markdown keeps the Markdown example's arrays, so painting it again allocates nothing.
	markdown *markdownScratch
	values   [8]int32
	points   [4]float32
}

// keptDecls are the parts of the overlay examples, made once.
type keptDecls struct {
	dialogBody, dialogFooter func()
	drawerBody, drawerFooter func()
	sheetBody, sheetFooter   func()
	popoverBody              func()
	dropdown, contextMenu    func(*ui.MenuItems)
	alertBody, alertFooter   func()
}

func (state *State) kept() *keptDecls {
	if state.keep == nil {
		state.keep = new(keptDecls)
	}
	return state.keep
}

func New(componentID, exampleID string) (*State, error) {
	return newState(componentID, exampleID, false)
}

// NewEnglish creates the same state with its painted copy in English. The
// language must be known before the example initializes its caller-owned text.
func NewEnglish(componentID, exampleID string) (*State, error) {
	return newState(componentID, exampleID, true)
}

func newState(componentID, exampleID string, english bool) (*State, error) {
	for index := range catalog {
		component := &catalog[index]
		if component.ID != componentID {
			continue
		}
		if exampleID == "" {
			exampleID = component.Examples[0].ID
		}
		for _, example := range component.Examples {
			if example.ID != exampleID {
				continue
			}
			state := &State{componentID: componentID, exampleID: exampleID, descriptor: component, english: english}
			if component.initialize != nil {
				component.initialize(state)
			}
			return state, nil
		}
		return nil, fmt.Errorf("componentdemo: unknown example %q for %q", exampleID, componentID)
	}
	return nil, fmt.Errorf("componentdemo: unknown component %q", componentID)
}

// Text returns the Chinese copy in the default preview and the English copy in
// the English preview.
func (state *State) Text(chinese, english string) string {
	if state.english {
		return english
	}
	return chinese
}

func (state *State) SetDark(dark bool) { state.dark = dark }

// SetDensity selects the control density the example is painted at. The zero
// value is the regular density every runner used before this setter existed.
func (state *State) SetDensity(density gfx.Density) { state.density = density }

// buttonKnobs are the switches a preview's Options panel can set for a story.
type buttonKnobs struct {
	size     string
	disabled bool
	loading  bool
}

// SetKnobs sets the preview's story controls. size is "", "small", "medium" or
// "large"; the others apply to the interactive rows of an overview story.
func (state *State) SetKnobs(size string, disabled, loading bool) {
	state.knobs = buttonKnobs{size: size, disabled: disabled, loading: loading}
}

// themeFor is the appearance and density the example is painted at.
func (state *State) themeFor() gfx.Theme {
	theme := gfx.LightTheme()
	if state.dark {
		theme = gfx.DarkTheme()
	}
	switch state.knobs.size {
	case "xsmall":
		theme = theme.WithControlHeight(24)
	case "small":
		theme = theme.WithControlHeight(28)
	case "large":
		theme = theme.WithControlHeight(36)
	}
	theme.Metrics = theme.Metrics.WithDensity(state.density)
	return theme
}

func (state *State) Paint(canvas *gfx.Canvas, size gfx.Size) {
	if canvas == nil || size.Width <= 0 || size.Height <= 0 {
		return
	}
	canvas.SetTree(&tree)
	theme := state.themeFor()
	state.theme = theme
	viewport := gfx.Rect{Width: size.Width, Height: size.Height}
	canvas.Clip(viewport)
	canvas.Fill(viewport, theme.Background)
	if state.descriptor != nil && state.descriptor.paint != nil {
		state.descriptor.paint(state, canvas, theme, size)
	}
	canvas.Unclip()
}

func (state *State) Pointer(event gfx.PointerEvent) gfx.EventResult {
	if state.page != nil {
		if result := state.page.Pointer(event); result != (gfx.EventResult{}) {
			return result
		}
	}
	if state.list != nil && state.list.page != nil {
		if result := state.list.page.Pointer(event); result != (gfx.EventResult{}) {
			return result
		}
	}
	if state.descriptor == nil || state.descriptor.pointer == nil {
		return gfx.EventResult{}
	}
	return state.descriptor.pointer(state, event)
}

func (state *State) Key(event gfx.KeyEvent) gfx.EventResult {
	if state.page != nil {
		if result := state.page.Key(event); result != (gfx.EventResult{}) {
			return result
		}
	}
	// The list demo draws its own Page in a Slot of the demo page; its list keys
	// are routed by that page, not by the outer one.
	if state.list != nil && state.list.page != nil {
		if result := state.list.page.Key(event); result != (gfx.EventResult{}) {
			return result
		}
	}
	if state.descriptor == nil || state.descriptor.key == nil {
		return gfx.EventResult{}
	}
	return state.descriptor.key(state, event)
}

func (state *State) Scroll(event gfx.ScrollEvent) gfx.EventResult {
	if state.page != nil {
		if result := state.page.Wheel(event); result != (gfx.EventResult{}) {
			return result
		}
	}
	if state.descriptor == nil || state.descriptor.scroll == nil {
		return gfx.EventResult{}
	}
	return state.descriptor.scroll(state, event)
}

func pointerViewport(event gfx.PointerEvent) gfx.Size {
	if event.Viewport.Width > 0 && event.Viewport.Height > 0 {
		return event.Viewport
	}
	return gfx.Size{Width: 760, Height: 380}
}

func textRange(start, end int) text.Range { return text.Range{Start: start, End: end} }

// pageFor returns the State's Page, made on its first paint with the demos'
// Tree, Root and the State's theme. drawPage and drawStage share it, so both
// declare identities in the same scope and read the theme through the same
// pointer.
func (state *State) pageFor(theme gfx.Theme) *ui.Page {
	state.theme = theme
	if state.page == nil {
		state.page = ui.NewPage(ui.PageConfig{Tree: &tree, Root: "componentdemo", Theme: &state.theme})
	}
	return state.page
}

// drawPage lays a demo out with a Page: the title over the content, centered on
// the stage and at most maxWidth wide. content declares the specimens; a Slot it
// declares has its Rect once drawPage returns, for a specimen a component paints
// itself. Clicks are read in content, where the control is declared.
//
// The Page is kept on the State: its Tree is the demos' own, its Root names the
// demo's scope, and its Theme points at the State's field so a density or
// appearance change reaches the next paint.
func (state *State) drawPage(canvas *gfx.Canvas, theme gfx.Theme, size gfx.Size, maxWidth float32, _ string, content func()) {
	page := state.pageFor(theme)
	page.Draw(canvas, gfx.Rect{Width: size.Width, Height: size.Height}, func() {
		ui.Column().Fill().Pad(theme.Metrics.PadSurface).Items(ui.Center).Children(func() {
			ui.Column().FillWidth().MaxWidth(maxWidth).Gap(theme.Metrics.GapItem).Children(func() {
				content()
			})
		})
	})
}
