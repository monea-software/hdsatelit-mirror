// Copyright (C) 2026 moneasoftware.com (Monea Eduard) & hdsatelit.com (HD Satelit)
// SPDX-License-Identifier: GPL-2.0-only

package main

import (
	"encoding/json"
	"strconv"
	"strings"
)

const (
	appName   = "HD Satelit Mirror"
	pageHome  = "https://stb.hdsatelit.com/mirror/"
	pageImage = "https://stb.hdsatelit.com/"
	newsFile  = "https://stb.hdsatelit.com/mirror-pc.json"
	pageCode  = "https://github.com/monea-software/hdsatelit-mirror"
)

// news is a newer version of this program: one small file on our site, read when the program opens. Nothing about this computer is sent, and
// nothing is installed: the person opens the page. No network, or anything that is not that file, means nothing new.
func news() (newer, page string) {
	a, err := fetch("GET", newsFile, 8000, nil, "", 16384)
	if err != nil || a.code != 200 {
		return "", ""
	}
	var j struct{ Version, Page string }
	if json.Unmarshal([]byte(a.text), &j) != nil || !later(j.Version, version) {
		return "", ""
	}
	if !strings.HasPrefix(j.Page, "https://stb.hdsatelit.com/") {
		j.Page = pageHome
	}
	return j.Version, j.Page
}

func later(a, b string) bool {
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	for i := range max(len(x), len(y)) {
		var n, m int
		if i < len(x) {
			n, _ = strconv.Atoi(x[i])
		}
		if i < len(y) {
			m, _ = strconv.Atoi(y[i])
		}
		if n != m {
			return n > m
		}
	}
	return false
}
