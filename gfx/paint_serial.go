package gfx

// PaintSerial names the paint the canvas holds. What a paint was made into is
// kept with its serial, to ask PreviousShapes about later.
func (canvas *Canvas) PaintSerial() uint32 { return canvas.previous.epoch }

// PreviousShapes returns the rectangles, triangles and shadows of the paint
// before this one, when that is the paint named serial and the canvas keeps it
// (KeepPrevious). They are the canvas's own: read them, and keep nothing.
func (canvas *Canvas) PreviousShapes(serial uint32) (rectangles []Rectangle, triangles []Triangle, shadows []Shadow, ok bool) {
	if !canvas.previous.keep || serial+1 != canvas.previous.epoch {
		return nil, nil, nil, false
	}
	old := &canvas.previous.lists
	return old.rectangles, old.triangles, old.shadows, true
}
