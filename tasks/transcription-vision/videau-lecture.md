# Lire la place du videau sur les images au repos (#1162)

Mesure du 2027-01-01, sans fonction : peut-on lire où est le videau (au centre, du côté de chaque joueur) sur les
images au repos, à 95 % de justesse, contre la vérité des huit matchs vérifiés (R1-R4, N291, N293, N297, N299) ?

**Verdict : non.** La méthode simple lit la place à 48 % (le hasard d'« au centre toujours » donne 49 %), le petit
classifieur appris en laissant un match de côté à 46 %. Les deux sont loin de la porte de 95 %. Le chantier
« videau lu dans l'image » n'est pas à ouvrir sur ces vidéos.

Prototypes jetables hors du dépôt : `~/bkgm/bancs/videau-lecture-2027-01/` (`verite.py`, `detecte.py`,
`evalue.py`, `donnees.py`, `cnn.py`, planches `p*.jpg`, `d*.jpg`).

## Vérité

- **Images au repos** : celles de la passe des repos de l'assistant (`assist-p5/<M>/ev.npz`, `repos_ms` : l'image la
  plus proche de la médiane entre la fin d'un événement de dés et le jet suivant), lues dans
  `~/src/vision-proto/data/<v>/all/<ms>.jpg` (640×480, N297 854×480). 2 438 images.
- **Place vraie** (`verite.py`), d'après la base vérifiée (`v35-match299/unger-banc.db`, matchs 286-289, 291, 293, 297,
  299 ; codes d'action 8 double, 9 prise, 10 passe) : centre au début de chaque partie, au preneur après une prise.
  Exclues : les images entre 1 s avant un double et 4 s après sa réponse (le videau est en main ou posé au milieu du
  plateau), et celles hors partie (entre la fin d'une partie et le premier jet de la suivante). Restent **2 180 images
  jugées** : 1 067 au centre (49 %), 1 113 chez un joueur ; 31 prises.
- **Côté de chaque joueur dans l'image** : le camp +1 est près du bord opposé au « haut canonique » des coins
  (`pions/calib.json`, G0-D1) sauf pour R4 et N291 (orientation `h = 3`, `pions/orientation.json`), vérifié à l'œil
  sur des images où le videau se voit.

## Ce que montrent les images

Planches `p1.jpg` à `p4.jpg`, `d2.jpg` : une image par place et par match.

- **La place n'est pas un lieu fixe.** Au centre, le videau est sur la barre (R1, N293, N299, R4), dans le casier de
  sortie (N291) ou posé près de la barre sur le plateau (R2). Chez un joueur, il est où ce joueur le pose : coin
  du cadre (R3, N293), hors du plateau sur la table (R2, N297, N299), dans la main (R4), hors champ (R4 : le joueur
  de droite est coupé par le cadrage). Seule la coordonnée « en travers » (près d'un joueur ou au milieu) a un sens
  commun aux huit matchs.
- **Le videau est petit et souvent invisible.** 13 à 44 px de côté à 480 lignes, souvent moins de 16 ; noir sur la
  barre noire (R1, N291), blanc sur le cadre blanc (N297), caché par une main ou une pendule. Sur plusieurs images
  jugées de N291 et R4, on ne le voit pas à l'œil (`d2.jpg`).

## Méthode simple : couleur du videau dans les zones hors des tables

`detecte.py` : un clic sur le videau par vidéo (comme les coins ; R1-R4, N291, N293 repris de
`coulisses/p2/cube_calib.json`, N297 et N299 lus à l'œil) donne sa couleur Lab ; la balance des blancs suit la médiane
des tables. Recherche hors de l'intérieur des deux tables (une bande de la taille du videau gardée le long de leurs
bords), dans le cadre élargi déduit des coins ; composantes de la taille et de la forme d'un videau ; la meilleure
donne la coordonnée en travers *v* (0 et 1 aux deux bords), lue au centre si 1/3 ≤ *v* ≤ 2/3, chez le joueur du bord
le plus proche sinon. Lissage : la place tenue ne change que si deux lectures de suite donnent la même nouvelle place.
Bandes et lissage fixés avant la mesure.

| Match | Images jugées | Lues | Juste / lue | Juste, lissé | Prises vues | Faux changements (/h) |
|---|---|---|---|---|---|---|
| R1 | 205 | 157 | 22,9 % | 23,9 % | 0/4 | 24 (28,8) |
| R2 | 302 | 222 | 87,4 % | 74,5 % | 1/3 | 5 (5,1) |
| R3 | 206 | 105 | 49,5 % | 51,9 % | 1/4 | 2 (2,1) |
| R4 | 296 | 223 | 62,8 % | 65,9 % | 1/4 | 6 (4,6) |
| N291 | 335 | 335 | 28,4 % | 26,6 % | 1/5 | 34 (28,1) |
| N293 | 323 | 181 | 49,2 % | 35,3 % | 0/3 | 20 (18,0) |
| N297 | 243 | 241 | 7,1 % | 7,0 % | 0/4 | 4 (4,7) |
| N299 | 270 | 200 | 84,5 % | 92,2 % | 3/4 | 12 (11,3) |
| **Tous** | 2 180 | 1 664 | 47,6 % [45,2-50,0] | **47,9 % [45,8-50,0]** | **7/31 [11-40 %]** | 107 (12,9/h sur 8,3 h) |

Intervalles de Wilson à 95 %. « Prise vue » : la place lissée est celle du preneur sur l'une des trois images jugées
qui suivent la prise, et ne l'était pas avant le double. « Faux changement » : la place lissée change entre deux images
jugées de même place vraie.

Pourquoi : la meilleure composante de la couleur du videau est presque toujours ailleurs (pendule, moquette, cadre,
gobelet ; planche `d1.jpg`). La couleur seule ne sépare pas un videau noir d'un cadre noir ni un videau blanc d'un
cadre blanc ; seuls R2 et N299 (videau sombre sur fond clair, orange sur barre noire) lisent quelque chose.

## Petit classifieur, en laissant un match de côté

La méthode simple échouant, `donnees.py` + `cnn.py` : le plateau élargi redressé par les coins (u de -0,35 à 1,35,
v de -0,3 à 1,3, 320×240, le videau y fait 5 à 7 px), trois classes (centre, près de chaque bord), cinq convolutions à
pas 2 (≈ 52 000 poids), normalisation par image, pondération des classes, retournements (le vertical échange les deux
bords), gigue de couleur et de position. Huit plis : appris sur sept matchs (une image jugée sur trois, les voisines
étant presque identiques), six époques, jugé sur le huitième seul. Rien n'est réglé sur le match jugé. La perte
d'apprentissage reste près de ln 3 (1,10 → 0,96-1,05) : le réseau n'apprend presque rien de commun aux matchs.

| Match laissé de côté | Images | Juste | Juste, lissé | Centre toujours | Prises vues | Faux changements (/h) |
|---|---|---|---|---|---|---|
| R1 | 205 | 36,1 % | 37,6 % | 34,1 % | 0/4 | 12 (14,4) |
| R2 | 302 | 33,1 % | 33,8 % | 58,6 % | 0/3 | 22 (22,5) |
| R3 | 206 | 39,3 % | 39,8 % | 36,4 % | 0/4 | 0 |
| R4 | 296 | 65,5 % | 65,5 % | 34,5 % | 0/4 | 0 |
| N291 | 335 | 34,6 % | 34,0 % | 41,8 % | 1/5 | 28 (23,1) |
| N293 | 323 | 72,4 % | 72,4 % | 82,0 % | 0/3 | 1 (0,9) |
| N297 | 243 | 35,8 % | 38,3 % | 62,1 % | 1/4 | 29 (34,2) |
| N299 | 270 | 39,3 % | 41,1 % | 32,2 % | 0/4 | 31 (29,2) |
| **Tous** | 2 180 | 45,5 % [43,4-47,6] | **46,2 % [44,1-48,3]** | 48,9 % | **2/31 [2-21 %]** | 123 (14,8/h) |

Les deux « bons » matchs lisent une classe constante (R4 : toujours chez le joueur de droite, sa place la plus
fréquente ; N293 : presque toujours au centre). Le classifieur ne fait pas mieux que le hasard informé.

## Bilan contre la porte de 95 %

| | Méthode simple | Classifieur, match laissé de côté | Porte |
|---|---|---|---|
| Justesse de la place (lissée) | 47,9 % [45,8-50,0] | 46,2 % [44,1-48,3] | 95 % |
| Prises vues (changement de place) | 7/31, 23 % [11-40] | 2/31, 6 % [2-21] | 95 % |
| Faux changements | 12,9 par heure | 14,8 par heure | < 1 par heure (synthèse § 09) |

Aucun match n'approche la porte ; le meilleur (N299, méthode simple, 92 % lissé) la manque encore et y voit 3 prises
sur 4 au prix de 11 faux changements par heure.

## Ce qu'il faudrait pour une fonction dans le binaire

Le binaire reste autosuffisant : la lecture serait en JS pur dans la passe des repos (`restPass.js`, image déjà
redressée par les coins), ou en Go sur la vignette ; un réseau de cette taille (≈ 52 000 poids, cinq convolutions)
s'embarque comme les lecteurs de pions (`nets/`), sans Python ni poids externes. Le coût technique est faible ; c'est
la justesse qui manque, et elle ne viendra pas de ces images :

- **Une vérité d'emplacement**, pas seulement de place : boîte du videau annotée sur quelques milliers d'images de
  matchs variés (la synthèse, § 09, demandait déjà 15-20 vidéos annotées avant toute reprise du videau). Avec la place
  seule et huit matchs, un classifieur apprend le décor de chaque match.
- **Une résolution utile** : à 480 lignes le videau fait souvent moins de 16 px ; la passe des repos lirait l'image à
  pleine définition autour des bords et de la barre.
- **Un cadrage qui montre les deux joueurs** : hors champ ou en main (R4), aucun lecteur ne le verra.
- **Un clic de plus à la calibration** (le videau au centre) ne suffit pas : la place chez un joueur n'est pas un lieu
  fixe.

## Ce qu'elle rapporterait au score

Sur les huit matchs : 31 prises jamais vues, 27 parties sur 49 au score faux, 7 redoubles refusés comptés 1 au lieu de
2 (`videau-abandon.md`). Une lecture juste de la place donnerait la valeur du videau par le compte des changements
(2^n), donc le score de ces 27 parties, et l'interdiction d'un double (videau chez l'autre) pour la règle de fin de
partie. Mais à la justesse mesurée, une prise manquée sur quatre au mieux et plusieurs faux changements par heure
écriraient des scores faux ailleurs : la règle de la synthèse (§ 09 : rappel > 90 % et < 1 fausse alerte par heure)
est manquée de loin.

## Recommandation

Ne pas ouvrir la fonction. Garder le videau saisi par l'utilisateur, et pour le score une aide qui ne lit pas l'image :
quand l'assistant propose une fin de partie, demander la valeur du videau (une touche), ou proposer « double, prise »
comme action incertaine quand le moteur voit un double clair suivi d'une partie qui continue. Rouvrir la lecture
seulement avec un corpus annoté d'emplacements du videau, en pleine définition.
