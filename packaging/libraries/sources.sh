#!/bin/bash
# Copyright (C) 2026 moneasoftware.com (Monea Eduard) & hdsatelit.com (HD Satelit)
# SPDX-License-Identifier: GPL-2.0-only
#
# Puts the sources of the libraries of build.sh into one archive, with the way they are built, to lie beside the packages (LGPL):
#   bash packaging/libraries/sources.sh pc|macos SOURCES OUTPUT      SOURCES: the folder `sources` of build.sh. pc: Windows and Linux together.
set -eo pipefail
system=$1 sources=$(cd "$2" && pwd) out=$(mkdir -p "$3" && cd "$3" && pwd) here=$(cd "$(dirname "$0")" && pwd)
version=$(sed -n 's/^var version = "\(.*\)"/\1/p' "$here/../../net.go")
case $system in
pc) name=HDSatelit-Mirror-$version-libraries-source what="Windows and Linux, unchanged," files=$(cd "$sources" && ls ./*.tar.*);;
macos) name=HDSatelit-Mirror-$version-macOS-libraries-source what="Mac,"
	files=$(cd "$sources" && ls ./dav1d-* ./ffmpeg-* ./freetype-* ./fribidi-* ./harfbuzz-* ./libass-* ./mpv-* ./zlib-* ./SDL3-* ./SDL3_ttf-*);;
*) echo "pc or macos"; exit 2;;
esac
t=$(mktemp -d); trap 'rm -rf "$t"' EXIT
d=$t/$name; mkdir "$d"
for f in $files; do
	# nothing goes in that is not the file whose sum is written down
	s=$(sha256sum "$sources/$f" | cut -d' ' -f1)
	grep -q "^$s ${f#./} " "$here/versions.txt" || { echo "$f is not the one of versions.txt"; exit 1; }
	cp "$sources/$f" "$d/"
done
cp -r "$here" "$d/recipe"
tar -C "$sources" --exclude=.git -cf "$d/libplacebo-v7.387.0.tar" libplacebo
[ $system = macos ] || tar -C "$sources" --exclude=.git --exclude=googletest --exclude=effcee --exclude=re2 --exclude=abseil_cpp -cf "$d/shaderc-2026.2-with-parts.tar" shaderc-2026.2
{
	echo "The sources of the libraries inside HD Satelit Mirror $version for $what as their authors publish them, with their sums and addresses in"
	echo "recipe/versions.txt. recipe/build.sh builds them: put these files in the folder sources of its work folder, and what is only a .tar, unpacked, there too."
	[ $system != macos ] || echo "Of mpv two lines of meson.build are changed by recipe/build.sh before it is built; everything else is unchanged."
	echo "The source of the program itself: https://github.com/monea-software/hdsatelit-mirror"
} >"$d/README.txt"
tar -C "$t" --sort=name --owner=0 --group=0 --numeric-owner -cf - "$name" | xz -T0 -6 >"$out/$name.tar.xz"
ls -l "$out/$name.tar.xz"; sha256sum "$out/$name.tar.xz"
