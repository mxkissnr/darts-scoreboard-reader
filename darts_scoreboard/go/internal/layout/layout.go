// Package layout holds the screen positions of the scoreboard fields.
//
// Coordinates were measured on 3840x2160 captures of the world-feed darts
// graphic (bottom-right scoreboard, bottom-left 180 tile). They are scaled
// to the real screen size, so a 1080p output works too.
package layout

import "image"

// RefW and RefH are the reference resolution the rectangles are given in.
const (
	RefW = 3840
	RefH = 2160
)

// Kind decides how a field is read.
type Kind int

const (
	Digits Kind = iota // a number such as a score, set or leg count
	Text               // a player name
	Finish             // a checkout path such as "T20 D6" or a dart count
	// Caption is words that replace a player's sets, legs and score, such
	// as "BREAK OF THROW", on one or two lines.
	Caption
)

// Field is one area of the screen.
type Field struct {
	Name string
	Kind Kind
	R    image.Rectangle // in reference coordinates
}

// Row bands of the two player lines.
var rows = [2][2]int{{1785, 1850}, {1880, 1945}}

func row(p int, x0, x1 int) image.Rectangle {
	return image.Rect(x0, rows[p][0], x1, rows[p][1])
}

// Numbers is the part of player p's row from the sets to the score cell.
// The broadcaster sometimes writes a caption across it ("BREAK OF
// THROW").
func Numbers(p int) image.Rectangle { return row(p, 3290, 3655) }

// NumberGaps are the x ranges between the sets and legs cells and
// between the legs and score cells: digits never reach them, a caption
// runs across both.
var NumberGaps = [2][2]int{{3365, 3400}, {3490, 3515}}

// Fields returns every field read from a frame, per player where it applies.
func Fields() []Field {
	var f []Field
	for p, n := range []string{"p1", "p2"} {
		f = append(f,
			Field{n + "_name", Text, image.Rect(2605, rows[p][0]-5, 3150, rows[p][1]+5)},
			Field{n + "_sets", Digits, row(p, 3290, 3365)},
			Field{n + "_legs", Digits, row(p, 3400, 3490)},
			Field{n + "_score", Digits, row(p, 3515, 3655)},
			Field{n + "_finish", Finish, row(p, 2080, 2575)},
			Field{n + "_caption", Caption, Numbers(p)},
		)
	}
	f = append(f,
		Field{"header", Text, image.Rect(2605, 1695, 3260, 1755)},
		Field{"tile_count", Digits, image.Rect(220, 1750, 620, 1920)},
		Field{"tile_label", Text, image.Rect(220, 1920, 580, 2000)},
		// The banner that replaces the scoreboard when a match ends: the
		// winner's name above a large "WINNER".
		Field{"winner_name", Text, image.Rect(2700, 1735, 3560, 1810)},
		Field{"winner_label", Text, image.Rect(2700, 1830, 3560, 1990)},
	)
	return f
}

// Panels used to decide whether the scoreboard is on screen: the light
// name panel and the dark number panel.
var (
	NamePanel   = image.Rect(2620, 1872, 3200, 1950)
	NumberPanel = image.Rect(3300, 1780, 3640, 1950)
	// TileBar is the light blue bar along the left edge of the 180 tile.
	TileBar = image.Rect(132, 1680, 148, 2000)
)

// LogoBar is the cyan line under "LIVE" in the broadcaster's logo (Sport1,
// top left). The logo is on screen during the broadcast and gone during
// adverts; an advert may put its own logo in the same corner, but not this
// line.
var LogoBar = image.Rect(240, 330, 620, 370)

// Band is the row range that must be captured to cover every field.
var Band = image.Rect(0, 1640, RefW, 2060)

// Scale converts a reference rectangle to a screen of size w x h.
func Scale(r image.Rectangle, w, h int) image.Rectangle {
	return image.Rect(r.Min.X*w/RefW, r.Min.Y*h/RefH, r.Max.X*w/RefW, r.Max.Y*h/RefH)
}
