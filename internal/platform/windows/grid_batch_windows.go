package windows

import (
	"fmt"
	"math"

	"github.com/vivaui/viva/internal/platform"
)

// gridBatchItem is one ClearType fixed-pitch terminal row queued to be drawn
// into the frame's shared Direct2D batch bitmap instead of opening its own
// BeginDraw/EndDraw session.
type gridBatchItem struct {
	label          *labelTexture
	family         string
	fallback       uintptr
	size           float32
	pitch          float32
	baseline       float32
	scale          float32
	skip           int
	width, height  int
	pieces         []gridPiece
	columns        []platform.GridSpan
	hasLight       bool
	hasDark        bool
	lightX, lightY int
	darkX, darkY   int
}

type gridBatch struct {
	items []gridBatchItem
	pack  batchPack
}

func (batch *gridBatch) reset() {
	batch.items = batch.items[:0]
	batch.pack = batchPack{}
}

// add prepares a Direct2D-only ClearType grid label and reserves its slot(s) in
// the shared shelf-packed bitmap. Labels that use GDI for any piece are left to
// the per-label path so their pixels remain identical.
func (batch *gridBatch) add(renderer *renderer, label *labelTexture, scale float32, viewport int) (added, full bool, err error) {
	skip, width, ok := label.window(scale, viewport)
	if !ok {
		return false, false, nil
	}
	height := int(math.Ceil(float64(label.label.Height * scale)))
	if !platform.LabelTextureFits(width, height) {
		return false, false, nil
	}
	size := label.label.FontSize * scale
	if size <= 0 || math.IsNaN(float64(size)) || math.IsInf(float64(size), 0) {
		return false, false, fmt.Errorf("windows: invalid label font size")
	}
	rasterizer, err := renderer.directRasterizer()
	if err != nil {
		return false, false, err
	}
	family := monoFamily(label.label.MonoFace)
	fallback := rasterizer.fontFallback(label.label.MonoFace)
	pitch := label.label.CellWidth * scale
	baseline := float32(platform.TextBaseline(label.label, height, scale))
	pieces := rasterizer.gridPieces(label.label, pitch, skip)
	columns := rasterizer.ownedColumns(label.label, pieces, family, fallback, size, pitch, skip+width)
	platform.ShiftGridSpans(columns, skip, width)
	if err := rasterizer.useGDI(pieces, family, size, width, height); err != nil {
		return false, false, err
	}
	if passDraws(pieces, true, true) || passDraws(pieces, false, true) {
		return false, false, nil
	}
	hasLight := passDraws(pieces, true, false)
	hasDark := passDraws(pieces, false, false)
	if !hasLight && !hasDark {
		return false, false, nil
	}
	// Reserve slots without mutating pack until both fit.
	trial := batch.pack
	var lightX, lightY, darkX, darkY int
	if hasLight {
		if trial.full(width, height) {
			return false, true, nil
		}
		lightX, lightY = trial.place(width, height)
	}
	if hasDark {
		if trial.full(width, height) {
			return false, true, nil
		}
		darkX, darkY = trial.place(width, height)
	}
	batch.pack = trial
	piecesCopy := make([]gridPiece, len(pieces))
	copy(piecesCopy, pieces)
	colsCopy := make([]platform.GridSpan, len(columns))
	copy(colsCopy, columns)
	batch.items = append(batch.items, gridBatchItem{
		label: label, family: family, fallback: fallback,
		size: size, pitch: pitch, baseline: baseline, scale: scale,
		skip: skip, width: width, height: height,
		pieces: piecesCopy, columns: colsCopy,
		hasLight: hasLight, hasDark: hasDark,
		lightX: lightX, lightY: lightY, darkX: darkX, darkY: darkY,
	})
	return true, false, nil
}

// flush draws every queued grid row in a single Direct2D BeginDraw/EndDraw
// session and then extracts and uploads each row's ClearType coverage texture.
func (batch *gridBatch) flush(renderer *renderer) error {
	if len(batch.items) == 0 {
		return nil
	}
	rasterizer, err := renderer.directRasterizer()
	if err != nil {
		return err
	}
	target, err := rasterizer.batchTarget(false)
	if err != nil {
		return err
	}
	scratch, err := target.bind(batch.pack.width, batch.pack.height)
	if err != nil {
		return err
	}
	renderer.labelBatches++
	black := d2dColor{A: 1}
	white := d2dColor{R: 1, G: 1, B: 1, A: 1}
	for index := range batch.items {
		item := &batch.items[index]
		if item.hasLight {
			fillIn(scratch, item.lightX, item.lightY, item.width, item.height, black)
		}
		if item.hasDark {
			fillIn(scratch, item.darkX, item.darkY, item.width, item.height, white)
		}
	}
	target.begin(white, d2dAntialiasDefault)
	var drawErr error
	for _, drawLight := range [2]bool{true, false} {
		if drawLight {
			target.setColor(white)
		} else {
			target.setColor(black)
		}
		for index := range batch.items {
			item := &batch.items[index]
			if drawLight && !item.hasLight || !drawLight && !item.hasDark {
				continue
			}
			offX, offY := item.lightX, item.lightY
			if !drawLight {
				offX, offY = item.darkX, item.darkY
			}
			for _, piece := range item.pieces {
				if !inPass(piece, drawLight, false) {
					continue
				}
				var clip pieceClip
				if piece.index >= 0 && piece.index < len(item.columns) {
					if item.columns[piece.index].To <= item.columns[piece.index].From {
						continue
					}
					clip = pieceClip{columns: item.columns[piece.index], height: item.height}
				} else {
					clip = pieceClip{columns: platform.GridSpan{From: 0, To: item.width}, height: item.height}
				}
				if err := rasterizer.drawRunAt(target, item.family, item.fallback, item.size, piece.weight, piece.run, piece.text, piece.left, piece.span, item.pitch, item.baseline, clip, offX, offY); err != nil && drawErr == nil {
					drawErr = err
				}
			}
		}
	}
	if err := target.end(); err != nil && drawErr == nil {
		drawErr = err
	}
	if drawErr != nil {
		return drawErr
	}
	for index := range batch.items {
		item := &batch.items[index]
		need := item.width * item.height * 4
		if cap(rasterizer.output) < need {
			rasterizer.output = make([]byte, need)
		}
		pixels := rasterizer.output[:need]
		if item.hasLight != item.hasDark {
			offX, offY := item.lightX, item.lightY
			drawnLight := item.hasLight
			if !drawnLight {
				offX, offY = item.darkX, item.darkY
			}
			extractSinglePassCoverageIn(pixels, scratch, offX, offY, item.width, item.height, drawnLight)
		} else {
			clear(pixels)
			for _, drawLight := range [2]bool{true, false} {
				offX, offY := item.lightX, item.lightY
				if !drawLight {
					offX, offY = item.darkX, item.darkY
				}
				var left, right int
				for _, piece := range item.pieces {
					if !inPass(piece, drawLight, false) {
						continue
					}
					pieceLeft, pieceRight := columnsOf(piece, item.columns, item.width, len(item.pieces) == 1)
					if pieceLeft == pieceRight {
						continue
					}
					if right > left && pieceLeft <= right {
						right = max(right, pieceRight)
						continue
					}
					if right > left {
						coverageOfColumnsIn(pixels, scratch, offX, offY, item.width, item.height, left, right, drawLight, true)
					}
					left, right = pieceLeft, pieceRight
				}
				if right > left {
					coverageOfColumnsIn(pixels, scratch, offX, offY, item.width, item.height, left, right, drawLight, true)
				}
			}
			for pixel := 0; pixel+3 < len(pixels); pixel += 4 {
				pixels[pixel+3] = luminance(pixels[pixel+2], pixels[pixel+1], pixels[pixel])
			}
		}
		item.label.lcd = true
		item.label.spans = item.label.spans[:0]
		for _, piece := range item.pieces {
			left, right := columnsOf(piece, item.columns, item.width, len(item.pieces) == 1)
			if left == right {
				continue
			}
			if n := len(item.label.spans); n > 0 && item.label.spans[n-1].color == piece.color && item.label.spans[n-1].right >= left {
				item.label.spans[n-1].right = max(item.label.spans[n-1].right, right)
				continue
			}
			item.label.spans = append(item.label.spans, colorSpan{left: left, right: right, color: piece.color})
		}
		if err := renderer.uploadLabel(item.label, pixels, item.scale, item.skip, item.width, item.height); err != nil {
			return err
		}
	}
	return nil
}
