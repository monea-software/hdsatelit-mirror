# Copyright (C) 2026 moneasoftware.com (Monea Eduard) & hdsatelit.com (HD Satelit)
# SPDX-License-Identifier: GPL-2.0-only
"""Tries the installer for Windows the way a person would, on a desktop nobody sees, in a folder of its own, without icons; at the end it is
taken out again and nothing may be left.

    python tools/try_installer.py INSTALLER.exe FOLDER PICTURES [language...]"""
import ctypes
import ctypes.wintypes as w
import os
import shutil
import subprocess
import sys
import threading
import time
import winreg

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from try_windows import PROCESS_INFORMATION, STARTUPINFO, k32, u32

g32 = ctypes.WinDLL("gdi32")
SETUP, PLACE, OUT = os.path.abspath(sys.argv[1]), os.path.abspath(sys.argv[2]), os.path.abspath(sys.argv[3])
LANGUAGES = sys.argv[4:] or ["en", "ro", "pl", "de", "ar"]
DATA = PLACE + "-data"
UNINSTALL = r"Software\Microsoft\Windows\CurrentVersion\Uninstall\{5D0C6A37-8B1E-4F6B-9C42-6E2F7A914D83}_is1"
ENUM = ctypes.WINFUNCTYPE(w.BOOL, w.HWND, w.LPARAM)
for f, a, r in ((u32.SetThreadDesktop, [w.HANDLE], w.BOOL), (u32.EnumDesktopWindows, [w.HANDLE, ENUM, w.LPARAM], w.BOOL), (u32.EnumChildWindows, [w.HWND, ENUM, w.LPARAM], w.BOOL),
		(u32.GetWindowDC, [w.HWND], w.HANDLE), (u32.PrintWindow, [w.HWND, w.HANDLE, w.UINT], w.BOOL), (u32.SendMessageTimeoutW, [w.HWND, w.UINT, w.WPARAM, w.LPVOID, w.UINT, w.UINT, w.LPVOID], w.LPARAM),
		(u32.PostMessageW, [w.HWND, w.UINT, w.WPARAM, w.LPARAM], w.BOOL), (u32.IsWindowVisible, [w.HWND], w.BOOL), (u32.GetForegroundWindow, [], w.HWND), (u32.IsIconic, [w.HWND], w.BOOL),
		(u32.ShowWindow, [w.HWND, ctypes.c_int], w.BOOL), (g32.CreateCompatibleDC, [w.HANDLE], w.HANDLE), (g32.CreateCompatibleBitmap, [w.HANDLE, ctypes.c_int, ctypes.c_int], w.HANDLE),
		(g32.SelectObject, [w.HANDLE, w.HANDLE], w.HANDLE), (g32.GetDIBits, [w.HANDLE, w.HANDLE, w.UINT, w.UINT, w.LPVOID, w.LPVOID, w.UINT], ctypes.c_int)):
	f.argtypes, f.restype = a, r


class Bench(object):
	def __init__(self):
		self.desk = u32.CreateDesktopW("HdsMirrorSetup", None, None, 0, 0x10000000, None)
		assert self.desk and u32.SetThreadDesktop(self.desk), ctypes.get_last_error()
		self.env = dict(os.environ, HDS_MIRROR_FOLDER=DATA)
		self.all = []

	def run(self, line):
		s, p = STARTUPINFO(), PROCESS_INFORMATION()
		s.cb, s.lpDesktop = ctypes.sizeof(s), "HdsMirrorSetup"
		b = ctypes.create_unicode_buffer("\0".join("%s=%s" % x for x in sorted(self.env.items())) + "\0\0")
		assert k32.CreateProcessW(None, ctypes.create_unicode_buffer(subprocess.list2cmdline(line)), None, None, False, 0x400, b, None, ctypes.byref(s), ctypes.byref(p)), ctypes.get_last_error()
		self.all.append(p)
		return p

	@staticmethod
	def code(p, seconds=0):
		if k32.WaitForSingleObject(p.hProcess, int(seconds * 1000)) != 0:
			return None
		c = w.DWORD()
		k32.GetExitCodeProcess(p.hProcess, ctypes.byref(c))
		return c.value

	def windows(self):
		l = []

		def one(h, _):
			if u32.IsWindowVisible(h):
				l.append((h, self.name(h), self.kind(h)))
			return True
		u32.EnumDesktopWindows(self.desk, ENUM(one), 0)
		return l

	@staticmethod
	def name(h):
		b = ctypes.create_unicode_buffer(4000)
		u32.SendMessageTimeoutW(h, 13, 4000, b, 2, 3000, None)
		return b.value

	@staticmethod
	def kind(h):
		b = ctypes.create_unicode_buffer(200)
		u32.GetClassNameW(h, b, 200)
		return b.value

	def children(self, h):
		l = []

		def one(c, _):
			if u32.IsWindowVisible(c):
				l.append((c, self.name(c), self.kind(c)))
			return True
		u32.EnumChildWindows(h, ENUM(one), 0)
		return l

	def wait(self, what, good, limit=120):
		t = time.time()
		while time.time() - t < limit:
			r = good()
			if r:
				return r
			time.sleep(.1)
		raise AssertionError("%s: not after %d s; windows: %r" % (what, limit, self.windows()))

	def wizard(self):
		return next((h for h, n, c in self.windows() if c == "TWizardForm"), None)

	def program(self):
		return next((h for h, n, c in self.windows() if n == "HD Satelit Mirror" and c == "SDL_app"), None)

	def shot(self, h, name):
		from PIL import Image
		r = w.RECT()
		u32.GetWindowRect(h, ctypes.byref(r))
		x, y = r.right - r.left, r.bottom - r.top
		dc = u32.GetWindowDC(h)
		m, b = g32.CreateCompatibleDC(dc), g32.CreateCompatibleBitmap(dc, x, y)
		g32.SelectObject(m, b)
		u32.PrintWindow(h, m, 2)
		head = ctypes.create_string_buffer(ctypes.string_at(ctypes.addressof((ctypes.c_int32 * 3)(40, x, -y)), 12) + (1).to_bytes(2, "little") + (32).to_bytes(2, "little") + bytes(24))
		pix = ctypes.create_string_buffer(x * y * 4)
		g32.GetDIBits(m, b, 0, y, pix, head, 0)
		Image.frombuffer("RGB", (x, y), pix, "raw", "BGRX", 0, 1).save(os.path.join(OUT, name + ".png"))


def installed():
	try:
		winreg.CloseKey(winreg.OpenKey(winreg.HKEY_CURRENT_USER, UNINSTALL))
		return True
	except OSError:
		return False


def running(exe):
	"""the processes of this copy of the program (another copy may be tried at the same time)"""
	l = []
	for r in subprocess.run(["tasklist", "/FI", "IMAGENAME eq hdsatelit-mirror.exe", "/FO", "CSV", "/NH"], capture_output=True, text=True).stdout.splitlines():
		if r.startswith('"hdsatelit-mirror.exe"'):
			pid = int(r.split('","')[1])
			h = k32.OpenProcess(0x1000, False, pid)
			if h:
				b, n = ctypes.create_unicode_buffer(1000), w.DWORD(1000)
				k32.QueryFullProcessImageNameW(w.HANDLE(h), 0, b, ctypes.byref(n))
				k32.CloseHandle(w.HANDLE(h))
				if os.path.normcase(b.value) == os.path.normcase(exe):
					l.append(pid)
	return l


def button(b, h):
	"""The one that installs: the button of the wizard that is not Cancel; it is the only one that can be the default one."""
	return next(c for c, n, k in b.children(h) if k == "TNewButton" and u32.GetWindowLongW(c, -16) & 1)


def test(said):
	assert not installed(), "it is already installed here: not touched"
	b = Bench()
	line = [SETUP, "/PROBE=yes", "/DIR=" + PLACE, "/CURRENTUSER", "/NORESTART"]
	exe = os.path.join(PLACE, "hdsatelit-mirror.exe")

	for l in LANGUAGES:
		p = b.run(line + ["/LANG=" + l])
		h = b.wait("the window in " + l, b.wizard)
		time.sleep(.7)
		b.shot(h, "setup-" + l)
		words = sorted(set(n.replace("&", "") for c, n, k in b.children(h) if n.strip()))
		said("GOOD %s: %s" % (l, " | ".join(words)))
		u32.PostMessageW(h, 0x10, 0, 0)          # the cross of the window
		b.wait("closed", lambda: not b.wizard(), 10)
		assert b.code(p, 90) is not None, "closing it left something open: %r" % b.windows()
	said("GOOD the cross closes the installer at once, without a question")

	p = b.run(line)
	h = b.wait("the installer", b.wizard)
	time.sleep(.5)
	u32.ShowWindow(h, 6)
	q = b.run(line)
	assert b.code(q, 60) is not None, "the second one stays open: %r" % b.windows()
	b.wait("the first one in front", lambda: not u32.IsIconic(h), 10)
	assert len([1 for x in b.windows() if x[2] in ("TWizardForm", "#32770", "TMessageForm")]) == 1, b.windows()
	said("GOOD a second installer leaves by itself and brings the first one to the front, no other window")

	t = time.time()
	u32.PostMessageW(button(b, h), 0xF5, 0, 0)          # one click
	g = b.wait("the program, by itself", b.program, 240)
	assert b.code(p, 60) == 0 and installed() and os.path.exists(exe)
	said("GOOD one click: installed in %.0f s, the program has opened by itself, the installer is gone" % (time.time() - t))
	time.sleep(3)
	b.shot(g, "installed")

	u32.ShowWindow(g, 6)
	q = b.run([exe])
	assert b.code(q, 60) == 0, "a second start stays open"
	b.wait("the program back from the bar", lambda: not u32.IsIconic(g), 10)
	assert len([1 for x in b.windows() if x[2] == "SDL_app"]) == 1 and not [x for x in b.windows() if x[2] == "#32770"], b.windows()
	said("GOOD a second click on the program brings its window back, no other window and no message")

	p = b.run(line)
	h = b.wait("the installer over the program that runs", b.wizard)
	time.sleep(.5)
	old = os.stat(exe).st_ino
	u32.PostMessageW(button(b, h), 0xF5, 0, 0)
	b.wait("the old window closed", lambda: b.program() != g, 60)
	g2 = b.wait("the new one open", b.program, 240)
	assert b.code(p, 60) == 0 and [x for x in b.windows() if x[2] in ("#32770", "TMessageForm")] == [], b.windows()
	said("GOOD installed over the program while it was running: closed by the installer, files replaced (%s), opened again" % (old != os.stat(exe).st_ino))

	u32.PostMessageW(g2, 0x10, 0, 0)
	b.wait("closed", lambda: not b.program(), 20)
	time.sleep(1.5)
	b.wait("nothing left in the background", lambda: not running(exe), 8)
	said("GOOD closed with its cross: nothing is left in the background")

	p = b.run([exe])
	b.wait("open once more", b.program, 60)
	q = b.run([os.path.join(PLACE, "unins000.exe"), "/VERYSILENT", "/SUPPRESSMSGBOXES", "/NORESTART"])
	b.code(q, 60)
	b.wait("taken out, though it was running", lambda: not installed() and not os.path.exists(exe) and not b.program(), 60)
	time.sleep(2)
	assert not os.path.isdir(PLACE) or not os.listdir(PLACE), os.listdir(PLACE)
	said("GOOD uninstalled while it was running: program closed, folder and entry gone")


def main():
	os.makedirs(OUT, exist_ok=True)
	bad = []

	def go():
		try:
			test(lambda t: print(t, flush=True))
		except BaseException as e:
			bad.append(e)
			print("BAD ", type(e).__name__, e, flush=True)
	t = threading.Thread(target=go)
	t.start()
	t.join()
	shutil.rmtree(DATA, ignore_errors=True)
	sys.exit(1 if bad else 0)


if __name__ == "__main__":
	main()
