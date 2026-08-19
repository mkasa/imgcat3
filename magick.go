package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// Formats that Go cannot decode natively are handed to ImageMagick when it
// is installed: the input is converted to PNG and decoded from there. This
// enables HEIC, AVIF, SVG, PSD, ICO, JPEG 2000 and anything else the local
// ImageMagick build understands.

// sniffExoticFormat identifies formats we delegate to ImageMagick, so error
// messages can name the format (and the missing dependency) precisely.
func sniffExoticFormat(data []byte) string {
	switch {
	case len(data) >= 5 && string(data[:5]) == "%PDF-":
		return "pdf"
	case len(data) >= 4 && string(data[:4]) == "8BPS":
		return "psd"
	case len(data) >= 4 && bytes.Equal(data[:4], []byte{0, 0, 1, 0}):
		return "ico"
	case len(data) >= 12 && bytes.Equal(data[:12], []byte{0, 0, 0, 0x0C, 'j', 'P', ' ', ' ', 0x0D, 0x0A, 0x87, 0x0A}):
		return "jpeg2000"
	case len(data) >= 4 && bytes.Equal(data[:4], []byte{0xFF, 0x4F, 0xFF, 0x51}):
		return "jpeg2000" // raw JPEG 2000 codestream
	case len(data) >= 12 && string(data[4:8]) == "ftyp":
		brand := string(data[8:12])
		switch brand {
		case "avif", "avis":
			return "avif"
		case "heic", "heix", "hevc", "hevx", "heim", "heis", "mif1", "msf1":
			return "heic"
		}
	}
	// SVG: XML text whose first element is <svg (allow declarations,
	// comments and whitespace before it).
	head := data
	if len(head) > 4096 {
		head = head[:4096]
	}
	s := strings.TrimLeft(string(head), " \t\r\n\xef\xbb\xbf")
	if strings.HasPrefix(s, "<") && strings.Contains(s, "<svg") {
		return "svg"
	}
	return ""
}

// magickBinary locates the ImageMagick CLI once: `magick` (v7), falling back
// to `convert` only when it identifies itself as ImageMagick (v6).
var magickBinary = sync.OnceValue(func() string {
	if p, err := exec.LookPath("magick"); err == nil {
		return p
	}
	if p, err := exec.LookPath("convert"); err == nil {
		out, err := exec.Command(p, "-version").Output()
		if err == nil && bytes.Contains(out, []byte("ImageMagick")) {
			return p
		}
	}
	return ""
})

// imFormatHint maps a sniffed format to ImageMagick's reader name. Formats
// with weak magic bytes (ICO's is just 00 00 01 00) are not identified from
// an extension-less temp file, so the reader must be named explicitly.
func imFormatHint(sniffed string) string {
	if sniffed == "jpeg2000" {
		return "jp2"
	}
	return sniffed // pdf, heic, avif, svg, psd, ico match ImageMagick's names
}

// magickArgs builds the conversion command line. Vector formats (PDF, SVG)
// are rasterized at 150 dpi — ImageMagick's 72 dpi default looks blurry once
// fitted to a modern terminal. -background none preserves transparency for
// SVG and ICO. [0] selects the first frame (page 1 of a PDF, the merged
// composite of a PSD).
func magickArgs(hint, path string) []string {
	args := []string{"-background", "none"}
	if hint == "pdf" || hint == "svg" {
		args = append(args, "-density", "150")
	}
	input := path + "[0]"
	if hint != "" {
		input = hint + ":" + input
	}
	return append(args, input, "PNG:-")
}

// magickConvert converts the input to PNG via the ImageMagick CLI. A
// non-empty hint names the input format explicitly (ImageMagick's
// `format:path` syntax) — required for formats whose magic bytes are too
// weak to identify an extension-less temp file (ICO).
func magickConvert(bin string, data []byte, hint string, dbg func(string, ...any)) ([]byte, error) {
	tmp, err := os.CreateTemp("", "imgcat3-*")
	if err != nil {
		return nil, err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return nil, err
	}
	if err := tmp.Close(); err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, magickArgs(hint, tmp.Name())...)
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	if dbg != nil {
		dbg("converting with %s (%d bytes in)", bin, len(data))
	}
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(errBuf.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("ImageMagick conversion failed: %s", firstLine(msg))
	}
	return out.Bytes(), nil
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}
