package windows

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/platform"
)

// gridPiece is one run of a fixed-pitch label: its text, how it is drawn, and where it
// stands, in device pixels from the label's left edge.
type gridPiece struct {
	text       string
	run        gfx.TextRun
	weight     float32
	color      d2dColor
	left, span float32
	index      int     // the run's place in the label's runs, -1 for a label without runs
	font       uintptr // the GDI font that draws the piece, set by useGDI; 0 for DirectWrite
}

// gridPieces splits a fixed-pitch label into its runs. A label without runs is one piece
// of the label's own color and weight. skip is the whole device columns of the line left of
// the texture the pieces are drawn into: each piece stands that much further left, so the
// glyphs keep the columns they have when the whole line is drawn.
func (rasterizer *directRasterizer) gridPieces(label platform.TextLabel, pitch float32, skip int) []gridPiece {
	rasterizer.pieces = rasterizer.pieces[:0]
	if len(label.Runs) == 0 {
		rasterizer.pieces = append(rasterizer.pieces, gridPiece{
			text: label.Value, weight: label.Weight, index: -1, left: -float32(skip),
			color: d2dColor{R: float32(label.Color.Red), G: float32(label.Color.Green), B: float32(label.Color.Blue), A: float32(label.Color.Alpha)},
		})
		return rasterizer.pieces
	}
	offset := 0
	for index, run := range label.Runs {
		end := offset + int(run.Bytes)
		if run.Bytes < 0 || end > len(label.Value) {
			break
		}
		text := label.Value[offset:end]
		offset = end
		if text == "" {
			continue
		}
		rasterizer.pieces = append(rasterizer.pieces, gridPiece{
			text: text, run: run, weight: run.Weight,
			color: d2dColor{R: run.Color.Red, G: run.Color.Green, B: run.Color.Blue, A: run.Color.Alpha},
			left:  float32(run.Column)*pitch - float32(skip), span: float32(run.Cells) * pitch, index: index,
		})
	}
	return rasterizer.pieces
}

// colorSpan is the columns of a ClearType label texture, left to right, that are text of
// one color. Its coverage is the same for every color, so the renderer draws the one
// texture once per span, with the span's color, scissored to its columns.
type colorSpan struct {
	left, right int // device pixels from the texture's left edge
	color       d2dColor
}

// gridLCD draws a fixed-pitch label into pixels as ClearType coverage per channel, as the
// text of an ordinary label is (see rasterize), and records the color of each span of
// columns in rasterizer.spans. Each run is drawn by GDI or by Direct2D (see useGDI), and
// the coverage of its columns is read from the drawing made for it. Direct2D thins light text
// and thickens dark text, and GDI does too, so a run is drawn white on black or black on white
// by the brightness of its color. A line takes one drawing per renderer and brightness it
// holds, and each run is drawn once: unlike an ordinary label's single color a line has many,
// and drawing a saturated color twice for the brightness of each channel would double the
// cost of the terminal for a difference nobody sees. Runs stand on cells of the grid, so the
// columns of one run never hold the glyphs of another except for the last pixel the
// ClearType filter spills over. skip is as for grid: the columns a run owns are planned along
// the whole line, as its neighbours' ink reaches, and then moved onto the texture.
func (rasterizer *directRasterizer) gridLCD(pixels []byte, label platform.TextLabel, scale float32, width, height, skip int) error {
	family := monoFamily(label.MonoFace)
	fallback := rasterizer.fontFallback(label.MonoFace)
	size := label.FontSize * scale
	pitch := label.CellWidth * scale
	baseline := float32(platform.TextBaseline(label, height, scale))
	pieces := rasterizer.gridPieces(label, pitch, skip)
	columns := rasterizer.ownedColumns(label, pieces, family, fallback, size, pitch, skip+width)
	platform.ShiftGridSpans(columns, skip, width)
	if err := rasterizer.useGDI(pieces, family, size, width, height); err != nil {
		return err
	}
	for _, viaGDI := range [2]bool{false, true} {
		for _, drawLight := range [2]bool{true, false} {
			if !passDraws(pieces, drawLight, viaGDI) {
				continue
			}
			var scratch *textBitmap
			var err error
			if viaGDI {
				scratch, err = rasterizer.gdi.draw(pieces, drawLight, pitch, int(baseline), width, height)
			} else {
				scratch, err = rasterizer.drawDirect(pieces, columns, drawLight, family, fallback, size, pitch, baseline, width, height)
			}
			if err != nil {
				return err
			}
			// Neighbouring cells share the pixel their edge falls in, and each has drawn its own
			// part of it. Columns of cells drawn in this pass are read once, whichever cells
			// share them; what the other passes left in a shared column is joined with them.
			var left, right int
			for _, piece := range pieces {
				if !inPass(piece, drawLight, viaGDI) {
					continue
				}
				pieceLeft, pieceRight := columnsOf(piece, columns, width, len(pieces) == 1)
				if pieceLeft == pieceRight {
					continue
				}
				if right > left && pieceLeft <= right {
					right = max(right, pieceRight)
					continue
				}
				if right > left {
					coverageOfColumns(pixels, scratch, width, height, left, right, drawLight)
				}
				left, right = pieceLeft, pieceRight
			}
			if right > left {
				coverageOfColumns(pixels, scratch, width, height, left, right, drawLight)
			}
		}
	}
	for index := 0; index+3 < len(pixels); index += 4 {
		pixels[index+3] = luminance(pixels[index+2], pixels[index+1], pixels[index])
	}
	for _, piece := range pieces {
		left, right := columnsOf(piece, columns, width, len(pieces) == 1)
		if left == right {
			continue
		}
		if n := len(rasterizer.spans); n > 0 && rasterizer.spans[n-1].color == piece.color && rasterizer.spans[n-1].right >= left {
			rasterizer.spans[n-1].right = max(rasterizer.spans[n-1].right, right)
			continue
		}
		rasterizer.spans = append(rasterizer.spans, colorSpan{left: left, right: right, color: piece.color})
	}
	return nil
}

// inPass reports whether a piece is drawn by the pass of a brightness and a renderer.
func inPass(piece gridPiece, light, viaGDI bool) bool {
	return isLight(piece.color) == light && (piece.font != 0) == viaGDI
}

// passDraws reports whether any piece is drawn by the pass of a brightness and a renderer.
func passDraws(pieces []gridPiece, light, viaGDI bool) bool {
	for _, piece := range pieces {
		if inPass(piece, light, viaGDI) {
			return true
		}
	}
	return false
}

// drawDirect draws the pieces of the pass of a brightness that Direct2D draws, white on black
// for light and black on white for dark, and returns the bitmap they are on.
func (rasterizer *directRasterizer) drawDirect(pieces []gridPiece, columns []platform.GridSpan, light bool, family string, fallback uintptr, size, pitch, baseline float32, width, height int) (*textBitmap, error) {
	background, foreground := d2dColor{A: 1}, d2dColor{R: 1, G: 1, B: 1, A: 1}
	if !light {
		background, foreground = foreground, background
	}
	scratch, err := rasterizer.opaque.bind(width, height)
	if err != nil {
		return nil, err
	}
	fill(scratch, width, height, background)
	rasterizer.opaque.begin(foreground, d2dAntialiasDefault)
	var drawErr error
	for _, piece := range pieces {
		if !inPass(piece, light, false) {
			continue
		}
		// A piece draws inside the columns it owns and nowhere else: what a glyph's ink
		// leaves in the columns of the run beside it would be read as that run's.
		var clip pieceClip
		if piece.index >= 0 && piece.index < len(columns) {
			if columns[piece.index].To <= columns[piece.index].From {
				continue
			}
			clip = pieceClip{columns: columns[piece.index], height: height}
		}
		if err := rasterizer.drawRun(rasterizer.opaque, family, fallback, size, piece.weight, piece.run, piece.text, piece.left, piece.span, pitch, baseline, clip); err != nil && drawErr == nil {
			drawErr = err
		}
	}
	if err := rasterizer.opaque.end(); err != nil && drawErr == nil {
		drawErr = err
	}
	return scratch, drawErr
}

// columnsOf is the device columns of a label texture width pixels wide that a piece owns:
// those of its cells, which no other piece owns, or all of them for the one piece of a label
// without runs. A run that holds no cell owns none, so it cannot take the coverage of its
// neighbours.
func columnsOf(piece gridPiece, columns []platform.GridSpan, width int, only bool) (left, right int) {
	if only && piece.span <= 0 {
		return 0, width
	}
	if piece.index >= 0 && piece.index < len(columns) {
		return columns[piece.index].From, columns[piece.index].To
	}
	return platform.GridColumns(float64(piece.left), float64(piece.span), width)
}

// isLight reports whether text of a color is drawn white on black: its luminance is above
// half.
func isLight(color d2dColor) bool {
	return 0.299*color.R+0.587*color.G+0.114*color.B > 0.5
}

// coverageOfColumns takes the coverage of all channels within the columns left to right
// from a drawing of white text on black (drawnLight) or black text on white, and joins it with
// the coverage already there: a column that two neighbouring cells of different brightness
// share has part of each cell's glyph, drawn in separate passes, and replacing one with the
// other would leave a gap between them.
func coverageOfColumns(pixels []byte, bitmap *textBitmap, width, height, left, right int, drawnLight bool) {
	coverageOfColumnsIn(pixels, bitmap, 0, 0, width, height, left, right, drawnLight, true)
}

func coverageOfColumnsIn(pixels []byte, bitmap *textBitmap, offX, offY, width, height, left, right int, drawnLight, blend bool) {
	var flip byte
	if !drawnLight {
		flip = 255
	}
	stride := bitmap.Width * 4
	outStride := width * 4
	l4, r4 := left*4, right*4
	if !blend {
		for row := 0; row < height; row++ {
			source := bitmap.Pixels[(offY+row)*stride+offX*4:]
			out := pixels[row*outStride : (row+1)*outStride]
			if flip == 0 {
				copy(out[l4:r4], source[l4:r4])
				continue
			}
			for index := l4; index < r4; index += 4 {
				out[index] = source[index] ^ flip
				out[index+1] = source[index+1] ^ flip
				out[index+2] = source[index+2] ^ flip
			}
		}
		return
	}
	for row := 0; row < height; row++ {
		source := bitmap.Pixels[(offY+row)*stride+offX*4:]
		out := pixels[row*outStride : (row+1)*outStride]
		for index := l4; index < r4; index += 4 {
			d0, h0 := int(source[index]^flip), int(out[index])
			d1, h1 := int(source[index+1]^flip), int(out[index+1])
			d2, h2 := int(source[index+2]^flip), int(out[index+2])
			out[index] = byte(h0 + d0 - h0*d0/255)
			out[index+1] = byte(h1 + d1 - h1*d1/255)
			out[index+2] = byte(h2 + d2 - h2*d2/255)
		}
	}
}

// extractSinglePassCoverageIn copies a full single-pass ClearType grid rectangle
// from bitmap into pixels and computes each pixel's luminance alpha in one loop.
func extractSinglePassCoverageIn(pixels []byte, bitmap *textBitmap, offX, offY, width, height int, drawnLight bool) {
	var flip byte
	if !drawnLight {
		flip = 255
	}
	stride := bitmap.Width * 4
	outStride := width * 4
	for row := 0; row < height; row++ {
		source := bitmap.Pixels[(offY+row)*stride+offX*4:]
		out := pixels[row*outStride : (row+1)*outStride]
		for index := 0; index+3 < outStride; index += 4 {
			b := source[index] ^ flip
			g := source[index+1] ^ flip
			r := source[index+2] ^ flip
			out[index] = b
			out[index+1] = g
			out[index+2] = r
			out[index+3] = luminance(r, g, b)
		}
	}
}
