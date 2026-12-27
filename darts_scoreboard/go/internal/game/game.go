// Package game turns successive scoreboard readings into match state and
// events (180, checkout, leg/set/match won).
package game

import (
	"regexp"
	"strconv"
	"time"
)

// Reading is what one frame showed. A field that could not be read is nil
// (numbers) or "" (text).
type Reading struct {
	Names  [2]string
	Sets   [2]*int
	Legs   [2]*int
	Scores [2]*int
	Finish [2]string
	// Caption is the words shown across a player's sets, legs and score
	// instead of the numbers (BreakOfThrow, or other words as read); those
	// numbers are nil then.
	Caption [2]string
	// FinishPartial marks a path that does not add up to the score: the
	// darts still to throw during a visit, or a misread.
	FinishPartial [2]bool
	TileCount     *int // the "Match 180s" tile, nil when not shown
	Header        string
	Overlay       bool // the scoreboard graphic was on screen
	// Winner is the name on the "WINNER" banner that replaces the
	// scoreboard when a match ends.
	Winner string
	// Logo says whether the broadcaster's logo was on screen; nil in the
	// frames where it was not checked.
	Logo *bool
}

// State is the accepted match state.
type State struct {
	Names  [2]string
	Sets   [2]int
	Legs   [2]int
	Scores [2]int
	Finish [2]string
	// LastThrower is the player whose score dropped last, -1 before any.
	LastThrower int
	FirstTo     int
	Count180    [2]int
	TileCount   int
	// Phase is off, playing, break or finished (see phase.go).
	Phase string
	// OnFinish is true while a player's score can be checked out.
	OnFinish [2]bool
	// Match statistics from the visits seen on screen. Visits that leave
	// the score unchanged (busts, no score) are inferred from the throwing
	// order where it is known (see noScore).
	Points, Visits, HighCheckout, Count100, Count140 [2]int
	// First9Points and First9Visits cover the first three visits of the
	// legs seen from their start.
	First9Points, First9Visits [2]int
	// LastVisit is the latest visit seen, by LastVisitBy.
	LastVisit   int
	LastVisitBy string
}

// Average is the three-dart average of player p, 0 before a visit.
func (s State) Average(p int) float64 {
	if s.Visits[p] == 0 {
		return 0
	}
	return float64(s.Points[p]) / float64(s.Visits[p])
}

// First9 is the average of player p over the first nine darts of the legs.
func (s State) First9(p int) float64 {
	if s.First9Visits[p] == 0 {
		return 0
	}
	return float64(s.First9Points[p]) / float64(s.First9Visits[p])
}

// visit adds one visit of player p to the statistics.
func (s *State) visit(p, v int) {
	s.Points[p] += v
	s.Visits[p]++
	switch {
	case v >= 140 && v < 180:
		s.Count140[p]++
	case v >= 100 && v < 140:
		s.Count100[p]++
	}
	s.LastVisit, s.LastVisitBy = v, s.Names[p]
}

// NextThrower is the player expected at the oche, -1 when unknown.
func (s State) NextThrower() int {
	if s.LastThrower < 0 {
		return -1
	}
	return 1 - s.LastThrower
}

// Event is one thing that happened, published to Home Assistant.
type Event struct {
	Type   string `json:"event_type"`
	Player string `json:"player,omitempty"`
	Value  int    `json:"value,omitempty"`
	// Favorite is set by the caller when the player is a favourite.
	Favorite bool `json:"favorite,omitempty"`
	// Country is set by the caller for match_won and match_started, see
	// EventCountry.
	Country string `json:"country,omitempty"`
}

// Event types.
const (
	Ev180        = "180"
	EvCheckout   = "checkout"
	EvHighFinish = "high_finish"
	EvLegWon     = "leg_won"
	EvSetWon     = "set_won"
	EvMatchWon   = "match_won"
	EvVisit      = "visit"
	EvSetDart    = "set_dart"
	EvMatchDart  = "match_dart"
	EvStarted    = "match_started"
	EvBreak      = "break_started"
	EvBreakEnd   = "break_ended"
	EvNineDarter = "nine_darter"
	EvNoScore    = "no_score"
	// EvSetDartMissed and EvMatchDartMissed: a player on a set or match
	// finish ended the next visit without winning the leg.
	EvSetDartMissed   = "set_dart_missed"
	EvMatchDartMissed = "match_dart_missed"
	EvDecidingLeg     = "deciding_leg"
	EvSuddenDeath     = "sudden_death"
	EvWhitewash       = "whitewash"
	EvComeback        = "comeback"
	EvAdvert          = "advert_started"
	EvAdvertEnd       = "advert_ended"
	// EvBreakOfThrow: the scoreboard wrote BREAK OF THROW over the
	// player's numbers.
	EvBreakOfThrow = "break_of_throw"
	// EvNineWatch: a player opened a leg with two 180s and can throw a
	// nine-darter with the next visit.
	EvNineWatch = "nine_darter_watch"
)

// BreakOfThrow is the caption the scoreboard shows over the numbers of a
// player who won a leg the opponent started.
const BreakOfThrow = "BREAK OF THROW"

// EventTypes lists every type, for the Home Assistant event entity.
var EventTypes = []string{Ev180, EvCheckout, EvHighFinish, EvLegWon, EvSetWon, EvMatchWon,
	EvVisit, EvSetDart, EvMatchDart, EvStarted, EvBreak, EvBreakEnd, EvNineDarter,
	EvNoScore, EvSetDartMissed, EvMatchDartMissed, EvDecidingLeg, EvSuddenDeath, EvWhitewash, EvComeback,
	EvAdvert, EvAdvertEnd, EvBreakOfThrow, EvNineWatch}

// Values of a leg_won event: whether the leg also decided the set or match,
// so an automation can show only the biggest effect.
const (
	LegOnly  = 0
	LegSet   = 1
	LegMatch = 2
)

// Superseded says, per event of one frame, whether a bigger event of the
// same frame makes its light effect pointless. A match ends in one frame
// with set_won, match_won, leg_won and checkout; the lights play their
// effects one after the other, so the match celebration came 15 seconds
// late; the leg effect after a high finish held up the next 180 by four
// seconds. The events still count for the statistics, only the effect of the
// lesser ones is skipped (see the publish loop in main).
func Superseded(ev []Event) []bool {
	var match, set, high bool
	for _, e := range ev {
		high = high || e.Type == EvHighFinish
		match = match || e.Type == EvMatchWon
		set = set || e.Type == EvSetWon
	}
	out := make([]bool, len(ev))
	for i, e := range ev {
		switch e.Type {
		case EvLegWon, EvCheckout:
			out[i] = match || set || high
		case EvSetWon, EvHighFinish:
			out[i] = match
		}
	}
	return out
}

// Tracker accepts a value only after it was read in two frames in a row,
// then compares accepted values to find events.
type Tracker struct {
	S State
	// Rejected is set by Update when a confirmed reading broke the rules
	// (a count that jumped, a score that rose within a leg).
	Rejected bool

	pending map[string]string
	known   map[string]bool
	last180 time.Time
	now     func() time.Time
	// lastLow is each player's last accepted score in checkout range. It
	// survives the reset to 501 that may show before the leg counter moves.
	lastLow    [2]int
	tileShown  bool
	lastSetWon time.Time
	// pair is the confirmed player pair; a new pair starts a new match.
	pair [2]string
	// legsPerSet is learned from the first set won; 3 until then.
	legsPerSet  int
	lastOverlay time.Time
	// overlayRun counts the frames in a row that showed the scoreboard.
	overlayRun int
	// blocked counts how long a score has been read that the rules reject
	// (a rise within a leg), per player.
	blocked [2]blockedScore
	// legVisits counts each player's visits in the current leg; fromStart
	// says the leg was seen from 501, the condition for a nine-darter.
	legVisits [2]int
	fromStart [2]bool
	// legPoints adds up the counted visits of the leg; with visits missed
	// (scoreboard hidden, a drop of over 180) it falls short of 501.
	legPoints [2]int
	// legLast is the player whose score dropped last in this leg, -1 at
	// the start of a leg or when both dropped in the same frame.
	legLast int
	// chance is set_dart or match_dart while the player is on such a
	// finish, as of the previous frame.
	chance [2]string
	// behind is the largest deficit each player had in this match, in sets
	// (or legs when the board shows no sets).
	behind [2]int
	// rewound is a player's score from before the recording jumped back to
	// the start of the leg (a paused stream resumed a few seconds early); the
	// replayed visit back down to it is not counted again.
	rewound [2]int
	// logoSeen: the broadcaster's logo was seen at least once, so its
	// absence means something. logoGone and logoBack count the checks in a
	// row without and with it.
	logoSeen           bool
	logoGone, logoBack int
	// blockedCount is a set or leg count the rules rejected, per field
	// key, with when it was first read; it is taken over without events
	// after resyncAfter like a blocked score.
	blockedCount map[string]blockedScore
	// legsReset says a set was won and the legs have not gone back to 0
	// yet: the board may show that only after a break or an advert.
	legsReset [2]bool
	// recapSince is when a new pair of players appeared or the sets went
	// back (highlights of the same match); until the match
	// shows a fresh start or recapWindow has passed, its game events are
	// muted (see muteRecap).
	recapSince time.Time
	// over says the match of pair is won. Until another pair shows up its
	// scoreboard can only be a highlight, see afterMatch.
	over bool
	// saved is the match before the current pair of players.
	saved savedMatch
	// legOpen says a leg ended and the player's score has not yet shown the
	// next start value: the board may come back (after an advert) only
	// frames later, so a rise to the start score is a new leg, not a rewind.
	legOpen [2]bool
	// caption is each player's confirmed caption, "" while the numbers show.
	caption [2]string
	// starter threw first in the current leg, -1 when not known.
	starter int
	// chanceIs is the win chance worked out for chanceFor.
	chanceFor chanceKey
	chanceIs  float64
}

// savedMatch is the match that was on before another pair of players
// showed up, kept so that it goes on with its counts when it returns.
type savedMatch struct {
	pair       [2]string
	s          State
	legsPerSet int
	behind     [2]int
	at         time.Time
	over       bool
	inSets     bool
}

// resumeWithin is how long a match left for another one is kept, overFor
// how long a match that was won stays over: highlights come up all evening,
// but the same players may meet again another day.
const (
	resumeWithin = 30 * time.Minute
	overFor      = 12 * time.Hour
)

// current is the match of the current pair, to be saved.
func (t *Tracker) current() savedMatch {
	s := t.S
	s.Names = t.pair // the board already shows the next pair
	return savedMatch{pair: t.pair, s: s, legsPerSet: t.legsPerSet, behind: t.behind, at: t.now(),
		over: t.over, inSets: t.known[key("sets", 0)]}
}

// back says whether the saved match is the one of the given pair and
// recent enough to go on.
func (m savedMatch) back(pair [2]string, now time.Time) bool {
	keep := resumeWithin
	if m.over {
		keep = overFor
	}
	return m.pair == pair && now.Sub(m.at) < keep
}

// recapWindow is how long a match first seen part-way through stays muted.
// A look back at earlier matches shows each one's scoreboard for a few
// seconds, ending with the winning leg; a live match that the app joins
// late only loses its first half minute. A variable for the tests, which
// mostly start part-way through a match.
var recapWindow = 30 * time.Second

// unmuted are the events a recap still sends: they describe the broadcast,
// not the match.
var unmuted = map[string]bool{EvStarted: true, EvBreak: true, EvBreakEnd: true, EvAdvert: true, EvAdvertEnd: true}

type blockedScore struct {
	v     int
	since time.Time
}

// resyncAfter is how long a rejected score must be read without change
// before it replaces the accepted one. A misread accepted once (two equal
// frames during a graphic transition) would otherwise block every correct
// reading until the next leg.
const resyncAfter = 3 * time.Second

// holdDrops says that a drop of more than 180 waits for resyncAfter too. A
// variable for the tests, which mostly jump straight to the scores they need.
var holdDrops = true

// NewTracker returns an empty tracker.
func NewTracker() *Tracker {
	return &Tracker{S: State{LastThrower: -1, Phase: PhaseOff}, pending: map[string]string{}, known: map[string]bool{}, now: time.Now, legsPerSet: 3, legLast: -1, starter: -1}
}

// stable records a raw value and reports whether it is now confirmed and
// differs from the previous confirmed one.
func (t *Tracker) stable(key, v string) bool {
	prev, seen := t.pending[key]
	t.pending[key] = v
	return seen && prev == v
}

// maxCount bounds sets and legs; larger readings are OCR noise.
const maxCount = 13

// HasFormat says whether a header names a match format.
func HasFormat(header string) bool {
	return firstToRe.MatchString(header) || bestOfRe.MatchString(header)
}

// maxFirstTo bounds the match format; a larger number is a misread header.
const maxFirstTo = 25

// setFirstTo takes over a format number from the header if it is plausible.
func (s *State) setFirstTo(digits string, firstTo func(int) int) {
	n, err := strconv.Atoi(digits)
	if err != nil || n < 1 || firstTo(n) > maxFirstTo {
		return
	}
	s.FirstTo = firstTo(n)
}

// startScores are the values a leg starts from.
var startScores = map[int]bool{301: true, 501: true, 701: true, 1001: true}

// noCheckout are the scores of 170 and below that no three darts can finish
// (last dart a double), the "bogey numbers".
var noCheckout = map[int]bool{159: true, 162: true, 163: true, 165: true, 166: true, 168: true, 169: true}

var (
	firstToRe = regexp.MustCompile(`(?i)first\s*to\s*(\d+)`)
	bestOfRe  = regexp.MustCompile(`(?i)best\s*of\s*(\d+)`)
)

// Update feeds one frame and returns the events it completed.
func (t *Tracker) Update(r Reading) []Event {
	if t.over && t.afterMatch(r) {
		t.Rejected = false
		return t.phase(r)
	}
	return t.muteRecap(t.update(r))
}

// afterMatch says whether a frame after the end of a match shows nothing
// new. Between two matches the broadcast repeats legs of the one just won;
// they must neither count nor set off effects, and the result stays. It
// ends when another pair of players shows up, or when the board goes past
// the final score: then the match was not over (a misread format).
func (t *Tracker) afterMatch(r Reading) bool {
	seen := [2]bool{}
	for p, n := range r.Names {
		seen[p] = n != "" && t.stable(key("name", p), n)
	}
	if seen[0] && seen[1] && t.otherPair(r) {
		return false
	}
	board := r.Legs
	if t.known[key("sets", 0)] {
		board = r.Sets
	}
	for p, v := range board {
		k := key("past", p)
		if v == nil {
			continue
		}
		if *v <= t.score(p) {
			delete(t.blockedCount, k)
		} else if t.resyncCount(k, *v) {
			t.over = false
			t.S.Phase = PhasePlaying
			return false
		}
	}
	t.firstRead(r)
	return true
}

// firstRead notes the numbers of a frame without taking them over, so that
// the next frame confirms them.
func (t *Tracker) firstRead(r Reading) {
	for p := 0; p < 2; p++ {
		t.confirmNum(key("sets", p), r.Sets[p])
		t.confirmNum(key("legs", p), r.Legs[p])
		t.confirmNum(key("score", p), r.Scores[p])
	}
}

// otherPair says whether a frame names two other players than the current
// match.
func (t *Tracker) otherPair(r Reading) bool {
	return t.pair != [2]string{} && r.Names[0] != "" && r.Names[1] != "" &&
		r.Names[0] != t.pair[0] && r.Names[1] != t.pair[1]
}

// endMatch closes the match once the winning frame is worked through.
func (t *Tracker) endMatch(r Reading) {
	t.over = true
	for p, v := range r.Scores {
		if v != nil && startScores[*v] {
			t.S.Scores[p] = *v
		}
	}
	t.S.OnFinish, t.S.Finish, t.chance = [2]bool{}, [2]string{}, [2]string{}
	t.lastOverlay = t.now()
}

// muteRecap drops the game events of a match seen for less than
// recapWindow that did not start fresh (no sets or legs, both players on a
// start score): most likely a look back at an earlier match, whose winning
// leg would otherwise set off every effect.
func (t *Tracker) muteRecap(ev []Event) []Event {
	if t.recapSince.IsZero() {
		return ev
	}
	s := &t.S
	fresh := s.Sets == [2]int{} && s.Legs == [2]int{} && startScores[s.Scores[0]] && startScores[s.Scores[1]]
	if fresh || t.now().Sub(t.recapSince) >= recapWindow {
		t.recapSince = time.Time{}
		return ev
	}
	var out []Event
	for _, e := range ev {
		if unmuted[e.Type] {
			out = append(out, e)
		}
	}
	return out
}

func (t *Tracker) update(r Reading) []Event {
	if ev := t.winnerShown(r); ev != nil {
		return ev
	}
	var ev []Event
	s := &t.S
	t.Rejected = false

	if m := firstToRe.FindStringSubmatch(r.Header); m != nil && t.stable("firstto", m[1]) {
		s.setFirstTo(m[1], func(n int) int { return n })
	} else if m := bestOfRe.FindStringSubmatch(r.Header); m != nil && t.stable("firstto", "b"+m[1]) {
		// "Best of 11" is first to 6.
		s.setFirstTo(m[1], func(n int) int { return n/2 + 1 })
	}

	for p := 0; p < 2; p++ {
		if r.Names[p] != "" && t.stable(key("name", p), r.Names[p]) {
			s.Names[p] = r.Names[p]
		}
		// The path box is greyed out while the opponent throws and often
		// reads as nothing; the path stays valid as long as the score has
		// not changed.
		fin := r.Finish[p]
		// Only the player at the oche can have a partial path; for the
		// other one it is a misread (a lost "1": "T7 D18" at 87).
		if r.FinishPartial[p] && s.NextThrower() >= 0 && p != s.NextThrower() {
			fin = ""
		}
		if fin == "" && s.Finish[p] != "" && (r.Scores[p] == nil || *r.Scores[p] == s.Scores[p]) {
			fin = s.Finish[p]
		}
		if t.stable(key("finish", p), fin) {
			s.Finish[p] = fin
		}
	}
	if s.Names[0] != "" && s.Names[1] != "" && s.Names != t.pair {
		// A new pair of players is a new match: count afresh. When only one
		// name differs it is a corrected misread, not a new match.
		if t.pair != ([2]string{}) && (s.Names[0] == t.pair[0] || s.Names[1] == t.pair[1]) {
			t.pair = s.Names
		} else {
			prev := t.saved
			if t.pair != ([2]string{}) {
				t.saved = t.current()
				t.over = false
				t.S = State{Names: s.Names, LastThrower: -1}
				t.known = map[string]bool{}
				t.lastLow = [2]int{}
				t.legsPerSet = 3
				t.legLast, t.chance, t.behind, t.rewound = -1, [2]string{}, [2]int{}, [2]int{}
				t.starter = -1
				t.blockedCount, t.legsReset, t.legOpen = nil, [2]bool{}, [2]bool{}
			}
			t.pair = s.Names
			s.Phase = PhasePlaying
			if prev.back(s.Names, t.now()) {
				// Back from a look at another match: the match goes on
				// with its counts. The scoreboard values are taken as they
				// are (nothing is known), so the visits missed in between
				// give no events.
				t.S, t.legsPerSet, t.behind = prev.s, prev.legsPerSet, prev.behind
				t.S.Phase = PhasePlaying
				if prev.over {
					// Highlights of a match already won.
					t.over = true
					t.known[key("sets", 0)], t.known[key("sets", 1)] = prev.inSets, prev.inSets
					t.S.Phase = PhaseFinished
					return append(ev, t.phase(r)...)
				}
			} else {
				t.recapSince = t.now()
				ev = append(ev, Event{Type: EvStarted, Player: s.Names[0] + " vs " + s.Names[1]})
			}
		}
	}

	if t.otherPair(r) {
		// The names are not confirmed yet, but these numbers belong to
		// another match: one frame can be enough for a leg or a 180.
		t.firstRead(r)
		return append(ev, t.phase(r)...)
	}

	// Sets and legs first: a checkout shows up as a leg change together with
	// both scores going back to the start value, and the checkout value is
	// the score the winner had before.
	var sets, legs [2]int
	var setsOK, legsOK, setWon, legWon [2]bool
	for p := 0; p < 2; p++ {
		k := key("sets", p)
		sets[p], setsOK[p] = t.confirmNum(k, r.Sets[p])
		if !setsOK[p] && t.legEnded(r, r.Sets[p], k, s.Sets[p]) {
			sets[p], setsOK[p] = *r.Sets[p], true
		}
		// A count only stays or goes up by one; anything else is a misread.
		read := setsOK[p]
		setsOK[p] = setsOK[p] && sets[p] <= maxCount &&
			(!t.known[k] || sets[p] == s.Sets[p] || sets[p] == s.Sets[p]+1)
		if read && !setsOK[p] && t.resyncCount(k, sets[p]) {
			if sets[p] < s.Sets[p] {
				// Sets are never taken away: the break shows an earlier set
				// again, and its winning leg must not set off the effects
				// a second time.
				t.recapSince = t.now()
			}
			s.Sets[p] = sets[p]
			continue
		}
		t.Rejected = t.Rejected || read && !setsOK[p]
		setWon[p] = setsOK[p] && t.known[k] && sets[p] == s.Sets[p]+1
		if setWon[p] {
			t.legsReset = [2]bool{true, true}
		}
		if setWon[p] {
			t.lastSetWon = t.now()
			// The deciding set can run past the usual count (two clear
			// legs), so it does not teach the set length.
			if t.known[key("legs", p)] && !t.decidingSet() {
				t.legsPerSet = s.Legs[p] + 1
			}
		}
	}
	for p := 0; p < 2; p++ {
		k := key("legs", p)
		legs[p], legsOK[p] = t.confirmNum(k, r.Legs[p])
		if !legsOK[p] && t.legEnded(r, r.Legs[p], k, s.Legs[p]) {
			legs[p], legsOK[p] = *r.Legs[p], true
		}
		// Legs go back to 0 after a set, possibly a frame after the sets
		// column changed.
		reset := legs[p] == 0 && (t.legsReset[p] || t.now().Sub(t.lastSetWon) < 30*time.Second)
		read := legsOK[p]
		legsOK[p] = legsOK[p] && legs[p] <= maxCount &&
			(!t.known[k] || legs[p] == s.Legs[p] || legs[p] == s.Legs[p]+1 || reset)
		if legsOK[p] && legs[p] == 0 {
			t.legsReset[p] = false
		}
		if read && !legsOK[p] && t.resyncCount(k, legs[p]) {
			s.Legs[p] = legs[p]
			continue
		}
		t.Rejected = t.Rejected || read && !legsOK[p]
		legWon[p] = setWon[p] || (legsOK[p] && t.known[k] && legs[p] == s.Legs[p]+1)
	}
	var decided [2]int
	for p := 0; p < 2; p++ {
		if setWon[p] {
			decided[p] = LegSet
			ev = append(ev, Event{Type: EvSetWon, Player: s.Names[p], Value: sets[p]})
		}
		// Match format from the header ("First to 3"): sets when the board
		// shows sets, otherwise legs.
		won := s.FirstTo > 0 && ((t.known[key("sets", p)] && setWon[p] && sets[p] == s.FirstTo) ||
			(!t.known[key("sets", p)] && !setsOK[p] && legWon[p] && legs[p] == s.FirstTo))
		if won {
			decided[p] = LegMatch
			ev = append(ev, Event{Type: EvMatchWon, Player: s.Names[p], Value: s.FirstTo})
			ev = append(ev, t.matchEnd(p)...)
			s.Phase = PhaseFinished
		}
		if setsOK[p] {
			s.Sets[p] = sets[p]
			t.known[key("sets", p)] = true
		}
		if legsOK[p] {
			s.Legs[p] = legs[p]
			t.known[key("legs", p)] = true
		}
	}
	for p := 0; p < 2; p++ {
		if !legWon[p] {
			continue
		}
		if co := t.lastLow[p]; co > 0 && !noCheckout[co] {
			if t.legLast == p {
				// The winner also had the visit before: the loser's visit in
				// between left the score unchanged.
				ev = append(ev, t.noScore(1-p)...)
			}
			t.countVisit(p, co)
			if t.fromStart[p] && t.legVisits[p] == 3 && t.legPoints[p]+co == 501 {
				ev = append(ev, Event{Type: EvNineDarter, Player: s.Names[p], Value: co})
			}
			s.HighCheckout[p] = max(s.HighCheckout[p], co)
			ev = append(ev, Event{Type: EvCheckout, Player: s.Names[p], Value: co})
			if co >= 100 {
				ev = append(ev, Event{Type: EvHighFinish, Player: s.Names[p], Value: co})
			}
		}
		ev = append(ev, Event{Type: EvLegWon, Player: s.Names[p], Value: decided[p]})
	}
	if legWon[0] || legWon[1] {
		t.lastLow = [2]int{}
		t.legVisits = [2]int{}
		t.fromStart = [2]bool{}
		t.legPoints = [2]int{}
		t.legLast, t.chance, t.rewound = -1, [2]string{}, [2]int{}
		// Legs start in turns; so do sets, whatever their number of legs.
		if t.starter >= 0 {
			t.starter = 1 - t.starter
		}
		if setWon[0] || setWon[1] {
			t.starter = -1
		}
		t.legOpen = [2]bool{true, true}
		if s.Phase != PhaseFinished {
			ev = append(ev, t.nextLeg()...)
		}
	}
	t.trackDeficit()

	var visited [2]bool
	for p := 0; p < 2; p++ {
		k := key("score", p)
		score, ok := t.confirmNum(k, r.Scores[p])
		// A drop of exactly 180 counts from one frame: the number was read
		// twice in that frame already, and the light effect should not wait.
		if !ok && r.Scores[p] != nil && t.known[k] && s.Scores[p]-*r.Scores[p] == 180 {
			score, ok = *r.Scores[p], true
		}
		// No visit leaves 1. A score only goes up when a new leg starts,
		// and then to a start value (501, or 301/701/1001 in other formats).
		if !ok || score == 1 || score > 1001 {
			t.Rejected = t.Rejected || ok
			continue
		}
		if t.known[k] && (legWon[0] || legWon[1]) && score > s.Scores[p] && score < 501 && 501-score <= 180 {
			// The scoreboard came back after the leg ended with the first
			// visit of the next leg already on it.
			ev = append(ev, t.firstVisit(p, score)...)
			visited[p] = true
			continue
		}
		// A score only rises when a leg starts, and no visit takes off more
		// than 180: that is a misread (310 as 30, 501 to 41) or visits missed
		// while the scoreboard was hidden. Both are taken over only after
		// staying on screen for resyncAfter.
		//
		// A rise to the start score belongs to a new leg only when the leg
		// counter moved or a player was in checkout range. Otherwise the
		// recording jumped back to the start of the leg, and the replayed
		// visits would count twice.
		newLeg := legWon[0] || legWon[1] || t.legOpen[p] || t.lastLow[0] > 0 || t.lastLow[1] > 0
		rewind := score > s.Scores[p] && startScores[score] && !newLeg
		jump := score > s.Scores[p] && (!startScores[score] || rewind) ||
			holdDrops && s.Scores[p]-score > 180
		if t.known[k] && jump {
			if rewind {
				// The replay shows the 180 tile again; it was counted.
				t.last180 = t.now()
			}
			b := &t.blocked[p]
			if b.v != score {
				*b = blockedScore{score, t.now()}
				t.Rejected = true
				continue
			}
			if t.now().Sub(b.since) < resyncAfter {
				continue
			}
			// Take the reading over without events: the accepted value
			// was wrong, so no visit can be derived from it.
			*b = blockedScore{}
			if rewind {
				t.rewound[p] = s.Scores[p]
			}
			s.Scores[p] = score
			if score >= 2 && score <= 170 {
				t.lastLow[p] = score
			}
			continue
		}
		t.blocked[p] = blockedScore{}
		if startScores[score] {
			t.legOpen[p] = false
		}
		if t.rewound[p] > 0 && score != s.Scores[p] {
			back := score == t.rewound[p]
			t.rewound[p] = 0
			if back {
				// The replay reached the score from before the rewind.
				s.Scores[p] = score
				if score >= 2 && score <= 170 {
					t.lastLow[p] = score
				}
				continue
			}
		}
		if visit := s.Scores[p] - score; t.known[k] && !legWon[0] && !legWon[1] && visit > 0 && visit <= 180 {
			if t.chance[p] != "" {
				ev = append(ev, Event{Type: t.chance[p] + "_missed", Player: s.Names[p], Value: s.Scores[p]})
			}
			t.countVisit(p, visit)
			t.legPoints[p] += visit
			visited[p] = true
			ev = append(ev, Event{Type: EvVisit, Player: s.Names[p], Value: visit})
		}
		if t.known[k] && !legWon[0] && !legWon[1] && s.Scores[p]-score == 180 {
			s.Count180[p]++
			t.last180 = t.now()
			ev = append(ev, Event{Type: Ev180, Player: s.Names[p], Value: s.Count180[p]})
		}
		if t.known[k] && score < s.Scores[p] {
			s.LastThrower = p
		}
		// Not after a rewind: the replayed visits are already counted.
		if score == 501 && t.rewound[p] == 0 {
			t.legVisits[p], t.fromStart[p], t.legPoints[p] = 0, true, 0
		}
		s.Scores[p] = score
		t.known[k] = true
		if score >= 2 && score <= 170 {
			t.lastLow[p] = score
		}
	}

	ev = append(ev, t.order(visited)...)
	// Last, after the 180 and any bust the throwing order showed.
	for p := range visited {
		if visited[p] && t.fromStart[p] && t.legVisits[p] == 2 && t.legPoints[p] == 360 {
			ev = append(ev, Event{Type: EvNineWatch, Player: s.Names[p], Value: s.Scores[p]})
		}
	}

	// A caption over a player's numbers left them unread (nil), so the
	// values above stayed. BREAK OF THROW is sent once per appearance;
	// frames without the scoreboard say nothing about it.
	for p := 0; p < 2 && r.Overlay; p++ {
		c := r.Caption[p]
		if !t.stable(key("caption", p), c) || c == t.caption[p] {
			continue
		}
		t.caption[p] = c
		if c == BreakOfThrow && s.Names[p] != "" {
			ev = append(ev, Event{Type: EvBreakOfThrow, Player: s.Names[p]})
		}
	}

	// The 180 tile appears for a few seconds after each 180. Its number is
	// not reliable (it showed the same total after two 180s), so only its
	// appearance counts: it catches a 180 whose score change was missed
	// (replay on screen, scoreboard hidden). A 180 already counted from the
	// score drop within the last minute is not counted twice.
	tile := "-"
	if r.TileCount != nil {
		tile = strconv.Itoa(*r.TileCount)
	}
	if t.stable("tile", tile) {
		shown := tile != "-"
		if shown && !t.tileShown && t.now().Sub(t.last180) > time.Minute {
			e := Event{Type: Ev180}
			if p := s.LastThrower; p >= 0 {
				s.Count180[p]++
				e.Player, e.Value = s.Names[p], s.Count180[p]
			}
			ev = append(ev, e)
			t.last180 = t.now()
		}
		if shown {
			s.TileCount = *r.TileCount
		}
		t.tileShown = shown
	}
	ev = append(ev, t.finishes()...)
	if s.Phase == PhaseFinished && (decided[0] == LegMatch || decided[1] == LegMatch) {
		t.endMatch(r)
	}
	return append(ev, t.phase(r)...)
}

// firstVisit takes over a score below 501 seen in the frame that showed a
// leg end: the first visit of the new leg was thrown while the scoreboard
// was hidden. Legs at the world championship start from 501.
func (t *Tracker) firstVisit(p, score int) []Event {
	s := &t.S
	v := 501 - score
	t.blocked[p] = blockedScore{}
	t.legVisits[p], t.fromStart[p], t.legPoints[p] = 0, true, v
	t.countVisit(p, v)
	s.Scores[p], s.LastThrower = score, p
	t.known[key("score", p)] = true
	if score >= 2 && score <= 170 {
		t.lastLow[p] = score
	}
	ev := []Event{{Type: EvVisit, Player: s.Names[p], Value: v}}
	if v == 180 {
		s.Count180[p]++
		t.last180 = t.now()
		ev = append(ev, Event{Type: Ev180, Player: s.Names[p], Value: s.Count180[p]})
	}
	return ev
}

// countVisit adds a visit of player p to the match and to the leg.
func (t *Tracker) countVisit(p, v int) {
	t.S.visit(p, v)
	t.legVisits[p]++
	if t.fromStart[p] && t.legVisits[p] <= 3 {
		t.S.First9Points[p] += v
		t.S.First9Visits[p]++
	}
}

// resyncCount reports whether a rejected count v has been read for
// resyncAfter, so that it replaces the accepted one (an event missed while
// the scoreboard was hidden, or a misread accepted once).
func (t *Tracker) resyncCount(k string, v int) bool {
	if v > maxCount {
		return false
	}
	if t.blockedCount == nil {
		t.blockedCount = map[string]blockedScore{}
	}
	b, ok := t.blockedCount[k]
	if !ok || b.v != v {
		t.blockedCount[k] = blockedScore{v, t.now()}
		return false
	}
	if t.now().Sub(b.since) < resyncAfter {
		return false
	}
	delete(t.blockedCount, k)
	return true
}

func (t *Tracker) confirmNum(k string, v *int) (int, bool) {
	if v == nil {
		return 0, false
	}
	if !t.stable(k, strconv.Itoa(*v)) {
		return 0, false
	}
	return *v, true
}

// legEnded accepts a set or leg count from a single frame when the whole
// board agrees that a leg just ended: the count went up by exactly one and
// both scores show the same start value, while the last known scores did
// not. Three fields agreeing are as good as two frames, and the light effect
// comes one frame (one to two seconds) earlier.
func (t *Tracker) legEnded(r Reading, v *int, k string, cur int) bool {
	s := t.S
	if v == nil || !t.known[k] || *v != cur+1 || r.Scores[0] == nil || r.Scores[1] == nil {
		return false
	}
	start := *r.Scores[0]
	return start == *r.Scores[1] && startScores[start] &&
		(s.Scores[0] != start || s.Scores[1] != start)
}

func key(f string, p int) string { return f + strconv.Itoa(p) }
