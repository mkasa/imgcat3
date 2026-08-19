package main

import (
	"bytes"
	"image"
	"image/draw"
	"image/gif"

	"github.com/kettek/apng"
)

// animFrame is one fully composited, full-canvas frame of an animation.
type animFrame struct {
	img   *image.NRGBA
	gapMS int // how long this frame stays on screen
}

type animation struct {
	frames []animFrame
	w, h   int
}

// defaultFrameGapMS substitutes for zero/missing frame delays (the value
// browsers conventionally use). The kitty protocol ignores z=0, so gaps
// must always be positive.
const defaultFrameGapMS = 100

// decodeAnimation returns the composited frames of an animated GIF or APNG,
// or nil when the input is a still image (or an unsupported/broken animation,
// in which case the caller falls back to the already-decoded first frame).
func decodeAnimation(data []byte, format string) *animation {
	switch format {
	case "gif":
		return decodeGIFAnimation(data)
	case "png":
		return decodeAPNGAnimation(data)
	}
	return nil
}

func decodeGIFAnimation(data []byte) *animation {
	g, err := gif.DecodeAll(bytes.NewReader(data))
	if err != nil || len(g.Image) < 2 {
		return nil
	}
	w, h := g.Config.Width, g.Config.Height
	if w <= 0 || h <= 0 {
		b := g.Image[0].Bounds()
		w, h = b.Max.X, b.Max.Y
	}
	anim := &animation{w: w, h: h}
	canvas := image.NewNRGBA(image.Rect(0, 0, w, h))
	var saved *image.NRGBA
	for i, src := range g.Image {
		disposal := byte(gif.DisposalNone)
		if i < len(g.Disposal) {
			disposal = g.Disposal[i]
		}
		if disposal == gif.DisposalPrevious {
			saved = cloneNRGBA(canvas)
		}
		draw.Draw(canvas, src.Bounds(), src, src.Bounds().Min, draw.Over)
		gap := defaultFrameGapMS
		if i < len(g.Delay) && g.Delay[i] > 0 {
			gap = g.Delay[i] * 10 // GIF delays are in centiseconds
		}
		anim.frames = append(anim.frames, animFrame{cloneNRGBA(canvas), gap})
		switch disposal {
		case gif.DisposalBackground:
			clearRect(canvas, src.Bounds())
		case gif.DisposalPrevious:
			if saved != nil {
				copy(canvas.Pix, saved.Pix)
			}
		}
	}
	return anim
}

func decodeAPNGAnimation(data []byte) *animation {
	// A PNG is animated only if it carries an acTL chunk; the sniff avoids
	// a second full decode of every ordinary PNG.
	if !bytes.Contains(data, []byte("acTL")) {
		return nil
	}
	a, err := apng.DecodeAll(bytes.NewReader(data))
	if err != nil || len(a.Frames) == 0 {
		return nil
	}
	// The canvas is the size of the first (full-canvas) frame.
	b := a.Frames[0].Image.Bounds()
	w, h := b.Dx(), b.Dy()
	frames := a.Frames
	if frames[0].IsDefault {
		frames = frames[1:] // the default image is excluded from the animation
	}
	if len(frames) < 2 || w <= 0 || h <= 0 {
		return nil
	}
	anim := &animation{w: w, h: h}
	canvas := image.NewNRGBA(image.Rect(0, 0, w, h))
	var saved *image.NRGBA
	for _, f := range frames {
		if f.DisposeOp == apng.DISPOSE_OP_PREVIOUS {
			saved = cloneNRGBA(canvas)
		}
		fb := f.Image.Bounds()
		rect := image.Rect(f.XOffset, f.YOffset, f.XOffset+fb.Dx(), f.YOffset+fb.Dy())
		op := draw.Over
		if f.BlendOp == apng.BLEND_OP_SOURCE {
			op = draw.Src
		}
		draw.Draw(canvas, rect, f.Image, fb.Min, op)
		gap := int(f.GetDelay() * 1000)
		if gap <= 0 {
			gap = defaultFrameGapMS
		}
		anim.frames = append(anim.frames, animFrame{cloneNRGBA(canvas), gap})
		switch f.DisposeOp {
		case apng.DISPOSE_OP_BACKGROUND:
			clearRect(canvas, rect)
		case apng.DISPOSE_OP_PREVIOUS:
			if saved != nil {
				copy(canvas.Pix, saved.Pix)
			}
		}
	}
	return anim
}

func cloneNRGBA(src *image.NRGBA) *image.NRGBA {
	dst := image.NewNRGBA(src.Rect)
	copy(dst.Pix, src.Pix)
	return dst
}

func clearRect(img *image.NRGBA, r image.Rectangle) {
	r = r.Intersect(img.Rect)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		row := img.Pix[img.PixOffset(r.Min.X, y):img.PixOffset(r.Max.X, y)]
		clear(row)
	}
}
