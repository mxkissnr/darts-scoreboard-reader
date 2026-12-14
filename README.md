<p align="center"><img src="darts_scoreboard/logo.png" alt="Darts Scoreboard" width="250"></p>

# darts-scoreboard-reader

> **Work in progress.** This app is experimental: field positions fit one scoreboard graphic, readings can be wrong, and entities and events may still change without notice.

Home Assistant app that reads the darts scoreboard from an Android TV device over adb and publishes scores and events (180, checkout, leg/set/match won) over MQTT discovery.

See [darts_scoreboard/DOCS.md](darts_scoreboard/DOCS.md).

## Development

Go code lives in `darts_scoreboard/go`. `go test ./...` runs the logic tests; the tests that read real scoreboard images need tesseract and skip without it. OCR output differs between tesseract versions, so run them against the version the app ships:

```sh
docker build -f darts_scoreboard/Dockerfile.test darts_scoreboard
```

The OCR image tests need crops of real broadcasts in `darts_scoreboard/go/internal/ocr/testdata/` (`sb_<id>.png`, optional `t180_<id>.png`, and `golden.json` with the expected readings). They are not part of the repository because they come from TV broadcasts; the test skips without them.

## Blueprint

`blueprints/automation/darts_scoreboard_events.yaml` runs your own actions for each app event (180, checkout, high finish, leg, set, match, match start, set and match darts, breaks), with `player` and `value` as variables. Import it in Home Assistant under Settings → Automations & scenes → Blueprints → Import blueprint, with this URL:

`https://github.com/mxkissnr/darts-scoreboard-reader/blob/main/blueprints/automation/darts_scoreboard_events.yaml`

## License and trademarks

GPL-3.0-only, see [LICENSE](LICENSE).

This project is not affiliated with, endorsed by or connected to Zattoo, NVIDIA, Sky, the PDC or any broadcaster. All names and trademarks belong to their owners and are used only to describe compatibility.
