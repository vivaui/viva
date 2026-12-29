// Package gfx is what Viva paints with and reads input from: the Canvas and its
// paths, colors and geometry, the identities of a Tree, input events and keys, and
// the Theme. A page is written with package ui; gfx is for drawing of your own, a
// control of your own and a window-level handler.
package gfx

import (
	"math"

	"github.com/vivaui/viva/internal/pixelgrid"
	"github.com/vivaui/viva/internal/textmetrics"
)

// Color is a linear RGBA color.
type Color struct {
	Red   float32
	Green float32
	Blue  float32
	Alpha float32
}

// Rect is a logical-pixel rectangle measured from the top-left.
type Rect struct {
	X      float32
	Y      float32
	Width  float32
	Height float32
}

// Size is a width and height in logical pixels.
type Size struct {
	Width  float32
	Height float32
}

// Point is one logical-pixel coordinate measured from the top-left.
type Point struct {
	X float32
	Y float32
}

// Rectangle is one solid paint primitive. ClipOf/HasClip capture the active
// clip intersection at paint time; renderers intersect Bounds with it.
type Rectangle struct {
	Bounds  Rect
	Color   Color
	Radius  float32
	Layer   uint16
	ClipOf  Rect
	HasClip bool
	// Order is where the rectangle was painted among every primitive of the
	// frame. Rectangles, triangles, shadows, images and text live in separate
	// lists; renderers compare Order to paint them in the order the application
	// called them. It never decreases along Rectangles.
	Order uint32
}

// ShadowStyle is one soft drop-shadow layer, the arguments of a CSS box-shadow: the
// shadow is the casting rectangle moved by OffsetX and OffsetY, grown by Spread
// on every side (shrunk when negative), and blurred over a Blur-wide band either
// side of its edge.
type ShadowStyle struct {
	OffsetX float32
	OffsetY float32
	Blur    float32
	Spread  float32
}

// Extent is how far the shadow reaches beyond the rectangle that casts it, in
// every direction.
func (style ShadowStyle) Extent() float32 {
	if style.Blur <= 0 {
		return 0
	}
	return style.Blur + max(style.Spread, 0) + max(style.OffsetX, -style.OffsetX, style.OffsetY, -style.OffsetY)
}

// Shadow is one soft shadow primitive: the shadow that the rounded rectangle
// Bounds and Radius casts, placed and blurred by Style and painted in Color. The
// casting rectangle is cut out of the shadow, so a translucent surface drawn over
// it is not darkened. ClipOf/HasClip capture the active clip like Rectangle's.
type Shadow struct {
	Bounds  Rect
	Radius  float32
	Color   Color
	Style   ShadowStyle
	Layer   uint16
	ClipOf  Rect
	HasClip bool
	// Order is where the shadow was painted among every primitive of the frame;
	// see Rectangle.Order. It never decreases along Shadows.
	Order uint32
}

// ShadowLevel is a step of the elevation scale shadcn takes from Tailwind CSS: the
// stronger the level, the higher a surface floats above the page.
type ShadowLevel uint8

const (
	// ShadowNone casts no shadow.
	ShadowNone ShadowLevel = iota
	// ShadowXS is shadow-xs, for controls that sit on the page: inputs, outline
	// buttons, switches and select triggers.
	ShadowXS
	// ShadowSM is shadow-sm, for a raised part of a control: the selected tab, a
	// slider thumb.
	ShadowSM
	// ShadowMD is shadow-md, for a surface opened over the page: popovers, menus
	// and select lists.
	ShadowMD
	// ShadowLG is shadow-lg, for a surface that covers part of the page: sheets and
	// submenus.
	ShadowLG
)

// shadowLayers are the box-shadow layers of each level, black at the given
// alpha, in the order they are painted (the last one nearest the surface).
var shadowLayers = [...][2]struct {
	style ShadowStyle
	alpha float32
}{
	ShadowXS: {{ShadowStyle{OffsetY: 1, Blur: 2}, 0.05}},
	ShadowSM: {{ShadowStyle{OffsetY: 1, Blur: 3}, 0.10}, {ShadowStyle{OffsetY: 1, Blur: 2, Spread: -1}, 0.10}},
	ShadowMD: {{ShadowStyle{OffsetY: 4, Blur: 6, Spread: -1}, 0.10}, {ShadowStyle{OffsetY: 2, Blur: 4, Spread: -2}, 0.10}},
	ShadowLG: {{ShadowStyle{OffsetY: 10, Blur: 15, Spread: -3}, 0.10}, {ShadowStyle{OffsetY: 4, Blur: 6, Spread: -4}, 0.10}},
}

// StrokeCoverage describes the uncut triangle of a stroke quad. All pieces
// cut from the same triangle use these coordinates for edge feathering.
type StrokeCoverage struct {
	Points   [3]Point
	EdgeMask uint8
}

// Triangle is one solid vector-mesh primitive. Paths are tessellated into
// triangles so native backends need no SVG parser or general geometry engine.
type Triangle struct {
	Points [3]Point
	// Color is the triangle's color, or, when Shaded, that of Points[0].
	Color Color
	// Shade holds the colors of Points[1] and Points[2] when Shaded. A shaded
	// triangle varies linearly from one vertex color to the next across its face,
	// straight (not premultiplied) RGBA as SVG gradients do; a gradient is a set of
	// them. Unshaded triangles ignore Shade.
	Shade  [2]Color
	Shaded bool
	Layer  uint16
	// EdgeMask marks the triangle edges that lie on the vector shape's outer
	// boundary. Bit 0 is Points[0]→Points[1], bit 1 is Points[1]→Points[2],
	// and bit 2 is Points[2]→Points[0]. Renderers feather only these edges;
	// shared tessellation edges stay fully covered.
	// Bit 3 marks one half of a stroke quad: the long edge is 0→1 when bit 0
	// is set, otherwise 2→0. Its opposite boundary is parallel through the
	// remaining point. Both boundaries constrain coverage, whichever half the
	// quad's internal diagonal assigns a pixel to.
	EdgeMask uint8
	// Coverage, when present, gives a flat clipped stroke its original
	// silhouette. Points and EdgeMask still control which pixels it owns.
	Coverage *StrokeCoverage
	ClipOf   Rect
	HasClip  bool
	// Order is where the triangle was painted among every primitive of the
	// frame; see Rectangle.Order. It is what keeps an icon drawn after a
	// highlight above it and one drawn before below it. It never decreases along
	// Triangles.
	Order uint32
}

// TextStyle describes one system-font line.
type TextStyle struct {
	Size   float32
	Weight float32
	Italic bool
	// TabularNums enables OpenType tabular numerals (tnum) so digits share a uniform
	// advance width and columns of numbers stay aligned. CoreText, DirectWrite, Pango
	// and ReferenceTextEngine support it. Web uses the font's default numeral style
	// for drawing, measurement, and editing geometry.
	TabularNums bool
	Color       Color
	// Face selects a proportional family without changing the interface font.
	// Mono lines use MonoFace instead.
	Face FontFace
	// Mono selects the system fixed-pitch font instead of the proportional
	// one and sets the line on its grid: every character stands on the cells of
	// Canvas.MonoCellSize, a wide character on two and a combining mark on the
	// cell of the character it follows (see Canvas.TextWidthStyle).
	Mono     bool
	MonoFace MonoFace
	// Direction is the paragraph direction of the line. The zero value takes it from
	// the first strong character of the text (UAX #9), which is what the platform's own
	// engine does. Set it for a line of a wrapped paragraph whose own first strong
	// character is not the paragraph's, so that every line of a Hebrew paragraph is
	// right-aligned and ordered right to left, including the one that starts with an
	// English name. It matters only to right-to-left text and neutral characters.
	Direction TextDirection
}

// TextDirection is the direction of a paragraph of text.
type TextDirection uint8

const (
	// DirectionAuto takes the direction of the first strong character of the text.
	DirectionAuto TextDirection = iota
	// DirectionLTR is left to right.
	DirectionLTR
	// DirectionRTL is right to left.
	DirectionRTL
)

// TextDirectionOf is the paragraph direction value has when no direction is set: right
// to left when its first strong character is Hebrew, Arabic or another right-to-left
// letter (UAX #9, rules P2 and P3), left to right otherwise. A paragraph that wraps takes
// it from its whole text and gives it to each line in TextStyle.Direction.
func TextDirectionOf(value string) TextDirection {
	if textmetrics.RightToLeft(value) {
		return DirectionRTL
	}
	return DirectionLTR
}

// MonoFace chooses a system-provided fixed-pitch font. The zero value is
// the platform's modern system mono. MonoClassic requests a traditional
// terminal face and falls back to MonoSystem when unavailable. Higher values
// are installed families named by MonoFamily, with the families that draw
// what they lack when made by MonoStack.
type MonoFace uint16

const (
	MonoSystem MonoFace = iota
	MonoClassic
)

// TextRun colors and places a stretch of a LabelRuns line: the Bytes bytes of
// the label's text that follow the previous run, drawn starting at cell Column
// and spanning Cells columns. Runs must cover the text in order and should
// split before every character that is not ASCII, so each such character sits
// on its own cell; a run holding a single character is centered within its
// Cells. Decorations are drawn across the run's whole cell span.
//
// The characters IsCellGlyph names — Block Elements, Box Drawing, Braille, the corner shapes of
// Geometric Shapes, Powerline and the Symbols for Legacy Computing — are not drawn from a font:
// the renderer draws their geometry in the cell, so neighbouring cells meet without a seam; see
// Canvas.CellGlyphGeometry. A whole shaped bidirectional run keeps these characters
// in the font so its shaping and visual order remain intact.
//
// Ligatures asks the fixed-pitch renderer to shape the run as one line instead
// of placing one glyph per cell, so a font's programming ligatures appear. The
// shaped run is fitted to the run's full cell span; it therefore needs ASCII
// text and at least two cells. A run that Canvas.FittedBidiMonoCarets measured
// is the exception: its mixed-direction label is shaped whole so its joins and
// caret positions survive. Other runs keep the one-glyph-per-cell rule.
type TextRun struct {
	Column    int32
	Bytes     int32
	Cells     int32
	Color     Color
	Weight    float32
	Italic    bool
	Underline bool
	Strike    bool
	Ligatures bool
}

// TextIdentity names one text label across frames for backends that retain
// rasterized text. Owner is a nonzero number for the application object that
// owns the text, and Item is that owner's stable number for the label. Two
// labels with the same pair name the same label even when they move in the
// paint list; a label whose content changes keeps its identity and is redrawn
// by content comparison. The zero value means no identity, which leaves
// position-based matching in place.
//
// An identity is a rendering hint: a backend that drops it spends more work but
// must draw the same pixels. Identities must be unique among the labels of one
// frame.
type TextIdentity struct {
	Owner uint32
	Item  uint64
}

// IsZero reports whether the identity is absent.
func (identity TextIdentity) IsZero() bool { return identity.Owner == 0 }

// Text is one immutable single-line label clipped like rectangles. A text
// with RunCount > 0 is a fixed-pitch grid line (see LabelRuns), as is a Mono
// label of a single direction (see LabelAligned); read its runs with
// Canvas.TextRuns.
type Text struct {
	Value     string
	Bounds    Rect
	Style     TextStyle
	CellWidth float32
	// Baseline is the row of a fixed-pitch line, counted from the top of Bounds, on which
	// its glyphs stand (Canvas.MonoBaseline): the font's own baseline in the line's cell.
	// It is 0 for proportional text and for a face the canvas cannot measure.
	Baseline float32
	RunFirst int32
	RunCount int32
	// Identity, when nonzero, names this label across frames so a backend can
	// retain its texture when the paint list reorders. See TextIdentity.
	Identity TextIdentity
	// Quad, while HasQuad, is where the label's picture lands instead of Bounds:
	// four corners in the order top-left, top-right, bottom-left, bottom-right,
	// in logical pixels, and the straight RGBA colour multiplied into the pixels
	// at each. Bounds stays the box the picture is rasterised in, so the text
	// keeps its layout and only its placement is warped.
	Quad    [4]Point
	Tint    [4]Color
	HasQuad bool
	Layer   uint16
	ClipOf  Rect
	HasClip bool
	// Order is where the label was painted among every primitive of the frame;
	// see Rectangle.Order. It never decreases along Texts.
	Order uint32
}

// Bitmap is immutable premultiplied BGRA pixel data. Pixels are stored top
// row first; Stride is bytes between rows and must be at least Width*4. The
// caller owns Pix and must keep it unchanged while a canvas can retain it.
// Native renderers upload the pixels lazily and identify unchanged content by
// ID and Version, so mutating Pix requires incrementing Version.
type Bitmap struct {
	Pix           []byte
	Width, Height int
	Stride        int
	ID            uint64
	Version       uint32
}

// NativeTexture is a texture a platform engine decoded a picture into, shared
// with the renderer: an NT handle on Windows, an IOSurface on macOS. ID is
// stable while the texture lives, Handle is how the platform's renderer opens
// it, and Version says how often its contents changed, so a renderer can tell
// a new frame from a repeat. The engine keeps the texture alive while it shows
// it; a canvas records only the fields it was given.
type NativeTexture struct {
	ID      uint64
	Handle  uintptr
	Width   int
	Height  int
	Version uint32
}

// Image is one bitmap or shared-texture draw. Source is measured in bitmap
// pixels. ClipOf and HasClip capture the active clip intersection at paint
// time. When Texture is set the whole texture is the image: Bitmap and Source
// are ignored.
type Image struct {
	Bitmap Bitmap
	// Texture, when set, is a GPU texture from a platform engine. The Windows
	// and macOS renderers draw it; a frame built for another platform drops
	// the image.
	Texture *NativeTexture
	Source  Rect
	Bounds  Rect
	Layer   uint16
	ClipOf  Rect
	HasClip bool
	// Backdrop marks an image drawn beneath every other primitive of the frame,
	// whatever layer they are on. See Canvas.DrawBackdrop.
	Backdrop bool
	// Radius rounds the image's corners: the pixels outside the rounded box are
	// not drawn. Zero is a square image.
	Radius float32
	// Fade is how much of the image is transparent, 1-opacity, the same
	// convention as Extra.fade: zero draws it fully opaque. It is a draw-time
	// value: changing it does not rebuild the image's texture.
	Fade float32
	// Tint, when Tinted is true, multiplies the image's pixels by a straight
	// RGBA color on the GPU (or in the software rasterizer) without modifying
	// or re-uploading the bitmap bytes. It is a draw-time value like Fade.
	Tint   Color
	Tinted bool
	// DevicePixels marks an image whose Bounds and Source are whole device pixels
	// and whole bitmap pixels, drawn one bitmap pixel to one device pixel. The
	// painter keeps it so, at a fractional display scale too, instead of rounding
	// it to logical pixels. See Surface.DrawPixels.
	DevicePixels bool
	// Order is where the image was painted among every primitive of the frame;
	// see Rectangle.Order. A backdrop is drawn beneath everything whatever its
	// Order. It never decreases along Images.
	Order uint32
}

// Role describes the platform-neutral semantic purpose of an interactive hit.
type Role uint8

const (
	RoleButton Role = iota + 1
	RoleLink
	RoleCheckbox
	RoleRadio
	RoleTab
	RoleMenuItem
	RoleCombobox
	RoleSwitch
	RoleTextField
	RoleSlider
	// RoleTerminal is a character-cell terminal. While it has focus the
	// keyboard is raw (see KeyEvent; HitOptions.TypeAhead gives any other hit
	// the same keyboard) and the application's text input is a
	// preedit surface at the cursor (see app.TextInput.Terminal).
	RoleTerminal
	// RoleGroup names a non-actionable region that belongs together, such as a
	// scroll viewport or a hover card's body. It can take focus but does not
	// activate with Enter or Space.
	RoleGroup
	// The popup container roles below belong to one surface, not to a control.
	// They are declared with Canvas.Container.
	RoleMenu
	RoleMenubar
	RoleListBox
	RoleOption
	RoleGrid
	RoleGridCell
	RoleHeading
	RoleStatus
	RoleSeparator
	// RoleProgressBar is a read-only progress indicator: it reports a value
	// between bounds while an operation runs, and activates nothing.
	RoleProgressBar
	// RoleColumnHeader is the header of a table's column that the user can
	// press, to sort the rows by it: HitOptions.Sort says how they are sorted.
	RoleColumnHeader
)

// roleNames are the names of the roles: what a selector or a printed tree calls
// them, in the order of the constants.
var roleNames = [...]string{
	RoleButton: "button", RoleLink: "link", RoleCheckbox: "checkbox", RoleRadio: "radio",
	RoleTab: "tab", RoleMenuItem: "menuitem", RoleCombobox: "combobox", RoleSwitch: "switch",
	RoleTextField: "textfield", RoleSlider: "slider", RoleTerminal: "terminal", RoleGroup: "group",
	RoleMenu: "menu", RoleMenubar: "menubar", RoleListBox: "listbox", RoleOption: "option",
	RoleGrid: "grid", RoleGridCell: "gridcell", RoleHeading: "heading", RoleStatus: "status",
	RoleSeparator: "separator", RoleProgressBar: "progressbar", RoleColumnHeader: "columnheader",
}

// String is the role's name as selectors and printed trees write it, such as
// "button" or "textfield". A region that declared no role is a plain "region".
func (role Role) String() string {
	if int(role) < len(roleNames) && roleNames[role] != "" {
		return roleNames[role]
	}
	return "region"
}

// RoleNamed is the role a name String gives stands for.
func RoleNamed(name string) (Role, bool) {
	for role, candidate := range roleNames {
		if candidate != "" && candidate == name {
			return Role(role), true
		}
	}
	return 0, false
}

// LiveRegion says how eagerly assistive technology announces a change to the
// content of a region, as aria-live does. The zero value announces nothing.
type LiveRegion uint8

const (
	LiveOff LiveRegion = iota
	// LivePolite announces a change when the user is idle.
	LivePolite
	// LiveAssertive announces a change at once.
	LiveAssertive
)

// SortDirection is how the rows under a column header are ordered by it, for
// assistive technology (aria-sort). The zero value is a column the rows are not
// sorted by.
type SortDirection uint8

const (
	SortNone SortDirection = iota
	SortAscending
	SortDescending
)

// ValueRange is the numeric value of a slider, a progress bar or a spinner:
// where it is, the bounds it moves between and the smallest step. Set is false
// for a control with no number to report.
type ValueRange struct {
	Now, Min, Max, Step float64
	Set                 bool
}

// PointerCursor selects the pointer shape while a hit is hovered or dragged.
// The zero value is the platform's ordinary arrow.
type PointerCursor uint8

const (
	PointerCursorDefault PointerCursor = iota
	PointerCursorText
	PointerCursorHand
	PointerCursorCrosshair
	PointerCursorWait
	PointerCursorResizeHorizontal
	PointerCursorResizeVertical
	PointerCursorResizeNWSE
	PointerCursorResizeNESW
	PointerCursorNotAllowed
	// PointerCursorGrabbing is the closed hand shown while dragging something
	// that can be grabbed.
	PointerCursorGrabbing
	// PointerCursorHidden removes the pointer entirely: for a surface that
	// draws its own pointer, such as a remote desktop.
	PointerCursorHidden
	// PointerCursorImage is the picture in HitOptions.CursorImage, as the
	// system's own pointer; the arrow while that is nil.
	PointerCursorImage
	// PointerCursorGrab is the open hand shown while hovering over something
	// that can be grabbed.
	PointerCursorGrab
)

// TextSelection describes text selected in a custom terminal or read-only control.
// Start and End are the selection's anchor and caret, in code-point offsets into
// HitOptions.Value; their order is significant. Text is the selected substring.
// Bounds contains one rectangle per visible selected row, in window logical
// pixels. An entirely offscreen selection has no rectangles. Keep the snapshot
// immutable and reuse it until the selection or its screen position changes.
type TextSelection struct {
	Text       string
	Start, End int
	Bounds     []Rect
}

// HitOptions describes interaction and accessibility state without a dynamic
// property bag. Zero values represent an enabled focusable button.
type HitOptions struct {
	Role   Role
	Cursor PointerCursor
	// CursorImage is the pointer shown over the hit when Cursor is
	// PointerCursorImage. The same value stays the same cursor: keep one while
	// the picture is unchanged, and make a new one when it changes.
	CursorImage *CursorImage
	// CursorImageAt is the pointer shown over the hit instead of CursorImage:
	// the runtime asks it for the picture at the pointer's place whenever the
	// pointer moves, so a hit whose pointer depends on what is under it can
	// follow the pointer without repainting the window. It applies only with
	// Cursor set to PointerCursorImage, and the same value stays the same
	// cursor, as with CursorImage.
	CursorImageAt CursorImageFunc
	Value         string
	// TextSelection exposes a custom terminal or read-only control's selection
	// independently of native text input. When Value is empty, Text is treated
	// as the complete accessible value and the selection is 0..runeCount(Text).
	TextSelection *TextSelection
	Hint          string
	Disabled      bool
	// FocusableWhenDisabled keeps a disabled control in the Tab order and
	// focusable, as Base UI's accordion, collapsible and tab triggers do; it
	// never activates. Pointer presses still skip it.
	FocusableWhenDisabled bool
	// SecondaryWhenDisabled, with Disabled, keeps the control the target of a
	// secondary press, so a context menu can still open on it. It stays inert to
	// primary presses, keys and activation. Use it where the disabled control
	// still has its own menu, such as a toolbar button the user can hide or move.
	SecondaryWhenDisabled bool
	Checked               bool
	// Mixed marks a checkbox in the indeterminate state (aria-checked="mixed").
	Mixed    bool
	Selected bool
	// MultiSelectable marks a list whose items the user can choose several of
	// at once (aria-multiselectable); with Canvas.ContainerWithOptions.
	MultiSelectable bool
	// Sort is how a column header orders the rows (aria-sort); with
	// RoleColumnHeader.
	Sort     SortDirection
	Expanded bool
	// Expandable marks a control that opens and closes something (a disclosure,
	// an accordion trigger, a menu with a submenu), so assistive technology
	// offers expand and collapse for it whichever state it is in now. A
	// combobox is always expandable.
	Expandable bool
	Multiline  bool
	ReadOnly   bool
	// Invalid marks a control whose value failed validation, for the runtime to
	// announce to assistive technology (aria-invalid). The control's own
	// appearance is the recipe's; this is its semantic state.
	Invalid bool
	// Secure marks a password field. Its Value is always dropped so no
	// accessibility, mirroring, or reload path can expose it, the runtime
	// masks what the platform text service draws, and the platform keeps the
	// host's input method off the field while it is focused.
	Secure bool
	// Description is a longer explanation than Hint, announced after the name
	// (aria-description).
	Description string
	// Level is the heading level, 1 to 9, or the nesting depth of a tree item.
	Level uint8
	// PosInSet and SetSize place an item among its siblings, counting from 1
	// (aria-posinset and aria-setsize). Zero means not stated.
	PosInSet, SetSize int32
	// Live makes the region announce changes to its content.
	Live LiveRegion
	// Range is the numeric value of a slider or a progress bar.
	Range     ValueRange
	SkipFocus bool
	// SkipTab keeps a focusable hit out of Tab traversal while leaving it
	// reachable by arrow keys, an explicit Focus, and labels. A roving group
	// (tabs, radios, a calendar grid) gives its selected item the tab stop and
	// marks every other item SkipTab.
	SkipTab bool
	// Backdrop marks a hit that only catches clicks away from an overlay, such
	// as the window-wide dismiss area behind a dialog or a menu. It is not a
	// control: a press on it dismisses the overlay as it would anywhere else,
	// including over a move region of a custom titlebar, which still moves the
	// window once the pointer drags (see MoveRegion).
	Backdrop bool
	// TakesEdge marks a control that keeps the window's resize edge for itself
	// where it reaches the border, as a scrollbar drawn up to the frame does. A
	// control under the pointer normally lets the edge resize the window; this
	// one takes the press instead, so the drag moves the thumb. The corners
	// still resize, so the window keeps a grip, and ordinary controls leave it
	// off so their edges keep resizing.
	TakesEdge bool
	// PassSecondary, on a Backdrop, makes a secondary press the way a native
	// menu takes it: the press dismisses the overlay as a click on the backdrop
	// would, and once the overlay is gone it is delivered again to whatever lies
	// under the pointer. A menu thereby moves to the next control that has one
	// in a single right click. Other buttons only dismiss. A dialog leaves it
	// off: it keeps the page behind it out of reach.
	PassSecondary bool
	// PassPrimary, on a Backdrop, is PassSecondary for a non-modal popover: a
	// primary press dismisses the overlay and is then delivered again to the
	// control beneath, so the first click outside both closes the popup and does
	// what the user aimed at, as a web popover does.
	PassPrimary bool
	// label makes the hit a label of its ID's control (see Canvas.HitLabel).
	label bool
	// Presentational makes the hit a region that only takes the pointer: a part of a
	// control over content that assistive technology already reads, such as the
	// painted words of a selectable text, which shows the text cursor over the
	// words. It has no accessibility node of its own and is never focused; a press
	// on it reaches its control as a press on any part does.
	Presentational bool
	// Autofocus gives the hit the keyboard in the paint where it first
	// appears, that is, when the previous paint did not declare its ID. Use it
	// for a page that should be ready to type into as soon as it is shown,
	// such as a terminal. A hit that stays painted keeps whatever focus the
	// user gave it.
	Autofocus bool
	// TextBounds, TextSize, TextWeight and TextColor describe the text a text field
	// paints: where it sits, how large it is, its weight and color. A native editor
	// that takes over the field draws exactly there, so focusing the field
	// does not move or resize its text. The runtime uses them wherever the
	// application's text input leaves its own bounds, size or color unset.
	TextBounds Rect
	TextSize   float32
	TextWeight float32
	TextFace   FontFace
	TextColor  Color
	// TextAlignment is the line's placement within TextBounds. Zero preserves
	// an ordinary input's left alignment; the component resolves its default.
	TextAlignment Alignment
	// TextScroll is how far a field that paints its own line has moved it left to keep
	// its caret in view, in pixels. The pointer that lands in the field and the input
	// method's window are placed from it, so they follow the glyphs the component drew
	// rather than where an unscrolled line would have started. A field the platform
	// editor paints scrolls its own line and leaves it 0.
	TextScroll float32
	// HideNativeOverlays asks the platform text service to keep its caret and
	// selection invisible while preserving native editing, IME and clipboard
	// behavior. Components that paint their own caret and selection set this
	// so the two presentations do not overlap.
	HideNativeOverlays bool
	// NavigationKeys asks Up, Down, PageUp and PageDown to reach the
	// application as raw gfx.KeyEvents while the field is focused, instead
	// of being consumed by the text system or moving its caret. Use it
	// for a search field, combobox or command palette with a dropdown.
	// Cursor placement, selection, Home/End, word navigation and
	// input-method composition remain native.
	// Honored by the macOS text system and app.Driver; the other platform
	// backends do not consult it yet.
	NavigationKeys bool
	// SelectAllOnFocus marks a text field whose whole value the runtime selects
	// when the keyboard enters it: the press that enters it, a Tab, or an initial
	// focus. The selection is made before the frame that shows the field, and the
	// press that entered it leaves it there rather than placing its caret; a drag
	// or a Shift-click from that press is the user's own. Presses in the field
	// after it takes the keyboard, double clicks, input-method composition and
	// editing are the field's as usual. See ui.SelectAllOnFocus.
	SelectAllOnFocus bool
	// EnterRouting asks Return to reach the application as a raw gfx.KeyEvent
	// while the field is focused, instead of inserting a line break: a
	// completion popup open over the field takes it to choose a candidate.
	// The field stays multi-line, so its layout, painting, paste folding and
	// accessibility are unchanged, and an input method still owns Return
	// while it composes.
	// Shift+Enter remains a line break.
	EnterRouting bool
	// TypeAhead makes a focused hit that is not a text field take typed text,
	// for type-to-search in a list, tree or table and for single-letter
	// commands. While it has focus the keyboard is raw as it is for a
	// RoleTerminal (see KeyEvent): printable characters and input-method input
	// arrive as text events (see app.Config.TextInput, which must return an
	// input for the hit), and every other key arrives as a KeyEvent. Declare it
	// on the hit that holds focus. It adds no cost to a window whose
	// application sets no TextInput provider.
	TypeAhead bool
	// Placement is set by a text field that lays its text out in rows itself
	// (a wrapping Textarea). The runtime then puts the caret where a press or
	// drag lands according to it, rather than the platform editor, which knows
	// one line only, and moves input-method windows to CaretBounds.
	Placement TextPlacement
}

// IsZero reports whether no option is set, so a caller can tell HitWith given
// nothing from one given options. The value cannot be compared with == for
// that, CursorImageAt being a function.
func (options HitOptions) IsZero() bool {
	return options.Role == 0 && options.Cursor == 0 && options.CursorImage == nil && options.CursorImageAt == nil &&
		options.Value == "" && options.TextSelection == nil && options.Hint == "" && !options.Disabled && !options.FocusableWhenDisabled && !options.SecondaryWhenDisabled &&
		!options.Checked && !options.Mixed && !options.Selected && !options.MultiSelectable && options.Sort == SortNone && !options.Expanded && !options.Expandable && !options.Multiline && !options.ReadOnly &&
		!options.Invalid && !options.Secure && options.Description == "" && options.Level == 0 && options.PosInSet == 0 && options.SetSize == 0 &&
		options.Live == 0 && options.Range == (ValueRange{}) && !options.SkipFocus && !options.SkipTab && !options.Backdrop && !options.PassSecondary &&
		!options.PassPrimary && !options.label && !options.Presentational && !options.Autofocus &&
		options.TextBounds == (Rect{}) && options.TextSize == 0 && options.TextWeight == 0 && options.TextFace == 0 && options.TextColor == (Color{}) && options.TextAlignment == 0 &&
		options.TextScroll == 0 && !options.HideNativeOverlays && !options.NavigationKeys && !options.EnterRouting && !options.SelectAllOnFocus && !options.TypeAhead && !options.TakesEdge && options.Placement == nil
}

// TextPlacement is what a text field that lays its own rows out tells the
// runtime about them, painted by the last frame. Offsets are byte offsets into
// the field's Value, which must be the text it paints.
type TextPlacement interface {
	// OffsetAt is the offset of the caret position nearest to a window point.
	// ok is false when the field has painted nothing to place a caret in.
	OffsetAt(point Point) (offset int, ok bool)
	// CaretBounds is where the caret was painted, in window coordinates, and
	// false while it is out of view.
	CaretBounds() (Rect, bool)
}

// HitText is the text-editor geometry of a hit declared through
// HitOptions.TextBounds, TextSize, TextWeight, TextColor and Placement. It is
// kept apart from Hit because it is large, only a text field asks for it, and
// every copy and comparison of a page's hits would otherwise carry it.
type HitText struct {
	Bounds    Rect
	Size      float32
	Weight    float32
	Face      FontFace
	Color     Color
	Alignment Alignment
	Placement TextPlacement
	// Scroll is HitOptions.TextScroll: how far a field that paints its own line moved
	// it left, which the geometry of the field's text is measured from.
	Scroll float32
}

// Hit is one pointer interaction region in back-to-front paint order. The zero
// ID is reserved for "no target". Label is the accessibility name of the region.
type Hit struct {
	ID     ID
	Bounds Rect
	Label  string
	Value  string
	Hint   string
	Scope  ID
	Layer  uint16
	Role   Role
	Cursor PointerCursor
	// CursorImageAt is one plus the index in Canvas.cursorImageAts of
	// HitOptions.CursorImageAt, or 0 when the hit declared none.
	CursorImageAt int32
	// CursorImage is HitOptions.CursorImage.
	CursorImage *CursorImage
	// TextSelection is the custom text selection supplied in HitOptions.
	TextSelection *TextSelection
	Disabled      bool
	// FocusableDisabled is HitOptions.FocusableWhenDisabled.
	FocusableDisabled bool
	// SecondaryWhenDisabled is HitOptions.SecondaryWhenDisabled.
	SecondaryWhenDisabled bool
	Checked               bool
	Mixed                 bool
	Selected              bool
	// MultiSelectable and Sort are the HitOptions fields of the same names.
	MultiSelectable bool
	Sort            SortDirection
	Expanded        bool
	// Offscreen says the hit is a control a scroll area scrolled out of view
	// (Canvas.ClipScroll): the keyboard reaches it, and its zero-area bounds,
	// on the edge of the view, are not something the pointer reaches.
	Offscreen bool
	// Expandable is HitOptions.Expandable.
	Expandable bool
	Multiline  bool
	ReadOnly   bool
	// Invalid is HitOptions.Invalid.
	Invalid   bool
	Secure    bool
	Focusable bool
	// Description, Level, PosInSet, SetSize, Live and Range are the
	// HitOptions fields of the same names.
	Description       string
	Level             uint8
	PosInSet, SetSize int32
	Live              LiveRegion
	Range             ValueRange
	// SkipTab is HitOptions.SkipTab.
	SkipTab bool
	// DialogFooter identifies the button row that takes Left/Right and Home/End.
	DialogFooter ID
	// Autofocus is HitOptions.Autofocus.
	Autofocus bool
	// Block marks an opaque region rather than a target: it has no ID and no
	// accessibility node, and presses inside it reach nothing declared before it.
	Block bool
	// BlockSurface marks a Block that is a surface of its own: presses inside it
	// still reach nothing, and the runtime reports Canvas.PointerOnSurface for
	// it, so a control painted on the surface can tell a pointer over the
	// surface's own blank area from a pointer outside the surface altogether.
	BlockSurface bool
	// Container marks a semantic region with no target: a menu, listbox, grid,
	// heading or status area. It is not hit-testable and declares no control.
	Container bool
	// Presentational is HitOptions.Presentational.
	Presentational bool
	// IsLabel marks a label of the control the ID names (see Canvas.HitLabel):
	// a press on it is a press on the control, it is no tab stop and no node of
	// its own, and its Label text names the control for assistive technology.
	IsLabel bool
	// Backdrop is HitOptions.Backdrop.
	Backdrop bool
	// TakesEdge is HitOptions.TakesEdge.
	TakesEdge bool
	// MovesWindow marks a region of a custom-titlebar or notification window that moves the
	// window when pressed (see Canvas.MoveRegion). It has no ID and no
	// accessibility node.
	MovesWindow bool
	// PassSecondary is HitOptions.PassSecondary.
	PassSecondary bool
	// PassPrimary is HitOptions.PassPrimary.
	PassPrimary bool
	// HideNativeOverlays is HitOptions.HideNativeOverlays.
	HideNativeOverlays bool
	// NavigationKeys is HitOptions.NavigationKeys.
	NavigationKeys bool
	// SelectAllOnFocus is HitOptions.SelectAllOnFocus.
	SelectAllOnFocus bool
	// EnterRouting is HitOptions.EnterRouting.
	EnterRouting bool
	// TypeAhead is HitOptions.TypeAhead.
	TypeAhead bool
	// Text is 1 + the index of this hit's text geometry in Canvas.hitTexts,
	// or 0 when the hit declared none. Use Canvas.HitText.
	Text int32
}

// Clip is one clipping rectangle restricting the primitives painted after it
// until the next PopClip with the same depth.
type Clip struct {
	Bounds Rect
	// Radius rounds the corners of Bounds (see Canvas.ClipRounded). The scissor a
	// primitive carries is still the rectangle; the corners are cut at record time.
	Radius float32
	// Scrolls says the clip is a scroll area's view (Canvas.ClipScroll).
	Scrolls bool
}

// Canvas retains paint primitives and hit regions in deterministic
// back-to-front order.
type Canvas struct {
	retries     int // paints taken back and painted again this frame (NoteRetry)
	rectangles  []Rectangle
	triangles   []Triangle
	shadows     []Shadow
	images      []Image
	tails       canvasTails // see releaseTail
	nativeViews []NativeView
	texts       []Text
	runs        []TextRun
	hits        []Hit
	hoverHints  []HoverHint

	hoverHintOwner Scope
	hoverHintSide  uint8
	// hitTexts holds the text geometry of the hits that declared any, in
	// declaration order; Hit.Text is one more than the entry's index.
	hitTexts []HitText
	// cursorImageAts holds the position-dependent pointer pictures of the hits
	// that declared any, in declaration order; Hit.CursorImageAt is one more
	// than the entry's index. hasCursorImageAt says whether any paint hit
	// declared one, so the runtime knows to ask for the pointer on every move.
	cursorImageAts   []CursorImageFunc
	hasCursorImageAt bool
	clips            []Clip
	overlayClips     []int // clip-stack baselines for floating content
	focusScopes      []ID
	layers           []uint16
	// order is the last paint order handed out this frame; every primitive gets
	// the next one (see Rectangle.Order).
	order         uint32
	pathPoints    []Point
	dashPoints    []Point // one dash's outline at a time, while pathPoints keeps the source
	contourEnds   []int32
	contourClosed []bool
	// iconPartCenters is where each contour of an icon in motion turns and grows,
	// rebuilt from the icon's own contour count on every painted frame.
	iconPartCenters []Point
	// iconContours holds the contours of an icon whose parts move, so a moving
	// glyph does not allocate the slice on every frame.
	iconContours []Icon
	// trimPoints and trimCommands are a trimmed contour's flattened points and
	// cut geometry, reused while its part animates.
	trimPoints   []Point
	trimCommands []PathCommand
	// iconTrimTriangles holds the fresh tessellation of a trimmed contour.
	iconTrimTriangles []iconTriangle
	pathBuilder       PathBuilder
	// gradientSource holds the flat triangles a path gradient recolors.
	gradientSource []Triangle
	// fillPoints is the outline of a gradient-filled rounded rectangle.
	fillPoints []Point
	// path and triangulation scratch survives Reset: reused every paint.
	strokeSideA []Point
	strokeSideB []Point
	strokeRing  []Point
	ringPoints  []Point
	// poseShapes and posePoints are the scratch of turning a posed
	// group's rectangles into vector shapes (presence.go).
	poseShapes      []Triangle
	posePoints      []Point
	ringEnds        []int32
	earcut          earcutScratch
	rings           []ringCacheEntry
	parentScratch   []int32
	consumedScratch []bool
	areasScratch    []float64
	edgeDir         []Point
	edgeNormal      []Point
	measurer        func(value string, size, weight float32) float32
	cellMeasurer    func(size float32, face MonoFace) (width, height float32)
	engine          TextEngine
	engineID        *byte           // lazy installation identity for embedded canvases
	aware           FontFamilyAware // engine, when it follows a family; nil otherwise
	monoCells       MonoCellEngine  // engine, when it measures fixed-pitch cells; nil otherwise
	// spans is what an engine writes a selection into. The engine is an interface, so
	// a caller's own buffer passed to it would escape to the heap on every paint.
	spans     []TextSpan
	cellSizes cellSizeMemos
	cell      cellGlyph // scratch of CellGlyphGeometry
	// cellCache holds the cell glyphs the last paints built, keyed by character
	// and metrics; it survives Reset and is bounded by cellCacheLimit.
	cellCache cellGlyphCache
	// fits remembers the lines FitLine cut; a different measurement empties it.
	fits    []fitEntry
	widths  *textWidths // allocated on the first engine measurement (text_widths.go)
	hovered ID
	// hoveredRole is the role of the hovered hit, when the runtime recorded one.
	// Components that draw content inside a menu use it to tell their own rows
	// from caller content under the pointer.
	hoveredRole Role
	// hoveredDisabled is the disabled hit under the pointer, which is never the
	// hovered one: it lets a tooltip describe a control that cannot be pressed.
	hoveredDisabled ID
	// onSurface reports whether the pointer is on a surface declared with
	// Canvas.BlockSurface, which is opaque to presses but says the pointer is on
	// it. A menu row uses it to tell the menu's own padding from the world outside
	// the menu.
	onSurface bool
	// titlebarLeading and titlebarTrailing are the window's TitlebarInsets, and
	// titlebarHeight is the height of its strip (TitlebarHeight).
	titlebarLeading, titlebarTrailing, titlebarHeight float32
	// touched is set once a finger has touched the window.
	touched bool
	// prevHovered is the hit the pointer was on at the end of the previous
	// paint, which is what HoverCrossed compares against.
	prevHovered                          ID
	hoverFromLayout, prevHoverFromLayout bool
	pressed                              ID
	focused                              ID
	scrollX                              float32
	scrollY                              float32
	trappedScope                         ID
	escapeTarget                         ID
	trapClaim, escapeClaim, initialClaim overlayClaim
	// clicked is the control whose click the event pass is delivering; listens
	// records that the last paint asked about clicks at all.
	clicked                     ID
	clickInfo                   ClickInfo
	eventPass, listensForClicks bool
	// See click_declare.go.
	painters, clickDeclaration bool
	clickAsks                  clickAsks
	// declaring is set while a page declares (BeginDeclaration); volatile, when
	// that declaration read the hover or the time (declaration.go). hoverOnly
	// is what the runtime said of the coming paint (SetHoverOnly).
	declaring, volatile, hoverOnly bool
	timeObservationDepth           uint32
	timeObserved                   bool
	afterPaint                     []func()
	// pointer is the pointer event the event pass is delivering; consumed records
	// that a control took it; pointerRegistrations counts requests this paint.
	pointer    PointerEvent
	hasPointer bool
	consumed   bool
	// nativeTextMenu is whether the window shows the system's text menu.
	nativeTextMenu       bool
	pointerRegistrations uint64
	initialFocusVisible  bool
	initialFocus         ID
	// focusRequest asks the runtime to focus one hit even without a trap, as a
	// non-modal popover does. The runtime honors a given request once, so
	// painting it every frame never pulls focus back after the user leaves.
	focusRequest ID
	focusOnce    ID
	// focusRelease takes the focus away from one hit if it still has it, and
	// focusReturns are the non-modal scopes that give the focus back on closing.
	focusRelease ID
	focusReturns []ID
	// The last paint's focus routing, for a paint that replays it without
	// running its painters (KeepFocusRouting). The stack of focus scopes is
	// not kept: a declaration leaves it empty.
	prevFocusReturns        []ID
	prevTrappedScope        ID
	prevEscapeTarget        ID
	prevInitialFocus        ID
	prevInitialFocusVisible bool
	prevTrapClaim           overlayClaim
	prevEscapeClaim         overlayClaim
	prevInitialClaim        overlayClaim
	// previous is the previous paint's primitives, kept for Replay (see replay.go).
	previous       previousPaint
	tree           *Tree
	iconCache      *iconCache
	iconPaintCache *iconPaintCache
	// iconBitmapCache keeps turned, mirrored and clipped bitmap icons; see
	// icon_bitmap.go.
	iconBitmapCache *iconBitmapCache
	pixelScale      float32 // survives Reset; zero is referenceScale
	focusVisible    bool
	// motion survives Reset: transitions span many paint passes.
	motion motionState
}

// SetMeasurer replaces the canvas's text measurement with a width function, in logical
// pixels, for a font size and weight; nil restores it. It takes precedence over the
// TextEngine and the reference metrics for every text query. An application does not
// need it: a backend installs the platform's engine (SetTextEngine). It exists for tests
// and tools that want exact, simple widths, such as one em per character.
func (canvas *Canvas) SetMeasurer(measure func(value string, size, weight float32) float32) {
	canvas.measurer = measure
	clear(canvas.fits)
}

// SetCellMeasurer replaces the reference fixed-pitch cell (0.6 of the size wide,
// 1.18 high) with a function returning the advance of one character cell and the
// height of one line at a size; nil restores it. Like SetMeasurer it is for tests
// and tools. It measures a cell but no baseline, so fixed-pitch lines keep the
// renderers' own row (MonoBaseline answers 0).
func (canvas *Canvas) SetCellMeasurer(measure func(size float32, face MonoFace) (width, height float32)) {
	canvas.cellMeasurer = measure
	canvas.cellSizes = cellSizeMemos{}
	// The fits memo caches Mono cuts, whose results depend on the cell width.
	clear(canvas.fits)
}

// CellSize is the size of one character cell of the fixed-pitch font at size,
// in logical pixels. The height is a whole number of pixels so rows of cells
// tile without seams.
func (canvas *Canvas) CellSize(size float32) (width, height float32) {
	return canvas.MonoCellSize(size, MonoSystem)
}

// MonoCellSize is the cell size of face at size, in logical pixels: the advance of the
// face's own font and the height of its line box rounded to a whole pixel (MonoCellMetrics),
// so a terminal's characters stand on the pitch they were designed for and rows are as
// tall as the font makes them, as in every native terminal. A canvas without such an
// engine, or a cell measurer installed for a test (SetCellMeasurer), answers with the
// reference cell: 0.6 of the size wide and 1.18 high, rounded up. The height is a whole
// number of pixels, so rows of cells tile without seams. On a canvas that knows the
// display scale (SetPixelScale) the width is a whole number of device pixels, rounded to
// the nearest and at least one: the edge between two cells is then a pixel edge, so a
// glyph that fills its cell, such as a powerline arrow, ends where the next cell's begins
// and no pixel column holds the glyphs of two cells drawn in two colors.
func (canvas *Canvas) MonoCellSize(size float32, face MonoFace) (width, height float32) {
	width, height, _, _, _ = canvas.monoCell(size, face)
	return width, height
}

// MonoBaseline is the row of a fixed-pitch line, counted from the top of a label height
// tall, on which its glyphs stand: the face's cell centered in the label, on the font's
// own baseline (MonoCellMetrics.CellBaseline). A label the height of one cell, as a
// terminal row is, puts its glyphs on the cell's baseline exactly; a taller one, as a
// line in a roomier row, centers the cell in it. It is 0 for a canvas that cannot measure
// the face, and for a label of no height: the renderers then place the line by their own
// rule.
func (canvas *Canvas) MonoBaseline(size float32, face MonoFace, height float32) float32 {
	_, cell, baseline, _, _ := canvas.monoCell(size, face)
	if cell <= 0 || baseline <= 0 || height <= 0 {
		return 0
	}
	return (height-cell)/2 + baseline
}

// monoCell is MonoCellSize, the baseline of the cell and the thicknesses of the face's own
// light and heavy box drawing strokes, measured once per face, size, scale and font
// generation. The baseline is 0 and the strokes the reference thickness when no engine
// measured the face.
func (canvas *Canvas) monoCell(size float32, face MonoFace) (width, height, baseline, rule, heavy float32) {
	if size <= 0 {
		return 0, 0, 0, 0, 0
	}
	if !validMonoFace(face) {
		face = MonoSystem
	}
	generation := canvas.FontGeneration()
	if width, height, baseline, rule, heavy, ok := canvas.cellSizes.find(size, face, canvas.pixelScale, generation); ok {
		return width, height, baseline, rule, heavy
	}
	width, height = size*textmetrics.MonoAdvance, size*textmetrics.MonoLine
	switch {
	case canvas.cellMeasurer != nil:
		if w, h := canvas.cellMeasurer(size, face); w > 0 && h > 0 {
			width, height = w, h
		}
	case canvas.monoCells != nil:
		if cell := canvas.monoCells.MonoCell(size, face); cell.Line() > 0 && cell.Advance > 0 {
			width, height, baseline = cell.Advance, cell.CellHeight(), cell.CellBaseline()
			rule, heavy = cell.Rule, cell.HeavyRule
		}
	}
	if rule <= 0 {
		// No engine measured the face, or its font has no box drawing glyph: the
		// reference thickness stands in, in the font's own units so it follows the size.
		rule = size * textmetrics.MonoRule
	}
	if heavy <= 0 {
		// A face that draws a heavy line reports both; one that lacks the heavy glyph,
		// or no engine at all, gets the weight a heavy stroke has against a light one.
		heavy = rule * 2
	}
	heavy = max(heavy, rule)
	// A font's own cell is whole already (MonoCellMetrics.CellHeight); the reference cell
	// and a measurer's answer are rounded up, as they always were.
	height = float32(int32(height + 0.999))
	if canvas.pixelScale > 0 {
		width = float32(math.Max(math.Floor(float64(width)*float64(canvas.pixelScale)+0.5), 1)) / canvas.pixelScale
	}
	canvas.cellSizes.put(cellSizeMemo{size: size, width: width, height: height, baseline: baseline, rule: rule, heavy: heavy, face: face, scale: canvas.pixelScale, generation: generation})
	return width, height, baseline, rule, heavy
}

// cellSizeMemo is one remembered MonoCellSize answer.
type cellSizeMemo struct {
	size, width, height, baseline, rule, heavy float32
	face                                       MonoFace
	scale                                      float32 // the canvas's pixel scale the width was made whole for
	generation                                 uint32  // the font generation it was measured in
	filled                                     bool
}

// cellSizeMemos remembers the last few MonoCellSize answers: a terminal asks every
// paint for the same size, and a window shows a few faces and sizes at once. Measuring
// a font is shaping a line, so a face alternating with another must not measure twice
// per paint.
type cellSizeMemos struct {
	entries [4]cellSizeMemo
	next    int
}

func (memos *cellSizeMemos) find(size float32, face MonoFace, scale float32, generation uint32) (width, height, baseline, rule, heavy float32, ok bool) {
	for i := range memos.entries {
		memo := &memos.entries[i]
		if memo.filled && memo.size == size && memo.face == face && memo.scale == scale && memo.generation == generation {
			return memo.width, memo.height, memo.baseline, memo.rule, memo.heavy, true
		}
	}
	return 0, 0, 0, 0, 0, false
}

func (memos *cellSizeMemos) put(memo cellSizeMemo) {
	memo.filled = true
	memos.entries[memos.next] = memo
	memos.next = (memos.next + 1) % len(memos.entries)
}

// TextWidth measures one regular-weight line. Text drawn in another weight is measured
// with TextWidthWeight.
func (canvas *Canvas) TextWidth(value string, size float32) float32 {
	return canvas.TextWidthWeight(value, size, WeightRegular)
}

// TextWidthWeight measures one line at a weight (TextStyle.Weight): with the platform's
// TextEngine when the backend installed one, the same shaped line that is
// drawn, so the width is the glyphs' width; with the reference metrics
// (internal/textmetrics) otherwise, the same on every platform whatever fonts
// are installed. A heavier weight is wider; measure a label at the weight it is drawn
// with.
func (canvas *Canvas) TextWidthWeight(value string, size, weight float32) float32 {
	if value == "" {
		return 0
	}
	if canvas.measurer != nil {
		if width := canvas.measurer(value, size, weight); width > 0 {
			return width
		}
	}
	if canvas.engine != nil {
		if width := canvas.cachedWidth(textWidthKey{value: value, size: size, weight: weight}); width > 0 {
			return width
		}
	}
	return textmetrics.Width(value, size, weight)
}

// TextWidthStyle is TextWidthWeight for a style that may be italic or fixed-pitch: the width of
// value in the italic face of the interface font when style.Italic is set and the text engine
// shapes one (gfx.StyledTextEngine), and in the regular face otherwise. A style.Mono text is
// every character on the cells of its face (MonoCellSize), as a Mono Label draws it, so its
// width is the cell times the cells it covers: one for each character, two for a wide one
// (East Asian Width F or W) and none for a combining mark. Only Size, Weight, Italic,
// TabularNums, Mono, Face and MonoFace of the style matter.
func (canvas *Canvas) TextWidthStyle(value string, style TextStyle) float32 {
	if style.Mono {
		return canvas.monoWidth(value, style)
	}
	if (style.Face != 0 || style.TabularNums) && canvas.measurer == nil {
		if _, ok := canvas.engine.(FaceTextEngine); ok {
			return canvas.cachedWidth(textWidthKey{value: value, size: style.Size, weight: style.Weight, face: style.Face, italic: style.Italic, tabular: style.TabularNums})
		}
		if style.TabularNums && canvas.engine == nil {
			return textmetrics.WidthTabular(value, style.Size, style.Weight)
		}
	}
	if !style.Italic || value == "" {
		return canvas.TextWidthWeight(value, style.Size, style.Weight)
	}
	if canvas.measurer != nil {
		return canvas.TextWidthWeight(value, style.Size, style.Weight)
	}
	if _, ok := canvas.engine.(StyledTextEngine); ok {
		if width := canvas.cachedWidth(textWidthKey{value: value, size: style.Size, weight: style.Weight, italic: true}); width > 0 {
			return width
		}
	}
	return canvas.TextWidthWeight(value, style.Size, style.Weight)
}

// Reset discards all retained primitives while keeping the backing arrays
// for the next paint pass.
func (canvas *Canvas) Reset() {
	canvas.timeObservationDepth, canvas.timeObserved = 0, false
	canvas.afterPaint = nil
	canvas.rotate()
	canvas.rectangles = canvas.rectangles[:0]
	canvas.triangles = canvas.triangles[:0]
	canvas.shadows = canvas.shadows[:0]
	canvas.images = canvas.images[:0]
	canvas.nativeViews = canvas.nativeViews[:0]
	canvas.texts = canvas.texts[:0]
	canvas.runs = canvas.runs[:0]
	canvas.hits = canvas.hits[:0]
	canvas.hoverHints = canvas.hoverHints[:0]
	canvas.hoverHintOwner, canvas.hoverHintSide = 0, 0
	canvas.hitTexts = canvas.hitTexts[:0]
	canvas.cursorImageAts = canvas.cursorImageAts[:0]
	canvas.hasCursorImageAt = false
	canvas.clips = canvas.clips[:0]
	canvas.overlayClips = canvas.overlayClips[:0]
	canvas.prevFocusReturns = append(canvas.prevFocusReturns[:0], canvas.focusReturns...)
	canvas.prevTrappedScope, canvas.prevEscapeTarget, canvas.prevInitialFocus = canvas.trappedScope, canvas.escapeTarget, canvas.initialFocus
	canvas.prevInitialFocusVisible = canvas.initialFocusVisible
	canvas.prevTrapClaim, canvas.prevEscapeClaim, canvas.prevInitialClaim = canvas.trapClaim, canvas.escapeClaim, canvas.initialClaim
	canvas.motion.prevHitMotions = append(canvas.motion.prevHitMotions[:0], canvas.motion.hitMotions...)
	canvas.focusScopes = canvas.focusScopes[:0]
	canvas.layers = canvas.layers[:0]
	canvas.order = 0
	canvas.pathPoints = canvas.pathPoints[:0]
	canvas.contourEnds = canvas.contourEnds[:0]
	canvas.contourClosed = canvas.contourClosed[:0]
	canvas.iconPartCenters = canvas.iconPartCenters[:0]
	canvas.iconContours = canvas.iconContours[:0]
	canvas.trimPoints = canvas.trimPoints[:0]
	canvas.trimCommands = canvas.trimCommands[:0]
	canvas.iconTrimTriangles = canvas.iconTrimTriangles[:0]
	canvas.motion.open = canvas.motion.open[:0]
	canvas.motion.hitMotions = canvas.motion.hitMotions[:0]
	canvas.trappedScope = ID{}
	canvas.escapeTarget = ID{}
	canvas.initialFocus = ID{}
	canvas.initialFocusVisible = false
	canvas.focusRequest = ID{}
	canvas.focusOnce = ID{}
	canvas.focusRelease = ID{}
	canvas.focusReturns = canvas.focusReturns[:0]
	canvas.trapClaim, canvas.escapeClaim, canvas.initialClaim = overlayClaim{}, overlayClaim{}, overlayClaim{}
	canvas.prevHovered = canvas.hovered
	canvas.prevHoverFromLayout = canvas.hoverFromLayout
	canvas.listensForClicks = false
	canvas.clickAsks, canvas.painters = clickAsksUnknown, false
	canvas.pointerRegistrations = 0
}

// Trim releases backing arrays whose capacity has outgrown their content.
// Reset keeps the arrays for the next paint, which is right for a steady page
// but wrong after a one-off large one: without Trim, a page with 100,000 hits
// would keep that capacity for the life of the application. The painter calls
// it after publishing a frame. An application that owns a Canvas directly may
// call it after painting, once the previous frame has been handed to the
// platform; do not call it right after Reset, when the slices are empty, or a
// large steady page would reallocate every frame. It keeps the current
// contents, so it is safe between frames.
func (canvas *Canvas) Trim() { canvas.trim(trimFloor) }

// Shrink is Trim for a page that has settled well below what it once held (a
// list of thousands of rows replaced by a few, the page quiet since): it gives
// back the arrays of every list far larger than what the paint holds, however
// small. Trim runs after every frame and keeps a list of up to trimFloor
// entries whatever it holds now, so a page whose lists change size from one
// frame to the next (a resize, a page switch) does not give back an array to
// grow it again in the next frame; Shrink is for when the page has said it
// will not.
func (canvas *Canvas) Shrink() {
	canvas.motion.sparePresences = nil
	canvas.trim(shrinkFloor)
}

const (
	// trimFloor is the capacity below which Trim keeps a list's array.
	trimFloor = 4096
	// shrinkFloor is the capacity below which Shrink keeps it.
	shrinkFloor = 512
)

func (canvas *Canvas) trim(floor int) {
	// The previous paint's arrays are trimmed whether or not a hold keeps
	// them: one no longer held keeps its arrays, empty, for the next hold.
	canvas.trimPrevious(floor)
	// A list cut short by Reset keeps what it held in its array: a picture no
	// longer drawn, the labels of hits that are gone. Clear what this paint did
	// not reach of what an earlier one did.
	releaseTail(canvas.triangles, &canvas.tails.triangles)
	releaseTail(canvas.images, &canvas.tails.images)
	releaseTail(canvas.texts, &canvas.tails.texts)
	releaseTail(canvas.hits, &canvas.tails.hits)
	releaseTail(canvas.hoverHints, &canvas.tails.hoverHints)
	releaseTail(canvas.hitTexts, &canvas.tails.hitTexts)
	releaseTail(canvas.cursorImageAts, &canvas.tails.cursorImageAts)
	releaseTail(canvas.nativeViews, &canvas.tails.nativeViews)
	canvas.rectangles = trimCapacity(canvas.rectangles, floor)
	canvas.triangles = trimCapacity(canvas.triangles, floor)
	canvas.shadows = trimCapacity(canvas.shadows, floor)
	canvas.images = trimCapacity(canvas.images, floor)
	canvas.nativeViews = trimCapacity(canvas.nativeViews, floor)
	canvas.texts = trimCapacity(canvas.texts, floor)
	canvas.runs = trimCapacity(canvas.runs, floor)
	canvas.hits = trimCapacity(canvas.hits, floor)
	canvas.hoverHints = trimCapacity(canvas.hoverHints, floor)
	canvas.hitTexts = trimCapacity(canvas.hitTexts, floor)
	canvas.cursorImageAts = trimCapacity(canvas.cursorImageAts, floor)
	canvas.clips = trimCapacity(canvas.clips, floor)
	canvas.overlayClips = trimCapacity(canvas.overlayClips, floor)
	canvas.focusScopes = trimCapacity(canvas.focusScopes, floor)
	canvas.focusReturns = trimCapacity(canvas.focusReturns, floor)
	canvas.prevFocusReturns = trimCapacity(canvas.prevFocusReturns, floor)
	canvas.layers = trimCapacity(canvas.layers, floor)
	canvas.pathPoints = trimCapacity(canvas.pathPoints, floor)
	canvas.contourEnds = trimCapacity(canvas.contourEnds, floor)
	canvas.contourClosed = trimCapacity(canvas.contourClosed, floor)
	canvas.iconPartCenters = trimCapacity(canvas.iconPartCenters, floor)
	canvas.iconContours = trimCapacity(canvas.iconContours, floor)
	canvas.trimPoints = trimCapacity(canvas.trimPoints, floor)
	canvas.trimCommands = trimCapacity(canvas.trimCommands, floor)
	canvas.iconTrimTriangles = trimCapacity(canvas.iconTrimTriangles, floor)
	canvas.pathBuilder.commands = trimCapacity(canvas.pathBuilder.commands, floor)
	canvas.gradientSource = trimCapacity(canvas.gradientSource, floor)
	canvas.fillPoints = trimCapacity(canvas.fillPoints, floor)
	canvas.strokeSideA = trimCapacity(canvas.strokeSideA, floor)
	canvas.strokeSideB = trimCapacity(canvas.strokeSideB, floor)
	canvas.strokeRing = trimCapacity(canvas.strokeRing, floor)
	canvas.ringPoints = trimCapacity(canvas.ringPoints, floor)
	canvas.poseShapes = trimCapacity(canvas.poseShapes, floor)
	canvas.posePoints = trimCapacity(canvas.posePoints, floor)
	canvas.ringEnds = trimCapacity(canvas.ringEnds, floor)
	canvas.parentScratch = trimCapacity(canvas.parentScratch, floor)
	canvas.consumedScratch = trimCapacity(canvas.consumedScratch, floor)
	canvas.areasScratch = trimCapacity(canvas.areasScratch, floor)
	canvas.edgeDir = trimCapacity(canvas.edgeDir, floor)
	canvas.edgeNormal = trimCapacity(canvas.edgeNormal, floor)
	canvas.spans = trimCapacity(canvas.spans, floor)
	canvas.earcut.points = trimCapacity(canvas.earcut.points, floor)
	canvas.earcut.ends = trimCapacity(canvas.earcut.ends, floor)
	canvas.earcut.nodes = trimCapacity(canvas.earcut.nodes, floor)
	canvas.earcut.triangles = trimCapacity(canvas.earcut.triangles, floor)
	canvas.earcut.holes = trimCapacity(canvas.earcut.holes, floor)
	canvas.motion.hitMotions = trimCapacity(canvas.motion.hitMotions, floor)
	canvas.motion.prevHitMotions = trimCapacity(canvas.motion.prevHitMotions, floor)
}

// trimCapacity keeps a slice's content but gives back its backing array when
// it is far larger than the content. The thresholds keep a steady page from
// reallocating every frame; only a peak that has already passed is released.
func trimCapacity[T any](items []T, floor int) []T {
	const ratio = 4
	if cap(items) <= floor || len(items)*ratio >= cap(items) {
		return items
	}
	next := make([]T, len(items), max(len(items)*2, floor/64))
	copy(next, items)
	return next
}

// DrawBitmap appends a complete bitmap draw. Invalid or empty bitmaps are
// ignored. Pixels are sampled linearly into bounds.
func (canvas *Canvas) DrawBitmap(bitmap Bitmap, bounds Rect) {
	canvas.DrawBitmapRegion(bitmap, Rect{Width: float32(bitmap.Width), Height: float32(bitmap.Height)}, bounds)
}

// DrawBitmapRegion appends a source region of bitmap sampled into bounds.
// Source is clipped to the bitmap without allocating or copying pixels.
func (canvas *Canvas) DrawBitmapRegion(bitmap Bitmap, source, bounds Rect) {
	canvas.DrawBitmapShaded(bitmap, source, bounds, 0, 0)
}

// DrawBitmapShaded appends a source region of bitmap sampled into bounds with its
// corners rounded to radius and faded by fade (1-opacity); zero keeps the plain
// square, opaque image DrawBitmapRegion draws.
func (canvas *Canvas) DrawBitmapShaded(bitmap Bitmap, source, bounds Rect, radius, fade float32) {
	canvas.drawBitmap(bitmap, source, bounds, radius, fade, Color{}, false)
}

// DrawBitmapTinted appends a complete bitmap draw multiplied by the straight
// RGBA color tint. Invalid or empty bitmaps are ignored. Pixels are sampled
// linearly into bounds and tinted on the GPU without re-multiplying or
// re-uploading pixel bytes.
func (canvas *Canvas) DrawBitmapTinted(bitmap Bitmap, bounds Rect, tint Color) {
	canvas.DrawBitmapShadedTinted(bitmap, Rect{Width: float32(bitmap.Width), Height: float32(bitmap.Height)}, bounds, 0, 0, tint)
}

// DrawBitmapShadedTinted appends a source region of bitmap sampled into bounds
// with its corners rounded to radius, faded by fade (1-opacity), and multiplied
// by the straight RGBA color tint. Zero radius, zero fade, and opaque white
// tint match DrawBitmapRegion.
func (canvas *Canvas) DrawBitmapShadedTinted(bitmap Bitmap, source, bounds Rect, radius, fade float32, tint Color) {
	canvas.drawBitmap(bitmap, source, bounds, radius, fade, tint, true)
}

func (canvas *Canvas) drawBitmap(bitmap Bitmap, source, bounds Rect, radius, fade float32, tint Color, tinted bool) {
	if bitmap.Width <= 0 || bitmap.Height <= 0 || bitmap.Stride < bitmap.Width*4 || bounds.Width <= 0 || bounds.Height <= 0 {
		return
	}
	required := (bitmap.Height-1)*bitmap.Stride + bitmap.Width*4
	if required < 0 || len(bitmap.Pix) < required {
		return
	}
	left := max(source.X, 0)
	top := max(source.Y, 0)
	right := min(source.X+source.Width, float32(bitmap.Width))
	bottom := min(source.Y+source.Height, float32(bitmap.Height))
	if left >= right || top >= bottom {
		return
	}
	image := Image{
		Bitmap: bitmap,
		Source: Rect{X: left, Y: top, Width: right - left, Height: bottom - top},
		Bounds: bounds,
		Radius: max(radius, 0),
		Fade:   min(max(fade, 0), 1),
		Tint:   tint,
		Tinted: tinted,
		Layer:  canvas.currentLayer(),
		Order:  canvas.nextOrder(),
	}
	image.ClipOf, image.HasClip = canvas.clipSnapshot()
	canvas.images = append(canvas.images, image)
}

// DrawTexture appends a shared texture sampled into bounds, faded by fade
// (1-opacity), with square corners. The texture is drawn where the engine
// decoded it, without a copy through memory. A nil texture, one with no
// identity or no handle, one with a non-positive size, and bounds with no
// area are ignored. The canvas records a copy of the texture's fields, so the
// caller may reuse its value and later changes to it are not seen.
func (canvas *Canvas) DrawTexture(texture *NativeTexture, bounds Rect, fade float32) {
	if texture == nil || texture.ID == 0 || texture.Handle == 0 || texture.Width <= 0 || texture.Height <= 0 || bounds.Width <= 0 || bounds.Height <= 0 {
		return
	}
	recorded := *texture
	image := Image{
		Texture: &recorded,
		Bounds:  bounds,
		Fade:    min(max(fade, 0), 1),
		Layer:   canvas.currentLayer(),
		Order:   canvas.nextOrder(),
	}
	image.ClipOf, image.HasClip = canvas.clipSnapshot()
	canvas.images = append(canvas.images, image)
}

// DrawBackdrop appends a source region of bitmap sampled into bounds beneath
// everything else the frame paints: every rectangle, text and image of every
// layer, so that translucent surfaces let it show through. It is not clipped and
// belongs to no layer. At most one backdrop is meaningful; with several, they
// stack in the order given. Invalid or empty bitmaps are ignored.
// DrawBitmapPixels paints bitmap with its top-left corner on the device pixel
// nearest origin, one bitmap pixel to one device pixel, and returns the logical
// rectangle it covers. It is DrawBitmapRegion for a picture whose pixels are the
// screen's, as Surface.DrawPixels is for a surface: the canvas must know the
// display scale (SetPixelScale), and without it a device pixel is taken to be
// half a logical one.
func (canvas *Canvas) DrawBitmapPixels(bitmap Bitmap, origin Point) Rect {
	scale := canvas.PixelScale()
	if scale <= 0 {
		scale = 1
	}
	left, top := deviceEdge(origin.X, scale), deviceEdge(origin.Y, scale)
	covered := Rect{
		X: float32(left) / scale, Y: float32(top) / scale,
		Width: float32(bitmap.Width) / scale, Height: float32(bitmap.Height) / scale,
	}
	before := len(canvas.images)
	canvas.DrawBitmap(bitmap, covered)
	if len(canvas.images) > before {
		canvas.images[before].DevicePixels = true
	}
	return covered
}

func (canvas *Canvas) DrawBackdrop(bitmap Bitmap, source, bounds Rect) {
	before := len(canvas.images)
	canvas.DrawBitmapRegion(bitmap, source, bounds)
	if len(canvas.images) == before {
		return
	}
	image := &canvas.images[before]
	image.Layer, image.ClipOf, image.HasClip, image.Backdrop = 0, Rect{}, false, true
}

// Fill appends a solid rectangle. On a canvas that knows the display scale (SetPixelScale) its
// edges land on whole device pixels, so a panel or a divider is not a blur of two.
func (canvas *Canvas) Fill(bounds Rect, color Color) {
	canvas.appendRectangle(canvas.snapRect(bounds, 0), color, 0)
}

// Rounded appends a solid rounded rectangle, its edges snapped as Fill's are.
func (canvas *Canvas) Rounded(bounds Rect, radius float32, color Color) {
	canvas.appendRectangle(canvas.snapRect(bounds, radius), color, radius)
}

func (canvas *Canvas) appendRectangle(bounds Rect, color Color, radius float32) {
	if clip, ok := canvas.roundedClip(); ok && canvas.appendRectangleRounded(clip, bounds, color, radius) {
		return
	}
	rectangle := Rectangle{Bounds: bounds, Color: color, Radius: radius, Layer: canvas.currentLayer(), Order: canvas.nextOrder()}
	rectangle.ClipOf, rectangle.HasClip = canvas.clipSnapshot()
	canvas.rectangles = append(canvas.rectangles, rectangle)
}

// Shadow appends one soft shadow layer cast by the rounded rectangle bounds. Draw
// it before the surface it belongs to: the rectangle itself is cut out of the
// shadow, so only the part that falls outside it is painted, and a shadow
// without Blur paints nothing. The shadow reaches style.Extent beyond bounds, and
// the canvas clip cuts it like any other shape.
func (canvas *Canvas) Shadow(bounds Rect, radius float32, style ShadowStyle, color Color) {
	if style.Blur <= 0 || color.Alpha <= 0 || bounds.Width <= 0 || bounds.Height <= 0 {
		return
	}
	if canvas.pixelScale > 0 {
		// The edge the shadow is cut out along is the edge of the surface drawn over it.
		bounds = canvas.snapBox(bounds, radius)
	}
	shadow := Shadow{
		Bounds: bounds, Radius: radius, Color: color, Style: style, Layer: canvas.currentLayer(),
		Order: canvas.nextOrder(),
	}
	shadow.ClipOf, shadow.HasClip = canvas.clipSnapshot()
	canvas.shadows = append(canvas.shadows, shadow)
}

// Elevate appends the shadow of a level of the elevation scale, one or two
// layers cast by the rounded rectangle bounds. Draw it before the surface.
func (canvas *Canvas) Elevate(bounds Rect, radius float32, level ShadowLevel) {
	canvas.ElevateFaded(bounds, radius, level, 1)
}

// ElevateFaded is Elevate with the shadow's opacity multiplied by opacity, 0 to 1,
// for a surface that is itself drawn faded.
func (canvas *Canvas) ElevateFaded(bounds Rect, radius float32, level ShadowLevel, opacity float32) {
	if level == ShadowNone || int(level) >= len(shadowLayers) || opacity <= 0 {
		return
	}
	opacity = min(opacity, 1)
	for _, layer := range shadowLayers[level] {
		if layer.alpha > 0 {
			canvas.Shadow(bounds, radius, layer.style, Color{Alpha: layer.alpha * opacity})
		}
	}
}

// Border appends an outer border and inset fill.
func (canvas *Canvas) Border(bounds Rect, width float32, border, fill Color) {
	canvas.RoundedBorder(bounds, 0, width, border, fill)
}

// RoundedBorder appends a rounded border and inset fill. On a canvas that knows the display scale
// the outer edge lands on whole device pixels and the border is a whole number of them, the same
// on all four sides and at least one: a 1 point border at 150% is one pixel, not a pixel and a
// half blurred over two, as a browser draws it.
func (canvas *Canvas) RoundedBorder(bounds Rect, radius, width float32, border, fill Color) {
	// An element with no fill is an outline: painting the border as a solid
	// backing and then a transparent interior would turn it into a filled box.
	// RoundedOutline strokes the same ring and leaves what is behind it alone.
	if fill == (Color{}) {
		canvas.RoundedOutline(bounds, radius, width, border)
		return
	}
	if canvas.pixelScale > 0 {
		bounds = canvas.snapBox(bounds, radius)
		width = canvas.borderWidth(width)
	}
	canvas.appendRectangle(bounds, border, radius)
	if bounds.Width > width*2 && bounds.Height > width*2 {
		canvas.appendRectangle(Rect{
			X: bounds.X + width, Y: bounds.Y + width,
			Width: bounds.Width - width*2, Height: bounds.Height - width*2,
		}, fill, max(radius-width, 0))
	}
}

// hairline is the thickness, in logical pixels, up to which a rectangle is a line: a border, a
// divider, a focus ring. Its thickness is kept whatever its position.
const hairline = 2

// snapRect puts the edges of a rectangle on whole device pixels. A square-cornered rectangle
// rounds both edges, so neighbours that meet at a logical edge meet at a device edge. A rounded
// one rounds its start and its size, since two rounded edges could make a circle an ellipse a pixel
// wider than high. A hairline rounds its start and keeps a thickness of whole pixels
// (borderWidth): rounding both edges would make it one pixel at one position and two at the next.
func (canvas *Canvas) snapRect(bounds Rect, radius float32) Rect {
	if canvas.pixelScale <= 0 || bounds.Width <= 0 || bounds.Height <= 0 {
		return bounds
	}
	bounds.X, bounds.Width = canvas.snapSpan(bounds.X, bounds.Width, radius > 0, true)
	bounds.Y, bounds.Height = canvas.snapSpan(bounds.Y, bounds.Height, radius > 0, true)
	return bounds
}

// snapBox is snapRect for the outer edge of a bordered box, which is a box whatever its size: it
// has no hairline rule.
func (canvas *Canvas) snapBox(bounds Rect, radius float32) Rect {
	return canvas.SnapBox(bounds, radius)
}

// SnapBox is bounds as a bordered box of the given corner radius lands on the display's pixels
// (see SetPixelScale): the rectangle RoundedBorder paints. A mark drawn inside such a box
// centers on this one, not on the logical bounds, which differ at a scale where the box is
// not a whole number of pixels. With no scale set, bounds come back as they are.
func (canvas *Canvas) SnapBox(bounds Rect, radius float32) Rect {
	if canvas.pixelScale <= 0 {
		return bounds
	}
	if bounds.Width <= 0 || bounds.Height <= 0 {
		return bounds
	}
	bounds.X, bounds.Width = canvas.snapSpan(bounds.X, bounds.Width, radius > 0, false)
	bounds.Y, bounds.Height = canvas.snapSpan(bounds.Y, bounds.Height, radius > 0, false)
	return bounds
}

func (canvas *Canvas) snapSpan(origin, length float32, keepSize, allowHairline bool) (float32, float32) {
	switch {
	case allowHairline && length <= hairline:
		return canvas.roundToDevice(origin), canvas.borderWidth(length)
	case keepSize:
		return canvas.roundToDevice(origin), max(canvas.roundToDevice(length), 1/canvas.pixelScale)
	}
	start, end := canvas.roundToDevice(origin), canvas.roundToDevice(origin+length)
	return start, end - start
}

func (canvas *Canvas) roundToDevice(value float32) float32 {
	return SnapEdge(value, canvas.pixelScale)
}

// borderWidth is a thickness in logical pixels made whole device pixels, rounded down and at
// least one, as browsers do: 1 point is 1 pixel at 125% and 150%, 2 points are 3 at 150%.
func (canvas *Canvas) borderWidth(width float32) float32 {
	return SnapBorderWidth(width, canvas.pixelScale)
}

// SnapScale is the display scale SetPixelScale configured for pixel snapping,
// or zero when the canvas keeps exact logical coordinates.
func (canvas *Canvas) SnapScale() float32 {
	if canvas == nil || canvas.pixelScale <= 0 {
		return 0
	}
	return canvas.pixelScale
}

// BorderWidth is width, in logical pixels, made whole device pixels on a
// canvas that knows the display scale (see SetPixelScale): rounded down and at
// least one, as RoundedBorder and hairline fills draw it. With no scale set, a
// positive width comes back as it is.
func (canvas *Canvas) BorderWidth(width float32) float32 {
	return SnapBorderWidth(width, canvas.SnapScale())
}

// SnapEdge rounds a logical-pixel coordinate to the nearest whole device pixel
// at scale (1.25 at 125%), matching the edge Fill and SnapBox place a rectangle
// on. A zero or negative scale returns value unchanged.
func SnapEdge(value, scale float32) float32 {
	if scale <= 0 {
		return value
	}
	return float32(pixelgrid.Edge(value, scale)) / scale
}

// SnapBorderWidth turns a logical-pixel thickness into whole device pixels at
// scale, rounded down and at least one (1 point is 1 pixel at 125% and 150%, 2
// points are 3 at 150%), matching RoundedBorder and hairline fills. Non-positive
// widths return zero; a zero or negative scale returns width unchanged.
func SnapBorderWidth(width, scale float32) float32 {
	if width <= 0 {
		return 0
	}
	if scale <= 0 {
		return width
	}
	return float32(math.Max(math.Floor(float64(width)*float64(scale)+1e-3), 1)) / scale
}

// Alignment selects horizontal label placement within its bounds.
type Alignment uint8

const (
	// AlignLeft puts the line at the left edge, whatever its direction.
	AlignLeft Alignment = iota
	// AlignCenter centers the line.
	AlignCenter
	// AlignRight puts the line at the right edge, whatever its direction.
	AlignRight
	// AlignStart puts the line where its text begins: the left edge for left-to-right
	// text, the right edge for right-to-left text (TextStyle.Direction, else the first
	// strong character). It is what Label does.
	AlignStart
	// AlignEnd is the other end: the right edge for left-to-right text, the left edge
	// for right-to-left text.
	AlignEnd
)

// Label appends an immutable system-font line, aligned to the start of its text
// (AlignStart): the left edge, or the right edge for Hebrew, Arabic and other
// right-to-left text.
func (canvas *Canvas) Label(value string, bounds Rect, style TextStyle) {
	canvas.LabelAligned(value, bounds, style, AlignStart)
}

// LabelCenter appends a horizontally centered system-font line.
func (canvas *Canvas) LabelCenter(value string, bounds Rect, style TextStyle) {
	canvas.LabelAligned(value, bounds, style, AlignCenter)
}

// LabelAligned appends a system-font line with explicit horizontal placement.
// Placement uses the layout width of TextWidthWeight: the platform draws the line
// from there with its own advances, so a drawn line is off-center by half of the
// difference between the two (a pixel or so). A right-to-left line is
// drawn in the visual order UAX #9 gives it.
//
// A TextStyle.Direction that differs from the one the text has by itself is carried to
// the platform as an invisible LRM or RLM in front of the line, which the engines take
// as the paragraph direction too; the text of such a line is then not the caller's
// string, and costs one allocation.
//
// A style.Mono line is set on the grid of its face, as LabelRuns sets a line of one
// color: every character on the cells TextWidthStyle counts for it, so the line ends
// where it was measured to end and its columns line up with those of grid lines in the
// same face. Its Text holds the cell width and the runs (TextRuns). In an installed
// family (MonoFamily) each stretch of ASCII is shaped as one line fitted to its cells
// (TextRun.Ligatures), so the family's programming ligatures appear; the built-in faces
// have none, and each of their characters stands on its own cell. A Mono line that is
// right to left or mixes directions has no runs: it is drawn in the visual order of
// UAX #9 at the font's own advances.
func (canvas *Canvas) LabelAligned(value string, bounds Rect, style TextStyle, alignment Alignment) {
	value, bounds.X = canvas.placeLabel(value, bounds, style, alignment)
	layer, order := canvas.currentLayer(), canvas.nextOrder()
	if !style.Mono || value == "" {
		canvas.texts = append(canvas.texts, Text{})
		text := &canvas.texts[len(canvas.texts)-1]
		text.Value, text.Bounds, text.Style, text.Layer, text.Order = value, bounds, style, layer, order
		text.ClipOf, text.HasClip = canvas.clipSnapshot()
		return
	}
	text := Text{Value: value, Bounds: bounds, Style: style, Layer: layer, Order: order}

	text.Baseline = canvas.MonoBaseline(style.Size, style.MonoFace, bounds.Height)
	if cell, _ := canvas.MonoCellSize(style.Size, style.MonoFace); cell > 0 {
		first := len(canvas.runs)
		ligatures := MonoFamilyName(style.MonoFace) != ""
		if runs, ok := appendMonoRuns(canvas.runs, value, style, ligatures); ok {
			canvas.runs = runs
			text.CellWidth, text.RunFirst, text.RunCount = cell, int32(first), int32(len(runs)-first)
		}
	}
	text.ClipOf, text.HasClip = canvas.clipSnapshot()
	canvas.texts = append(canvas.texts, text)
}

// LabelOrigin is the x at which LabelAligned starts the line value in bounds: the left end
// of the line as drawn. The caret, selection and composition of a text field are placed
// from it with TextCaret and TextSelection.
func (canvas *Canvas) LabelOrigin(value string, bounds Rect, style TextStyle, alignment Alignment) float32 {
	_, x := canvas.placeLabel(value, bounds, style, alignment)
	return x
}

// placeLabel resolves the direction and alignment of a line: the text the platform is
// given (value, with the direction mark a forced direction needs) and the left edge of
// its label.
func (canvas *Canvas) placeLabel(value string, bounds Rect, style TextStyle, alignment Alignment) (string, float32) {
	value, rtl := resolvedTextDirection(value, style.Direction)
	switch alignment {
	case AlignStart:
		alignment = AlignLeft
		if rtl {
			alignment = AlignRight
		}
	case AlignEnd:
		alignment = AlignRight
		if rtl {
			alignment = AlignLeft
		}
	}
	if alignment == AlignCenter || alignment == AlignRight {
		inset := bounds.Width - canvas.TextWidthStyle(value, style)
		if alignment == AlignCenter {
			inset /= 2
		}
		if inset < 0 {
			inset = 0
		}
		// Move the origin only; keep the full bounds width so the label
		// texture size stays stable across measured-width changes.
		bounds.X += inset
	}
	return value, bounds.X
}

func resolvedTextDirection(value string, direction TextDirection) (string, bool) {
	rtl := textmetrics.RightToLeft(value)
	switch direction {
	case DirectionLTR, DirectionRTL:
		forced := direction == DirectionRTL
		if forced != rtl {
			rtl = forced
			if forced {
				value = "\u200f" + value
			} else {
				value = "\u200e" + value
			}
		}
	}
	return value, rtl
}

// TextSpan is a horizontal extent of a line.
type TextSpan struct{ X, Width float32 }

// TextCaret is the x, from the left end of the line value, of the caret at byte offset: in
// left-to-right text the width of what precedes it; in right-to-left text, or at a
// change of direction, where UAX #9 displays that boundary (the caret of Hebrew moves from
// the right).
func (canvas *Canvas) TextCaret(value string, size, weight float32, offset int) float32 {
	offset = clampOffset(value, offset)
	if canvas.measurer != nil {
		return canvas.TextWidthWeight(value[:offset], size, weight)
	}
	if canvas.engine != nil {
		return canvas.engine.Caret(value, size, weight, offset)
	}
	return textmetrics.Caret(value, size, weight, offset)
}

// TextCaretStyle is TextCaret for a style that may be italic or fixed-pitch (see TextWidthStyle).
func (canvas *Canvas) TextCaretStyle(value string, style TextStyle, offset int) float32 {
	if style.Mono {
		return canvas.monoWidth(value[:clampOffset(value, offset)], style)
	}
	if (style.Face != 0 || style.TabularNums) && canvas.measurer == nil {
		if engine, ok := canvas.engine.(FaceTextEngine); ok {
			return engine.CaretFace(value, style, clampOffset(value, offset))
		}
		if style.TabularNums && canvas.engine == nil {
			return textmetrics.CaretTabular(value, style.Size, style.Weight, clampOffset(value, offset))
		}
	}
	if !style.Italic {
		return canvas.TextCaret(value, style.Size, style.Weight, offset)
	}
	offset = clampOffset(value, offset)
	if canvas.measurer != nil {
		return canvas.TextWidthStyle(value[:offset], style)
	}
	if engine, ok := canvas.engine.(StyledTextEngine); ok {
		return engine.CaretStyle(value, style.Size, style.Weight, true, offset)
	}
	return canvas.TextCaret(value, style.Size, style.Weight, offset)
}

// TextSelection appends the extents of the selection [start, end) of value, measured from
// the left end of the line: one span, or several where the selection crosses a change of
// direction (the highlight of a selection in mixed Hebrew and English is not contiguous).
func (canvas *Canvas) TextSelection(dst []TextSpan, value string, size, weight float32, start, end int) []TextSpan {
	start, end = clampOffset(value, start), clampOffset(value, end)
	if start > end {
		start, end = end, start
	}
	if canvas.measurer != nil {
		return append(dst, TextSpan{X: canvas.TextWidthWeight(value[:start], size, weight), Width: canvas.TextWidthWeight(value[start:end], size, weight)})
	}
	if canvas.engine != nil {
		canvas.spans = canvas.engine.Selection(canvas.spans[:0], value, size, weight, start, end)
		return append(dst, canvas.spans...)
	}
	return referenceEngine{}.Selection(dst, value, size, weight, start, end)
}

// TextSelectionStyle is TextSelection for a style that may be italic or fixed-pitch (see
// TextWidthStyle).
func (canvas *Canvas) TextSelectionStyle(dst []TextSpan, value string, style TextStyle, start, end int) []TextSpan {
	if style.Mono {
		start, end = clampOffset(value, start), clampOffset(value, end)
		if start > end {
			start, end = end, start
		}
		return append(dst, TextSpan{X: canvas.monoWidth(value[:start], style), Width: canvas.monoWidth(value[start:end], style)})
	}
	if (style.Face != 0 || style.TabularNums) && canvas.measurer == nil {
		if engine, ok := canvas.engine.(FaceTextEngine); ok {
			start, end = clampOffset(value, start), clampOffset(value, end)
			canvas.spans = engine.SelectionFace(canvas.spans[:0], value, style, min(start, end), max(start, end))
			return append(dst, canvas.spans...)
		}
		if style.TabularNums && canvas.engine == nil {
			start, end = clampOffset(value, start), clampOffset(value, end)
			return referenceEngine{}.SelectionFace(dst, value, style, min(start, end), max(start, end))
		}
	}
	if !style.Italic {
		return canvas.TextSelection(dst, value, style.Size, style.Weight, start, end)
	}
	start, end = clampOffset(value, start), clampOffset(value, end)
	if start > end {
		start, end = end, start
	}
	if canvas.measurer != nil {
		return append(dst, TextSpan{X: canvas.TextWidthStyle(value[:start], style), Width: canvas.TextWidthStyle(value[start:end], style)})
	}
	if engine, ok := canvas.engine.(StyledTextEngine); ok {
		canvas.spans = engine.SelectionStyle(canvas.spans[:0], value, style.Size, style.Weight, true, start, end)
		return append(dst, canvas.spans...)
	}
	return canvas.TextSelection(dst, value, style.Size, style.Weight, start, end)
}

// TextOffsetAt is the byte offset of the character boundary nearest to x, measured from the
// left end of the line value: where a click puts the caret.
func (canvas *Canvas) TextOffsetAt(value string, size, weight, x float32) int {
	if canvas.measurer != nil {
		return offsetAtByPrefix(value, x, func(prefix string) float32 { return canvas.TextWidthWeight(prefix, size, weight) })
	}
	if canvas.engine != nil {
		return clampOffset(value, canvas.engine.OffsetAt(value, size, weight, x))
	}
	return textmetrics.OffsetAt(value, size, weight, x)
}

// TextHitAt reports a byte boundary together with the caret position picked by
// a click. Keep X as well as Offset when a mixed-direction line can draw the
// same boundary at either end of a run. A custom measurer or engine without
// TextHitEngine supplies its ordinary caret position.
func (canvas *Canvas) TextHitAt(value string, size, weight, x float32) TextHit {
	if canvas.measurer == nil {
		if engine, ok := canvas.engine.(TextHitEngine); ok {
			return engine.HitAt(value, size, weight, x)
		}
		if canvas.engine == nil {
			return referenceEngine{}.HitAt(value, size, weight, x)
		}
	}
	offset := canvas.TextOffsetAt(value, size, weight, x)
	return TextHit{Offset: offset, X: canvas.TextCaret(value, size, weight, offset)}
}

// TextHitAtStyle is TextHitAt with the same face and slant as the drawn line.
func (canvas *Canvas) TextHitAtStyle(value string, style TextStyle, x float32) TextHit {
	if !style.Mono && canvas.measurer == nil {
		if engine, ok := canvas.engine.(FaceTextEngine); ok {
			return engine.HitFace(value, style, x)
		}
		if style.TabularNums && canvas.engine == nil {
			hit := textmetrics.HitAtTabular(value, style.Size, style.Weight, x)
			return TextHit{Offset: clampOffset(value, hit.Offset), X: hit.X}
		}
	}
	if !style.Mono && !style.Italic && !style.TabularNums {
		return canvas.TextHitAt(value, style.Size, style.Weight, x)
	}
	offset := canvas.TextOffsetAtStyle(value, style, x)
	return TextHit{Offset: offset, X: canvas.TextCaretStyle(value, style, offset)}
}

// TextOffsetAtStyle is TextOffsetAt for a style that may be italic or fixed-pitch (see
// TextWidthStyle).
func (canvas *Canvas) TextOffsetAtStyle(value string, style TextStyle, x float32) int {
	if style.Mono {
		return offsetAtByPrefix(value, x, func(prefix string) float32 { return canvas.monoWidth(prefix, style) })
	}
	if (style.Face != 0 || style.TabularNums) && canvas.measurer == nil {
		if engine, ok := canvas.engine.(FaceTextEngine); ok {
			return clampOffset(value, engine.HitFace(value, style, x).Offset)
		}
		if style.TabularNums && canvas.engine == nil {
			return clampOffset(value, textmetrics.HitAtTabular(value, style.Size, style.Weight, x).Offset)
		}
	}
	if !style.Italic {
		return canvas.TextOffsetAt(value, style.Size, style.Weight, x)
	}
	if canvas.measurer != nil {
		return offsetAtByPrefix(value, x, func(prefix string) float32 { return canvas.TextWidthStyle(prefix, style) })
	}
	if engine, ok := canvas.engine.(StyledTextEngine); ok {
		return clampOffset(value, engine.OffsetAtStyle(value, style.Size, style.Weight, true, x))
	}
	return canvas.TextOffsetAt(value, style.Size, style.Weight, x)
}

// LabelRuns appends one fixed-pitch line: value drawn in the system fixed-pitch
// font with every character on a grid of cellWidth, each run of it in its own
// color, weight and slant (TextRun.Italic). A terminal row is one such line,
// however many colors it holds, so the number and order of labels stays stable
// while its content changes. Bounds is the whole line; its width should be
// columns*cellWidth. A glyph wider than its cell may reach a cell past either
// end of the line; the picture has room for it, and only the canvas clip, when
// there is one, cuts it.
// runs must cover value (see TextRun); the canvas copies them, so the caller
// may reuse the slice as soon as the call returns.
func (canvas *Canvas) LabelRuns(value string, bounds Rect, style TextStyle, cellWidth float32, runs []TextRun) {
	canvas.LabelRunsWithIdentity(TextIdentity{}, value, bounds, style, cellWidth, runs)
}

// LabelRunsWithIdentity is LabelRuns with a stable identity for the line. A
// backend that retains text pictures can then keep this line's picture when it
// moves to another position, so scrolling a terminal redraws only the lines
// that enter the viewport. See TextIdentity.
func (canvas *Canvas) LabelRunsWithIdentity(identity TextIdentity, value string, bounds Rect, style TextStyle, cellWidth float32, runs []TextRun) {
	style.Mono = true
	text := Text{
		Value: value, Bounds: bounds, Style: style, CellWidth: cellWidth,
		RunFirst: int32(len(canvas.runs)), RunCount: int32(len(runs)), Identity: identity, Layer: canvas.currentLayer(),
		Baseline: canvas.MonoBaseline(style.Size, style.MonoFace, bounds.Height),
		Order:    canvas.nextOrder(),
	}
	canvas.runs = append(canvas.runs, runs...)
	text.ClipOf, text.HasClip = canvas.clipSnapshot()
	canvas.texts = append(canvas.texts, text)
}

// AllTextRuns returns every run of the current paint pass; Text.RunFirst and
// Text.RunCount index into it. The slice is valid until the canvas is reset.
func (canvas *Canvas) AllTextRuns() []TextRun { return canvas.runs }

// TextRuns returns the runs of a text produced by LabelRuns. The slice is valid
// until the canvas is reset.
func (canvas *Canvas) TextRuns(text Text) []TextRun {
	if text.RunCount == 0 || int(text.RunFirst+text.RunCount) > len(canvas.runs) {
		return nil
	}
	return canvas.runs[text.RunFirst : text.RunFirst+text.RunCount : text.RunFirst+text.RunCount]
}

// clipSnapshot returns the intersection of the active clip stack and whether
// any clip is active. Floating overlays start at their explicit viewport,
// without inheriting clips from scrollable ancestors.
func (canvas *Canvas) clipSnapshot() (Rect, bool) {
	base := 0
	if n := len(canvas.overlayClips); n > 0 {
		base = canvas.overlayClips[n-1]
	}
	if base == len(canvas.clips) {
		return Rect{}, false
	}
	intersection := canvas.clips[base].Bounds
	for _, clip := range canvas.clips[base+1:] {
		intersection = intersectCanvasRect(intersection, clip.Bounds)
	}
	return intersection, true
}

func intersectCanvasRect(a, b Rect) Rect {
	left := max32v(a.X, b.X)
	top := max32v(a.Y, b.Y)
	right := min32v(a.X+a.Width, b.X+b.Width)
	bottom := min32v(a.Y+a.Height, b.Y+b.Height)
	if right <= left || bottom <= top {
		return Rect{}
	}
	return Rect{X: left, Y: top, Width: right - left, Height: bottom - top}
}

func max32v(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}

func min32v(a, b float32) float32 {
	if a < b {
		return a
	}
	return b
}

// Hit declares a pointer interaction region in paint order. Later hits win
// over earlier ones at the same point.
func (canvas *Canvas) Hit(id ID, bounds Rect) {
	canvas.HitWithLabel(id, bounds, "")
}

// HitWithLabel declares an interaction region with an accessibility name.
func (canvas *Canvas) HitWithLabel(id ID, bounds Rect, label string) {
	canvas.buttonHit(id, bounds, label, false, false)
}

// buttonHit is the common button and its associated label. Only a fully
// clipped button needs the scroll and focus-stop rules of the general options path.
func (canvas *Canvas) buttonHit(id ID, bounds Rect, name string, disabled, label bool) {
	if clip, clipped := canvas.clipSnapshot(); clipped {
		inside := intersectCanvasRect(bounds, clip)
		if inside.Width <= 0 || inside.Height <= 0 {
			// Only a fully clipped control needs the scroll and focus-stop
			// rules. Keep its original bounds for scrolledAway.
			canvas.HitWithOptions(id, bounds, name, HitOptions{Role: RoleButton, Disabled: disabled, SkipFocus: label, label: label})
			return
		}
		bounds = inside
	}
	canvas.hits = append(canvas.hits, Hit{ID: id, Bounds: bounds, Label: name, Scope: canvas.currentFocusScope(), Layer: canvas.currentLayer(), Role: RoleButton, Disabled: disabled, IsLabel: label, Focusable: !label && !disabled})
}

// HitWithOptions declares an interaction region with typed semantic state.
// The current focus scope and compositing layer are captured at declaration time.
func (canvas *Canvas) HitWithOptions(id ID, bounds Rect, label string, options HitOptions) {
	focusable := (!options.Disabled || options.FocusableWhenDisabled) && !options.SkipFocus && !options.Presentational
	offscreen := false
	if clip, clipped := canvas.clipSnapshot(); clipped {
		inside := intersectCanvasRect(bounds, clip)
		if inside.Width <= 0 || inside.Height <= 0 {
			// A control a scroll area scrolled out of view stays a stop of the
			// keyboard, as on every desktop: Tab moves to it and the area brings
			// it into view. One cut off by any other clip has no hit. Neither
			// has an area the pointer can reach.
			// A control the arrow keys reach instead (SkipTab) has no stop.
			if id.IsZero() || options.label || id != canvas.focused && (!focusable || options.SkipTab) {
				return
			}
			at, placed, away := canvas.scrolledAway(bounds)
			if !away {
				return
			}
			offscreen = true
			inside = at
			if !placed {
				inside = Rect{X: min(max(bounds.X, clip.X), clip.X+clip.Width), Y: min(max(bounds.Y, clip.Y), clip.Y+clip.Height)}
			}
		}
		bounds = inside
	}
	role := options.Role
	if role == 0 {
		role = RoleButton
	}
	if options.Secure {
		options.Value = ""
		options.TextSelection = nil
	}
	// The text geometry lives beside the hit so that copying and comparing the
	// hit list does not carry it. One declaration appends at most one entry, so a
	// stretch of hits owns a contiguous stretch of hitTexts (see replay.go).
	var text int32
	if !offscreen && (options.TextBounds != (Rect{}) || options.TextSize != 0 || options.TextWeight != 0 || options.TextFace != 0 ||
		options.TextColor != (Color{}) || options.TextAlignment != 0 || options.TextScroll != 0 || options.Placement != nil) {
		canvas.hitTexts = append(canvas.hitTexts, HitText{
			Bounds: options.TextBounds, Size: options.TextSize, Weight: options.TextWeight, Face: options.TextFace,
			Color: options.TextColor, Alignment: options.TextAlignment, Placement: options.Placement,
			Scroll: options.TextScroll,
		})
		text = int32(len(canvas.hitTexts))
	}
	// The position-dependent pointer picture lives beside the hit as well, so the
	// hit stays comparable and a copied hit does not carry a closure.
	var cursorAt int32
	if !offscreen && options.CursorImageAt != nil {
		canvas.cursorImageAts = append(canvas.cursorImageAts, options.CursorImageAt)
		cursorAt = int32(len(canvas.cursorImageAts))
		canvas.hasCursorImageAt = true
	}
	hit := Hit{
		ID: id, Bounds: bounds, Label: label, Offscreen: offscreen,
		Value: options.Value, Hint: options.Hint, TextSelection: options.TextSelection,
		Scope: canvas.currentFocusScope(), Layer: canvas.currentLayer(), Role: role, Cursor: options.Cursor,
		CursorImage: options.CursorImage, CursorImageAt: cursorAt,
		Disabled: options.Disabled, FocusableDisabled: options.Disabled && options.FocusableWhenDisabled,
		SecondaryWhenDisabled: options.Disabled && options.SecondaryWhenDisabled,
		Checked:               options.Checked, Mixed: options.Mixed,
		Selected: options.Selected, Sort: options.Sort, Expanded: options.Expanded, Expandable: options.Expandable || options.Expanded,
		Multiline: options.Multiline, ReadOnly: options.ReadOnly, Invalid: options.Invalid, Secure: options.Secure,
		Description: options.Description, Level: options.Level, PosInSet: options.PosInSet, SetSize: options.SetSize,
		Live: options.Live, Range: options.Range,
		Focusable: focusable, SkipTab: focusable && options.SkipTab, Autofocus: options.Autofocus && focusable, IsLabel: options.label, Presentational: options.Presentational, Backdrop: options.Backdrop,
		PassSecondary: options.Backdrop && options.PassSecondary, PassPrimary: options.Backdrop && options.PassPrimary,
		TakesEdge:          options.TakesEdge,
		HideNativeOverlays: options.HideNativeOverlays,
		NavigationKeys:     options.NavigationKeys,
		SelectAllOnFocus:   options.SelectAllOnFocus,
		EnterRouting:       options.EnterRouting,
		TypeAhead:          options.TypeAhead,
		Text:               text,
	}
	canvas.hits = append(canvas.hits, hit)
}

// scrolledAway reports whether bounds is out of the open clips only because a
// scroll area scrolled it away: every other open clip still overlaps it, or,
// for a clip around the innermost scroll area that misses it, misses it only
// along the axis that scroll moved it out on while the scroll's own view is in
// sight within it. That is a panel around a scrolling list: a row scrolled far
// past the list is past the panel's edge too, and scrolling the list brings it
// into the panel along with the list. A clip that misses the control across
// that axis, or one that hides the list itself, would hide it anywhere.
//
// Only the innermost scroll that misses the control moves it here. A clip
// around a scroll further out is not given that allowance: what scrolling
// several areas together can show is not decided from the clips alone.
//
// For that allowance it places the stop (placed): the nearest point to the
// control of what the clips around the list leave of its view. Otherwise the
// stop stays where it was, at what all the clips show.
func (canvas *Canvas) scrolledAway(bounds Rect) (at Rect, placed, away bool) {
	base := 0
	if n := len(canvas.overlayClips); n > 0 {
		base = canvas.overlayClips[n-1]
	}
	// As before: every clip that misses the control scrolls, and the stop
	// stays at the nearest point of what the clips show.
	scrolled, plain, scrolls := false, false, 0
	for _, clip := range canvas.clips[base:] {
		if clip.Scrolls {
			scrolls++
		}
		if inside := intersectCanvasRect(bounds, clip.Bounds); inside.Width > 0 && inside.Height > 0 {
			continue
		}
		if clip.Scrolls {
			scrolled = true
		} else {
			plain = true
		}
	}
	if !scrolled {
		return Rect{}, false, false
	}
	if !plain {
		return Rect{}, false, true
	}
	if scrolls != 1 {
		return Rect{}, false, false // nested scrolls in a panel: left as before, cut off
	}
	scroll := base
	for !canvas.clips[scroll].Scrolls {
		scroll++
	}
	// Edges are compared as drawn, so no rounding of a width moves one.
	edges := func(rect Rect) [4]float32 {
		return [4]float32{rect.X, rect.Y, rect.X + rect.Width, rect.Y + rect.Height}
	}
	cut := func(a, b [4]float32) [4]float32 {
		return [4]float32{max(a[0], b[0]), max(a[1], b[1]), min(a[2], b[2]), min(a[3], b[3])}
	}
	empty := func(a [4]float32) bool { return a[2] <= a[0] || a[3] <= a[1] }
	control, list := edges(bounds), edges(canvas.clips[scroll].Bounds)
	// A clip carries no scroll direction, so the allowance is made only for
	// what lists in panels do: a control above or below the view, within its
	// width.
	// The control must fit the view, as Tab scrolls it in whole.
	if empty(control) || empty(list) || !empty(cut(control, list)) || control[2] <= list[0] || control[0] >= list[2] ||
		bounds.Height > canvas.clips[scroll].Bounds.Height {
		return Rect{}, false, false
	}
	// The clips inside the scroll move with the control: together they must
	// still show some of it.
	shown := control
	for _, clip := range canvas.clips[scroll+1:] {
		if shown = cut(shown, edges(clip.Bounds)); empty(shown) {
			return Rect{}, false, false
		}
	}
	for _, clip := range canvas.clips[base:scroll] {
		// The panel must show all of the list's view: Tab brings a control
		// into that view, and one a panel cuts into would leave it hidden.
		around := edges(clip.Bounds)
		if cut(list, around) != list {
			return Rect{}, false, false
		}
		// A clip that misses the control above or below may, since
		// scrolling moves the control into the view, which the clip shows.
		// Beside it the control would stay out of sight.
		if control[2] <= around[0] || control[0] >= around[2] {
			return Rect{}, false, false
		}
	}
	if shown[2] <= list[0] || shown[0] >= list[2] {
		return Rect{}, false, false // what the rows show of it is beside what the panels show
	}
	return Rect{X: min(max(bounds.X, list[0]), list[2]), Y: min(max(bounds.Y, list[1]), list[3])}, true, true
}

// HitLabel declares bounds as a label of the control with that identity, as an
// HTML `<label for>` is: pressing it focuses the control and clicks it (a
// checkbox or a switch toggles, a text field takes the keyboard, and Clicked
// reports the control), and it is hovered and pressed as the control is. It is
// not a tab stop and no node of its own; text, the label's words, names the
// control for assistive technology in place of the control's own label. A
// disabled label does nothing, as a disabled control does. Declare it over the
// text that is painted, after or before the control: only the control's own hit
// is focusable, so the keyboard visits it once.
//
//	canvas.HitLabel(subscribe, titleBounds, "Subscribe to updates", false)
func (canvas *Canvas) HitLabel(control ID, bounds Rect, text string, disabled bool) {
	if control.IsZero() {
		return
	}
	canvas.buttonHit(control, bounds, text, disabled, true)
}

// Container declares a semantic region that is not a control: a menu,
// menubar, listbox, grid, heading or status area. It has no target, takes no
// press, and appears in the accessibility tree with the given role and label.
func (canvas *Canvas) Container(bounds Rect, role Role, label string) {
	canvas.ContainerWithOptions(bounds, role, label, HitOptions{})
}

// ContainerWithOptions is Container with the accessibility detail of a region:
// the Level of a heading, the Live setting of a status area, a Description, a
// list whose items are MultiSelectable. Other options have no meaning for a region
// that takes no press.
func (canvas *Canvas) ContainerWithOptions(bounds Rect, role Role, label string, options HitOptions) {
	if clip, clipped := canvas.clipSnapshot(); clipped {
		bounds = intersectCanvasRect(bounds, clip)
	}
	if bounds.Width <= 0 || bounds.Height <= 0 || role == 0 {
		return
	}
	canvas.hits = append(canvas.hits, Hit{
		Bounds: bounds, Label: label, Scope: canvas.currentFocusScope(), Layer: canvas.currentLayer(),
		Role: role, Container: true, MultiSelectable: options.MultiSelectable,
		Description: options.Description, Level: options.Level, PosInSet: options.PosInSet, SetSize: options.SetSize,
		Live: options.Live, Range: options.Range,
	})
}

// Block declares an opaque region, such as the surface of a dialog or menu.
// Pointer presses inside it hit nothing declared before it, so a full-window
// dismiss target underneath a panel is not triggered by clicking the panel's
// padding. Hits declared after Block, like the panel's own buttons, still win.
func (canvas *Canvas) Block(bounds Rect) {
	if clip, clipped := canvas.clipSnapshot(); clipped {
		bounds = intersectCanvasRect(bounds, clip)
	}
	if bounds.Width <= 0 || bounds.Height <= 0 {
		return
	}
	canvas.hits = append(canvas.hits, Hit{Bounds: bounds, Scope: canvas.currentFocusScope(), Layer: canvas.currentLayer(), Block: true})
}

// BlockSurface is Block for a surface that says whether the pointer is on it.
// Presses inside it reach nothing, as with Block, and it declares no target. The
// difference is that the runtime reports Canvas.PointerOnSurface while the pointer
// is anywhere inside it, including the padding and separators that declare no hit
// of their own. A control painted on the surface uses that to tell a pointer over
// its own blank area from one outside the surface altogether: a menu row stays
// unlit while the pointer travels over the menu's padding (see
// menuSurface.itemState).
func (canvas *Canvas) BlockSurface(bounds Rect) {
	if clip, clipped := canvas.clipSnapshot(); clipped {
		bounds = intersectCanvasRect(bounds, clip)
	}
	if bounds.Width <= 0 || bounds.Height <= 0 {
		return
	}
	canvas.hits = append(canvas.hits, Hit{
		Bounds: bounds, Scope: canvas.currentFocusScope(), Layer: canvas.currentLayer(),
		Block: true, BlockSurface: true,
	})
}

// MoveRegion makes a custom-titlebar or notification window draggable there.
// Double-clicking zooms a custom-titlebar window. A move region is inert as
// Block is, with no ID, hover, focus or accessibility node, and it lies where it
// was declared in paint order: a control declared after it, such as a button of a
// tab bar laid over it, takes its own presses, and so does the surface of a dialog
// above it. An overlay's backdrop above it still receives a press (to dismiss the
// overlay), and the window then moves once the pointer has dragged. A window with
// no move region is moved from nowhere.
func (canvas *Canvas) MoveRegion(bounds Rect) {
	if clip, clipped := canvas.clipSnapshot(); clipped {
		bounds = intersectCanvasRect(bounds, clip)
	}
	if bounds.Width <= 0 || bounds.Height <= 0 {
		return
	}
	canvas.hits = append(canvas.hits, Hit{Bounds: bounds, Scope: canvas.currentFocusScope(), Layer: canvas.currentLayer(), MovesWindow: true})
}

// Hits returns the retained hit regions. The result is invalidated by the
// next Reset.
func (canvas *Canvas) Hits() []Hit {
	return canvas.hits
}

// HitText returns the text-editor geometry hit declared, and false when it
// declared none. hit must come from this canvas's Hits.
func (canvas *Canvas) HitText(hit *Hit) (HitText, bool) {
	if hit == nil || hit.Text <= 0 {
		return HitText{}, false
	}
	index := int(hit.Text) - 1
	if index >= len(canvas.hitTexts) {
		return HitText{}, false
	}
	return canvas.hitTexts[index], true
}

// HitTexts returns the sparse table Hit.Text indexes into. The result is
// invalidated by the next Reset.
func (canvas *Canvas) HitTexts() []HitText {
	return canvas.hitTexts
}

// HasCursorImageAt reports whether any hit of this paint declared a
// position-dependent pointer picture, which the runtime asks for on every
// pointer move.
func (canvas *Canvas) HasCursorImageAt() bool {
	return canvas.hasCursorImageAt
}

// CursorImageAt returns the position-dependent pointer picture hit declared, or
// nil when it declared none. hit must come from this canvas's Hits.
func (canvas *Canvas) CursorImageAt(hit *Hit) CursorImageFunc {
	if hit == nil || hit.CursorImageAt <= 0 {
		return nil
	}
	index := int(hit.CursorImageAt) - 1
	if index >= len(canvas.cursorImageAts) {
		return nil
	}
	return canvas.cursorImageAts[index]
}

// HitBounds is the region the control with that identity has declared so far in
// this paint, as the user can reach it: a control that is partly outside the
// clip reports the part inside. It is the way to hang an overlay on the control
// that opens it, a tooltip or a menu, without the application keeping a copy of
// the control's rectangle between paints. If the control was declared more than
// once, the last declaration is the one reported. ok is false for the zero ID
// and for a control not declared yet, so a popup painted before its trigger
// finds nothing and should be painted after it.
//
// The lookup is a scan from the newest hit and allocates nothing.
func (canvas *Canvas) HitBounds(id ID) (bounds Rect, ok bool) {
	if id.IsZero() {
		return Rect{}, false
	}
	for index := len(canvas.hits) - 1; index >= 0; index-- {
		if canvas.hits[index].ID == id {
			return canvas.hits[index].Bounds, true
		}
	}
	return Rect{}, false
}

// overlayClaim tracks the compositing layer and nesting depths at which a modal
// focus trap, Escape target or initial focus was claimed. Higher compositing
// layers always win; on the same layer, a child painted inside a still-open
// parent layer/scope keeps its claim when the enclosing parent finishes its End,
// while a sibling overlay painted after the previous overlay popped wins.
type overlayClaim struct {
	claimed    bool
	layer      uint16
	layerDepth int
	scopeDepth int
	minLayer   int
	minScope   int
}

func (c *overlayClaim) wins(layer uint16, layerDepth, scopeDepth int) bool {
	if !c.claimed {
		return true
	}
	if layer != c.layer {
		return layer > c.layer
	}
	enclosingParent := c.minLayer == layerDepth && c.minScope == scopeDepth &&
		(c.layerDepth > layerDepth || c.scopeDepth > scopeDepth)
	return !enclosingParent
}

func (c *overlayClaim) set(layer uint16, layerDepth, scopeDepth int) {
	*c = overlayClaim{
		claimed: true, layer: layer,
		layerDepth: layerDepth, scopeDepth: scopeDepth,
		minLayer: layerDepth, minScope: scopeDepth,
	}
}

func (c *overlayClaim) popLayer(depth int) {
	if c.claimed && depth < c.minLayer {
		c.minLayer = depth
	}
}

func (c *overlayClaim) popScope(depth int) {
	if c.claimed && depth < c.minScope {
		c.minScope = depth
	}
}

// KeepFocusRouting restores what the last paint declared of the keyboard's
// routing, for a paint that replays it without running its painters: the
// trapped scope, the Escape target, the initial focus and the scopes that
// give the focus back. Without it a replayed popup lets Tab out and Escape
// pass for a frame.
func (canvas *Canvas) KeepFocusRouting() {
	canvas.focusReturns = append(canvas.focusReturns, canvas.prevFocusReturns...)
	canvas.trappedScope, canvas.trapClaim = canvas.prevTrappedScope, canvas.prevTrapClaim
	canvas.escapeTarget, canvas.escapeClaim = canvas.prevEscapeTarget, canvas.prevEscapeClaim
	canvas.initialFocus, canvas.initialClaim = canvas.prevInitialFocus, canvas.prevInitialClaim
	canvas.initialFocusVisible = canvas.prevInitialFocusVisible
}

// PushFocusScope assigns subsequent hits to a stable component scope.
func (canvas *Canvas) PushFocusScope(scope ID) {
	if !scope.IsZero() {
		canvas.focusScopes = append(canvas.focusScopes, scope)
	}
}

// PopFocusScope closes the innermost focus scope.
func (canvas *Canvas) PopFocusScope() {
	if len(canvas.focusScopes) > 0 {
		canvas.focusScopes = canvas.focusScopes[:len(canvas.focusScopes)-1]
		n := len(canvas.focusScopes)
		canvas.trapClaim.popScope(n)
		canvas.escapeClaim.popScope(n)
		canvas.initialClaim.popScope(n)
	}
}

// TrapFocus restricts hit testing and keyboard traversal to scope. A claim from
// a higher compositing layer wins so hit testing, focus, and Escape follow the
// display order even when a lower-layer overlay nests deeper scopes; at the same
// layer a deeper child popup keeps the trap when its enclosing dialog finishes
// painting, and sibling overlays on the same layer let the later one win.
func (canvas *Canvas) TrapFocus(scope ID) {
	layer := canvas.currentLayer()
	layerDepth, scopeDepth := len(canvas.layers), len(canvas.focusScopes)
	if canvas.trapClaim.wins(layer, layerDepth, scopeDepth) {
		canvas.trappedScope = scope
		canvas.trapClaim.set(layer, layerDepth, scopeDepth)
	}
}

// FocusScope returns the focus scope the next paint primitive is declared in, or
// zero outside any scope.
func (canvas *Canvas) FocusScope() ID { return canvas.currentFocusScope() }

// CurrentLayer returns the layer the next paint primitive is declared on.
func (canvas *Canvas) CurrentLayer() uint16 { return canvas.currentLayer() }

// TrappedFocusScope returns the top-most active focus trap.
func (canvas *Canvas) TrappedFocusScope() ID {
	return canvas.trappedScope
}

// TrappedFocusLayer returns the compositing layer of the active focus trap, or
// zero when no focus trap is active.
func (canvas *Canvas) TrappedFocusLayer() uint16 {
	if canvas.trappedScope.IsZero() {
		return 0
	}
	return canvas.trapClaim.layer
}

// RequestFocus asks the runtime to focus id even when no focus trap is active,
// as a non-modal popover does. The runtime applies one request once; painting
// the same request every frame does not pull focus back after the user leaves.
// A request made while handling a click, a pointer event or a shortcut takes
// effect in the repaint that follows it, although that repaint starts a new
// frame.
func (canvas *Canvas) RequestFocus(id ID) {
	canvas.focusRequest = id
}

// FocusRequest returns the non-modal focus request, or zero.
func (canvas *Canvas) FocusRequest() ID { return canvas.focusRequest }

// RequestFocusOnce requests an explicit focus change, even if id has already
// been claimed by a persistent RequestFocus or AutoFocus declaration. Call it
// only in response to an action, or from state consumed by the next paint.
// The request is carried across an event pass and applied at most once.
func (canvas *Canvas) RequestFocusOnce(id ID) { canvas.focusOnce = id }

// FocusOnce returns the explicit focus request, or zero.
func (canvas *Canvas) FocusOnce() ID { return canvas.focusOnce }

// TakeFocusOnce consumes the explicit focus request.
func (canvas *Canvas) TakeFocusOnce() ID {
	id := canvas.focusOnce
	canvas.focusOnce = ID{}
	return id
}

// ReleaseFocus asks the runtime to take the keyboard focus away from id if id
// still has it when this paint ends, and does nothing otherwise. A control that
// finds its identity now names something else than what the user focused (a row
// moved under a held identity) gives the focus up rather than let a key act on
// the wrong thing.
func (canvas *Canvas) ReleaseFocus(id ID) { canvas.focusRelease = id }

// FocusRelease returns the identity ReleaseFocus named in this paint, or zero.
func (canvas *Canvas) FocusRelease() ID { return canvas.focusRelease }

// ReturnFocus declares that the non-modal focus scope, painted in this paint,
// gives the keyboard back when it closes: once a paint no longer declares it,
// focus that was inside it returns to the control that had it when the scope
// first appeared, as a popover hands it back to its trigger. A modal scope
// (TrapFocus) does this already. Declare it each paint the scope is open.
func (canvas *Canvas) ReturnFocus(scope ID) {
	if !scope.IsZero() {
		canvas.focusReturns = append(canvas.focusReturns, scope)
	}
}

// FocusReturns returns the scopes ReturnFocus declared in this paint.
func (canvas *Canvas) FocusReturns() []ID { return canvas.focusReturns }

// SetInitialFocus names the hit that receives keyboard focus when the trapped
// scope opens, which is how a modal moves focus inside itself. It has no
// effect while the scope stays open, so painting it every frame never steals
// focus back from the user.
func (canvas *Canvas) SetInitialFocus(id ID) {
	canvas.SetInitialFocusWithVisibility(id, false)
}

// SetInitialFocusWithVisibility also chooses whether to show the focus ring
// when the scope gives id its initial focus. Later pointer and keyboard focus
// follow their usual presentation. A claim from a higher compositing layer wins;
// at the same layer a deeper focus scope wins, and equal layers and depths let
// the later claim win.
func (canvas *Canvas) SetInitialFocusWithVisibility(id ID, visible bool) {
	layer := canvas.currentLayer()
	layerDepth, scopeDepth := len(canvas.layers), len(canvas.focusScopes)
	if canvas.initialClaim.wins(layer, layerDepth, scopeDepth) {
		canvas.initialFocus, canvas.initialFocusVisible = id, visible
		canvas.initialClaim.set(layer, layerDepth, scopeDepth)
	}
}

// InitialFocusVisible reports whether the scope requested a ring on entry.
func (canvas *Canvas) InitialFocusVisible() bool { return canvas.initialFocusVisible }

// InitialFocus returns the hit named by SetInitialFocus, or zero.
func (canvas *Canvas) InitialFocus() ID {
	return canvas.initialFocus
}

// SetEscapeTarget routes Escape to one explicit application-owned action ID.
// Claims follow TrapFocus order: a higher compositing layer wins; at the same
// layer a deeper child claim wins when its enclosing dialog finishes painting
// later, and sibling overlays on the same layer let the later claim win.
func (canvas *Canvas) SetEscapeTarget(id ID) {
	layer := canvas.currentLayer()
	layerDepth, scopeDepth := len(canvas.layers), len(canvas.focusScopes)
	if canvas.escapeClaim.wins(layer, layerDepth, scopeDepth) {
		canvas.escapeTarget = id
		canvas.escapeClaim.set(layer, layerDepth, scopeDepth)
	}
}

// EscapeTarget returns the application-owned dismiss action ID.
func (canvas *Canvas) EscapeTarget() ID {
	return canvas.escapeTarget
}

func (canvas *Canvas) currentFocusScope() ID {
	if len(canvas.focusScopes) == 0 {
		return ID{}
	}
	return canvas.focusScopes[len(canvas.focusScopes)-1]
}

// PushLayer assigns subsequent paint primitives to a higher compositing layer.
// Layer zero is normal content; overlays should use monotonically increasing
// stable IDs and paint after their owning content.
func (canvas *Canvas) PushLayer(layer uint16) {
	canvas.layers = append(canvas.layers, layer)
}

// PopLayer closes the innermost compositing layer.
func (canvas *Canvas) PopLayer() {
	if len(canvas.layers) > 0 {
		canvas.layers = canvas.layers[:len(canvas.layers)-1]
		n := len(canvas.layers)
		canvas.trapClaim.popLayer(n)
		canvas.escapeClaim.popLayer(n)
		canvas.initialClaim.popLayer(n)
	}
}

func (canvas *Canvas) currentLayer() uint16 {
	if len(canvas.layers) == 0 {
		return 0
	}
	return canvas.layers[len(canvas.layers)-1]
}

// nextOrder hands out the paint order for the primitive being appended. Every
// primitive takes one, whatever list it lands in, so the lists can be merged
// back into the order the application painted them.
func (canvas *Canvas) nextOrder() uint32 {
	canvas.order++
	return canvas.order
}

// PushOverlayClip opens a floating paint and hit-test region inside viewport.
// It suspends ancestor clips (such as a scroll area) without changing their
// ownership, and clips the overlay to the caller's explicit viewport. Layer
// and focus scope are independent: callers paint their trigger under its normal
// clip, and use this scope only for the popup and its dismiss backdrop.
// Pair it with PopOverlayClip, including when nested inside another overlay.
func (canvas *Canvas) PushOverlayClip(viewport Rect) {
	canvas.overlayClips = append(canvas.overlayClips, len(canvas.clips))
	canvas.clips = append(canvas.clips, Clip{Bounds: viewport})
}

// PopOverlayClip restores the exact ancestor clip stack of the last overlay.
func (canvas *Canvas) PopOverlayClip() {
	if n := len(canvas.overlayClips); n > 0 {
		canvas.clips = canvas.clips[:canvas.overlayClips[n-1]]
		canvas.overlayClips = canvas.overlayClips[:n-1]
	}
}

// Clip restricts painting to bounds until the matching Unclip call. Clips
// nest; the effective region is the intersection with enclosing clips.
func (canvas *Canvas) Clip(bounds Rect) {
	canvas.clips = append(canvas.clips, Clip{Bounds: bounds})
}

// Unclip closes the innermost open clip.
func (canvas *Canvas) Unclip() {
	minimum := 0
	if n := len(canvas.overlayClips); n > 0 {
		minimum = canvas.overlayClips[n-1] + 1 // keep the overlay's viewport clip
	}
	if len(canvas.clips) > minimum {
		canvas.clips = canvas.clips[:len(canvas.clips)-1]
	}
}

// ClipBounds returns the rectangle the open clips leave visible, and whether
// any clip is open: what is painted outside it does not show, and a hit
// declared outside it is not declared. An overlay starts at its own viewport.
func (canvas *Canvas) ClipBounds() (Rect, bool) { return canvas.clipSnapshot() }

// InSight reports whether any part of bounds can be seen: inside the open clips
// and, when viewport has an area, inside viewport. A popup that hangs off an
// anchor follows it while any of it is in sight, and closes when none of it is,
// rather than floating over content that is not its anchor.
func (canvas *Canvas) InSight(bounds, viewport Rect) bool {
	if bounds.Width <= 0 || bounds.Height <= 0 {
		return false
	}
	if viewport.Width > 0 && viewport.Height > 0 {
		bounds = intersectCanvasRect(bounds, viewport)
	}
	if clip, ok := canvas.clipSnapshot(); ok {
		bounds = intersectCanvasRect(bounds, clip)
	}
	return bounds.Width > 0 && bounds.Height > 0
}

// Clips returns the retained clip stack. The result is invalidated by the
// next Reset.
func (canvas *Canvas) Clips() []Clip {
	return canvas.clips
}

// SetInteraction records the runtime pointer and focus state before a paint
// pass so components can render hover, pressed, and focus feedback. It is
// runtime-facing; application paint code should only read it.
func (canvas *Canvas) SetInteraction(hovered, pressed, focused ID, focusVisible bool) {
	canvas.hovered = hovered
	canvas.hoverFromLayout = false
	canvas.hoveredRole = 0
	canvas.hoveredDisabled = ID{}
	canvas.onSurface = false
	canvas.pressed = pressed
	canvas.focused = focused
	canvas.focusVisible = focusVisible
}

// Hovered returns the hit ID currently under the pointer, or the zero ID.
func (canvas *Canvas) Hovered() ID {
	canvas.noteVolatile()
	return canvas.hovered
}

// HoverFromLayout reports that the current hover was found after layout moved
// hits under a stationary pointer. It can update the highlight without
// moving a menu's keyboard cursor.
func (canvas *Canvas) HoverFromLayout() bool {
	canvas.noteVolatile()
	return canvas.hoverFromLayout
}

// SetHoverFromLayout records the source of the hover for this paint. It is
// runtime-facing; application paint code should only read it.
func (canvas *Canvas) SetHoverFromLayout(fromLayout bool) {
	canvas.hoverFromLayout = fromLayout
}

// HoveredRole returns the role of the hovered hit, or the zero role when the
// runtime did not record one.
func (canvas *Canvas) HoveredRole() Role {
	canvas.noteVolatile()
	return canvas.hoveredRole
}

// SetHoveredRole records the role of the hovered hit. It is runtime-facing;
// application paint code should only read it.
func (canvas *Canvas) SetHoveredRole(role Role) {
	canvas.hoveredRole = role
}

// HoveredDisabled returns the disabled hit under the pointer, or the zero ID. A
// disabled control is never Hovered or Pressed and takes no click; it is
// reported here only so its Hint can still be shown, as the system's own
// controls show their tooltip while disabled.
func (canvas *Canvas) HoveredDisabled() ID {
	canvas.noteVolatile()
	return canvas.hoveredDisabled
}

// SetHoveredDisabled records the disabled hit under the pointer. It is
// runtime-facing; application paint code should only read it.
func (canvas *Canvas) SetHoveredDisabled(id ID) {
	canvas.hoveredDisabled = id
}

// PointerOnSurface reports whether the pointer is on a surface declared with
// BlockSurface, such as the panel of an open menu. Unlike Hovered it is true over
// the surface's padding and separators, which declare no control of their own.
func (canvas *Canvas) PointerOnSurface() bool {
	canvas.noteVolatile()
	return canvas.onSurface
}

// SetPointerOnSurface records whether the pointer is on a surface declared with
// BlockSurface. It is runtime-facing; application paint code should only read it.
func (canvas *Canvas) SetPointerOnSurface(on bool) {
	canvas.onSurface = on
}

// TitlebarInsets is how much of the titlebar strip a page draws itself the
// window buttons cover: leading at its start, trailing at its end, in logical
// pixels. Both are zero for a system titlebar, in full screen or when the
// buttons are hidden. A page keeps the strip's own content clear of them.
func (canvas *Canvas) TitlebarInsets() (leading, trailing float32) {
	return canvas.titlebarLeading, canvas.titlebarTrailing
}

// SetTitlebarInsets records the window's TitlebarInsets; the runtime calls it
// before each paint.
func (canvas *Canvas) SetTitlebarInsets(leading, trailing float32) {
	canvas.titlebarLeading, canvas.titlebarTrailing = leading, trailing
}

// TitlebarHeight is the height in logical pixels of the strip the window buttons
// cover the ends of: the custom titlebar's own height, zero for a system
// titlebar, in full screen or when the buttons are hidden. An overlay that
// anchors to the window's top edge starts under it.
func (canvas *Canvas) TitlebarHeight() float32 {
	return canvas.titlebarHeight
}

// SetTitlebarHeight records the window's TitlebarHeight; the runtime calls it
// before each paint.
func (canvas *Canvas) SetTitlebarHeight(height float32) {
	canvas.titlebarHeight = height
}

// HoverCrossed reports whether pointer input reached a different hit since the
// previous paint or moved within a hit that layout moved under the pointer.
// Lists use it to move their current row without taking it back from the
// keyboard while the pointer rests in place.
func (canvas *Canvas) HoverCrossed() bool {
	canvas.noteVolatile()
	return !canvas.hoverFromLayout && (canvas.hovered != canvas.prevHovered ||
		canvas.prevHoverFromLayout && !canvas.hovered.IsZero())
}

// Pressed returns the hit ID currently held down, or the zero ID.
func (canvas *Canvas) Pressed() ID {
	canvas.noteVolatile()
	return canvas.pressed
}

// Focused returns the hit ID holding keyboard focus, or the zero ID.
func (canvas *Canvas) Focused() ID {
	return canvas.focused
}

func (canvas *Canvas) FocusVisible() ID {
	if canvas.focusVisible {
		return canvas.focused
	}
	return ID{}
}

// Tree returns the identity tree this canvas names its places in: the one the
// application gave it with SetTree, or else one of its own. Embedded canvases
// share their parent's.
func (canvas *Canvas) Tree() *Tree {
	if canvas.tree == nil {
		canvas.tree = new(Tree)
	}
	return canvas.tree
}

// SetTree makes tree the identity tree of this canvas. An application that
// declares its identities in package-level variables owns the tree they are
// made in and gives it to every window's canvas; call it before the first paint.
func (canvas *Canvas) SetTree(tree *Tree) {
	canvas.tree = tree
}

// SetScroll records the active scroll offset before a paint pass. Positive
// values mean the viewport moved right/down, revealing content below.
func (canvas *Canvas) SetScroll(x, y float32) {
	canvas.scrollX = x
	canvas.scrollY = y
}

// ScrollX returns the horizontal scroll offset of the active scroll region.
func (canvas *Canvas) ScrollX() float32 {
	return canvas.scrollX
}

// ScrollY returns the vertical scroll offset of the active scroll region.
func (canvas *Canvas) ScrollY() float32 {
	return canvas.scrollY
}

// Rectangles returns the retained rectangle paint list.
func (canvas *Canvas) Rectangles() []Rectangle {
	return canvas.rectangles
}

// Triangles returns the retained vector-mesh paint list.
func (canvas *Canvas) Triangles() []Triangle {
	return canvas.triangles
}

// Shadows returns the soft shadows painted so far. Each carries how many
// rectangles and triangles came before it, which is how they are merged with
// Rectangles and Triangles into paint order. The result is invalidated by Reset.
func (canvas *Canvas) Shadows() []Shadow {
	return canvas.shadows
}

// Images returns the retained bitmap paint list.
func (canvas *Canvas) Images() []Image {
	return canvas.images
}

// Texts returns the retained text paint list.
func (canvas *Canvas) Texts() []Text {
	return canvas.texts
}

// Clicked reports whether id is the control whose click this paint is delivering.
// It is true for one control, in one pass: when a click completes, the runtime
// paints once more in the event pass, and only there may a paint change the
// application's state. Every other paint is read-only and Clicked is false in it.
//
//	if components.BeginButton(canvas, theme, save, bounds).Default("Save").Clicked() {
//		model.save() // runs once per click
//	}
//
// Asking costs a comparison. A paint that never asks makes the event pass
// unnecessary, and the runtime skips it.
func (canvas *Canvas) Clicked(id ID) bool {
	canvas.listensForClicks = true
	if canvas.painters {
		canvas.noteClickAsk(!id.IsZero() && id == canvas.pressed)
	}
	return canvas.eventPass && !id.IsZero() && canvas.clicked == id
}

// ClickedByKey is Clicked for a click that came from the keyboard: Enter (or Space) on the
// focused control, not a press and release of the pointer. The pointer's click is delivered
// while the control is still held down (Pressed is its ID); the keyboard's is not. A text
// field uses it to tell "Enter was pressed in me" from "I was clicked".
func (canvas *Canvas) ClickedByKey(id ID) bool {
	return canvas.Clicked(id) && canvas.pressed != id
}

// ClickedIn reports which item of the list scope this paint is delivering a click
// on, and false in every other paint or when the click was elsewhere. It is
// Clicked for a whole list at once, for the component that numbers its own rows.
func (canvas *Canvas) ClickedIn(list Scope) (int, bool) {
	canvas.listensForClicks = true
	if canvas.painters {
		_, pressed := canvas.pressed.In(list)
		canvas.noteClickAsk(pressed)
	}
	if !canvas.eventPass {
		return 0, false
	}
	return canvas.clicked.In(list)
}

// PointerTarget is the control a delivered pointer event is aimed at, or the
// zero ID outside a pointer pass. It notes nothing: it is for an engine that
// decides which of its scopes a delivered event is for.
func (canvas *Canvas) PointerTarget() ID {
	if !canvas.hasPointer {
		return ID{}
	}
	return canvas.pointer.Target
}

// ClickTarget returns the control whose click this paint is delivering, and false
// in every ordinary paint. It is Clicked for a central dispatcher: an application
// that keeps one handler for all of its controls reads the target once, at the
// start of its paint, before anything is drawn, and hands it on:
//
//	if id, ok := canvas.ClickTarget(); ok {
//		model.Click(id) // runs once per click, before this paint draws
//	}
//
// A component or a screen that owns its controls asks Clicked(id) of each one
// instead; use ClickTarget only where a single switch over identities is the
// application's design (and in the development reload host, which forwards the
// event pass to the process that runs the application). A handler that may block
// or open a native dialog is run through AfterPaint. Asking marks the paint
// as listening for clicks, exactly as Clicked does, so the runtime schedules the
// event pass for the clicks that follow.
func (canvas *Canvas) ClickTarget() (ID, bool) {
	canvas.listensForClicks = true
	canvas.noteClickAsk(true)
	return canvas.clicked, canvas.eventPass
}

// AfterPaint defers fn until the event pass has returned: the runtime calls it on
// the UI thread, outside any paint, and repaints afterwards, so the repaint shows
// what fn changed. It only takes effect in the event pass of a click or of a
// pointer event (PointerOn) and is ignored in an ordinary paint, so a read-only
// paint never schedules work. Use it when the handler may block or open a native
// dialog, which must not run while a paint is in progress, or changes what the
// paint is declaring (a drop that moves a row):
//
//	if id, ok := canvas.ClickTarget(); ok {
//		canvas.AfterPaint(func() { model.Click(id) })
//	}
//
// The functions run in the order they were deferred, once. A function that calls
// AfterPaint itself is ignored, because it no longer runs inside a paint. Nothing
// is allocated until a function is deferred.
func (canvas *Canvas) AfterPaint(fn func()) {
	if (canvas.eventPass || canvas.hasPointer) && fn != nil {
		canvas.afterPaint = append(canvas.afterPaint, fn)
	}
}

// RunAfterPaint runs and clears the functions deferred by AfterPaint, and reports
// whether there were any. The runtime calls it once the event pass has ended; a
// host that paints and presents its own canvas calls it too, between the event
// pass and the repaint.
func (canvas *Canvas) RunAfterPaint() bool {
	fns := canvas.afterPaint
	canvas.afterPaint = nil
	for _, fn := range fns {
		fn()
	}
	return len(fns) > 0
}

// ListensForClicks reports whether the last paint asked Clicked about anything:
// whether a click needs the event pass.
func (canvas *Canvas) ListensForClicks() bool { return canvas.listensForClicks }

// ClickInfo is what the runtime knows of the click an event pass delivers: the
// modifier keys held when it happened, and how many presses of a quick sequence it
// closed (Clicks, as PointerEvent.ClickCount counts them). The zero value is a
// plain click with no modifier, as Enter on a control is.
type ClickInfo struct {
	Modifiers Modifiers
	Clicks    int
}

// DoubleClick reports whether the click completes a double click: every second
// press of a sequence does, so the third press is a new single click, as it is
// in Finder and Explorer. A control that acts on a double click, such as opening
// a row, asks this instead of comparing Clicks, which keeps counting for text
// selection and would open the row again on a triple click.
func (info ClickInfo) DoubleClick() bool { return info.Clicks > 0 && info.Clicks%2 == 0 }

// BeginEventPass makes the next paint the event pass of a click on id, with what
// the runtime knows of it: Clicked(id) is true in the pass, and ClickInfo says how
// the click came. Pair it with EndEventPass around that one paint. The runtime does
// this for a window; a host that paints and presents its own canvas does it too,
// and an application otherwise only calls Clicked, ClickModifiers and
// DoubleClicked.
func (canvas *Canvas) BeginEventPass(id ID, info ClickInfo) {
	canvas.clicked, canvas.clickInfo, canvas.eventPass = id, info, true
}

// EndEventPass returns the canvas to ordinary, read-only painting.
func (canvas *Canvas) EndEventPass() {
	canvas.clicked, canvas.clickInfo, canvas.eventPass = ID{}, ClickInfo{}, false
}

// ClickInfo returns the click the event pass is delivering: its modifier keys and
// whether it was a double click. It reports false outside an event pass, and
// outside the click's own target: a control asks it after Clicked(id).
func (canvas *Canvas) ClickInfo() (ClickInfo, bool) {
	canvas.listensForClicks = true
	canvas.noteClickAsk(true)
	return canvas.clickInfo, canvas.eventPass
}

// PointerOn returns the pointer event this paint is delivering to id, and false in
// every other paint or when the event was aimed elsewhere. It is how a control
// reads a right click, a double click or a drag where it is declared:
//
//	if event, ok := canvas.PointerOn(row); ok && event.Button == gfx.PointerButtonSecondary {
//		menu.OpenAt(event.X, event.Y)
//		canvas.Consume()
//	}
//
// Like Clicked, it is answered only in the event pass, and a paint that never asks
// makes the pass unnecessary. Pointer moves that no press captured are not
// delivered this way: hover is Hovered.
func (canvas *Canvas) PointerOn(id ID) (PointerEvent, bool) {
	canvas.pointerRegistrations++
	if !canvas.hasPointer || id.IsZero() || canvas.pointer.Target != id {
		return PointerEvent{}, false
	}
	return canvas.pointer, true
}

// PointerIn is PointerOn for a whole list: the item number the event was aimed at.
func (canvas *Canvas) PointerIn(list Scope) (int, PointerEvent, bool) {
	canvas.pointerRegistrations++
	if !canvas.hasPointer {
		return 0, PointerEvent{}, false
	}
	index, ok := canvas.pointer.Target.In(list)
	if !ok {
		return 0, PointerEvent{}, false
	}
	return index, canvas.pointer, true
}

// SetNativeTextMenu records that the window shows the system's own menu for a
// secondary press on a text field, so a page does not draw one too. The runtime
// sets it from the window; it is not reset between paints.
func (canvas *Canvas) SetNativeTextMenu(native bool) { canvas.nativeTextMenu = native }

// NativeTextMenu reports whether the window shows the system's own text menu.
func (canvas *Canvas) NativeTextMenu() bool { return canvas.nativeTextMenu }

// Consume says the control took the pointer event being delivered: the runtime
// does not also treat it as a click, and repaints. It does nothing outside the
// event pass.
func (canvas *Canvas) Consume() {
	if canvas.hasPointer {
		canvas.consumed = true
	}
}

// PointerPass is the pointer event being delivered in this paint, whoever it is aimed at, and
// whether a control has already consumed it; ok is false outside an event pass. A control
// that comes last in the paint, as a tooltip does, reads what the others left of the event.
//
// It asks for the event pass only once a finger has touched the window (SetTouched), so a
// window used with a mouse pays nothing for a control that reads touch.
func (canvas *Canvas) PointerPass() (event PointerEvent, consumed, ok bool) {
	if canvas.touched {
		canvas.pointerRegistrations++
	}
	if !canvas.hasPointer {
		return PointerEvent{}, false, false
	}
	return canvas.pointer, canvas.consumed, true
}

// SetTouched records that a finger has touched the window. The runtime calls it on the first
// touch event.
func (canvas *Canvas) SetTouched() { canvas.touched = true }

// PointerRegistrations counts requests for raw pointer delivery since Reset.
// A retained subtree compares the count before and after its declaration
// and paint so that it registers only the events it actually needed.
func (canvas *Canvas) PointerRegistrations() uint64 { return canvas.pointerRegistrations }

// ListensForPointer reports whether the last paint asked PointerOn or PointerIn:
// whether a pointer event needs the event pass.
func (canvas *Canvas) ListensForPointer() bool { return canvas.pointerRegistrations != 0 }

// BeginPointerPass makes the next paint the event pass of a pointer event.
func (canvas *Canvas) BeginPointerPass(event PointerEvent) {
	canvas.pointer, canvas.hasPointer, canvas.consumed = event, true, false
}

// EndPointerPass ends the pointer event pass and reports whether a control
// consumed the event.
func (canvas *Canvas) EndPointerPass() bool {
	consumed := canvas.consumed
	canvas.pointer, canvas.hasPointer, canvas.consumed = PointerEvent{}, false, false
	return consumed
}

// DeliverPointer runs paint as the event pass of a pointer event and reports
// whether a control consumed it. It is what the runtime does for a window, for a
// test or a tool that drives a paint function without one:
//
//	if canvas.DeliverPointer(event, size, state.Paint) { ... }
//
// It does nothing, and reports false, when the last paint never asked PointerOn or
// PointerIn.
func (canvas *Canvas) DeliverPointer(event PointerEvent, size Size, paint func(*Canvas, Size)) bool {
	if paint == nil || !canvas.ListensForPointer() {
		return false
	}
	canvas.BeginPointerPass(event)
	canvas.Reset()
	canvas.BeginFrame()
	paint(canvas, size)
	canvas.EndFrame()
	consumed := canvas.EndPointerPass()
	canvas.RunAfterPaint()
	return consumed
}

// Delivery is the event of a pass, a click's or a pointer event's, as
// SuspendDelivery took it out of the canvas for ResumeDelivery to put back.
type Delivery struct {
	clicked    ID
	clickInfo  ClickInfo
	eventPass  bool
	pointer    PointerEvent
	hasPointer bool
}

// SuspendDelivery takes the event out of the pass until ResumeDelivery puts it
// back: what is painted in between is read-only, as an ordinary paint is.
// Clicked, ClickedIn, ClickTarget, ClickInfo, PointerOn, PointerIn and
// PointerPass answer nothing, Delivering reports false, and AfterPaint and
// Consume do nothing. What the pass did before stays done: the functions it
// deferred, the event a control consumed, the focus it asked for.
//
// A paint that declares the same handlers again within one pass suspends the
// event around the second declaration: a page that paints once more to answer
// a container query from the layout it just found (ui.Page.Draw) does, since
// its first paint ran the handlers the event reached and what they changed is
// not taken back. Outside a pass both are free and change nothing.
func (canvas *Canvas) SuspendDelivery() Delivery {
	held := Delivery{clicked: canvas.clicked, clickInfo: canvas.clickInfo, eventPass: canvas.eventPass, pointer: canvas.pointer, hasPointer: canvas.hasPointer}
	canvas.clicked, canvas.clickInfo, canvas.eventPass = ID{}, ClickInfo{}, false
	canvas.pointer, canvas.hasPointer = PointerEvent{}, false
	return held
}

// ResumeDelivery puts back the event SuspendDelivery took, for what is painted
// after: the rest of a host's paint that declares its own handlers once.
func (canvas *Canvas) ResumeDelivery(held Delivery) {
	canvas.clicked, canvas.clickInfo, canvas.eventPass = held.clicked, held.clickInfo, held.eventPass
	canvas.pointer, canvas.hasPointer = held.pointer, held.hasPointer
}

// monoWidth is the width of value set in the fixed-pitch face of style: the cells
// monoCells counts for its characters.
func (canvas *Canvas) monoWidth(value string, style TextStyle) float32 {
	if value == "" {
		return 0
	}
	cell, _ := canvas.MonoCellSize(style.Size, style.MonoFace)
	return float32(monoTextCells(value)) * cell
}
