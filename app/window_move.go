package app

import (
	"errors"
	"fmt"

	"github.com/vivaui/viva/internal/platform"
)

// WindowEdge names the edge a window resizes from. The eight edges run
// clockwise from the top left, the order X11 numbers _NET_WM_MOVERESIZE.
type WindowEdge = platform.WindowEdge

const (
	EdgeNone        = platform.EdgeNone
	EdgeTopLeft     = platform.EdgeTopLeft
	EdgeTop         = platform.EdgeTop
	EdgeTopRight    = platform.EdgeTopRight
	EdgeRight       = platform.EdgeRight
	EdgeBottomRight = platform.EdgeBottomRight
	EdgeBottom      = platform.EdgeBottom
	EdgeBottomLeft  = platform.EdgeBottomLeft
	EdgeLeft        = platform.EdgeLeft
)

type moveControl interface {
	BeginMove() error
	BeginResize(platform.WindowEdge) error
}

// BeginMove hands the window to the platform to move interactively with the
// pointer until its button is released, as dragging the title bar would. Call
// it while the button that started the drag is down, for example when a page
// of the window that draws its own title bar asks for the move. The request is
// asynchronous and returns nil once the platform accepted it. A window that
// has no title bar to drag the window by can still start a move this way.
//
// Unsupported hosts return an error wrapping ErrUnsupported.
func (window *Window) BeginMove() error {
	return window.beginWindowMove(platform.EdgeNone)
}

// BeginResize hands the window to the platform to resize interactively from
// edge with the pointer until its button is released, as dragging the frame
// would. edge must be one of EdgeTopLeft through EdgeLeft. Call it while the
// button that started the drag is down. The request is asynchronous and
// returns nil once the platform accepted it.
//
// Unsupported hosts return an error wrapping ErrUnsupported.
func (window *Window) BeginResize(edge WindowEdge) error {
	if edge < platform.EdgeTopLeft || edge > platform.EdgeLeft {
		return fmt.Errorf("app: invalid window edge %d", edge)
	}
	return window.beginWindowMove(edge)
}

func (window *Window) beginWindowMove(edge platform.WindowEdge) error {
	if window == nil || window.closed.Load() {
		return fmt.Errorf("app: window is closed")
	}
	control, ok := window.control.(moveControl)
	if !ok {
		return fmt.Errorf("%w: moving windows", ErrUnsupported)
	}
	var err error
	if edge == platform.EdgeNone {
		err = control.BeginMove()
	} else {
		err = control.BeginResize(edge)
	}
	if errors.Is(err, platform.ErrWindowMoveUnsupported) {
		return fmt.Errorf("%w: moving windows", ErrUnsupported)
	}
	return err
}
