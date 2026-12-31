// Copyright (C) 2026 moneasoftware.com (Monea Eduard) & hdsatelit.com (HD Satelit)
// SPDX-License-Identifier: GPL-2.0-only

package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"io"
	"net/netip"
	"os"
	"strings"
	"testing"
)

func packet(kind, form byte, x, y, w, h int, data []byte) []byte {
	b := []byte{kind, form, 0, 0}
	for _, n := range []int{x, y, w, h} {
		b = binary.LittleEndian.AppendUint16(b, uint16(n))
	}
	return append(binary.LittleEndian.AppendUint32(b, uint32(len(data))), data...)
}

func words2(s string) []byte { return packet(2, 0, 0, 0, 0, 0, []byte(s)) }

func readAll(t *testing.T, l ...[]byte) (changes []change, said []string, err error) {
	t.Helper()
	err = readLayer(bytes.NewReader(bytes.Join(l, nil)), layerEvents{
		change:  func(c change) { changes = append(changes, c) },
		service: func(s string) { said = append(said, s) },
		standby: func(is bool) { said = append(said, map[bool]string{true: "asleep", false: "awake"}[is]) },
		none:    func() { said = append(said, "none") },
	})
	return
}

func TestLayer(t *testing.T) {
	begin := words2(`{"l":4,"h":3,"f":2,"r":"1:0:1:","s":0,"t":99}`)
	// two rows, the second one the same as the first; half transparent white becomes half as bright
	pixels := packet(1, 0, 1, 1, 2, 2, []byte{0, 1, 0, 0, 255, 255, 255, 128, 10, 20, 30, 255})
	c, said, err := readAll(t, begin, pixels, words2(`{"gata":1,"v":[50.0,10.5,40,30]} `), words2(`{"viu":1}`), words2(`{"t":0.1}`), packet(1, 1, 0, 0, 1, 1, []byte{1, 2, 3, 0}), words2(`{"gata":1,"v":null}`))
	if err != io.EOF || len(c) != 2 || strings.Join(said, " ") != "awake 1:0:1:" {
		t.Fatal(err, c, said)
	}
	if c[0].width != 4 || c[0].height != 3 || *c[0].window != [4]float64{50, 10.5, 40, 30} || c[0].sinceKey != 99 {
		t.Error(c[0])
	}
	if want := []byte{128, 128, 128, 128, 10, 20, 30, 255, 128, 128, 128, 128, 10, 20, 30, 255}; !bytes.Equal(c[0].pieces[0].pix, want) {
		t.Error(c[0].pieces[0])
	}
	if c[1].width != 0 || *c[1].window != [4]float64{0, 0, 100, 100} || c[1].sinceKey != .1 || !bytes.Equal(c[1].pieces[0].pix, []byte{0, 0, 0, 0}) {
		t.Error(c[1])
	}
}

func TestLayerThatIsWrong(t *testing.T) {
	begin := words2(`{"l":4,"h":3,"f":2}`)
	for name, l := range map[string][][]byte{
		"a newer form":          {words2(`{"l":4,"h":3,"f":3}`)},
		"no size":               {words2(`{"l":4,"f":2}`)},
		"too large":             {words2(`{"l":400000,"h":3,"f":2}`)},
		"outside":               {begin, packet(1, 1, 3, 0, 2, 1, make([]byte, 8))},
		"before the size":       {packet(1, 1, 0, 0, 1, 1, make([]byte, 4))},
		"a short piece":         {begin, packet(1, 1, 0, 0, 2, 2, make([]byte, 8))},
		"short marks":           {begin, packet(1, 0, 0, 0, 1, 3, []byte{0})},
		"a short row":           {begin, packet(1, 0, 0, 0, 2, 2, make([]byte, 12))},
		"a message without end": {begin, []byte{1, 0, 0, 0, 0, 0, 0, 0, 1, 0, 1, 0, 255, 255, 255, 255}},
	} {
		if _, _, err := readAll(t, l...); err == nil || err == io.EOF {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestSource(t *testing.T) {
	r := &Receiver{Address: "192.168.0.20"}
	for ref, want := range map[string]string{
		"1:0:19:14B8:407:1:C00000:0:0:0:": "http://192.168.0.20:8001/1:0:19:14B8:407:1:C00000:0:0:0:",
		"4097:0:1:0:0:0:0:0:0:0:https%3a//a.example/b/c.m3u8?x=1#User-Agent=Some%20one&Referer=http%3a//d/:Name": "https://a.example/b/c.m3u8?x=1",
		"4097:0:1:0:0:0:0:0:0:0:streamlink%3a//x:Name":                                                           "",
		"1:0:1:1:2:3:0:0:0:0:http%3a//127.0.0.1%3a8889/dvbt2/7?a=1%252F:Name":                                    "http://192.168.0.20:8889/dvbt2/7?a=1%2F",
		"4097:0:1:0:0:0:0:0:0:0:http%3a//localhost/x:Name":                                                       "http://192.168.0.20:80/x",
		"1:0:0:0:0:0:0:0:0:0:/media/hdd/movie/a.ts":                                                              "",
		"4097:0:0:0:0:0:0:0:0:0:/media/usb/a.mkv":                                                                "",
	} {
		a, h, _, ok := r.source(ref)
		if a != want || ok != (want != "") {
			t.Errorf("%s: %q %v", ref, a, ok)
		}
		if strings.Contains(ref, "User-Agent") && (h["User-Agent"] != "Some one" || h["Referer"] != "http://d/") {
			t.Error(h)
		}
	}
	r.Address = "192.168.0.20:8080"
	if a, _, _, _ := r.source("1:0:1:"); a != "http://192.168.0.20:8001/1:0:1:" {
		t.Error(a)
	}
}

func TestAround(t *testing.T) {
	l := around(netip.MustParsePrefix("192.168.1.5/24"), map[uint32]bool{})
	if len(l) != 253 || l[0] != "192.168.1.4" || l[1] != "192.168.1.6" {
		t.Error(len(l), l[:2])
	}
	if l = around(netip.MustParsePrefix("10.1.2.3/8"), map[uint32]bool{}); len(l) != 1021 {
		t.Error(len(l))
	}
	if l = around(netip.MustParsePrefix("10.1.2.1/30"), map[uint32]bool{}); len(l) != 1 || l[0] != "10.1.2.2" {
		t.Error(l)
	}
}

func TestLater(t *testing.T) {
	if !later("0.8.10", "0.8.3") || later("0.8.3", "0.8.3") || later("0.8", "0.8.3") || !later("0.8.3.1", "0.8.3") {
		t.Error("versions")
	}
}

func TestWithoutPaths(t *testing.T) {
	for in, want := range map[string]string{
		"Opening http://a.example/live/user/word/1.ts": "Opening http://a.example/...",
		"https://a.example:8443/x?token=1 failed":      "https://a.example:8443/... failed",
		"http://a.example:8000/x http://b:80/y":        "http://a.example:8000/... http://b:80/...",
		"Opening http://192.168.0.20:8001/1:0:19:1:":   "Opening http://192.168.0.20:8001/1:0:19:1:",
		"nothing": "nothing",
	} {
		if got := withoutPaths.ReplaceAllString(in, "$1/..."); got != want {
			t.Errorf("%s: %s", in, got)
		}
	}
}

func TestRuns(t *testing.T) {
	rightToLeft = true
	defer func() { rightToLeft = false }()
	l := runs("صور HD Satelit")
	if len(l) != 3 || l[0].rtl || l[0].s != "HD Satelit" || l[1].s != " " || !l[2].rtl {
		t.Error(l)
	}
	if l = runs("زر (OK)."); len(l) != 4 || l[0].s != ".(" || l[1].s != "OK" || l[2].s != ") " || !l[3].rtl {
		t.Error(l)
	}
	if l = runs("HD Satelit"); len(l) != 1 || l[0].rtl {
		t.Error(l)
	}
}

// Every language has the texts it must have, with the same places to be filled in, and no sign without a letter in the fonts is caught here
// only by the pictures of tools/try_program.py.
func TestTexts(t *testing.T) {
	en := readTexts("en")
	l, err := os.ReadDir("texts")
	if err != nil || len(en) < 40 || len(l) < 36 {
		t.Fatal(err, len(en), len(l))
	}
	for _, f := range l {
		n := strings.TrimSuffix(f.Name(), ".json")
		b, _ := os.ReadFile("texts/" + f.Name())
		var m map[string]string
		if err := json.Unmarshal(b, &m); err != nil {
			t.Error(n, err)
		}
		for k, v := range en {
			if m[k] == "" && k != "license_text" {
				t.Errorf("%s has no %s", n, k)
			}
			if m[k] != "" && strings.Count(m[k], "%s") != strings.Count(v, "%s") {
				t.Errorf("%s, %s: %s", n, k, m[k])
			}
		}
		for k := range m {
			if en[k] == "" {
				t.Errorf("%s has %s, which nobody asks for", n, k)
			}
		}
	}
}
