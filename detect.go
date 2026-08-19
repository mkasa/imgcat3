package main

import (
	"fmt"
	"io"
	"strings"
)

type Protocol int

const (
	ProtoAuto Protocol = iota
	ProtoKittyShm
	ProtoKittyDirect
	ProtoKittyClassic
	ProtoITerm2
	ProtoSixel
	ProtoNone
)

func (p Protocol) String() string {
	switch p {
	case ProtoAuto:
		return "auto"
	case ProtoKittyShm:
		return "kitty-shm"
	case ProtoKittyDirect:
		return "kitty"
	case ProtoKittyClassic:
		return "kitty-classic"
	case ProtoITerm2:
		return "iterm2"
	case ProtoSixel:
		return "sixel"
	}
	return "none"
}

func parseProtocol(s string) (Protocol, error) {
	switch s {
	case "auto":
		return ProtoAuto, nil
	case "kitty-shm":
		return ProtoKittyShm, nil
	case "kitty", "kitty-direct":
		return ProtoKittyDirect, nil
	case "kitty-classic":
		return ProtoKittyClassic, nil
	case "iterm2":
		return ProtoITerm2, nil
	case "sixel":
		return ProtoSixel, nil
	}
	return ProtoNone, fmt.Errorf("unknown protocol %q (want auto, kitty-shm, kitty, kitty-classic, iterm2 or sixel)", s)
}

// Caps is the result of terminal capability detection.
type Caps struct {
	Protocol     Protocol
	InTmux       bool
	InSSH        bool
	Cols, Rows   int // terminal (or tmux pane) size in cells
	CellW, CellH int // cell size in pixels (0 = unknown)

	// Animation capabilities have no protocol-level query, so these come
	// from the environment classification alone.
	KittyAnim  bool // implements the KGP animation extension (kitty; Ghostty does not)
	ITerm2Anim bool // animates images sent via OSC 1337 (iTerm2, WezTerm)

	// BG is the terminal's background color (from OSC 11), used to
	// composite transparent images for sixel, which has no alpha channel.
	// nil when the terminal did not answer; black is assumed then.
	BG *[3]uint8
}

// envCaps classifies the terminal from environment variables alone. These
// hints are advisory: inside tmux the environment is stale or scrubbed, so
// active queries are authoritative for what the outer terminal supports.
type envCaps struct {
	isKitty, isGhostty, isWezterm, isITerm2 bool
}

func classifyEnv(getenv func(string) string) envCaps {
	tp := getenv("TERM_PROGRAM")
	term := getenv("TERM")
	return envCaps{
		isKitty:   getenv("KITTY_WINDOW_ID") != "" || strings.Contains(term, "kitty"),
		isGhostty: tp == "ghostty" || term == "xterm-ghostty",
		isWezterm: tp == "WezTerm" || getenv("WEZTERM_EXECUTABLE") != "",
		isITerm2:  tp == "iTerm.app" || getenv("LC_TERMINAL") == "iTerm2",
	}
}

func detectSSH(getenv func(string) string) bool {
	return getenv("SSH_CONNECTION") != "" || getenv("SSH_TTY") != "" || getenv("SSH_CLIENT") != ""
}

// detect determines the protocol and terminal geometry. tq may be nil when
// no controlling terminal is available (then a forced protocol is required
// and defaults are used for geometry).
func detect(getenv func(string) string, tq *ttyQuerier, forced Protocol, dbg io.Writer) (Caps, error) {
	caps := Caps{
		Protocol: forced,
		InTmux:   detectTmuxEnv(getenv),
		InSSH:    detectSSH(getenv),
		Cols:     80,
		Rows:     24,
	}
	env := classifyEnv(getenv)
	caps.KittyAnim = env.isKitty
	caps.ITerm2Anim = env.isITerm2 || env.isWezterm
	dbgf := func(format string, a ...any) {
		if dbg != nil {
			fmt.Fprintf(dbg, "imgcat3: "+format+"\n", a...)
		}
	}
	dbgf("env: tmux=%v ssh=%v kitty=%v ghostty=%v wezterm=%v iterm2=%v (TERM=%s TERM_PROGRAM=%s)",
		caps.InTmux, caps.InSSH, env.isKitty, env.isGhostty, env.isWezterm, env.isITerm2,
		getenv("TERM"), getenv("TERM_PROGRAM"))

	if tq == nil {
		if forced == ProtoAuto {
			return caps, fmt.Errorf("no controlling terminal for capability detection (use --protocol to force one)")
		}
		return caps, nil
	}

	rows, cols, xpx, ypx := getWinsize(int(tq.f.Fd()))
	caps.Rows, caps.Cols = rows, cols
	if xpx > 0 && ypx > 0 {
		caps.CellW, caps.CellH = xpx/cols, ypx/rows
	}

	// Round 1: KGP probe, cell size (if the ioctl didn't know it), and DA1.
	// DA1 doubles as the terminator: every terminal answers it, so seeing it
	// without a preceding APC response means the terminal has no KGP.
	queries := [][]byte{}
	needsQueries := forced == ProtoAuto || forced == ProtoSixel || caps.CellW == 0
	kgpOK, sixelOK := false, false
	if forced == ProtoAuto {
		queries = append(queries, kittyProbeEscape())
	}
	if caps.CellW == 0 {
		queries = append(queries, csiCellSize, csiTextArea)
	}
	if needsQueries {
		queries = append(queries, oscBGColor, csiDA1)
		resps, err := tq.roundTrip(queries...)
		if err != nil {
			dbgf("terminal query failed: %v", err)
		}
		kgpOK = hasKGPOK(resps)
		sixelOK = parseDA1Sixel(resps)
		caps.BG = parseBGColor(resps)
		if caps.CellW == 0 {
			caps.CellW, caps.CellH = parseCellSize(resps, cols, rows)
		}
		if forced == ProtoAuto && caps.InTmux && !kgpOK && !hasDA1(resps) {
			dbgf("no reply through tmux; is `allow-passthrough on` set?")
		}
	}
	dbgf("geometry: %dx%d cells, cell %dx%d px; kgp=%v sixel=%v", caps.Cols, caps.Rows, caps.CellW, caps.CellH, kgpOK, sixelOK)

	if forced != ProtoAuto {
		return caps, nil
	}

	// Placeholder support has no query. WezTerm answers the KGP probe but
	// supports neither virtual placements nor t=s; unknown terminals get the
	// conservative classic placement — except inside tmux, where classic
	// cursor placement cannot survive repaints, so placeholders are forced.
	placeholders := !env.isWezterm && (env.isKitty || env.isGhostty || caps.InTmux)

	switch {
	case env.isITerm2:
		// iTerm2 >= 3.5 answers the KGP probe, but OSC 1337 is its native,
		// fully supported path.
		caps.Protocol = ProtoITerm2
	case kgpOK && placeholders:
		caps.Protocol = ProtoKittyDirect
		if !caps.InSSH && shmSupported() && probeShm(tq, dbgf) {
			caps.Protocol = ProtoKittyShm
		}
	case kgpOK:
		caps.Protocol = ProtoKittyClassic
	case sixelOK:
		caps.Protocol = ProtoSixel
	default:
		caps.Protocol = ProtoNone
		hint := ""
		if caps.InTmux {
			hint = "; if using tmux, run: tmux set -g allow-passthrough on"
		}
		return caps, fmt.Errorf("no supported image protocol detected (tried: kitty graphics query, DA1 sixel; TERM=%s TERM_PROGRAM=%s)%s — for text-mode rendering try chafa",
			getenv("TERM"), getenv("TERM_PROGRAM"), hint)
	}
	dbgf("selected protocol: %s", caps.Protocol)
	return caps, nil
}

func hasKGPOK(resps []response) bool {
	for _, r := range resps {
		if r.kind == 'A' && strings.HasPrefix(r.body, "G") && strings.Contains(r.body, ";OK") {
			return true
		}
	}
	return false
}

// probeShm verifies shared-memory transmission end-to-end by handing the
// terminal a real shm object via a=q. An OK reply proves both t=s support
// and that the terminal runs on this host. The terminal unlinks the object
// after reading it; we unlink too in case of an error reply (ENOENT-safe).
func probeShm(tq *ttyQuerier, dbgf func(string, ...any)) bool {
	name, err := newShmName()
	if err != nil {
		return false
	}
	if err := shmCreate(name, []byte{0, 0, 0}); err != nil {
		dbgf("shm probe: cannot create object: %v", err)
		return false
	}
	resps, err := tq.roundTrip(kittyShmProbeEscape(name), csiDA1)
	_ = shmUnlink(name)
	if err != nil {
		return false
	}
	ok := hasKGPOK(resps)
	dbgf("shm probe: %v", ok)
	return ok
}
