# Copyright (C) 2026 moneasoftware.com (Monea Eduard) & hdsatelit.com (HD Satelit)
# SPDX-License-Identifier: GPL-2.0-only
"""The names of people: the installer and the program for somebody whose folders have letters outside of the simple ones (Zoe Żółć ăîșț, Cyrillic, Arabic).
USERPROFILE, APPDATA, LOCALAPPDATA, TEMP, the installer itself and the folder of the program are all under such a name. On a desktop nobody sees, without sound,
with a receiver that is not real.

    python tools/try_paths.py INSTALLER.exe CHANNEL.ts WORK_FOLDER [name...]"""
import json
import os
import shutil
import sys
import threading
import time

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
SETUP, TS, WORK = (os.path.abspath(x) for x in sys.argv[1:4])
NAMES = sys.argv[4:] or ["Zoe Żółć ăîșț", "Николай Ёжиков", "محمد علي", "Ionuț Józef Žoltán 山田 太郎 & Söhne's (2) 100%"]
sys.argv = [sys.argv[0], SETUP, WORK, WORK]
import try_installer as I  # noqa: E402
from fake_receiver import Receiver  # noqa: E402
from try_windows import Program, k32, u32  # noqa: E402

A = "127.0.0.2:8099"


def say(ok, name, more=""):
	print("%s %s%s" % ("GOOD" if ok else "BAD ", name, more and ": " + str(more)), flush=True)
	return ok


def wait(p, good, limit=90):
	t = time.time()
	while time.time() - t < limit:
		s = p.state()
		if good(s):
			return s
		time.sleep(.2)
	raise AssertionError("not after %d s: %s\n%s" % (limit, json.dumps(s, ensure_ascii=False), "\n".join(p.log[-25:])))


def one(name):
	print("== " + name, flush=True)
	home = os.path.join(WORK, name)
	roaming, local = os.path.join(home, "AppData", "Roaming"), os.path.join(home, "AppData", "Local")
	temp, down = os.path.join(local, "Temp"), os.path.join(home, "Downloads")
	place = os.path.join(local, "Programs", "HD Satelit Mirror")
	for d in (roaming, temp, down):
		os.makedirs(d)
	setup = os.path.join(down, os.path.basename(SETUP))
	shutil.copyfile(SETUP, setup)
	exe, kept = os.path.join(place, "hdsatelit-mirror.exe"), os.path.join(roaming, "HDSatelitMirror", "settings.json")
	env = dict(USERPROFILE=home, APPDATA=roaming, LOCALAPPDATA=local, TEMP=temp, TMP=temp)
	r = Receiver("127.0.0.2", stream=TS, name="FAKE ONE").start()
	b = I.Bench()
	b.env = {k: v for k, v in os.environ.items() if k.upper() not in env and k != "HDS_MIRROR_FOLDER"}
	b.env.update(env)
	assert not I.installed(), "it is already installed here: not touched"
	try:
		# what the installer opens at the end may not be heard: a receiver that is remembered, and no sound
		os.makedirs(os.path.dirname(kept))
		with open(kept, "w") as f:
			json.dump({"receiver": {"address": A, "name": "FAKE ONE", "image": "HD Satelit 0.8.2", "mac": r.mac}, "volume": 0, "opened": 9}, f)
		line = [setup, "/PROBE=yes", "/DIR=" + place, "/CURRENTUSER", "/NORESTART"]
		p = b.run(line)
		h = b.wait("the installer", b.wizard)
		time.sleep(.5)
		u32.PostMessageW(I.button(b, h), 0xF5, 0, 0)
		g = b.wait("the program, by itself", b.program, 240)
		assert b.code(p, 60) == 0 and os.path.exists(exe)
		b.wait("its picture is asked for", lambda: r.layers >= 1 and r.streams >= 1, 60)
		journal = os.path.join(os.path.dirname(kept), "journal.txt")
		b.wait("a picture in its journal", lambda: "picture after" in open(journal, encoding="utf-8").read(), 60)
		say(True, "installed, opened by the installer, picture from the remembered receiver", [x for x in open(journal, encoding="utf-8").read().splitlines() if "picture after" in x][0][13:])
		u32.PostMessageW(g, 0x10, 0, 0)
		b.wait("closed", lambda: not b.program() and not I.running(exe), 30)

		os.remove(kept)
		with Program(exe, ["--probe", "--verbose", "--search", A, "--mpv", "ao=null"], None, env) as x:
			s = wait(x, lambda s: s.get("shown") and s.get("audio-codec-name") and s["frames"] > 30)
			x.order("text m")
			wait(x, lambda s: not s["empty"])
			x.order("key 1b")
			wait(x, lambda s: s["empty"])
			x.order("text -")
			x.order("text -")
			v = wait(x, lambda s: s["volume"] == 90)["volume"]
			say(True, "first start: found by the search, picture and sound, menu", "%s %s, %s, %s, after %s ms" % (s["video-format"], s["hwdec-current"], s["audio-codec-name"], s["picture"], s["first_ms"]))
		say(x.code(9000) == 0, "it ends with the code 0", x.code())
		d = json.load(open(kept, encoding="utf-8"))
		say(d["volume"] == v and d["receiver"]["mac"] == r.mac, "the settings are in the folder of the person", os.path.relpath(kept, home))
		n = r.layers
		with Program(exe, ["--probe", "--verbose", "--search", "127.0.0.9:8099", "--mpv", "ao=null"], None, env) as x:
			s = wait(x, lambda s: s.get("shown"))
			say(s["volume"] == v and r.layers > n, "second start: the receiver and the volume are remembered", s["volume"])
		assert x.code(9000) == 0
		shaders = os.path.join(os.path.dirname(kept), "shaders")
		say(os.path.isdir(shaders) and len(os.listdir(shaders)) > 0, "what the graphics card has compiled is kept there too", len(os.listdir(shaders)) if os.path.isdir(shaders) else None)

		d["volume"] = 0          # the next one is opened by the installer again
		json.dump(d, open(kept, "w"))
		q = b.run([exe])
		g = b.wait("open before the update", b.program, 60)
		p = b.run(line)
		h = b.wait("the installer over the program that runs", b.wizard)
		time.sleep(.5)
		u32.PostMessageW(I.button(b, h), 0xF5, 0, 0)
		b.wait("the old window closed", lambda: b.program() != g, 60)
		g = b.wait("the new one open", b.program, 240)
		say(b.code(p, 60) == 0 and b.code(q, 10) == 0 and not [x for x in b.windows() if x[2] in ("#32770", "TMessageForm")], "updated over the program that was running")

		t = time.time()
		q = b.run([os.path.join(place, "unins000.exe"), "/VERYSILENT", "/SUPPRESSMSGBOXES", "/NORESTART"])
		c = b.code(q, 90)
		b.wait("taken out, though it was running", lambda: not I.installed() and not os.path.exists(exe) and not b.program(), 60)
		time.sleep(1.5)
		say(c == 0 and (not os.path.isdir(place) or not os.listdir(place)), "uninstalled while it was running", "code %s, %.0f s" % (c, time.time() - t))
		return True
	except Exception as e:
		say(False, name, "%s: %s" % (type(e).__name__, str(e)[:3000]))
		if I.installed() and os.path.exists(os.path.join(place, "unins000.exe")):
			b.code(b.run([os.path.join(place, "unins000.exe"), "/VERYSILENT", "/SUPPRESSMSGBOXES", "/NORESTART"]), 90)
		return False
	finally:
		r.stop()
		time.sleep(1)
		shutil.rmtree(home, ignore_errors=True)


if __name__ == "__main__":
	os.makedirs(WORK, exist_ok=True)
	sys.stdout.reconfigure(encoding="utf-8")
	done = []
	for n in NAMES:
		t = threading.Thread(target=lambda: done.append(one(n)))          # each its own thread: a desktop belongs to a thread
		t.start()
		t.join()
	sys.exit(0 if all(done) and len(done) == len(NAMES) else 1)
