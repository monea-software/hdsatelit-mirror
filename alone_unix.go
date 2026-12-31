// Copyright (C) 2026 moneasoftware.com (Monea Eduard) & hdsatelit.com (HD Satelit)
// SPDX-License-Identifier: GPL-2.0-only

//go:build linux || darwin

package main

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"time"
)

// ONE WINDOW ONLY: opened a second time, the program brings the window that is already there to the front and leaves. A socket that is a file
// of this person does it; nothing listens on the network.

func alone() bool {
	d := os.Getenv("XDG_RUNTIME_DIR")
	if d == "" {
		d = settingsFolder()
		os.MkdirAll(d, 0o755)
	}
	p := filepath.Join(d, "hdsatelit-mirror.socket")
	if c, err := net.DialTimeout("unix", p, time.Second); err == nil {
		c.Close()
		return false
	}
	os.Remove(p) // left by one that did not end well
	l, err := net.Listen("unix", p)
	if err != nil {
		return true
	}
	letGo = func() { l.Close() }
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			c.Close()
			onAnother()
		}
	}()
	return true
}

// lastWords: not even the window can be made.
func lastWords(err error) {
	fmt.Fprintf(os.Stderr, "%s: %v\n%s\n", appName, err, pageHome)
	os.Exit(1)
}
