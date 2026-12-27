package ocr

import (
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/mxkissnr/darts-scoreboard-reader/go/internal/game"
	"github.com/mxkissnr/darts-scoreboard-reader/go/internal/layout"
)

// Test images are 4K crops: sb_* holds x 2250.. of rows 1640..2060 (the
// scoreboard), t180_* holds x 80.. of the same rows (the 180 tile). They are
// pasted back at their screen position so the real layout is exercised.
const (
	bandY0, bandY1 = 1640, 2060
	sbX, tileX     = 2250, 80
)

func loadPNG(t *testing.T, path string) image.Image {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func band(t *testing.T, sb, tile string) *image.RGBA {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, bandY0, 3840, bandY1))
	for _, p := range []struct {
		path string
		x    int
	}{{sb, sbX}, {tile, tileX}} {
		if _, err := os.Stat(p.path); p.path == "" || err != nil {
			continue // no 180 tile image for this frame
		}
		src := loadPNG(t, p.path)
		r := src.Bounds().Sub(src.Bounds().Min).Add(image.Pt(p.x, bandY0))
		draw.Draw(img, r, src, src.Bounds().Min, draw.Src)
	}
	return img
}

func needTesseract(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("tesseract"); err != nil {
		t.Skip("tesseract not installed")
	}
}

// summary renders a reading compactly for comparison.
// The checkout path is left out of the golden comparison: the test crops
// start at x 2250 and cut off the left part of the path box (x 2080..), so
// paths are covered by TestCheckout instead.
func summary(r game.Reading, overlay, withFinish bool) string {
	n := func(p *int) string {
		if p == nil {
			return "-"
		}
		return fmt.Sprint(*p)
	}
	s := fmt.Sprintf("overlay=%v", overlay)
	if overlay {
		for p := 0; p < 2; p++ {
			s += fmt.Sprintf(" | %s %s/%s/%s", r.Names[p], n(r.Sets[p]), n(r.Legs[p]), n(r.Scores[p]))
			if withFinish {
				s += " [" + r.Finish[p] + "]"
			}
		}
		s += fmt.Sprintf(" | first to %d", firstTo(r.Header))
	}
	if r.TileCount != nil {
		s += fmt.Sprintf(" | tile=%d", *r.TileCount)
	}
	if r.Winner != "" {
		s += " | winner=" + r.Winner
	}
	return s
}

// TestGolden reads testdata/golden.json: frame id -> expected summary. The
// images are crops of TV broadcasts and are not in the repository; the test
// skips without them.
func TestGolden(t *testing.T) {
	needTesseract(t)
	b, err := os.ReadFile("testdata/golden.json")
	if os.IsNotExist(err) {
		t.Skip("no local testdata (broadcast crops are not committed)")
	}
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]string
	if err := json.Unmarshal(b, &want); err != nil {
		t.Fatal(err)
	}
	ids := make([]string, 0, len(want))
	for id := range want {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		t.Run(id, func(t *testing.T) {
			img := band(t, "testdata/sb_"+id+".png", "testdata/t180_"+id+".png")
			rd := NewReader()
			rd.overlaySeen = time.Now() // the banner follows a match: the scoreboard was on screen before
			r, overlay, err := rd.Frame(context.Background(), img, 3840, 2160)
			if err != nil {
				t.Fatal(err)
			}
			if got := summary(r, overlay, false); got != want[id] {
				t.Errorf("\n got: %s\nwant: %s", got, want[id])
			}
		})
	}
}

// TestDump prints the reading of every frame in $DARTS_FRAMES; used to
// check new captures by eye. Skipped unless the variable is set.
func TestDump(t *testing.T) {
	dir := os.Getenv("DARTS_FRAMES")
	if dir == "" {
		t.Skip("DARTS_FRAMES not set")
	}
	needTesseract(t)
	files, _ := filepath.Glob(filepath.Join(dir, "sb_*.png"))
	sort.Strings(files)
	rd := NewReader()
	for _, f := range files {
		id := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(f), "sb_"), ".png")
		img := band(t, f, filepath.Join(dir, "t180_"+id+".png"))
		r, overlay, err := rd.Frame(context.Background(), img, 3840, 2160)
		if err != nil {
			t.Fatal(err)
		}
		fmt.Printf("%s %s\n", id, summary(r, overlay, true))
	}
}

// firstTo parses the header the way the tracker does.
func firstTo(h string) int {
	tr := game.NewTracker()
	r := game.Reading{Header: h}
	tr.Update(r)
	tr.Update(r)
	return tr.S.FirstTo
}

// TestGoldenLearnedDigits reads every golden frame with one reader, so the
// digit patterns learned from earlier frames answer later ones, and then
// again from patterns alone where they match: both rounds must give the
// golden summaries.
func TestGoldenLearnedDigits(t *testing.T) {
	needTesseract(t)
	b, err := os.ReadFile("testdata/golden.json")
	if os.IsNotExist(err) {
		t.Skip("no local testdata (broadcast crops are not committed)")
	}
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]string
	if err := json.Unmarshal(b, &want); err != nil {
		t.Fatal(err)
	}
	ids := make([]string, 0, len(want))
	for id := range want {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	rd := NewReader()
	for round := 0; round < 2; round++ {
		for _, id := range ids {
			rd.cache = map[string]cached{} // no shortcut through unchanged pixels
			img := band(t, "testdata/sb_"+id+".png", "testdata/t180_"+id+".png")
			r, overlay, err := rd.Frame(context.Background(), img, 3840, 2160)
			if err != nil {
				t.Fatal(err)
			}
			w := want[id]
			if round == 1 && id == "231614" {
				// tesseract alone reads nothing in the touching "41"; cut
				// apart, the learned patterns read it.
				w = strings.Replace(w, "1/2/-", "1/2/41", 1)
			}
			if got := summary(r, overlay, false); got != w {
				t.Errorf("round %d %s\n got: %s\nwant: %s", round, id, got, w)
			}
		}
	}
	// The patterns must carry the score fields of the second round.
	hits, total := 0, 0
	for _, id := range ids {
		img := band(t, "testdata/sb_"+id+".png", "testdata/t180_"+id+".png")
		if visible, _ := Overlay(img, 3840, 2160); !visible {
			continue
		}
		for _, f := range layout.Fields() {
			if f.Kind != layout.Digits || !strings.HasSuffix(f.Name, "_score") {
				continue
			}
			bin, w, h := binarize(img, layout.Scale(f.R, 3840, 2160))
			total++
			if _, ok := rd.patterns(f.Name).read(bin, w, h); ok {
				hits++
			}
		}
	}
	t.Logf("score fields read from patterns: %d of %d", hits, total)
	if hits*2 < total {
		t.Errorf("patterns read only %d of %d score fields", hits, total)
	}
}
