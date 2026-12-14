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
	var got map[string]any
	if err := json.Unmarshal(StatePayload(s, true), &got); err != nil {
		t.Fatal(err)
	}
	if got["next_thrower"] != "B" || got["phase"] != "playing" {
		t.Fatalf("payload %v", got)
	}
	p1 := got["p1"].(map[string]any)
	for _, k := range []string{"name", "score", "sets", "legs", "finish", "count_180", "on_finish", "average", "high_checkout", "count_100", "count_140"} {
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
	// championship, favourite, four tournament, three diagnostic, overlay,
	// event.
	if n := len(entities()); n != 2*11+18 {
		t.Errorf("%d entities", n)
	}
}
