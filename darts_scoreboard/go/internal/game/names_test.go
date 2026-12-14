package game

import "testing"

func TestMatchName(t *testing.T) {
	known := []string{"Luke Littler", "Michael van Gerwen", "Ryan Joyce", "Danny Noppert", "Ricky Evans", "Rob Cross", "Callan Rydz", "Wesley Plaisier", "Lee Evans"}
	cases := map[string]string{
		"Littler":    "Littler",    // exact
		"Litt1er":    "Littler",    // one edit
		"Van Gerwem": "Van Gerwen", // one edit, capital kept
		"van Gerwen": "van Gerwen", // exact, unchanged
		"Joyse":      "Joyce",
		"Plaisler":   "Plaisier",
		"Evans":      "Evans", // exact, even though two players share it
		"Evens":      "Evans", // both Evans read the same on the board
		"Crass":      "Cross", // five letters, one edit
		"Lee":        "Lee",   // exact
		"Lea":        "Lea",   // three letters: exact only
		"Smith":      "Smith", // unknown
		"":           "",
	}
	for in, want := range cases {
		if got := MatchName(in, known); got != want {
			t.Errorf("MatchName(%q) = %q, want %q", in, got, want)
		}
	}
	if got := MatchName("Litt1er", nil); got != "Litt1er" {
		t.Errorf("no roster: %q", got)
	}
}

func TestIsFavorite(t *testing.T) {
	favs := []string{"Luke Littler", "Humphries"}
	for name, want := range map[string]bool{
		"Littler":                   true,
		"Luke Littler":              true,
		"littler":                   true,
		"Luke Humphries":            true,
		"Humphries":                 true,
		"Little":                    false,
		"":                          false,
		"Anderson vs Littler":       true,
		"Anderson vs Van der Velde": false,
	} {
		if got := IsFavorite(name, favs); got != want {
			t.Errorf("IsFavorite(%q) = %v", name, got)
		}
	}
}

func TestTournament(t *testing.T) {
	var tr Tournament
	tr.Add("2027_PDC", Event{Type: Ev180, Player: "A"})
	tr.Add("2027_PDC", Event{Type: EvCheckout, Player: "A", Value: 120})
	tr.Add("2027_PDC", Event{Type: EvCheckout, Player: "B", Value: 80})
	tr.Add("2027_PDC", Event{Type: EvMatchWon, Player: "A"})
	if changed := tr.Add("2027_PDC", Event{Type: EvVisit, Value: 60}); changed {
		t.Error("visit changed the statistics")
	}
	want := Tournament{Edition: "2027_PDC", Count180: 1, Matches: 1, HighCheckout: 120, HighCheckoutBy: "A"}
	if tr != want {
		t.Fatalf("got %+v", tr)
	}
	if !tr.Add("2028_PDC", Event{Type: EvVisit}) || tr != (Tournament{Edition: "2028_PDC"}) {
		t.Fatalf("no reset: %+v", tr)
	}
}
