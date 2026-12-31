# Copyright (C) 2026 moneasoftware.com (Monea Eduard) & hdsatelit.com (HD Satelit)
# SPDX-License-Identifier: GPL-2.0-only
"""The same as try_windows.py, for Linux and Mac: the program is started on the display there is (xvfb-run gives one that nobody sees)."""
import json
import os
import queue
import subprocess
import threading


class Program(object):
	def __init__(self, exe, args=(), folder=None, env=None):
		e = dict(os.environ, **(env or {}))
		if folder:
			e["HDS_MIRROR_FOLDER"] = folder
		if e.get("MIRROR_GUARD"):          # on a Mac: every piece of memory by itself, so that whoever writes past its end falls right there
			e["DYLD_INSERT_LIBRARIES"] = "/usr/lib/libgmalloc.dylib"
		self.p = subprocess.Popen([exe] + list(args), stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, env=e, text=True, encoding="utf-8", errors="replace")
		self.pid = self.p.pid
		self.answers, self.log = queue.Queue(), []
		threading.Thread(target=self._read, daemon=True).start()

	def _read(self):
		for r in self.p.stdout:
			r = r.rstrip("\n")
			if r == "done" or r[:1] == "{" or r in ("unknown order", "the program does not answer"):
				self.answers.put(r)
			else:
				self.log.append(r)
		self.answers.put(None)

	def order(self, text, limit=150):
		self.p.stdin.write(text + "\n")
		self.p.stdin.flush()
		a = self.answers.get(timeout=limit)
		if a is None:
			raise RuntimeError("the program has ended: %r" % (self.log[-8:],))
		return a

	def leave(self):
		try:
			self.p.stdin.write("quit\n")
			self.p.stdin.flush()
		except OSError:
			pass

	def state(self):
		return json.loads(self.order("state"))

	def code(self, ms=0):
		try:
			return self.p.wait(ms / 1000.0)
		except subprocess.TimeoutExpired:
			return None

	def __enter__(self):
		return self

	def __exit__(self, *_):
		if self.code() is None:
			self.leave()
			if self.code(8000) is None:
				print("it did not leave by itself: stopped, pid", self.pid)
				self.p.kill()
