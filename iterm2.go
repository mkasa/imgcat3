package main

import (
	"encoding/base64"
	"fmt"
	"image"
	"strings"
)

// iterm2Escape builds an OSC 1337 inline-image sequence. Width/height are in
// cells; zero omits the parameter and lets the terminal pick. BEL terminates
// the sequence (avoids ESC-doubling ambiguity inside tmux passthrough).
func iterm2Escape(data []byte, cols, rows int) []byte {
	var sb strings.Builder
	fmt.Fprintf(&sb, "\x1b]1337;File=inline=1;size=%d;preserveAspectRatio=1", len(data))
	if cols > 0 {
		fmt.Fprintf(&sb, ";width=%d", cols)
	}
	if rows > 0 {
		fmt.Fprintf(&sb, ";height=%d", rows)
	}
	sb.WriteByte(':')
	sb.WriteString(base64.StdEncoding.EncodeToString(data))
	sb.WriteByte(0x07)
	return []byte(sb.String())
}

// displayITerm2 sends the original file bytes when iTerm2 decodes the format
// natively (animated GIFs even animate); other formats are re-encoded as PNG.
func (r *renderer) displayITerm2(img image.Image, data []byte, format string, cols, rows int) error {
	switch format {
	case "png", "jpeg", "gif", "webp":
	default:
		var err error
		if data, err = encodePNG(img); err != nil {
			return err
		}
	}
	if err := r.emitEscape(iterm2Escape(data, cols, rows)); err != nil {
		return err
	}
	_, err := r.out.WriteString("\n")
	return err
}
