package game

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// MatchName replaces a name read from the scoreboard by the closest known
// player name, when exactly one is close enough. The scoreboard shows the
// surname ("Littler", "van Gerwen"), so every trailing part of a known full
// name is a candidate. Short names need an exact match; up to one edit is
// allowed from four letters and two from eight. Without a close, unique
// candidate the reading is returned unchanged.
func MatchName(read string, known []string) string {
	if read == "" || len(known) == 0 {
		return read
	}
	r := strings.ToLower(read)
	n := utf8.RuneCountInString(r)
	limit := 0
	switch {
	case n >= 8:
		limit = 2
	case n >= 4:
		limit = 1
	}
	best, bestD, unique := "", limit+1, false
	for _, full := range known {
		words := strings.Fields(full)
		for i := range words {
			cand := strings.Join(words[i:], " ")
			d := distance(r, strings.ToLower(cand), bestD)
			switch {
			case d == 0:
				return read
			case d < bestD:
				best, bestD, unique = cand, d, true
			case d == bestD && !strings.EqualFold(cand, best):
				unique = false
			}
		}
	}
	if !unique {
		return read
	}
	// The scoreboard starts every name with a capital ("Van Gerwen").
	first, size := utf8.DecodeRuneInString(best)
	return string(unicode.ToUpper(first)) + best[size:]
}

// distance is the edit distance of a and b, or a value above limit as soon
// as it must exceed it.
func distance(a, b string, limit int) int {
	ra, rb := []rune(a), []rune(b)
	if d := len(ra) - len(rb); d > limit || -d > limit {
		return limit + 1
	}
	prev := make([]int, len(rb)+1)
	cur := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur[0] = i
		low := cur[0]
		for j := 1; j <= len(rb); j++ {
			c := 1
			if ra[i-1] == rb[j-1] {
				c = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+c)
			low = min(low, cur[j])
		}
		if low > limit {
			return limit + 1
		}
		prev, cur = cur, prev
	}
	return prev[len(rb)]
}

// samePlayer says whether two lower-case, trimmed names are the same
// player: equal, or one is a trailing part of the other ("littler" and
// "luke littler"; the scoreboard shows the surname, Wikipedia and the
// favourites option the full name).
func samePlayer(a, b string) bool {
	return a == b || strings.HasSuffix(a, " "+b) || strings.HasSuffix(b, " "+a)
}

// IsFavorite says whether a name from an event is one of the favourites.
// A favourite may be given as full name or surname; the scoreboard shows
// the surname, the schedule the full name. "A vs B" (match_started) counts
// when either player is a favourite.
func IsFavorite(name string, favorites []string) bool {
	if a, b, ok := strings.Cut(name, " vs "); ok {
		return IsFavorite(a, favorites) || IsFavorite(b, favorites)
	}
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" {
		return false
	}
	for _, f := range favorites {
		f = strings.ToLower(strings.TrimSpace(f))
		if f != "" && samePlayer(f, name) {
			return true
		}
	}
	return false
}

// Country returns the country code (as on Wikipedia, e.g. ENG, NED) of a
// player name from an event, looked up in countries (full name to code,
// the world championship's list of qualifiers). It is "" when no listed
// player matches, or when several match with different codes.
func Country(name string, countries map[string]string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" {
		return ""
	}
	code := ""
	for full, c := range countries {
		if !samePlayer(strings.ToLower(strings.TrimSpace(full)), name) {
			continue
		}
		if code != "" && c != code {
			return ""
		}
		code = c
	}
	return code
}

// EventCountry is the country field of an event: the winner's code for
// match_won, both codes as "A vs B" for match_started (an unknown side
// empty), and "" for other events or when no player is known.
func EventCountry(e Event, countries map[string]string) string {
	switch e.Type {
	case EvMatchWon:
		return Country(e.Player, countries)
	case EvStarted:
		a, b, _ := strings.Cut(e.Player, " vs ")
		ca, cb := Country(a, countries), Country(b, countries)
		if ca == "" && cb == "" {
			return ""
		}
		return ca + " vs " + cb
	}
	return ""
}
