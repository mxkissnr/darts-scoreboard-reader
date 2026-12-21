package ocr

import (
	"strings"
	"sync"
)

// Digit fields (score, sets, legs) are read with patterns learned from
// tesseract: whenever both of its readings of a number agree and the field
// splits into as many glyphs as the number has digits, each glyph is kept as
// a pattern for its digit. A later field whose every glyph matches a pattern
// clearly is read without starting tesseract, in well under a millisecond
// instead of about 400. Nothing is stored on disk; the patterns fit the
// graphic on screen and are learned again after a restart within the first
// few changes of each digit.

// glyphW x glyphH is the size every glyph is scaled to before comparing.
const glyphW, glyphH = 16, 24

type glyph [glyphW * glyphH]bool

const (
	// maxPatterns bounds the patterns kept per digit.
	maxPatterns = 8
	// matchMax is the most differing pixels of a match (12 %); runnerGap is
	// how many more the best other digit must differ by, so that a glyph
	// between two digits goes to tesseract instead.
	matchMax  = glyphW * glyphH * 12 / 100
	runnerGap = glyphW * glyphH * 8 / 100
	// sameMax: a glyph this close to a kept pattern adds nothing.
	sameMax = glyphW * glyphH * 3 / 100
)

type glyphs struct {
	mu       sync.Mutex
	patterns [10][]glyph
}

// read returns the number in the field when every glyph matches one digit
// clearly.
func (g *glyphs) read(bin []bool, w, h int) (string, bool) {
	parts := segment(bin, w, h)
	if len(parts) == 0 {
		return "", false
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	var b strings.Builder
	for _, p := range parts {
		best, bestD, runnerD := -1, glyphW*glyphH+1, glyphW*glyphH+1
		for d, ps := range g.patterns {
			dd := glyphW*glyphH + 1
			for _, q := range ps {
				dd = min(dd, distance(p, q))
			}
			if dd < bestD {
				best, bestD, runnerD = d, dd, bestD
			} else if dd < runnerD {
				runnerD = dd
			}
		}
		if best < 0 || bestD > matchMax || runnerD-bestD < runnerGap {
			return "", false
		}
		b.WriteByte(byte('0' + best))
	}
	return b.String(), true
}

// learn keeps the glyphs of a field that tesseract read as text.
func (g *glyphs) learn(bin []bool, w, h int, text string) {
	parts := segment(bin, w, h)
	if len(parts) == 0 || len(parts) != len(text) {
		return
	}
	for _, c := range text {
		if c < '0' || c > '9' {
			return
		}
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	for i, p := range parts {
		d := text[i] - '0'
		known := false
		for _, q := range g.patterns[d] {
			if distance(p, q) <= sameMax {
				known = true
				break
			}
		}
		if !known && len(g.patterns[d]) < maxPatterns {
			g.patterns[d] = append(g.patterns[d], p)
		}
	}
}

// segment splits a binarized field into glyphs at the columns without ink,
// drops specks of video noise and scales each glyph to its own bounding box.
// Digits that touch ("44", "41", "79" in the broadcast's bold font) are cut
// apart: taken as one glyph, a "441" that tesseract read as "41" taught the
// merged "44" as a "4", and every later 441 was read as 41.
func segment(bin []bool, w, h int) []glyph {
	parts, _ := splitGlyphs(bin, w, h)
	return parts
}

// splitGlyphs is segment that also reports whether touching digits were cut.
func splitGlyphs(bin []bool, w, h int) (parts []glyph, touching bool) {
	ink := func(x0, x1, y int) bool {
		for x := x0; x < x1; x++ {
			if bin[y*w+x] {
				return true
			}
		}
		return false
	}
	x := 0
	for x < w {
		for x < w && !colInk(bin, w, h, x) {
			x++
		}
		x0 := x
		for x < w && colInk(bin, w, h, x) {
			x++
		}
		if x == x0 {
			break
		}
		y0, y1 := 0, h
		for y0 < h && !ink(x0, x, y0) {
			y0++
		}
		for y1 > y0 && !ink(x0, x, y1-1) {
			y1--
		}
		// A digit is at least a third of the field high; lower bits are
		// noise or a smudge of the panel edge.
		if (y1-y0)*3 < h {
			continue
		}
		for x0 < x {
			end := x
			if tooWide(x-x0, y1-y0) {
				end = thinnest(bin, w, y0, y1, x0+(y1-y0)/3, x-(y1-y0)/3)
				touching = true
			}
			var gl glyph
			for gy := 0; gy < glyphH; gy++ {
				sy := y0 + gy*(y1-y0)/glyphH
				for gx := 0; gx < glyphW; gx++ {
					sx := x0 + gx*(end-x0)/glyphW
					gl[gy*glyphW+gx] = bin[sy*w+sx]
				}
			}
			parts = append(parts, gl)
			x0 = end
		}
	}
	return parts, touching
}

// tooWide says whether a glyph is more than one digit: the widest digit
// (the 4) is 0.95 times as wide as high, the narrowest pair ("41") 1.3.
func tooWide(w, h int) bool { return w*10 > h*11 }

// thinnest returns the column of x0..x1 with the least ink: where two
// touching digits meet.
func thinnest(bin []bool, w, y0, y1, x0, x1 int) int {
	best, least := x0, y1-y0+1
	for x := x0; x < x1; x++ {
		n := 0
		for y := y0; y < y1; y++ {
			if bin[y*w+x] {
				n++
			}
		}
		if n < least {
			best, least = x, n
		}
	}
	return best
}

func colInk(bin []bool, w, h, x int) bool {
	for y := 0; y < h; y++ {
		if bin[y*w+x] {
			return true
		}
	}
	return false
}

func distance(a, b glyph) int {
	n := 0
	for i := range a {
		if a[i] != b[i] {
			n++
		}
	}
	return n
}
