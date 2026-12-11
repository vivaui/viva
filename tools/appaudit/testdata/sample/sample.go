package sample

import (
	"os"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func poll() {
	ticker := time.NewTicker(time.Second) // want ticker
	defer ticker.Stop()
	_ = time.Tick(time.Second) // want ticker
}

func allowed() {
	//appaudit:allow the protocol needs a keepalive while connected
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	_ = time.NewTicker(time.Minute) //appaudit:allow measured once a minute while a transfer runs
}

func bare() {
	_ = time.NewTicker(time.Second) //appaudit:allow
}

func paint(canvas *gfx.Canvas, size gfx.Size) {
	_, _ = os.Stat("/tmp")                       // want paint-io
	canvas.RequestFrameIn(16 * time.Millisecond) // want frame-loop
	if size.Width > 0 {
		canvas.RequestFrameIn(time.Millisecond)
	}
	canvas.RequestFrameIn(time.Second)
}

func declare() {
	ui.Text("x")            // declares the page: this function runs every frame
	_, _ = os.ReadFile("x") // want paint-io
	go func() {
		_, _ = os.ReadFile("x")
	}()
}

func worker() {
	_, _ = os.ReadFile("x")
}

func edge(canvas *gfx.Canvas, direction int) {
	if direction == 0 {
		return
	}
	canvas.RequestFrameIn(16 * time.Millisecond)
}
