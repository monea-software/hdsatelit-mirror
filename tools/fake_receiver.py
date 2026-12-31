# Copyright (C) 2026 moneasoftware.com (Monea Eduard) & hdsatelit.com (HD Satelit)
# SPDX-License-Identifier: GPL-2.0-only
"""A receiver that is not one, for the tests: the few addresses HD Satelit Mirror asks for, with a small menu that the keys move.
Listens only on addresses of this computer (127.x). Nothing but the Python that comes with every system.

    r = Receiver("127.0.0.2", 8099, kind="hdsatelit", stream="channel.ts"); r.start(); ... r.keys ...; r.stop()

kind: "hdsatelit"; "old" = HD Satelit without its screen; "other" = another image; "password" = asks for one (the word is "secret");
"newform" = sends its screen in a form this program cannot know; "nophones" = the addresses for the applications of phones are switched off on it.
Port 8001 of the same address gives the stream; busy = 503. field = "" opens a text field on its screen: the signs are written there."""
import gzip
import http.server
import json
import socket
import socketserver
import struct
import threading
import time
import urllib.parse
import zlib

W, H = 1280, 720
ABOUT = """<?xml version="1.0" encoding="UTF-8"?>
<e2abouts><e2about><e2enigmaversion>x</e2enigmaversion><e2distroversion>%s</e2distroversion><e2imageversion>%s</e2imageversion><e2model>%s</e2model>
<e2lanmac>%s</e2lanmac></e2about></e2abouts>"""


def without(ts, pid):
	"""A stream that announces something and never sends it, as a receiver does after a change of frequency."""
	return b"".join(ts[i:i + 188] for i in range(0, len(ts) - 187, 188) if ((ts[i + 1] & 31) << 8 | ts[i + 2]) != pid)


def only_tables(ts, times=40):
	"""Nothing but the tables, for a while: the sound and the picture they speak of are not there."""
	l = [ts[i:i + 188] for i in range(0, len(ts) - 187, 188)]
	return b"".join(p for p in l if ((p[1] & 31) << 8 | p[2]) in (0, 0x1000))[:188 * times]


def message(kind, data, x=0, y=0, w=0, h=0, form=0):
	return struct.pack("<BBHHHHHI", kind, form, 0, x, y, w, h, len(data)) + data


def js(d):
	b = json.dumps(d).encode()
	return message(2, b + b" " * (-len(b) % 4))


def box(x, y, w, h, bgra):
	"""A rectangle of one colour, the way the receiver packs it: the first row, then marks."""
	marks = b"\0" + b"\1" * (h - 1)
	return message(1, marks + b"\0" * (-h % 4) + bytes(bgra) * w, x, y, w, h)


class Receiver(object):
	def __init__(self, ip, port=8099, kind="hdsatelit", stream=None, name="FAKE ONE", mac="02:00:00:00:00:01", service="1:0:19:1:2:3:C00000:0:0:0:", version="0.8.2 2026-12-24"):
		self.ip, self.port, self.kind, self.name, self.mac, self.service, self.version = ip, port, kind, name, mac, service, version
		self.stream = open(stream, "rb").read() if stream else None
		self.first = b""          # sent before the stream, at every new connection
		self.rest = 0             # seconds of silence before the stream begins again, with its times from the beginning
		self.busy = self.dead_stream = False
		self.standby = False
		self.window = None
		self.menu, self.row = False, 0
		self.field = None
		self.asks = kind == "password"
		self.when = []           # when each key came
		self.keys, self.mouse, self.texts, self.woken, self.streams, self.layers = [], [], [], 0, 0, 0
		self.pages = []
		self.lock = threading.Lock()
		self.servers = []

	# ---------------------------------------------------------------- what is on its screen
	def draw(self):
		"""The whole layer now, as pieces: a panel, five rows, the chosen one in another colour; a half transparent bar when there is no menu."""
		if not self.menu:
			return box(60, 30, 700, 600, (0, 0, 0, 0)) + box(100, 640, 600, 40, (200, 60, 20, 128))
		b = box(100, 640, 600, 40, (0, 0, 0, 0)) + box(60, 30, 700, 600, (60, 20, 10, 230))
		for i in range(5):
			b += box(90, 90 + i * 90, 640, 70, (69, 200, 255, 255) if i == self.row else (120, 60, 40, 255))
		return b

	def push(self, *extra, since=0.05):
		with self.lock:
			b = js({"t": since}) + self.draw() + b"".join(extra) + js({"gata": 1, "v": self.window})
			self.send(b)

	def send(self, b):
		for p in list(self.pages):
			try:
				p[0].wfile.write(p[1].compress(b) + p[1].flush(zlib.Z_FULL_FLUSH))
				p[0].wfile.flush()
			except OSError:
				self.pages.remove(p)

	def tell(self, d):
		with self.lock:
			self.send(js(d))

	def key(self, code):
		self.keys.append(code)
		self.when.append(time.monotonic())
		if code == 139:
			self.menu = True
		elif code == 174:
			self.menu = False
		elif code in (103, 108) and self.menu:
			self.row = (self.row + (1 if code == 108 else 4)) % 5
		self.push()

	# ---------------------------------------------------------------- the servers
	def start(self):
		me = self

		class Web(http.server.BaseHTTPRequestHandler):
			protocol_version = "HTTP/1.1"

			def log_message(self, *a):
				pass

			def give(self, text, code=200, kind="application/json", more=()):
				b = text.encode() if isinstance(text, str) else text
				self.send_response(code)
				self.send_header("Content-Type", kind)
				self.send_header("Content-Length", str(len(b)))
				for n, v in more:
					self.send_header(n, v)
				self.end_headers()
				self.wfile.write(b)

			def do_POST(self):
				n = int(self.headers.get("Content-Length") or 0)
				self.body = self.rfile.read(n).decode()
				self.do_GET()

			def do_GET(self):
				u = urllib.parse.urlsplit(self.path)
				q = {k: v[0] for k, v in urllib.parse.parse_qs(u.query, keep_blank_values=True).items()}
				basic, cookie = self.headers.get("Authorization"), self.headers.get("Cookie") or ""
				if me.asks and me.kind != "nophones" and u.path.startswith("/web/") and basic != "Basic cm9vdDpzZWNyZXQ=":
					return self.give("", 401, more=[("WWW-Authenticate", "Basic")])
				if me.asks and u.path == "/login":
					good = urllib.parse.parse_qs(self.body).get("parola") == ["secret"]
					return self.give("{}", 200 if good else 403, more=[("Set-Cookie", "hds=yes; Path=/")] if good else ())
				if me.asks and u.path.startswith("/api/") and "hds=yes" not in cookie:
					return self.give("{}", 401)
				if u.path == "/web/about" and me.kind == "nophones":
					return self.give("404", 404, "text/plain")
				if u.path == "/web/about":
					ours = me.kind != "other"
					return self.give(ABOUT % ("HDSatelit" if ours else "openatv", me.version if ours else "8.0.1", me.name, me.mac), kind="text/xml")
				if u.path == "/ecran/ecran.js" and me.kind not in ("old", "other"):
					return self.give("// the page /ecran", kind="application/javascript")
				if u.path == "/web/signal":
					# with a channel of the internet there is no tuner, and the receiver says 0
					return self.give("<e2frontendstatus><e2snr>%d %%</e2snr></e2frontendstatus>" % (0 if "%3a//" in me.service else 70), kind="text/xml")
				if u.path == "/api/statusinfo":
					return self.give(json.dumps({"currservice_serviceref": me.service}))
				if u.path == "/api/remotecontrol":
					self.give('{"result": true}')
					return me.key(int(q["command"]))
				if u.path == "/api/ecran-trezeste":
					me.woken += 1
					me.standby = False
					self.give('{"result": true}')
					return me.tell({"s": 0})
				if u.path == "/api/mouse":
					me.mouse.append(q)
					did = "nimic"
					if q["fel"] == "text":
						me.texts.append(q["text"])
						if me.field is not None:
							me.field += q["text"]
							self.give(json.dumps({"result": True, "facut": "text"}))
							return me.push()
						k = {"m": 139, "\b": 174}.get(q["text"])
						if k:
							did = "tasta"
							self.give(json.dumps({"result": True, "facut": did}))
							return me.key(k)
					elif q["fel"] == "dreapta":
						did = "tasta"
						self.give(json.dumps({"result": True, "facut": did}))
						return me.key(174)
					elif q["fel"] == "clic" and me.menu:
						r = int((float(q["yp"]) * H / 100 - 90) // 90)
						if 0 <= r < 5:
							me.row, did = r, "ok"
							me.push(since=99)          # HD Satelit 0.8.2 does not count a gesture as a key
					elif q["fel"] == "rotita" and me.menu:
						me.row, did = (me.row + int(q["pasi"])) % 5, "selectie"
						me.push(since=99)
					return self.give(json.dumps({"result": True, "facut": did}))
				if u.path == "/api/ecran-strat" and me.kind not in ("old", "other"):
					return self.layer(q)
				self.give("404", 404, "text/plain")

			def layer(self, q):
				me.layers += 1
				me.asked = q
				if q.get("nou") == "1":
					me.standby = me.standby and me.kind == "asleep"
				self.close_connection = True
				self.wfile.write(b"HTTP/1.1 200 OK\r\nContent-Type: application/octet-stream\r\nContent-Encoding: gzip\r\nConnection: close\r\n\r\n")
				z = zlib.compressobj(1, zlib.DEFLATED, -15)
				first = js({"l": W, "h": H, "f": 3 if me.kind == "newform" else 2, "r": me.service, "s": int(me.standby), "t": 99}) + me.draw() + js({"gata": 1, "v": me.window})
				page = (self, z)
				with me.lock:
					self.wfile.write(b"\x1f\x8b\x08\x00\x00\x00\x00\x00\x04\xff" + z.compress(first) + z.flush(zlib.Z_FULL_FLUSH))
					self.wfile.flush()
					me.pages.append(page)
				while page in me.pages and me.servers:
					time.sleep(1)
					if int(time.time()) % 5 == 0:
						me.tell({"viu": 1})

		class Stream(http.server.BaseHTTPRequestHandler):
			def log_message(self, *a):
				pass

			def do_GET(self):
				me.streams += 1
				if me.busy or me.stream is None:
					self.send_response(503)
					self.end_headers()
					return
				self.send_response(200)
				self.send_header("Content-Type", "video/mpeg")
				self.end_headers()
				at, step = 0, 188 * 100
				if me.first:
					self.wfile.write(me.first)
					self.wfile.flush()
					time.sleep(.8)
				rate = len(me.stream) / 6.0          # the file is about six seconds long
				try:
					while me.servers and not me.busy:
						if me.dead_stream:
							time.sleep(.2)
							continue
						self.wfile.write(me.stream[at:at + step])
						if at + step >= len(me.stream):
							time.sleep(me.rest)
						at = (at + step) % len(me.stream)
						time.sleep(step / rate)
				except OSError:
					pass

		class Server(http.server.ThreadingHTTPServer):
			def server_bind(self):
				# without the question for its own name, which some computers answer only after 35 seconds
				socketserver.TCPServer.server_bind(self)
				self.server_name, self.server_port = self.server_address[:2]

			daemon_threads = True
			allow_reuse_address = True

			def handle_error(self, *a):
				pass

		for port, h in ((self.port, Web), (8001, Stream)):
			s = Server((self.ip, port), h)
			self.servers.append(s)
			threading.Thread(target=s.serve_forever, args=(0.1,), daemon=True).start()
		return self

	def stop(self):
		l, self.servers = self.servers, []
		for s in l:
			s.shutdown()
			s.server_close()
		for p in self.pages:
			try:
				p[0].connection.shutdown(socket.SHUT_RDWR)
			except OSError:
				pass
		self.pages = []
