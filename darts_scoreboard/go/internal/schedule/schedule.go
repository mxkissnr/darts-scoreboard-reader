// Package schedule reads the order of play and the results of the PDC World
// Darts Championship from its English Wikipedia page. Volunteers update the
// page during the tournament, usually within minutes of a match.
package schedule

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Match is one row of the schedule. Scores are in sets; Sets holds the legs
// of each set played so far.
type Match struct {
	No     int      `json:"no"`
	Round  string   `json:"round"`
	P1     string   `json:"p1"`
	P2     string   `json:"p2"`
	S1     *int     `json:"s1"`
	S2     *int     `json:"s2"`
	Winner int      `json:"winner"` // 1 or 2, 0 while open
	Sets   [][2]int `json:"sets,omitempty"`
}

// Session is one afternoon or evening session.
type Session struct {
	Start   time.Time `json:"start"`
	Matches []Match   `json:"matches"`
}

// Title is the page of the championship running at t: the 2026/27 edition
// is "2027_PDC_World_Darts_Championship". Outside December and early
// January there is none.
func Title(t time.Time) string {
	switch {
	case t.Month() == time.December:
		return fmt.Sprintf("%d_PDC_World_Darts_Championship", t.Year()+1)
	case t.Month() == time.January && t.Day() <= 10:
		return fmt.Sprintf("%d_PDC_World_Darts_Championship", t.Year())
	}
	return ""
}

// Fetch reads the page source.
func Fetch(ctx context.Context, c *http.Client, userAgent, title string) (string, error) {
	u := "https://en.wikipedia.org/w/index.php?action=raw&title=" + url.QueryEscape(title)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return "", err
	}
	// Wikimedia asks automated clients for a descriptive user agent.
	req.Header.Set("User-Agent", userAgent)
	resp, err := c.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%s: %s", title, resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	return string(b), err
}

var (
	dayRe     = regexp.MustCompile(`title=\w+, (\d{1,2} \w+ \d{4})\}\}`)
	sessionRe = regexp.MustCompile(`session \((\d{1,2}:\d{2})`)
	rowRe     = regexp.MustCompile(`^\|\s*'''(\d+)'''\s*\|\|(.*)$`)
	scoreRe   = regexp.MustCompile(`\{\{dart score\|(\d+)\|(\d+)\}\}`)
	linkRe    = regexp.MustCompile(`\[\[(?:[^\]|]*\|)?([^\]]*)\]\]`)
	roundRe   = regexp.MustCompile(`^(?:rowspan="?\d+"?\s*\|)?\s*(\d|QF|SF|F)\s*$`)
	avgRe     = regexp.MustCompile(`\s+\d+\.\d+$`)
	attrRe    = regexp.MustCompile(`^\s*style="[^"]*"\s*\|`)
)

// Parse reads the "Schedule" section of the page. Times on the page are
// UK time, which is GMT in December.
func Parse(page string) []Session {
	i := strings.Index(page, "==Schedule==")
	if i < 0 {
		return nil
	}
	page = page[i+len("==Schedule=="):]
	if j := strings.Index(page, "\n==Draw=="); j >= 0 {
		page = page[:j]
	}
	var (
		out   []Session
		day   time.Time
		round string
	)
	for _, line := range strings.Split(page, "\n") {
		if m := dayRe.FindStringSubmatch(line); m != nil {
			day, _ = time.Parse("2 January 2006", m[1])
			continue
		}
		if m := sessionRe.FindStringSubmatch(line); m != nil && !day.IsZero() {
			hm, _ := time.Parse("15:04", m[1])
			out = append(out, Session{Start: day.Add(time.Duration(hm.Hour())*time.Hour + time.Duration(hm.Minute())*time.Minute)})
			continue
		}
		m := rowRe.FindStringSubmatch(line)
		if m == nil || len(out) == 0 {
			continue
		}
		cells := strings.Split(m[2], "||")
		if len(cells) > 0 {
			if r := roundRe.FindStringSubmatch(strings.TrimSpace(cells[0])); r != nil {
				round, cells = r[1], cells[1:]
			}
		}
		if len(cells) < 3 {
			continue
		}
		no, _ := strconv.Atoi(m[1])
		mt := Match{No: no, Round: round}
		var w1, w2 bool
		mt.P1, w1 = player(cells[0])
		mt.P2, w2 = player(cells[2])
		if s := scoreRe.FindStringSubmatch(cells[1]); s != nil {
			a, _ := strconv.Atoi(s[1])
			b, _ := strconv.Atoi(s[2])
			mt.S1, mt.S2 = &a, &b
		}
		switch {
		case w1:
			mt.Winner = 1
		case w2:
			mt.Winner = 2
		}
		for _, c := range cells[3:] {
			if s := scoreRe.FindStringSubmatch(c); s != nil {
				a, _ := strconv.Atoi(s[1])
				b, _ := strconv.Atoi(s[2])
				mt.Sets = append(mt.Sets, [2]int{a, b})
			}
		}
		last := &out[len(out)-1]
		last.Matches = append(last.Matches, mt)
	}
	return out
}

// player cleans a name cell; bold (or b=1 in {{PDCFlag}}) marks the winner.
func player(cell string) (string, bool) {
	if flagRe.MatchString(cell) {
		return flagName(cell), strings.Contains(cell, "|b=1") || strings.Contains(cell, "'''")
	}
	cell = attrRe.ReplaceAllString(cell, "")
	won := strings.Contains(cell, "'''")
	cell = strings.ReplaceAll(cell, "'''", "")
	cell = linkRe.ReplaceAllString(cell, "$1")
	if i := strings.Index(cell, "{{"); i >= 0 {
		cell = cell[:i]
	}
	if i := strings.Index(cell, "<"); i >= 0 {
		cell = cell[:i]
	}
	cell = avgRe.ReplaceAllString(strings.TrimSpace(cell), "")
	return strings.TrimSpace(cell), won
}

// Window keeps the sessions around now: the last one that started and the
// next ones, at most n in all.
func Window(all []Session, now time.Time, n int) []Session {
	i := 0
	for i < len(all) && !all[i].Start.After(now) {
		i++
	}
	i = max(0, i-1)
	return all[i:min(len(all), i+n)]
}

// Upcoming is one open match with its session start.
type Upcoming struct {
	Start time.Time `json:"start"`
	Round string    `json:"round"`
	P1    string    `json:"p1"`
	P2    string    `json:"p2"`
}

// NextFor finds the earliest open match of a player for whom match is
// true, in a session that started at most six hours ago (the page may lag
// behind the result). nil when there is none.
func NextFor(all []Session, now time.Time, match func(string) bool) *Upcoming {
	var next *Upcoming
	for _, s := range all {
		if s.Start.Before(now.Add(-6*time.Hour)) || (next != nil && !s.Start.Before(next.Start)) {
			continue
		}
		for _, m := range s.Matches {
			if m.Winner == 0 && (match(m.P1) || match(m.P2)) {
				next = &Upcoming{s.Start, m.Round, m.P1, m.P2}
				break
			}
		}
	}
	return next
}
