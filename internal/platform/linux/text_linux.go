package linux

import (
	"fmt"
	"math"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"unicode"
	"unicode/utf8"

	"github.com/vivaui/viva/internal/platform/vulkan"

	"github.com/ebitengine/purego"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/internal/textmetrics"
	"github.com/vivaui/viva/text"
)

const pangoScale = 1024

type pangoRectangle struct {
	X, Y, Width, Height int32
}

// cairo_matrix_t fields: xx, yx, xy, yy, x0, y0.
var fittedItalicMatrix = [6]float64{1, 0, -0.2, 1, 0, 0}

type textServices struct {
	pango, pangoCairo, cairo, gobject uintptr
	context, layout                   uintptr

	// spans are the colors of the last LCD grid label rasterized, valid until the next call.
	spans []vulkan.ColorSpan

	owner    platform.GridOwner // which run owns which column of a grid label
	ink      []platform.GridInk // how far each run's glyphs reach past its cells
	inkCache map[inkKey]platform.GridInk

	fontMapGetDefault        func() uintptr
	fontMapCreateContext     func(uintptr) uintptr
	contextFontMap           func(uintptr) uintptr
	fontMapNew               func() uintptr
	appFonts                 uint64
	layoutNew                func(uintptr) uintptr
	layoutSetText            func(uintptr, *byte, int32)
	layoutSetFont            func(uintptr, uintptr)
	layoutSetWidth           func(uintptr, int32)
	layoutSetSingleParagraph func(uintptr, int32)
	layoutGetExtents         func(uintptr, *pangoRectangle, *pangoRectangle)
	layoutGetBaseline        func(uintptr) int32
	layoutSetAttributes      func(uintptr, uintptr)
	// layoutGetUnknownGlyphs is pango_layout_get_unknown_glyphs_count; nil on a Pango old
	// enough not to have it.
	layoutGetUnknownGlyphs func(uintptr) int32
	layoutGetCursorPos     func(uintptr, int32, *pangoRectangle, *pangoRectangle)
	layoutIndexToPos       func(uintptr, int32, *pangoRectangle)
	layoutGetIter          func(uintptr) uintptr
	iterIndex              func(uintptr) int32
	iterNextCluster        func(uintptr) int32
	iterClusterExtents     func(uintptr, *pangoRectangle, *pangoRectangle)
	iterFree               func(uintptr)
	fontFromString         func(*byte) uintptr
	// noFallback is the attribute list that turns Pango's font fallback off, for measuring
	// a box drawing stroke in the face's own font; 0 when this Pango cannot make it.
	noFallback uintptr
	// tabularAttrs enables OpenType tabular numerals (tnum=1); 0 when Pango predates 1.38.
	tabularAttrs        uintptr
	attrListNew         func() uintptr
	attrListUnref       func(uintptr)
	attrListInsert      func(uintptr, uintptr)
	attrFallbackNew     func(int32) uintptr
	attrFontFeaturesNew func(*byte) uintptr
	// contextSetRoundGlyphs is pango_context_set_round_glyph_positions (Pango 1.44); nil
	// before it.
	contextSetRoundGlyphs func(uintptr, int32)
	// contextSetLanguage, languageFromString and languageGetDefault are Pango's
	// language selection: a layout's language picks the font fallback and shaping
	// for the text, as pango_language_from_string names a BCP 47 tag.
	contextSetLanguage  func(uintptr, uintptr)
	languageFromString  func(*byte) uintptr
	languageGetDefault  func() uintptr
	fontNew             func() uintptr
	fontFree            func(uintptr)
	fontSetFamily       func(uintptr, *byte)
	fontGetFamily       func(uintptr) *byte
	fontSetAbsoluteSize func(uintptr, float64)
	fontSetWeight       func(uintptr, int32)
	fontSetStyle        func(uintptr, int32)
	objectUnref         func(uintptr)

	imageSurfaceCreateForData func(*byte, int32, int32, int32, int32) uintptr
	surfaceStatus             func(uintptr) int32
	surfaceFlush              func(uintptr)
	surfaceDestroy            func(uintptr)
	cairoCreate               func(uintptr) uintptr
	cairoStatus               func(uintptr) int32
	cairoDestroy              func(uintptr)
	cairoSetSourceRGBA        func(uintptr, float64, float64, float64, float64)
	cairoMoveTo               func(uintptr, float64, float64)
	cairoRectangle            func(uintptr, float64, float64, float64, float64)
	cairoClip                 func(uintptr)
	cairoSave                 func(uintptr)
	cairoRestore              func(uintptr)
	cairoSetLineWidth         func(uintptr, float64)
	cairoLineTo               func(uintptr, float64, float64)
	cairoStroke               func(uintptr)
	cairoScale                func(uintptr, float64, float64)
	cairoTranslate            func(uintptr, float64, float64)
	cairoTransform            func(uintptr, *[6]float64)
	updateLayout              func(uintptr, uintptr)
	showLayout                func(uintptr, uintptr)

	fontOptionsCreate      func() uintptr
	fontOptionsDestroy     func(uintptr)
	fontOptionsAntialias   func(uintptr, int32)
	fontOptionsHintStyle   func(uintptr, int32)
	fontOptionsHintMetrics func(uintptr, int32)
	fontOptionsSubpixel    func(uintptr, int32)
	contextSetFontOptions  func(uintptr, uintptr)
	cairoPaint             func(uintptr)
	appliedFonts           fontSettings
	hasAppliedFonts        bool
	appliedLanguage        string
	hasAppliedLanguage     bool
	// hintMetrics is the cairo_hint_metrics_t of this context's font options.
	hintMetrics int32
}

var systemTextAPI struct {
	once sync.Once
	api  *textServices
	err  error
}

func loadTextAPI() (*textServices, error) {
	services := &textServices{}
	opened := []struct {
		name   string
		handle *uintptr
	}{
		{"libpango-1.0.so.0", &services.pango},
		{"libpangocairo-1.0.so.0", &services.pangoCairo},
		{"libcairo.so.2", &services.cairo},
		{"libgobject-2.0.so.0", &services.gobject},
	}
	for _, library := range opened {
		handle, err := purego.Dlopen(library.name, purego.RTLD_NOW|purego.RTLD_LOCAL)
		if err != nil {
			services.closeLibraries()
			return nil, fmt.Errorf("linux: load system text library %s: %w", library.name, err)
		}
		*library.handle = handle
	}

	purego.RegisterLibFunc(&services.fontMapGetDefault, services.pangoCairo, "pango_cairo_font_map_get_default")
	purego.RegisterLibFunc(&services.fontMapNew, services.pangoCairo, "pango_cairo_font_map_new")
	purego.RegisterLibFunc(&services.contextFontMap, services.pango, "pango_context_get_font_map")
	purego.RegisterLibFunc(&services.fontMapCreateContext, services.pango, "pango_font_map_create_context")
	purego.RegisterLibFunc(&services.layoutNew, services.pango, "pango_layout_new")
	purego.RegisterLibFunc(&services.layoutSetText, services.pango, "pango_layout_set_text")
	purego.RegisterLibFunc(&services.layoutSetFont, services.pango, "pango_layout_set_font_description")
	purego.RegisterLibFunc(&services.layoutSetWidth, services.pango, "pango_layout_set_width")
	purego.RegisterLibFunc(&services.layoutSetSingleParagraph, services.pango, "pango_layout_set_single_paragraph_mode")
	purego.RegisterLibFunc(&services.layoutGetExtents, services.pango, "pango_layout_get_extents")
	purego.RegisterLibFunc(&services.layoutGetBaseline, services.pango, "pango_layout_get_baseline")
	purego.RegisterLibFunc(&services.layoutSetAttributes, services.pango, "pango_layout_set_attributes")
	if symbol, err := purego.Dlsym(services.pango, "pango_layout_get_unknown_glyphs_count"); err == nil && symbol != 0 {
		purego.RegisterLibFunc(&services.layoutGetUnknownGlyphs, services.pango, "pango_layout_get_unknown_glyphs_count")
	}
	purego.RegisterLibFunc(&services.attrListNew, services.pango, "pango_attr_list_new")
	purego.RegisterLibFunc(&services.attrListUnref, services.pango, "pango_attr_list_unref")
	purego.RegisterLibFunc(&services.attrListInsert, services.pango, "pango_attr_list_insert")
	purego.RegisterLibFunc(&services.attrFallbackNew, services.pango, "pango_attr_fallback_new")
	services.noFallback = services.fallbackOff()
	if symbol, err := purego.Dlsym(services.pango, "pango_attr_font_features_new"); err == nil && symbol != 0 {
		purego.RegisterLibFunc(&services.attrFontFeaturesNew, services.pango, "pango_attr_font_features_new")
		services.tabularAttrs = services.fontFeaturesAttrs("tnum=1")
	}
	if symbol, err := purego.Dlsym(services.pango, "pango_context_set_round_glyph_positions"); err == nil && symbol != 0 {
		purego.RegisterLibFunc(&services.contextSetRoundGlyphs, services.pango, "pango_context_set_round_glyph_positions")
	}
	purego.RegisterLibFunc(&services.layoutGetCursorPos, services.pango, "pango_layout_get_cursor_pos")
	purego.RegisterLibFunc(&services.layoutIndexToPos, services.pango, "pango_layout_index_to_pos")
	purego.RegisterLibFunc(&services.layoutGetIter, services.pango, "pango_layout_get_iter")
	purego.RegisterLibFunc(&services.iterIndex, services.pango, "pango_layout_iter_get_index")
	purego.RegisterLibFunc(&services.iterNextCluster, services.pango, "pango_layout_iter_next_cluster")
	purego.RegisterLibFunc(&services.iterClusterExtents, services.pango, "pango_layout_iter_get_cluster_extents")
	purego.RegisterLibFunc(&services.iterFree, services.pango, "pango_layout_iter_free")
	purego.RegisterLibFunc(&services.fontFromString, services.pango, "pango_font_description_from_string")
	purego.RegisterLibFunc(&services.fontNew, services.pango, "pango_font_description_new")
	purego.RegisterLibFunc(&services.fontFree, services.pango, "pango_font_description_free")
	purego.RegisterLibFunc(&services.fontSetFamily, services.pango, "pango_font_description_set_family")
	purego.RegisterLibFunc(&services.fontGetFamily, services.pango, "pango_font_description_get_family")
	purego.RegisterLibFunc(&services.fontSetAbsoluteSize, services.pango, "pango_font_description_set_absolute_size")
	purego.RegisterLibFunc(&services.fontSetWeight, services.pango, "pango_font_description_set_weight")
	purego.RegisterLibFunc(&services.fontSetStyle, services.pango, "pango_font_description_set_style")
	purego.RegisterLibFunc(&services.objectUnref, services.gobject, "g_object_unref")

	purego.RegisterLibFunc(&services.imageSurfaceCreateForData, services.cairo, "cairo_image_surface_create_for_data")
	purego.RegisterLibFunc(&services.surfaceStatus, services.cairo, "cairo_surface_status")
	purego.RegisterLibFunc(&services.surfaceFlush, services.cairo, "cairo_surface_flush")
	purego.RegisterLibFunc(&services.surfaceDestroy, services.cairo, "cairo_surface_destroy")
	purego.RegisterLibFunc(&services.cairoCreate, services.cairo, "cairo_create")
	purego.RegisterLibFunc(&services.cairoStatus, services.cairo, "cairo_status")
	purego.RegisterLibFunc(&services.cairoDestroy, services.cairo, "cairo_destroy")
	purego.RegisterLibFunc(&services.cairoSetSourceRGBA, services.cairo, "cairo_set_source_rgba")
	purego.RegisterLibFunc(&services.cairoMoveTo, services.cairo, "cairo_move_to")
	purego.RegisterLibFunc(&services.cairoRectangle, services.cairo, "cairo_rectangle")
	purego.RegisterLibFunc(&services.cairoClip, services.cairo, "cairo_clip")
	purego.RegisterLibFunc(&services.cairoSave, services.cairo, "cairo_save")
	purego.RegisterLibFunc(&services.cairoRestore, services.cairo, "cairo_restore")
	purego.RegisterLibFunc(&services.cairoSetLineWidth, services.cairo, "cairo_set_line_width")
	purego.RegisterLibFunc(&services.cairoLineTo, services.cairo, "cairo_line_to")
	purego.RegisterLibFunc(&services.cairoStroke, services.cairo, "cairo_stroke")
	purego.RegisterLibFunc(&services.cairoScale, services.cairo, "cairo_scale")
	purego.RegisterLibFunc(&services.cairoTranslate, services.cairo, "cairo_translate")
	purego.RegisterLibFunc(&services.cairoTransform, services.cairo, "cairo_transform")
	purego.RegisterLibFunc(&services.fontOptionsCreate, services.cairo, "cairo_font_options_create")
	purego.RegisterLibFunc(&services.fontOptionsDestroy, services.cairo, "cairo_font_options_destroy")
	purego.RegisterLibFunc(&services.fontOptionsAntialias, services.cairo, "cairo_font_options_set_antialias")
	purego.RegisterLibFunc(&services.fontOptionsHintStyle, services.cairo, "cairo_font_options_set_hint_style")
	purego.RegisterLibFunc(&services.fontOptionsHintMetrics, services.cairo, "cairo_font_options_set_hint_metrics")
	purego.RegisterLibFunc(&services.fontOptionsSubpixel, services.cairo, "cairo_font_options_set_subpixel_order")
	purego.RegisterLibFunc(&services.contextSetFontOptions, services.pangoCairo, "pango_cairo_context_set_font_options")
	purego.RegisterLibFunc(&services.contextSetLanguage, services.pango, "pango_context_set_language")
	purego.RegisterLibFunc(&services.languageFromString, services.pango, "pango_language_from_string")
	purego.RegisterLibFunc(&services.languageGetDefault, services.pango, "pango_language_get_default")
	purego.RegisterLibFunc(&services.updateLayout, services.pangoCairo, "pango_cairo_update_layout")
	purego.RegisterLibFunc(&services.showLayout, services.pangoCairo, "pango_cairo_show_layout")
	return services, nil
}

type fontMapKind uint8

const (
	threadFontMap fontMapKind = iota
	engineFontMap
	scanFontMap
)

func newTextServices() (*textServices, error) {
	return newTextServicesWithFontMap(threadFontMap)
}

// 字体扫描使用独立的 FT2 字体映射，避免与界面共享 Cairo 的原生字体缓存。
func newFontScanTextServices() (*textServices, error) {
	return newTextServicesWithFontMap(scanFontMap)
}

func newTextServicesWithFontMap(kind fontMapKind) (*textServices, error) {
	services, err := newLabelTextServices()
	if err != nil {
		return nil, err
	}
	if err := services.initContext(kind); err != nil {
		return nil, err
	}
	services.useFonts(systemFonts())
	return services, nil
}

// newLabelTextServices shares the native API. A regular proportional label
// paints with the process text engine's layout. Grid and styled runs create
// the renderer's private context on the first label that needs it.
func newLabelTextServices() (*textServices, error) {
	systemTextAPI.once.Do(func() {
		systemTextAPI.api, systemTextAPI.err = loadTextAPI()
	})
	if systemTextAPI.err != nil {
		return nil, systemTextAPI.err
	}
	services := *systemTextAPI.api
	return &services, nil
}

func (services *textServices) initContext(kind fontMapKind) error {
	// Read before construction so a concurrent change cannot be missed.
	// Thread defaults may predate even the last registration.
	if kind != threadFontMap {
		services.appFonts = fontChanges.Load()
	}
	var fontMap uintptr
	if kind == scanFontMap {
		// Linux PangoCairo 依赖 PangoFT2；缺少该符号时由调用方退回 Fontconfig。
		symbol, err := purego.Dlsym(services.pangoCairo, "pango_ft2_font_map_new")
		if err != nil || symbol == 0 {
			return fmt.Errorf("linux: isolated Pango font map is unavailable")
		}
		var fontMapNew func() uintptr
		purego.RegisterFunc(&fontMapNew, symbol)
		fontMap = fontMapNew()
	} else if kind == engineFontMap {
		// The process engine may be called on any thread. A renderer on
		// the creating thread must not share its mutable Pango caches.
		fontMap = services.fontMapNew()
	} else {
		fontMap = services.fontMapGetDefault()
	}
	if fontMap == 0 {
		services.close()
		return fmt.Errorf("linux: system Pango font map is unavailable")
	}
	services.context = services.fontMapCreateContext(fontMap)
	if kind != threadFontMap {
		// context 持有自己的引用；无论创建是否成功，都释放构造器返回的引用。
		services.objectUnref(fontMap)
	}
	if services.context == 0 {
		services.close()
		return fmt.Errorf("linux: create Pango font context")
	}
	services.layout = services.layoutNew(services.context)
	if services.layout == 0 {
		services.close()
		return fmt.Errorf("linux: create Pango text layout")
	}
	services.layoutSetSingleParagraph(services.layout, 1)
	services.hintMetrics = textHintMetrics
	if services.contextSetRoundGlyphs != nil {
		services.contextSetRoundGlyphs(services.context, 0)
	}
	return nil
}

// activeTextLanguage is the BCP 47 tag the application named for the text it draws,
// nil until it names one; the contexts of every Pango textServices follow it.
var activeTextLanguage atomic.Pointer[string]

// currentTextLanguage is the language the application named, or "" for the desktop's own.
func currentTextLanguage() string {
	if tag := activeTextLanguage.Load(); tag != nil {
		return *tag
	}
	return ""
}

// useLanguage gives the context language, when it differs from the one the context
// already has: Pango chooses the fonts that draw what a face lacks, and shapes its
// text, for the language of the layout.
func (services *textServices) useLanguage(language string) {
	if services.contextSetLanguage == nil || (services.hasAppliedLanguage && services.appliedLanguage == language) {
		return
	}
	var pointer uintptr
	if language == "" {
		if services.languageGetDefault != nil {
			pointer = services.languageGetDefault()
		}
	} else if services.languageFromString != nil {
		tag := cString(language)
		pointer = services.languageFromString(&tag[0])
		runtime.KeepAlive(tag)
	} else {
		return
	}
	services.contextSetLanguage(services.context, pointer)
	services.appliedLanguage, services.hasAppliedLanguage = language, true
}

// useFonts gives the Pango context the font options of the desktop, as a GTK application does:
// the antialiasing, hint style and subpixel order that are set, with hinted metrics, and the
// fontconfig default for what is not.
func (services *textServices) useFonts(settings fontSettings) {
	services.syncAppFonts()
	services.useLanguage(currentTextLanguage())
	if services.hasAppliedFonts && services.appliedFonts == settings {
		return
	}
	options := services.fontOptionsCreate()
	if options == 0 {
		return
	}
	defer services.fontOptionsDestroy(options)
	services.fontOptionsAntialias(options, settings.Antialias)
	services.fontOptionsHintStyle(options, settings.HintStyle)
	services.fontOptionsHintMetrics(options, services.hintMetrics)
	services.fontOptionsSubpixel(options, settings.SubpixelOrder)
	services.contextSetFontOptions(services.context, options)
	services.appliedFonts, services.hasAppliedFonts = settings, true
}

func (services *textServices) close() {
	if services.layout != 0 && services.objectUnref != nil {
		services.objectUnref(services.layout)
	}
	if services.context != 0 && services.objectUnref != nil {
		services.objectUnref(services.context)
	}
	services.layout, services.context = 0, 0
}

func (services *textServices) closeLibraries() {
	if services.tabularAttrs != 0 && services.attrListUnref != nil {
		services.attrListUnref(services.tabularAttrs)
		services.tabularAttrs = 0
	}
	if services.noFallback != 0 && services.attrListUnref != nil {
		services.attrListUnref(services.noFallback)
		services.noFallback = 0
	}
	for _, library := range []*uintptr{&services.gobject, &services.cairo, &services.pangoCairo, &services.pango} {
		if *library != 0 {
			purego.Dlclose(*library)
			*library = 0
		}
	}
}

// fallbackOff is the attribute list that turns Pango's font fallback off, so a glyph laid
// out under it comes from the description's own family; 0 when Pango cannot build it.
func (services *textServices) fallbackOff() uintptr {
	list := services.attrListNew()
	if list == 0 {
		return 0
	}
	attribute := services.attrFallbackNew(0) // false: no fallback
	if attribute == 0 {
		services.attrListUnref(list)
		return 0
	}
	services.attrListInsert(list, attribute) // the list takes the attribute
	return list
}

// fontFeaturesAttrs builds a reusable PangoAttrList applying OpenType feature
// settings (such as "tnum=1"); 0 when Pango cannot create it.
func (services *textServices) fontFeaturesAttrs(features string) uintptr {
	if services.attrFontFeaturesNew == nil {
		return 0
	}
	list := services.attrListNew()
	if list == 0 {
		return 0
	}
	name := cString(features)
	attribute := services.attrFontFeaturesNew(&name[0])
	runtime.KeepAlive(name)
	if attribute == 0 {
		services.attrListUnref(list)
		return 0
	}
	services.attrListInsert(list, attribute) // the list takes the attribute
	return list
}

func cString(value string) []byte {
	result := make([]byte, len(value)+1)
	copy(result, value)
	return result
}

func pangoWeight(weight float32) int32 {
	switch {
	case weight >= 0.35:
		return 700
	case weight >= 0.20:
		return 600
	case weight >= 0.10:
		return 500
	case weight <= -0.2:
		return 300
	default:
		return 400
	}
}

// proportionalFamily is the family of every proportional label: Pango's sans alias, which
// is the desktop's interface font when the desktop says what it is (fontSettings.Family).
const proportionalFamily = "sans"

// description is the Pango font description of family at an absolute size in device
// pixels, at the weight the interface's text is drawn with under the application's
// main and bold choices. The proportional family is the desktop's interface font as
// XSETTINGS names it; another family is used as it is.
func (services *textServices) description(family string, size, weight float32, italic bool) (uintptr, error) {
	return services.descriptionAt(family, size, chosenInterfaceWeight(weight), italic)
}

// descriptionAt is the Pango font description of family at an absolute size in device
// pixels and an explicit OpenType weight.
func (services *textServices) descriptionAt(family string, size float32, weight int32, italic bool) (uintptr, error) {
	// Preserve the desktop's XSETTINGS font when interface fallbacks are appended
	// to the generic proportional alias. When no concrete desktop family is set,
	// Fontconfig resolves "sans" first and then searches the appended fallbacks.
	var description uintptr
	if family == proportionalFamily || strings.HasPrefix(family, proportionalFamily+",") {
		if name := systemFonts().Family; name != "" {
			nameBytes := cString(name)
			description = services.fontFromString(&nameBytes[0])
			runtime.KeepAlive(nameBytes)
			if description != 0 && family != proportionalFamily {
				suffix := strings.TrimPrefix(family, proportionalFamily)
				base := proportionalFamily
				if services.fontGetFamily != nil {
					if ptr := services.fontGetFamily(description); ptr != nil {
						if parsed := cStringAt(ptr); parsed != "" {
							base = parsed
						}
					}
				}
				combined := cString(base + suffix)
				services.fontSetFamily(description, &combined[0])
				runtime.KeepAlive(combined)
			}
		}
	}
	if description == 0 {
		description = services.fontNew()
		if description == 0 {
			return 0, fmt.Errorf("linux: create Pango font description")
		}
		familyBytes := cString(family)
		services.fontSetFamily(description, &familyBytes[0])
		runtime.KeepAlive(familyBytes)
	}
	services.fontSetAbsoluteSize(description, float64(size)*pangoScale)
	services.fontSetWeight(description, weight)
	if italic {
		services.fontSetStyle(description, 2)
	} else {
		services.fontSetStyle(description, 0)
	}
	return description, nil
}

func (services *textServices) configureLayout(value, family string, size, weight float32, italic bool) (text.Metrics, error) {
	return services.configureLayoutAt(value, family, size, chosenInterfaceWeight(weight), italic)
}

// configureMonoText is configureLayout for fixed-pitch text, drawn at the weights
// the application chose for the terminal.
func (services *textServices) configureMonoText(value, family string, size, weight float32, italic bool) (text.Metrics, error) {
	return services.configureLayoutAt(value, family, size, chosenMonoWeight(weight), italic)
}

func (services *textServices) configureLayoutAt(value, family string, size float32, weight int32, italic bool) (text.Metrics, error) {
	if !platform.ValidFontSize(size) {
		return text.Metrics{}, fmt.Errorf("linux: invalid font size")
	}
	value, _ = platform.ValidLabelText(value, nil)
	description, err := services.descriptionAt(family, size, weight, italic)
	if err != nil {
		return text.Metrics{}, err
	}
	defer services.fontFree(description)
	logical, _, baseline := services.layoutValue(description, value)
	metrics := text.Metrics{
		Width:   float32(logical.Width) / pangoScale,
		Height:  float32(logical.Height) / pangoScale,
		Ascent:  float32(baseline) / pangoScale,
		Descent: float32(logical.Height-baseline) / pangoScale,
	}
	return metrics, nil
}

// layoutValue lays value out in the layout under description and reports its logical
// extents, the ink extents of its glyphs, and its baseline.
func (services *textServices) layoutValue(description uintptr, value string) (logical, ink pangoRectangle, baseline int32) {
	valueBytes := cString(value)
	services.layoutSetWidth(services.layout, -1)
	services.layoutSetFont(services.layout, description)
	services.layoutSetText(services.layout, &valueBytes[0], int32(len(value)))
	services.layoutGetExtents(services.layout, &ink, &logical)
	baseline = services.layoutGetBaseline(services.layout)
	runtime.KeepAlive(valueBytes)
	return logical, ink, baseline
}

// configureMonoLayout is configureLayout for a fixed-pitch face: the cell of "M" and the
// thicknesses of the strokes the face draws a light and a heavy box drawing line with, in
// logical pixels. The stroke is the ink width of the stem glyph in the face's own family.
func (services *textServices) configureMonoLayout(family string, size float32) (text.Metrics, error) {
	if !platform.ValidFontSize(size) {
		return text.Metrics{}, fmt.Errorf("linux: invalid font size")
	}
	description, err := services.descriptionAt(family, size, chosenMonoWeight(0), false)
	if err != nil {
		return text.Metrics{}, err
	}
	defer services.fontFree(description)
	logical, _, baseline := services.layoutValue(description, "M")
	metrics := text.Metrics{
		Width:   float32(logical.Width) / pangoScale,
		Height:  float32(logical.Height) / pangoScale,
		Ascent:  float32(baseline) / pangoScale,
		Descent: float32(logical.Height-baseline) / pangoScale,
	}
	// Ensure the cell's descent covers the underscore's ink: compact monospace
	// fonts (e.g. Adwaita Mono / Iosevka) or HiDPI sizes (e.g. DejaVu Sans Mono
	// at 28px) can draw '_' below "M"'s logical descent, causing Cairo to clip it.
	if _, ink, uBase := services.layoutValue(description, "_"); ink.Height > 0 {
		if underDescent := float32(ink.Y+ink.Height-uBase) / pangoScale; underDescent > metrics.Descent {
			metrics.Descent = underDescent
			metrics.Height = max(metrics.Height, metrics.Ascent+metrics.Descent)
		}
	}
	metrics.Rule = services.boxRule(description, "│")
	metrics.HeavyRule = services.boxRule(description, "┃")
	return metrics, nil
}

// boxRule is the thickness, in logical pixels, of the stroke the face draws value with: the
// ink width of the glyph in the description's own family, or 0 when that family lacks the
// glyph. The layout is measured with fallback off, so a family the face does not have is
// never taken as its weight, and a glyph the face lacks is a missing-glyph box rather than
// another family's stem.
func (services *textServices) boxRule(description uintptr, value string) float32 {
	if services.noFallback == 0 || services.layoutGetUnknownGlyphs == nil {
		return 0
	}
	services.layoutSetAttributes(services.layout, services.noFallback)
	_, ink, _ := services.layoutValue(description, value)
	unknown := services.layoutGetUnknownGlyphs(services.layout)
	services.layoutSetAttributes(services.layout, 0)
	if unknown > 0 {
		return 0
	}
	return float32(ink.Width) / pangoScale
}

func (services *textServices) measure(value string, size, weight float32) (text.Metrics, error) {
	fontConfigMu.RLock()
	defer fontConfigMu.RUnlock()
	services.syncAppFonts()
	return services.configureLayout(value, proportionalFamily, size, weight, false)
}

func MeasureText(value string, size, weight float32) (text.Metrics, error) {
	measure, close, err := NewTextMeasurer()
	if err != nil {
		return text.Metrics{}, err
	}
	defer close()
	return measure(value, size, weight)
}

func MeasureMono(size float32, face gfx.MonoFace) (width, height float32, err error) {
	_ = systemMonoFamily()
	fontConfigMu.RLock()
	defer fontConfigMu.RUnlock()
	services, err := newTextServices()
	if err != nil {
		return 0, 0, err
	}
	defer services.close()
	metrics, err := services.configureMonoLayout(monoFamily(face), size)
	if err != nil {
		return 0, 0, err
	}
	return metrics.Width, metrics.Height, nil
}

// systemMonoFamily is the installed family fontconfig picks for its generic
// "monospace" alias, resolved once per process. Text paths call monoFamily while
// holding fontConfigMu or textEngine.mu, so they resolve it before taking the
// lock: font registration takes both locks in the other order.
var systemMonoFamily = sync.OnceValue(func() string { return fontconfigFamily("monospace") })

// monoFamily is the Pango family list of a face: its primary font, then the
// families that draw what the primary lacks, in the order the application gave,
// then the generic fixed-pitch family fontconfig chooses for the rest.
//
// The names are joined by a bare comma: pango_font_description_set_family splits
// the list on commas without trimming, so ", monospace" would hand fontconfig a
// family named " monospace". That is no generic family, so fontconfig adds
// sans-serif instead, and a locale whose sans-serif is bound strongly (Noto Sans
// CJK SC for Chinese on Debian) drew the terminal's ASCII in a proportional face.
func monoFamily(face gfx.MonoFace) string {
	name := gfx.MonoFamilyName(face)
	fallbacks := gfx.MonoFallbacks(face)
	switch {
	case name == "" && len(fallbacks) == 0:
		if gfx.MonoIsClassic(face) {
			return "DejaVu Sans Mono"
		}
		return "monospace"
	case name == "":
		if gfx.MonoIsClassic(face) {
			name = "DejaVu Sans Mono"
		} else {
			// Fontconfig ranks the generic alias below any concrete family in the
			// same list, so "monospace,<fallback>" drew the fallback as the
			// primary of a System stack and changed the stack's cell. Naming the
			// family the alias resolves to keeps the System face's own primary in
			// front of the fallbacks.
			name = systemMonoFamily()
			if name == "" {
				name = "monospace"
			}
		}
	}
	list := name
	for _, fallback := range fallbacks {
		if list != "" {
			list += ","
		}
		list += fallback
	}
	return list + ",monospace"
}

func NewTextMeasurer() (text.MeasureFunc, func(), error) {
	services, err := newTextServices()
	if err != nil {
		return nil, nil, err
	}
	return services.measure, services.close, nil
}

// rasterize draws the label. With lcd allowed, and the desktop asking for LCD antialiasing,
// text is drawn white on black into an RGB surface, where Cairo antialiases per
// channel: the pixels are then the coverage of each channel (alpha their luminance) for
// the renderer to blend with the label's color, and lcd is true. Otherwise the pixels are
// premultiplied BGRA in the label's color.
func (services *textServices) rasterize(label platform.TextLabel, scale float32, width, height int, allowLCD bool) (pixels []byte, lcd bool, err error) {
	return services.rasterizeWindow(label, scale, 0, width, height, allowLCD, nil)
}

// rasterizeWindow draws the device columns from skip to skip+width of the label, as
// rasterize draws the whole of it: a line wider than a texture holds is drawn from a
// window of it (platform.WideTextLabelWindow). skip is a whole number of device
// columns, so every glyph keeps the phase it has in the whole line, and the columns
// of services.spans are the window's.
func (services *textServices) rasterizeWindow(label platform.TextLabel, scale float32, skip, width, height int, allowLCD bool, dst []byte) (pixels []byte, lcd bool, err error) {
	_ = systemMonoFamily()
	fontConfigMu.RLock()
	defer fontConfigMu.RUnlock()
	label = validLabel(label)
	settings := systemFonts()
	services.spans = services.spans[:0]
	// A label that holds a color glyph is not LCD text, proportional or fixed-pitch: the
	// glyph has no coverage to blend per channel, and drawn as coverage its colors would
	// become the weights of the label's color, an orange face turning blue. The rest of
	// such a line is grayscale, as on Windows.
	lcd = allowLCD && settings.subpixel() && label.Value != "" && !platform.ColorGlyphs(label.Value)
	if !lcd {
		settings = settings.grayscale()
	}
	if label.Mono || len(label.Runs) != 0 {
		if services.context == 0 {
			if err := services.initContext(threadFontMap); err != nil {
				return nil, false, err
			}
		}
		services.useFonts(settings)
	}
	pixels, err = services.draw(label, scale, skip, width, height, lcd, dst)
	return pixels, lcd && err == nil, err
}

// draw draws the device columns from skip to skip+width of the label into pixels width
// by height. The renderers do not ask for a texture larger than platform.LabelTextureFits
// allows: they window a wide line and leave a label no texture holds undrawn.
func (services *textServices) draw(label platform.TextLabel, scale float32, skip, width, height int, lcd bool, pixels []byte) ([]byte, error) {
	if !platform.LabelTextureFits(width, height) || skip < 0 {
		return nil, fmt.Errorf("linux: label texture exceeds bounded size")
	}
	if !platform.ValidFontSize(label.FontSize) || scale <= 0 || math.IsNaN(float64(scale)) || math.IsInf(float64(scale), 0) {
		return nil, fmt.Errorf("linux: invalid label font size or scale")
	}
	if pixels == nil {
		pixels = make([]byte, width*height*4)
	}
	// Color glyphs can carry ink even when Pango's foreground is transparent.
	// A run can supply its own color independently of this foreground.
	if label.Color.Alpha <= 0 && len(label.Runs) == 0 {
		return pixels, nil
	}
	format := int32(0) // CAIRO_FORMAT_ARGB32
	if lcd {
		format = 1 // CAIRO_FORMAT_RGB24: the only content Cairo antialiases per channel
	}
	surface := services.imageSurfaceCreateForData(&pixels[0], format, int32(width), int32(height), int32(width*4))
	if surface == 0 || services.surfaceStatus(surface) != 0 {
		if surface != 0 {
			services.surfaceDestroy(surface)
		}
		return nil, fmt.Errorf("linux: create Cairo text surface")
	}
	defer services.surfaceDestroy(surface)
	context := services.cairoCreate(surface)
	if context == 0 || services.cairoStatus(context) != 0 {
		if context != 0 {
			services.cairoDestroy(context)
		}
		return nil, fmt.Errorf("linux: create Cairo text context")
	}
	defer services.cairoDestroy(context)
	if skip > 0 {
		// The line is drawn where it stands; the surface is the window of it.
		services.cairoTranslate(context, -float64(skip), 0)
	}
	if label.Value != "" {
		if len(label.Runs) == 0 {
			family := proportionalFamily
			if label.Mono {
				family = monoFamily(label.MonoFace)
			}
			if lcd {
				services.cairoSetSourceRGBA(context, 1, 1, 1, 1)
			} else {
				services.setSourceColor(context, label.Color)
			}
			target := float64(platform.TextBaseline(label, height, scale))
			if label.Mono {
				// A fixed-pitch label is placed on its grid, not fitted.
				metrics, err := services.configureMonoText(label.Value, family, label.FontSize*scale, label.Weight, false)
				if err != nil {
					return nil, err
				}
				services.cairoMoveTo(context, 0, target-float64(metrics.Ascent))
				services.updateLayout(context, services.layout)
				services.showLayout(context, services.layout)
			} else {
				// One Pango layout for the whole line, the one the engine measured it with, so
				// the glyphs stand where layout, the caret and a click put them.
				if err := services.drawLine(context, label, scale, target, lcd); err != nil {
					return nil, err
				}
			}
		} else if err := services.drawRuns(context, label, scale, skip, width, height, lcd); err != nil {
			return nil, err
		}
	}
	if status := services.cairoStatus(context); status != 0 {
		return nil, fmt.Errorf("linux: Cairo text drawing failed with status %d", status)
	}
	services.surfaceFlush(surface)
	runtime.KeepAlive(pixels)
	if engine := sharedTextEngine(); engine != nil && engine.thicken.Load() && platform.ThickenCoverage(pixels, lcd, &label) {
		return pixels, nil
	}
	if lcd {
		for index := 0; index+3 < len(pixels); index += 4 {
			pixels[index+3] = byte((uint32(pixels[index+2])*77 + uint32(pixels[index+1])*151 + uint32(pixels[index])*28 + 128) >> 8)
		}
	}
	return pixels, nil
}

// drawLine draws a proportional label as the shared engine's layout of its text.
func (services *textServices) drawLine(context uintptr, label platform.TextLabel, scale float32, baseline float64, lcd bool) error {
	engine := sharedTextEngine()
	if engine == nil {
		return fmt.Errorf("linux: no text engine")
	}
	engine.mu.Lock()
	defer engine.mu.Unlock()
	line, err := engine.lineFaceLocked(label.Value, label.FontSize*scale, label.Weight, label.Italic, label.TabularNums, label.Face)
	if err != nil {
		return err
	}
	settings := systemFonts()
	if !lcd {
		settings = settings.grayscale()
	}
	engine.services.useFonts(settings)
	services.cairoMoveTo(context, 0, baseline-float64(line.ascent))
	engine.services.updateLayout(context, line.layout)
	engine.services.showLayout(context, line.layout)
	return nil
}

func (services *textServices) setSourceColor(context uintptr, color platform.Color) {
	services.cairoSetSourceRGBA(context, clampUnit64(color.Red), clampUnit64(color.Green), clampUnit64(color.Blue), clampUnit64(color.Alpha))
}

func (services *textServices) setSourceUIColor(context uintptr, color gfx.Color) {
	services.cairoSetSourceRGBA(context, clampUnit64(float64(color.Red)), clampUnit64(float64(color.Green)), clampUnit64(float64(color.Blue)), clampUnit64(float64(color.Alpha)))
}

func clampUnit64(value float64) float64 {
	return min(max(value, 0), 1)
}

// clampGlyphTopToHeight nudges a glyph's draw Y upward only when its ink bottom
// would extend past the Cairo surface height and be clipped away.
func clampGlyphTopToHeight(services *textServices, y float64, height int) float64 {
	if height <= 0 {
		return y
	}
	var ink pangoRectangle
	services.layoutGetExtents(services.layout, &ink, nil)
	if ink.Height <= 0 {
		return y
	}
	inkBottom := y + float64(ink.Y+ink.Height)/pangoScale
	if overflow := inkBottom - float64(height); overflow > 0 {
		// Nudge by whole device pixels so FreeType/Cairo hinting keeps the glyph crisp
		// and its bottom pixel row stays strictly inside [0, height). Cairo's
		// antialiased edge can paint one row below Pango's ink rectangle, so keep one
		// row of headroom.
		inkTop := y + float64(ink.Y)/pangoScale
		return y - min(math.Ceil(overflow)+1, math.Floor(max(inkTop, 0)))
	}
	return y
}

// drawRuns draws a fixed-pitch label's runs. With lcd they are drawn white, for their coverage,
// and the color of each run is recorded in services.spans instead. The surface is the device
// columns from skip to skip+width of the line, translated onto them: a run outside them is not
// drawn, and the columns of its spans are the surface's.
func (services *textServices) drawRuns(context uintptr, label platform.TextLabel, scale float32, skip, width, height int, lcd bool) error {
	pitch := float64(label.CellWidth * scale)
	if pitch <= 0 || math.IsNaN(pitch) || math.IsInf(pitch, 0) {
		return fmt.Errorf("linux: invalid fixed-pitch cell width")
	}
	family := monoFamily(label.MonoFace)
	baseMetrics, err := services.configureMonoText("M", family, label.FontSize*scale, label.Weight, false)
	if err != nil {
		return err
	}
	baseline := float64(platform.TextBaseline(label, height, scale))
	columns := services.ownedColumns(label, family, scale, pitch, skip+width)
	shownLeft, shownRight := float64(skip), float64(skip+width)
	offset := 0
	for index, run := range label.Runs {
		end := offset + int(run.Bytes)
		if run.Bytes < 0 || run.Cells < 0 || end < offset || end > len(label.Value) {
			return fmt.Errorf("linux: invalid fixed-pitch text run")
		}
		piece := label.Value[offset:end]
		offset = end
		if !utf8.ValidString(piece) {
			return fmt.Errorf("linux: text run splits a UTF-8 sequence")
		}
		left := float64(run.Column) * pitch
		span := float64(run.Cells) * pitch
		// The run draws in the columns it owns, which are its cells and the blank cells its
		// ink reaches into, and nowhere else.
		owned := columns[index]
		if min(float64(owned.From), left) >= shownRight || max(float64(owned.To), left+span) <= shownLeft {
			continue // the run is outside the window of the line
		}
		services.cairoSave(context)
		services.cairoRectangle(context, float64(owned.From), 0, float64(owned.To-owned.From), float64(height))
		services.cairoClip(context)
		source := func() {
			if lcd {
				services.cairoSetSourceRGBA(context, 1, 1, 1, 1)
			} else {
				services.setSourceUIColor(context, run.Color)
			}
		}
		source()
		if from, to := min(max(owned.From-skip, 0), width), min(max(owned.To-skip, 0), width); lcd && run.Cells > 0 && piece != "" && to > from {
			services.addSpan(from, to, [4]float32{run.Color.Red, run.Color.Green, run.Color.Blue, run.Color.Alpha})
		}
		metrics := baseMetrics
		if run.Ligatures && piece != "" {
			// Shape the run as one line and scale it to the cells it spans, so
			// the font's ligatures survive without moving later runs off their
			// columns.
			// A bidi row may be painted through several style clips. Its italic
			// glyphs must keep the upright layout that defines those clips.
			slant := run.Italic && !printableASCII(piece) && textmetrics.Bidirectional(piece)
			metrics, err = services.configureMonoText(piece, family, label.FontSize*scale, run.Weight, run.Italic && !slant)
			if err != nil {
				services.cairoRestore(context)
				return err
			}
			if metrics.Width > 0 && span > 0 {
				services.cairoSave(context)
				services.cairoTranslate(context, left, baseline)
				services.cairoScale(context, span/float64(metrics.Width), 1)
				if slant {
					services.cairoTransform(context, &fittedItalicMatrix)
				}
				y := -float64(metrics.Ascent)
				if strings.IndexByte(piece, '_') >= 0 {
					y = clampGlyphTopToHeight(services, baseline+y, height) - baseline
				}
				services.cairoMoveTo(context, 0, y)
				// Draw the measured layout: updating it under this transform reshapes
				// its metrics and leaks the scaled matrix into subsequent runs.
				services.showLayout(context, services.layout)
				services.cairoRestore(context)
			}
		} else if printableASCII(piece) {
			// ASCII ink stays inside its cell; a cell either side holds an italic's overhang.
			first := max(int(math.Floor((shownLeft-left)/pitch))-1, 0)
			last := min(int(math.Ceil((shownRight-left)/pitch))+1, len(piece))
			for index := first; index < last; index++ {
				metrics, err = services.configureMonoText(piece[index:index+1], family, label.FontSize*scale, run.Weight, run.Italic)
				if err != nil {
					services.cairoRestore(context)
					return err
				}
				y := baseline - float64(metrics.Ascent)
				if piece[index] == '_' {
					y = clampGlyphTopToHeight(services, y, height)
				}
				services.cairoMoveTo(context, left+float64(index)*pitch, y)
				services.updateLayout(context, services.layout)
				services.showLayout(context, services.layout)
			}
		} else if piece != "" {
			metrics, err = services.configureMonoText(piece, family, label.FontSize*scale, run.Weight, run.Italic)
			if err != nil {
				services.cairoRestore(context)
				return err
			}
			x := left
			if run.Cells > 0 && isSingleCharacter(piece) {
				x += (span - float64(metrics.Width)) / 2
			}
			services.cairoMoveTo(context, x, baseline-float64(metrics.Ascent))
			services.updateLayout(context, services.layout)
			services.showLayout(context, services.layout)
		}
		services.cairoRestore(context)
		if run.Underline || run.Strike {
			source()
			services.cairoSetLineWidth(context, max(1, float64(label.FontSize*scale)/16))
			if run.Underline {
				y := min(float64(height)-0.5, baseline+max(1, float64(metrics.Descent)*0.45))
				services.cairoMoveTo(context, left, y)
				services.cairoLineTo(context, left+span, y)
				services.cairoStroke(context)
			}
			if run.Strike {
				y := baseline - float64(metrics.Ascent)*0.42
				services.cairoMoveTo(context, left, y)
				services.cairoLineTo(context, left+span, y)
				services.cairoStroke(context)
			}
		}
	}
	if offset != len(label.Value) {
		return fmt.Errorf("linux: fixed-pitch text runs do not cover the label")
	}
	return nil
}

// addSpan records a run's columns and color, joined to the span before it when they touch and
// the color is the same.
func (services *textServices) addSpan(left, right int, color [4]float32) {
	if n := len(services.spans); n > 0 && services.spans[n-1].Color == color && services.spans[n-1].Right >= left {
		services.spans[n-1].Right = max(services.spans[n-1].Right, right)
		return
	}
	services.spans = append(services.spans, vulkan.ColorSpan{Left: left, Right: right, Color: color})
}

func printableASCII(value string) bool {
	if value == "" {
		return false
	}
	for index := range len(value) {
		if value[index] < 0x20 || value[index] >= 0x7f {
			return false
		}
	}
	return true
}

func isSingleCharacter(value string) bool {
	count := 0
	for _, character := range value {
		if count > 0 && unicode.In(character, unicode.Mn, unicode.Me, unicode.Cf) {
			continue
		}
		count++
	}
	return count == 1
}

// Rasterize, Spans and Close make the text services the Vulkan renderer's
// rasterizer (vulkan.TextRasterizer).
func (services *textServices) Rasterize(label platform.TextLabel, scale float32, skip, width, height int, allowLCD bool) ([]byte, bool, error) {
	return services.rasterizeWindow(label, scale, skip, width, height, allowLCD, nil)
}

func (services *textServices) Spans() []vulkan.ColorSpan { return services.spans }

func (services *textServices) Close() { services.close() }

// validLabel is label with the bytes of its text that are not UTF-8 replaced, as a file
// name in another encoding holds them: Pango decodes the text and the label would
// otherwise fail, taking the window's frame with it. Valid text, the usual case, is
// returned as it is.
func validLabel(label platform.TextLabel) platform.TextLabel {
	value, counts := platform.ValidLabelText(label.Value, label.Runs)
	if counts == nil && len(label.Runs) == 0 {
		label.Value = value
		return label
	}
	if counts != nil {
		runs := make([]gfx.TextRun, len(label.Runs))
		copy(runs, label.Runs)
		for index := range runs {
			runs[index].Bytes = counts[index]
		}
		label.Runs = runs
	}
	label.Value = value
	return label
}
