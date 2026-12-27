package game

import "time"

// Snapshot is a match as kept on disk, so that its counts go on after a
// restart of the app.
type Snapshot struct {
	State      State     `json:"state"`
	LegsPerSet int       `json:"legs_per_set"`
	Behind     [2]int    `json:"behind"`
	At         time.Time `json:"at"` // when the scoreboard was last seen
	// Over says the match is won; InSets that its score is in sets.
	Over   bool `json:"over"`
	InSets bool `json:"in_sets"`
}

// Snapshot returns the current match; ok is false while there is none.
func (t *Tracker) Snapshot() (s Snapshot, ok bool) {
	if t.pair == ([2]string{}) {
		return s, false
	}
	return Snapshot{t.S, t.legsPerSet, t.behind, t.lastOverlay, t.over, t.known[key("sets", 0)]}, true
}

// Resume offers a match from before a restart. Like a match that was left
// for a look at another one, it goes on when the same players show up within
// resumeWithin, and is forgotten otherwise.
func (t *Tracker) Resume(s Snapshot) {
	if s.LegsPerSet < 1 || s.LegsPerSet > maxCount {
		return
	}
	t.saved = savedMatch{pair: s.State.Names, s: s.State, legsPerSet: s.LegsPerSet, behind: s.Behind, at: s.At, over: s.Over, inSets: s.InSets}
}

// MatchScore is the match score: sets, or legs when the board shows no sets.
func (t *Tracker) MatchScore() [2]int { return [2]int{t.score(0), t.score(1)} }
