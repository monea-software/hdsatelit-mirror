// Copyright (C) 2026 moneasoftware.com (Monea Eduard) & hdsatelit.com (HD Satelit)
// SPDX-License-Identifier: GPL-2.0-only

package main

import (
	"golang.org/x/sys/windows"
)

// ONE WINDOW ONLY: opened a second time, the program brings the window that is already there to the front and leaves. Two events with a name
// do it: the first one says "come to the front", the second one "leave" (the installer uses it before it writes over the files).
const (
	eventFront = `Local\HDSatelitMirror.front`
	eventLeave = `Local\HDSatelitMirror.leave`
)

func named(name string) (h windows.Handle, there bool, err error) {
	n, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return 0, false, err
	}
	h, err = windows.CreateEvent(nil, 0, 0, n)
	if err == windows.ERROR_ALREADY_EXISTS {
		return h, true, nil
	}
	return h, false, err
}

func alone() bool {
	front, there, err := named(eventFront)
	if err != nil {
		return true
	}
	if there {
		// only the program the person has just clicked may give the right to come to the front
		windows.NewLazySystemDLL("user32.dll").NewProc("AllowSetForegroundWindow").Call(0xffffffff)
		windows.SetEvent(front)
		windows.CloseHandle(front)
		return false
	}
	leave, _, err := named(eventLeave)
	if err != nil {
		return true
	}
	stop, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return true
	}
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		for {
			n, err := windows.WaitForMultipleObjects([]windows.Handle{stop, front, leave}, false, windows.INFINITE)
			switch {
			case err != nil || n == windows.WAIT_OBJECT_0:
				return
			case n == windows.WAIT_OBJECT_0+1:
				onAnother()
			default:
				onLeave()
			}
		}
	}()
	// the name lives as long as somebody waits for it; the other one stays until the process ends, because the installer waits for that
	letGo = func() {
		windows.SetEvent(stop)
		<-ended
		windows.CloseHandle(front)
	}
	return true
}

// lastWords: not even the window can be made.
func lastWords(err error) {
	t, _ := windows.UTF16PtrFromString(err.Error() + "\n\n" + pageHome)
	c, _ := windows.UTF16PtrFromString(appName)
	windows.MessageBox(0, t, c, windows.MB_ICONERROR)
	windows.ExitProcess(1)
}
