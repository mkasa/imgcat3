package main

import "strings"

// detectTmuxEnv reports whether we are running inside tmux (or screen, which
// uses the same passthrough framing for the sequences we emit).
func detectTmuxEnv(getenv func(string) string) bool {
	if getenv("TMUX") != "" {
		return true
	}
	t := getenv("TERM")
	return strings.HasPrefix(t, "tmux") || strings.HasPrefix(t, "screen")
}

// wrapTmux wraps an escape sequence in a tmux DCS passthrough so that tmux
// forwards it verbatim to the outer terminal. Every ESC in the payload must
// be doubled. Requires tmux >= 3.3 with `allow-passthrough on`.
//
// Placeholder cells and SGR color codes must NOT be wrapped: tmux itself has
// to store them in its pane grid so that repaints re-render the image.
func wrapTmux(seq []byte) []byte {
	out := make([]byte, 0, len(seq)+16)
	out = append(out, "\x1bPtmux;"...)
	for _, b := range seq {
		if b == 0x1b {
			out = append(out, 0x1b, 0x1b)
		} else {
			out = append(out, b)
		}
	}
	return append(out, 0x1b, '\\')
}
