// Copyright (C) 2026 moneasoftware.com (Monea Eduard) & hdsatelit.com (HD Satelit)
// SPDX-License-Identifier: GPL-2.0-only

package main

import (
	"fmt"
	"unsafe"

	"github.com/ebitengine/purego"
)

// WHAT THE LIBRARIES DO WITH THE SIGNALS, for the journal: the ones of Go must be taken on the stack made for them.

var signalCalls struct {
	action func(sig int32, new, old unsafe.Pointer) int32
	stack  func(new, old unsafe.Pointer) int32
	was    string
}

func signalState(step string) {
	c := &signalCalls
	if c.action == nil {
		h, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			return
		}
		purego.RegisterLibFunc(&c.action, h, "sigaction")
		purego.RegisterLibFunc(&c.stack, h, "sigaltstack")
	}
	type action struct {
		handler uintptr
		mask    uint32
		flags   int32
	}
	type stack struct {
		sp, size uintptr
		flags    int32
	}
	s := new(stack)
	c.stack(nil, unsafe.Pointer(s))
	now := fmt.Sprintf("stack %#x+%#x flags %d;", s.sp, s.size, s.flags)
	for i := int32(1); i < 32; i++ {
		a := new(action)
		if c.action(i, nil, unsafe.Pointer(a)) == 0 && a.handler > 1 {
			now += fmt.Sprintf(" %d:%#x/%#x", i, a.handler&0xffffff, a.flags)
		}
	}
	if now != c.was {
		note("signals after %s: %s", step, now)
		c.was = now
	}
}
