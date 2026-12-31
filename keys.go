// Copyright (C) 2026 moneasoftware.com (Monea Eduard) & hdsatelit.com (HD Satelit)
// SPDX-License-Identifier: GPL-2.0-only

package main

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// THE KEYS. Those with a sign (letters, digits, space) go to the receiver as a text: with a text field open on its screen they are written
// there, and without one the receiver itself makes them into keys (digits, M = menu, I = info, E = guide, T = teletext, space = pause). What it
// answers "nimic" (nothing) to is ours: L is the list of channels, + and - are the sound of this program.
// The others go as the codes of its remote control, which are those of Linux.

const (
	keyBackspace, keyTab, keyEnter, keyEscape = 0x08, 0x09, 0x0d, 0x1b
	keyV, keyQ, keyW                          = 0x76, 0x71, 0x77
	keyF1, keyF4, keyF10, keyF11              = 0x4000003a, 0x4000003d, 0x40000043, 0x40000044
	keyRight, keyLeft, keyDown, keyUp         = 0x4000004f, 0x40000050, 0x40000051, 0x40000052
	keyPadEnter                               = 0x40000058

	modShift, modCtrl, modAlt, modGui, modAltGr = 0x0003, 0x00c0, 0x0300, 0x0c00, 0x4000

	remoteOK, remoteBack, remoteMenu, remoteInfo, remoteGuide, remoteList = 352, 174, 139, 358, 365, 364
	remoteUp, remoteDown, remoteLeft, remoteRight                         = 103, 108, 105, 106
	remoteChannelUp, remoteChannelDown                                    = 402, 403
	remoteRed, remoteGreen, remoteYellow, remoteBlue                      = 398, 399, 400, 401
)

var remote = map[uint32]int{
	keyUp: remoteUp, keyDown: remoteDown, keyLeft: remoteLeft, keyRight: remoteRight,
	keyEnter: remoteOK, keyPadEnter: remoteOK, keyEscape: remoteBack, 0x4000011a: remoteBack,
	0x4000004b: remoteChannelUp, 0x4000004e: remoteChannelDown, 0x40000104: remoteChannelUp, 0x40000105: remoteChannelDown,
	keyF1: remoteRed, keyF1 + 1: remoteGreen, keyF1 + 2: remoteYellow, keyF4: remoteBlue,
	0x40000065: remoteMenu, 0x40000076: remoteMenu,
	0x40000106: 207, 0x40000107: 119, 0x4000010f: 164, 0x4000010d: 128, 0x40000109: 208, 0x4000010a: 168, 0x40000108: 167, 0x4000010b: 407, 0x4000010c: 412,
}

// held down, only these are given again and again; OK or Menu held would answer also to the next window
var repeats = map[int]bool{
	remoteUp: true, remoteDown: true, remoteLeft: true, remoteRight: true, remoteChannelUp: true, remoteChannelDown: true,
}

const (
	repeatEvery  = 120 * time.Millisecond // a key held down: at most one request in so long, and one on the way
	pixelsWithin = 360 * time.Millisecond // and not before the screen has answered to the last one, unless it does not answer at all
	keyOld       = 330 * time.Millisecond // a key that has waited longer is not wanted any more
	wheelEvery   = 80 * time.Millisecond
	maxTyped     = 64
)

type pressed struct {
	code int
	text string
	at   time.Time
}

type gesture struct {
	kind          string
	x, y, x0, y0  float64
	place, begins bool
	clicks, steps int
}

// sender gives the keys and the mouse to the receiver, in order. It lives on the main thread; only the requests leave it.
type sender struct {
	post func(func())
	r    *Receiver

	inFlight  int
	direction int
	sentAt    time.Time
	waiting   []pressed
	last      time.Time
	given     time.Time    // the last thing given from here, key or gesture: what the screen does right after it is its answer
	writing   bool         // the last signs went into a text field of the receiver
	ownSign   func(string) // a sign that means nothing to the receiver now
	pixelsFor time.Time    // when the key was pressed whose change of the screen has not come yet
	took      []int        // ms from a key to its pixels

	gestures  []gesture
	busy      bool
	lastWheel time.Time
	nothing   func() // a click has found nothing under it
}

func isArrow(code int) bool {
	return code == remoteUp || code == remoteDown || code == remoteLeft || code == remoteRight
}

// key gives a key of the remote control; repeated = it is held down.
func (s *sender) key(code int, repeated bool) {
	now := time.Now()
	if repeated && !repeats[code] {
		return
	}
	if repeated && (now.Sub(s.last) < repeatEvery || s.inFlight > 0 || !s.pixelsFor.IsZero() && now.Sub(s.pixelsFor) < pixelsWithin) {
		return
	}
	s.last = now
	s.send(pressed{code: code, at: now})
}

func (s *sender) typed(t string) { s.send(pressed{text: t, at: time.Now()}) }

// send: a second press in the same direction need not wait for the answer to the first; anything else keeps its turn, so that OK or Back
// never overtake a move.
func (s *sender) send(p pressed) {
	if s.r == nil {
		return
	}
	arrow := p.text == "" && isArrow(p.code)
	if len(s.waiting) > 0 || s.inFlight > 0 && (!arrow || s.direction != p.code || s.inFlight >= 2) {
		n := len(s.waiting)
		if n > 0 && p.text != "" && s.waiting[n-1].text != "" && (s.writing || !own(p.text) && !own(s.waiting[n-1].text)) && len(s.waiting[n-1].text)+len(p.text) <= maxTyped {
			s.waiting[n-1].text += p.text
		} else if n < 8 || p.text != "" && n < maxTyped {
			s.waiting = append(s.waiting, p)
		}
		return
	}
	s.direction = p.code
	s.inFlight++
	s.sentAt, s.pixelsFor, s.given = time.Now(), p.at, time.Now()
	r := s.r
	path := fmt.Sprintf("/api/remotecontrol?command=%d", p.code)
	if p.text != "" {
		path = "/api/mouse?fel=text&text=" + url.QueryEscape(p.text)
	}
	go func() {
		a, err := fetch("POST", r.url(path), 5000, r, "", 65536)
		s.post(func() { s.sent(r, p, a, err) })
	}()
}

// own: a sign that is asked about by itself, because it may be ours.
func own(t string) bool { return len(t) == 1 && strings.Contains("lL+-=", t) }

func (s *sender) sent(r *Receiver, p pressed, a answer, err error) {
	if r != s.r {
		return
	}
	s.inFlight--
	if err != nil {
		note("key: %v", err)
		s.waiting = nil
		return
	}
	s.given = time.Now()
	if p.text != "" {
		var d struct{ Facut string }
		json.Unmarshal([]byte(a.text), &d)
		s.writing = d.Facut == "text"
		if d.Facut == "nimic" && own(p.text) {
			if strings.EqualFold(p.text, "l") {
				s.send(pressed{code: remoteList, at: time.Now()})
			} else if s.ownSign != nil {
				s.ownSign(p.text)
			}
		}
	} else {
		s.writing = false
	}
	for s.inFlight == 0 && len(s.waiting) > 0 {
		n, rest := s.waiting[0], s.waiting[1:]
		s.waiting = nil
		// a move that has waited too long is dropped, so that the list does not run on after the key was let go; the others are never dropped
		if n.text != "" || !isArrow(n.code) || time.Since(n.at) < keyOld {
			s.send(n)
		}
		s.waiting = append(s.waiting, rest...)
	}
}

// pixels: the screen of the receiver has changed.
func (s *sender) pixels() {
	if !s.pixelsFor.IsZero() {
		if len(s.took) < 1000 {
			s.took = append(s.took, int(time.Since(s.pixelsFor).Milliseconds()))
		}
		s.pixelsFor = time.Time{}
	}
}

func (s *sender) reset(r *Receiver) {
	*s = sender{post: s.post, r: r, nothing: s.nothing, ownSign: s.ownSign, took: s.took}
}

// ---------------------------------------------------------------- the mouse: one request at a time; what gathers meanwhile is put together

func (s *sender) mouse(g gesture) {
	if s.r == nil {
		return
	}
	if n := len(s.gestures); n > 0 {
		last := &s.gestures[n-1]
		if g.kind == "rotita" && last.kind == "rotita" {
			last.steps += g.steps
			last.x, last.y = g.x, g.y
			s.nextGesture()
			return
		}
		if g.kind == "drag" && last.kind == "drag" && !g.begins {
			g.begins = last.begins
			*last = g
			s.nextGesture()
			return
		}
	}
	if len(s.gestures) < 16 {
		s.gestures = append(s.gestures, g)
	}
	s.nextGesture()
}

func (s *sender) nextGesture() {
	if s.busy || len(s.gestures) == 0 {
		return
	}
	g := s.gestures[0]
	if g.kind == "rotita" {
		if d := wheelEvery - time.Since(s.lastWheel); d > 0 {
			s.busy = true
			time.AfterFunc(d, func() { s.post(func() { s.busy = false; s.nextGesture() }) })
			return
		}
		s.lastWheel = time.Now()
		g.steps = max(-12, min(12, g.steps))
	}
	s.gestures = s.gestures[1:]
	if g.kind == "rotita" && g.steps == 0 {
		s.nextGesture()
		return
	}
	q := url.Values{"fel": {g.kind}}
	if g.place {
		q.Set("xp", fmt.Sprintf("%.2f", g.x))
		q.Set("yp", fmt.Sprintf("%.2f", g.y))
	}
	if g.clicks > 0 {
		q.Set("clicuri", fmt.Sprint(g.clicks))
	}
	if g.steps != 0 {
		q.Set("pasi", fmt.Sprint(g.steps))
	}
	if g.kind == "drag" {
		q.Set("x0p", fmt.Sprintf("%.2f", g.x0))
		q.Set("y0p", fmt.Sprintf("%.2f", g.y0))
		if g.begins {
			q.Set("nou", "1")
		}
	}
	s.busy, s.writing = true, false
	r, began := s.r, time.Now()
	s.given = began
	if g.kind != "drag" {
		s.pixelsFor = began
	}
	go func() {
		a, err := fetch("POST", r.url("/api/mouse?"+q.Encode()), 5000, r, "", 65536)
		s.post(func() {
			if r != s.r {
				return
			}
			s.busy, s.given = false, time.Now()
			var d struct{ Facut string }
			if err != nil {
				note("mouse: %v", err)
				s.gestures = nil
			} else if json.Unmarshal([]byte(a.text), &d) == nil && g.kind == "clic" && (d.Facut == "" || d.Facut == "nimic") && s.nothing != nil {
				s.nothing()
			}
			s.nextGesture()
		})
	}()
}
