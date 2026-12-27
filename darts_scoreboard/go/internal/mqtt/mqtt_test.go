package mqtt

import (
	"encoding/json"
	"testing"

	"github.com/mxkissnr/darts-scoreboard-reader/go/internal/game"
)

// Every value_template in the discovery config must find its key in the
// state payload, or the entity stays "unknown" in Home Assistant.
func TestStatePayloadMatchesTemplates(t *testing.T) {
	s := game.State{Names: [2]string{"A", "B"}, LastThrower: 0, Phase: game.PhasePlaying, OnFinish: [2]bool{true, false}}
	chance := 70
	var got map[string]any
	if err := json.Unmarshal(StatePayload(s, true, &chance), &got); err != nil {
		t.Fatal(err)
	}
	if got["next_thrower"] != "B" || got["phase"] != "playing" {
		t.Fatalf("payload %v", got)
	}
	p1 := got["p1"].(map[string]any)
	if p1["score"] != nil || p1["sets"] != 0.0 {
		t.Errorf("names read, score not: score %v, sets %v", p1["score"], p1["sets"])
	}
	if p2 := got["p2"].(map[string]any); p1["win_chance"] != 70.0 || p2["win_chance"] != 30.0 {
		t.Errorf("win chances %v and %v", p1["win_chance"], p2["win_chance"])
	}
	var empty map[string]any
	if err := json.Unmarshal(StatePayload(game.State{LastThrower: -1}, false, nil), &empty); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"score", "sets", "legs", "win_chance"} {
		if v := empty["p1"].(map[string]any)[k]; v != nil {
			t.Errorf("nothing read: %s = %v, want null", k, v)
		}
	}
	for _, k := range []string{"name", "score", "sets", "legs", "finish", "count_180", "on_finish", "average", "high_checkout", "count_100", "count_140", "first9", "win_chance"} {
		if _, ok := p1[k]; !ok {
			t.Errorf("p1.%s missing", k)
		}
	}
	for _, k := range []string{"overlay", "last_thrower", "match_180s", "last_visit", "last_visit_by"} {
		if _, ok := got[k]; !ok {
			t.Errorf("%s missing", k)
		}
	}
	// per player; thrower x2, phase, match 180s, last visit, three world
	// championship, favourite, four tournament, last match, three diagnostic, overlay,
	// event.
	if n := len(entities()); n != 2*13+19 {
		t.Errorf("%d entities", n)
	}
}
