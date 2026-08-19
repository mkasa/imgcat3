package main

import "testing"

func TestScanResponses(t *testing.T) {
	// APC + DA1 in one buffer, with leading garbage.
	buf := []byte("junk\x1b_Gi=4294967295;OK\x1b\\\x1b[?64;1;2;4;9c")
	resps, rest := scanResponses(buf)
	if len(rest) != 0 {
		t.Errorf("unexpected tail %q", rest)
	}
	if len(resps) != 2 {
		t.Fatalf("got %d responses, want 2: %+v", len(resps), resps)
	}
	if resps[0].kind != 'A' || resps[0].body != "Gi=4294967295;OK" {
		t.Errorf("APC: %+v", resps[0])
	}
	if resps[1].kind != 'C' || resps[1].body != "?64;1;2;4;9c" {
		t.Errorf("CSI: %+v", resps[1])
	}
	if !hasKGPOK(resps) || !hasDA1(resps) || !parseDA1Sixel(resps) {
		t.Errorf("classification failed: kgp=%v da1=%v sixel=%v", hasKGPOK(resps), hasDA1(resps), parseDA1Sixel(resps))
	}
}

func TestScanResponsesPartial(t *testing.T) {
	buf := []byte("\x1b_Gi=1;EBADF:err\x1b\\\x1b[?6")
	resps, rest := scanResponses(buf)
	if len(resps) != 1 || resps[0].kind != 'A' {
		t.Fatalf("got %+v", resps)
	}
	if hasKGPOK(resps) {
		t.Error("error response classified as OK")
	}
	if string(rest) != "\x1b[?6" {
		t.Errorf("tail %q", rest)
	}
	// Feeding the completed buffer yields the CSI.
	resps, rest = scanResponses(append(rest, []byte("2;4c")...))
	if len(rest) != 0 || len(resps) != 1 || resps[0].body != "?62;4c" {
		t.Errorf("continuation failed: %+v tail=%q", resps, rest)
	}
}

func TestScanResponsesOSCBel(t *testing.T) {
	resps, rest := scanResponses([]byte("\x1b]11;rgb:1c1c/1c1c/1c1c\x07"))
	if len(rest) != 0 || len(resps) != 1 || resps[0].kind != 'O' {
		t.Errorf("got %+v tail=%q", resps, rest)
	}
}

func TestParseDA1NoSixel(t *testing.T) {
	resps, _ := scanResponses([]byte("\x1b[?62;22;40c"))
	if parseDA1Sixel(resps) {
		t.Error("param 40 misread as 4")
	}
	if !hasDA1(resps) {
		t.Error("DA1 not recognized")
	}
}

func TestParseCellSize(t *testing.T) {
	resps, _ := scanResponses([]byte("\x1b[6;20;10t"))
	if cw, ch := parseCellSize(resps, 80, 24); cw != 10 || ch != 20 {
		t.Errorf("CSI 16t: got %dx%d, want 10x20", cw, ch)
	}
	resps, _ = scanResponses([]byte("\x1b[4;480;800t"))
	if cw, ch := parseCellSize(resps, 80, 24); cw != 10 || ch != 20 {
		t.Errorf("CSI 14t: got %dx%d, want 10x20", cw, ch)
	}
	// 16t wins over 14t regardless of order.
	resps, _ = scanResponses([]byte("\x1b[4;999;999t\x1b[6;20;10t"))
	if cw, ch := parseCellSize(resps, 80, 24); cw != 10 || ch != 20 {
		t.Errorf("precedence: got %dx%d, want 10x20", cw, ch)
	}
}

func TestClassifyEnv(t *testing.T) {
	env := func(m map[string]string) func(string) string {
		return func(k string) string { return m[k] }
	}
	e := classifyEnv(env(map[string]string{"KITTY_WINDOW_ID": "1"}))
	if !e.isKitty {
		t.Error("kitty not detected")
	}
	e = classifyEnv(env(map[string]string{"TERM_PROGRAM": "WezTerm"}))
	if !e.isWezterm {
		t.Error("wezterm not detected")
	}
	e = classifyEnv(env(map[string]string{"TERM_PROGRAM": "ghostty"}))
	if !e.isGhostty {
		t.Error("ghostty not detected")
	}
	e = classifyEnv(env(map[string]string{"LC_TERMINAL": "iTerm2"}))
	if !e.isITerm2 {
		t.Error("iterm2 over ssh not detected")
	}
}

func TestParseProtocol(t *testing.T) {
	for s, want := range map[string]Protocol{
		"auto": ProtoAuto, "kitty-shm": ProtoKittyShm, "kitty": ProtoKittyDirect,
		"kitty-direct": ProtoKittyDirect, "kitty-classic": ProtoKittyClassic,
		"iterm2": ProtoITerm2, "sixel": ProtoSixel,
	} {
		got, err := parseProtocol(s)
		if err != nil || got != want {
			t.Errorf("parseProtocol(%q) = %v, %v", s, got, err)
		}
	}
	if _, err := parseProtocol("bogus"); err == nil {
		t.Error("bogus protocol accepted")
	}
}

func TestParseBGColor(t *testing.T) {
	resps, _ := scanResponses([]byte("\x1b]11;rgb:1c1c/2d2d/3e3e\x07"))
	bg := parseBGColor(resps)
	if bg == nil || bg[0] != 0x1c || bg[1] != 0x2d || bg[2] != 0x3e {
		t.Errorf("got %v, want [1c 2d 3e]", bg)
	}
	// 2-digit channels and ST terminator.
	resps, _ = scanResponses([]byte("\x1b]11;rgb:ff/80/00\x1b\\"))
	bg = parseBGColor(resps)
	if bg == nil || bg[0] != 0xff || bg[1] != 0x80 || bg[2] != 0x00 {
		t.Errorf("got %v, want [ff 80 00]", bg)
	}
	// rgba variant.
	resps, _ = scanResponses([]byte("\x1b]11;rgba:0000/0000/0000/ffff\x07"))
	if bg = parseBGColor(resps); bg == nil || *bg != [3]uint8{0, 0, 0} {
		t.Errorf("rgba variant: got %v", bg)
	}
	if parseBGColor(nil) != nil {
		t.Error("nil responses should yield nil")
	}
}
