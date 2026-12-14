package capture

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"io"
	"log/slog"
	"os/exec"
	"time"
)

// Stream reads a continuous H.264 screen recording from the device and
// keeps the newest band of rows. It needs no screenshot per frame, so a
// frame is ready as soon as it is decoded instead of after a 0.6 s
// screencap; the price is decoding the stream on this host.
type Stream struct {
	frames chan *image.RGBA
	errs   chan error
	cancel context.CancelFunc
	// W and H are the recorded size; screen rectangles must be scaled to it.
	W, H int
}

// streamFPS is how many decoded frames per second are passed on; the
// device sends up to 60.
const streamFPS = 10

// StartStream starts recording at no more than 1920x1080 and cuts the rows
// y0..y1 of a w x h screen (scaled to the recording). screenrecord stops
// after three minutes; the recording is restarted until Stop.
func (a *ADB) StartStream(ctx context.Context, w, h, y0, y1 int) *Stream {
	rw, rh := w, h
	if rw > 1920 {
		rw, rh = 1920, h*1920/w
	}
	ctx, cancel := context.WithCancel(ctx)
	s := &Stream{frames: make(chan *image.RGBA, 1), errs: make(chan error, 1), cancel: cancel, W: rw, H: rh}
	by0, by1 := y0*rh/h, y1*rh/h
	go func() {
		for ctx.Err() == nil {
			start := time.Now()
			err := s.record(ctx, a.Addr, by0, by1)
			if ctx.Err() != nil {
				return
			}
			if time.Since(start) < 10*time.Second {
				// Failed early: report it and back off.
				select {
				case s.errs <- err:
				default:
				}
				select {
				case <-ctx.Done():
				case <-time.After(5 * time.Second):
				}
			} else {
				slog.Debug("stream restarted", "after", time.Since(start).Round(time.Second), "err", err)
			}
		}
	}()
	return s
}

func (s *Stream) record(ctx context.Context, addr string, y0, y1 int) error {
	adb := exec.CommandContext(ctx, "adb", "-s", addr, "exec-out",
		fmt.Sprintf("screenrecord --output-format=h264 --size %dx%d --bit-rate 8000000 -", s.W, s.H))
	// -fflags nobuffer must not be set: with it ffmpeg emits no frame
	// from this stream at all.
	ff := exec.CommandContext(ctx, "ffmpeg", "-nostdin", "-loglevel", "error", "-flags", "low_delay",
		"-f", "h264", "-i", "pipe:0",
		"-vf", fmt.Sprintf("crop=%d:%d:0:%d,fps=%d", s.W, y1-y0, y0, streamFPS),
		"-pix_fmt", "rgba", "-f", "rawvideo", "pipe:1")
	var adbErr, ffErr bytes.Buffer
	adb.Stderr, ff.Stderr = &adbErr, &ffErr
	pipe, err := adb.StdoutPipe()
	if err != nil {
		return err
	}
	ff.Stdin = pipe
	out, err := ff.StdoutPipe()
	if err != nil {
		return err
	}
	if err := adb.Start(); err != nil {
		return err
	}
	defer func() { _ = adb.Process.Kill(); _ = adb.Wait() }()
	if err := ff.Start(); err != nil {
		return err
	}
	defer func() { _ = ff.Process.Kill(); _ = ff.Wait() }()

	stride := s.W * 4
	n := (y1 - y0) * stride
	got := 0
	for {
		buf := make([]byte, n)
		if _, err := io.ReadFull(out, buf); err != nil {
			if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
				if got == 0 {
					return fmt.Errorf("stream: no frames: %s", lastLine(adbErr.String()+"\n"+ffErr.String()))
				}
				return nil
			}
			return err
		}
		got++
		for i := 3; i < n; i += 4 {
			buf[i] = 0xff
		}
		img := &image.RGBA{Pix: buf, Stride: stride, Rect: image.Rect(0, y0, s.W, y1)}
		// Keep only the newest frame.
		select {
		case <-s.frames:
		default:
		}
		s.frames <- img
	}
}

// Next returns the newest frame not returned before, waiting up to 10 s.
func (s *Stream) Next(ctx context.Context) (*image.RGBA, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case img := <-s.frames:
		return img, nil
	case err := <-s.errs:
		return nil, err
	case <-time.After(10 * time.Second):
		return nil, errors.New("stream: no frame for 10 s")
	}
}

// Stop ends the recording.
func (s *Stream) Stop() { s.cancel() }
