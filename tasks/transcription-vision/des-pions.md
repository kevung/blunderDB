# Dés et pions : le jet faux que les pions contredisent

Issue #1154, diagnostiqué le 2027-01-01. Vidéo YouTube `G2HA1zsdb_4` (New Orleans 2026, Ma Lang contre
Mosseri, BMAB Round 3 ; fichier local `~/var/dwn/…[G2HA1zsdb_4].webm`, AV1 1920×1080, 24 img/s), début de
partie à 44:28. L'assistant propose `53: 24/21 13/8` ; le coup joué est `54: 24/20 13/8`. Aucune vision n'a
été relancée : la vitesse de la chaîne était mesurée ailleurs au même moment.

## 1. Diagnostic

### D'où vient la trace

La passe des dés et celle des repos de cette vidéo sont dans le cache IndexedDB de l'application installée
(`~/.local/share/blunderdb/databases/indexeddb/v1/wails_wails_0/`, magasins `blunderdb-vision-dice` et
`blunderdb-vision-rests`, calculés avec la 0.69.0). Leurs valeurs, au format de sérialisation de WebKit, ont
été relues par un script jetable et remises en trace de format 1 (`buildTrace`) : 13 732 images lues, 271
événements, 265 repos qui suivent ces événements. L'orientation sort des débuts de partie sans ambiguïté
(écarts 30 contre 442 et plus ; `HomeRight`, joueur 1 clair). Le décodage part de l'événement 197 comme d'un
début de partie, ce que fait l'application quand la partie précédente est close.

### Ce que montrent les images

| Événement | Instant | Dé A | Dé B | Ce que c'est |
|---|---|---|---|---|
| 197 | 44:22,5-44:24,3 (7 images) | 5 (log-p −0,01) | illisible : 6 à −1,19, 4 à −1,89, 3 à −1,99 | ouverture des bleus, **5-4** |
| 198 | 44:27,5-44:49 (87 images) | 5 (−0,0004) | 3 (−0,018 ; le 4 à −10,8) | réponse des clairs, **5-3**, lue juste |

L'image de 44:28 le confirme : le coup des bleus 24/20 13/8 est déjà sur le plateau, et les deux dés posés
montrent 5 et 3 (le dé vert, agrandi à la définition d'origine, montre trois points en diagonale). Le réseau
n'a donc **pas lu 53 à la place de 54** : il a lu juste le 53 de la réponse, et n'a rien pu lire du second dé
de l'ouverture. Ce dé vert est tombé dans le bac de sortie, à droite du plateau, vu de biais (`dieB.png` du
banc) : même à 1080 lignes sa face du dessus ne se lit pas. Sur ses sept images, aucune classe ne dépasse −0,88.

### Pourquoi le décodeur a pris 53

- **Les dés ne départagent pas** : pour l'événement 197, 5-3 et 5-4 valent presque autant (−1,82 contre
  environ −1,9, le dé B étant plat) ; 5-3 n'y est que quatrième (`dice_rank` 3).
- **Les pions départagent à peine.** Résidu (écart au meilleur contenu que l'image pouvait montrer, en nats,
  plus petit = mieux) des deux coups des bleus sur les repos qui suivent :

  | Repos | 53 : 24/21 13/8 | 54 : 24/20 13/8 | avance de 54 |
  |---|---|---|---|
  | 198 (avant la réponse) | 9,46 | 8,36 | 1,1 |
  | 199 (après la réponse) | 9,22 | 7,60 | 1,6 |

  Les deux plateaux ne diffèrent que par deux places (20 et 21). Le modèle de persistance
  (`persistence.over`, `counted.persistent` = 0,035) admet qu'une place soit mal lue pendant tout un séjour
  pour au plus −log 0,035 ≈ 3,4 nats, quel que soit le nombre d'images qui la contredisent : un pion vu sur 20
  et écrit sur 21 coûte donc au plus 6,7 nats, et ici beaucoup moins.
- **Le chemin a tranché, pas le coup seul.** Au coup même, dés, images et a priori réunis préfèrent un autre
  jet (`margin_roll` −2,6) et les images seules un autre encore (`seenAlone`, d'où `Changed`) ; 53 gagne par la
  suite du chemin : avec le 53 de la réponse lu juste à l'événement 198, c'est le chemin qui coûte le moins,
  un pion mal lu compris.
- **Le rattrapage** vient du même modèle : tant que le pion reste sur 20 dans les images et sur 21 dans le
  décodage, le séjour mal lu ne coûte presque rien ; quand il bouge, le décodeur choisit le coup qui le fait
  partir de 21, et les plateaux se rejoignent.

### Pourquoi aucun doute ne s'est vu

En 0.69.0, **aucune proposition ne pouvait être sûre** : la carte de doute embarquée (`doubt.json`) n'avait pas
encore de champ `prior`, donc `fitted.Prior != priorVersion` et `doubtOf` rendait « à vérifier » pour tout
coup vu. C'est ce que dit l'issue : tous les coups étaient « à valider », l'erreur noyée parmi eux. La carte
refaite sous Grebe (fd7d9c5a3, le 2026-12-27) est arrivée après l'étiquette 0.69.0.

Sur `main`, le même décodage rend le coup faux de l'ouverture **à vérifier, avec une chance d'erreur de 0,76**
(une des plus hautes de la partie), et le coup de rattrapage qui suit à vérifier aussi (0,77) ; tous deux
portent `Changed`. La correction de l'issue est donc déjà dans `main`, non publiée.

Banc, trace reconstruite, scripts et images : `~/bkgm/bancs/des-pions-1154/` (`ssv.py` relit IndexedDB,
`zz_g_test.go` décode la partie, à copier dans `pkg/blunderdb/assist`).

## 2. Mesure sur les huit matchs vérifiés

Rejeu assisté (le transcripteur corrige chaque première erreur) des huit matchs de `~/bkgm/bancs/assist-p5`,
décodeur et carte de `main` (2f5996ef0), a priori Grebe. Pour chaque coup d'un jet vu, un essai « les pions
tranchent les dés » : sur les repos qui suivent, le meilleur plateau atteignable avec un **autre** jet contre le
meilleur atteignable avec le jet lu, par les images seules (même score que `seenAlone`, sans dés ni a priori) ;
l'écart, en nats, est positif quand les pions préfèrent un autre jet. Outil : `zz_pawns_test.go` et
`assisted_test.patch` du banc, sortie `pawns.tsv` (1 841 coups, 59 min).

| Coups de jets vus | Sûrs | À vérifier | Incertains |
|---|---|---|---|
| justes (1 676) | 1 340 | 259 | 77 |
| **dés faux** (50) | **2** | 43 | 5 |
| autres erreurs : événement, découpage, pions (115) | 12 | 84 | 19 |

- **Sur 50 jets faux, 48 sont déjà signalés** (96 %). Les 2 sûrs (N291 événement 358, lu 2-6 ; N293
  événement 248, lu 4-6) ont un écart de **0** : les pions ne préfèrent aucun autre jet, le plateau écrit
  est aussi le meilleur qu'un autre jet laisserait. Aucune vérification par les pions ne les attrape.
- **L'écart sépare mal.** Seuls 5 jets faux ont un écart positif, tous déjà à vérifier. Chez les coups justes :

  | Seuil (nats) | justes au-dessus | dont sûrs | jets faux au-dessus | dont sûrs |
  |---|---|---|---|---|
  | 0 | 118 | 51 | 5 | 0 |
  | 2 | 57 | 17 | 5 | 0 |
  | 4 | 22 | 3 | 2 | 0 |
  | 5 | 12 | 1 | 2 | 0 |
  | 6 | 3 | 0 | 2 | 0 |

  Tout seuil qui attrape un jet faux de plus que le doute ne le fait… n'en attrape aucun : ceux qu'il
  attrape sont déjà signalés, et sous 6 nats il retire des sûrs justes.
- **Le rattrapage** ne se voit que si l'erreur reste en place. Dans le rejeu assisté, l'erreur est corrigée
  dès qu'elle est signalée, ce qui est le cas de 48 jets faux sur 50 ; les deux autres laissent un plateau que les
  images ne contredisent pas (écart 0) : un rattrapage n'aurait rien à voir. Non mesuré sur le chemin sans
  correction.
- La carte jugée ici est celle embarquée, ajustée sur les huit matchs : les comptes de sûrs sont un peu
  optimistes, pas l'écart entre jets faux et justes.

## 3. Règle : aucune

La mesure ne justifie ni correction du jet ni doute de plus : la porte (aucun faux, aucun sûr faux en plus,
aucun sûr en moins) ne peut être tenue qu'avec un seuil qui n'attrape rien de neuf. Le cas de l'issue est déjà
rattrapé par `main` : carte de doute sous Grebe, qui rend le coup à vérifier avec 0,76. Rien n'est réentraîné.

Ce qui reste de l'issue relève de la présentation : ordonner ou marquer les « à vérifier » par leur chance
d'erreur (`Play.Wrong`), que `main` calcule déjà, pour concentrer la vérification.

## 4. Pistes secondaires, chiffrées sans être codées

- **Vote sur plusieurs images d'un même jet.** Déjà fait : `Event.LogP` est la moyenne des log-probabilités
  de toutes les images de l'événement (7 pour l'ouverture de G, 87 pour la réponse). Dans le cas de l'issue,
  aucune image ne lit le dé (toutes plates), aucun vote ne le rend lisible. Un vote pondéré (max ou moyenne
  des images sûres) ne changerait rien ici ; sur les 48 jets faux signalés, il faudrait rejouer la passe des
  dés pour le chiffrer : non fait, faute de pouvoir lancer la vision pendant la mesure de vitesse.
- **Lecture à la définition d'origine, recadrage serré.** Les images sont lues à 480 lignes (854×480 ici,
  rayon 14 px) ; l'original est en 1080 lignes (rayon ≈ 31 px). Pour l'ouverture de G, l'image d'origine ne
  suffit pas non plus : le dé est dans le bac, vu de biais. Coût estimé : une seconde prise de vue par image
  d'événement (≈ 270 événements × 5 à 90 images, soit 2 000 à 5 000 images 1080p à décoder en AV1 logiciel,
  ×4,5 pixels), et des lecteurs entraînés au rayon actuel qu'il faudrait revalider sur un rayon ramené par
  `dice.scale`. À n'envisager que si un banc montre des jets faux dus à la définition, ce que les 50 ne
  disent pas.
- **Un dé hors du plateau** (bac, rebord) est un dé cassé en tournoi : relancé ou non selon l'arbitre. Le
  signaler (« dé illisible », comme ici) vaut mieux que le deviner ; c'est ce que fait déjà le doute.
