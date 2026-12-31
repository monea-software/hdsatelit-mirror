// Copyright (C) 2026 moneasoftware.com (Monea Eduard) & hdsatelit.com (HD Satelit)
// SPDX-License-Identifier: GPL-2.0-only

package main

import (
	"compress/flate"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync/atomic"
	"time"
)

const layerSilent = 14 * time.Second // the receiver sends something at least every 5 s

var errPassword = errors.New("the receiver asks for a password")

// follow keeps the connection with the layer of the receiver open until ctx ends; `tied` says when it works and when it does not any more.
// wake = the receiver is taken out of standby, once: a screen that somebody has just opened. One tied again does not: whoever put it there meant it.
func follow(ctx context.Context, r *Receiver, wake bool, ev layerEvents, tied func(error)) {
	fresh := ""
	if wake {
		fresh = "?nou=1"
	}
	for failures := 0; ctx.Err() == nil; {
		worked := false
		inner := ev
		inner.alive = func() {
			if !worked {
				worked, fresh, failures = true, "", 0
				tied(nil)
			}
		}
		err := followOnce(ctx, r, fresh, inner)
		if ctx.Err() != nil {
			return
		}
		tied(err)
		if errors.Is(err, errOtherForm) || errors.Is(err, errPassword) {
			return
		}
		wait := min(5*time.Second, 500*time.Millisecond<<min(failures, 4))
		failures++
		select {
		case <-ctx.Done():
		case <-time.After(wait):
		}
	}
}

func followOnce(ctx context.Context, r *Receiver, fresh string, ev layerEvents) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	q, err := http.NewRequestWithContext(ctx, "GET", r.url("/api/ecran-strat"+fresh), nil)
	if err != nil {
		return err
	}
	q.Header.Set("User-Agent", userAgent())
	q.Header.Set("Accept-Encoding", "gzip")
	r.identify(q)
	guard := time.AfterFunc(layerSilent, cancel)
	defer guard.Stop()
	a, err := house.Do(q)
	if err != nil {
		return err
	}
	defer a.Body.Close()
	if a.StatusCode == 401 || a.StatusCode == 403 {
		return errPassword
	}
	if a.StatusCode != 200 {
		return fmt.Errorf("the screen of the receiver: HTTP %d", a.StatusCode)
	}
	body := &watched{from: a.Body, seen: func() { guard.Reset(layerSilent) }}
	var from io.Reader = body
	if a.Header.Get("Content-Encoding") == "gzip" {
		// not gzip.Reader: it would wait to see the end of a header that is always these ten bytes
		var head [10]byte
		if _, err := io.ReadFull(body, head[:]); err != nil {
			return err
		}
		if head[0] != 0x1f || head[1] != 0x8b || head[3] != 0 {
			return errors.New("the screen of the receiver: not gzip")
		}
		from = flate.NewReader(body)
	}
	return readLayer(from, ev)
}

type watched struct {
	from io.Reader
	seen func()
	n    atomic.Int64
}

func (w *watched) Read(b []byte) (int, error) {
	n, err := w.from.Read(b)
	if n > 0 {
		w.n.Add(int64(n))
		w.seen()
	}
	return n, err
}
