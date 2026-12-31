// Copyright (C) 2026 moneasoftware.com (Monea Eduard) & hdsatelit.com (HD Satelit)
// SPDX-License-Identifier: GPL-2.0-only

package main

import (
	"path/filepath"

	"golang.org/x/sys/windows"
)

func libraryNames(name string) []string {
	return map[string][]string{"sdl": {"SDL3.dll"}, "ttf": {"SDL3_ttf.dll"}, "mpv": {"libmpv-2.dll"}}[name]
}

// openLibrary loads one of the libraries that lie beside the program; what it needs in turn is looked for there and in Windows itself, never
// in the folder the program was started from.
func openLibrary(name string) (uintptr, error) {
	h, err := windows.LoadLibraryEx(filepath.Join(programFolder(), name), 0, windows.LOAD_LIBRARY_SEARCH_DLL_LOAD_DIR|windows.LOAD_LIBRARY_SEARCH_SYSTEM32)
	return uintptr(h), err
}

func symbol(h uintptr, name string) (uintptr, error) {
	return windows.GetProcAddress(windows.Handle(h), name)
}
