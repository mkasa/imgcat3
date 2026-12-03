package main

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"image"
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

func TestImageIDFor(t *testing.T) {
	for _, ppid := range []int{0, 1, 0x1234, 0x7FFFFFFF} {
		for range 1000 {
			id := imageIDFor(ppid)
			if id>>24 != uint32(ppid&0xFF) {
				t.Fatalf("ppid %#x: id %#x high byte %#x, want %#x", ppid, id, id>>24, ppid&0xFF)
			}
			if id&0xFFFFFF == 0 {
				t.Fatalf("ppid %#x: id %#x has zero low 24 bits", ppid, id)
			}
		}
	}
}

func TestKittyTransmitFrames(t *testing.T) {
	var buf bytes.Buffer
	r := &renderer{caps: Caps{Protocol: ProtoKittyDirect}, out: bufio.NewWriter(&buf)}
	anim := &animation{w: 2, h: 2, frames: []animFrame{
		{img: image.NewNRGBA(image.Rect(0, 0, 2, 2)), gapMS: 40},
		{img: image.NewNRGBA(image.Rect(0, 0, 2, 2)), gapMS: 70},
	}}
	if err := r.kittyTransmitFrames(0xBEEF, anim, false, "2"); err != nil {
		t.Fatal(err)
	}
	r.out.Flush()
	s := buf.String()
	frameIdx := strings.Index(s, "a=f,i=48879,z=70,X=1,q=2,t=d,f=100")
	rootGapIdx := strings.Index(s, "\x1b_Ga=a,i=48879,r=1,z=40,q=2\x1b\\")
	startIdx := strings.Index(s, "\x1b_Ga=a,i=48879,s=3,v=1,q=2\x1b\\")
	if frameIdx < 0 || rootGapIdx < 0 || startIdx < 0 {
		t.Fatalf("missing escapes in %q", s)
	}
	// Frames must be transmitted before the animation is started.
	if !(frameIdx < rootGapIdx && rootGapIdx < startIdx) {
		t.Errorf("escape order wrong: frame=%d rootGap=%d start=%d", frameIdx, rootGapIdx, startIdx)
	}
}
