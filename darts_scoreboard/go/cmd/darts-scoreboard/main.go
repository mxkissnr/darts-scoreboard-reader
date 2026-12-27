// Command darts-scoreboard reads the darts scoreboard from an Android TV
// device over adb and publishes it to Home Assistant over MQTT.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"log/slog"
	"math"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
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

// players is what the world championship page says about its players:
// names for correcting misread names, and country codes by full name.
type players struct {
	names     []string
	countries map[string]string
}

// logoEvery is how often the broadcaster's logo is checked: a separate
// screencap of a few rows, too slow for every frame.
const logoEvery = 2 * time.Second

// slowFrame is the frame time above which the debug log names the fields
// that went to tesseract (most frames take 1 to 2 ms).
const slowFrame = 50 * time.Millisecond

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
	// roster holds the qualifiers' names and countries.
	var roster atomic.Pointer[players]
	if opts.WorldChampionship {
		go worldChampionship(ctx, pub, &roster, opts.Favorites)
	}
	run(ctx, &capture.ADB{Addr: addr}, pub, opts, &roster)
}

// worldChampionship publishes the schedule, results and draw of the world
// championship every five minutes while it runs.
func worldChampionship(ctx context.Context, pub *mqtt.Publisher, roster *atomic.Pointer[players], favorites []string) {
	client := &http.Client{Timeout: 20 * time.Second}
	ua := "darts-scoreboard-reader/" + version + " (https://github.com/mxkissnr/darts-scoreboard-reader)"
	for {
		wait := 5 * time.Minute
		if err := publishWorldChampionship(ctx, pub, client, ua, time.Now(), roster, favorites); err != nil {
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

func publishWorldChampionship(ctx context.Context, pub *mqtt.Publisher, client *http.Client, ua string, now time.Time,
	roster *atomic.Pointer[players], favorites []string) error {
	sched := struct {
		Next         string             `json:"next"`
		SessionLive  bool               `json:"session_live"`
		FavoriteNext *schedule.Upcoming `json:"favorite_next"`
		Updated      time.Time          `json:"updated"`
		Source       string             `json:"source"`
		Sessions     []schedule.Session `json:"sessions"`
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
		if len(favorites) > 0 {
			sched.FavoriteNext = schedule.NextFor(all, now, func(n string) bool { return game.IsFavorite(n, favorites) })
		}
		known := players{names: make([]string, 0, len(draw.Players)+128), countries: make(map[string]string, len(draw.Players))}
		for n, p := range draw.Players {
			known.names = append(known.names, n)
			if p.Country != "" {
				known.countries[n] = p.Country
			}
		}
		if len(draw.Rounds) > 0 {
			for _, s := range draw.Rounds[0] {
				if s.Name != "" {
					known.names = append(known.names, s.Name)
				}
			}
		}
		roster.Store(&known)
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

func run(ctx context.Context, dev *capture.ADB, pub *mqtt.Publisher, opts supervisor.Options, roster *atomic.Pointer[players]) {
	interval := time.Duration(opts.IntervalSeconds * float64(time.Second))
	reader := ocr.NewReader()
	tracker := game.NewTracker()
	tour := &game.Tournament{}
	loadJSON(tournamentFile, tour)
	publishTournament(pub, tour)
	arch := &archive{Matches: []matchReport{}}
	loadJSON(matchesFile, arch)
	arch.publish(pub)
	var snap game.Snapshot
	if loadJSON(snapshotFile, &snap) {
		tracker.Resume(snap)
	}
	var snapAt time.Time
	saveSnapshot := func() {
		if s, ok := tracker.Snapshot(); ok {
			saveJSON(snapshotFile, s)
		}
		snapAt = time.Now()
	}
	defer saveSnapshot()
	diag := diagnostics{since: time.Now()}
	var debug *debugCapture
	if opts.DebugCapture {
		debug = newDebugCapture(debugDir)
	}
	var (
		w, h      int
		connected bool
		active    bool
		lastFocus time.Time
		lastLogo  time.Time
		// logo carries the result of a logo check, which runs beside the
		// frames: its own screenshot takes about 250 ms.
		logo        = make(chan bool, 1)
		logoBusy    atomic.Bool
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
		var chance *int
		if c, ok := tracker.WinChance(); ok {
			pct := percent(c)
			chance = &pct
		}
		p := mqtt.StatePayload(tracker.S, overlay, chance)
		if !bytes.Equal(p, lastPayload) {
			pub.State(p)
			lastPayload = p
			if time.Since(snapAt) > snapshotEvery {
				saveSnapshot()
			}
		}
	}

	// lastSeen is when the scoreboard was last on screen or the watched app
	// came to the front; missing says its absence since then was reported.
	var lastSeen time.Time
	var missing bool
	var lastCaption [2]string // for the debug log of captions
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
				lastSeen, missing = time.Now(), false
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
			captured := time.Since(start)
			reading, overlay, err := reader.Frame(ctx, img, fw, fh)
			ran := reader.TakeTesseractFields()
			ocrTook := time.Since(start) - captured
			if err != nil {
				logErr("ocr", err)
				break
			}
			select {
			case shown := <-logo:
				reading.Logo = &shown
			default:
			}
			if time.Since(lastLogo) >= logoEvery && logoBusy.CompareAndSwap(false, true) {
				lastLogo = time.Now()
				lb := layout.Scale(layout.LogoBar, w, h)
				go func(w, h int) {
					defer logoBusy.Store(false)
					li, err := dev.Band(ctx, lb.Min.Y, lb.Max.Y)
					if err != nil {
						slog.Debug("logo check", "err", err)
						return
					}
					select {
					case logo <- ocr.LogoShown(li, w, h):
					default: // an older result is still waiting
					}
				}(w, h)
			}
			if overlay {
				lastSeen, missing = time.Now(), false
			} else if !missing && time.Since(lastSeen) > missingAfter {
				missing = true
				name, num := ocr.Panels(img, fw, fh)
				slog.Info("no scoreboard found", "for", missingAfter, "name_panel", name, "number_panel", num)
				if debug != nil {
					debug.save(img, "missing")
				}
			}
			known := roster.Load()
			if known != nil {
				for p := range reading.Names {
					reading.Names[p] = game.MatchName(reading.Names[p], known.names)
				}
			}
			// Every new caption over a player's numbers goes to the debug log,
			// and its frame is saved, to see how words like "SET WIN" are read.
			for p, c := range reading.Caption {
				if c != lastCaption[p] && c != "" {
					slog.Debug("caption", "player", p, "text", c)
					if debug != nil && c != game.BreakOfThrow {
						debug.save(img, "caption")
					}
				}
				lastCaption[p] = c
			}
			events := tracker.Update(reading)
			superseded := game.Superseded(events)
			for i, e := range events {
				e.Favorite = game.IsFavorite(e.Player, opts.Favorites)
				if known != nil {
					e.Country = game.EventCountry(e, known.countries)
				}
				slog.Info("event", "type", e.Type, "player", e.Player, "value", e.Value)
				if !superseded[i] {
					pub.Event(e)
				}
				if e.Type == game.EvMatchWon {
					arch.add(newMatchReport(tracker, e.Player, time.Now()))
					saveJSON(matchesFile, arch)
					arch.publish(pub)
				}
				if tour.Add(schedule.Title(time.Now()), e) {
					saveJSON(tournamentFile, tour)
					publishTournament(pub, tour)
				}
			}
			diag.frame(time.Since(start), tracker.Rejected)
			if tracker.Rejected && debug != nil {
				debug.save(img, "rejected")
			}
			publish(overlay)
			slog.Debug("frame", "overlay", overlay, "scores", tracker.S.Scores, "took", time.Since(start).Round(time.Millisecond))
			if took := time.Since(start); took > slowFrame {
				slog.Debug("slow frame", "took", took.Round(time.Millisecond), "capture", captured.Round(time.Millisecond),
					"ocr", ocrTook.Round(time.Millisecond), "tesseract", ran)
			}
			// The interval runs from the start of the frame, so slow OCR
			// does not add to it.
			wait = max(0, interval-time.Since(start))
		default:
			wait = focusEvery
		}
		if time.Since(diag.since) >= diagEvery {
			diag.publish(pub, connected)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

// missingAfter is how long a watched app shows no scoreboard before one log
// line and debug capture say so: a changed graphic or picture would
// otherwise look like a long break.
const missingAfter = 5 * time.Minute

// diagEvery is how often the diagnostic entities are updated.
const diagEvery = 30 * time.Second

// diagnostics collects frame statistics between two publishes.
type diagnostics struct {
	since            time.Time
	frames, rejected int
	took             time.Duration
}

func (d *diagnostics) frame(took time.Duration, rejected bool) {
	d.frames++
	d.took += took
	if rejected {
		d.rejected++
	}
}

func (d *diagnostics) publish(pub *mqtt.Publisher, connected bool) {
	payload := struct {
		Connected   bool     `json:"connected"`
		FrameMS     *int     `json:"frame_ms"`
		RejectedPct *float64 `json:"rejected_pct"`
	}{Connected: connected}
	if d.frames > 0 {
		ms := int((d.took / time.Duration(d.frames)).Milliseconds())
		pct := math.Round(float64(d.rejected)*1000/float64(d.frames)) / 10
		payload.FrameMS, payload.RejectedPct = &ms, &pct
	}
	if b, err := json.Marshal(payload); err == nil {
		pub.Diagnostics(b)
	}
	*d = diagnostics{since: time.Now()}
}

func publishTournament(pub *mqtt.Publisher, t *game.Tournament) {
	if b, err := json.Marshal(t); err == nil {
		pub.Tournament(b)
	}
}

// debugDir is the app's own folder in the Home Assistant config
// (addon_configs/<slug>/debug on the host).
const debugDir = "/config/debug"

// debugCapture saves the captured band of frames whose reading was
// rejected, that show a new caption or that miss the scoreboard for long, at
// most one every ten seconds. It keeps the newest debugMax files.
type debugCapture struct {
	dir  string
	last time.Time
}

const debugMax = 200

func newDebugCapture(dir string) *debugCapture {
	return &debugCapture{dir: dir}
}

// prune deletes the oldest captures until fewer than debugMax are left. The
// names end in the time, after the kind.
func (d *debugCapture) prune() {
	files, _ := filepath.Glob(filepath.Join(d.dir, "*-????????-??????.png"))
	stamp := func(f string) string { return f[len(f)-len("20060102-150405.png"):] }
	slices.SortFunc(files, func(a, b string) int { return strings.Compare(stamp(a), stamp(b)) })
	for len(files) >= debugMax {
		if err := os.Remove(files[0]); err != nil {
			slog.Warn("debug capture", "err", err)
		}
		files = files[1:]
	}
}

func (d *debugCapture) save(img *image.RGBA, kind string) {
	if img == nil || time.Since(d.last) < 10*time.Second {
		return
	}
	d.prune()
	d.last = time.Now()
	name := filepath.Join(d.dir, fmt.Sprintf("%s-%s.png", kind, d.last.Format("20060102-150405")))
	f, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		slog.Warn("debug capture", "err", err)
		return
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		slog.Warn("debug capture", "err", err)
		return
	}
	slog.Info("debug capture saved", "file", name)
}
