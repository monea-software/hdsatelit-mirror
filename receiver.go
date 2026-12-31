// Copyright (C) 2026 moneasoftware.com (Monea Eduard) & hdsatelit.com (HD Satelit)
// SPDX-License-Identifier: GPL-2.0-only

package main

import (
	"cmp"
	"encoding/base64"
	"encoding/json"
	"html"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// A receiver of the house, through its web interface: /web/about says what it is, /api/ecran-strat is its screen, port 8001 its stream.
const streamPort = "8001"

type Receiver struct {
	Address  string `json:"address"`
	Name     string `json:"name"`
	Image    string `json:"image"` // its image and the version ("HD Satelit 0.8.2"); empty when it does not say
	Mac      string `json:"mac"`
	User     string `json:"user,omitempty"`
	Password string `json:"password,omitempty"`

	hdSatelit bool
	hasScreen bool // it sends its own screen
	locked    bool // it asked for a user and a password

	mu      sync.Mutex
	cookies map[string]string
}

// ours tells whether it may be one this program is made for; one with a password has not said yet.
func (r *Receiver) ours() bool { return r.hdSatelit || r.locked }

func (r *Receiver) title() string {
	t := r.Address
	if r.Image != "" {
		t = r.Image + "  ·  " + t
	}
	if r.Name != "" {
		t = r.Name + "  ·  " + t
	}
	return t
}

func (r *Receiver) host() string {
	if h, _, err := net.SplitHostPort(r.Address); err == nil {
		return h
	}
	return r.Address
}

func (r *Receiver) authorization() string {
	if r.User == "" && r.Password == "" {
		return ""
	}
	return "Basic " + base64.StdEncoding.EncodeToString([]byte(r.User+":"+r.Password))
}

func (r *Receiver) identify(q *http.Request) {
	if a := r.authorization(); a != "" {
		q.Header.Set("Authorization", a)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for n, v := range r.cookies {
		q.AddCookie(&http.Cookie{Name: n, Value: v})
	}
}

func (r *Receiver) keepCookies(a *http.Response) {
	l := a.Cookies()
	if len(l) == 0 {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.cookies == nil {
		r.cookies = map[string]string{}
	}
	for _, c := range l {
		r.cookies[c.Name] = c.Value
	}
}

// ask says what answers at an address; nil when it is not an Enigma2 receiver with a web interface.
func ask(address, user, password string, ms int) *Receiver {
	r := &Receiver{Address: address, User: user, Password: password}
	a, err := fetch("GET", r.url("/web/about"), ms, r, "", 1<<18)
	if err != nil {
		return nil
	}
	if a.code == 401 {
		// anything may ask for a password; only an Enigma2 receiver also has the port of the streams
		if !openPort(r.host(), streamPort, time.Second) {
			return nil
		}
		r.locked = true
		return r
	}
	if a.code == 404 && r.screenAt(ms) {
		// the addresses for the applications of phones are switched off on it; its own pages still say that it is one of ours
		r.Name, r.Image, r.hdSatelit, r.hasScreen = "HD Satelit", "HD Satelit", true, true
		r.login(ms)
		return r
	}
	if a.code != 200 || !strings.Contains(a.text, "<e2about") {
		return nil
	}
	r.Name = between(a.text, "<e2model>", "</e2model>")
	r.hdSatelit = strings.Contains(a.text, ">HDSatelit<")
	r.Mac = strings.ToUpper(between(a.text, "<e2lanmac>", "</e2lanmac>"))
	if !r.hdSatelit {
		return r
	}
	v, _, _ := strings.Cut(between(a.text, "<e2imageversion>", "</e2imageversion>"), " ")
	r.Image = strings.TrimSpace("HD Satelit " + v)
	r.login(ms)
	r.hasScreen = r.screenAt(ms)
	return r
}

// login: the password of the web interface opens its pages with a cookie, not with the one of the applications.
func (r *Receiver) login(ms int) {
	if r.Password != "" {
		fetch("POST", r.url("/login"), ms, r, url.Values{"parola": {r.Password}}.Encode(), 4096)
	}
}

// screenAt: it has the page of its screen.
func (r *Receiver) screenAt(ms int) bool {
	s, err := fetch("GET", r.url("/ecran/ecran.js"), ms, r, "", 4096)
	return err == nil && s.code == 200 && strings.Contains(s.text, "/ecran")
}

func (r *Receiver) url(path string) string { return "http://" + r.Address + path }

func openPort(host, port string, limit time.Duration) bool {
	c, err := net.DialTimeout("tcp", net.JoinHostPort(host, port), limit)
	if err != nil {
		return false
	}
	c.Close()
	return true
}

func between(t, a, b string) string {
	_, t, ok := strings.Cut(t, a)
	if !ok {
		return ""
	}
	t, _, ok = strings.Cut(t, b)
	if !ok {
		return ""
	}
	return strings.TrimSpace(html.UnescapeString(t))
}

// what the receiver is doing, asked when a picture does not come
type receiverState struct {
	same   bool // it is on the frequency of the channel asked about, so the channel needs no tuner of its own
	signal int  // the quality of its signal in percentages; -1 = not said
}

var digits = regexp.MustCompile(`\d+`)

func (r *Receiver) state(ref string) receiverState {
	s := receiverState{signal: -1}
	a, err := fetch("GET", r.url("/api/statusinfo"), 5000, r, "", 1<<20)
	if err != nil || a.code != 200 {
		return s
	}
	var j struct {
		Ref string `json:"currservice_serviceref"`
	}
	if json.Unmarshal([]byte(a.text), &j) != nil {
		return s
	}
	s.same = frequency(j.Ref) == frequency(ref)
	if a, err = fetch("GET", r.url("/web/signal"), 5000, r, "", 1<<16); err == nil && a.code == 200 {
		if n, err := strconv.Atoi(digits.FindString(between(a.text, "<e2snr>", "</e2snr>"))); err == nil {
			s.signal = n
		}
	}
	return s
}

// frequency is the stream, the network and the place on the sky, or on the cable.
func frequency(ref string) string {
	f := strings.Split(ref, ":")
	if len(f) < 7 {
		return ref
	}
	return f[4] + ":" + f[5] + ":" + f[6]
}

// addressIn is an address of its own inside a reference: 4097:0:1:0:0:0:0:0:0:0:http%3a//server/stream:Name, or "".
func addressIn(ref string) string {
	f := strings.Split(ref, ":")
	if len(f) < 11 || !strings.Contains(strings.ToLower(f[10]), "%3a//") {
		return ""
	}
	a, err := url.PathUnescape(f[10])
	if err != nil {
		// a sign that is not an escape, inside the address of a provider: only the ones Enigma2 writes are put back
		a = strings.NewReplacer("%3a", ":", "%3A", ":", "%2f", "/", "%2F", "/").Replace(f[10])
	}
	return a
}

// inside: an address that means "this machine" to the receiver.
func inside(host string) bool {
	ip, err := netip.ParseAddr(host)
	return host == "localhost" || err == nil && (ip.IsLoopback() || ip.IsUnspecified())
}

// source is what the player opens for a channel; the headers are the ones written after # in the reference. ok is false for what cannot be
// shown here: a film on the disk of the receiver, a disc, an address that a program of the receiver opens (streamlink://...).
func (r *Receiver) source(ref string) (address string, headers map[string]string, own, ok bool) {
	a := addressIn(ref)
	if a == "" {
		if !strings.HasPrefix(ref, "1:0:") || strings.Contains(ref, ":/") {
			return "", nil, false, false
		}
		return "http://" + net.JoinHostPort(r.host(), streamPort) + "/" + strings.ReplaceAll(url.PathEscape(ref), "%3A", ":"), nil, false, true
	}
	l := strings.ToLower(a)
	if !strings.HasPrefix(l, "http://") && !strings.HasPrefix(l, "https://") {
		return "", nil, true, false
	}
	a, more, _ := strings.Cut(a, "#")
	if u, err := url.Parse(a); err == nil && inside(u.Hostname()) {
		// a program on the receiver serves it; "this machine" is the receiver, not this computer
		u.Host = net.JoinHostPort(r.host(), cmp.Or(u.Port(), "80"))
		a = u.String()
	}
	headers = map[string]string{}
	for _, h := range strings.Split(more, "&") {
		if n, v, found := strings.Cut(h, "="); found && !strings.ContainsAny(n+v, "\r\n") {
			if u, err := url.QueryUnescape(v); err == nil && !strings.ContainsAny(u, "\r\n") {
				v = u
			}
			headers[n] = v
		}
	}
	return a, headers, true, true
}
