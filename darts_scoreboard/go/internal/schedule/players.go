package schedule

import (
	"regexp"
	"strings"
)

// Player is what the page says about one qualifier: country code (as on
// Wikipedia, e.g. ENG, NED, GER) and PDC Order of Merit place, which the
// page gives for the ranked qualifiers only (0 otherwise).
type Player struct {
	Country string `json:"c,omitempty"`
	Rank    int    `json:"r,omitempty"`
}

var (
	nextSectionRe = regexp.MustCompile(`\n==[^=]`)
	athleteRe     = regexp.MustCompile(`\{\{flagathlete\|((?:\[\[[^\]]*\]\]|[^|}])*)\|([A-Z]{3})`)
)

// ParsePlayers reads the "List of qualifiers" section: numbered lists
// (PDC and Pro Tour Order of Merit) and a bulleted list of international
// qualifiers, each entry {{flagathlete|Name|CODE}}.
func ParsePlayers(page string) map[string]Player {
	i := strings.Index(page, "===List of qualifiers===")
	if i < 0 {
		return nil
	}
	page = page[i:]
	// Up to the next level-two heading.
	if loc := nextSectionRe.FindStringIndex(page); loc != nil {
		page = page[:loc[0]]
	}
	out := map[string]Player{}
	ranked, n := false, 0
	for _, line := range strings.Split(page, "\n") {
		if strings.HasPrefix(line, "'''") {
			ranked, n = strings.Contains(line, "PDC Order of Merit"), 0
			continue
		}
		if !strings.HasPrefix(line, "#") && !strings.HasPrefix(line, "*") {
			continue
		}
		n++
		m := athleteRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		name, _ := player(m[1])
		if name == "" {
			continue
		}
		p := Player{Country: m[2]}
		if ranked && strings.HasPrefix(line, "#") {
			p.Rank = n
		}
		out[name] = p
	}
	return out
}
