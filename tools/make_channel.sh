#!/bin/bash
# Copyright (C) 2026 moneasoftware.com (Monea Eduard) & hdsatelit.com (HD Satelit)
# SPDX-License-Identifier: GPL-2.0-only
# Six seconds of channels that are not real, like the ones of a satellite, for tools/try_program.py:
#   bash tools/make_channel.sh channel.ts
# channel.ts (1080i, H.264, MPEG and Dolby sound), and beside it channel-sd.ts (576i, MPEG-2, MPEG sound), channel-uhd.ts (2160p, HEVC in 10 bits,
# Dolby Digital Plus) and channel-radio.ts (sound only).
set -e
out=${1%.ts}
f() { ffmpeg -hide_banner -loglevel error -y "$@"; }
tones=(-f lavfi -i "sine=f=440:r=48000" -f lavfi -i "sine=f=880:r=48000")
f -f lavfi -i "testsrc2=s=1920x1080:r=50,format=yuv420p,tinterlace=interleave_top,setfield=tff" "${tones[@]}" -t 6 -map 0:v -map 1:a -map 2:a -c:v libx264 -preset veryfast -b:v 5M -maxrate 6M -bufsize 6M -g 12 -bf 2 \
	-flags +ilme+ildct -x264opts tff=1 -c:a:0 mp2 -b:a:0 192k -c:a:1 ac3 -b:a:1 384k -metadata:s:a:0 language=deu -metadata:s:a:1 language=eng -f mpegts "$out.ts"
f -f lavfi -i "testsrc2=s=720x576:r=50,format=yuv420p,tinterlace=interleave_top,setfield=tff" "${tones[@]}" -t 6 -map 0:v -map 1:a -c:v mpeg2video -b:v 4M -maxrate 6M -bufsize 1.8M -g 12 -bf 2 -flags +ilme+ildct -aspect 16:9 -c:a mp2 -b:a 192k \
	-f mpegts "$out-sd.ts"
f -f lavfi -i "testsrc2=s=3840x2160:r=50,format=yuv420p10le" "${tones[@]}" -t 6 -map 0:v -map 1:a -c:v libx265 -preset ultrafast -x265-params log-level=error:keyint=25 -b:v 12M -c:a eac3 -b:a 256k -f mpegts "$out-uhd.ts"
f "${tones[@]}" -t 6 -map 0:a -c:a mp2 -b:a 192k -f mpegts "$out-radio.ts"
