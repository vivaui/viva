package devreload

import (
	"io"
	"net"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/reloadwire"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
	"github.com/vivaui/viva/window"
)

func TestSupervisorForwardsTextInputAndIMECompositionThroughAppDriver(t *testing.T) {
	var name string
	page := ui.NewPage(ui.PageConfig{
		View: func() {
			ui.Column().Fill().Pad(16).Children(func() {
				ui.TextField(&name, "Name", "Your name").Width(240)
			})
		},
	})
	pageConfig := desktop.Configure(page, app.Config{Title: "IME", Width: 360, Height: 160})

	worker, shutdown := startInputWorker(t, reloadwire.WorkerConfig{
		Window: reloadwire.WindowConfig{
			Title: "IME", Width: 360, Height: 160,
			HasClick: true, HasPointer: true, HasKey: true, HasShortcut: true, HasScroll: true, HasTextInput: true,
		},
		Paint:     pageConfig.Paint,
		TextInput: pageConfig.TextInput,
		Pointer:   pageConfig.OnPointer,
		Key:       pageConfig.OnKey,
		Shortcut:  pageConfig.OnShortcut,
		Scroll:    pageConfig.OnScroll,
	})
	defer shutdown()

	supervisor := newSupervisor(worker, reloadwire.PaintRequest{Width: 360, Height: 160}, reloadwire.CanvasSnapshot{}, io.Discard)
	hostConfig := supervisor.hostConfig()
	if hostConfig.TextInput == nil {
		t.Fatal("supervisor host config did not install TextInput")
	}

	driver, err := app.NewDriver(hostConfig, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Click the TextField to focus it and activate native text input on the host.
	var fieldBounds gfx.Rect
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label == "Name" && hit.Role == gfx.RoleTextField {
			fieldBounds = hit.Bounds
			break
		}
	}
	if fieldBounds.Width == 0 {
		t.Fatal("Name text field hit not found in host snapshot")
	}
	if err := driver.Click(fieldBounds.X+12, fieldBounds.Y+fieldBounds.Height/2); err != nil {
		t.Fatal(err)
	}

	// Simulate Chinese IME composition: preedit -> update -> commit -> backspace -> cancel.
	if err := driver.Compose("ni"); err != nil {
		t.Fatalf("preedit start failed: %v", err)
	}
	if name != "ni" {
		t.Fatalf("after preedit start name = %q, want %q", name, "ni")
	}
	if err := driver.Compose("nihao"); err != nil {
		t.Fatalf("preedit update failed: %v", err)
	}
	if name != "nihao" {
		t.Fatalf("after preedit update name = %q, want %q", name, "nihao")
	}
	if err := driver.Type("你好"); err != nil {
		t.Fatalf("commit failed: %v", err)
	}
	if name != "你好" {
		t.Fatalf("after commit name = %q, want %q", name, "你好")
	}
	if err := driver.Key(gfx.KeyBackspace, 0); err != nil {
		t.Fatalf("backspace failed: %v", err)
	}
	if name != "你" {
		t.Fatalf("after backspace name = %q, want %q", name, "你")
	}
	if err := driver.Compose("hao"); err != nil {
		t.Fatal(err)
	}
	if name != "你hao" {
		t.Fatalf("after second preedit name = %q, want %q", name, "你hao")
	}
	if err := driver.Compose(""); err != nil {
		t.Fatalf("end composition failed: %v", err)
	}
	// Verify explicit cancel-composition through host TextInput.OnEvent too.
	var fieldID gfx.ID
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label == "Name" && hit.Role == gfx.RoleTextField {
			fieldID = hit.ID
			break
		}
	}
	input := hostConfig.TextInput(app.TextInputContext{ID: fieldID})
	if input == nil || input.OnEvent == nil {
		t.Fatalf("resolved text input = %+v", input)
	}
	if _, err := input.OnEvent(app.TextEvent{Kind: app.TextSetMarked, Text: "shijie", MarkedSelection: app.TextRange{Start: 6, End: 6}}); err != nil {
		t.Fatal(err)
	}
	cancelled, err := input.OnEvent(app.TextEvent{Kind: app.TextCancelComposition})
	if err != nil || cancelled.Composing || cancelled.Value != "你hao" {
		t.Fatalf("cancel composition = %+v, err = %v", cancelled, err)
	}
}

func TestSupervisorTextInputSurvivesWorkerSwapAndCapabilityChange(t *testing.T) {
	fieldID := gfx.Item(7)
	// Worker 1 does not advertise HasTextInput.
	w1 := startSwappableWorker(t, reloadwire.WorkerConfig{
		Window: reloadwire.WindowConfig{Title: "swap", Width: 240, Height: 120},
		Paint:  func(*gfx.Canvas, gfx.Size) {},
	})
	defer w1.stop()

	sup := newSupervisor(w1, reloadwire.PaintRequest{Width: 240, Height: 120}, reloadwire.CanvasSnapshot{}, io.Discard)
	host := sup.hostConfig()
	if host.TextInput == nil {
		t.Fatal("host TextInput must stay installed for later worker swaps")
	}
	if got := host.TextInput(app.TextInputContext{ID: fieldID}); got != nil {
		t.Fatalf("unadvertised worker returned text input: %+v", got)
	}

	// Swap to Worker 2 with TextInput and tentative composition enabled.
	editor2 := text.NewEditor("初")
	editor2.EnableTentativeComposition()
	w2 := startSwappableWorker(t, reloadwire.WorkerConfig{
		Window: reloadwire.WindowConfig{Title: "swap", Width: 240, Height: 120, HasTextInput: true},
		Paint:  func(*gfx.Canvas, gfx.Size) {},
		TextInput: func(ctx window.TextInputContext) *window.TextInput {
			if ctx.ID != fieldID {
				return nil
			}
			return &window.TextInput{Editor: editor2}
		},
	})
	defer w2.stop()

	if err := sup.swap(w2); err != nil {
		t.Fatalf("swap to w2: %v", err)
	}
	input2 := host.TextInput(app.TextInputContext{ID: fieldID})
	if input2 == nil || !input2.State.TentativeComposition || input2.State.CompositionIdentity == (text.CompositionIdentity{}) {
		t.Fatalf("w2 text input = %+v", input2)
	}
	next2, err := input2.OnEvent(app.TextEvent{Kind: app.TextInsert, Text: "始", CompositionPhase: text.CompositionResult})
	if err != nil || next2.Value != "初始" {
		t.Fatalf("w2 text event = %+v, err = %v", next2, err)
	}

	// Swap to Worker 3: composition identity must refresh, and stale w2 OnEvent must fail safely without error.
	editor3 := text.NewEditor("新")
	editor3.EnableTentativeComposition()
	w3 := startSwappableWorker(t, reloadwire.WorkerConfig{
		Window: reloadwire.WindowConfig{Title: "swap", Width: 240, Height: 120, HasTextInput: true},
		Paint:  func(*gfx.Canvas, gfx.Size) {},
		TextInput: func(ctx window.TextInputContext) *window.TextInput {
			if ctx.ID != fieldID {
				return nil
			}
			return &window.TextInput{Editor: editor3}
		},
	})
	defer w3.stop()

	if err := sup.swap(w3); err != nil {
		t.Fatalf("swap to w3: %v", err)
	}
	// Stale closure from w2 must not return an error that would terminate the host window.
	if staleState, staleErr := input2.OnEvent(app.TextEvent{Kind: app.TextInsert, Text: "ignored"}); staleErr != nil || staleState.Value != "初始" {
		t.Fatalf("stale OnEvent = %+v, err = %v", staleState, staleErr)
	}

	input3 := host.TextInput(app.TextInputContext{ID: fieldID})
	if input3 == nil || input3.State.Value != "新" || input3.State.CompositionIdentity == (text.CompositionIdentity{}) || input3.State.CompositionIdentity == input2.State.CompositionIdentity {
		t.Fatalf("w3 text input = %+v (previous owner = %+v)", input3, input2.State.CompositionIdentity)
	}
	next3, err := input3.OnEvent(app.TextEvent{Kind: app.TextInsert, Text: "文", CompositionPhase: text.CompositionResult})
	if err != nil || next3.Value != "新文" {
		t.Fatalf("w3 text event = %+v, err = %v", next3, err)
	}
}

func startSwappableWorker(t *testing.T, config reloadwire.WorkerConfig) *workerProcess {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	t.Setenv(reloadwire.AddressEnvironment, listener.Addr().String())
	t.Setenv(reloadwire.TokenEnvironment, "supervisor-swap")
	serveDone := make(chan error, 1)
	go func() { serveDone <- reloadwire.Serve(config) }()
	connection, err := listener.Accept()
	if err != nil {
		t.Fatal(err)
	}
	hello, client, err := reloadwire.Accept(connection, "supervisor-swap")
	if err != nil {
		t.Fatal(err)
	}
	return &workerProcess{client: client, config: hello.Config, wait: serveDone}
}
