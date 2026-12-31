// Copyright (C) 2026 moneasoftware.com (Monea Eduard) & hdsatelit.com (HD Satelit)
// SPDX-License-Identifier: GPL-2.0-only

//go:build linux || darwin

package main

import (
	"os"
	"path/filepath"
	"runtime"

	"github.com/ebitengine/purego"
)

func libraryNames(name string) []string {
	if runtime.GOOS == "darwin" {
		return map[string][]string{"sdl": {"libSDL3.0.dylib"}, "ttf": {"libSDL3_ttf.0.dylib"}, "mpv": {"libmpv.2.dylib", "libmpv.dylib"}}[name]
	}
	return map[string][]string{"sdl": {"libSDL3.so.0"}, "ttf": {"libSDL3_ttf.so.0"}, "mpv": {"libmpv.so.2"}}[name]
}

// openLibrary loads one of the libraries of the package, or the one of the system where the package has none.
func openLibrary(name string) (uintptr, error) {
	for _, folder := range []string{programFolder(), filepath.Join(programFolder(), "lib"), filepath.Join(programFolder(), "..", "Frameworks")} {
		p := filepath.Join(folder, name)
		if _, err := os.Stat(p); err == nil {
			return purego.Dlopen(p, purego.RTLD_NOW|purego.RTLD_GLOBAL)
		}
	}
	return purego.Dlopen(name, purego.RTLD_NOW|purego.RTLD_GLOBAL)
}

func symbol(h uintptr, name string) (uintptr, error) { return purego.Dlsym(h, name) }
