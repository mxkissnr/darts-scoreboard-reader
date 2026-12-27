package game

import "math"

// The live win chance: how often player 1 would win the match from here.
// Each player's number of visits to finish a leg is worked out from the
// remaining score and a visit model built on the match average; legs, sets
// and the match follow from that with the throwing order. The checkout
// chances are rough figures for professionals, not fitted to data, so the
// result is an estimate and no betting odds.

const (
	// priorAverage and priorVisits steady the average early in a match: it
	// starts from a typical one, worth this many visits. 36 visits stand
	// for players whose form differs by about 5 points (visitSpread / 6).
	priorAverage = 92.0
	priorVisits  = 36.0
	// maxLegVisits bounds a leg; the little left beyond it counts there.
	maxLegVisits = 30
	// visitSpread is the standard deviation of a scoring visit.
	visitSpread = 30.0
)

// checkoutChance is the chance to finish score s within one visit for a
// player of the given average.
func checkoutChance(s int, avg float64) float64 {
	if s < 2 || s > 170 || noCheckout[s] {
		return 0
	}
	var c float64
	switch {
	case s <= 40 && s%2 == 0:
		c = 0.78
	case s <= 40:
		c = 0.65
	case s <= 60:
		c = 0.62
	case s <= 80:
		c = 0.50
	case s <= 100:
		c = 0.35
	case s <= 130:
		c = 0.17
	default:
		c = 0.07
	}
	return min(0.95, c*(avg/95)*(avg/95))
}

// legLength is how a leg ends for a player: element k is the chance to
// finish in exactly k+1 visits from score s.
type legLength [maxLegVisits]float64

func newLegLength(s int, avg float64) legLength {
	const step = 5
	var visit [180/step + 1]float64
	sum := 0.0
	for i := range visit {
		// Checkout visits score less, so scoring visits lie above the average.
		d := (float64(i*step) - (avg + 5)) / visitSpread
		visit[i] = math.Exp(-d * d / 2)
		sum += visit[i]
	}
	var out legLength
	at := make([]float64, s+1)
	at[s] = 1
	left := 1.0
	for k := range out {
		next := make([]float64, s+1)
		for r, p := range at {
			switch {
			case p == 0:
			case r > 170:
				for i, v := range visit {
					to := r - i*step
					if to < 2 {
						to = 32 // aims for a double instead
					}
					next[to] += p * v / sum
				}
			default:
				c := checkoutChance(r, avg)
				out[k] += p * c
				to := r
				if r > 40 {
					to = 32 // a missed finish leaves about a double
				}
				next[to] += p * (1 - c)
			}
		}
		left -= out[k]
		at = next
	}
	out[maxLegVisits-1] += max(0, left)
	return out
}

// before is the chance that the player to throw, needing a, finishes first
// against b.
func (a *legLength) before(b *legLength) float64 {
	win, bLeft := 0.0, 1.0
	for k := range a {
		win += a[k] * bLeft
		bLeft -= b[k]
	}
	return win
}

// race is the chance of player 1 to win a set (or a match in legs) from the
// given legs. starter throws first in the next leg; twoClear is the rule of
// the deciding set.
type race struct {
	need     int
	twoClear bool
	win      [2]float64 // of player 1 in a new leg, by who starts it
	memo     map[[3]int]float64
}

func (r *race) from(l1, l2, starter int) float64 {
	over := func(a, b int) bool {
		if !r.twoClear {
			return a >= r.need
		}
		return a >= r.need && a-b >= 2 || a >= r.need+3
	}
	switch {
	case over(l1, l2):
		return 1
	case over(l2, l1):
		return 0
	}
	k := [3]int{l1, l2, starter}
	if v, ok := r.memo[k]; ok {
		return v
	}
	w := r.win[starter]
	v := w*r.from(l1+1, l2, 1-starter) + (1-w)*r.from(l1, l2+1, 1-starter)
	r.memo[k] = v
	return v
}

// chanceKey is everything the win chance depends on, so that it is only
// worked out again after a change.
type chanceKey struct {
	scores, sets, legs, points, visits [2]int
	firstTo, legsPerSet, next, starter int
	finished, inSets                   bool
}

// WinChance is player 1's chance to win the match, 0 to 1; ok is false
// while the match or its format is not known.
func (t *Tracker) WinChance() (chance float64, ok bool) {
	s := &t.S
	if s.FirstTo < 1 || s.FirstTo > maxFirstTo || s.Names[0] == "" || s.Names[1] == "" ||
		!t.known[key("score", 0)] || !t.known[key("score", 1)] {
		return 0, false
	}
	next := t.starter
	if t.legLast >= 0 {
		next = 1 - t.legLast
	}
	k := chanceKey{s.Scores, s.Sets, s.Legs, s.Points, s.Visits, s.FirstTo, t.legsPerSet, next, t.starter,
		t.over, t.known[key("sets", 0)] && t.known[key("sets", 1)]}
	if t.chanceFor != k {
		t.chanceFor, t.chanceIs = k, winChance(k)
	}
	return t.chanceIs, true
}

// winChance weighs the chance over what the averages may really be: a few
// visits say little about a player's form, and taking the average so far as
// certain made two good visits look like a decided match.
func winChance(k chanceKey) float64 {
	var avg [2]float64
	variance := 0.0
	for p := range avg {
		n := float64(k.visits[p]) + priorVisits
		avg[p] = (float64(k.points[p]) + priorAverage*priorVisits) / n
		variance += visitSpread * visitSpread / n
	}
	// Three points stand for the normal distribution of the difference.
	d := math.Sqrt(3*variance) / 2
	at := func(x float64) float64 { return winChanceAt(k, [2]float64{avg[0] + x, avg[1] - x}) }
	return (at(-d) + 4*at(0) + at(d)) / 6
}

// winChanceAt is the win chance of players with the given averages.
func winChanceAt(k chanceKey, avgs [2]float64) float64 {
	if k.finished {
		a, b := k.legs[0], k.legs[1]
		if k.inSets {
			a, b = k.sets[0], k.sets[1]
		}
		if a > b {
			return 1
		}
		return 0
	}
	var fresh, now [2]legLength
	for p := range fresh {
		avg := avgs[p]
		fresh[p] = newLegLength(501, avg)
		now[p] = fresh[p]
		if s := k.scores[p]; s >= 2 && s <= 501 {
			now[p] = newLegLength(s, avg)
		}
	}
	// either averages over who throws first when that is not known.
	either := func(p int, f func(int) float64) float64 {
		if p < 0 {
			return (f(0) + f(1)) / 2
		}
		return f(p)
	}
	leg := func(l *[2]legLength) func(int) float64 {
		return func(first int) float64 {
			if first == 0 {
				return l[0].before(&l[1])
			}
			return 1 - l[1].before(&l[0])
		}
	}
	win := [2]float64{leg(&fresh)(0), leg(&fresh)(1)}
	current := either(k.next, leg(&now))
	// rest plays on after the current leg.
	rest := func(r *race) float64 {
		return either(k.starter, func(st int) float64 {
			return current*r.from(k.legs[0]+1, k.legs[1], 1-st) + (1-current)*r.from(k.legs[0], k.legs[1]+1, 1-st)
		})
	}
	newRace := func(need int, twoClear bool) *race {
		return &race{need: need, twoClear: twoClear, win: win, memo: map[[3]int]float64{}}
	}
	if !k.inSets {
		return rest(newRace(k.firstTo, false))
	}
	set := either(-1, func(st int) float64 { return newRace(k.legsPerSet, false).from(0, 0, st) })
	last := either(-1, func(st int) float64 { return newRace(k.legsPerSet, true).from(0, 0, st) })
	memo := map[[2]int]float64{}
	var match func(a, b int) float64
	match = func(a, b int) float64 {
		switch {
		case a >= k.firstTo:
			return 1
		case b >= k.firstTo:
			return 0
		case a == k.firstTo-1 && b == k.firstTo-1:
			return last
		}
		v, ok := memo[[2]int{a, b}]
		if !ok {
			v = set*match(a+1, b) + (1-set)*match(a, b+1)
			memo[[2]int{a, b}] = v
		}
		return v
	}
	a, b := k.sets[0], k.sets[1]
	w := rest(newRace(k.legsPerSet, a == k.firstTo-1 && b == k.firstTo-1))
	return w*match(a+1, b) + (1-w)*match(a, b+1)
}
