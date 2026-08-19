package main

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"os"
	"strings"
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
	// Rendered at 150 dpi, so dimensions are >= the intrinsic 12x8 with the
	// 3:2 aspect ratio preserved (allowing one pixel of rounding).
	b := img.Bounds()
	if b.Dx() < 12 || b.Dy() < 8 || abs(b.Dx()*2-b.Dy()*3) > 3 {
		t.Errorf("bounds %v, want >=12x8 at 3:2", b)
	}
	r, _, _, a := img.At(b.Dx()/2, b.Dy()/2).RGBA()
	if r < 0xF000 || a < 0xF000 {
		t.Errorf("center pixel not opaque red: r=%04x a=%04x", r, a)
	}
}

func TestMagickArgs(t *testing.T) {
	got := strings.Join(magickArgs("pdf", "/tmp/x"), " ")
	if got != "-background none -density 150 pdf:/tmp/x[0] PNG:-" {
		t.Errorf("pdf args: %q", got)
	}
	got = strings.Join(magickArgs("svg", "/tmp/x"), " ")
	if !strings.Contains(got, "-density 150") {
		t.Errorf("svg args missing density: %q", got)
	}
	got = strings.Join(magickArgs("ico", "/tmp/x"), " ")
	if got != "-background none ico:/tmp/x[0] PNG:-" {
		t.Errorf("ico args: %q", got)
	}
	got = strings.Join(magickArgs("", "/tmp/x"), " ")
	if got != "-background none /tmp/x[0] PNG:-" {
		t.Errorf("unhinted args: %q", got)
	}
}

func TestDisplayFilePDFNativeITerm2(t *testing.T) {
	pdf := []byte("%PDF-1.4\n1 0 obj\n<<>>\nendobj\ntrailer\n<<>>\n%%EOF\n")
	dir := t.TempDir()
	path := dir + "/doc.pdf"
	if err := os.WriteFile(path, pdf, 0o600); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	r := &renderer{caps: Caps{Protocol: ProtoITerm2, Cols: 80, Rows: 24}, out: bufio.NewWriter(&buf)}
	if err := r.displayFile(path, options{width: 40}); err != nil {
		t.Fatal(err)
	}
	r.out.Flush()
	s := buf.String()
	if !strings.Contains(s, "\x1b]1337;File=inline=1") {
		t.Fatalf("no OSC 1337 emitted: %q", s)
	}
	if !strings.Contains(s, ";width=40") || strings.Contains(s, ";height=") {
		t.Errorf("size params wrong (want width=40, no height): %q", s)
	}
	if !strings.Contains(s, base64.StdEncoding.EncodeToString(pdf)) {
		t.Error("original PDF bytes not passed through")
	}
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
