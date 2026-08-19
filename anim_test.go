package main

import (
	"bytes"
	"image"
	"image/color"
	"image/color/palette"
	"image/gif"
	"testing"

	"github.com/kettek/apng"
)

func makeTestGIF(t *testing.T) []byte {
	t.Helper()
	// Frame 1: full 4x4 red canvas. Frame 2: 2x2 blue patch at (2,2),
	// DisposalNone, so the composited second frame keeps red elsewhere.
	f1 := image.NewPaletted(image.Rect(0, 0, 4, 4), palette.Plan9)
	red := uint8(f1.Palette.Index(color.RGBA{R: 255, A: 255}))
	for i := range f1.Pix {
		f1.Pix[i] = red
	}
	f2 := image.NewPaletted(image.Rect(2, 2, 4, 4), palette.Plan9)
	blue := uint8(f2.Palette.Index(color.RGBA{B: 255, A: 255}))
	for i := range f2.Pix {
		f2.Pix[i] = blue
	}
	var buf bytes.Buffer
	err := gif.EncodeAll(&buf, &gif.GIF{
		Image:    []*image.Paletted{f1, f2},
		Delay:    []int{5, 0}, // 50ms, and 0 -> default
		Disposal: []byte{gif.DisposalNone, gif.DisposalNone},
		Config:   image.Config{Width: 4, Height: 4},
	})
	if err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestDecodeGIFAnimation(t *testing.T) {
	anim := decodeAnimation(makeTestGIF(t), "gif")
	if anim == nil {
		t.Fatal("animated GIF not detected")
	}
	if anim.w != 4 || anim.h != 4 || len(anim.frames) != 2 {
		t.Fatalf("got %dx%d, %d frames", anim.w, anim.h, len(anim.frames))
	}
	if anim.frames[0].gapMS != 50 {
		t.Errorf("frame 0 gap %dms, want 50", anim.frames[0].gapMS)
	}
	if anim.frames[1].gapMS != defaultFrameGapMS {
		t.Errorf("frame 1 gap %dms, want default %d", anim.frames[1].gapMS, defaultFrameGapMS)
	}
	// Composited second frame: red at (0,0), blue at (3,3).
	f1 := anim.frames[1].img
	if c := f1.NRGBAAt(0, 0); c.R < 200 || c.B > 50 {
		t.Errorf("frame 1 (0,0) = %+v, want red (DisposalNone keeps frame 0)", c)
	}
	if c := f1.NRGBAAt(3, 3); c.B < 200 || c.R > 50 {
		t.Errorf("frame 1 (3,3) = %+v, want blue", c)
	}
}

func TestDecodeAnimationStatic(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	data, err := encodePNG(img)
	if err != nil {
		t.Fatal(err)
	}
	if decodeAnimation(data, "png") != nil {
		t.Error("plain PNG classified as animated")
	}
	if decodeAnimation([]byte("nonsense"), "gif") != nil {
		t.Error("garbage classified as animated")
	}
}

func TestDecodeAPNGAnimation(t *testing.T) {
	mk := func(c color.NRGBA) *image.NRGBA {
		img := image.NewNRGBA(image.Rect(0, 0, 3, 3))
		for y := 0; y < 3; y++ {
			for x := 0; x < 3; x++ {
				img.SetNRGBA(x, y, c)
			}
		}
		return img
	}
	a := apng.APNG{Frames: []apng.Frame{
		{Image: mk(color.NRGBA{R: 255, A: 255}), DelayNumerator: 1, DelayDenominator: 10},
		{Image: mk(color.NRGBA{G: 255, A: 255}), DelayNumerator: 1, DelayDenominator: 4},
	}}
	var buf bytes.Buffer
	if err := apng.Encode(&buf, a); err != nil {
		t.Fatal(err)
	}
	anim := decodeAnimation(buf.Bytes(), "png")
	if anim == nil {
		t.Fatal("APNG not detected as animated")
	}
	if len(anim.frames) != 2 || anim.w != 3 || anim.h != 3 {
		t.Fatalf("got %dx%d, %d frames", anim.w, anim.h, len(anim.frames))
	}
	if anim.frames[0].gapMS != 100 || anim.frames[1].gapMS != 250 {
		t.Errorf("gaps %d,%d ms, want 100,250", anim.frames[0].gapMS, anim.frames[1].gapMS)
	}
	if c := anim.frames[1].img.NRGBAAt(1, 1); c.G < 200 {
		t.Errorf("frame 1 center = %+v, want green", c)
	}
}
