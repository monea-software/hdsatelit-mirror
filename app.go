// Copyright (C) 2026 moneasoftware.com (Monea Eduard) & hdsatelit.com (HD Satelit)
// SPDX-License-Identifier: GPL-2.0-only

package main

import (
	"bytes"
	"context"
	_ "embed"
	"errors"
	"image"
	"image/draw"
	"image/png"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"
)

// THE WHOLE PROGRAM: opened, it shows the screen of the HD Satelit receiver of the house, with its menus, and the keyboard and the mouse do
// what its remote control does. The receiver is found once and remembered; a choice appears only when there is more than one.

//go:embed art/logo.png
var logoFile []byte

//go:embed art/icon.png
var iconFile []byte

const (
	rememberedFor = 10 * time.Second // a receiver that is only starting now is waited for
	askAgain      = 3 * time.Second
	searchFirst   = 25 * time.Second
	searchLast    = 10 * time.Minute
	barFor        = 6 * time.Second
	afterKey      = 3.0                     // seconds; a change of the screen so soon after a key is its answer: shown at once
	afterOurs     = 1500 * time.Millisecond // the same for what was given from here: HD Satelit 0.8.2 counts only the keys, not the gestures of the mouse
)

type app struct {
	window, renderer uintptr
	width, height    int32
	unit             float32 // pixels in one part of a screen 540 high
	dirty, quit      bool
	hidden, full     bool
	awake            bool // the screen of this computer is kept on
	held             bool // the last key is being held down
	kept             *settings
	text             *typist
	logo             uintptr
	logoW, logoH     float32

	mu     sync.Mutex
	posted []func()

	turn     atomic.Int32 // what was asked for before the last step is not wanted any more
	r        *Receiver
	sheet    *sheet
	logoText string // not empty: the screen with the logo
	newer    string
	newsPage string

	// the screen of the receiver
	on             bool
	byItself       bool // the screen opens again without anybody asking for it
	stopLink       context.CancelFunc
	layer          uintptr
	layerW, layerH int32
	empty          bool // nothing is drawn over the picture, but for its lower quarter
	shape          []byte
	window4        [4]float64 // where the picture is, in percentages
	delayed        []delayedChange
	service        string
	asleep         int // 1 = in standby, 0 = not, -1 = not said yet
	tied           bool
	untiedAt       time.Time

	keys   *sender
	player *player
	pic    *picture
	state  playState

	line, hint, own    string // about the channel; the first words; about the program or the volume
	hintUntil          time.Time
	ownUntil           time.Time
	stateLine          string
	stateLineAt        time.Time
	bar                []*choice
	barUntil           time.Time
	barKeys            bool
	barAt              int
	mouseX, mouseY     float32
	pressAt            [2]float32
	pressing, dragging bool
	cursorUntil        time.Time
	cursorOff          bool
	looked             time.Time
	wheel              float32

	pending             atomic.Bool // mpv has a frame
	swapped             bool
	again               bool
	failed              error // the program cannot go on
	shot                string
	frames, shownFrames int
}

type delayedChange struct {
	at time.Time
	c  change
}

// later runs something on the main thread; from any goroutine.
func (a *app) later(f func()) {
	a.mu.Lock()
	first := len(a.posted) == 0
	a.posted = append(a.posted, f)
	a.mu.Unlock()
	if first {
		wake()
	}
}

func (a *app) runPosted() {
	a.mu.Lock()
	l := a.posted
	a.posted = nil
	a.mu.Unlock()
	for _, f := range l {
		f()
	}
}

func (a *app) in(d time.Duration, f func()) { time.AfterFunc(d, func() { a.later(f) }) }

func (a *app) open() {
	a.window4 = [4]float64{0, 0, 100, 100}
	a.asleep = -1
	a.empty = true
	a.text = newTypist(a.renderer)
	a.logo, a.logoW, a.logoH = a.imageOf(logoFile)
	a.keys = &sender{post: a.later}
	a.keys.nothing = func() { a.showBar(false) }
	a.keys.ownSign = a.ownSign
	go func() {
		n, page := news()
		a.later(func() { a.newer, a.newsPage = n, page })
	}()
}

func (a *app) imageOf(file []byte) (tex uintptr, w, h float32) {
	i, err := png.Decode(bytes.NewReader(file))
	if err != nil {
		return 0, 0, 0
	}
	p := image.NewNRGBA(i.Bounds())
	draw.Draw(p, p.Bounds(), i, i.Bounds().Min, draw.Src)
	return a.textureOf(p.Pix, p.Rect.Dx(), p.Rect.Dy()), float32(p.Rect.Dx()), float32(p.Rect.Dy())
}

// withSurface gives a picture to `use` as SDL wants it for the icon of a window. SDL only looks at the pixels where they lie, so they are kept until
// it has finished.
func withSurface(file []byte, use func(surface uintptr)) {
	i, err := png.Decode(bytes.NewReader(file))
	if err != nil {
		return
	}
	p := image.NewNRGBA(i.Bounds())
	draw.Draw(p, p.Bounds(), i, i.Bounds().Min, draw.Src)
	if s := sdl.CreateSurfaceFrom(int32(p.Rect.Dx()), int32(p.Rect.Dy()), pixelsRGBA8, unsafe.Pointer(&p.Pix[0]), int32(p.Stride)); s != 0 {
		use(s)
		sdl.DestroySurface(s)
	}
	runtime.KeepAlive(p.Pix)
}

// ---------------------------------------------------------------- which receiver

func (a *app) showLogo(t string) {
	a.close()
	a.sheet = nil
	a.logoText = t
	a.dirty = true
}

func (a *app) show(s *sheet) *sheet {
	a.close()
	a.sheet, a.logoText = s, ""
	a.dirty = true
	return s
}

// begin: the receiver of last time; the only one of the house; or a choice.
func (a *app) begin() {
	mine := a.turn.Add(1)
	last := a.kept.Receiver
	if last == nil {
		a.showLogo(tr("searching"))
	} else {
		a.showLogo(last.title())
	}
	go func() {
		until := time.Now().Add(rememberedFor)
		var one *Receiver
		var all []*Receiver
		if last != nil {
			one, _ = askAgainFor(last, 2500)
		}
		if one == nil {
			if last != nil {
				a.later(func() {
					if a.turn.Load() == mine {
						a.logoText = tr("no_answer", last.title())
						a.dirty = true
					}
				})
			}
			all = theHouse(last != nil, nil)
			if last != nil {
				one = sameOne(all, last) // the same one at another address
				for one == nil && a.turn.Load() == mine && time.Now().Before(until) {
					one, _ = askAgainFor(last, 1500)
				}
			}
		}
		a.later(func() {
			if a.turn.Load() != mine {
				return
			}
			if one != nil && one.ours() {
				a.openReceiver(one)
				return
			}
			var ours []*Receiver
			for _, x := range all {
				if x.ours() {
					ours = append(ours, x)
				}
			}
			switch {
			case len(ours) == 0:
				a.nothingFound(len(all) > 0 || one != nil)
			case len(ours) == 1 && last == nil:
				a.openReceiver(ours[0])
			default:
				t := tr("which")
				if last != nil {
					t = tr("no_answer_which", last.title())
				}
				s := a.choose(t, func() { a.quit = true })
				for _, x := range ours {
					a.addReceiver(s, x)
				}
			}
		})
	}()
}

// askAgainFor asks at the address where a receiver was the last time. The router may have given that address to another one meanwhile: it is not
// opened in the place of the one that was chosen, and gets none of its keys; `other` says that somebody else answers there.
func askAgainFor(last *Receiver, ms int) (x *Receiver, other bool) {
	x = ask(last.Address, last.User, last.Password, ms)
	if x != nil && x.Mac != "" && last.Mac != "" && x.Mac != last.Mac {
		return nil, true
	}
	return x, false
}

// sameOne finds a receiver again among the ones of the house.
func sameOne(all []*Receiver, last *Receiver) *Receiver {
	in := func(x *Receiver) *Receiver {
		if last.Password != "" {
			if y := ask(x.Address, last.User, last.Password, 4000); y != nil {
				return y
			}
		}
		return x
	}
	var ours []*Receiver
	for _, x := range all {
		if last.Mac != "" && x.Mac == last.Mac {
			return in(x)
		}
		if x.ours() {
			ours = append(ours, x)
		}
	}
	// some receivers have another MAC after every start: the only one of the house, at the same address and of the same model, is still it
	if len(ours) == 1 && ours[0].Address == last.Address {
		if x := in(ours[0]); x.Name != "" && x.Name == last.Name {
			return x
		}
	}
	return nil
}

// choose is a window with receivers, and the other ways to one always at the bottom.
func (a *app) choose(title string, back func()) *sheet {
	s := a.show(&sheet{title: title, back: back})
	return s.button(tr("search_again"), a.look).button(tr("type_address"), a.typeAddress)
}

func (a *app) addReceiver(s *sheet, r *Receiver) {
	big, small, right := r.Name, r.Image, r.Address
	if big == "" {
		big, right = r.Address, ""
	}
	if r.locked {
		small = tr("locked")
	}
	s.row(big, small, right, func() { a.turn.Add(1); a.openReceiver(r) })
	a.dirty = true
}

// look shows all the receivers with our image, as they are found.
func (a *app) look() {
	mine := a.turn.Add(1)
	s := a.choose(tr("searching"), a.before)
	go func() {
		all := theHouse(true, func(r *Receiver) {
			if r.ours() {
				a.later(func() {
					if a.turn.Load() == mine {
						a.addReceiver(s, r)
					}
				})
			}
		})
		a.later(func() {
			if a.turn.Load() != mine {
				return
			}
			a.dirty = true
			switch {
			case len(s.rows) > 0:
				s.title = tr("which")
			case len(all) == 0:
				s.title, s.text = appName, tr("none_found")
			default:
				a.nothingFound(true)
			}
		})
	}()
}

// before is one step back from the list: the receiver of before, or out.
func (a *app) before() {
	a.turn.Add(1)
	if a.r != nil {
		a.openReceiver(a.r)
	} else {
		a.quit = true
	}
}

func (a *app) nothingFound(others bool) {
	t := tr("none_found")
	if others {
		t = tr("other_image")
	}
	s := a.show(&sheet{title: appName, text: t, back: func() { a.quit = true }})
	if others {
		s.button(tr("our_images"), func() { sdl.OpenURL(pageImage) })
	}
	s.button(tr("search_again"), a.look).button(tr("type_address"), a.typeAddress).button(tr("leave"), func() { a.quit = true })
}

func (a *app) typeAddress() {
	a.turn.Add(1)
	no := a.look
	v := ""
	if a.r != nil {
		no, v = a.before, a.r.Address
	}
	s := a.show(&sheet{title: tr("type_address"), back: no})
	f := s.input(tr("address_hint"), v)
	s.button(tr("ok"), func() {
		t := strings.TrimSpace(f.value)
		t = strings.TrimPrefix(strings.TrimPrefix(t, "http://"), "https://")
		t, _, _ = strings.Cut(t, "/")
		if t == "" {
			no()
			return
		}
		a.ask(t, "", "")
	}).button(tr("back"), no)
}

func (a *app) login(r *Receiver) {
	u := r.User
	if u == "" {
		u = "root"
	}
	s := a.show(&sheet{title: tr("asks_password", r.Address), back: a.look})
	f, g := s.input(tr("user"), u), s.input(tr("password"), r.Password)
	s.button(tr("ok"), func() { a.ask(r.Address, f.value, g.value) }).button(tr("back"), a.look)
}

func (a *app) ask(address, user, password string) {
	mine := a.turn.Add(1)
	a.showLogo(address)
	go func() {
		r := ask(address, user, password, 6000)
		a.later(func() {
			if a.turn.Load() != mine {
				return
			}
			if r != nil && r.ours() {
				a.openReceiver(r)
				return
			}
			if r != nil {
				a.nothingFound(true)
				return
			}
			s := a.show(&sheet{title: appName, text: tr("nobody_there", address), back: a.begin})
			s.button(tr("type_address"), a.typeAddress).button(tr("search_again"), a.look).button(tr("leave"), func() { a.quit = true })
		})
	}()
}

// ---------------------------------------------------------------- its screen

func (a *app) openReceiver(r *Receiver) {
	if r.locked {
		a.login(r)
		return
	}
	a.r = r
	a.kept.Receiver = r
	a.kept.save()
	if r.hasScreen {
		a.openScreen()
	} else {
		a.withoutScreen()
	}
}

// withoutScreen: HD Satelit without the part that sends its screen: it is to be updated; as soon as it has it, it opens by itself.
func (a *app) withoutScreen() {
	a.turn.Add(1)
	s := a.show(&sheet{title: a.r.title(), text: tr("update_first"), back: func() { a.quit = true }})
	s.button(tr("try_again"), a.begin).button(tr("another_receiver"), a.look).button(tr("leave"), func() { a.quit = true })
	a.until(func(r *Receiver) bool { return r.hasScreen })
}

// lost: the receiver does not answer any more (it restarts, or it is switched off). It is asked again and again, and its screen comes back by
// itself, also when it has come back at another address.
func (a *app) lost() {
	a.turn.Add(1)
	s := a.show(&sheet{title: a.r.title(), text: tr("lost"), back: func() { a.quit = true }})
	s.button(tr("another_receiver"), a.look).button(tr("leave"), func() { a.quit = true })
	a.until(func(*Receiver) bool { return true })
}

// until asks the receiver again and again, and opens its screen when `good` says so. The whole network is searched for it more and more rarely:
// after half a minute, or as soon as somebody else answers at its address, then after twice as long each time, up to ten minutes.
func (a *app) until(good func(*Receiver) bool) {
	mine, r := a.turn.Load(), a.r
	search, pause, met := time.Now().Add(searchFirst), searchFirst, false
	go func() {
		for {
			time.Sleep(askAgain)
			if a.turn.Load() != mine {
				return
			}
			x, other := askAgainFor(r, 2500)
			if x == nil && r.Mac != "" && (time.Now().After(search) || other && !met) {
				met = met || other
				x = sameOne(theHouse(true, nil), r)
				pause = min(2*pause, searchLast)
				search = time.Now().Add(pause)
			}
			if x == nil || !good(x) {
				continue
			}
			a.later(func() {
				if a.turn.Load() == mine {
					a.byItself = true
					a.openReceiver(x)
				}
			})
			return
		}
	}()
}

func (a *app) openScreen() {
	a.turn.Add(1)
	a.close()
	a.sheet, a.logoText = nil, ""
	a.on, a.tied, a.asleep = true, false, -1
	a.untiedAt = time.Now()
	a.service = ""
	a.keys.reset(a.r)
	a.dirty = true
	ctx, cancel := context.WithCancel(context.Background())
	a.stopLink = cancel
	mine := a.turn.Load()
	mainly := func(f func()) {
		a.later(func() {
			if a.turn.Load() == mine && a.on {
				f()
			}
		})
	}
	wake := !a.byItself // somebody has opened it now; when it comes back by itself, whoever put the receiver in standby meant it
	a.byItself = false
	go follow(ctx, a.r, wake, layerEvents{
		change:  func(c change) { mainly(func() { a.changed(c) }) },
		service: func(ref string) { mainly(func() { a.serviceIs(ref) }) },
		standby: func(is bool) { mainly(func() { a.standbyIs(is) }) },
		none:    func() { mainly(func() { a.tell(tr("no_layer"), 8*time.Second) }) },
	}, func(err error) { mainly(func() { a.link(err) }) })
	a.firstWords()
}

// close leaves the screen of the receiver, if it is on.
func (a *app) close() {
	if a.stopLink != nil {
		a.stopLink()
		a.stopLink = nil
	}
	a.on = false
	a.player.stop()
	a.keys.reset(nil)
	a.delayed = nil
	a.barUntil = time.Time{}
	a.line, a.own, a.hint, a.stateLine = "", "", "", ""
	a.window4 = [4]float64{0, 0, 100, 100}
	if a.layer != 0 {
		sdl.DestroyTexture(a.layer)
		a.layer = 0
	}
	a.empty = true
	a.black()
}

// black: no picture, until the next one comes.
func (a *app) black() {
	if a.pic != nil {
		a.pic.drawn = false
	}
	a.dirty = true
}

func (a *app) link(err error) {
	if err == nil {
		a.tied = true
		return
	}
	note("the screen of the receiver: %v", err)
	switch {
	case errors.Is(err, errPassword):
		a.r.locked = true
		a.login(a.r)
		return
	case errors.Is(err, errOtherForm):
		// the receiver has been updated and sends its screen in a way this program does not know yet
		a.turn.Add(1)
		s := a.show(&sheet{title: a.r.title(), text: tr("update_this"), back: func() { a.quit = true }})
		s.button(tr("open_page"), func() { sdl.OpenURL(pageHome) }).button(tr("another_receiver"), a.look).button(tr("leave"), func() { a.quit = true })
		return
	}
	if a.tied || a.untiedAt.IsZero() {
		a.untiedAt = time.Now()
	}
	a.tied = false
	since, mine := a.untiedAt, a.turn.Load()
	a.in(3*time.Second, func() {
		if a.turn.Load() == mine && a.on && !a.tied && a.untiedAt == since {
			a.tell(tr("retrying"), 6*time.Second)
		}
	})
	a.in(8*time.Second, func() {
		if a.turn.Load() == mine && a.on && !a.tied && a.untiedAt == since {
			a.lost()
		}
	})
}

func (a *app) serviceIs(ref string) {
	if ref == a.service {
		return
	}
	a.service = ref
	if a.asleep != 1 {
		a.playService()
	}
}

func (a *app) playService() {
	if a.service == "" {
		a.player.stop()
		a.black()
		a.tellState(playNothing, false)
		return
	}
	a.player.play(a.r, a.service)
}

func (a *app) standbyIs(is bool) {
	now := 0
	if is {
		now = 1
	}
	if now == a.asleep {
		return
	}
	a.asleep = now
	a.dirty = true
	if !is {
		a.line = ""
		a.playService()
		return
	}
	a.keys.waiting = nil
	a.player.stop()
	a.black()
	a.stateLine = ""
	mine := a.turn.Load()
	a.in(4*time.Second, func() {
		if a.turn.Load() == mine && a.asleep == 1 {
			a.line = tr("standby")
			a.dirty = true
		}
	})
}

// played is what the player tells about the channel.
func (a *app) played(s playState) {
	if s != playOn {
		a.black()
	}
	a.tellState(s, true)
}

// tellState writes a little later what a channel does, so that a change of channel does not blink.
func (a *app) tellState(s playState, say bool) {
	a.state = s
	a.stateLine = ""
	a.dirty = true
	if !say || s == playOn {
		return
	}
	a.stateLine = tr("starting")
	if s == playCannot {
		a.stateLine = tr("cannot_show")
	}
	a.stateLineAt = time.Now().Add(1500 * time.Millisecond)
}

func (a *app) tell(t string, d time.Duration) {
	a.own, a.ownUntil = t, time.Now().Add(d)
	a.dirty = true
}

// firstWords: the first three times, what the keys do; then a newer version, when there is one.
func (a *app) firstWords() {
	if a.kept.Opened < 3 {
		a.kept.Opened++
		a.kept.save()
		a.hint, a.hintUntil = tr("keys")+"\n"+tr("keys_more"), time.Now().Add(14*time.Second)
	} else if a.newer != "" && a.newer != a.kept.Said {
		a.kept.Said = a.newer
		a.kept.save()
		a.hint, a.hintUntil = tr("new_version", a.newer)+"\n"+strings.TrimPrefix(a.newsPage, "https://"), time.Now().Add(9*time.Second)
	}
}

// ---------------------------------------------------------------- its menus

// changed: a change of the layer. One that follows a key is shown at once; one that nobody asked for (a subtitle, a banner) waits as much as
// the picture is behind, so that they come together.
func (a *app) changed(c change) {
	d := time.Duration(0)
	if c.sinceKey >= afterKey && c.width == 0 && time.Since(a.keys.given) > afterOurs {
		d = a.player.behind()
	}
	if d < 60*time.Millisecond || len(a.delayed) > 40 {
		a.showDelayed(true)
		a.apply(c)
		return
	}
	at := time.Now().Add(d)
	if n := len(a.delayed); n > 0 && a.delayed[n-1].at.After(at) {
		at = a.delayed[n-1].at
	}
	a.delayed = append(a.delayed, delayedChange{at, c})
	a.in(time.Until(at), func() {})
}

func (a *app) showDelayed(all bool) {
	for len(a.delayed) > 0 && (all || !a.delayed[0].at.After(time.Now())) {
		a.apply(a.delayed[0].c)
		a.delayed = a.delayed[1:]
	}
}

const shapeW, shapeH = 48, 27 // a small copy of the layer: only where something is drawn

func (a *app) apply(c change) {
	if c.width > 0 {
		if a.layer != 0 {
			sdl.DestroyTexture(a.layer)
		}
		a.layerW, a.layerH = int32(c.width), int32(c.height)
		a.layer = sdl.CreateTexture(a.renderer, pixelsARGB32, textureStatic, a.layerW, a.layerH)
		sdl.SetTextureBlendMode(a.layer, blendPremultiplied)
		clear := make([]byte, c.width*c.height*4)
		sdl.UpdateTexture(a.layer, nil, unsafe.Pointer(&clear[0]), a.layerW*4)
		a.shape = make([]byte, shapeW*shapeH)
	}
	if a.layer == 0 {
		return
	}
	for i := range c.pieces {
		p := &c.pieces[i]
		if len(p.pix) == 0 {
			continue
		}
		sdl.UpdateTexture(a.layer, &rect{int32(p.x), int32(p.y), int32(p.w), int32(p.h)}, unsafe.Pointer(&p.pix[0]), int32(p.w*4))
		a.outline(p)
	}
	if c.window != nil {
		a.window4 = *c.window
	}
	if len(c.pieces) > 0 {
		a.keys.pixels()
		n := 0
		for _, x := range a.shape[:shapeW*shapeH*3/4] {
			n += int(x)
		}
		a.empty = n < 6
	}
	a.dirty = true
}

// outline remembers where the layer has something: one point of it for each of 48 x 27 places.
func (a *app) outline(p *piece) {
	for y := range shapeH {
		at := (2*y+1)*int(a.layerH)/(2*shapeH) - p.y
		if at < 0 || at >= p.h {
			continue
		}
		for x := range shapeW {
			in := (2*x+1)*int(a.layerW)/(2*shapeW) - p.x
			if in < 0 || in >= p.w {
				continue
			}
			v := byte(0)
			if p.pix[(at*p.w+in)*4+3] > 8 {
				v = 1
			}
			a.shape[y*shapeW+x] = v
		}
	}
}

// ---------------------------------------------------------------- the row of buttons, for who has only a mouse, or does not know the keys

func (a *app) showBar(byKeys bool) {
	if !a.on {
		return
	}
	if a.bar == nil {
		b := func(t string, do func()) { a.bar = append(a.bar, &choice{big: t, do: do}) }
		k := func(code int) func() { return func() { a.press(code) } }
		b(tr("menu"), k(remoteMenu))
		b(tr("list"), k(remoteList))
		b(tr("guide"), k(remoteGuide))
		b(tr("info"), k(remoteInfo))
		b(tr("back"), k(remoteBack))
		b("P-", k(remoteChannelDown))
		b("P+", k(remoteChannelUp))
		for _, c := range []int{remoteRed, remoteGreen, remoteYellow, remoteBlue} {
			b("", k(c))
		}
		b(tr("full_screen"), a.toggleFull)
		b(tr("another_receiver"), a.look)
		b(tr("about"), a.about)
	}
	if byKeys && !a.barKeys {
		a.barAt = 0
	}
	a.barKeys = byKeys
	a.barUntil = time.Now().Add(barFor)
	a.dirty = true
}

func (a *app) barOn() bool { return a.on && time.Now().Before(a.barUntil) }

var barColors = map[int]uint32{7: rgb(0xd9333f), 8: rgb(0x2f9e55), 9: rgb(0xf0b429), 10: rgb(0x3b6fe0)}

// drawBar puts the buttons at the lower edge, on as many rows as they need; it gives its height.
func (a *app) drawBar() float32 {
	size, h, gap := int(a.px(14)), a.px(34), a.px(6)
	room := float32(a.width) - 2*a.px(12)
	var l [][]*choice
	var widths []float32
	for i, c := range a.bar {
		w := a.px(34)
		if c.big != "" {
			t, _ := a.text.measure(c.big, size)
			w = max(w, t+2*a.px(12))
		}
		c.box = frect{w: w, h: h}
		if len(l) == 0 || widths[len(l)-1]+w > room {
			l, widths = append(l, nil), append(widths, 0)
		}
		n := len(l) - 1
		l[n] = append(l[n], a.bar[i])
		widths[n] += w + gap
	}
	all := float32(len(l))*(h+gap) + 2*a.px(10) - gap
	sdl.SetRenderDrawBlendMode(a.renderer, blendStraight)
	a.fill(frect{0, float32(a.height) - all, float32(a.width), all}, colorPanel&0xffffff|0xec000000)
	sdl.SetRenderDrawBlendMode(a.renderer, blendNone)
	n := 0
	for i, r := range l {
		x := (float32(a.width) - widths[i] + gap) / 2
		for _, c := range r {
			c.box.x, c.box.y = x, float32(a.height)-all+a.px(10)+float32(i)*(h+gap)
			chosen := a.barKeys && n == a.barAt || !a.barKeys && c.box.has(a.mouseX, a.mouseY)
			back, front := colorRow, colorText
			if chosen {
				back, front = colorChosen, colorOnChosen
			}
			a.fill(c.box, back)
			if k, ok := barColors[n]; ok {
				e := a.px(8)
				a.fill(frect{c.box.x + e, c.box.y + e, c.box.w - 2*e, c.box.h - 2*e}, k)
			}
			if c.big != "" {
				a.text.write([]string{c.big}, c.box.x, c.box.y+(h-a.text.lineHeight(size))/2, c.box.w, size, front, alignCenter)
			}
			x += c.box.w + gap
			n++
		}
	}
	return all
}

func (a *app) about() {
	a.turn.Add(1)
	s := a.show(&sheet{title: appName + " " + version, back: a.before})
	head, list := tr("libraries"), libraries
	if runtime.GOOS == "darwin" {
		// there two lines of a file mpv is built with are changed (packaging/libraries/build.sh), so not "Libraries, unchanged:"
		head = regexp.MustCompile(`[,،，].*?(\s?[:：])$`).ReplaceAllString(head, "$1")
		list = strings.Replace(list, "mpv 0.42,", "mpv 0.42 (meson.build: 2 lines changed),", 1)
	}
	s.text = tr("about_text") + "\n" + strings.TrimPrefix(pageHome, "https://") + "\n\n" + tr("license_text") + "\n\n" + head + "\n" + list +
		"\n\n" + tr("source_code") + "\n" + strings.TrimPrefix(pageCode, "https://") + "\n\n" + copyright
	s.button(tr("back"), a.before).button(tr("open_page"), func() { sdl.OpenURL(pageHome) })
	if a.newer != "" {
		s.button(tr("new_version", a.newer), func() { sdl.OpenURL(a.newsPage) })
	}
}

const (
	libraries = "mpv 0.42, FFmpeg  ·  LGPL\nSDL 3, SDL_ttf 3  ·  zlib\npurego  ·  Apache 2.0\nGo  ·  BSD\nNoto Sans  ·  OFL 1.1"
	copyright = "Copyright (C) 2026 moneasoftware.com (Monea Eduard) & hdsatelit.com (HD Satelit)"
)

func (a *app) toggleFull() {
	a.full = !a.full
	sdl.SetWindowFullscreen(a.window, a.full)
	a.kept.Full = a.full
	a.kept.save()
}

// press gives a key of the remote control to the receiver, or wakes it.
func (a *app) press(code int) { a.pressKey(code, false) }

func (a *app) pressKey(code int, repeated bool) {
	if !a.on {
		return
	}
	if a.asleep == 1 {
		if code == remoteOK && !repeated {
			r := a.r
			go fetch("POST", r.url("/api/ecran-trezeste"), 5000, r, "", 4096)
		}
		return
	}
	a.keys.key(code, repeated)
}

// louder changes the sound of this program only: the receiver keeps its own.
func (a *app) louder(by int) {
	a.kept.Volume = max(0, min(100, a.kept.Volume+by))
	a.kept.save()
	a.player.volume(a.kept.Volume)
	a.tell(tr("volume", itoa(a.kept.Volume)+"%"), 1500*time.Millisecond)
}
