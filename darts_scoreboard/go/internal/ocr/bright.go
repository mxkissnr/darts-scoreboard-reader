package ocr

import (
	"image"
	"image/color"
	"image/draw"
	"math"
)

// After some restarts the Shield tags Zattoo's video as linear light, and
// Android encodes it a second time for screenshots and recordings: every
// value v arrives as v^(1/2.2). The dark panels then read as mid grey and
// the scoreboard was never found (2026-12-27). darken undoes that step.
var darken = func() (t [256]uint8) {
	for i := range t {
		t[i] = uint8(math.Round(255 * math.Pow(float64(i)/255, 2.2)))
	}
	return t
}()

// darkened returns a copy of img with the second encoding undone.
func darkened(img image.Image) *image.RGBA {
	b := img.Bounds()
	out := image.NewRGBA(b)
	draw.Draw(out, b, img, b.Min, draw.Src)
	for i := 0; i < len(out.Pix); i += 4 {
		out.Pix[i] = darken[out.Pix[i]]
		out.Pix[i+1] = darken[out.Pix[i+1]]
		out.Pix[i+2] = darken[out.Pix[i+2]]
	}
	return out
}

func isLogoCyan(c color.RGBA) bool {
	return c.B > 180 && c.G > 150 && c.R < 140 && int(c.B)-int(c.R) > 80
}
