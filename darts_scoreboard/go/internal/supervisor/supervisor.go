// Package supervisor reads the app options and asks the Home Assistant
// Supervisor for the MQTT broker, so no broker details are entered by hand.
package supervisor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"time"
)

// Options mirrors the schema in config.yaml.
type Options struct {
	ShieldHost      string   `json:"shield_host"`
	IntervalSeconds float64  `json:"interval_seconds"`
	Apps            []string `json:"apps"`
	DebugLogging    bool     `json:"debug_logging"`
	// CaptureMode is "screencap" (a screenshot per frame) or "stream" (a
	// continuous screen recording, decoded here).
	CaptureMode string `json:"capture_mode"`
	// WorldChampionship fetches the PDC World Championship schedule and
	// results from Wikipedia during the tournament.
	WorldChampionship bool `json:"world_championship"`
	// Favorites are player names (full name or surname) whose events carry
	// favorite: true.
	Favorites []string `json:"favorites"`
	// DebugCapture saves the scoreboard band of rejected readings.
	DebugCapture bool `json:"debug_capture"`
}

// LoadOptions reads /data/options.json written by the Supervisor.
func LoadOptions(path string) (Options, error) {
	var o Options
	b, err := os.ReadFile(path)
	if err != nil {
		return o, err
	}
	if err := json.Unmarshal(b, &o); err != nil {
		return o, fmt.Errorf("%s: %w", path, err)
	}
	if o.ShieldHost == "" {
		return o, errors.New("option shield_host is empty")
	}
	// Digit fields are read from learned patterns in well under a
	// millisecond, so a frame can follow every 0.2 s (stream mode).
	if o.IntervalSeconds < 0.2 {
		o.IntervalSeconds = 0.2
	}
	return o, nil
}

// Broker is the MQTT service the Supervisor hands out.
type Broker struct {
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Username string `json:"username"`
	Password string `json:"password"`
	SSL      bool   `json:"ssl"`
}

// MQTT asks the Supervisor for the broker. It needs `services: [mqtt:need]`
// and `hassio_api: true` in config.yaml. The credentials are a user the
// Mosquitto app creates for this app; they are never logged.
func MQTT(ctx context.Context) (Broker, error) {
	var b Broker
	token := os.Getenv("SUPERVISOR_TOKEN")
	if token == "" {
		// Outside Home Assistant (local test run): broker from the
		// environment.
		if h := os.Getenv("MQTT_HOST"); h != "" {
			return Broker{Host: h, Port: 1883, Username: os.Getenv("MQTT_USER"), Password: os.Getenv("MQTT_PASSWORD")}, nil
		}
		return b, errors.New("SUPERVISOR_TOKEN not set (not running as a Home Assistant app?)")
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://supervisor/services/mqtt", nil)
	if err != nil {
		return b, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return b, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return b, fmt.Errorf("supervisor /services/mqtt: HTTP %d (is the Mosquitto broker app installed?)", resp.StatusCode)
	}
	var body struct {
		Data Broker `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return b, err
	}
	b = body.Data
	if b.Host == "" {
		return b, errors.New("supervisor returned no MQTT host")
	}
	if b.Port == 0 {
		b.Port = 1883
	}
	return b, nil
}
