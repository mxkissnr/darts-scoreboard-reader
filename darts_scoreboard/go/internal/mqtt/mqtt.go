// Package mqtt publishes the scoreboard to Home Assistant with MQTT
// discovery: one device with sensors, an overlay binary sensor and an
// event entity.
package mqtt

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"time"

	paho "github.com/eclipse/paho.mqtt.golang"

	"github.com/mxkissnr/darts-scoreboard-reader/go/internal/game"
	"github.com/mxkissnr/darts-scoreboard-reader/go/internal/supervisor"
)

// Topics.
const (
	Base        = "darts_scoreboard"
	TopicStatus = Base + "/status"
	TopicState  = Base + "/state"
	TopicEvent  = Base + "/event"
	// TopicSchedule carries the world championship schedule.
	TopicSchedule = Base + "/schedule"
	// TopicBracket carries the world championship draw.
	TopicBracket = Base + "/bracket"
	// TopicDiagnostics carries connection and reading health.
	TopicDiagnostics = Base + "/diagnostics"
	// TopicTournament carries the tournament statistics.
	TopicTournament = Base + "/tournament"
	// TopicMatches carries the matches seen to the end.
	TopicMatches = Base + "/matches"
	discoveryPfx = "homeassistant"
)

// Publisher holds the broker connection.
type Publisher struct {
	c       paho.Client
	version string
}

// Connect opens the connection with a last will that marks the device
// offline, and re-announces discovery after every reconnect.
func Connect(b supervisor.Broker, version string) (*Publisher, error) {
	p := &Publisher{version: version}
	scheme := "tcp"
	if b.SSL {
		scheme = "ssl"
	}
	opts := paho.NewClientOptions().
		AddBroker(fmt.Sprintf("%s://%s:%d", scheme, b.Host, b.Port)).
		SetClientID("darts_scoreboard").
		SetUsername(b.Username).
		SetPassword(b.Password).
		SetAutoReconnect(true).
		SetConnectRetry(true).
		SetConnectRetryInterval(10*time.Second).
		SetWill(TopicStatus, "offline", 1, true).
		SetOnConnectHandler(func(c paho.Client) {
			p.announce(c)
			c.Publish(TopicStatus, 1, true, "online")
			slog.Info("mqtt connected")
		}).
		SetConnectionLostHandler(func(_ paho.Client, err error) {
			slog.Warn("mqtt connection lost", "err", err)
		})
	p.c = paho.NewClient(opts)
	if t := p.c.Connect(); t.WaitTimeout(30*time.Second) && t.Error() != nil {
		return nil, t.Error()
	}
	return p, nil
}

// Close marks the device offline and disconnects.
func (p *Publisher) Close() {
	p.c.Publish(TopicStatus, 1, true, "offline").WaitTimeout(2 * time.Second)
	p.c.Disconnect(500)
}

var device = map[string]any{
	"identifiers":  []string{"darts_scoreboard"},
	"name":         "Darts Scoreboard",
	"manufacturer": "darts-scoreboard-reader",
	"model":        "TV scoreboard reader",
}

type entity struct {
	component, id, name, tmpl, icon string
	extra                           map[string]any
}

// orUnknown is a template that gives the state "unknown" for a null value.
func orUnknown(v string) string {
	return "{{ " + v + " if " + v + " is not none else 'None' }}"
}

func entities() []entity {
	var e []entity
	for i, pl := range []string{"p1", "p2"} {
		n := fmt.Sprintf("Player %d", i+1)
		e = append(e,
			entity{"sensor", pl + "_name", n, "{{ value_json." + pl + ".name }}", "mdi:account", nil},
			entity{"sensor", pl + "_score", n + " score", orUnknown("value_json." + pl + ".score"), "mdi:bullseye-arrow", nil},
			entity{"sensor", pl + "_sets", n + " sets", orUnknown("value_json." + pl + ".sets"), "mdi:numeric", nil},
			entity{"sensor", pl + "_legs", n + " legs", orUnknown("value_json." + pl + ".legs"), "mdi:numeric", nil},
			entity{"sensor", pl + "_finish", n + " checkout path", "{{ value_json." + pl + ".finish }}", "mdi:target", nil},
			entity{"sensor", pl + "_180s", n + " 180s", "{{ value_json." + pl + ".count_180 }}", "mdi:numeric-1-circle", nil},
			entity{"binary_sensor", pl + "_on_finish", n + " on a finish", "{{ 'ON' if value_json." + pl + ".on_finish else 'OFF' }}", "mdi:target-variant", nil},
			entity{"sensor", pl + "_average", n + " average", "{{ value_json." + pl + ".average }}", "mdi:chart-line", map[string]any{"state_class": "measurement"}},
			entity{"sensor", pl + "_first9", n + " first nine average", "{{ value_json." + pl + ".first9 }}", "mdi:chart-line-variant", map[string]any{"state_class": "measurement"}},
			entity{"sensor", pl + "_win_chance", n + " win chance", orUnknown("value_json." + pl + ".win_chance"), "mdi:percent", map[string]any{
				"unit_of_measurement": "%", "state_class": "measurement",
			}},
			entity{"sensor", pl + "_high_checkout", n + " highest checkout", "{{ value_json." + pl + ".high_checkout }}", "mdi:trophy-variant", nil},
			entity{"sensor", pl + "_100s", n + " 100+ visits", "{{ value_json." + pl + ".count_100 }}", "mdi:numeric", nil},
			entity{"sensor", pl + "_140s", n + " 140+ visits", "{{ value_json." + pl + ".count_140 }}", "mdi:numeric", nil},
		)
	}
	e = append(e,
		entity{"sensor", "last_thrower", "Last thrower", "{{ value_json.last_thrower }}", "mdi:arrow-right-bold", nil},
		entity{"sensor", "next_thrower", "Next thrower", "{{ value_json.next_thrower }}", "mdi:arrow-right-bold-outline", nil},
		entity{"sensor", "phase", "Match phase", "{{ value_json.phase }}", "mdi:scoreboard-outline", map[string]any{
			"device_class": "enum",
			"options":      game.Phases,
		}},
		entity{"sensor", "match_180s", "Match 180s", "{{ value_json.match_180s }}", "mdi:numeric", nil},
		entity{"sensor", "last_visit", "Last visit", "{{ value_json.last_visit }}", "mdi:counter", map[string]any{
			"json_attributes_topic":    TopicState,
			"json_attributes_template": "{{ {'player': value_json.last_visit_by} | tojson }}",
		}},
		entity{"sensor", "wm_schedule", "World Championship next session", "{{ value_json.next if value_json.next else 'None' }}", "mdi:calendar-star", map[string]any{
			"state_topic":              TopicSchedule,
			"device_class":             "timestamp",
			"json_attributes_topic":    TopicSchedule,
			"json_attributes_template": "{{ {'sessions': value_json.sessions, 'updated': value_json.updated, 'source': value_json.source} | tojson }}",
		}},
		entity{"binary_sensor", "wm_session", "World Championship session live", "{{ 'ON' if value_json.session_live else 'OFF' }}", "mdi:calendar-clock", map[string]any{
			"state_topic": TopicSchedule,
		}},
		entity{"sensor", "wm_bracket", "World Championship draw", "{{ value_json.updated }}", "mdi:tournament", map[string]any{
			"state_topic":              TopicBracket,
			"device_class":             "timestamp",
			"json_attributes_topic":    TopicBracket,
			"json_attributes_template": "{{ {'rounds': value_json.rounds, 'players': value_json.players} | tojson }}",
		}},
		entity{"sensor", "favorite_next_match", "Next match of a favourite", "{{ value_json.favorite_next.start if value_json.favorite_next else 'None' }}", "mdi:account-star", map[string]any{
			"state_topic":              TopicSchedule,
			"device_class":             "timestamp",
			"json_attributes_topic":    TopicSchedule,
			"json_attributes_template": "{{ (value_json.favorite_next or {}) | tojson }}",
		}},
		entity{"sensor", "tournament_180s", "Tournament 180s", "{{ value_json.count_180 }}", "mdi:numeric", map[string]any{"state_topic": TopicTournament}},
		entity{"sensor", "tournament_nine_darters", "Tournament nine-darters", "{{ value_json.nine_darters }}", "mdi:numeric-9-circle", map[string]any{"state_topic": TopicTournament}},
		entity{"sensor", "tournament_matches", "Tournament matches seen", "{{ value_json.matches }}", "mdi:counter", map[string]any{"state_topic": TopicTournament}},
		entity{"sensor", "tournament_high_checkout", "Tournament highest checkout", "{{ value_json.high_checkout }}", "mdi:trophy", map[string]any{
			"state_topic":              TopicTournament,
			"json_attributes_topic":    TopicTournament,
			"json_attributes_template": "{{ {'player': value_json.high_checkout_by, 'edition': value_json.edition} | tojson }}",
		}},
		entity{"sensor", "last_match", "Last match", "{{ value_json.matches[0].title if value_json.matches else 'None' }}", "mdi:history", map[string]any{
			"state_topic":              TopicMatches,
			"json_attributes_topic":    TopicMatches,
			"json_attributes_template": "{{ {'matches': value_json.matches} | tojson }}",
		}},
		entity{"binary_sensor", "connected", "TV connected", "{{ 'ON' if value_json.connected else 'OFF' }}", "mdi:television", map[string]any{
			"state_topic": TopicDiagnostics, "device_class": "connectivity", "entity_category": "diagnostic",
		}},
		entity{"sensor", "frame_time", "Frame time", "{{ value_json.frame_ms if value_json.frame_ms is not none else 'None' }}", "mdi:timer-outline", map[string]any{
			"state_topic": TopicDiagnostics, "unit_of_measurement": "ms", "state_class": "measurement", "entity_category": "diagnostic",
		}},
		entity{"sensor", "rejected_readings", "Rejected readings", "{{ value_json.rejected_pct if value_json.rejected_pct is not none else 'None' }}", "mdi:alert-circle-outline", map[string]any{
			"state_topic": TopicDiagnostics, "unit_of_measurement": "%", "state_class": "measurement", "entity_category": "diagnostic",
		}},
		entity{"binary_sensor", "overlay", "Scoreboard visible", "{{ 'ON' if value_json.overlay else 'OFF' }}", "mdi:scoreboard", nil},
		entity{"event", "event", "Darts event", "", "mdi:bullseye", map[string]any{
			"state_topic": TopicEvent,
			"event_types": game.EventTypes,
		}},
	)
	return e
}

func (p *Publisher) announce(c paho.Client) {
	dev := map[string]any{}
	for k, v := range device {
		dev[k] = v
	}
	dev["sw_version"] = p.version
	for _, e := range entities() {
		cfg := map[string]any{
			"name":               e.name,
			"unique_id":          "darts_scoreboard_" + e.id,
			"default_entity_id":  e.component + ".darts_scoreboard_" + e.id,
			"availability_topic": TopicStatus,
			"icon":               e.icon,
			"device":             dev,
		}
		if e.tmpl != "" {
			cfg["state_topic"] = TopicState
			cfg["value_template"] = e.tmpl
		}
		for k, v := range e.extra {
			cfg[k] = v
		}
		b, _ := json.Marshal(cfg)
		c.Publish(fmt.Sprintf("%s/%s/%s/%s/config", discoveryPfx, e.component, Base, e.id), 1, true, b)
	}
}

type playerJSON struct {
	Name         string  `json:"name"`
	Score        *int    `json:"score"` // null until read, like sets and legs
	Sets         *int    `json:"sets"`
	Legs         *int    `json:"legs"`
	Finish       string  `json:"finish"`
	Count180     int     `json:"count_180"`
	OnFinish     bool    `json:"on_finish"`
	Average      float64 `json:"average"`
	HighCheckout int     `json:"high_checkout"`
	Count100     int     `json:"count_100"`
	Count140     int     `json:"count_140"`
	First9       float64 `json:"first9"`
	WinChance    *int    `json:"win_chance"` // percent
}

type stateJSON struct {
	Overlay     bool       `json:"overlay"`
	P1          playerJSON `json:"p1"`
	P2          playerJSON `json:"p2"`
	LastThrower string     `json:"last_thrower"`
	Match180s   int        `json:"match_180s"`
	NextThrower string     `json:"next_thrower"`
	Phase       string     `json:"phase"`
	LastVisit   int        `json:"last_visit"`
	LastVisitBy string     `json:"last_visit_by"`
}

// StatePayload renders the state topic. It is retained so a Home Assistant
// restart sees the last values. chance is player 1's win chance in percent,
// nil when unknown.
func StatePayload(s game.State, overlay bool, chance *int) []byte {
	pl := func(i int) playerJSON {
		// Before the scoreboard was read the counts are not 0 but unknown.
		// A score of 0 is no reading either: a leg ends with it.
		var score, sets, legs *int
		if s.Scores[i] > 0 {
			score = &s.Scores[i]
		}
		if s.Names[i] != "" {
			sets, legs = &s.Sets[i], &s.Legs[i]
		}
		win := chance
		if chance != nil && i == 1 {
			c := 100 - *chance
			win = &c
		}
		return playerJSON{s.Names[i], score, sets, legs, s.Finish[i], s.Count180[i], s.OnFinish[i],
			math.Round(s.Average(i)*10) / 10, s.HighCheckout[i], s.Count100[i], s.Count140[i],
			math.Round(s.First9(i)*10) / 10, win}
	}
	thrower := ""
	if s.LastThrower >= 0 {
		thrower = s.Names[s.LastThrower]
	}
	next := ""
	if n := s.NextThrower(); n >= 0 {
		next = s.Names[n]
	}
	// Match 180s counts the 180s seen; the tile's own number is unreliable.
	b, _ := json.Marshal(stateJSON{overlay, pl(0), pl(1), thrower, s.Count180[0] + s.Count180[1], next, s.Phase,
		s.LastVisit, s.LastVisitBy})
	return b
}

// State publishes the state payload.
func (p *Publisher) State(payload []byte) {
	p.c.Publish(TopicState, 0, true, payload)
}

// Schedule publishes the world championship schedule (retained).
func (p *Publisher) Schedule(payload []byte) {
	p.c.Publish(TopicSchedule, 0, true, payload)
}

// Bracket publishes the world championship draw (retained).
func (p *Publisher) Bracket(payload []byte) {
	p.c.Publish(TopicBracket, 0, true, payload)
}

// Diagnostics publishes the health payload (retained).
func (p *Publisher) Diagnostics(payload []byte) {
	p.c.Publish(TopicDiagnostics, 0, true, payload)
}

// Tournament publishes the tournament statistics (retained).
func (p *Publisher) Tournament(payload []byte) {
	p.c.Publish(TopicTournament, 0, true, payload)
}

// Matches publishes the matches seen to the end (retained).
func (p *Publisher) Matches(payload []byte) {
	p.c.Publish(TopicMatches, 0, true, payload)
}

// Event publishes one event (not retained: an event happens once).
func (p *Publisher) Event(e game.Event) {
	b, _ := json.Marshal(e)
	p.c.Publish(TopicEvent, 1, false, b)
}
