package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"math"
	"os"
	"time"

	"github.com/mxkissnr/darts-scoreboard-reader/go/internal/game"
	"github.com/mxkissnr/darts-scoreboard-reader/go/internal/mqtt"
)

// Files that survive a restart.
const (
	tournamentFile = "/data/tournament.json"
	matchesFile    = "/data/matches.json"
	snapshotFile   = "/data/match.json"
)

// snapshotEvery is the least time between two saves of the running match.
const snapshotEvery = 10 * time.Second

// loadJSON fills v from a file and reports whether it did. A broken file is
// logged and leaves v as it was.
func loadJSON[T any](path string, v *T) bool {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false
	}
	var got T
	if err == nil {
		err = json.Unmarshal(b, &got)
	}
	if err != nil {
		slog.Warn("load", "file", path, "err", err)
		return false
	}
	*v = got
	return true
}

func saveJSON(path string, v any) {
	b, err := json.Marshal(v)
	if err == nil {
		tmp := path + ".tmp"
		if err = os.WriteFile(tmp, b, 0o600); err == nil {
			err = os.Rename(tmp, path)
		}
	}
	if err != nil {
		slog.Warn("save", "file", path, "err", err)
	}
}

// archiveMax is how many finished matches are kept.
const archiveMax = 10

// archive holds the matches seen to the end, newest first.
type archive struct {
	Matches []matchReport `json:"matches"`
}

type matchReport struct {
	Title   string          `json:"title"` // "Littler 4:1 Price"
	Ended   time.Time       `json:"ended"`
	Winner  string          `json:"winner"`
	Players [2]playerReport `json:"players"`
}

type playerReport struct {
	Name         string  `json:"name"`
	Score        int     `json:"score"` // sets, or legs in a match without sets
	Average      float64 `json:"average"`
	First9       float64 `json:"first9"`
	Count180     int     `json:"count_180"`
	Count140     int     `json:"count_140"`
	Count100     int     `json:"count_100"`
	HighCheckout int     `json:"high_checkout"`
}

func newMatchReport(t *game.Tracker, winner string, now time.Time) matchReport {
	s, score := t.S, t.MatchScore()
	r := matchReport{Ended: now.UTC(), Winner: winner,
		Title: fmt.Sprintf("%s %d:%d %s", s.Names[0], score[0], score[1], s.Names[1])}
	round := func(f float64) float64 { return math.Round(f*10) / 10 }
	for p := range r.Players {
		r.Players[p] = playerReport{s.Names[p], score[p], round(s.Average(p)), round(s.First9(p)),
			s.Count180[p], s.Count140[p], s.Count100[p], s.HighCheckout[p]}
	}
	return r
}

func (a *archive) add(r matchReport) {
	a.Matches = append([]matchReport{r}, a.Matches...)
	a.Matches = a.Matches[:min(len(a.Matches), archiveMax)]
}

func (a *archive) publish(pub *mqtt.Publisher) {
	if b, err := json.Marshal(a); err == nil {
		pub.Matches(b)
	}
}

// percent rounds a win chance; 0 and 100 are kept for a decided match.
func percent(c float64) int {
	switch {
	case c <= 0:
		return 0
	case c >= 1:
		return 100
	}
	return min(99, max(1, int(math.Round(c*100))))
}
