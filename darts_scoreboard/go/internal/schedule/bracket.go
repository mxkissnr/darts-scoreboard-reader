package schedule

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Slot is one player place in the draw. A place no player has reached yet
// has an empty name.
type Slot struct {
	Name  string `json:"n,omitempty"`
	Seed  string `json:"seed,omitempty"`
	Score *int   `json:"s,omitempty"`
}

// Rounds of the draw, from the first round (128 places) to the final (2).
var roundSizes = []int{128, 64, 32, 16, 8, 4, 2}

var (
	bracketLineRe = regexp.MustCompile(`^\|\s*RD([1-4])-(team|score|seed)(\d+)\s*=\s*(.*?)\s*$`)
	flagRe        = regexp.MustCompile(`\{\{PDCFlag\|([^}]*)\}\}`)
	templateRe    = regexp.MustCompile(`\{\{[^}]*\}\}`)
	// splitRe finds a second field on the same line ("... | RD1-score07=").
	splitRe = regexp.MustCompile(`\|\s*(RD\d-(?:team|score|seed)\d+\s*=)`)
)

// ParseBracket reads the "Draw" section: eight sections of 16 players
// (rounds one to four) and the finals bracket (quarter-finals to final).
// It returns nil when the page has no draw in that shape.
func ParseBracket(page string) [][]Slot {
	i := strings.Index(page, "==Draw==")
	if i < 0 {
		return nil
	}
	page = page[i+len("==Draw=="):]
	if j := strings.Index(page, "\n== "); j >= 0 {
		page = page[:j]
	}
	out := make([][]Slot, len(roundSizes))
	for r, n := range roundSizes {
		out[r] = make([]Slot, n)
	}
	section, finals, sawFinals := -1, false, false
	page = splitRe.ReplaceAllString(page, "\n|$1")
	for _, line := range strings.Split(page, "\n") {
		switch {
		case strings.Contains(line, "16TeamBracket"):
			section, finals = section+1, false
			continue
		case strings.Contains(line, "8TeamBracket"):
			finals, sawFinals = true, true
			continue
		}
		m := bracketLineRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		rd, _ := strconv.Atoi(m[1])
		idx, _ := strconv.Atoi(m[3])
		var round, pos int
		if finals {
			if rd > 3 {
				continue
			}
			round, pos = 3+rd, idx-1
		} else {
			if section < 0 || section > 7 {
				continue
			}
			round, pos = rd-1, section*(16>>(rd-1))+idx-1
		}
		if round >= len(out) || pos < 0 || pos >= len(out[round]) {
			continue
		}
		s := &out[round][pos]
		switch m[2] {
		case "team":
			s.Name = flagName(m[4])
		case "seed":
			if v := strings.TrimSpace(strings.ReplaceAll(m[4], "&nbsp;", "")); v != "" {
				s.Seed = v
			}
		case "score":
			if v, err := strconv.Atoi(strings.Trim(m[4], "' ")); err == nil {
				s.Score = &v
			}
		}
	}
	if section != 7 || !sawFinals {
		return nil
	}
	return out
}

// flagName reads the player from {{PDCFlag|Name|avg=..}} or
// {{PDCFlag|txt=Name|flag=..}}.
func flagName(cell string) string {
	m := flagRe.FindStringSubmatch(cell)
	if m == nil {
		// Hand-written cells: {{flagicon|IRL}} [[Name]].
		n, _ := player(templateRe.ReplaceAllString(cell, ""))
		return n
	}
	name := ""
	for _, part := range strings.Split(m[1], "|") {
		k, v, kv := strings.Cut(part, "=")
		switch {
		case kv && strings.TrimSpace(k) == "txt":
			return strings.TrimSpace(v)
		case !kv && name == "":
			name = strings.TrimSpace(part)
		}
	}
	n, _ := player(name)
	return n
}

// Live says whether a session is on: from lead before its start until all
// its matches have a winner, at most six hours.
func Live(all []Session, now time.Time, lead time.Duration) bool {
	for _, s := range all {
		if now.Before(s.Start.Add(-lead)) || now.After(s.Start.Add(6*time.Hour)) {
			continue
		}
		for _, m := range s.Matches {
			if m.Winner == 0 {
				return true
			}
		}
	}
	return false
}
