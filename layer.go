// Copyright (C) 2026 moneasoftware.com (Monea Eduard) & hdsatelit.com (HD Satelit)
// SPDX-License-Identifier: GPL-2.0-only

package main

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// THE LAYER: the menus, the bars and the subtitles of the receiver, pushed by it over one connection that stays open
// (GET /api/ecran-strat). A message: type (1 = pixels, 2 = json), form, two zeros, x, y, w, h (16 bits each), length (32 bits), little
// endian, then the bytes. Pixels of form 0: one mark for every row (1 = the same as the row above), filled up to a multiple of 4, then the
// other rows; of form 1: all the rows. A row is B, G, R, A, as in the memory of the receiver.
// The pieces of a change are kept until {"gata"}, so that a menu is never seen being drawn.

const (
	layerForm    = 2 // the form of the messages this program can read
	maxMessage   = 64 << 20
	maxDimension = 8192
)

var errOtherForm = errors.New("the receiver sends its screen in a newer form")

// piece is a rectangle ready to be put into the texture: B, G, R, A with the colours already multiplied by the alpha, so that enlarging the
// layer does not darken the edges of the letters.
type piece struct {
	x, y, w, h int
	pix        []byte
}

// change is everything that has to appear in one frame.
type change struct {
	width, height int // not 0: the layer begins again, empty, with this size
	pieces        []piece
	window        *[4]float64 // where the picture is now, in percentages of the screen; nil = as before
	sinceKey      float64     // seconds since the last key the receiver got
}

// layerEvents is what the reader of the layer tells, on its own goroutine.
type layerEvents struct {
	change  func(change)
	service func(string) // the reference of the channel the receiver is on
	standby func(bool)
	none    func() // this receiver cannot show its menus here
	alive   func()
}

type layerJSON struct {
	L, H, F *int
	Gata    int
	V       json.RawMessage
	S       *int
	R       *string
	T       *float64
	Fara    int
}

// readLayer reads the messages until the connection ends.
func readLayer(from io.Reader, ev layerEvents) error {
	r := bufio.NewReaderSize(from, 1<<16)
	var head [16]byte
	var now change
	open := false
	since := 99.0
	width, height := 0, 0
	for {
		if _, err := io.ReadFull(r, head[:]); err != nil {
			return err
		}
		n := int(binary.LittleEndian.Uint32(head[12:]))
		if n > maxMessage {
			return fmt.Errorf("a message of %d bytes", n)
		}
		body := make([]byte, n)
		if _, err := io.ReadFull(r, body); err != nil {
			return err
		}
		if ev.alive != nil {
			ev.alive()
		}
		switch head[0] {
		case 1:
			x, y := int(binary.LittleEndian.Uint16(head[4:])), int(binary.LittleEndian.Uint16(head[6:]))
			w, h := int(binary.LittleEndian.Uint16(head[8:])), int(binary.LittleEndian.Uint16(head[10:]))
			if x+w > width || y+h > height {
				return fmt.Errorf("a piece outside the screen: %d,%d %dx%d", x, y, w, h)
			}
			pix, err := rows(body, w, h, head[1] == 1)
			if err != nil {
				return err
			}
			premultiply(pix)
			now.pieces = append(now.pieces, piece{x, y, w, h, pix})
			open = true
		case 2:
			var j layerJSON
			if err := json.Unmarshal(body, &j); err != nil {
				return fmt.Errorf("json: %w", err)
			}
			if j.T != nil {
				since = *j.T
			}
			if j.L != nil {
				if j.F == nil || *j.F != layerForm {
					return errOtherForm
				}
				if j.H == nil || *j.L < 1 || *j.H < 1 || *j.L > maxDimension || *j.H > maxDimension {
					return errors.New("a screen without a size")
				}
				width, height = *j.L, *j.H
				now = change{width: width, height: height}
				open = true
			}
			if j.S != nil {
				ev.standby(*j.S != 0)
			}
			if j.R != nil {
				ev.service(*j.R)
			}
			if j.V != nil {
				full := [4]float64{0, 0, 100, 100}
				var v []float64
				if json.Unmarshal(j.V, &v) == nil && len(v) == 4 {
					copy(full[:], v)
				}
				now.window = &full
				open = true
			}
			if j.Fara != 0 {
				ev.none()
			}
			if j.Gata != 0 && open {
				now.sinceKey = since
				ev.change(now)
				now, open = change{}, false
			}
		}
	}
}

// rows puts the repeated rows back.
func rows(b []byte, w, h int, all bool) ([]byte, error) {
	r := w * 4
	if all {
		if len(b) < r*h {
			return nil, errors.New("a piece too short")
		}
		return b[:r*h], nil
	}
	k := (h + 3) &^ 3
	if len(b) < k {
		return nil, errors.New("a piece too short")
	}
	d := make([]byte, r*h)
	for y := 0; y < h; y++ {
		if b[y] != 0 && y > 0 {
			copy(d[y*r:(y+1)*r], d[(y-1)*r:y*r])
			continue
		}
		if len(b) < k+r {
			return nil, errors.New("a piece too short")
		}
		copy(d[y*r:], b[k:k+r])
		k += r
	}
	return d, nil
}

func premultiply(p []byte) {
	for i := 0; i+3 < len(p); i += 4 {
		switch a := uint32(p[i+3]); a {
		case 255:
		case 0:
			p[i], p[i+1], p[i+2] = 0, 0, 0
		default:
			p[i] = byte((uint32(p[i])*a + 127) / 255)
			p[i+1] = byte((uint32(p[i+1])*a + 127) / 255)
			p[i+2] = byte((uint32(p[i+2])*a + 127) / 255)
		}
	}
}
