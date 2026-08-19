package main

import (
	"bytes"
	"fmt"
	"image"

	sixel "github.com/mattn/go-sixel"
)

// displaySixel resizes the image to the target cell box in pixels (sixel has
// no terminal-side scaling) and emits it as a dithered sixel sequence.
func (r *renderer) displaySixel(img image.Image, cols, rows int) error {
	cw, ch := r.caps.CellW, r.caps.CellH
	if cw <= 0 {
		cw = defaultCellW
	}
	if ch <= 0 {
		ch = defaultCellH
	}
	resized := resizeNRGBA(img, max(1, cols*cw), max(1, rows*ch))
	var buf bytes.Buffer
	enc := sixel.NewEncoder(&buf)
	enc.Dither = true
	if err := enc.Encode(resized); err != nil {
		return fmt.Errorf("sixel encoding failed: %w", err)
	}
	if err := r.emitEscape(buf.Bytes()); err != nil {
		return err
	}
	_, err := r.out.WriteString("\n")
	return err
}
