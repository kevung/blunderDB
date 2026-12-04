# Recherche PostgreSQL sur le banc BMAB — mesures 2026-12

## Banc

192.168.1.18, conteneur `bmab-banc` (PostgreSQL 15, réglages de production : 704 Mo, shared_buffers
160 Mo), base **`bmab_full`**, rôle `bdb` sous RLS, tenant 1 : 15 625 009 positions, 15 623 468
analyses, 16 584 350 coups. Chargement par `outils/charge.py` (COPY), 76 index reconstruits par
`indexes.sql`, séquences remises au max, `VACUUM ANALYZE`. Le conteneur et `serve` sont arrêtés ;
la base porte la migration des index couvrants, renumérotée **079** après la fusion de main (sa
078 est `078_blunder_count_match_triggers`) : la ligne `078_search_covering_indexes` de
`schema_migrations` a été renommée `079_…` à la main, puis `serve` (arbre fusionné, binaire
`serve-D`) a appliqué la 078 de main et porté la base en 2.62.0.

Banc : `outils/banc.py`, 102 requêtes par cas (mêmes graines que `bmab-filtres.py`), search.find
limit 25 en direct, `--cap 1e9 --timeout 600` : aucun cas coupé, n = 102 partout.

- A : main d1929b837 (aw/AW inclus, 14b2a613d), limiteur de débit par défaut.
- C : `perf/recherche-pg`, migration 079 (ex-078) appliquée, `--rate-limit-rps 0`.

## Avant / après (ms)

| cas | A p50 | A p95 | A max | C p50 | C p95 | C max |
|---|---:|---:|---:|---:|---:|---:|
| structure+pips | 20 | 18 126 | 34 413 | 8 | **155** | 1 890 |
| structure+gain | 754 | 20 358 | 39 847 | 678 | 14 706 | 28 599 |
| structure+erreur | 1 677 | 38 543 | 90 791 | 161 | 6 667 | 44 522 |
| erreur | 2 964 | 33 749 | 47 379 | 60 | 1 379 | 2 948 |
| exact | 15 | 83 | 33 685 | 13 | 88 | 6 262 |
| joueur | 93 | 210 | 515 | 98 | 225 | 494 |
| blotv | 5 | 22 | 37 | 4 | 21 | 27 |
| structure | 3 | 6 | 12 | 4 | 8 | 62 |
| score (aw) | 4 | 599 | 937 | 5 | 806 | 1 134 |
| score_adverse (AW) | 4 | 619 | 945 | 4 | 824 | 1 667 |
| joueur+score | 84 | 420 | 648 | 91 | 435 | 689 |
| longueur+score | 52 | 295 | 1 233 | 61 | 324 | 1 568 |

Les chiffres antérieurs (p95 7,2 s / 7,7 s / 4,8 s) étaient tronqués par le délai de 20 s par
requête : sans plafond, main est bien plus lent.

## Constats

- **« Erreur sur exact »** : non reproduite (0 sur 102). En A, `structure` a 43 réponses **429
  rate_limited** : le limiteur par tenant de `serve` coupe les cas rapides enchaînés, cause
  probable de l'erreur vue autrefois. Le banc se lance désormais avec `--rate-limit-rps 0`.
- **erreur** (et une part de structure+erreur) : la relecture Go des positions jouées de plusieurs
  façons lisait leurs coups par `idx_move_position` puis le tas — ~130 coups épars par position
  d'ouverture, 49 000 pages, 9 s pour 400 positions. Index couvrant `idx_move_plays` : 67 ms.
  La sonde de liste du seuil d'erreur (1,1 à 1,5 s, deux lectures de tas par ligne) est épargnée
  quand le planificateur estime le seuil large (`manyErrorRows`).
- **structure+pips** : le planificateur prend chaque masque pour 1/200 et lit la bande de pips par
  `idx_position_pip_diff`, chaque ligne au tas (459 000 lignes, 15 s). `pip_diff + 0` hors index
  et `idx_position_structure_walk` (structure + pip_diff) : marche par id sur l'index seul, au pire
  un passage de l'index (~2 s à froid), 68 ms dans le cas cité.

## Structure+gain et structure+erreur (E, 17b0c32cb)

E : arbre fusionné, binaire `serve-H`, n = 102, `--rate-limit-rps 0`, même base. **Identité** :
les empreintes des ids renvoyés (`h` de `banc.py`) sont identiques à C sur les 1 224 requêtes
des 12 cas (0 écart, 0 erreur).

| cas | C p50 | C p95 | C max | E p50 | E p95 | E max |
|---|---:|---:|---:|---:|---:|---:|
| structure+pips | 8 | 155 | 1 890 | 8 | 156 | 2 122 |
| structure+gain | 678 | 14 706 | 28 599 | 9 | **2 283** | 8 473 |
| structure+erreur | 161 | 6 667 | 44 522 | 98 | **2 380** | 10 326 |
| erreur | 60 | 1 379 | 2 948 | 37 | **379** | 928 |
| exact | 13 | 88 | 6 262 | 14 | 84 | 20 674 |
| joueur | 98 | 225 | 494 | 96 | 222 | 529 |
| blotv | 4 | 21 | 27 | 4 | 22 | 36 |
| structure | 4 | 8 | 62 | 4 | 7 | 57 |
| score (aw) | 5 | 806 | 1 134 | 5 | 809 | 1 056 |
| score_adverse (AW) | 4 | 824 | 1 667 | 4 | 752 | 1 528 |
| joueur+score | 91 | 435 | 689 | 87 | 435 | 702 |
| longueur+score | 61 | 324 | 1 568 | 52 | 314 | 1 630 |

- **structure+gain** : un taux courant était `p.id IN (analyse par taux)`, lu par
  `idx_analysis_win1` et le tas (w77-81 : 294 000 lignes, 27 s, EXPLAIN `g1.sql`). Il devient une
  sonde scalaire `(SELECT 1 FROM analysis WHERE position_id = p.id AND …) = 1` : la marche lit les
  masques sur `idx_position_structure_walk` seul et sonde les survivants (15 ms, `g2.sql`).
  Choix sur les estimations d'une colonne (`probesRateWalk`) : sonde quand R > narrowLimit et
  R² > 100·T (T analyses du tenant), sinon la liste ou le sous-ensemble comme avant ; un lecteur
  qui compte garde la jointure. La lecture triée par l'index du taux n'est jamais la bonne au-delà
  de la liste : ~70 µs de tas par ligne, R ≥ 5 000.
- **structure+erreur** (seuil ≥ 100, `blunderWindow`) : le planificateur prenait les masques pour
  1/40 000, lisait `position` en entier et sondait l'index des blunders 7,8 M fois (23 s,
  `e1.sql`). La branche « single » rencontre d'abord ses candidats sur deux index seuls (sous-requête
  `structureWalk` + `EXISTS` sur `idx_analysis_blunder`), puis lit les lignes : 18 ms (`e2.sql`).
  Seuil rare (estimation ≤ 50 000, `walkedBlunders`) : le seuil est écrit tel quel, le planificateur
  rassemble les analyses par les index d'erreur, trie et sonde (E>448 : 1,2 s à froid au lieu de
  12,8 s).
- **erreur** : les analyses des positions jouées de plusieurs façons, recalculées en Go, étaient
  lues une à une (6 577 lectures, 6,5 s sur une structure d'ouverture) ; un lot (`loadAnalyses`).

## Reste au-dessus de 250 ms

- **structure+gain** p95 2,3 s : taux « r » (w>96 à w>99, 500 000+ analyses) corrélés
  négativement à la structure : 175 000 sondes pour 25 lignes (`g3.sql`, 3,2 s). La sonde lit le
  tas d'analysis ; un index couvrant `(tenant_id, position_id) INCLUDE (taux)` la rendrait
  index-only, gain attendu modeste (le cache de 704 Mo ne le tient pas).
- **structure+erreur** p95 2,4 s, max 10 s (n° 48, E>448 sur 6-8-13-24) : 12 332 des 14 265
  positions jouées de plusieurs façons ont cette structure ; Go les rejette presque toutes, et la
  boucle par morceaux relance 8 fois la fenêtre (~1,2 s chacune, sondes de l'index de structure
  hors cache).
- **exact** n° 1 et 61 (2 réponses) : 6 à 19 s selon le cache, même SQL qu'en C — sept passages
  complets de l'index de structure (2 591 candidats, tous rejetés en Go sauf 2).
- **aw/AW** ~0,8 s : **pas le code**. Trois passes successives sur l'arbre courant : 770 / 854 /
  767 ms (aw), 754 / 755 / 763 (AW) ; trois passes avec `serve-A` (main d1929b837) sur la même
  base : 797 / 762 / 774, 753 / 744 / 749. La hausse 599 → 806 vient de l'état de la base : la
  lecture triée `score_1 = 16` (72 592 lignes, `idx_position_score_cube` mené par `match_length`,
  21 000 pages de tas) tient en 47 ms à chaud, 660 ms via `serve` ; les index plus gros de la 079
  (`idx_move_plays` 738 Mo, `idx_position_structure_walk` 876 Mo) évincent ces pages d'un cache de
  704 Mo. Piste : un index `(tenant_id, score_1, id)` donnerait la page sans tri ni tas.

Outils : `outils/rejoue.py` rejoue des requêtes du banc (empreinte des ids comprise) ; `qb.sh`
sur le banc ouvre psql en `bdb` sous RLS (tenant 1).

## Coût de la migration 079

`idx_move_plays` 738 Mo (remplace `idx_move_position`, 343 Mo), 36 s ; `idx_position_structure_walk`
remplace `idx_position_structure` (+ pip_diff), 20 s. Index seuls : `DatabaseVersion` inchangé
(précédent : 074, 076).
