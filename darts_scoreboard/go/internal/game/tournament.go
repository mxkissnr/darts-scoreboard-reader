package game

// Tournament holds statistics across the matches seen during one
// tournament edition (the Wikipedia page title of the world championship,
// "" outside it).
type Tournament struct {
	Edition        string `json:"edition"`
	Count180       int    `json:"count_180"`
	NineDarters    int    `json:"nine_darters"`
	Matches        int    `json:"matches"`
	HighCheckout   int    `json:"high_checkout"`
	HighCheckoutBy string `json:"high_checkout_by"`
}

// Add counts one event under the given edition, starting afresh when the
// edition changed, and reports whether anything changed.
func (t *Tournament) Add(edition string, e Event) bool {
	changed := false
	if edition != t.Edition {
		*t = Tournament{Edition: edition}
		changed = true
	}
	switch e.Type {
	case Ev180:
		t.Count180++
	case EvNineDarter:
		t.NineDarters++
	case EvMatchWon:
		t.Matches++
	case EvCheckout:
		if e.Value <= t.HighCheckout {
			return changed
		}
		t.HighCheckout, t.HighCheckoutBy = e.Value, e.Player
	default:
		return changed
	}
	return true
}
