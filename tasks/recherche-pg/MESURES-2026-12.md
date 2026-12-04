# Recherche PostgreSQL sur le banc BMAB — mesures 2026-12 (inachevé, à reprendre)

## État

Aucune mesure ni correction encore : le temps est passé à monter une base pleine sur le banc.

- Le banc nommé `bmab-nvme` (relevé O3 de gammonGo #3479, `smith`) est injoignable d'ici. Sur
  192.168.1.18, `~/bmab-banc` ne contient ni `RAPPORT-959.md` ni `sauvegarde/`, et sa base PG
  n'a que les paliers 1 % et 10 %.
- Base pleine montée sur 192.168.1.18 : conteneur `bmab-banc` (PostgreSQL 15, réglages de
  production, 704 Mo), base **`bmab_full`** (neuve, aucune autre touchée), rôle ordinaire `bdb`
  (mot de passe : `~/bmab-banc/recherche-pg/bdbpw`), tenant 1 : 15 625 009 positions,
  15 623 468 analyses, 16 584 350 coups, 268 724 parties, 33 319 matchs, 5 011 tournois.
  Source : `bmab-europe.db` copiée dans `~/bmab-banc/recherche-pg/` et montée en 2.61.0.
- `blunderdb migrate` est abandonné ici : environ 40 Mo/min (un `UPDATE analysis SET best_move`
  par lot), plus de dix heures. Chargement par `outils/charge.py` (COPY,
  `session_replication_role=replica`) : 15 min. Le schéma vient d'un `serve` de main d1929b837.

## Reprise (dans l'ordre)

1. `cd ~/bmab-banc && ./pg-up.sh`. Les 76 index non-contraintes des six tables ont été retirés
   avant le chargement : `psql … -v ON_ERROR_STOP=1 -c "set maintenance_work_mem='256MB'" -f
   recherche-pg/indexes.sql`, puis `setval` des séquences et `VACUUM ANALYZE`.
2. `recherche-pg/serve-A` (main) : `--backend postgres --dsn postgres://bdb:…@127.0.0.1:55731/bmab_full
   --addr 127.0.0.1:18080 --rls` ; `python3 params.py http://127.0.0.1:18080 params.json`.
3. `python3 banc.py --params params.json --cases structure+pips,structure+gain,structure+erreur,erreur,exact,joueur,blotv,structure,score,score_adverse,joueur+score,longueur+score --out A.json`
   (mêmes graines que `bmab-filtres.py` de gammonGo ; search.find limit 25 en direct sur le démon).
4. Plans sous RLS : `ALTER ROLE bdb SET auto_explain.sample_rate = 1` (le conteneur charge
   auto_explain, seuil 500 ms), puis `docker logs bmab-banc`.
5. Arrêter `serve` et `docker stop bmab-banc` à la fin (état de départ : arrêté).

## Constats déjà établis

- **n < 102 sur les cas structure+** : `bmab-remesure.py` arrête un cas après son plafond de
  temps (`time.time() - t0 > cap and len(res) >= 6`). Ce n'est pas un défaut du moteur.
- **Erreur sur « exact »** : non reproduite (la base n'était pas prête).
