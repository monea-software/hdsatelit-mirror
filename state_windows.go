// Copyright (C) 2026 moneasoftware.com (Monea Eduard) & hdsatelit.com (HD Satelit)
// SPDX-License-Identifier: GPL-2.0-only

package main

import (
	"fmt"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// mpv and SDL draw with the same Direct3D 11 context. mpv leaves its own state in it, and SDL sets a part of its state (the vertex shader, the
// layout of the vertices) only once, at the start: after a frame of mpv nothing of ours would be drawn. So each has a state of its own, and
// they are changed one for the other around every frame (ID3D11DeviceContext1::SwapDeviceContextState).
type twoStates struct {
	context, mine, other uintptr

	device uintptr // the device, as ID3D11Device1
	level  uint32
}

// the places of the functions in the tables of the interfaces (d3d11_1.h)
const (
	comQueryInterface, comRelease                      = 0, 2
	deviceFeatureLevel                                 = 37
	device1ImmediateContext, device1CreateContextState = 43, 47
	context1SwapState                                  = 131
)

var iidDevice1 = windows.GUID{Data1: 0xa04bfb29, Data2: 0x08ef, Data3: 0x43d6, Data4: [8]byte{0xa4, 0x9c, 0xa9, 0xbd, 0xbd, 0xcb, 0xe6, 0x86}}

// com calls a function of an interface. An address given to it as a number must be of something in the heap: Go does not count a number as a
// pointer, and may move the stack of a goroutine, with the variables on it, at any call.
func com(object uintptr, place int, args ...uintptr) uintptr {
	table := *(*uintptr)(pointer(object))
	f := *(*uintptr)(unsafe.Add(pointer(table), place*8))
	r, _, _ := syscall.SyscallN(f, append([]uintptr{object}, args...)...)
	return r
}

func newTwoStates(device uintptr) (*twoStates, error) {
	s := new(twoStates) // in the heap: it is given back to the caller
	if r := com(device, comQueryInterface, uintptr(unsafe.Pointer(&iidDevice1)), uintptr(unsafe.Pointer(&s.device))); int32(r) < 0 || s.device == 0 {
		return nil, fmt.Errorf("Direct3D 11.1: %#x", uint32(r))
	}
	defer com(s.device, comRelease)
	com(s.device, device1ImmediateContext, uintptr(unsafe.Pointer(&s.context)))
	s.level = uint32(com(s.device, deviceFeatureLevel))
	if r := com(s.device, device1CreateContextState, 0, uintptr(unsafe.Pointer(&s.level)), 1, 7, uintptr(unsafe.Pointer(&iidDevice1)), 0, uintptr(unsafe.Pointer(&s.mine))); int32(r) < 0 {
		com(s.context, comRelease)
		return nil, fmt.Errorf("a second state of Direct3D: %#x", uint32(r))
	}
	return s, nil
}

// swap puts the state of mpv in the place of the one of SDL, and back at the next call.
func (s *twoStates) swap() {
	if s == nil {
		return
	}
	s.other = 0
	com(s.context, context1SwapState, s.mine, uintptr(unsafe.Pointer(&s.other)))
	com(s.mine, comRelease)
	s.mine = s.other
}
