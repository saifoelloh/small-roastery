"""Builds cities.json from cahyadsn/wilayah db/wilayah_level_1_2.sql (MIT).

usage: gen.py <wilayah_level_1_2.sql> <out.json>...
Each name maps to a list of [centre_lat, centre_lng, min_lat, min_lng, max_lat, max_lng].
"""
import json
import re
import sys

ROW = re.compile(r"\('(\d\d\.\d\d)','((?:[^'\\]|\\.|'')*)','(?:[^'\\]|\\.|'')*',\s*(-?[\d.]+),\s*(-?[\d.]+),[^\[]*'(\[.*?\])'", re.S)
PREFIX = re.compile(r"^(kabupaten administrasi|kota administrasi|kabupaten|kota) ")


def points(node):
    if len(node) == 2 and all(isinstance(v, (int, float)) for v in node):
        yield node
    else:
        for child in node:
            yield from points(child)


sql = open(sys.argv[1], encoding="utf-8").read()
out = {}
count = 0
for code, name, lat, lng, path in ROW.findall(sql):
    name = PREFIX.sub("", name.replace("''", "'").replace("\\'", "'").lower())
    ring = list(points(json.loads(path)))
    lats, lngs = [p[0] for p in ring], [p[1] for p in ring]
    assert -12 < min(lats) <= max(lats) < 7 and 94 < min(lngs) <= max(lngs) < 142, (code, name)
    box = [float(lat), float(lng), min(lats), min(lngs), max(lats), max(lngs)]
    entry = [round(v, 3) for v in box]
    # A city (number 71 and up) goes first: its centre is where the map opens for a shared name such as Bandung.
    out.setdefault(name, []).insert(0 if int(code[3:]) >= 71 else len(out.get(name, [])), entry)
    count += 1
assert count == 514, count
for target in sys.argv[2:]:
    with open(target, "w") as f:
        json.dump(dict(sorted(out.items())), f, separators=(",", ":"))
        f.write("\n")
print(count, "regencies and cities,", len(out), "names")
for n in ("jakarta selatan", "bandung", "bogor"):
    print(n, out[n])
