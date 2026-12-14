// Command darts-scoreboard reads the darts scoreboard from an Android TV
// device over adb and publishes it to Home Assistant over MQTT.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/mxkissnr/darts-scoreboard-reader/go/internal/capture"
	"github.com/mxkissnr/darts-scoreboard-reader/go/internal/game"
	"github.com/mxkissnr/darts-scoreboard-reader/go/internal/layout"
	"github.com/mxkissnr/darts-scoreboard-reader/go/internal/mqtt"
	"github.com/mxkissnr/darts-scoreboard-reader/go/internal/ocr"
	"github.com/mxkissnr/darts-scoreboard-reader/go/internal/schedule"
	"github.com/mxkissnr/darts-scoreboard-reader/go/internal/supervisor"
)

var version = "dev"

const focusEvery = 10 * time.Second

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	opts, err := supervisor.LoadOptions("/data/options.json")
	if err != nil {
		slog.Error("options", "err", err)
		os.Exit(1)
	}
	level := slog.LevelInfo
	if opts.DebugLogging {
		level = slog.LevelDebug
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: level})))

	broker, err := supervisor.MQTT(ctx)
	if err != nil {
		slog.Error("mqtt broker", "err", err)
		os.Exit(1)
	}
	pub, err := mqtt.Connect(broker, version)
	if err != nil {
		slog.Error("mqtt connect", "err", err)
		os.Exit(1)
	}
	defer pub.Close()

	addr := opts.ShieldHost
	if !strings.Contains(addr, ":") {
		addr += ":5555"
	}
	if opts.WorldChampionship {
		go worldChampionship(ctx, pub)
	}
	run(ctx, &capture.ADB{Addr: addr}, pub, opts)
}

// worldChampionship publishes the schedule, results and draw of the world
// championship every five minutes while it runs.
func worldChampionship(ctx context.Context, pub *mqtt.Publisher) {
	client := &http.Client{Timeout: 20 * time.Second}
	ua := "darts-scoreboard-reader/" + version + " (https://github.com/mxkissnr/darts-scoreboard-reader)"
	for {
		wait := 5 * time.Minute
		if err := publishWorldChampionship(ctx, pub, client, ua, time.Now()); err != nil {
			slog.Warn("world championship schedule", "err", err)
		} else if schedule.Title(time.Now()) == "" {
			wait = time.Hour
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

// sessionLead is how long before a session it counts as live, so the
// darts mode is on for the walk-ons.
const sessionLead = 10 * time.Minute

func publishWorldChampionship(ctx context.Context, pub *mqtt.Publisher, client *http.Client, ua string, now time.Time) error {
	sched := struct {
		Next        string             `json:"next"`
		SessionLive bool               `json:"session_live"`
		Updated     time.Time          `json:"updated"`
		Source      string             `json:"source"`
		Sessions    []schedule.Session `json:"sessions"`
	}{Updated: now.UTC(), Sessions: []schedule.Session{}}
	draw := struct {
		Updated time.Time                  `json:"updated"`
		Rounds  [][]schedule.Slot          `json:"rounds"`
		Players map[string]schedule.Player `json:"players"`
	}{Updated: now.UTC(), Rounds: [][]schedule.Slot{}, Players: map[string]schedule.Player{}}
	if title := schedule.Title(now); title != "" {
		page, err := schedule.Fetch(ctx, client, ua, title)
		if err != nil {
			return err
		}
		all := schedule.Parse(page)
		sched.Source = "https://en.wikipedia.org/wiki/" + title
		sched.Sessions = schedule.Window(all, now, 8)
		sched.SessionLive = schedule.Live(all, now, sessionLead)
		for _, s := range all {
			if s.Start.After(now) {
				sched.Next = s.Start.Format(time.RFC3339)
				break
			}
		}
		if r := schedule.ParseBracket(page); r != nil {
			draw.Rounds = r
		}
		if p := schedule.ParsePlayers(page); p != nil {
			draw.Players = p
		}
		slog.Debug("world championship", "sessions", len(all), "draw", len(draw.Rounds))
	}
	if b, err := json.Marshal(sched); err == nil {
		pub.Schedule(b)
	}
	if b, err := json.Marshal(draw); err == nil {
		pub.Bracket(b)
	}
	return nil
}

func run(ctx context.Context, dev *capture.ADB, pub *mqtt.Publisher, opts supervisor.Options) {
	interval := time.Duration(opts.IntervalSeconds * float64(time.Second))
	reader := ocr.NewReader()
	tracker := game.NewTracker()
	var (
		w, h        int
		connected   bool
		active      bool
		lastFocus   time.Time
		lastPayload []byte
		lastErr     string
		// stream is the running screen recording in capture mode
		// "stream", nil otherwise.
		stream *capture.Stream
	)
	stopStream := func() {
		if stream != nil {
			stream.Stop()
			stream = nil
		}
	}
	defer stopStream()
	logErr := func(msg string, err error) {
		// Repeat the same error only at debug level so a TV that is off
		// does not flood the log.
		if s := msg + err.Error(); s != lastErr {
			slog.Warn(msg, "err", err)
			lastErr = s
		} else {
			slog.Debug(msg, "err", err)
		}
	}
	publish := func(overlay bool) {
		p := mqtt.StatePayload(tracker.S, overlay)
		if !bytes.Equal(p, lastPayload) {
			pub.State(p)
			lastPayload = p
		}
	}

	for {
		select {
		case <-ctx.Done():
			return
		default:
		}
		wait := interval
		switch {
		case !connected:
			stopStream()
			if err := dev.Connect(ctx); err != nil {
				logErr("adb connect", err)
				wait = 30 * time.Second
				break
			}
			var err error
			if w, h, err = dev.Probe(ctx); err != nil {
				logErr("screen probe", err)
				wait = 30 * time.Second
				break
			}
			connected, lastErr = true, ""
			slog.Info("connected to TV", "addr", dev.Addr, "screen", [2]int{w, h})
		case time.Since(lastFocus) > focusEvery:
			app, err := dev.FocusedApp(ctx)
			if err != nil {
				logErr("focus check", err)
				connected = false
				break
			}
			lastFocus = time.Now()
			now := slices.Contains(opts.Apps, app)
			if now != active {
				slog.Info("watching", "app", app, "active", now)
				active = now
				if !active {
					stopStream()
					tracker.Off()
					publish(false)
				}
			}
			wait = 0
		case active:
			start := time.Now()
			band := layout.Scale(layout.Band, w, h)
			var (
				img    *image.RGBA
				fw, fh = w, h
				err    error
			)
			if opts.CaptureMode == "stream" {
				if stream == nil {
					stream = dev.StartStream(ctx, w, h, band.Min.Y, band.Max.Y)
				}
				img, err = stream.Next(ctx)
				fw, fh = stream.W, stream.H
			} else {
				img, err = dev.Band(ctx, band.Min.Y, band.Max.Y)
			}
			if err != nil {
				logErr("capture", err)
				connected = false
				break
			}
			reading, overlay, err := reader.Frame(ctx, img, fw, fh)
			if err != nil {
				logErr("ocr", err)
				break
			}
			for _, e := range tracker.Update(reading) {
				slog.Info("event", "type", e.Type, "player", e.Player, "value", e.Value)
				pub.Event(e)
			}
			publish(overlay)
			slog.Debug("frame", "overlay", overlay, "scores", tracker.S.Scores, "took", time.Since(start).Round(time.Millisecond))
			// The interval runs from the start of the frame, so slow OCR
			// does not add to it.
			wait = max(0, interval-time.Since(start))
		default:
			wait = focusEvery
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}
