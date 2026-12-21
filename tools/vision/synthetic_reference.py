#!/usr/bin/env python3
"""synthetic_reference.py <coulisses> <dest.json> : a match nobody played, drawn at random, and what the campaign's
Python decoder makes of it, for the Go tests of pkg/blunderdb/assist (testdata/synthetic.json).

Nothing comes from a video. The trace holds, on purpose, what each rule of the decoder is there for: a die that is in
fact a logo, two bands out of the picture claiming checkers, bands misread for a whole stay, a double read on an
opening roll, a roll without an event, an event that is no roll, a second game. There is no stretch the video hides:
Python has no rule for one.

Reads only the campaign; about six minutes, nearly all of them the prior's engine. Run with
vision-proto's interpreter: the campaign's modules need numpy."""
import base64
import json
import os
import runpy
import sys

sys.dont_write_bytecode = True
CO, DEST = [os.path.abspath(p) for p in sys.argv[1:3]]
os.environ['T1_LECT'] = f'{CO}/finale/cache/n1'
sys.argv = [sys.argv[0]]
runpy.run_path(f'{CO}/finale/hook/sitecustomize.py')
for d in ('acc', 'pions', 'fusion', 's5a', 'd'):
    sys.path.insert(0, f'{CO}/{d}')

import decodeur as PV  # noqa: E402
import memo  # noqa: E402
import numpy as np  # noqa: E402
import persist_rapide  # noqa: E402

memo.installe(PV)
persist_rapide.installe(PV)

TR = PV.TRS1
sys.path.insert(0, f'{CO}/sd_des')
import des_vrais  # noqa: E402

rng = np.random.default_rng(20)
STEP, LASTS, EVERY = 250, 1500, 3250
H, C1 = 1, 1  # player 1 on top with the light checkers, bearing off on the left
BAND = [TR.case(H, 25 - i) for i in range(1, 25)]  # of player 1's point i
HIDDEN = (4, 17)
LOGO = (400., 300.)


def noisy(n, right, least):
    lp = -(least + 7 * rng.random(n))
    lp[right] = -.3 * rng.random()
    return lp


def cell(n):
    """of a point holding n, player 1's negative, in 3 colours by 16 counts."""
    return 0 if n == 0 else ((2 if n < 0 else 1) * 16 + abs(int(n)))


class Reader:
    """reads boards, mistaken now and then for as long as a point does not change."""

    def __init__(self):
        self.was, self.mistake = [None] * 25, [0] * 25

    def read(self, g):
        points, seen = np.zeros((24, 48)), np.ones(24)
        for i in range(1, 25):
            if g[i] != self.was[i]:
                self.was[i] = g[i]
                self.mistake[i] = int(rng.choice([-1, 1])) if g[i] and rng.random() < .12 else 0
            n = int(g[i])
            if abs(n) > 1:
                n += self.mistake[i] * (1 if n > 0 else -1)
            points[BAND[i - 1]] = noisy(48, cell(n), .2)
        for b in HIDDEN:
            points[b], seen[b] = noisy(48, 16 + 3, 6), .2
        bar = np.zeros((2, 5))
        bar[C1], bar[1 - C1] = noisy(5, min(int(-g[25]), 4), .3), noisy(5, min(int(g[0]), 4), .3)
        return points.astype(np.float32), bar.astype(np.float32), seen.astype(np.float32)


def played():
    """[(dice read, board before)], one for each event."""
    out = []
    for game, n in enumerate((9, 7)):
        g, side = PV.DEP, 1 if game == 0 else -1
        for k in range(n):
            j = int(rng.choice([q for q, r in enumerate(PV.JETS) if k or r[0] != r[1]]))
            read = PV.JETS[j]
            if k == 0:
                read = (read[0], read[0])
            if (game, k) != (0, 5):  # that one has no event
                out.append((read, g, k == 0))
            if (game, k) == (1, 4):  # nobody rolled these
                out.append(((2, 5), g, False))
            plays = PV.coups_legaux(PV.vers_abs(g, side), *PV.JETS[j])
            if plays:
                g = PV.vers_abs(plays[int(rng.integers(len(plays)))], side)
            side = -side
    return out


def draw():
    events, reader = played(), Reader()
    end = EVERY * (len(events) + 1)
    ms = np.arange(0, end, STEP)
    peaks, logp = np.zeros((len(ms), 8, 3)), np.full((len(ms), 8, 7), -9.)
    E, rests = [], []
    for e, (read, g, opening) in enumerate(events):
        t0 = EVERY * (e + 1)
        at = [(20. + 37 * e % 700, 20. + 61 * e % 250), (60. + 37 * e % 700, 20. + 61 * e % 250)]
        logo = e % 4 == 2
        if logo:
            at[1] = LOGO
        rows = np.nonzero((ms >= t0) & (ms <= t0 + LASTS))[0]
        for q in range(2):
            face = 5 if logo and q else read[q] - 1
            for f in rows:
                peaks[f, q] = (*at[q], .9)
                lp = -(1.5 + 4 * rng.random(7))
                lp[face] = -.2 * rng.random()
                if opening and q:  # as good as another face
                    lp[(face + 1) % 6] = lp[face] - .4
                logp[f, q] = lp
        E.append((t0, t0 + LASTS, rows))
        rests.append((t0 - STEP, *reader.read(g)))
    return ms, peaks.astype(np.float32), logp.astype(np.float32), E, rests, end


MS, PEAKS, LOGP, E, RESTS, END = draw()


def rolls():
    S = np.stack([np.stack([LOGP[rows, q, :6].mean(0) for q in range(2)]) for _, _, rows in E])
    present = np.zeros((len(E), 2))
    for e, (_, _, rows) in enumerate(E):
        for q in range(2):
            near = (np.abs(PEAKS[:, :, :2] - np.median(PEAKS[rows, q, :2], 0)).max(2) <= 4) & (PEAKS[:, :, 2] >= .1)
            present[e, q] = near.any(1).mean()
    r = des_vrais.reglage('retenu')
    return np.log(des_vrais.prob_jets(S, present, r['beta'], r['eps'], r['a'], r['b'], r['topk']))


def readings():
    # Repos numbers the bands it masks by point, not by place: it is given them so.
    return {i: TR.Repos(p.reshape(24, 3, 16), b, s[BAND], H, C1) for i, (_, p, b, s) in enumerate(RESTS)}


def decoded(prior):
    cfg = dict(PV.DEFAUT, desv=True, persist=True, apriori=prior, sens=1, **PV.etalonne('a new match'))
    TR.charge = lambda nom: readings()
    X = dict(per=PV.Persist('a new match', len(E), 'tous'))
    if prior:
        X['apr'] = PV.Apriori('synthetic')
    OB = {i: PV.Obs(p.reshape(24, 3, 16), b, s, H, C1) for i, (_, p, b, s) in enumerate(RESTS)}
    LJ = dict(enumerate(rolls()))
    score, node = PV.decode(len(E), OB, LJ, {}, cfg, set(), 64, 3, set(), X=X)
    steps = PV.deroule(node)
    out = dict(score=float(score), steps=[[int(i), kind, [int(v) for v in g], [int(v) for v in jet] if jet else None, int(jo)]
                                          for i, kind, g, jet, jo in steps])
    if prior:
        out['traits'] = traits(steps, X['apr'], X, LJ)
        out['wrong'] = doubts(out['traits'])
    return out


CAP, MISSED_NEAR, LAST = 12., 5, 3
COLUMN = np.arange(26)


def cap(v):
    return max(-CAP, min(CAP, v))


def counts(logs, held):
    """checkers of each side on the points a picture shows: as read, as held."""
    seen = np.ptp(logs[:24], 1) > 0
    out = []
    for c in (logs[:24].argmax(1), held[:24]):
        n = c.astype(int)[seen] - 15
        out.append(np.array([-n[n < 0].sum(), n[n > 0].sum()]))
    return out


def traits(steps, missed_prior, X, LJ):
    """what the doubt of each play is drawn from, as pkg/blunderdb/assist/doubt.go has it: one row a play, None
    where a trait does not apply. `changed` is left to Go, whose decoder alone tells it."""
    per, n, shown = X['per'], len(E), set(range(len(E)))
    logs = np.diff(per.P, axis=0)
    hold = lambda g: PV.classes(np.asarray(g))
    ends = lambda s: s[0] + (s[1] == 'jet')
    board, since, reached, missed, rows = PV.DEP, np.zeros(26, int), 0, [], []
    for q, s in enumerate(steps):
        i, kind, g, roll, side = s
        after, was = hold(g), hold(board)
        now = np.where(after != was, i + 1, since)
        if kind != 'nouv':
            nxt = steps[q + 1] if q + 1 < len(steps) else None
            a = i + 1
            b = max(a, min(i + LAST + 1, n) if nxt is None else ends(nxt))
            row = dict.fromkeys(NAMES)
            pictures = [j for j in range(a, b) if j in shown]
            residual = lambda j, c: float((logs[j].max(1) - logs[j][COLUMN, c]).sum())
            if pictures:
                j = pictures[0]
                row['resid1'], row['before'] = residual(j, after), cap(residual(j, after) - residual(j, was))
                row['resid'] = float(np.mean([residual(j, after) for j in pictures]))
                read, held = counts(logs[j], after)
                row['count'] = float(np.abs(read - held).sum())
                if i in shown:
                    read0, held0 = counts(logs[i], was)
                    row['dcount'] = float(np.abs((read - read0) - (held - held0)).sum())
            dice = np.log(ROLLS_PRIOR) if kind == 'manque' else LJ[i].copy()
            mine = PV.JETS.index(tuple(roll))
            if kind == 'jet':
                row['dice_rank'], row['dice_gap'] = float((dice > dice[mine]).sum()), float(dice.max() - dice[mine])
                row['dice_logp'] = float(dice[mine])
            row['missed'] = float(kind == 'manque')
            row['missed_near'] = float(sum(e >= i - MISSED_NEAR for e in missed) + (nxt is not None and nxt[1] == 'manque'))
            same, other = -np.inf, -np.inf
            for r, jet in enumerate(PV.JETS):
                G = [PV.vers_abs(p, side) for p in PV.coups_legaux(PV.vers_abs(board, side), *jet)] or [board]
                prior = missed_prior.lp(board, side, r, G)
                C = hold(np.stack(G))
                start = np.where(C == was, since, a)
                score = dice[r] + prior + per.F(b, start, C) - per.F(a, start, C)
                if (board[:28] == PV.DEP[:28]).all() and jet[0] == jet[1]:
                    score = score + np.log(1e-3)
                if r != mine:
                    other = max(other, score.max())
                    continue
                k = next(k for k, p in enumerate(G) if (p[:28] == np.asarray(g)[:28]).all())
                chosen, row['prior_gap'] = score[k], float(prior.max() - prior[k])
                if len(G) > 1:
                    same = np.delete(score, k).max()
            row['margin_play'], row['margin_roll'] = cap(chosen - same), cap(chosen - other)
            row['skipped'] = float(i - reached + (n if nxt is None else nxt[0]) - ends(s))
            row['unshown'] = float(not pictures)
            rows.append([None if row[k] is None else float(row[k]) for k in NAMES])
        if kind == 'manque':
            missed.append(i)
        board, since, reached = np.asarray(g), now, ends(s)
    return rows


ROLLS_PRIOR = np.array([(1 if a == b else 2) / 36 for a, b in PV.JETS])
MODEL = json.load(open(os.path.join(os.path.dirname(os.path.abspath(__file__)), '../../pkg/blunderdb/assist/doubt.json')))
NAMES = [k for k in MODEL['names'] if k != 'changed']


def doubts(rows):
    """the chance that each play is wrong, the prior having changed none."""
    out = []
    for row in rows:
        x = np.array([np.nan if v is None else v for v in row + [0.]])
        x = np.where(np.isnan(x), MODEL['missing'], x)
        out.append(float(1 / (1 + np.exp(-((x - MODEL['mean']) / MODEL['scale'] @ np.array(MODEL['weights']) + MODEL['bias'])))))
    return out


def b64(a, dtype='<f4'):
    return base64.b64encode(np.ascontiguousarray(a).astype(dtype).tobytes()).decode()


trace = dict(version=1, durationMs=int(END),
             dice=dict(radius=8, ms=b64(MS, '<i4'), peaks=b64(PEAKS), logp=b64(LOGP), black=[]),
             view=dict(homeRight=H & 1 == 0, player1Bottom=False, player1Light=C1 == 1),
             rests=[dict(previousEndMs=int(E[i - 1][1]) if i else None, rollMs=int(E[i][0]), ms=int(at), points=b64(p), bar=b64(b), seen=b64(s))
                    for i, (at, p, b, s) in enumerate(RESTS)])
with open(DEST, 'w') as f:
    json.dump(dict(names=NAMES, trace=trace, on=decoded(True), off=decoded(False)), f)
