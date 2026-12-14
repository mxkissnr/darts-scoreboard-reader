# Darts Scoreboard

Reads the on-screen darts scoreboard from an Android TV device (for example an NVIDIA Shield) and publishes it to Home Assistant over MQTT. No app runs on the TV device: screenshots are taken over adb.

## What you get

One device, **Darts Scoreboard**, with:

| Entity | Content |
|---|---|
| `sensor.darts_scoreboard_p1_name` / `p2_name` | Player names |
| `sensor.darts_scoreboard_p1_score` / `p2_score` | Points remaining |
| `sensor.darts_scoreboard_p1_sets`, `_legs` | Sets and legs |
| `sensor.darts_scoreboard_p1_finish` | Checkout path shown on screen, e.g. `T20 D6` |
| `sensor.darts_scoreboard_p1_180s` | 180s in this match |
| `sensor.darts_scoreboard_p1_average` | Three-dart average in this match, from the visits seen on screen (busts and visits of 0 do not change the score and are missed, so it reads slightly high) |
| `sensor.darts_scoreboard_p1_high_checkout` | Highest checkout in this match |
| `sensor.darts_scoreboard_p1_100s` / `_140s` | Visits of 100-139 / 140-179 in this match |
| `sensor.darts_scoreboard_match_180s` | 180s of both players in this match |
| `sensor.darts_scoreboard_last_visit` | Latest visit seen (checkouts included); attribute `player` |
| `binary_sensor.darts_scoreboard_wm_session` | On from ten minutes before a world championship session until all its matches have a result on Wikipedia (at most six hours) |
| `sensor.darts_scoreboard_wm_bracket` | Time of the last update; attribute `rounds` holds the draw: seven lists of places (128, 64, 32, 16, 8, 4, 2), each with player `n`, seed and score `s` once known. Place 2k and 2k+1 of a round play each other; the winner moves to place k of the next round. Attribute `players` maps each qualifier to country code `c` (as on Wikipedia, e.g. ENG, GER) and PDC Order of Merit place `r` (ranked qualifiers only) |
| `sensor.darts_scoreboard_wm_schedule` | Start of the next world championship session; attribute `sessions` holds the last session that started and the next ones (up to eight), each with its matches: players, score in sets, winner, legs of each set |
| `sensor.darts_scoreboard_last_thrower` / `next_thrower` | Player whose score changed last / the other one |
| `sensor.darts_scoreboard_phase` | `off` (no watched app in front), `playing`, `break` (scoreboard gone for over a minute during a match), `finished` (match won) |
| `binary_sensor.darts_scoreboard_p1_on_finish` | Score can be checked out (170 or less, no bogey number) |
| `binary_sensor.darts_scoreboard_overlay` | Scoreboard currently on screen |
| `event.darts_scoreboard_event` | see below, each with `player` and `value` |

Events:

| Event | When | `value` |
|---|---|---|
| `match_started` | A new pair of players shows up (also when the app starts during a match); `player` is "A vs B" | |
| `visit` | A player's score dropped | points scored |
| `180` | A visit of 180 (or the 180 graphic when the score change was missed) | player's 180s this match |
| `set_dart` / `match_dart` | A player gets on a finish in a leg that would win the set / match | score left |
| `checkout` | Leg won; the score the winner had left | checkout |
| `high_finish` | Checkout of 100 or more | checkout |
| `leg_won`, `set_won`, `match_won` | Counters moved; the match format comes from the scoreboard header ("First to 3", or "Best of 5" read as first to 3); in the deciding set a player needs two clear legs, with a sudden-death leg at two legs past the usual count (world championship rule) | `leg_won`: 0, or 1 / 2 when the same leg also won the set / match; sets for `set_won` |
| `nine_darter` | A leg seen from 501 won in three visits | checkout |
| `break_started` / `break_ended` | Scoreboard gone for over a minute during a match / back | |

Example automation trigger:

```yaml
triggers:
  - trigger: state
    entity_id: event.darts_scoreboard_event
conditions:
  - condition: state
    entity_id: event.darts_scoreboard_event
    attribute: event_type
    state: "180"
```

## Setup

1. Install the Mosquitto broker app. The broker address and credentials are taken from Home Assistant automatically.
2. On the TV device: Settings → Device Preferences → About → press *Build* seven times, then Developer options → turn on **Network debugging**. Note the IP address shown there.
3. Set **TV device address** to that IP address and start the app.
4. The TV asks once to allow debugging from this computer: choose *Always allow*.

## How it works

- Every few seconds the app checks which app is in front. Only while one of the **watched apps** is open does it capture the screen.
- **Capture mode** `screencap` (default) takes a screenshot per frame and reads only the screen rows that contain the scoreboard (about 0.6 s at 4K).
- **Capture mode** `stream` instead keeps a continuous screen recording running (1080p H.264, decoded with ffmpeg), so a frame is ready at once: events arrive about a second earlier. It costs about a quarter of a CPU core more while a watched app is open. The device stops a recording after three minutes; the app restarts it, which leaves a gap of about a second.
- Fields are read with tesseract. A value only counts after two identical readings in a row; legs, sets and 180s count from the first frame.
- A 180 is a score drop of exactly 180, or the 180 graphic appearing when the drop itself was missed.
- A checkout is a leg won; its value is the score the winner had left.

- **World Championship schedule** (option `world_championship`, on by default): from December to 10 January the app reads the order of play and the results from the English Wikipedia page of the PDC World Darts Championship every five minutes (via Wikipedia's API, nothing else is contacted). Volunteers update that page, usually a few minutes after a match ends, so it has results but no live scores; the match on TV is live through the scoreboard sensors. Turn the option off to make no requests outside your network.

The field positions fit the scoreboard graphic used at the 2027 world championship. Other tournaments may use a different graphic.

## Security

Network debugging gives full control over the TV device to anyone on the network who can reach port 5555 and is allowed on the TV. Allow only the Home Assistant host to reach that port (firewall rule) and only ever accept the prompt for this app.
