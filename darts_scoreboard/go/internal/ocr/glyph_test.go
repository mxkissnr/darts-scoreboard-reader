package ocr

import "testing"

// font is a 5x7 dot-matrix digit font.
var font = [10][7]string{
	{"01110", "10001", "10011", "10101", "11001", "10001", "01110"},
	{"00100", "01100", "00100", "00100", "00100", "00100", "01110"},
	{"01110", "10001", "00001", "00010", "00100", "01000", "11111"},
	{"11111", "00010", "00100", "00010", "00001", "10001", "01110"},
	{"00010", "00110", "01010", "10010", "11111", "00010", "00010"},
	{"11111", "10000", "11110", "00001", "00001", "10001", "01110"},
	{"00110", "01000", "10000", "11110", "10001", "10001", "01110"},
	{"11111", "00001", "00010", "00100", "01000", "01000", "01000"},
	{"01110", "10001", "10001", "01110", "10001", "10001", "01110"},
	{"01110", "10001", "10001", "01111", "00001", "00010", "01100"},
}

// field draws a number in font, each dot 6x6 pixels, with a 12-pixel gap
// and a 4-pixel margin, as a binarized field.
func field(num string) ([]bool, int, int) {
	const dot, gap, m = 6, 12, 4
	w, h := 2*m+len(num)*(5*dot+gap), 7*dot+2*m
	bin := make([]bool, w*h)
	for i, c := range num {
		x0 := m + i*(5*dot+gap)
		for r, row := range font[c-'0'] {
			for col, v := range row {
				if v != '1' {
					continue
				}
				for y := 0; y < dot; y++ {
					for x := 0; x < dot; x++ {
						bin[(m+r*dot+y)*w+x0+col*dot+x] = true
					}
				}
			}
		}
	}
	return bin, w, h
}

func TestGlyphsLearnAndRead(t *testing.T) {
	var g glyphs
	if _, ok := g.read(field("41")); ok {
		t.Fatal("read without patterns")
	}
	for _, n := range []string{"501", "234", "6789"} {
		bin, w, h := field(n)
		g.learn(bin, w, h, n)
	}
	for _, n := range []string{"180", "97", "1", "4062"} {
		bin, w, h := field(n)
		if got, ok := g.read(bin, w, h); !ok || got != n {
			t.Errorf("%s: got %q, %v", n, got, ok)
		}
	}
}

func TestGlyphsNeedEveryDigit(t *testing.T) {
	var g glyphs
	bin, w, h := field("12")
	g.learn(bin, w, h, "12")
	// 3 was never learned: the whole field goes to tesseract.
	if got, ok := g.read(field("13")); ok {
		t.Fatalf("got %q", got)
	}
}

func TestGlyphsLearnOnlyMatchingCount(t *testing.T) {
	var g glyphs
	// tesseract lost a digit ("41" as "4"): nothing is learned.
	bin, w, h := field("41")
	g.learn(bin, w, h, "4")
	if g.patterns[4] != nil {
		t.Fatal("learned from a reading with a lost digit")
	}
}

// touching removes the empty columns between the digits of a field, so that
// they form one glyph.
func touching(num string) ([]bool, int, int) {
	bin, w, h := field(num)
	var cols []int
	for x := 0; x < w; x++ {
		if colInk(bin, w, h, x) {
			cols = append(cols, x)
		}
	}
	out := make([]bool, len(cols)*h)
	for y := 0; y < h; y++ {
		for i, x := range cols {
			out[y*len(cols)+i] = bin[y*w+x]
		}
	}
	return out, len(cols), h
}

func TestTouchingDigitsAreCut(t *testing.T) {
	bin, w, h := touching("44")
	parts, cut := splitGlyphs(bin, w, h)
	if len(parts) != 2 || !cut {
		t.Fatalf("44: %d parts, cut %v", len(parts), cut)
	}
	var g glyphs
	// tesseract read 441 as 41: the merged 44 must not become a 4.
	bin, w, h = touching("441")
	g.learn(bin, w, h, "41")
	if g.patterns[4] != nil {
		t.Fatal("learned from touching digits with one lost")
	}
}
