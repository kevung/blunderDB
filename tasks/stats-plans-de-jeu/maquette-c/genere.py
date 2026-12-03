"""Assemble les chiffres de la maquette C à partir des sorties de l'outil
(outil_maquette.go.txt) : base entière et joueur de référence. Aucune valeur
saisie à la main hors des précisions jugées de l'AUDIT (§2, §6)."""
import json, math, sys
from datetime import datetime

base = json.load(open(sys.argv[1]))
pl = json.load(open(sys.argv[2]))
B, P = base['cats'], pl['cats']
N = P['all']['n']
# Niveau attendu : la base dans la catégorie, ramenée au niveau global du joueur.
RATIO = (P['all']['sum'] / N) / (B['all']['sum'] / B['all']['n'])

def prc(a, n=None):
    return 500 * a['sum'] / 1000 / (n or a['n']) if a['n'] else 0

def denom(key):
    """Les familles et les thèmes ne comptent que des erreurs : leur PR se
    rapporte aux décisions de leur structure (famille) ou à toutes (thème)."""
    if key.startswith('fam:'):
        return 'st:' + key[4:].split('|')[0]
    if key.startswith('theme:'):
        return 'all'
    return key

def entry(key):
    p, b = P.get(key), B.get(key)
    if not p:
        return None
    dp, db_ = P[denom(key)], B.get(denom(key))
    mean = p['sum'] / N
    var = max(p['sumsq'] / N - mean * mean, 0)
    se = 0.5 * math.sqrt(var / N)  # en points de PR
    pr_cat = 500 * p['sum'] / 1000 / dp['n']
    pr_base = 500 * b['sum'] / 1000 / db_['n'] if b else None
    excess = (pr_cat - pr_base * RATIO) * dp['n'] / N if b else None
    return dict(n=dp['n'], nerr=p['nerr'], contrib=0.5 * mean, ci=1.96 * se,
                pr=pr_cat, pr_base=pr_base, excess=excess,
                base_n=b['n'] if b else 0, base_nerr=b['nerr'] if b else 0)

out = {'cats': {}, 'base_total': base['total'], 'player_total': N,
       'pr_player': prc(P['all']), 'ratio': RATIO, 'pr_base': prc(B['all']),
       'check': {'phase': [base['total'] - base['phase_mismatch'], base['total']],
                 'pip': [base['total'] - base['pip_abs_mismatch'], base['total']]}}
for k in P:
    out['cats'][k] = entry(k)
# base-only counts for keys absent from the player
for k in B:
    if k not in out['cats']:
        out['cats'][k] = dict(n=0, nerr=0, contrib=0, ci=0, pr=0, pr_base=prc(B[k]),
                              excess=None, base_n=B[k]['n'], base_nerr=B[k]['nerr'])

# série par match : PR glissant sur 10 matchs
ms = pl['matches']
series = []
for i, m in enumerate(ms):
    w = ms[max(0, i - 9): i + 1]
    s = sum(x['sum'] for x in w); n = sum(x['n'] for x in w)
    series.append({'d': m['date'][:10], 'pr': 500 * m['sum'] / 1000 / m['n'],
                   'roll': 500 * s / 1000 / n})
out['series'] = series
# tendance des 30 derniers matchs, en PR par semaine
last = series[-30:]
t = [datetime.fromisoformat(x['d']).timestamp() / (7 * 86400) for x in last]
y = [x['roll'] for x in last]
tm, ym = sum(t) / len(t), sum(y) / len(y)
slope = sum((a - tm) * (b - ym) for a, b in zip(t, y)) / sum((a - tm) ** 2 for a in t)
out['trend'] = {'slope_per_week': slope, 'from': last[0]['d'], 'to': last[-1]['d'], 'n': len(last),
                'weeks_span': t[-1] - t[0]}
import re
html = open(sys.argv[3]).read()
blob = json.dumps(out, ensure_ascii=False, separators=(',', ':'))
html = re.sub(r'(<script id="data" type="application/json">).*?(</script>)',
              lambda m: m.group(1) + blob + m.group(2), html, count=1, flags=re.S)
open(sys.argv[3], 'w').write(html)
