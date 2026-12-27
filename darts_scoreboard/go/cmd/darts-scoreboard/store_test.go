package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mxkissnr/darts-scoreboard-reader/go/internal/game"
)

func TestArchiveKeepsNewestAndSurvivesRestart(t *testing.T) {
	tr := game.NewTracker()
	tr.S.Names = [2]string{"Littler", "Price"}
	tr.S.Legs = [2]int{6, 3}
	a := &archive{}
	for i := range archiveMax + 2 {
		tr.S.Legs[1] = i
		a.add(newMatchReport(tr, "Littler", time.Now()))
	}
	path := filepath.Join(t.TempDir(), "m.json")
	saveJSON(path, a)
	var back archive
	if !loadJSON(path, &back) || len(back.Matches) != archiveMax || back.Matches[0].Title != "Littler 6:11 Price" {
		t.Errorf("read back %d matches: %+v", len(back.Matches), back.Matches)
	}
	if err := os.WriteFile(path, []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	if loadJSON(path, &back) || len(back.Matches) != archiveMax {
		t.Error("a broken file changed the value")
	}
}

func TestPercentKeepsTheEndsForDecidedMatches(t *testing.T) {
	for c, want := range map[float64]int{0: 0, 0.001: 1, 0.5: 50, 0.999: 99, 1: 100} {
		if got := percent(c); got != want {
			t.Errorf("percent(%v) = %d, want %d", c, got, want)
		}
	}
}
