#!/bin/bash
# Copyright (C) 2026 moneasoftware.com (Monea Eduard) & hdsatelit.com (HD Satelit)
# SPDX-License-Identifier: GPL-2.0-only
#
# Tries the packages for Linux in a clean system, as a normal user, on a screen nobody sees, against receivers that are not real:
#   bash tools/try_linux.sh IMAGE deb|appimage PACKAGES CHANNEL.ts WORK [name of a test...]
# IMAGE: ubuntu:22.04, ubuntu:24.04, debian:trixie ... PACKAGES: the folder of packaging/linux/build.sh. CHANNEL.ts: tools/make_channel.sh. WORK: a folder
# of its own, emptied first. At the end the sound is listened to, through the sound server of the system, into a sink that nobody hears.
set -e
image=$1 kind=$2 packages=$3 channel=$4 work=$(mkdir -p "$5" && cd "$5" && pwd); shift 5
here=$(cd "$(dirname "$0")" && pwd)
docker run --rm -v "$work:/w" "$image" sh -c 'rm -rf /w/*'
mkdir -p "$work/tools" "$work/texts" "$work/shots"
cp "$here"/*.py "$work/tools/"; cp "$here"/../texts/*.json "$work/texts/"; cp "$packages"/* "$work/"
cp "$channel" "$work/channel.ts"; for k in sd uhd radio; do [ -e "${channel%.ts}-$k.ts" ] && cp "${channel%.ts}-$k.ts" "$work/channel-$k.ts"; done
cat >"$work/sound.py" <<'IN'
import os, sys, time
sys.path.insert(0, "/w/tools"); sys.argv = ["x", sys.argv[1], "/w/channel.ts", "/tmp/shots"]
os.environ.update(MIRROR_MPV="volume=100", MIRROR_PATIENCE="4")
import try_program as t
r = t.Receiver("127.0.0.2", stream=t.TS).start()
with t.Run("--search", t.A) as x:
	x.wait("picture", lambda s: s.get("shown"), 60); time.sleep(5); s = x.p.state()
	print({k: s.get(k) for k in ("current-ao", "audio-codec-name", "frames", "hwdec-current", "picture")})
r.stop()
IN
cat >"$work/in.sh" <<'IN'
export DEBIAN_FRONTEND=noninteractive
apt-get update -qq >/dev/null
useradd -m tester; chmod -R a+rwX /w
if [ $KIND = deb ]; then
	# before anything else: what the tests bring along would hide what the package forgets to ask for
	apt-get install -y -qq --no-install-recommends /w/hdsatelit-mirror_*.deb 2>&1 | tail -1
	wrong=$(ldd -r /usr/lib/hdsatelit-mirror/lib*.so.* 2>&1 | grep -E "undefined symbol|not found" | sort -u)
	[ -z "$wrong" ] && echo "GOOD on an empty system the package brings all that it needs" || echo "BAD  on an empty system something is missing: $wrong"
	P=/usr/bin/hdsatelit-mirror
else
	cd /opt; cp /w/HDSatelit-Mirror-*.AppImage m.AppImage; ./m.AppImage --appimage-extract >/dev/null; chmod -R a+rX squashfs-root
	P=/opt/squashfs-root/AppRun
fi
apt-get install -y -qq --no-install-recommends xvfb xauth python3 libegl1 libgl1-mesa-dri >/dev/null 2>&1
. /etc/os-release; echo "== $PRETTY_NAME, $KIND: $($P --version)"
su tester -c "cd /w && MIRROR_PATIENCE=4 LIBGL_ALWAYS_SOFTWARE=1 xvfb-run -a -s '-screen 0 1280x800x24' python3 tools/try_program.py $P channel.ts shots $TESTS" 2>&1
apt-get install -y -qq --no-install-recommends pulseaudio pulseaudio-utils >/dev/null 2>&1
su tester -c "export XDG_RUNTIME_DIR=/tmp/rt; mkdir -p -m 700 /tmp/rt /tmp/shots; pulseaudio -D --exit-idle-time=-1 -n -L 'module-null-sink sink_name=null' -L module-native-protocol-unix; sleep 2
timeout 40 parec -d null.monitor --rate=48000 --channels=2 --format=s16le >/tmp/sound.raw & sleep 1; LIBGL_ALWAYS_SOFTWARE=1 xvfb-run -a python3 /w/sound.py $P; sleep 1"
python3 -c "
import array; a = array.array('h'); b = open('/tmp/sound.raw', 'rb').read(); a.frombytes(b[:len(b) // 2 * 2]); m = max(map(abs, a)) if a else 0
print('GOOD' if m > 500 else 'BAD ', 'sound through PulseAudio: loudest sample', m)"
if [ $KIND = deb ]; then apt-get remove -y -qq hdsatelit-mirror >/dev/null 2>&1; [ ! -e /usr/lib/hdsatelit-mirror ] && echo "GOOD taken out, nothing left in /usr/lib"; fi
chmod -R a+rwX /w
IN
docker run --rm --cpus "${CPUS:-6}" --memory 5g -v "$work:/w" -e KIND="$kind" -e TESTS="$*" "$image" bash /w/in.sh 2>&1 | tee "$work/result.txt"
! grep -q "^BAD" "$work/result.txt"
