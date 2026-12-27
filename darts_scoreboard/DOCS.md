# Darts Scoreboard

Reads the on-screen darts scoreboard from an Android TV device (for example an NVIDIA Shield) and publishes it to Home Assistant over MQTT. No app runs on the TV device: screenshots are taken over adb.

## What you get

One device, **Darts Scoreboard**, with:

| Entity | Content |
|---|---|
| `sensor.darts_scoreboard_p1_name` / `p2_name` | Player names |
| `sensor.darts_scoreboard_p1_score` / `p2_score` | Points remaining; `unknown` until read, like sets and legs |
| `sensor.darts_scoreboard_p1_sets`, `_legs` | Sets and legs |
| `sensor.darts_scoreboard_p1_finish` | Checkout path shown on screen, e.g. `T20 D6` |
| `sensor.darts_scoreboard_p1_180s` | 180s in this match |
| `sensor.darts_scoreboard_p1_average` | Three-dart average in this match, from the visits seen on screen. Busts and visits of 0 do not change the score; they are counted when the throwing order shows them (see `no_score`), otherwise missed, so it can read slightly high |
| `sensor.darts_scoreboard_p1_first9` | Average over the first nine darts of the legs seen from their start |
| `sensor.darts_scoreboard_p1_win_chance` | Chance to win the match in percent; `unknown` until names, scores and the match format are read. See *Win chance* below |
| `sensor.darts_scoreboard_p1_high_checkout` | Highest checkout in this match |
| `sensor.darts_scoreboard_p1_100s` / `_140s` | Visits of 100-139 / 140-179 in this match |
| `sensor.darts_scoreboard_match_180s` | 180s of both players in this match |
| `sensor.darts_scoreboard_last_visit` | Latest visit seen (checkouts included); attribute `player` |
| `binary_sensor.darts_scoreboard_wm_session` | On from ten minutes before a world championship session until all its matches have a result on Wikipedia (at most six hours) |
| `sensor.darts_scoreboard_wm_bracket` | Time of the last update; attribute `rounds` holds the draw: seven lists of places (128, 64, 32, 16, 8, 4, 2), each with player `n`, seed and score `s` once known. Place 2k and 2k+1 of a round play each other; the winner moves to place k of the next round. Attribute `players` maps each qualifier to country code `c` (as on Wikipedia, e.g. ENG, GER) and PDC Order of Merit place `r` (ranked qualifiers only) |
| `sensor.darts_scoreboard_wm_schedule` | Start of the next world championship session; attribute `sessions` holds the last session that started and the next ones (up to eight), each with its matches: players, score in sets, winner, legs of each set |
| `sensor.darts_scoreboard_favorite_next_match` | Start of the next world championship session with an open match of a favourite (option `favorites`); attributes `round`, `p1`, `p2` |
| `sensor.darts_scoreboard_tournament_180s`, `_nine_darters`, `_matches`, `_high_checkout` | Totals of the matches the app saw during this world championship (outside it: since 11 January); `high_checkout` has attributes `player` and `edition`. Kept across restarts |
| `sensor.darts_scoreboard_last_match` | Latest match seen to its end, e.g. `Littler 4:1 Price`; attribute `matches` holds the last ten, newest first, each with `ended`, `winner` and per player score, averages, 180s, 140s, 100s and highest checkout. Kept across restarts |
| `binary_sensor.darts_scoreboard_connected` | Diagnostic: adb connection to the TV device, updated every 30 s |
| `sensor.darts_scoreboard_frame_time` | Diagnostic: mean time per frame over the last 30 s (unknown while no watched app is open) |
| `sensor.darts_scoreboard_rejected_readings` | Diagnostic: share of frames in the last 30 s with a reading the darts rules rejected; a high value means the field positions do not fit |
| `sensor.darts_scoreboard_last_thrower` / `next_thrower` | Player whose score changed last / the other one |
| `sensor.darts_scoreboard_phase` | `off` (no watched app in front), `playing`, `break` (scoreboard gone for over a minute during a match), `finished` (match won), `advert` (the broadcaster's logo is gone during a match, see below) |
| `binary_sensor.darts_scoreboard_p1_on_finish` | Score can be checked out (170 or less, no bogey number) |
| `binary_sensor.darts_scoreboard_overlay` | Scoreboard currently on screen |
| `event.darts_scoreboard_event` | see below, each with `player` and `value`, and `favorite: true` for a favourite player. During the world championship `match_won` also carries `country`, the winner's three-letter code from the Wikipedia list of qualifiers (the `players` attribute of `sensor.darts_scoreboard_wm_bracket`, e.g. ENG, NED); a player not on the list, or a name read from the scoreboard that fits two listed players of different countries, has no `country` (read it with `default('')`) |

Events:

| Event | When | `value` |
|---|---|---|
| `match_started` | A new pair of players shows up (also when the app starts during a match); `player` is "A vs B". `country` is "ENG vs NED" in the same order, with an empty side for an unknown player (none when both are unknown). A match first seen part-way through (sets, legs or a score already played) sends no other game events for its first 30 seconds: a look back at earlier matches shows their winning legs. The same applies when the sets go back, which means highlights of an earlier set. After `match_won` the match sends no game events at all until another pair shows up: its scoreboard can then only be a highlight. When the previous match comes back within 30 minutes, it goes on with its counts and sends no `match_started` | |
| `visit` | A player's score dropped | points scored |
| `180` | A visit of 180 (or the 180 graphic when the score change was missed) | player's 180s this match |
| `set_dart` / `match_dart` | A player gets on a finish in a leg that would win the set / match | score left |
| `checkout` | Leg won; the score the winner had left | checkout |
| `high_finish` | Checkout of 100 or more; sent instead of the `checkout` and `leg_won` of that leg | checkout |
| `leg_won`, `set_won`, `match_won` | Counters moved; the match format comes from the scoreboard header ("First to 3", or "Best of 5" read as first to 3); in the deciding set a player needs two clear legs, with a sudden-death leg at two legs past the usual count (world championship rule) | `leg_won`: 0, or 1 / 2 when the same leg also won the set / match; sets for `set_won` |
| `nine_darter` | A leg seen from 501 won in three visits | checkout |
| `nine_darter_watch` | A leg seen from 501 opened with two 180s: the next visit can finish a nine-darter | score left (141) |
| `no_score` | A visit that left the score unchanged (bust or no score). Visits alternate, so it is inferred when the same player scores twice in a row, or wins the leg right after their own visit; it can come one visit late. Not inferred when both scores changed while the scoreboard was hidden | |
| `set_dart_missed` / `match_dart_missed` | A player who was on a set / match finish ended the next visit without winning the leg. The picture does not show which darts were aimed at a double: it means the player had the chance in that visit | score that was left |
| `deciding_leg` | The next leg decides the match for either player | |
| `sudden_death` | The sudden-death leg of the deciding set starts (instead of `deciding_leg`) | |
| `whitewash` | With `match_won`: the loser won no set (no leg in a legs-only match) | |
| `comeback` | With `match_won`: the winner was two or more sets (legs) behind during the match | largest deficit |
| `break_of_throw` | The scoreboard writes "BREAK OF THROW" over a player's sets, legs and score after that player won a leg the opponent started; `player` is that player. Meanwhile the player's numbers keep their last values. The leg counter is hidden under the words, so the `leg_won` of that leg can come after this event | |
| `break_started` / `break_ended` | Scoreboard gone for over a minute during a match / back | |
| `advert_started` / `advert_ended` | Advert break: the broadcaster's logo is gone in two checks in a row and the scoreboard has been gone for 20 seconds / logo or scoreboard back. After an advert without the scoreboard the phase is `break` until it returns (then `break_ended`) | |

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
- During the world championship, a player name read from the scoreboard is replaced by the closest qualifier name from the draw when exactly one is within one edit (two from eight letters); short names must match exactly.
- A 180 is a score drop of exactly 180, or the 180 graphic appearing when the drop itself was missed.
- A checkout is a leg won; its value is the score the winner had left.
- **Captions**: when words run across a player's sets, legs and score ("BREAK OF THROW"), the app reads the words instead of the numbers, keeps the numbers it had and counts no rejected reading. Other words than BREAK OF THROW give no event.
- **Win chance**: from the remaining scores and each player's match average the app works out how many visits each needs, and from that the chance to win the leg, the set and the match. Early in a match the average is pulled towards 92, and the chance allows for how little a few visits say about a player's form. The checkout chances are rough figures for professionals and were not fitted to results, so take it as an estimate.
- **Restart**: the running match is saved every ten seconds at most. When the same players are on screen within 30 minutes, its statistics go on; visits thrown in between are missing.
- **Adverts**: every two seconds the app also captures a few rows at the top left and looks for the cyan line under "LIVE" in the Sport1 logo. The logo is on screen throughout the broadcast and gone during adverts (an advert may show its own logo there, but not that line). The scoreboard must be gone for 20 seconds too, so a programme trailer over the logo during a replay is no advert. A broadcaster whose logo is never seen keeps the plain `break` phase. Sponsor clips between the adverts count as advert.

- **World Championship schedule** (option `world_championship`, on by default): from December to 10 January the app reads the order of play and the results from the English Wikipedia page of the PDC World Darts Championship every five minutes (via Wikipedia's API, nothing else is contacted). Volunteers update that page, usually a few minutes after a match ends, so it has results but no live scores; the match on TV is live through the scoreboard sensors. Turn the option off to make no requests outside your network.

## Options

- **Favourite players** (`favorites`): full names or surnames. Events of these players carry `favorite: true`, and `favorite_next_match` shows the start of their next world championship match.
- **Debug capture** (`debug_capture`, off by default): when the darts rules reject a reading, the captured scoreboard area is saved as PNG to the app's config folder (`addon_configs/<app>/debug` on the host, reachable over Samba or the file editor), at most one every 10 seconds. The newest 200 files are kept. A picture is also saved when a watched app shows no scoreboard for five minutes. The images help to add test cases for misreads. They come from TV broadcasts: keep them private and do not upload them.

The field positions fit the scoreboard graphic used at the 2027 world championship. Other tournaments may use a different graphic.

## Recordings

Playing a recording, the TV device may count as idle and go to sleep after its idle time (on the NVIDIA Shield 20 minutes by default), which turns the TV off. Screenshots over adb do not count as use. Set the device's sleep time (Settings → Device Preferences → Screen saver → Put device to sleep) to never or long enough for a session.

## Security

Network debugging gives full control over the TV device to anyone on the network who can reach port 5555 and is allowed on the TV. Allow only the Home Assistant host to reach that port (firewall rule) and only ever accept the prompt for this app.
