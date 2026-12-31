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

## Correctif de la règle

`closeGame` (`transcription/assist.go`) demande à Grebe, à 0 coup, sans videau ni score, les chances du camp au
trait sur le dernier plateau (`gameEndings`) :

- moins de 40 % de gain : **le camp au trait abandonne**, jamais de double ; c'est le seul cas où un joueur à qui
  revient le jet perd la partie, qu'il ait lancé ou non ;
- sinon : double du camp au trait et passe, ou, si les règles l'interdisent (Crawford, videau à l'autre), abandon de
  l'autre, comme avant ;
- niveau : gammon ou backgammon du gagnant à 50 % ou plus, simple sinon ; toujours incertain (`gameEnd`) ;
- sans réponse du moteur (plateau illisible), la règle d'avant.

Le seuil de 40 % (et non 50 %) garde la règle d'avant près de l'égalité : on n'abandonne pas une partie à 45 %, et
les parties fantômes, décodées sur l'ouverture refaite, sont toutes entre 46 et 55 %. Il a été **choisi après avoir
vu la mesure** : sur les 36 fins, 0,40 donne 35 justes (R4 P3, à 38 %, devient faux ; R1 P5 et N291 P4, à 36 %,
deviennent justes), comme 0,50. Un seuil entre 0,36 et 0,38 en donnerait 36 : c'est du sur-mesure, écarté.

Tests : `TestCloseGame_EndsAsTheBoardSays` (en avance, à égalité, en retard simple, gammon, backgammon ; videau à
l'autre en avance et en retard ; Crawford en avance et en retard ; abandon gammon qui finit le match à 5-5 en 7),
`TestGameEndings_WithoutChances`, `TestGameChances_ReadTheBoardForEitherSide` (Grebe réel, les deux camps).

**Porte de fidélité.** Le décodeur ne lit rien du brouillon une fois lancé (l'ancre ne porte que plateau et camp,
l'a priori suppose 9-9 et un videau centré) : les coups de pions, leur doute et donc faux, sûrs et sûrs faux des
huit matchs sont inchangés par construction. Les seules propositions qui changent sont les fins de partie, toutes
incertaines. Sur les huit, le gagnant proposé passe de 24 à 35 justes sur 36.

## Ce qui reste hors de portée de la règle

- **Le jet de l'abandon** : le décodeur le joue (N299 P3, coup inventé, puis une partie fantôme) ou en fait
  l'ouverture de la partie suivante (N291 P6). La règle ne sait pas qu'un jet a précédé : c'est au décodeur de
  le signaler (un jet vu sur l'ancien plateau, sans coup). La mesure ne permet pas de le distinguer des jets
  d'ouverture refaits (10 passes sur 24 en montrent un aussi).
- **Le score** : 27 parties sur 49 ont un videau à 2 ou plus, jamais vu ; le score de toutes ces parties reste faux,
  et la passe d'un redouble vaut 1 au lieu de 2 (7 cas).
- **La dernière partie** : la vidéo s'arrête, le match reste ouvert (8 matchs sur 8 ; 4 finissent par un abandon,
  dont trois de gammon ou backgammon).
- **Les parties fantômes** (13) : closes comme avant, chacune par un double et une passe.

## Questions pour l'utilisateur

1. Après un jet, qui abandonne ? Les 11 abandons mesurés sont tous du camp au trait (celui qui lance). La règle ne
   propose jamais l'abandon de l'autre (qui verrait un jet décisif de l'adversaire) quand le lanceur est devant :
   elle propose alors double et passe, impossible après un jet. Faut-il proposer, devant, l'abandon de l'autre en
   premier ?
2. Le seuil de 40 % convient-il, ou préférez-vous 50 % (même résultat sur les huit matchs) ?
3. Fermer le match en fin de vidéo (dernière partie non finie) par la même règle ?

## Avis sur la lecture de la place du videau (c)

C'est le plus gros gisement restant : 31 doubles acceptés, 27 parties sur 49 au score faux, contre 7 abandons dont
le gagnant est désormais juste. Lire le videau au repos (centre, côté d'un joueur, valeur) donnerait la valeur et le
propriétaire, donc le score de chaque partie et la bonne fin (redouble refusé, abandon quand le double est
interdit), et l'a priori pourrait cesser de supposer un videau centré. À mesurer d'abord sur les images de repos des
huit matchs : si la place se lit à plus de 95 %, le chantier vaut d'être ouvert ; la valeur (2, 4, 8 sur la face)
est plus difficile et moins utile, la suite des doubles la donne.
