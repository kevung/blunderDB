# Étude : tendances humaines exploitables en tournoi (base BMAB)

Issue #1043. Chantier d'étude, aucun code applicatif. Outils sous `tasks/tendances-humaines/`.

## REPRISE

- Étape courante : 1 — extraction. Copie faite ; `outils/_extract` (le `_` le tient hors de `./...`) écrit
  `~/src/bench-scale/tendances/out/cube.csv` (une ligne par décision de videau humaine,
  équités ND/DT/DP décodées) ; `out/pr_seat.csv` (erreurs par match × siège, sémantique
  countedExpr) ; `out/games.csv`, `out/matches.csv`.
- Base : copie `~/src/bench-scale/tendances/bmab-copy.db` (l'original n'est jamais ouvert en écriture).
  À supprimer en fin d'étude.
- Prochaine étape : `analyse.py` (PR réel hors match, cases, BH, gain d'exploitation).

## Faits du schéma (constatés sur la copie)

- 33 319 matchs, 268 724 parties, 16,6 M coups ; `match_stats` est vide : le PR est recalculé.
- Codes de `move.cube_action` présents : 3 No Double (5,85 M, dont 1,05 M « close »),
  8 Double (148 943, suivi d'une prise), 14 Double/Pass (134 856), 9 Take (148 844),
  10 Pass (134 848). La réponse partage `move_number` avec le double, au même `game_id`.
- Prises et passes sont présentes et notées (`decision_error_mp`) : le défaut « take/pass non
  exportés » de gbf n'existe pas ici.
- `analysis.best_cube_action` ne prend que 3/4/5 : « trop bon » est replié dans « No Double ».
  Fausse catégorie évitée : la catégorie vraie est recalculée depuis ND/DT/DP du blob.
- Positions normalisées côté joueur au trait : `score_1` = away du joueur au trait ;
  `0` = post-Crawford (sentinelle). Crawford re-dérivé des scores initiaux des parties.
- `position.match_length` est NULL : la longueur vient de `match`.

## Méthode

(à remplir)

## Chiffres

(à remplir)

## Verdict

(à remplir)
