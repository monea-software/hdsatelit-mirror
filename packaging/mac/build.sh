#!/bin/bash
# Copyright (C) 2026 moneasoftware.com (Monea Eduard) & hdsatelit.com (HD Satelit)
# SPDX-License-Identifier: GPL-2.0-only
#
# Makes HD Satelit Mirror.app, for both kinds of Mac in one, and a .dmg with it. Runs on a Mac.
#   bash packaging/mac/build.sh PROGRAMS LIBRARIES_ARM64 LIBRARIES_X86_64 SDL OUTPUT
# PROGRAMS: the folder packaging/program.sh has filled (darwin-arm64, darwin-amd64). LIBRARIES_*: libmpv.2.dylib (packaging/libraries/build.sh
# macos, on each kind of Mac). SDL: a folder with SDL3-*.dmg and SDL3_ttf-*.dmg of the authors.
set -eo pipefail
here=$(cd "$(dirname "$0")" && pwd) root=$(cd "$(dirname "$0")/../.." && pwd)
programs=$1 arm=$2 intel=$3 sdl=$4 out=$(mkdir -p "$5" && cd "$5" && pwd)
version=$(sed -n 's/^var version = "\(.*\)"/\1/p' "$root/net.go")
t=$(mktemp -d)
app="$t/image/HD Satelit Mirror.app" c="$t/image/HD Satelit Mirror.app/Contents"
mkdir -p "$c/MacOS" "$c/Frameworks" "$c/Resources"

lipo -create "$programs/darwin-arm64/hdsatelit-mirror" "$programs/darwin-amd64/hdsatelit-mirror" -output "$c/MacOS/hdsatelit-mirror"
lipo -create "$arm/libmpv.2.dylib" "$intel/libmpv.2.dylib" -output "$c/Frameworks/libmpv.2.dylib"
chmod 755 "$c/MacOS/hdsatelit-mirror"

for n in SDL3 SDL3_ttf; do
	hdiutil attach -nobrowse -readonly -mountpoint "$t/$n" "$(ls "$sdl"/$n-*.dmg)" >/dev/null
	f=$(find "$t/$n" -path "*macos-arm64_x86_64/$n.framework/Versions/A/$n" | head -1)
	cp "$f" "$c/Frameworks/lib$n.0.dylib"
	chmod 644 "$c/Frameworks/lib$n.0.dylib"
	hdiutil detach "$t/$n" >/dev/null
done
chmod u+w "$c/Frameworks"/*
install_name_tool -id @loader_path/libSDL3.0.dylib "$c/Frameworks/libSDL3.0.dylib"
install_name_tool -id @loader_path/libSDL3_ttf.0.dylib -change "$(otool -L "$c/Frameworks/libSDL3_ttf.0.dylib" | sed -n 's/^[[:space:]]*\([^ ]*SDL3\) (.*/\1/p' | head -1)" @loader_path/libSDL3.0.dylib "$c/Frameworks/libSDL3_ttf.0.dylib"
install_name_tool -id @loader_path/libmpv.2.dylib "$c/Frameworks/libmpv.2.dylib"

mkdir "$t/icon.iconset"
for n in 16 32 128 256; do
	cp "$root/packaging/windows/resources/icon$n.png" "$t/icon.iconset/icon_${n}x$n.png"
	sips -z $((n * 2)) $((n * 2)) "$root/packaging/windows/resources/icon256.png" --out "$t/icon.iconset/icon_${n}x$n@2x.png" >/dev/null
done
iconutil -c icns "$t/icon.iconset" -o "$c/Resources/icon.icns"
cp "$root/LICENSE" "$c/Resources/LICENSE.txt"
cp -R "$root/licenses" "$c/Resources/licenses"
cp "$arm/licenses"/* "$c/Resources/licenses/"
languages=$(cd "$root/texts" && for f in *.json; do echo "<string>${f%.json}</string>"; done | tr -d '\n')
sed "s|@VERSION@|$version|g; s|@LANGUAGES@|$languages|" "$here/Info.plist" >"$c/Info.plist"
plutil -lint "$c/Info.plist"

# signed only for this Mac's own checks (ad hoc): there is no Apple account behind it, so the first opening asks the person
xattr -cr "$app"
codesign --force --sign - "$c/Frameworks"/*.dylib
codesign --force --sign - --identifier com.hdsatelit.mirror "$app"
codesign --verify --deep --strict --verbose=2 "$app"
for f in "$c/MacOS/hdsatelit-mirror" "$c/Frameworks"/*.dylib; do echo "$(basename "$f"): $(lipo -archs "$f")"; otool -L "$f" | grep '^[[:space:]]' | grep -v -E '/usr/lib/|/System/|@loader_path' && { echo "it needs something from outside"; exit 1; } || true; done

ln -s /Applications "$t/image/Applications"
rm -f "$out/HDSatelit-Mirror-$version-macOS.dmg"
hdiutil create -volname "HD Satelit Mirror" -srcfolder "$t/image" -format UDZO -ov "$out/HDSatelit-Mirror-$version-macOS.dmg"
rm -rf "$out/app"; mkdir "$out/app"; cp -R "$app" "$out/app/"
rm -rf "$t"
ls -la "$out"
