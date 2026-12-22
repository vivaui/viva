//go:build darwin || windows || linux

package app

import (
	"errors"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/vivaui/viva/gfx"
)

// pressDriver is a driver whose window runs pressed, when it has one, from the
// handler of each press and of each move while the button is held: where an
// application starts a drag out of the window.
type pressDriver struct {
	*Driver
	pressed func(gfx.PointerEvent)
}

func newPressDriver(t *testing.T) *pressDriver {
	t.Helper()
	d := &pressDriver{}
	driver, err := NewDriver(Config{Title: "drag", Width: 100, Height: 100, Paint: func(*gfx.Canvas, gfx.Size) {},
		OnPointer: func(event gfx.PointerEvent) gfx.EventResult {
			if d.pressed != nil {
				d.pressed(event)
			}
			return gfx.EventResult{Handled: true}
		}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { driver.Close() })
	d.Driver = driver
	return d
}

// inPress runs start from the handler of one press, and fails the test when
// the press does not reach it.
func (d *pressDriver) inPress(t *testing.T, start func()) {
	t.Helper()
	ran := false
	d.pressed = func(event gfx.PointerEvent) {
		if event.Kind == gfx.PointerDown {
			ran = true
			start()
		}
	}
	defer func() { d.pressed = nil }()
	if err := d.Press(10, 10, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	if err := d.Release(10, 10, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	if !ran {
		t.Fatal("the press did not reach the window's handler")
	}
}

func TestStartFileDragOfADriverRun(t *testing.T) {
	driver := newPressDriver(t)
	drag := func(paths []string, allowed FileDragEffect) error {
		var err error
		driver.inPress(t, func() { err = StartFileDrag(paths, allowed) })
		return err
	}
	want := []string{filepath.Join(t.TempDir(), "report.pdf"), filepath.Join(t.TempDir(), "文件夹")}
	if err := drag(want, FileDragCopy|FileDragMove); err != nil {
		t.Fatal(err)
	}
	// A folder window that may copy takes the copy, as DropEffect prefers, and
	// the driver's target does the same.
	got, taken := driver.DraggedFiles()
	if !slices.Equal(got, want) || taken != FileDragCopy {
		t.Fatalf("the driver's drag = %q taking %d, want %q taking a copy", got, taken, want)
	}
	want[0] = "changed"
	if again, _ := driver.DraggedFiles(); again[0] != got[0] {
		t.Fatal("a caller changed the driver's drag through the slice it was given")
	}

	// An application that offers no copy is taken at its word.
	if err := drag(got, FileDragMove|FileDragLink); err != nil {
		t.Fatal(err)
	}
	if _, taken := driver.DraggedFiles(); taken != FileDragLink {
		t.Fatalf("a drag offering a link and a move took %d", taken)
	}
	if err := drag(got, FileDragMove); err != nil {
		t.Fatal(err)
	}
	if _, taken := driver.DraggedFiles(); taken != FileDragMove {
		t.Fatalf("a drag offering only a move took %d", taken)
	}
}

func TestStartFileDragRefusesWhatItCannotDrag(t *testing.T) {
	driver := newPressDriver(t)
	// Each refusal is made from a press, so it is the arguments that are refused.
	StartFileDrag := func(paths []string, allowed FileDragEffect) error {
		var err error
		driver.inPress(t, func() { err = StartFileDrag(paths, allowed) })
		return err
	}
	if err := StartFileDrag(nil, FileDragCopy); err == nil {
		t.Fatal("a drag of no files was accepted")
	}
	if err := StartFileDrag([]string{"relative.txt"}, FileDragCopy); err == nil {
		t.Fatal("a relative path was accepted")
	}
	// A drag that offers no effect cannot end anywhere.
	if err := StartFileDrag([]string{filepath.Join(t.TempDir(), "one.txt")}, FileDragNone); err == nil {
		t.Fatal("a drag offering no effect was accepted")
	}
	if err := StartFileDrag([]string{filepath.Join(t.TempDir(), "one.txt")}, FileDragEffect(8)); err == nil {
		t.Fatal("a drag offering an effect this platform does not name was accepted")
	}
	dir := t.TempDir()
	paths := make([]string, MaxDragFiles+1)
	for index := range paths {
		paths[index] = filepath.Join(dir, "f")
	}
	if err := StartFileDrag(paths, FileDragCopy); err == nil {
		t.Fatal("a drag of more files than it takes was accepted")
	}
}

func promiseFixture(t *testing.T) (files []FilePromise, contents map[string]string) {
	t.Helper()
	contents = map[string]string{"notes.txt": "hello", "inner/second.txt": "second"}
	file := func(name, value string) FilePromise {
		return FilePromise{Name: name, Size: int64(len(value)), Open: func() (io.ReadCloser, error) {
			return io.NopCloser(strings.NewReader(value)), nil
		}}
	}
	directory := FilePromise{Name: "docs", Directory: true, List: func() ([]FilePromise, error) {
		return []FilePromise{
			file("inner/second.txt", contents["inner/second.txt"]),
			file("guide.md", "guide"),
		}, nil
	}}
	return []FilePromise{file("notes.txt", contents["notes.txt"]), directory}, contents
}

func TestStartFilePromiseDragOfADriverRun(t *testing.T) {
	driver := newPressDriver(t)
	files, _ := promiseFixture(t)
	var err error
	driver.inPress(t, func() { err = StartFilePromiseDrag(files) })
	if err != nil {
		t.Fatal(err)
	}
	recorded := driver.DraggedPromises()
	if len(recorded) != len(files) || recorded[0].Name != files[0].Name || recorded[1].Name != files[1].Name {
		t.Fatalf("the driver recorded %+v, want %+v", recorded, files)
	}
	// The content is still the application's: the driver's target asks through
	// the same callbacks a real one would.
	reader, err := recorded[0].Open()
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(reader)
	reader.Close()
	if err != nil || string(body) != "hello" {
		t.Fatalf("the promised file read %q, %v", body, err)
	}
	children, err := recorded[1].List()
	if err != nil || len(children) != 2 {
		t.Fatalf("the promised folder listed %d children, %v", len(children), err)
	}
}

func TestStartFilePromiseDragRefusesWhatItCannotPromise(t *testing.T) {
	driver := newPressDriver(t)
	StartFilePromiseDrag := func(files []FilePromise) error {
		var err error
		driver.inPress(t, func() { err = StartFilePromiseDrag(files) })
		return err
	}
	open := func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader("")), nil }
	list := func() ([]FilePromise, error) { return nil, nil }
	for name, files := range map[string][]FilePromise{
		"no files":               nil,
		"no name":                {{Open: open}},
		"dot":                    {{Name: ".", Open: open}},
		"component":              {{Name: "a/b", Open: open}},
		"backslash":              {{Name: `a\b`, Open: open}},
		"no content":             {{Name: "a"}},
		"directory without list": {{Name: "d", Directory: true}},
		"directory with content": {{Name: "d", Directory: true, Open: open, List: list}},
		"file with list":         {{Name: "a", Open: open, List: list}},
		"size below -1":          {{Name: "a", Size: -2, Open: open}},
		"duplicate names":        {{Name: "a", Open: open}, {Name: "a", Open: open}},
	} {
		if err := StartFilePromiseDrag(files); err == nil {
			t.Fatalf("%s was accepted as a drag", name)
		}
	}
}

// A drag out of the window starts from the press that drags, as every platform
// requires: a call from a paint, an effect or a hover reaches no press there, and
// the driver refuses it rather than pass a test the real window would fail.
func TestADragStartsOnlyFromThePressThatDrags(t *testing.T) {
	driver := newPressDriver(t)
	paths := []string{filepath.Join(t.TempDir(), "report.pdf")}
	files, _ := promiseFixture(t)
	if err := StartFileDrag(paths, FileDragCopy); !errors.Is(err, errDragNotFromPress) {
		t.Fatalf("a drag started outside any handler: %v", err)
	}
	if err := StartFilePromiseDrag(files); !errors.Is(err, errDragNotFromPress) {
		t.Fatalf("a promised drag started outside any handler: %v", err)
	}

	results := map[gfx.PointerEventKind]error{}
	driver.pressed = func(event gfx.PointerEvent) {
		if _, seen := results[event.Kind]; !seen {
			results[event.Kind] = StartFileDrag(paths, FileDragCopy)
		}
	}
	// A move with no button held is a hover, which drags nothing.
	if err := driver.Move(20, 20); err != nil {
		t.Fatal(err)
	}
	if err := results[gfx.PointerMove]; !errors.Is(err, errDragNotFromPress) {
		t.Fatalf("a hover started a drag: %v", err)
	}
	// Press moves to its point first, which is a hover too.
	if err := driver.Press(20, 20, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	delete(results, gfx.PointerMove)
	if err := driver.Move(30, 30); err != nil {
		t.Fatal(err)
	}
	if err := driver.Move(40, 40); err != nil {
		t.Fatal(err)
	}
	if err := driver.Release(40, 40, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	driver.pressed = nil
	if err := results[gfx.PointerDown]; err != nil {
		t.Fatalf("the press could not start a drag: %v", err)
	}
	if err := results[gfx.PointerMove]; err != nil {
		t.Fatalf("a move with the button held could not start a drag: %v", err)
	}
	if err := results[gfx.PointerUp]; !errors.Is(err, errDragNotFromPress) {
		t.Fatalf("the release started a drag: %v", err)
	}
}
