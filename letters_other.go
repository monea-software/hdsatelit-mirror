// Copyright (C) 2026 moneasoftware.com (Monea Eduard) & hdsatelit.com (HD Satelit)
// SPDX-License-Identifier: GPL-2.0-only

//go:build !darwin

package main

func drawingLetters(draw func()) { draw() } // only a Mac needs it (letters_darwin.go)
