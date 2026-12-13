// Package capture reads screen pixels from an Android TV device over adb.
//
// A full 4K PNG screenshot takes about 7 s on a Shield, almost all of it PNG
// compression. Raw screencap output is uncompressed RGBA after a short
// header, so the device cuts out just the needed rows with tail/head and only
// that band crosses the network (about 0.7 s for 420 rows at 4K).
package capture

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"image"
	"os/exec"
	"strings"
	"time"
)

// ADB talks to one device through the adb client binary.
type ADB struct {
	Addr string // host:port

	w, h, hdr int
}

func (a *ADB) run(ctx context.Context, timeout time.Duration, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var out, errb bytes.Buffer
	cmd := exec.CommandContext(ctx, "adb", args...)
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("adb %s: %w: %s", args[0], err, lastLine(errb.String()))
	}
	return out.Bytes(), nil
}

// Connect opens the network adb connection. The device asks once to allow
// debugging from this key; until then the state is "unauthorized".
func (a *ADB) Connect(ctx context.Context) error {
	out, err := a.run(ctx, 15*time.Second, "connect", a.Addr)
	if err != nil {
		return err
	}
	if !strings.Contains(string(out), "connected") {
		return fmt.Errorf("adb connect: %s", strings.TrimSpace(string(out)))
	}
	state, err := a.run(ctx, 10*time.Second, "-s", a.Addr, "get-state")
	if err != nil {
		return fmt.Errorf("device not ready (confirm the debugging prompt on the TV): %w", err)
	}
	if s := strings.TrimSpace(string(state)); s != "device" {
		return fmt.Errorf("device state %q (confirm the debugging prompt on the TV)", s)
	}
	return nil
}

// FocusedApp returns the package name of the app in front, e.g.
// "com.zattoo.player".
func (a *ADB) FocusedApp(ctx context.Context) (string, error) {
	out, err := a.run(ctx, 10*time.Second, "-s", a.Addr, "shell", "dumpsys window | grep mCurrentFocus")
	if err != nil {
		return "", err
	}
	return parseFocus(string(out)), nil
}

// parseFocus extracts the package from a line like
// "mCurrentFocus=Window{1e4241 u0 com.zattoo.player/com.utv.MainActivity}".
func parseFocus(s string) string {
	for _, f := range strings.Fields(s) {
		if i := strings.IndexByte(f, '/'); i > 0 {
			return f[:i]
		}
	}
	return ""
}

// Probe takes one full raw screenshot to learn the screen size and the
// header length (12 or 16 bytes depending on the Android version).
func (a *ADB) Probe(ctx context.Context) (w, h int, err error) {
	out, err := a.run(ctx, 30*time.Second, "-s", a.Addr, "exec-out", "screencap")
	if err != nil {
		return 0, 0, err
	}
	w, h, hdr, err := parseHeader(out, len(out))
	if err != nil {
		return 0, 0, err
	}
	a.w, a.h, a.hdr = w, h, hdr
	return w, h, nil
}

func parseHeader(b []byte, total int) (w, h, hdr int, err error) {
	if len(b) < 12 {
		return 0, 0, 0, fmt.Errorf("screencap: short output (%d bytes)", len(b))
	}
	w = int(binary.LittleEndian.Uint32(b[0:]))
	h = int(binary.LittleEndian.Uint32(b[4:]))
	format := binary.LittleEndian.Uint32(b[8:])
	if w <= 0 || h <= 0 || w > 8192 || h > 8192 {
		return 0, 0, 0, fmt.Errorf("screencap: implausible size %dx%d", w, h)
	}
	// 1 = RGBA_8888, 2 = RGBX_8888: both four bytes per pixel in R,G,B order.
	if format != 1 && format != 2 {
		return 0, 0, 0, fmt.Errorf("screencap: unsupported pixel format %d", format)
	}
	hdr = total - w*h*4
	if hdr != 12 && hdr != 16 {
		return 0, 0, 0, fmt.Errorf("screencap: unexpected header length %d", hdr)
	}
	return w, h, hdr, nil
}

// Band captures rows y0..y1 (screen coordinates) and returns them as an
// image whose bounds are Rect(0, y0, w, y1), so screen rectangles index it
// directly.
func (a *ADB) Band(ctx context.Context, y0, y1 int) (*image.RGBA, error) {
	if a.w == 0 {
		return nil, fmt.Errorf("capture: Probe must run first")
	}
	if y0 < 0 || y1 > a.h || y0 >= y1 {
		return nil, fmt.Errorf("capture: band %d..%d outside screen height %d", y0, y1, a.h)
	}
	stride := a.w * 4
	off := a.hdr + y0*stride + 1 // tail -c +N is 1-based
	n := (y1 - y0) * stride
	out, err := a.run(ctx, 10*time.Second, "-s", a.Addr, "exec-out",
		fmt.Sprintf("screencap | tail -c +%d | head -c %d", off, n))
	if err != nil {
		return nil, err
	}
	if len(out) != n {
		return nil, fmt.Errorf("capture: got %d bytes, want %d", len(out), n)
	}
	img := &image.RGBA{Pix: out, Stride: stride, Rect: image.Rect(0, y0, a.w, y1)}
	// Force opaque alpha: RGBX frames carry undefined alpha bytes.
	for i := 3; i < len(out); i += 4 {
		out[i] = 0xff
	}
	return img, nil
}

// lastLine keeps adb's final error line; the full output repeats changing
// process ids and would defeat the log de-duplication.
func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}
