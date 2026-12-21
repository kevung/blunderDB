#!/usr/bin/env python3
"""synthetic_reference.py <coulisses> <dest.json> : a match nobody played, drawn at random, and what the campaign's
Python decoder makes of it, for the Go tests of pkg/blunderdb/assist (testdata/synthetic.json).

Nothing comes from a video. The trace holds, on purpose, what each rule of the decoder is there for: a die that is in
fact a logo, two bands out of the picture claiming checkers, bands misread for a whole stay, a double read on an
opening roll, a roll without an event, an event that is no roll, a second game. There is no stretch the video hides:
Python has no rule for one. A second trace, a few rolls long, holds what the first leaves out of the doubt: a roll the
prior changes, sure plays, an opening double that is the only rival, a last board several pictures show.

Reads only the campaign; about eight minutes, nearly all of them the prior's engine. Run with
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


def board(**moved):
    """the start, with the points of `moved` (p13=-4) holding something else."""
    g = np.array(PV.DEP)
    for k, n in moved.items():
        g[int(k[1:])] = n
    return g


def flipped():
    """a match whose third roll is read 2-2, and shown so, a little: only the prior makes it a 6-2."""
    book = dict(p8=-2, p6=-4, p5=-2)  # 3-1: 8/5 6/5
    ones = dict(p8=-1, p7=-2, p6=-3, p5=-2)  # 1-1: 8/7(2) 6/5(2)
    reply = dict(book, p17=2, p19=4, p21=2)  # 4-2
    six = dict(reply, p24=-1, p18=-1, p13=-4, p11=-1)  # 6-2: 24/18 13/11
    twos = dict(reply, p13=-4, p11=-1, p6=-1, p4=-3)  # 2-2: 13/11 6/4(3)
    hit = dict(six, p12=4, p17=1, p18=2, p25=-1)  # 6-1: 12/18* 17/18
    # Of each event: the dice, what the second one may be instead, the board before, what the picture may show instead.
    # The last five are no rolls; then the board is alone for long, so that no die passes for a mark on it.
    events = [((1, 3), 1, {}, {}), ((2, 4), None, book, ones), ((2, 6), 2, reply, reply), ((1, 6), None, six, twos)]
    events += [(None, None, hit, hit)] * 5
    end = EVERY * (len(events) + 1) + 40000
    ms = np.arange(0, end, STEP)
    peaks, logp = np.zeros((len(ms), 8, 3)), np.full((len(ms), 8, 7), -9.)
    E, rests = [], []
    for e, (read, other, g, h) in enumerate(events):
        t0 = EVERY * (e + 1)
        rows = np.nonzero((ms >= t0) & (ms <= t0 + LASTS))[0]
        for q in range(2):
            peaks[rows, q] = (20. + 83 * e + 40 * q, 20. + 31 * e, .9)
            logp[rows, q, :6] = -9 if read else -1.8
            if read:
                logp[rows, q, read[q] - 1] = -.05
        if other:
            logp[rows, 1, read[1] - 1], logp[rows, 1, other - 1] = -.9, -.55
        E.append((t0, t0 + LASTS, rows))
        points, bar = np.full((24, 48), -9.), np.full((2, 5), -9.)
        g, h = board(**g), board(**h)
        for i in range(1, 25):
            points[BAND[i - 1], cell(int(g[i]))] = -.05 if g[i] == h[i] else -.75
            if g[i] != h[i]:
                points[BAND[i - 1], cell(int(h[i]))] = -.65
        if e > 4:  # no two pictures of the last board show it as well
            points[BAND[1], cell(0)], points[BAND[1], cell(1)] = -.05 - .4 * (e - 4), -.05
        bar[C1, int(-g[25])], bar[1 - C1, int(g[0])] = -.05, -.05
        rests.append((t0 - STEP, points.astype(np.float32), bar.astype(np.float32), np.ones(24, np.float32)))
    return ms, peaks.astype(np.float32), logp.astype(np.float32), E, rests, end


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
    def path(cfg, X, i0=0, **from_):
        score, node = PV.decode(len(E), OB, LJ, {}, cfg, set(), 64, 3, set(), i0=i0, X=X, **from_)
        return score, PV.deroule(node) if node else []

    def alone(i0, start, opening):
        """the steps the pictures and the rules alone take from event i0 on."""
        X0 = dict(per=PV.Persist('a new match', len(E), 'tous'))
        return path(dict(cfg, apriori=False), X0, i0, fais0=start, interdit={i0} if opening else set())[1]
    cfg = dict(PV.DEFAUT, desv=True, persist=True, apriori=prior, sens=1, **PV.etalonne('a new match'))
    TR.charge = lambda nom: readings()
    X = dict(per=PV.Persist('a new match', len(E), 'tous'))
    if prior:
        X['apr'] = PV.Apriori('synthetic')
    OB = {i: PV.Obs(p.reshape(24, 3, 16), b, s, H, C1) for i, (_, p, b, s) in enumerate(RESTS)}
    LJ = dict(enumerate(rolls()))
    score, steps = path(cfg, X)
    out = dict(score=float(score), steps=[[int(i), kind, [int(v) for v in g], [int(v) for v in jet] if jet else None, int(jo)]
                                          for i, kind, g, jet, jo in steps])
    if prior:
        out['traits'], out['seen'] = traits(steps, X['apr'], X, LJ, prior_made(steps, alone))
        out['wrong'], out['states'] = doubts(out['traits'])
    return out


CAP, MISSED_NEAR, LAST, SLACK = 12., 5, 3, 1e-6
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


def chances(kind, i, board, LJ):
    """of each roll, before any play is weighed; the rules forbid a double on an opening board."""
    out = np.log(ROLLS_PRIOR) if kind == 'manque' else np.array(LJ[i], dtype=float)
    if (np.asarray(board)[:28] == PV.DEP[:28]).all():
        out = out + np.log(1e-3) * np.array([a == b for a, b in PV.JETS])
    return out


def seen_alone(s, nxt, board, since, per, shown, LJ):
    """[roll, board] the pictures and the dice prefer to those of step s, over the pictures taken while its board stood;
    None when they prefer none, or when no picture shows it."""
    i, kind, g, roll, side = s
    was = PV.classes(np.asarray(board))
    held = lambda boards, first: (C := PV.classes(np.asarray(boards)), np.where(C == was, since, first))

    def prefers(j, a, b):
        C, start = held([a, b], j)
        shows = per.F(j + 1, start, C) - per.F(j, start, C)
        return shows[0] >= shows[1]
    a, b = i + 1, len(E) if nxt is None else nxt[0] + 1
    if kind == 'manque' and i in shown and prefers(i, g, board):
        a = i
    if nxt is not None and nxt[1] != 'jet' and b > a and b - 1 in shown and not prefers(b - 1, g, nxt[2]):
        b -= 1
    if not shown & set(range(a, b)):
        return None
    dice = chances(kind, i, board, LJ)

    def score(r, boards):
        C, start = held(boards, a)
        return dice[r] + per.F(b, start, C) - per.F(a, start, C)
    best, seen = score(PV.JETS.index(tuple(roll)), [g])[0], None
    for r, jet in enumerate(PV.JETS):
        G = [PV.vers_abs(p, side) for p in PV.coups_legaux(PV.vers_abs(board, side), *jet)] or [np.asarray(board)]
        for k, v in enumerate(score(r, G)):
            if v > best + SLACK:
                best, seen = v, [[int(d) for d in jet], [int(n) for n in G[k]]]
    return seen


def prior_made(steps, alone):
    """of each step, whether the prior made it what it is: what the pictures alone do next, from the same board, is
    another step. A game wrongly started is told by the play after it, what is left out at the end by the last play."""
    out, theirs, board, since, carried = [], alone(0, None, False), PV.DEP, np.zeros(26, int), False
    same = lambda a, b: a[:2] == b[:2] and (np.asarray(a[2])[:28] == np.asarray(b[2])[:28]).all() and a[3:] == b[3:]
    for s in steps:
        i, kind, g, _, side = s
        C, end = PV.classes(np.asarray(g)), i + (kind == 'jet')
        since, board = np.where(C != PV.classes(np.asarray(board)), i + 1, since), g
        here = not theirs or not same(theirs[0], s)
        out.append(here or carried)
        carried = kind == 'nouv' and out[-1]
        if here:
            start = [(0., np.asarray(g), side if kind == 'nouv' else -side, None, (np.minimum(since, end), C))]
            theirs = alone(end, start, kind == 'nouv')
        else:
            theirs = theirs[1:]
    out[-1] |= bool(theirs)
    return out


def traits(steps, missed_prior, X, LJ, made):
    """what the doubt of each play is drawn from, as pkg/blunderdb/assist/doubt.go has it: one row a play, None
    where a trait does not apply; then what the pictures alone prefer to each, None when it is the play itself."""
    per, n, shown = X['per'], len(E), set(range(len(E)))
    logs = np.diff(per.P, axis=0)
    hold = lambda g: PV.classes(np.asarray(g))
    ends = lambda s: s[0] + (s[1] == 'jet')
    board, since, reached, missed, rows, seen = PV.DEP, np.zeros(26, int), 0, [], [], []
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
            dice = chances(kind, i, board, LJ)
            mine = PV.JETS.index(tuple(roll))
            if kind == 'jet':
                read = LJ[i]
                row['dice_rank'], row['dice_gap'] = float((read > read[mine]).sum()), float(read.max() - read[mine])
                row['dice_logp'] = float(read[mine])
            row['missed'] = float(kind == 'manque')
            row['missed_near'] = float(sum(e >= i - MISSED_NEAR for e in missed) + (nxt is not None and nxt[1] == 'manque'))
            same, other = -np.inf, -np.inf
            for r, jet in enumerate(PV.JETS):
                G = [PV.vers_abs(p, side) for p in PV.coups_legaux(PV.vers_abs(board, side), *jet)] or [board]
                prior = missed_prior.lp(board, side, r, G)
                C = hold(np.stack(G))
                start = np.where(C == was, since, a)
                score = dice[r] + prior + per.F(b, start, C) - per.F(a, start, C)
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
            changed = seen_alone(s, nxt, board, since, per, shown, LJ)
            row['changed'] = float(changed is not None or made[q])
            seen.append(changed)
            rows.append([None if row[k] is None else float(row[k]) for k in NAMES])
        if kind == 'manque':
            missed.append(i)
        board, since, reached = np.asarray(g), now, ends(s)
    return rows, seen


ROLLS_PRIOR = np.array([(1 if a == b else 2) / 36 for a, b in PV.JETS])
MODEL = json.load(open(os.path.join(os.path.dirname(os.path.abspath(__file__)), '../../pkg/blunderdb/assist/doubt.json')))
NAMES = MODEL['names']


def doubts(rows):
    """the chance that each play is wrong, and how sure it is."""
    wrong, states = [], []
    for row in rows:
        x = np.array([np.nan if v is None else v for v in row])
        x = np.where(np.isnan(x), MODEL['missing'], x)
        p = float(1 / (1 + np.exp(-((x - MODEL['mean']) / MODEL['scale'] @ np.array(MODEL['weights']) + MODEL['bias']))))
        is_ = dict(zip(NAMES, row))
        wrong.append(p)
        states.append('uncertain' if is_['missed'] or is_['unshown'] else 'check' if is_['changed'] or p > MODEL['threshold'] else 'sure')
    return wrong, states


def b64(a, dtype='<f4'):
    return base64.b64encode(np.ascontiguousarray(a).astype(dtype).tobytes()).decode()


def reference(drawn, priors):
    global MS, PEAKS, LOGP, E, RESTS
    MS, PEAKS, LOGP, E, RESTS, end = drawn
    trace = dict(version=1, durationMs=int(end),
                 dice=dict(radius=8, ms=b64(MS, '<i4'), peaks=b64(PEAKS), logp=b64(LOGP), black=[]),
                 view=dict(homeRight=H & 1 == 0, player1Bottom=False, player1Light=C1 == 1),
                 rests=[dict(previousEndMs=int(E[i - 1][1]) if i else None, rollMs=int(E[i][0]), ms=int(at), points=b64(p), bar=b64(b), seen=b64(s))
                        for i, (at, p, b, s) in enumerate(RESTS)])
    return dict(names=NAMES, trace=trace, **{key: decoded(prior) for key, prior in priors})


match = dict(reference(draw(), (('on', True), ('off', False))), flipped=reference(flipped(), (('on', True),)))
with open(DEST, 'w') as f:
    json.dump(match, f)
