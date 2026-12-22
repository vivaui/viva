//go:build darwin || linux || windows

package capi_test

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/capi"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

// library is a loaded client shared library. Loading is the host's business:
// package capi never dlopens anything, and these tests are the only loader.
type library struct {
	entry  uintptr
	symbol func(name string) (uintptr, error)
	close  func()
}

var (
	openLibrary      func(path string) (library, error)
	callPlugin       func(fn, instance uintptr, a, b uint64) int32
	callPlugin64     func(fn, instance uintptr, a, b uint64) uint64
	callPluginString func(fn, instance uintptr, text string, a uint64) int32

	clientPath             string
	interactClientPath     string
	identityClientPath     string
	invalidationClientPath string
	overlayClientPath      string
	actionsClientPath      string
	canvasClientPath       string
	formsClientPath        string
	scrollClientPath       string
	listClientPath         string
	animationClientPath    string
	layoutClientPath       string
	clientLib              library
	clientSyms             = map[string]uintptr{}
)

// buildClient compiles testdata/viva_client.c into a shared library. The same
// binary is handed to both backends.
func compileClient(root, dir, source, name string) (string, error) {
	cc := os.Getenv("CC")
	if cc == "" {
		if runtime.GOOS == "windows" {
			cc = "gcc"
		} else {
			cc = "cc"
		}
	}
	args := []string{"-O2", "-Wall", "-Wextra", "-Werror", "-std=c11", "-I", root}
	switch runtime.GOOS {
	case "darwin":
		args = append(args, "-dynamiclib")
	case "windows":
		args = append(args, "-shared")
	default:
		args = append(args, "-shared", "-fPIC")
	}
	path := filepath.Join(dir, name)
	args = append(args, filepath.Join(root, "testdata", source), "-o", path)
	if out, err := exec.Command(cc, args...).CombinedOutput(); err != nil {
		return "", fmt.Errorf("build client %s: %v\n%s", source, err, out)
	}
	return path, nil
}

func buildClient() (path, dir string, err error) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" && runtime.GOOS != "windows" {
		return "", "", fmt.Errorf("no shared library form implemented for %s", runtime.GOOS)
	}
	root, err := filepath.Abs(".")
	if err != nil {
		return "", "", err
	}
	dir, err = os.MkdirTemp("", "viva-capi-client-")
	if err != nil {
		return "", "", err
	}
	name, interactName, identityName, invalidationName, overlayName, actionsName, canvasName := "libviva_client.so", "libviva_interact.so", "libviva_identity.so", "libviva_invalidation.so", "libviva_overlay.so", "libviva_actions.so", "libviva_canvas.so"
	scrollName, listName := "libviva_scroll.so", "libviva_list.so"
	layoutName := "libviva_layout.so"
	switch runtime.GOOS {
	case "darwin":
		name, interactName, identityName, invalidationName, overlayName, actionsName, canvasName = "libviva_client.dylib", "libviva_interact.dylib", "libviva_identity.dylib", "libviva_invalidation.dylib", "libviva_overlay.dylib", "libviva_actions.dylib", "libviva_canvas.dylib"
		scrollName, listName = "libviva_scroll.dylib", "libviva_list.dylib"
		layoutName = "libviva_layout.dylib"
	case "windows":
		name, interactName, identityName, invalidationName, overlayName, actionsName, canvasName = "libviva_client.dll", "libviva_interact.dll", "libviva_identity.dll", "libviva_invalidation.dll", "libviva_overlay.dll", "libviva_actions.dll", "libviva_canvas.dll"
		scrollName, listName = "libviva_scroll.dll", "libviva_list.dll"
		layoutName = "libviva_layout.dll"
	}
	animationName := "libviva_animation.so"
	switch runtime.GOOS {
	case "darwin":
		animationName = "libviva_animation.dylib"
	case "windows":
		animationName = "libviva_animation.dll"
	}
	path, err = compileClient(root, dir, "viva_client.c", name)
	if err != nil {
		os.RemoveAll(dir)
		return "", "", err
	}
	interactClientPath, err = compileClient(root, dir, "viva_interact_client.c", interactName)
	if err != nil {
		os.RemoveAll(dir)
		return "", "", err
	}
	identityClientPath, err = compileClient(root, dir, "viva_identity_client.c", identityName)
	if err != nil {
		os.RemoveAll(dir)
		return "", "", err
	}
	scrollClientPath, err = compileClient(root, dir, "viva_scroll_client.c", scrollName)
	if err != nil {
		os.RemoveAll(dir)
		return "", "", err
	}
	invalidationClientPath, err = compileClient(root, dir, "viva_invalidation_client.c", invalidationName)
	if err != nil {
		os.RemoveAll(dir)
		return "", "", err
	}
	overlayClientPath, err = compileClient(root, dir, "viva_overlay_client.c", overlayName)
	if err != nil {
		os.RemoveAll(dir)
		return "", "", err
	}
	actionsClientPath, err = compileClient(root, dir, "viva_actions_client.c", actionsName)
	if err != nil {
		os.RemoveAll(dir)
		return "", "", err
	}
	canvasClientPath, err = compileClient(root, dir, "viva_canvas_client.c", canvasName)
	if err != nil {
		os.RemoveAll(dir)
		return "", "", err
	}
	formsName := "libviva_forms.so"
	switch runtime.GOOS {
	case "darwin":
		formsName = "libviva_forms.dylib"
	case "windows":
		formsName = "libviva_forms.dll"
	}
	formsClientPath, err = compileClient(root, dir, "viva_forms_client.c", formsName)
	if err != nil {
		os.RemoveAll(dir)
		return "", "", err
	}
	listClientPath, err = compileClient(root, dir, "viva_list_client.c", listName)
	if err != nil {
		os.RemoveAll(dir)
		return "", "", err
	}
	animationClientPath, err = compileClient(root, dir, "viva_animation_client.c", animationName)
	if err != nil {
		os.RemoveAll(dir)
		return "", "", err
	}
	layoutClientPath, err = compileClient(root, dir, "viva_layout_client.c", layoutName)
	if err != nil {
		os.RemoveAll(dir)
		return "", "", err
	}
	return path, dir, nil
}

func sha256File(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

func TestMain(m *testing.M) {
	os.Exit(runTests(m))
}

func runTests(m *testing.M) int {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" && runtime.GOOS != "windows" {
		fmt.Fprintf(os.Stderr, "capi: no C client build for %s; nothing to run\n", runtime.GOOS)
		return 0
	}
	dir := ""
	clientPath = os.Getenv("VIVA_CAPI_CLIENT_LIB")
	if clientPath == "" {
		path, buildDir, err := buildClient()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		clientPath, dir = path, buildDir
	}
	defer os.RemoveAll(dir)
	interactDir := ""
	if interactClientPath == "" {
		if fromEnv := os.Getenv("VIVA_CAPI_INTERACT_LIB"); fromEnv != "" {
			interactClientPath = fromEnv
		} else {
			root, err := filepath.Abs(".")
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
			interactDir, err = os.MkdirTemp("", "viva-capi-interact-")
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
			defer os.RemoveAll(interactDir)
			name := "libviva_interact.dylib"
			if runtime.GOOS != "darwin" {
				name = "libviva_interact.so"
			}
			interactClientPath, err = compileClient(root, interactDir, "viva_interact_client.c", name)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
		}
	}
	identityDir := ""
	if identityClientPath == "" {
		if fromEnv := os.Getenv("VIVA_CAPI_IDENTITY_LIB"); fromEnv != "" {
			identityClientPath = fromEnv
		} else {
			root, err := filepath.Abs(".")
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
			identityDir, err = os.MkdirTemp("", "viva-capi-identity-")
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
			defer os.RemoveAll(identityDir)
			name := "libviva_identity.so"
			switch runtime.GOOS {
			case "darwin":
				name = "libviva_identity.dylib"
			case "windows":
				name = "libviva_identity.dll"
			}
			identityClientPath, err = compileClient(root, identityDir, "viva_identity_client.c", name)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
		}
	}
	invalidationDir := ""
	if invalidationClientPath == "" {
		if fromEnv := os.Getenv("VIVA_CAPI_INVALIDATION_LIB"); fromEnv != "" {
			invalidationClientPath = fromEnv
		} else {
			root, err := filepath.Abs(".")
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
			invalidationDir, err = os.MkdirTemp("", "viva-capi-invalidation-")
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
			defer os.RemoveAll(invalidationDir)
			name := "libviva_invalidation.so"
			switch runtime.GOOS {
			case "darwin":
				name = "libviva_invalidation.dylib"
			case "windows":
				name = "libviva_invalidation.dll"
			}
			invalidationClientPath, err = compileClient(root, invalidationDir, "viva_invalidation_client.c", name)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
		}
	}

	overlayDir := ""
	if overlayClientPath == "" {
		if fromEnv := os.Getenv("VIVA_CAPI_OVERLAY_LIB"); fromEnv != "" {
			overlayClientPath = fromEnv
		} else {
			root, err := filepath.Abs(".")
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
			overlayDir, err = os.MkdirTemp("", "viva-capi-overlay-")
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
			defer os.RemoveAll(overlayDir)
			name := "libviva_overlay.dylib"
			if runtime.GOOS == "linux" {
				name = "libviva_overlay.so"
			} else if runtime.GOOS == "windows" {
				name = "libviva_overlay.dll"
			}
			overlayClientPath, err = compileClient(root, overlayDir, "viva_overlay_client.c", name)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
		}
	}

	actionsDir := ""
	if actionsClientPath == "" {
		if fromEnv := os.Getenv("VIVA_CAPI_ACTIONS_LIB"); fromEnv != "" {
			actionsClientPath = fromEnv
		} else {
			root, err := filepath.Abs(".")
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
			actionsDir, err = os.MkdirTemp("", "viva-capi-actions-")
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
			defer os.RemoveAll(actionsDir)
			name := "libviva_actions.dylib"
			if runtime.GOOS == "linux" {
				name = "libviva_actions.so"
			} else if runtime.GOOS == "windows" {
				name = "libviva_actions.dll"
			}
			actionsClientPath, err = compileClient(root, actionsDir, "viva_actions_client.c", name)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
		}
	}

	canvasDir := ""
	if canvasClientPath == "" {
		if fromEnv := os.Getenv("VIVA_CAPI_CANVAS_LIB"); fromEnv != "" {
			canvasClientPath = fromEnv
		} else {
			root, err := filepath.Abs(".")
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
			canvasDir, err = os.MkdirTemp("", "viva-capi-canvas-")
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
			defer os.RemoveAll(canvasDir)
			name := "libviva_canvas.so"
			switch runtime.GOOS {
			case "darwin":
				name = "libviva_canvas.dylib"
			case "windows":
				name = "libviva_canvas.dll"
			}
			canvasClientPath, err = compileClient(root, canvasDir, "viva_canvas_client.c", name)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
		}
	}
	layoutDir := ""
	if layoutClientPath == "" {
		if fromEnv := os.Getenv("VIVA_CAPI_LAYOUT_LIB"); fromEnv != "" {
			layoutClientPath = fromEnv
		} else {
			root, err := filepath.Abs(".")
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
			layoutDir, err = os.MkdirTemp("", "viva-capi-layout-")
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
			defer os.RemoveAll(layoutDir)
			name := "libviva_layout.dylib"
			if runtime.GOOS != "darwin" {
				name = "libviva_layout.so"
			}
			layoutClientPath, err = compileClient(root, layoutDir, "viva_layout_client.c", name)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
		}
	}

	formsDir := ""
	if formsClientPath == "" {
		if fromEnv := os.Getenv("VIVA_CAPI_FORMS_LIB"); fromEnv != "" {
			formsClientPath = fromEnv
		} else {
			root, err := filepath.Abs(".")
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
			formsDir, err = os.MkdirTemp("", "viva-capi-forms-")
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
			defer os.RemoveAll(formsDir)
			formsName := "libviva_forms.so"
			if runtime.GOOS == "darwin" {
				formsName = "libviva_forms.dylib"
			} else if runtime.GOOS == "windows" {
				formsName = "libviva_forms.dll"
			}
			formsClientPath, err = compileClient(root, formsDir, "viva_forms_client.c", formsName)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
		}
	}

	scrollDir := ""
	if scrollClientPath == "" {
		if fromEnv := os.Getenv("VIVA_CAPI_SCROLL_LIB"); fromEnv != "" {
			scrollClientPath = fromEnv
		} else {
			root, err := filepath.Abs(".")
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
			scrollDir, err = os.MkdirTemp("", "viva-capi-scroll-")
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
			defer os.RemoveAll(scrollDir)
			name := "libviva_scroll.so"
			switch runtime.GOOS {
			case "darwin":
				name = "libviva_scroll.dylib"
			case "windows":
				name = "libviva_scroll.dll"
			}
			scrollClientPath, err = compileClient(root, scrollDir, "viva_scroll_client.c", name)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
		}
	}

	listDir := ""
	if listClientPath == "" {
		if fromEnv := os.Getenv("VIVA_CAPI_LIST_LIB"); fromEnv != "" {
			listClientPath = fromEnv
		} else {
			root, err := filepath.Abs(".")
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
			listDir, err = os.MkdirTemp("", "viva-capi-list-")
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
			defer os.RemoveAll(listDir)
			name := "libviva_list.so"
			switch runtime.GOOS {
			case "darwin":
				name = "libviva_list.dylib"
			case "windows":
				name = "libviva_list.dll"
			}
			listClientPath, err = compileClient(root, listDir, "viva_list_client.c", name)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
		}
	}

	animationDir := ""
	if animationClientPath == "" {
		if fromEnv := os.Getenv("VIVA_CAPI_ANIMATION_LIB"); fromEnv != "" {
			animationClientPath = fromEnv
		} else {
			root, err := filepath.Abs(".")
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
			animationDir, err = os.MkdirTemp("", "viva-capi-animation-")
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
			defer os.RemoveAll(animationDir)
			name := "libviva_animation.so"
			switch runtime.GOOS {
			case "darwin":
				name = "libviva_animation.dylib"
			case "windows":
				name = "libviva_animation.dll"
			}
			animationClientPath, err = compileClient(root, animationDir, "viva_animation_client.c", name)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
		}
	}

	before, err := sha256File(clientPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "capi: client sha256: %v\n", err)
		return 1
	}
	lib, err := openLibrary(clientPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	clientLib = lib
	code := m.Run()
	lib.close()

	after, err := sha256File(clientPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "capi: client sha256 after: %v\n", err)
		return 1
	}
	fmt.Printf("VIVA_CAPI_BACKEND=%s\n", capi.BackendName())
	fmt.Printf("VIVA_CAPI_CALLBACKS=%d\n", capi.CallbackCount())
	fmt.Printf("VIVA_CAPI_CLIENT=%s\n", clientPath)
	fmt.Printf("VIVA_CAPI_CLIENT_SHA256_BEFORE=%s\n", before)
	fmt.Printf("VIVA_CAPI_CLIENT_SHA256_AFTER=%s\n", after)
	fmt.Printf("VIVA_CAPI_CLIENT_UNCHANGED=%t\n", before == after)
	if before != after {
		return 1
	}
	return code
}

// clientSym resolves one of the client's own exports.
func clientSym(t *testing.T, name string) uintptr {
	t.Helper()
	if sym, ok := clientSyms[name]; ok {
		return sym
	}
	sym, err := clientLib.symbol(name)
	if err != nil {
		t.Fatalf("resolve %s: %v", name, err)
	}
	clientSyms[name] = sym
	return sym
}

// mount opens one slot on the shared client library.
func mount(t *testing.T, tasks, failRow uint32) *capi.Instance {
	t.Helper()
	slot, err := capi.Mount(clientLib.entry)
	if err != nil {
		t.Fatalf("Mount: %v", err)
	}
	t.Cleanup(func() { _ = slot.Close() })
	if st := callPlugin(clientSym(t, "viva_client_configure"), slot.InstancePointer(), uint64(tasks), uint64(failRow)); st != 0 {
		t.Fatalf("configure: status %s", capi.Status(st))
	}
	return slot
}

func requestRedraw(t *testing.T, owner, generation uint64) int32 {
	t.Helper()
	return callPlugin(clientSym(t, "viva_client_request_redraw"), 0, owner, generation)
}

func setOpenStatus(t *testing.T, status capi.Status) {
	t.Helper()
	if st := callPlugin(clientSym(t, "viva_client_set_open_status"), 0, uint64(uint32(int32(status))), 0); st != 0 {
		t.Fatalf("set open status: %s", capi.Status(st))
	}
}

// host is the page around the slots: Go controls, the slots, Go controls.
type host struct {
	slots     []*capi.Instance
	memo      bool
	tick      int
	goClicks  int
	footer    int
	viewCalls int
	memoDecls int
}

func (h *host) View() {
	h.viewCalls++
	h.tick++
	tick := h.tick
	ui.Column().Fill().Pad(16).Gap(8).Children(func() {
		ui.Text("Go: header")
		ui.Text(fmt.Sprintf("Go tick: %d", tick))
		if ui.Button("Go +1").Clicked() {
			h.goClicks++
		}
		for _, slot := range h.slots {
			if h.memo {
				slot.View()
			} else {
				slot.Draw()
			}
		}
		ui.Text(fmt.Sprintf("Go clicks: %d", h.goClicks))
		if ui.Button("Go footer").Clicked() {
			h.footer++
		}
		ui.Text("Go: tail")
	})
}

func openPage(t *testing.T, view func()) *app.Driver {
	t.Helper()
	page := ui.NewPage(ui.PageConfig{View: view})
	cfg := app.Config{Width: 520, Height: 420, Invalidator: new(app.Invalidator)}
	driver, err := app.NewDriver(desktop.Configure(page, cfg), nil)
	if err != nil {
		t.Fatalf("NewDriver: %v", err)
	}
	t.Cleanup(driver.Close)
	return driver
}

func labels(snap app.Snapshot) []string {
	out := make([]string, 0, len(snap.Labels))
	for _, l := range snap.Labels {
		out = append(out, l.Value)
	}
	return out
}

func hasLabel(snap app.Snapshot, want string) bool {
	for _, l := range snap.Labels {
		if l.Value == want {
			return true
		}
	}
	return false
}

func hitOf(t *testing.T, snap app.Snapshot, label string) gfx.Hit {
	t.Helper()
	for _, hit := range snap.Hits {
		if hit.Label == label && !hit.IsLabel && !hit.Backdrop {
			return hit
		}
	}
	t.Fatalf("no control labelled %q; labels: %v", label, labels(snap))
	return gfx.Hit{}
}

func clickLabel(t *testing.T, driver *app.Driver, label string) {
	t.Helper()
	hit := hitOf(t, driver.Snapshot(), label)
	if err := driver.Click(hit.Bounds.X+hit.Bounds.Width/2, hit.Bounds.Y+hit.Bounds.Height/2); err != nil {
		t.Fatalf("click %q: %v", label, err)
	}
}

func scopePath(snap app.Snapshot, hit gfx.Hit) string {
	if snap.Tree == nil {
		return ""
	}
	return snap.Tree.Path(hit.ID.Scope())
}

func parentScope(snap app.Snapshot, hit gfx.Hit) gfx.Scope {
	if snap.Tree == nil {
		return 0
	}
	return snap.Tree.Parent(hit.ID.Scope())
}

func focusedLabel(snap app.Snapshot) string {
	for _, hit := range snap.Hits {
		if hit.ID == snap.Focused {
			return hit.Label
		}
	}
	return "<none>"
}

// TestBackendMetadata pins what each build is: the default purego build has one
// process-level callback and no C; the cgo build has none and a linked entry.
func TestBackendMetadata(t *testing.T) {
	backend := capi.BackendName()
	if want := os.Getenv("VIVA_CAPI_EXPECT_BACKEND"); want != "" && backend != want {
		t.Fatalf("backend = %q, want %q from VIVA_CAPI_EXPECT_BACKEND", backend, want)
	}
	switch backend {
	case "purego":
		if got := capi.CallbackCount(); got != 1 {
			t.Fatalf("purego callbacks = %d, want 1", got)
		}
	case "cgo":
		if got := capi.CallbackCount(); got != 0 {
			t.Fatalf("cgo callbacks = %d, want 0", got)
		}
	default:
		t.Fatalf("backend = %q", backend)
	}
	sizes, err := capi.ABISizes()
	if err != nil {
		t.Fatal(err)
	}
	if sizes != [4]uint32{32, 48, 16, 24} {
		t.Fatalf("ABISizes = %v, want [32 48 16 24]", sizes)
	}
	t.Logf("backend=%s callbacks=%d sizes=%v client=%s", backend, capi.CallbackCount(), sizes, clientPath)
}

// TestMinimalLoop is the acceptance loop: Go controls, a C client in the
// middle, Go controls after it, clicks on both, then a clean shutdown.
func TestMinimalLoop(t *testing.T) {
	slot := mount(t, 3, 0)
	h := &host{slots: []*capi.Instance{slot}}
	driver := openPage(t, h.View)

	snap := driver.Snapshot()
	for _, want := range []string{"Go: header", "Go tick: 1", "C: tasks", "Completed: 0 / Clicks: 0", "Badge: on", "Go clicks: 0", "Go footer", "Go: tail"} {
		if !hasLabel(snap, want) {
			t.Fatalf("missing label %q; labels: %v", want, labels(snap))
		}
	}
	goAdd := hitOf(t, snap, "Go +1")
	goFooter := hitOf(t, snap, "Go footer")
	pluginButton := hitOf(t, snap, "Mark done 1")

	// The plugin's controls are nested inside the page's column; the Go
	// controls after the slot are back in the parent scope.
	if parentScope(snap, goAdd) != parentScope(snap, goFooter) {
		t.Fatalf("parent scope not restored: %q vs %q", scopePath(snap, goAdd), scopePath(snap, goFooter))
	}
	if scopePath(snap, pluginButton) == scopePath(snap, goFooter) {
		t.Fatalf("plugin button shares the footer's scope %q", scopePath(snap, goFooter))
	}
	if !(goFooter.Bounds.Y > pluginButton.Bounds.Y) {
		t.Fatalf("footer y=%v is not below the plugin button y=%v", goFooter.Bounds.Y, pluginButton.Bounds.Y)
	}
	t.Logf("scopes: Go+1=%q Go footer=%q plugin=%q", scopePath(snap, goAdd), scopePath(snap, goFooter), scopePath(snap, pluginButton))

	clickLabel(t, driver, "Mark done 1")
	snap = driver.Snapshot()
	if !hasLabel(snap, "Completed: 1 / Clicks: 1") {
		t.Fatalf("click did not reach the client: %v", labels(snap))
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	snap = driver.Snapshot()
	if !hasLabel(snap, "Undo 1") {
		t.Fatalf("the client's next frame is missing: %v", labels(snap))
	}
	clickLabel(t, driver, "Undo 1")
	if !hasLabel(driver.Snapshot(), "Completed: 0 / Clicks: 2") {
		t.Fatalf("second click wrong: %v", labels(driver.Snapshot()))
	}
	clickLabel(t, driver, "Go +1")
	if !hasLabel(driver.Snapshot(), "Go clicks: 1") {
		t.Fatalf("Go click failed: %v", labels(driver.Snapshot()))
	}

	draws := capi.Stats().PluginDraw
	if err := slot.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	want := []capi.State{capi.StateLoaded, capi.StateActive, capi.StateDraining, capi.StateStopped, capi.StateDestroyed, capi.StateRetained}
	if got := slot.Transitions(); len(got) != len(want) {
		t.Fatalf("transitions = %v, want %v", got, want)
	} else {
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("transitions = %v, want %v", got, want)
			}
		}
	}

	// A closed slot declares nothing, and the page keeps working.
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	snap = driver.Snapshot()
	if capi.Stats().PluginDraw != draws {
		t.Fatalf("the client was drawn %d times after it was closed", capi.Stats().PluginDraw-draws)
	}
	if hasLabel(snap, "C: tasks") {
		t.Fatalf("the closed slot is still on screen: %v", labels(snap))
	}
	clickLabel(t, driver, "Go +1")
	if !hasLabel(driver.Snapshot(), "Go clicks: 2") {
		t.Fatalf("the page stopped working after the slot closed: %v", labels(driver.Snapshot()))
	}
	st := capi.Stats()
	if st.ActiveInstances != 0 || st.ActiveScopes != 0 || st.Leases != 0 {
		t.Fatalf("leaked: instances=%d scopes=%d leases=%d", st.ActiveInstances, st.ActiveScopes, st.Leases)
	}
}

// TestContextExpires: the client replays the previous draw's context on every
// draw after the first, and the host must refuse it without disturbing the
// controls it declares in that same draw.
func TestContextExpires(t *testing.T) {
	slot := mount(t, 2, 0)
	h := &host{slots: []*capi.Instance{slot}}
	driver := openPage(t, h.View)
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	snap := driver.Snapshot()
	if !hasLabel(snap, "C: tasks") {
		t.Fatalf("the client did not declare: %v", labels(snap))
	}
	stale := callPlugin(clientSym(t, "viva_client_stale_status"), slot.InstancePointer(), 0, 0)
	if stale != int32(capi.StatusStaleCtx) {
		t.Fatalf("replayed context status = %s, want STALE_CTX", capi.Status(stale))
	}
	if capi.Stats().RejectedStaleCtx == 0 {
		t.Fatal("the host did not count a rejected context")
	}
}

// TestChildFailureRestoresParentScope: a children callback that fails after
// declaring one control must still leave the host in the parent scope.
func TestChildFailureRestoresParentScope(t *testing.T) {
	slot := mount(t, 3, 0)
	if st := callPlugin(clientSym(t, "viva_client_configure"), slot.InstancePointer(), 3, 1); st != 0 {
		t.Fatalf("configure fail row: status %s", capi.Status(st))
	}
	h := &host{slots: []*capi.Instance{slot}}
	driver := openPage(t, h.View)
	snap := driver.Snapshot()
	if !hasLabel(snap, "C: failing row") {
		t.Fatalf("the failing row declared nothing: %v", labels(snap))
	}
	goAdd := hitOf(t, snap, "Go +1")
	goFooter := hitOf(t, snap, "Go footer")
	if parentScope(snap, goAdd) != parentScope(snap, goFooter) {
		t.Fatalf("parent scope not restored after a failed children callback: %q vs %q",
			scopePath(snap, goAdd), scopePath(snap, goFooter))
	}
	if capi.LastError() == nil {
		t.Fatal("the host recorded no error for the failed children callback")
	}
	if slot.Active() {
		t.Fatal("the host left the failing slot active")
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	snap = driver.Snapshot()
	if hasLabel(snap, "C: failing row") || hasLabel(snap, "C: tasks") {
		t.Fatalf("the failed slot is still declaring: %v", labels(snap))
	}
	if !hasLabel(snap, "Go: tail") {
		t.Fatalf("the page lost its own controls: %v", labels(snap))
	}
	st := capi.Stats()
	if st.ActiveScopes != 0 || st.Leases != 0 {
		t.Fatalf("leaked after a failed callback: scopes=%d leases=%d", st.ActiveScopes, st.Leases)
	}
}

// TestStableMountAndMemo: a slot whose lifecycle and revision have not moved is
// not declared again while the Go siblings around it are, and a redraw request
// from the client declares it again without losing the focus it had.
func TestStableMountAndMemo(t *testing.T) {
	slot := mount(t, 3, 0)
	h := &host{slots: []*capi.Instance{slot}, memo: true}
	driver := openPage(t, h.View)

	snap := driver.Snapshot()
	if !hasLabel(snap, "Badge: on") {
		t.Fatalf("missing badge: %v", labels(snap))
	}
	draws := capi.Stats().PluginDraw
	views := h.viewCalls
	memos := capi.Stats().MemoRuns

	for i := 0; i < 6; i++ {
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		_ = driver.Snapshot()
	}
	if got := capi.Stats().PluginDraw; got != draws {
		t.Fatalf("a static slot was drawn %d more times in 6 paints", got-draws)
	}
	if h.viewCalls <= views {
		t.Fatalf("the host's own View did not run on every paint (%d -> %d)", views, h.viewCalls)
	}
	if capi.Stats().MemoRuns != memos {
		t.Fatalf("the slot's Memo declared %d times with nothing changed", capi.Stats().MemoRuns-memos)
	}

	// Focus the client's first button, then let the client change what it
	// shows: the slot must be declared again and keep the focus it had.
	if err := driver.Key(gfx.KeyTab, 0); err != nil {
		t.Fatal(err)
	}
	if err := driver.Key(gfx.KeyTab, 0); err != nil {
		t.Fatal(err)
	}
	snap = driver.Snapshot()
	if got := focusedLabel(snap); got != "Mark done 1" {
		t.Fatalf("focus = %q, want the client's first button", got)
	}
	focused := snap.Focused
	revision := slot.Revision()

	if st := callPluginString(clientSym(t, "viva_client_set_badge"), slot.InstancePointer(), "updated", uint64(len("updated"))); st != 0 {
		t.Fatalf("set_badge: status %s", capi.Status(st))
	}
	if slot.Revision() != revision+1 {
		t.Fatalf("revision = %d, want %d after an accepted redraw", slot.Revision(), revision+1)
	}
	// A second request before the next paint is coalesced into the same batch.
	if st := callPluginString(clientSym(t, "viva_client_set_badge"), slot.InstancePointer(), "updated", uint64(len("updated"))); st != 0 {
		t.Fatalf("second set_badge: status %s", capi.Status(st))
	}
	if slot.Revision() != revision+1 {
		t.Fatalf("revision = %d, want the batch coalesced at %d", slot.Revision(), revision+1)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	snap = driver.Snapshot()
	if !hasLabel(snap, "Badge: updated") {
		t.Fatalf("the redraw did not reach the screen: %v", labels(snap))
	}
	if got := capi.Stats().PluginDraw; got <= draws {
		t.Fatalf("draws = %d, want more than %d after an accepted redraw", got, draws)
	} else {
		t.Logf("accepted redraw declared the slot %d more time(s)", got-draws)
	}
	if snap.Focused != focused || focusedLabel(snap) != "Mark done 1" {
		t.Fatalf("focus moved: %v (%q), want %v", snap.Focused, focusedLabel(snap), focused)
	}
}

// TestTwoInstancesIsolated: two slots of the same client in one page keep their
// own keys, their own state and their own clicks.
func TestTwoInstancesIsolated(t *testing.T) {
	first := mount(t, 3, 0)
	second := mount(t, 3, 0)
	if first.MountKey() == second.MountKey() {
		t.Fatalf("two slots share the mount key %q", first.MountKey())
	}
	h := &host{slots: []*capi.Instance{first, second}}
	driver := openPage(t, h.View)

	snap := driver.Snapshot()
	hits := 0
	for _, hit := range snap.Hits {
		if hit.Label == "Mark done 1" {
			hits++
		}
	}
	if hits != 2 {
		t.Fatalf("found %d \"Mark done 1\" controls, want 2", hits)
	}
	var mine gfx.Hit
	for _, hit := range snap.Hits {
		if hit.Label == "Mark done 1" && !hit.IsLabel && !hit.Backdrop {
			mine = hit
			break
		}
	}
	if err := driver.Click(mine.Bounds.X+mine.Bounds.Width/2, mine.Bounds.Y+mine.Bounds.Height/2); err != nil {
		t.Fatal(err)
	}
	snap = driver.Snapshot()
	var summaries []string
	for _, l := range snap.Labels {
		if strings.HasPrefix(l.Value, "Completed:") {
			summaries = append(summaries, l.Value)
		}
	}
	if len(summaries) != 2 {
		t.Fatalf("summaries = %v", summaries)
	}
	if summaries[0] != "Completed: 1 / Clicks: 1" || summaries[1] != "Completed: 0 / Clicks: 0" {
		t.Fatalf("a click in one slot reached the other: %v", summaries)
	}
}

// TestDisableEnableGeneration: a slot reopened on the same mount key moves its
// lifecycle generation, refuses redraws quoting the old one, and declares
// fresh state.
func TestDisableEnableGeneration(t *testing.T) {
	slot := mount(t, 2, 0)
	h := &host{slots: []*capi.Instance{slot}, memo: true}
	driver := openPage(t, h.View)
	clickLabel(t, driver, "Mark done 1")
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	snap := driver.Snapshot()
	if !hasLabel(snap, "Completed: 1 / Clicks: 1") {
		t.Fatalf("click did not land: %v", labels(snap))
	}

	oldOwner := slot.Owner()
	oldGen := slot.Generation()
	oldInstance := slot.InstancePointer()
	if err := slot.Disable(); err != nil {
		t.Fatal(err)
	}
	if slot.State() != capi.StateRetained {
		t.Fatalf("state after Disable = %s", slot.State())
	}
	if slot.InstancePointer() != 0 {
		t.Fatalf("InstancePointer after Disable = %#x, want 0", slot.InstancePointer())
	}
	if oldInstance == 0 {
		t.Fatal("the mounted slot had no instance pointer")
	}
	revision := slot.Revision()
	requestRedraw := func(owner, generation uint64) int32 {
		return callPlugin(clientSym(t, "viva_client_request_redraw"), 0, owner, generation)
	}
	// A redraw request quoting the generation of the disabled slot is refused
	// and does not move the revision. The request goes through the client's
	// saved host entry, not the destroyed instance.
	if st := requestRedraw(oldOwner, oldGen); st != int32(capi.StatusStaleCtx) {
		t.Fatalf("redraw on a disabled slot = %s, want STALE_CTX", capi.Status(st))
	}
	if slot.Revision() != revision {
		t.Fatalf("a disabled slot's redraw moved the revision: %d -> %d", revision, slot.Revision())
	}
	if err := slot.Enable(); err != nil {
		t.Fatalf("Enable: %v", err)
	}
	if slot.Generation() != oldGen+1 {
		t.Fatalf("generation = %d, want %d", slot.Generation(), oldGen+1)
	}
	if slot.InstancePointer() == 0 {
		t.Fatal("Enable left the slot without an instance")
	}
	// The previous generation is still refused after the slot reopened.
	if st := requestRedraw(oldOwner, oldGen); st != int32(capi.StatusStaleCtx) {
		t.Fatalf("old-generation redraw after Enable = %s, want STALE_CTX", capi.Status(st))
	}
	if slot.Revision() != revision {
		t.Fatalf("an old-generation redraw moved the revision: %d -> %d", revision, slot.Revision())
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	snap = driver.Snapshot()
	if !hasLabel(snap, "Completed: 0 / Clicks: 0") {
		t.Fatalf("the reopened slot did not start fresh: %v", labels(snap))
	}
	if slot.Revision() != revision {
		t.Fatalf("an old-generation redraw moved the revision: %d -> %d", revision, slot.Revision())
	}
}

// TestCloseIsTerminal: Close retires the owner token and cannot be undone by a
// later Enable; the slot stops declaring and late redraws are refused.
func TestCloseIsTerminal(t *testing.T) {
	slot := mount(t, 2, 0)
	h := &host{slots: []*capi.Instance{slot}, memo: true}
	driver := openPage(t, h.View)
	if !hasLabel(driver.Snapshot(), "C: tasks") {
		t.Fatalf("slot did not declare: %v", labels(driver.Snapshot()))
	}
	owner, gen := slot.Owner(), slot.Generation()
	before := capi.Stats()
	if err := slot.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if slot.State() != capi.StateRetained {
		t.Fatalf("state after Close = %s", slot.State())
	}
	if slot.Active() || slot.InstancePointer() != 0 {
		t.Fatalf("closed slot still active=%v instance=%#x", slot.Active(), slot.InstancePointer())
	}
	if err := slot.Enable(); err == nil {
		t.Fatal("Enable succeeded on a closed slot")
	}
	if slot.Generation() != gen || slot.State() != capi.StateRetained {
		t.Fatalf("failed Enable after Close moved state: gen=%d state=%s", slot.Generation(), slot.State())
	}
	if err := slot.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	revision := slot.Revision()
	if st := requestRedraw(t, owner, gen); st != int32(capi.StatusStaleCtx) {
		t.Fatalf("redraw on closed slot = %s, want STALE_CTX", capi.Status(st))
	}
	if slot.Revision() != revision {
		t.Fatalf("closed slot redraw moved revision: %d -> %d", revision, slot.Revision())
	}
	draws := capi.Stats().PluginDraw
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if capi.Stats().PluginDraw != draws {
		t.Fatalf("closed slot was drawn %d time(s)", capi.Stats().PluginDraw-draws)
	}
	if hasLabel(driver.Snapshot(), "C: tasks") {
		t.Fatalf("closed slot still on screen: %v", labels(driver.Snapshot()))
	}
	after := capi.Stats()
	if after.ActiveInstances != before.ActiveInstances-1 {
		t.Fatalf("ActiveInstances = %d, want %d", after.ActiveInstances, before.ActiveInstances-1)
	}
	if after.ActiveScopes != 0 || after.Leases != 0 {
		t.Fatalf("leaked after Close: scopes=%d leases=%d", after.ActiveScopes, after.Leases)
	}
}

// TestOpenFailureRecoveryAndGeneration: a failed open leaves no active slot,
// does not move the lifecycle generation, and a later open succeeds.
func TestOpenFailureRecoveryAndGeneration(t *testing.T) {
	setOpenStatus(t, capi.StatusOK)
	before := capi.Stats()
	setOpenStatus(t, capi.StatusCallback)
	if slot, err := capi.Mount(clientLib.entry); err == nil {
		_ = slot.Close()
		setOpenStatus(t, capi.StatusOK)
		t.Fatal("Mount succeeded while viva_plugin_open returned an error")
	}
	setOpenStatus(t, capi.StatusOK)
	afterFail := capi.Stats()
	if afterFail.PluginOpen != before.PluginOpen+1 {
		t.Fatalf("PluginOpen = %d, want %d", afterFail.PluginOpen, before.PluginOpen+1)
	}
	if afterFail.ActiveInstances != before.ActiveInstances {
		t.Fatalf("failed Mount changed ActiveInstances: %d -> %d", before.ActiveInstances, afterFail.ActiveInstances)
	}

	slot := mount(t, 2, 0)
	h := &host{slots: []*capi.Instance{slot}, memo: true}
	driver := openPage(t, h.View)
	if !hasLabel(driver.Snapshot(), "C: tasks") {
		t.Fatalf("slot did not declare: %v", labels(driver.Snapshot()))
	}
	gen := slot.Generation()
	if err := slot.Disable(); err != nil {
		t.Fatalf("Disable: %v", err)
	}
	setOpenStatus(t, capi.StatusIncompatible)
	err := slot.Enable()
	setOpenStatus(t, capi.StatusOK)
	if err == nil {
		t.Fatal("Enable succeeded while viva_plugin_open returned an error")
	}
	if slot.Generation() != gen {
		t.Fatalf("failed Enable moved generation %d -> %d", gen, slot.Generation())
	}
	if slot.Active() || slot.InstancePointer() != 0 || slot.State() != capi.StateRetained {
		t.Fatalf("failed Enable left active=%v instance=%#x state=%s", slot.Active(), slot.InstancePointer(), slot.State())
	}
	if err := slot.Enable(); err != nil {
		t.Fatalf("Enable after recovery: %v", err)
	}
	if slot.Generation() != gen+1 {
		t.Fatalf("generation after recovery = %d, want %d", slot.Generation(), gen+1)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if !hasLabel(driver.Snapshot(), "C: tasks") {
		t.Fatalf("recovered slot did not declare: %v", labels(driver.Snapshot()))
	}
}

// TestStopDestroyErrorsAreRecorded: a stop or destroy callback that fails is
// recorded, the slot still finishes its lifecycle and reports the error.
func TestStopDestroyErrorsAreRecorded(t *testing.T) {
	slot := mount(t, 2, 0)
	h := &host{slots: []*capi.Instance{slot}, memo: true}
	driver := openPage(t, h.View)
	_ = driver.Snapshot()
	if st := callPlugin(clientSym(t, "viva_client_set_callback_status"), slot.InstancePointer(),
		uint64(capi.StatusCallback), uint64(capi.StatusInternal)); st != 0 {
		t.Fatalf("set callback status: %s", capi.Status(st))
	}
	errorsBefore := capi.Stats().PluginErrors
	err := slot.Close()
	if err == nil {
		t.Fatal("Close hid the stop/destroy callback errors")
	}
	if slot.State() != capi.StateRetained || slot.Active() || slot.InstancePointer() != 0 {
		t.Fatalf("lifecycle did not complete: state=%s active=%v instance=%#x", slot.State(), slot.Active(), slot.InstancePointer())
	}
	st := capi.Stats()
	if st.PluginErrors < errorsBefore+2 {
		t.Fatalf("PluginErrors = %d, want at least %d", st.PluginErrors, errorsBefore+2)
	}
	if capi.LastError() == nil {
		t.Fatal("LastError is nil after stop/destroy errors")
	}
	if st.ActiveScopes != 0 || st.Leases != 0 {
		t.Fatalf("leaked after callback errors: scopes=%d leases=%d", st.ActiveScopes, st.Leases)
	}
}

// TestStopRedrawReentryIsRejected: a stop callback that asks the host for a
// redraw re-enters while the slot is draining; it is refused without waking.
func TestStopRedrawReentryIsRejected(t *testing.T) {
	slot := mount(t, 2, 0)
	var wakes atomic.Int64
	slot.Wake = func() { wakes.Add(1) }
	h := &host{slots: []*capi.Instance{slot}, memo: true}
	driver := openPage(t, h.View)
	_ = driver.Snapshot()
	revision := slot.Revision()
	if err := slot.Disable(); err != nil {
		t.Fatalf("Disable: %v", err)
	}
	st := callPlugin(clientSym(t, "viva_client_stop_redraw_status"), 0, 0, 0)
	if st != int32(capi.StatusStaleCtx) {
		t.Fatalf("redraw from stop = %s, want STALE_CTX", capi.Status(st))
	}
	if slot.Revision() != revision {
		t.Fatalf("redraw from stop moved revision: %d -> %d", revision, slot.Revision())
	}
	if wakes.Load() != 0 {
		t.Fatalf("redraw from stop woke the page %d time(s)", wakes.Load())
	}
}

// TestReentrantWakeDisableDoesNotDeadlock: a Wake callback that disables the
// slot synchronously must not deadlock the redraw request that called it.
func TestReentrantWakeDisableDoesNotDeadlock(t *testing.T) {
	slot := mount(t, 2, 0)
	var wakes atomic.Int64
	var once sync.Once
	var disableErr error
	woke := make(chan struct{})
	slot.Wake = func() {
		wakes.Add(1)
		once.Do(func() {
			disableErr = slot.Disable()
			close(woke)
		})
	}
	h := &host{slots: []*capi.Instance{slot}, memo: true}
	driver := openPage(t, h.View)
	_ = driver.Snapshot()
	owner, gen := slot.Owner(), slot.Generation()
	sym := clientSym(t, "viva_client_request_redraw")
	done := make(chan int32, 1)
	go func() { done <- callPlugin(sym, 0, owner, gen) }()
	select {
	case <-woke:
	case <-time.After(2 * time.Second):
		t.Fatal("Wake -> Disable deadlocked")
	}
	var st int32
	select {
	case st = <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("requestRedraw did not return after reentrant Disable")
	}
	if st != 0 {
		t.Fatalf("requestRedraw status = %s, want OK", capi.Status(st))
	}
	if disableErr != nil {
		t.Fatalf("reentrant Disable: %v", disableErr)
	}
	if slot.State() != capi.StateRetained || slot.Active() {
		t.Fatalf("slot state after reentrant Disable: %s active=%v", slot.State(), slot.Active())
	}
	if wakes.Load() != 1 {
		t.Fatalf("wakes = %d, want 1", wakes.Load())
	}
	if got := callPlugin(sym, 0, owner, gen); got != int32(capi.StatusStaleCtx) {
		t.Fatalf("request after reentrant Disable = %s, want STALE_CTX", capi.Status(got))
	}
	if wakes.Load() != 1 {
		t.Fatalf("stale request woke the page: wakes=%d", wakes.Load())
	}
}

// TestBackgroundWakeCoalescesAndStales: redraw requests from background
// goroutines coalesce while pending, and after disable/enable only the
// current generation is accepted.
func TestBackgroundWakeCoalescesAndStales(t *testing.T) {
	slot := mount(t, 2, 0)
	var wakes atomic.Int64
	slot.Wake = func() { wakes.Add(1) }
	h := &host{slots: []*capi.Instance{slot}, memo: true}
	driver := openPage(t, h.View)
	_ = driver.Snapshot()
	owner, gen := slot.Owner(), slot.Generation()
	sym := clientSym(t, "viva_client_request_redraw")
	revision := slot.Revision()
	if st := callPlugin(sym, 0, owner, gen); st != 0 {
		t.Fatalf("first background redraw: %s", capi.Status(st))
	}
	if slot.Revision() != revision+1 || wakes.Load() != 1 {
		t.Fatalf("first background redraw: revision=%d wakes=%d", slot.Revision(), wakes.Load())
	}
	var wg sync.WaitGroup
	var accepted atomic.Int64
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if callPlugin(sym, 0, owner, gen) == 0 {
				accepted.Add(1)
			}
		}()
	}
	wg.Wait()
	if accepted.Load() != 8 {
		t.Fatalf("coalesced requests accepted = %d, want 8", accepted.Load())
	}
	if slot.Revision() != revision+1 || wakes.Load() != 1 {
		t.Fatalf("coalescing moved revision/wakes: revision=%d wakes=%d", slot.Revision(), wakes.Load())
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if err := slot.Disable(); err != nil {
		t.Fatalf("Disable: %v", err)
	}
	revAfterDisable := slot.Revision()
	wakesAfterDisable := wakes.Load()
	var staleOK atomic.Int64
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if callPlugin(sym, 0, owner, gen) == int32(capi.StatusStaleCtx) {
				staleOK.Add(1)
			}
		}()
	}
	wg.Wait()
	if staleOK.Load() != 16 {
		t.Fatalf("stale requests rejected = %d, want 16", staleOK.Load())
	}
	if slot.Revision() != revAfterDisable || wakes.Load() != wakesAfterDisable {
		t.Fatalf("stale requests moved state: revision=%d wakes=%d", slot.Revision(), wakes.Load())
	}
	if err := slot.Enable(); err != nil {
		t.Fatalf("Enable: %v", err)
	}
	if slot.Generation() != gen+1 {
		t.Fatalf("generation = %d, want %d", slot.Generation(), gen+1)
	}
	if st := callPlugin(sym, 0, owner, gen); st != int32(capi.StatusStaleCtx) {
		t.Fatalf("old generation after Enable = %s, want STALE_CTX", capi.Status(st))
	}
	if wakes.Load() != wakesAfterDisable {
		t.Fatalf("old generation woke the page: wakes=%d", wakes.Load())
	}
	if st := callPlugin(sym, 0, owner, slot.Generation()); st != 0 {
		t.Fatalf("new generation redraw: %s", capi.Status(st))
	}
	if slot.Revision() != revAfterDisable+1 || wakes.Load() != wakesAfterDisable+1 {
		t.Fatalf("new generation redraw: revision=%d wakes=%d", slot.Revision(), wakes.Load())
	}
}

// TestRepeatedDisableEnableLifecycle: repeated disable/enable cycles keep the
// generation monotonic, do not leak, and make repeated Disable a no-op.
func TestRepeatedDisableEnableLifecycle(t *testing.T) {
	slot := mount(t, 2, 0)
	h := &host{slots: []*capi.Instance{slot}, memo: true}
	driver := openPage(t, h.View)
	gen := slot.Generation()
	for i := 0; i < 4; i++ {
		if !hasLabel(driver.Snapshot(), "C: tasks") {
			t.Fatalf("cycle %d: slot did not declare: %v", i, labels(driver.Snapshot()))
		}
		if err := slot.Disable(); err != nil {
			t.Fatalf("cycle %d Disable: %v", i, err)
		}
		transitions := len(slot.Transitions())
		stops := capi.Stats().PluginStop
		if err := slot.Disable(); err != nil {
			t.Fatalf("cycle %d second Disable: %v", i, err)
		}
		if len(slot.Transitions()) != transitions || capi.Stats().PluginStop != stops {
			t.Fatalf("cycle %d repeated Disable was not a no-op", i)
		}
		if slot.State() != capi.StateRetained {
			t.Fatalf("cycle %d state = %s", i, slot.State())
		}
		if err := slot.Enable(); err != nil {
			t.Fatalf("cycle %d Enable: %v", i, err)
		}
		gen++
		if slot.Generation() != gen {
			t.Fatalf("cycle %d generation = %d, want %d", i, slot.Generation(), gen)
		}
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
	}
	if err := slot.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := slot.Enable(); err == nil {
		t.Fatal("Enable succeeded after Close in repeated lifecycle")
	}
	st := capi.Stats()
	if st.ActiveInstances != 0 || st.ActiveScopes != 0 || st.Leases != 0 {
		t.Fatalf("leaked after repeated lifecycle: instances=%d scopes=%d leases=%d",
			st.ActiveInstances, st.ActiveScopes, st.Leases)
	}
}

// TestHeaderCompilesAsCAndCPlusPlus: viva.h is the contract, so it has to be
// valid in both languages its users write.
func TestHeaderCompilesAsCAndCPlusPlus(t *testing.T) {
	cc := os.Getenv("CC")
	if cc == "" {
		if runtime.GOOS == "windows" {
			cc = "gcc"
		} else {
			cc = "cc"
		}
	}
	dir := t.TempDir()
	source := "#include \"viva.h\"\nint main(void) { VivaBoxArgs a = {(uint32_t)sizeof a, 1u, 0.f, 0.f, 0, 0}; (void)a; return 0; }\n"
	for _, tc := range []struct {
		name string
		file string
		args []string
	}{
		{"c11", "check.c", []string{cc, "-std=c11", "-Wall", "-Wextra", "-Werror", "-fsyntax-only"}},
		{"c++17", "check.cc", []string{"c++", "-std=c++17", "-Wall", "-Wextra", "-Werror", "-fsyntax-only"}},
	} {
		src := filepath.Join(dir, tc.file)
		if err := os.WriteFile(src, []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
		args := append(append([]string{}, tc.args...), "-I", ".", src)
		if out, err := exec.Command(args[0], args[1:]...).CombinedOutput(); err != nil {
			t.Fatalf("viva.h as %s: %v\n%s", tc.name, err, out)
		}
	}
}
