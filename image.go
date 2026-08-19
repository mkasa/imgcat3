package main

import (
	"bytes"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"math"

	_ "golang.org/x/image/bmp"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"
)

// decodeImage decodes data and returns the image plus the format name
// registered by the decoder ("png", "jpeg", "gif", "webp", "tiff", "bmp").
// Formats Go cannot decode (HEIC, AVIF, SVG, PSD, ICO, JPEG 2000, ...) are
// converted to PNG through ImageMagick when it is installed; the returned
// format is then the sniffed source format, so callers re-encode from the
// decoded pixels instead of passing the original bytes through.
func decodeImage(data []byte, dbg func(string, ...any)) (image.Image, string, error) {
	img, format, err := image.Decode(bytes.NewReader(data))
	if err == nil {
		if format == "apng" {
			// The kettek/apng import registers itself for the PNG magic, so
			// every PNG decodes under this name; keep the canonical one.
			format = "png"
		}
		return img, format, nil
	}

	sniffed := sniffExoticFormat(data)
	if bin := magickBinary(); bin != "" {
		png, cerr := magickConvert(bin, data, imFormatHint(sniffed), dbg)
		if cerr == nil {
			if img, _, derr := image.Decode(bytes.NewReader(png)); derr == nil {
				if sniffed == "" {
					sniffed = "magick"
				}
				return img, sniffed, nil
			}
		} else if sniffed != "" {
			return nil, "", fmt.Errorf("cannot decode %s image: %w", sniffed, cerr)
		}
	} else if sniffed == "pdf" {
		return nil, "", fmt.Errorf("pdf files need ImageMagick (with its Ghostscript delegate), which was not found in PATH")
	} else if sniffed != "" {
		return nil, "", fmt.Errorf("%s images need ImageMagick, which was not found in PATH", sniffed)
	}
	return nil, "", fmt.Errorf("cannot decode image: %w", err)
}

// fitCells computes the placement size in terminal cells. Explicit flag
// values win; a single flag derives the other dimension from the image
// aspect ratio; otherwise the image is fitted at its natural size within
// (maxCols, maxRows), preserving aspect ratio and never upscaling.
func fitCells(imgW, imgH, cellW, cellH, maxCols, maxRows, flagW, flagH int) (cols, rows int) {
	if cellW <= 0 {
		cellW = defaultCellW
	}
	if cellH <= 0 {
		cellH = defaultCellH
	}
	switch {
	case flagW > 0 && flagH > 0:
		return flagW, flagH
	case flagW > 0:
		cols = flagW
		rows = int(math.Round(float64(imgH) * float64(cols*cellW) / float64(imgW) / float64(cellH)))
	case flagH > 0:
		rows = flagH
		cols = int(math.Round(float64(imgW) * float64(rows*cellH) / float64(imgH) / float64(cellW)))
	default:
		cols = (imgW + cellW - 1) / cellW
		rows = (imgH + cellH - 1) / cellH
		if cols > maxCols || rows > maxRows {
			s := math.Min(float64(maxCols*cellW)/float64(imgW), float64(maxRows*cellH)/float64(imgH))
			cols = int(math.Round(float64(imgW) * s / float64(cellW)))
			rows = int(math.Round(float64(imgH) * s / float64(cellH)))
			if cols > maxCols {
				cols = maxCols
			}
			if rows > maxRows {
				rows = maxRows
			}
		}
	}
	if cols < 1 {
		cols = 1
	}
	if rows < 1 {
		rows = 1
	}
	return cols, rows
}

// toNRGBA returns the image as a tightly packed (stride == 4*width),
// non-premultiplied RGBA buffer — the byte layout of KGP's f=32 format.
func toNRGBA(img image.Image) *image.NRGBA {
	if n, ok := img.(*image.NRGBA); ok && n.Rect.Min == (image.Point{}) && n.Stride == 4*n.Rect.Dx() {
		return n
	}
	b := img.Bounds()
	dst := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Bounds(), img, b.Min, draw.Src)
	return dst
}

// resizeNRGBA scales the image to w×h pixels. CatmullRom gives the best
// downscale quality; very large sources switch to ApproxBiLinear to keep
// the tool interactive.
func resizeNRGBA(img image.Image, w, h int) *image.NRGBA {
	b := img.Bounds()
	if b.Dx() == w && b.Dy() == h {
		return toNRGBA(img)
	}
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	var scaler draw.Scaler = draw.CatmullRom
	if b.Dx()*b.Dy() > 16<<20 {
		scaler = draw.ApproxBiLinear
	}
	scaler.Scale(dst, dst.Bounds(), img, b, draw.Src, nil)
	return dst
}

func encodePNG(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(&buf, img); err != nil {
		return nil, fmt.Errorf("cannot encode PNG: %w", err)
	}
	return buf.Bytes(), nil
}

// maxTransmitDim caps absurdly large inputs before KGP transmission to keep
// shm objects and base64 payloads sane; the terminal scales the rest.
const maxTransmitDim = 8192

func capImageSize(img image.Image) image.Image {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= maxTransmitDim && h <= maxTransmitDim {
		return img
	}
	s := float64(maxTransmitDim/2) / float64(max(w, h))
	return resizeNRGBA(img, max(1, int(float64(w)*s)), max(1, int(float64(h)*s)))
}
