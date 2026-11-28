"""Scores the pure Go PDF against the WebKitGTK reference, page by page.

Both are rasterised at 100 dpi; after a slight blur (radius 1 px) a pixel
differs when its grey levels are more than 48 apart. The score of a page is
the share of differing pixels among those inked on either side, in percent:
0 is identical, 100 nothing in common. A composite reference | pure Go |
difference (red: only the reference, blue: only pure Go) is written per page.
"""
import argparse, glob, json, os, re, subprocess, sys
import numpy as np
from PIL import Image, ImageFilter

ap = argparse.ArgumentParser()
ap.add_argument("out")
ap.add_argument("--only", default="")
a = ap.parse_args()
only = set(filter(None, a.only.split(",")))

def raster(pdf, prefix):
    for f in glob.glob(prefix + "-*.png"):
        os.remove(f)
    subprocess.run(["pdftoppm", "-r", "100", "-gray", "-png", pdf, prefix], check=True)
    return sorted(glob.glob(prefix + "-*.png"))

def ref_sizes(pdf):
    txt = subprocess.run(["pdftotext", "-layout", pdf, "-"], capture_output=True, text=True).stdout
    pages = txt.split("\f")
    out = []
    for p in pages:
        m = re.search(r"FS=([0-9.]+)", p)
        if m or p.strip():
            out.append(float(m.group(1)) if m else None)
    return [x for x in out if x is not None] or out

results = {}
for gopdf in sorted(glob.glob(os.path.join(a.out, "*-go.pdf"))):
    name = os.path.basename(gopdf)[:-len("-go.pdf")]
    if only and name not in only:
        continue
    refpdf = os.path.join(a.out, name + "-ref.pdf")
    if not os.path.exists(refpdf):
        continue
    rp = raster(refpdf, os.path.join(a.out, name + "-r"))
    gp = raster(gopdf, os.path.join(a.out, name + "-g"))
    # The browser's print leaves a blank page after a full sheet that a
    # further one follows: it is counted, then left out of the comparison.
    blank = [f for f in rp if (np.asarray(Image.open(f).convert("L")) < 200).sum() < 50]
    rp = [f for f in rp if f not in blank]
    rep = json.load(open(os.path.join(a.out, name + "-go.json")))
    scores = []
    for i in range(max(len(rp), len(gp))):
        r = Image.open(rp[i]).convert("L") if i < len(rp) else Image.new("L", (827, 1169), 255)
        g = Image.open(gp[i]).convert("L") if i < len(gp) else Image.new("L", r.size, 255)
        g = g.resize(r.size)
        rb = np.asarray(r.filter(ImageFilter.GaussianBlur(1)), dtype=np.int16)
        gb = np.asarray(g.filter(ImageFilter.GaussianBlur(1)), dtype=np.int16)
        inked = (rb < 200) | (gb < 200)
        diff = np.abs(rb - gb) > 48
        score = 100.0 * diff.sum() / max(1, inked.sum())
        scores.append(round(float(score), 1))
        ra, ga = np.asarray(r), np.asarray(g)
        d = np.full(ra.shape + (3,), 255, np.uint8)
        d[(ra < 128) & (ga < 128)] = (150, 150, 150)
        d[(ra < 128) & ~(ga < 128)] = (220, 0, 0)
        d[~(ra < 128) & (ga < 128)] = (0, 60, 230)
        comp = Image.new("RGB", (r.width * 3 + 20, r.height), (255, 255, 255))
        comp.paste(r.convert("RGB"), (0, 0)); comp.paste(g.convert("RGB"), (r.width + 10, 0)); comp.paste(Image.fromarray(d), (2 * r.width + 20, 0))
        comp.save(os.path.join(a.out, f"cmp-{name}-p{i+1}.png"), optimize=True)
    wk_ms = open(os.path.join(a.out, name + ".webkit.ms")).read().strip() if os.path.exists(os.path.join(a.out, name + ".webkit.ms")) else "?"
    results[name] = {"pagesRef": len(rp), "blankRef": len(blank), "pagesGo": len(gp), "fsRef": ref_sizes(refpdf), "fsGo": rep.get("BodyPt"),
                     "score": scores, "bytesRef": os.path.getsize(refpdf), "bytesGo": os.path.getsize(gopdf),
                     "msRef": wk_ms, "msGo": rep.get("millis")}
    for f in rp + gp + blank:
        os.remove(f)
json.dump(results, open(os.path.join(a.out, "scores.json"), "w"), indent=1)
for n, r in results.items():
    print(f"{n:24s} pages {r['pagesRef']}(+{r['blankRef']} blank)/{r['pagesGo']} fs {r['fsRef']} / {r['fsGo']} score {r['score']} bytes {r['bytesRef']//1024}K/{r['bytesGo']//1024}K ms {r['msRef']}/{r['msGo']}")
