# Piste C : mesures de performance

Base : `~/src/bench-scale/bmab-europe.db` (14 Go, 9 842 274 décisions comptées), ouverte en
lecture seule. Joueur : celui qui a le plus de matchs (102 522 décisions comptées, 713 matchs).
Machine non mise au repos pour ces mesures ; `GOTMPDIR` n'était pas exporté pendant l'exécution.

## Avant optimisation (commit 0f9af7ff8)

| Mesure | Temps |
|---|---:|
| Lignes du joueur, à froid (`CategoryPositionIDs`, donc aussi un clic sur un compte) | 1 min 58 s, puis 34 s |
| Lignes du joueur, à chaud | 31 s, puis 27,7 s |
| Référence de la base (toutes les décisions, premier calcul) | ≈ 7 min 15 s |
| Pour comparaison : plan d'étude existant (`StudyPlan`), même joueur | 65 s |

## Profil CPU (à chaud, 27,7 s)

- 11,1 s de CPU échantillonné sur 27,7 s : le reste est de l'attente d'E/S.
- 98 % du CPU dans `sqlite3_step` (`BtreeNext`, `moveToLeftmost`, `getPageMMap`).
  Le décodage des plateaux, la classification et `ExplainChecker` sont négligeables.

## Décomposition SQL (sqlite3 en C, à chaud, même jointure et même filtre joueur)

| Colonnes lues | Temps |
|---|---:|
| `COUNT(*)` (index seuls) | 1,9 s |
| `mv.decision_error_mp` | 1,4 s |
| `p.state` | 1,4 s |
| `a.is_forced` | **36,7 s** |
| `a.data` des seules erreurs ≥ 50 mp | 15,0 s |

Cause : dans la table `analysis`, la colonne `data` (le blob) est la 3e. `is_forced`,
`is_close_cube` et `best_cube_action` viennent après elle. Lire l'une d'elles parcourt la
chaîne de pages de débordement du blob, une fois par décision. Or `countedExpr` lit
`a.is_forced` pour chaque décision, et la requête lit aussi `a.best_cube_action`.
Positions et coups coûtent environ 1,5 s.

L'index `idx_analysis_is_forced` est partiel (`WHERE is_forced = 1`) : il ne couvre pas
`position_id`, et SQLite ne peut pas s'en servir pour la jointure.

## Pistes pour la reprise

1. Ne plus lire `a.is_forced` ligne à ligne. Remplacer, dans la requête des catégories, par
   `p.id NOT IN (SELECT position_id FROM analysis WHERE is_forced = 1)`. `position_id` précède
   le blob et l'index partiel borne la lecture aux analyses forcées. Il faut prouver
   l'équivalence avec `countedExpr` par le contrat, PostgreSQL compris.
   Sinon : un index couvrant `analysis(position_id, is_forced, is_close_cube, best_cube_action)`,
   mais c'est une évolution de schéma, avec la procédure complète.
2. Ne lire `a.best_cube_action` que pour les erreurs de videau, dans une seconde requête par id.
3. Lire `a.data` des erreurs de pions dans une seconde requête par lots d'ids. Ce coût de 15 s
   reste à confirmer une fois le point 1 fait.
4. Les clics sur un compte : garder en mémoire les lignes du dernier calcul, avec la clé
   filtre + plan + jeton de la référence.
5. Si le point 1 tient, la même correction de `countedExpr` profiterait au plan d'étude et aux
   erreurs récurrentes.
6. Invalidation de la référence : remplacer le jeton (nombre de gaffes et identifiants max) par
   un vrai marqueur de changement, par exemple un compteur de révision des analyses tenu par
   trigger, ou le journal.
