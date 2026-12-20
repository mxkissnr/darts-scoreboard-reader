package schedule

import (
	"os"
	"strings"
	"testing"
	"time"
)

func TestParse(t *testing.T) {
	b, err := os.ReadFile("testdata/schedule.wiki")
	if err != nil {
		t.Fatal(err)
	}
	s := Parse("==Schedule==\n" + string(b) + "\n==Draw==\n")
	if len(s) != 8 {
		t.Fatalf("%d sessions", len(s))
	}
	if want := time.Date(2026, 12, 11, 19, 0, 0, 0, time.UTC); !s[0].Start.Equal(want) {
		t.Errorf("first session %v", s[0].Start)
	}
	m := s[0].Matches[0]
	if m.No != 1 || m.Round != "1" || m.P1 != "Joe Cullen" || m.P2 != "Tommy Morris" || *m.S1 != 3 || *m.S2 != 1 || m.Winner != 1 || len(m.Sets) != 4 {
		t.Errorf("match 1: %+v", m)
	}
	// A winner in plain bold, not linked.
	if m := s[1].Matches[1]; m.P2 != "Jack Drayton" || m.Winner != 2 {
		t.Errorf("match 6: %+v", m)
	}
	// Not played yet.
	open := s[3].Matches[0]
	if open.P1 != "Kim Huybrechts" || open.S1 != nil || open.Winner != 0 || len(open.Sets) != 0 {
		t.Errorf("match 21: %+v", open)
	}
	if s[3].Matches[1].Round != "1" {
		t.Errorf("round not carried over: %+v", s[4].Matches[1])
	}
	last := s[len(s)-1]
	if !last.Start.Equal(time.Date(2027, 1, 3, 19, 0, 0, 0, time.UTC)) || last.Matches[0].Round != "F" || last.Matches[0].P1 != "" {
		t.Errorf("final: %+v", last)
	}
	if got := Window(s, time.Date(2026, 12, 12, 20, 0, 0, 0, time.UTC), 3); len(got) != 3 || got[0].Start.Day() != 12 || got[0].Start.Hour() != 19 {
		t.Errorf("window: %v", got)
	}
}

func TestTitle(t *testing.T) {
	for in, want := range map[string]string{
		"2026-12-14": "2027_PDC_World_Darts_Championship",
		"2027-01-03": "2027_PDC_World_Darts_Championship",
		"2027-03-01": "",
	} {
		d, _ := time.Parse("2006-01-02", in)
		if got := Title(d); got != want {
			t.Errorf("%s: %q", in, got)
		}
	}
}

func TestParseBracket(t *testing.T) {
	b, err := os.ReadFile("testdata/draw.wiki")
	if err != nil {
		t.Fatal(err)
	}
	r := ParseBracket(string(b) + "\n== Tournament statistics ==\n")
	if len(r) != 7 {
		t.Fatalf("%d rounds", len(r))
	}
	for i, n := range []int{128, 64, 32, 16, 8, 4, 2} {
		if len(r[i]) != n {
			t.Errorf("round %d: %d places", i, len(r[i]))
		}
	}
	first := r[0][0]
	if first.Name != "Luke Littler" || first.Seed != "1" || first.Score == nil || *first.Score != 3 {
		t.Errorf("first place: %+v", first)
	}
	if r[0][13].Name != "Dawid Herberg" || r[0][13].Score != nil {
		t.Errorf("txt= name: %+v", r[0][13])
	}
	if r[1][0].Name != "Luke Littler" {
		t.Errorf("second round: %+v", r[1][0])
	}
	if r[6][0].Name != "" {
		t.Errorf("final: %+v", r[6][0])
	}
	named := 0
	for _, s := range r[0] {
		if s.Name != "" {
			named++
		}
	}
	if named != 128 {
		t.Errorf("%d named first-round places", named)
	}
}

func TestLive(t *testing.T) {
	one, open := 1, Match{}
	s := []Session{{Start: time.Date(2026, 12, 14, 19, 0, 0, 0, time.UTC), Matches: []Match{{Winner: one}, open}}}
	at := func(h, m int) time.Time { return time.Date(2026, 12, 14, h, m, 0, 0, time.UTC) }
	if Live(s, at(18, 40), 10*time.Minute) || !Live(s, at(18, 55), 10*time.Minute) || !Live(s, at(22, 0), 10*time.Minute) {
		t.Error("live window")
	}
	s[0].Matches[1].Winner = 2
	if Live(s, at(22, 0), 10*time.Minute) {
		t.Error("all matches decided, still live")
	}
}

// Malformed lines must not crash the parser.
func TestParseBracketMalformed(t *testing.T) {
	b, _ := os.ReadFile("testdata/draw.wiki")
	bad := "\n| RD0-team01 = x\n| RD9-team01 = x\n| RD1-team999 = x\n| RD4-team00 = x\n"
	ParseBracket(strings.Replace(string(b), "16TeamBracket", "16TeamBracket"+bad, 1) + bad)
}

func TestParsePlayers(t *testing.T) {
	b, err := os.ReadFile("testdata/qualifiers.wiki")
	if err != nil {
		t.Fatal(err)
	}
	p := ParsePlayers(string(b))
	if len(p) != 128 {
		t.Errorf("%d players", len(p))
	}
	for name, want := range map[string]Player{
		"Luke Littler":     {"ENG", 1},
		"Martin Schindler": {"GER", 12},
		"Ross Smith":       {"ENG", 7},
		"Dawid Herberg":    {"POL", 0},
		"András Borbély":   {"HUN", 0},
	} {
		if got := p[name]; got != want {
			t.Errorf("%s: %+v, want %+v", name, got, want)
		}
	}
}

func TestNextFor(t *testing.T) {
	d := func(day, h int) time.Time { return time.Date(2026, 12, day, h, 0, 0, 0, time.UTC) }
	all := []Session{
		{Start: d(18, 19), Matches: []Match{{P1: "Luke Littler", P2: "A", Winner: 1}}},
		{Start: d(20, 12), Matches: []Match{{P1: "B", P2: "C"}, {Round: "2", P1: "D", P2: "Luke Littler"}}},
		{Start: d(22, 19), Matches: []Match{{P1: "Luke Littler", P2: "E"}}},
	}
	fav := func(n string) bool { return n == "Luke Littler" }
	got := NextFor(all, d(19, 10), fav)
	if got == nil || !got.Start.Equal(d(20, 12)) || got.P1 != "D" || got.Round != "2" {
		t.Fatalf("got %+v", got)
	}
	if got := NextFor(all, d(22, 21), fav); got == nil || !got.Start.Equal(d(22, 19)) {
		t.Fatalf("running session: %+v", got)
	}
	if got := NextFor(all, d(19, 10), func(string) bool { return false }); got != nil {
		t.Fatalf("no favourite: %+v", got)
	}
}

// Rows that name the players with {{PDCFlag}}: b=1 marks the winner.
func TestParsePDCFlagRows(t *testing.T) {
	s := Parse(`==Schedule==
|title=Sunday, 20 December 2026}}
|+ '''Afternoon session (12:30 [[Greenwich Mean Time|GMT]])'''
| '''68''' || rowspan="2" | 2 || {{PDCFlag|Joe Cullen|avg=96.34}} || {{dart score|0|3}} || {{PDCFlag|Scott Williams|avg=93.85|b=1}} || {{dart score|1|3}}
|-
| '''78''' || {{PDCFlag|Joe Hunt|avg=}} || || {{PDCFlag|Archie Self|avg=}} || ||
`)
	if len(s) != 1 || len(s[0].Matches) != 2 {
		t.Fatalf("%+v", s)
	}
	if m := s[0].Matches[0]; m.P1 != "Joe Cullen" || m.P2 != "Scott Williams" || m.Winner != 2 {
		t.Errorf("played: %+v", m)
	}
	if m := s[0].Matches[1]; m.P1 != "Joe Hunt" || m.P2 != "Archie Self" || m.Winner != 0 || m.S1 != nil {
		t.Errorf("open: %+v", m)
	}
}
