# Copyright (C) 2026 moneasoftware.com (Monea Eduard) & hdsatelit.com (HD Satelit)
# SPDX-License-Identifier: GPL-2.0-only
# The place where the libraries of HD Satelit Mirror are built (build.sh): BASE=ubuntu:22.04 for Linux (so that they run on every system from
# 2022 on), BASE=ubuntu:24.04 for Windows (a newer cross compiler).
ARG BASE=ubuntu:22.04
FROM ${BASE}
ENV DEBIAN_FRONTEND=noninteractive
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates curl git make cmake ninja-build nasm pkg-config python3 python3-pip python3-venv xz-utils \
	gcc g++ autoconf automake libtool gperf file patch \
	$( . /etc/os-release; if [ "$VERSION_ID" = 24.04 ]; then echo gcc-mingw-w64-x86-64-posix g++-mingw-w64-x86-64-posix mingw-w64-tools; else echo \
	libpciaccess-dev hwdata libpulse-dev libasound2-dev libva-dev libdrm-dev libegl-dev libgl-dev libgbm-dev libssl-dev \
	libx11-dev libxext-dev libxrandr-dev libxcursor-dev libxfixes-dev libxi-dev libxss-dev libxtst-dev libxkbcommon-dev libwayland-dev wayland-protocols libdecor-0-dev libdbus-1-dev \
	libpipewire-0.3-dev libudev-dev libibus-1.0-dev; fi ) \
	&& rm -f /usr/lib/x86_64-linux-gnu/libssl.a /usr/lib/x86_64-linux-gnu/libcrypto.a   # the ones of the system are used, which it keeps up to date
RUN python3 -m venv /opt/meson && /opt/meson/bin/pip install -q meson==1.9.1 jinja2 && ln -s /opt/meson/bin/meson /usr/local/bin/meson
