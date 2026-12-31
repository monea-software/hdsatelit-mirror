# for a test: who writes over the memory on macOS 26. One thing changed at a time, twelve starts each.
import json, os, sys, tempfile, time
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import mac_crash  # noqa: F401  (says what there is so far)
from fake_receiver import Receiver
from try_unix import Program
EXE, TS = sys.argv[1:3]
r = Receiver("127.0.0.2", stream=TS).start()


def one(args=(), place=None, env=None, seconds=3.0, wait=60):
	d = tempfile.mkdtemp()
	if place:
		json.dump({"place": place}, open(os.path.join(d, "settings.json"), "w"))
	p = Program(EXE, ["--probe", "--search", "127.0.0.2:8099"] + list(args), d, env)
	size = None
	try:
		t = time.time()
		while time.time() - t < wait:
			s = p.state(); size = s["size"], s.get("hwdec-current"), s.get("frames")
			if s.get("shown"):
				break
			time.sleep(.2)
		time.sleep(seconds); s = p.state(); size = s["size"], s.get("hwdec-current"), s.get("frames")
		p.leave()
		c = p.code(8000)
	except Exception:
		c = p.code(3000)
	if c is None:
		p.p.kill()
	return c, size, p


for name, k in (("as it is", {}), ("a window that fits the screen", {"place": [60, 60, 800, 450]}), ("a window that fits, 16:10", {"place": [60, 60, 640, 400]}), ("drawn without OpenGL", {"args": ["--renderer", "software", "--mpv", "ao=null"]}),
		("without VideoToolbox", {"args": ["--mpv", "ao=null,hwdec=no"]}), ("without deinterlacing", {"args": ["--mpv", "ao=null,deinterlace=no"]})):
	k = dict({"args": ["--mpv", "ao=null"]}, **k)
	l = [one(**k)[:2] for i in range(12)]
	print("%-32s falls %d of 12, codes %s, %s" % (name, sum(c != 0 for c, s in l), [c for c, s in l], l[0][1]), flush=True)
for args in (["--mpv", "ao=null"],) * 3:
	c, s, p = one(args, env={"DYLD_INSERT_LIBRARIES": "/usr/lib/libgmalloc.dylib", "MALLOC_PROTECT_BEFORE": "0"}, wait=200)
	print("guarded memory: code %s, %s\n   %s" % (c, s, "\n   ".join(p.log[-6:])), flush=True)
r.stop()
sys.exit(1)
