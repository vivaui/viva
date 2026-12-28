//go:build darwin || windows || linux

package headless

import (
	"strings"
	"time"
	"unicode/utf8"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
)

const (
	// rippleLife is how long the ring of a pointer press takes to grow and fade.
	rippleLife = 450 * time.Millisecond
	// keysLife is how long the chip of typed keys stays, and keysFade the end of
	// it over which it fades.
	keysLife = 1200 * time.Millisecond
	keysFade = 300 * time.Millisecond

	inputLayer uint16 = 1<<16 - 1
)

// A script can send arbitrarily many events without advancing its clock.
// Consecutive identical ripples share storage, but each still blends once.
type inputMark struct {
	at      time.Duration
	x, y    float32
	presses int
}

func (session *Session) expireInput(now time.Duration) {
	// Animation time is monotonic, so only a prefix can have expired.
	for len(session.marks) > 0 && now-session.marks[0].at >= rippleLife {
		session.marks = session.marks[1:]
	}
	if now-session.keysAt >= keysLife {
		session.keysText = ""
	}
}

func (session *Session) markPointer(x, y float32) {
	now := session.driver.Now()
	session.expireInput(now)
	if n := len(session.marks); n != 0 {
		last := &session.marks[n-1]
		if last.at == now && last.x == x && last.y == y {
			last.presses++
			return
		}
	}
	session.marks = append(session.marks, inputMark{at: now, x: x, y: y, presses: 1})
}

func (session *Session) markKeys(text string) {
	if text != "" {
		// The overlay displays only the most recent non-empty key label.
		session.keysAt = session.driver.Now()
		session.expireInput(session.keysAt)
		session.keysText = text
	}
}

// drawInput adds the overlay of the inputs still on screen at the snapshot's
// time to the primitives and labels the renderer draws, above everything the
// application painted. The overlay is drawn by the same renderer as the window,
// so it carries the platform's own text.
func (session *Session) drawInput(snapshot app.Snapshot) app.Snapshot {
	session.expireInput(snapshot.Now)
	for index := range session.marks {
		mark := &session.marks[index]
		age := snapshot.Now - mark.at
		if age < 0 {
			continue
		}
		progress := float32(age) / float32(rippleLife)
		radius := 8 + 16*progress
		for range mark.presses {
			snapshot.Primitives = append(snapshot.Primitives,
				app.Primitive{
					Bounds: gfx.Rect{X: mark.x - radius, Y: mark.y - radius, Width: 2 * radius, Height: 2 * radius},
					Color:  gfx.Color{Red: 0.20, Green: 0.52, Blue: 1, Alpha: 0.45 * (1 - progress)},
					Radius: radius, Layer: inputLayer,
				},
				app.Primitive{
					Bounds: gfx.Rect{X: mark.x - 3, Y: mark.y - 3, Width: 6, Height: 6},
					Color:  gfx.Color{Red: 0.20, Green: 0.52, Blue: 1, Alpha: 0.9 * (1 - progress)},
					Radius: 3, Layer: inputLayer,
				})
		}
	}
	if session.keysText == "" || snapshot.Now < session.keysAt {
		return snapshot
	}
	fade := float32(1)
	if left := keysLife - (snapshot.Now - session.keysAt); left < keysFade {
		fade = float32(left) / float32(keysFade)
	}
	const size, height, margin, pad = 15, 32, 24, 14
	width := session.canvas.TextWidthWeight(session.keysText, size, gfx.WeightMedium)
	box := gfx.Rect{Width: width + 2*pad, Height: height}
	box.X = (float32(snapshot.Width) - box.Width) / 2
	box.Y = float32(snapshot.Height) - margin - height
	snapshot.Primitives = append(snapshot.Primitives, app.Primitive{
		Bounds: box, Color: gfx.Color{Red: 0.07, Green: 0.08, Blue: 0.10, Alpha: 0.9 * fade}, Radius: 8, Layer: inputLayer,
	})
	snapshot.Labels = append(snapshot.Labels, app.Label{
		Value: session.keysText, Bounds: gfx.Rect{X: box.X + pad, Y: box.Y + (height-size-4)/2, Width: width, Height: size + 4},
		FontSize: size, Weight: gfx.WeightMedium, Color: gfx.Color{Red: 1, Green: 1, Blue: 1, Alpha: fade}, Layer: inputLayer,
		// The chip's background was just painted; put the words over it.
		ShapesBefore: uint32(len(snapshot.Primitives)),
	})
	return snapshot
}

// keysLabel is how a chord written for Keys reads on the chip: each part
// capitalised, "Cmd+Shift+P", while a lone key stays as it was typed.
func keysLabel(spec string) string {
	if spec == "+" || strings.HasSuffix(spec, "++") || !strings.Contains(spec, "+") {
		if first, size := utf8.DecodeRuneInString(spec); size < len(spec) {
			return strings.ToUpper(string(first)) + spec[size:]
		}
		return spec
	}
	parts := strings.Split(spec, "+")
	for index, part := range parts {
		first, size := utf8.DecodeRuneInString(part)
		parts[index] = strings.ToUpper(string(first)) + part[size:]
	}
	return strings.Join(parts, "+")
}
