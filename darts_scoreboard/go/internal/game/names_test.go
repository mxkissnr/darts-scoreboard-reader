package game

import (
	"encoding/json"
	"strings"
	"testing"
)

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

var testCountries = map[string]string{
	"Luke Littler": "ENG", "Michael van Gerwen": "NED", "Michael Smith": "ENG",
	"Ross Smith": "ENG", "Gerwyn Price": "WAL", "Dirk Price": "BEL",
}

func TestCountry(t *testing.T) {
	cases := map[string]string{
		"Littler":      "ENG",
		"Van Gerwen":   "NED",
		"luke littler": "ENG",
		"Smith":        "ENG", // two matches, same code
		"Price":        "",    // two matches, different codes
		"Anderson":     "",    // unknown
		"":             "",
	}
	for name, want := range cases {
		if got := Country(name, testCountries); got != want {
			t.Errorf("Country(%q) = %q, want %q", name, got, want)
		}
	}
	if got := Country("Littler", nil); got != "" {
		t.Errorf("Country with nil map = %q", got)
	}
}

func TestEventCountry(t *testing.T) {
	cases := []struct {
		e    Event
		want string
	}{
		{Event{Type: EvMatchWon, Player: "Littler"}, "ENG"},
		{Event{Type: EvMatchWon, Player: "Anderson"}, ""},
		{Event{Type: EvStarted, Player: "Littler vs Van Gerwen"}, "ENG vs NED"},
		{Event{Type: EvStarted, Player: "Littler vs Anderson"}, "ENG vs "},
		{Event{Type: EvStarted, Player: "Anderson vs Clayton"}, ""},
		{Event{Type: Ev180, Player: "Littler"}, ""},
	}
	for _, c := range cases {
		if got := EventCountry(c.e, testCountries); got != c.want {
			t.Errorf("EventCountry(%s %q) = %q, want %q", c.e.Type, c.e.Player, got, c.want)
		}
	}
	b, _ := json.Marshal(Event{Type: EvMatchWon, Player: "Littler", Country: "ENG"})
	if !strings.Contains(string(b), `"country":"ENG"`) {
		t.Errorf("country missing: %s", b)
	}
	b, _ = json.Marshal(Event{Type: EvMatchWon, Player: "Anderson"})
	if strings.Contains(string(b), `"country"`) {
		t.Errorf("empty country not omitted: %s", b)
	}
}
