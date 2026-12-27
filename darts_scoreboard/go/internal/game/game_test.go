package game

import (
	"os"
	"reflect"
	"slices"
	"testing"
	"time"
)

func ip(n int) *int { return &n }

// frame builds a reading with both players visible.
func frame(s1, s2, l1, l2, set1, set2 int) Reading {
	return Reading{
		Names:   [2]string{"Anderson", "Van der Velde"},
		Sets:    [2]*int{ip(set1), ip(set2)},
		Legs:    [2]*int{ip(l1), ip(l2)},
		Scores:  [2]*int{ip(s1), ip(s2)},
		Header:  "Round 1 - First to 3",
		Overlay: true,
	}
}

// feed sends every reading twice (values are accepted on the second read)
// and collects the events, leaving out visits, match starts and inferred
// visits of 0, which TestVisitsAndStart and TestNoScore cover. Many cases
// let one player throw several visits in a row for brevity.
func feed(t *Tracker, rs ...Reading) []Event {
	var ev []Event
	for _, e := range feedAll(t, rs...) {
		if e.Type != EvVisit && e.Type != EvStarted && e.Type != EvNoScore {
			ev = append(ev, e)
		}
	}
	return ev
}

func feedAll(t *Tracker, rs ...Reading) []Event {
	var ev []Event
	for _, r := range rs {
		ev = append(ev, t.Update(r)...)
		ev = append(ev, t.Update(r)...)
	}
	return ev
}

func types(ev []Event) []string {
	var s []string
	for _, e := range ev {
		s = append(s, e.Type)
	}
	return s
}

func TestOneFrameIsNotEnough(t *testing.T) {
	tr := NewTracker()
	feed(tr, frame(501, 501, 0, 0, 0, 0))
	// An ordinary visit needs two frames (a 180 does not, see
	// Test180FromOneFrame).
	if ev := tr.Update(frame(441, 501, 0, 0, 0, 0)); len(ev) != 0 {
		t.Fatalf("single reading produced events: %v", ev)
	}
	if ev := tr.Update(frame(441, 501, 0, 0, 0, 0)); !reflect.DeepEqual(types(ev), []string{EvVisit}) {
		t.Fatalf("got %v, want a visit", ev)
	}
}

func Test180(t *testing.T) {
	tr := NewTracker()
	ev := feed(tr, frame(501, 501, 0, 0, 0, 0), frame(321, 501, 0, 0, 0, 0), frame(321, 441, 0, 0, 0, 0))
	if !reflect.DeepEqual(ev, []Event{{Type: Ev180, Player: "Anderson", Value: 1}}) {
		t.Fatalf("got %v", ev)
	}
}

func TestMissedVisitsGiveNo180(t *testing.T) {
	tr := NewTracker()
	// Two visits of 100 and 80 while the scoreboard was hidden.
	if ev := feed(tr, frame(501, 501, 0, 0, 0, 0), frame(321+0, 501, 0, 0, 0, 0)); len(ev) != 1 {
		t.Fatalf("setup: %v", ev)
	}
	if ev := feed(tr, frame(101, 501, 0, 0, 0, 0)); len(ev) != 0 {
		t.Fatalf("delta 220 must not count: %v", ev)
	}
}

func TestCheckoutAndLeg(t *testing.T) {
	tr := NewTracker()
	ev := feed(tr,
		frame(501, 501, 0, 0, 0, 0),
		frame(121, 200, 0, 0, 0, 0),
		// Graphic shows the new leg: both back to 501, legs moved.
		frame(501, 501, 1, 0, 0, 0),
	)
	want := []Event{
		{Type: EvCheckout, Player: "Anderson", Value: 121},
		{Type: EvHighFinish, Player: "Anderson", Value: 121},
		{Type: EvLegWon, Player: "Anderson"},
	}
	if !reflect.DeepEqual(ev, want) {
		t.Fatalf("got %v, want %v", ev, want)
	}
}

func TestCheckoutWhenScoresResetBeforeLegs(t *testing.T) {
	tr := NewTracker()
	ev := feed(tr,
		frame(501, 501, 0, 0, 0, 0),
		frame(40, 200, 0, 0, 0, 0),
		frame(501, 501, 0, 0, 0, 0), // scores reset first
		frame(501, 501, 1, 0, 0, 0), // then the leg counter
	)
	want := []Event{{Type: EvCheckout, Player: "Anderson", Value: 40}, {Type: EvLegWon, Player: "Anderson"}}
	if !reflect.DeepEqual(ev, want) {
		t.Fatalf("got %v, want %v", ev, want)
	}
}

func TestSetAndMatch(t *testing.T) {
	tr := NewTracker()
	ev := feed(tr,
		frame(501, 501, 2, 0, 2, 0),
		frame(32, 100, 2, 0, 2, 0),
		frame(501, 501, 0, 0, 3, 0),
	)
	got := types(ev)
	want := []string{EvMatchDart, EvSetWon, EvMatchWon, EvWhitewash, EvCheckout, EvLegWon}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestTileCatchesMissed180Once(t *testing.T) {
	tr := NewTracker()
	clock := time.Date(2026, 12, 13, 22, 0, 0, 0, time.UTC)
	tr.now = func() time.Time { return clock }
	tile := func(n int) Reading { return Reading{TileCount: ip(n)} }
	hidden := Reading{}

	// A 180 read from the score, then the tile: counted once.
	ev := feed(tr, frame(501, 501, 0, 0, 0, 0), frame(501, 321, 0, 0, 0, 0), tile(3), hidden)
	if !reflect.DeepEqual(ev, []Event{{Type: Ev180, Player: "Van der Velde", Value: 1}}) {
		t.Fatalf("got %v", ev)
	}

	// Van der Velde scores 60 on screen, then the scoreboard misses his
	// next 180 and only the tile shows (with a stale number).
	clock = clock.Add(2 * time.Minute)
	ev = feed(tr, frame(501, 261, 0, 0, 0, 0), tile(3))
	if !reflect.DeepEqual(ev, []Event{{Type: Ev180, Player: "Van der Velde", Value: 2}}) {
		t.Fatalf("got %v", ev)
	}
	// The tile staying on screen is not a new 180.
	clock = clock.Add(2 * time.Minute)
	if ev = feed(tr, tile(3)); len(ev) != 0 {
		t.Fatalf("got %v", ev)
	}
}

func TestNewMatchResetsCounters(t *testing.T) {
	tr := NewTracker()
	feed(tr, frame(501, 501, 0, 0, 0, 0), frame(321, 501, 0, 0, 0, 0))
	r := frame(501, 501, 0, 0, 0, 0)
	r.Names = [2]string{"Littler", "Humphries"}
	feed(tr, r)
	if tr.S.Count180 != [2]int{} {
		t.Fatalf("180 counter not reset: %v", tr.S.Count180)
	}
}

func TestOneNameChangeIsNoNewMatch(t *testing.T) {
	tr := NewTracker()
	feed(tr, frame(501, 501, 0, 0, 0, 0), frame(321, 501, 0, 0, 0, 0))
	r := frame(321, 501, 0, 0, 0, 0)
	r.Names[1] = "Van der Veld"
	if ev := feedAll(tr, r, r); len(ev) != 0 {
		t.Fatalf("got %v", ev)
	}
	if tr.S.Count180 != [2]int{1, 0} || tr.S.Names[1] != "Van der Veld" {
		t.Fatalf("180s %v, names %v", tr.S.Count180, tr.S.Names)
	}
}

func TestScoreboardStartsPlayingWithoutNames(t *testing.T) {
	tr := NewTracker()
	r := frame(501, 501, 0, 0, 0, 0)
	r.Names = [2]string{}
	feed(tr, r)
	if tr.S.Phase != PhasePlaying {
		t.Fatalf("phase %s", tr.S.Phase)
	}
}

func TestRulesRejectMisreads(t *testing.T) {
	tr := NewTracker()
	feed(tr, frame(501, 501, 0, 0, 0, 0), frame(141, 501, 0, 0, 0, 0))
	// 141 misread as 441 (score up, not a start value) and as 1 (no visit
	// leaves 1): both ignored.
	if ev := feed(tr, frame(441, 501, 0, 0, 0, 0), frame(1, 501, 0, 0, 0, 0)); len(ev) != 0 {
		t.Fatalf("got %v", ev)
	}
	if tr.S.Scores[0] != 141 {
		t.Fatalf("score %d, want 141 kept", tr.S.Scores[0])
	}
	// Legs jumping from 0 to 4 is a misread too.
	if ev := feed(tr, frame(141, 501, 4, 0, 0, 0)); len(ev) != 0 || tr.S.Legs[0] != 0 {
		t.Fatalf("got %v, legs %d", ev, tr.S.Legs[0])
	}
}

func TestBogeyNumberIsNoCheckout(t *testing.T) {
	tr := NewTracker()
	// 169 cannot be checked out, so a leg won from there means the real
	// last score was missed: report the leg but no checkout value.
	ev := feed(tr, frame(501, 501, 0, 0, 0, 0), frame(169, 300, 0, 0, 0, 0), frame(501, 501, 1, 0, 0, 0))
	if !reflect.DeepEqual(types(ev), []string{EvLegWon}) {
		t.Fatalf("got %v", ev)
	}
}

func TestLegsOnlyMatch(t *testing.T) {
	tr := NewTracker()
	leg := func(s1, l1 int) Reading {
		r := frame(s1, 501, l1, 0, 0, 0)
		r.Sets = [2]*int{}
		r.Header = "Quarter-final - First to 6"
		return r
	}
	ev := feed(tr, leg(501, 5), leg(36, 5), leg(501, 6))
	if !reflect.DeepEqual(types(ev), []string{EvMatchDart, EvMatchWon, EvWhitewash, EvCheckout, EvLegWon}) {
		t.Fatalf("got %v", types(ev))
	}
}

func TestVisitsAndStart(t *testing.T) {
	tr := NewTracker()
	ev := feedAll(tr, frame(501, 501, 0, 0, 0, 0), frame(441, 501, 0, 0, 0, 0), frame(441, 401, 0, 0, 0, 0))
	want := []Event{
		{Type: EvStarted, Player: "Anderson vs Van der Velde"},
		{Type: EvVisit, Player: "Anderson", Value: 60},
		{Type: EvVisit, Player: "Van der Velde", Value: 100},
	}
	if !reflect.DeepEqual(ev, want) {
		t.Fatalf("got %v", ev)
	}
	if tr.S.NextThrower() != 0 {
		t.Fatalf("next thrower %d, want 0", tr.S.NextThrower())
	}
}

func TestSetDart(t *testing.T) {
	tr := NewTracker()
	// 2 legs up in a first-to-3-legs set, not yet on the match.
	ev := feed(tr, frame(501, 501, 2, 0, 0, 0), frame(200, 501, 2, 0, 0, 0), frame(96, 501, 2, 0, 0, 0))
	if !reflect.DeepEqual(ev, []Event{{Type: EvSetDart, Player: "Anderson", Value: 96}}) {
		t.Fatalf("got %v", ev)
	}
	// Staying on a finish is not a new set dart, but the visit missed it.
	if ev := feed(tr, frame(40, 501, 2, 0, 0, 0)); !reflect.DeepEqual(ev, []Event{{Type: EvSetDartMissed, Player: "Anderson", Value: 96}}) {
		t.Fatalf("got %v", ev)
	}
}

func TestPhases(t *testing.T) {
	tr := NewTracker()
	clock := time.Date(2026, 12, 13, 22, 0, 0, 0, time.UTC)
	tr.now = func() time.Time { return clock }
	hidden := Reading{}

	feed(tr, frame(501, 501, 0, 0, 0, 0))
	if tr.S.Phase != PhasePlaying {
		t.Fatalf("phase %s", tr.S.Phase)
	}
	// A short replay is no break.
	clock = clock.Add(20 * time.Second)
	if ev := feed(tr, hidden); len(ev) != 0 || tr.S.Phase != PhasePlaying {
		t.Fatalf("got %v, phase %s", ev, tr.S.Phase)
	}
	clock = clock.Add(50 * time.Second)
	if ev := feed(tr, hidden); !reflect.DeepEqual(types(ev), []string{EvBreak}) {
		t.Fatalf("got %v", ev)
	}
	if ev := feed(tr, frame(501, 501, 0, 0, 0, 0)); !reflect.DeepEqual(types(ev), []string{EvBreakEnd}) {
		t.Fatalf("got %v", ev)
	}
	tr.Off()
	if tr.S.Phase != PhaseOff {
		t.Fatalf("phase %s", tr.S.Phase)
	}
	feed(tr, frame(501, 501, 0, 0, 0, 0))
	if tr.S.Phase != PhasePlaying {
		t.Fatalf("phase after Off %s", tr.S.Phase)
	}
}

func TestLegFromOneFrame(t *testing.T) {
	tr := NewTracker()
	feed(tr, frame(501, 501, 0, 0, 0, 0), frame(40, 200, 0, 0, 0, 0))
	// Legs up by one and both scores back to 501 in the same frame: the
	// leg counts at once, without waiting for a second frame.
	ev := tr.Update(frame(501, 501, 1, 0, 0, 0))
	if !reflect.DeepEqual(types(ev), []string{EvCheckout, EvLegWon}) {
		t.Fatalf("got %v", ev)
	}
	// The second frame must not count it again.
	if ev := tr.Update(frame(501, 501, 1, 0, 0, 0)); len(ev) != 0 {
		t.Fatalf("second frame: %v", ev)
	}
	// A legs misread without the scores reset still needs two frames.
	tr.Update(frame(301, 501, 1, 0, 0, 0))
	tr.Update(frame(301, 501, 1, 0, 0, 0))
	if ev := tr.Update(frame(301, 501, 2, 0, 0, 0)); len(ev) != 0 {
		t.Fatalf("legs alone: %v", ev)
	}
}

func TestFinishKeptWhileGreyedOut(t *testing.T) {
	tr := NewTracker()
	r := frame(501, 501, 0, 0, 0, 0)
	feed(tr, r)
	r = frame(40, 501, 0, 0, 0, 0)
	r.Finish[0] = "D20"
	feed(tr, r)
	// Opponent throws: the box is greyed and reads as nothing.
	feed(tr, frame(40, 401, 0, 0, 0, 0))
	if tr.S.Finish[0] != "D20" {
		t.Fatalf("finish %q, want D20 kept", tr.S.Finish[0])
	}
	// The score changes: the old path no longer applies.
	feed(tr, frame(32, 401, 0, 0, 0, 0))
	if tr.S.Finish[0] != "" {
		t.Fatalf("finish %q after score change", tr.S.Finish[0])
	}
}

func Test180FromOneFrame(t *testing.T) {
	tr := NewTracker()
	feed(tr, frame(501, 501, 0, 0, 0, 0))
	ev := tr.Update(frame(321, 501, 0, 0, 0, 0))
	if !reflect.DeepEqual(types(ev), []string{EvVisit, Ev180}) {
		t.Fatalf("got %v", ev)
	}
	if ev := tr.Update(frame(321, 501, 0, 0, 0, 0)); len(ev) != 0 {
		t.Fatalf("second frame: %v", ev)
	}
}

func TestStatistics(t *testing.T) {
	tr := NewTracker()
	feed(tr,
		frame(501, 501, 0, 0, 0, 0),
		frame(361, 501, 0, 0, 0, 0), // 140
		frame(361, 401, 0, 0, 0, 0), // 100
		frame(181, 401, 0, 0, 0, 0), // 180
		frame(181, 341, 0, 0, 0, 0),
		frame(81, 341, 0, 0, 0, 0),  // 100
		frame(501, 501, 1, 0, 0, 0), // checkout 81
	)
	s := tr.S
	if s.Visits[0] != 4 || s.Points[0] != 501 || s.Count140[0] != 1 || s.Count100[0] != 1 || s.HighCheckout[0] != 81 {
		t.Fatalf("stats %+v", s)
	}
	if a := s.Average(0); a != 125.25 {
		t.Fatalf("average %v", a)
	}
	if s.LastVisit != 81 || s.LastVisitBy != "Anderson" {
		t.Fatalf("last visit %d by %q", s.LastVisit, s.LastVisitBy)
	}
}

func TestWrongScoreIsReplaced(t *testing.T) {
	tr := NewTracker()
	clock := time.Unix(0, 0)
	tr.now = func() time.Time { return clock }
	step := func(f Reading) []Event {
		clock = clock.Add(500 * time.Millisecond)
		return tr.Update(f)
	}
	step(frame(170, 2, 0, 0, 0, 0)) // misread, confirmed by the next frame
	step(frame(170, 2, 0, 0, 0, 0))
	if tr.S.Scores != [2]int{170, 2} {
		t.Fatalf("scores %v", tr.S.Scores)
	}
	var ev []Event
	for i := 0; i < 8; i++ {
		ev = append(ev, step(frame(131, 341, 0, 0, 0, 0))...)
	}
	if tr.S.Scores != [2]int{131, 341} {
		t.Fatalf("scores %v after resync", tr.S.Scores)
	}
	for _, e := range ev {
		if (e.Type == EvVisit || e.Type == Ev180) && e.Player == "Van der Velde" {
			t.Fatalf("event from a resync: %+v", e)
		}
	}
	// A real visit afterwards is reported again.
	step(frame(131, 241, 0, 0, 0, 0))
	if ev := step(frame(131, 241, 0, 0, 0, 0)); len(ev) == 0 || ev[0].Type != EvVisit || ev[0].Value != 100 {
		t.Fatalf("visit after resync: %+v", ev)
	}
}

func TestNineDarter(t *testing.T) {
	tr := NewTracker()
	ev := feedAll(tr,
		frame(501, 501, 0, 0, 0, 0),
		frame(321, 501, 0, 0, 0, 0), // 180
		frame(321, 401, 0, 0, 0, 0),
		frame(141, 401, 0, 0, 0, 0), // 180
		frame(141, 301, 0, 0, 0, 0),
		frame(501, 501, 1, 0, 0, 0), // 141 checkout
	)
	if !hasEvent(ev, EvNineDarter, "Anderson", 141) {
		t.Fatalf("no nine-darter in %+v", ev)
	}
	// Twelve darts are no nine-darter.
	tr = NewTracker()
	ev = feedAll(tr,
		frame(501, 501, 0, 0, 0, 0),
		frame(401, 501, 0, 0, 0, 0),
		frame(401, 401, 0, 0, 0, 0),
		frame(221, 401, 0, 0, 0, 0),
		frame(221, 301, 0, 0, 0, 0),
		frame(141, 301, 0, 0, 0, 0),
		frame(141, 201, 0, 0, 0, 0),
		frame(501, 501, 1, 0, 0, 0),
	)
	if hasEvent(ev, EvNineDarter, "Anderson", 141) {
		t.Fatalf("nine-darter after twelve darts: %+v", ev)
	}
	// Visits missed while the scoreboard was hidden (367 to 64 is more than
	// one visit): three counted visits are no nine-darter.
	tr = NewTracker()
	ev = feedAll(tr,
		frame(501, 501, 0, 0, 0, 0),
		frame(367, 501, 0, 0, 0, 0),
		frame(367, 401, 0, 0, 0, 0),
		frame(64, 401, 0, 0, 0, 0),
		frame(64, 355, 0, 0, 0, 0),
		frame(501, 501, 1, 0, 0, 0),
	)
	if hasEvent(ev, EvNineDarter, "Anderson", 64) {
		t.Fatalf("nine-darter with missed visits: %+v", ev)
	}
}

func TestLegWonSaysSetAndMatch(t *testing.T) {
	tr := NewTracker()
	ev := feedAll(tr,
		frame(501, 501, 2, 0, 0, 0),
		frame(40, 501, 2, 0, 0, 0),
		frame(501, 501, 0, 0, 1, 0),
	)
	if !hasEvent(ev, EvLegWon, "Anderson", LegSet) {
		t.Fatalf("leg_won without set mark: %+v", ev)
	}
}

func hasEvent(ev []Event, typ, player string, value int) bool {
	for _, e := range ev {
		if e.Type == typ && e.Player == player && e.Value == value {
			return true
		}
	}
	return false
}

func TestBestOfHeader(t *testing.T) {
	tr := NewTracker()
	f := frame(501, 501, 0, 0, 0, 0)
	f.Header = "Final - Best of 11"
	tr.Update(f)
	tr.Update(f)
	if tr.S.FirstTo != 6 {
		t.Fatalf("first to %d", tr.S.FirstTo)
	}
}

func TestDecidingSetNeedsTwoClearLegs(t *testing.T) {
	tr := NewTracker()
	tr.S.FirstTo = 3
	tr.S.Sets = [2]int{2, 2}
	tr.known[key("sets", 0)], tr.known[key("sets", 1)] = true, true
	cases := []struct {
		legs [2]int
		want bool
	}{
		{[2]int{2, 0}, true},  // 3-0 wins
		{[2]int{2, 2}, false}, // 3-2 does not
		{[2]int{3, 2}, true},  // 4-2 wins
		{[2]int{4, 4}, false}, // 5-4 does not
		{[2]int{5, 5}, true},  // sudden death at 5-5
	}
	for _, c := range cases {
		tr.S.Legs = c.legs
		if got := tr.legWinsSet(0); got != c.want {
			t.Errorf("legs %v: %v, want %v", c.legs, got, c.want)
		}
	}
	// Outside the deciding set the usual count applies.
	tr.S.Sets = [2]int{1, 2}
	tr.S.Legs = [2]int{2, 2}
	if !tr.legWinsSet(0) {
		t.Error("3-2 in a normal set should win it")
	}
}

func TestNoScore(t *testing.T) {
	tr := NewTracker()
	// Anderson 60, Van der Velde 100, Anderson 100, then Anderson again:
	// Van der Velde's visit in between scored nothing.
	ev := feedAll(tr, frame(501, 501, 0, 0, 0, 0), frame(441, 501, 0, 0, 0, 0), frame(441, 401, 0, 0, 0, 0),
		frame(341, 401, 0, 0, 0, 0), frame(241, 401, 0, 0, 0, 0))
	var got []Event
	for _, e := range ev {
		if e.Type == EvNoScore {
			got = append(got, e)
		}
	}
	if !reflect.DeepEqual(got, []Event{{Type: EvNoScore, Player: "Van der Velde"}}) {
		t.Fatalf("got %v", got)
	}
	if tr.S.Visits[1] != 2 || tr.S.Average(1) != 50 {
		t.Fatalf("visits %d, average %v", tr.S.Visits[1], tr.S.Average(1))
	}
	// Both scores changing in one frame (scoreboard was hidden): order
	// unknown, nothing inferred, also not on the next visit.
	if ev := feed(tr, frame(141, 301, 0, 0, 0, 0), frame(41, 301, 0, 0, 0, 0)); len(ev) != 0 {
		t.Fatalf("got %v", ev)
	}
	if tr.S.Visits[1] != 3 {
		t.Fatalf("visits %d", tr.S.Visits[1])
	}
}

func TestOwnBustIsNoNineDarter(t *testing.T) {
	tr := NewTracker()
	// Anderson 180, Van der Velde 100, Anderson 180, Van der Velde 100,
	// Anderson busts (unseen), Van der Velde 100, Anderson checks out 141:
	// four visits for Anderson, no nine-darter.
	ev := feed(tr, frame(501, 501, 0, 0, 0, 0), frame(321, 501, 0, 0, 0, 0), frame(321, 401, 0, 0, 0, 0),
		frame(141, 401, 0, 0, 0, 0), frame(141, 301, 0, 0, 0, 0), frame(141, 201, 0, 0, 0, 0), frame(501, 501, 1, 0, 0, 0))
	want := []string{Ev180, Ev180, EvNineWatch, EvCheckout, EvHighFinish, EvLegWon}
	if !reflect.DeepEqual(types(ev), want) {
		t.Fatalf("got %v", types(ev))
	}
	if tr.S.Visits[0] != 4 {
		t.Fatalf("visits %d", tr.S.Visits[0])
	}
}

func TestBustBeforeCheckout(t *testing.T) {
	tr := NewTracker()
	// Van der Velde busts (unseen) between Anderson's visits; Anderson's
	// checkout right after his own visit infers it.
	ev := feedAll(tr, frame(200, 501, 0, 0, 0, 0), frame(140, 501, 0, 0, 0, 0), frame(140, 461, 0, 0, 0, 0),
		frame(40, 461, 0, 0, 0, 0), frame(501, 501, 1, 0, 0, 0))
	if !reflect.DeepEqual(types(ev)[len(ev)-3:], []string{EvNoScore, EvCheckout, EvLegWon}) {
		t.Fatalf("got %v", types(ev))
	}
}

func TestMatchDartMissedByBust(t *testing.T) {
	tr := NewTracker()
	leg := func(s1, s2 int) Reading {
		r := frame(s1, s2, 5, 3, 0, 0)
		r.Sets = [2]*int{}
		r.Header = "First to 6"
		return r
	}
	// Anderson gets on 40 for the match, Van der Velde scores, Anderson
	// busts (unseen), Van der Velde scores again.
	ev := feed(tr, leg(501, 501), leg(40, 501), leg(40, 401), leg(40, 301))
	want := []Event{{Type: EvMatchDart, Player: "Anderson", Value: 40}, {Type: EvMatchDartMissed, Player: "Anderson", Value: 40}}
	if !reflect.DeepEqual(ev, want) {
		t.Fatalf("got %v", ev)
	}
}

func TestDecidingLeg(t *testing.T) {
	tr := NewTracker()
	leg := func(l1, l2 int) Reading {
		r := frame(501, 501, l1, l2, 0, 0)
		r.Sets = [2]*int{}
		r.Header = "First to 6"
		return r
	}
	mid := leg(5, 4)
	mid.Scores[1] = ip(80)
	ev := feed(tr, leg(5, 4), mid, leg(5, 5))
	if !reflect.DeepEqual(types(ev), []string{EvCheckout, EvLegWon, EvDecidingLeg}) {
		t.Fatalf("got %v", types(ev))
	}
}

func TestSuddenDeath(t *testing.T) {
	tr := NewTracker()
	// Deciding set of a first-to-4-sets match; sets of first to 3 legs.
	f := func(l1, l2 int) Reading {
		r := frame(501, 501, l1, l2, 3, 3)
		r.Header = "Final - First to 4"
		return r
	}
	mid := f(4, 5)
	mid.Scores[0] = ip(60)
	ev := feed(tr, f(4, 5), mid, f(5, 5))
	if !reflect.DeepEqual(types(ev), []string{EvCheckout, EvLegWon, EvSuddenDeath}) {
		t.Fatalf("got %v", types(ev))
	}
}

func TestComeback(t *testing.T) {
	tr := NewTracker()
	f := func(s1, s2, set1, set2 int) Reading {
		r := frame(s1, s2, 0, 0, set1, set2)
		r.Header = "First to 3"
		return r
	}
	ev := feed(tr, f(501, 501, 0, 1), f(501, 501, 0, 2), f(501, 501, 1, 2), f(501, 501, 2, 2), f(32, 501, 2, 2), f(501, 501, 3, 2))
	var got []Event
	for _, e := range ev {
		if e.Type == EvComeback || e.Type == EvWhitewash {
			got = append(got, e)
		}
	}
	if !reflect.DeepEqual(got, []Event{{Type: EvComeback, Player: "Anderson", Value: 2}}) {
		t.Fatalf("got %v", ev)
	}
}

func TestRejectedFlag(t *testing.T) {
	tr := NewTracker()
	feed(tr, frame(501, 501, 0, 0, 0, 0), frame(141, 501, 0, 0, 0, 0))
	tr.Update(frame(141, 501, 4, 0, 0, 0))
	if tr.Update(frame(141, 501, 4, 0, 0, 0)); !tr.Rejected {
		t.Fatal("legs jump not flagged")
	}
	if tr.Update(frame(141, 501, 0, 0, 0, 0)); tr.Rejected {
		t.Fatal("ordinary frame flagged")
	}
}

func TestFirstVisitAfterHiddenLegEnd(t *testing.T) {
	tr := NewTracker()
	// The leg ends while the scoreboard is hidden; it returns with the
	// next leg's first visit (60) already on it.
	ev := feedAll(tr, frame(501, 501, 0, 0, 0, 0), frame(441, 501, 0, 0, 0, 0), frame(441, 100, 0, 0, 0, 0),
		frame(501, 441, 0, 1, 0, 0))
	if last := ev[len(ev)-1]; last != (Event{Type: EvVisit, Player: "Van der Velde", Value: 60}) {
		t.Fatalf("got %v", ev)
	}
	if tr.S.Scores[1] != 441 || tr.S.Visits[1] != 2 {
		t.Fatalf("score %d, visits %d", tr.S.Scores[1], tr.S.Visits[1])
	}
}

func TestBreakNeedsTwoFrames(t *testing.T) {
	tr := NewTracker()
	clock := time.Date(2026, 12, 13, 22, 0, 0, 0, time.UTC)
	tr.now = func() time.Time { return clock }
	feed(tr, frame(501, 501, 0, 0, 0, 0))
	clock = clock.Add(2 * time.Minute)
	if ev := tr.Update(Reading{}); !reflect.DeepEqual(types(ev), []string{EvBreak}) {
		t.Fatalf("got %v", ev)
	}
	// One frame of scoreboard, then gone again: still a break.
	if ev := tr.Update(frame(501, 501, 0, 0, 0, 0)); len(ev) != 0 {
		t.Fatalf("got %v", ev)
	}
	tr.Update(Reading{})
	if tr.S.Phase != PhaseBreak {
		t.Fatalf("phase %s", tr.S.Phase)
	}
	tr.Update(frame(501, 501, 0, 0, 0, 0))
	if ev := tr.Update(frame(501, 501, 0, 0, 0, 0)); !reflect.DeepEqual(types(ev), []string{EvBreakEnd}) {
		t.Fatalf("got %v", ev)
	}
}

func TestLostDigitIsNoScore(t *testing.T) {
	holdDrops = true
	defer func() { holdDrops = false }()
	tr := NewTracker()
	clock := time.Date(2026, 12, 13, 22, 0, 0, 0, time.UTC)
	tr.now = func() time.Time { return clock }
	feed(tr, frame(501, 501, 2, 0, 0, 0), frame(410, 501, 2, 0, 0, 0), frame(310, 501, 2, 0, 0, 0))
	// 310 read as 30 for two frames: a drop of 280 is no visit.
	if ev := feed(tr, frame(30, 501, 2, 0, 0, 0)); len(ev) != 0 || tr.S.Scores[0] != 310 {
		t.Fatalf("got %v, score %d", ev, tr.S.Scores[0])
	}
	// The same reading staying on screen is taken over.
	clock = clock.Add(4 * time.Second)
	if ev := feed(tr, frame(30, 501, 2, 0, 0, 0)); tr.S.Scores[0] != 30 {
		t.Fatalf("got %v, score %d", ev, tr.S.Scores[0])
	}
}

func TestImpossibleDropIsNoSetDart(t *testing.T) {
	holdDrops = true
	defer func() { holdDrops = false }()
	tr := NewTracker()
	clock := time.Date(2026, 12, 21, 21, 49, 0, 0, time.UTC)
	tr.now = func() time.Time { return clock }
	feed(tr, frame(501, 501, 2, 0, 0, 0))
	// 441 read as 41 for a moment: no set dart, and the visit of 60 counts.
	if ev := feedAll(tr, frame(41, 501, 2, 0, 0, 0)); len(ev) != 0 || tr.S.Scores[0] != 501 {
		t.Fatalf("got %v, score %d", ev, tr.S.Scores[0])
	}
	ev := feedAll(tr, frame(441, 501, 2, 0, 0, 0))
	if len(ev) != 1 || ev[0].Type != EvVisit || ev[0].Value != 60 {
		t.Fatalf("got %v", ev)
	}
}

func TestPartialPathOnlyAtTheOche(t *testing.T) {
	tr := NewTracker()
	r := frame(501, 501, 0, 0, 0, 0)
	feed(tr, r, frame(87, 501, 0, 0, 0, 0)) // Anderson threw last
	// Anderson waits: "T7 D18" (57) at 87 is a misread.
	w := frame(87, 501, 0, 0, 0, 0)
	w.Finish[0], w.FinishPartial[0] = "T7 D18", true
	feed(tr, w)
	if tr.S.Finish[0] != "" {
		t.Fatalf("finish %q", tr.S.Finish[0])
	}
	// Van der Velde at the oche: a partial path is the darts left.
	v := frame(87, 100, 0, 0, 0, 0)
	feed(tr, v)
	feed(tr, frame(87, 401, 0, 0, 0, 0))
	o := frame(87, 401, 0, 0, 0, 0)
	o.Finish[0], o.FinishPartial[0] = "D16", true
	feed(tr, o)
	if tr.S.Finish[0] != "D16" {
		t.Fatalf("finish %q", tr.S.Finish[0])
	}
}

func TestWinnerBanner(t *testing.T) {
	tr := NewTracker()
	feed(tr, frame(501, 501, 0, 0, 2, 0), frame(40, 501, 0, 0, 2, 0))
	// The board goes away after the match dart; the banner shows instead.
	b := Reading{Winner: "Andersen"}
	got := feed(tr, b)
	want := []string{EvMatchWon, EvWhitewash, EvSetWon}
	for _, w := range want {
		found := false
		for _, e := range got {
			found = found || e.Type == w && e.Player == "Anderson"
		}
		if !found {
			t.Errorf("no %s in %v", w, got)
		}
	}
	if tr.S.Phase != PhaseFinished {
		t.Fatalf("phase %s", tr.S.Phase)
	}
	if ev := feed(tr, b, frame(501, 501, 0, 0, 3, 0)); len(ev) != 0 {
		t.Fatalf("again: %v", ev)
	}
	// An unknown name does nothing.
	tr = NewTracker()
	feed(tr, frame(40, 501, 0, 0, 2, 0))
	if ev := feed(tr, Reading{Winner: "Price"}); len(ev) != 0 {
		t.Fatalf("got %v", ev)
	}
}

func TestRewoundRecordingCountsNoVisitTwice(t *testing.T) {
	for _, wait := range []time.Duration{time.Second, 5 * time.Second} {
		tr := NewTracker()
		clock := time.Date(2026, 12, 14, 20, 0, 0, 0, time.UTC)
		tr.now = func() time.Time { return clock }
		feed(tr, frame(501, 501, 1, 0, 0, 0))
		if ev := feed(tr, frame(321, 501, 1, 0, 0, 0)); len(ev) != 1 || ev[0].Type != Ev180 {
			t.Fatalf("first 180: %v", ev)
		}
		// The paused recording resumes a few seconds early: 501 again,
		// then the same 180 a second time.
		feed(tr, frame(501, 501, 1, 0, 0, 0))
		clock = clock.Add(wait)
		feed(tr, frame(501, 501, 1, 0, 0, 0))
		ev := feed(tr, frame(321, 501, 1, 0, 0, 0))
		tile := frame(321, 501, 1, 0, 0, 0)
		tile.TileCount = ip(1)
		ev = append(ev, feed(tr, tile)...)
		if len(ev) != 0 || tr.S.Count180[0] != 1 || tr.S.Scores[0] != 321 {
			t.Fatalf("wait %v: got %v, 180s %d, score %d", wait, ev, tr.S.Count180[0], tr.S.Scores[0])
		}
		// The game goes on as normal.
		clock = clock.Add(2 * time.Minute)
		if ev := feed(tr, frame(141, 501, 1, 0, 0, 0)); !reflect.DeepEqual(types(ev), []string{Ev180, EvNineWatch}) {
			t.Fatalf("wait %v: next 180: %v", wait, ev)
		}
	}
}

func TestAdvertFromLogo(t *testing.T) {
	tr := NewTracker()
	clock := time.Date(2026, 12, 15, 20, 0, 0, 0, time.UTC)
	tr.now = func() time.Time { return clock }
	on, off := true, false
	// Each logo check is one frame.
	check := func(r Reading, v *bool) []Event { r.Logo = v; return tr.Update(r) }
	play := frame(501, 501, 0, 0, 0, 0)
	feed(tr, play)
	check(play, &on)
	gone := Reading{Names: play.Names}
	clock = clock.Add(advertAfter)
	// One check without the logo is not enough.
	if ev := check(gone, &off); len(ev) != 0 || tr.S.Phase != PhasePlaying {
		t.Fatalf("got %v, phase %s", ev, tr.S.Phase)
	}
	ev := check(gone, &off)
	if len(ev) != 1 || ev[0].Type != EvAdvert || tr.S.Phase != PhaseAdvert {
		t.Fatalf("got %v, phase %s", ev, tr.S.Phase)
	}
	// Frames without a check change nothing.
	if ev := feed(tr, gone); len(ev) != 0 || tr.S.Phase != PhaseAdvert {
		t.Fatalf("got %v, phase %s", ev, tr.S.Phase)
	}
	// The logo back without the scoreboard: a break until it returns.
	check(gone, &on)
	if ev := check(gone, &on); len(ev) != 1 || ev[0].Type != EvAdvertEnd || tr.S.Phase != PhaseBreak {
		t.Fatalf("got %v, phase %s", ev, tr.S.Phase)
	}
	if ev := feed(tr, play); len(ev) != 1 || ev[0].Type != EvBreakEnd {
		t.Fatalf("got %v", ev)
	}
	// Straight back to the scoreboard.
	clock = clock.Add(advertAfter)
	check(gone, &off)
	check(gone, &off)
	if ev := feed(tr, play); len(ev) != 1 || ev[0].Type != EvAdvertEnd || tr.S.Phase != PhasePlaying {
		t.Fatalf("got %v, phase %s", ev, tr.S.Phase)
	}
}

func TestAdvertAfterMatch(t *testing.T) {
	tr := NewTracker()
	clock := time.Date(2026, 12, 15, 20, 0, 0, 0, time.UTC)
	tr.now = func() time.Time { return clock }
	on, off := true, false
	check := func(r Reading, v *bool) []Event { r.Logo = v; return tr.Update(r) }
	play := frame(501, 501, 0, 0, 0, 0)
	feed(tr, play)
	check(play, &on)
	tr.S.Phase = PhaseFinished
	gone := Reading{}
	clock = clock.Add(advertAfter)
	check(gone, &off)
	if ev := check(gone, &off); len(ev) != 1 || ev[0].Type != EvAdvert || tr.S.Phase != PhaseAdvert {
		t.Fatalf("got %v, phase %s", ev, tr.S.Phase)
	}
}

func TestNoAdvertFromShortTrailer(t *testing.T) {
	tr := NewTracker()
	clock := time.Date(2026, 12, 15, 20, 0, 0, 0, time.UTC)
	tr.now = func() time.Time { return clock }
	on, off := true, false
	check := func(r Reading, v *bool) []Event { r.Logo = v; return tr.Update(r) }
	play := frame(501, 501, 0, 0, 0, 0)
	feed(tr, play)
	check(play, &on)
	// A trailer covers the logo while the scoreboard is hidden for a replay.
	gone := Reading{Names: play.Names}
	clock = clock.Add(5 * time.Second)
	check(gone, &off)
	clock = clock.Add(5 * time.Second)
	if ev := check(gone, &off); len(ev) != 0 || tr.S.Phase != PhasePlaying {
		t.Fatalf("got %v, phase %s", ev, tr.S.Phase)
	}
	// The scoreboard returns: nothing happened.
	if ev := feed(tr, play, play); len(ev) != 0 || tr.S.Phase != PhasePlaying {
		t.Fatalf("got %v, phase %s", ev, tr.S.Phase)
	}
}

func TestNoAdvertWithoutLogo(t *testing.T) {
	tr := NewTracker()
	off := false
	feed(tr, frame(501, 501, 0, 0, 0, 0))
	gone := Reading{Logo: &off}
	if ev := feed(tr, gone, gone, gone); len(ev) != 0 || tr.S.Phase != PhasePlaying {
		t.Fatalf("got %v, phase %s", ev, tr.S.Phase)
	}
}

func TestMain(m *testing.M) {
	// Most tests start part-way through a match; TestRecapIsMuted sets the
	// real window.
	recapWindow = 0
	holdDrops = false
	os.Exit(m.Run())
}

func TestRecapIsMuted(t *testing.T) {
	recapWindow = 30 * time.Second
	defer func() { recapWindow = 0 }()
	now := time.Date(2026, 12, 14, 19, 0, 0, 0, time.UTC)
	tr := NewTracker()
	tr.now = func() time.Time { return now }
	// Live match from the start: nothing muted.
	if ev := feed(tr, frame(501, 501, 0, 0, 0, 0), frame(321, 501, 0, 0, 0, 0)); !slices.Contains(types(ev), Ev180) {
		t.Fatalf("live match muted: %v", types(ev))
	}
	// A look back at another match, already in its last leg: only the start.
	r := func(s1, s2, l1, l2, set1 int) Reading {
		r := frame(s1, s2, l1, l2, set1, 0)
		r.Names = [2]string{"Clemens", "Cuming"}
		return r
	}
	ev := feedAll(tr, r(84, 64, 2, 1, 2))
	now = now.Add(5 * time.Second)
	// The winning checkout: set and match won, all muted.
	ev = append(ev, feedAll(tr, r(501, 501, 0, 0, 3))...)
	if got := types(ev); !slices.Equal(got, []string{EvStarted}) {
		t.Fatalf("recap gave %v", got)
	}
	// Watched for longer: a real match joined late counts again.
	tr = NewTracker()
	tr.now = func() time.Time { return now }
	feedAll(tr, r(84, 64, 2, 1, 1))
	now = now.Add(30 * time.Second)
	if ev := feedAll(tr, r(84, 4, 2, 1, 1)); !slices.Contains(types(ev), EvVisit) {
		t.Fatalf("late-joined match still muted: %v", types(ev))
	}
}

func TestHighlightsOfSameMatchAreMuted(t *testing.T) {
	recapWindow = 30 * time.Second
	defer func() { recapWindow = 0 }()
	now := time.Date(2026, 12, 21, 23, 0, 0, 0, time.UTC)
	tr := NewTracker()
	tr.now = func() time.Time { return now }
	feedAll(tr, frame(501, 501, 0, 0, 0, 0), frame(420, 443, 2, 2, 1, 2))
	now = now.Add(time.Minute)
	feedAll(tr, frame(420, 443, 2, 2, 1, 2))
	// The break shows how the second set was won: 146 checked out.
	recap := frame(20, 146, 1, 2, 0, 1)
	ev := feedAll(tr, recap)
	now = now.Add(4 * time.Second)
	ev = append(ev, feedAll(tr, recap)...)
	now = now.Add(4 * time.Second)
	ev = append(ev, feedAll(tr, frame(501, 501, 0, 0, 0, 2))...)
	if len(ev) != 0 {
		t.Fatalf("highlights gave %v", types(ev))
	}
	if tr.S.Sets != [2]int{0, 2} {
		t.Fatalf("sets %v: the highlight was not followed", tr.S.Sets)
	}
	// Half a minute later events count again.
	now = now.Add(30 * time.Second)
	if ev := feedAll(tr, frame(441, 501, 0, 0, 0, 2)); !slices.Contains(types(ev), EvVisit) {
		t.Fatalf("still muted: %v", types(ev))
	}
}

func TestLegsResetAfterLongBreak(t *testing.T) {
	now := time.Date(2026, 12, 14, 19, 40, 0, 0, time.UTC)
	tr := NewTracker()
	tr.now = func() time.Time { return now }
	feed(tr, frame(501, 501, 2, 2, 0, 0), frame(24, 300, 2, 2, 0, 0))
	// Set won; the board keeps the old legs until after the advert.
	feed(tr, frame(501, 501, 2, 2, 1, 0))
	now = now.Add(3 * time.Minute)
	feed(tr, frame(501, 501, 0, 0, 1, 0))
	if tr.Rejected || tr.S.Legs != [2]int{} {
		t.Fatalf("legs %v, rejected %v", tr.S.Legs, tr.Rejected)
	}
}

func TestCountResync(t *testing.T) {
	now := time.Date(2026, 12, 14, 19, 40, 0, 0, time.UTC)
	tr := NewTracker()
	tr.now = func() time.Time { return now }
	feed(tr, frame(501, 501, 0, 0, 0, 0))
	// Two legs missed while the scoreboard was hidden: a jump by two.
	ev := feed(tr, frame(501, 501, 2, 0, 0, 0))
	now = now.Add(4 * time.Second)
	ev = append(ev, feed(tr, frame(501, 501, 2, 0, 0, 0))...)
	if tr.S.Legs[0] != 2 || len(ev) != 0 {
		t.Fatalf("legs %v, events %v", tr.S.Legs, types(ev))
	}
}

func TestMatchResumesAfterRecap(t *testing.T) {
	now := time.Date(2026, 12, 14, 19, 0, 0, 0, time.UTC)
	tr := NewTracker()
	tr.now = func() time.Time { return now }
	feed(tr, frame(501, 501, 1, 0, 1, 0), frame(321, 501, 1, 0, 1, 0))
	other := frame(84, 64, 2, 1, 2, 0)
	other.Names = [2]string{"Clemens", "Cuming"}
	feedAll(tr, other)
	now = now.Add(time.Minute)
	ev := feedAll(tr, frame(321, 441, 1, 0, 1, 0))
	if slices.Contains(types(ev), EvStarted) || len(ev) != 0 {
		t.Fatalf("resume gave %v", types(ev))
	}
	if tr.S.Count180 != [2]int{1, 0} || tr.S.Sets != [2]int{1, 0} {
		t.Fatalf("180s %v, sets %v", tr.S.Count180, tr.S.Sets)
	}
	// Visits count again right away.
	if ev := feedAll(tr, frame(221, 441, 1, 0, 1, 0)); !slices.Contains(types(ev), EvVisit) {
		t.Fatalf("no visit after resume: %v", types(ev))
	}
}

// captioned is a frame with player p's numbers covered by a caption.
func captioned(r Reading, p int, c string) Reading {
	r.Sets[p], r.Legs[p], r.Scores[p], r.Caption[p] = nil, nil, nil, c
	return r
}

func TestBreakOfThrow(t *testing.T) {
	if !slices.Contains(EventTypes, EvBreakOfThrow) {
		t.Fatal("break_of_throw is not in EventTypes")
	}
	tr := NewTracker()
	feed(tr, frame(501, 501, 0, 0, 0, 0), frame(200, 40, 0, 0, 0, 0))
	c := captioned(frame(501, 0, 0, 0, 0, 0), 1, BreakOfThrow)
	var ev []Event
	for range 5 {
		ev = append(ev, tr.Update(c)...)
		if tr.Rejected {
			t.Fatal("caption frame was rejected")
		}
	}
	want := []Event{{Type: EvBreakOfThrow, Player: "Van der Velde"}}
	if !reflect.DeepEqual(ev, want) {
		t.Fatalf("events = %v, want %v", ev, want)
	}
	if tr.S.Scores != [2]int{501, 40} || tr.S.Legs != [2]int{0, 0} {
		t.Fatalf("scores %v legs %v changed under the caption", tr.S.Scores, tr.S.Legs)
	}
	ev = feed(tr, frame(501, 501, 0, 1, 0, 0))
	want = []Event{{Type: EvCheckout, Player: "Van der Velde", Value: 40}, {Type: EvLegWon, Player: "Van der Velde"}}
	if !reflect.DeepEqual(types(ev), types(want)) || ev[0].Value != 40 || ev[0].Player != "Van der Velde" || ev[1].Player != "Van der Velde" {
		t.Fatalf("events after the caption = %v, want %v", ev, want)
	}
}

func TestBreakOfThrowOncePerAppearance(t *testing.T) {
	tr := NewTracker()
	feed(tr, frame(501, 501, 0, 0, 0, 0), frame(200, 40, 0, 0, 0, 0))
	count := func(rs ...Reading) int {
		n := 0
		for _, e := range feedAll(tr, rs...) {
			if e.Type == EvBreakOfThrow {
				n++
			}
		}
		return n
	}
	c := captioned(frame(200, 0, 0, 0, 0, 0), 1, BreakOfThrow)
	if n := count(c, c); n != 1 {
		t.Fatalf("first appearance sent %d events, want 1", n)
	}
	if n := count(Reading{}, c); n != 0 {
		t.Fatalf("scoreboard gone then caption again sent %d events, want 0", n)
	}
	if n := count(frame(200, 40, 0, 0, 0, 0), c); n != 1 {
		t.Fatalf("second appearance sent %d events, want 1", n)
	}
	if n := count(frame(200, 40, 0, 0, 0, 0), captioned(frame(200, 0, 0, 0, 0, 0), 1, "GAME SHOT")); n != 0 {
		t.Fatalf("other caption sent %d events, want 0", n)
	}
}

// A set won while an advert covers the board: the next frames show 501 at
// once, which must be taken over as the new leg, not blocked as a rewind.
func TestSetWonUnderAdvertTakesStartScores(t *testing.T) {
	tr := NewTracker()
	clock := time.Date(2026, 12, 15, 20, 0, 0, 0, time.UTC)
	tr.now = func() time.Time { return clock }
	feed(tr, frame(501, 501, 0, 0, 1, 0), frame(501, 501, 2, 1, 1, 0), frame(25, 20, 2, 1, 1, 0))
	tr.logoSeen = true
	for range 40 {
		clock = clock.Add(time.Second)
		tr.Update(Reading{Logo: new(bool)})
	}
	feedAll(tr, frame(501, 501, 0, 0, 2, 0))
	if tr.S.Scores != [2]int{501, 501} || tr.Rejected {
		t.Fatalf("scores %v, rejected %v", tr.S.Scores, tr.Rejected)
	}
}

func TestSupersededKeepsOnlyTheBiggestEffect(t *testing.T) {
	ev := []Event{{Type: EvSetWon}, {Type: EvMatchWon}, {Type: EvCheckout}, {Type: EvLegWon}, {Type: EvHighFinish}, {Type: Ev180}}
	got := Superseded(ev)
	want := []bool{true, false, true, true, true, false}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("match frame: got %v, want %v", got, want)
	}
	got = Superseded([]Event{{Type: EvSetWon}, {Type: EvCheckout}, {Type: EvLegWon}, {Type: EvHighFinish}})
	want = []bool{false, true, true, false}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("set frame: got %v, want %v", got, want)
	}
	got = Superseded([]Event{{Type: EvNoScore}, {Type: EvCheckout}, {Type: EvHighFinish}, {Type: EvLegWon}})
	want = []bool{false, true, false, true}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("high finish frame: got %v, want %v", got, want)
	}
	got = Superseded([]Event{{Type: EvCheckout}, {Type: EvLegWon}})
	if got[0] || got[1] {
		t.Fatalf("leg frame: got %v, want nothing superseded", got)
	}
}
