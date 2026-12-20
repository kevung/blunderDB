#!/usr/bin/env python3
"""decoder_reference.py <coulisses> <sorties> <dest> <M> [apriori=0] : what the campaign's Python decoder does on a match,
as JSON for the Go tests of pkg/blunderdb/assist (BLUNDERDB_ASSIST_MATCHES=<dest>).

Reads only the campaign (<coulisses>) and the outputs of vision-proto (<sorties>) ; writes only <dest>/<M>/ :
  links to the match's traces (des.npz, ev.npz, preds.npz, orientation.json, presence.npy) ;
  oracle.json : what was transcribed (rolls, boards, starts of games), the pairing with the events, the parameters of the
    match (those of a left-out match for R1-R4) and the assisted replay, prior on and off ;
  rolls.npz : the log-likelihood of the 21 rolls at each event ;
  full.json : the whole decoding, prior on. With apriori=0, full0.json : the same with the prior off, computed here by
    the campaign's own code (several minutes).
Run with vision-proto's interpreter: the campaign's modules need numpy."""
import json
import os
import pickle
import runpy
import sys

sys.dont_write_bytecode = True
CO, OUT, DEST, M = [os.path.abspath(p) for p in sys.argv[1:4]] + [sys.argv[4]]
OFF = 'apriori=0' in sys.argv[5:]
GEL = 'finale' if M in ('N297', 'N299') else 't1'
os.environ['T1_LECT'] = f'{CO}/{GEL}/cache/n1'
sys.argv = [sys.argv[0]]
runpy.run_path(f'{CO}/{GEL}/hook/sitecustomize.py')
for d in ('acc', 'pions', 'fusion', 's5a', 'd'):
    sys.path.insert(0, f'{CO}/{d}')

import assiste_d as AD  # noqa: E402
import decodeur as PV  # noqa: E402
import memo  # noqa: E402
import numpy as np  # noqa: E402
import persist_rapide  # noqa: E402

memo.installe(PV)
persist_rapide.installe(PV)
CFG = dict(PV.DEFAUT, desv=True, persist=True, apriori=not OFF)
C1 = 1 if M == 'R4' else None


def elements(R):
    return [[int(i), kind, [int(v) for v in g], [int(v) for v in jet] if jet else None, int(jo)] for i, kind, g, jet, jo in R]


def write(name, value):
    with open(f'{DEST}/{M}/{name}', 'w') as f:
        json.dump(value, f, ensure_ascii=False)


os.makedirs(f'{DEST}/{M}', exist_ok=True)
if OFF:
    C, OB, E, LJ, X, cfg = PV.prepare(M, dict(CFG), C1)
    cfg.pop('_cal')
    longs = set(np.nonzero(E['t1'] - E['t0'] > AD.AP.LONG)[0].tolist())
    _, node = PV.decode(len(E['t0']), OB, LJ, {}, dict(cfg, sens=1), set(), 64, 3, longs, X=X)
    write('full0.json', elements(PV.deroule(node)))
    sys.exit()

for f in ('des.npz', 'ev.npz', 'preds.npz', 'orientation.json', 'presence.npy'):
    if not os.path.exists(f'{DEST}/{M}/{f}'):
        os.symlink(f'{OUT}/{M}/{f}', f'{DEST}/{M}/{f}')
LJ = PV.prepare(M, dict(CFG, apriori=False), C1)[3]
np.savez(f'{DEST}/{M}/rolls.npz', logp=np.stack([LJ[i] for i in range(len(LJ))]))
write('full.json', elements(pickle.load(open(f'{OUT}/{M}/plein.pkl', 'rb'))['R']))


def replay(path):
    r = pickle.load(open(path, 'rb'))
    return dict(actions=r['actions'], cubes=r['videau'], channels=r['canaux'],
                interventions=[[int(q), c, int(g)] for q, c, _, g in r['detail']])


C = AD.joint_sans.coups_match(M)
_, _, A = AD.AP.apparie(M, C)
T, _, _ = AD.verite(M, C, A)
P = PV.PARAMS.get(M, PV.PARAMS['tous'])
OR = json.load(open(f'{CO}/pions/orientation.json'))[M]
write('oracle.json', dict(
    h=OR['h'], c1=C1 if C1 is not None else OR['c1'],
    params=dict({k: P[k] for k in ('pi', 'T', 'Tb', 'rho')}, **PV.etalonne(M)),
    plays=[dict(game=int(c['partie']), side=int(c['joueur']), dice=sorted(int(d) for d in c['des']), imposed=bool(c['fictif']),
                first=bool(c['premier']), rollMs=c['roll'], tickMs=c['tick'], after=[int(v) for v in c['apres']],
                onEvent=t == 'ev', event=int(e)) for c, (t, e) in zip(C, A)],
    sequence=[dict(play=t[1]) if t[0] == 'coup' else dict(newGame=int(t[1]), side=int(t[2]), event=int(t[3])) for t in T],
    on=replay(f'{OUT}/{M}/assiste.pkl'), off=replay(f'{CO}/e-f0/cache/assiste_n1a0_{M}.pkl')
    if os.path.exists(f'{CO}/e-f0/cache/assiste_n1a0_{M}.pkl') else None))
