package game

import "time"

// Match phases, for the Home Assistant phase sensor.
const (
	PhaseOff      = "off"      // no watched app in front
	PhasePlaying  = "playing"  // scoreboard on screen
	PhaseBreak    = "break"    // scoreboard gone for a while during a match
	PhaseFinished = "finished" // match won, until the next pair shows up
)

// Phases lists every phase.
var Phases = []string{PhaseOff, PhasePlaying, PhaseBreak, PhaseFinished}

// breakAfter is how long the scoreboard must be gone before it counts as a
// break; replays and close-ups hide it for a few seconds all the time.
const breakAfter = 60 * time.Second

func (t *Tracker) phase(r Reading) []Event {
	s := &t.S
	// The 180 tile is match coverage too, even with the scoreboard hidden.
	if r.Overlay || r.TileCount != nil {
		t.lastOverlay = t.now()
	}
	switch s.Phase {
	case PhaseOff:
		// The scoreboard alone means a match is on, even before both names
		// are read (the app may start mid-match).
		if r.Overlay {
			s.Phase = PhasePlaying
		}
	case PhasePlaying:
		if !r.Overlay && t.now().Sub(t.lastOverlay) > breakAfter {
			s.Phase = PhaseBreak
			return []Event{{Type: EvBreak}}
		}
	case PhaseBreak:
		if r.Overlay {
			s.Phase = PhasePlaying
			return []Event{{Type: EvBreakEnd}}
		}
	}
	return nil
}

// Off marks that no watched app is in front (TV off, other app).
func (t *Tracker) Off() {
	t.S.Phase = PhaseOff
}

// finishes updates OnFinish and reports a set or match dart when a player
// reaches a checkout in the deciding leg.
func (t *Tracker) finishes() []Event {
	s := &t.S
	var ev []Event
	for p := 0; p < 2; p++ {
		sc := s.Scores[p]
		on := t.known[key("score", p)] && sc >= 2 && sc <= 170 && !noCheckout[sc]
		if on && !s.OnFinish[p] {
			if typ := t.decider(p); typ != "" {
				ev = append(ev, Event{Type: typ, Player: s.Names[p], Value: sc})
			}
		}
		s.OnFinish[p] = on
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
