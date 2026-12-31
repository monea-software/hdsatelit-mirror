// Copyright (C) 2026 moneasoftware.com (Monea Eduard) & hdsatelit.com (HD Satelit)
// SPDX-License-Identifier: GPL-2.0-only

package main

import (
	"runtime"
	"strings"
	"unicode/utf8"
	"unsafe"
)

// Colours as SDL wants them in one number: R, G, B, A in memory.
func rgb(c uint32) uint32 { return 0xff000000 | c>>16&255 | c&0xff00 | c&255<<16 }

var (
	colorBack, colorPanel, colorRow = rgb(0x0a122c), rgb(0x0f1a38), rgb(0x16213f)
	colorChosen, colorOnChosen      = rgb(0xffc845), rgb(0x101728)
	colorText, colorSoft, colorLine = rgb(0xffffff), rgb(0xa9b6d3), rgb(0x2a3a66)
)

// choice is something that can be pressed: a line of a list, a button, a place to write in.
type choice struct {
	big, small, right string
	do                func()
	field             bool
	value             string
	box               frect
}

// sheet is a window of this program: the whole window, a title on top, a text and a list that scrolls in the middle, the buttons always at
// the bottom. Everything works with the arrows and Enter, and with the mouse.
type sheet struct {
	title, text string
	fields      []*choice
	rows        []*choice
	foot        []*choice
	back        func()
	at          int
	touched     bool // who already moves in the list stays where they are when a line is added
	scroll      float32
}

func (s *sheet) all() []*choice {
	return append(append(append([]*choice{}, s.fields...), s.rows...), s.foot...)
}

func (s *sheet) row(big, small, right string, do func()) {
	l := len(s.fields) + len(s.rows)
	s.rows = append(s.rows, &choice{big: big, small: small, right: right, do: do})
	if s.touched && s.at >= l {
		s.at++
	} else if !s.touched {
		s.at = 0
	}
}

func (s *sheet) button(name string, do func()) *sheet {
	s.foot = append(s.foot, &choice{big: name, do: do})
	return s
}

func (s *sheet) input(name, value string) *choice {
	c := &choice{big: name, value: value, field: true}
	s.fields = append(s.fields, c)
	return c
}

func (s *sheet) writing() *choice {
	if l := s.all(); s.at < len(l) && l[s.at].field {
		return l[s.at]
	}
	return nil
}

// key answers to a key; press runs what was chosen.
func (s *sheet) key(k uint32, mod uint16) {
	s.touched = true
	l := s.all()
	middle := len(s.fields) + len(s.rows)
	if rightToLeft {
		switch k {
		case keyLeft:
			k = keyRight
		case keyRight:
			k = keyLeft
		}
	}
	switch k {
	case keyUp:
		if s.at >= middle && middle > 0 {
			s.at = middle - 1
		} else if s.at > 0 {
			s.at--
		}
	case keyDown:
		if s.at < middle && s.at < len(l)-1 {
			s.at++
		}
	case keyLeft:
		if s.at > middle {
			s.at--
		}
	case keyRight:
		if s.at >= middle && s.at < len(l)-1 {
			s.at++
		}
	case keyTab:
		if len(l) > 0 {
			if mod&modShift != 0 {
				s.at = (s.at + len(l) - 1) % len(l)
			} else {
				s.at = (s.at + 1) % len(l)
			}
		}
	case keyEnter, keyPadEnter:
		if c := s.writing(); c != nil {
			if s.at+1 < len(s.fields) {
				s.at++
			} else if len(s.foot) > 0 {
				s.foot[0].do()
			}
		} else if s.at < len(l) {
			l[s.at].do()
		}
	case keyBackspace:
		if c := s.writing(); c != nil {
			if _, n := utf8.DecodeLastRuneInString(c.value); n > 0 {
				c.value = c.value[:len(c.value)-n]
			}
		} else {
			s.back()
		}
	case keyV:
		if c := s.writing(); c != nil && mod&(modCtrl|modGui) != 0 {
			p := sdl.GetClipboardText()
			c.value += strings.TrimSpace(strings.Map(func(r rune) rune {
				if r < 32 {
					return -1
				}
				return r
			}, cString(p)))
			sdl.free(p)
		}
	case keyEscape:
		s.back()
	}
}

func (s *sheet) write(t string) {
	if c := s.writing(); c != nil && len(c.value) < 200 {
		c.value += t
	}
}

func (s *sheet) under(x, y float32) int {
	for i, c := range s.all() {
		if c.box.has(x, y) {
			return i
		}
	}
	return -1
}

// ---------------------------------------------------------------- drawing

func (a *app) fill(r frect, color uint32) {
	sdl.SetRenderDrawColor(a.renderer, uint8(color), uint8(color>>8), uint8(color>>16), uint8(color>>24))
	sdl.RenderFillRect(a.renderer, &r)
}

// px is a measure of a screen 540 high, in the pixels of this window.
func (a *app) px(n float32) float32 { return float32(int(n*a.unit + 0.5)) }

func (a *app) drawSheet(s *sheet) {
	w, h := float32(a.width), float32(a.height)
	a.fill(frect{0, 0, w, h}, colorBack)
	left, width := a.px(24), w-2*a.px(24)
	if width > a.px(860) {
		left, width = (w-a.px(860))/2, a.px(860)
	}
	y := a.px(22)
	big, normal, small := int(a.px(24)), int(a.px(18)), int(a.px(14))
	y += a.text.write(a.text.lines(s.title, big, width), left, y, width, big, colorText, alignStart) + a.px(8)

	// the buttons first: the list has what remains
	bh := a.px(40)
	var footRows [][]*choice
	x := float32(0)
	for _, c := range s.foot {
		tw, _ := a.text.measure(c.big, normal)
		c.box = frect{w: tw + 2*a.px(16), h: bh}
		if len(footRows) == 0 || x+c.box.w > width {
			footRows = append(footRows, nil)
			x = 0
		}
		footRows[len(footRows)-1] = append(footRows[len(footRows)-1], c)
		x += c.box.w + a.px(10)
	}
	bottom := h - a.px(20) - float32(len(footRows))*(bh+a.px(8)) + a.px(8)
	l := s.all()
	for i, r := range footRows {
		x := left
		if rightToLeft {
			x = left + width
		}
		for _, c := range r {
			if rightToLeft {
				x -= c.box.w
			}
			c.box.x, c.box.y = x, bottom+float32(i)*(bh+a.px(8))
			chosen := s.at < len(l) && l[s.at] == c
			back, front := colorRow, colorText
			if chosen {
				back, front = colorChosen, colorOnChosen
			}
			a.fill(c.box, back)
			a.text.write([]string{c.big}, c.box.x, c.box.y+(bh-a.text.lineHeight(normal))/2, c.box.w, normal, front, alignCenter)
			if rightToLeft {
				x -= a.px(10)
			} else {
				x += c.box.w + a.px(10)
			}
		}
	}
	bottom -= a.px(12)

	if s.text != "" {
		size := normal
		t := a.text.lines(s.text, size, width)
		if float32(len(t))*a.text.lineHeight(size) > bottom-y {
			size = small
			t = a.text.lines(s.text, size, width)
		}
		y += a.text.write(t, left, y, width, size, colorText, alignStart) + a.px(10)
	}
	for i, c := range s.fields {
		y += a.text.write([]string{c.big}, left, y, width, small, colorSoft, alignStart)
		c.box = frect{left, y, width, a.px(42)}
		edge := colorLine
		if i == s.at {
			edge = colorChosen
		}
		a.fill(c.box, edge)
		e := a.px(2)
		a.fill(frect{c.box.x + e, c.box.y + e, c.box.w - 2*e, c.box.h - 2*e}, colorRow)
		// what is written there is an address or a name: always from the left
		tw, _ := a.text.measure(c.value, normal)
		at := c.box.x + a.px(12)
		if d := tw - (c.box.w - 2*a.px(12)); d > 0 {
			at -= d
		}
		ty := c.box.y + (c.box.h-a.text.lineHeight(normal))/2
		if p := a.text.piece(run{c.value, false}, normal, colorText); p.tex != 0 {
			sdl.RenderTexture(a.renderer, p.tex, nil, &frect{at, ty, p.w, p.h})
		}
		if i == s.at {
			a.fill(frect{at + tw + a.px(1), c.box.y + a.px(9), a.px(2), c.box.h - 2*a.px(9)}, colorChosen)
		}
		y += c.box.h + a.px(10)
	}
	if len(s.rows) == 0 {
		return
	}
	rh, gap := a.px(54), a.px(7)
	room := bottom - y
	first := len(s.fields)
	if i := s.at - first; i >= 0 && i < len(s.rows) {
		top := float32(i) * (rh + gap)
		s.scroll = min(max(s.scroll, top+rh-room), top)
	}
	s.scroll = max(0, min(s.scroll, float32(len(s.rows))*(rh+gap)-gap-room))
	for i, c := range s.rows {
		c.box = frect{left, y + float32(i)*(rh+gap) - s.scroll, width, rh}
		if c.box.y < y-1 || c.box.y+rh > bottom+1 {
			c.box = frect{} // not in sight now
			continue
		}
		back, front, soft := colorRow, colorText, colorSoft
		if i+first == s.at {
			back, front, soft = colorChosen, colorOnChosen, colorOnChosen
		}
		a.fill(c.box, back)
		in, wide := left+a.px(16), width-2*a.px(16)
		h1, h2 := a.text.lineHeight(normal), float32(0)
		if c.small != "" {
			h2 = a.text.lineHeight(small)
		}
		ty := c.box.y + (rh-h1-h2)/2
		a.text.write([]string{c.big}, in, ty, wide, normal, front, alignStart)
		if c.small != "" {
			a.text.write([]string{c.small}, in, ty+h1, wide, small, soft, alignStart)
		}
		if c.right != "" {
			a.text.write([]string{c.right}, in, c.box.y+(rh-a.text.lineHeight(small))/2, wide, small, soft, alignEnd)
		}
	}
}

// drawNote is one line or a few, over the picture; from the top or from the bottom.
func (a *app) drawNote(t string, top bool, lift float32) {
	if t == "" {
		return
	}
	size := int(a.px(16))
	l := a.text.lines(t, size, min(a.px(760), float32(a.width)-a.px(80)))
	var w float32
	for _, s := range l {
		x, _ := a.text.measure(s, size)
		w = max(w, x)
	}
	h := float32(len(l)) * a.text.lineHeight(size)
	b := frect{(float32(a.width) - w - 2*a.px(18)) / 2, a.px(20), w + 2*a.px(18), h + 2*a.px(9)}
	if !top {
		b.y = float32(a.height) - b.h - a.px(24) - lift
	}
	sdl.SetRenderDrawBlendMode(a.renderer, blendStraight)
	a.fill(b, colorPanel&0xffffff|0xec000000)
	sdl.SetRenderDrawBlendMode(a.renderer, blendNone)
	a.text.write(l, b.x+a.px(18), b.y+a.px(9), w, size, colorText, alignCenter)
}

func (a *app) drawImage(tex uintptr, r frect) {
	if tex != 0 {
		sdl.RenderTexture(a.renderer, tex, nil, &r)
	}
}

// textureOf makes a texture from pixels that are R, G, B, A.
func (a *app) textureOf(pix []byte, w, h int) uintptr {
	s := sdl.CreateSurfaceFrom(int32(w), int32(h), pixelsRGBA8, unsafe.Pointer(&pix[0]), int32(w*4))
	if s == 0 {
		return 0
	}
	t := sdl.CreateTextureFromSurface(a.renderer, s)
	sdl.DestroySurface(s)
	runtime.KeepAlive(pix) // SDL has read them where they lie
	return t
}
