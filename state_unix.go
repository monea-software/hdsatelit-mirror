// Copyright (C) 2026 moneasoftware.com (Monea Eduard) & hdsatelit.com (HD Satelit)
// SPDX-License-Identifier: GPL-2.0-only

//go:build linux || darwin

package main

// Only Direct3D needs it (state_windows.go).
type twoStates struct{}

func newTwoStates(uintptr) (*twoStates, error) { return nil, nil }

func (*twoStates) swap() {}
