# Étude : tendances humaines exploitables en tournoi (base BMAB)

Issue #1043. Chantier d'étude, aucun code applicatif. Outils sous `tasks/tendances-humaines/`.

## REPRISE

- Étape courante : 3 — Q1-Q3 (videau) calculées et répliquées, `resultats_videau.txt` ;
  Q4 : `outils/pions.py`. Sentinelle 999 trouvée dans 5 coups de pions (≈ 999 000 mp) : les
  agrégats `pr_seat.csv`/`chk_class.csv` sont refaits avec `decision_error_mp < 100000` et
  toute la chaîne relancée (les sorties antérieures sont fausses pour quelques joueurs).
  Puis rédaction du verdict.
- Chaîne : `outils/_extract` (Go) → `outils/prepare.py` → `out/decisions.npz` →
  `outils/analyse.py` (8 s). Sorties dans `~/src/bench-scale/tendances/out/`.
- Fin d'étude : supprimer `~/src/bench-scale/tendances/` (copie 14 Go + sorties).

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
- Sentinelle 999 présente : 5 coups de pions à ≈ 999 000 mp (matchs 1233, 5404, 5657, 18756,
  26930). Exclus par `decision_error_mp < 100000`. Les erreurs de videau culminent à 4 715 mp
  (réelles : équité normalisée au videau avant le double, gammons compris).

## Méthode

(à remplir)

## Chiffres

(à remplir)

## Verdict

(à remplir)
