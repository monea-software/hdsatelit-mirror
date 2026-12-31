#!/bin/bash
# Copyright (C) 2026 moneasoftware.com (Monea Eduard) & hdsatelit.com (HD Satelit)
# SPDX-License-Identifier: GPL-2.0-only
#
# Gathers, in the container of packaging/libraries (ubuntu:22.04), the libraries of the system that some computers do not have, for the AppImage
# (AppRun uses one only when it is missing):   bash fallback.sh LIBRARIES OUTPUT
# Not the ones that belong to the graphics card and to the kernel of the computer itself, nor the C library.
set -e
mkdir -p "$2"
never='^(ld-linux|libc\.so|libm\.so|libdl\.so|libpthread|librt\.so|libresolv|libEGL|libGL|libGLX|libgbm|libdrm|libX|libxcb|libwayland|libstdc|libgcc_s|libz\.so)'
ldd "$1"/libmpv.so.2 | sed -n 's/^[[:space:]]*\([^ ]*\) => \(\/[^ ]*\) .*/\1 \2/p' | while read -r name path; do
	[[ $name =~ $never ]] && continue
	cp -L "$path" "$2/$name"
	real=$(readlink -f "$path")          # some packages still say /lib for what is in /usr/lib
	{ dpkg -S "$real" || dpkg -S "${real#/usr}" || echo "UNKNOWN-$name:"; } 2>/dev/null | cut -d: -f1
done | sort -u | while read -r p; do
	mkdir -p "$2/../fallback-licenses"
	cp -L "/usr/share/doc/$p/copyright" "$2/../fallback-licenses/$p.txt"
	dpkg-query -W -f '${Package} ${Version} ${source:Package} ${source:Version}\n' "$p"
done >"$2/../fallback-versions.txt"
cat "$2/../fallback-versions.txt"; ls -la "$2"
# every one of them goes with its licence, and its sources can be found (fallback_sources.sh)
[ "$(wc -l <"$2/../fallback-versions.txt")" -gt 0 ] && ! grep -q UNKNOWN "$2/../fallback-versions.txt" || { echo "a library of an unknown package"; exit 1; }
