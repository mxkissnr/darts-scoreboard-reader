# Changelog

Versions below 1.0.0 are work in progress: entities, events and options can still change.

## 0.10.1

- **Highlights after a match no longer set off effects or count for the statistics: once a match is won, its result stays until the next two players show up, also after adverts and a restart. Highlights of a finished match during the next one are silent as well.**
- **The win chance is more careful early in a match: a few good visits no longer look like a decided match.**
- **The first frame of another match is no longer counted for the match before it.**

## 0.10.0

- **Live win chance: two new sensors show how likely each player is to win the match, worked out after every visit from the score, sets, legs, throwing order and both averages. It is an estimate from a simple model.**
- **Nine-darter alarm: the new event `nine_darter_watch` fires when a player opens a leg with two 180s, before the third visit.**
- **First nine average per player: the scoring power in the first three visits of a leg.**
- **Match archive: the new sensor Last match shows the latest result; its attribute `matches` holds the last ten matches with averages, 180s and highest checkouts. Kept across restarts.**
- **A restart no longer loses the running match: averages, 180s and checkouts go on when the same players are back on screen within 30 minutes.**
- **A nine-darter is also recognised when the recording was rewound to the start of the leg.**
- **Advert pictures are no longer taken for the scoreboard, which ended the advert phase for some seconds and showed nonsense player names: both names must be readable, or one name and the match format ("First to 4").**

## 0.9.12

- **The scoreboard is found again when the TV device delivers the picture too bright. After a restart an NVIDIA Shield can brighten the video twice in screenshots and recordings; the app then saw no scoreboard and reported adverts during the match.**
- **Score, sets and legs are `unknown` instead of 0 as long as nothing has been read.**
- **When a watched app shows no scoreboard for five minutes, the log says so once with the measured brightness, and with debug capture on the picture is saved (`missing-<time>.png`).**
- **Debug capture keeps the newest 200 pictures instead of stopping at 200.**

## 0.9.11

- **Highlights of the same match no longer set off the effects again: when the sets on the scoreboard go back, the break is showing an earlier set, and no game events are sent for 30 seconds.**

## 0.9.10

- **Scores with touching digits are read correctly: 441 or 401 could be read as 41 for a whole visit, which gave wrong averages, false `no_score` events and false set and match darts.**
- **A score that drops by more than 180 is never taken over at once: no visit scores that much, so it has to stay on screen for three seconds first.**
- **After a checkout of 100 or more only `high_finish` is sent to Home Assistant, not `checkout` and `leg_won` as well: the leg effect used to follow the high finish effect and held up the next 180 by about four seconds. The statistics still count every event.**

## 0.9.9

- **The World Championship order of play shows the player names and winners again. Wikipedia changed how it writes the names, so from the second round on every match showed as open.**

## 0.9.8

- **Faster light effects at the end of a set or match: when one frame carries several game events (set won, match won, leg won, checkout), only the biggest one is sent to Home Assistant as an event. The lights play their effects one after the other, so the match celebration used to wait up to 15 seconds behind the effects of the lesser events. The tournament statistics still count every event.**

## 0.9.7

- **Captions over a player's numbers (other than BREAK OF THROW) are written to the debug log with the words as read, and their frame is saved with the other debug captures (file name `caption-<time>.png`). This is to calibrate SET WIN and BULLSEYE FINISH; nothing about the readings or events changes.**

## 0.9.6

- **Fewer slow frames while a player is on a finish: the checkout path is read at most once a second as long as the score is unchanged (before, its flickering box went to tesseract in every frame, 20 frames of 200 to 260 ms in a row). A changed score reads the path at once, and nothing about the score, the events or the light effects gets slower.**

## 0.9.5

- **A set won while an advert covers the scoreboard is taken over correctly: the new start scores (501) shown when the board comes back are accepted at once, where before the old scores (like 25 and 20) stayed on the board.**

## 0.9.4

- **A programme trailer in the logo's corner no longer ends the darts mode: an advert needs the scoreboard gone for 20 seconds as well as the logo (before, two checks in a row were enough, so a trailer during a replay counted as an advert).**

## 0.9.3

- **The winner banner is only looked for in the two minutes after the scoreboard was last on screen, not during long adverts or camera shots: the banner field cost about 190 ms once a second for the whole break.**

## 0.9.2

- **Fields whose picture did not change no longer go back to tesseract every few seconds: video noise added up against the last reading until it passed the limit, which cost a slow frame (about 190 ms) for the header and a score every 1 to 5 seconds.**

## 0.9.1

- **The winner banner and the "BREAK OF THROW" caption are read at most once a second instead of in every frame: the moving picture behind them kept the pixel check from holding, so up to 20 frames in a row took about 190 ms each.**

## 0.9.0

- **During the world championship, `match_won` carries the winner's country (three-letter code as on Wikipedia, e.g. NED) and `match_started` the countries of both players, so automations can react to the winner's nation.**
- **"BREAK OF THROW" over a player's numbers is recognised: the score stays as it was instead of a misread or rejected reading, and the new event `break_of_throw` names the player who broke the throw.**

## 0.8.3

- **Fixes a crash (concurrent map writes) when the known checkout path was filled in while the other fields of the same player were still being read.**

## 0.8.2

- **Adverts after a match are recognised too: the phase stayed on finished until the next match.**
- **Frames no longer wait for the logo check: its own screenshot (about 250 ms every two seconds) runs beside them.**
- **The checkout path is read only until two readings agree for a score; its greyed-out box went to tesseract in every frame, about 200 ms each while a player was on a finish.**

## 0.8.1

- **After a look back at another match, the live match goes on with its counts (180s, sets, statistics) instead of starting afresh.**
- **Legs going back to 0 after a set are taken over even when the board shows that only after an advert; before, every leg reading was rejected until the next leg.**
- **A set or leg count the rules reject is taken over after three seconds on screen, without events, like a score.**

## 0.8.0

- **Scores, sets and legs are read in well under a millisecond: the app learns the digits of the scoreboard from tesseract while it runs and reads every number it knows without it (about 400 ms before). Events come out about half a second after the score shows, with capture mode `stream` and an interval of 0.2 seconds.**
- **The capture interval can be set down to 0.2 seconds (was 0.5).**
- **The 180 tile is only read when it is on screen; before, its empty place on the moving picture went to tesseract in every frame.**

## 0.7.4

- **A look back at earlier matches no longer sets off effects: a match first seen part-way through sends no game events for its first 30 seconds.**

## 0.7.3

- **Updates install in seconds: each release now ships ready-built images for amd64 and aarch64, so Home Assistant no longer builds the app on the device.**
- **The app has its own icon and logo in Home Assistant.**

## 0.7.2

- **The broadcaster's logo is checked every two seconds instead of four: the `advert` phase starts and ends about 2 to 4 seconds after the logo goes or returns.**

## 0.7.1

- **A nine-darter now needs the three counted visits and the checkout to add up to 501; a leg with visits missed or misread was reported as one.**

## 0.7.0

- **New phase `advert` with events `advert_started` / `advert_ended`: an advert break is told apart from other broadcast without the scoreboard by the broadcaster's logo (the cyan line of the Sport1 logo, checked every four seconds).**

## 0.6.4

- **When a paused recording resumes a few seconds early and shows the start of the leg again, the replayed visits (and the 180 tile) are no longer counted a second time.**

## 0.6.3

- **The end of a match is now detected from the "WINNER" banner that replaces the scoreboard after the match-winning dart. The last checkout, leg, set and match_won are reported, even though the scoreboard never shows the final leg.**

## 0.6.2

- **A score read with one digit lost (310 read as 30) no longer counts; it caused a false set dart.**
- **For the player who is not throwing, a checkout path must add up to the score; a misread one ("T7 D18" at 87) is ignored and the last valid path stays.**
- **German translations for the options `favorites` and `debug_capture`.**

## 0.6.1

- **The checkout path of the player who is not throwing is read again: the greyed-out box has a brightness gradient that hid the text from the reader.**
- **A single frame of scoreboard no longer ends a break; it takes two frames in a row like every other reading.**
- **When the scoreboard returns after a leg ended off screen and the next leg's first visit is already on it, that visit now counts (average, 180).**

## 0.6.0

- **Busts and visits of 0 are inferred from the throwing order: new event `no_score`, and the average counts them.**
- **New events `set_dart_missed` and `match_dart_missed`, `deciding_leg` and `sudden_death`, and `whitewash` and `comeback` together with `match_won`. The blueprint has inputs for all of them.**
- **During the world championship, misread player names are corrected with the names from the draw.**
- **New option `favorites`: events of these players carry `favorite: true`, and the new sensor `favorite_next_match` shows their next world championship match.**
- **Tournament statistics: 180s, nine-darters, matches and the highest checkout of the matches seen during the world championship, kept across restarts.**
- **Diagnostic entities: TV connection, time per frame and the share of rejected readings.**
- **New option `debug_capture`: saves the scoreboard area of rejected readings to the app's config folder, to help add test cases.**

## 0.5.0

- **New sensor `wm_bracket`: the full world championship draw from the first round to the final, with seeds and scores, from the same Wikipedia page, and attribute `players` with each qualifier's country and PDC Order of Merit place (for the ranked qualifiers).**
- **New binary sensor `wm_session`: on from ten minutes before a world championship session until all its matches have a result (at most six hours), so automations can follow the schedule.**

## 0.4.0

- **New event `nine_darter`: a leg seen from 501 won in three visits.**
- **`leg_won` now says whether the same leg also won the set (value 1) or the match (value 2), so an automation can show only the biggest effect. The blueprint runs its leg actions only for legs that decide neither, and has new inputs for visits and nine-darters.**
- **New sensor `wm_schedule`: during the PDC World Championship the app reads the order of play and results from Wikipedia every five minutes (option `world_championship`, on by default).**
- **Match formats shown as "Best of 11" are understood (first to 6).**
- **In the deciding set (both players one set from the match) a leg only wins the set with two clear legs, and a sudden-death leg decides when both reach two legs past the usual count, as at the world championship. Set and match darts follow this rule.**

## 0.3.1

- **A score read wrongly at the start of a match no longer blocks the player's score until the next leg: when the screen shows a different score for three seconds, it is taken over (without a visit event).**

## 0.3.0

- **New capture mode `stream`: the app keeps a screen recording running instead of taking a screenshot per frame, so events arrive about a second earlier. It needs about a quarter of a CPU core more; the default stays `screencap`.**
- **The default capture interval is now 0.5 s (was 1 s); the shortest allowed is 0.25 s.**

## 0.2.0

- **Match statistics per player: three-dart average, highest checkout and the number of 100+ and 140+ visits, plus the last visit and who threw it.**
- **Match 180s now counts the 180s of both players instead of the number on the 180 graphic, which was unreliable.**

## 0.1.5

- **The checkout path of the player who is not throwing is read too: the app finds the path box itself instead of reading the broadcast next to it, so greyed-out paths and "Bull" are recognised.**
- **Paths showing only the darts still to throw during a visit are accepted ("Bull" at 130 after two treble 20s).**
- **A 180 counts from the first frame that shows it, about a second earlier.**

## 0.1.4

- **Faster reactions: a won leg or set counts from the first frame that shows it (legs up by one and both scores back to the start value), the fields are read in parallel, and the interval counts from the start of each frame. Light effects come about one to two seconds earlier.**
- **The checkout path stays shown while its box is greyed out during the opponent's throw.**

## 0.1.3

- **Player names are read again when the seeding loses its bracket ("Gilding 28)"), so the scoreboard is recognised and the match starts.**
- **Stray dots and a small first letter in a name are corrected ("l.ee" becomes "Lee").**

## 0.1.2

- **The phase switches to playing as soon as the scoreboard is on screen, also when the app starts in the middle of a match; breaks are detected from then on.**
- **A single misread player name no longer starts a new match and resets the counters.**

## 0.1.1

- **Fix: the app could not read its options in Home Assistant ("permission denied" on start).**
- **The start script now changes file ownership only where the app needs it and never follows links.**

## 0.1.0

- **First version: reads names, sets, legs, scores and checkout paths from the darts scoreboard on an Android TV device and publishes them to Home Assistant over MQTT.**
- **Events for match start, every visit, 180s, set and match darts, checkouts, legs, sets, match won and breaks; a match phase sensor, "on a finish" per player and the next thrower.**
