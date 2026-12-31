---
title: Components
summary: Use the catalog directly, or copy a component's Go source into your project and own it.
order: 10
group: guides
---

## What is in the catalog

The catalog is a statically typed Go translation of the pinned shadcn/ui component set: buttons and forms, overlays and menus, calendars, tables, charts and feedback surfaces. They are plain Go functions that paint through `gfx.Canvas`. There is no reflection, no runtime style parser and no browser underneath. The [component catalog](/en/ui/button/) shows each one running, with its examples, source and keyboard behavior.

## Using a component

A page is written with package `ui`, whose controls (`ui.Button`, `ui.Checkbox`, `ui.Select` and the rest) paint with these components, as the [first window](/en/docs/getting-started/) does. Import `github.com/vivaui/viva/components` yourself when you paint into a `gfx.Canvas` by hand, or install a component's source to change it.

```go
components.BeginButton(canvas, theme, hitSave, bounds).Outline("Save")
```

A theme is a value, `gfx.LightTheme()` or `gfx.DarkTheme()`. Switching appearance means painting with the other one.

`Begin*` is the style layer's constructor, not a second page API. Declare page controls with `ui.*`, `ui.*Base` and `ui.Control`; use the `Begin*` recipes in package `components` inside a `Draw`, for pure measurement, or in source copied by `viva add`. “Zero Begin” is not a goal: the boundary is that page behaviour is not hand-built, not that the painter constructor disappears. Reusable heavy composites such as `ui/multiselect` and `ui/hierarchypicker` are opt-in packages.

## Optional page packages

A page control for a heavy or stateful component lives in its own package under `ui/<capability>`. Import it only when the page uses it; the package is the pay-for-use boundary.

- Editors and visuals: `ui/codeeditor`, `ui/textview`, `ui/chart`, `ui/markdown`, `ui/image`, `ui/video`, `ui/calendar`, `ui/carousel`, `ui/columnresize`, `ui/reordergrid`, `ui/datagrid`, `ui/diagram`, `ui/plot`
- Navigation and overlays: `ui/command`, `ui/menubar`, `ui/navigationmenu`, `ui/sidebar`, `ui/hovercard`
- Data and inputs: `ui/avatar`, `ui/avatareditor`, `ui/attachment`, `ui/metriccard`, `ui/marker`, `ui/skeleton`, `ui/aspectratio`, `ui/questionnaire`, `ui/messagescroller`, `ui/message`, `ui/inputgroup`, `ui/inputotp`, `ui/multiselect`, `ui/hierarchypicker`, `ui/buttongroup`, `ui/togglegroup`, `ui/steps`, `ui/descriptions`, `ui/timeline`, `ui/rate`, `ui/inputnumber`, `ui/datepicker`, `ui/timepicker`, `ui/transfer`, `ui/alert`, `ui/tag`, `ui/breadcrumb`, `ui/card`, `ui/empty`, `ui/result`, `ui/pagination`, `ui/editabletabs`, `ui/popconfirm`, `ui/divider`, `ui/typography`, `ui/validate`, `ui/upload`, `ui/anchor`, `ui/comment`, `ui/imagepreview`, `ui/mentions`, `ui/tour`, `ui/overflowlist`, `ui/overflowtext`, `ui/statistic`, `ui/inputtag`, `ui/autocomplete`, `ui/indicator`, `ui/steps`, `ui/descriptions`, `ui/timeline`, `ui/rate`, `ui/inputnumber`, `ui/datepicker`, `ui/timepicker`, `ui/transfer`

`ui/textview` displays read-only text that the user can select and copy, such as logs and process output. Keep a `textview.View` in the model and call `m.output.Declare(textview.Spec{Source: lines, Scroll: true})`; `textview.Strings` adapts a string slice. The caller owns the lines, styles and actions. The view owns selection and drawing without an editing or undo model.

`ui/datagrid` is a grid of cells the user selects as a block, copies, pastes and edits in place, as in a spreadsheet. Keep a `datagrid.State` in the model and call `m.grid.Declare(datagrid.Spec{...})`. The caller owns the values, which cells can be edited and what an edit or a paste does. For a list of rows, use `ui.Table`.

`ui/diagram` shows boxes joined by lines, such as a query plan, on a surface that scrolls, zooms and moves with a drag. Keep a `diagram.Diagram` in the model and call its `View(diagram.Spec{...})` method. The caller places the boxes and declares what is in them; the package owns the zoom, the scrolling, the lines and the box that is chosen.

`ui/plot` draws measured values as lines, bars or a pie: each series has points of its own, over categories or over time, and the values can be shown by their magnitude. Use it for data whose shape is not known beforehand, such as the rows of a query; `ui/chart` stays the area and bar charts of the design system. Keep a `plot.Plot` in the model and call its `View(plot.Spec{...})` method. The caller owns the values; the package owns the axes, the legend, what is hovered and the series that are hidden.

The package name is the capability, never a `view` suffix, and its state type is named by role: `calendar.State`, `message.Row`, `attachment.Card`. Keep locals out of the package name (`cal`, `msg`, `pic`); a model field may keep the noun (`m.calendar`) because a selector never shadows a package.

Some packages expose `pkg.View(label, &state)` (`calendar.View`, `markdown.View`); others expose a method on the state (`avatar.New().View(label)`, `questionnaire.New().View(label)`). `go doc github.com/vivaui/viva/ui/<package>` shows which.

```go
cal := &m.calendar
calendar.View("Calendar", cal).FillWidth()
msg := message.New().Name("Ari").Body("Ready")
message.View("Ari", msg)
```

A custom surface that keeps its own layout can host a page control in a `ui.Slot` at the rectangle a component painted:

```go
slot := ui.Slot().Size(22, 24).Shrink(0)
slot.Children(func() {
    ui.Checkbox(&copy, "").Absolute().Left(0).Top(0).Size(16, 16).Hit(id, "Select")
})
```

Bind a copy when the application's dispatcher owns the value. Keep the rest of the surface as `Draw`/canvas; do not rewrite it into page declarations only for uniformity. `ui/slot_parity_test.go` keeps the Checkbox, Switch and FormField paths pixel- and hit-identical to the `Begin*` recipes in package `components`.

## Tree navigation

`BeginTree` paints rows from an application-owned flattened hierarchy. For keyboard navigation, pass the visible rows' actual depths, expansion state and disabled state to `ui.NavigateTree`; do not pass display-clamped indentation as the depth. It returns the next visible index or an expand/collapse action. The application still owns loading children, expansion, selection and focus, so no hidden model or background work is created. Keep the navigation slice as reusable caller-owned scratch when handling keys.

## Charts

`PaintAreaChart` and `PaintBarChart` draw a complete chart (legend, axes, grid, series, hover mark and tooltip) from typed slices. There is no map of fields and no reflection: `Values[k]` holds the Y values of `Series[k]`, one per point, and `NaN` marks a gap.

```go
chart := components.AreaChart{
    Series: series,                       // label and color, shared with the legend and tooltip
    Values: [][]float32{desktop, mobile}, // one slice per series
    Curve:  components.ChartCurveMonotone,
    XAxis:  components.ChartAxis{Format: formatMonth},
    Grid:   components.ChartGridHorizontal,
}
plot := components.PaintAreaChart(canvas, theme, bounds, chartID, chart, &state)
```

The chart owns no input. Keep a `components.ChartState` next to your data, and feed it from your own events: `state.Hover(plot.IndexAt(event.X))` on a pointer move, `state.Clear()` on exit, `components.ChartStepForKey` for the arrow keys. A steady chart allocates nothing per paint once its state has warmed up, and a chart that nobody touches schedules no frame.

Two limits are deliberate. A chart draws every point it is given, so a very long series should go through `components.ChartDownsample` once when the data changes, not on every paint. And stacked series must not be negative: a negative value stacks as zero.

## Video

`ui/video` plays video as pictures, without a built-in control bar: the application keeps a `*video.Player` in its model, opens a file, URL or embedded bytes with `video.Open`, `video.OpenURL` or `video.OpenData`, declares `video.View(label, player)` where the picture goes, and provides its own transport controls. On Windows (Media Foundation) and macOS (AVFoundation), decoded frames reach the renderer directly on the GPU as shared textures; elsewhere the open functions report `video.ErrUnsupported`, while `video.NewGIFDecoder` and `video.NewAPNGDecoder` decode animated images in Go on every platform.

<!-- example: video/main.go -->
```go
// Video plays video in a Viva window, as a launcher's store page does: a
// short color-wave GIF loops behind the window's content, and a five-second
// color clip plays over it, with controls to pause it, seek and close it.
//
//	go run ./examples/guides/video
//
// The GIF decodes in Go, on every system: package video.NewGIFDecoder's
// frames decode on a goroutine a few ahead, and each reaches the screen as it
// comes due, so the window draws one frame for each of the clip's and none
// between.
//
// The color clip is a 640×360 MP4 embedded in the application, made for this
// example: five seconds of full-frame color changes at 30 frames a second. It
// plays with the system's media framework, Media Foundation on Windows and
// AVFoundation on macOS, and its pictures reach the window's renderer where
// the decoder left them, on the GPU. Elsewhere OpenData reports
// ErrUnsupported: the example says so and keeps the GIF playing.
package main

import (
	_ "embed"
	"fmt"
	"log"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
	"github.com/vivaui/viva/ui/video"
)

var (
	//go:embed waves.gif
	wavesGIF []byte
	//go:embed colors.mp4
	clipMP4 []byte
)

// model is the state the window shows.
type model struct {
	waves *video.Player
	// clip is the color clip's player once opened, and clipErr what stopped it
	// from opening, as a system without a media framework.
	clip    *video.Player
	clipErr error
	seek    ui.SliderState
}

func newModel() (*model, error) {
	d, err := video.NewGIFDecoder(wavesGIF)
	if err != nil {
		return nil, err
	}
	waves := video.NewDecoder(d)
	waves.Fit(video.Cover)
	waves.SetLoop(true)
	waves.Play()
	return &model{waves: waves}, nil
}

// openClip opens the color clip, which plays once its view shows it. The
// background holds still while the clip plays.
func (m *model) openClip() {
	m.clip, m.clipErr = video.OpenData(clipMP4)
	if m.clip != nil {
		m.clip.Fit(video.Contain)
		m.waves.Pause()
	}
}

// closeClip stops the clip and goes back to the background.
func (m *model) closeClip() {
	m.clip.Close()
	m.clip = nil
	m.seek.Value = 0
	m.waves.Play()
}

// page builds the interface from the state, on the main thread, whenever the
// window needs a frame.
func (m *model) page() {
	white := ui.RGB(255, 255, 255)
	ui.Stack().Fill().Children(func() {
		video.View("Waves", m.waves).Fill()
		// Over the clip, which takes the window.
		ui.Column().Absolute().Inset(0).Center().Gap(16).Children(func() {
			if m.clip != nil {
				m.clipView()
				return
			}
			ui.Text("Wavelength").FontSize(44).Bold().Color(white)
			ui.Row().Gap(8).Children(func() {
				label := "Pause"
				if !m.waves.Playing() {
					label = "Play"
				}
				if ui.Button(label).Width(96).Clicked() {
					if m.waves.Playing() {
						m.waves.Pause()
					} else {
						m.waves.Play()
					}
				}
				if ui.Button("Watch the clip").Clicked() {
					m.openClip()
				}
			})
			if m.clipErr != nil {
				ui.Text(m.clipErr.Error()).Color(white)
			}
		})
	})
}

// clipView shows the color clip and its controls.
func (m *model) clipView() {
	p := m.clip
	white := ui.RGB(255, 255, 255)
	ui.Column().Width(480).Gap(8).Pad(12).Background(ui.RGBA(0, 0, 0, 0.78)).Radius(12).Children(func() {
		ui.Stack().Width(456).Height(256).Children(func() {
			video.View("Clip", p).Fill()
			if p.Err() != nil {
				ui.Text(p.Err().Error()).Color(white)
			}
		})
		ui.Row().Gap(8).Items(ui.Center).Children(func() {
			label := "Pause"
			if !p.Playing() {
				label = "Play"
			}
			if ui.Button(label).Width(72).Clicked() {
				if p.Playing() {
					p.Pause()
				} else {
					p.Play()
				}
			}
			duration := float32(p.Duration().Seconds())
			if duration <= 0 {
				duration = 0.001
			}
			if !m.seek.Dragging() {
				m.seek.Value = float32(p.Position().Seconds())
			}
			if ui.Slider(&m.seek).Range(0, duration).Grow(1).Label("Position").Changed() {
				p.Seek(time.Duration(float64(m.seek.Value) * float64(time.Second)))
			}
			ui.Text(clock(p.Position()) + " / " + clock(p.Duration())).Color(white)
			if ui.Button("Close").Clicked() {
				m.closeClip()
			}
		})
	})
}

// clock is a time as minutes and seconds.
func clock(d time.Duration) string {
	sec := int(d.Round(time.Second) / time.Second)
	return fmt.Sprintf("%d:%02d", sec/60, sec%60)
}

func main() {
	m, err := newModel()
	if err != nil {
		log.Fatal(err)
	}
	err = desktop.Run(app.Config{Title: "Video", Width: 640, Height: 400}, ui.PageConfig{View: m.page})
	m.waves.Close()
	if m.clip != nil {
		m.clip.Close()
	}
	if err != nil {
		log.Fatal(err)
	}
}
```

## Owning a copy

If you want to change a component, copy it. `viva list` names the recipes the installer can copy, and `viva add` writes them into your project as ordinary Go files. A copy is a painting recipe: it draws into a `gfx.Canvas` in the rectangle you give it (`BeginButton(canvas, theme, id, bounds)`), so you use it from a `Draw` callback of a page's element or from a whole-window `Paint`, and its look is the code you edit. To change how every `ui.Button` looks without copying anything, give the page `PageConfig.Styles`; to build a control of your own look on the behavior `ui` ships, use `ui.ButtonBase` and the other Bases.

```sh
# install viva once (see "Build and package"); in a project made by viva init, use go tool viva
viva list
viva add --out ./components button card badge
```

| Flag | Meaning |
| --- | --- |
| `--out` | Directory to write into. Default `components`. |
| `--package` | Package name of the generated files. Default `components`. |
| `--force` | Replace files that already exist. |

The copied files are yours to edit. They still import Viva's `gfx` package for the canvas and theme types, so they depend on the Viva module, but nothing registers or updates them centrally. Every component is a recipe the installer can copy, and a recipe that calls into another one, such as `badge` into `button`, is copied together with it so the set compiles on its own. The copies are generated from the same source files the `github.com/vivaui/viva/components` package builds, so they match it. Importing `github.com/vivaui/viva/components` without calling a recipe links nothing from it, so copy a component only when you need to change more than its options allow. Every component page in the catalog has a **Download** link for its source file and its install command.
