#!/bin/bash
# Copyright (C) 2026 moneasoftware.com (Monea Eduard) & hdsatelit.com (HD Satelit)
# SPDX-License-Identifier: GPL-2.0-only
#
# Makes the two packages for Linux: a .deb and an AppImage.
#   bash packaging/linux/build.sh PROGRAM LIBRARIES FALLBACK OUTPUT RUNTIME
# LIBRARIES: libmpv.so.2, libSDL3.so.0, libSDL3_ttf.so.0 (packaging/libraries). FALLBACK: a folder with the libraries of the system that some
# computers do not have (fallback.sh); the AppImage uses a file from there only when the system has none. RUNTIME: runtime-x86_64 of
# https://github.com/AppImage/type2-runtime/releases. Needs dpkg-deb and mksquashfs.
set -eo pipefail
here=$(cd "$(dirname "$0")" && pwd) root=$(cd "$(dirname "$0")/../.." && pwd)
program=$1 libraries=$2 fallback=$3 out=$(mkdir -p "$4" && cd "$4" && pwd) runtime=$5
version=$(sed -n 's/^var version = "\(.*\)"/\1/p' "$root/net.go")
deb=$version-2          # the number after the line: the .deb was made again for the same version of the program
t=$(mktemp -d); trap 'rm -rf "$t"' EXIT
umask 022

common() { # folder of the program, folder of the documents
	mkdir -p "$1" "$2"
	install -m 755 "$program" "$1/hdsatelit-mirror"
	install -m 644 "$libraries"/*.so.* "$1/"
	cp "$root/LICENSE" "$2/copyright"
	cp -r "$root/licenses" "$2/licenses"
	cp "$libraries/licenses"/* "$2/licenses/"
	chmod -R u=rwX,go=rX "$2"
}
icons() { for n in 16 32 48 64 128 256; do install -D -m 644 "$root/packaging/windows/resources/icon$n.png" "$1/icons/hicolor/${n}x$n/apps/com.hdsatelit.mirror.png"; done; }

# ---------------------------------------------------------------- .deb
d=$t/deb
common "$d/usr/lib/hdsatelit-mirror" "$d/usr/share/doc/hdsatelit-mirror"
mkdir -p "$d/usr/bin" "$d/usr/share/applications" "$d/DEBIAN"
ln -s ../lib/hdsatelit-mirror/hdsatelit-mirror "$d/usr/bin/hdsatelit-mirror"
install -m 644 "$here/com.hdsatelit.mirror.desktop" "$d/usr/share/applications/"
icons "$d/usr/share"
# libasound2 without a number would be satisfied on Ubuntu 24.04 by liboss4-salsa-asound2, which has only a part of ALSA, and apt chooses that one;
# with Conflicts apt also replaces it where the first .deb had brought it
cat >"$d/DEBIAN/control" <<END
Package: hdsatelit-mirror
Version: $deb
Architecture: amd64
Maintainer: Monea Software <contact@hdsatelit.com>
Installed-Size: $(du -sk "$d/usr" | cut -f1)
Depends: libc6 (>= 2.35), libpulse0, libasound2t64 | libasound2 (>= 1.2.6), libva2, libva-drm2, libdrm2, libegl1, libgl1, libssl3 | libssl3t64, libxkbcommon0
Conflicts: liboss4-salsa-asound2
Recommends: va-driver-all, libdecor-0-plugin-1-gtk | libdecor-0-plugin-1-cairo
Section: video
Priority: optional
Homepage: https://stb.hdsatelit.com/mirror/
Description: The screen of your HD Satelit receiver, in a window
 Opened, it shows the screen of the HD Satelit receiver in your home, with its
 menus, picture and sound; the keyboard and the mouse do what its remote
 control does. It works only with receivers that have the HD Satelit image.
END
dpkg-deb --root-owner-group -Zxz -b "$d" "$out/hdsatelit-mirror_${deb}_amd64.deb"

# ---------------------------------------------------------------- AppImage
a=$t/HDSatelit-Mirror.AppDir
common "$a/usr/lib/hdsatelit-mirror" "$a/usr/share/doc/hdsatelit-mirror"
mkdir -p "$a/usr/lib/fallback"
cp -L "$fallback"/* "$a/usr/lib/fallback/"
if [ -d "$fallback/../fallback-licenses" ]; then
	mkdir -p "$a/usr/share/doc/hdsatelit-mirror/licenses/system"
	cp "$fallback/../fallback-licenses"/* "$fallback/../fallback-versions.txt" "$a/usr/share/doc/hdsatelit-mirror/licenses/system/"
fi
icons "$a/usr/share"
install -m 755 "$here/AppRun" "$a/AppRun"
install -m 644 "$here/com.hdsatelit.mirror.desktop" "$a/"
install -m 644 "$root/packaging/windows/resources/icon256.png" "$a/com.hdsatelit.mirror.png"
ln -s com.hdsatelit.mirror.png "$a/.DirIcon"
# an AppImage is the runtime with a squashfs after it
mksquashfs "$a" "$t/squashfs" -root-owned -noappend -comp zstd -Xcompression-level 19 -quiet -no-progress
cat "$runtime" "$t/squashfs" >"$out/HDSatelit-Mirror-$version-x86_64.AppImage"
chmod 755 "$out"/*.AppImage
ls -la "$out"
