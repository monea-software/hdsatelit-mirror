# Copyright (C) 2026 moneasoftware.com (Monea Eduard) & hdsatelit.com (HD Satelit)
# SPDX-License-Identifier: GPL-2.0-only
"""The tests of the whole program against receivers that are not real (fake_receiver.py), on Windows (a desktop nobody sees) or on Linux (any
display, for example xvfb-run). A stream of a few seconds of any channel is needed.

    python tools/try_program.py PROGRAM CHANNEL.ts FOLDER_FOR_THE_PICTURES [name of a test...]"""
import json
import os
import shutil
import sys
import tempfile
import time

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from fake_receiver import Receiver, only_tables, without

if os.name == "nt":
	from try_windows import Program
else:
	from try_unix import Program

EXE, TS, OUT = os.path.abspath(sys.argv[1]), os.path.abspath(sys.argv[2]), os.path.abspath(sys.argv[3])
A, B, C = "127.0.0.2:8099", "127.0.0.3:8099", "127.0.0.4:8099"
UP, DOWN, LEFT, RIGHT, ENTER, ESC = "key 40000052", "key 40000051", "key 40000050", "key 4000004f", "key d", "key 1b"
MPV = os.environ.get("MIRROR_MPV", "ao=null")
PATIENCE = float(os.environ.get("MIRROR_PATIENCE", "1"))          # larger on a computer that does ten other things


class Run(object):
	last = None

	def __init__(self, *args, keep=None, language="en"):
		Run.last = self
		self.folder = keep or tempfile.mkdtemp(prefix="mirror-")
		self.p = Program(EXE, ["--probe", "--verbose", "--language", language, "--mpv", MPV] + list(args), self.folder)

	def __enter__(self):
		return self

	def __exit__(self, kind, *a):
		self.p.__exit__(kind, *a)
		c = self.p.code(5000)
		if os.environ.get("MIRROR_LINES"):          # only these lines of the journal, also when all is well
			print("\n".join("  | " + l for l in self.p.log if os.environ["MIRROR_LINES"] in l), flush=True)
		if kind is None and c != 0:
			raise AssertionError("it ended with the code %s" % (c if c is None else hex(c & 0xffffffff)))

	def wait(self, what, good, limit=20):
		self.p.state()          # a busy computer may need long to open the window: only from there on is the time counted
		limit *= PATIENCE
		t = time.time()
		while time.time() - t < limit:
			s = self.p.state()
			if good(s):
				return s
			time.sleep(.1)
		raise AssertionError("%s: not after %d s: %s\n%s" % (what, limit, json.dumps(s), "\n".join(l for l in self.p.log[-15:])))

	def shot(self, name):
		time.sleep(.15)
		self.p.order("shot " + os.path.join(OUT, name + ".png"))

	def do(self, *orders):
		for o in orders:
			self.p.order(o)


def sheet(s, text=""):
	return "sheet" in s and text in json.dumps(s["sheet"], ensure_ascii=False)


def test_only_one():
	"""The only receiver of the house opens by itself, plays, and answers to the keys and to the mouse; another image beside it is not mentioned."""
	r, o = Receiver("127.0.0.2", stream=TS).start(), Receiver("127.0.0.3", kind="other", name="OTHER", mac="02:00:00:00:00:02").start()
	try:
		with Run("--search", A + "," + B) as x:
			s = x.wait("the picture", lambda s: s.get("shown"), 40)
			assert s["service"] == r.service and s["video-format"], s
			x.shot("screen")
			x.do("text m")
			x.wait("the menu", lambda s: not s["empty"])
			x.do(DOWN)
			time.sleep(.5)
			x.shot("menu")
			assert r.keys[:2] == [139, 108] and r.row == 1, r.keys
			# the window is smaller on a small screen, and the picture keeps its shape in it; the same place of the picture everywhere
			W, H = s["size"]
			w = min(W, H * 16 / 9)
			X, Y = round((W - w) / 2 + w * 400 / 1280), round((H - w * 9 / 16) / 2 + w * 300 / 1280)
			x.do("click %d %d" % (X, Y))
			time.sleep(.5)
			c = [m for m in r.mouse if m["fel"] == "clic"][0]
			px, py = (X - (W - w) / 2) / w * 100, (Y - (H - w * 9 / 16) / 2) / (w * 9 / 16) * 100
			assert abs(float(c["xp"]) - px) < .2 and abs(float(c["yp"]) - py) < .2 and r.row == 2, (c, px, py, r.row)
			x.do("wheel -1")
			time.sleep(.4)
			assert r.mouse[-1]["fel"] == "rotita" and r.mouse[-1]["pasi"] == "1", r.mouse[-1]
			k = x.p.state()["keys_ms"]
			x.do("click %d %d 3" % (X, Y))
			x.wait("the menu closed", lambda s: s["empty"])
			assert r.keys[-1] == 174
			x.do("wheel 1", "wheel -3")
			s = x.wait("the volume", lambda s: s["volume"] == 85)
			assert "85%" in s["own"], s["own"]
			n = len(r.keys)
			x.do("key 4000003a", "key 4000003d", "key 4000004b", "text 5", "text l", "key 8")
			time.sleep(1.2)
			assert "85%" in s["own"] and r.keys[n:n + 3] == [398, 401, 402] and "5" in r.texts and "l" in "".join(r.texts) and r.texts[-1] == "\b" and 364 in r.keys, (r.keys[n:], r.texts)
			x.do("move %d %d" % (W // 2, H - 5))
			x.wait("the row of buttons", lambda s: True)
			x.shot("buttons")
			return "first picture %s ms, keys and mouse %s ms" % (s["first_ms"], k)
	finally:
		r.stop(), o.stop()


def test_choice():
	"""Two receivers: a list, the chosen one is remembered, and the next start opens it without a question."""
	r, q = Receiver("127.0.0.2", stream=TS).start(), Receiver("127.0.0.3", stream=TS, name="FAKE TWO", mac="02:00:00:00:00:02").start()
	try:
		with Run("--search", A + "," + B) as x:
			x.wait("the list", lambda s: sheet(s, "FAKE TWO") and sheet(s, "FAKE ONE"))
			x.shot("choice")
			x.do(DOWN, ENTER)
			x.wait("the second one", lambda s: s.get("on") and s["tied"])
			assert q.layers == 1 and r.layers == 0
			f = x.folder
		with Run("--search", A + "," + B, keep=f) as x:
			x.wait("the second one again", lambda s: s.get("on") and s["tied"])
			assert q.layers == 2 and r.layers == 0
	finally:
		r.stop(), q.stop()


def test_nothing():
	with Run("--search", A) as x:
		x.wait("nothing found", lambda s: sheet(s, "No HD Satelit receiver found"))
		x.shot("nothing")
		x.do(RIGHT, ENTER)
		x.wait("the address", lambda s: sheet(s, "Type the address"))
		x.do("text 127.0.0.9:1", ENTER)
		x.wait("nobody there", lambda s: sheet(s, "answers at 127.0.0.9:1"), 30)
		x.do(ESC)
		x.wait("nothing found again", lambda s: sheet(s, "No HD Satelit receiver found"))
		x.do(ESC)
		assert x.p.code(8000) == 0


def test_other_image():
	"""Only a receiver with another image: it is said clearly, with the way to our images."""
	r = Receiver("127.0.0.2", kind="other", stream=TS).start()
	try:
		for l, t in (("en", "does not have HD Satelit"), ("ro", "nu e HD Satelit"), ("pl", "HD Satelit")):
			with Run("--search", A, language=l) as x:
				x.wait("it is said", lambda s: sheet(s, t) and sheet(s, "stb.hdsatelit.com"))
				x.shot("other-" + l)
				assert r.layers == 0 and r.streams == 0
	finally:
		r.stop()


def test_old():
	"""HD Satelit without its screen: to be updated; when it has it, it opens by itself."""
	r = Receiver("127.0.0.2", kind="old", stream=TS).start()
	try:
		with Run("--search", A) as x:
			x.wait("update it", lambda s: sheet(s, "Software update"))
			x.shot("update")
			r.kind = "hdsatelit"
			x.wait("opened by itself", lambda s: s.get("on") and s["tied"])
	finally:
		r.stop()


def test_new_form():
	r = Receiver("127.0.0.2", kind="newform", stream=TS).start()
	try:
		with Run("--search", A) as x:
			x.wait("a newer program is needed", lambda s: sheet(s, "newer version than this program"))
			x.shot("newer")
	finally:
		r.stop()


def test_password():
	r = Receiver("127.0.0.2", kind="password", stream=TS).start()
	try:
		with Run("--search", A) as x:
			x.wait("the question", lambda s: sheet(s, "asks for a password"))
			x.shot("password")
			x.do("key 9", "text wrong", ENTER)
			x.wait("asked again", lambda s: sheet(s, "asks for a password") and sheet(s, "wrong"))
			x.do("key 9", *["key 8"] * 5 + ["text secret", ENTER])
			x.wait("in", lambda s: s.get("on") and s["tied"] and s["shown"], 40)
			f = x.folder
		with Run("--search", A, keep=f) as x:
			x.wait("in without a question", lambda s: s.get("on") and s["tied"])
	finally:
		r.stop()


def test_restart():
	"""The receiver goes away and comes back, also at another address: its screen comes back by itself."""
	r = Receiver("127.0.0.2", stream=TS).start()
	try:
		with Run("--search", A + "," + B) as x:
			x.wait("the picture", lambda s: s.get("shown"), 40)
			r.stop()
			x.wait("it is said", lambda s: s.get("own") or sheet(s, "does not answer"), 15)
			x.wait("the window", lambda s: sheet(s, "does not answer now"), 20)
			x.shot("lost")
			r = Receiver("127.0.0.2", stream=TS).start()
			x.wait("back by itself", lambda s: s.get("on") and s["tied"] and s["shown"], 40)
			r.stop()
			r = Receiver("127.0.0.3", stream=TS).start()
			x.wait("back at another address", lambda s: s.get("on") and s["tied"] and s["shown"], 70)
	finally:
		r.stop()


def test_standby():
	r = Receiver("127.0.0.2", kind="asleep", stream=TS)
	r.standby = True
	r.start()
	try:
		with Run("--search", A) as x:
			x.wait("standby is said", lambda s: "standby" in s.get("line", ""))
			x.shot("standby")
			n = len(r.keys)
			x.do(DOWN)
			time.sleep(.3)
			assert len(r.keys) == n and r.streams == 0
			x.do(ENTER)
			x.wait("awake, with a picture", lambda s: s["asleep"] == 0 and s["shown"] and not s["line"], 30)
			assert r.woken == 1
	finally:
		r.stop()


def test_mouse():
	"""What the wheel and a click do on the screen of the receiver is seen at once, though the picture is behind and the receiver (0.8.2) does not count them as keys."""
	r = Receiver("127.0.0.2", stream=TS).start()
	try:
		with Run("--search", A) as x:
			x.wait("the picture", lambda s: s.get("shown"), 40)
			x.do("text m")
			x.wait("the menu", lambda s: not s["empty"])
			x.do("move 400 300")
			time.sleep(4)          # the last key is far behind
			n = len(x.p.state()["keys_ms"])
			for o in ("wheel -1", "click 400 400", "wheel -1", "wheel 1"):
				x.do(o)
				time.sleep(2)
			s = x.p.state()
			k = s["keys_ms"][n:]
			assert len(k) == 4 and max(k) < 300 * PATIENCE, (k, s["behind_ms"])
			return "from the gesture to the pixels %s ms, the picture %s ms behind" % (k, s["behind_ms"])
	finally:
		r.stop()


def test_sizes():
	"""The window is made larger and smaller while the channel plays, also larger than the screen; everything is drawn for the new size at once."""
	r = Receiver("127.0.0.2", stream=TS).start()
	try:
		with Run("--search", A) as x:
			s = x.wait("the picture", lambda s: s.get("shown"), 40)
			first, l = s["size"], []
			x.do("text m")
			for w, h in ((800, 450), (1000, 700), (640, 400), (1900, 1000), (500, 300), (900, 900), (480, 270), (1280, 720), (700, 420)):
				before = s["size"]
				x.do("size %d %d" % (w, h))
				s = x.wait("the size %d %d" % (w, h), lambda s: s["size"] != before)
				l.append("%dx%d" % tuple(s["size"]))
				time.sleep(.15)
			n = s["frames"]
			x.wait("the picture goes on", lambda s: s["frames"] > n + 10)
			x.shot("sizes")
			return "%dx%d at first, then %s" % (first[0], first[1], " ".join(l))
	finally:
		r.stop()


def test_held():
	"""A key held down: the arrows go on, a letter, Menu and OK are given once."""
	r = Receiver("127.0.0.2", stream=TS).start()
	try:
		with Run("--search", A) as x:
			x.wait("its screen", lambda s: s.get("on") and s["tied"])
			x.do("text m")
			x.wait("the menu", lambda s: not s["empty"])
			for k in ("held m", "held " + ENTER[4:], "held " + ESC[4:], "held 4000003a"):
				for _ in range(12):
					x.do(k)
					time.sleep(.03)
			time.sleep(.5)
			assert r.texts == ["m"] and r.keys == [139], (r.texts, r.keys)
			x.do(DOWN)
			for _ in range(40):
				x.do("held " + DOWN[4:])
				time.sleep(.03)
			time.sleep(.5)
			# the program gives at most one in 120 ms: counted in the time from its first to its last one, however slow the computer is; one may be early
			l = [w for k, w in zip(r.keys, r.when) if k == 108]
			assert len(l) >= 3 and len(l) <= 2 + (l[-1] - l[0]) / .12, [round(w - l[0], 3) for w in l]
			return "Down held: %d times in %.2f s" % (len(l), l[-1] - l[0])
	finally:
		r.stop()


def test_signs():
	"""Every sign reaches a text field of the receiver; without one, + and - are the sound of the program."""
	r = Receiver("127.0.0.2", stream=TS).start()
	want = "ab-c=d+e_f@g.h/i lL-+= 5"
	try:
		with Run("--search", A) as x:
			x.wait("its screen", lambda s: s.get("on") and s["tied"])
			x.do("text -", "text -", "text +")
			x.wait("the sound", lambda s: s["volume"] == 95)
			assert not r.texts, r.texts
			x.do("text m")
			x.wait("the menu", lambda s: not s["empty"])
			x.do("text -")
			x.wait("the sound, with the menu on", lambda s: s["volume"] == 90)
			r.field = ""
			for c in want:
				x.do("text " + c)
			t = time.time()
			while r.field != want and time.time() - t < 10 * PATIENCE:
				time.sleep(.1)
			assert r.field == want and x.p.state()["volume"] == 90, (r.field, r.texts)
	finally:
		r.stop()


def test_addresses():
	"""The router has given the addresses anew: the receiver that was chosen is found at its new one, and the other one gets no key."""
	r = Receiver("127.0.0.2", stream=TS, name="CHOSEN", mac="02:00:00:00:00:01").start()
	with Run("--search", A + "," + B) as x:
		x.wait("the chosen one", lambda s: s.get("on") and s["tied"])
		f = x.folder
	r.stop()
	r, q = Receiver("127.0.0.3", stream=TS, name="CHOSEN", mac="02:00:00:00:00:01").start(), Receiver("127.0.0.2", stream=TS, name="ANOTHER", mac="02:00:00:00:00:02").start()
	try:
		with Run("--search", A + "," + B, keep=f) as x:
			x.wait("the chosen one, at its new address", lambda s: s.get("on") and s["tied"], 40)
			x.do("text m")
			x.wait("the menu", lambda s: not s["empty"])
			assert r.keys == [139] and r.layers == 1 and not q.keys and not q.texts and not q.layers, (r.keys, q.keys, q.texts, q.layers)
		r.stop()
		with Run("--search", A + "," + B, keep=f) as x:
			x.wait("the chosen one is not there: a question", lambda s: sheet(s, "ANOTHER"), 60)
			assert not q.layers
	finally:
		r.stop(), q.stop()


def test_new_mac():
	"""Some receivers have another MAC after every start: the only one of the house is opened without a question, also in a program left open."""
	r, q = Receiver("127.0.0.2", stream=TS, mac="02:00:00:00:00:01").start(), None
	try:
		with Run("--search", A + "," + B) as x:
			x.wait("its screen", lambda s: s.get("on") and s["tied"])
			f = x.folder
			r.stop()
			x.wait("it says so", lambda s: "sheet" in s, 30)
			r = Receiver("127.0.0.2", stream=TS, mac="02:00:00:00:00:07").start()
			t = time.time()
			x.wait("tied again by itself", lambda s: s.get("on") and s["tied"] and r.layers == 1, 25)
			t = time.time() - t
		r.stop()
		r = Receiver("127.0.0.2", stream=TS, mac="02:00:00:00:00:08").start()
		with Run("--search", A + "," + B, keep=f) as x:
			x.wait("the next start", lambda s: s.get("on") and s["tied"], 15)
		r.stop()
		r, q = Receiver("127.0.0.2", stream=TS, mac="02:00:00:00:00:09").start(), Receiver("127.0.0.3", stream=TS, mac="02:00:00:00:00:0A").start()
		with Run("--search", A + "," + B, keep=f) as x:
			x.wait("two of them in the house: a question", lambda s: sum("127.0.0." in x for x in s.get("sheet", {}).get("all", [])) == 2, 60)
			assert not r.layers and not q.layers
		return "back after %.0f s" % t
	finally:
		r.stop()
		if q:
			q.stop()


def test_asleep_again():
	"""Put in standby by somebody, then lost for a while (a laptop that slept, a restart): it comes back by itself and is not woken."""
	r = Receiver("127.0.0.2", stream=TS).start()
	try:
		with Run("--search", A) as x:
			x.wait("the picture", lambda s: s.get("shown"), 40)
			assert r.asked.get("nou") == "1"
			r.standby = True
			r.tell({"s": 1})
			x.wait("standby", lambda s: s["asleep"] == 1 and not s["awake"])
			r.stop()
			x.wait("it says so", lambda s: "sheet" in s, 30)
			r = Receiver("127.0.0.2", stream=TS)
			r.standby = True
			r.start()
			x.wait("tied again", lambda s: s.get("on") and s["tied"], 30)
			time.sleep(1)
			assert x.p.state()["asleep"] == 1 and r.standby and "nou" not in r.asked, r.asked
	finally:
		r.stop()


def test_closing():
	"""Closed while the picture plays, four programs at once so that the graphics card is busy, five times: every one has to end with the code 0."""
	r = Receiver("127.0.0.2", stream=TS).start()
	codes = []
	try:
		for _ in range(5):
			l = [Run("--search", A) for _ in range(4)]
			try:
				for x in l:
					x.wait("the picture", lambda s: s.get("shown"), 60)
				time.sleep(2)
			finally:
				for x in l:
					x.p.leave()
				for x in l:
					codes.append(x.p.code(20000))
					x.p.__exit__(None, None, None)
		assert not any(codes) and None not in codes, codes
		return "%d closings" % len(codes)
	finally:
		r.stop()


def test_starts():
	"""Opened again and again, four at once: MIRROR_STARTS times (100), and every time there is a picture and the code of the end is 0."""
	want = int(os.environ.get("MIRROR_STARTS", "100"))
	r = Receiver("127.0.0.2", stream=TS).start()
	n, longest = 0, 0
	try:
		while n < want:
			l = [Run("--search", A) for _ in range(4)]
			t = time.time()
			for x in l:
				x.wait("the picture, at the start %d" % (n + 1), lambda s: s.get("shown"), 60)
				longest = max(longest, time.time() - t)
				n += 1
			for x in l:
				x.p.leave()
			for x in l:
				x.__exit__(None, None, None)
		return "%d starts, the slowest one %.1f s" % (n, longest)
	finally:
		r.stop()


def test_no_phones():
	"""The addresses for the applications of phones are switched off on the receiver: it is found all the same."""
	r = Receiver("127.0.0.2", kind="nophones", stream=TS).start()
	try:
		with Run("--search", A) as x:
			x.wait("the picture, and the screen of the computer kept on", lambda s: s.get("shown") and s["awake"], 40)
		r.asks = True
		with Run("--search", A) as x:
			x.wait("the question", lambda s: sheet(s, "asks for a password"))
			assert not x.p.state()["awake"]          # the screen of the computer may go off while nothing plays
			x.do("key 9", "text secret", ENTER)
			x.wait("in, with the picture", lambda s: s.get("shown"), 40)
	finally:
		r.stop()


def test_channels():
	"""A change of channel, a small window for the picture, a receiver that is full, a film from its disk, a stream that stops."""
	r = Receiver("127.0.0.2", stream=TS).start()
	try:
		with Run("--search", A) as x:
			x.wait("the picture", lambda s: s.get("shown"), 40)
			r.window = [50, 10, 40, 40]
			r.push()
			x.wait("the small window", lambda s: s["window"] == [50, 10, 40, 40])
			x.shot("window")
			r.window = None
			r.push()
			n = r.streams
			r.service = "1:0:19:2:2:3:C00000:0:0:0:"
			r.tell({"r": r.service})
			s = x.wait("the other channel", lambda s: s["service"] == r.service and s["shown"] and r.streams > n)
			again = s["first_ms"]
			r.busy = True
			r.service = "1:0:19:3:2:3:C00000:0:0:0:"
			r.tell({"r": r.service})
			x.wait("full", lambda s: "already sends its picture" in s["line"], 30)
			x.shot("full")
			r.service = "4097:0:1:0:0:0:0:0:0:0:http%3a//127.0.0.1%3a8889/1:From a program of the receiver"
			r.tell({"r": r.service})
			x.wait("only programs on the receiver can reach it", lambda s: s["play"] == 3 and "cannot be seen here" in s["state_line"] and not s["line"], 30)
			r.service = "1:0:19:3:2:3:C00000:0:0:0:"
			r.tell({"r": r.service})
			r.busy = False
			x.wait("by itself, when there is room", lambda s: s["shown"] and not s["line"], 30)
			r.dead_stream = True
			x.wait("the stream has stopped", lambda s: not s["shown"], 30)
			r.dead_stream = False
			x.wait("asked for again", lambda s: s["shown"], 30)
			r.service = "1:0:0:0:0:0:0:0:0:0:/media/hdd/movie/film.ts"
			r.tell({"r": r.service})
			x.wait("a film from the disk", lambda s: s["play"] == 3 and "cannot be seen here" in s["state_line"])
			time.sleep(1.8)
			x.shot("film")
			return "the second channel after %s ms" % again
	finally:
		r.stop()


def test_bad_streams():
	"""What a receiver really sends now and then after a change of frequency: a sound that is announced and never comes, a table before the
	stream it belongs to, no picture at the first asking. The channel has to come all the same. Needs the channel of tools/make_channel.sh."""
	took = []
	r = Receiver("127.0.0.2", stream=TS)
	whole = r.stream
	r.start()
	try:
		for name, stream, first in (("whole", whole, b""), ("no first sound", without(whole, 0x101), b""), ("no second sound", without(whole, 0x102), b""), ("no sound", without(without(whole, 0x101), 0x102), b""),
				("a table before it", whole, only_tables(whole)), ("no picture", without(whole, 0x100), b"")):
			r.stream, r.first = stream, first
			with Run("--search", A, language="de") as x:
				x.wait(name + ": the receiver", lambda s: s.get("tied") and s["service"] and not s.get("loading"))
				t = time.time()
				if name == "no picture":
					x.wait("asked again", lambda s: r.streams >= 2 or s["shown"], 30)
					r.stream = whole
				s = x.wait(name, lambda s: s["shown"] and s["frames"] > 20 if name != "no picture" else s["shown"], 30)
				took.append("%s %.1f s (%s)" % (name, time.time() - t, s.get("audio-codec-name")))
	finally:
		r.stop()
	return "; ".join(took)


def test_times_back():
	"""The stream rests for longer than the reserve lasts and then its times begin again, as when the station starts its encoder anew: data come, but the player,
	which waits for the reserve, does not count them as one. The picture has to go on. Seen with a channel the computer hardly manages: 4K, without the card."""
	r = Receiver("127.0.0.2", stream=TS[:-3] + "-uhd.ts")
	r.rest = 1.2
	r.start()
	try:
		with Run("--search", A, "--mpv", MPV + ",hwdec=no") as x:
			x.wait("the picture", lambda s: s.get("shown") and s["frames"] > 5, 60)
			t, longest, frames, since = time.time(), 0, 0, time.time()
			while time.time() - t < 40:
				n = x.p.state()["frames"]
				if n != frames:
					frames, since = n, time.time()
				longest = max(longest, time.time() - since)
				time.sleep(.2)
			assert longest < 12 * PATIENCE, "nothing new for %.0f s" % longest
			return "the longest stop %.1f s in 40, asked for %d times" % (longest, r.streams)
	finally:
		r.stop()


def test_formats():
	"""The kinds of channels there are (tools/make_channel.sh), then the same channel decoded without the graphics card and drawn in the other ways."""
	said = []
	r = Receiver("127.0.0.2", stream=TS).start()
	try:
		for kind, want in (("", ("h264", 1080)), ("-sd", ("mpeg2video", 576)), ("-uhd", ("hevc", 2160)), ("-radio", (None, None))):
			f = TS[:-3] + kind + ".ts"
			if not os.path.exists(f):
				raise AssertionError("no " + f)
			r.stream = open(f, "rb").read()
			with Run("--search", A) as x:
				s = x.wait("channel" + kind, lambda s: s.get("shown") and (s["frames"] > 60 or kind == "-radio"), 60)
				time.sleep(1.5)
				s = x.p.state()
				assert (s.get("video-format"), int(s["height"]) if s.get("height") else None) == want and not s["line"], s
				x.shot("format" + (kind or "-hd"))
				said.append("%s %s %s drops %s" % (kind[1:] or "hd", s.get("hwdec-current"), s.get("audio-codec-name"), s.get("frame-drop-count")))
		r.stream = open(TS, "rb").read()
		ways = [("no card", ["--mpv", MPV + ",hwdec=no"], "no")] + [(n, ["--renderer", n], None) for n in (("direct3d11", "opengl", "software") if os.name == "nt" else ("opengl", "software"))]
		for name, more, hw in ways:
			with Run("--search", A, *more) as x:
				s = x.wait(name, lambda s: s.get("shown") and s["frames"] > 60, 60)
				assert hw is None or s.get("hwdec-current") == hw, s
				x.do("text m")
				x.wait("the menu", lambda s: not s["empty"])
				x.shot("way-" + name.replace(" ", "-"))
				said.append("%s: picture %s, %s, %.0f fps" % (name, s["picture"], s.get("hwdec-current"), float(s.get("estimated-vf-fps") or 0)))
	finally:
		r.stop()
	return "; ".join(said)


def test_languages():
	"""Every language, on the windows with the longest texts; the pictures are to be looked at."""
	d = os.path.join(os.path.dirname(os.path.dirname(os.path.abspath(__file__))), "texts")
	r = Receiver("127.0.0.2", kind="hdsatelit", stream=TS).start()
	l = sorted(f[:-5] for f in os.listdir(d))
	try:
		for i in l:
			with Run("--search", A, language=i) as x:
				s = x.wait("its screen", lambda s: s.get("on") and s["tied"])
				assert s["language"] == i
				x.do("key 40000043")
				time.sleep(.2)
				x.shot("language-%s-keys" % i)
				x.do("key 1b", "key 40000043", LEFT, ENTER)
				x.wait("about", lambda s: "sheet" in s)
				x.shot("language-%s-about" % i)
	finally:
		r.stop()
	return " ".join(l)


def main():
	os.makedirs(OUT, exist_ok=True)
	wanted = sys.argv[4:]
	bad = 0
	for n, f in list(globals().items()):
		if n.startswith("test_") and (not wanted or n[5:] in wanted):
			t = time.time()
			try:
				r = f() or ""
				print("GOOD %-12s %5.1f s  %s" % (n[5:], time.time() - t, r), flush=True)
			except Exception as e:
				bad += 1
				print("BAD  %-12s %5.1f s  %s: %s" % (n[5:], time.time() - t, type(e).__name__, e), flush=True)
				if Run.last:
					log = [l for l in Run.last.p.log if "hader" not in l and "Set property" not in l]
					fall = [i for i, l in enumerate(log) if l.startswith(("fatal error", "SIG", "panic:", "unexpected fault", "runtime:"))]
					text = "\n".join("     " + l for l in (log[max(0, fall[0] - 25):] if fall else log))
					print(text[:16000] if fall else text[-6000:], flush=True)
	sys.exit(1 if bad else 0)


if __name__ == "__main__":
	main()
