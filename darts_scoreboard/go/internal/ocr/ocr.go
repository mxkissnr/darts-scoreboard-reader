// Package ocr turns scoreboard field images into text with tesseract.
package ocr

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mxkissnr/darts-scoreboard-reader/go/internal/layout"
)

// Whitelists per field kind keep tesseract from guessing letters in numbers.
var whitelist = map[layout.Kind]string{
	layout.Digits:  "0123456789",
	layout.Text:    "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz-'. ()0123456789",
	layout.Finish:  "TDBul0123456789 ",
	layout.Caption: "ABCDEFGHIJKLMNOPQRSTUVWXYZ ",
}

// Page segmentation modes: 7 (one text line) for names and paths, 8 (one
// word) for numbers. On 482 captured score fields, mode 7 read a bold "41"
// as "1" in 7 of 9 frames; mode 8 read it right in 8 of 9 and matched or
// beat every other setting tried. Mode 6 (a block of lines) for a caption:
// "BREAK OF THROW" runs over two lines, which mode 7 read as nothing.
var psm = map[layout.Kind]string{
	layout.Digits:  "8",
	layout.Text:    "7",
	layout.Finish:  "7",
	layout.Caption: "6",
}

// Reader runs tesseract and skips fields whose pixels did not change.
type Reader struct {
	mu    sync.Mutex
	cache map[string]cached
	// digits holds the learned digit patterns per kind of number field,
	// shared by both players ("score", "sets", ...).
	digits map[string]*glyphs
	// finish is each player's checkout path for a score, once two readings
	// agreed; the path only changes with the score, and its greyed-out box
	// differs from frame to frame, so it went to tesseract every time.
	finish [2]finishMemo
	// ran lists the fields that went to tesseract since the last
	// TakeTesseractFields call, for the slow-frame log.
	ran []string
	// overlaySeen is when the scoreboard was last on screen. The winner
	// banner only follows a match, so the banner field is not read long after.
	overlaySeen time.Time
	// bright is whether the last scoreboard came from a picture that was
	// encoded twice (see darken).
	bright bool
}

type finishMemo struct {
	score  int
	text   string
	agreed bool
}

type cached struct {
	bin  []bool
	w, h int
	text string
	at   time.Time // when tesseract last read this field
}

// holdFor is how long a field on the moving picture keeps its text once
// read, although its pixels changed: the winner banner and a caption stay
// for seconds, but the video behind them moves, so the pixel check never
// holds and each frame went to tesseract (about 190 ms, 10 to 20 frames in
// a row in the v0.9.0 slow-frame log).
const holdFor = time.Second

func isHeld(name string) bool {
	return name == "winner_label" || strings.HasSuffix(name, "_caption")
}

// NewReader returns a Reader with an empty cache.
func NewReader() *Reader {
	return &Reader{cache: map[string]cached{}, digits: map[string]*glyphs{}}
}

// cached returns the last text read for a field.
func (rd *Reader) cached(name string) (string, bool) {
	rd.mu.Lock()
	defer rd.mu.Unlock()
	c, ok := rd.cache[name]
	return c.text, ok
}

// TakeTesseractFields returns the fields that went to tesseract since the
// last call, in the order the runs started, and forgets them.
func (rd *Reader) TakeTesseractFields() []string {
	rd.mu.Lock()
	defer rd.mu.Unlock()
	ran := rd.ran
	rd.ran = nil
	return ran
}

// patterns returns the digit patterns for a field.
func (rd *Reader) patterns(name string) *glyphs {
	name = strings.TrimPrefix(strings.TrimPrefix(name, "p1_"), "p2_")
	rd.mu.Lock()
	defer rd.mu.Unlock()
	g := rd.digits[name]
	if g == nil {
		g = &glyphs{}
		rd.digits[name] = g
	}
	return g
}

// Read returns the raw text of one field. r is in screen coordinates.
func (rd *Reader) Read(ctx context.Context, img image.Image, f layout.Field, r image.Rectangle) (string, error) {
	var bin []bool
	var w, h int
	if f.Kind == layout.Finish {
		bin, w, h = binarizeRows(img, r)
	} else {
		bin, w, h = binarize(img, r)
	}
	rd.mu.Lock()
	c, ok := rd.cache[f.Name]
	rd.mu.Unlock()
	if ok && c.w == w && c.h == h && similar(c.bin, bin) {
		// The new picture becomes the reference: video noise adds up against
		// the last tesseract run until it passes 1 %, and a field whose
		// score did not change went back to tesseract every few seconds.
		// A real change (new digits, other name) differs far more than 1 %
		// from the frame before it.
		c.bin = bin
		rd.mu.Lock()
		rd.cache[f.Name] = c
		rd.mu.Unlock()
		return c.text, nil
	}
	if ok && isHeld(f.Name) && time.Since(c.at) < holdFor {
		return c.text, nil
	}
	if f.Kind == layout.Digits {
		if text, ok := rd.patterns(f.Name).read(bin, w, h); ok {
			rd.mu.Lock()
			rd.cache[f.Name] = cached{bin: bin, w: w, h: h, text: text, at: time.Now()}
			rd.mu.Unlock()
			return text, nil
		}
	}
	rd.mu.Lock()
	rd.ran = append(rd.ran, f.Name)
	rd.mu.Unlock()
	full := toImage(bin, w, h)
	var text, again string
	var err, errAgain error
	if f.Kind == layout.Digits {
		// Two pixels of video noise can turn a bold "41" into "4". A number
		// counts only when a second reading at half size agrees; both run
		// at the same time.
		done := make(chan struct{})
		go func() {
			again, errAgain = tesseract(ctx, half(full), whitelist[f.Kind], psm[f.Kind])
			close(done)
		}()
		text, err = tesseract(ctx, full, whitelist[f.Kind], psm[f.Kind])
		<-done
		if err == nil {
			err = errAgain
		}
		// With touching digits both readings can lose the same one ("441" as
		// "41"): the number then has fewer digits than the field.
		parts, touching := splitGlyphs(bin, w, h)
		if again != text || touching && len(text) < len(parts) {
			text = ""
		} else if err == nil {
			rd.patterns(f.Name).learn(bin, w, h, text)
		}
	} else {
		text, err = tesseract(ctx, full, whitelist[f.Kind], psm[f.Kind])
	}
	if err != nil {
		return "", err
	}
	rd.mu.Lock()
	rd.cache[f.Name] = cached{bin: bin, w: w, h: h, text: text, at: time.Now()}
	rd.mu.Unlock()
	return text, nil
}

// heldFinish returns the checkout path read less than holdFor ago while the
// pixels of the player's score are the same as at its last reading. The path
// box flickers while a player is on a finish and went to tesseract in every
// frame; the path only changes with a dart or the score, and no event
// depends on it. A changed score reads the path at once. Nothing is read
// here, so the frame does not get slower.
func (rd *Reader) heldFinish(img image.Image, finish, score string, scoreRect image.Rectangle) (string, bool) {
	bin, w, h := binarize(img, scoreRect)
	rd.mu.Lock()
	defer rd.mu.Unlock()
	f, ok := rd.cache[finish]
	sc, ok2 := rd.cache[score]
	if !ok || !ok2 || time.Since(f.at) >= holdFor || sc.w != w || sc.h != h || !similar(sc.bin, bin) {
		return "", false
	}
	return f.text, true
}

// binarize converts the area to black text on white. Light text on a dark
// panel is inverted first; the threshold is Otsu's.
func binarize(img image.Image, r image.Rectangle) ([]bool, int, int) {
	r = r.Intersect(img.Bounds())
	w, h := r.Dx(), r.Dy()
	lum := make([]uint8, w*h)
	var hist [256]int
	var sum int
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			l := Luma(img.At(r.Min.X+x, r.Min.Y+y))
			lum[y*w+x] = l
			hist[l]++
			sum += int(l)
		}
	}
	t := otsu(hist, w*h)
	invert := w*h > 0 && sum/(w*h) < 128
	bin := make([]bool, w*h) // true = ink
	for i, l := range lum {
		bin[i] = (l > t) == invert
	}
	return bin, w, h
}

// binarizeRows is for the checkout path box: light text on a grey panel
// whose brightness runs from top to bottom (strongly so when it is greyed
// out). A global threshold splits that gradient instead of text from
// panel, so each row's median, the panel there, is subtracted first; ink
// is what stands out by more than half the strongest contrast. A box with
// less contrast than minInk has no text.
func binarizeRows(img image.Image, r image.Rectangle) ([]bool, int, int) {
	r = r.Intersect(img.Bounds())
	w, h := r.Dx(), r.Dy()
	res := make([]int, w*h)
	row := make([]int, w)
	top := 0
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			row[x] = int(Luma(img.At(r.Min.X+x, r.Min.Y+y)))
		}
		med := median(row)
		for x, l := range row {
			res[y*w+x] = l - med
			top = max(top, l-med)
		}
	}
	bin := make([]bool, w*h)
	if top < minInk {
		return bin, w, h
	}
	for i, v := range res {
		bin[i] = v*2 > top
	}
	return bin, w, h
}

// minInk is the least brightness above the panel that counts as text.
const minInk = 20

func median(v []int) int {
	if len(v) == 0 {
		return 0
	}
	var hist [256]int
	for _, x := range v {
		hist[x]++
	}
	n := 0
	for i, c := range hist {
		if n += c; n*2 >= len(v) {
			return i
		}
	}
	return 255
}

// Luma is the Rec. 601 brightness of a colour, 0..255.
func Luma(c color.Color) uint8 {
	r, g, b, _ := c.RGBA()
	return uint8((299*(r>>8) + 587*(g>>8) + 114*(b>>8)) / 1000)
}

func otsu(hist [256]int, n int) uint8 {
	var sumAll float64
	for i, c := range hist {
		sumAll += float64(i * c)
	}
	var sumB, wB, best float64
	var t uint8
	for i, c := range hist {
		wB += float64(c)
		if wB == 0 {
			continue
		}
		wF := float64(n) - wB
		if wF == 0 {
			break
		}
		sumB += float64(i * c)
		mB, mF := sumB/wB, (sumAll-sumB)/wF
		if v := wB * wF * (mB - mF) * (mB - mF); v > best {
			best, t = v, uint8(i)
		}
	}
	return t
}

// similar reports whether at most 1 % of the pixels differ, so video noise
// does not trigger a new tesseract run.
func similar(a, b []bool) bool {
	if len(a) != len(b) {
		return false
	}
	diff := 0
	for i := range a {
		if a[i] != b[i] {
			diff++
		}
	}
	return diff*100 <= len(a)
}

const pad = 12

// half scales an image down by two, averaging each 2x2 block.
func half(g *image.Gray) *image.Gray {
	b := g.Bounds()
	h := image.NewGray(image.Rect(0, 0, b.Dx()/2, b.Dy()/2))
	for y := 0; y < h.Rect.Dy(); y++ {
		for x := 0; x < h.Rect.Dx(); x++ {
			sum := int(g.GrayAt(2*x, 2*y).Y) + int(g.GrayAt(2*x+1, 2*y).Y) +
				int(g.GrayAt(2*x, 2*y+1).Y) + int(g.GrayAt(2*x+1, 2*y+1).Y)
			h.SetGray(x, y, color.Gray{Y: uint8(sum / 4)})
		}
	}
	return h
}

func toImage(bin []bool, w, h int) *image.Gray {
	g := image.NewGray(image.Rect(0, 0, w+2*pad, h+2*pad))
	for i := range g.Pix {
		g.Pix[i] = 0xff
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if bin[y*w+x] {
				g.SetGray(x+pad, y+pad, color.Gray{})
			}
		}
	}
	return g
}

// slots bounds the tesseract processes running at once: each needs tens of
// megabytes, and more processes than cores only slow every one of them down.
var slots = make(chan struct{}, 4)

func tesseract(ctx context.Context, img image.Image, allow, mode string) (string, error) {
	var in bytes.Buffer
	if err := png.Encode(&in, img); err != nil {
		return "", err
	}
	select {
	case slots <- struct{}{}:
	case <-ctx.Done():
		return "", ctx.Err()
	}
	defer func() { <-slots }()
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "tesseract", "stdin", "stdout", "--psm", mode, "-l", "eng",
		"-c", "tessedit_char_whitelist="+allow)
	// One thread per process; the parallelism comes from running several.
	cmd.Env = append(os.Environ(), "OMP_THREAD_LIMIT=1")
	cmd.Stdin = &in
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("tesseract: %w: %s", err, strings.TrimSpace(errb.String()))
	}
	return strings.TrimSpace(out.String()), nil
}

var (
	seedRe = regexp.MustCompile(`\s*\(.*$`)
	// strayDotRe finds a dot inside a word ("l.ee"), not one ending an initial.
	strayDotRe = regexp.MustCompile(`\.([A-Za-z])`)
	finishRe   = regexp.MustCompile(`^((T|D)?\d{1,2}|BULL|25)( ((T|D)?\d{1,2}|BULL|25)){0,2}$`)
	spaceRe    = regexp.MustCompile(`\s+`)
)

// Number parses a digits field; ok is false for empty or garbled text.
func Number(s string) (int, bool) {
	s = strings.ReplaceAll(s, " ", "")
	if s == "" || len(s) > 3 {
		return 0, false
	}
	n, err := strconv.Atoi(s)
	return n, err == nil
}

// Name cleans a player name: drops the seeding "(18)" and stray characters.
func Name(s string) string {
	s = seedRe.ReplaceAllString(s, "")
	// The seeding often loses its "(": "Gilding 28)". Nothing in a name
	// comes after a bracket or digit.
	if i := strings.IndexAny(s, "()0123456789"); i >= 0 {
		s = s[:i]
	}
	// A dot only ends an initial ("J. Smith"); inside a word it is noise
	// ("l.ee").
	s = strayDotRe.ReplaceAllString(s, "$1")
	s = strings.Trim(spaceRe.ReplaceAllString(s, " "), " -.'")
	// Names start with a capital; a small first letter is a misread ("lee").
	if s != "" && s[0] >= 'a' && s[0] <= 'z' {
		s = strings.ToUpper(s[:1]) + s[1:]
	}
	letters := 0
	for _, c := range s {
		switch {
		case c >= 'A' && c <= 'Z', c >= 'a' && c <= 'z':
			letters++
		case c == ' ', c == '-', c == '\'', c == '.':
		default:
			return "" // digits or brackets left over: garbage
		}
	}
	if letters < 3 {
		return ""
	}
	return s
}

// Checkout returns the checkout path shown in the box, or "" when the box
// shows something else. The box sits next to the pink dart counter, whose
// digit is sometimes read as a leading number, so a path must add up to the
// player's score; if it does not, the first token is dropped once.
func Checkout(s string, score *int) string {
	s = strings.ToUpper(strings.TrimSpace(spaceRe.ReplaceAllString(s, " ")))
	if !strings.ContainsAny(s, "TDB") {
		return ""
	}
	toks := strings.Fields(s)
	for drop := 0; drop <= 1 && drop < len(toks); drop++ {
		path := strings.Join(toks[drop:], " ")
		if !finishRe.MatchString(path) {
			continue
		}
		if score == nil || pathValue(toks[drop:]) == *score {
			return path
		}
	}
	// During a visit the box shows only the darts still to throw while the
	// score updates at the end of the visit: "BULL" at 130 after T20 T20.
	// Accepted when it starts with a dart (not a stray counter digit) and
	// stays below the score.
	if path := strings.Join(toks, " "); finishRe.MatchString(path) && strings.ContainsAny(toks[0][:1], "TDB") &&
		score != nil && pathValue(toks) < *score {
		return path
	}
	return ""
}

// pathValue adds up a checkout path such as T20 D6 (60 + 12).
func pathValue(toks []string) int {
	sum := 0
	for _, t := range toks {
		switch {
		case t == "BULL":
			sum += 50
		case strings.HasPrefix(t, "T"):
			n, _ := strconv.Atoi(t[1:])
			sum += 3 * n
		case strings.HasPrefix(t, "D"):
			n, _ := strconv.Atoi(t[1:])
			sum += 2 * n
		default:
			n, _ := strconv.Atoi(t)
			sum += n
		}
	}
	return sum
}
