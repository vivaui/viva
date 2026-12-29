package linux

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"sync"
	"testing"

	"github.com/ebitengine/purego"
)

func TestMonospaceFamiliesConcurrentWithTextRendering(t *testing.T) {
	// 原生库崩溃不可 recover，用子进程保护其余测试。
	const probeEnv = "VIVA_TEST_CONCURRENT_FONT_SCAN"
	if os.Getenv(probeEnv) != "1" {
		command := exec.Command(os.Args[0], "-test.run=^TestMonospaceFamiliesConcurrentWithTextRendering$", "-test.timeout=90s", "-test.v")
		command.Env = append(os.Environ(), probeEnv+"=1")
		if output, err := command.CombinedOutput(); err != nil {
			t.Fatalf("concurrent font scan: %v\n%s", err, output)
		}
		return
	}

	// 模拟固定在窗口线程上的界面渲染和未绑定线程的后台字体扫描。
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	engine, err := newTextEngine()
	if err != nil {
		t.Skipf("Pango unavailable: %v", err)
	}
	defer engine.close()
	if len(FontFamilies()) == 0 {
		t.Skip("no installed fonts")
	}
	var workers sync.WaitGroup
	start := make(chan struct{})
	for worker := 0; worker < 4; worker++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			<-start
			for iteration := 0; iteration < 10; iteration++ {
				families := MonospaceFamilies()
				if len(families) == 0 {
					t.Error("concurrent scan returned no monospace fonts")
					return
				}
			}
		}()
	}
	close(start)
	for iteration := 0; iteration < 5000; iteration++ {
		width := engine.Width(fmt.Sprintf("Motty font scan %d", iteration), 14, 0)
		if width <= 0 {
			t.Errorf("text width = %v, want a positive width", width)
			break
		}
	}
	workers.Wait()
}

func TestFontScanServicesOwnIndependentFontMaps(t *testing.T) {
	first, err := newFontScanTextServices()
	if err != nil {
		t.Skipf("PangoFT2 unavailable: %v", err)
	}
	defer first.close()
	second, err := newFontScanTextServices()
	if err != nil {
		t.Fatal(err)
	}
	defer second.close()
	var contextFontMap func(uintptr) uintptr
	purego.RegisterLibFunc(&contextFontMap, first.pango, "pango_context_get_font_map")
	firstMap, secondMap := contextFontMap(first.context), contextFontMap(second.context)
	if firstMap == 0 || secondMap == 0 || firstMap == secondMap {
		t.Fatalf("font scans must own distinct font maps: %x, %x", firstMap, secondMap)
	}
	// A machine without a monospace alias cannot measure either map; that is the
	// environment, not the isolation under test.
	if !familyMeasuresMono(first, "monospace") {
		t.Skip("no measurable monospace family installed")
	}
	if !familyMeasuresMono(second, "monospace") {
		t.Fatal("an isolated font map must measure the same family as the first")
	}
}

func TestMonospaceFamiliesConcurrentWithFontRegistration(t *testing.T) {
	// 原生库崩溃不可 recover，用子进程保护其余测试。
	const probeEnv = "VIVA_TEST_CONCURRENT_FONT_REGISTER"
	if os.Getenv(probeEnv) != "1" {
		command := exec.Command(os.Args[0], "-test.run=^TestMonospaceFamiliesConcurrentWithFontRegistration$", "-test.timeout=120s", "-test.v")
		command.Env = append(os.Environ(), probeEnv+"=1")
		if output, err := command.CombinedOutput(); err != nil {
			t.Fatalf("concurrent font registration: %v\n%s", err, output)
		}
		return
	}

	// 模拟窗口线程注册随包字体、后台字体选择器同时枚举等宽字体。
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	engine, err := newTextEngine()
	if err != nil {
		t.Skipf("Pango unavailable: %v", err)
	}
	defer engine.close()
	if len(FontFamilies()) == 0 {
		t.Skip("no installed fonts")
	}
	var workers sync.WaitGroup
	start := make(chan struct{})
	for worker := 0; worker < 4; worker++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			<-start
			for iteration := 0; iteration < 8; iteration++ {
				if len(MonospaceFamilies()) == 0 {
					t.Error("concurrent scan returned no monospace fonts")
					return
				}
			}
		}()
	}
	close(start)
	var registerErr error
	for iteration := 0; iteration < 40; iteration++ {
		_, unregister, err := engine.RegisterFont(testIconsFont)
		if err != nil {
			registerErr = err
			break
		}
		unregister()
	}
	workers.Wait()
	if registerErr != nil {
		t.Fatalf("register the test font: %v", registerErr)
	}
}

func TestFontChangeInvalidatesEngineMapAcrossThreads(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	engine, err := newTextEngine()
	if err != nil {
		t.Skipf("Pango unavailable: %v", err)
	}
	defer engine.close()
	want := engine.services.contextFontMap(engine.services.context)
	if want == engine.services.fontMapGetDefault() {
		t.Fatal("engine shares the renderer's thread-local map")
	}
	var notified uintptr
	app := fontConfigApp{configChanged: func(m uintptr) { notified = m }}
	done := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		done <- engine.changeFonts(&app, func() error { return nil })
	}()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if notified == 0 || notified != want {
		t.Fatalf("notified map %x, engine uses %x", notified, want)
	}
}

func TestLiveRendererObservesFontChangesOnAnotherThread(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	services, err := newTextServices()
	if err != nil {
		t.Skipf("Pango unavailable: %v", err)
	}
	defer services.close()
	// Warm the renderer before adding a font. One glyph has a known
	// advance with the test font and a different one with the fallback.
	width := func() float32 {
		m, err := services.configureMonoText(testIcon, "Viva Test Icons", 20, 400, false)
		if err != nil {
			t.Fatal(err)
		}
		return m.Width
	}
	before := width()
	registered := make(chan error, 1)
	remove := make(chan struct{})
	done := make(chan struct{})
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		defer close(done)
		engine, err := newTextEngine()
		if err != nil {
			registered <- err
			return
		}
		defer engine.close()
		_, unregister, err := engine.RegisterFont(testIconsFont)
		registered <- err
		if err != nil {
			return
		}
		<-remove
		unregister()
	}()
	if err := <-registered; err != nil {
		t.Fatal(err)
	}
	during := func() float32 {
		defer func() { close(remove); <-done }()
		services.useFonts(systemFonts())
		return width()
	}()
	services.useFonts(systemFonts())
	after := width()
	if during == before || after != before {
		t.Fatalf("renderer widths before %v during %v after %v", before, during, after)
	}
}
