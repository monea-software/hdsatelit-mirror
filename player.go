// Copyright (C) 2026 moneasoftware.com (Monea Eduard) & hdsatelit.com (HD Satelit)
// SPDX-License-Identifier: GPL-2.0-only

package main

import (
	"fmt"
	"math"
	"net/url"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"time"
)

// THE PLAYER of the picture that lies under the menus of the receiver. It is asked for a channel and keeps asking the receiver by itself
// until the channel plays. Everything here runs on the main thread, but for the loop of the events.

type playState int

const (
	playNothing playState = iota // nothing yet
	playOn                       // it plays
	playNotYet                   // it does not come; asked for again by itself
	playCannot                   // what the receiver shows now cannot be shown here
)

type player struct {
	h    uintptr
	post func(func())    // runs something on the main thread
	tell func(playState) // what has become of the channel
	say  func(string)    // why it does not come, as the receiver says it; "" = nothing any more

	r        *Receiver
	channel  string
	address  string
	try      int // grows with everything asked for: what comes for an older one is not wanted
	failures int
	shown    bool     // the channel asked for last has come
	mute     bool     // it has a signal and sends nothing: scrambled, or off the air; the receiver writes on its own screen why
	waits    bool     // a line about the channel is on the screen
	silent   []string // the sounds of this channel that were announced and did not come
	refused  atomic.Bool
	loading  bool // it was asked for, and mpv has not begun with it yet
	loaded   bool // what comes from now on is its own: its first picture is shown at once, though it stands still until a little is in hand
	asked    time.Time
	first    time.Duration // from asking to the first picture, for the tests
	quit     chan struct{}
	faster   bool // it is catching up with the receiver
	far      int  // for how many looks one after another it has been too far behind
	stops    int  // counts the times the stream has stopped or has come again
}

func newPlayer(post func(func()), options map[string]string) (*player, error) {
	h := mpv.Create()
	if h == 0 {
		return nil, fmt.Errorf("the player does not start")
	}
	own := map[string]string{
		"config": "no", "load-scripts": "no", "osc": "no", "ytdl": "no", "input-default-bindings": "no", "input-vo-keyboard": "no", "terminal": "no",
		"vo": "libmpv", "idle": "yes", "keep-open": "no", "osd-level": "0", "sub-auto": "no", "audio-file-auto": "no", "audio-display": "no",
		// the subtitles are the ones of the receiver, in its layer
		"sid": "no", "sub-visibility": "no",
		// on the graphics card; in the program only what the card does not have
		"hwdec": "auto", "hwdec-codecs": "all", "vd-lavc-software-fallback": "3",
		// channels are mostly 1080i
		"deinterlace":       "auto",
		"audio-client-name": appName, "alang": language, "volume-max": "100", "audio-channels": "auto-safe",
		// live: no more behind the receiver than a short reserve, so that a channel comes at once and is not stopped by any later packet
		"cache": "yes", "cache-pause-initial": "yes", "cache-pause-wait": "0.4", "demuxer-max-bytes": "64MiB", "demuxer-max-back-bytes": "0",
		"demuxer-readahead-secs": "20", "network-timeout": "12", "force-seekable": "no", "stream-lavf-o": "reconnect=0",
		"user-agent": userAgent(),
		// what the graphics card has compiled once is kept, so that the first picture comes sooner the next time
		"gpu-shader-cache": "yes", "gpu-shader-cache-dir": filepath.Join(settingsFolder(), "shaders"),
	}
	// only what fits the way the picture is drawn: each of the others costs a moment at the start
	switch runtime.GOOS {
	case "windows":
		own["gpu-hwdec-interop"] = "d3d11va"
	case "darwin":
		own["gpu-hwdec-interop"] = "videotoolbox"
	}
	for n, v := range options {
		own[n] = v
	}
	for n, v := range own {
		if err := mpvError(n, mpv.SetOptionString(h, n, v)); err != nil {
			note("option %v", err)
		}
	}
	if err := mpvError("the player", mpv.Initialize(h)); err != nil {
		return nil, err
	}
	p := &player{h: h, post: post, quit: make(chan struct{})}
	mpv.RequestLogMessages(h, map[bool]string{true: "v", false: "warn"}[verbose])
	// as a flag: told only when it changes. Without a kind it is told again with everything that comes in, and a stop would never be counted to its end
	mpv.ObserveProperty(h, 1, "paused-for-cache", 3)
	go p.events()
	return p, nil
}

// an address on the internet may have a user and a password in it: of these only the server goes into the journal; the ones of the receiver
// (port 8001) stay whole
var withoutPaths = regexp.MustCompile(`(https?://(?:[^/\s@]*@)?[^/\s:]+(?::(?:[0-79]\d*|8(?:[1-9]\d*|0(?:[1-9]\d*|0(?:[02-9]\d*|1\d+)?)?)?))?)/\S+`)

func (p *player) events() {
	runtime.LockOSThread()
	for {
		e := mpvWait(p.h)
		switch e.id {
		case mpvShutdown:
			close(p.quit)
			return
		case mpvLog:
			note("[mpv %s] %s", e.name, withoutPaths.ReplaceAllString(e.text, "$1/..."))
			if strings.Contains(e.text, "HTTP error 503") {
				p.refused.Store(true)
			}
		case mpvStartFile:
			p.post(func() { p.loading, p.loaded = false, false })
		case mpvFileLoaded:
			p.post(func() {
				if p.loaded = !p.loading; p.loaded {
					p.silent = nil
					p.after(soundWithin, p.anotherSound)
				}
			})
		case mpvPlaybackRestart:
			p.post(p.came)
		case mpvEndFile:
			// stopped by us, or replaced by the next one: nothing to say
			if e.reason == mpvEndEOF || e.reason == mpvEndError {
				p.post(func() {
					if !p.loading && p.channel != "" {
						p.retry()
					}
				})
			}
		case mpvPropertyChange:
			// the stream has stopped, though its connection is open: the receiver may have lost its signal, or the times of the station have jumped
			// back while the player waited, and it does not count what comes now as a reserve. Short stops one after another are only
			// a slow network or a slow computer: each is counted from its own beginning
			p.post(func() {
				p.stops++
				if !p.shown || mpvGet(p.h, "paused-for-cache") != "yes" {
					return
				}
				n := p.stops
				p.after(5*time.Second, func() {
					if p.stops == n {
						p.retry()
					}
				})
			})
		}
	}
}

// after runs something later, if the same channel is still asked for in the same try.
func (p *player) after(d time.Duration, f func()) {
	mine := p.try
	time.AfterFunc(d, func() {
		p.post(func() {
			if p.try == mine && p.channel != "" {
				f()
			}
		})
	})
}

// play shows a channel; r is the receiver it is on.
func (p *player) play(r *Receiver, ref string) {
	if p == nil {
		return // it is still being loaded; it asks for the channel itself when it is there
	}
	if ref == p.channel && r == p.r {
		return
	}
	p.r = r
	p.failures, p.mute = 0, false
	p.quiet()
	p.channel = ref
	p.start()
}

func (p *player) stop() {
	if p == nil {
		return
	}
	p.try++
	p.channel, p.shown, p.loaded = "", false, false
	p.quiet()
	mpvCommand(p.h, "stop")
}

func (p *player) quiet() {
	if p.waits {
		p.waits = false
		p.say("")
	}
}

func (p *player) start() {
	p.try++
	p.shown, p.loaded = false, false
	p.refused.Store(false)
	address, headers, own, ok := p.r.source(p.channel)
	if !ok {
		mpvCommand(p.h, "stop")
		p.tell(playCannot)
		return
	}
	if !p.mute {
		p.tell(playNothing)
	}
	set := map[string]string{"user-agent": userAgent(), "referrer": "", "http-header-fields": "", "demuxer-lavf-format": "", "demuxer-lavf-probesize": "0", "demuxer-lavf-analyzeduration": "0"}
	if own {
		var more []string
		for n, v := range headers {
			switch strings.ToLower(n) {
			case "user-agent":
				set["user-agent"] = v
			case "referer", "referrer":
				set["referrer"] = v
			default:
				more = append(more, strings.NewReplacer("\\", "\\\\", ",", "\\,").Replace(n+": "+v))
			}
		}
		set["http-header-fields"] = strings.Join(more, ",")
	} else {
		if a := p.r.authorization(); a != "" {
			set["http-header-fields"] = "Authorization: " + a
		}
		// it is known what comes: no time is lost with finding it out
		set["demuxer-lavf-format"] = "mpegts"
		set["demuxer-lavf-probesize"] = "1000000"
		set["demuxer-lavf-analyzeduration"] = "0.5"
	}
	for n, v := range set {
		mpv.SetPropertyString(p.h, n, v)
	}
	mpv.SetPropertyString(p.h, "aid", "auto")
	mpv.SetPropertyString(p.h, "speed", "1")
	p.faster, p.far = false, 0
	p.address, p.asked, p.loading = address, time.Now(), true
	if err := mpvCommand(p.h, "loadfile", address, "replace"); err != nil {
		note("%v", err)
	}
	wait := 5 * time.Second
	if own {
		wait = 10 * time.Second
	}
	if p.failures > 0 {
		wait += 3 * time.Second // a tuner that is only arriving gets more time the second time
	}
	p.after(wait, func() {
		if !p.shown {
			p.retry()
		}
	})
}

// came: the first picture of the channel, or the sound of a radio channel.
func (p *player) came() {
	if p.channel == "" || p.loading {
		return
	}
	if !p.shown {
		p.first = time.Since(p.asked)
		note("picture after %d ms: %s %s, %s", p.first.Milliseconds(), mpvGet(p.h, "video-format"), mpvGet(p.h, "hwdec-current"), mpvGet(p.h, "audio-codec-name"))
	}
	p.failures, p.mute, p.shown = 0, false, true
	p.quiet()
	p.tell(playOn)
}

const soundWithin = 900 * time.Millisecond

// anotherSound: right after a change of frequency a receiver may announce a sound that it never sends, and the picture would wait for it for
// ever. The next sound of the channel is taken, and with none left, the picture goes on without.
func (p *player) anotherSound() {
	if p.shown || mpvGet(p.h, "audio-params/samplerate") != "" || mpvGet(p.h, "current-tracks/audio/id") == "" {
		return
	}
	now := mpvGet(p.h, "current-tracks/audio/id")
	p.silent = append(p.silent, now)
	next := "no"
	n, _ := mpvNumber(p.h, "track-list/count")
	for i := range int(n) {
		t := fmt.Sprintf("track-list/%d/", i)
		if id := mpvGet(p.h, t+"id"); mpvGet(p.h, t+"type") == "audio" && !slices.Contains(p.silent, id) {
			next = id
			break
		}
	}
	note("the sound %s does not come: %s instead", now, next)
	mpv.SetPropertyString(p.h, "aid", next)
	if next != "no" {
		p.after(soundWithin, p.anotherSound)
	}
}

// retry asks for the channel again, at first at once; from the second time on, the receiver says what is wrong and it is written.
func (p *player) retry() {
	p.try++
	p.shown, p.loaded = false, false
	refused := p.refused.Load()
	mpvCommand(p.h, "stop")
	if !p.mute {
		if u, err := url.Parse(addressIn(p.channel)); err == nil && (p.failures >= 3 && u.Host != "" || p.failures >= 1 && inside(u.Hostname())) {
			p.tell(playCannot) // an address that does not play here: on the internet, or one that only programs on the receiver itself can reach
		} else {
			p.tell(playNotYet)
		}
	}
	wait := 4 * time.Second
	if p.failures < 2 {
		wait = 250 * time.Millisecond
	} else if p.failures < 5 {
		wait = 1500 * time.Millisecond
	}
	p.after(wait, p.start)
	p.failures++
	if p.failures < 2 {
		return
	}
	r, of := p.r, p.channel
	go func() {
		s := r.state(of)
		p.post(func() {
			if of != p.channel || p.failures == 0 {
				return
			}
			note("the channel does not come: refused %v, same frequency %v, signal %d", refused, s.same, s.signal)
			if !refused && s.same && s.signal > 0 && !p.mute && addressIn(of) == "" {
				p.mute = true
				p.tell(playOn)
			}
			t := ""
			if addressIn(of) != "" {
				// not from the dish or the cable of the receiver: nothing it says about its signal or its places explains this
			} else if s.same && s.signal == 0 {
				t = "signal_lost"
			} else if refused && s.same {
				t = "receiver_full"
			}
			if t != "" {
				p.waits = true
				p.say(tr(t))
			}
		})
	}()
}

const (
	tooFar, nearAgain = 1500 * time.Millisecond, 700 * time.Millisecond
	catchUp           = "1.02"
)

// keepUp: a computer that was busy for a moment, or whose clock is a little slower than the one of the station, falls behind and would stay
// so. When the picture has been too far behind the receiver for a while, it is played 2 % faster until it is near again; nobody hears it, and
// nothing is jumped over. Called about once a second.
func (p *player) keepUp() {
	if p == nil || !p.shown || addressIn(p.channel) != "" {
		return
	}
	d := p.behind()
	switch {
	case p.faster && d < nearAgain:
		p.faster, p.far = false, 0
		mpv.SetPropertyString(p.h, "speed", "1")
	case !p.faster && d > tooFar:
		if p.far++; p.far >= 5 {
			p.faster = true
			mpv.SetPropertyString(p.h, "speed", catchUp)
		}
	case !p.faster:
		p.far = 0
	}
}

// behind is how much the picture is behind the receiver: a subtitle waits as long.
func (p *player) behind() time.Duration {
	if p == nil || !p.shown {
		return 0
	}
	s, ok := mpvNumber(p.h, "demuxer-cache-duration")
	if !ok || math.IsNaN(s) {
		return 0
	}
	return time.Duration(min(max(s, 0), 4) * float64(time.Second))
}

func (p *player) volume(v int) {
	if p != nil {
		mpv.SetPropertyString(p.h, "volume", fmt.Sprint(v))
	}
}

func (p *player) close() {
	if p == nil {
		return
	}
	p.try++
	p.channel = ""
	mpvCommand(p.h, "quit")
	select {
	case <-p.quit:
	case <-time.After(3 * time.Second):
	}
}
