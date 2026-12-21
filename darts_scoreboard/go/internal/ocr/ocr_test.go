package ocr

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mxkissnr/darts-scoreboard-reader/go/internal/game"
	"github.com/mxkissnr/darts-scoreboard-reader/go/internal/layout"
)

func TestCheckout(t *testing.T) {
	n := func(v int) *int { return &v }
	cases := []struct {
		in    string
		score *int
		want  string
	}{
		{"T20 D6", n(72), "T20 D6"},
		{"1 D20", n(41), "1 D20"}, // single 1, double 20
		{"7 D8", n(16), "D8"},     // dart counter digit read in front
		{"T20  T20 D20", n(160), "T20 T20 D20"},
		{"BULL", n(50), "BULL"},
		{"T20 T20 Bull", n(170), "T20 T20 BULL"},
		{"T19 D20", n(97), "T19 D20"},
		{"9", n(321), ""},           // dart counter alone
		{"T20 D20", n(80), ""},      // more than the score
		{"T20 D6", n(80), "T20 D6"}, // darts left mid-visit (8 thrown)
		{"Bull", n(130), "BULL"},    // last dart after T20 T20
		{"T20 D16", nil, "T20 D16"}, // score unknown: format check only
		{"TT20", n(60), ""},
	}
	for _, c := range cases {
		if got := Checkout(c.in, c.score); got != c.want {
			t.Errorf("Checkout(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestName(t *testing.T) {
	for in, want := range map[string]string{
		"Anderson (18)": "Anderson",
		"Van der Velde": "Van der Velde",
		" Anderson (1":  "Anderson",
		"-":             "",
		"van Gerwen  ":  "Van Gerwen",
		"l.ee":          "Lee",
		"J. Smith":      "J. Smith",
		"Gilding 28)":   "Gilding",
	} {
		if got := Name(in); got != want {
			t.Errorf("Name(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNumber(t *testing.T) {
	if n, ok := Number("321"); !ok || n != 321 {
		t.Fatal(n, ok)
	}
	for _, bad := range []string{"", "1234", "3a"} {
		if _, ok := Number(bad); ok {
			t.Errorf("Number(%q) accepted", bad)
		}
	}
}

// A greyed-out path box: dim text on a panel that darkens from top to
// bottom. A global threshold marks the bright top rows as ink; the row
// threshold keeps only the text.
func TestBinarizeRowsGradient(t *testing.T) {
	img := image.NewGray(image.Rect(0, 0, 40, 20))
	for y := 0; y < 20; y++ {
		for x := 0; x < 40; x++ {
			l := 75 - 2*y // panel 75 at the top, 37 at the bottom
			if x >= 10 && x < 14 && y >= 4 && y < 16 {
				l += 50 // a stroke of dim text
			}
			img.SetGray(x, y, color.Gray{Y: uint8(l)})
		}
	}
	bin, w, _ := binarizeRows(img, img.Bounds())
	for y := 0; y < 20; y++ {
		for x := 0; x < 40; x++ {
			want := x >= 10 && x < 14 && y >= 4 && y < 16
			if bin[y*w+x] != want {
				t.Fatalf("pixel %d,%d ink=%v", x, y, bin[y*w+x])
			}
		}
	}
	// An empty panel has no ink.
	flat := image.NewGray(image.Rect(0, 0, 40, 20))
	for i := range flat.Pix {
		flat.Pix[i] = 60
	}
	bin, _, _ = binarizeRows(flat, flat.Bounds())
	for _, b := range bin {
		if b {
			t.Fatal("ink on an empty panel")
		}
	}
}

func TestLogoShown(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 1200, 500))
	if LogoShown(img, 3840, 2160) {
		t.Fatal("logo on a black screen")
	}
	// The cyan line under "LIVE".
	for y := 345; y < 360; y++ {
		for x := 255; x < 610; x++ {
			img.Set(x, y, color.RGBA{80, 200, 230, 255})
		}
	}
	if !LogoShown(img, 3840, 2160) {
		t.Fatal("logo not found")
	}
}

// TestLogoGolden checks local crops of the top-left corner (testdata is
// not committed): logo_on* with the logo, logo_off* during adverts.
func TestLogoGolden(t *testing.T) {
	files, _ := filepath.Glob("testdata/logo_*.png")
	if len(files) == 0 {
		t.Skip("no logo crops in testdata")
	}
	for _, f := range files {
		want := strings.HasPrefix(filepath.Base(f), "logo_on")
		if got := LogoShown(loadPNG(t, f), 3840, 2160); got != want {
			t.Errorf("%s: logo %v, want %v", f, got, want)
		}
	}
}

func TestTileShown(t *testing.T) {
	files, _ := filepath.Glob("testdata/sb_*.png")
	if len(files) == 0 {
		t.Skip("no local testdata (broadcast crops are not committed)")
	}
	for _, f := range files {
		id := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(f), "sb_"), ".png")
		tile := "testdata/t180_" + id + ".png"
		_, err := os.Stat(tile)
		want := err == nil
		if got := TileShown(band(t, f, tile), 3840, 2160); got != want {
			t.Errorf("%s: tile %v, want %v", id, got, want)
		}
	}
}

func fillImage(w, h int, c color.Color) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, c)
		}
	}
	return img
}

func TestTakeTesseractFieldsSkipsCacheHit(t *testing.T) {
	img := fillImage(100, 40, color.RGBA{30, 30, 30, 255})
	field := layout.Field{Name: "header", Kind: layout.Text}
	r := img.Bounds()
	rd := NewReader()
	bin, w, h := binarize(img, r)
	rd.cache["header"] = cached{bin: bin, w: w, h: h, text: "First to 3"}
	text, err := rd.Read(context.Background(), img, field, r)
	if err != nil || text != "First to 3" {
		t.Fatalf("Read = %q, %v", text, err)
	}
	if got := rd.TakeTesseractFields(); len(got) != 0 {
		t.Fatalf("TakeTesseractFields = %v, want none", got)
	}
}

func TestTakeTesseractFieldsNamesField(t *testing.T) {
	needTesseract(t)
	img := fillImage(200, 40, color.White)
	field := layout.Field{Name: "p1_name", Kind: layout.Text}
	rd := NewReader()
	_, _ = rd.Read(context.Background(), img, field, img.Bounds())
	if got := rd.TakeTesseractFields(); !slices.Equal(got, []string{"p1_name"}) {
		t.Fatalf("TakeTesseractFields = %v, want [p1_name]", got)
	}
	if got := rd.TakeTesseractFields(); len(got) != 0 {
		t.Fatalf("second TakeTesseractFields = %v, want none", got)
	}
}

func TestCaption(t *testing.T) {
	for _, in := range []string{"BREAK OF\nTHROW", "BREAK U\nTHROW", "BKEAK UF\nTHROW", "break of throw"} {
		if got := caption(in); got != game.BreakOfThrow {
			t.Errorf("caption(%q) = %q, want %q", in, got, game.BreakOfThrow)
		}
	}
	if got := caption(""); got != "?" {
		t.Errorf("caption(\"\") = %q, want ?", got)
	}
	if got := caption("GAME\n SHOT "); got != "GAME SHOT" {
		t.Errorf("caption(GAME SHOT) = %q", got)
	}
}

func TestCaptionShown(t *testing.T) {
	const w, h = 1920, 1080
	scale := func(r image.Rectangle) image.Rectangle { return layout.Scale(r, w, h) }
	dark := color.RGBA{30, 30, 30, 255}

	digits := fillImage(w, h, dark)
	for p := range 2 {
		n := layout.Numbers(p)
		for _, x := range [][2]int{{3305, 3325}, {3415, 3440}, {3530, 3570}} {
			r := scale(image.Rect(x[0], n.Min.Y, x[1], n.Max.Y))
			draw.Draw(digits, r, image.NewUniform(color.RGBA{220, 220, 220, 255}), image.Point{}, draw.Src)
		}
	}
	for p := range 2 {
		if captionShown(digits, w, h, p) {
			t.Errorf("digits only: captionShown(%d) = true", p)
		}
	}

	words := fillImage(w, h, dark)
	n0 := layout.Numbers(0)
	draw.Draw(words, scale(image.Rect(3305, n0.Min.Y, 3325, n0.Max.Y)), image.NewUniform(color.RGBA{220, 220, 220, 255}), image.Point{}, draw.Src)
	n := scale(layout.Numbers(1))
	third := n.Dy() / 5
	for _, y := range []int{n.Min.Y, n.Max.Y - third} {
		draw.Draw(words, image.Rect(n.Min.X, y, n.Max.X, y+third), image.NewUniform(color.RGBA{220, 220, 220, 255}), image.Point{}, draw.Src)
	}
	if !captionShown(words, w, h, 1) {
		t.Error("caption across player 1: captionShown(1) = false")
	}
	if captionShown(words, w, h, 0) {
		t.Error("caption across player 1: captionShown(0) = true")
	}
}

// upscaleBand returns the scoreboard band of a 1080p frame scaled up 2x
// (nearest neighbour) at its 4K screen position, like the golden bands.
func upscaleBand(src image.Image) *image.RGBA {
	dst := image.NewRGBA(layout.Band)
	b := src.Bounds()
	for y := dst.Rect.Min.Y; y < dst.Rect.Max.Y; y++ {
		for x := dst.Rect.Min.X; x < dst.Rect.Max.X; x++ {
			dst.Set(x, y, src.At(b.Min.X+x/2, b.Min.Y+y/2))
		}
	}
	return dst
}

func TestGoldenBreakOfThrow(t *testing.T) {
	if _, err := os.Stat("testdata/break_1080p_028.png"); err != nil {
		t.Skip("no local testdata (broadcast crops are not committed)")
	}
	needTesseract(t)
	prime := func(tr *game.Tracker, score int) {
		r := game.Reading{
			Names:   [2]string{"Menzies", "Drayton"},
			Sets:    [2]*int{num("0"), num("0")},
			Legs:    [2]*int{num("0"), num("0")},
			Scores:  [2]*int{num("501"), &score},
			Header:  "Round 1 - First to 3",
			Overlay: true,
		}
		tr.Update(r)
		tr.Update(r)
	}
	for _, mode := range []string{"1080p", "4K"} {
		t.Run(mode, func(t *testing.T) {
			rd := NewReader()
			tr := game.NewTracker()
			s501 := 501
			prime(tr, s501)
			for _, score := range []int{321, 141, 32} { // no visit takes off more than 180
				prime(tr, score)
			}
			var ev []game.Event
			for i := 28; i <= 32; i++ {
				img := loadPNG(t, fmt.Sprintf("testdata/break_1080p_%03d.png", i))
				w, h := 1920, 1080
				if mode == "4K" {
					img, w, h = upscaleBand(img), 3840, 2160
				}
				r, overlay, err := rd.Frame(context.Background(), img, w, h)
				if err != nil {
					t.Fatal(err)
				}
				if !overlay || !r.Overlay {
					t.Fatalf("frame %d: overlay not seen", i)
				}
				if r.Caption[1] != game.BreakOfThrow || r.Caption[0] != "" {
					t.Errorf("frame %d: captions %q", i, r.Caption)
				}
				if r.Sets[1] != nil || r.Legs[1] != nil || r.Scores[1] != nil {
					t.Errorf("frame %d: player 1 numbers read under the caption", i)
				}
				if r.Names != [2]string{"Menzies", "Drayton"} {
					t.Errorf("frame %d: names %q", i, r.Names)
				}
				if r.Sets[0] == nil || r.Legs[0] == nil || r.Scores[0] == nil || *r.Sets[0] != 0 || *r.Legs[0] != 0 || *r.Scores[0] != 501 {
					t.Errorf("frame %d: player 0 not read as 0/0/501", i)
				}
				ev = append(ev, tr.Update(r)...)
				if tr.Rejected {
					t.Errorf("frame %d: reading rejected", i)
				}
			}
			if tr.S.Scores != [2]int{501, 32} {
				t.Errorf("scores %v, want [501 32]", tr.S.Scores)
			}
			want := []game.Event{{Type: "break_of_throw", Player: "Drayton"}}
			if fmt.Sprint(ev) != fmt.Sprint(want) {
				t.Errorf("events %v, want %v", ev, want)
			}
		})
	}
}

// noisy returns an image whose binarized pixels differ a lot from a plain one.
func noisy(w, h int) *image.RGBA {
	img := fillImage(w, h, color.RGBA{200, 200, 200, 255})
	for y := 0; y < h; y++ {
		for x := y % 2; x < w; x += 2 {
			img.Set(x, y, color.RGBA{20, 20, 20, 255})
		}
	}
	return img
}

func TestHeldFieldKeepsTextWhilePixelsMove(t *testing.T) {
	plain := fillImage(100, 40, color.RGBA{200, 200, 200, 255})
	moving := noisy(100, 40)
	for _, name := range []string{"winner_label", "p2_caption"} {
		field := layout.Field{Name: name, Kind: layout.Text}
		rd := NewReader()
		bin, w, h := binarize(plain, plain.Bounds())
		rd.cache[name] = cached{bin: bin, w: w, h: h, text: "WINNER", at: time.Now()}
		text, err := rd.Read(context.Background(), moving, field, moving.Bounds())
		if err != nil || text != "WINNER" {
			t.Fatalf("%s: Read = %q, %v, want the held text", name, text, err)
		}
		if got := rd.TakeTesseractFields(); len(got) != 0 {
			t.Fatalf("%s: TakeTesseractFields = %v, want none", name, got)
		}
	}
}

func TestHeldFieldReadsAgainAfterHold(t *testing.T) {
	needTesseract(t)
	plain := fillImage(200, 40, color.RGBA{200, 200, 200, 255})
	moving := noisy(200, 40)
	field := layout.Field{Name: "winner_label", Kind: layout.Text}
	rd := NewReader()
	bin, w, h := binarize(plain, plain.Bounds())
	rd.cache["winner_label"] = cached{bin: bin, w: w, h: h, text: "WINNER", at: time.Now().Add(-2 * holdFor)}
	_, _ = rd.Read(context.Background(), moving, field, moving.Bounds())
	if got := rd.TakeTesseractFields(); !slices.Equal(got, []string{"winner_label"}) {
		t.Fatalf("TakeTesseractFields = %v, want [winner_label]", got)
	}
}

func TestOtherFieldsAreNotHeld(t *testing.T) {
	for _, name := range []string{"header", "p1_name", "p1_score", "p2_finish"} {
		if isHeld(name) {
			t.Errorf("isHeld(%q) = true, want false", name)
		}
	}
}

// split returns a bright image with a dark left part and n dark pixels more
// in the bright part, so each call with a larger n differs a little more.
func split(w, h, n int) *image.RGBA {
	img := fillImage(w, h, color.RGBA{220, 220, 220, 255})
	for y := 0; y < h; y++ {
		for x := 0; x < w/2; x++ {
			img.Set(x, y, color.RGBA{20, 20, 20, 255})
		}
	}
	for i := 0; i < n; i++ {
		img.Set(w/2+i%(w/2), i/(w/2), color.RGBA{20, 20, 20, 255})
	}
	return img
}

func TestCacheFollowsSlowDrift(t *testing.T) {
	// 200x40 = 8000 pixels, 1 % = 80: each step differs by 50 pixels from the
	// frame before, the third by 100 from the first.
	first, second, third := split(200, 40, 0), split(200, 40, 50), split(200, 40, 100)
	field := layout.Field{Name: "header", Kind: layout.Text}
	rd := NewReader()
	bin, w, h := binarize(first, first.Bounds())
	rd.cache["header"] = cached{bin: bin, w: w, h: h, text: "First to 3"}
	for i, img := range []*image.RGBA{second, third} {
		text, err := rd.Read(context.Background(), img, field, img.Bounds())
		if err != nil || text != "First to 3" {
			t.Fatalf("frame %d: Read = %q, %v", i+2, text, err)
		}
	}
	if got := rd.TakeTesseractFields(); len(got) != 0 {
		t.Fatalf("TakeTesseractFields = %v, want none", got)
	}
}

func TestWinnerBannerOnlyAfterScoreboard(t *testing.T) {
	// A plain frame: no scoreboard, no tile.
	img := fillImage(1920, 1080, color.RGBA{40, 90, 40, 255})
	rd := NewReader()
	if _, _, err := rd.Frame(context.Background(), img, 1920, 1080); err != nil {
		t.Fatal(err)
	}
	if got := rd.TakeTesseractFields(); len(got) != 0 {
		t.Fatalf("no scoreboard seen yet: TakeTesseractFields = %v, want none", got)
	}
	rd.overlaySeen = time.Now().Add(-2 * bannerWindow)
	if _, _, err := rd.Frame(context.Background(), img, 1920, 1080); err != nil {
		t.Fatal(err)
	}
	if got := rd.TakeTesseractFields(); len(got) != 0 {
		t.Fatalf("scoreboard long gone: TakeTesseractFields = %v, want none", got)
	}
}

func TestWinnerBannerLookedForRightAfterScoreboard(t *testing.T) {
	needTesseract(t)
	img := fillImage(1920, 1080, color.RGBA{40, 90, 40, 255})
	rd := NewReader()
	rd.overlaySeen = time.Now()
	if _, _, err := rd.Frame(context.Background(), img, 1920, 1080); err != nil {
		t.Fatal(err)
	}
	if got := rd.TakeTesseractFields(); !slices.Equal(got, []string{"winner_label"}) {
		t.Fatalf("TakeTesseractFields = %v, want [winner_label]", got)
	}
}

func TestHeldFinishKeepsPathOnlyWhileScoreIsSame(t *testing.T) {
	img := image.NewGray(image.Rect(0, 0, 40, 20))
	for x := 5; x < 15; x++ {
		for y := 5; y < 15; y++ {
			img.SetGray(x, y, color.Gray{255})
		}
	}
	r := img.Bounds()
	bin, w, h := binarize(img, r)
	rd := NewReader()
	rd.cache["p1_score"] = cached{bin: bin, w: w, h: h, text: "40", at: time.Now()}
	if _, ok := rd.heldFinish(img, "p1_finish", "p1_score", r); ok {
		t.Fatal("held without a path read")
	}
	rd.cache["p1_finish"] = cached{text: "D20", at: time.Now()}
	if text, ok := rd.heldFinish(img, "p1_finish", "p1_score", r); !ok || text != "D20" {
		t.Fatalf("got %q %v", text, ok)
	}
	rd.cache["p1_finish"] = cached{text: "D20", at: time.Now().Add(-2 * holdFor)}
	if _, ok := rd.heldFinish(img, "p1_finish", "p1_score", r); ok {
		t.Fatal("held past holdFor")
	}
	rd.cache["p1_finish"] = cached{text: "D20", at: time.Now()}
	for x := 20; x < 35; x++ {
		for y := 2; y < 18; y++ {
			img.SetGray(x, y, color.Gray{255})
		}
	}
	if _, ok := rd.heldFinish(img, "p1_finish", "p1_score", r); ok {
		t.Fatal("held although the score changed")
	}
}
