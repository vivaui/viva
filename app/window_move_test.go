package app

import (
	"errors"
	"testing"

	"github.com/vivaui/viva/internal/platform"
)

type moveTestControl struct {
	WindowControl
	moved int
	edges []platform.WindowEdge
	err   error
}

func (c *moveTestControl) BeginMove() error {
	c.moved++
	return c.err
}

func (c *moveTestControl) BeginResize(edge platform.WindowEdge) error {
	c.edges = append(c.edges, edge)
	return c.err
}

func TestBeginMoveAndResizeReachTheHost(t *testing.T) {
	control := &moveTestControl{}
	window := &Window{control: control}
	if err := window.BeginMove(); err != nil {
		t.Fatal(err)
	}
	if err := window.BeginResize(EdgeBottomLeft); err != nil {
		t.Fatal(err)
	}
	if control.moved != 1 || len(control.edges) != 1 || control.edges[0] != platform.EdgeBottomLeft {
		t.Fatalf("host received move=%d edges=%v", control.moved, control.edges)
	}
	if err := window.BeginResize(EdgeNone); err == nil {
		t.Fatal("EdgeNone was accepted as a resize edge")
	}
}

func TestBeginMoveRejectsUnsupportedClosedAndInvalid(t *testing.T) {
	unsupported := &Window{control: struct{ WindowControl }{}}
	if err := unsupported.BeginMove(); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("unsupported BeginMove = %v", err)
	}
	refused := &Window{control: &moveTestControl{err: platform.ErrWindowMoveUnsupported}}
	if err := refused.BeginMove(); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("refused BeginMove = %v", err)
	}
	closed := &Window{control: &moveTestControl{}}
	closed.closed.Store(true)
	if err := closed.BeginMove(); err == nil {
		t.Fatal("closed window accepted a move")
	}
	var content *ContentWindow
	if err := content.BeginMove(); err == nil {
		t.Fatal("closed content window accepted a move")
	}
}
