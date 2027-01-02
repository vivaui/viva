package reloadwire

import (
	"encoding/binary"
	"fmt"
	"math"
	"slices"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/window"
)

const (
	ProtocolVersion = 37
	MaxFrameBytes   = 32 << 20
	MaxStateBytes   = 8 << 20
	maxItems        = 200_000
)

type messageKind uint16

const (
	messageHello messageKind = iota + 1
	messageHelloAck
	messagePaint
	messageClick
	messageSnapshotState
	messageRestoreState
	messageCloseRequest
	messageCloseAllowed
	messageShutdown
	messagePointer
	messageKey
	messageShortcut
	messageScroll
	messageModifierTap
	messageTextInput
	messageTextEvent
	messageTextCopy
	messageTextPaste
	messageModifierRelease
	messageError = 0x7fff
	responseFlag = 0x8000
)

type WindowConfig struct {
	Title      string
	Width      int
	Height     int
	MinWidth   int
	MinHeight  int
	WindowMode uint8
	// TitlebarHeight is Config.TitlebarHeight rounded to whole logical pixels.
	TitlebarHeight uint16
	// TrafficLightScale is Config.TrafficLightScale, or zero for the system size.
	TrafficLightScale  float32
	ClearRed           float64
	ClearGreen         float64
	ClearBlue          float64
	ClearAlpha         float64
	HasClick           bool
	HasPointer         bool
	HasKey             bool
	HasShortcut        bool
	HasScroll          bool
	HasModifierTap     bool
	HasModifierRelease bool
	HasTextInput       bool
	HasClose           bool
	HasSnapshot        bool
	HasRestore         bool

	D3D11LowMemoryUploads bool
}

type Hello struct {
	Token  string
	Config WindowConfig
}

type PaintRequest struct {
	Width   float32
	Height  float32
	Hovered gfx.ID
	Pressed gfx.ID
	Focused gfx.ID
	// FocusVisible says the focused target shows its focus ring, as it does after
	// a key press and not after a pointer press.
	FocusVisible bool
	// PointerOnSurface says the pointer is on a surface the page declared with
	// gfx.Canvas.BlockSurface, such as an open menu's panel, rather than on a
	// control. SetInteraction clears the canvas's copy, so a worker paint needs it
	// carried here to draw the same frame the host described.
	PointerOnSurface bool
	ScrollX          float32
	ScrollY          float32
	// Now is the host's monotonic frame time in nanoseconds, so transitions
	// advance on the host clock no matter when the worker process is asked.
	Now          uint64
	ReduceMotion bool
}

type CanvasSnapshot struct {
	Rectangles []gfx.Rectangle
	// Triangles are the canvas's vector-shape triangles; every primitive's
	// Order places it among the others in paint order.
	Triangles []gfx.Triangle
	Shadows   []gfx.Shadow
	Images    []gfx.Image
	Texts     []gfx.Text
	Runs      []gfx.TextRun // the runs Texts refer to by RunFirst and RunCount
	Hits      []gfx.Hit
	// HitTexts is dense: one entry per Hits entry, zero for a hit that
	// declared no text geometry. Its Placement interface is carried as
	// HitPlacements so snapshots remain plain value data.
	HitTexts            []gfx.HitText
	HitPlacements       []HitPlacement
	TrappedScope        gfx.ID
	EscapeTarget        gfx.ID
	InitialFocus        gfx.ID
	InitialFocusVisible bool
	// Animating reports that a transition was still in flight, so the host
	// must schedule another frame.
	Animating bool
	// FrameDelayMs, when Animating is false, is how long the host may wait
	// before the next frame (Canvas.RequestFrameIn), in milliseconds; zero
	// asks for none.
	FrameDelayMs uint32
}

// HitPlacement is the wire snapshot of a hit's gfx.TextPlacement: whether the
// hit lays its own rows out and where its caret was painted for IME placement.
type HitPlacement struct {
	Placed   bool
	Caret    gfx.Rect
	HasCaret bool
}

// TextStateSnapshot pairs a window.TextState with a worker-local numeric token
// for its opaque text.CompositionIdentity, zero when no owner is enabled.
type TextStateSnapshot struct {
	State            window.TextState
	CompositionOwner uint64
}

// TextInputSnapshot carries the resolved value fields and capabilities of one
// worker-owned window.TextInput across the reload wire.
type TextInputSnapshot struct {
	Active             bool
	Bounds             gfx.Rect
	FontSize           float32
	Weight             float32
	Face               gfx.FontFace
	Color              gfx.Color
	MonoFace           gfx.MonoFace
	Alignment          gfx.Alignment
	CopyOverride       bool
	CopyRectangular    bool
	HasCopyText        bool
	AltSendsEscape     bool
	KeyReleases        bool
	DisableIME         bool
	NavigationKeys     bool
	EnterRouting       bool
	HideNativeOverlays bool
	HasEventHandler    bool
	HasPaste           bool
	State              TextStateSnapshot
}

type StateSlot struct {
	Key     uint64
	Version uint32
	Data    []byte
}

type encoder struct {
	data []byte
	err  error
}

func (value *encoder) raw(data []byte) {
	if value.err != nil {
		return
	}
	if len(data) > MaxFrameBytes-len(value.data) {
		value.err = fmt.Errorf("reload protocol payload exceeds %d bytes", MaxFrameBytes)
		return
	}
	value.data = append(value.data, data...)
}

func (value *encoder) u8(number uint8) { value.raw([]byte{number}) }
func (value *encoder) bool(flag bool) {
	if flag {
		value.u8(1)
	} else {
		value.u8(0)
	}
}
func (value *encoder) u16(number uint16) {
	var data [2]byte
	binary.LittleEndian.PutUint16(data[:], number)
	value.raw(data[:])
}
func (value *encoder) u32(number uint32) {
	var data [4]byte
	binary.LittleEndian.PutUint32(data[:], number)
	value.raw(data[:])
}
func (value *encoder) u64(number uint64) {
	var data [8]byte
	binary.LittleEndian.PutUint64(data[:], number)
	value.raw(data[:])
}

// id writes an identity as 64 bits.
func (value *encoder) id(id gfx.ID) { value.u64(id.Bits()) }

func (value *encoder) f32(number float32) { value.u32(math.Float32bits(number)) }
func (value *encoder) f64(number float64) { value.u64(math.Float64bits(number)) }
func (value *encoder) string(text string) {
	if len(text) > MaxFrameBytes {
		value.err = fmt.Errorf("reload protocol string exceeds %d bytes", MaxFrameBytes)
		return
	}
	value.u32(uint32(len(text)))
	value.raw([]byte(text))
}
func (value *encoder) bytes(data []byte) {
	value.u32(uint32(len(data)))
	value.raw(data)
}

type decoder struct {
	data   []byte
	offset int
	err    error
}

func (value *decoder) raw(length int) []byte {
	if value.err != nil {
		return nil
	}
	if length < 0 || length > len(value.data)-value.offset {
		value.err = fmt.Errorf("truncated reload protocol payload")
		return nil
	}
	data := value.data[value.offset : value.offset+length]
	value.offset += length
	return data
}

func (value *decoder) u8() uint8 {
	data := value.raw(1)
	if len(data) == 0 {
		return 0
	}
	return data[0]
}
func (value *decoder) bool() bool {
	flag := value.u8()
	if flag > 1 && value.err == nil {
		value.err = fmt.Errorf("invalid reload protocol boolean %d", flag)
	}
	return flag == 1
}
func (value *decoder) u16() uint16 {
	data := value.raw(2)
	if len(data) != 2 {
		return 0
	}
	return binary.LittleEndian.Uint16(data)
}
func (value *decoder) u32() uint32 {
	data := value.raw(4)
	if len(data) != 4 {
		return 0
	}
	return binary.LittleEndian.Uint32(data)
}
func (value *decoder) u64() uint64 {
	data := value.raw(8)
	if len(data) != 8 {
		return 0
	}
	return binary.LittleEndian.Uint64(data)
}
func (value *decoder) id() gfx.ID { return gfx.IDFromBits(value.u64()) }

func (value *decoder) f32() float32 { return math.Float32frombits(value.u32()) }
func (value *decoder) f64() float64 { return math.Float64frombits(value.u64()) }
func (value *decoder) string() string {
	length := value.u32()
	if length > MaxFrameBytes {
		value.err = fmt.Errorf("reload protocol string exceeds %d bytes", MaxFrameBytes)
		return ""
	}
	return string(value.raw(int(length)))
}
func (value *decoder) bytes() []byte {
	length := value.u32()
	if length > MaxFrameBytes {
		value.err = fmt.Errorf("reload protocol byte string exceeds %d bytes", MaxFrameBytes)
		return nil
	}
	return append([]byte(nil), value.raw(int(length))...)
}
func (value *decoder) finish() error {
	if value.err != nil {
		return value.err
	}
	if value.offset != len(value.data) {
		return fmt.Errorf("reload protocol payload has %d trailing bytes", len(value.data)-value.offset)
	}
	return nil
}

func encodeHello(value Hello) ([]byte, error) {
	var result encoder
	result.string(value.Token)
	encodeWindowConfig(&result, value.Config)
	return result.data, result.err
}

func decodeHello(data []byte) (Hello, error) {
	value := decoder{data: data}
	result := Hello{Token: value.string(), Config: decodeWindowConfig(&value)}
	return result, value.finish()
}

func encodeWindowConfig(result *encoder, value WindowConfig) {
	result.string(value.Title)
	result.u32(uint32(value.Width))
	result.u32(uint32(value.Height))
	result.u32(uint32(value.MinWidth))
	result.u32(uint32(value.MinHeight))
	result.u8(value.WindowMode)
	result.u16(value.TitlebarHeight)
	result.f32(value.TrafficLightScale)
	result.f64(value.ClearRed)
	result.f64(value.ClearGreen)
	result.f64(value.ClearBlue)
	result.f64(value.ClearAlpha)
	result.bool(value.HasClick)
	result.bool(value.HasPointer)
	result.bool(value.HasKey)
	result.bool(value.HasShortcut)
	result.bool(value.HasScroll)
	result.bool(value.HasModifierTap)
	result.bool(value.HasModifierRelease)
	result.bool(value.HasTextInput)
	result.bool(value.HasClose)
	result.bool(value.HasSnapshot)
	result.bool(value.HasRestore)
	result.bool(value.D3D11LowMemoryUploads)
}

func decodeWindowConfig(value *decoder) WindowConfig {
	return WindowConfig{
		Title: value.string(), Width: int(value.u32()), Height: int(value.u32()),
		MinWidth: int(value.u32()), MinHeight: int(value.u32()), WindowMode: value.u8(), TitlebarHeight: value.u16(),
		TrafficLightScale: value.f32(),
		ClearRed:          value.f64(), ClearGreen: value.f64(), ClearBlue: value.f64(), ClearAlpha: value.f64(),
		HasClick: value.bool(), HasPointer: value.bool(), HasKey: value.bool(), HasShortcut: value.bool(), HasScroll: value.bool(), HasModifierTap: value.bool(), HasModifierRelease: value.bool(),
		HasTextInput: value.bool(), HasClose: value.bool(), HasSnapshot: value.bool(), HasRestore: value.bool(),
		D3D11LowMemoryUploads: value.bool(),
	}
}

func encodePaintRequest(value PaintRequest) []byte {
	var result encoder
	result.f32(value.Width)
	result.f32(value.Height)
	result.id(value.Hovered)
	result.id(value.Pressed)
	result.id(value.Focused)
	result.bool(value.FocusVisible)
	result.bool(value.PointerOnSurface)
	result.f32(value.ScrollX)
	result.f32(value.ScrollY)
	result.u64(value.Now)
	result.bool(value.ReduceMotion)
	return result.data
}

func decodePaintRequest(data []byte) (PaintRequest, error) {
	value := decoder{data: data}
	result := PaintRequest{
		Width: value.f32(), Height: value.f32(), Hovered: value.id(), Pressed: value.id(), Focused: value.id(),
		FocusVisible: value.bool(), PointerOnSurface: value.bool(), ScrollX: value.f32(), ScrollY: value.f32(),
		Now: value.u64(), ReduceMotion: value.bool(),
	}
	return result, value.finish()
}

func encodePointerEvent(value gfx.PointerEvent) []byte {
	var result encoder
	result.u8(uint8(value.Kind))
	result.u8(uint8(value.Button))
	result.u8(uint8(value.Modifiers))
	result.f32(value.X)
	result.f32(value.Y)
	result.f32(value.Viewport.Width)
	result.f32(value.Viewport.Height)
	result.id(value.Target)
	result.bool(value.Captured)
	return result.data
}

func decodePointerEvent(data []byte) (gfx.PointerEvent, error) {
	value := decoder{data: data}
	result := gfx.PointerEvent{
		Kind: gfx.PointerEventKind(value.u8()), Button: gfx.PointerButton(value.u8()), Modifiers: gfx.Modifiers(value.u8()),
		X: value.f32(), Y: value.f32(), Viewport: gfx.Size{Width: value.f32(), Height: value.f32()}, Target: value.id(), Captured: value.bool(),
	}
	if err := value.finish(); err != nil {
		return gfx.PointerEvent{}, err
	}
	if result.Kind < gfx.PointerDown || result.Kind > gfx.PointerExit {
		return gfx.PointerEvent{}, fmt.Errorf("invalid reload pointer event kind %d", result.Kind)
	}
	if result.Button > gfx.PointerButtonForward {
		return gfx.PointerEvent{}, fmt.Errorf("invalid reload pointer button %d", result.Button)
	}
	if !validModifiers(result.Modifiers) {
		return gfx.PointerEvent{}, fmt.Errorf("invalid reload pointer modifiers %d", result.Modifiers)
	}
	return result, nil
}

func encodeKeyEvent(value gfx.KeyEvent) []byte {
	var result encoder
	result.u16(uint16(value.Key))
	result.u8(uint8(value.Modifiers))
	result.id(value.Target)
	result.bool(value.Repeat)
	result.string(value.Text)
	return result.data
}

func decodeKeyEvent(data []byte) (gfx.KeyEvent, error) {
	value := decoder{data: data}
	result := gfx.KeyEvent{Key: gfx.Key(value.u16()), Modifiers: gfx.Modifiers(value.u8()), Target: value.id(), Repeat: value.bool(), Text: value.string()}
	if err := value.finish(); err != nil {
		return gfx.KeyEvent{}, err
	}
	if result.Key > gfx.KeyF12 {
		return gfx.KeyEvent{}, fmt.Errorf("invalid reload key %d", result.Key)
	}
	if !validModifiers(result.Modifiers) {
		return gfx.KeyEvent{}, fmt.Errorf("invalid reload key modifiers %d", result.Modifiers)
	}
	return result, nil
}

func encodeScrollEvent(value gfx.ScrollEvent) []byte {
	var result encoder
	result.u8(uint8(value.Modifiers))
	result.f32(value.X)
	result.f32(value.Y)
	result.f32(value.DeltaX)
	result.f32(value.DeltaY)
	result.f32(value.Pages)
	result.f32(value.Viewport.Width)
	result.f32(value.Viewport.Height)
	result.id(value.Target)
	result.bool(value.Precise)
	return result.data
}

func decodeScrollEvent(data []byte) (gfx.ScrollEvent, error) {
	value := decoder{data: data}
	result := gfx.ScrollEvent{
		Modifiers: gfx.Modifiers(value.u8()), X: value.f32(), Y: value.f32(),
		DeltaX: value.f32(), DeltaY: value.f32(), Pages: value.f32(), Viewport: gfx.Size{Width: value.f32(), Height: value.f32()}, Target: value.id(), Precise: value.bool(),
	}
	if err := value.finish(); err != nil {
		return gfx.ScrollEvent{}, err
	}
	if !validModifiers(result.Modifiers) {
		return gfx.ScrollEvent{}, fmt.Errorf("invalid reload scroll modifiers %d", result.Modifiers)
	}
	return result, nil
}

func encodeModifierTapEvent(value gfx.ModifierTapEvent) []byte {
	var result encoder
	result.u8(uint8(value.Key))
	result.id(value.Target)
	return result.data
}

func decodeModifierTapEvent(data []byte) (gfx.ModifierTapEvent, error) {
	value := decoder{data: data}
	result := gfx.ModifierTapEvent{Key: gfx.Key(value.u8()), Target: value.id()}
	if err := value.finish(); err != nil {
		return gfx.ModifierTapEvent{}, err
	}
	if !result.Key.IsModifier() {
		return gfx.ModifierTapEvent{}, fmt.Errorf("invalid reload modifier tap key %d", result.Key)
	}
	return result, nil
}

func encodeModifierReleaseEvent(value gfx.ModifierReleaseEvent) []byte {
	var result encoder
	result.u8(uint8(value.Key))
	result.u8(uint8(value.Modifiers))
	return result.data
}

func decodeModifierReleaseEvent(data []byte) (gfx.ModifierReleaseEvent, error) {
	value := decoder{data: data}
	result := gfx.ModifierReleaseEvent{Key: gfx.Key(value.u8()), Modifiers: gfx.Modifiers(value.u8())}
	if err := value.finish(); err != nil {
		return gfx.ModifierReleaseEvent{}, err
	}
	if !result.Key.IsModifier() {
		return gfx.ModifierReleaseEvent{}, fmt.Errorf("invalid reload modifier release key %d", result.Key)
	}
	return result, nil
}

func encodeEventResult(value gfx.EventResult) []byte {
	var result encoder
	result.id(value.Focus)
	result.bool(value.Handled)
	result.bool(value.Repaint)
	result.bool(value.Blur)
	result.bool(value.FocusVisible)
	result.string(value.ClipboardText)
	result.bool(value.ContinueTraversal)
	result.id(value.Activate)
	return result.data
}

func decodeEventResult(data []byte) (gfx.EventResult, error) {
	value := decoder{data: data}
	result := gfx.EventResult{
		Focus: value.id(), Handled: value.bool(), Repaint: value.bool(), Blur: value.bool(), FocusVisible: value.bool(),
		ClipboardText: value.string(), ContinueTraversal: value.bool(), Activate: value.id(),
	}
	return result, value.finish()
}

func validModifiers(value gfx.Modifiers) bool {
	const supported = gfx.ModifierShift | gfx.ModifierControl | gfx.ModifierAlt | gfx.ModifierMeta
	return value&^supported == 0
}

func encodeCanvas(value CanvasSnapshot) ([]byte, error) {
	var result encoder
	result.u32(uint32(len(value.Rectangles)))
	for _, rectangle := range value.Rectangles {
		encodeRect(&result, rectangle.Bounds)
		encodeColor(&result, rectangle.Color)
		result.f32(rectangle.Radius)
		result.u16(rectangle.Layer)
		encodeRect(&result, rectangle.ClipOf)
		result.bool(rectangle.HasClip)
		result.u32(rectangle.Order)
	}
	result.u32(uint32(len(value.Triangles)))
	for _, triangle := range value.Triangles {
		for _, point := range triangle.Points {
			result.f32(point.X)
			result.f32(point.Y)
		}
		encodeColor(&result, triangle.Color)
		encodeColor(&result, triangle.Shade[0])
		encodeColor(&result, triangle.Shade[1])
		result.bool(triangle.Shaded)
		result.u16(triangle.Layer)
		result.u8(triangle.EdgeMask)
		result.bool(triangle.Coverage != nil)
		if coverage := triangle.Coverage; coverage != nil {
			for _, point := range coverage.Points {
				result.f32(point.X)
				result.f32(point.Y)
			}
			result.u8(coverage.EdgeMask)
		}
		encodeRect(&result, triangle.ClipOf)
		result.bool(triangle.HasClip)
		result.u32(triangle.Order)
	}
	result.u32(uint32(len(value.Shadows)))
	for _, shadow := range value.Shadows {
		encodeRect(&result, shadow.Bounds)
		result.f32(shadow.Radius)
		encodeColor(&result, shadow.Color)
		result.f32(shadow.Style.OffsetX)
		result.f32(shadow.Style.OffsetY)
		result.f32(shadow.Style.Blur)
		result.f32(shadow.Style.Spread)
		result.u16(shadow.Layer)
		encodeRect(&result, shadow.ClipOf)
		result.bool(shadow.HasClip)
		result.u32(shadow.Order)
	}
	result.u32(uint32(len(value.Images)))
	for _, image := range value.Images {
		result.bytes(image.Bitmap.Pix)
		result.u32(uint32(image.Bitmap.Width))
		result.u32(uint32(image.Bitmap.Height))
		result.u32(uint32(image.Bitmap.Stride))
		result.u64(image.Bitmap.ID)
		result.u32(image.Bitmap.Version)
		encodeRect(&result, image.Source)
		encodeRect(&result, image.Bounds)
		result.f32(image.Radius)
		result.f32(image.Fade)
		result.u16(image.Layer)
		encodeRect(&result, image.ClipOf)
		result.bool(image.HasClip)
		result.u32(image.Order)
	}
	result.u32(uint32(len(value.Runs)))
	for _, run := range value.Runs {
		result.u32(uint32(run.Column))
		result.u32(uint32(run.Bytes))
		result.u32(uint32(run.Cells))
		encodeColor(&result, run.Color)
		result.f32(run.Weight)
		result.bool(run.Italic)
		result.bool(run.Underline)
		result.bool(run.Strike)
	}
	result.u32(uint32(len(value.Texts)))
	for _, text := range value.Texts {
		result.string(text.Value)
		encodeRect(&result, text.Bounds)
		result.f32(text.Style.Size)
		result.f32(text.Style.Weight)
		result.bool(text.Style.Italic)
		encodeFontFace(&result, text.Style.Face)
		encodeColor(&result, text.Style.Color)
		result.bool(text.Style.Mono)
		result.u16(uint16(text.Style.MonoFace))
		result.f32(text.CellWidth)
		result.u32(uint32(text.RunFirst))
		result.u32(uint32(text.RunCount))
		result.u16(text.Layer)
		encodeRect(&result, text.ClipOf)
		result.bool(text.HasClip)
		result.u32(text.Order)
		result.u32(text.Identity.Owner)
		result.u64(text.Identity.Item)
		result.bool(text.HasQuad)
		if text.HasQuad {
			for _, point := range text.Quad {
				result.f32(point.X)
				result.f32(point.Y)
			}
			for _, tint := range text.Tint {
				encodeColor(&result, tint)
			}
		}
	}
	result.u32(uint32(len(value.Hits)))
	for index, hit := range value.Hits {
		var text gfx.HitText
		if index < len(value.HitTexts) {
			text = value.HitTexts[index]
		}
		var placement HitPlacement
		if index < len(value.HitPlacements) {
			placement = value.HitPlacements[index]
		}
		result.id(hit.ID)
		encodeRect(&result, hit.Bounds)
		result.string(hit.Label)
		result.string(hit.Value)
		result.string(hit.Hint)
		result.id(hit.Scope)
		result.id(hit.DialogFooter)
		result.u16(hit.Layer)
		result.u8(uint8(hit.Role))
		result.bool(hit.Disabled)
		result.bool(hit.Checked)
		result.bool(hit.Selected)
		result.bool(hit.Expanded)
		result.bool(hit.Multiline)
		result.bool(hit.ReadOnly)
		result.bool(hit.Invalid)
		result.bool(hit.Secure)
		result.bool(hit.Focusable)
		result.bool(hit.Autofocus)
		result.bool(hit.Block)
		result.bool(hit.BlockSurface)
		result.bool(hit.MovesWindow)
		result.bool(hit.TakesEdge)
		result.bool(hit.HideNativeOverlays)
		result.bool(hit.NavigationKeys)
		result.bool(hit.SelectAllOnFocus)
		result.bool(hit.EnterRouting)
		result.bool(hit.TypeAhead)
		encodeRect(&result, text.Bounds)
		result.f32(text.Size)
		encodeColor(&result, text.Color)
		result.f32(text.Weight)
		encodeFontFace(&result, text.Face)
		result.u8(uint8(text.Alignment))
		result.f32(text.Scroll)
		result.bool(placement.Placed)
		if placement.Placed {
			result.bool(placement.HasCaret)
			if placement.HasCaret {
				encodeRect(&result, placement.Caret)
			}
		}
	}
	result.id(value.TrappedScope)
	result.id(value.EscapeTarget)
	result.id(value.InitialFocus)
	result.bool(value.InitialFocusVisible)
	result.bool(value.Animating)
	result.u32(value.FrameDelayMs)
	return result.data, result.err
}

func decodeCanvas(data []byte) (CanvasSnapshot, error) {
	value := decoder{data: data}
	var result CanvasSnapshot
	rectangleCount := decodeCount(&value)
	result.Rectangles = make([]gfx.Rectangle, rectangleCount)
	for index := range result.Rectangles {
		result.Rectangles[index] = gfx.Rectangle{
			Bounds: decodeRect(&value), Color: decodeColor(&value), Radius: value.f32(), Layer: value.u16(),
			ClipOf: decodeRect(&value), HasClip: value.bool(), Order: value.u32(),
		}
	}
	triangleCount := decodeCount(&value)
	result.Triangles = make([]gfx.Triangle, triangleCount)
	for index := range result.Triangles {
		var triangle gfx.Triangle
		for point := range triangle.Points {
			triangle.Points[point] = gfx.Point{X: value.f32(), Y: value.f32()}
		}
		triangle.Color = decodeColor(&value)
		triangle.Shade[0], triangle.Shade[1] = decodeColor(&value), decodeColor(&value)
		triangle.Shaded = value.bool()
		triangle.Layer = value.u16()
		triangle.EdgeMask = value.u8()
		if value.bool() {
			coverage := new(gfx.StrokeCoverage)
			for point := range coverage.Points {
				coverage.Points[point] = gfx.Point{X: value.f32(), Y: value.f32()}
			}
			coverage.EdgeMask = value.u8()
			triangle.Coverage = coverage
		}
		triangle.ClipOf, triangle.HasClip = decodeRect(&value), value.bool()
		triangle.Order = value.u32()
		result.Triangles[index] = triangle
	}
	shadowCount := decodeCount(&value)
	result.Shadows = make([]gfx.Shadow, shadowCount)
	for index := range result.Shadows {
		result.Shadows[index] = gfx.Shadow{
			Bounds: decodeRect(&value), Radius: value.f32(), Color: decodeColor(&value),
			Style: gfx.ShadowStyle{OffsetX: value.f32(), OffsetY: value.f32(), Blur: value.f32(), Spread: value.f32()},
			Layer: value.u16(), ClipOf: decodeRect(&value), HasClip: value.bool(),
			Order: value.u32(),
		}
	}
	imageCount := decodeCount(&value)
	result.Images = make([]gfx.Image, imageCount)
	for index := range result.Images {
		pixels := value.bytes()
		bitmap := gfx.Bitmap{
			Pix: pixels, Width: int(value.u32()), Height: int(value.u32()), Stride: int(value.u32()),
			ID: value.u64(), Version: value.u32(),
		}
		result.Images[index] = gfx.Image{
			Bitmap: bitmap, Source: decodeRect(&value), Bounds: decodeRect(&value),
			Radius: value.f32(), Fade: value.f32(), Layer: value.u16(),
			ClipOf: decodeRect(&value), HasClip: value.bool(), Order: value.u32(),
		}
		invalid := bitmap.Width <= 0 || bitmap.Height <= 0 || bitmap.Width > MaxFrameBytes/4 || bitmap.Stride < bitmap.Width*4
		if !invalid {
			invalid = len(bitmap.Pix) < bitmap.Width*4 || bitmap.Height-1 > len(bitmap.Pix)/bitmap.Stride ||
				(bitmap.Height-1)*bitmap.Stride > len(bitmap.Pix)-bitmap.Width*4
		}
		if invalid {
			if value.err == nil {
				value.err = fmt.Errorf("reload protocol bitmap %d is invalid", index)
			}
		}
	}
	runCount := decodeCount(&value)
	result.Runs = make([]gfx.TextRun, runCount)
	for index := range result.Runs {
		result.Runs[index] = gfx.TextRun{
			Column: int32(value.u32()), Bytes: int32(value.u32()), Cells: int32(value.u32()),
			Color: decodeColor(&value), Weight: value.f32(),
			Italic: value.bool(), Underline: value.bool(), Strike: value.bool(),
		}
	}
	textCount := decodeCount(&value)
	result.Texts = make([]gfx.Text, textCount)
	for index := range result.Texts {
		text := gfx.Text{
			Value: value.string(), Bounds: decodeRect(&value),
			Style: gfx.TextStyle{Size: value.f32(), Weight: value.f32(), Italic: value.bool(), Face: decodeFontFace(&value), Color: decodeColor(&value)},
		}
		text.Style.Mono = value.bool()
		text.Style.MonoFace = gfx.MonoFace(value.u16())
		text.CellWidth = value.f32()
		text.RunFirst, text.RunCount = int32(value.u32()), int32(value.u32())
		if text.RunFirst < 0 || text.RunCount < 0 || int64(text.RunFirst)+int64(text.RunCount) > int64(runCount) {
			if value.err == nil {
				value.err = fmt.Errorf("reload protocol text refers to runs %d+%d of %d", text.RunFirst, text.RunCount, runCount)
			}
			text.RunFirst, text.RunCount = 0, 0
		}
		text.Layer, text.ClipOf, text.HasClip = value.u16(), decodeRect(&value), value.bool()
		text.Order = value.u32()
		text.Identity = gfx.TextIdentity{Owner: value.u32(), Item: value.u64()}
		text.HasQuad = value.bool()
		if text.HasQuad {
			for corner := range text.Quad {
				text.Quad[corner] = gfx.Point{X: value.f32(), Y: value.f32()}
			}
			for corner := range text.Tint {
				text.Tint[corner] = decodeColor(&value)
			}
		}
		result.Texts[index] = text
	}
	hitCount := decodeCount(&value)
	result.Hits = make([]gfx.Hit, hitCount)
	result.HitTexts = make([]gfx.HitText, hitCount)
	for index := range result.Hits {
		result.Hits[index] = gfx.Hit{
			ID: value.id(), Bounds: decodeRect(&value), Label: value.string(), Value: value.string(), Hint: value.string(),
			Scope: value.id(), DialogFooter: value.id(), Layer: value.u16(), Role: gfx.Role(value.u8()), Disabled: value.bool(), Checked: value.bool(),
			Selected: value.bool(), Expanded: value.bool(), Multiline: value.bool(), ReadOnly: value.bool(), Invalid: value.bool(), Secure: value.bool(), Focusable: value.bool(), Autofocus: value.bool(), Block: value.bool(), BlockSurface: value.bool(), MovesWindow: value.bool(), TakesEdge: value.bool(),
			HideNativeOverlays: value.bool(), NavigationKeys: value.bool(), SelectAllOnFocus: value.bool(), EnterRouting: value.bool(), TypeAhead: value.bool(),
		}
		text := gfx.HitText{
			Bounds: decodeRect(&value), Size: value.f32(), Color: decodeColor(&value), Weight: value.f32(),
			Face:      decodeFontFace(&value),
			Alignment: gfx.Alignment(value.u8()), Scroll: value.f32(),
		}
		if text.Alignment > gfx.AlignEnd && value.err == nil {
			value.err = fmt.Errorf("invalid reload hit text alignment %d", text.Alignment)
		}
		result.HitTexts[index] = text
		if value.bool() {
			if result.HitPlacements == nil {
				result.HitPlacements = make([]HitPlacement, hitCount)
			}
			placement := HitPlacement{Placed: true, HasCaret: value.bool()}
			if placement.HasCaret {
				placement.Caret = decodeRect(&value)
			}
			result.HitPlacements[index] = placement
		}
	}
	result.TrappedScope = value.id()
	result.EscapeTarget = value.id()
	result.InitialFocus = value.id()
	result.InitialFocusVisible = value.bool()
	result.Animating = value.bool()
	result.FrameDelayMs = value.u32()
	return result, value.finish()
}

func encodeState(slots []StateSlot) ([]byte, error) {
	if err := validateState(slots); err != nil {
		return nil, err
	}
	var result encoder
	result.u32(uint32(len(slots)))
	for _, slot := range slots {
		result.u64(slot.Key)
		result.u32(slot.Version)
		result.bytes(slot.Data)
	}
	return result.data, result.err
}

func decodeState(data []byte) ([]StateSlot, error) {
	value := decoder{data: data}
	count := decodeCount(&value)
	result := make([]StateSlot, count)
	for index := range result {
		result[index] = StateSlot{Key: value.u64(), Version: value.u32(), Data: value.bytes()}
	}
	if err := value.finish(); err != nil {
		return nil, err
	}
	if err := validateState(result); err != nil {
		return nil, err
	}
	return result, nil
}

func validateState(slots []StateSlot) error {
	if len(slots) > maxItems {
		return fmt.Errorf("reload state has too many slots: %d", len(slots))
	}
	total := 0
	keys := make(map[uint64]struct{}, len(slots))
	for _, slot := range slots {
		if slot.Key == 0 {
			return fmt.Errorf("reload state slot key 0 is reserved")
		}
		if _, exists := keys[slot.Key]; exists {
			return fmt.Errorf("duplicate reload state slot key %d", slot.Key)
		}
		keys[slot.Key] = struct{}{}
		total += len(slot.Data)
		if total > MaxStateBytes {
			return fmt.Errorf("reload state exceeds %d bytes", MaxStateBytes)
		}
	}
	return nil
}

func decodeCount(value *decoder) int {
	count := value.u32()
	if count > maxItems && value.err == nil {
		value.err = fmt.Errorf("reload protocol item count %d exceeds %d", count, maxItems)
		return 0
	}
	return int(count)
}

func encodeRect(result *encoder, value gfx.Rect) {
	result.f32(value.X)
	result.f32(value.Y)
	result.f32(value.Width)
	result.f32(value.Height)
}
func decodeRect(value *decoder) gfx.Rect {
	return gfx.Rect{X: value.f32(), Y: value.f32(), Width: value.f32(), Height: value.f32()}
}
func encodeColor(result *encoder, value gfx.Color) {
	result.f32(value.Red)
	result.f32(value.Green)
	result.f32(value.Blue)
	result.f32(value.Alpha)
}
func decodeColor(value *decoder) gfx.Color {
	return gfx.Color{Red: value.f32(), Green: value.f32(), Blue: value.f32(), Alpha: value.f32()}
}

func encodeTextInputContext(value window.TextInputContext) []byte {
	var result encoder
	result.id(value.ID)
	encodeRect(&result, value.Bounds)
	result.u16(value.Layer)
	result.bool(value.Multiline)
	result.bool(value.ReadOnly)
	result.bool(value.Secure)
	result.bool(value.NavigationKeys)
	result.bool(value.SelectAllOnFocus)
	result.bool(value.EnterRouting)
	result.bool(value.Terminal)
	result.bool(value.TypeAhead)
	encodeRect(&result, value.TextBounds)
	result.f32(value.FontSize)
	result.f32(value.FontWeight)
	encodeFontFace(&result, value.Face)
	encodeColor(&result, value.TextColor)
	result.u8(uint8(value.Alignment))
	result.f32(value.TextScroll)
	result.bool(value.HideNativeOverlays)
	return result.data
}

func decodeTextInputContext(data []byte) (window.TextInputContext, error) {
	value := decoder{data: data}
	result := window.TextInputContext{
		ID:                 value.id(),
		Bounds:             decodeRect(&value),
		Layer:              value.u16(),
		Multiline:          value.bool(),
		ReadOnly:           value.bool(),
		Secure:             value.bool(),
		NavigationKeys:     value.bool(),
		SelectAllOnFocus:   value.bool(),
		EnterRouting:       value.bool(),
		Terminal:           value.bool(),
		TypeAhead:          value.bool(),
		TextBounds:         decodeRect(&value),
		FontSize:           value.f32(),
		FontWeight:         value.f32(),
		Face:               decodeFontFace(&value),
		TextColor:          decodeColor(&value),
		Alignment:          gfx.Alignment(value.u8()),
		TextScroll:         value.f32(),
		HideNativeOverlays: value.bool(),
	}
	if err := value.finish(); err != nil {
		return window.TextInputContext{}, err
	}
	if result.Alignment > gfx.AlignEnd {
		return window.TextInputContext{}, fmt.Errorf("invalid reload text input alignment %d", result.Alignment)
	}
	return result, nil
}

func encodeTextRange(result *encoder, value window.TextRange) {
	result.u32(uint32(int32(value.Start)))
	result.u32(uint32(int32(value.End)))
}

func decodeTextRange(value *decoder) window.TextRange {
	return window.TextRange{Start: int(int32(value.u32())), End: int(int32(value.u32()))}
}

func encodeTextStateSnapshotInto(result *encoder, value TextStateSnapshot) {
	result.bool(value.State.SelectionReversed)
	result.string(value.State.Value)
	encodeTextRange(result, value.State.Selection)
	encodeTextRange(result, value.State.Composition)
	result.bool(value.State.Composing)
	result.bool(value.State.TentativeComposition)
	result.bool(value.State.Redraw)
	result.u64(value.CompositionOwner)
}

func decodeTextStateSnapshotFrom(value *decoder) TextStateSnapshot {
	return TextStateSnapshot{
		State: window.TextState{
			SelectionReversed:    value.bool(),
			Value:                value.string(),
			Selection:            decodeTextRange(value),
			Composition:          decodeTextRange(value),
			Composing:            value.bool(),
			TentativeComposition: value.bool(),
			Redraw:               value.bool(),
		},
		CompositionOwner: value.u64(),
	}
}

func encodeTextStateSnapshot(value TextStateSnapshot) ([]byte, error) {
	var result encoder
	encodeTextStateSnapshotInto(&result, value)
	return result.data, result.err
}

func decodeTextStateSnapshot(data []byte) (TextStateSnapshot, error) {
	value := decoder{data: data}
	result := decodeTextStateSnapshotFrom(&value)
	return result, value.finish()
}

func encodeTextInputSnapshot(value TextInputSnapshot) ([]byte, error) {
	var result encoder
	result.bool(value.Active)
	if !value.Active {
		return result.data, result.err
	}
	encodeRect(&result, value.Bounds)
	result.f32(value.FontSize)
	result.f32(value.Weight)
	encodeFontFace(&result, value.Face)
	encodeColor(&result, value.Color)
	result.u16(uint16(value.MonoFace))
	result.u8(uint8(value.Alignment))
	result.bool(value.CopyOverride)
	result.bool(value.CopyRectangular)
	result.bool(value.HasCopyText)
	result.bool(value.AltSendsEscape)
	result.bool(value.KeyReleases)
	result.bool(value.DisableIME)
	result.bool(value.NavigationKeys)
	result.bool(value.EnterRouting)
	result.bool(value.HideNativeOverlays)
	result.bool(value.HasEventHandler)
	result.bool(value.HasPaste)
	encodeTextStateSnapshotInto(&result, value.State)
	return result.data, result.err
}

func decodeTextInputSnapshot(data []byte) (TextInputSnapshot, error) {
	value := decoder{data: data}
	active := value.bool()
	if !active {
		return TextInputSnapshot{}, value.finish()
	}
	result := TextInputSnapshot{
		Active:             true,
		Bounds:             decodeRect(&value),
		FontSize:           value.f32(),
		Weight:             value.f32(),
		Face:               decodeFontFace(&value),
		Color:              decodeColor(&value),
		MonoFace:           gfx.MonoFace(value.u16()),
		Alignment:          gfx.Alignment(value.u8()),
		CopyOverride:       value.bool(),
		CopyRectangular:    value.bool(),
		HasCopyText:        value.bool(),
		AltSendsEscape:     value.bool(),
		KeyReleases:        value.bool(),
		DisableIME:         value.bool(),
		NavigationKeys:     value.bool(),
		EnterRouting:       value.bool(),
		HideNativeOverlays: value.bool(),
		HasEventHandler:    value.bool(),
		HasPaste:           value.bool(),
		State:              decodeTextStateSnapshotFrom(&value),
	}
	if err := value.finish(); err != nil {
		return TextInputSnapshot{}, err
	}
	if result.Alignment > gfx.AlignEnd {
		return TextInputSnapshot{}, fmt.Errorf("invalid reload text input snapshot alignment %d", result.Alignment)
	}
	return result, nil
}

// Font handles are process-local: a worker sends the definition, and the host
// interns it in its own registry instead of interpreting the worker's number.
func encodeFontFace(result *encoder, face gfx.FontFace) {
	result.string(gfx.FontFamilyName(face))
	fallbacks := gfx.FontFallbacks(face)
	result.u8(uint8(len(fallbacks)))
	for _, family := range fallbacks {
		result.string(family)
	}
}

func decodeFontFace(value *decoder) gfx.FontFace {
	family := value.string()
	count := int(value.u8())
	if count > 8 {
		value.err = fmt.Errorf("reload font face exceeds 8 fallback families")
		return 0
	}
	fallbacks := make([]string, count)
	for index := range fallbacks {
		fallbacks[index] = value.string()
	}
	face := gfx.FontStack(gfx.FontFamily(family), fallbacks...)
	if gfx.FontFamilyName(face) != family || !slices.Equal(gfx.FontFallbacks(face), fallbacks) {
		value.err = fmt.Errorf("reload font face could not be registered")
	}
	return face
}

func encodeTextEvent(value window.TextEvent) ([]byte, error) {
	var result encoder
	result.u8(uint8(value.Kind))
	result.bool(value.Rectangular)
	result.string(value.Text)
	encodeTextRange(&result, value.Selection)
	encodeTextRange(&result, value.MarkedSelection)
	encodeTextRange(&result, value.Replacement)
	result.bool(value.HasReplacement)
	result.u8(uint8(value.Command))
	result.u8(uint8(value.CompositionPhase))
	result.u32(uint32(int32(value.ReplacementUTF16.Start)))
	result.u32(uint32(int32(value.ReplacementUTF16.Length)))
	result.bool(value.HasReplacementUTF16)
	return result.data, result.err
}

func decodeTextEvent(data []byte) (window.TextEvent, error) {
	value := decoder{data: data}
	result := window.TextEvent{
		Kind:                window.TextEventKind(value.u8()),
		Rectangular:         value.bool(),
		Text:                value.string(),
		Selection:           decodeTextRange(&value),
		MarkedSelection:     decodeTextRange(&value),
		Replacement:         decodeTextRange(&value),
		HasReplacement:      value.bool(),
		Command:             window.TextCommand(value.u8()),
		CompositionPhase:    text.CompositionPhase(value.u8()),
		ReplacementUTF16:    text.UTF16Range{Start: int(int32(value.u32())), Length: int(int32(value.u32()))},
		HasReplacementUTF16: value.bool(),
	}
	if err := value.finish(); err != nil {
		return window.TextEvent{}, err
	}
	if result.Kind < window.TextInsert || result.Kind > window.TextCancelComposition {
		return window.TextEvent{}, fmt.Errorf("invalid reload text event kind %d", result.Kind)
	}
	if result.Command > window.TextDeleteToLineEnd {
		return window.TextEvent{}, fmt.Errorf("invalid reload text command %d", result.Command)
	}
	if result.Kind == window.TextCommandEvent && result.Command < window.TextDeleteBackward {
		return window.TextEvent{}, fmt.Errorf("invalid reload text command %d for command event", result.Command)
	}
	if result.CompositionPhase > text.CompositionEmptyCommit {
		return window.TextEvent{}, fmt.Errorf("invalid reload text composition phase %d", result.CompositionPhase)
	}
	return result, nil
}

func encodeStringPayload(value string) ([]byte, error) {
	var result encoder
	result.string(value)
	return result.data, result.err
}

func decodeStringPayload(data []byte) (string, error) {
	value := decoder{data: data}
	result := value.string()
	return result, value.finish()
}

func encodeBoolPayload(flag bool) []byte {
	var result encoder
	result.bool(flag)
	return result.data
}

func decodeBoolPayload(data []byte) (bool, error) {
	value := decoder{data: data}
	result := value.bool()
	return result, value.finish()
}
