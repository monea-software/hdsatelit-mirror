// Copyright (C) 2026 moneasoftware.com (Monea Eduard) & hdsatelit.com (HD Satelit)
// SPDX-License-Identifier: GPL-2.0-only

package main

import "github.com/ebitengine/purego"

// FreeType leaves the drawing of a complicated sign (Chinese has them) with longjmp. On a Mac with an Apple processor longjmp then leaves the
// thread marked as if it were still inside the handler of a signal, and the next signal is taken on the stack the thread is on: Go sends signals
// to its own threads all the time, finds itself on the wrong stack and ends the program.

type signalStack struct {
	sp, size uintptr
	flags    int32
}

var signals struct {
	mask   func(how int32, new, old *uint32) int32
	stack  func(new, old *signalStack) int32
	back   func(context uintptr, style uint32, token uintptr) int32
	missed bool
}

// drawingLetters runs `draw`, which must not leave the main thread: signals wait meanwhile, and the mark is taken away before they come.
func drawingLetters(draw func()) {
	s := &signals
	if s.mask == nil && !s.missed {
		s.missed = true
		if h, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_NOW|purego.RTLD_GLOBAL); err == nil {
			mask, err1 := purego.Dlsym(h, "pthread_sigmask")
			stack, err2 := purego.Dlsym(h, "sigaltstack")
			back, err3 := purego.Dlsym(h, "__sigreturn")
			if err1 == nil && err2 == nil && err3 == nil {
				purego.RegisterFunc(&s.stack, stack)
				purego.RegisterFunc(&s.back, back)
				purego.RegisterFunc(&s.mask, mask)
			} else {
				note("signals: %v %v %v", err1, err2, err3)
			}
		}
	}
	if s.mask == nil {
		draw()
		return
	}
	all, before := new(uint32), new(uint32)
	*all = ^uint32(0)
	s.mask(3, all, before) // SIG_SETMASK
	draw()
	now := new(signalStack)
	if s.stack(nil, now); now.flags&1 != 0 { // SS_ONSTACK
		s.back(0, 0x80000000, 0) // UC_RESET_ALT_STACK: only the mark
		was := now.flags
		s.stack(nil, now)
		note("signals: stack marked %d after letters, now %d", was, now.flags)
	}
	s.mask(3, before, nil)
}
