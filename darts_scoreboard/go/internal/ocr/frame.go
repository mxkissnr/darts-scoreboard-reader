package ocr

import (
	"context"
	"image"
	"image/color"
	"strings"
	"sync"
	"time"

	"github.com/mxkissnr/darts-scoreboard-reader/go/internal/game"
	"github.com/mxkissnr/darts-scoreboard-reader/go/internal/layout"
)

// finishBox finds the checkout path box at the right end of r. The box is a
// flat grey panel (light text when the player is at the oche, grey text when
// greyed out); its width depends on the path. Its top and bottom edges carry
// no text, so the box ends, walking left, where those edges stop being flat
// grey. An empty rectangle means no box.
func finishBox(img image.Image, r image.Rectangle) image.Rectangle {
	r = r.Intersect(img.Bounds())
	edge := r.Dy() / 12
	if edge < 2 {
		edge = 2
	}
	panel := func(x int) bool {
		n := 0
		for i := 1; i <= edge; i++ {
			for _, y := range []int{r.Min.Y + i, r.Max.Y - 1 - i} {
				c := color.RGBAModel.Convert(img.At(x, y)).(color.RGBA)
				hi := max(c.R, c.G, c.B)
				lo := min(c.R, c.G, c.B)
				l := Luma(c)
				if hi-lo < 25 && l >= 25 && l <= 100 {
					n++
				}
			}
		}
		return n*4 >= edge*2*3 // three quarters of the edge pixels
	}
	// The box ends a few pixels before the right edge of r.
	x := r.Max.X - 1
	for x > r.Max.X-1-r.Dx()/8 && !panel(x) {
		x--
	}
	right := x + 1
	miss := 0
	for ; x >= r.Min.X && miss < 4; x-- {
		if panel(x) {
			miss = 0
		} else {
			miss++
		}
	}
	left := x + miss + 1
	if right-left < r.Dy() {
		return image.Rectangle{}
	}
	return image.Rect(left, r.Min.Y, right, r.Max.Y)
}

// Overlay reports whether the scoreboard graphic is on screen: a light name
// panel next to a dark number panel. bright says that it shows only once the
// picture's second encoding is undone (see darken); on a normal picture the
// name panel is too dark for that.
func Overlay(img image.Image, w, h int) (visible, bright bool) {
	name, nameDark := meanLuma(img, layout.Scale(layout.NamePanel, w, h))
	num, numDark := meanLuma(img, layout.Scale(layout.NumberPanel, w, h))
	if nameDark > 150 && numDark < 110 {
		return true, true
	}
	return name > 150 && num < 110, false
}

// Panels returns the brightness of the name and the number panel, for the
// log when no scoreboard is found.
func Panels(img image.Image, w, h int) (name, num int) {
	name, _ = meanLuma(img, layout.Scale(layout.NamePanel, w, h))
	num, _ = meanLuma(img, layout.Scale(layout.NumberPanel, w, h))
	return name, num
}

// meanLuma returns the mean brightness of r, as captured and darkened.
func meanLuma(img image.Image, r image.Rectangle) (mean, dark int) {
	r = r.Intersect(img.Bounds())
	if r.Empty() {
		return 0, 0
	}
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			l := Luma(img.At(x, y))
			mean += int(l)
			dark += int(darken[l])
		}
	}
	n := r.Dx() * r.Dy()
	return mean / n, dark / n
}

// Frame reads every field of a frame into a game.Reading. The 180 tile is
// read even when the scoreboard is hidden, because it often shows on its
// own.
func (rd *Reader) Frame(ctx context.Context, img image.Image, w, h int) (game.Reading, bool, error) {
	r := game.Reading{}
	read := func(f layout.Field) (string, error) {
		r := layout.Scale(f.R, w, h)
		if f.Kind == layout.Finish {
			// Only the path box itself: the broadcast shows through to its
			// left and would set the threshold instead of the box.
			if r = finishBox(img, r); r.Empty() {
				return "", nil
			}
		}
		return rd.Read(ctx, img, f, r)
	}
	fields := map[string]layout.Field{}
	for _, f := range layout.Fields() {
		fields[f.Name] = f
	}

	visible, bright := Overlay(img, w, h)
	if !visible {
		// Nothing else tells whether the picture is too bright, so the tile
		// and the banner go by the last scoreboard read.
		rd.mu.Lock()
		bright = rd.bright
		rd.mu.Unlock()
	}
	if bright {
		img = darkened(img)
	}

	// The tile sits on the moving picture, so its label would go to
	// tesseract in every frame; its blue bar says first whether it is there.
	if TileShown(img, w, h) {
		label, err := read(fields["tile_label"])
		if err != nil {
			return r, false, err
		}
		if strings.Contains(label, "180") {
			t, err := read(fields["tile_count"])
			if err != nil {
				return r, false, err
			}
			if n, ok := Number(t); ok {
				r.TileCount = &n
			}
		}
	}

	if !visible {
		// The banner comes right after a match; in adverts and long after the
		// scoreboard left, the field cost about 190 ms once a second for nothing.
		rd.mu.Lock()
		recent := time.Since(rd.overlaySeen) < bannerWindow
		rd.mu.Unlock()
		if !recent {
			return r, false, nil
		}
		label, err := read(fields["winner_label"])
		if err != nil || !strings.Contains(strings.ToUpper(label), "WINNER") {
			return r, false, err
		}
		name, err := read(fields["winner_name"])
		r.Winner = Name(name)
		return r, false, err
	}
	hdr, err := read(fields["header"])
	if err != nil {
		return r, true, err
	}
	r.Header = hdr
	// All player fields at once: each is its own tesseract process, and a
	// leg change touches most of them in the same frame.
	keys := []string{"name", "sets", "legs", "score", "finish"}
	var vals [2]map[string]string
	var mu sync.Mutex
	var wg sync.WaitGroup
	var firstErr error
	// The score of the previous frame says whether the path is known.
	rd.mu.Lock()
	memo := rd.finish
	rd.mu.Unlock()
	prev := [2]int{-1, -1}
	for p, pl := range []string{"p1", "p2"} {
		if c, ok := rd.cached(pl + "_score"); ok {
			if n, ok := Number(c); ok {
				prev[p] = n
			}
		}
	}
	// A caption across a player's numbers ("BREAK OF THROW") replaces sets,
	// legs and score: those fields are not read, so they stay nil and the
	// tracker keeps the last values; only the caption goes to tesseract.
	// Decided before any field is read: the readers update the cache the
	// comparison is made against.
	var held [2]bool // the path is kept from an earlier reading
	var heldText [2]string
	for p, pl := range []string{"p1", "p2"} {
		if memo[p].agreed && memo[p].score == prev[p] {
			continue
		}
		sf := fields[pl+"_score"]
		heldText[p], held[p] = rd.heldFinish(img, pl+"_finish", sf.Name, layout.Scale(sf.R, w, h))
	}
	var captioned [2]bool
	for p := range captioned {
		captioned[p] = captionShown(img, w, h, p)
	}
	for p, pl := range []string{"p1", "p2"} {
		vals[p] = map[string]string{}
		ks := keys
		if captioned[p] {
			ks = []string{"name", "caption", "finish"}
		}
		for _, k := range ks {
			if k == "finish" && memo[p].agreed && memo[p].score == prev[p] {
				// The readers of this player already run: same lock.
				mu.Lock()
				vals[p][k] = memo[p].text
				mu.Unlock()
				continue
			}
			if k == "finish" && held[p] {
				mu.Lock()
				vals[p][k] = heldText[p]
				mu.Unlock()
				continue
			}
			wg.Add(1)
			go func() {
				defer wg.Done()
				v, err := read(fields[pl+"_"+k])
				mu.Lock()
				defer mu.Unlock()
				if err != nil && firstErr == nil {
					firstErr = err
				}
				vals[p][k] = v
			}()
		}
	}
	wg.Wait()
	if firstErr != nil {
		return r, true, firstErr
	}
	for p := range vals {
		n, ok := Number(vals[p]["score"])
		if !ok || held[p] || memo[p].agreed && memo[p].score == prev[p] {
			continue
		}
		m := finishMemo{score: n, text: vals[p]["finish"]}
		m.agreed = memo[p].score == n && memo[p].text == m.text
		rd.mu.Lock()
		rd.finish[p] = m
		rd.mu.Unlock()
	}
	for p := range vals {
		vals := vals[p]
		r.Names[p] = Name(vals["name"])
		r.Sets[p] = num(vals["sets"])
		r.Legs[p] = num(vals["legs"])
		r.Scores[p] = num(vals["score"])
		r.Finish[p] = Checkout(vals["finish"], r.Scores[p])
		r.FinishPartial[p] = r.Finish[p] != "" && r.Scores[p] != nil && pathValue(strings.Fields(r.Finish[p])) != *r.Scores[p]
		if captioned[p] {
			r.Caption[p] = caption(vals["caption"])
		}
	}
	if !isScoreboard(r) {
		return game.Reading{TileCount: r.TileCount}, false, nil
	}
	rd.mu.Lock()
	rd.bright = bright
	rd.overlaySeen = time.Now()
	rd.mu.Unlock()
	r.Overlay = true
	return r, true, nil
}

// isScoreboard says whether the texts read between matching panels are a
// scoreboard's: both names, or one with the match format above. Adverts
// also show a light area beside a dark one, and tesseract reads a "name"
// into almost any picture ("D e i" in an advert on 2026-12-27).
func isScoreboard(r game.Reading) bool {
	a, b := r.Names[0] != "", r.Names[1] != ""
	return a && b || (a || b) && game.HasFormat(r.Header)
}

func num(s string) *int {
	if n, ok := Number(s); ok {
		return &n
	}
	return nil
}

// bannerWindow is how long after the scoreboard was last seen the winner
// banner is still looked for.
const bannerWindow = 2 * time.Minute

// captionInk is the least share of a gap, in percent, that must be ink
// for a caption. Digits leave the gaps empty (0 pixels in every golden
// frame); the caption filled 8 % and more of each, already while it
// animates in (captures of 2026-12-15).
const captionInk = 3

// captionShown reports whether player p's numbers are replaced by a
// caption: ink in both gaps between the sets, legs and score cells.
func captionShown(img image.Image, w, h, p int) bool {
	r := layout.Scale(layout.Numbers(p), w, h).Intersect(img.Bounds())
	if r.Empty() {
		return false
	}
	bin, bw, bh := binarize(img, r)
	for _, g := range layout.NumberGaps {
		gr := layout.Scale(image.Rect(g[0], 0, g[1], 0), w, h)
		x0, x1 := max(gr.Min.X-r.Min.X, 0), min(gr.Max.X-r.Min.X, bw)
		if x1 <= x0 {
			return false
		}
		ink := 0
		for y := 0; y < bh; y++ {
			for x := x0; x < x1; x++ {
				if bin[y*bw+x] {
					ink++
				}
			}
		}
		if ink*100 < (x1-x0)*bh*captionInk {
			return false
		}
	}
	return true
}

// caption cleans the words read from a player's numbers. Tesseract gets a
// letter or two of "BREAK OF THROW" wrong ("BKEAK UF" over "THROW" in the
// captures of 2026-12-15), so words with BREAK or THROW are that caption.
// Other words come back as read, on one line; "?" when none were read.
func caption(s string) string {
	s = strings.TrimSpace(spaceRe.ReplaceAllString(strings.ToUpper(s), " "))
	switch {
	case strings.Contains(s, "BREAK"), strings.Contains(s, "THROW"):
		return game.BreakOfThrow
	case s == "":
		return "?"
	}
	return s
}

// LogoShown reports whether the line of the broadcaster's logo is on
// screen: at least a fifth of layout.LogoBar is cyan (about two fifths with
// the logo, none without it), as captured or with the second encoding of a
// too bright picture undone.
func LogoShown(img image.Image, w, h int) bool {
	r := layout.Scale(layout.LogoBar, w, h).Intersect(img.Bounds())
	if r.Empty() {
		return false
	}
	n, nDark := 0, 0
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			c := color.RGBAModel.Convert(img.At(x, y)).(color.RGBA)
			if isLogoCyan(c) {
				n++
			}
			if isLogoCyan(color.RGBA{darken[c.R], darken[c.G], darken[c.B], c.A}) {
				nDark++
			}
		}
	}
	return max(n, nDark)*5 >= r.Dx()*r.Dy()
}

// TileShown reports whether the 180 tile is on screen: most of
// layout.TileBar is its light blue.
func TileShown(img image.Image, w, h int) bool {
	r := layout.Scale(layout.TileBar, w, h).Intersect(img.Bounds())
	if r.Empty() {
		return false
	}
	n := 0
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			c := color.RGBAModel.Convert(img.At(x, y)).(color.RGBA)
			if c.B > 170 && c.G > 150 && int(c.B)-int(c.R) > 50 {
				n++
			}
		}
	}
	return n*5 >= r.Dx()*r.Dy()*3
}
