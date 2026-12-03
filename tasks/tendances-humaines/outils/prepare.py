"""Builds the decision table of the study from the extractor's CSVs.

    python3 -I prepare.py OUT_DIR

Reads cube.csv, pr_seat.csv, games.csv, matches.csv from OUT_DIR and writes
OUT_DIR/decisions.npz: one row per doubler decision and per response, with
the deciding player's PR measured on his OTHER matches (so the decision being
predicted never enters the predictor), the true cube category recomputed from
ND/DT/DP, and the Crawford state derived from the games of the match.
"""

import csv
import sys
from array import array
from collections import defaultdict

import numpy as np

out = sys.argv[1]
csv.field_size_limit(1 << 24)

# Category codes, doubler's view, from the cubeful equities.
ND_TAKE, DT, DP, TG = 0, 1, 2, 3


def category(nd, dt, dp):
    best_double = min(dt, dp)
    if best_double > nd:
        return DT if dt <= dp else DP
    return TG if dp < dt else ND_TAKE


def norm(name):
    return " ".join((name or "").lower().split())


# Seats and players.
seat_name = {}
match_len = {}
with open(f"{out}/matches.csv", newline="") as f:
    for r in csv.DictReader(f):
        m = int(r["match_id"])
        seat_name[(m, 1)] = norm(r["p1"])
        seat_name[(m, -1)] = norm(r["p2"])
        match_len[m] = int(r["match_length"] or 0)

# PR per seat (countedExpr semantics), then leave-one-match-out per player.
seat_err = {}
tot = defaultdict(lambda: [0, 0])
with open(f"{out}/pr_seat.csv", newline="") as f:
    for r in csv.DictReader(f):
        k = (int(r["match_id"]), int(r["player"]))
        n = int(r["n_chk"]) + int(r["n_cube"])
        e = int(r["e_chk"]) + int(r["e_cube"])
        seat_err[k] = (n, e)
        name = seat_name.get(k, "")
        if name:
            tot[name][0] += n
            tot[name][1] += e


def pr_other(k):
    """PR of the seat's player on his other matches, NaN under 1000 decisions."""
    name = seat_name.get(k, "")
    if not name:
        return np.nan, 0
    n, e = tot[name]
    sn, se = seat_err.get(k, (0, 0))
    n, e = n - sn, e - se
    if n < 1000:
        return np.nan, n
    return 0.5 * e / n, n


def pr_match(k):
    n, e = seat_err.get(k, (0, 0))
    return (0.5 * e / n) if n else np.nan


# Crawford state per game: 0 before, 1 the Crawford game, 2 post-Crawford.
games = defaultdict(list)
with open(f"{out}/games.csv", newline="") as f:
    for r in csv.DictReader(f):
        games[int(r["match_id"])].append(
            (int(r["game_number"]), int(r["game_id"]), int(r["s1"] or 0), int(r["s2"] or 0))
        )
craw = {}
for m, gs in games.items():
    L = match_len.get(m, 0)
    seen = False
    for _, gid, s1, s2 in sorted(gs):
        at = L > 0 and (s1 == L - 1 or s2 == L - 1)
        if at and not seen:
            craw[gid] = 1
            seen = True
        elif seen:
            craw[gid] = 2
        else:
            craw[gid] = 0

# Typed arrays: Python lists of 1.6 M rows x 30 columns would not fit the
# memory the study is allowed.
cols = defaultdict(lambda: array("d"))
with open(f"{out}/cube.csv", newline="") as f:
    for r in csv.DictReader(f):
        m, gid, pl = int(r["match_id"]), int(r["game_id"]), int(r["player"])
        nd, dt, dp = float(r["nd"]), float(r["dt"]), float(r["dp"])
        ca = int(r["cube_action"])
        resp = int(r["response"])
        if resp == 0:
            act = 1 if ca in (8, 14) else 0
        else:
            act = 1 if ca == 9 else 0  # 1 = take
        k = (m, pl)
        pro, nother = pr_other(k)
        cols["match"].append(m)
        cols["game"].append(gid)
        cols["move"].append(int(r["move_number"]))
        cols["player"].append(pl)
        cols["resp"].append(resp)
        cols["act"].append(act)
        cols["err"].append(int(r["err_mp"] or 0))
        cols["close"].append(int(r["close"]))
        cols["away_me"].append(int(r["away_me"]))
        cols["away_opp"].append(int(r["away_opp"]))
        cols["cube"].append(int(r["cube_value"]))
        cols["owner"].append(int(r["cube_owner"]))
        cols["pip_me"].append(int(r["pip_me"]))
        cols["pip_opp"].append(int(r["pip_opp"]))
        cols["phase"].append(int(r["phase"]))
        cols["gtype"].append(int(r["gtype"]))
        cols["nocontact"].append(int(r["no_contact"]))
        cols["nd"].append(nd)
        cols["dt"].append(dt)
        cols["dp"].append(dp)
        cols["cat"].append(category(nd, dt, dp))
        cols["gam"].append(float(r["gam"]))
        cols["ogam"].append(float(r["ogam"]))
        cols["len"].append(match_len.get(m, 0))
        cols["craw"].append(craw.get(gid, -1))
        cols["pr_other"].append(pro)
        cols["n_other"].append(nother)
        cols["pr_match"].append(pr_match(k))
        cols["pr_opp_other"].append(pr_other((m, -pl))[0])

arr = {k: np.asarray(v) for k, v in cols.items()}
np.savez_compressed(f"{out}/decisions.npz", **arr)
print("rows", len(arr["match"]))
