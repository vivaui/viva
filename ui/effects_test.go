package ui_test

import (
	"context"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

// waitEffect draws until done holds, or fails the test: the work itself runs in
// another goroutine, so the paint that takes its result comes later.
func waitEffect(t *testing.T, draw func(), done func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !done() {
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for the effect")
		}
		draw()
		runtime.Gosched()
	}
}

func TestEffectRunsOncePerKeyAndTakesTheResult(t *testing.T) {
	var runs atomic.Int32
	state := ui.NewEffect[int, string](func(context.Context) (int, error) {
		runs.Add(1)
		return 7, nil
	})
	key := "a"
	var result int
	var took bool
	view := func() {
		ui.Effect(state, key)
		if value, err, ok := state.Take(); ok {
			result, took = value, true
			if err != nil {
				t.Errorf("unexpected error: %v", err)
			}
		}
	}
	page, canvas := ui.NewPage(ui.PageConfig{View: view}), benchCanvas()
	waitEffect(t, func() { drawPage(page, canvas, view) }, func() bool { return took })
	if result != 7 {
		t.Fatalf("result = %d, want 7", result)
	}
	if got := runs.Load(); got != 1 {
		t.Fatalf("runs = %d, want 1", got)
	}
	if _, _, ok := state.Take(); ok {
		t.Fatal("Take returned the result twice")
	}
	for i := 0; i < 5; i++ {
		drawPage(page, canvas, view)
	}
	if got := runs.Load(); got != 1 {
		t.Fatalf("the same key started %d runs, want 1", got)
	}
}

func TestEffectRestartsWhenTheKeyChanges(t *testing.T) {
	var starts, stopped atomic.Int32
	state := ui.NewEffect[int, int](func(ctx context.Context) (int, error) {
		starts.Add(1)
		<-ctx.Done()
		stopped.Add(1)
		return 0, ctx.Err()
	})
	key := 1
	view := func() { ui.Effect(state, key) }
	page, canvas := ui.NewPage(ui.PageConfig{View: view}), benchCanvas()
	draw := func() { drawPage(page, canvas, view) }
	waitEffect(t, draw, func() bool { return starts.Load() == 1 })

	key = 2
	draw()
	waitEffect(t, draw, func() bool { return starts.Load() == 2 && stopped.Load() == 1 })
}

func TestEffectKeyedRunGetsTheKeyItStartedFor(t *testing.T) {
	state := ui.NewEffectKeyed[string, string](func(_ context.Context, key string) (string, error) {
		return key, nil
	})
	key, result, took := "first", "", false
	view := func() {
		ui.Effect(state, key)
		if value, err, ok := state.Take(); ok {
			result, took = value, true
			if err != nil {
				t.Errorf("unexpected error: %v", err)
			}
		}
	}
	page, canvas := ui.NewPage(ui.PageConfig{View: view}), benchCanvas()
	draw := func() { drawPage(page, canvas, view) }
	waitEffect(t, draw, func() bool { return took })
	if result != "first" {
		t.Fatalf("result = %q, want the key %q", result, "first")
	}

	key, took = "second", false
	waitEffect(t, draw, func() bool { return took })
	if result != "second" {
		t.Fatalf("result = %q, want the key %q", result, "second")
	}
}

func TestSequentialEffectWaitsForTheCancelledRun(t *testing.T) {
	events := make(chan string, 4)
	releaseFirst, releaseSecond := make(chan struct{}), make(chan struct{})
	var firstStarted, secondStarted atomic.Bool
	state := ui.NewEffectKeyed[int, string](func(_ context.Context, key string) (int, error) {
		events <- key + " starts"
		if key == "first" {
			firstStarted.Store(true)
			<-releaseFirst
			events <- "first returned"
			return 100, nil // it returns a result even though its context was cancelled
		}
		secondStarted.Store(true)
		<-releaseSecond
		return 200, nil
	}).Sequential()

	key := "first"
	var results []int
	view := func() {
		ui.Effect(state, key)
		if value, _, ok := state.Take(); ok {
			results = append(results, value)
		}
	}
	page, canvas := ui.NewPage(ui.PageConfig{View: view}), benchCanvas()
	draw := func() { drawPage(page, canvas, view) }
	waitEffect(t, draw, func() bool { return firstStarted.Load() })

	key = "second"
	for range 4 {
		draw()
	}
	if secondStarted.Load() {
		t.Fatal("the second run started before the first returned")
	}

	close(releaseFirst)
	waitEffect(t, draw, func() bool { return secondStarted.Load() })
	draw() // the cancelled run's result would be taken here, while the second one runs
	if len(results) != 0 {
		t.Fatalf("the cancelled run published %v", results)
	}
	for i, want := range []string{"first starts", "first returned", "second starts"} {
		if got := <-events; got != want {
			t.Fatalf("event %d = %q, want %q", i, got, want)
		}
	}

	close(releaseSecond)
	waitEffect(t, draw, func() bool { return len(results) > 0 })
	if len(results) != 1 || results[0] != 200 {
		t.Fatalf("results = %v, want only the second run's 200", results)
	}
}

func TestEffectCancelsWhenItDisappearsAndStartsAgainWhenBack(t *testing.T) {
	var starts, stopped atomic.Int32
	state := ui.NewEffect[int, int](func(ctx context.Context) (int, error) {
		starts.Add(1)
		<-ctx.Done()
		stopped.Add(1)
		return 0, ctx.Err()
	})
	shown := true
	view := func() {
		if shown {
			ui.Effect(state, 1)
		}
	}
	page, canvas := ui.NewPage(ui.PageConfig{View: view}), benchCanvas()
	draw := func() { drawPage(page, canvas, view) }
	waitEffect(t, draw, func() bool { return starts.Load() == 1 })

	shown = false
	draw()
	waitEffect(t, draw, func() bool { return stopped.Load() == 1 })
	if got := starts.Load(); got != 1 {
		t.Fatalf("a hidden effect started %d runs, want 1", got)
	}

	shown = true
	draw()
	waitEffect(t, draw, func() bool { return starts.Load() == 2 })
}

func TestEffectCancelsWhenThePageCloses(t *testing.T) {
	var starts, stopped atomic.Int32
	state := ui.NewEffect[int, int](func(ctx context.Context) (int, error) {
		starts.Add(1)
		<-ctx.Done()
		stopped.Add(1)
		return 0, ctx.Err()
	})
	view := func() { ui.Effect(state, 1) }
	page, canvas := ui.NewPage(ui.PageConfig{View: view}), benchCanvas()
	draw := func() { drawPage(page, canvas, view) }

	var baseClosed bool
	config := desktop.Configure(page, app.Config{OnClosed: func() { baseClosed = true }})
	if config.Invalidator == nil {
		t.Fatal("Page.Config did not give the effects an Invalidator")
	}
	draw()
	waitEffect(t, draw, func() bool { return starts.Load() == 1 })

	config.OnClosed()
	waitEffect(t, draw, func() bool { return stopped.Load() == 1 })
	if !baseClosed {
		t.Fatal("the page's OnClosed did not run the application's")
	}
	draw()
	if got := starts.Load(); got != 1 {
		t.Fatalf("a closed page started %d runs, want 1", got)
	}
}

func TestEffectSteadyPaintAllocatesNothing(t *testing.T) {
	state := ui.NewEffect[int, int](func(ctx context.Context) (int, error) {
		<-ctx.Done()
		return 0, ctx.Err()
	})
	view := func() {
		ui.Effect(state, 1)
		ui.Text("steady")
	}
	page, canvas := ui.NewPage(ui.PageConfig{View: view}), benchCanvas()
	defer desktop.Configure(page, app.Config{}).OnClosed()
	draw := func() { drawPage(page, canvas, view) }
	for range 3 {
		draw()
	}
	if allocs := testing.AllocsPerRun(30, draw); allocs != 0 {
		t.Fatalf("a steady page with one effect allocates %v times", allocs)
	}
}

func TestPageCloseEndsItsEffects(t *testing.T) {
	var starts, stopped atomic.Int32
	state := ui.NewEffect[int, int](func(ctx context.Context) (int, error) {
		starts.Add(1)
		<-ctx.Done()
		stopped.Add(1)
		return 0, ctx.Err()
	})
	view := func() { ui.Effect(state, 1) }
	page, canvas := ui.NewPage(ui.PageConfig{View: view, Invalidator: new(app.Invalidator)}), benchCanvas()
	draw := func() { drawPage(page, canvas, view) }
	draw()
	waitEffect(t, draw, func() bool { return starts.Load() == 1 })

	page.Close()
	page.Close()
	waitEffect(t, draw, func() bool { return stopped.Load() == 1 })
	draw()
	if got := starts.Load(); got != 1 {
		t.Fatalf("a closed page started %d runs, want 1", got)
	}
}

func BenchmarkEffectSteadyPaint(b *testing.B) {
	state := ui.NewEffect[int, int](func(ctx context.Context) (int, error) {
		<-ctx.Done()
		return 0, ctx.Err()
	})
	view := func() {
		ui.Effect(state, 1)
		ui.Text("steady")
	}
	page, canvas := ui.NewPage(ui.PageConfig{View: view}), benchCanvas()
	draw := func() { drawPage(page, canvas, view) }
	draw()
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		draw()
	}
	b.StopTimer()
	page.Close()
}

func BenchmarkEffectRestart(b *testing.B) {
	state := ui.NewEffect[int, int](func(ctx context.Context) (int, error) {
		<-ctx.Done()
		return 0, ctx.Err()
	})
	key := 0
	view := func() { ui.Effect(state, key) }
	page, canvas := ui.NewPage(ui.PageConfig{View: view}), benchCanvas()
	draw := func() { drawPage(page, canvas, view) }
	draw()
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		key++
		draw()
	}
	b.StopTimer()
	page.Close()
}

func TestEffectInAMemoSurvivesSkippedDeclarations(t *testing.T) {
	var starts, stopped atomic.Int32
	state := ui.NewEffect[int, int](func(ctx context.Context) (int, error) {
		starts.Add(1)
		<-ctx.Done()
		stopped.Add(1)
		return 0, ctx.Err()
	})
	runs, show := 0, true
	view := func() {
		if show {
			ui.MemoOn(1, func() {
				runs++
				ui.Effect(state, 1)
			})
		}
	}
	page, canvas := ui.NewPage(ui.PageConfig{}), benchCanvas()
	defer page.Close()
	draw := func() { drawPage(page, canvas, view) }
	waitEffect(t, draw, func() bool { return starts.Load() == 1 })
	for range 8 {
		draw()
	}
	if runs != 1 || starts.Load() != 1 || stopped.Load() != 0 {
		t.Fatal("a skipped declaration restarted or cancelled its effect")
	}
	show = false
	waitEffect(t, draw, func() bool { return stopped.Load() == 1 })
	if len(page.GetEffects()) != 0 {
		t.Fatal("an unmounted effect kept its page registration")
	}
}

func TestEffectCannotBeDeclaredTwiceWithDifferentKeys(t *testing.T) {
	state := ui.NewEffect[int, int](func(ctx context.Context) (int, error) {
		<-ctx.Done()
		return 0, ctx.Err()
	})
	view := func() {
		ui.Effect(state, 1)
		ui.Effect(state, 2)
	}
	page, canvas := ui.NewPage(ui.PageConfig{View: view}), benchCanvas()
	defer func() {
		desktop.Configure(page, app.Config{}).OnClosed()
		recovered := recover()
		if recovered == nil || !strings.Contains(recovered.(string), "twice") {
			t.Fatalf("the second declaration did not panic: %v", recovered)
		}
	}()
	drawPage(page, canvas, view)
}

func TestEffectStateBelongsToOnePage(t *testing.T) {
	state := ui.NewEffect[int, int](func(ctx context.Context) (int, error) {
		<-ctx.Done()
		return 0, ctx.Err()
	})
	firstView := func() { ui.Effect(state, 1) }
	first, canvas := ui.NewPage(ui.PageConfig{View: firstView}), benchCanvas()
	drawPage(first, canvas, firstView)
	second := ui.NewPage(ui.PageConfig{View: firstView})
	defer func() {
		desktop.Configure(first, app.Config{}).OnClosed()
		desktop.Configure(second, app.Config{}).OnClosed()
		recovered := recover()
		if recovered == nil || !strings.Contains(recovered.(string), "one page") {
			t.Fatalf("the second page did not panic: %v", recovered)
		}
	}()
	drawPage(second, canvas, firstView)
}

func TestPageConfigInvalidatorCanBeGivenToAnEmbeddedPage(t *testing.T) {
	view := func() {}
	ours, base := new(app.Invalidator), new(app.Invalidator)
	page := ui.NewPage(ui.PageConfig{View: view, Invalidator: ours})
	if config := desktop.Configure(page, app.Config{Invalidator: base}); config.Invalidator != ours {
		t.Fatal("Page.Config did not use the page's Invalidator")
	}
}

func TestEffectNeedsAPageAndItsState(t *testing.T) {
	state := ui.NewEffect[int, int](func(context.Context) (int, error) { return 0, nil })
	var noState *ui.EffectState[int, int]
	page, canvas := ui.NewPage(ui.PageConfig{}), benchCanvas()
	for name, fn := range map[string]func(){
		"no page":       func() { ui.Effect(state, 1) },
		"no state":      func() { drawPage(page, canvas, func() { ui.Effect(noState, 1) }) },
		"nil run":       func() { ui.NewEffect[int, int](nil) },
		"nil keyed run": func() { ui.NewEffectKeyed[int, int](nil) },
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatal("did not panic")
				}
			}()
			fn()
		})
	}
}

// Cancel stops a run in flight from the application's own control, while the
// effect stays declared: the page cancels on its own when the effect disappears
// or the window closes, but a user-facing Cancel button has to reach the same
// path. The work sees its context done; a later declaration starts it again.
func TestEffectCancelStopsTheRunFromTheApplication(t *testing.T) {
	var starts, stopped atomic.Int32
	state := ui.NewEffect[int, int](func(ctx context.Context) (int, error) {
		starts.Add(1)
		<-ctx.Done()
		stopped.Add(1)
		return 0, ctx.Err()
	})
	view := func() { ui.Effect(state, 1) }
	page, canvas := ui.NewPage(ui.PageConfig{View: view}), benchCanvas()
	draw := func() { drawPage(page, canvas, view) }
	waitEffect(t, draw, func() bool { return starts.Load() == 1 })

	// Cancel stops the run in flight. It does not invalidate the window, so the
	// effect is not re-declared until the next draw; the work sees its context
	// done on its own.
	state.Cancel()
	deadline := time.Now().Add(2 * time.Second)
	for stopped.Load() == 0 && time.Now().Before(deadline) {
		runtime.Gosched()
	}
	if stopped.Load() != 1 {
		t.Fatalf("Cancel stopped %d runs, want 1", stopped.Load())
	}
	if got := starts.Load(); got != 1 {
		t.Fatalf("Cancel started %d runs, want 1", got)
	}
	// Cancel forgets the key and the result, so nothing is left to take.
	if _, _, ok := state.Take(); ok {
		t.Fatal("Cancel left a result to take")
	}

	// The effect is still declared, so the next paint starts the work again:
	// Cancel stops the run the user asked to stop, it does not retire the effect.
	draw()
	waitEffect(t, draw, func() bool { return starts.Load() == 2 })
}
