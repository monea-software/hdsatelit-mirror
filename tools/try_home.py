# Copyright (C) 2026 moneasoftware.com (Monea Eduard) & hdsatelit.com (HD Satelit)
# SPDX-License-Identifier: GPL-2.0-only
"""The program with its own settings folder, in the HOME it is given: found by the search, picture and sound, remembered at the second start (Linux and Mac).
    HOME=... python3 tools/try_home.py PROGRAM CHANNEL.ts NAME_OF_THE_TEST"""
import json
import os
import sys
import time

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from fake_receiver import Receiver  # noqa: E402
from try_unix import Program  # noqa: E402

exe, channel, what = sys.argv[1:4]
r = Receiver("127.0.0.2", stream=channel).start()
kept = os.path.join(os.environ["HOME"], "Library/Application Support" if sys.platform == "darwin" else ".config", "HDSatelitMirror/settings.json")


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
	sys.exit(1)
finally:
	r.stop()
