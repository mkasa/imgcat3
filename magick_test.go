package main

import (
	"testing"
)

func TestSniffExoticFormat(t *testing.T) {
	cases := []struct {
		name string
		data []byte
		want string
	}{
		{"psd", []byte("8BPS\x00\x01rest"), "psd"},
		{"ico", []byte{0, 0, 1, 0, 1, 0}, "ico"},
		{"jp2", []byte{0, 0, 0, 0x0C, 'j', 'P', ' ', ' ', 0x0D, 0x0A, 0x87, 0x0A, 0}, "jpeg2000"},
		{"j2k codestream", []byte{0xFF, 0x4F, 0xFF, 0x51, 0}, "jpeg2000"},
		{"heic", append([]byte{0, 0, 0, 0x18}, []byte("ftypheic....")...), "heic"},
		{"heif mif1", append([]byte{0, 0, 0, 0x18}, []byte("ftypmif1....")...), "heic"},
		{"avif", append([]byte{0, 0, 0, 0x1C}, []byte("ftypavif....")...), "avif"},
		{"svg plain", []byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`), "svg"},
		{"svg with decl", []byte("\xef\xbb\xbf  <?xml version=\"1.0\"?>\n<!-- c -->\n<svg/>"), "svg"},
		{"png", []byte("\x89PNG\r\n\x1a\n"), ""},
		{"text", []byte("hello world"), ""},
		{"html", []byte("<html><body></body></html>"), ""},
		{"empty", nil, ""},
	}
	for _, c := range cases {
		if got := sniffExoticFormat(c.data); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestDecodeImageViaMagickSVG(t *testing.T) {
	if magickBinary() == "" {
		t.Skip("ImageMagick not installed")
	}
	svg := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="12" height="8">` +
		`<rect width="12" height="8" fill="#ff0000"/></svg>`)
	img, format, err := decodeImage(svg, nil)
	if err != nil {
		t.Fatal(err)
	}
	if format != "svg" {
		t.Errorf("format %q, want svg", format)
	}
	if b := img.Bounds(); b.Dx() != 12 || b.Dy() != 8 {
		t.Errorf("bounds %v, want 12x8", b)
	}
	r, _, _, a := img.At(6, 4).RGBA()
	if r < 0xF000 || a < 0xF000 {
		t.Errorf("center pixel not opaque red: r=%04x a=%04x", r, a)
	}
}
