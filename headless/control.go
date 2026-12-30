//go:build darwin || windows || linux

package headless

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
)

// Serve runs the line protocol on in and out until "quit" or the end of input.
// Each request is one line; the reply is zero or more data lines followed by
// exactly one final line, "ok ..." or "error ...". Arguments are separated by
// spaces; an argument containing spaces is written in double quotes ("New
// Host"), with \" and \\ as escapes. Coordinates are logical pixels.
//
//	size                       ok 1400x900 scale=2
//	move X Y | down X Y | up X Y | click X Y | dblclick X Y | rightclick X Y
//	scroll X Y DX DY [MODIFIERS]  scroll at X,Y; modifiers are shift+ctrl+alt+cmd
//	drop X Y PATH...           drop files from the system onto the point: ok accepted|refused
//	dragover X Y | dragleave   the hover of such a drag, and its end
//	click "Label"              click the center of the control with that label
//	dblclick "Label"           double-click the center of that control
//	rightclick "Label"         right-click the center of that control (opens its context menu)
//	key SPEC...                tab | shift+tab | enter | esc | backspace | left |
//	                           pageup | f5 | insert | cmd+a | cmd+c | cmd+x | cmd+v | x ...
//	                           ctrl+c and configured alt+x chords go to a focused terminal
//	keydown NAME | keyup NAME  hold and release one key: a named key ("left", "f5"), a
//	                           character, or a modifier (shift ctrl alt cmd, rshift rctrl
//	                           ralt rcmd). Held modifiers apply to every click, scroll and
//	                           key until released. A terminal that asked for key releases
//	                           sees the presses and releases; elsewhere keydown acts as key
//	blur                       the window loses the keyboard: held keys are released
//	access ACTION SEL [VALUE]  make the request a screen reader would of the node SEL names
//	                           (a selector as for click, found even where something covers it):
//	                           press | focus | increment | decrement | set SEL VALUE (a number
//	                           on a slider, the text of a field) | select SEL START END (code
//	                           points). It goes where a platform adapter's request goes, so a
//	                           disabled control or one behind a modal refuses: ok handled|refused
//	type TEXT                  insert the rest of the line into the focused field
//	compose [TEXT]             set the input-method composition of the focused field to the
//	                           rest of the line, as an input method does while a syllable is
//	                           typed; without TEXT the composition ends. type commits text
//	select START END           select a rune range of the focused field
//	resize W H
//	frame                     ok x=.. y=.. w=.. h=.. (the content area on screen)
//	cursor                    ok shape=N, or image=WxH hot=X,Y scale=S while a picture is the pointer
//	windowmove X Y            move the window's content area to a screen point, as a drag
//	                          of the window would, and report its new frame to OnFrameChange
//	minimize on|off           report the window as minimized or restored, as the window
//	                          manager would, and call OnMinimize
//	maximize on|off           report the window as maximized or restored, as the window
//	                          manager would, and call OnMaximize
//	fullscreen on|off         enter/leave a simulated native fullscreen window
//	fullscreen all            enter fullscreen across every monitor monitors defines
//	fullscreenmonitor x y w h full monitor bounds in logical pixels
//	monitors X Y W H [X Y W H ...]
//	                          the simulated displays in device pixels, the first the primary
//	                          at 0 0; the driver's display scale is every display's scale
//	wait MS                    advance the animation clock
//	settle [MS]                apply background work until quiet for MS (default 100)
//	waitfor "text" [MS]        wait up to MS (default 5000) real ms for text on screen;
//	                           that time also passes for the app's timers
//	shot PATH [now]            write a PNG of the interface at rest: transitions in flight
//	                           (a dialog fading in) are played to their end first. With
//	                           now, write the current frame as it is, so wait MS; shot
//	                           PATH now catches an animation MS into it
//	record DIR MS [FPS] [input]
//	                           play MS more of animation and write it to DIR as a PNG
//	                           sequence and manifest.json, sampling FPS frames a second
//	                           (default 60); frames that did not change are written once
//	                           with a longer duration, and ok reports the count. With
//	                           input, a ring where a press landed and a chip naming the
//	                           keys typed are drawn over the frames they follow
//	find "label"               ok id=7 x=.. y=.. w=.. h=.. label=".."
//	                           A label argument of click, dblclick, rightclick and find may also
//	                           be a selector: id:home/save (an identity, in full or from any "/"),
//	                           button:Save (a name restricted to a role), checkbox: (any checkbox).
//	tree [filter]              one line per control, back to front: role, id, label, value, state
//	                           (focused disabled checked covered ...), position; it is what to
//	                           read to learn what the frame can do and what to name in a selector
//	expect CONDITION [within MS]  ok when the condition holds, else error naming what was expected
//	                           and what the frame has; within MS waits up to MS real ms for it.
//	                           Conditions: text T | no-text T | exists SEL | absent SEL | count SEL N |
//	                           state SEL FLAG... | focus SEL|none | editor V|none|contains T |
//	                           layout clean | named (see Session.Expect)
//	hits [filter]              one line per control, then ok
//	texts [filter]             one line per painted text, then ok
//	layout                     one line per suspicious spot (text cut off, spilling out of its
//	                           control, over other text, off the window; focusable controls that
//	                           cross), then ok N problems; it never fails
//	focus                      ok id=.. label=".." (id=0 when nothing is focused)
//	editor                     ok value=".." selection=a,b (no editor: ok none)
//	appearance [light|dark|unknown]  read or set the system appearance the run reports
//	clip [TEXT]                read or replace the private clipboard
//	clipimage [PATH|clear]     read (ok image N bytes | ok none) or replace the private clipboard's image with a PNG file
//	clipfiles [PATH...|clear]  read (ok N paths | ok none) or replace the private clipboard's files, as a file
//	                           manager's copy does: their names are its text too, so a paste asks for files first
//	openedurl                  report the last public OpenURL request
//	openedpath                 report the last OpenPath request
//	revealedpath               report the last RevealPath request
//	elevatedstarts             report the StartElevated requests so far, as quoted command lines (none: ok none)
//	elevatedresult [declined]  make StartElevated answer a refused consent prompt (no argument: a started program)
//	schemehandlers [SCHEME...] declare which custom URL schemes have a registered application (none: clear)
//	openfiles PATH...|cancel   queue the next native open-dialog result
//	opendirectory PATH|cancel  queue the next native directory-dialog result
//	opendirectories PATH...|cancel  queue selected paths for a directory picker
//	savefile PATH|cancel       queue the next native save-dialog result
//	quit
func Serve(session *Session, in io.Reader, out io.Writer) error {
	reader := bufio.NewReader(in)
	for {
		line, err := reader.ReadString('\n')
		line = strings.TrimRight(line, "\r\n")
		if strings.TrimSpace(line) != "" {
			reply, quit := execute(session, line)
			if _, writeErr := io.WriteString(out, reply); writeErr != nil {
				return writeErr
			}
			if quit {
				return nil
			}
		}
		if err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}
	}
}

// execute runs one request and returns the complete reply text.
func execute(session *Session, line string) (reply string, quit bool) {
	command, rest, _ := strings.Cut(strings.TrimSpace(line), " ")
	rest = strings.TrimLeft(rest, " ")
	var data strings.Builder
	finish := func(err error, summary string) (string, bool) {
		if err != nil {
			return data.String() + "error " + strings.ReplaceAll(err.Error(), "\n", " ") + "\n", false
		}
		return data.String() + "ok" + summary + "\n", false
	}
	// "type", "compose" and "clip" take the rest of the line verbatim.
	switch command {
	case "type":
		return finish(session.Type(rest), "")
	case "compose":
		return finish(session.Compose(rest), "")
	case "clip":
		if rest != "" {
			session.driver.SetClipboard(rest)
		}
		return finish(nil, " "+strconv.Quote(session.driver.Clipboard()))
	case "clipimage":
		switch rest {
		case "":
			image := session.driver.ClipboardImage()
			if len(image) == 0 {
				return finish(nil, " none")
			}
			return finish(nil, " image "+strconv.Itoa(len(image))+" bytes")
		case "clear":
			return finish(session.driver.SetClipboardImage(nil), "")
		}
		png, err := os.ReadFile(rest)
		if err != nil {
			return finish(err, "")
		}
		return finish(session.driver.SetClipboardImage(png), "")
	case "openedpath":
		if rest != "" {
			return finish(fmt.Errorf("openedpath takes no arguments"), "")
		}
		target, ok := session.driver.LastOpenedPath()
		if !ok {
			return finish(nil, " none")
		}
		return finish(nil, " "+strconv.Quote(target))
	case "revealedpath":
		if rest != "" {
			return finish(fmt.Errorf("revealedpath takes no arguments"), "")
		}
		target, ok := session.driver.LastRevealedPath()
		if !ok {
			return finish(nil, " none")
		}
		return finish(nil, " "+strconv.Quote(target))
	case "schemehandlers":
		session.driver.SetSchemeHandlers(strings.Fields(rest)...)
		return finish(nil, "")
	case "elevatedstarts":
		if rest != "" {
			return finish(fmt.Errorf("elevatedstarts takes no arguments"), "")
		}
		starts := session.driver.ElevatedStarts()
		if len(starts) == 0 {
			return finish(nil, " none")
		}
		var lines []string
		for _, args := range starts {
			lines = append(lines, strconv.Quote(strings.Join(args, " ")))
		}
		return finish(nil, " "+strings.Join(lines, " "))
	case "elevatedresult":
		switch rest {
		case "":
			session.driver.SetElevatedStartResult(nil)
		case "declined":
			session.driver.SetElevatedStartResult(app.ErrElevationDeclined)
		default:
			return finish(fmt.Errorf("elevatedresult takes declined or nothing"), "")
		}
		return finish(nil, "")
	case "openedurl":
		if rest != "" {
			return finish(fmt.Errorf("openedurl takes no arguments"), "")
		}
		target, ok := session.driver.LastOpenedURL()
		if !ok {
			return finish(nil, " none")
		}
		return finish(nil, " "+strconv.Quote(target))
	}
	arguments, err := splitArguments(rest)
	if err != nil {
		return finish(err, "")
	}
	numbers := func(count int) ([]float32, error) {
		if len(arguments) < count {
			return nil, fmt.Errorf("%s needs %d numbers", command, count)
		}
		values := make([]float32, count)
		for index := range values {
			value, err := strconv.ParseFloat(arguments[index], 32)
			if err != nil {
				return nil, fmt.Errorf("%s: %q is not a number", command, arguments[index])
			}
			values[index] = float32(value)
		}
		return values, nil
	}

	switch command {
	case "quit", "exit":
		return "ok bye\n", true
	case "size":
		snapshot := session.Snapshot()
		return finish(nil, fmt.Sprintf(" %dx%d scale=%g", snapshot.Width, snapshot.Height, session.options.Scale))
	case "appearance":
		if len(arguments) > 0 {
			var appearance app.Appearance
			switch arguments[0] {
			case "light":
				appearance = app.AppearanceLight
			case "dark":
				appearance = app.AppearanceDark
			case "unknown":
			default:
				return finish(fmt.Errorf("appearance is light, dark or unknown"), "")
			}
			session.SetSystemAppearance(appearance)
		}
		return finish(nil, " "+app.SystemAppearance().String())
	case "openfiles":
		if len(arguments) == 0 {
			return finish(fmt.Errorf("openfiles needs paths or cancel"), "")
		}
		if len(arguments) == 1 && arguments[0] == "cancel" {
			return finish(session.driver.QueueOpenFiles(nil, app.ErrCanceled), "")
		}
		return finish(session.driver.QueueOpenFiles(arguments, nil), "")
	case "opendirectory":
		if len(arguments) != 1 {
			return finish(fmt.Errorf("opendirectory needs one path or cancel"), "")
		}
		if arguments[0] == "cancel" {
			return finish(session.driver.QueueOpenDirectory("", app.ErrCanceled), "")
		}
		return finish(session.driver.QueueOpenDirectory(arguments[0], nil), "")
	case "opendirectories":
		if len(arguments) == 0 {
			return finish(fmt.Errorf("opendirectories needs paths or cancel"), "")
		}
		if len(arguments) == 1 && arguments[0] == "cancel" {
			return finish(session.driver.QueueOpenDirectories(nil, app.ErrCanceled), "")
		}
		return finish(session.driver.QueueOpenDirectories(arguments, nil), "")
	case "savefile":
		if len(arguments) != 1 {
			return finish(fmt.Errorf("savefile needs one path or cancel"), "")
		}
		if arguments[0] == "cancel" {
			return finish(session.driver.QueueSaveFile("", app.ErrCanceled), "")
		}
		return finish(session.driver.QueueSaveFile(arguments[0], nil), "")
	case "clipfiles":
		switch {
		case len(arguments) == 1 && arguments[0] == "clear":
			session.driver.SetClipboardFiles(nil)
			return finish(nil, "")
		case len(arguments) == 0:
			paths, err := app.ClipboardFiles()
			if errors.Is(err, app.ErrNoFiles) {
				return finish(nil, " none")
			}
			if err != nil {
				return finish(err, "")
			}
			return finish(nil, " "+strconv.Itoa(len(paths))+" paths")
		}
		session.driver.SetClipboardFiles(arguments)
		return finish(nil, "")
	case "move", "down", "up", "click", "dblclick", "rightclick":
		if command == "rightclick" && len(arguments) == 1 {
			return finish(session.RightClickLabel(arguments[0]), "")
		}
		if command == "click" && len(arguments) == 1 {
			return finish(session.ClickLabel(arguments[0]), "")
		}
		if command == "dblclick" && len(arguments) == 1 {
			return finish(session.DoubleClickLabel(arguments[0]), "")
		}
		point, err := numbers(2)
		if err != nil {
			return finish(err, "")
		}
		switch command {
		case "move":
			err = session.Move(point[0], point[1])
		case "down":
			err = session.Press(point[0], point[1])
		case "up":
			err = session.Release(point[0], point[1])
		case "click":
			err = session.Click(point[0], point[1])
		case "dblclick":
			err = session.DoubleClick(point[0], point[1])
		case "rightclick":
			err = session.RightClick(point[0], point[1])
		}
		return finish(err, "")
	case "drop", "dragover", "dragleave":
		event := gfx.FileDropEvent{Phase: gfx.FileDropLeave}
		if command != "dragleave" {
			if len(arguments) < 2 || command == "drop" && len(arguments) < 3 {
				return finish(fmt.Errorf("%s needs X Y%s", command, map[bool]string{true: " and at least one path"}[command == "drop"]), "")
			}
			values, err := numbers(2)
			if err != nil {
				return finish(err, "")
			}
			event = gfx.FileDropEvent{Phase: gfx.FileDropOver, X: values[0], Y: values[1]}
			if command == "drop" {
				event.Phase, event.Paths = gfx.FileDropDrop, arguments[2:]
			}
		}
		accepted, err := session.Drop(event)
		answer := " refused"
		if accepted {
			answer = " accepted"
		}
		return finish(err, answer)
	case "scroll":
		if len(arguments) != 4 && len(arguments) != 5 {
			return finish(fmt.Errorf("scroll needs X Y DX DY and optional modifiers"), "")
		}
		values, err := numbers(4)
		if err != nil {
			return finish(err, "")
		}
		var modifiers gfx.Modifiers
		if len(arguments) == 5 {
			modifiers, err = parseModifiers(arguments[4])
			if err != nil {
				return finish(err, "")
			}
		}
		return finish(session.Scroll(gfx.ScrollEvent{
			Modifiers: modifiers, X: values[0], Y: values[1],
			DeltaX: values[2], DeltaY: values[3], Precise: true,
		}), "")
	case "key":
		if len(arguments) == 0 {
			return finish(fmt.Errorf("key needs at least one key"), "")
		}
		for _, spec := range arguments {
			if err := session.Keys(spec); err != nil {
				return finish(err, "")
			}
		}
		return finish(nil, "")
	case "keydown", "keyup":
		if len(arguments) != 1 {
			return finish(fmt.Errorf("%s needs one key", command), "")
		}
		if command == "keydown" {
			return finish(session.KeyDown(arguments[0]), "")
		}
		return finish(session.KeyUp(arguments[0]), "")
	case "blur":
		return finish(session.LoseFocus(), "")
	case "access":
		handled, err := accessCommand(session, arguments)
		if err != nil {
			return finish(err, "")
		}
		if handled {
			return finish(nil, " handled")
		}
		return finish(nil, " refused")
	case "select":
		span, err := numbers(2)
		if err != nil {
			return finish(err, "")
		}
		return finish(session.driver.SelectText(int(span[0]), int(span[1])), "")
	case "resize":
		size, err := numbers(2)
		if err != nil {
			return finish(err, "")
		}
		return finish(session.Resize(int(size[0]), int(size[1])), "")
	case "frame":
		frame := session.driver.Frame()
		return finish(nil, fmt.Sprintf(" x=%g y=%g w=%g h=%g", frame.X, frame.Y, frame.Width, frame.Height))
	case "cursor":
		snapshot := session.driver.Snapshot()
		if snapshot.CursorImage == nil {
			return finish(nil, fmt.Sprintf(" shape=%d", snapshot.Cursor))
		}
		width, height := snapshot.CursorImage.Size()
		hotX, hotY := snapshot.CursorImage.Hotspot()
		return finish(nil, fmt.Sprintf(" image=%dx%d hot=%d,%d scale=%g", width, height, hotX, hotY, snapshot.CursorImage.Scale()))
	case "windowmove":
		point, err := numbers(2)
		if err != nil {
			return finish(err, "")
		}
		return finish(session.driver.MoveWindow(float32(point[0]), float32(point[1])), "")
	case "minimize":
		switch rest {
		case "on":
			return finish(session.driver.SetMinimized(true), "")
		case "off":
			return finish(session.driver.SetMinimized(false), "")
		default:
			return finish(fmt.Errorf("minimize takes on or off"), "")
		}
	case "maximize":
		switch rest {
		case "on":
			return finish(session.driver.SetMaximized(true), "")
		case "off":
			return finish(session.driver.SetMaximized(false), "")
		default:
			return finish(fmt.Errorf("maximize takes on or off"), "")
		}
	case "fullscreen":
		switch rest {
		case "on":
			return finish(session.driver.SetFullscreen(true), "")
		case "off":
			return finish(session.driver.SetFullscreen(false), "")
		case "all":
			return finish(session.driver.SetFullscreenAllMonitors(true), "")
		default:
			return finish(fmt.Errorf("fullscreen takes on, off or all"), "")
		}
	case "monitors":
		if len(arguments) == 0 || len(arguments)%4 != 0 {
			return finish(fmt.Errorf("monitors takes X Y W H for each display"), "")
		}
		values, err := numbers(len(arguments))
		if err != nil {
			return finish(err, "")
		}
		scale := session.options.Scale
		monitors := make([]app.Monitor, 0, len(values)/4)
		for index := 0; index < len(values); index += 4 {
			monitors = append(monitors, app.Monitor{
				ID: fmt.Sprintf("headless:%d", index/4+1),
				X:  int(values[index]), Y: int(values[index+1]), Width: int(values[index+2]), Height: int(values[index+3]),
				Scale: float32(scale), Primary: index == 0,
			})
		}
		return finish(session.driver.SetMonitors(monitors), "")
	case "fullscreenmonitor":
		bounds, err := numbers(4)
		if err != nil {
			return finish(err, "")
		}
		return finish(session.driver.SetFullscreenMonitor(gfx.Rect{
			X: float32(bounds[0]), Y: float32(bounds[1]), Width: float32(bounds[2]), Height: float32(bounds[3]),
		}), "")
	case "wait":
		milliseconds, err := numbers(1)
		if err != nil {
			return finish(err, "")
		}
		return finish(session.Wait(time.Duration(milliseconds[0])*time.Millisecond), "")
	case "settle":
		quiet := 100 * time.Millisecond
		if len(arguments) > 0 {
			milliseconds, err := numbers(1)
			if err != nil {
				return finish(err, "")
			}
			quiet = time.Duration(milliseconds[0]) * time.Millisecond
		}
		return finish(session.Settle(quiet, 10*time.Second), "")
	case "waitfor":
		if len(arguments) == 0 {
			return finish(fmt.Errorf("waitfor needs the text to wait for"), "")
		}
		timeout := 5 * time.Second
		if len(arguments) > 1 {
			milliseconds, err := strconv.Atoi(arguments[1])
			if err != nil {
				return finish(fmt.Errorf("waitfor: %q is not a number", arguments[1]), "")
			}
			timeout = time.Duration(milliseconds) * time.Millisecond
		}
		err := session.WaitFor(func(snapshot app.Snapshot) bool { return snapshotHasText(snapshot, arguments[0]) }, timeout)
		if err != nil {
			err = fmt.Errorf("%q did not appear within %v; screen has %q", arguments[0], timeout, summarizeTexts(session.Snapshot()))
		}
		return finish(err, "")
	case "shot":
		if len(arguments) < 1 || len(arguments) > 2 || len(arguments) == 2 && arguments[1] != "now" {
			return finish(fmt.Errorf("shot needs a path, and now to skip the rest"), "")
		}
		if len(arguments) == 1 {
			if err := session.Rest(); err != nil {
				return finish(err, "")
			}
		}
		err := session.Screenshot(arguments[0])
		return finish(err, " "+arguments[0])
	case "record":
		if len(arguments) < 2 || len(arguments) > 4 {
			return finish(fmt.Errorf("record needs a directory and a duration in ms, and optionally fps and input"), "")
		}
		milliseconds, err := strconv.ParseFloat(arguments[1], 64)
		if err != nil {
			return finish(fmt.Errorf("record: %q is not a number", arguments[1]), "")
		}
		options := RecordOptions{Duration: time.Duration(milliseconds * float64(time.Millisecond))}
		for _, argument := range arguments[2:] {
			if argument == "input" {
				options.ShowInput = true
				continue
			}
			fps, err := strconv.Atoi(argument)
			if err != nil {
				return finish(fmt.Errorf("record: %q is neither fps nor input", argument), "")
			}
			options.FPS = fps
		}
		frames, err := session.Record(arguments[0], options)
		if frames == 1 {
			return finish(err, " 1 frame")
		}
		return finish(err, fmt.Sprintf(" %d frames", frames))
	case "find":
		if len(arguments) != 1 {
			return finish(fmt.Errorf("find needs one label"), "")
		}
		hit, err := session.Locate(arguments[0])
		if err != nil {
			return finish(err, "")
		}
		return finish(nil, " "+describeHit(session.canvas.Tree(), hit))
	case "tree":
		for _, line := range session.Tree(strings.Join(arguments, " ")) {
			data.WriteString(line + "\n")
		}
		return finish(nil, "")
	case "expect":
		return finish(session.Expect(arguments...), "")
	case "hits":
		filter := strings.ToLower(strings.Join(arguments, " "))
		for _, hit := range session.canvas.Hits() {
			if hit.Block || hit.MovesWindow || filter != "" && !strings.Contains(strings.ToLower(hit.Label), filter) {
				continue
			}
			data.WriteString(describeHit(session.canvas.Tree(), hit) + "\n")
		}
		return finish(nil, "")
	case "texts":
		filter := strings.ToLower(strings.Join(arguments, " "))
		for _, painted := range session.canvas.Texts() {
			if filter != "" && !strings.Contains(strings.ToLower(painted.Value), filter) {
				continue
			}
			fmt.Fprintf(&data, "x=%g y=%g w=%g h=%g size=%g %q\n", painted.Bounds.X, painted.Bounds.Y, painted.Bounds.Width, painted.Bounds.Height, painted.Style.Size, painted.Value)
		}
		return finish(nil, "")
	case "layout":
		problems := CheckLayout(session.Snapshot())
		for _, problem := range problems {
			fmt.Fprintf(&data, "%s x=%g y=%g w=%g h=%g %q %s\n", problem.Kind,
				problem.Bounds.X, problem.Bounds.Y, problem.Bounds.Width, problem.Bounds.Height, problem.Text, problem.Detail)
		}
		return finish(nil, fmt.Sprintf(" %d problems", len(problems)))
	case "focus":
		snapshot := session.Snapshot()
		label := ""
		for _, hit := range snapshot.Hits {
			if hit.ID == snapshot.Focused && !snapshot.Focused.IsZero() {
				label = hit.Label
			}
		}
		return finish(nil, fmt.Sprintf(" id=%s label=%q", snapshot.Tree.Text(snapshot.Focused), label))
	case "editor":
		editor := session.Snapshot().Editor
		if editor == nil {
			return finish(nil, " none")
		}
		value := editor.Value
		if editor.Secure {
			value = strings.Repeat("•", utf8.RuneCountInString(value))
		}
		return finish(nil, fmt.Sprintf(" value=%q selection=%d,%d secure=%t", value, editor.Selection[0], editor.Selection[1], editor.Secure))
	}
	return finish(fmt.Errorf("unknown command %q", command), "")
}

func describeHit(tree *gfx.Tree, hit gfx.Hit) string {
	return fmt.Sprintf("id=%s x=%g y=%g w=%g h=%g label=%q", tree.Text(hit.ID), hit.Bounds.X, hit.Bounds.Y, hit.Bounds.Width, hit.Bounds.Height, hit.Label)
}

func snapshotHasText(snapshot app.Snapshot, substring string) bool {
	for _, painted := range snapshot.Texts {
		if strings.Contains(painted.Value, substring) {
			return true
		}
	}
	return false
}

// summarizeTexts lists the first painted texts, so a failed wait says what was
// on screen instead.
func summarizeTexts(snapshot app.Snapshot) string {
	var values []string
	for _, painted := range snapshot.Texts {
		if painted.Value != "" {
			values = append(values, painted.Value)
		}
		if len(values) == 12 {
			break
		}
	}
	return strings.Join(values, " | ")
}

// accessCommand runs "access ACTION SELECTOR [VALUE...]": the request a screen reader makes of
// the node the selector names (see Session.LocateNode). set takes a number on a slider and text
// on a text field or combobox, as the platforms' value patterns do.
func accessCommand(session *Session, arguments []string) (bool, error) {
	if len(arguments) < 2 {
		return false, fmt.Errorf("access needs an action (press focus increment decrement set select) and a selector")
	}
	action, selector, values := arguments[0], arguments[1], arguments[2:]
	request := app.AccessRequest{}
	switch action {
	case "press", "focus", "increment", "decrement":
		if len(values) != 0 {
			return false, fmt.Errorf("access %s takes one selector", action)
		}
		switch action {
		case "press":
			request.Action = app.AccessPress
		case "focus":
			request.Action = app.AccessFocus
		case "increment":
			request.Action = app.AccessIncrement
		default:
			request.Action = app.AccessDecrement
		}
	case "set":
		if len(values) != 1 {
			return false, fmt.Errorf("access set needs a selector and one value")
		}
	case "select":
		if len(values) != 2 {
			return false, fmt.Errorf("access select needs a selector, START and END")
		}
		start, startErr := strconv.ParseInt(values[0], 10, 32)
		end, endErr := strconv.ParseInt(values[1], 10, 32)
		if startErr != nil || endErr != nil {
			return false, fmt.Errorf("access select: START and END are whole numbers")
		}
		request.Action, request.Start, request.End = app.AccessSetSelection, int32(start), int32(end)
	default:
		return false, fmt.Errorf("access: unknown action %q (press focus increment decrement set select)", action)
	}
	hit, err := session.LocateNode(selector)
	if err != nil {
		return false, err
	}
	request.Node = hit.ID
	if action == "set" {
		if hit.Role == gfx.RoleSlider {
			number, err := strconv.ParseFloat(values[0], 64)
			if err != nil {
				return false, fmt.Errorf("access set: a slider takes a number, not %q", values[0])
			}
			request.Action, request.Number = app.AccessSetNumber, number
		} else {
			request.Action, request.Text = app.AccessSetText, values[0]
		}
	}
	return session.PerformAccess(request)
}

// splitArguments splits a request tail on spaces, honoring double quotes.
func splitArguments(text string) ([]string, error) {
	var arguments []string
	var current strings.Builder
	inQuotes, started := false, false
	runes := []rune(text)
	for index := 0; index < len(runes); index++ {
		r := runes[index]
		switch {
		case inQuotes && r == '\\' && index+1 < len(runes):
			index++
			current.WriteRune(runes[index])
		case r == '"':
			inQuotes, started = !inQuotes, true
		case r == ' ' && !inQuotes:
			if started {
				arguments = append(arguments, current.String())
				current.Reset()
				started = false
			}
		default:
			current.WriteRune(r)
			started = true
		}
	}
	if inQuotes {
		return nil, fmt.Errorf("unterminated quote in %q", text)
	}
	if started {
		arguments = append(arguments, current.String())
	}
	return arguments, nil
}

// Run is the app.UseRunner implementation behind headless/auto: it opens a
// Session for config and serves the line protocol on standard input and
// output instead of opening a window. VIVA_HEADLESS_SCALE sets the screenshot
// scale (default 2).
func Run(config app.Config, canvas *gfx.Canvas) error {
	options := Options{}
	if value := os.Getenv("VIVA_HEADLESS_SCALE"); value != "" {
		scale, err := strconv.ParseFloat(value, 64)
		if err != nil {
			return fmt.Errorf("headless: VIVA_HEADLESS_SCALE=%q is not a number", value)
		}
		options.Scale = scale
	}
	session, err := Open(config, canvas, options)
	if err != nil {
		return err
	}
	defer session.Close()
	snapshot := session.Snapshot()
	fmt.Fprintf(os.Stdout, "ok ready %dx%d scale=%g\n", snapshot.Width, snapshot.Height, session.options.Scale)
	return Serve(session, os.Stdin, os.Stdout)
}
