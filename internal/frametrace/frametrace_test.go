package frametrace

import (
	"bytes"
	"strings"
	"testing"
)

func TestPresentationTimingFollowsNonemptyInputFrames(t *testing.T) {
	var out bytes.Buffer
	w := NewWindow(&out)
	w.AwaitPresent()
	frame := Frame{Changed: 1, Labels: -1}
	for _, tc := range []struct {
		name                                  string
		reason                                Reason
		empty, skip, flush, latency, interval bool
	}{
		{name: "missing callback", reason: Text, flush: true},
		{name: "hidden", reason: Text, skip: true},
		{name: "unrelated", reason: Timer},
		{name: "empty input", reason: Text, empty: true},
		{name: "scroll", reason: Scroll, latency: true, interval: true},
		{name: "timer", reason: Timer, interval: true},
	} {
		out.Reset()
		w.Event(Text, "")
		if tc.reason == Scroll {
			w.Event(Scroll, "")
		}
		w.Note(tc.reason)
		if tc.skip {
			w.Skipped(0)
		} else if tc.empty {
			w.Frame(0, Frame{Labels: -1})
		} else {
			w.Frame(0, frame)
		}
		if tc.flush {
			w.Event(Focus, "")
		}
		w.Presented()
		w.Presented()
		if strings.Contains(out.String(), " input-to-present=") != tc.latency || strings.Contains(out.String(), " present-interval=") != tc.interval || strings.Count(out.String(), " present=") > 1 {
			t.Errorf("%s: %s", tc.name, out.String())
		}
	}
}
