package main

import (
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

const (
	defaultCellW = 8
	defaultCellH = 16
)

// getWinsize returns the terminal size in cells and, when the kernel knows
// it, in pixels (many terminals leave ws_xpixel/ws_ypixel at zero).
func getWinsize(fd int) (rows, cols, xpx, ypx int) {
	ws, err := unix.IoctlGetWinsize(fd, unix.TIOCGWINSZ)
	if err != nil {
		return 24, 80, 0, 0
	}
	rows, cols = int(ws.Row), int(ws.Col)
	if rows <= 0 {
		rows = 24
	}
	if cols <= 0 {
		cols = 80
	}
	return rows, cols, int(ws.Xpixel), int(ws.Ypixel)
}

// csiCellSize (CSI 16 t) asks for the cell size in pixels directly;
// csiTextArea (CSI 14 t) asks for the text area size in pixels.
var (
	csiCellSize = []byte("\x1b[16t")
	csiTextArea = []byte("\x1b[14t")
	csiDA1      = []byte("\x1b[c")
)

// parseCellSize extracts the cell size in pixels from CSI 16t / CSI 14t
// replies: `CSI 6 ; height ; width t` gives the cell size directly, and
// `CSI 4 ; height ; width t` gives the text area, divided by cols/rows.
func parseCellSize(resps []response, cols, rows int) (cw, ch int) {
	for _, r := range resps {
		if r.kind != 'C' || !strings.HasSuffix(r.body, "t") {
			continue
		}
		parts := strings.Split(strings.TrimSuffix(r.body, "t"), ";")
		if len(parts) != 3 {
			continue
		}
		h, err1 := strconv.Atoi(parts[1])
		w, err2 := strconv.Atoi(parts[2])
		if err1 != nil || err2 != nil || h <= 0 || w <= 0 {
			continue
		}
		switch parts[0] {
		case "6":
			return w, h
		case "4":
			if cols > 0 && rows > 0 && cw == 0 {
				cw, ch = w/cols, h/rows
			}
		}
	}
	return cw, ch
}

// parseDA1Sixel reports whether the DA1 reply advertises sixel (parameter 4).
func parseDA1Sixel(resps []response) bool {
	for _, r := range resps {
		if r.kind != 'C' || len(r.body) < 2 || r.body[0] != '?' || r.body[len(r.body)-1] != 'c' {
			continue
		}
		for _, p := range strings.Split(r.body[1:len(r.body)-1], ";") {
			if p == "4" {
				return true
			}
		}
	}
	return false
}
