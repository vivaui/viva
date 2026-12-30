package platform

import (
	"slices"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/render"
	"github.com/vivaui/viva/internal/scene"
)

// NativeCuts returns the parts of a native view that are not the view's, in logical window pixels:
// where Viva draws over it on a higher layer (rectangles and labels, not shadows, which have no
// edge to cut at). Adapters whose native view lies above Viva's drawing cut these out of it, so
// what Viva draws shows and takes the pointer. Touching parts are joined, so a menu is one cut and
// not a hundred. The result is appended to into.
func NativeCuts(view NativeView, rectangles []render.Rectangle, labels []TextLabel, into []gfx.Rect) []gfx.Rect {
	return NativeCutsWithMasks(view, rectangles, labels, into, nil)
}

// NativeCutsWithMasks also records the shape of each new cut for adapters that
// can mask a page to a curve. A card can extend past the page: its corners are
// those of the whole card, not those of the part the page intersects. A non-nil
// masks slice is replaced, one shape per new rectangle.
func NativeCutsWithMasks(view NativeView, rectangles []render.Rectangle, labels []TextLabel, into []gfx.Rect, masks *[]gfx.Clip) []gfx.Rect {
	start := len(into)
	if masks != nil {
		*masks = (*masks)[:0]
	}
	add := func(b gfx.Rect, mask gfx.Clip) {
		b = intersectRect(b, view.Bounds)
		if b.Width <= 0 || b.Height <= 0 {
			return
		}
		if mask.Radius == 0 {
			mask.Bounds = b
		}
		into = joinRect(into, start, b, masks, mask)
	}
	for i := range rectangles {
		r := &rectangles[i]
		if r.Layer <= view.Layer || r.Kind == scene.KindShadow || r.Color.Alpha <= 0 {
			continue
		}
		b := gfx.Rect(r.Bounds)
		var mask gfx.Clip
		if masks != nil && r.Radius > 0 {
			mask = gfx.Clip{Bounds: b, Radius: min(r.Radius, b.Width/2, b.Height/2)}
		}
		if r.Clipped {
			b = intersectRect(b, gfx.Rect(r.Clip))
			if mask.Radius > 0 && intersectRect(b, view.Bounds) != intersectRect(mask.Bounds, view.Bounds) {
				mask = gfx.Clip{} // the scissor cuts through the visible part of the card
			}
		}
		add(b, mask)
	}
	for i := range labels {
		l := &labels[i]
		if l.Layer <= view.Layer {
			continue
		}
		b := gfx.Rect{X: l.X, Y: l.Y, Width: l.Width, Height: l.Height}
		if l.Clipped {
			b = intersectRect(b, l.Clip)
		}
		add(b, gfx.Clip{})
	}
	return into
}

// NativeCovers appends the parts of the view where Viva handles the pointer without drawing
// anything (view.Covers, cut to the view). An adapter whose native view lies above Viva's drawing
// gives the pointer to Viva in these as well as in the cuts, but keeps the picture of the view.
// Touching parts are joined.
func NativeCovers(view NativeView, into []gfx.Rect) []gfx.Rect {
	start := len(into)
	for _, cover := range view.Covers {
		if b := intersectRect(cover, view.Bounds); b.Width > 0 && b.Height > 0 {
			into = joinRect(into, start, b, nil, gfx.Clip{})
		}
	}
	return into
}

func intersectRect(a, b gfx.Rect) gfx.Rect {
	left, top := max(a.X, b.X), max(a.Y, b.Y)
	right, bottom := min(a.X+a.Width, b.X+b.Width), min(a.Y+a.Height, b.Y+b.Height)
	if right <= left || bottom <= top {
		return gfx.Rect{}
	}
	return gfx.Rect{X: left, Y: top, Width: right - left, Height: bottom - top}
}

// joinRect adds b to the rectangles from start on, joining it with any it touches.
func joinRect(list []gfx.Rect, start int, b gfx.Rect, masks *[]gfx.Clip, mask gfx.Clip) []gfx.Rect {
	for merged := true; merged; {
		merged = false
		for i := start; i < len(list); i++ {
			o := list[i]
			if o.X <= b.X+b.Width && b.X <= o.X+o.Width && o.Y <= b.Y+b.Height && b.Y <= o.Y+o.Height {
				left, top := min(o.X, b.X), min(o.Y, b.Y)
				b = gfx.Rect{X: left, Y: top, Width: max(o.Right(), b.Right()) - left, Height: max(o.Bottom(), b.Bottom()) - top}
				if masks != nil {
					j := i - start
					other := (*masks)[j]
					switch {
					case roundCutContains(other, mask):
						mask = other
					case !roundCutContains(mask, other):
						mask = gfx.Clip{Bounds: b}
					}
					*masks = slices.Delete(*masks, j, j+1)
				}
				list = slices.Delete(list, i, i+1)
				merged = true
				break
			}
		}
	}
	if masks != nil {
		*masks = append(*masks, mask)
	}
	return append(list, b)
}

// A joined cut keeps a rounded outline only while all other paint fits inside
// it. Inset fills of a rounded border share the outer corner's centre.
func roundCutContains(outer, inner gfx.Clip) bool {
	if outer.Radius == 0 {
		return false
	}
	x := min(inner.Bounds.X-outer.Bounds.X, outer.Bounds.Right()-inner.Bounds.Right())
	y := min(inner.Bounds.Y-outer.Bounds.Y, outer.Bounds.Bottom()-inner.Bounds.Bottom())
	if x < 0 || y < 0 {
		return false
	}
	// Shrink both by the inner radius and test the most exposed corner.
	r := max(outer.Radius-inner.Radius, 0)
	dx, dy := max(r-x, 0), max(r-y, 0)
	return dx*dx+dy*dy <= r*r
}

// WebBridgeScript is what every page is given before its own scripts run: window.viva, with
// postMessage(text) to the application and onmessage for what the application posts. The engine's
// message channel is window.webkit.messageHandlers.viva (WebKit) or window.chrome.webview
// (WebView2), which the adapter wires to WebViewConfig.OnMessage.
const WebBridgeScript = `(function () {
  if (window.viva) return;
  var send = function (text) {
    if (window.webkit && window.webkit.messageHandlers && window.webkit.messageHandlers.viva) {
      window.webkit.messageHandlers.viva.postMessage(String(text));
    } else if (window.chrome && window.chrome.webview) {
      window.chrome.webview.postMessage(String(text));
    }
  };
  var viva = { onmessage: null, postMessage: send,
    deliver: function (text) { if (typeof viva.onmessage === 'function') viva.onmessage({ data: text }); } };
  if (window.chrome && window.chrome.webview) {
    window.chrome.webview.addEventListener('message', function (event) { viva.deliver(event.data); });
  }
  Object.defineProperty(window, 'viva', { value: viva });
})();`

// WebBridgeMainFrameOnlyScript is WebBridgeScript for the main frame alone: a subframe returns
// before window.viva is defined, so the document the application loaded is the one with the
// bridge. An engine that can restrict injection to a frame (WebKit's forMainFrameOnly,
// WebKitGTK's top frame) is told that as well; this check is what WebView2, which injects into
// every frame, has instead. It does not restrict the engine's own message channel, only the
// script, so an application that needs to know which frame posted a message still has to account
// for a subframe addressing that channel itself.
const WebBridgeMainFrameOnlyScript = `(function () {
  if (window.top !== window) return;
` + WebBridgeScript + `
})();`
