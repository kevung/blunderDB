# Compare two ptd_banc outputs: time ratio, choice agreement, max |Δ| on every
# equity written (nd, dt, cl, eqs). usage: python3 -I compare.py REF.jsonl VAR.jsonl
import json, sys
def load(p): return {r['id']: r for r in map(json.loads, open(p))}
a, b = load(sys.argv[1]), load(sys.argv[2])
ta = sum(r['sec'] for r in a.values()); tb = sum(r['sec'] for r in b.values())
dmax, ddiff, n, bits = 0.0, 0, 0, 0
for i, ra in a.items():
    rb = b.get(i)
    if not rb: continue
    n += 1
    if ra.get('move') != rb.get('move'): ddiff += 1
    same = True
    for k in ('nd', 'dt', 'cl'):
        if k in ra and k in rb:
            dmax = max(dmax, abs(ra[k] - rb[k])); same &= ra[k] == rb[k]
    for x, y in zip(ra.get('eqs', []), rb.get('eqs', [])):
        if x != -99 and y != -99: dmax = max(dmax, abs(x - y)); same &= x == y
    bits += same
print(f"{sys.argv[2]}: n={n} temps {tb:.3f}s / {ta:.3f}s = {100*(tb/ta-1):+.1f}% ; choix différents {ddiff} ; |Δ| max {dmax:.3g} ; identiques au bit {bits}/{n}")
