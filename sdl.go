// Copyright (C) 2026 moneasoftware.com (Monea Eduard) & hdsatelit.com (HD Satelit)
// SPDX-License-Identifier: GPL-2.0-only

package main

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"unsafe"

	"github.com/ebitengine/purego"
)

// The few functions of SDL 3 and SDL_ttf 3 that are used, called without a C compiler, so that the program is built for every system from any
// of them. Everything here is called on the main thread only, but for wake.

var sdl struct {
	Init                         func(flags uint32) bool
	GetError                     func() string
	SetHint                      func(name, value string) bool
	SetAppMetadata               func(name, version, id string) bool
	CreateWindow                 func(title string, w, h int32, flags uint64) uintptr
	SetWindowIcon                func(window, surface uintptr) bool
	SetWindowTitle               func(window uintptr, title string) bool
	SetWindowMinimumSize         func(window uintptr, w, h int32) bool
	SetWindowFullscreen          func(window uintptr, on bool) bool
	GetWindowFlags               func(window uintptr) uint64
	GetWindowSize                func(window uintptr, w, h *int32) bool
	GetWindowProperties          func(window uintptr) uint32
	GetWindowPosition            func(window uintptr, x, y *int32) bool
	SetWindowPosition            func(window uintptr, x, y int32) bool
	SetWindowSize                func(window uintptr, w, h int32) bool
	ShowWindow                   func(window uintptr) bool
	MaximizeWindow               func(window uintptr) bool
	HideWindow                   func(window uintptr) bool
	RestoreWindow                func(window uintptr) bool
	DestroyWindow                func(window uintptr)
	GetDisplayForRect            func(r *rect) uint32
	GetDisplayBounds             func(display uint32, r *rect) bool
	GetDisplayUsableBounds       func(display uint32, r *rect) bool
	GetPrimaryDisplay            func() uint32
	GetPreferredLocales          func(count *int32) uintptr
	RaiseWindow                  func(window uintptr) bool
	StartTextInput               func(window uintptr) bool
	CreateRendererWithProperties func(props uint32) uintptr
	GetRendererName              func(renderer uintptr) string
	GetRendererProperties        func(renderer uintptr) uint32
	GetRenderOutputSize          func(renderer uintptr, w, h *int32) bool
	SetRenderVSync               func(renderer uintptr, vsync int32) bool
	CreateProperties             func() uint32
	SetPointerProperty           func(props uint32, name string, value uintptr) bool
	SetStringProperty            func(props uint32, name, value string) bool
	SetNumberProperty            func(props uint32, name string, value int64) bool
	GetPointerProperty           func(props uint32, name string, otherwise uintptr) uintptr
	GetNumberProperty            func(props uint32, name string, otherwise int64) int64
	DestroyProperties            func(props uint32)
	CreateTexture                func(renderer uintptr, format uint32, access, w, h int32) uintptr
	CreateTextureFromSurface     func(renderer, surface uintptr) uintptr
	GetTextureProperties         func(texture uintptr) uint32
	DestroyTexture               func(texture uintptr)
	UpdateTexture                func(texture uintptr, rect *rect, pixels unsafe.Pointer, pitch int32) bool
	SetTextureBlendMode          func(texture uintptr, mode uint32) bool
	SetTextureColorMod           func(texture uintptr, r, g, b uint8) bool
	SetRenderTarget              func(renderer, texture uintptr) bool
	SetRenderDrawColor           func(renderer uintptr, r, g, b, a uint8) bool
	SetRenderDrawBlendMode       func(renderer uintptr, mode uint32) bool
	RenderClear                  func(renderer uintptr) bool
	RenderFillRect               func(renderer uintptr, r *frect) bool
	RenderTexture                func(renderer, texture uintptr, from, to *frect) bool
	RenderReadPixels             func(renderer uintptr, r *rect) uintptr
	RenderPresent                func(renderer uintptr) bool
	FlushRenderer                func(renderer uintptr) bool
	ConvertSurface               func(surface uintptr, format uint32) uintptr
	CreateSurfaceFrom            func(w, h int32, format uint32, pixels unsafe.Pointer, pitch int32) uintptr
	DestroySurface               func(surface uintptr)
	WaitEventTimeout             func(event unsafe.Pointer, ms int32) bool
	PollEvent                    func(event unsafe.Pointer) bool
	PushEvent                    func(event unsafe.Pointer) bool
	OpenURL                      func(url string) bool
	SetClipboardText             func(text string) bool
	GetClipboardText             func() uintptr
	free                         func(p uintptr) `name:"SDL_free"`
	ShowCursor                   func() bool
	HideCursor                   func() bool
	DisableScreenSaver           func() bool
	EnableScreenSaver            func() bool
	IOFromConstMem               func(p unsafe.Pointer, size uint64) uintptr
	GLGetProcAddress             func(name string) uintptr          `name:"SDL_GL_GetProcAddress"`
	GLGetCurrentContext          func() uintptr                     `name:"SDL_GL_GetCurrentContext"`
	GLMakeCurrent                func(window, context uintptr) bool `name:"SDL_GL_MakeCurrent"`
	ShowSimpleMessageBox         func(flags uint32, title, text string, window uintptr) bool
	GetCurrentVideoDriver        func() string
}

var ttf struct {
	Init                 func() bool
	OpenFontIO           func(stream uintptr, close bool, size float32) uintptr
	SetFontSize          func(font uintptr, size float32) bool
	AddFallbackFont      func(font, fallback uintptr) bool
	SetFontDirection     func(font uintptr, direction uint32) bool
	SetFontWrapAlignment func(font uintptr, align int32)
	SetFontHinting       func(font uintptr, hinting int32)
	GetStringSize        func(font uintptr, text string, length uint64, w, h *int32) bool
	GetFontAscent        func(font uintptr) int32
	RenderTextBlended    func(font uintptr, text string, length uint64, color uint32) uintptr `name:"TTF_RenderText_Blended"`
	GetFontLineSkip      func(font uintptr) int32
}

type rect struct{ x, y, w, h int32 }
type frect struct{ x, y, w, h float32 }

func (r frect) has(x, y float32) bool { return x >= r.x && y >= r.y && x < r.x+r.w && y < r.y+r.h }

const (
	pixelsARGB32 = 0x16362004 // SDL_PIXELFORMAT_ARGB8888: B, G, R, A in memory
	pixelsXRGB32 = 0x16161804
	pixelsRGBA8  = 0x16762004 // SDL_PIXELFORMAT_ABGR8888: R, G, B, A in memory
	pixelsRGB24  = 0x17101803

	textureStatic, textureStreaming, textureTarget = 0, 1, 2

	blendNone, blendStraight, blendPremultiplied = 0, 1, 0x10

	windowFullscreen, windowHidden, windowMinimized     = 1, 8, 0x40
	windowResizable, windowMaximized, windowHighDensity = 0x20, 0x80, 0x2000
	windowOccluded                                      = 4

	eventQuit         = 0x100
	eventExposed      = 0x204
	eventPixelSize    = 0x207
	eventMinimized    = 0x209
	eventRestored     = 0x20b
	eventMouseLeave   = 0x20d
	eventFocusLost    = 0x20f
	eventClose        = 0x210
	eventKeyDown      = 0x300
	eventKeyUp        = 0x301
	eventTextInput    = 0x303
	eventMotion       = 0x400
	eventButtonDown   = 0x401
	eventButtonUp     = 0x402
	eventWheel        = 0x403
	eventTargetsReset = 0x2000
	eventDeviceReset  = 0x2001
	eventDeviceLost   = 0x2002
	eventWake         = 0x8000
)

// loadFunctions fills a structure of functions from a library, by the names of its fields.
func loadFunctions(h uintptr, prefix string, into []field) error {
	for _, f := range into {
		name := f.name
		if name == "" {
			name = prefix + f.field
		}
		p, err := symbol(h, name)
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		purego.RegisterFunc(f.to, p)
	}
	return nil
}

func loadLibrary(what, prefix string, into []field) error {
	var last error
	for _, n := range libraryNames(what) {
		h, err := openLibrary(n)
		if err == nil {
			return loadFunctions(h, prefix, into)
		}
		last = fmt.Errorf("%s: %w", n, err)
	}
	return last
}

func sdlError(what string) error { return fmt.Errorf("%s: %s", what, sdl.GetError()) }

// event is one SDL_Event, read by the places of its members (SDL_events.h).
type event [128]byte

func (e *event) kind() uint32             { return binary.LittleEndian.Uint32(e[0:]) }
func (e *event) u32(at int) uint32        { return binary.LittleEndian.Uint32(e[at:]) }
func (e *event) float(at int) float32     { return math.Float32frombits(e.u32(at)) }
func (e *event) key() uint32              { return e.u32(28) }
func (e *event) mod() uint16              { return binary.LittleEndian.Uint16(e[32:]) }
func (e *event) repeated() bool           { return e[37] != 0 }
func (e *event) button() uint8            { return e[24] }
func (e *event) clicks() uint8            { return e[26] }
func (e *event) buttonAt() (x, y float32) { return e.float(28), e.float(32) }
func (e *event) motionAt() (x, y float32) { return e.float(28), e.float(32) }
func (e *event) wheel() float32 {
	if e.u32(32) == 1 { // the system has the wheel turned the other way round
		return -e.float(28)
	}
	return e.float(28)
}
func (e *event) wheelAt() (x, y float32) { return e.float(36), e.float(40) }
func (e *event) text() string            { return cString(uintptr(binary.LittleEndian.Uint64(e[24:]))) }

func cString(p uintptr) string {
	if p == 0 {
		return ""
	}
	n := 0
	b := (*byte)(pointer(p))
	for *(*byte)(unsafe.Add(unsafe.Pointer(b), n)) != 0 {
		n++
	}
	return string(unsafe.Slice(b, n))
}

// wake makes the main thread look at what is waiting for it; from any goroutine.
func wake() {
	e := new(event)
	binary.LittleEndian.PutUint32(e[0:], eventWake)
	sdl.PushEvent(unsafe.Pointer(e))
	runtime.KeepAlive(e)
}

var folder string

// programFolder is where the program and its libraries lie.
func programFolder() string {
	if folder == "" {
		p, err := os.Executable()
		if err == nil {
			if q, err := filepath.EvalSymlinks(p); err == nil {
				p = q
			}
			folder = filepath.Dir(p)
		}
	}
	return folder
}

func pointer(p uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&p)) }

// localeAt is the language of one SDL_Locale of a list.
func localeAt(list uintptr, i int) string {
	l := *(*uintptr)(unsafe.Add(pointer(list), i*8))
	return cString(*(*uintptr)(pointer(l)))
}
