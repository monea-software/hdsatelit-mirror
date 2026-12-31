#!/bin/bash
# Copyright (C) 2026 moneasoftware.com (Monea Eduard) & hdsatelit.com (HD Satelit)
# SPDX-License-Identifier: GPL-2.0-only
#
# The names of people, on Linux: the .deb and the AppImage for somebody whose home folder has letters outside of the simple ones; the AppImage also lies in such
# a folder and unpacks itself into one. With the usual locale and with none. Against a receiver that is not real, in a clean system, without sound.
#   bash tools/try_paths_linux.sh IMAGE PACKAGES CHANNEL.ts WORK
set -e
image=$1 packages=$2 channel=$3 work=$(mkdir -p "$4" && cd "$4" && pwd)
here=$(cd "$(dirname "$0")" && pwd)
docker run --rm -v "$work:/w" "$image" sh -c 'rm -rf /w/*'
mkdir -p "$work/tools"; cp "$here"/*.py "$work/tools/"; cp "$packages"/*.deb "$packages"/*.AppImage "$work/"; cp "$channel" "$work/channel.ts"
cat >"$work/one.py" <<'IN'
import json, os, sys, time
sys.path.insert(0, "/w/tools")
from fake_receiver import Receiver
from try_unix import Program
what, exe = sys.argv[1], sys.argv[2]
r = Receiver("127.0.0.2", stream="/w/channel.ts").start()
kept = os.path.join(os.environ["HOME"], ".config/HDSatelitMirror/settings.json")

def go(search, volume=None):
	with Program(exe, ["--probe", "--verbose", "--search", search, "--mpv", "ao=null"]) as x:
		t = time.time()
		while time.time() - t < 90:
			s = x.state()
			if s.get("shown") and s.get("audio-codec-name") and s["frames"] > 20:
				break
			time.sleep(.2)
		else:
			raise AssertionError("no picture: %s\n%s" % (json.dumps(s, ensure_ascii=False), "\n".join(x.log[-20:])))
		if volume:
			x.order("text -")
			x.order("text -")
			time.sleep(.5)
		s["volume"] = x.state()["volume"]
	assert x.code(8000) == 0, x.code()
	return s
try:
	s = go("127.0.0.2:8099", True)
	d = json.load(open(kept))
	assert d["volume"] == 90 and d["receiver"]["mac"] == r.mac, d
	n = r.layers
	assert go("127.0.0.9:8099")["volume"] == 90 and r.layers > n
	print("GOOD %s: found, picture %s %s, sound %s; remembered at the second start, in %s" % (what, s["video-format"], s["picture"], s["audio-codec-name"], kept), flush=True)
except Exception as e:
	print("BAD  %s: %s: %s" % (what, type(e).__name__, str(e)[:1500]), flush=True)
finally:
	r.stop()
IN
cat >"$work/in.sh" <<'IN'
export DEBIAN_FRONTEND=noninteractive
apt-get update -qq >/dev/null
apt-get install -y -qq --no-install-recommends xvfb python3 libegl1 libgl1-mesa-dri >/dev/null 2>&1
apt-get install -y -qq --no-install-recommends /w/hdsatelit-mirror_*.deb >/dev/null 2>&1
useradd tester; . /etc/os-release; echo "== $PRETTY_NAME"
# not xvfb-run: it does not bear a TMPDIR with spaces
Xvfb :77 -ac -nolisten tcp -screen 0 1280x800x24 >/dev/null 2>&1 & sleep 2
for name in simple "Zoe Żółć ăîșț" "Николай Ёжиков" "محمد علي" "Ionuț Žoltán 山田 太郎 & Söhne's (2) 100%"; do
	h="/home/$name"; mkdir -p "$h/Descărcări" "$h/tmp"; cp /w/HDSatelit-Mirror-*.AppImage "$h/Descărcări/HD Satelit Mirror ăîșț.AppImage"; chmod 755 "$h/Descărcări/"*.AppImage; chown -R tester "$h"
	for locale in C.UTF-8 POSIX; do
		run() { su tester -s /bin/bash -c 'export DISPLAY=:77 HOME="$1" LC_ALL="$2" TMPDIR="$1/tmp" APPIMAGE_EXTRACT_AND_RUN=1 LIBGL_ALWAYS_SOFTWARE=1 PYTHONIOENCODING=utf-8 PYTHONUTF8=1; cd "$HOME"; python3 /w/one.py "$3" "$4"' x "$h" $locale "$1" "$2" 2>&1 | grep -E "^(GOOD|BAD)|^[0-9:. ]* *\[|Error"; rm -rf "$h/.config"; }
		run ".deb, $name, $locale" /usr/bin/hdsatelit-mirror
		run "AppImage, $name, $locale" "$h/Descărcări/HD Satelit Mirror ăîșț.AppImage"
	done
done
chmod -R a+rwX /w
IN
docker run --rm --cpus "${CPUS:-6}" --memory 5g -v "$work:/w" "$image" bash /w/in.sh 2>&1 | tee "$work/result.txt"
! grep -q "^BAD" "$work/result.txt"
