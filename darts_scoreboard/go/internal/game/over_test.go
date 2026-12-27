package game

import (
	"encoding/json"
	"slices"
	"testing"
	"time"
)

// wonMatch is a match Anderson has just won 3:1 in sets.
func wonMatch(t *testing.T) (*Tracker, *time.Time) {
	t.Helper()
	now := time.Date(2026, 12, 27, 20, 0, 0, 0, time.UTC)
	tr := NewTracker()
	tr.now = func() time.Time { return now }
	feed(tr, frame(501, 501, 0, 0, 0, 0), frame(501, 501, 2, 1, 2, 1), frame(40, 101, 2, 1, 2, 1))
	now = now.Add(resyncAfter)
	feed(tr, frame(40, 101, 2, 1, 2, 1))
	if ev := feed(tr, frame(501, 501, 0, 0, 3, 1)); !slices.Contains(types(ev), EvMatchWon) {
		t.Fatalf("no match_won in %v", types(ev))
	}
	return tr, &now
}

// highlight is a leg of the won match shown again, with a nine-darter.
func highlight(tr *Tracker, now *time.Time) []Event {
	var ev []Event
	for _, r := range []Reading{
		frame(501, 501, 1, 1, 2, 1), frame(321, 501, 1, 1, 2, 1), frame(321, 361, 1, 1, 2, 1),
		frame(141, 361, 1, 1, 2, 1), frame(141, 261, 1, 1, 2, 1), frame(501, 501, 2, 1, 2, 1),
		frame(141, 100, 2, 1, 2, 1), frame(501, 501, 0, 0, 3, 1),
	} {
		for range 6 {
			ev = append(ev, tr.Update(r)...)
			*now = now.Add(10 * time.Second)
		}
	}
	return ev
}

func TestHighlightsAfterMatchAreSilent(t *testing.T) {
	tr, now := wonMatch(t)
	if tr.S.OnFinish != [2]bool{} || tr.S.Scores != [2]int{501, 501} {
		t.Errorf("after the match: on finish %v, scores %v", tr.S.OnFinish, tr.S.Scores)
	}
	before := tr.S
	*now = now.Add(12 * time.Minute)
	if ev := highlight(tr, now); len(ev) != 0 {
		t.Errorf("highlights gave %v", ev)
	}
	if tr.S != before {
		t.Errorf("highlights changed the result: %+v, was %+v", tr.S, before)
	}
	if c, ok := tr.WinChance(); !ok || c != 1 {
		t.Errorf("win chance %v %v", c, ok)
	}
	// The next match counts from its first visit.
	next := func(s1, s2 int) Reading {
		r := frame(s1, s2, 0, 0, 0, 0)
		r.Names = [2]string{"Littler", "Williams"}
		return r
	}
	ev := feedAll(tr, next(501, 501), next(321, 501))
	if got := types(ev); !slices.Equal(got, []string{EvStarted, EvVisit, Ev180}) {
		t.Errorf("next match gave %v", got)
	}
	if tr.S.Phase != PhasePlaying || tr.S.Count180 != [2]int{1, 0} {
		t.Errorf("phase %s, 180s %v", tr.S.Phase, tr.S.Count180)
	}
	// Highlights of the first match in its breaks stay silent as well, and
	// the running match goes on afterwards.
	*now = now.Add(20 * time.Minute)
	if ev := highlight(tr, now); len(ev) != 0 || tr.S != before {
		t.Errorf("highlights during the next match gave %v, state %+v", ev, tr.S)
	}
	ev = feedAll(tr, next(321, 441), next(221, 441))
	if got := types(ev); !slices.Equal(got, []string{EvVisit}) || tr.S.Count180 != [2]int{1, 0} {
		t.Errorf("back in the match: %v, 180s %v", got, tr.S.Count180)
	}
}

func TestHighlightsAfterRestart(t *testing.T) {
	tr, now := wonMatch(t)
	s, ok := tr.Snapshot()
	if !ok {
		t.Fatal("no snapshot")
	}
	b, _ := json.Marshal(s)
	var back Snapshot
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	*now = now.Add(time.Hour)
	next := NewTracker()
	next.now = tr.now
	next.Resume(back)
	if ev := highlight(next, now); len(ev) != 0 {
		t.Errorf("highlights after a restart gave %v", ev)
	}
	if next.S.Phase != PhaseFinished || next.MatchScore() != [2]int{3, 1} {
		t.Errorf("phase %s, score %v", next.S.Phase, next.MatchScore())
	}
}

func TestSamePlayersAnotherDay(t *testing.T) {
	tr, _ := wonMatch(t)
	s, _ := tr.Snapshot()
	next := NewTracker()
	next.now = func() time.Time { return s.At.Add(24 * time.Hour) }
	next.Resume(s)
	ev := feedAll(next, frame(501, 501, 0, 0, 0, 0), frame(321, 501, 0, 0, 0, 0))
	if got := types(ev); !slices.Equal(got, []string{EvStarted, EvVisit, Ev180}) {
		t.Errorf("got %v", got)
	}
}

// A misread format ended the match too early: it goes on when the board
// passes the supposed final score.
func TestMatchGoesOnPastFinalScore(t *testing.T) {
	tr, now := wonMatch(t)
	r := frame(501, 501, 0, 0, 3, 2)
	r.Header = "Round 1 - First to 4"
	feed(tr, r)
	if tr.S.Phase != PhaseFinished {
		t.Fatal("two frames alone must not reopen the match")
	}
	*now = now.Add(resyncAfter)
	feed(tr, r)
	if tr.S.Phase != PhasePlaying || tr.S.Sets != [2]int{3, 2} || tr.S.FirstTo != 4 {
		t.Fatalf("phase %s, sets %v, first to %d", tr.S.Phase, tr.S.Sets, tr.S.FirstTo)
	}
	r = frame(321, 501, 0, 0, 3, 2)
	if ev := feed(tr, r); !slices.Contains(types(ev), Ev180) {
		t.Errorf("no 180 after the match went on: %v", types(ev))
	}
}
