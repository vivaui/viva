package media

// appendStreamRegions clips surface-space update rectangles to the part of
// the picture actually present. With no mask the whole picture is updated.
// A nonempty mask outside the picture must never turn into a full update.
func appendStreamRegions(dst []Rect, picture Rect, mask []Rect) []Rect {
	if picture.Width <= 0 || picture.Height <= 0 {
		return dst
	}
	if len(mask) == 0 {
		return append(dst, picture)
	}
	for _, r := range mask {
		if r.Width <= 0 || r.Height <= 0 {
			continue
		}
		x, y := max(picture.X, r.X), max(picture.Y, r.Y)
		right, bottom := min(picture.X+picture.Width, r.X+r.Width), min(picture.Y+picture.Height, r.Y+r.Height)
		if right > x && bottom > y {
			dst = append(dst, Rect{X: x, Y: y, Width: right - x, Height: bottom - y})
		}
	}
	return dst
}
