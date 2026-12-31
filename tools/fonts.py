# Copyright (C) 2026 moneasoftware.com (Monea Eduard) & hdsatelit.com (HD Satelit)
# SPDX-License-Identifier: GPL-2.0-only
"""Makes the small fonts inside the program (fonts/) from the variable Noto fonts of https://github.com/notofonts (SIL Open Font License 1.1).

    python tools/fonts.py NotoSans-var.ttf NotoSansArabic-var.ttf NotoSansGeorgian-var.ttf NotoSansSC-wght.ttf

Needs fonttools. Of the Chinese font only the signs of texts/zh.json are kept: run it again when that file changes."""
import json
import os
import sys

from fontTools import subset
from fontTools.ttLib import TTFont
from fontTools.varLib import instancer

HERE = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
RANGES = {
	"1-latin": [(0x20, 0x24F), (0x2B0, 0x2FF), (0x370, 0x52F), (0x1E00, 0x1FFF), (0x2000, 0x206F), (0x20A0, 0x20BF), (0x2100, 0x214F), (0x2190, 0x21FF)],
	"2-arabic": [(0x600, 0x6FF), (0x200C, 0x200F), (0xFB50, 0xFDFF), (0xFE70, 0xFEFF)],
	"3-georgian": [(0x10A0, 0x10FF), (0x1C90, 0x1CBF)],
	"4-chinese": None,
}


def signs(name):
	if RANGES[name] is not None:
		return [c for a, b in RANGES[name] for c in range(a, b + 1)]
	path = os.path.join(HERE, "texts", "zh.json")
	if not os.path.exists(path):
		return []
	with open(path, encoding="utf-8") as f:
		return sorted(set(ord(c) for t in json.load(f).values() for c in t if ord(c) > 0x2E7F))


def main():
	for name, source in zip(RANGES, sys.argv[1:]):
		wanted = signs(name)
		if not wanted:
			continue
		font = TTFont(source)
		axes = {a.axisTag: a.defaultValue for a in font["fvar"].axes}
		axes["wght"] = 500
		font = instancer.instantiateVariableFont(font, axes)
		options = subset.Options()
		options.layout_features = ["*"] if name == "2-arabic" else ["kern", "liga", "mark", "mkmk", "ccmp", "locl", "calt"]
		options.hinting = False
		options.notdef_outline = True
		s = subset.Subsetter(options)
		s.populate(unicodes=wanted)
		s.subset(font)
		out = os.path.join(HERE, "fonts", name + ".ttf")
		os.makedirs(os.path.dirname(out), exist_ok=True)
		font.save(out)
		print(name, os.path.getsize(out))


if __name__ == "__main__":
	main()
