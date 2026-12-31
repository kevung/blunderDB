# Temps par décision (ms) par catégorie : moyenne, médiane, p90, total.
# usage: python3 -I temps.py items.jsonl res1.jsonl [res2.jsonl ...]
import json, sys, statistics as st
items = {r['id']: r for r in map(json.loads, open(sys.argv[1]))}
cats = ['checker match', 'cube match', 'checker money', 'cube money']
print(f"{'fichier':34s} " + ' | '.join(f'{c:>22s}' for c in cats) + ' |  total s')
for p in sys.argv[2:]:
    by = {c: [] for c in cats}
    tot = 0
    for r in map(json.loads, open(p)):
        it = items[r['id']]
        by[f"{it['kind']} {'money' if it['money'] else 'match'}"].append(1000 * r['sec'])
        tot += r['sec']
    cells = []
    for c in cats:
        v = sorted(by[c])
        cells.append(f"{st.mean(v):7.1f} {st.median(v):6.1f} {v[int(.9*len(v))]:7.1f}" if v else ' ' * 22)
    print(f"{p:34s} " + ' | '.join(cells) + f' | {tot:8.1f}')
