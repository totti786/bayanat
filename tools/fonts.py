#!/usr/bin/env python3
"""Rebuild the embedded document and UI fonts.

    pip install fonttools brotli
    npm i --prefix /tmp/f @expo-google-fonts/{ibm-plex-sans,...}   # see FAMILIES
    python tools/fonts.py /tmp/f/node_modules/@expo-google-fonts

Each face is subset to the scripts invoices need, keeps its OpenType layout
(joining, marks, kerning, tabular figures), drops hinting, and is renamed so
that no modified copy carries a Reserved Font Name (OFL 1.1, clause 3).
"""
import glob, os, shutil, sys
from fontTools import subset
from fontTools.ttLib import TTFont

SRC = sys.argv[1]
ROOT = os.path.join(os.path.dirname(__file__), "..")
OUT = os.path.join(ROOT, "internal/typeset/fonts")
WEB = os.path.join(ROOT, "internal/web/static/fonts")

LATIN = "0020-007E,00A0-017F,018F,0192,01A0-01A1,01AF-01B0,01CD-01DC,0218-021B,02B0-02DD,0300-0304,0306-030C,0323,1E00-1EFF,2002-200B,2010-2027,202F-203A,2044,20A0-20C1,2100-2122,2190-2193,2212,2215,2248,2260,2264-2265,25CC,FB01-FB02"
ARABIC = "0600-06FF,0750-077F,08A0-08FF,FB50-FDFF,FE70-FEFF,200C-200F,2066-2069,25CC,00A0,0020-007E,00AB,00BB,060C"
WIDER = LATIN + ",0370-03FF,0400-052F"   # Plex Sans doubles as the Greek/Cyrillic fallback

L, A = "latin", "arabic"
# key: (package, weight dir, script, unicodes)
FACES = {
    "sans-400": ("instrument-sans", "400Regular", LATIN),
    "sans-500": ("instrument-sans", "500Medium", LATIN),
    "sans-600": ("instrument-sans", "600SemiBold", LATIN),
    "sans-700": ("instrument-sans", "700Bold", LATIN),
    "sans-ar-300": ("ibm-plex-sans-arabic", "300Light", ARABIC),
    "sans-ar-400": ("ibm-plex-sans-arabic", "400Regular", ARABIC),
    "sans-ar-500": ("ibm-plex-sans-arabic", "500Medium", ARABIC),
    "sans-ar-600": ("ibm-plex-sans-arabic", "600SemiBold", ARABIC),
    "sans-ar-700": ("ibm-plex-sans-arabic", "700Bold", ARABIC),
    "plex-300": ("ibm-plex-sans", "300Light", LATIN),
    "plex-400": ("ibm-plex-sans", "400Regular", WIDER),
    "plex-500": ("ibm-plex-sans", "500Medium", LATIN),
    "plex-600": ("ibm-plex-sans", "600SemiBold", WIDER),
    "plex-700": ("ibm-plex-sans", "700Bold", LATIN),
    "mono-400": ("ibm-plex-mono", "400Regular", LATIN),
    "mono-500": ("ibm-plex-mono", "500Medium", LATIN),
    "mono-700": ("ibm-plex-mono", "700Bold", LATIN),
    "cairo-ar-400": ("cairo", "400Regular", ARABIC),
    "cairo-ar-700": ("cairo", "700Bold", ARABIC),
    "cairo-ar-900": ("cairo", "900Black", ARABIC),
    "serif-400": ("source-serif-4", "400Regular", LATIN),
    "serif-600": ("source-serif-4", "600SemiBold", LATIN),
    "serif-700": ("source-serif-4", "700Bold", LATIN),
    "naskh-ar-400": ("amiri", "400Regular", ARABIC),
    "naskh-ar-700": ("amiri", "700Bold", ARABIC),
    "garamond-500": ("cormorant-garamond", "500Medium", LATIN),
    "garamond-700": ("cormorant-garamond", "700Bold", LATIN),
    "ruqaa-ar-700": ("aref-ruqaa", "700Bold", ARABIC),
    "fraunces-400": ("fraunces", "400Regular", LATIN),
    "fraunces-600": ("fraunces", "600SemiBold", LATIN),
    "markazi-ar-400": ("markazi-text", "400Regular", ARABIC),
    "markazi-ar-600": ("markazi-text", "600SemiBold", ARABIC),
    "readex-300": ("readex-pro", "300Light", LATIN),
    "readex-400": ("readex-pro", "400Regular", LATIN),
    "readex-600": ("readex-pro", "600SemiBold", LATIN),
    "readex-700": ("readex-pro", "700Bold", LATIN),
    "readex-ar-300": ("readex-pro", "300Light", ARABIC),
    "readex-ar-400": ("readex-pro", "400Regular", ARABIC),
    "readex-ar-600": ("readex-pro", "600SemiBold", ARABIC),
    "readex-ar-700": ("readex-pro", "700Bold", ARABIC),
    "alexandria-400": ("alexandria", "400Regular", LATIN),
    "alexandria-600": ("alexandria", "600SemiBold", LATIN),
    "alexandria-800": ("alexandria", "800ExtraBold", LATIN),
    "alexandria-ar-400": ("alexandria", "400Regular", ARABIC),
    "alexandria-ar-600": ("alexandria", "600SemiBold", ARABIC),
    "alexandria-ar-800": ("alexandria", "800ExtraBold", ARABIC),
}
WEBFONTS = ["sans-400", "sans-500", "sans-600", "sans-ar-400", "sans-ar-500", "sans-ar-600"]
FEATURES = ["kern", "mark", "mkmk", "curs", "ccmp", "locl", "init", "medi", "fina", "isol",
            "rlig", "liga", "calt", "rclt", "tnum", "lnum", "pnum", "case", "zero"]

def ranges(spec):
    out = set()
    for part in spec.split(","):
        a, _, b = part.partition("-")
        out.update(range(int(a, 16), int(b or a, 16) + 1))
    return out

def build(key, pkg, weight, spec):
    src = glob.glob(os.path.join(SRC, pkg, weight, "*.ttf"))[0]
    o = subset.Options()
    o.layout_features, o.hinting, o.notdef_outline = FEATURES, False, True
    o.name_IDs, o.name_languages, o.glyph_names, o.recalc_bounds = [0, 1, 2, 3, 4, 5, 6, 13, 14], [0x409], False, True
    o.drop_tables += ["DSIG", "meta", "STAT", "MATH", "BASE"]
    f = TTFont(src)
    s = subset.Subsetter(o)
    s.populate(unicodes=ranges(spec))
    s.subset(f)
    ps = "Bayanat" + "".join(p.capitalize() for p in key.split("-"))
    for rec in list(f["name"].names):
        if rec.platformID != 3:
            f["name"].names.remove(rec)
    for nid, val in ((1, ps), (3, ps + " subset"), (4, ps), (6, ps)):
        f["name"].setName(val, nid, 3, 1, 0x409)
    f.save(os.path.join(OUT, key + ".ttf"))
    if key in WEBFONTS:
        f.flavor = "woff2"
        f.save(os.path.join(WEB, key + ".woff2"))
    lic = glob.glob(os.path.join(SRC, pkg, "LICENSE_FONT"))[0]
    shutil.copy(lic, os.path.join(OUT, "licenses", pkg + ".txt"))

if __name__ == "__main__":
    os.makedirs(WEB, exist_ok=True)
    os.makedirs(os.path.join(OUT, "licenses"), exist_ok=True)
    for key, (pkg, weight, spec) in FACES.items():
        build(key, pkg, weight, spec)
        print(f"{key:20} {os.path.getsize(os.path.join(OUT, key + '.ttf')) // 1024:4} KB")
