# Copyright (C) 2026 moneasoftware.com (Monea Eduard) & hdsatelit.com (HD Satelit)
# SPDX-License-Identifier: GPL-2.0-only
"""Runs a program on a desktop of its own, that nobody sees, and gives it orders through its standard input (probe.go). The screen, the
keyboard focus and the loudspeakers of the person at the computer are not touched.

    from try_windows import Program
    with Program(r"...\\hdsatelit-mirror.exe", ["--probe", "--address", "192.168.0.20", "--mpv", "ao=null"], folder) as p:
        print(p.state()); p.order("key 4000001b"); p.order("shot a.png")"""
import ctypes
import ctypes.wintypes as w
import json
import msvcrt
import os
import subprocess
import threading
import queue

k32, u32 = ctypes.WinDLL("kernel32", use_last_error=True), ctypes.WinDLL("user32", use_last_error=True)
u32.CreateDesktopW.restype = w.HANDLE
u32.CreateDesktopW.argtypes = [w.LPCWSTR, w.LPCWSTR, w.LPVOID, w.DWORD, w.DWORD, w.LPVOID]
u32.CloseDesktop.argtypes = [w.HANDLE]
k32.CreateProcessW.argtypes = [w.LPCWSTR, w.LPWSTR, w.LPVOID, w.LPVOID, w.BOOL, w.DWORD, w.LPVOID, w.LPCWSTR, w.LPVOID, w.LPVOID]
k32.WaitForSingleObject.argtypes = [w.HANDLE, w.DWORD]
k32.TerminateProcess.argtypes = [w.HANDLE, w.UINT]
k32.GetExitCodeProcess.argtypes = [w.HANDLE, w.LPVOID]


class STARTUPINFO(ctypes.Structure):
	_fields_ = [("cb", w.DWORD), ("lpReserved", w.LPWSTR), ("lpDesktop", w.LPWSTR), ("lpTitle", w.LPWSTR), ("dwX", w.DWORD), ("dwY", w.DWORD), ("dwXSize", w.DWORD),
		("dwYSize", w.DWORD), ("dwXCountChars", w.DWORD), ("dwYCountChars", w.DWORD), ("dwFillAttribute", w.DWORD), ("dwFlags", w.DWORD), ("wShowWindow", w.WORD),
		("cbReserved2", w.WORD), ("lpReserved2", w.LPVOID), ("hStdInput", w.HANDLE), ("hStdOutput", w.HANDLE), ("hStdError", w.HANDLE)]


class PROCESS_INFORMATION(ctypes.Structure):
	_fields_ = [("hProcess", w.HANDLE), ("hThread", w.HANDLE), ("dwProcessId", w.DWORD), ("dwThreadId", w.DWORD)]


class Program(object):
	desktop = "HdsMirrorTests"

	def __init__(self, exe, args=(), folder=None, env=None):
		self.desk = u32.CreateDesktopW(self.desktop, None, None, 0, 0x10000000, None)
		if not self.desk:
			raise ctypes.WinError(ctypes.get_last_error())
		in_r, in_w = os.pipe()
		out_r, out_w = os.pipe()
		for f in (in_r, out_w):
			os.set_inheritable(f, True)
		s = STARTUPINFO()
		s.cb = ctypes.sizeof(s)
		s.lpDesktop = self.desktop
		s.dwFlags = 0x100
		s.hStdInput, s.hStdOutput, s.hStdError = msvcrt.get_osfhandle(in_r), msvcrt.get_osfhandle(out_w), msvcrt.get_osfhandle(out_w)
		p = PROCESS_INFORMATION()
		e = dict(os.environ, **(env or {}))
		if folder:
			e["HDS_MIRROR_FOLDER"] = folder
		block = ctypes.create_unicode_buffer("\0".join("%s=%s" % x for x in sorted(e.items())) + "\0\0")
		line = ctypes.create_unicode_buffer(subprocess.list2cmdline([exe] + list(args)))
		if not k32.CreateProcessW(exe, line, None, None, True, 0x400, block, os.path.dirname(exe), ctypes.byref(s), ctypes.byref(p)):
			raise ctypes.WinError(ctypes.get_last_error())
		os.close(in_r)
		os.close(out_w)
		self.handle, self.pid = p.hProcess, p.dwProcessId
		self.to = os.fdopen(in_w, "w", encoding="utf-8", newline="\n")
		self.answers = queue.Queue()
		self.log = []
		self.out = os.fdopen(out_r, "r", encoding="utf-8", errors="replace")
		threading.Thread(target=self._read, daemon=True).start()

	def _read(self):
		for r in self.out:
			r = r.rstrip("\r\n")
			if r[:1] in "0123456789" and r[2:3] == ":":
				self.log.append(r)
			else:
				self.answers.put(r)
		self.answers.put(None)

	def order(self, text, limit=150):
		self.to.write(text + "\n")
		self.to.flush()
		a = self.answers.get(timeout=limit)
		if a is None:
			raise RuntimeError("the program has ended: %r" % (self.log[-5:],))
		return a

	def state(self):
		return json.loads(self.order("state"))

	def leave(self):
		try:
			self.to.write("quit\n")
			self.to.flush()
		except OSError:
			pass

	def code(self, ms=0):
		"""None while it runs."""
		if k32.WaitForSingleObject(self.handle, ms) != 0:
			return None
		c = w.DWORD()
		k32.GetExitCodeProcess(self.handle, ctypes.byref(c))
		return c.value

	def __enter__(self):
		return self

	def __exit__(self, *_):
		if self.code() is None:
			self.leave()
			if self.code(30000) is None:
				print("it did not leave by itself: stopped, pid", self.pid)
				k32.TerminateProcess(self.handle, 9)
		u32.CloseDesktop(self.desk)
