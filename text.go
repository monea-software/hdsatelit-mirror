// Copyright (C) 2026 moneasoftware.com (Monea Eduard) & hdsatelit.com (HD Satelit)
// SPDX-License-Identifier: GPL-2.0-only

package main

import (
	"embed"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"unicode"
	"unsafe"

	"golang.org/x/text/unicode/bidi"
)

// THE TEXTS, in the language of the computer (texts/xx.json); what a language does not have is said in English.

//go:embed texts/*.json
var textFiles embed.FS

//go:embed fonts/*.ttf
var fontFiles embed.FS

var (
	texts, english map[string]string
	language       = "en"
	rightToLeft    bool
)

func readTexts(l string) map[string]string {
	b, err := textFiles.ReadFile("texts/" + l + ".json")
	if err != nil {
		return nil
	}
	var m map[string]string
	if json.Unmarshal(b, &m) != nil {
		return nil
	}
	return m
}

// chooseLanguage takes the first language of the person that there is.
func chooseLanguage(wanted []string) {
	english = readTexts("en")
	texts, language = english, "en"
	for _, w := range wanted {
		w = strings.ToLower(w)
		if w == "nb" || w == "nn" {
			w = "no"
		}
		if w == "" || strings.ContainsAny(w, "./\\") {
			continue
		}
		if m := readTexts(w); m != nil {
			texts, language = m, w
			break
		}
	}
	rightToLeft = language == "ar" || language == "ur"
}

func tr(key string, put ...string) string {
	t := texts[key]
	if t == "" {
		t = english[key]
	}
	if t == "" {
		t = key
	}
	for _, p := range put {
		t = strings.Replace(t, "%s", p, 1)
	}
	return t
}

// ---------------------------------------------------------------- letters

type drawnText struct {
	tex   uintptr
	w, h  float32
	lower float32
	used  int
}

type textKey struct {
	s     string
	size  int
	color uint32
	rtl   bool
}

type typist struct {
	renderer uintptr
	fonts    map[int][]uintptr
	cache    map[textKey]*drawnText
	frame    int
}

func newTypist(renderer uintptr) *typist {
	return &typist{renderer: renderer, fonts: map[int][]uintptr{}, cache: map[textKey]*drawnText{}}
}

// font gives the letters of a size: the Latin, Greek and Cyrillic ones, then the others where they are missing.
func (t *typist) font(size int) ([]uintptr, error) {
	if f := t.fonts[size]; f != nil {
		return f, nil
	}
	if err := readFonts(); err != nil {
		return nil, err
	}
	open := func(b []byte) uintptr {
		return ttf.OpenFontIO(sdl.IOFromConstMem(unsafe.Pointer(&b[0]), uint64(len(b))), true, float32(size))
	}
	var f []uintptr
	for _, b := range fontData {
		x := open(b)
		if x == 0 {
			return nil, sdlError("the letters")
		}
		// what the first letters do not have is taken from the others
		if len(f) > 0 {
			ttf.AddFallbackFont(f[0], x)
		}
		f = append(f, x)
	}
	// and what the Arabic ones do not have, from a second copy of the first: in a circle the library would look for a missing sign for ever
	if len(f) > 1 {
		if x := open(fontData[0]); x != 0 {
			ttf.AddFallbackFont(f[1], x)
			f = append(f, x)
		}
	}
	if len(f) == 0 {
		return nil, errors.New("no letters")
	}
	t.fonts[size] = f
	return f, nil
}

var fontData [][]byte // the library reads the letters from here for as long as the program runs

func readFonts() error {
	if fontData != nil {
		return nil
	}
	l, err := fontFiles.ReadDir("fonts")
	if err != nil {
		return err
	}
	for _, e := range l {
		b, err := fontFiles.ReadFile("fonts/" + e.Name())
		if err != nil {
			return err
		}
		fontData = append(fontData, b)
	}
	return nil
}

func (t *typist) measure(s string, size int) (w, h float32) {
	for _, r := range runs(s) {
		x, y, _ := t.measureRun(r, size)
		w, h = w+x, max(h, y)
	}
	return w, h
}

// letters are the ones a run is written with: Arabic ones first where it is Arabic, so that each kind stands on its own line of writing.
func (t *typist) letters(r run, size int) uintptr {
	f, err := t.font(size)
	if err != nil {
		return 0
	}
	x, direction := f[0], uint32(4)
	if r.rtl {
		direction = 5
		if len(f) > 1 {
			x = f[1]
		}
	}
	for _, y := range f {
		ttf.SetFontDirection(y, direction)
	}
	return x
}

// measureRun gives the size of a run and how much lower its line of writing is than the one of the Latin letters.
func (t *typist) measureRun(r run, size int) (w, h, lower float32) {
	f := t.letters(r, size)
	if f == 0 {
		return 0, 0, 0
	}
	var x, y int32
	drawingLetters(func() { ttf.GetStringSize(f, r.s, 0, &x, &y) })
	return float32(x), float32(y), float32(ttf.GetFontAscent(f) - ttf.GetFontAscent(t.fonts[size][0]))
}

func (t *typist) lineHeight(size int) float32 {
	f, err := t.font(size)
	if err != nil {
		return float32(size)
	}
	return float32(ttf.GetFontLineSkip(f[0])) * 1.1
}

func isRTL(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool { return unicode.In(r, unicode.Arabic, unicode.Hebrew) })
}

type run struct {
	s   string
	rtl bool
}

// runs cuts a line into pieces of one direction, from left to right as they are seen.
func runs(s string) []run {
	if !isRTL(s) {
		return []run{{s, false}}
	}
	var p bidi.Paragraph
	base := bidi.LeftToRight
	if rightToLeft {
		base = bidi.RightToLeft
	}
	if _, err := p.SetString(s, bidi.DefaultDirection(base)); err != nil {
		return []run{{s, true}}
	}
	o, err := p.Order()
	if err != nil {
		return []run{{s, true}}
	}
	var l []run
	for i := range o.NumRuns() {
		r := o.Run(i)
		if r.Direction() != bidi.RightToLeft {
			l = append(l, run{r.String(), false})
			continue
		}
		p := rtlPieces(r.String())
		if base != bidi.RightToLeft { // as it is read from the left
			slices.Reverse(p)
		}
		l = append(l, p...)
	}
	if base == bidi.RightToLeft {
		for i, j := 0, len(l)-1; i < j; i, j = i+1, j-1 {
			l[i], l[j] = l[j], l[i]
		}
	}
	return l
}

// rtlPieces cuts a run that is read from the right, in the order it is read: words in Arabic letters, and between them the spaces and the
// signs, which are written with the first letters and are therefore turned round here.
func rtlPieces(s string) []run {
	var l []run
	var sign []rune
	word := ""
	end := func() {
		if len(sign) > 0 {
			slices.Reverse(sign)
			for i, c := range sign {
				if m, ok := mirrored[c]; ok {
					sign[i] = m
				}
			}
			l = append(l, run{string(sign), false})
			sign = nil
		}
		if word != "" {
			l = append(l, run{word, true})
			word = ""
		}
	}
	for _, c := range s {
		arabic := unicode.In(c, unicode.Arabic, unicode.Hebrew, unicode.Mn) || c == '،' || c == '؛' || c == '؟' || c == '۔'
		if arabic && len(sign) > 0 || !arabic && word != "" {
			end()
		}
		if arabic {
			word += string(c)
		} else {
			sign = append(sign, c)
		}
	}
	end()
	return l
}

var mirrored = map[rune]rune{'(': ')', ')': '(', '[': ']', ']': '[', '<': '>', '>': '<', '«': '»', '»': '«'}

// lines breaks a text at the spaces (and between the signs of Chinese) so that no line is wider than `width`.
func (t *typist) lines(s string, size int, width float32) []string {
	var out []string
	for _, part := range strings.Split(s, "\n") {
		line := ""
		for _, w := range words(part) {
			if n := line + w; line != "" && width > 0 {
				if x, _ := t.measure(strings.TrimRight(n, " "), size); x > width {
					out = append(out, strings.TrimRight(line, " "))
					line = strings.TrimLeft(w, " ")
					continue
				}
			}
			line += w
		}
		out = append(out, strings.TrimRight(line, " "))
	}
	return out
}

func words(s string) []string {
	var l []string
	start := 0
	var before rune
	for i, r := range s {
		if i > start && (before == ' ' && r != ' ' || unicode.Is(unicode.Han, r) || unicode.Is(unicode.Han, before) && !unicode.IsPunct(r)) {
			l = append(l, s[start:i])
			start = i
		}
		before = r
	}
	return append(l, s[start:])
}

func (t *typist) piece(r run, size int, color uint32) *drawnText {
	k := textKey{r.s, size, color, r.rtl}
	if d := t.cache[k]; d != nil {
		d.used = t.frame
		return d
	}
	d := &drawnText{used: t.frame}
	t.cache[k] = d
	f := t.letters(r, size)
	if f == 0 || r.s == "" {
		return d
	}
	d.w, d.h, d.lower = t.measureRun(r, size)
	var s uintptr
	drawingLetters(func() { s = ttf.RenderTextBlended(f, r.s, 0, color) })
	if s == 0 {
		return d
	}
	d.tex = sdl.CreateTextureFromSurface(t.renderer, s)
	sdl.DestroySurface(s)
	return d
}

type align int

const (
	alignStart align = iota // where a line begins in this language
	alignCenter
	alignEnd
)

// write puts one or more lines into a box as wide as `width`; it gives the height it took.
func (t *typist) write(lines []string, x, y, width float32, size int, color uint32, a align) float32 {
	step := t.lineHeight(size)
	for i, s := range lines {
		var l []*drawnText
		var w float32
		for _, r := range runs(s) {
			d := t.piece(r, size, color)
			l = append(l, d)
			w += d.w
		}
		at := x
		if a == alignCenter {
			at += (width - w) / 2
		} else if (a == alignEnd) != rightToLeft {
			at += width - w
		}
		for _, d := range l {
			if d.tex != 0 {
				sdl.RenderTexture(t.renderer, d.tex, nil, &frect{float32(int(at)), float32(int(y + float32(i)*step - d.lower)), d.w, d.h})
			}
			at += d.w
		}
	}
	return step * float32(len(lines))
}

// forget throws away the texts that have not been on the screen lately.
func (t *typist) forget(all bool) {
	t.frame++
	if !all && len(t.cache) < 300 {
		return
	}
	for k, d := range t.cache {
		if all || d.used < t.frame-2 {
			if d.tex != 0 {
				sdl.DestroyTexture(d.tex)
			}
			delete(t.cache, k)
		}
	}
}
