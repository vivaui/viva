package linux

import (
	"errors"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/ebitengine/purego"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/fontfile"
)

// fontConfigApp is fontconfig's application font set and Pango's way of being told it changed.
// Fontconfig can add a file to the set but not take one away, so a removal clears the set and adds
// the files that remain.
type fontConfigApp struct {
	addFile       func(config uintptr, path *byte) int32
	clear         func(config uintptr)
	configChanged func(fontMap uintptr)
}

var (
	fontApp     fontConfigApp
	fontAppErr  error
	fontAppOnce sync.Once
	fonts       fontfile.Registry
	// fontFiles are the files in the application set, in the order they were added. Guarded by
	// the engine's lock.
	fontFiles []string
)

func loadFontConfigApp() (*fontConfigApp, error) {
	fontAppOnce.Do(func() {
		config, err := purego.Dlopen("libfontconfig.so.1", purego.RTLD_NOW|purego.RTLD_LOCAL)
		if err != nil {
			fontAppErr = fmt.Errorf("linux: load fontconfig: %w", err)
			return
		}
		pangoFT, err := purego.Dlopen("libpangoft2-1.0.so.0", purego.RTLD_NOW|purego.RTLD_LOCAL)
		if err != nil {
			fontAppErr = fmt.Errorf("linux: load Pango's fontconfig font map: %w", err)
			return
		}
		purego.RegisterLibFunc(&fontApp.addFile, config, "FcConfigAppFontAddFile")
		purego.RegisterLibFunc(&fontApp.clear, config, "FcConfigAppFontClear")
		purego.RegisterLibFunc(&fontApp.configChanged, pangoFT, "pango_fc_font_map_config_changed")
	})
	return &fontApp, fontAppErr
}

var _ gfx.FontRegistrar = (*textEngine)(nil)

// RegisterFont implements gfx.FontRegistrar: the font joins fontconfig's application fonts, which
// only this process sees, and Pango is told its font set changed.
func (engine *textEngine) RegisterFont(data []byte) (string, func(), error) {
	app, err := loadFontConfigApp()
	if err != nil {
		return "", nil, err
	}
	family, unregister, err := fonts.Register(data, func(path string) error {
		return engine.changeFonts(app, func() error {
			name := append([]byte(path), 0)
			if app.addFile(0, &name[0]) == 0 {
				return errors.New("fontconfig refused the font")
			}
			fontFiles = append(fontFiles, path)
			return nil
		})
	}, func(path string) {
		engine.changeFonts(app, func() error {
			if index := slices.Index(fontFiles, path); index >= 0 {
				fontFiles = slices.Delete(fontFiles, index, index+1)
			}
			app.clear(0)
			for _, file := range fontFiles {
				name := append([]byte(file), 0)
				app.addFile(0, &name[0])
			}
			return nil
		})
	})
	if err != nil {
		return "", nil, err
	}
	return family, unregister, nil
}

// changeFonts runs edit on fontconfig's application fonts and makes Pango and the engine start
// over with the result.
func (engine *textEngine) changeFonts(app *fontConfigApp, edit func() error) error {
	fontConfigMu.Lock()
	defer fontConfigMu.Unlock()
	engine.mu.Lock()
	defer engine.mu.Unlock()
	if err := edit(); err != nil {
		return err
	}
	// PangoCairo defaults are thread-local. Registration and removal can
	// run on a different thread from the one that created this context.
	// Invalidate the map the context actually uses while it is locked.
	app.configChanged(engine.services.contextFontMap(engine.services.context))
	engine.services.appFonts = fontChanges.Add(1)
	clear(engine.services.inkCache)
	engine.cache.Clear()
	if engine.italicCache != nil {
		engine.italicCache.Clear()
	}
	engine.generation.Add(1)
	return nil
}

// Existing renderers refresh their own thread's map on the next use. A
// renderer created after a registration may also inherit a stale default
// map from its thread. Never call into those maps from the registering thread.
var fontChanges atomic.Uint64

func (services *textServices) syncAppFonts() {
	generation := fontChanges.Load()
	if services.appFonts == generation {
		return
	}
	app, err := loadFontConfigApp()
	if err != nil {
		return
	}
	app.configChanged(services.contextFontMap(services.context))
	clear(services.inkCache)
	services.appFonts = generation
}
