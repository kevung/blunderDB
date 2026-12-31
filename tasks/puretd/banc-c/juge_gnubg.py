# Juge money indépendant : gnubg 2-ply cubeful (Jacoby, sans beaver) sur g_ids.txt
# (« id kind gnubgid » par ligne), une ligne JSON par décision, format Result du banc.
# usage: gnubg -t -q -p juge_gnubg.py < /dev/null   (depuis build-etude/)
import gnubg, json, time
for c in ["set jacoby on", "set beavers off",
          "set evaluation chequerplay evaluation plies 2", "set evaluation chequerplay evaluation cubeful on",
          "set evaluation chequerplay evaluation prune on",
          "set evaluation cubedecision evaluation plies 2", "set evaluation cubedecision evaluation cubeful on"]:
    gnubg.command(c)
ec = gnubg.evalcontext(1, 2, 0, 1, 0.0)
out = open("j_gnubg2.jsonl", "w")
for line in open("g_ids.txt"):
    i, kind, gid = line.split()
    r = {"id": int(i), "engine": "gnubg-2"}
    t = time.time()
    try:
        gnubg.command("set gnubgid " + gid)
        if kind == "checker":
            h = gnubg.hint(1000)["hint"]
            r["move"], r["marks"], r["nd"] = h[0]["move"], True, h[0]["equity"]
            r["plays"] = [m["move"] for m in h]
            r["eqs"] = [m["equity"] for m in h]
            r["plies"] = [m["context"]["plies"] if "context" in m else -1 for m in h]
        else:
            b, ci = gnubg.board(), gnubg.cubeinfo()
            cf = gnubg.cfevaluate(b, ci, ec)
            r["nd"], r["dt"], r["dp"] = cf[1], cf[2], cf[3]
            r["cl"] = gnubg.evaluate(b, ci, ec)[5]
    except Exception as e:
        r["err"] = str(e)
    r["sec"] = time.time() - t
    out.write(json.dumps(r) + "\n"); out.flush()
out.close()
print("JUGE FINI", flush=True)
