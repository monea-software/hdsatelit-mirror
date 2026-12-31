// Copyright (C) 2026 moneasoftware.com (Monea Eduard) & hdsatelit.com (HD Satelit)
// SPDX-License-Identifier: GPL-2.0-only

package main

import (
	"runtime"
	"strings"
	"time"
)

func (a *app) event(e *event) {
	switch e.kind() {
	case eventQuit, eventClose:
		a.quit = true
	case eventExposed, eventPixelSize:
		a.measure()
	case eventMinimized:
		a.hidden = true
	case eventRestored:
		a.hidden = false
		a.measure()
	case eventTargetsReset:
		a.dirty = true
	case eventDeviceReset, eventDeviceLost:
		note("the graphics card was taken away: the program begins again")
		a.again = true
		a.quit = true
	case eventKeyDown:
		a.keyDown(e.key(), e.mod(), e.repeated())
	case eventTextInput:
		a.typed(e.text())
	case eventMotion:
		a.moved(e.motionAt())
	case eventButtonDown:
		x, y := a.toPixels(e.buttonAt())
		a.buttonDown(e.button(), e.clicks(), x, y)
	case eventButtonUp:
		x, y := a.toPixels(e.buttonAt())
		a.buttonUp(e.button(), e.clicks(), x, y)
	case eventWheel:
		a.wheelTurned(e.wheel())
	case eventFocusLost, eventMouseLeave:
		if a.dragging && a.on {
			a.keys.mouse(gesture{kind: "dragend"})
		}
		a.pressing, a.dragging = false, false
	}
}

func (a *app) keyDown(k uint32, mod uint16, repeated bool) {
	a.held = repeated
	a.hintUntil = minTime(a.hintUntil, time.Now().Add(4*time.Second))
	switch {
	case k == keyF11, k == keyEnter && mod&modAlt != 0, runtime.GOOS == "darwin" && k == 'f' && mod&modGui != 0 && mod&modCtrl != 0:
		if !repeated {
			a.toggleFull()
		}
		return
	case runtime.GOOS == "darwin" && mod&modGui != 0 && (k == keyQ || k == keyW), runtime.GOOS != "darwin" && mod&modCtrl != 0 && k == keyQ:
		a.quit = true
		return
	}
	if a.sheet != nil {
		a.sheet.key(k, mod)
		a.dirty = true
		return
	}
	if !a.on {
		if k == keyEscape {
			a.quit = true
		}
		return
	}
	if a.barOn() && a.barKeys && a.barKey(k) {
		return
	}
	if mod&(modCtrl|modAlt|modGui) != 0 && mod&modAltGr == 0 {
		return
	}
	if k == keyF10 {
		a.showBar(true)
		return
	}
	if k == keyBackspace {
		if a.asleep != 1 && !(repeated && a.keys.inFlight > 0) {
			a.keys.typed("\b")
		}
		return
	}
	if code := remote[k]; code != 0 {
		a.pressKey(code, repeated)
	}
}

// barKey: the arrows and Enter in the row of buttons that F10 has opened.
func (a *app) barKey(k uint32) bool {
	n := len(a.bar)
	switch k {
	case keyLeft:
		a.barAt = (a.barAt + n - 1) % n
	case keyRight, keyTab:
		a.barAt = (a.barAt + 1) % n
	case keyEnter, keyPadEnter:
		a.barUntil = time.Now()
		a.bar[a.barAt].do()
		return true
	case keyEscape, keyF10:
		a.barUntil = time.Now()
		return true
	default:
		a.barUntil = time.Now()
		return false
	}
	a.barUntil = time.Now().Add(barFor)
	a.dirty = true
	return true
}

func (a *app) typed(t string) {
	if a.sheet != nil {
		a.sheet.write(t)
		a.dirty = true
		return
	}
	if !a.on || a.asleep == 1 {
		return
	}
	if a.empty && strings.Contains("+-=", t) {
		a.ownSign(t) // nothing is open on its screen, so nobody writes there
		return
	}
	if a.held || len(t) > maxTyped {
		return // a sign held down is given once
	}
	a.keys.typed(t)
}

// ownSign: + and - are the sound of this program, when no text field of the receiver takes them.
func (a *app) ownSign(t string) {
	if t == "-" {
		a.louder(-5)
	} else {
		a.louder(5)
	}
}

// toPixels: the window and its picture may be measured differently (a Mac, Wayland).
func (a *app) toPixels(x, y float32) (float32, float32) {
	var w, h int32
	if sdl.GetWindowSize(a.window, &w, &h) && w > 0 && h > 0 {
		return x * float32(a.width) / float32(w), y * float32(a.height) / float32(h)
	}
	return x, y
}

func (a *app) percent(x, y float32) (px, py float64, in bool) {
	r := a.area()
	px, py = float64((x-r.x)/r.w*100), float64((y-r.y)/r.h*100)
	in = px >= 0 && py >= 0 && px <= 100 && py <= 100
	return max(0, min(100, px)), max(0, min(100, py)), in
}

func (a *app) moved(x, y float32) {
	x, y = a.toPixels(x, y)
	if x == a.mouseX && y == a.mouseY {
		return
	}
	a.mouseX, a.mouseY = x, y
	a.cursorUntil = time.Now().Add(2500 * time.Millisecond)
	if a.sheet != nil {
		if i := a.sheet.under(x, y); i >= 0 && a.sheet.writing() == nil {
			a.sheet.at, a.sheet.touched = i, true
		}
		a.dirty = true
		return
	}
	if !a.on {
		return
	}
	if a.pressing {
		dx, dy := x-a.pressAt[0], y-a.pressAt[1]
		if !a.dragging && dx*dx+dy*dy < 64 {
			return
		}
		px, py, _ := a.percent(x, y)
		x0, y0, _ := a.percent(a.pressAt[0], a.pressAt[1])
		a.keys.mouse(gesture{kind: "drag", x: px, y: py, x0: x0, y0: y0, place: true, begins: !a.dragging})
		a.dragging = true
		return
	}
	if y > float32(a.height)*0.96 && !a.barOn() {
		a.showBar(false)
	} else if a.barOn() && !a.barKeys {
		if a.bar[0].box.y > 0 && y >= a.bar[0].box.y-a.px(10) {
			a.barUntil = time.Now().Add(barFor)
		} else if a.bar[0].box.y > 0 && y < a.bar[0].box.y-a.px(60) {
			a.barUntil = minTime(a.barUntil, time.Now().Add(1200*time.Millisecond))
		}
		a.dirty = true
	}
}

func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

func (a *app) buttonDown(b, clicks uint8, x, y float32) {
	a.mouseX, a.mouseY = x, y
	if a.sheet != nil {
		if b == 1 {
			if i := a.sheet.under(x, y); i >= 0 {
				a.sheet.at, a.sheet.touched = i, true
				a.dirty = true
				if c := a.sheet.all()[i]; !c.field {
					c.do()
				}
			}
		} else if b == 3 {
			a.sheet.back()
		}
		return
	}
	if !a.on {
		return
	}
	if a.barOn() && b == 1 {
		for _, c := range a.bar {
			if c.box.has(x, y) {
				a.barUntil = time.Now().Add(barFor)
				c.do()
				return
			}
		}
		if y >= a.bar[0].box.y-a.px(10) {
			return
		}
	}
	if a.asleep == 1 {
		a.press(remoteOK)
		return
	}
	switch b {
	case 1:
		a.pressing, a.dragging, a.pressAt = true, false, [2]float32{x, y}
	case 2:
		a.keys.mouse(gesture{kind: "mijloc"})
	case 3:
		a.keys.mouse(gesture{kind: "dreapta"})
	case 4:
		a.keys.mouse(gesture{kind: "lateral_spate"})
	case 5:
		a.keys.mouse(gesture{kind: "lateral_fata"})
	}
}

func (a *app) buttonUp(b, clicks uint8, x, y float32) {
	if b != 1 || !a.pressing {
		return
	}
	a.pressing = false
	if a.dragging {
		a.dragging = false
		a.keys.mouse(gesture{kind: "dragend"})
		return
	}
	px, py, in := a.percent(x, y)
	if !in {
		return
	}
	if a.barOn() && !a.barKeys {
		a.barUntil = time.Now()
	}
	a.keys.mouse(gesture{kind: "clic", x: px, y: py, place: true, clicks: min(2, max(1, int(clicks)))})
}

// wheelTurned: up and down in what the receiver has on its screen; with nothing there but the picture, the sound of this program.
func (a *app) wheelTurned(by float32) {
	if a.sheet != nil {
		k := uint32(keyUp)
		if by < 0 {
			k = keyDown
		}
		a.sheet.key(k, 0)
		a.dirty = true
		return
	}
	if !a.on || a.asleep == 1 {
		return
	}
	a.wheel += by
	n := int(a.wheel)
	if n == 0 {
		return
	}
	a.wheel -= float32(n)
	if a.empty {
		a.louder(5 * n)
		return
	}
	x, y, in := a.percent(a.mouseX, a.mouseY)
	if in {
		a.keys.mouse(gesture{kind: "rotita", x: x, y: y, place: true, steps: -n})
	}
}

// systemLanguages are the languages the person has chosen in the system, the first one first.
func systemLanguages() []string {
	var n int32
	p := sdl.GetPreferredLocales(&n)
	if p == 0 {
		return nil
	}
	defer sdl.free(p)
	var l []string
	for i := range int(n) {
		l = append(l, strings.ToLower(localeAt(p, i)))
	}
	return l
}
