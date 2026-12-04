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

## Reste au-dessus de 250 ms

- **structure+gain** p95 14,7 s : `p.id IN (analyse par taux)` lu par `idx_analysis_win1` puis le
  tas d'analysis (196 000 lignes, 14 s) et une sonde de l'index de structure par ligne. La marche
  par id avec sonde scalaire du taux par survivant des masques (forme de `probedErrExpr`) trouverait
  la page en quelques milliers de sondes, mais pour un taux rare et une structure courante elle en
  ferait des millions : choisir entre les deux sur l'estimation du taux seul (une colonne, fiable).
- **structure+erreur** p95 6,7 s, max 44 s : le filtre porte une sous-requête scalaire, la marche
  n'est pas sondée (`probesIDWalk` refuse `SELECT`) et le planificateur trie. Même remède.
- **score / score_adverse** p95 ~0,8 s (classe « f », `aw>1..3` / `aw<6..12`), un peu plus haut
  qu'en A : bruit de cache probable (index plus gros).

## Coût de la migration 079

`idx_move_plays` 738 Mo (remplace `idx_move_position`, 343 Mo), 36 s ; `idx_position_structure_walk`
remplace `idx_position_structure` (+ pip_diff), 20 s. Index seuls : `DatabaseVersion` inchangé
(précédent : 074, 076).
