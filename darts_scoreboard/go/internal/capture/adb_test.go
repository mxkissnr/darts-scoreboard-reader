package capture

import (
	"encoding/binary"
	"testing"
)

func TestParseFocus(t *testing.T) {
	got := parseFocus("  mCurrentFocus=Window{1e4241 u0 com.zattoo.player/com.utv.MainActivity}\n")
	if got != "com.zattoo.player" {
		t.Fatalf("got %q", got)
	}
	if got := parseFocus("mCurrentFocus=null"); got != "" {
		t.Fatalf("got %q", got)
	}
}

func header(w, h, f uint32, n int) []byte {
	b := make([]byte, n)
	binary.LittleEndian.PutUint32(b[0:], w)
	binary.LittleEndian.PutUint32(b[4:], h)
	binary.LittleEndian.PutUint32(b[8:], f)
	return b
}

func TestParseHeader(t *testing.T) {
	// Shield, Android 11: 16-byte header with colour space.
	w, h, hdr, err := parseHeader(header(3840, 2160, 1, 16), 16+3840*2160*4)
	if err != nil || w != 3840 || h != 2160 || hdr != 16 {
		t.Fatalf("got %d %d %d %v", w, h, hdr, err)
	}
	if _, _, _, err := parseHeader(header(3840, 2160, 4, 16), 16+3840*2160*4); err == nil {
		t.Fatal("RGB_565 must be rejected")
	}
	if _, _, _, err := parseHeader(header(3840, 2160, 1, 16), 100); err == nil {
		t.Fatal("wrong total length must be rejected")
	}
}
