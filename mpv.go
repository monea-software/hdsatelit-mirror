// Copyright (C) 2026 moneasoftware.com (Monea Eduard) & hdsatelit.com (HD Satelit)
// SPDX-License-Identifier: GPL-2.0-only

package main

import (
	"fmt"
	"runtime"
	"strconv"
	"strings"
	"unsafe"
)

// The few functions of libmpv (client.h, render.h) that are used.
var mpv struct {
	Create                         func() uintptr
	Initialize                     func(h uintptr) int32
	SetOptionString                func(h uintptr, name, value string) int32
	SetPropertyString              func(h uintptr, name, value string) int32
	GetPropertyString              func(h uintptr, name string) uintptr
	Command                        func(h uintptr, args unsafe.Pointer) int32
	ObserveProperty                func(h uintptr, id uint64, name string, format int32) int32
	RequestLogMessages             func(h uintptr, level string) int32
	WaitEvent                      func(h uintptr, seconds float64) unsafe.Pointer
	ErrorString                    func(code int32) string
	Free                           func(p uintptr)
	TerminateDestroy               func(h uintptr)
	ClientApiVersion               func() uint64
	RenderContextCreate            func(out *uintptr, h uintptr, params unsafe.Pointer) int32
	RenderContextSetUpdateCallback func(ctx, callback, data uintptr)
	RenderContextUpdate            func(ctx uintptr) uint64
	RenderContextRender            func(ctx uintptr, params unsafe.Pointer) int32
	RenderContextReportSwap        func(ctx uintptr)
	RenderContextFree              func(ctx uintptr)
}

const (
	mpvShutdown, mpvLog, mpvStartFile, mpvEndFile = 1, 2, 6, 7
	mpvFileLoaded, mpvPlaybackRestart             = 8, 21
	mpvPropertyChange                             = 22

	mpvEndEOF, mpvEndStop, mpvEndError = 0, 2, 4

	renderAPIType, renderGLInit, renderGLFBO, renderFlipY = 1, 2, 3, 4
	renderX11Display, renderWLDisplay                     = 8, 9
	renderBlock, renderSkip                               = 12, 13
	renderSWSize, renderSWFormat                          = 17, 18
	renderSWStride, renderSWPointer                       = 19, 20
	renderD3D11Init, renderD3D11FBO                       = 21, 22

	updateFrame = 1
)

// snake is the name of a function in the library: RenderContextCreate is mpv_render_context_create.
func snake(name string) string {
	var b strings.Builder
	for i, c := range name {
		if c >= 'A' && c <= 'Z' {
			if i > 0 {
				b.WriteByte('_')
			}
			c += 'a' - 'A'
		}
		b.WriteRune(c)
	}
	return b.String()
}

func loadMpv() error {
	l := fieldsOf(&mpv)
	for i := range l {
		l[i].name = "mpv_" + snake(l[i].field)
	}
	return loadLibrary("mpv", "", l)
}

func mpvError(what string, code int32) error {
	if code >= 0 {
		return nil
	}
	return fmt.Errorf("%s: %s", what, mpv.ErrorString(code))
}

// cBytes is a string for C, kept by the one who asks for it.
func cBytes(s string) *byte {
	b := append([]byte(s), 0)
	return &b[0]
}

func mpvCommand(h uintptr, args ...string) error {
	l := make([]*byte, len(args)+1)
	for i, a := range args {
		l[i] = cBytes(a)
	}
	code := mpv.Command(h, unsafe.Pointer(&l[0]))
	runtime.KeepAlive(l)
	return mpvError(args[0], code)
}

func mpvGet(h uintptr, name string) string {
	p := mpv.GetPropertyString(h, name)
	if p == 0 {
		return ""
	}
	s := cString(p)
	mpv.Free(p)
	return s
}

func mpvNumber(h uintptr, name string) (float64, bool) {
	v, err := strconv.ParseFloat(mpvGet(h, name), 64)
	return v, err == nil
}

// mpvEvent is a copy of what mpv_wait_event gives.
type mpvEvent struct {
	id     int32
	reason int32  // of the end of a file
	name   string // of a property, or the module of a line of the log
	text   string // the line
}

func mpvWait(h uintptr) mpvEvent {
	p := mpv.WaitEvent(h, -1)
	type raw struct {
		id, err int32
		user    uint64
		data    unsafe.Pointer
	}
	r := (*raw)(p)
	e := mpvEvent{id: r.id}
	if r.data == nil {
		return e
	}
	switch r.id {
	case mpvEndFile:
		e.reason = *(*int32)(r.data)
	case mpvLog:
		l := (*[3]uintptr)(r.data)
		e.name, e.text = cString(l[0]), strings.TrimSpace(cString(l[2]))
	case mpvPropertyChange:
		e.name = cString(*(*uintptr)(r.data))
	}
	return e
}

// renderParam is mpv_render_param.
type renderParam struct {
	kind int32
	_    int32
	data unsafe.Pointer
}
