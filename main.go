// Copyright (C) 2026 moneasoftware.com (Monea Eduard) & hdsatelit.com (HD Satelit)
// SPDX-License-Identifier: GPL-2.0-only

// HD Satelit Mirror for computers: the screen of an HD Satelit receiver of the house, with its menus, in a window.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
	"unsafe"
)

var verbose bool

var started = time.Now()

// what another start of the program, or its installer, asks for
var onAnother, onLeave = func() {}, func() {}

// letGo: this start is ending; a new one opened now is not to be sent back to it
var letGo = func() {}

var journal struct {
	sync.Mutex
	f *os.File
}

// note writes a line in the journal of this start, for whoever looks for what went wrong; the start before is kept beside it.
func note(format string, l ...any) {
	journal.Lock()
	defer journal.Unlock()
	t := time.Now().Format("15:04:05.000 ") + fmt.Sprintf(format, l...)
	if journal.f != nil {
		if n, err := journal.f.Seek(0, 1); err == nil && n < 2<<20 {
			fmt.Fprintln(journal.f, t)
		}
	}
	if verbose {
		fmt.Fprintln(os.Stderr, t)
	}
}

func openJournal() {
	p := filepath.Join(settingsFolder(), "journal.txt")
	os.MkdirAll(filepath.Dir(p), 0o755)
	os.Rename(p, filepath.Join(filepath.Dir(p), "journal-before.txt"))
	journal.f, _ = os.Create(p)
	note("%s %s, %s %s", appName, version, runtime.GOOS, runtime.GOARCH)
}

// windows and their events belong to the first thread; only here is it certain that main keeps it
func init() { runtime.LockOSThread() }

func main() {
	var (
		address  = flag.String("address", "", "the receiver to be opened, instead of the one of last time")
		lang     = flag.String("language", "", "the language of the texts, instead of the one of the computer")
		probing  = flag.Bool("probe", false, "take orders from the standard input, for the tests")
		show     = flag.Bool("version", false, "say the version and leave")
		find     = flag.Bool("find", false, "say which receivers there are in the house and leave; none of them is opened")
		renderer = flag.String("renderer", "", "direct3d11, opengl or software, instead of the one that fits")
		among    = flag.String("search", "", "addresses to be searched, with commas, instead of the network, for the tests")
		options  = flag.String("mpv", "", "options for the player: name=value,name=value")
	)
	flag.BoolVar(&verbose, "verbose", false, "write the journal on the screen too")
	flag.Parse()
	if *show {
		fmt.Println(appName, version)
		return
	}
	if *among != "" {
		onlyThese = strings.Split(*among, ",")
	}
	if *find {
		t := time.Now()
		all := theHouse(false, nil)
		fmt.Printf("%d networks, %d receivers, %.1f s\n", len(neighbours()), len(all), time.Since(t).Seconds())
		for _, r := range all {
			fmt.Printf("%s\tHD Satelit: %v\tits screen: %v\tasks for a password: %v\n", r.title(), r.hdSatelit, r.hasScreen, r.locked)
		}
		return
	}
	// what is needed to say anything at all
	if err := loadLibrary("sdl", "SDL_", fieldsOf(&sdl)); err != nil {
		lastWords(err)
	}
	chooseLanguage(append([]string{*lang}, systemLanguages()...))
	if !*probing && !alone() {
		return // the window of the one that already runs has come to the front
	}
	openJournal()
	if err := start(*address, *renderer, *options, *probing); err != nil {
		note("%v", err)
		if *probing {
			fmt.Println("the program does not start:", err)
			os.Exit(1)
		}
		sdl.ShowSimpleMessageBox(0x10, appName, tr("does_not_start")+"\n\n"+err.Error()+"\n\n"+pageHome, 0)
		os.Exit(1)
	}
}

func start(address, renderer, options string, probing bool) error {
	for _, l := range []struct {
		name, prefix string
		into         []field
	}{{"ttf", "TTF_", fieldsOf(&ttf)}} {
		if err := loadLibrary(l.name, l.prefix, l.into); err != nil {
			return err
		}
	}
	sdl.SetAppMetadata(appName, version, "com.hdsatelit.mirror")
	sdl.SetHint("SDL_APP_ID", "com.hdsatelit.mirror")
	sdl.SetHint("SDL_RENDER_DIRECT3D_THREADSAFE", "1") // mpv decodes on the same device, from its own thread
	if runtime.GOOS == "linux" {
		sdl.SetHint("SDL_VIDEO_FORCE_EGL", "1") // decoding on the graphics card (VAAPI) needs it
	}
	sdl.SetHint("SDL_VIDEO_MINIMIZE_ON_FOCUS_LOSS", "0")
	sdl.SetHint("SDL_MOUSE_FOCUS_CLICKTHROUGH", "0")
	sdl.SetHint("SDL_QUIT_ON_LAST_WINDOW_CLOSE", "1")
	if !sdl.Init(0x20) { // video; the sound is opened by mpv
		return sdlError("SDL")
	}
	if !ttf.Init() {
		return sdlError("SDL_ttf")
	}
	a := &app{kept: readSettings()}
	if address != "" {
		a.kept.Receiver = nil
	}
	if err := a.createWindow(renderer); err != nil {
		return err
	}
	a.open()
	a.draw()
	sdl.EnableScreenSaver() // SDL keeps the screen of the computer on from its start; here only while something plays (times)
	// the player is large: while it is loaded the window is already there, and the receiver is already asked for
	go func() {
		p, err := loadPlayer(a, options)
		a.later(func() { a.playerReady(p, err) })
	}()
	if probing {
		go a.probe(os.Stdin)
	}
	onAnother = func() { a.later(a.toFront) }
	onLeave = func() { a.later(func() { a.quit = true }) }
	if address != "" {
		a.ask(address, "", "")
	} else {
		a.begin()
	}
	a.loop()
	a.turn.Add(1)
	a.savePlace()
	// closed is closed: the window goes at once, and whatever the libraries still have to do, nothing stays behind in the background. SDL_Quit is
	// not called: it would unload Direct3D while a thread of the graphics driver still runs in it (0xC0000005); the system takes everything back
	letGo()
	sdl.HideWindow(a.window)
	time.AfterFunc(5*time.Second, func() { os.Exit(0) })
	a.close()
	if a.again && time.Since(started) > time.Minute {
		// the graphics card was taken away (its driver was updated): everything that was on it is lost, so the program opens once more
		if p, err := os.Executable(); err == nil {
			note("opened again: %v", exec.Command(p, os.Args[1:]...).Start())
		}
	}
	a.pic.close()
	a.player.close()
	return a.failed
}

func loadPlayer(a *app, options string) (*player, error) {
	if err := loadMpv(); err != nil {
		return nil, err
	}
	more := map[string]string{}
	for _, o := range strings.Split(options, ",") {
		if n, v, ok := strings.Cut(o, "="); ok {
			more[n] = v
		}
	}
	return newPlayer(a.later, more)
}

func (a *app) playerReady(p *player, err error) {
	if err == nil {
		p.tell, p.say = a.played, func(t string) { a.line = t; a.dirty = true }
		p.volume(a.kept.Volume)
		a.pic, err = newPicture(a.renderer, a.window, p.h, a.newFrame)
	}
	if err != nil {
		a.failed, a.quit = err, true
		return
	}
	a.player = p
	note("window %s, renderer %s, picture %s, language %s", sdl.GetCurrentVideoDriver(), sdl.GetRendererName(a.renderer), a.pic.kind, language)
	if a.on && a.asleep != 1 {
		a.playService()
	}
}

func (a *app) createWindow(renderer string) error {
	w, h := int32(1280), int32(720)
	if a.kept.Place[2] >= 320 && a.kept.Place[3] >= 180 {
		w, h = int32(a.kept.Place[2]), int32(a.kept.Place[3])
	}
	w, h = a.fitting(w, h)
	names := []string{"opengl", ""}
	if runtime.GOOS == "windows" {
		names = []string{"direct3d11", "opengl", ""}
	}
	if renderer != "" {
		names = []string{renderer}
	}
	why := errors.New("no renderer")
	for _, n := range names {
		flags := uint64(windowResizable | windowHighDensity | windowHidden)
		if n == "opengl" {
			flags |= 2
		}
		a.window = sdl.CreateWindow(appName, w, h, flags)
		if a.window == 0 {
			why = sdlError("the window")
			continue
		}
		p := sdl.CreateProperties()
		if n != "" {
			sdl.SetStringProperty(p, "SDL.renderer.create.name", n)
		}
		sdl.SetPointerProperty(p, "SDL.renderer.create.window", a.window)
		sdl.SetNumberProperty(p, "SDL.renderer.create.present_vsync", 1)
		a.renderer = sdl.CreateRendererWithProperties(p)
		sdl.DestroyProperties(p)
		if a.renderer != 0 {
			break
		}
		why = sdlError("renderer " + n)
		note("%v", why)
		sdl.DestroyWindow(a.window)
	}
	if a.renderer == 0 {
		return why
	}
	sdl.SetWindowMinimumSize(a.window, 480, 270)
	withSurface(iconFile, func(icon uintptr) { sdl.SetWindowIcon(a.window, icon) })
	if a.kept.Place[2] > 0 && a.onScreen(a.kept.Place) {
		sdl.SetWindowPosition(a.window, int32(a.kept.Place[0]), int32(a.kept.Place[1]))
	}
	if a.kept.Largest {
		sdl.MaximizeWindow(a.window)
	}
	if a.kept.Full {
		a.full = true
		sdl.SetWindowFullscreen(a.window, true)
	}
	a.measure()
	// the colour of the program from the first moment, not a white window
	a.fill(frect{0, 0, float32(a.width), float32(a.height)}, colorBack)
	sdl.ShowWindow(a.window)
	a.measure() // the system may have made it smaller
	sdl.RenderPresent(a.renderer)
	sdl.StartTextInput(a.window)
	return nil
}

// fitting makes the size that is asked for smaller where the screen, without its bars and the title of the window, has no room for it.
func (a *app) fitting(w, h int32) (int32, int32) {
	display := sdl.GetPrimaryDisplay()
	if p := a.kept.Place; p[2] > 0 && a.onScreen(p) {
		display = sdl.GetDisplayForRect(&rect{int32(p[0]), int32(p[1]), int32(p[2]), int32(p[3])})
	}
	var room rect
	if !sdl.GetDisplayUsableBounds(display, &room) || room.w < 320 || room.h < 240 {
		return w, h
	}
	k := min(1, float64(room.w)/float64(w), float64(room.h-48)/float64(h))
	return int32(float64(w) * k), int32(float64(h) * k)
}

// onScreen: the place of last time may be on a screen that is not there any more.
func (a *app) onScreen(p [4]int) bool {
	r := rect{int32(p[0]) + int32(p[2])/2 - 20, int32(p[1]) + 10, 40, 20}
	return sdl.GetDisplayForRect(&r) != 0 && func() bool {
		var b rect
		return sdl.GetDisplayBounds(sdl.GetDisplayForRect(&r), &b) && r.x >= b.x && r.y >= b.y && r.x+r.w <= b.x+b.w && r.y+r.h <= b.y+b.h
	}()
}

func (a *app) savePlace() {
	f := sdl.GetWindowFlags(a.window)
	if f&(windowFullscreen|windowMinimized) != 0 {
		return
	}
	a.kept.Largest = f&windowMaximized != 0
	if a.kept.Largest {
		a.kept.save()
		return
	}
	var x, y, w, h int32
	sdl.GetWindowPosition(a.window, &x, &y)
	sdl.GetWindowSize(a.window, &w, &h)
	a.kept.Place = [4]int{int(x), int(y), int(w), int(h)}
	a.kept.save()
}

func (a *app) toFront() {
	if sdl.GetWindowFlags(a.window)&windowMinimized != 0 {
		sdl.RestoreWindow(a.window)
	}
	sdl.RaiseWindow(a.window)
}

func (a *app) measure() {
	if a.takeSize() {
		a.dirty = true
	}
}

func (a *app) takeSize() bool {
	var w, h int32
	sdl.GetRenderOutputSize(a.renderer, &w, &h)
	if w < 1 || h < 1 {
		return false
	}
	if w != a.width || h != a.height {
		if runtime.GOOS == "darwin" {
			// SDL tells OpenGL about the new size only when the next picture is shown. On a Mac without a graphics card of its own what is drawn before
			// that goes past the end of the memory of the window; made current again, it is told now
			if c := sdl.GLGetCurrentContext(); c != 0 {
				sdl.GLMakeCurrent(a.window, 0)
				sdl.GLMakeCurrent(a.window, c)
			}
		}
		a.width, a.height = w, h
		a.unit = max(0.6, min(float32(w)/960, float32(h)/540))
		if a.text != nil {
			a.text.forget(true)
		}
	}
	return true
}

// newFrame: mpv has a new frame, or wants the last one drawn again; it comes on a thread of mpv.
func (a *app) newFrame() {
	if !a.pending.Swap(true) {
		wake()
	}
}

func (a *app) loop() {
	e := new(event)
	for !a.quit {
		if sdl.WaitEventTimeout(unsafe.Pointer(e), a.patience()) {
			a.event(e)
			for !a.quit && sdl.PollEvent(unsafe.Pointer(e)) {
				a.event(e)
			}
		}
		a.runPosted()
		a.showDelayed(false)
		a.times()
		if a.pending.Swap(false) {
			a.frame()
		}
		if a.dirty && !a.hidden {
			a.dirty = false
			a.draw()
		}
	}
}

// patience is how long the main thread may sleep, in ms.
func (a *app) patience() int32 {
	if a.logoText != "" && !a.hidden {
		return 60 // the three dots move
	}
	return 250
}

// times takes away what has been on the screen long enough.
func (a *app) times() {
	now := time.Now()
	if a.own != "" && now.After(a.ownUntil) {
		a.own, a.dirty = "", true
	}
	if a.hint != "" && now.After(a.hintUntil) {
		a.hint, a.dirty = "", true
	}
	if !a.barUntil.IsZero() && now.After(a.barUntil) {
		a.barUntil, a.dirty = time.Time{}, true
	}
	if a.stateLine != "" && !a.stateLineAt.IsZero() && now.After(a.stateLineAt) {
		a.stateLineAt, a.dirty = time.Time{}, true
	}
	if a.logoText != "" {
		a.dirty = true
	}
	if now.Sub(a.looked) > time.Second {
		a.looked = now
		a.player.keepUp()
	}
	// the screen of this computer stays on only while a channel plays
	if on := a.on && a.asleep != 1 && a.state == playOn && a.player != nil && a.player.shown; on != a.awake {
		a.awake = on
		if on {
			sdl.DisableScreenSaver()
		} else {
			sdl.EnableScreenSaver()
		}
	}
	// the pointer goes away while the picture is watched
	if off := a.on && now.After(a.cursorUntil) && !a.barOn(); off != a.cursorOff {
		a.cursorOff = off
		if off {
			sdl.HideCursor()
		} else {
			sdl.ShowCursor()
		}
	}
}

// area is where the screen of the receiver is in the window: always 16:9.
func (a *app) area() frect {
	w, h := float32(a.width), float32(a.height)
	if w*9 > h*16 {
		x := float32(int(h * 16 / 9))
		return frect{float32(int((w - x) / 2)), 0, x, h}
	}
	y := float32(int(w * 9 / 16))
	return frect{0, float32(int((h - y) / 2)), w, y}
}

func (a *app) frame() {
	if mpv.RenderContextUpdate(a.pic.ctx)&updateFrame == 0 {
		return
	}
	r := a.area()
	if err := a.pic.resize(max(16, int32(r.w)), max(9, int32(r.h))); err != nil {
		note("%v", err)
		return
	}
	if err := a.pic.draw(a.hidden); err != nil {
		note("%v", err)
		return
	}
	a.frames++
	if a.player.loaded {
		a.pic.drawn = true
	}
	a.swapped = true
	a.dirty = true
}

func (a *app) draw() {
	if runtime.GOOS == "darwin" {
		a.takeSize()
	}
	switch {
	case a.sheet != nil:
		a.drawSheet(a.sheet)
	case a.logoText != "":
		a.drawLogo()
	default:
		a.drawScreen()
	}
	a.text.forget(false)
	if a.shot != "" {
		a.saveShot()
	}
	if !sdl.RenderPresent(a.renderer) {
		note("%v", sdlError("the window"))
	}
	if a.swapped {
		a.swapped = false
		a.shownFrames++
		mpv.RenderContextReportSwap(a.pic.ctx)
	}
}

func (a *app) drawLogo() {
	w, h := float32(a.width), float32(a.height)
	a.fill(frect{0, 0, w, h}, colorBack)
	lw := a.px(380)
	lh := lw * a.logoH / max(1, a.logoW)
	y := h/2 - lh - a.px(10)
	a.drawImage(a.logo, frect{(w - lw) / 2, y, lw, lh})
	y += lh + a.px(34)
	d := a.px(9)
	for i := range 3 {
		c := colorLine
		if int(time.Now().UnixMilli()/300)%3 == i {
			c = colorChosen
		}
		a.fill(frect{w/2 + float32(i-1)*a.px(22) - d/2, y, d, d}, c)
	}
	size := int(a.px(17))
	a.text.write(a.text.lines(a.logoText, size, w-a.px(96)), a.px(48), y+a.px(28), w-a.px(96), size, colorSoft, alignCenter)
}

func (a *app) drawScreen() {
	sdl.SetRenderDrawColor(a.renderer, 0, 0, 0, 255)
	sdl.RenderClear(a.renderer)
	r := a.area()
	if a.pic != nil && a.pic.drawn && a.pic.tex != 0 {
		v := a.window4
		sdl.RenderTexture(a.renderer, a.pic.tex, nil, &frect{r.x + r.w*float32(v[0])/100, r.y + r.h*float32(v[1])/100, r.w * float32(v[2]) / 100, r.h * float32(v[3]) / 100})
	}
	if a.layer != 0 {
		sdl.RenderTexture(a.renderer, a.layer, nil, &r)
	}
	lift := float32(0)
	if a.barOn() {
		lift = a.drawBar()
	}
	top := a.own
	if top == "" {
		top = a.line
	}
	if top == "" && a.stateLineAt.IsZero() {
		top = a.stateLine
	}
	a.drawNote(top, true, 0)
	a.drawNote(a.hint, false, lift)
}
