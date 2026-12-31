// Copyright (C) 2026 moneasoftware.com (Monea Eduard) & hdsatelit.com (HD Satelit)
// SPDX-License-Identifier: GPL-2.0-only

package main

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io"
	"math"
	"os"
	"runtime"
	"strings"
	"time"
	"unsafe"
)

// With --probe the program takes orders from its standard input, one on a line, and answers on the standard output: that is how the packages
// are tried, on every system, without anybody at the keyboard. The keys and the mouse go the same way as real ones, through the events.
//
//	key <code of SDL, hexadecimal>    text <signs>    click <x> <y> [button] [clicks]    move <x> <y>    wheel <steps>
//	shot <file.png>    state    front    quit

func (a *app) probe(from io.Reader) {
	r := bufio.NewScanner(from)
	for r.Scan() {
		w := strings.Fields(r.Text())
		if len(w) == 0 {
			continue
		}
		done := make(chan string, 1)
		a.later(func() { done <- a.order(w, r.Text()) })
		select {
		case t := <-done:
			fmt.Println(t)
		case <-time.After(120 * time.Second):
			fmt.Println("the program does not answer")
		}
	}
	a.later(func() { a.quit = true })
}

func inject(kind uint32, put func(*event)) {
	e := new(event)
	binary.LittleEndian.PutUint32(e[0:], kind)
	put(e)
	sdl.PushEvent(unsafe.Pointer(e))
	runtime.KeepAlive(e)
}

func (e *event) putFloat(at int, v float32) {
	binary.LittleEndian.PutUint32(e[at:], math.Float32bits(v))
}

func (a *app) order(w []string, line string) string {
	num := func(i int) float32 {
		var f float32
		if i < len(w) {
			fmt.Sscan(w[i], &f)
		}
		return f
	}
	switch w[0] {
	case "key":
		var k uint32
		fmt.Sscanf(w[1], "%x", &k)
		inject(eventKeyDown, func(e *event) { binary.LittleEndian.PutUint32(e[28:], k); e[36] = 1 })
	case "held": // the same key, still held down; a sign, or a key as for "key"
		var k uint32
		if len(w[1]) == 1 {
			a.held = true
			a.typed(w[1])
			a.held = false
			break
		}
		fmt.Sscanf(w[1], "%x", &k)
		inject(eventKeyDown, func(e *event) { binary.LittleEndian.PutUint32(e[28:], k); e[36], e[37] = 1, 1 })
	case "text":
		_, t, _ := strings.Cut(line, " ")
		a.held = false
		a.typed(t)
	case "click":
		b, c := byte(1), byte(1)
		if len(w) > 3 {
			b = byte(num(3))
		}
		if len(w) > 4 {
			c = byte(num(4))
		}
		for i, k := range []uint32{eventButtonDown, eventButtonUp} {
			inject(k, func(e *event) { e[24], e[25], e[26] = b, byte(1-i), c; e.putFloat(28, num(1)); e.putFloat(32, num(2)) })
		}
	case "move":
		inject(eventMotion, func(e *event) { e.putFloat(28, num(1)); e.putFloat(32, num(2)) })
	case "size":
		sdl.SetWindowSize(a.window, int32(num(1)), int32(num(2)))
	case "wheel":
		inject(eventWheel, func(e *event) { e.putFloat(28, num(1)) })
	case "shot":
		_, a.shot, _ = strings.Cut(line, " ")
		a.hidden = false
		a.draw()
	case "front":
		a.toFront()
	case "quit":
		a.quit = true
	case "state":
		b, _ := json.Marshal(a.stateNow())
		return string(b)
	default:
		return "unknown order"
	}
	return "done"
}

func (a *app) stateNow() map[string]any {
	m := map[string]any{
		"on": a.on, "tied": a.tied, "asleep": a.asleep, "service": a.service, "play": int(a.state), "shown": false,
		"frames": a.frames, "presented": a.shownFrames, "size": [2]int32{a.width, a.height}, "layer": [2]int32{a.layerW, a.layerH},
		"window": a.window4, "empty": a.empty, "keys_ms": a.keys.took, "behind_ms": a.player.behind().Milliseconds(), "logo": a.logoText, "line": a.line, "own": a.own,
		"state_line": a.stateLine, "hint": a.hint, "volume": a.kept.Volume, "awake": a.awake, "language": language, "full": a.full, "faster": a.player != nil && a.player.faster,
	}
	if a.player == nil || a.pic == nil {
		m["loading"] = true
	} else {
		m["shown"], m["first_ms"], m["picture"] = a.player.shown, a.player.first.Milliseconds(), a.pic.kind
		for _, n := range []string{"video-format", "hwdec-current", "audio-codec-name", "width", "height", "container-fps", "estimated-vf-fps", "frame-drop-count", "decoder-frame-drop-count",
			"demuxer-cache-duration", "paused-for-cache", "video-frame-info/interlaced", "deinterlace-active", "audio-out-params/samplerate", "audio-out-params/channel-count", "avsync", "current-ao", "audio-pts", "vo-delayed-frame-count", "mistimed-frame-count"} {
			if v := mpvGet(a.player.h, n); v != "" {
				m[n] = v
			}
		}
	}
	if a.sheet != nil {
		s := map[string]any{"title": a.sheet.title, "text": a.sheet.text, "at": a.sheet.at}
		var l []string
		for _, c := range a.sheet.all() {
			l = append(l, strings.Join([]string{c.big, c.small, c.right, c.value}, "|"))
		}
		s["all"] = l
		m["sheet"] = s
	}
	return m
}

// saveShot writes what is on the window now, before it is shown.
func (a *app) saveShot() {
	name := a.shot
	a.shot = ""
	s := sdl.RenderReadPixels(a.renderer, nil)
	if s == 0 {
		note("%v", sdlError("shot"))
		return
	}
	c := sdl.ConvertSurface(s, pixelsRGBA8)
	sdl.DestroySurface(s)
	if c == 0 {
		return
	}
	defer sdl.DestroySurface(c)
	type surface struct {
		flags, format  uint32
		w, h, pitch, _ int32
		pixels         unsafe.Pointer
	}
	p := (*surface)(pointer(c))
	i := image.NewNRGBA(image.Rect(0, 0, int(p.w), int(p.h)))
	for y := range int(p.h) {
		copy(i.Pix[y*i.Stride:(y+1)*i.Stride], unsafe.Slice((*byte)(unsafe.Add(p.pixels, y*int(p.pitch))), int(p.w)*4))
	}
	for k := 3; k < len(i.Pix); k += 4 {
		i.Pix[k] = 255
	}
	f, err := os.Create(name)
	if err != nil {
		note("shot: %v", err)
		return
	}
	defer f.Close()
	png.Encode(f, i)
}
