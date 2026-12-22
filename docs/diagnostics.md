# Diagnostics

Viva keeps a structured diagnostic stream inside the process. Framework code
reports what it did and what went wrong into it; an application decides whether
to keep those events and where they go. It is the base for logging, not a
logger: it writes no file, opens no connection, starts no goroutine and keeps
nothing unless the application asks.

Two packages make it up:

| Package | What it is |
| --- | --- |
| `github.com/vivaui/viva/internal/diag` | the stream the framework reports into: levels, events, a handler, an optional ring buffer, fault context. No `log/slog` dependency. |
| `github.com/vivaui/viva/diagnostics` | the same API for applications, plus the `log/slog` adapters and `ReportFault`. |

Framework code imports the internal package, so a program that does not import
`diagnostics` links none of the `slog` adapters.

## An event

```go
type Event struct {
	Time      time.Time
	Level     Level  // Debug, Info, Warn, Error
	Subsystem string // "app", "render", "web", "platform"
	Code      string // stable, machine-readable: "fault", "device-recovered", ...
	Message   string // human text
	Attrs     []Attr // key/value pairs
}
```

An `Attr` is a key and a `Value` that holds a string, an integer, a float or a
boolean. Build one with `diagnostics.String`, `Int`, `Float` or `Bool`; a
`Value` is a small tagged union, so building one does not allocate. An slog
attribute of any other type (an error, a duration, a struct) reaches the stream
as the text slog prints for it.

`Code` is stable across releases; `Message` may change. A collector should key
on `Subsystem` and `Code`, not on the wording.

## What the framework reports today

| Subsystem | Code | Level | When |
| --- | --- | --- | --- |
| `app` | `fault` | Error | a panic caught at a native boundary; attributes `where`, `stack`, and the context |
| `app` | `fatal` | Error | `app.ShowFatalError`, with `title` |
| `render` | `device-lost` | Error | the Windows or macOS graphics device was lost again and again |
| `render` | `device-recovery-failed` | Error | the Windows or macOS device was lost and could not be made again |
| `render` | `device-recovered` | Warn | the device was lost and made again, with `software` (Windows only) |
| `render` | `first-frame` | Debug | the first frame on Linux, when `VIVA_PROFILE_STARTUP` measures it |
| `render` | `window-stats` | Debug | a Linux window closed, with its GPU counters |
| `web` | `environment` | Warn | a WebView2 environment could not be created, with `error` |

The list grows where a failure would otherwise be invisible. A successful
operation is reported only when it explains a failure or a measurement (a
recovered graphics device is a warning the user may notice), and a device that
keeps failing gives up rather than flooding the stream.

## Collecting

A handler receives every delivered event. The `slog` adapter is the shortest
route to a file, a journal, or whatever handler the program already has:

```go
file, err := os.OpenFile("app.log", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
if err != nil {
	log.Fatal(err)
}
logger := slog.New(slog.NewJSONHandler(file, &slog.HandlerOptions{Level: slog.LevelDebug}))
diagnostics.SetLevel(diagnostics.Debug)
diagnostics.SetHandler(diagnostics.SlogHandler(logger))
```

The other direction puts the application's own `slog` records in the same
stream, so one handler sees both:

```go
log := diagnostics.NewLogger(nil) // honors HandlerOptions.Level; other options are not used
log.Info("document saved", "path", path)
```

An application with several destinations composes handlers itself:

```go
diagnostics.SetHandler(func(event diagnostics.Event) {
	fileHandler(event)   // your writer
	metricsHandler(event) // your counters
})
```

A handler runs synchronously on the goroutine that reported the event. It must
return quickly: a slow destination (a network client) belongs behind its own
queue, not in a window callback. A handler that panics is ignored, and the
capture buffer still receives the event.

## Keeping the last events

`Capture` keeps a bounded ring of recent events, and `Recent` returns them
oldest first. A crash report can include them without the application writing
its own ring:

```go
diagnostics.Capture(256)
// ...
for _, event := range diagnostics.Recent(256) {
	report.WriteString(event.Message)
}
```

The buffer holds at most 4096 events and is allocated only when `Capture` is
called. `Capture(0)` stops it. The bound is a count, not bytes: an event with a
fault stack can be several kilobytes, so a full ring of stacks is bounded but
not small.

## Faults

`app.SetFaultHandler` receives panics the framework caught at native boundaries.
The same faults also enter the stream as `app`/`fault`, whether or not the
application installed a handler. `SetContext` adds attributes to every fault, so
a crash report says what the program was doing:

```go
diagnostics.SetContext(func() []diagnostics.Attr {
	return []diagnostics.Attr{
		diagnostics.String("version", buildVersion),
		diagnostics.String("document", model.Path),
		diagnostics.Bool("backend", app.PlatformTextEngine() != nil),
	}
})
```

The context function runs on the thread that panicked and must be quick. A panic
inside it is ignored.

A panic the application recovers itself enters the stream with
`diagnostics.ReportFault(subsystem, where, message, stack)`.

## Cost

- With no handler and no capture buffer, `Enabled` costs three atomic loads and
  a comparison, and `Report` returns without allocating. Attributes are built
  before `Report` is called, so a caller that passes them guards the whole call
  with `diagnostics.Enabled(level)`; an unguarded call with attributes allocates
  even when nobody listens.
- `Capture` allocates its ring once; a report copies the event's attributes only
  while capturing.
- No timer, goroutine, file descriptor or connection is created by either
  package.
- Nothing is written to stderr unless the application's handler does it. The
  few platform messages that still go to stderr, and the frame trace below, are
  independent of this stream.

## Frame trace

`VIVA_TRACE=1` makes every window write one line to stderr for each event it
receives and each frame it paints, so a developer can see why a frame was
painted and find redundant redraws and idle wake-ups. A window left alone
prints nothing; a line that keeps coming while nobody touches the window is
the bug. It works the same in a real window and in the headless driver. Any
value but empty and `0` turns it on; it is read once, at start.

```text
viva trace: w1 open "Editor" 900x600
viva trace: w1 frame 1 reason=open passes=1 retries=0 paint=3.100ms publish=0.840ms instances=412 changed=all labels=37 runs=5 bitmap-uploads=1 bitmap-bytes=4096 accessibility nodes=12
viva trace: w1 event pointer move
viva trace: w1 frame 2 reason=pointer passes=1 retries=0 paint=0.410ms publish=0.060ms input-age=0.502ms instances=412 changed=3 present=1.920ms input-to-present=2.425ms
viva trace: w1 frame 3 reason=timer passes=1 retries=0 paint=0.380ms publish=0.030ms instances=412 changed=1 present=1.700ms present-interval=16.701ms
viva trace: w1 frame 4 reason=invalidate passes=1 retries=0 paint=0.400ms publish=0.020ms instances=412 changed=0 empty present=0.110ms
viva trace: w1 event visibility hidden
viva trace: w1 skip hidden reason=invalidate
viva trace: w1 close
```

`w1` numbers the process's windows in the order they opened. An `event` line
names the kind of event and a detail: `pointer down|move|up|exit|cancel`,
`key down|up|shortcut`, `text`, `scroll`, `drop over|leave|drop`, `menu text`,
`accessibility`, `resize <width>x<height>@<scale>`, `resize enter|leave` (full
screen), `focus activate|deactivate|keyboard-lost`, `visibility
shown|hidden|minimize|restore`.

A `frame` line has these fields, in this order:

| Field | Meaning |
| --- | --- |
| `reason` | why the frame was painted; several reasons are joined by commas when one frame answers several requests |
| `passes` | runs of the page's paint function since the previous frame: settling the focus and hover after a layout change, and the event passes input delivers to controls, are counted |
| `retries` | paints a `ui` page took back and did again inside those passes, because a memoized part or a container query did not fit |
| `paint` | time in the paint function for those passes; layout is value code inside it, so it is included |
| `publish` | time reconciling the painted canvas with the retained scene, the input regions and the accessibility tree |
| `input-age` | time from the most recent input event to the frame trace when the frame includes that reason. It excludes presentation and any OS queue time before delivery. Hidden or unrelated frames clear the sample. |
| `input-to-present` | elapsed time from the latest matching input delivered to Viva to the platform presentation callback for a nonempty frame. This includes handover, but excludes the OS input queue and does not measure display scanout. |
| `present-interval` | time between presentation callbacks for consecutive nonempty frames of this window. Includes idle gaps. Use a continuous interaction when measuring pacing. |
| `instances` | retained render instances after the frame |
| `changed` | instances the renderer uploads again, `all` for a rebuild; `shrink` follows when the list got shorter |
| `labels` | text labels handed over again; absent when they were kept |
| `runs`, `bitmap-uploads`, `bitmap-bytes` | text runs, bitmap payloads flagged for upload and their byte lengths including stride padding. These nonzero counts describe the handoff to the platform, not GPU transfers. |
| `nodes` | number of accessible nodes handed over, including zero when clearing the tree |
| `accessibility`, `text-input`, `native-views` | present when the frame changed the accessibility tree, the platform's text editor or the native views |
| `empty` | the frame gave the platform nothing to do: it was redundant |
| `present` | time from handing the frame over to the platform reporting it presented; absent where the platform does not report it |

The reasons are:

| Reason | Requested by |
| --- | --- |
| `open` | the first frame |
| `resize`, `scale` | a new window size or full-screen state; a new display scale |
| `visibility` | a window shown again, painting the frame it skipped while hidden |
| `focus` | the window gaining or losing the activation or the keyboard |
| `pointer`, `key`, `text`, `scroll`, `drop` | input: mouse, pen and finger; keys and shortcuts; text input and input methods; wheel, touchpad and pinch; files dragged from the system |
| `menu`, `accessibility` | a menu command; a request from assistive technology |
| `animation` | a transition in flight, asking for the next frame |
| `timer` | a frame the page asked for later, such as a caret's next blink |
| `invalidate` | the application from outside a paint: `Invalidator.Invalidate` or `Post`, an embedded web view, `Driver.Paint` |
| `settings` | a change of the desktop's fonts or motion preference |
| `system` | a redraw the platform asked for with no cause recorded in Viva, such as an exposed window |

A wake of a window nobody can see runs `OnWake` but skips the paint; it writes a
`skip hidden` line with the reasons it was woken for, so a background producer
that keeps waking a hidden window shows up too.

The trace is not part of the diagnostic stream: frames are not failures, a busy
window paints a hundred a second, and they would push the events a capture ring
exists for out of it. Its cost when off is a nil check per traced call site; the
frame requests carry their reason as a bit set, which costs nothing measurable,
and a steady frame allocates nothing with the trace off or on.

## What this is not

- Not a log file writer: rotation, retention and permissions belong to the
  application's `slog` handler.
- Not a collector or uploader: no endpoint, no consent, no identifier, no
  batching. Sending diagnostics somewhere is an application decision, made
  visible in its handler.
- Not a tracing system: no spans, no correlation IDs. A handler that wants them
  can add attributes of its own. The frame trace above is a developer switch,
  not a stream.
- Not backpressure-aware: a handler that blocks blocks the reporter.
