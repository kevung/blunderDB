#!/usr/bin/env python3
"""Charge une table SQLite (schema courant) dans PostgreSQL par COPY, sous le tenant 1. Usage : charge.py TABLE"""
import csv, datetime, sqlite3, subprocess, sys, io
T = sys.argv[1]
DB = "bmab-europe.db"
EPOCH = datetime.datetime(1970, 1, 1, tzinfo=datetime.timezone.utc)
def pgcols():
    o = subprocess.run(["docker", "exec", "bmab-banc", "psql", "-U", "admin", "-d", "bmab_full", "-AtF", "\t", "-c",
        f"select column_name, data_type from information_schema.columns where table_schema='public' and table_name='{T}' order by ordinal_position"],
        capture_output=True, text=True, check=True).stdout
    return [l.split("\t") for l in o.splitlines() if l]
con = sqlite3.connect(f"file:{DB}?mode=ro", uri=True)
scols = {r[1] for r in con.execute(f"select * from pragma_table_info('{T}')")}
con.text_factory = bytes
cols = [(c, t) for c, t in pgcols() if c in scols or c == "tenant_id"]
def ts(v):
    if isinstance(v, (int, float)):
        try:
            return (EPOCH + datetime.timedelta(seconds=v)).isoformat()
        except OverflowError:
            return None
    s = v.decode() if isinstance(v, bytes) else str(v)
    if not s:
        return None
    s = s.replace(" +0000 UTC", "+00").replace(" UTC", "")
    if " m=" in s:
        s = s.split(" m=")[0]
    if s[-3:] != "+00" and "+" not in s[10:] and "Z" not in s:
        s += "+00"
    return s
conv = []
for c, t in cols:
    if c == "tenant_id":
        conv.append(None)
    elif t == "boolean":
        conv.append(lambda v: None if v is None else ("t" if int(v) else "f"))
    elif t == "bytea":
        conv.append(lambda v: None if v is None else "\\x" + (v if isinstance(v, bytes) else str(v).encode()).hex())
    elif t.startswith("timestamp"):
        conv.append(lambda v: None if v is None else ts(v))
    elif t == "uuid":
        conv.append(lambda v: None if v in (None, b"", "") else (v.decode() if isinstance(v, bytes) else v))
    else:
        conv.append(lambda v: None if v is None else (v.decode() if isinstance(v, bytes) else v))
sel = ", ".join(c for c, _ in cols if c != "tenant_id")
names = ", ".join(c for c, _ in cols)
p = subprocess.Popen(["docker", "exec", "-i", "bmab-banc", "psql", "-U", "admin", "-d", "bmab_full", "-v", "ON_ERROR_STOP=1", "-c",
    f"set session_replication_role=replica; copy {T}({names}) from stdin with (format csv, null '\\N')"], stdin=subprocess.PIPE, text=True)
w = csv.writer(p.stdin, lineterminator="\n")
n = 0
for row in con.execute(f"select {sel} from {T}"):
    out, k = [], 0
    for f in conv:
        if f is None:
            out.append(1)
            continue
        v = f(row[k]); k += 1
        out.append("\\N" if v is None else v)
    w.writerow(out)
    n += 1
p.stdin.close()
rc = p.wait()
print(T, n, "rc", rc, flush=True)
sys.exit(rc)
