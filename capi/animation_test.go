//go:build darwin || linux

package capi_test

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/capi"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

const (
	animStatDraw = iota
	animStatAnimateCalls
	animStatCallbacks
	animStatTick
	animStatBadIdentity
	animStatBadDuration
	animStatBadElapsed
	animStatElapsedLog
	animStatLastAnimateStatus
	animStatLastDrawStatus
	animStatProbeNil
	animStatProbeTruncated
	animStatProbeOversized
	animStatProbeReserved
	animStatProbeNullCallback
	animStatProbeBadMode
	animStatProbeZeroDuration
	animStatProbeHugeDuration
	animStatStaleStatus
	animStatBulkOK
	animStatBulkLimit
	animStatBulkOther
)

func openAnimationLibrary(t *testing.T) library {
	t.Helper()
	if animationClientPath == "" {
		t.Fatal("animation client library was not built")
	}
	lib, err := openLibrary(animationClientPath)
	if err != nil {
		t.Fatalf("open animation client: %v", err)
	}
	t.Cleanup(lib.close)
	return lib
}

func animationCall(t *testing.T, lib library, name string, instance uintptr, a, b uint64) int32 {
	t.Helper()
	sym, err := lib.symbol(name)
	if err != nil {
		t.Fatalf("animation client symbol %s: %v", name, err)
	}
	return callPlugin(sym, instance, a, b)
}

func animationCall64(t *testing.T, lib library, name string, instance uintptr, a, b uint64) uint64 {
	t.Helper()
	sym, err := lib.symbol(name)
	if err != nil {
		t.Fatalf("animation client symbol %s: %v", name, err)
	}
	return callPlugin64(sym, instance, a, b)
}

func animationMust(t *testing.T, lib library, name string, slot *capi.Instance, a, b uint64) {
	t.Helper()
	if st := animationCall(t, lib, name, slot.InstancePointer(), a, b); st != 0 {
		t.Fatalf("%s: %s", name, capi.Status(st))
	}
}

func animationStat(t *testing.T, lib library, slot *capi.Instance, which uint32) int {
	t.Helper()
	return int(animationCall(t, lib, "viva_anim_stat", slot.InstancePointer(), uint64(which), 0))
}

func animationMount(t *testing.T, lib library, configure func(slot *capi.Instance)) *capi.Instance {
	t.Helper()
	slot, err := capi.Mount(lib.entry)
	if err != nil {
		t.Fatalf("Mount animation client: %v", err)
	}
	t.Cleanup(func() { _ = slot.Close() })
	if configure != nil {
		configure(slot)
	}
	return slot
}

// openAnimationView is openPageView with the canvas exposed so a test can
// reactivate the window, as the platform's activation handler does.
func openAnimationView(t *testing.T, view func()) (*app.Driver, *gfx.Canvas) {
	t.Helper()
	canvas := &gfx.Canvas{}
	page := ui.NewPage(ui.PageConfig{View: view})
	cfg := app.Config{
		Width:       520,
		Height:      420,
		Invalidator: new(app.Invalidator),
		OnActivate:  func() { canvas.SetWindowActive(true) },
		OnMinimize:  func(minimized bool) { canvas.SetWindowActive(!minimized) },
	}
	driver, err := app.NewDriver(desktop.Configure(page, cfg), canvas)
	if err != nil {
		t.Fatalf("NewDriver: %v", err)
	}
	t.Cleanup(driver.Close)
	return driver, canvas
}

// animationSetDuration configures the client's single animation before the
// first paint. mode is VIVA_ANIMATE_NEXT_FRAME or VIVA_ANIMATE_DURATION.
func configureAnimation(t *testing.T, lib library, slot *capi.Instance, mode uint32, duration time.Duration, version uint64) {
	t.Helper()
	animationMust(t, lib, "viva_anim_set_key", slot, 5, 0)
	animationMust(t, lib, "viva_anim_set_mode", slot, uint64(mode), uint64(duration))
	animationMust(t, lib, "viva_anim_set_version", slot, version, 0)
	animationMust(t, lib, "viva_anim_set_enabled", slot, 1, 0)
}

// goAnimation is the native Go scene with the same content and a Draw hook
// driving the same frame contract: one frame is requested to become armed,
// callbacks read canvas.Now() elapsed, update a content version and stop at
// duration. It is the reference the C plugin is compared with.
type goAnimation struct {
	duration  time.Duration
	version   uint64
	armed     bool
	started   bool
	start     time.Duration
	done      bool
	tick      int
	callbacks int
	elapsed   []time.Duration
	paints    int
}

func (a *goAnimation) scene() func() {
	return func() {
		ui.MemoOn(a.version, func() {
			ui.Column().Grow(1).Gap(8).Children(func() {
				ui.Text("Header")
				ui.Text(goTickLabel(a.tick))
				ui.Button("Anim button").AutoFocus()
			})
		}).Grow(1).Draw(a.paint)
		if !a.done {
			_ = ui.Canvas().Now()
		}
	}
}

func goTickLabel(tick int) string {
	const digits = "0123456789"
	if tick == 0 {
		return "Tick 0"
	}
	var buf [16]byte
	i := len(buf)
	for tick > 0 {
		i--
		buf[i] = digits[tick%10]
		tick /= 10
	}
	i -= 5
	copy(buf[i:], "Tick ")
	return string(buf[i:])
}

func (a *goAnimation) paint(d *ui.DrawContext) {
	if d == nil || d.Canvas == nil || !d.Canvas.WindowActive() {
		return
	}
	a.paints++
	if !a.armed {
		a.armed = true
		d.Canvas.RequestFrame()
		return
	}
	if a.done {
		return
	}
	now := d.Canvas.Now()
	if !a.started {
		a.started = true
		a.start = now
	}
	elapsed := now - a.start
	if elapsed < 0 {
		elapsed = 0
	}
	if elapsed >= a.duration {
		elapsed = a.duration
		a.done = true
	}
	a.tick++
	a.callbacks++
	a.elapsed = append(a.elapsed, elapsed)
	a.version++
	d.Canvas.RequestFrame()
}

// animCCallbacks reads the client's observed callback log and checks the
// callback invariants: owner/generation match, duration is the configured one
// and elapsed is monotonic and bounded by it.
func animCCallbacks(t *testing.T, lib library, slot *capi.Instance) (int, []time.Duration) {
	t.Helper()
	n := animationStat(t, lib, slot, animStatCallbacks)
	if got := animationStat(t, lib, slot, animStatBadIdentity); got != 0 {
		t.Fatalf("callback got a wrong owner/generation %d times", got)
	}
	if got := animationStat(t, lib, slot, animStatBadDuration); got != 0 {
		t.Fatalf("callback got a wrong duration %d times", got)
	}
	if got := animationStat(t, lib, slot, animStatBadElapsed); got != 0 {
		t.Fatalf("callback got a bad elapsed time %d times", got)
	}
	out := make([]time.Duration, n)
	for i := range out {
		out[i] = time.Duration(animationCall64(t, lib, "viva_anim_elapsed_at", slot.InstancePointer(), uint64(i), 0))
	}
	return n, out
}

func TestAnimationDurationMatchesGoReferenceAndStops(t *testing.T) {
	const duration = 50 * time.Millisecond
	lib := openAnimationLibrary(t)
	slot := animationMount(t, lib, func(slot *capi.Instance) {
		configureAnimation(t, lib, slot, 1, duration, 1)
	})
	hostStart := capi.Stats()
	cDriver := openPageView(t, func() {
		ui.Column().Fill().Pad(16).Gap(8).Children(func() { slot.View() })
	})
	goAnim := &goAnimation{duration: duration, version: 1}
	goDriver := openPageView(t, func() {
		ui.Column().Fill().Pad(16).Gap(8).Children(goAnim.scene())
	})

	cInit, goInit := cDriver.Snapshot(), goDriver.Snapshot()
	compareStyleSnapshots(t, cInit, goInit)
	cHit, goHit := hitOf(t, cInit, "Anim button"), hitOf(t, goInit, "Anim button")
	if cInit.Focused.IsZero() || cInit.Focused != cHit.ID {
		t.Fatalf("C autofocus identity = %v, button id = %v", cInit.Focused, cHit.ID)
	}
	if goInit.Focused.IsZero() || goInit.Focused != goHit.ID {
		t.Fatalf("Go autofocus identity = %v, button id = %v", goInit.Focused, goHit.ID)
	}
	if n := animationStat(t, lib, slot, animStatCallbacks); n != goAnim.callbacks {
		t.Fatalf("initial callbacks: C=%d Go=%d", n, goAnim.callbacks)
	}

	if err := cDriver.Advance(70 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if err := goDriver.Advance(70 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	compareStyleSnapshots(t, cDriver.Snapshot(), goDriver.Snapshot())
	cCount, cElapsed := animCCallbacks(t, lib, slot)
	if cCount < 2 {
		t.Fatalf("duration animation ran %d callbacks in 70ms, want several", cCount)
	}
	if cCount != goAnim.callbacks {
		t.Fatalf("C callbacks = %d, Go callbacks = %d", cCount, goAnim.callbacks)
	}
	if len(cElapsed) != len(goAnim.elapsed) {
		t.Fatalf("C elapsed = %v, Go elapsed = %v", cElapsed, goAnim.elapsed)
	}
	last := time.Duration(0)
	for i := range cElapsed {
		if cElapsed[i] != goAnim.elapsed[i] {
			t.Fatalf("elapsed[%d]: C=%v Go=%v", i, cElapsed[i], goAnim.elapsed[i])
		}
		if cElapsed[i] < last {
			t.Fatalf("elapsed decreased at %d: %v after %v", i, cElapsed[i], last)
		}
		last = cElapsed[i]
	}
	if cElapsed[len(cElapsed)-1] != duration {
		t.Fatalf("last callback elapsed = %v, want %v", last, duration)
	}
	if hostRun := capi.Stats().AnimateCallbacks - hostStart.AnimateCallbacks; hostRun != int64(cCount) {
		t.Fatalf("host animate callbacks %d != client callbacks %d (a callback may not have reached its user)", hostRun, cCount)
	}
	if goTick := goAnim.tick; !hasLabel(cDriver.Snapshot(), goTickLabel(goTick)) {
		t.Fatalf("C labels %v missing final %q", labels(cDriver.Snapshot()), goTickLabel(goTick))
	}

	// Once duration has elapsed neither implementation asks for further
	// frames nor calls callbacks, including explicit host repaints.
	before := capi.Stats()
	settled := cDriver.Snapshot()
	for i := 0; i < 3; i++ {
		if err := cDriver.Paint(); err != nil {
			t.Fatal(err)
		}
	}
	if err := cDriver.Advance(500 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if err := goDriver.Advance(500 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if cDriver.Transitioning() || goDriver.Transitioning() {
		t.Fatalf("a finished animation still asks for frames: C=%v Go=%v", cDriver.Transitioning(), goDriver.Transitioning())
	}
	after := capi.Stats()
	if got := after.AnimateCallbacks - before.AnimateCallbacks; got != 0 {
		t.Fatalf("finished animation ran %d callbacks after stopping", got)
	}
	if got := after.AnimateCallbacks - hostStart.AnimateCallbacks; got != int64(cCount) {
		t.Fatalf("host callbacks %d != client callbacks %d after settling", got, cCount)
	}
	if got := animationStat(t, lib, slot, animStatCallbacks); got != cCount {
		t.Fatalf("client callbacks changed after stopping: %d -> %d", cCount, got)
	}
	compareStyleSnapshots(t, settled, cDriver.Snapshot())
}

func TestAnimationNextFrameRunsOnceAndVersionRearms(t *testing.T) {
	lib := openAnimationLibrary(t)
	slot := animationMount(t, lib, func(slot *capi.Instance) {
		configureAnimation(t, lib, slot, 0, 0, 10)
	})
	driver := openPageView(t, func() {
		ui.Column().Fill().Pad(16).Gap(8).Children(func() { slot.View() })
	})
	if n := animationStat(t, lib, slot, animStatCallbacks); n > 1 {
		t.Fatalf("initial paint ran %d next-frame callbacks, want at most 1", n)
	}
	if err := driver.Advance(30 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	n, elapsed := animCCallbacks(t, lib, slot)
	if n != 1 {
		t.Fatalf("next-frame animation ran %d callbacks, want 1", n)
	}
	if len(elapsed) != 1 || elapsed[0] != 0 {
		t.Fatalf("next-frame elapsed = %v, want [0]", elapsed)
	}
	// Same version, version unchanged: repaints and time never arm it again.
	before := capi.Stats()
	for i := 0; i < 3; i++ {
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
	}
	if err := driver.Advance(200 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	after := capi.Stats()
	if got := after.AnimateCallbacks - before.AnimateCallbacks; got != 0 {
		t.Fatalf("one-shot animation ran %d more callbacks, want 0", got)
	}
	if got := animationStat(t, lib, slot, animStatCallbacks); got != 1 {
		t.Fatalf("client callbacks = %d, want 1", got)
	}
	// A new version starts a fresh next-frame callback.
	animationMust(t, lib, "viva_anim_set_version", slot, 11, 0)
	slot.Invalidate()
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if n := animationStat(t, lib, slot, animStatCallbacks); n != 1 {
		t.Fatalf("rearmed animation fired during its declaring paint: %d callbacks", n)
	}
	if err := driver.Advance(30 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	n, elapsed = animCCallbacks(t, lib, slot)
	if n != 2 || elapsed[1] != 0 {
		t.Fatalf("rearmed animation callbacks=%d elapsed=%v, want 2 with second 0", n, elapsed)
	}
}

func TestAnimationHiddenAndInactiveDoNotWake(t *testing.T) {
	t.Run("hidden element", func(t *testing.T) {
		lib := openAnimationLibrary(t)
		slot := animationMount(t, lib, func(slot *capi.Instance) {
			configureAnimation(t, lib, slot, 0, 0, 1)
		})
		show := false
		driver := openPageView(t, func() {
			ui.Column().Fill().Children(func() {
				if show {
					slot.View()
					return
				}
				ui.Column().Hide().Children(func() { slot.View() })
			})
		})
		if got := animationStat(t, lib, slot, animStatDraw); got != 1 {
			t.Fatalf("hidden declaration drew plugin %d times, want 1", got)
		}
		if got := animationStat(t, lib, slot, animStatCallbacks); got != 0 {
			t.Fatalf("hidden slot ran %d callbacks on initial paint", got)
		}
		before := capi.Stats()
		if err := driver.Advance(500 * time.Millisecond); err != nil {
			t.Fatal(err)
		}
		after := capi.Stats()
		if got := after.AnimateCallbacks - before.AnimateCallbacks; got != 0 {
			t.Fatalf("hidden slot ran %d callbacks while advancing", got)
		}
		if got := after.PluginDraw - before.PluginDraw; got != 0 {
			t.Fatalf("hidden slot was woken to draw %d times", got)
		}
		show = true
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		if n := animationStat(t, lib, slot, animStatCallbacks); n > 1 {
			t.Fatalf("showing slot ran %d next-frame callbacks during one paint", n)
		}
		if err := driver.Advance(30 * time.Millisecond); err != nil {
			t.Fatal(err)
		}
		if n := animationStat(t, lib, slot, animStatCallbacks); n != 1 {
			t.Fatalf("shown slot ran %d next-frame callbacks, want 1", n)
		}
	})

	t.Run("inactive window", func(t *testing.T) {
		lib := openAnimationLibrary(t)
		slot := animationMount(t, lib, func(slot *capi.Instance) {
			configureAnimation(t, lib, slot, 0, 0, 1)
		})
		driver, _ := openAnimationView(t, func() {
			ui.Column().Fill().Children(func() { slot.View() })
		})
		baseline := animationStat(t, lib, slot, animStatCallbacks)
		// Queue a fresh next-frame animation and deactivate before its frame.
		animationMust(t, lib, "viva_anim_set_version", slot, 2, 0)
		slot.Invalidate()
		if err := driver.DeactivateWindow(); err != nil {
			t.Fatal(err)
		}
		if got := animationStat(t, lib, slot, animStatCallbacks); got != baseline {
			t.Fatalf("deactivation paint ran a callback: %d -> %d", baseline, got)
		}
		before := capi.Stats()
		if err := driver.Advance(200 * time.Millisecond); err != nil {
			t.Fatal(err)
		}
		after := capi.Stats()
		if got := after.AnimateCallbacks - before.AnimateCallbacks; got != 0 {
			t.Fatalf("inactive window ran %d animation callbacks", got)
		}
		if got := animationStat(t, lib, slot, animStatCallbacks); got != baseline {
			t.Fatalf("inactive window client callbacks %d -> %d", baseline, got)
		}
		if err := driver.ActivateWindow(); err != nil {
			t.Fatal(err)
		}
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		if err := driver.Advance(30 * time.Millisecond); err != nil {
			t.Fatal(err)
		}
		if got := animationStat(t, lib, slot, animStatCallbacks); got != baseline+1 {
			t.Fatalf("reactivated window client callbacks = %d, want %d", got, baseline+1)
		}
	})

	t.Run("minimized window", func(t *testing.T) {
		lib := openAnimationLibrary(t)
		slot := animationMount(t, lib, func(slot *capi.Instance) {
			configureAnimation(t, lib, slot, 0, 0, 1)
		})
		driver, _ := openAnimationView(t, func() {
			ui.Column().Fill().Children(func() { slot.View() })
		})
		baseline := animationStat(t, lib, slot, animStatCallbacks)
		animationMust(t, lib, "viva_anim_set_version", slot, 2, 0)
		slot.Invalidate()
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		if got := animationStat(t, lib, slot, animStatCallbacks); got != baseline {
			t.Fatalf("queued next-frame callback ran during its declaring paint: %d -> %d", baseline, got)
		}
		if err := driver.SetMinimized(true); err != nil {
			t.Fatal(err)
		}
		if !driver.Minimized() {
			t.Fatal("driver did not report minimized")
		}
		before := capi.Stats()
		if err := driver.Advance(200 * time.Millisecond); err != nil {
			t.Fatal(err)
		}
		after := capi.Stats()
		if got := after.AnimateCallbacks - before.AnimateCallbacks; got != 0 {
			t.Fatalf("minimized window ran %d callbacks", got)
		}
		if got := animationStat(t, lib, slot, animStatCallbacks); got != baseline {
			t.Fatalf("minimized window client callbacks %d -> %d", baseline, got)
		}
		if err := driver.SetMinimized(false); err != nil {
			t.Fatal(err)
		}
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		if err := driver.Advance(30 * time.Millisecond); err != nil {
			t.Fatal(err)
		}
		if got := animationStat(t, lib, slot, animStatCallbacks); got != baseline+1 {
			t.Fatalf("restored window client callbacks = %d, want %d", got, baseline+1)
		}
	})

	t.Run("culled slot", func(t *testing.T) {
		lib := openAnimationLibrary(t)
		slot := animationMount(t, lib, func(slot *capi.Instance) {
			configureAnimation(t, lib, slot, 0, 0, 1)
		})
		driver := openPageView(t, func() {
			ui.Column().Fill().Clip().Children(func() {
				ui.Column().Height(600).Children(func() {
					ui.Text("Above the viewport")
				})
				ui.Column().Children(func() { slot.View() })
			})
		})
		if got := animationStat(t, lib, slot, animStatDraw); got != 1 {
			t.Fatalf("culled slot declared %d times, want 1", got)
		}
		before := capi.Stats()
		if err := driver.Advance(200 * time.Millisecond); err != nil {
			t.Fatal(err)
		}
		after := capi.Stats()
		if got := after.AnimateCallbacks - before.AnimateCallbacks; got != 0 {
			t.Fatalf("culled slot ran %d callbacks", got)
		}
		if got := after.PluginDraw - before.PluginDraw; got != 0 {
			t.Fatalf("culled slot was woken to declare %d times", got)
		}
		if got := animationStat(t, lib, slot, animStatCallbacks); got != 0 {
			t.Fatalf("culled slot client callbacks = %d, want 0", got)
		}
	})
}

func TestAnimationDisableCancelsDrainsAndIsIdempotent(t *testing.T) {
	lib := openAnimationLibrary(t)
	slot := animationMount(t, lib, func(slot *capi.Instance) {
		configureAnimation(t, lib, slot, 1, 100*time.Millisecond, 1)
	})
	var wakes atomic.Int32
	slot.Wake = func() { wakes.Add(1) }
	driver := openPageView(t, func() {
		ui.Column().Fill().Pad(16).Gap(8).Children(func() { slot.View() })
	})
	if err := driver.Advance(20 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if n := animationStat(t, lib, slot, animStatCallbacks); n == 0 {
		t.Fatal("animation had no callback before disable")
	}
	before := capi.Stats()
	if err := slot.Disable(); err != nil {
		t.Fatalf("Disable: %v", err)
	}
	after := capi.Stats()
	if got := after.AnimateCallbacks - before.AnimateCallbacks; got != 0 {
		t.Fatalf("Disable ran %d callbacks instead of draining them", got)
	}
	if got := after.AnimateCancelled - before.AnimateCancelled; got != 1 {
		t.Fatalf("Disable cancelled %d pending animations, want 1", got)
	}
	if err := slot.Disable(); err != nil {
		t.Fatalf("second Disable: %v", err)
	}
	wakes.Store(0)
	slot.Invalidate()
	if got := wakes.Load(); got != 0 {
		t.Fatalf("disabled slot Invalidate woke the host %d times", got)
	}
	before = capi.Stats()
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if err := driver.Advance(300 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	after = capi.Stats()
	if got := after.AnimateCallbacks - before.AnimateCallbacks; got != 0 {
		t.Fatalf("disabled animation ran %d callbacks", got)
	}
	if got := after.Animate - before.Animate; got != 0 {
		t.Fatalf("disabled slot registered %d animations", got)
	}
	if got := after.PluginDraw - before.PluginDraw; got != 0 {
		t.Fatalf("disabled slot drew %d times", got)
	}
	if err := slot.Close(); err != nil {
		t.Fatalf("Close after Disable: %v", err)
	}
	if err := slot.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
}

func TestAnimationUndeclaredCancels(t *testing.T) {
	lib := openAnimationLibrary(t)
	slot := animationMount(t, lib, func(slot *capi.Instance) {
		configureAnimation(t, lib, slot, 1, 100*time.Millisecond, 1)
	})
	driver := openPageView(t, func() {
		ui.Column().Fill().Pad(16).Gap(8).Children(func() { slot.View() })
	})
	if err := driver.Advance(20 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	before := capi.Stats()
	animationMust(t, lib, "viva_anim_set_enabled", slot, 0, 0)
	slot.Invalidate()
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	after := capi.Stats()
	if got := after.AnimateCancelled - before.AnimateCancelled; got != 1 {
		t.Fatalf("undeclaring animation cancelled %d entries, want 1", got)
	}
	before = capi.Stats()
	if err := driver.Advance(300 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	after = capi.Stats()
	if got := after.AnimateCallbacks - before.AnimateCallbacks; got != 0 {
		t.Fatalf("undeclared animation ran %d callbacks", got)
	}
}

func TestAnimationVersionChangeCancelsPendingAndRestarts(t *testing.T) {
	lib := openAnimationLibrary(t)
	slot := animationMount(t, lib, func(slot *capi.Instance) {
		configureAnimation(t, lib, slot, 1, 100*time.Millisecond, 1)
	})
	driver := openPageView(t, func() {
		ui.Column().Fill().Pad(16).Gap(8).Children(func() { slot.View() })
	})
	if err := driver.Advance(20 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	first := animationStat(t, lib, slot, animStatCallbacks)
	if first == 0 {
		t.Fatal("duration animation did not run before version change")
	}
	before := capi.Stats()
	animationMust(t, lib, "viva_anim_set_version", slot, 2, 0)
	slot.Invalidate()
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if got := animationStat(t, lib, slot, animStatCallbacks); got != first {
		t.Fatalf("new version ran %d callbacks during its declaring paint", got-first)
	}
	after := capi.Stats()
	if got := after.AnimateCancelled - before.AnimateCancelled; got != 1 {
		t.Fatalf("version change cancelled %d pending animations, want 1", got)
	}
	if err := driver.Advance(20 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if got := animationStat(t, lib, slot, animStatCallbacks); got <= first {
		t.Fatalf("new version ran no callbacks: %d", got)
	}
	last := time.Duration(animationCall64(t, lib, "viva_anim_last_elapsed", slot.InstancePointer(), 0, 0))
	if last >= 50*time.Millisecond {
		t.Fatalf("new version kept the old progress: last elapsed %v", last)
	}
}

// TestAnimationPerSlotLimitBoundsAndRelease checks the hard per-slot entry
// cap: exactly 256 keys are accepted, a new key at capacity returns LIMIT
// without stopping updates of existing keys, pruning one key frees one slot,
// and Disable cancels all pending entries and Enable starts with fresh capacity.
func TestAnimationPerSlotLimitBoundsAndRelease(t *testing.T) {
	const (
		animationLimit = 256
		firstKey       = 1000
		skipKey        = firstKey + animationLimit - 1
	)
	lib := openAnimationLibrary(t)
	slot := animationMount(t, lib, func(slot *capi.Instance) {
		animationMust(t, lib, "viva_anim_set_mode", slot, 1, uint64(time.Hour))
		animationMust(t, lib, "viva_anim_set_version", slot, 1, 0)
		animationMust(t, lib, "viva_anim_set_bulk", slot, firstKey, animationLimit)
	})
	driver := openPageView(t, func() {
		ui.Column().Fill().Pad(16).Gap(8).Children(func() { slot.View() })
	})
	checkBulk := func(ok, limit int) {
		t.Helper()
		if got := animationStat(t, lib, slot, animStatBulkOK); got != ok {
			t.Fatalf("bulk accepted %d animations, want %d", got, ok)
		}
		if got := animationStat(t, lib, slot, animStatBulkLimit); got != limit {
			t.Fatalf("bulk got LIMIT %d times, want %d", got, limit)
		}
		if got := animationStat(t, lib, slot, animStatBulkOther); got != 0 {
			t.Fatalf("bulk got %d other failures", got)
		}
		for _, which := range []uint32{animStatBadIdentity, animStatBadDuration, animStatBadElapsed} {
			if got := animationStat(t, lib, slot, which); got != 0 {
				t.Fatalf("animation callback invariant %d failed %d times", which, got)
			}
		}
	}
	checkBulk(animationLimit, 0)

	paint := func() (capi.Counters, capi.Counters) {
		t.Helper()
		slot.Invalidate()
		before := capi.Stats()
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		after := capi.Stats()
		if got := after.PluginDraw - before.PluginDraw; got != 1 {
			t.Fatalf("paint declared the plugin %d times, want 1", got)
		}
		if got := animationStat(t, lib, slot, animStatLastDrawStatus); got != 0 {
			t.Fatalf("plugin draw status = %s", capi.Status(int32(got)))
		}
		return before, after
	}

	// At capacity, existing keys refresh and a new key gets LIMIT; the draw
	// still succeeds and no existing entry is cancelled.
	animationMust(t, lib, "viva_anim_set_bulk", slot, firstKey, animationLimit+1)
	before, after := paint()
	checkBulk(animationLimit, 1)
	if got := animationStat(t, lib, slot, animStatLastAnimateStatus); got != int(capi.StatusLimit) {
		t.Fatalf("new key at capacity returned %s, want LIMIT", capi.Status(int32(got)))
	}
	if got := after.Animate - before.Animate; got != animationLimit {
		t.Fatalf("accepted animate declarations = %d, want %d", got, animationLimit)
	}
	if got := after.RejectedLimit - before.RejectedLimit; got != 1 {
		t.Fatalf("RejectedLimit delta = %d, want 1", got)
	}
	if got := after.AnimateCancelled - before.AnimateCancelled; got != 0 {
		t.Fatalf("LIMIT cancelled %d existing animations", got)
	}
	if got := after.CallsAfterStop - before.CallsAfterStop; got != 0 {
		t.Fatalf("LIMIT counted %d stopped calls", got)
	}

	// Omitting one key prunes it after a successful draw and frees capacity.
	animationMust(t, lib, "viva_anim_set_bulk", slot, firstKey, animationLimit)
	animationMust(t, lib, "viva_anim_set_bulk_skip", slot, skipKey, 0)
	before, after = paint()
	checkBulk(animationLimit-1, 0)
	if got := after.Animate - before.Animate; got != animationLimit-1 {
		t.Fatalf("pruning draw accepted %d animations, want %d", got, animationLimit-1)
	}
	if got := after.AnimateCancelled - before.AnimateCancelled; got != 1 {
		t.Fatalf("pruning cancelled %d pending animations, want 1", got)
	}

	// The freed slot admits one new key while the surviving keys still update.
	animationMust(t, lib, "viva_anim_set_bulk", slot, firstKey, animationLimit+1)
	before, after = paint()
	checkBulk(animationLimit, 0)
	if got := after.Animate - before.Animate; got != animationLimit {
		t.Fatalf("recovery draw accepted %d animations, want %d", got, animationLimit)
	}
	if got := after.RejectedLimit - before.RejectedLimit; got != 0 {
		t.Fatalf("recovery draw got %d LIMIT refusals", got)
	}
	if got := after.AnimateCancelled - before.AnimateCancelled; got != 0 {
		t.Fatalf("recovery draw cancelled %d animations", got)
	}

	// Capacity is full again: the next new key is refused.
	animationMust(t, lib, "viva_anim_set_bulk", slot, firstKey, animationLimit+2)
	before, after = paint()
	checkBulk(animationLimit, 1)
	if got := after.RejectedLimit - before.RejectedLimit; got != 1 {
		t.Fatalf("refilled slot RejectedLimit delta = %d, want 1", got)
	}

	// Disable drops all pending entries before stop/destroy and counts them.
	animationMust(t, lib, "viva_anim_set_bulk_skip", slot, 0, 0)
	before = capi.Stats()
	if err := slot.Disable(); err != nil {
		t.Fatalf("Disable: %v", err)
	}
	after = capi.Stats()
	if got := after.AnimateCancelled - before.AnimateCancelled; got != animationLimit {
		t.Fatalf("Disable cancelled %d animations, want %d", got, animationLimit)
	}
	if got := after.AnimateCallbacks - before.AnimateCallbacks; got != 0 {
		t.Fatalf("Disable ran %d callbacks", got)
	}

	// Re-entering through Enable allocates a fresh instance and fresh capacity.
	if err := slot.Enable(); err != nil {
		t.Fatalf("Enable: %v", err)
	}
	animationMust(t, lib, "viva_anim_set_mode", slot, 1, uint64(time.Hour))
	animationMust(t, lib, "viva_anim_set_version", slot, 1, 0)
	animationMust(t, lib, "viva_anim_set_bulk", slot, 5000, animationLimit)
	before, after = paint()
	checkBulk(animationLimit, 0)
	if got := after.Animate - before.Animate; got != animationLimit {
		t.Fatalf("re-enabled slot accepted %d animations, want %d", got, animationLimit)
	}
	if got := after.AnimateCancelled - before.AnimateCancelled; got != 0 {
		t.Fatalf("re-enabled slot cancelled %d animations", got)
	}
}

func TestAnimationRejectsInvalidArgsAndStaleCtx(t *testing.T) {
	lib := openAnimationLibrary(t)
	slot := animationMount(t, lib, func(slot *capi.Instance) {
		animationMust(t, lib, "viva_anim_set_probe", slot, 1, 0)
	})
	before := capi.Stats()
	driver := openPageView(t, func() {
		ui.Column().Fill().Pad(16).Gap(8).Children(func() { slot.View() })
	})
	for _, tc := range []struct {
		which uint32
		name  string
	}{
		{animStatProbeNil, "nil args"},
		{animStatProbeTruncated, "truncated size"},
		{animStatProbeOversized, "oversized size"},
		{animStatProbeReserved, "non-zero reserved"},
		{animStatProbeNullCallback, "null callback"},
		{animStatProbeBadMode, "invalid mode"},
		{animStatProbeZeroDuration, "zero duration"},
		{animStatProbeHugeDuration, "duration over int64"},
	} {
		if got := animationStat(t, lib, slot, tc.which); got != int(capi.StatusInvalidArg) {
			t.Fatalf("%s probe = %s, want %s", tc.name, capi.Status(int32(got)), capi.StatusInvalidArg)
		}
	}
	if got := animationStat(t, lib, slot, animStatLastDrawStatus); got != 0 {
		t.Fatalf("root draw after invalid animation probes = %s, want OK", capi.Status(int32(got)))
	}
	if !hasLabel(driver.Snapshot(), "Anim button") {
		t.Fatalf("root scene missing after invalid probes: %v", labels(driver.Snapshot()))
	}
	if got := animationCall(t, lib, "viva_anim_stale_animate", slot.InstancePointer(), 0, 0); got != int32(capi.StatusStaleCtx) {
		t.Fatalf("stale context animate = %s, want %s", capi.Status(got), capi.StatusStaleCtx)
	}
	if got := animationStat(t, lib, slot, animStatStaleStatus); got != int(capi.StatusStaleCtx) {
		t.Fatalf("recorded stale animate = %s, want %s", capi.Status(int32(got)), capi.StatusStaleCtx)
	}
	if got := capi.Stats().Animate - before.Animate; got != 0 {
		t.Fatalf("invalid or stale animation calls registered %d animations", got)
	}
}
