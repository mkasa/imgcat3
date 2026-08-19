package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// Diagram sources — Graphviz dot, PlantUML, Mermaid — are rendered to PNG
// through their external CLIs (found in PATH only) and then flow through the
// normal image pipeline. Kind names double as --diagram flag values.

func diagramKindFromExt(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".dot", ".gv":
		return "dot"
	case ".puml", ".plantuml", ".pu", ".iuml", ".wsd":
		return "plantuml"
	case ".mmd", ".mermaid":
		return "mermaid"
	}
	return ""
}

// sniffDiagram identifies a diagram source by file extension first, then by
// content (which is what stdin has to rely on). Returns "" for anything that
// is not confidently a diagram, letting the normal decode path proceed.
func sniffDiagram(name string, data []byte) string {
	if name != "" && name != "-" {
		if k := diagramKindFromExt(name); k != "" {
			return k
		}
	}
	text, ok := textHead(data)
	if !ok {
		return ""
	}
	if sniffPlantUML(text) {
		return "plantuml"
	}
	if sniffMermaid(text) {
		return "mermaid"
	}
	if sniffDot(text) {
		return "dot"
	}
	return ""
}

// textHead returns up to the first 4KB of data as a string, but only when it
// plausibly is text: no NUL bytes and valid UTF-8 (trimmed to a rune
// boundary). A UTF-8 BOM is stripped.
func textHead(data []byte) (string, bool) {
	head := data
	if len(head) > 4096 {
		head = head[:4096]
	}
	head = bytes.TrimPrefix(head, []byte("\xef\xbb\xbf"))
	if bytes.IndexByte(head, 0) >= 0 {
		return "", false
	}
	// A truncation point may split a multi-byte rune; trim to a boundary.
	for len(head) > 0 && !utf8.Valid(head) {
		head = head[:len(head)-1]
		if len(data) <= 4096 {
			return "", false // not truncated, so genuinely invalid UTF-8
		}
	}
	if len(head) == 0 {
		return "", false
	}
	return string(head), true
}

// sniffPlantUML: the first non-blank, non-comment (') line starts with @start
// (@startuml, @startmindmap, @startgantt, @startjson, ...).
func sniffPlantUML(text string) bool {
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "'") {
			continue
		}
		return strings.HasPrefix(line, "@start")
	}
	return false
}

// mermaidKeywords are the diagram-type introducers of Mermaid. `graph` is
// handled separately because it collides with Graphviz.
var mermaidKeywords = map[string]bool{
	"flowchart": true, "sequenceDiagram": true, "classDiagram": true,
	"stateDiagram": true, "stateDiagram-v2": true, "erDiagram": true,
	"gantt": true, "pie": true, "journey": true, "mindmap": true,
	"timeline": true, "gitGraph": true, "quadrantChart": true,
	"requirementDiagram": true, "sankey-beta": true, "xychart-beta": true,
	"block-beta": true, "packet-beta": true, "kanban": true,
	"architecture-beta": true, "C4Context": true, "C4Container": true,
	"C4Component": true, "C4Dynamic": true, "C4Deployment": true,
	"zenuml": true,
}

var mermaidGraphDirections = map[string]bool{
	"TD": true, "TB": true, "BT": true, "LR": true, "RL": true,
}

// sniffMermaid: skip %% comments and an optional YAML frontmatter block,
// then match the first word against the Mermaid diagram keywords. A leading
// `graph` counts only when followed by a direction token (TD/TB/BT/LR/RL) —
// otherwise it is Graphviz's `graph { ... }`.
func sniffMermaid(text string) bool {
	lines := strings.Split(text, "\n")
	i := 0
	skipBlanks := func() {
		for i < len(lines) {
			l := strings.TrimSpace(lines[i])
			if l == "" || strings.HasPrefix(l, "%%") {
				i++
				continue
			}
			return
		}
	}
	skipBlanks()
	if i < len(lines) && strings.TrimSpace(lines[i]) == "---" { // frontmatter
		for i++; i < len(lines) && strings.TrimSpace(lines[i]) != "---"; i++ {
		}
		i++
		skipBlanks()
	}
	if i >= len(lines) {
		return false
	}
	fields := strings.Fields(strings.TrimSpace(lines[i]))
	if len(fields) == 0 {
		return false
	}
	first := fields[0]
	if mermaidKeywords[first] {
		return true
	}
	if first == "graph" && len(fields) > 1 {
		dir := strings.TrimRight(fields[1], ";")
		return mermaidGraphDirections[dir]
	}
	return false
}

var (
	dotCommentRe = regexp.MustCompile(`(?s)/\*.*?\*/|//[^\n]*|(?m)^\s*#[^\n]*`)
	dotHeaderRe  = regexp.MustCompile(`^\s*(strict\s+)?(di)?graph(\s+("[^"]*"|[A-Za-z0-9_.]+))?\s*\{`)
)

// sniffDot: after stripping Graphviz comments (//, /* */, and #-lines), the
// source must open with `[strict] [di]graph [name] {`.
func sniffDot(text string) bool {
	stripped := dotCommentRe.ReplaceAllString(text, "")
	return dotHeaderRe.MatchString(stripped)
}

// Binary lookups, PATH only (user decision: no jar/npx fallbacks).
var (
	dotBinary      = sync.OnceValue(func() string { p, _ := exec.LookPath("dot"); return p })
	plantumlBinary = sync.OnceValue(func() string { p, _ := exec.LookPath("plantuml"); return p })
	mmdcBinary     = sync.OnceValue(func() string { p, _ := exec.LookPath("mmdc"); return p })
)

// Args builders (pure, unit-tested). 150 dpi / 2x scale match the sharpness
// convention used for the ImageMagick vector path.
func dotArgs(dark bool) []string {
	// Graphviz has no dark theme (recoloring nodes/edges would change the
	// graph's meaning), so dark is deliberately unused and the canvas stays
	// the default white.
	_ = dark
	return []string{"-Tpng", "-Gdpi=150"}
}

func plantumlArgs(dark bool) []string {
	args := []string{"-pipe", "-tpng"}
	if dark {
		args = append(args, "-darkmode")
	}
	return args
}

func mmdcArgs(dark bool, outPath string) []string {
	args := []string{"-i", "-", "-o", outPath, "-e", "png", "-s", "2"}
	if dark {
		args = append(args, "-t", "dark")
	}
	return args
}

// isDarkBG reports whether the terminal background (Caps.BG, from OSC 11) is
// dark, by ITU-R BT.709 relative luminance. Unknown background counts as
// light so tools keep their defaults.
func isDarkBG(bg *[3]uint8) bool {
	if bg == nil {
		return false
	}
	lum := 0.2126*float64(bg[0]) + 0.7152*float64(bg[1]) + 0.0722*float64(bg[2])
	return lum < 128
}

// renderDiagram renders diagram source text to PNG with the external tool
// for its kind.
func renderDiagram(kind string, data []byte, dark bool, dbg func(string, ...any)) ([]byte, error) {
	var out []byte
	var err error
	switch kind {
	case "dot":
		bin := dotBinary()
		if bin == "" {
			return nil, fmt.Errorf("dot diagrams need Graphviz, which was not found in PATH (install with: brew install graphviz)")
		}
		out, err = runDiagramTool(bin, dotArgs(dark), data, 30*time.Second, dbg)
	case "plantuml":
		bin := plantumlBinary()
		if bin == "" {
			return nil, fmt.Errorf("PlantUML diagrams need plantuml, which was not found in PATH (install with: brew install plantuml)")
		}
		out, err = runDiagramTool(bin, plantumlArgs(dark), data, 30*time.Second, dbg)
	case "mermaid":
		bin := mmdcBinary()
		if bin == "" {
			return nil, fmt.Errorf("Mermaid diagrams need mmdc, which was not found in PATH (install with: npm install -g @mermaid-js/mermaid-cli)")
		}
		out, err = renderMermaid(bin, data, dark, dbg)
	default:
		return nil, fmt.Errorf("unknown diagram type %q (want dot, plantuml or mermaid)", kind)
	}
	if err != nil {
		return nil, err
	}
	if !bytes.HasPrefix(out, []byte("\x89PNG")) {
		return nil, fmt.Errorf("%s produced no PNG output", kind)
	}
	return out, nil
}

// runDiagramTool pipes the source through a stdin→stdout renderer.
func runDiagramTool(bin string, args []string, stdin []byte, timeout time.Duration, dbg func(string, ...any)) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Stdin = bytes.NewReader(stdin)
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	if dbg != nil {
		dbg("rendering diagram: %s %s (%d bytes in)", bin, strings.Join(args, " "), len(stdin))
	}
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(errBuf.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("%s failed: %s", filepath.Base(bin), firstLine(msg))
	}
	return out.Bytes(), nil
}

// renderMermaid writes to a temp file rather than stdout: mmdc's
// puppeteer-managed Chromium logs to the console, and mixing that with PNG
// bytes on one stream is not worth the risk. The 60s timeout absorbs slow
// Chromium startup on first use.
func renderMermaid(bin string, data []byte, dark bool, dbg func(string, ...any)) ([]byte, error) {
	tmp, err := os.CreateTemp("", "imgcat3-*.png")
	if err != nil {
		return nil, err
	}
	tmp.Close()
	defer os.Remove(tmp.Name())
	if _, err := runDiagramTool(bin, mmdcArgs(dark, tmp.Name()), data, 60*time.Second, dbg); err != nil {
		return nil, err
	}
	return os.ReadFile(tmp.Name())
}
