// Copyright (C) 2026 moneasoftware.com (Monea Eduard) & hdsatelit.com (HD Satelit)
// SPDX-License-Identifier: GPL-2.0-only

package main

import (
	"context"
	"io"
	"net"
	"net/http"
	"runtime"
	"strings"
	"time"
)

// version is written by the build.
var version = "0.8.3"

func userAgent() string {
	return "HDSatelitMirror/" + version + " (" + map[string]string{"windows": "Windows", "darwin": "macOS", "linux": "Linux"}[runtime.GOOS] + ")"
}

// The receivers are in the house: never through a proxy of the computer.
var house = &http.Client{
	Transport: &http.Transport{
		DialContext:         (&net.Dialer{Timeout: 4 * time.Second, KeepAlive: 15 * time.Second}).DialContext,
		MaxIdleConnsPerHost: 4,
		IdleConnTimeout:     10 * time.Second, // the receiver closes them after 20: a key must not meet a connection that is just being closed
		DisableCompression:  true,
	},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

type answer struct {
	code int
	text string
}

// fetch makes a small request, answered whole.
func fetch(method, url string, ms int, r *Receiver, body string, most int64) (answer, error) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(ms)*time.Millisecond)
	defer cancel()
	q, err := http.NewRequestWithContext(ctx, method, url, strings.NewReader(body))
	if err != nil {
		return answer{}, err
	}
	q.Header.Set("User-Agent", userAgent())
	if body != "" {
		q.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if r != nil {
		r.identify(q)
	}
	a, err := house.Do(q)
	if err != nil {
		return answer{}, err
	}
	defer a.Body.Close()
	b, err := io.ReadAll(io.LimitReader(a.Body, most))
	if err != nil {
		return answer{}, err
	}
	if r != nil {
		r.keepCookies(a)
	}
	return answer{a.StatusCode, string(b)}, nil
}
