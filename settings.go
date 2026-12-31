// Copyright (C) 2026 moneasoftware.com (Monea Eduard) & hdsatelit.com (HD Satelit)
// SPDX-License-Identifier: GPL-2.0-only

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

func itoa(n int) string { return strconv.Itoa(n) }

// settings is what stays from one start to another.
type settings struct {
	Receiver *Receiver `json:"receiver,omitempty"`
	Volume   int       `json:"volume"`
	Opened   int       `json:"opened"` // how many times the first words were said
	Said     string    `json:"said,omitempty"`
	Full     bool      `json:"full"`
	Place    [4]int    `json:"place"` // of the window: x, y, width, height
	Largest  bool      `json:"largest"`

	path  string
	timer *time.Timer
}

func settingsFolder() string {
	if f := os.Getenv("HDS_MIRROR_FOLDER"); f != "" { // for the tests
		return f
	}
	d, err := os.UserConfigDir()
	if err != nil {
		return os.TempDir()
	}
	return filepath.Join(d, "HDSatelitMirror")
}

func readSettings() *settings {
	s := &settings{Volume: 100, path: filepath.Join(settingsFolder(), "settings.json")}
	b, err := os.ReadFile(s.path)
	if err == nil && json.Unmarshal(b, s) != nil {
		s = &settings{Volume: 100, path: s.path}
	}
	if s.Receiver != nil && s.Receiver.Address == "" {
		s.Receiver = nil
	}
	s.Volume = max(0, min(100, s.Volume))
	return s
}

// save writes a new file and puts it in the place of the old one, so that a stop in the middle loses nothing.
func (s *settings) save() {
	b, err := json.MarshalIndent(s, "", " ")
	if err != nil {
		return
	}
	if err = os.MkdirAll(filepath.Dir(s.path), 0o755); err == nil {
		if err = os.WriteFile(s.path+".new", b, 0o600); err == nil {
			err = os.Rename(s.path+".new", s.path)
		}
	}
	if err != nil {
		note("settings: %v", err)
	}
}
