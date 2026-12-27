package game

import "strings"

import "time"

// Match phases, for the Home Assistant phase sensor.
const (
	PhaseOff      = "off"      // no watched app in front
	PhasePlaying  = "playing"  // scoreboard on screen
	PhaseBreak    = "break"    // scoreboard gone for a while during a match
	PhaseFinished = "finished" // match won, until the next pair shows up
	PhaseAdvert   = "advert"   // broadcaster's logo gone during a match
)

// Phases lists every phase.
var Phases = []string{PhaseOff, PhasePlaying, PhaseBreak, PhaseFinished, PhaseAdvert}

// breakAfter is how long the scoreboard must be gone before it counts as a
// break; replays and close-ups hide it for a few seconds all the time.
const breakAfter = 60 * time.Second

// advertAfter is how long the scoreboard must be gone, besides the logo,
// before it counts as an advert: a programme trailer in the logo's corner
// during a replay or close-up must not switch the darts mode off.
const advertAfter = 20 * time.Second

func (t *Tracker) phase(r Reading) []Event {
	s := &t.S
	// The 180 tile is match coverage too, even with the scoreboard hidden.
	if r.Overlay || r.TileCount != nil {
		t.lastOverlay = t.now()
	}
	if r.Overlay {
		t.overlayRun++
	} else {
		t.overlayRun = 0
	}
	if r.Logo != nil {
		if *r.Logo {
			t.logoSeen, t.logoGone = true, 0
			t.logoBack++
		} else {
			t.logoGone++
			t.logoBack = 0
		}
	}
	// Adverts: the logo, seen before in this broadcast, is gone in two
	// checks in a row while the scoreboard is gone too. A broadcaster whose
	// logo is never seen keeps the plain break. The scoreboard must be gone
	// for advertAfter too, a trailer can cover the logo for a moment.
	// After a match (finished) the adverts before the next one count too.
	if (s.Phase == PhasePlaying || s.Phase == PhaseBreak || s.Phase == PhaseFinished) && !r.Overlay && t.logoSeen && t.logoGone >= 2 && t.now().Sub(t.lastOverlay) >= advertAfter {
		s.Phase = PhaseAdvert
		return []Event{{Type: EvAdvert}}
	}
	// A match that was won stays finished while its highlights are on.
	playing, pause := PhasePlaying, PhaseBreak
	if t.over {
		playing, pause = PhaseFinished, PhaseFinished
	}
	switch s.Phase {
	case PhaseOff:
		// The scoreboard alone means a match is on, even before both names
		// are read (the app may start mid-match).
		if r.Overlay {
			s.Phase = playing
		}
	case PhasePlaying:
		if !r.Overlay && t.now().Sub(t.lastOverlay) > breakAfter {
			s.Phase = PhaseBreak
			return []Event{{Type: EvBreak}}
		}
	case PhaseAdvert:
		// Back to the match, or to a break until the scoreboard returns.
		if t.overlayRun >= 2 {
			s.Phase = playing
			return []Event{{Type: EvAdvertEnd}}
		}
		if t.logoBack >= 2 {
			s.Phase = pause
			return []Event{{Type: EvAdvertEnd}}
		}
	case PhaseBreak:
		// Two frames in a row, like every other reading: a single frame
		// of a similar graphic must not end the break.
		if t.overlayRun >= 2 {
			s.Phase = PhasePlaying
			return []Event{{Type: EvBreakEnd}}
		}
	}
	return nil
}

// Off marks that no watched app is in front (TV off, other app).
func (t *Tracker) Off() {
	t.S.Phase = PhaseOff
	t.logoGone, t.logoBack = 0, 0
}

// finishes updates OnFinish and reports a set or match dart when a player
// reaches a checkout in the deciding leg.
func (t *Tracker) finishes() []Event {
	s := &t.S
	var ev []Event
	for p := 0; p < 2; p++ {
		sc := s.Scores[p]
		on := t.known[key("score", p)] && sc >= 2 && sc <= 170 && !noCheckout[sc]
		typ := ""
		if on {
			typ = t.decider(p)
		}
		if on && !s.OnFinish[p] && typ != "" {
			ev = append(ev, Event{Type: typ, Player: s.Names[p], Value: sc})
		}
		s.OnFinish[p] = on
		t.chance[p] = typ
	}
	return ev
}

// decider says whether winning the current leg would win the set or match.
func (t *Tracker) decider(p int) string {
	s := t.S
	if t.known[key("sets", p)] {
		if !t.legWinsSet(p) {
			return ""
		}
		if s.FirstTo > 0 && s.Sets[p] == s.FirstTo-1 {
			return EvMatchDart
		}
		return EvSetDart
	}
	if s.FirstTo > 0 && t.known[key("legs", p)] && s.Legs[p] == s.FirstTo-1 {
		return EvMatchDart
	}
	return ""
}

// decidingSet is true while both players are one set from the match.
func (t *Tracker) decidingSet() bool {
	s := t.S
	return s.FirstTo > 0 && s.Sets[0] == s.FirstTo-1 && s.Sets[1] == s.FirstTo-1
}

// legWinsSet says whether winning the current leg wins player p the set.
// In the deciding set a player must lead by two clear legs (the world
// championship rule); when both reach two legs past the usual count
// (5-5 in sets of first to 3) one sudden-death leg decides.
func (t *Tracker) legWinsSet(p int) bool {
	s := t.S
	need := t.legsPerSet
	mine, theirs := s.Legs[p]+1, s.Legs[1-p]
	if !t.decidingSet() {
		return mine == need
	}
	if s.Legs[p] == need+2 && theirs == need+2 {
		return true
	}
	return mine >= need && mine-theirs >= 2
}

// order infers unseen visits from the throwing order: visits alternate, so
// when the same player scores twice in a row the opponent's visit in
// between left the score unchanged (a bust or no score). When both scores
// changed in the same frame the order is unknown.
func (t *Tracker) order(visited [2]bool) []Event {
	switch {
	case visited[0] && visited[1]:
		t.legLast = -1
	case visited[0] || visited[1]:
		p := 0
		if visited[1] {
			p = 1
		}
		var ev []Event
		if t.legLast == p {
			ev = t.noScore(1 - p)
		}
		if t.legLast < 0 && t.fromStart == [2]bool{true, true} && t.legVisits[p] == 1 && t.legVisits[1-p] == 0 {
			t.starter = p
		}
		t.legLast = p
		return ev
	}
	return nil
}

// noScore counts a visit of 0 for player p.
func (t *Tracker) noScore(p int) []Event {
	s := &t.S
	ev := []Event{}
	if t.chance[p] != "" {
		ev = append(ev, Event{Type: t.chance[p] + "_missed", Player: s.Names[p], Value: s.Scores[p]})
	}
	t.countVisit(p, 0)
	return append(ev, Event{Type: EvNoScore, Player: s.Names[p]})
}

// nextLeg reports a deciding or sudden-death leg after a leg ended.
func (t *Tracker) nextLeg() []Event {
	s := t.S
	switch {
	case t.decidingSet() && s.Legs[0] == t.legsPerSet+2 && s.Legs[1] == t.legsPerSet+2:
		return []Event{{Type: EvSuddenDeath}}
	case t.known[key("sets", 0)] && t.known[key("sets", 1)]:
		if t.decidingSet() && t.legWinsSet(0) && t.legWinsSet(1) {
			return []Event{{Type: EvDecidingLeg}}
		}
	case s.FirstTo > 0 && t.known[key("legs", 0)] && s.Legs[0] == s.FirstTo-1 && s.Legs[1] == s.FirstTo-1:
		return []Event{{Type: EvDecidingLeg}}
	}
	return nil
}

// score is the match score of player p: sets, or legs when the board shows
// no sets.
func (t *Tracker) score(p int) int {
	if t.known[key("sets", p)] {
		return t.S.Sets[p]
	}
	return t.S.Legs[p]
}

func (t *Tracker) trackDeficit() {
	for p := 0; p < 2; p++ {
		t.behind[p] = max(t.behind[p], t.score(1-p)-t.score(p))
	}
}

// winnerShown handles the "WINNER" banner: the broadcast shows it in place
// of the scoreboard after the match-winning dart, so the board never shows
// the last leg. Once the banner is read twice, the final score is fed as if
// the board had shown it, which emits the checkout, leg, set and match.
func (t *Tracker) winnerShown(r Reading) []Event {
	s := &t.S
	if r.Overlay || r.Winner == "" || s.Phase == PhaseFinished || s.FirstTo == 0 {
		return nil
	}
	w := MatchName(r.Winner, s.Names[:])
	p := -1
	for i, n := range s.Names {
		if n != "" && strings.EqualFold(w, n) {
			p = i
		}
	}
	if p < 0 || !t.stable("winner", w) {
		return nil
	}
	sets, legs := s.Sets, s.Legs
	if t.known[key("sets", p)] {
		sets[p], legs = s.FirstTo, [2]int{}
	} else {
		legs[p] = s.FirstTo
	}
	f := Reading{Names: s.Names, Header: r.Header, Overlay: true}
	for i := 0; i < 2; i++ {
		start := 501
		f.Sets[i], f.Legs[i], f.Scores[i] = &sets[i], &legs[i], &start
	}
	var ev []Event
	for i := 0; i < 2 && s.Phase != PhaseFinished; i++ {
		ev = append(ev, t.update(f)...)
	}
	if ev == nil {
		ev = []Event{}
	}
	return ev
}

// matchEnd reports a whitewash or a comeback of winner p. It runs before
// the winning count is stored, so the loser's score is final.
func (t *Tracker) matchEnd(p int) []Event {
	var ev []Event
	if t.score(1-p) == 0 {
		ev = append(ev, Event{Type: EvWhitewash, Player: t.S.Names[p]})
	}
	if t.behind[p] >= 2 {
		ev = append(ev, Event{Type: EvComeback, Player: t.S.Names[p], Value: t.behind[p]})
	}
	return ev
}
