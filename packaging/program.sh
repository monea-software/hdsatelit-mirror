#!/bin/bash
# Copyright (C) 2026 moneasoftware.com (Monea Eduard) & hdsatelit.com (HD Satelit)
# SPDX-License-Identifier: GPL-2.0-only
#
# Builds the program itself, for any of the systems, on any of them; only Go is needed (go.mod says which).
#   bash packaging/program.sh OUTPUT "windows/amd64 linux/amd64 darwin/arm64 darwin/amd64"
set -eo pipefail
out=$(mkdir -p "$1" && cd "$1" && pwd)
cd "$(dirname "$0")/.."
export CGO_ENABLED=0
trap 'rm -f rsrc_windows_*.syso' EXIT
for t in $2; do
	os=${t%/*} arch=${t#*/} name=hdsatelit-mirror flags="-s -w"
	if [ $os = windows ]; then
		name+=.exe flags+=" -H=windowsgui"
		# the icon, the version and the manifest
		go run github.com/tc-hib/go-winres@v0.3.3 make --in packaging/windows/resources/winres.json --arch amd64 --out rsrc
	fi
	mkdir -p "$out/$os-$arch"
	GOOS=$os GOARCH=$arch go build -trimpath -buildvcs=false -ldflags "$flags" -o "$out/$os-$arch/$name" .
done
