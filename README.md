# imgcat3

Display images in your terminal — fast, tmux-friendly, and dependency-free.

`imgcat3` is a single static binary written in Go that renders an image file
directly in your terminal. It automatically picks the best graphics protocol
your terminal supports, works inside tmux (including over SSH), and runs on
Linux and macOS, on both x86-64 and ARM64.

```console
$ imgcat3 photo.jpg
$ curl -s https://example.com/chart.png | imgcat3
$ imgcat3 --width 40 logo.png
```

## Features

- **Automatic protocol selection**, probing the terminal itself rather than
  trusting environment variables (which lie inside tmux and over SSH):

  | Priority | Protocol | Typical terminals |
  |---|---|---|
  | 1 | Kitty graphics protocol, shared-memory transfer, Unicode placeholders | kitty, Ghostty (local) |
  | 2 | Kitty graphics protocol, direct transfer, Unicode placeholders | kitty/Ghostty over SSH, terminals inside tmux |
  | 3 | Kitty graphics protocol, classic placement | WezTerm, Konsole |
  | 4 | iTerm2 inline images (OSC 1337) | iTerm2, VS Code (with setting) |
  | 5 | Sixel | xterm, foot, mlterm, Windows Terminal |

- **First-class tmux support.** Escape sequences are passed through to the
  outer terminal, while Unicode placeholder cells are stored in tmux's own
  grid — so switching panes or windows re-renders the correct images. Every
  image gets a random ID from the full 24-bit space, making cross-pane
  collisions vanishingly unlikely.
- **Zero-copy local display.** When the terminal runs on the same machine
  and supports it (kitty, Ghostty), pixels are handed over through POSIX
  shared memory instead of being base64-encoded through the pty. Support is
  verified by probing the terminal with a real shared-memory object, never
  assumed from the terminal's name.
- **Single static binary.** Pure Go, `CGO_ENABLED=0`, trivially
  cross-compiled. On macOS, `shm_open` is reached through
  [purego](https://github.com/ebitengine/purego) — no cgo required.
- **Many input formats**: PNG, JPEG, GIF, WebP, TIFF, BMP, from a file or
  from stdin. When [ImageMagick](https://imagemagick.org) is installed
  (`magick` or `convert` in PATH), HEIC, AVIF, SVG, PSD, ICO, JPEG 2000 —
  and anything else the local ImageMagick build can read — work too:
  imgcat3 detects such inputs and converts them through ImageMagick
  transparently. Without ImageMagick the error message names the format
  and the missing dependency.
- **PDF** (first page). On iTerm2 the PDF bytes are handed to the terminal,
  which renders them natively — vector-crisp and with no extra dependencies.
  Everywhere else the page is rasterized at 150 dpi through ImageMagick,
  which needs its Ghostscript delegate (`gs`) for PDFs.
- **Diagrams as source text.** Graphviz (`.dot`/`.gv`), PlantUML (`.puml`,
  `.plantuml`, `.pu`, `.iuml`, `.wsd`) and Mermaid (`.mmd`/`.mermaid`)
  sources are rendered when `dot`, `plantuml`, or `mmdc` is installed. The
  type is detected from the extension or, for stdin, from the content —
  or forced with `--diagram`. On dark terminals (known from the OSC 11
  background query), PlantUML and Mermaid get their dark themes
  automatically.
- **Animated GIF and APNG.** Animations play natively where the terminal
  can drive them, and imgcat3 exits immediately — the terminal keeps the
  animation running (see below).
- **Alpha channel.** Transparency is preserved end to end on the kitty and
  iTerm2 protocols (the terminal blends the image over its background).
  Sixel has no alpha channel, so imgcat3 queries the terminal's actual
  background color (OSC 11) and composites transparent images over it.

## Installation

Every [release](https://github.com/mkasa/imgcat3/releases) ships static
binaries for Linux and macOS on x86_64 and arm64, with no runtime
dependencies.

With [Homebrew](https://brew.sh) (macOS and Linux):

```console
$ brew tap mkasa/tap
$ brew trust mkasa/tap      # recent Homebrew loads third-party taps only once trusted
$ brew install mkasa/tap/imgcat3
```

With [mise](https://mise.jdx.dev) (any Linux, no root needed; macOS too):

```console
$ mise use -g github:mkasa/imgcat3
```

mise downloads the binary for your platform from the GitHub release. If you
set `minimum_release_age`, a release newer than that is skipped unless you
name its version (`github:mkasa/imgcat3@0.4.1`).

Or download the binary for your platform from the release page, `chmod +x`
it, and put it on your `PATH`. `SHA256SUMS` lists the checksums.

With a Go toolchain:

```console
$ go install github.com/mkasa/imgcat3@latest
```

Or build from source:

```console
$ git clone https://github.com/mkasa/imgcat3
$ cd imgcat3 && make build     # produces ./imgcat3
$ make release                 # cross-compiles dist/imgcat3-{linux,darwin}-{amd64,arm64}
```

## Usage

```
imgcat3 [flags] [file ...]

  -W, --width N          target width in terminal cells
  -H, --height N         target height in terminal cells
      --protocol P       auto|kitty-shm|kitty|kitty-classic|iterm2|sixel (default auto)
      --diagram T        render input as a diagram: dot|plantuml|mermaid (default: auto-detect)
      --static           show only the first frame of animated images
      --query-timeout D  terminal query deadline (default 150ms, 400ms over SSH)
      --debug            print the protocol detection trace to stderr
      --version          print version and exit
```

- With no size flags, the image is shown at its natural size, shrunk (never
  enlarged) to fit the terminal while preserving its aspect ratio.
- Giving one of `--width`/`--height` derives the other from the aspect ratio.
- Reads stdin when the file argument is `-` or when no argument is given and
  stdin is a pipe: `curl -s https://…/cat.png | imgcat3`.
- Several files can be given; they are displayed one after another.
- `--protocol` also allows capturing output:
  `imgcat3 --protocol sixel img.png > img.six`.
- Diagram sources render directly:
  `imgcat3 pipeline.dot`, `imgcat3 sequence.puml`, or from a pipe:
  `echo 'graph TD; A-->B' | imgcat3 --diagram mermaid -`.

## Animated images

Animated GIF and APNG files play automatically; `--static` shows just the
first frame. How they play depends on the terminal, and imgcat3 changes its
protocol choice for animated input where that gives a better result:

| Terminal | Mechanism |
|---|---|
| kitty | KGP animation extension: frames are transmitted once (`a=f`), then the terminal loops them (`a=a,s=3,v=1`) — works with shared memory, over SSH, and inside tmux |
| iTerm2 | Original GIF/APNG bytes are sent via OSC 1337; the terminal animates them |
| WezTerm | Normally spoken to via KGP, but it lacks the KGP animation extension — imgcat3 switches to the iTerm2 protocol for animated input, which WezTerm animates natively |
| Ghostty | Supports KGP but not its animation extension ([tracking issue](https://github.com/ghostty-org/ghostty/issues/8272)); the first frame is shown |
| sixel terminals | No animation; the first frame is shown |

In every case imgcat3 exits as soon as the frames are handed over — the
animation is terminal-driven, so nothing keeps running in the background.

## Using imgcat3 inside tmux

tmux 3.3 or newer must allow passthrough sequences:

```console
$ tmux set -g allow-passthrough on
```

(or put `set -g allow-passthrough on` in `~/.tmux.conf`). Without it,
imgcat3 cannot reach the outer terminal and will tell you so.

Images displayed with the kitty protocol survive pane switches, window
switches, and scrolling, because imgcat3 uses Unicode placeholders: the
image cells live in tmux's grid like ordinary text, and the outer terminal
re-renders the pixels wherever those cells are painted.

## SSH

Everything works over SSH except shared-memory transfer, which is
automatically disabled (the memory would be on the wrong machine) in favor
of direct transfer. iTerm2 users get automatic detection on remote hosts
through the `LC_TERMINAL` variable, provided the SSH server accepts it
(`AcceptEnv LC_*`, which iTerm2 requests by default).

## How it works

On startup, imgcat3 opens `/dev/tty`, switches it to raw mode, and sends a
short batch of queries: a kitty graphics `a=q` probe, a cell-size query
(`CSI 16 t`), and Primary Device Attributes (`CSI c`). Every terminal
answers DA1, so its reply doubles as a terminator — detection typically
costs a single round-trip, not a timeout. If the kitty probe succeeds
locally, a second probe hands the terminal a real shared-memory object to
verify that the fast path works end to end before it is used.

For the kitty protocol, images are transmitted at native resolution (the
terminal scales them, which looks better on HiDPI displays) with a 32-bit
image ID: the high byte is the low 8 bits of the parent process ID (normally
the shell, which differs between tmux panes), and the low 24 bits are random.
The placeholder encoding puts the low 24 bits in the foreground color, and
the row, column, and ID high byte in combining diacritics, following the
[kitty graphics protocol](https://sw.kovidgoyal.net/kitty/graphics-protocol/)
specification.

## Troubleshooting

Run with `--debug` to see what was detected and why:

```console
$ imgcat3 --debug photo.png
imgcat3: env: tmux=false ssh=false kitty=false ghostty=true wezterm=false iterm2=false (TERM=xterm-256color TERM_PROGRAM=ghostty)
imgcat3: geometry: 120x40 cells, cell 10x21 px; kgp=true sixel=false
imgcat3: shm probe: true
imgcat3: selected protocol: kitty-shm
```

Common issues:

- **Nothing shows inside tmux** — set `allow-passthrough on` (see above).
- **`no supported image protocol detected`** — your terminal supports none
  of the five protocols (e.g. macOS Terminal.app, older GNOME Terminal).
  Consider a text-mode renderer such as `chafa`, or a different terminal.
- **Broken image over a slow link** — raise `--query-timeout` (e.g.
  `--query-timeout 1s`) so detection does not give up early.
- **PDF fails with `attempt to perform an operation not allowed by the
  security policy` (Linux)** — many distributions ship an ImageMagick
  `policy.xml` that disables Ghostscript-based formats. Re-enable PDF by
  editing `/etc/ImageMagick-*/policy.xml` (change the `PDF` policy from
  `none` to `read`), at your own risk assessment for untrusted files.
- **Diagram tools** — Graphviz: `brew install graphviz` (or your package
  manager). PlantUML: `brew install plantuml` (needs a Java runtime, which
  Homebrew installs). Mermaid: `npm install -g @mermaid-js/mermaid-cli`;
  `mmdc` drives a Puppeteer-managed Chromium, so the first run may download
  a browser and it can fail in sandboxed environments.
- **A bare `graph { ... }` file is Graphviz, `graph TD ...` is Mermaid** —
  detection uses the token after `graph` to tell them apart; when in doubt,
  force the type with `--diagram`.

## License

GPL-3.0-or-later. See [LICENSE](LICENSE).
