// Package components contains source-oriented UI recipes that paint into a
// gfx.Canvas: the style library of the layers gfx -> style -> base -> ui.
// Recipes may read the engine's state and metrics from package base, and they
// never import package ui or app; package ui paints its own controls with these
// recipes, and a page is written with ui. Use a recipe directly when painting
// into a canvas by hand, or install its source with viva add to change it.
//
// Every recipe is a plain Go value: one component per file, no runtime
// registry, no reflection, no package init, no hidden workers. Linkage is
// pay-for-what-you-use — the linker keeps only the functions an application
// actually calls, and a blank import of this whole package links no symbol of
// github.com/vivaui/viva/components (linkage_test.go builds that program and checks); the
// standard-library packages and github.com/vivaui/viva/gfx it imports add a fixed baseline that is
// measured separately. Each file is both the
// implementation and the documentation:
// colors, geometry, metrics, and state rendering are visible in the source,
// so a reader (human or model) can understand the full behavior from that
// file alone.
//
// # Declaration pattern
//
// Components are stateless immediate declarations over a shared gfx.Canvas. A
// Begin constructor returns a small chainable value whose terminal method
// paints; the application owns all state and re-declares on repaint:
//
//	BeginButton(canvas, theme, id, bounds).Default("Save")
//
// Hit declaration, hover/press/focus feedback, focus rings, and semantic
// labels are built into each recipe. Keep each hit identity stable across
// paints, named in a gfx.Tree rather than numbered by hand, so retained scenes,
// focus, and accessibility targets stay stable.
//
// Editing components (input, textarea, OTP, combobox) render caller-owned
// snapshots such as InputSnapshot: value, caret, selection, and IME
// composition offsets go in, painted glyphs come out. Editing state itself
// lives in the application, typically driven by an editor from github.com/vivaui/viva/text.
//
// # Customization
//
// Two levels, in order. Chain knobs (Height, Tint, Disabled, SizeToFit, and
// friends) cover common adjustments without leaving the package. For deeper
// change the file is the framework — install a copy into the application
// module and edit it freely:
//
//	viva add button
//
// Installed sources are the primary customization path, and every file of this
// package is a recipe: viva list prints their names. A recipe that calls into
// another file (a shared color helper, a menu surface) is installed together
// with it. The installable copies are generated from these files by
// tools/componentgen, so they cannot drift; go generate ./cmd/viva refreshes
// them after a component changes. An installed copy stops receiving fixes made
// here, so import the package until a recipe needs more than its knobs.
//
// # Catalog
//
// Multi-selection:
//   - MultiSelect: `PaintMultiSelect` combines removable chips, a native query
//     input and a filtered popup. The engine's `base.MultiSelectState` handles
//     multi-selection, optional item creation, limits and keyboard/IME-safe
//     confirmation; `components.MultiSelectState` is that type. Bind its Query
//     editor to the application's text-input provider.
//
// Actions:
//   - Avatar editor: `BeginAvatarEditor` paints a crop surface inside
//     caller-provided bounds. It owns drag-to-position, pointer-centered wheel
//     zoom, a zoom slider and buttons, keyboard controls, an optional circular
//     preview, and a caller-configurable aspect ratio. Titles, modal chrome,
//     and confirm/cancel actions remain with the surrounding application.
//     Start with a zero AvatarEditorState, keep the state returned from Paint
//     and from the layout's Pointer, Scroll and Key handlers, and read Crop in
//     source bitmap pixels only when Ready. Reset the state when the source
//     changes.
//   - Button: `BeginButton` paints a labeled control with Default, Secondary,
//     Outline, and Ghost variants; hover, press, and focus states, metrics-
//     scaled geometry, and the hit declaration are built in.
//     `ButtonRecipe` is the look of a variant in a state as plain values;
//     `PaintButtonSurface` paints that look's surface alone, and
//     `PaintButtonContent` paints a button's icon and label alone, centered in
//     the area the surface leaves for them.
//   - Icon hover: `IconHover` plays one short gesture after an icon-only
//     control's pointer rests, and `Button.IconTransform` paints the resulting
//     transform inside the button's hit region.
//   - Button row: `BeginButtonRow` lays small buttons out against the right
//     edge of a footer, each as wide as its label, shrinking together when
//     they do not fit.
//   - Button group: `BeginButtonGroup` joins a row of buttons into one
//     bordered control, with labels or icon-only actions and caller-owned selection.
//   - Split button: `BeginSplitButton` joins a primary action to a fixed-width,
//     independently focusable menu trigger while sharing one visual surface.
//   - Toggle: `BeginToggle` paints a two-state icon button.
//   - Toggle group: `BeginToggleGroup` paints a set of selectable toggles;
//     `ToggleGroupKeyDown` wires arrow-key movement.
//   - Segmented control: `BeginSegmentedControl` paints a compact
//     single-select strip; `SegmentedControlKeyDown` wires arrow keys;
//     `SegmentRecipe` is the look of one choice.
//   - Switch: `BeginSwitch` paints the on/off track and knob; `SwitchRecipe`
//     is its look as plain values. `PaintSwitchContent` paints a laid-out
//     switch from the frame’s control state and registers its hit.
//   - Checkbox: `BeginCheckbox` paints the checked/unchecked box and check
//     mark; `CheckboxRecipe` is its look as plain values and
//     `PaintCheckboxMark` draws its mark, `PaintCheckboxMarkScaled` mid-animation, for a box the application draws
//     itself. `PaintCheckboxContent` combines the animated mark and semantic hit
//     for an already painted box.
//   - Color picker: `BeginColorPicker` paints an anchored HSV panel, optional
//     alpha slider, caller-owned HEX input, and clear/cancel/apply actions.
//     `ColorPickerLayout.Pointer` and `ColorPickerLayout.Key` update HSV drafts.
//   - Color swatch: `BeginColorSwatch` paints a named circular color choice,
//     with selection, focus and disabled states and a no-color option.
//   - Radio group: `BeginRadioGroup` paints single-select labeled options;
//     `RadioGroupKeyDown` wires arrow keys.
//   - Slider: `BeginSlider` paints one draggable thumb; `BeginRangeSlider`
//     paints several.
//
// Recipes: a control's look is a pure function of the theme and a gfx.State, exported next to the
// control as plain values (`TextEntryRecipe`, `ButtonRecipe`, `CheckboxRecipe`, `SwitchRecipe`);
// the floating panels have one each, since their corners and shadows differ (`DialogRecipe` for a
// dialog, alert dialog and drawer, `PopoverRecipe`, `PopupRecipe` for lists and menus).
// The control paints from its recipe, so there is one definition of each look; an application that
// draws a control of its own reads the recipe for the state it is in and changes the fields it
// wants, instead of copying the control's rules.
//
// Inputs:
//   - Input: `PaintInput` paints the single-line editor recipe from an
//     InputSnapshot, including caret, selection, placeholder, and IME
//     composition; `InputSnapshot.Text` sets the text's size, weight, color and
//     fixed-pitch face for the glyphs, the caret and the platform alike (a mono
//     field is painted by the component, with the platform's overlays hidden). `PaintInputContent` paints the same editor without the
//     surface, for fields the application dresses itself, and
//     `TextEntryRecipe` is the surface every text-entry control shares, as
//     plain values.
//   - Textarea: `PaintTextarea` paints the multi-line editor recipe, wrapping
//     long lines, and `PaintTextareaContent` paints the same rows without the
//     surface; `TextareaCommandForKey` maps key events to editor commands,
//     and `TextareaMovementForKey` with a `TextareaLayout` moves the caret by
//     visual row (arrows, Home, End, Page keys), scrolls to it, places it on a
//     click and sizes a box that grows with its text.
//   - Code editor: `CodeEditor` lays code out on a grid of character cells in a
//     fixed-pitch font and paints only the rows in view, each as one label
//     whatever colors the caller's highlighter gives it: line numbers, a
//     current-line tint, bracket matching, find marks, display-only
//     `CodeRepresentation` labels and inverted blobs, optional indentation
//     guides, soft wrap with optional end markers, sideways scrolling and
//     draggable scrollbars, with native selection and IME geometry retained.
//     Optional `CodeEditorDecorations` reserve a leading gutter for layered bars
//     and paint caller-colored byte underlines and insertion-position points;
//     the component owns their wrap, fold, scroll and caret-layer geometry.
//     `CodeEditorCommandForKey` maps key events to the editing commands of a
//     text.Editor given code options (SetCode), and
//     `TextareaMovementForKey` with `CodeEditor.Move` moves by row. The scroll
//     position can be read and set, and offsets map to and from vertical
//     positions (`CodeEditor.YAtOffset`), for views kept scrolled together.
//   - Caret blink: `CaretBlink` holds the phase of one text caret, so a focused
//     editor's caret turns over on the terminal's rhythm and rests lit while the
//     window is not the active one. The application keeps one next to its text
//     and passes the result as ShowCaret.
//   - Text selection: a drag that begins in one painted text and ends in another
//     (a MarkdownView, a table, a plain block) is followed by ui.TextSelection,
//     whose In gives the TextRange of each text to paint highlighted and Text joins
//     what a copy puts on the clipboard. Texts the page declares with ui.Text take
//     part in a ui.TextSelectionArea instead, without painting.
//   - Find bar: `PaintFindBar` paints the find and replace bar of an editor over
//     two InputSnapshot fields, with option toggles, a count and step buttons;
//     `FindBarCommandForKey` maps Command or Control+F, F3 and Enter to its
//     commands. Searching is text/find.Session, the application's to drive.
//   - Go to line: `PaintGoToLine` paints the one-field bar that jumps an editor
//     to a line; the application parses the number and moves the caret.
//   - Code diff: `CodeDiff` paints an aligned, syntax-highlighted comparison on
//     the same character grid as `CodeEditor`, with one read-only source and an
//     editable right source, in side-by-side, stacked or unified layouts, with
//     gutter hit regions and row navigation. `DiffCodeLines` produces bounded
//     line alignment with `CodeDiffInline` grapheme changes. `CodeMerge` uses
//     the same editor and grid for three caller-aligned sources and an editable
//     center result, marks the caller's unresolved conflicts, counts them and
//     finds the next or previous one.
//   - Image preview: `PaintImageView` clips an immutable bitmap with fit, zoom
//     and pan; actual size maps one bitmap pixel to one device pixel at any DPI.
//   - One-time code: `PaintInputOTP` paints segmented code entry;
//     `InputOTPCommandForKey` maps key events to editor commands.
//   - Input group: `PaintInputGroup` paints an input with leading and
//     trailing text, button, key-cap, or icon addons; `InputAddonsLayout` and
//     `PaintInputAddon` give a field painted by its owner the same inline addons.
//   - Select: `BeginSelect` paints the trigger and filtered list popup;
//     `SelectOptions.Unpainted` declares all of it and paints none, for a
//     select the application draws itself, and `SelectRecipe` is the
//     trigger's look. `PopupRecipe` is the panel every floating list is
//     painted on and `MenuItemRecipe` the highlight of its rows.
//   - Single select: `PaintSingleSelect` combines one selected value, a native
//     search editor and a filtered popup; `PaintSingleSelectField` paints the
//     field without its list and `PaintSingleSelectList` the open list under
//     it. `SingleSelectState` supports optional
//     item creation, clearing, keyboard navigation and IME-safe confirmation.
//     Setting the Separator field makes path values browsable level by level through
//     fly-outs (hover or Right opens, Left closes); typing searches the flat
//     list of full paths.
//   - Hierarchy menu: `PaintHierarchyMenu` paints a list of path values as
//     fly-outs, one level per panel, anchored under any control; the caller
//     owns when it is shown. `SingleSelectState` uses the same `HierarchyMenuState`.
//   - Native select: `PaintNativeSelect` paints the platform-styled control
//     and `PaintNativeSelectSemantics` declares its accessibility tree;
//     `NativeSelectCommandForKey` maps key events.
//   - Combobox: `BeginCombobox` paints an editable input with a suggestion
//     list; `PaintComboboxChips` is the wrapping chip container of a
//     multi-select.
//   - Field: `BeginField` wraps a label, control slot, and hint;
//     `FieldLegend` and `FieldSeparator` structure larger forms, and
//     `BeginFieldSet` and `BeginFieldGroup` stack their rows at Vega's gaps.
//     Naming the control (`Field.For`, `FieldTitle`, `FieldContent`) makes
//     pressing the title focus and click it, as a label's `htmlFor` does, which
//     is how the words beside a switch or a checkbox toggle it.
//   - Form field: `PaintFormField` composes label, input, and validation
//     message from one snapshot.
//
// Layout:
//   - Card: `Card` paints the default card surface; `PaintCard` selects a
//     size tier and returns the header, content and footer rectangles, and
//     `CardSpacing` returns the matching content inset.
//   - Metric card: `MetricCard` paints a title, value, and trend summary.
//   - Separator: `PaintSeparator` paints an auto-direction hairline.
//   - Aspect ratio: `AspectRatio` computes the rect for content of a given
//     ratio inside bounds.
//   - Resizable: `BeginResizable` paints a two-panel split with a draggable
//     handle.
//   - Dock: `Dock` fits side and bottom panels around a content area, shrinking
//     or dropping lower-priority panels when space is short; `DockDropAt`
//     chooses a drop edge and `DockPreview` computes its preview area. These
//     functions lay out rectangles only; the caller owns painting and input.
//   - Column resize: `BeginColumnResize` lays out a row of columns and the
//     draggable dividers between them, mapping a pointer to the new widths or
//     a double click to the column's content width.
//   - Reorder list: `BeginReorderList` reserves independent drag handles and
//     content slots. `ReorderListState` returns completed pointer/keyboard moves
//     while the application keeps ownership of the ordered data.
//   - Reorder grid: `BeginReorderGrid` attaches the same drop-on-release
//     semantics to caller-positioned rows or cards, including virtualized
//     layouts and independent lanes.
//   - Tree: `BeginTree` paints caller-flattened hierarchical rows with stable
//     disclosure and selection semantics while leaving content application-owned.
//     `NavigateTree` handles keyboard movement and branch actions over the
//     visible hierarchy without owning expansion, loading, or focus.
//   - Scroll area: `BeginScrollArea` paints a clipped viewport and scrollbar
//     for caller-owned content; Viewport makes it focusable, ScrollForKey
//     moves the caller's offsets, ScrollbarSize sets the bars' thickness, and
//     HoverScrollbars narrows the bars to a hover-revealed overlay.
//   - Sidebar: `BeginSidebar` paints the app sidebar shell, or
//     `BeginSidebarWithOptions` with explicit options; it takes header,
//     group, menu item (with badge and action), sub menu and footer rows, and
//     `PaintSidebarInset` paints the page card of the Inset variant.
//   - Item: `BeginItem` paints a neutral list row surface and returns its media
//     box and text column; `PaintItemSeparator` paints the divider between rows.
//   - Collapsible: `BeginCollapsible` paints a disclosure trigger; the
//     caller paints content below it while open.
//   - Accordion: `BeginAccordion` paints stacked disclosure rows; Item
//     returns each content rectangle.
//
// Overlays enter and leave: while the application paints one it fades
// and moves in, and once it stops the canvas draws its last frame out, with no
// input. A menu, select or combobox has to call End for that.
//
// Overlays:
//   - Dialog: `BeginDialog` paints a centered modal with focus scope and
//     dismiss handling; `Dialog.Actions` lays its footer buttons out.
//   - Alert dialog: `BeginAlertDialog` paints the confirmation modal;
//     `AlertDialogOptions.ActionVariant` styles the confirming button, e.g.
//     `ButtonDanger`.
//   - Drawer: `BeginDrawer` paints a side-anchored overlay panel.
//   - Sheet: `BeginSheet` paints the slide-over panel variant.
//   - Popover: `BeginPopover` paints a panel anchored to a trigger rect;
//     `PlaceOverlay` is the placement (side, align, flip, clamp) every
//     anchored overlay shares and a menu can call.
//   - Hover card: `BeginHoverCard` paints a preview card anchored to a
//     target rect; `HoverIntent` supplies the hover rest, and an ID plus
//     DismissID make the card enterable and dismissible.
//   - Tooltip: `BeginTooltip` paints a label anchored to a target rect;
//     `HoverTooltip` owns hover rest and, with ShowOnFocus, keyboard focus.
//   - Dropdown menu: `BeginDropdownMenu` paints a menu opened from a
//     trigger. A menu or command list taller than its bounds scrolls by the
//     caller's `MenuScroll`, which takes the wheel, moves the arrow, Home, End
//     and Page keys through the items (scrolling the one it reaches into
//     view), matches a typed prefix through `MenuTypeahead`, and drags the
//     scrollbar when it has an identity.
//   - Context menu: `BeginContextMenu` paints a menu at the pointer over a
//     region.
//   - Command: `BeginCommand` paints the searchable command palette
//     surface.
//
// Feedback:
//   - Alert: `Alert` paints an inline banner with variant, optional icon,
//     title, and wrapped description; `AlertHeight` measures it.
//   - Toast: `PaintToast` paints one caller-owned toast.
//   - Toast stack: `PaintSonner` paints the stacked toast column;
//     `ToastQueue` owns Base UI's timeout, visible limit, loading exemption and
//     pause/resume, while the caller owns swipe and the exit.
//   - Progress: `Progress` paints a determinate bar for a fraction,
//     `ProgressIndeterminate` a sliding segment for unknown length, and
//     `PaintProgressRow` adds the label and value line above the track;
//     `ProgressTrackColor` is the unfilled color, and `PaintProgressCheck`,
//     `PaintProgressExclamation` and `PaintProgressAlert` the marks of a finished
//     or failed one.
//   - Spinner: `PaintSpinner` paints the loading indicator for a phase;
//     `PaintSpinnerAt` paints it at a continuous turn for a caller that repaints
//     every frame.
//   - Skeleton: `BeginSkeleton` paints a loading placeholder block.
//   - Empty: `Empty` paints a centered empty state with line icon, title,
//     and description.
//
// Navigation:
//   - Breadcrumb: `BeginBreadcrumb` paints a hierarchy path.
//   - Menubar: `BeginMenubar` paints the top-level bar and
//     `BeginMenubarContent` paints the open menu.
//   - Navigation menu: `BeginNavigationMenu` paints the navbar with peek
//     panels.
//   - Pagination: `BeginPagination` paints page controls.
//   - Tabs: `BeginTabs` paints the tab strip, `TabTriggerRecipe` is the look of
//     one tab; `TabsKeyDown` wires arrow
//     keys. `BeginTabList` numbers its own tabs and `Paint().Clicked()` reports
//     the one clicked. Fit() sizes the list to its labels.
//
// Data display:
//   - Table: `BeginTable` paints the column-driven table shell; its rows can
//     number themselves and report the one clicked. A cell wider than its
//     column ends in an ellipsis; `FitTableHeadings` widens fixed columns to
//     hold their headings.
//   - Selectable table: set `Table.Selection.Enabled` before painting rows to
//     expose tab/newline-separated text selection through `Table.TextLen`,
//     `Table.SelectedText` and `Table.OffsetAt`. Truncated cells still copy in
//     full; the caller owns scrolling, gestures and the clipboard shortcut.
//   - Calendar: `BeginCalendar` paints the grids of a calendar, the days of
//     the visible months, the months of a year or a page of years; the months,
//     the caption and the selection state are caller-owned, and
//     `CalendarCommandForKey` and `CalendarFocusForKey` map the navigation keys.
//   - Carousel: `BeginCarousel` paints a pager viewport for caller content.
//   - Chart: `PaintChartContainer` paints the legend and returns the plot
//     area; `PaintChartLegend` and `PaintChartTooltip` paint the matching
//     chrome. `PaintAreaChart` and `PaintBarChart` paint a complete chart
//     (axes, grid, series, hover mark and tooltip) from typed slices;
//     `ChartState` holds the hovered point and the label caches,
//     `ChartStepForKey` maps the arrow keys, and `ChartDownsample` reduces a
//     long series to the points a plot can show.
//   - Graph: `PaintGraph` paints a force-directed link graph (the link view
//     note applications show) from a `GraphSim` layout and `GraphNode` display data:
//     edges as batched paths, nodes as circles sized by link count, neighbor
//     highlighting and labels on hover, one hit region per node.
//     `GraphState` holds the caller-owned viewport (Zoom zero keeps the
//     whole graph in view) and selection, `GraphStepForKey` steps the
//     keyboard through a node's neighbors, and a `GraphLayout` maps between
//     window and graph coordinates for the application's pointer and wheel
//     handlers. The simulation advances one tick per painted frame until it
//     settles and then costs nothing.
//   - Message: `Message` paints one chat row; `BeginMessageGroup` stacks the
//     rows of consecutive messages; `BeginMessageScroller` paints the
//     scrollback viewport with jump controls, and `MessageScrollState` holds
//     its policy (follow the live edge, anchor a turn, keep place when history
//     is prepended).
//   - Bubble: `Bubble` paints one chat bubble that shrinks to its text and
//     wraps; `BubbleReaction` paints its reaction chip.
//   - Attachment: `BeginAttachment` paints the media/upload card for a
//     state, with icon actions; `BeginAttachmentGroup` lays cards in a row.
//   - Badge: `PaintBadge` paints the semantic status pill and returns the
//     consumed rect.
//   - Marker: `Marker` paints the plain, centered-separator, and
//     bottom-border marker forms; `MarkerProgress` puts a spinner in the icon slot.
//   - Questionnaire: `BeginQuestionnaire` paints a question list with radio
//     or checkbox semantics.
//   - Avatar: `Avatar` paints one user glyph; `BeginAvatarGroup` overlaps a
//     row of them.
//
// Typography:
//   - Label: `BeginLabel` paints themed text with alignment options;
//     `LabelPainter.For` makes it the label of a control (`htmlFor`).
//   - Keycap: `Kbd` paints one keyboard key chip; `BeginKbdGroup` lays out
//     a sequence.
//   - Typography: `Typography` paints the heading and body text scale.
//   - Markdown: `MarkdownView` lays out and paints a parsed `markdown.Document`
//     (headings, lists, quotes, code blocks, tables, bold, links and images,
//     whose bitmaps the application supplies) in a column, with the link regions
//     and code blocks it contains, and the vertical extent of each block against
//     its range in the source (`MarkdownAnchor`) for keeping a source editor and
//     its preview scrolled to the same place.
//
// Foundation:
//   - Direction: `Direction` selects LTR or RTL inline flow
//     (`DirectionLTR`, `DirectionRTL`); `LogicalRect` describes geometry on
//     logical axes.
package components
