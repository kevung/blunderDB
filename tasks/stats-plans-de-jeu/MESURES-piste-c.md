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

## Référence en fond et lecture parallèle (2026-12-04)

Copie en écriture de la base (`stats-c-copy.db`, 15 Go), même joueur. La base dépasse la
mémoire du poste (14 Go, environ 5 Go de cache disque libre) : chaque calcul de la référence
lit **8 Go sur le disque** (mesuré par `/proc/<pid>/io`), quel que soit le nombre de lecteurs.
Charge (`uptime`) relevée avant chaque mesure ; d'autres sessions tournaient sur le poste.

Tailles (dbstat) : `analysis` 6,1 Go, `position` 2,7 Go, `move` 0,9 Go. Les plages
d'identifiants de position sont équilibrées : la plus chargée (positions d'ouverture) porte
2,5 fois la moyenne des coups, 4 % du total.

### Référence seule, même code, nombre de lecteurs imposé

| Lecteurs × placeurs par lecteur | Charge avant | Temps | CPU utilisateur |
|---|---:|---:|---:|
| 1 × 8 | 12,0 | 1 min 54 s | 2 min 42 s |
| 8 × 8 | 3,8 | 1 min 05 s | 5 min 13 s |
| 4 × 8 | 5,4 | **1 min 00 s** | 4 min 13 s |
| 8 × 2 | 6,4 | 1 min 03 s | 4 min 46 s |
| 12 × 2 | 5,9 | 1 min 04 s | 4 min 46 s |
| 6 × 3 | 5,6 | 1 min 04 s | 4 min 51 s |
| 8 × 8 (deux passes) | 5,2 puis 6,3 | 1 min 06 s, 1 min 06 s | — |

Au-delà de quatre lecteurs le temps ne baisse plus : le disque borne. Réglage retenu :
`min(4, cœurs/2, connexions du pool − 2)` lecteurs, 256 plages. Base de la référence
identique à un et à huit lecteurs : 9 842 274 décisions, PR 6,8656022988183425.
Mémoire résidente maximale : 1,65 Go avec huit lecteurs.

Avant (un seul lecteur, découpage `m.id % 1`) : 2 min 05 s. Après : 1 min 00 s à charge
modérée. L'objectif « moins d'une minute » est atteint de justesse, pas au-delà, tant que la
base ne tient pas en mémoire.

### Parcours du panneau, réglage retenu (charge 4,6 → 5,8)

| Étape | Temps |
|---|---:|
| Catégories du joueur, référence absente (rend aussitôt, progression 0) | 4,2 s |
| Clic sur un compte pendant le calcul | 30 ms |
| Plan d'étude pendant le calcul | 2,8 s |
| Erreurs récurrentes pendant le calcul | 5,3 s |
| Référence prête, depuis le premier appel | 1 min 04 s |
| Catégories ensuite (référence en cache) | 30 ms |

Le reste de l'outil répond pendant le calcul, plus lentement : il partage le disque. Sous
forte charge (11 à 22, première mesure à huit lecteurs), le plan d'étude a pris 9,9 s et
les erreurs récurrentes 29 s pendant le calcul.

### 64 ou 256 plages

Mesures faites sous une charge de 14 à 23 (une autre session occupait cinq cœurs) :
64 plages 1 min 33 s et 2 min 01 s, 256 plages 1 min 47 s. L'écart reste dans le bruit ;
256 plages font avancer la barre de progression régulièrement (à 64, elle restait à 0
pendant les douze premières secondes).
