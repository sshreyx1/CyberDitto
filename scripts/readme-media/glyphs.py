"""Turns the README banner's words into SVG paths in the site's own font.

GitHub shows README images as <img>, which can't load web fonts, so the
banner draws its text as outlines. The font is Bricolage Grotesque (SIL
Open Font License), the display face the site loads through next/font,
and JetBrains Mono (also OFL) for the small labels.

    pip install fonttools brotli
    python scripts/readme-media/glyphs.py <Bricolage.woff2> <JetBrainsMono.woff2> > scripts/readme-media/glyphs.json

next build leaves both in apps/web/.next/static/media: use the latin
subsets (the files whose name table gives the family and whose cmap holds
the letters below). banner.mjs reads glyphs.json.
"""
import json
import sys

from fontTools.pens.svgPathPen import SVGPathPen
from fontTools.pens.transformPen import TransformPen
from fontTools.ttLib import TTFont
from fontTools.varLib.instancer import instantiateVariableFont

# The words and weights the site uses: the hero's wordmark is "Cyber" in
# 600 and "Ditto" in 800; the tagline is 600. Letter spacing in em.
RUNS = {
    "cyber": ("Cyber", 600, -0.045),
    "ditto": ("Ditto", 800, -0.045),
    "tagline": ("Attack your twin, not your production.", 600, -0.03),
}
MONO_RUNS = {t.lower(): (t, 500, 0.08) for t in ["COLLECT", "TWIN", "ASSESS", "ATTACK", "FIX", "RE-TEST", "01", "02", "03", "04", "05", "06"]}


def run(font, text, tracking):
    """Path data for text at 1 unit = 1/1000 em, baseline at y=0, y down."""
    upm = font["head"].unitsPerEm
    cmap = font.getBestCmap()
    gs = font.getGlyphSet()
    hmtx = font["hmtx"]
    s = 1000 / upm
    x = 0.0
    parts = []
    for ch in text:
        name = cmap[ord(ch)]
        pen = SVGPathPen(gs, ntos=lambda v: f"{v:.1f}".rstrip("0").rstrip("."))
        gs[name].draw(TransformPen(pen, (s, 0, 0, -s, x, 0)))
        d = pen.getCommands()
        if d:
            parts.append(d)
        x += hmtx[name][0] * s + tracking * 1000
    return {"d": "".join(parts), "width": round(x - tracking * 1000, 1)}


def main():
    display, mono = sys.argv[1], sys.argv[2]
    out = {"fonts": "Bricolage Grotesque and JetBrains Mono (SIL OFL 1.1)", "units_per_em": 1000}
    for src, runs in ((display, RUNS), (mono, MONO_RUNS)):
        for key, (text, wght, tracking) in runs.items():
            font = instantiateVariableFont(TTFont(src), {"wght": wght})
            out[key] = {"text": text, "weight": wght, **run(font, text, tracking)}
    json.dump(out, sys.stdout, indent=1)
    sys.stdout.write("\n")


if __name__ == "__main__":
    main()
