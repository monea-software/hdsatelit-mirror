// Copyright (C) 2026 moneasoftware.com (Monea Eduard) & hdsatelit.com (HD Satelit)
// SPDX-License-Identifier: GPL-2.0-only

package main

import (
	"encoding/binary"
	"net"
	"net/netip"
	"slices"
	"sort"
	"sync"
	"time"
)

// The receivers of the house are found by asking every address of the local network on port 80. Nothing is opened for others to connect to,
// so no firewall asks anything, and no name service is needed, which many routers do not let through.

const searchers = 160

var onlyThese []string // --search: these addresses instead of the network, for the tests

// neighbours are the addresses of the networks of this computer, the one it goes to the internet through first; at most 1022 for a network, the
// nearest ones first.
func neighbours() [][]string {
	if len(onlyThese) > 0 {
		return [][]string{onlyThese}
	}
	var l [][]string
	seen := map[uint32]bool{}
	for _, p := range ownNetworks() {
		l = append(l, around(p, seen))
	}
	return l
}

// theHouse searches the networks of this computer. A computer has often more of them (virtual machines, a VPN): when the first one has an
// HD Satelit receiver, the others are not searched, unless all = every one is wanted.
func theHouse(all bool, found func(*Receiver)) []*Receiver {
	var l []*Receiver
	networks := neighbours()
	if all && len(networks) > 1 {
		networks = [][]string{slices.Concat(networks...)}
	}
	for _, n := range networks {
		l = append(l, search(n, found)...)
		if slices.ContainsFunc(l, (*Receiver).ours) {
			break
		}
	}
	return l
}

func ownNetworks() []netip.Prefix {
	var first, rest []netip.Prefix
	way := ownAddress()
	cards, err := net.Interfaces()
	if err != nil {
		return nil
	}
	for _, c := range cards {
		if c.Flags&net.FlagUp == 0 || c.Flags&net.FlagLoopback != 0 {
			continue
		}
		l, err := c.Addrs()
		if err != nil {
			continue
		}
		for _, a := range l {
			p, err := netip.ParsePrefix(a.String())
			if err != nil || !p.Addr().Is4() || !p.Addr().IsPrivate() {
				continue
			}
			if p.Addr() == way {
				first = append(first, p)
			} else {
				rest = append(rest, p)
			}
		}
	}
	return append(first, rest...)
}

// ownAddress is the address of this computer on the way to the internet; nothing is sent.
func ownAddress() netip.Addr {
	c, err := net.Dial("udp4", "192.0.2.1:9")
	if err != nil {
		return netip.Addr{}
	}
	defer c.Close()
	a, _ := netip.ParseAddrPort(c.LocalAddr().String())
	return a.Addr()
}

func around(p netip.Prefix, seen map[uint32]bool) []string {
	bits := min(max(p.Bits(), 22), 30)
	b := p.Addr().As4()
	own := binary.BigEndian.Uint32(b[:])
	mask := ^uint32(0) << (32 - bits)
	first, last := own&mask, own|^mask
	var l []string
	for i := uint32(1); i < last-first; i++ {
		for _, x := range [2]uint32{own - i, own + i} {
			if x > first && x < last && !seen[x] {
				seen[x] = true
				binary.BigEndian.PutUint32(b[:], x)
				l = append(l, netip.AddrFrom4(b).String())
			}
		}
	}
	return l
}

// search asks once, quickly; when no HD Satelit receiver has answered, once more, patiently: a busy computer or a receiver that is only
// starting may need longer than the quick look gives them.
func search(addresses []string, found func(*Receiver)) []*Receiver {
	all := searchOnce(addresses, 800*time.Millisecond, nil, found)
	for _, r := range all {
		if r.ours() {
			return all
		}
	}
	return searchOnce(addresses, 2500*time.Millisecond, all, found)
}

// searchOnce takes a few seconds. The ones with the HD Satelit image come first; a receiver with cable and Wi-Fi answers twice and counts once.
// found, when not nil, is told of each one when it is found, on a goroutine of the search.
func searchOnce(addresses []string, patience time.Duration, all []*Receiver, found func(*Receiver)) []*Receiver {
	var (
		mu   sync.Mutex
		wait sync.WaitGroup
	)
	work := make(chan string)
	for range searchers {
		wait.Go(func() {
			for address := range work {
				ip, port, err := net.SplitHostPort(address)
				if err != nil {
					ip, port = address, "80"
				}
				if !openPort(ip, port, patience) {
					continue
				}
				r := ask(address, "", "", 4000)
				if r == nil {
					continue
				}
				mu.Lock()
				again := false
				for _, x := range all {
					again = again || r.Address == x.Address || r.Mac != "" && r.Mac == x.Mac
				}
				if !again {
					all = append(all, r)
				}
				mu.Unlock()
				if !again && found != nil {
					found(r)
				}
			}
		})
	}
	for _, ip := range addresses {
		work <- ip
	}
	close(work)
	wait.Wait()
	sort.SliceStable(all, func(i, j int) bool {
		a, b := all[i], all[j]
		if a.hdSatelit != b.hdSatelit {
			return a.hdSatelit
		}
		if a.locked != b.locked {
			return b.locked
		}
		x, errX := netip.ParseAddr(a.host())
		y, errY := netip.ParseAddr(b.host())
		return errX == nil && errY == nil && x.Less(y)
	})
	return all
}
