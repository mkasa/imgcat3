package main

import (
	"strings"
	"testing"
)

func TestWrapTmux(t *testing.T) {
	got := string(wrapTmux([]byte("\x1b_Ga=q\x1b\\")))
	want := "\x1bPtmux;\x1b\x1b_Ga=q\x1b\x1b\\\x1b\\"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	// The framing terminator must be a single (undoubled) ESC.
	if !strings.HasSuffix(got, "\\\x1b\\") {
		t.Errorf("bad terminator: %q", got)
	}
}

func TestDetectTmuxEnv(t *testing.T) {
	env := func(m map[string]string) func(string) string {
		return func(k string) string { return m[k] }
	}
	cases := []struct {
		env  map[string]string
		want bool
	}{
		{map[string]string{"TMUX": "/tmp/tmux-501/default,123,0"}, true},
		{map[string]string{"TERM": "tmux-256color"}, true},
		{map[string]string{"TERM": "screen-256color"}, true},
		{map[string]string{"TERM": "xterm-256color"}, false},
		{map[string]string{}, false},
	}
	for _, c := range cases {
		if got := detectTmuxEnv(env(c.env)); got != c.want {
			t.Errorf("env %v: got %v, want %v", c.env, got, c.want)
		}
	}
}
