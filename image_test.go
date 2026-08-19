package main

import (
	"image"
	"image/color"
	"testing"
)

func TestFitCellsBothFlags(t *testing.T) {
	c, r := fitCells(1000, 1000, 10, 20, 80, 24, 40, 10)
	if c != 40 || r != 10 {
		t.Errorf("got %dx%d, want 40x10", c, r)
	}
}

func TestFitCellsWidthOnly(t *testing.T) {
	// 200x100 image, 10x20 cells: 40 cols = 400px wide -> 200px tall -> 10 rows.
	c, r := fitCells(200, 100, 10, 20, 80, 24, 40, 0)
	if c != 40 || r != 10 {
		t.Errorf("got %dx%d, want 40x10", c, r)
	}
}

func TestFitCellsHeightOnly(t *testing.T) {
	c, r := fitCells(200, 100, 10, 20, 80, 24, 0, 10)
	if c != 40 || r != 10 {
		t.Errorf("got %dx%d, want 40x10", c, r)
	}
}

func TestFitCellsNaturalNoUpscale(t *testing.T) {
	// Small image fits at natural size: 55x35 px at 10x20 cells -> 6x2 cells.
	c, r := fitCells(55, 35, 10, 20, 80, 24, 0, 0)
	if c != 6 || r != 2 {
		t.Errorf("got %dx%d, want 6x2", c, r)
	}
}

func TestFitCellsDownscale(t *testing.T) {
	// 8000x4000 image must fit within 80x24 cells of 10x20 px (800x480 px).
	c, r := fitCells(8000, 4000, 10, 20, 80, 24, 0, 0)
	if c > 80 || r > 24 {
		t.Fatalf("got %dx%d, exceeds 80x24", c, r)
	}
	// Aspect: 2:1 in pixels -> with 10x20 cells, cols = 4*rows.
	if c != 80 || r != 20 {
		t.Errorf("got %dx%d, want 80x20", c, r)
	}
}

func TestFitCellsMinimum(t *testing.T) {
	c, r := fitCells(1, 1, 10, 20, 80, 24, 0, 0)
	if c < 1 || r < 1 {
		t.Errorf("got %dx%d, want at least 1x1", c, r)
	}
}

func TestToNRGBATight(t *testing.T) {
	src := image.NewRGBA(image.Rect(5, 5, 15, 25)) // non-origin bounds
	src.Set(5, 5, color.RGBA{R: 255, A: 255})
	n := toNRGBA(src)
	if n.Rect.Min != (image.Point{}) || n.Stride != 4*n.Rect.Dx() {
		t.Errorf("not tight: min=%v stride=%d", n.Rect.Min, n.Stride)
	}
	if n.Rect.Dx() != 10 || n.Rect.Dy() != 20 {
		t.Errorf("size %dx%d, want 10x20", n.Rect.Dx(), n.Rect.Dy())
	}
	if got := n.NRGBAAt(0, 0); got.R != 255 || got.A != 255 {
		t.Errorf("pixel (0,0) = %+v", got)
	}
}

func TestDecodeImagePNG(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 3, 2))
	data, err := encodePNG(img)
	if err != nil {
		t.Fatal(err)
	}
	got, format, err := decodeImage(data, nil)
	if err != nil || format != "png" {
		t.Fatalf("decode: format=%q err=%v", format, err)
	}
	if b := got.Bounds(); b.Dx() != 3 || b.Dy() != 2 {
		t.Errorf("bounds %v", b)
	}
	if _, _, err := decodeImage([]byte("not an image"), nil); err == nil {
		t.Error("garbage decoded without error")
	}
}
