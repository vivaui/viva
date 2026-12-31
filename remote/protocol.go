//go:build darwin || windows || linux

// Package remote shows windows painted by another process.
//
// The guest process runs an ordinary application (Guest): its windows are laid out,
// painted and given input there, with no window of the system. The host process shows
// each of them inside a page of its own (package ui/remoteview) and passes back what its
// native window receives. Every window has a connection of its own, an ordered byte
// stream such as a Unix socket, so one that is hidden or slow holds up no other.
//
// Neither side waits for the other to paint. A guest sends a frame, then holds the next
// one until the host has shown it, so a slow or hidden host costs the guest nothing and
// a stopped guest leaves the host with the last frame it had.
//
// The two processes are usually built apart, from different versions of Viva. Protocol
// says whether they understand each other; docs/remote-windows.md has the rules for
// changing it.
package remote

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/window"
)

// Protocol numbers what the two processes say to each other. Both ends must have the
// same number: raise it with every change an older end would read wrongly, which includes
// renumbering a key, a role or another constant that travels as its value.
const Protocol = 1

// Kind names a message.
type Kind uint8

const (
	// From the host.
	KindConfigure Kind = iota + 1
	KindPointer
	KindScroll
	KindKey
	KindShortcut
	KindText
	KindDrop
	KindAccess
	KindShown
	KindReply
	KindPing
	KindClose
)

const (
	// From the guest.
	KindHello Kind = iota + 65
	KindAssets
	KindFrame
	KindVerdict
	KindRequest
	KindPong
	KindClosed
)

// KindApplication is data the two applications agree on, either way.
const KindApplication Kind = 129

// maxMessage bounds one message: a picture asset is the largest.
const maxMessage = 96 << 20

// keptBuffer is the largest buffer kept for the next message: a picture passes once and
// should not hold its size for as long as the window is open.
const keptBuffer = 1 << 20

// ErrMessage reports a message the receiver cannot take.
var ErrMessage = errors.New("remote: malformed message")

// ProtocolError reports a peer built with another Protocol.
type ProtocolError struct{ Peer int }

func (err *ProtocolError) Error() string {
	return fmt.Sprintf("remote: the other process speaks protocol %d, this one %d", err.Peer, Protocol)
}

// Hello is the guest's first message.
type Hello struct{ Protocol int }

// Configure tells the guest about the window that shows it; the host's first message.
// Region is the part of the window the guest fills; popups may use the whole window.
type Configure struct {
	Protocol     int
	Window       gfx.Size
	Region       gfx.Rect
	Scale        float32
	Appearance   app.Appearance
	ReduceMotion bool
	Active       bool
}

// Input is one event of the host's window.
type Input struct {
	Serial uint64

	Kind       gfx.PointerEventKind `json:",omitempty"`
	Button     gfx.PointerButton    `json:",omitempty"`
	Modifiers  gfx.Modifiers        `json:",omitempty"`
	X, Y       float32              `json:",omitempty"`
	ScreenX    float32              `json:",omitempty"`
	ScreenY    float32              `json:",omitempty"`
	ClickCount int                  `json:",omitempty"`
	Device     gfx.PointerDevice    `json:",omitempty"`
	PointerID  int32                `json:",omitempty"`

	Phase          gfx.ScrollPhase `json:",omitempty"`
	DeltaX, DeltaY float32         `json:",omitempty"`
	Pages          float32         `json:",omitempty"`
	Precise        bool            `json:",omitempty"`

	Key     gfx.Key `json:",omitempty"`
	Repeat  bool    `json:",omitempty"`
	Release bool    `json:",omitempty"`
	Text    string  `json:",omitempty"`
	Typed   string  `json:",omitempty"`

	Edit *window.TextEvent `json:",omitempty"`

	Drop  gfx.FileDropPhase `json:",omitempty"`
	Paths []string          `json:",omitempty"`
}

// Access is a request of assistive technology to the control at Region of the frame
// Frame, the last one or the one before it. The guest drops it when the control is gone.
type Access struct {
	Serial, Frame uint64
	Region        int
	Action        app.AccessAction
	Number        float64 `json:",omitempty"`
	Text          string  `json:",omitempty"`
	Start, End    int32   `json:",omitempty"`
}

// FrameHeader is what a frame carries beside its regions and its paint.
type FrameHeader struct {
	Serial uint64
	// Edit is the last text event the frame answers.
	Edit   uint64
	Title  string
	Editor *app.HostedEditor `json:",omitempty"`
	// Face and Mono name the editor's fonts: their numbers differ between processes.
	Face, Mono Font
}

// Font names a registered font face across processes; the zero value is the
// interface font or the system's fixed-pitch font.
type Font struct {
	Family    string   `json:",omitempty"`
	Classic   bool     `json:",omitempty"`
	Fallbacks []string `json:",omitempty"`
}

func fontOf(face gfx.MonoFace) Font {
	return Font{Family: gfx.MonoFamilyName(face), Classic: gfx.MonoIsClassic(face), Fallbacks: gfx.MonoFallbacks(face)}
}

// Face is the font in this process.
func (font Font) Face() gfx.MonoFace {
	face := gfx.MonoSystem
	if font.Classic {
		face = gfx.MonoClassic
	} else if font.Family != "" {
		face = gfx.MonoFamily(font.Family)
	}
	return gfx.MonoStack(face, font.Fallbacks...)
}

// Verdict says whether the guest took a shortcut or, for a Drop, takes the files over it.
type Verdict struct {
	Serial  uint64
	Drop    bool `json:",omitempty"`
	Handled bool
}

// Pong answers a ping and every one before it, once what was sent before it was handled,
// or at once while the window waits for an answer to a Request. Frame is the last
// frame sent. Resting says that it was shown and that no transition is under way, so the
// window stays as it is until something happens.
type Pong struct {
	Serial, Frame uint64
	Resting       bool
}

// Closed is the guest's last message. Error is empty when the window simply closed.
type Closed struct {
	Error string `json:",omitempty"`
}

// Operation names what a Request asks for.
type Operation string

const (
	ReadText        Operation = "readText"
	WriteText       Operation = "writeText"
	WriteHTML       Operation = "writeHTML"
	ReadImage       Operation = "readImage"
	WriteImage      Operation = "writeImage"
	ReadFiles       Operation = "readFiles"
	WriteFiles      Operation = "writeFiles"
	OpenFiles       Operation = "openFiles"
	OpenDirectories Operation = "openDirectories"
	SaveFile        Operation = "saveFile"
)

// Request asks the host for the clipboard or for a panel, which only the process with the
// window in front may be able to give.
type Request struct {
	ID          uint64
	Operation   Operation
	Text        string                    `json:",omitempty"`
	HTML        string                    `json:",omitempty"`
	Image       []byte                    `json:",omitempty"`
	Paths       []string                  `json:",omitempty"`
	Open        *app.OpenFileOptions      `json:",omitempty"`
	Directories *app.OpenDirectoryOptions `json:",omitempty"`
	Save        *app.SaveFileOptions      `json:",omitempty"`
}

// Reply answers a Request.
type Reply struct {
	ID    uint64
	Text  string   `json:",omitempty"`
	Image []byte   `json:",omitempty"`
	Paths []string `json:",omitempty"`
	// Failure names one of the errors an application tells apart; Error is the message of
	// any other.
	Failure string `json:",omitempty"`
	Error   string `json:",omitempty"`
}

// failures are the errors that keep their identity across the processes.
var failures = map[string]error{
	"canceled": app.ErrCanceled, "unsupported": app.ErrUnsupported, "noImage": app.ErrNoImage, "noFiles": app.ErrNoFiles,
}

// Fail makes the reply report err; nil changes nothing.
func (reply *Reply) Fail(err error) {
	if err == nil {
		return
	}
	for name, known := range failures {
		if errors.Is(err, known) {
			reply.Failure = name
			return
		}
	}
	reply.Error = err.Error()
}

// Err is the error the reply reports, nil when the request succeeded.
func (reply *Reply) Err() error {
	if err, known := failures[reply.Failure]; known {
		return err
	}
	if reply.Error != "" || reply.Failure != "" {
		return errors.New(reply.Error + reply.Failure)
	}
	return nil
}

// WriteMessage writes one message in a single call to writer and returns scratch, grown,
// for the next one.
func WriteMessage(writer io.Writer, scratch []byte, kind Kind, parts ...[]byte) ([]byte, error) {
	packet, err := encodeMessage(scratch, kind, parts...)
	if err != nil {
		return scratch, err
	}
	_, err = writer.Write(packet)
	return KeepBuffer(packet), err
}

func encodeMessage(scratch []byte, kind Kind, parts ...[]byte) ([]byte, error) {
	size := 1
	for _, part := range parts {
		size += len(part)
	}
	if size > maxMessage {
		return scratch, fmt.Errorf("%w: %d bytes", ErrMessage, size)
	}
	if cap(scratch) < size+4 {
		scratch = make([]byte, 0, size+4)
	}
	scratch = binary.LittleEndian.AppendUint32(scratch[:0], uint32(size))
	scratch = append(scratch, byte(kind))
	for _, part := range parts {
		scratch = append(scratch, part...)
	}
	return scratch, nil
}

// ReadMessage reads one message into buffer, growing it, and returns its payload, which
// is valid until buffer is used again.
func ReadMessage(reader io.Reader, buffer []byte) (kind Kind, payload, grown []byte, err error) {
	var head [5]byte
	if _, err = io.ReadFull(reader, head[:]); err != nil {
		return 0, nil, buffer, err
	}
	size := int(binary.LittleEndian.Uint32(head[:4])) - 1
	if size < 0 || size > maxMessage {
		return 0, nil, buffer, fmt.Errorf("%w: %d bytes", ErrMessage, size)
	}
	if cap(buffer) < size {
		buffer = make([]byte, size)
	}
	buffer = buffer[:size]
	if _, err = io.ReadFull(reader, buffer); err != nil {
		return 0, nil, buffer, err
	}
	return Kind(head[4]), buffer, buffer, nil
}

// KeepBuffer returns buffer for the next message, or nil when it is too large to keep.
func KeepBuffer(buffer []byte) []byte {
	if cap(buffer) > keptBuffer {
		return nil
	}
	return buffer[:0]
}

// SplitFrame separates a frame message's header from its regions and paint.
func SplitFrame(payload []byte) (header FrameHeader, rest []byte, err error) {
	if len(payload) < 4 {
		return header, nil, ErrMessage
	}
	size := int64(binary.LittleEndian.Uint32(payload))
	if size > int64(len(payload)-4) {
		return header, nil, ErrMessage
	}
	if err = json.Unmarshal(payload[4:4+size], &header); err != nil {
		return header, nil, fmt.Errorf("%w: %w", ErrMessage, err)
	}
	return header, payload[4+size:], nil
}
