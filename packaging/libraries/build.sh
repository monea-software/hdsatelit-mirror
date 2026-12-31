#!/bin/bash
# Copyright (C) 2026 moneasoftware.com (Monea Eduard) & hdsatelit.com (HD Satelit)
# SPDX-License-Identifier: GPL-2.0-only
#
# Builds the libraries of HD Satelit Mirror from the sources of their authors, unchanged (on a Mac, two lines of meson.build of mpv), under the LGPL: libmpv with FFmpeg and what they need
# inside it (one file), and for Linux also SDL 3 and SDL_ttf 3. Only what is needed to watch a receiver is in it: the decoders, but no encoders,
# no scripts, no discs. For Linux and Windows it runs inside the container of the Dockerfile beside it:
#
#   docker build --build-arg BASE=ubuntu:22.04 -t mirror-libs:linux .     docker run --rm -v $PWD:/recipe -v /somewhere:/work mirror-libs:linux bash /recipe/build.sh linux
#   docker build --build-arg BASE=ubuntu:24.04 -t mirror-libs:windows .   docker run --rm -v $PWD:/recipe -v /somewhere:/work mirror-libs:windows bash /recipe/build.sh windows
#
# On a Mac, for its own processor, with meson, ninja, nasm and pkg-config installed:   WORK=/somewhere bash build.sh macos
#
# The result: /work/out-<system>/. The sources that were used stay in /work/sources, with their sums in versions.txt.
set -eo pipefail
system=$1
here=$(cd "$(dirname "$0")" && pwd)
root=${WORK:-/work}
work=$root/$system prefix=$root/$system/prefix sources=$root/sources out=$root/out-$system
jobs=${JOBS:-6}
mkdir -p "$work" "$prefix" "$sources" "$out"
cd "$work"

export CFLAGS="-O2 -fPIC" CXXFLAGS="-O2 -fPIC"
export PKG_CONFIG_PATH=$prefix/lib/pkgconfig
cross=() cmake_cross=() ffmpeg_cross=()
if [ "$system" = macos ]; then
	export MACOSX_DEPLOYMENT_TARGET=${MACOSX_DEPLOYMENT_TARGET:-12.0} PKG_CONFIG_LIBDIR=$prefix/lib/pkgconfig
fi
if [ "$system" = windows ]; then
	T=x86_64-w64-mingw32
	export CFLAGS="-O2" CXXFLAGS="-O2" PKG_CONFIG_LIBDIR=$prefix/lib/pkgconfig
	cat >cross.txt <<END
[built-in options]
c_args = ['-O2', '-I$prefix/include']
cpp_args = ['-O2', '-I$prefix/include']
c_link_args = ['-static', '-static-libgcc', '-L$prefix/lib']
cpp_link_args = ['-static', '-static-libgcc', '-static-libstdc++', '-L$prefix/lib']
[binaries]
c = '$T-gcc-posix'
cpp = '$T-g++-posix'
ar = '$T-gcc-ar-posix'
nm = '$T-gcc-nm-posix'
strip = '$T-strip'
pkg-config = 'pkg-config'
windres = '$T-windres'
dlltool = '$T-dlltool'
nasm = 'nasm'
[host_machine]
system = 'windows'
cpu_family = 'x86_64'
cpu = 'x86_64'
endian = 'little'
END
	cross=(--cross-file "$work/cross.txt")
	cmake_cross=(-DCMAKE_SYSTEM_NAME=Windows -DCMAKE_SYSTEM_PROCESSOR=x86_64 -DCMAKE_C_COMPILER=$T-gcc-posix -DCMAKE_CXX_COMPILER=$T-g++-posix -DCMAKE_RC_COMPILER=$T-windres -DCMAKE_FIND_ROOT_PATH="$prefix")
	ffmpeg_cross=(--enable-cross-compile --target-os=mingw32 --arch=x86_64 --cross-prefix=$T- --cc=$T-gcc-posix --cxx=$T-g++-posix --ar=$T-gcc-ar-posix --nm=$T-gcc-nm-posix --ranlib=$T-gcc-ranlib-posix)
fi

# name, address: fetched once, its sum compared with versions.txt (written there at the first time, by whoever changes a version)
get() {
	local f=$sources/$1
	[ -s "$f" ] || curl -sSL --fail --retry 4 -o "$f" "$2"
	local s; s=$( (sha256sum "$f" 2>/dev/null || shasum -a 256 "$f") | cut -d' ' -f1)
	if grep -q " $1 " "$here/versions.txt" 2>/dev/null; then
		grep -q "^$s $1 " "$here/versions.txt" || { echo "the sum of $1 is not the one in versions.txt: $s"; exit 1; }
	else
		echo "$s $1 $2" >>"$here/versions.txt"
	fi
}
unpack() { rm -rf "$2"; mkdir -p "$2"; tar xf "$sources/$1" -C "$2" --strip-components=1; }
# clone name address tag commit-prefix: for the ones whose parts come as submodules
clone() {
	[ -d "$sources/$1" ] || git clone -q --depth 1 --branch "$3" --recursive --shallow-submodules "$2" "$sources/$1"
	local c; c=$(git -C "$sources/$1" -c safe.directory='*' rev-parse HEAD)
	grep -q "^$c $1 " "$here/versions.txt" 2>/dev/null || { grep -q " $1 " "$here/versions.txt" 2>/dev/null && { echo "$1 is at $c, not at the one in versions.txt"; exit 1; }; echo "$c $1 $2 $3" >>"$here/versions.txt"; }
	rm -rf "$1"; cp -r "$sources/$1" "$1"
}
done_already() { [ -e "$work/.done-$1" ]; }
mark() { touch "$work/.done-$1"; echo "=== $1 ready $(date +%H:%M:%S)"; }
meson_build() { # folder, options
	local d=$1; shift
	meson setup "$d/_b" "$d" "${cross[@]}" --prefix="$prefix" --libdir=lib --buildtype=release --default-library=static -Dprefer_static=true --wrap-mode=nodownload "$@"
	ninja -C "$d/_b" -j$jobs
	ninja -C "$d/_b" install >/dev/null
}
cmake_build() {
	local d=$1; shift
	cmake -S "$d" -B "$d/_b" -GNinja "${cmake_cross[@]}" -DCMAKE_INSTALL_PREFIX="$prefix" -DCMAKE_INSTALL_LIBDIR=lib -DCMAKE_PREFIX_PATH="$prefix" -DCMAKE_BUILD_TYPE=Release -DCMAKE_POSITION_INDEPENDENT_CODE=ON "$@" >/dev/null
	ninja -C "$d/_b" -j$jobs
	ninja -C "$d/_b" install >/dev/null
}

if ! done_already zlib; then
	get zlib-1.3.2.tar.gz https://github.com/madler/zlib/archive/refs/tags/v1.3.2.tar.gz
	unpack zlib-1.3.2.tar.gz zlib
	if [ "$system" = windows ]; then
		make -C zlib -j$jobs -f win32/Makefile.gcc PREFIX=$T- CC=$T-gcc-posix LOC="$CFLAGS" libz.a
		make -C zlib -f win32/Makefile.gcc PREFIX=$T- INCLUDE_PATH=$prefix/include LIBRARY_PATH=$prefix/lib BINARY_PATH=$prefix/bin install
	else
		(cd zlib && ./configure --prefix="$prefix" --static && make -j$jobs && make install)
	fi
	mark zlib
fi
if ! done_already dav1d; then
	get dav1d-1.6.0.tar.xz https://downloads.videolan.org/pub/videolan/dav1d/1.6.0/dav1d-1.6.0.tar.xz
	unpack dav1d-1.6.0.tar.xz dav1d
	meson_build dav1d -Denable_tools=false -Denable_tests=false
	mark dav1d
fi
if [ "$system" != macos ] && ! done_already nv-codec-headers; then
	get nv-codec-headers-n13.0.19.0.tar.gz https://github.com/FFmpeg/nv-codec-headers/archive/refs/tags/n13.0.19.0.tar.gz
	unpack nv-codec-headers-n13.0.19.0.tar.gz nv-codec-headers
	make -C nv-codec-headers PREFIX="$prefix" install
	mark nv-codec-headers
fi
if [ "$system" = linux ] && ! done_already libdrm; then
	# newer than the one of the oldest system: mpv wants it for decoding on the graphics card (VAAPI)
	get libdrm-2.4.124.tar.xz https://dri.freedesktop.org/libdrm/libdrm-2.4.124.tar.xz
	unpack libdrm-2.4.124.tar.xz libdrm
	meson_build libdrm -Dintel=disabled -Dradeon=disabled -Damdgpu=disabled -Dnouveau=disabled -Dvmwgfx=disabled -Dcairo-tests=disabled -Dman-pages=disabled -Dvalgrind=disabled -Dtests=false -Dudev=false
	mark libdrm
fi
if [ "$system" = linux ] && ! done_already libdisplay-info; then
	get libdisplay-info-0.2.0.tar.xz https://gitlab.freedesktop.org/emersion/libdisplay-info/-/releases/0.2.0/downloads/libdisplay-info-0.2.0.tar.xz
	unpack libdisplay-info-0.2.0.tar.xz libdisplay-info
	meson_build libdisplay-info
	mark libdisplay-info
fi
if ! done_already ffmpeg; then
	get ffmpeg-8.1.4.tar.xz https://ffmpeg.org/releases/ffmpeg-8.1.4.tar.xz
	unpack ffmpeg-8.1.4.tar.xz ffmpeg
	if [ "$system" = windows ]; then
		more=(--enable-schannel --enable-d3d11va --enable-dxva2 --disable-w32threads --enable-pthreads)
	elif [ "$system" = macos ]; then
		more=(--enable-securetransport --enable-videotoolbox --enable-audiotoolbox)
	else
		more=(--enable-openssl --enable-vaapi --enable-libdrm)
	fi
	(cd ffmpeg && ./configure --prefix="$prefix" "${ffmpeg_cross[@]}" --pkg-config=pkg-config --pkg-config-flags=--static --extra-cflags="-I$prefix/include $CFLAGS" --extra-ldflags="-L$prefix/lib" \
		--enable-static --disable-shared --enable-pic --disable-programs --disable-doc --disable-avdevice --disable-encoders --disable-muxers --disable-indevs --disable-outdevs --disable-autodetect \
		--disable-filters --enable-filter=yadif,bwdif,scale,format,aresample,aformat,anull,null,volume,pan,atempo,hwupload,hwdownload,hwmap$( [ $system = macos ] && echo ,yadif_videotoolbox,scale_vt || echo ,yadif_cuda,bwdif_cuda,scale_cuda )$( [ $system = linux ] && echo ,deinterlace_vaapi,scale_vaapi ) \
		--enable-network --enable-zlib --enable-libdav1d "${more[@]}" || { tail -40 ffbuild/config.log; exit 1; }
	make -j$jobs && make install) >ffmpeg.log 2>&1 || { tail -60 ffmpeg.log; exit 1; }
	grep -E "^License|LICENSE" ffmpeg.log ffmpeg/ffbuild/config.log | head -3
	mark ffmpeg
fi
if ! done_already freetype; then
	get freetype-2.14.1.tar.xz https://download.savannah.gnu.org/releases/freetype/freetype-2.14.1.tar.xz
	unpack freetype-2.14.1.tar.xz freetype
	meson_build freetype -Dbrotli=disabled -Dbzip2=disabled -Dharfbuzz=disabled -Dpng=disabled -Dzlib=system -Dtests=disabled
	mark freetype
fi
if ! done_already fribidi; then
	get fribidi-1.0.16.tar.xz https://github.com/fribidi/fribidi/releases/download/v1.0.16/fribidi-1.0.16.tar.xz
	unpack fribidi-1.0.16.tar.xz fribidi
	meson_build fribidi -Ddocs=false -Dtests=false -Dbin=false
	mark fribidi
fi
if ! done_already harfbuzz; then
	get harfbuzz-12.3.0.tar.xz https://github.com/harfbuzz/harfbuzz/releases/download/12.3.0/harfbuzz-12.3.0.tar.xz
	unpack harfbuzz-12.3.0.tar.xz harfbuzz
	meson_build harfbuzz -Dtests=disabled -Ddocs=disabled -Dutilities=disabled -Dbenchmark=disabled -Dfreetype=enabled -Dglib=disabled -Dgobject=disabled -Dicu=disabled -Dcairo=disabled -Dintrospection=disabled
	mark harfbuzz
fi
if ! done_already libass; then
	get libass-0.17.4.tar.xz https://github.com/libass/libass/releases/download/0.17.4/libass-0.17.4.tar.xz
	unpack libass-0.17.4.tar.xz libass
	meson_build libass -Dfontconfig=disabled -Drequire-system-font-provider=false -Dtest=disabled -Dprofile=disabled -Dcompare=disabled -Dfuzz=disabled $( [ $system = windows ] && echo -Ddirectwrite=enabled )
	mark libass
fi
if [ "$system" = windows ] && ! done_already spirv-cross; then
	get SPIRV-Cross-1.4.350.0.tar.gz https://github.com/KhronosGroup/SPIRV-Cross/archive/refs/tags/vulkan-sdk-1.4.350.0.tar.gz
	unpack SPIRV-Cross-1.4.350.0.tar.gz spirv-cross
	cmake_build spirv-cross -DSPIRV_CROSS_SHARED=OFF -DSPIRV_CROSS_STATIC=ON -DSPIRV_CROSS_CLI=OFF -DSPIRV_CROSS_ENABLE_TESTS=OFF
	# mpv asks for the shared one by its name; the static one has the same functions
	sed 's/^Name:.*/Name: spirv-cross-c-shared/; s/-lspirv-cross-c$/-lspirv-cross-c -lspirv-cross-glsl -lspirv-cross-hlsl -lspirv-cross-msl -lspirv-cross-cpp -lspirv-cross-reflect -lspirv-cross-util -lspirv-cross-core -lstdc++/' \
		"$prefix/lib/pkgconfig/spirv-cross-c.pc" >"$prefix/lib/pkgconfig/spirv-cross-c-shared.pc"
	cat "$prefix/lib/pkgconfig/spirv-cross-c-shared.pc"
	mark spirv-cross
fi
if [ "$system" = windows ] && ! done_already shaderc; then
	if [ ! -d "$sources/shaderc-2026.2" ]; then
		get shaderc-2026.2.tar.gz https://github.com/google/shaderc/archive/refs/tags/v2026.2.tar.gz
		unpack shaderc-2026.2.tar.gz "$sources/shaderc-2026.2.part"
		(cd "$sources/shaderc-2026.2.part" && python3 utils/git-sync-deps)
		mv "$sources/shaderc-2026.2.part" "$sources/shaderc-2026.2"
	fi
	# its own parts, at the revisions its authors have tried together: versions.txt has them too
	for d in glslang spirv-tools spirv-headers; do
		c=$(git -c safe.directory='*' -C "$sources/shaderc-2026.2/third_party/$d" rev-parse HEAD)
		grep -q "^$c $d " "$here/versions.txt" || { echo "$d is at $c, not at the one in versions.txt"; exit 1; }
	done
	rm -rf shaderc; cp -r "$sources/shaderc-2026.2" shaderc
	cmake_build shaderc -DSHADERC_SKIP_TESTS=ON -DSHADERC_SKIP_EXAMPLES=ON -DSHADERC_SKIP_EXECUTABLES=ON -DSHADERC_SKIP_COPYRIGHT_CHECK=ON -DSPIRV_SKIP_TESTS=ON -DENABLE_GLSLANG_BINARIES=OFF
	cp "$prefix/lib/pkgconfig/shaderc_combined.pc" "$prefix/lib/pkgconfig/shaderc.pc"
	sed -i.bak 's/-lshaderc_combined.*/-lshaderc_combined -lstdc++/' "$prefix/lib/pkgconfig/shaderc.pc"
	mark shaderc
fi
if ! done_already libplacebo; then
	clone libplacebo https://code.videolan.org/videolan/libplacebo.git v7.387.0
	meson_build libplacebo -Ddemos=false -Dtests=false -Dopengl=enabled -Dvulkan=disabled -Dshaderc=disabled -Dglslang=disabled -Dlcms=disabled -Dlibdovi=disabled -Dunwind=disabled -Dxxhash=disabled -Dd3d11=disabled
	if [ "$system" = linux ]; then
		# the few parts of the C++ library it uses go inside libmpv: the one of the system is not always there, or not loaded
		sed -i 's/-lstdc++//g; s/^Libs:.*/& -l:libstdc++.a/' "$prefix/lib/pkgconfig/libplacebo.pc"
	fi
	mark libplacebo
fi
if ! done_already mpv; then
	get mpv-0.42.0.tar.gz https://github.com/mpv-player/mpv/archive/refs/tags/v0.42.0.tar.gz
	unpack mpv-0.42.0.tar.gz mpv
	if [ "$system" = macos ]; then
		# without Vulkan two Swift files are left out that the others need
		cp mpv/meson.build meson.build.of-mpv
		python3 - mpv/meson.build <<'END'
import sys
p = sys.argv[1]
s = open(p).read()
for a, b in (("if features['cocoa'] and features['vulkan'] and features['swift']\n", "if features['cocoa'] and features['swift']\n"),
		("    sources += files('video/out/vulkan/context_mac.m')\n", "    if features['vulkan']\n        sources += files('video/out/vulkan/context_mac.m')\n    endif\n")):
	assert s.count(a) == 1, a
	s = s.replace(a, "# changed for HD Satelit Mirror, 31 December 2026: also without Vulkan\n" + b)
open(p, "w").write(s)
END
	fi
	o=(-Dauto_features=disabled -Dgpl=false -Dcplayer=false -Dlibmpv=true -Dbuild-date=false -Dgl=enabled -Dplain-gl=enabled -Dzlib=enabled -Dvector=enabled)
	if [ "$system" = windows ]; then
		o+=(-Dwin32-threads=enabled -Dwasapi=enabled -Dd3d11=enabled -Dshaderc=enabled -Dspirv-cross=enabled -Dd3d-hwaccel=enabled -Dcuda-hwaccel=enabled -Dcuda-interop=enabled)
	elif [ "$system" = macos ]; then
		o+=(-Dcoreaudio=enabled -Dcocoa=enabled -Dswift-build=enabled -Dgl-cocoa=enabled -Dvideotoolbox-gl=enabled)
	else
		o+=("-Dc_link_args=['-static-libgcc', '-Wl,--exclude-libs,ALL']" -Dpulse=enabled -Dalsa=enabled -Degl=enabled -Dvaapi=enabled -Dvaapi-drm=enabled -Ddrm=enabled -Dcuda-hwaccel=enabled -Dcuda-interop=enabled)
	fi
	meson setup mpv/_b mpv "${cross[@]}" --prefix="$prefix" --libdir=lib --buildtype=release --default-library=shared -Dprefer_static=true --wrap-mode=nodownload "${o[@]}" || { tail -40 mpv/_b/meson-logs/meson-log.txt; exit 1; }
	ninja -C mpv/_b -j$jobs
	ninja -C mpv/_b install >/dev/null
	mark mpv
fi
if [ "$system" = linux ] && ! done_already sdl; then
	get SDL3-3.4.22.tar.gz https://github.com/libsdl-org/SDL/releases/download/release-3.4.22/SDL3-3.4.22.tar.gz
	unpack SDL3-3.4.22.tar.gz sdl
	cmake_build sdl -DSDL_SHARED=ON -DSDL_STATIC=OFF -DSDL_TESTS=OFF -DSDL_EXAMPLES=OFF -DSDL_DEPS_SHARED=ON -DSDL_KMSDRM=OFF -DSDL_UNIX_CONSOLE_BUILD=OFF
	get SDL3_ttf-3.2.2.tar.gz https://github.com/libsdl-org/SDL_ttf/releases/download/release-3.2.2/SDL3_ttf-3.2.2.tar.gz
	unpack SDL3_ttf-3.2.2.tar.gz sdl_ttf
	cmake_build sdl_ttf '-DCMAKE_INSTALL_RPATH=$ORIGIN' -DBUILD_SHARED_LIBS=ON -DSDLTTF_SAMPLES=OFF -DSDLTTF_PLUTOSVG=OFF -DSDLTTF_HARFBUZZ=ON -DSDLTTF_VENDORED=OFF
	mark sdl
fi
# the licences of all of them go with the packages
l=$out/licenses; rm -rf "$l"; mkdir -p "$l"
cp mpv/LICENSE.LGPL "$l/mpv-LGPL-2.1.txt"; cp mpv/Copyright "$l/mpv-copyright.txt"
cp ffmpeg/COPYING.LGPLv2.1 "$l/FFmpeg-LGPL-2.1.txt"; cp ffmpeg/LICENSE.md "$l/FFmpeg.txt"
cp libplacebo/LICENSE "$l/libplacebo-LGPL-2.1.txt"; cp libass/COPYING "$l/libass.txt"; cp dav1d/COPYING "$l/dav1d.txt"
cp freetype/docs/FTL.TXT "$l/FreeType-FTL.txt"; cp harfbuzz/COPYING "$l/HarfBuzz.txt"; cp fribidi/COPYING "$l/FriBidi-LGPL-2.1.txt"; cp zlib/LICENSE "$l/zlib.txt"
if [ "$system" = macos ]; then diff -u meson.build.of-mpv mpv/meson.build >"$l/mpv-changes.txt" || true; fi
if [ "$system" = linux ]; then sed -n '1,/\*\//p' libdrm/xf86drm.h >"$l/libdrm.txt"; cp libdisplay-info/LICENSE "$l/libdisplay-info.txt"; fi
if [ "$system" = windows ]; then
	cp shaderc/LICENSE "$l/shaderc-Apache-2.0.txt"; cp shaderc/third_party/glslang/LICENSE.txt "$l/glslang.txt"; cp shaderc/third_party/spirv-tools/LICENSE "$l/SPIRV-Tools-Apache-2.0.txt"; cp spirv-cross/LICENSE "$l/SPIRV-Cross-Apache-2.0.txt"
fi
# and of the parts every compiled program takes with it: the C and C++ runtime
if [ "$system" = windows ]; then
	cp /usr/share/doc/mingw-w64-common/copyright "$l/mingw-w64-runtime.txt"; cp /usr/share/doc/gcc-mingw-w64-base/copyright "$l/GCC-runtime.txt"
elif [ "$system" = linux ]; then
	cp /usr/share/doc/libstdc++6/copyright "$l/GCC-runtime.txt"
fi
cp "$here/versions.txt" "$l/versions.txt"
if [ "$system" = windows ]; then
	cp "$prefix/bin/libmpv-2.dll" "$out/" && $T-strip "$out/libmpv-2.dll"
	$T-objdump -p "$out/libmpv-2.dll" | grep "DLL Name"
elif [ "$system" = macos ]; then
	cp -L "$prefix/lib/libmpv.2.dylib" "$out/" && strip -x "$out/libmpv.2.dylib"
	otool -L "$out/libmpv.2.dylib"
	if otool -L "$out/libmpv.2.dylib" | tail -n +3 | grep -v -E '^[[:space:]]*(/usr/lib/|/System/)'; then echo "it needs something that is not part of the system"; exit 1; fi
else
	for f in libmpv.so.2 libSDL3.so.0 libSDL3_ttf.so.0; do cp -L "$prefix/lib/$f" "$out/" && strip --strip-unneeded "$out/$f"; done
	for f in "$out"/*.so*; do
		echo "$f"; objdump -p "$f" | grep NEEDED
		if ldd -r "$f" 2>&1 | grep "undefined symbol"; then echo "$f is not whole"; exit 1; fi
	done
	objdump -T "$out"/*.so* | grep -o 'GLIBC_[0-9.]*' | sort -Vu | tail -1
fi
ls -la "$out"
