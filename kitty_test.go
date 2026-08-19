package main

import (
	"bytes"
	"encoding/base64"
	"strings"
	"testing"
)

func TestKittyEscape(t *testing.T) {
	got := string(kittyEscape("a=q,i=1", "AAAA"))
	if got != "\x1b_Ga=q,i=1;AAAA\x1b\\" {
		t.Errorf("got %q", got)
	}
	got = string(kittyEscape("a=d", ""))
	if got != "\x1b_Ga=d\x1b\\" {
		t.Errorf("payload-less escape: got %q", got)
	}
}

func TestKittyDirectEscapesSingleChunk(t *testing.T) {
	escs := kittyDirectEscapes("a=T,i=7,f=100", []byte("hello"))
	if len(escs) != 1 {
		t.Fatalf("got %d chunks, want 1", len(escs))
	}
	got := string(escs[0])
	if strings.Contains(got, "m=") {
		t.Errorf("single chunk must not carry m=: %q", got)
	}
	if !strings.HasPrefix(got, "\x1b_Ga=T,i=7,f=100;") {
		t.Errorf("bad prefix: %q", got)
	}
}

func TestKittyDirectEscapesChunking(t *testing.T) {
	data := bytes.Repeat([]byte{0xAB}, 10000) // base64 length 13336 -> 4 chunks
	escs := kittyDirectEscapes("a=T,i=9,f=100", data)
	if len(escs) != 4 {
		t.Fatalf("got %d chunks, want 4", len(escs))
	}
	var joined []byte
	for i, esc := range escs {
		s := string(esc)
		if !strings.HasPrefix(s, "\x1b_G") || !strings.HasSuffix(s, "\x1b\\") {
			t.Fatalf("chunk %d bad framing: %q", i, s[:20])
		}
		body := s[3 : len(s)-2]
		keys, payload, _ := strings.Cut(body, ";")
		if len(payload) > kittyChunkLimit {
			t.Errorf("chunk %d payload %d bytes > %d", i, len(payload), kittyChunkLimit)
		}
		if len(payload)%4 != 0 {
			t.Errorf("chunk %d payload length %d not a multiple of 4", i, len(payload))
		}
		switch {
		case i == 0:
			if keys != "a=T,i=9,f=100,m=1" {
				t.Errorf("first chunk keys %q", keys)
			}
		case i == len(escs)-1:
			if keys != "m=0" {
				t.Errorf("last chunk keys %q", keys)
			}
		default:
			if keys != "m=1" {
				t.Errorf("middle chunk %d keys %q", i, keys)
			}
		}
		joined = append(joined, payload...)
	}
	decoded, err := base64.StdEncoding.DecodeString(string(joined))
	if err != nil || !bytes.Equal(decoded, data) {
		t.Errorf("reassembled payload does not decode to original data (err=%v)", err)
	}
}

func TestRandomImageID(t *testing.T) {
	for range 1000 {
		id := randomImageID()
		if id == 0 || id > 0xFFFFFF {
			t.Fatalf("id %d out of [1, 2^24-1]", id)
		}
	}
}
