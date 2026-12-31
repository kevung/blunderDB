# Videau et abandon dans l'assistant (#1159)

Mesure du 2026-12-31 sur les huit matchs vérifiés (R1-R4, N291, N293, N297, N299), sans calcul vision : vérité lue
dans les bases des bancs (`~/bkgm/bancs/<match>/unger-banc.db`, tables `game` et `move`), décodage complet a priori
allumé de `~/bkgm/bancs/assist-p5/<M>/full.json` (celui de Python, que le décodeur Go reproduit hors des deux écarts de
`decodedAside`), appariement coups-événements de `oracle.json`. Ce que propose `closeGame` est simulé sur ce décodage :
à chaque nouvelle partie décodée alors que la précédente n'est pas finie, le camp au trait double et l'autre passe,
ou, si ce double est interdit (Crawford, videau à l'autre), l'autre abandonne au niveau 1. Le brouillon ne porte aucun
videau (l'assistant n'en propose jamais) : la passe vaut 1 point.

Scripts (hors dépôt) : `mesure.py`, `tally.py`, `hyp.py` et une sonde Grebe à 0 coup, conservés dans le bloc-notes de
la session.

## Ce que montrent les vidéos

| | R1 | R2 | R3 | R4 | N291 | N293 | N297 | N299 | Tous |
|---|---|---|---|---|---|---|---|---|---|
| Parties | 6 | 8 | 4 | 6 | 7 | 8 | 4 | 6 | 49 |
| Doubles | 7 | 6 | 5 | 8 | 8 | 7 | 6 | 8 | 55 |
| Doubles acceptés | 4 | 3 | 4 | 4 | 5 | 3 | 4 | 4 | 31 |
| Doubles refusés (fin de partie) | 3 | 3 | 1 | 4 | 3 | 4 | 2 | 4 | 24 |
| dont redouble refusé (videau à 2) | 1 | 0 | 0 | 2 | 1 | 0 | 1 | 2 | 7 |
| Abandons | 0 | 2 | 0 | 2 | 2 | 3 | 0 | 2 | 11 |
| Fins aux dés (dernier pion sorti) | 3 | 3 | 3 | 0 | 2 | 1 | 2 | 0 | 14 |

- **Parties dont le videau final dépasse 1** : 27 sur 49. Aucun de ces doubles acceptés n'est vu : le score de ces
  parties est faux dans le brouillon, quel que soit le reste.
- **Abandons** : 11, tous de niveau 1 sauf trois en dernière partie (R2 P8 niveau 2, R4 P6 niveau 3, N299 P6
  niveau 2). Dans les 11, **celui qui abandonne est le camp au trait** (l'autre vient de jouer). Aucun abandon du camp
  qui vient de jouer.
- **Après un jet ou avant** : la vérité n'écrit pas le jet d'un abandon. Indice : un jet net (probabilité ≥ 0,7) sur
  un événement non apparié entre le dernier coup et la partie suivante. Abandons hors dernière partie : 4 sur 7 avec
  un tel jet (R2 P4 5-6, N291 P5 3-5, N291 P6 3-5, N299 P3 2-5, vu quatre fois), 3 sans (R4 P4, N293 P2, N293 P4).
  Mais 10 doubles refusés sur 24 montrent aussi un jet net à cet endroit (jets d'ouverture refaits, dés ramassés) :
  l'indice ne sépare pas l'abandon après un jet de la passe. Les quatre abandons de dernière partie ne sont suivis
  d'aucune partie : rien n'est proposé.

## Ce que propose l'assistant aujourd'hui

41 fins de partie suivies d'une autre (les 8 dernières parties ne déclenchent rien : la vidéo s'arrête, le match reste
ouvert).

| Fin vraie | n | Rien proposé, à raison | Gagnant juste | Gagnant faux | Score juste | Coup décodé entre la fin et la partie suivante | Parties fantômes closes en plus |
|---|---|---|---|---|---|---|---|
| Double refusé | 24 | — | 18 | 4 (+1 rien, +1 sans nouvelle partie) | 13 | 2 | 7 |
| Abandon | 7 | — | 4 | 3 | 0 | 1 | 3 |
| Fin aux dés | 10 | 3 | 2 | 5 | 0 | 2 | 2 |

- **Abandon** : la règle fait perdre le camp qui vient de jouer, or c'est l'autre qui abandonne dans les 11 cas. Les
  4 « gagnants justes » le sont par une double erreur : le décodeur a perdu le dernier coup (R2 P4), en a mis le
  mauvais camp (R4 P4, N291 P5) ou a **inventé un coup pour le jet de l'abandon** (N299 P3 : 2-5 du camp qui
  abandonne joué à l'événement 147, puis double et passe de l'autre ; ensuite une partie fantôme). Ailleurs le jet de
  l'abandon devient l'ouverture de la partie suivante ou d'une partie fantôme (N291 P6 : la partie suivante démarre sur
  ce 3-5 ; N291 P5 : une partie fantôme d'un coup). Le niveau n'est jamais faux ici (tous 1), mais le score l'est
  toujours : videau 2 non vu.
- **Fin aux dés** : 7 fois sur 10 le décodeur perd le dernier coup de sortie et la règle clôt la partie par un double
  et une passe au profit du perdant (5 fois).
- **Double refusé** : bonne orientation dans 18 cas sur 24 ; score faux sur les 7 redoubles (1 au lieu de 2) et sur
  les 4 gagnants faux.
- **Parties fantômes** : 12 nouvelles parties décodées (13 avec celle de N291, événement 10, loin de toute fin) au milieu des jets d'ouverture refaits ou des gestes de fin,
  chacune close à son tour par un double et une passe.

## Le gagnant d'après le moteur

Sonde : Grebe à 0 coup, chances sans videau du camp au trait sur le plateau où `closeGame` intervient. Sur les 36
fins où la règle propose quelque chose :

| Fin vraie | n | Gagnant juste, règle actuelle | Gagnant juste, le camp que Grebe donne gagnant |
|---|---|---|---|
| Double refusé | 22 | 18 | 21 |
| Abandon | 7 | 4 | 7 |
| Fin aux dés | 7 | 2 | 7 |
| **Tous** | 36 | 24 | 35 |

Le seul écart (R4 P3, 38 % au trait, qui double et voit passer) est une erreur du décodage avant la fin. Le niveau lu
dans les chances de gammon (≥ 50 %) est juste sur les 7 abandons (tous 1) et sur la fin aux dés de R2 P1 (gammon,
chance de gammon 1,00).
