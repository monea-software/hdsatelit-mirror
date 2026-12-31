# Copyright (C) 2026 moneasoftware.com (Monea Eduard) & hdsatelit.com (HD Satelit)
# SPDX-License-Identifier: GPL-2.0-only
"""Makes the installer for Windows.

    python packaging/windows/build.py PROGRAM.exe LIBRARIES OUTPUT [ISCC.exe]

LIBRARIES is a folder with SDL3.dll, SDL3_ttf.dll and libmpv-2.dll. Needs Pillow for the icon, and Inno Setup 6.3 or newer."""
import glob
import os
import shutil
import subprocess
import sys
import tempfile

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.dirname(os.path.dirname(HERE))
sys.path.insert(0, HERE)
import texts


def version():
	for line in open(os.path.join(ROOT, "net.go"), encoding="utf-8"):
		if line.startswith("var version = "):
			return line.split('"')[1]


def pictures(folder):
	from PIL import Image
	i = Image.open(os.path.join(ROOT, "art", "icon.png")).convert("RGB")
	i.save(os.path.join(folder, "icon.ico"), sizes=[(n, n) for n in (16, 20, 24, 32, 40, 48, 64, 128, 192)])
	i.resize((138, 138), Image.LANCZOS).save(os.path.join(folder, "setup-small.bmp"))


def main():
	program, libraries, output = sys.argv[1:4]
	iscc = sys.argv[4] if len(sys.argv) > 4 else shutil.which("ISCC") or r"C:\Program Files (x86)\Inno Setup 6\ISCC.exe"
	texts.main()
	with tempfile.TemporaryDirectory(prefix="mirror-pack-") as d:
		shutil.copy2(program, os.path.join(d, "hdsatelit-mirror.exe"))
		for n in ("SDL3.dll", "SDL3_ttf.dll", "libmpv-2.dll"):
			shutil.copy2(os.path.join(libraries, n), d)
		with open(os.path.join(ROOT, "LICENSE"), encoding="utf-8") as f:
			open(os.path.join(d, "LICENSE.txt"), "w", encoding="utf-8", newline="\r\n").write(f.read())
		shutil.copytree(os.path.join(ROOT, "licenses"), os.path.join(d, "licenses"))
		shutil.copytree(os.path.join(libraries, "licenses"), os.path.join(d, "licenses"), dirs_exist_ok=True)
		pictures(d)
		os.makedirs(output, exist_ok=True)
		subprocess.run([iscc, "/Q", "/DVersion=" + version(), "/DSource=" + d, "/DOutput=" + os.path.abspath(output), os.path.join(HERE, "setup.iss")], check=True)
	for f in glob.glob(os.path.join(output, "HDSatelit-Mirror-*-Windows-x64.exe")):
		print(f, os.path.getsize(f))


if __name__ == "__main__":
	main()
