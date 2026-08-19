package main

import (
	"fmt"
	"io"
	"os"
	"sync"
	"time"

	"golang.org/x/sys/unix"
	"golang.org/x/term"
)

// response is one complete control sequence read back from the terminal.
type response struct {
	kind byte   // 'A' = APC, 'C' = CSI, 'D' = DCS, 'O' = OSC
	body string // content without introducer/terminator; CSI keeps its final byte
}

// scanResponses extracts complete escape sequences from buf, returning them
// together with the unconsumed tail (an incomplete trailing sequence, if any).
// Bytes that are not part of a recognized sequence are discarded.
func scanResponses(buf []byte) ([]response, []byte) {
	var out []response
	i := 0
	for i < len(buf) {
		if buf[i] != 0x1b {
			i++
			continue
		}
		if i+1 >= len(buf) {
			return out, buf[i:]
		}
		switch buf[i+1] {
		case '_', 'P', ']': // APC, DCS, OSC — terminated by ST (OSC also by BEL)
			kind := map[byte]byte{'_': 'A', 'P': 'D', ']': 'O'}[buf[i+1]]
			j := i + 2
			for j < len(buf) {
				if buf[j] == 0x07 && kind == 'O' {
					out = append(out, response{kind, string(buf[i+2 : j])})
					i = j + 1
					goto next
				}
				if buf[j] == 0x1b && j+1 < len(buf) && buf[j+1] == '\\' {
					out = append(out, response{kind, string(buf[i+2 : j])})
					i = j + 2
					goto next
				}
				j++
			}
			return out, buf[i:] // incomplete
		case '[': // CSI — parameter/intermediate bytes then final byte 0x40..0x7e
			j := i + 2
			for j < len(buf) && buf[j] >= 0x20 && buf[j] <= 0x3f {
				j++
			}
			if j >= len(buf) {
				return out, buf[i:]
			}
			if buf[j] >= 0x40 && buf[j] <= 0x7e {
				out = append(out, response{'C', string(buf[i+2 : j+1])})
				i = j + 1
			} else {
				i = j // malformed; resync
			}
		default:
			i += 2
		}
	next:
	}
	return out, nil
}

// terminal restore bookkeeping so signal handlers can undo raw mode.
var (
	restoreMu sync.Mutex
	restoreFn func()
)

func setRestore(f func()) {
	restoreMu.Lock()
	restoreFn = f
	restoreMu.Unlock()
}

func runRestore() {
	restoreMu.Lock()
	f := restoreFn
	restoreFn = nil
	restoreMu.Unlock()
	if f != nil {
		f()
	}
}

// ttyQuerier sends query sequences to the controlling terminal and collects
// the responses. Queries never use stdin/stdout: stdin may be the image pipe
// and stdout may be redirected.
type ttyQuerier struct {
	f       *os.File
	timeout time.Duration
	tmux    bool
	debug   io.Writer
}

func openTTY() (*os.File, error) {
	return os.OpenFile("/dev/tty", os.O_RDWR, 0)
}

// roundTrip writes the given sequences (tmux-wrapped when needed) and reads
// responses until the DA1 reply (CSI ? ... c) arrives or the deadline passes.
// The caller must include DA1 as the last query: every terminal answers it,
// so it acts as a terminator that avoids waiting out the full timeout.
func (t *ttyQuerier) roundTrip(seqs ...[]byte) ([]response, error) {
	fd := int(t.f.Fd())
	saved, err := term.MakeRaw(fd)
	if err != nil {
		return nil, fmt.Errorf("cannot set raw mode on /dev/tty: %w", err)
	}
	setRestore(func() { term.Restore(fd, saved) })
	defer runRestore()

	var query []byte
	for _, s := range seqs {
		if t.tmux {
			s = wrapTmux(s)
		}
		query = append(query, s...)
	}
	if t.debug != nil {
		fmt.Fprintf(t.debug, "imgcat3: query: %q\n", query)
	}
	if _, err := t.f.Write(query); err != nil {
		return nil, err
	}

	deadline := time.Now().Add(t.timeout)
	var resps []response
	var pending []byte
	buf := make([]byte, 4096)
	for {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			break
		}
		pfd := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}
		n, err := unix.Poll(pfd, int(remaining.Milliseconds())+1)
		if err == unix.EINTR {
			continue
		}
		if err != nil || n == 0 {
			break
		}
		nr, err := t.f.Read(buf)
		if nr > 0 {
			pending = append(pending, buf[:nr]...)
			var got []response
			got, pending = scanResponses(pending)
			resps = append(resps, got...)
			if hasDA1(got) {
				break
			}
		}
		if err != nil {
			break
		}
	}
	if t.debug != nil {
		for _, r := range resps {
			fmt.Fprintf(t.debug, "imgcat3: response: kind=%c body=%q\n", r.kind, r.body)
		}
	}
	return resps, nil
}

func hasDA1(resps []response) bool {
	for _, r := range resps {
		if r.kind == 'C' && len(r.body) > 1 && r.body[0] == '?' && r.body[len(r.body)-1] == 'c' {
			return true
		}
	}
	return false
}
