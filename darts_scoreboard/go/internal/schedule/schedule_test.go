package schedule

import (
	"os"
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
