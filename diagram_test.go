package main

import (
	"bytes"
	"image"
	"strings"
	"testing"
)

func TestSniffDiagram(t *testing.T) {
	cases := []struct {
		label string
		name  string
		data  string
		want  string
	}{
		{"ext dot", "a.dot", "anything", "dot"},
		{"ext gv", "a.GV", "anything", "dot"},
		{"ext wins over content", "a.gv", "sequenceDiagram", "dot"},
		{"ext puml", "a.puml", "", "plantuml"},
		{"ext plantuml", "a.plantuml", "", "plantuml"},
		{"ext pu", "a.pu", "", "plantuml"},
		{"ext iuml", "a.iuml", "", "plantuml"},
		{"ext wsd", "a.wsd", "", "plantuml"},
		{"ext mmd", "a.mmd", "", "mermaid"},
		{"ext mermaid", "a.mermaid", "", "mermaid"},
		{"startuml", "-", "@startuml\nA -> B\n@enduml", "plantuml"},
		{"startmindmap w/ comment", "-", "' note\n\n@startmindmap\n* r\n@endmindmap", "plantuml"},
		{"mermaid flowchart", "-", "flowchart LR\n  A --> B", "mermaid"},
		{"mermaid sequence", "-", "%% c\nsequenceDiagram\n  A->>B: hi", "mermaid"},
		{"mermaid frontmatter", "-", "---\ntitle: x\n---\npie\n \"a\": 1", "mermaid"},
		{"mermaid graph TD", "-", "graph TD\n  A-->B", "mermaid"},
		{"mermaid graph LR semi", "-", "graph LR;\n  A-->B", "mermaid"},
		{"dot digraph", "-", "digraph G { a -> b }", "dot"},
		{"dot strict", "-", "strict digraph { a -> b }", "dot"},
		{"dot bare graph", "-", "graph {\n a -- b\n}", "dot"},
		{"dot named graph", "-", "graph mygraph {\n a -- b\n}", "dot"},
		{"dot quoted name", "-", `graph "my graph" { a -- b }`, "dot"},
		{"dot leading comments", "-", "// c\n/* block\n */\n# hash\ndigraph { a }", "dot"},
		{"txt file with dot content", "notes.txt", "digraph { a -> b }", "dot"},
		{"png magic", "-", "\x89PNG\r\n\x1a\n", ""},
		{"nul data", "-", "di\x00graph {", ""},
		{"empty", "-", "", ""},
		{"prose", "-", "the graph of a function", ""},
		{"bare graph no brace", "-", "graph theory notes", ""},
		{"html", "x.html", "<html><body>graph TD</body></html>", ""},
	}
	for _, c := range cases {
		if got := sniffDiagram(c.name, []byte(c.data)); got != c.want {
			t.Errorf("%s: got %q, want %q", c.label, got, c.want)
		}
	}
}

func TestDiagramArgs(t *testing.T) {
	if got := strings.Join(dotArgs(false), " "); got != "-Tpng -Gdpi=150" {
		t.Errorf("dot light: %q", got)
	}
	if l, d := strings.Join(dotArgs(false), " "), strings.Join(dotArgs(true), " "); l != d {
		t.Errorf("dot args must ignore dark mode: %q vs %q", l, d)
	}
	if got := strings.Join(plantumlArgs(false), " "); got != "-pipe -tpng" {
		t.Errorf("plantuml light: %q", got)
	}
	if got := strings.Join(plantumlArgs(true), " "); got != "-pipe -tpng -darkmode" {
		t.Errorf("plantuml dark: %q", got)
	}
	if got := strings.Join(mmdcArgs(false, "/t/o.png"), " "); got != "-i - -o /t/o.png -e png -s 2" {
		t.Errorf("mmdc light: %q", got)
	}
	if got := strings.Join(mmdcArgs(true, "/t/o.png"), " "); got != "-i - -o /t/o.png -e png -s 2 -t dark" {
		t.Errorf("mmdc dark: %q", got)
	}
}

func TestIsDarkBG(t *testing.T) {
	cases := []struct {
		bg   *[3]uint8
		want bool
	}{
		{nil, false},
		{&[3]uint8{0, 0, 0}, true},
		{&[3]uint8{255, 255, 255}, false},
		{&[3]uint8{30, 30, 46}, true},     // Catppuccin Mocha base
		{&[3]uint8{253, 246, 227}, false}, // Solarized light
		{&[3]uint8{40, 44, 52}, true},     // One Dark
	}
	for _, c := range cases {
		if got := isDarkBG(c.bg); got != c.want {
			t.Errorf("isDarkBG(%v) = %v, want %v", c.bg, got, c.want)
		}
	}
}

func TestRenderDiagramDot(t *testing.T) {
	if dotBinary() == "" {
		t.Skip("graphviz not installed")
	}
	png, err := renderDiagram("dot", []byte("digraph { a -> b }"), false, nil)
	if err != nil {
		t.Fatal(err)
	}
	img, format, err := image.Decode(bytes.NewReader(png))
	if err != nil || !strings.Contains(format, "png") {
		t.Fatalf("output not decodable PNG: format=%q err=%v", format, err)
	}
	if b := img.Bounds(); b.Dx() < 10 || b.Dy() < 10 {
		t.Errorf("suspiciously small render: %v", b)
	}
}

func TestRenderDiagramDotSyntaxError(t *testing.T) {
	if dotBinary() == "" {
		t.Skip("graphviz not installed")
	}
	_, err := renderDiagram("dot", []byte("digraph { -> }"), false, nil)
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "syntax") {
		t.Errorf("want syntax error, got %v", err)
	}
}

func TestRenderDiagramPlantUML(t *testing.T) {
	if plantumlBinary() == "" {
		t.Skip("plantuml not installed")
	}
	png, err := renderDiagram("plantuml", []byte("@startuml\nA -> B: hi\n@enduml\n"), false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := image.Decode(bytes.NewReader(png)); err != nil {
		t.Fatalf("output not decodable: %v", err)
	}
}

func TestRenderDiagramMermaid(t *testing.T) {
	if mmdcBinary() == "" {
		t.Skip("mermaid-cli not installed")
	}
	png, err := renderDiagram("mermaid", []byte("graph TD\n A-->B\n"), false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := image.Decode(bytes.NewReader(png)); err != nil {
		t.Fatalf("output not decodable: %v", err)
	}
}

func TestRenderDiagramUnknownKind(t *testing.T) {
	if _, err := renderDiagram("ditaa", nil, false, nil); err == nil {
		t.Error("unknown kind accepted")
	}
}

func TestRenderDiagramMissingTool(t *testing.T) {
	// mermaid-cli is expected to be absent in most CI environments; when it
	// is present, the install-hint path is simply not exercised here.
	if mmdcBinary() != "" {
		t.Skip("mmdc installed; missing-tool path not testable")
	}
	_, err := renderDiagram("mermaid", []byte("graph TD\nA-->B"), false, nil)
	if err == nil || !strings.Contains(err.Error(), "mermaid-cli") {
		t.Errorf("want install hint naming mermaid-cli, got %v", err)
	}
}
