// Copyright (C) 2026 moneasoftware.com (Monea Eduard) & hdsatelit.com (HD Satelit)
// SPDX-License-Identifier: GPL-2.0-only

package main

import (
	"errors"
	"fmt"
	"runtime"
	"unsafe"

	"github.com/ebitengine/purego"
)

// THE PICTURE: mpv decodes the stream on the graphics card and draws it into a texture of ours, which goes under the menus of the receiver.
// On Windows both use Direct3D 11 and nothing is copied; on Linux and on a Mac, OpenGL. Where neither works (a virtual machine), mpv draws
// in memory and the texture is filled from there.

type picture struct {
	renderer uintptr
	kind     string // "d3d11", "opengl" or "sw"
	ctx      uintptr
	tex      uintptr
	w, h     int32
	states   *twoStates
	drawn    bool // something of the present channel is in the texture

	fbo   uint32
	d3d   [1]uintptr // mpv_d3d11_fbo and mpv_d3d11_init_params have the same shape
	gl    struct{ fbo, w, h, format int32 }
	pix   []byte
	size  [2]int32
	pitch uint64
	flag  int32
	param [8]renderParam
}

var glf struct {
	GenFramebuffers        func(n int32, ids *uint32)
	BindFramebuffer        func(target, id uint32)
	FramebufferTexture2D   func(target, attachment, texTarget, tex uint32, level int32)
	CheckFramebufferStatus func(target uint32) uint32
}

const (
	glFramebuffer, glColorAttachment0, glFramebufferComplete = 0x8D40, 0x8CE0, 0x8CD5
	glRGBA8                                                  = 0x8058
)

var glAddress uintptr

// newPicture ties mpv to the renderer of the window; `updated` is called, on any thread, when there is a new frame.
func newPicture(renderer, window, player uintptr, updated func()) (*picture, error) {
	p := &picture{renderer: renderer}
	props := sdl.GetRendererProperties(renderer)
	var why error
	switch sdl.GetRendererName(renderer) {
	case "direct3d11":
		p.d3d[0] = sdl.GetPointerProperty(props, "SDL.renderer.d3d11.device", 0)
		if p.states, why = newTwoStates(p.d3d[0]); why == nil {
			why = p.create(player, "d3d11", renderParam{kind: renderD3D11Init, data: unsafe.Pointer(&p.d3d)})
		}
	case "opengl":
		if glAddress == 0 {
			glAddress = purego.NewCallback(func(_, name uintptr) uintptr { return sdl.GLGetProcAddress(cString(name)) })
		}
		init := &[2]uintptr{glAddress, 0}
		l := []renderParam{{kind: renderGLInit, data: unsafe.Pointer(init)}}
		w := sdl.GetWindowProperties(window)
		if d := sdl.GetPointerProperty(w, "SDL.window.wayland.display", 0); d != 0 {
			l = append(l, renderParam{kind: renderWLDisplay, data: pointer(d)})
		} else if d := sdl.GetPointerProperty(w, "SDL.window.x11.display", 0); d != 0 {
			l = append(l, renderParam{kind: renderX11Display, data: pointer(d)})
		}
		if why = loadGL(); why == nil {
			why = p.create(player, "opengl", l...)
		}
		runtime.KeepAlive(init)
	default:
		why = errors.New("no way to share a texture with this renderer")
	}
	if why != nil {
		if err := p.create(player, "sw"); err != nil {
			return nil, fmt.Errorf("%v; %w", why, err)
		}
		note("the picture goes through memory: %v", why)
	}
	mpv.RenderContextSetUpdateCallback(p.ctx, purego.NewCallback(func(uintptr) uintptr { updated(); return 0 }), 0)
	return p, nil
}

func loadGL() error {
	for _, f := range fieldsOf(&glf) {
		a := sdl.GLGetProcAddress("gl" + f.field)
		if a == 0 {
			return fmt.Errorf("OpenGL without gl%s", f.field)
		}
		purego.RegisterFunc(f.to, a)
	}
	return nil
}

func (p *picture) create(player uintptr, api string, more ...renderParam) error {
	name := cBytes(api)
	l := append([]renderParam{{kind: renderAPIType, data: unsafe.Pointer(name)}}, more...)
	l = append(l, renderParam{})
	sdl.FlushRenderer(p.renderer)
	p.states.swap()
	code := mpv.RenderContextCreate(&p.ctx, player, unsafe.Pointer(&l[0]))
	p.states.swap()
	runtime.KeepAlive(l)
	runtime.KeepAlive(name)
	if code < 0 {
		p.ctx = 0
		return mpvError(api, code)
	}
	p.kind = api
	return nil
}

// resize makes the texture as large as the screen of the receiver is in the window.
func (p *picture) resize(w, h int32) error {
	if w == p.w && h == p.h && p.tex != 0 {
		return nil
	}
	if p.tex != 0 {
		sdl.DestroyTexture(p.tex)
	}
	access, format := int32(textureTarget), uint32(pixelsARGB32)
	if p.kind == "sw" {
		access, format = textureStreaming, pixelsXRGB32
	}
	p.w, p.h, p.drawn = w, h, false
	p.tex = sdl.CreateTexture(p.renderer, format, access, w, h)
	if p.tex == 0 {
		return sdlError("the texture of the picture")
	}
	sdl.SetTextureBlendMode(p.tex, blendNone)
	props := sdl.GetTextureProperties(p.tex)
	switch p.kind {
	case "d3d11":
		p.d3d[0] = sdl.GetPointerProperty(props, "SDL.texture.d3d11.texture", 0)
	case "opengl":
		if p.fbo == 0 {
			glf.GenFramebuffers(1, &p.fbo)
		}
		sdl.FlushRenderer(p.renderer)
		glf.BindFramebuffer(glFramebuffer, p.fbo)
		glf.FramebufferTexture2D(glFramebuffer, glColorAttachment0, uint32(sdl.GetNumberProperty(props, "SDL.texture.opengl.target", 0x0DE1)),
			uint32(sdl.GetNumberProperty(props, "SDL.texture.opengl.texture", 0)), 0)
		s := glf.CheckFramebufferStatus(glFramebuffer)
		glf.BindFramebuffer(glFramebuffer, 0)
		if s != glFramebufferComplete {
			return fmt.Errorf("the texture of the picture cannot be drawn into: %#x", s)
		}
		p.gl.fbo, p.gl.w, p.gl.h, p.gl.format = int32(p.fbo), w, h, glRGBA8
	case "sw":
		p.pitch = uint64((w*4 + 63) &^ 63)
		p.pix = make([]byte, int(p.pitch)*int(h)+64)
		p.size = [2]int32{w, h}
	}
	return nil
}

var swFormat = cBytes("bgr0")

// draw puts the frame of now into the texture; hidden = the window cannot be seen, and the frame is only passed over.
func (p *picture) draw(hidden bool) error {
	p.flag = 0
	n := 0
	add := func(kind int32, data unsafe.Pointer) { p.param[n] = renderParam{kind: kind, data: data}; n++ }
	switch p.kind {
	case "d3d11":
		add(renderD3D11FBO, unsafe.Pointer(&p.d3d))
	case "opengl":
		add(renderGLFBO, unsafe.Pointer(&p.gl))
	case "sw":
		add(renderSWSize, unsafe.Pointer(&p.size))
		add(renderSWFormat, unsafe.Pointer(swFormat))
		add(renderSWStride, unsafe.Pointer(&p.pitch))
		add(renderSWPointer, unsafe.Pointer(&p.pix[0]))
	}
	add(renderBlock, unsafe.Pointer(&p.flag))
	one := int32(1)
	if hidden {
		add(renderSkip, unsafe.Pointer(&one))
	}
	add(0, nil)
	if p.kind != "sw" {
		sdl.FlushRenderer(p.renderer)
	}
	p.states.swap()
	code := mpv.RenderContextRender(p.ctx, unsafe.Pointer(&p.param))
	p.states.swap()
	runtime.KeepAlive(p)
	if p.kind != "sw" {
		sdl.FlushRenderer(p.renderer)
	} else if !hidden && code >= 0 {
		sdl.UpdateTexture(p.tex, nil, unsafe.Pointer(&p.pix[0]), int32(p.pitch))
	}
	return mpvError("a frame", code)
}

func (p *picture) close() {
	if p != nil && p.ctx != 0 {
		mpv.RenderContextFree(p.ctx)
		p.ctx = 0
	}
}
