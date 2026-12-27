package game

import (
	"encoding/json"
	"math"
	"slices"
	"testing"
	"time"
)

func startKey() chanceKey {
	return chanceKey{scores: [2]int{501, 501}, firstTo: 4, legsPerSet: 3, next: -1, starter: -1, inSets: true}
}

func TestWinChanceModel(t *testing.T) {
	if c := winChance(startKey()); math.Abs(c-0.5) > 1e-9 {
		t.Errorf("equal players at the start: %v", c)
	}
	// Swapping the players must mirror the chance.
	k := startKey()
	k.scores, k.sets, k.legs = [2]int{170, 301}, [2]int{2, 3}, [2]int{1, 2}
	k.points, k.visits, k.next, k.starter = [2]int{2000, 1800}, [2]int{20, 20}, 1, 0
	m := k
	m.scores, m.sets, m.legs = [2]int{301, 170}, [2]int{3, 2}, [2]int{2, 1}
	m.points, m.next, m.starter = [2]int{1800, 2000}, 0, 1
	if a, b := winChance(k), winChance(m); math.Abs(a+b-1) > 1e-9 {
		t.Errorf("mirrored match: %v and %v", a, b)
	}
	better := func(name string, change func(*chanceKey)) {
		k := startKey()
		change(&k)
		if c := winChance(k); c <= 0.5 || c > 1 {
			t.Errorf("%s: %v, want above one half", name, c)
		}
	}
	better("a set up", func(k *chanceKey) { k.sets[0] = 1 })
	better("a leg up", func(k *chanceKey) { k.legs[0] = 1 })
	better("lower score", func(k *chanceKey) { k.scores[0] = 321 })
	better("throwing first", func(k *chanceKey) { k.next, k.starter = 0, 0 })
	better("higher average", func(k *chanceKey) { k.points, k.visits = [2]int{4000, 3600}, [2]int{40, 40} })
	better("a set up in the last sets", func(k *chanceKey) { k.sets = [2]int{3, 2} })
	// Deciding set, 5-5: one leg left, the thrower on a double.
	k = startKey()
	k.sets, k.legs, k.scores, k.next, k.starter = [2]int{3, 3}, [2]int{5, 5}, [2]int{32, 170}, 0, 0
	if c := winChance(k); c < 0.85 || c >= 1 {
		t.Errorf("on a double in sudden death: %v", c)
	}
	// Professionals win clearly more than half of the legs they start.
	l := newLegLength(501, 95)
	if hold := l.before(&l); hold < 0.55 || hold > 0.75 {
		t.Errorf("leg won by the starter: %v", hold)
	}
	sum := 0.0
	for _, p := range l {
		sum += p
	}
	if math.Abs(sum-1) > 1e-6 {
		t.Errorf("chances add up to %v", sum)
	}
	// A long match in legs must not take exponential time.
	k = chanceKey{scores: [2]int{501, 501}, firstTo: 18, next: 0, starter: 0}
	if c := winChance(k); c <= 0.5 || c > 0.6 {
		t.Errorf("first to 18 legs, throwing first: %v", c)
	}
}

func TestMisreadFormatIsBounded(t *testing.T) {
	tr := NewTracker()
	feed(tr, frame(501, 501, 0, 0, 0, 0))
	for _, h := range []string{"First to 44", "Best of 99", "First to 0", "First to 99999999999999999999"} {
		r := frame(501, 501, 0, 0, 0, 0)
		r.Header = h
		feed(tr, r)
		if tr.S.FirstTo != 3 {
			t.Fatalf("%q: first to %d, want 3 kept", h, tr.S.FirstTo)
		}
	}
	tr.S.FirstTo = 1000 // e.g. from a damaged snapshot
	if _, ok := tr.WinChance(); ok {
		t.Error("chance for an impossible format")
	}
	// The longest accepted format in sets must finish quickly.
	k := startKey()
	k.firstTo = maxFirstTo
	start := time.Now()
	winChance(k)
	if d := time.Since(start); d > time.Second {
		t.Errorf("first to %d sets took %v", maxFirstTo, d)
	}
}

func TestWinChanceNeedsAMatch(t *testing.T) {
	tr := NewTracker()
	if _, ok := tr.WinChance(); ok {
		t.Error("chance without a match")
	}
	feed(tr, frame(501, 501, 0, 0, 0, 0), frame(321, 501, 0, 0, 0, 0))
	if c, ok := tr.WinChance(); !ok || c <= 0.5 {
		t.Errorf("after a 180: %v %v", c, ok)
	}
}

func TestNineDarterWatchAndFirstNine(t *testing.T) {
	tr := NewTracker()
	ev := feedAll(tr, frame(501, 501, 0, 0, 0, 0), frame(321, 501, 0, 0, 0, 0), frame(321, 441, 0, 0, 0, 0),
		frame(141, 441, 0, 0, 0, 0))
	if !slices.Contains(types(ev), EvNineWatch) {
		t.Errorf("two 180s at the start: %v", types(ev))
	}
	if a, b := tr.S.First9(0), tr.S.First9(1); a != 180 || b != 60 {
		t.Errorf("first nine %v and %v", a, b)
	}
	if tr.starter != 0 {
		t.Errorf("starter %d", tr.starter)
	}
	// Two 180s after another visit are no watch.
	tr = NewTracker()
	ev = feedAll(tr, frame(501, 501, 0, 0, 0, 0), frame(441, 501, 0, 0, 0, 0), frame(261, 501, 0, 0, 0, 0),
		frame(81, 501, 0, 0, 0, 0))
	if slices.Contains(types(ev), EvNineWatch) {
		t.Errorf("watch in a leg opened with 60: %v", types(ev))
	}
}

func TestResumeAfterRestart(t *testing.T) {
	now := time.Now()
	before := NewTracker()
	before.now = func() time.Time { return now }
	feed(before, frame(501, 501, 0, 0, 1, 0), frame(321, 501, 0, 0, 1, 0))
	snap, ok := before.Snapshot()
	if !ok {
		t.Fatal("no snapshot")
	}
	b, err := json.Marshal(snap)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		after time.Duration
		want  int
	}{{time.Minute, 1}, {time.Hour, 0}} {
		var back Snapshot
		if err := json.Unmarshal(b, &back); err != nil {
			t.Fatal(err)
		}
		tr := NewTracker()
		tr.now = func() time.Time { return now.Add(c.after) }
		tr.Resume(back)
		if ev := feed(tr, frame(261, 401, 0, 0, 1, 0)); len(ev) != 0 {
			t.Errorf("after %v: events %v", c.after, ev)
		}
		if tr.S.Count180[0] != c.want || tr.S.Scores != [2]int{261, 401} {
			t.Errorf("after %v: %d 180s, scores %v", c.after, tr.S.Count180[0], tr.S.Scores)
		}
	}
}

func BenchmarkWinChance(b *testing.B) {
	for b.Loop() {
		winChance(startKey())
	}
}

// Two good visits must not look like a decided match (Greaves v Drayton,
// 2026-12-27, showed 87 percent in the first leg).
func TestWinChanceIsCautiousEarly(t *testing.T) {
	k := startKey()
	k.scores, k.next, k.starter = [2]int{201, 384}, 1, 0
	k.points, k.visits = [2]int{300, 117}, [2]int{3, 2}
	early := winChance(k)
	// The same averages over a long match say much more.
	k.points, k.visits = [2]int{100 * 60, 58 * 60}, [2]int{60, 60}
	late := winChance(k)
	t.Logf("early %.2f, late %.2f", early, late)
	if early < 0.55 || early > 0.75 || late < 0.95 {
		t.Errorf("early %.2f, late %.2f", early, late)
	}
}
