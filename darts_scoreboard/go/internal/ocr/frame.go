package ocr

import (
	"context"
	"image"
	"strings"
	"sync"

	"github.com/mxkissnr/darts-scoreboard-reader/go/internal/game"
	"github.com/mxkissnr/darts-scoreboard-reader/go/internal/layout"
)

// Overlay reports whether the scoreboard graphic is on screen: a light name
// panel next to a dark number panel.
func Overlay(img image.Image, w, h int) bool {
	name := meanLuma(img, layout.Scale(layout.NamePanel, w, h))
	num := meanLuma(img, layout.Scale(layout.NumberPanel, w, h))
	return name > 150 && num < 110
}

func meanLuma(img image.Image, r image.Rectangle) int {
	r = r.Intersect(img.Bounds())
	if r.Empty() {
		return 0
	}
	sum := 0
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			sum += int(Luma(img.At(x, y)))
		}
	}
	return sum / (r.Dx() * r.Dy())
}

// Frame reads every field of a frame into a game.Reading. The 180 tile is
// read even when the scoreboard is hidden, because it often shows on its
// own.
func (rd *Reader) Frame(ctx context.Context, img image.Image, w, h int) (game.Reading, bool, error) {
	r := game.Reading{}
	read := func(f layout.Field) (string, error) {
		return rd.Read(ctx, img, f, layout.Scale(f.R, w, h))
	}
	fields := map[string]layout.Field{}
	for _, f := range layout.Fields() {
		fields[f.Name] = f
	}

	if label, err := read(fields["tile_label"]); err != nil {
		return r, false, err
	} else if strings.Contains(label, "180") {
		t, err := read(fields["tile_count"])
		if err != nil {
			return r, false, err
		}
		if n, ok := Number(t); ok {
			r.TileCount = &n
		}
	}

	visible := Overlay(img, w, h)
	if !visible {
		return r, false, nil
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
	for p, pl := range []string{"p1", "p2"} {
		vals[p] = map[string]string{}
		for _, k := range keys {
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
		vals := vals[p]
		r.Names[p] = Name(vals["name"])
		r.Sets[p] = num(vals["sets"])
		r.Legs[p] = num(vals["legs"])
		r.Scores[p] = num(vals["score"])
		r.Finish[p] = Checkout(vals["finish"], r.Scores[p])
	}
	r.Overlay = true
	if r.Names[0] == "" && r.Names[1] == "" {
		// Panels matched but no names: a transition or another graphic.
		return game.Reading{TileCount: r.TileCount}, false, nil
	}
	return r, true, nil
}

func num(s string) *int {
	if n, ok := Number(s); ok {
		return &n
	}
	return nil
}
