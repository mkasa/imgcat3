package main

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"image"
)

// kittyChunkLimit is the spec maximum for one chunk of base64 payload. It
// also keeps each tmux-passthrough sequence comfortably inside tmux's input
// buffer limits.
const kittyChunkLimit = 4096

// kittyQuerySentinel is the image ID used for capability probes (a=q).
const kittyQuerySentinel = "4294967295"

// randomImageID returns a uniform random ID in [1, 2^24-1]. A random ID from
// the full 24-bit space makes cross-pane collisions in tmux vanishingly
// unlikely, so pane switches re-render the correct images. The 24-bit ceiling
// is deliberate: the placeholder foreground color carries exactly 24 bits.
func randomImageID() uint32 {
	var b [3]byte
	for {
		if _, err := rand.Read(b[:]); err != nil {
			panic(err) // crypto/rand read from the OS never fails in practice
		}
		id := uint32(b[0])<<16 | uint32(b[1])<<8 | uint32(b[2])
		if id != 0 {
			return id
		}
	}
}

// kittyEscape builds one APC escape: ESC _ G <keys> ; <payload> ESC \ .
func kittyEscape(keys, payload string) []byte {
	out := make([]byte, 0, len(keys)+len(payload)+8)
	out = append(out, "\x1b_G"...)
	out = append(out, keys...)
	if payload != "" {
		out = append(out, ';')
		out = append(out, payload...)
	}
	return append(out, 0x1b, '\\')
}

// kittyDirectEscapes encodes data as base64 and splits it into chunked APC
// escapes: control keys and m=1 on the first chunk, bare m=1 on middle
// chunks, m=0 on the last. Slicing the encoded string at 4096-byte
// boundaries keeps every chunk a multiple of 4 as the spec requires.
func kittyDirectEscapes(keys string, data []byte) [][]byte {
	b64 := base64.StdEncoding.EncodeToString(data)
	if len(b64) <= kittyChunkLimit {
		return [][]byte{kittyEscape(keys, b64)}
	}
	var out [][]byte
	for i := 0; i < len(b64); i += kittyChunkLimit {
		end := min(i+kittyChunkLimit, len(b64))
		switch {
		case i == 0:
			out = append(out, kittyEscape(keys+",m=1", b64[i:end]))
		case end == len(b64):
			out = append(out, kittyEscape("m=0", b64[i:end]))
		default:
			out = append(out, kittyEscape("m=1", b64[i:end]))
		}
	}
	return out
}

// kittyProbeEscape is the KGP support query: a=q transmits a 1×1 RGB pixel
// that is never stored or displayed and always elicits an OK/error response.
func kittyProbeEscape() []byte {
	return kittyEscape("i="+kittyQuerySentinel+",s=1,v=1,a=q,t=d,f=24", "AAAA")
}

// kittyShmProbeEscape queries shared-memory transmission with a real shm
// object: an OK reply proves both t=s support and that the terminal runs on
// this host (the only reliable way to know).
func kittyShmProbeEscape(shmName string) []byte {
	keys := "i=" + kittyQuerySentinel + ",s=1,v=1,a=q,t=s,f=24,S=3"
	return kittyEscape(keys, base64.StdEncoding.EncodeToString([]byte(shmName)))
}

// displayKitty renders via KGP in any of its three variants.
func (r *renderer) displayKitty(img image.Image, data []byte, format string, cols, rows int) error {
	if capped := capImageSize(img); capped != img {
		// The image was downscaled; the original encoded bytes no longer
		// match, so force a PNG re-encode below.
		img, format = capped, ""
	}
	id := randomImageID()
	virtual := r.caps.Protocol != ProtoKittyClassic
	if virtual {
		cols = min(cols, maxPlaceholderCells)
		rows = min(rows, maxPlaceholderCells)
	}
	quiet := "2"
	if r.debug != nil {
		quiet = "1" // keep OK suppressed but let errors through for diagnosis
	}
	common := fmt.Sprintf("a=T,i=%d,c=%d,r=%d,q=%s", id, cols, rows, quiet)
	if virtual {
		common += ",U=1"
	}

	sent := false
	if r.caps.Protocol == ProtoKittyShm {
		if err := r.kittyTransmitShm(img, common); err == nil {
			sent = true
		} else {
			r.dbgf("shm transmission failed (%v); falling back to direct", err)
		}
	}
	if !sent {
		payload := data
		if format != "png" {
			var err error
			if payload, err = encodePNG(img); err != nil {
				return err
			}
		}
		for _, esc := range kittyDirectEscapes(common+",t=d,f=100", payload) {
			if err := r.emitEscape(esc); err != nil {
				return err
			}
		}
	}

	if virtual {
		return writePlaceholders(r.out, id, cols, rows)
	}
	// Classic placement: the terminal draws at the cursor and advances it.
	_, err := r.out.WriteString("\n")
	return err
}

// kittyTransmitShm writes raw non-premultiplied RGBA pixels into a POSIX
// shared memory object and sends a single (unchunked) escape naming it.
// Per the kitty spec the terminal unlinks the object after reading it, so
// we must not unlink on the success path (the terminal may not have mapped
// it yet); we only unlink ourselves when transmission fails.
func (r *renderer) kittyTransmitShm(img image.Image, common string) error {
	n := toNRGBA(img)
	w, h := n.Rect.Dx(), n.Rect.Dy()
	name, err := newShmName()
	if err != nil {
		return err
	}
	if err := shmCreate(name, n.Pix); err != nil {
		return err
	}
	keys := fmt.Sprintf("%s,t=s,f=32,s=%d,v=%d,S=%d", common, w, h, len(n.Pix))
	esc := kittyEscape(keys, base64.StdEncoding.EncodeToString([]byte(name)))
	if err := r.emitEscape(esc); err != nil {
		_ = shmUnlink(name)
		return err
	}
	return nil
}

// newShmName returns a fresh POSIX shm object name. Kept short because
// macOS limits shm names to about 31 bytes (SHM_NAME_MAX).
func newShmName() (string, error) {
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return fmt.Sprintf("/ic3-%x", b), nil
}
