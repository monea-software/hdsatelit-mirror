// Copyright (C) 2026 moneasoftware.com (Monea Eduard) & hdsatelit.com (HD Satelit)
// SPDX-License-Identifier: GPL-2.0-only

package main

import (
	"runtime"
	"syscall"
	"testing"
	"unsafe"
)

// a device of Direct3D that only answers: enough for newTwoStates and swap
type fakeCOM struct {
	table *[140]uintptr
	calls [140]uintptr
	state uintptr
	level uint32 // the feature level it was asked for
}

func newFakeCOM() *fakeCOM {
	f := &fakeCOM{state: 0x5151, table: new([140]uintptr)}
	me := uintptr(unsafe.Pointer(f))
	write := func(at, v uintptr) uintptr { *(*uintptr)(pointer(at)) = v; return 0 }
	f.table[comQueryInterface] = syscall.NewCallback(func(this, iid, out uintptr) uintptr { return write(out, me) })
	f.table[comRelease] = syscall.NewCallback(func(this uintptr) uintptr { return 0 })
	f.table[deviceFeatureLevel] = syscall.NewCallback(func(this uintptr) uintptr { return 0xb100 })
	f.table[device1ImmediateContext] = syscall.NewCallback(func(this, out uintptr) uintptr { return write(out, me) })
	f.table[device1CreateContextState] = syscall.NewCallback(func(this, flags, levels, n, sdk, iid, chosen, out uintptr) uintptr {
		f.level = *(*uint32)(pointer(levels))
		return write(out, 0x7171)
	})
	f.table[context1SwapState] = syscall.NewCallback(func(this, state, out uintptr) uintptr { return write(out, f.state) })
	return f
}

//go:noinline
func deeper(n int, f func()) byte {
	var room [64]byte
	if n == 0 {
		f()
		return 0
	}
	room[n%64] = byte(n)
	return deeper(n-1, f) + room[(n+1)%64]
}

// TestStackMoves makes the two states at many depths of new goroutines, whose small stacks have to grow, and so to move, somewhere on the way: what
// Direct3D writes has to arrive all the same.
func TestStackMoves(t *testing.T) {
	f := newFakeCOM()
	bad := 0
	for round := range 40 {
		for depth := range 120 {
			done := make(chan bool)
			go func() {
				defer func() {
					if recover() != nil {
						done <- false
					}
				}()
				ok := false
				deeper(depth, func() {
					f.level = 0
					s, err := newTwoStates(uintptr(unsafe.Pointer(f)))
					ok = err == nil && s.context == uintptr(unsafe.Pointer(f)) && s.mine == 0x7171 && f.level == 0xb100
				})
				done <- ok
			}()
			if !<-done {
				bad++
			}
			if round%8 == 0 {
				runtime.GC()
			}
		}
	}
	runtime.KeepAlive(f)
	if bad > 0 {
		t.Errorf("%d of %d", bad, 40*120)
	}
}
