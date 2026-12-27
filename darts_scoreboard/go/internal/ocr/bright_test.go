package ocr

import (
	"context"
	"encoding/json"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mxkissnr/darts-scoreboard-reader/go/internal/game"
	"github.com/mxkissnr/darts-scoreboard-reader/go/internal/layout"
)

// brightened encodes img a second time, as the Shield does.
func brightened(img image.Image) *image.RGBA {
	b := img.Bounds()
	out := image.NewRGBA(b)
	up := func(v uint8) uint8 { return uint8(math.Round(255 * math.Pow(float64(v)/255, 1/2.2))) }
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := color.RGBAModel.Convert(img.At(x, y)).(color.RGBA)
			out.SetRGBA(x, y, color.RGBA{up(c.R), up(c.G), up(c.B), 255})
		}
	}
	return out
}

func TestBrightOverlay(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 3840, 2160))
	for r, l := range map[image.Rectangle]uint8{layout.NamePanel: 190, layout.NumberPanel: 60} {
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X; x++ {
				img.SetRGBA(x, y, color.RGBA{l, l, l, 255})
			}
		}
	}
	if visible, bright := Overlay(img, 3840, 2160); !visible || bright {
		t.Errorf("normal scoreboard: visible %v, bright %v", visible, bright)
	}
	if visible, bright := Overlay(brightened(img), 3840, 2160); !visible || !bright {
		t.Errorf("too bright scoreboard: visible %v, bright %v", visible, bright)
	}
}

// TestGoldenBright reads every golden frame as the Shield delivers it when
// it encodes the video twice: the readings must stay the same.
func TestGoldenBright(t *testing.T) {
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
	for id, w := range want {
		t.Run(id, func(t *testing.T) {
			t.Parallel()
			img := brightened(band(t, "testdata/sb_"+id+".png", "testdata/t180_"+id+".png"))
			rd := NewReader()
			rd.overlaySeen = time.Now()
			rd.bright = true // the scoreboard was on screen before
			r, overlay, err := rd.Frame(context.Background(), img, 3840, 2160)
			if err != nil {
				t.Fatal(err)
			}
			if id == "231614" {
				// The touching "41" tesseract does not read in the normal
				// picture comes out readable here.
				w = strings.Replace(w, "1/2/-", "1/2/41", 1)
			}
			if got := summary(r, overlay, false); got != w {
				t.Errorf("\n got: %s\nwant: %s", got, w)
			}
		})
	}
}

func TestLogoGoldenBright(t *testing.T) {
	files, _ := filepath.Glob("testdata/logo_*.png")
	if len(files) == 0 {
		t.Skip("no logo crops in testdata")
	}
	for _, f := range files {
		want := strings.HasPrefix(filepath.Base(f), "logo_on")
		if got := LogoShown(brightened(loadPNG(t, f)), 3840, 2160); got != want {
			t.Errorf("%s: logo %v, want %v", f, got, want)
		}
	}
}

// TestDumpFull prints the reading of every full-screen picture in
// $DARTS_FULL, in order and with one reader. Skipped unless it is set.
func TestDumpFull(t *testing.T) {
	dir := os.Getenv("DARTS_FULL")
	if dir == "" {
		t.Skip("DARTS_FULL not set")
	}
	needTesseract(t)
	files, _ := filepath.Glob(filepath.Join(dir, "*.png"))
	rd := NewReader()
	for _, f := range files {
		img := loadPNG(t, f)
		w, h := img.Bounds().Dx(), img.Bounds().Dy()
		start := time.Now()
		r, overlay, err := rd.Frame(context.Background(), img, w, h)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("%s %s bright=%v logo=%v %v", filepath.Base(f), summary(r, overlay, true), rd.bright, LogoShown(img, w, h), time.Since(start).Round(time.Millisecond))
	}
}

func TestIsScoreboard(t *testing.T) {
	for _, c := range []struct {
		p1, p2, header string
		want           bool
	}{
		{"Schindler", "Ratajski", "Round 3 - First to 4", true},
		{"Schindler", "Ratajski", "", true},
		{"Schindler", "", "Round 3 - First to 4", true},
		{"", "Ratajski", "Final - Best of 13", true},
		{"D e i", "", "", false}, // an advert
		{"", "AA s", "ae Wo", false},
		{"", "", "First to 4", false},
	} {
		r := game.Reading{Names: [2]string{c.p1, c.p2}, Header: c.header}
		if got := isScoreboard(r); got != c.want {
			t.Errorf("%q %q %q: %v, want %v", c.p1, c.p2, c.header, got, c.want)
		}
	}
}

// Panels without readable text are no scoreboard and must not start the
// search for the winner banner.
func TestEmptyPanelsAreNoScoreboard(t *testing.T) {
	needTesseract(t)
	img := fillImage(3840, 2160, color.RGBA{190, 190, 190, 255})
	r := layout.NumberPanel
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			img.SetRGBA(x, y, color.RGBA{60, 60, 60, 255})
		}
	}
	if visible, _ := Overlay(img, 3840, 2160); !visible {
		t.Fatal("the panels must match for this test")
	}
	rd := NewReader()
	got, overlay, err := rd.Frame(context.Background(), img, 3840, 2160)
	if err != nil {
		t.Fatal(err)
	}
	if overlay || got.Overlay || !rd.overlaySeen.IsZero() {
		t.Errorf("overlay %v, reading %v, seen %v", overlay, got.Overlay, rd.overlaySeen)
	}
}
