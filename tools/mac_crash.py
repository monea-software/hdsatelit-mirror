# Copyright (C) 2026 moneasoftware.com (Monea Eduard) & hdsatelit.com (HD Satelit)
# SPDX-License-Identifier: GPL-2.0-only
"""Says in a few lines what the crash reports of a Mac hold about the program: why it ended and where the thread that fell was.
    python3 tools/mac_crash.py [FOLDER, instead of ~/Library/Logs/DiagnosticReports]"""
import glob
import json
import os
import sys

folder = sys.argv[1] if len(sys.argv) > 1 else os.path.expanduser("~/Library/Logs/DiagnosticReports")
seen = {}
for f in sorted(glob.glob(os.path.join(folder, "hdsatelit*.ips"))):
	head, body = open(f, encoding="utf-8").read().split("\n", 1)
	d = json.loads(body)
	images = d.get("usedImages", [])

	def where(x):
		i = images[x["imageIndex"]] if x.get("imageIndex", -1) < len(images) else {}
		return "%s %s" % (i.get("name", "?"), "%s+%s" % (x["symbol"], x.get("symbolLocation")) if x.get("symbol") else hex(x.get("imageOffset", 0)))

	t = d["threads"][d.get("faultingThread", 0)]
	why = json.dumps(d.get("exception", {})), json.dumps(d.get("termination", {})), t.get("name") or t.get("queue") or "", tuple(where(x) for x in t.get("frames", [])[:40])
	seen.setdefault(why, []).append(os.path.basename(f))
	other = [(n, o.get("name") or o.get("queue") or "", [where(x) for x in o.get("frames", [])[:14]]) for n, o in enumerate(d["threads"])]
	last = d, other
for (exception, end, name, frames), files in seen.items():
	print("%d reports, %s\n  %s\n  %s\n  thread \"%s\":\n    %s" % (len(files), files[0], exception, end, name, "\n    ".join(frames)))
if seen:
	print("every thread of the last one:")
	for n, name, l in last[1]:
		print("  %d \"%s\": %s" % (n, name, " < ".join(l)))
else:
	print("no crash reports in", folder)
