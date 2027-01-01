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

Décisions de l'utilisateur (2027-01-01) : seuil à 50 % ; la dernière partie se clôt en fin de vidéo. La règle « après
un jet vu, l'autre abandonne », essayée d'abord, est retirée sur mesure (voir plus bas) : elle ne détecte aucun des 7
abandons et se déclenche à tort sur 3 doubles refusés sur 22.

`closeGame` (`transcription/assist.go`) demande à Grebe, à 0 coup, sans videau ni score, les chances du camp au
trait sur le dernier plateau (`gameEndings`) :

- moins de 50 % de gain : **le camp au trait abandonne** ;
- devant : double et passe, ou abandon de l'autre si les règles interdisent le double (Crawford,
  videau à l'autre) ;
- niveau : gammon ou backgammon du gagnant à 50 % ou plus, simple sinon ; toujours incertain (`gameEnd`) ;
- sans réponse du moteur, la règle d'avant ;
- **fin de vidéo** (`closeVideo`) : la même règle, quand la vidéo s'arrête sur une partie en cours dont le dernier
  jet est une proposition. Si l'utilisateur a tapé ce jet, il transcrit au fil de la vidéo et la fin lui revient :
  rien n'est proposé (sinon chaque décodage jusqu'au bout de la vidéo clorait la partie qu'il est en train d'écrire).

Les fins passent par `add`/`send` comme tout lot : leur `To` ne couvre que ce qu'elles remplacent.

Tests : `TestCloseGame_EndsAsTheBoardSays` (en avance, à égalité, juste derrière, en retard simple, gammon,
backgammon ; videau à l'autre ; Crawford ; abandon gammon qui finit le match à 5-5 en
7), `TestGameEndings_WithoutChances`, `TestGameChances_ReadTheBoardForEitherSide` (Grebe réel),
`TestAssist_ClosesTheGameTheVideoStopsIn`.

### Justesse des fins sur les huit matchs (avec le jet vu, retiré depuis)

Rejeu du décodage enregistré (`full.json`, `rolls.npz`), sans calcul vision ; Grebe sondé sur les plateaux où la
règle intervient.

| | n | Gagnant juste, avant | Gagnant juste, après | Gagnant et forme justes, avant | Gagnant et forme justes, après |
|---|---|---|---|---|---|
| Fins suivies d'une partie, double refusé | 22 | 18 | 21 | 18 | 14 |
| Fins suivies d'une partie, abandon | 7 | 4 | 7 | 0 | 3 |
| Fins suivies d'une partie, fin aux dés | 7 | 2 | 7 | — | — |
| **Sous-total** | **36** | **24** | **35** | | |
| Dernières parties (rien avant) | 7 | 0 | 6 | | |

- Le seul gagnant faux reste R4 P3 (38 % au trait, qui double et voit passer) : erreur de décodage avant la fin.
- **La forme recule sur les doubles refusés** (18 → 14) : 4 fois le décodeur a perdu le dernier coup, le camp au
  trait est le perdant et la règle propose son abandon (gagnant juste, forme fausse) ; 3 fois un jet vu fait
  proposer l'abandon de l'autre au lieu du double et de la passe (même gagnant, même score à videau 1).
- **Le signal « jet vu » n'aide aucun abandon mesuré** : il ne se déclenche sur aucun des 7, et sur 3 doubles
  refusés sur 22 (sans seuil de 70 %, sur 19). Les 4 abandons proposés en double et passe le sont parce que le
  décodeur a mis le dernier coup au mauvais camp, ou en a inventé un pour le jet de l'abandon (N299 P3).
- Les parties fantômes (13, de 46 à 55 % au trait) : les 4 sous 50 % se closent désormais par un abandon du camp au
  trait au lieu d'un double et d'une passe ; elles restent fausses de toute façon.
- Fin de vidéo : 7 dernières parties à clore (N291 finit aux dés dans le décodage). Gagnant juste 6 fois ; niveau
  juste sur les trois abandons de gammon (R1 P6 fin de gammon, R2 P8, N299 P6) ; faux sur R4 P6 (46 % au trait,
  abandon de backgammon de l'autre en vérité).

**Porte de fidélité.** Le décodeur n'a pas changé et ne lit rien du
brouillon une fois lancé : coups, doute, faux, sûrs et sûrs faux des huit matchs sont identiques par construction.
Le rejeu `TraitsOfEveryPlay` (une heure de calcul) n'a pas été relancé pour laisser la machine au calme.

### Après retrait du « jet vu »

Même rejeu, même sonde Grebe (`hyp3.py` : `hyp2.py` sans la branche du jet vu). Doubles refusés suivis d'une partie :

| | n | Gagnant juste | Gagnant et forme justes |
|---|---|---|---|
| Règle d'avant (double et passe toujours) | 22 | 18 | 18 |
| Seuil 50 % + jet vu | 22 | 21 | 14 |
| **Seuil 50 % seul (retenu)** | 22 | 21 | **17** |

Abandons : gagnant 7/7, forme juste 3/7 (inchangé, le jet vu ne se déclenchait sur aucun). Fins aux dés : gagnant 7/7.
Vainqueur sur les 36 fins : **24 → 35** (le jet vu ne changeait pas le vainqueur, seulement la forme).

La forme ne revient pas à 18 : la 18e est R4 P3, où le camp au trait, à 38 % après un coup perdu par le décodeur,
double et voit passer ; la règle d'avant l'avait juste par hasard, le seuil à 50 % la donne perdante. Les 4 autres
doubles refusés à forme fausse sont des abandons proposés du camp au trait, derrière à 9-36 % : gagnant juste, même
score à videau 1, forme fausse (le décodeur a perdu le dernier coup).

### Trop bon pour doubler : essayé, retiré

Dans ces vidéos, le joueur très devant a doublé et l'autre a passé. La règle « devant avec au moins 50 % de gammon,
le camp au trait est trop bon pour doubler : l'autre abandonne à ce niveau » a été essayée puis retirée : sur les 36
fins sondées, elle ne touche qu'un cas, N293 P5 (78 % de gain, 58 % de gammon au trait), un double refusé en vérité,
qu'elle rend faux (abandon gammon, 2 points au lieu de 1). Doubles refusés bien formés **17 → 16** sur 22, vainqueur
inchangé (35/36), aucun gain. L'ordre des fins proposées reste double et passe, puis abandon de l'autre.

## Ce qui reste hors de portée de la règle

- **Fin de vidéo inventée** : `closeVideo` clôt la partie en cours quand la vidéo s'arrête. Sur une vidéo tronquée
  (enregistrement coupé, fichier partiel), la partie n'est pas finie et la fin proposée est fausse ; en mode direct,
  chaque frontière du flux reçu serait prise pour une fin de vidéo. Ce mode devra ne clore qu'à la fin réelle du
  flux (ou sur demande), la proposition restant incertaine dans tous les cas.

- **Le jet de l'abandon** : le décodeur le joue encore (N299 P3, coup inventé) ou en fait l'ouverture de la
  partie suivante (N291 P6). La règle ne voit le jet que si aucun coup n'a été inventé pour lui.
- **Le score** : 27 parties sur 49 ont un videau à 2 ou plus, jamais vu ; le score de toutes ces parties reste faux,
  et la passe d'un redouble vaut 1 au lieu de 2 (7 cas).
- **Les parties fantômes** (13) : closes comme des fins vraies.

## Avis sur la lecture de la place du videau (c)

C'est le plus gros gisement restant : 31 doubles acceptés, 27 parties sur 49 au score faux, contre 7 abandons dont
le gagnant est désormais juste. Lire le videau au repos (centre, côté d'un joueur, valeur) donnerait la valeur et le
propriétaire, donc le score de chaque partie et la bonne fin (redouble refusé, abandon quand le double est
interdit), et l'a priori pourrait cesser de supposer un videau centré. À mesurer d'abord sur les images de repos des
huit matchs : si la place se lit à plus de 95 %, le chantier vaut d'être ouvert ; la valeur (2, 4, 8 sur la face)
est plus difficile et moins utile, la suite des doubles la donne.
