package main

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"

	"golang.org/x/term"
)

var version = "dev"

type options struct {
	width, height int
	protocol      string
	diagram       string
	static        bool
	debug         bool
	queryTimeout  time.Duration
}

func usage() {
	fmt.Fprintf(os.Stderr, `imgcat3 %s — display images in the terminal

Usage: imgcat3 [flags] [file ...]

Reads from stdin when the file is "-" or when no file is given and stdin is
a pipe. Protocols are auto-detected in this order: kitty graphics protocol
with shared memory, kitty direct, kitty classic, iTerm2, sixel.

Flags:
  -W, --width N          target width in terminal cells
  -H, --height N         target height in terminal cells
      --protocol P       auto|kitty-shm|kitty|kitty-classic|iterm2|sixel (default auto)
      --diagram T        render input as a diagram: dot|plantuml|mermaid (default: auto-detect)
      --static           show only the first frame of animated images
      --query-timeout D  terminal query deadline (default 150ms, 400ms over SSH)
      --debug            print detection trace to stderr
      --version          print version and exit
`, version)
}

func main() {
	os.Exit(run())
}

func run() int {
	var opt options
	var showVersion bool
	flag.IntVar(&opt.width, "width", 0, "target width in cells")
	flag.IntVar(&opt.width, "W", 0, "target width in cells (shorthand)")
	flag.IntVar(&opt.height, "height", 0, "target height in cells")
	flag.IntVar(&opt.height, "H", 0, "target height in cells (shorthand)")
	flag.StringVar(&opt.protocol, "protocol", "auto", "protocol to use")
	flag.StringVar(&opt.diagram, "diagram", "", "force diagram type: dot|plantuml|mermaid")
	flag.BoolVar(&opt.static, "static", false, "show only the first frame of animated images")
	flag.BoolVar(&opt.debug, "debug", false, "print detection trace to stderr")
	flag.DurationVar(&opt.queryTimeout, "query-timeout", 0, "terminal query deadline")
	flag.BoolVar(&showVersion, "version", false, "print version and exit")
	flag.Usage = usage
	flag.Parse()

	if showVersion {
		fmt.Printf("imgcat3 %s\n", version)
		return 0
	}

	forced, err := parseProtocol(opt.protocol)
	if err != nil {
		return fail(err)
	}
	switch opt.diagram {
	case "", "dot", "plantuml", "mermaid":
	default:
		return fail(fmt.Errorf("unknown diagram type %q (want dot, plantuml or mermaid)", opt.diagram))
	}

	files := flag.Args()
	stdinIsPipe := !term.IsTerminal(int(os.Stdin.Fd()))
	if len(files) == 0 {
		if !stdinIsPipe {
			usage()
			return 2
		}
		files = []string{"-"}
	}

	stdoutTTY := term.IsTerminal(int(os.Stdout.Fd()))
	if !stdoutTTY && forced == ProtoAuto {
		return fail(fmt.Errorf("stdout is not a terminal (use --protocol to force output anyway)"))
	}

	// Restore the terminal if a signal arrives while it is in raw mode.
	sigc := make(chan os.Signal, 1)
	signal.Notify(sigc, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sigc
		runRestore()
		os.Exit(130)
	}()
	defer runRestore()

	var dbg io.Writer
	if opt.debug {
		dbg = os.Stderr
	}

	var tq *ttyQuerier
	if tty, err := openTTY(); err == nil {
		defer tty.Close()
		timeout := opt.queryTimeout
		if timeout <= 0 {
			timeout = 150 * time.Millisecond
			if detectSSH(os.Getenv) {
				timeout = 400 * time.Millisecond
			}
		}
		tq = &ttyQuerier{f: tty, timeout: timeout, tmux: detectTmuxEnv(os.Getenv), debug: dbg}
	} else if opt.debug {
		fmt.Fprintf(os.Stderr, "imgcat3: no controlling terminal: %v\n", err)
	}

	caps, err := detect(os.Getenv, tq, forced, dbg)
	if err != nil {
		return fail(err)
	}

	r := &renderer{
		caps:   caps,
		forced: forced != ProtoAuto,
		out:    bufio.NewWriterSize(os.Stdout, 64<<10),
		debug:  dbg,
	}
	exit := 0
	for _, name := range files {
		if err := r.displayFile(name, opt); err != nil {
			fmt.Fprintf(os.Stderr, "imgcat3: %s: %v\n", name, err)
			exit = 1
		}
	}
	if err := r.out.Flush(); err != nil {
		return fail(err)
	}
	return exit
}

func fail(err error) int {
	fmt.Fprintf(os.Stderr, "imgcat3: %v\n", err)
	return 1
}

// renderer emits one of the image protocols to the output stream.
type renderer struct {
	caps   Caps
	forced bool // protocol was forced with --protocol (never switch away)
	out    *bufio.Writer
	debug  io.Writer
}

func (r *renderer) dbgf(format string, a ...any) {
	if r.debug != nil {
		fmt.Fprintf(r.debug, "imgcat3: "+format+"\n", a...)
	}
}

// emitEscape writes one protocol escape sequence, wrapped for tmux when
// needed so it reaches the outer terminal.
func (r *renderer) emitEscape(seq []byte) error {
	if r.caps.InTmux {
		seq = wrapTmux(seq)
	}
	_, err := r.out.Write(seq)
	return err
}

func (r *renderer) displayFile(name string, opt options) error {
	var data []byte
	var err error
	if name == "-" {
		data, err = io.ReadAll(os.Stdin)
	} else {
		data, err = os.ReadFile(name)
	}
	if err != nil {
		return err
	}
	// Diagram sources (Graphviz dot, PlantUML, Mermaid) are rendered to PNG
	// first; the PNG then flows through the pipeline like any other image.
	kind := opt.diagram
	if kind == "" {
		kind = sniffDiagram(name, data)
	}
	if kind != "" {
		png, derr := renderDiagram(kind, data, isDarkBG(r.caps.BG), r.dbgf)
		if derr != nil {
			return derr
		}
		r.dbgf("%s diagram -> %d bytes PNG", kind, len(png))
		data = png
	}

	// iTerm2 renders PDFs natively (vector-crisp, no ImageMagick needed),
	// so skip local decoding entirely. Other OSC 1337 terminals (WezTerm)
	// never reach this: they only use the iTerm2 path for animated input.
	if r.caps.Protocol == ProtoITerm2 && sniffExoticFormat(data) == "pdf" {
		r.dbgf("pdf -> native iTerm2 rendering")
		return r.displayITerm2Raw(data, opt.width, opt.height)
	}

	img, format, err := decodeImage(data, r.dbgf)
	if err != nil {
		return err
	}

	var anim *animation
	if !opt.static {
		anim = decodeAnimation(data, format)
	}
	b := img.Bounds()
	imgW, imgH := b.Dx(), b.Dy()
	if anim != nil {
		imgW, imgH = anim.w, anim.h
	}
	cols, rows := fitCells(imgW, imgH, r.caps.CellW, r.caps.CellH,
		r.caps.Cols, max(1, r.caps.Rows-1), opt.width, opt.height)
	r.dbgf("image %dx%d px (%s, %d frames) -> %dx%d cells via %s",
		imgW, imgH, format, 1+animFrameCount(anim), cols, rows, r.caps.Protocol)

	switch r.caps.Protocol {
	case ProtoKittyShm, ProtoKittyDirect, ProtoKittyClassic:
		if anim != nil && !r.caps.KittyAnim && !r.forced {
			if r.caps.ITerm2Anim {
				// e.g. WezTerm: no KGP animation extension, but OSC 1337
				// animates natively — switch protocols for this image.
				r.dbgf("animated input: using iTerm2 protocol instead")
				return r.displayITerm2(img, data, format, cols, rows)
			}
			r.dbgf("terminal lacks the KGP animation extension; showing first frame")
			anim = nil
		}
		return r.displayKitty(img, data, format, anim, cols, rows)
	case ProtoITerm2:
		// Original GIF/APNG bytes pass through; the terminal animates them.
		return r.displayITerm2(img, data, format, cols, rows)
	case ProtoSixel:
		if anim != nil {
			img = anim.frames[0].img
		}
		return r.displaySixel(img, cols, rows)
	}
	return fmt.Errorf("no supported protocol")
}

func animFrameCount(a *animation) int {
	if a == nil {
		return 0
	}
	return len(a.frames) - 1
}
