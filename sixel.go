package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"

	sixel "github.com/mattn/go-sixel"
)

// displaySixel resizes the image to the target cell box in pixels (sixel has
// no terminal-side scaling) and emits it as a dithered sixel sequence.
// Sixel has no alpha channel, so transparent pixels are composited over the
// terminal's background color (queried via OSC 11; black when unknown).
func (r *renderer) displaySixel(img image.Image, cols, rows int) error {
	cw, ch := r.caps.CellW, r.caps.CellH
	if cw <= 0 {
		cw = defaultCellW
	}
	if ch <= 0 {
		ch = defaultCellH
	}
	resized := resizeNRGBA(img, max(1, cols*cw), max(1, rows*ch))
	flat := flattenOnBG(resized, r.caps.BG)
	var buf bytes.Buffer
	enc := sixel.NewEncoder(&buf)
	enc.Dither = true
	if err := enc.Encode(flat); err != nil {
		return fmt.Errorf("sixel encoding failed: %w", err)
	}
	if err := r.emitEscape(buf.Bytes()); err != nil {
		return err
	}
	_, err := r.out.WriteString("\n")
	return err
}

// flattenOnBG composites the image over an opaque background color. Fully
// opaque images are returned unchanged.
func flattenOnBG(img *image.NRGBA, bg *[3]uint8) *image.NRGBA {
	opaque := true
	for i := 3; i < len(img.Pix); i += 4 {
		if img.Pix[i] != 0xFF {
			opaque = false
			break
		}
	}
	if opaque {
		return img
	}
	c := color.NRGBA{A: 0xFF}
	if bg != nil {
		c.R, c.G, c.B = bg[0], bg[1], bg[2]
	}
	flat := image.NewNRGBA(img.Rect)
	draw.Draw(flat, flat.Rect, image.NewUniform(c), image.Point{}, draw.Src)
	draw.Draw(flat, flat.Rect, img, img.Rect.Min, draw.Over)
	return flat
}
