# Changelog

Versions below 1.0.0 are work in progress: entities, events and options can still change.

## 0.1.1

- **Fix: the app could not read its options in Home Assistant ("permission denied" on start).**
- **The start script now changes file ownership only where the app needs it and never follows links.**

## 0.1.0

- **First version: reads names, sets, legs, scores and checkout paths from the darts scoreboard on an Android TV device and publishes them to Home Assistant over MQTT.**
- **Events for match start, every visit, 180s, set and match darts, checkouts, legs, sets, match won and breaks; a match phase sensor, "on a finish" per player and the next thrower.**
