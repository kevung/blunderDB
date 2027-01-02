.. _annexe_transcription:

Annexe: Algorithme de l'assistant de transcription
==================================================

Cette annexe décrit, étape par étape, ce que fait l':ref:`assistant de transcription
<transcription_assistant>` entre la vidéo d'un match et les propositions qu'il écrit dans le
brouillon : les hypothèses, les calculs et chaque seuil, avec les valeurs que le code emploie.
Les seuils ont été réglés sur les matchs de mise au point de l'assistant et valent pour la
version 0 de ses cinq réseaux.

Le travail se partage en deux. Ce qui lit des pixels tourne dans la webview, dans des
*workers* JavaScript dont l'inférence est écrite à la main : capture des images, calibration,
redressement, réseaux, recalage. Il produit une **trace d'observations**, faite de nombres. Ce
qui ne lit que des nombres tourne en Go : événements, orientation, décodeur, carte de doute,
propositions. Rien ne quitte le poste et rien n'est écrit en base : les lectures sont gardées
dans IndexedDB, par brouillon et par vidéo.

Hypothèses
----------

- Une seule vidéo **locale**, filmée par une caméra **fixe** ; la caméra peut bouger un peu,
  son mouvement est rattrapé par un recalage (voir plus bas). Au-delà d'un facteur deux sur la
  surface du plateau, ou si le plateau passe derrière l'horizon, l'image n'est pas lue.
- Les deux tables, la barre et les huit coins extérieurs sont visibles sur une même image ; un
  coin peut sortir du cadre d'au plus 5 % de sa dimension.
- La taille des dés à l'image est à peu près constante : un seul rayon est choisi pour toute la
  vidéo.
- Une main couvre le plateau moins de la moitié du temps entre deux jets.
- Le décodeur ne lit ni le videau, ni l'abandon, ni le score : il ne voit que des jets et des
  plateaux. La fin d'une partie se déduit de la mise en place suivante.

Calibration
-----------

Les neuf clics sont faits sur une même image (à 10 ms près ; sinon la vidéo y revient). Les
huit premiers sont les coins extérieurs des flèches 1, 6, 7, 12, 13, 18, 19 et 24 dans la
numérotation du joueur du bas ; ils sont gardés en fractions de l'image, avec une marge de 5 %
hors cadre.

Le plateau est modélisé en diamètres de pion *d* : une flèche fait 5 *d* de long, chaque table
6 *d* de large, la barre 1 *d* ; le terrain fait 13 *d* sur 13 *d*. Le signe de l'aire du
quadrilatère des coins 1, 12, 13 et 24 dit si le jan est à droite.

Les lecteurs utilisent une homographie par panneau : table de gauche (300 pixels de large),
barre (60 pixels, entre les coins intérieurs des tables) et table de droite (300 pixels), chacun
redressé sur une hauteur de 520 pixels. Chaque homographie est une transformation linéaire
directe (DLT) à quatre points, normalisée à la Hartley, résolue par élimination de Gauss avec
pivot partiel ; ses coefficients sont arrondis en float32, comme OpenCV. Trois points alignés
(sinus de l'angle sous 0,01), un quadrilatère non convexe ou une aire nulle refusent la
calibration.

Le neuvième clic désigne un pion du joueur 1 sur une flèche. L'image du clic est redressée,
découpée en bandes et lue par le lecteur de pions (voir plus bas). La flèche cliquée compte si
sa probabilité d'être vide est sous 0,5 ; la couleur du joueur 1 est alors celle, claire ou
foncée, dont la probabilité sommée sur 0 à 15 pions est la plus grande. Sinon la calibration est
refusée. Cette image sert aussi de référence au recalage.

Capture des images
------------------

La vidéo est lue par un élément ``<video>`` caché, une image à la fois. Les instants sont pris
toutes les 250 ms (4 images par seconde), décalés de 62 ms, jusqu'à 10 ms avant la fin. Chaque
image est réduite à 480 lignes, l'autre dimension arrondie au pair (1280×720 donne 854×480) :
c'est l'entrée exacte sur laquelle les réseaux ont été entraînés, et une autre interpolation les
ferait lire moins bien. Une image dont un pixel n'est pas opaque, ou dont aucun canal ne dépasse
8, est relue, jusqu'à six fois avec une attente qui double à partir de 100 ms.

Les passes se suivent dans cet ordre : les dés sur toute la vidéo ; les événements, calculés en
Go à partir des dés ; la couleur du joueur 1, relue ; enfin une image de repos avant chaque
événement, lue comme plateau.

Les dés
-------

**Le rayon.** Sur 80 images réparties dans la vidéo, chacun des treize rayons 12, 14, …, 34 et
38 pixels est essayé : l'image est mise à l'échelle 20/*r* pour qu'un pion y ait un rayon de 20
pixels, réduite de moitié en luminance, puis passée au détecteur. Le rayon retenu est celui dont
le 75\ :sup:`e` centile, sur ces images, de 1 − (plus forte probabilité de rejet des deux
meilleurs pics) est le plus élevé.

**Le fond.** Une image sur 40 (une toutes les 10 s) donne une carte de détection ; la médiane
pixel par pixel de ces cartes, par tranche de 5 minutes, est le fond de la tranche. Une tranche de
moins de 10 cartes prend le fond de la plus proche.

**Chaque image.** La carte du détecteur, moins le fond, est bornée à [0, 1]. Huit pics y sont pris
l'un après l'autre, chacun effaçant son voisinage 3×3 et placé au barycentre. Autour de chaque
pic, une vignette de 32×32 pixels est lue par deux lecteurs de dés, dont les log-probabilités sont
moyennées sans renormalisation ; elles portent sur sept classes : les faces 1 à 6 et « pas un
dé ». L'image garde, par pic, sa position, sa hauteur et ces sept valeurs.

Les événements
--------------

Un événement est un jet : l'intervalle pendant lequel deux dés immobiles sont vus ensemble.

**Pistes.** Dans chaque image, les pics sont pris du plus haut au plus bas, jusqu'au premier sous
0,1. Un pic prolonge la piste vivante la plus proche à moins de 5 pixels (distance de Tchebychev),
sinon il en ouvre une. Une piste meurt après 1,5 s sans être vue ; une piste de plus de 60 s fait
partie du décor et est écartée.

**Paires.** Deux pistes forment une paire candidate sur l'intervalle où elles vivent toutes les
deux, s'il dure au moins 1 s et si leurs dernières positions sont à au moins 8 pixels. Son score
est la somme, sur les images où les deux sont vues, du minimum des deux hauteurs ; il faut au moins
quatre telles images et un score d'au moins 2.

**Segmentation.** Parmi les paires, le choix d'intervalles disjoints de score total maximal
(ordonnancement pondéré d'intervalles) donne les événements. Deux jets égaux de suite restent deux
événements. La valeur de chaque dé est la moyenne, sur les images communes, des log-probabilités
des faces 1 à 6.

**Vraisemblance des 21 jets.** Pour chaque dé *d*, ``q_d`` est la loi des six faces (softmax).
Un dé peut être un leurre, un objet immobile pris pour un dé : ``share_d`` est la part des images
de la vidéo qui montrent un pic d'au moins 0,1 à moins de 4 pixels de sa position médiane, et sa
probabilité d'être un leurre est ``l_d = σ(4·ln(share_d + 0,001) − 4·ln(0,031))``. Pour le jet
(*a*, *b*), avec ``π`` la probabilité a priori du jet (1/36 pour un double, 2/36 sinon) :

- ``deux = q_0[a]·q_1[b] + q_0[b]·q_1[a]`` (un seul terme pour un double) ;
- ``premier = q_0[a] + q_0[b]``, ``second = q_1[a] + q_1[b]`` (un seul terme pour un double) ;
- ``P = (1−l_0)(1−l_1)·deux + (1−l_0)·l_1·premier/6 + l_0·(1−l_1)·second/6 + l_0·l_1·π`` ;
- ``ln(0,97·P/ΣP + 0,03·π)`` est la log-vraisemblance du jet.

Les zones sans image (au moins 250 ms entre deux images lues) sont notées ; une zone d'au moins
1 s avant un événement le marque *en trou*.

Le plateau au repos
-------------------

**Choix de l'image.** Pour chaque événement, les instants candidats vont, toutes les 250 ms, de
0,5 s après la fin de l'événement précédent à 1,5 s avant le jet ; sans événement précédent, ou si
cette fenêtre dure moins de 1 s, elle commence 4 s avant le jet. Chaque instant donne une vignette
de 160×120 en luminance ; l'image retenue est celle dont la vignette est la plus proche (somme des
écarts absolus) de la médiane pixel par pixel : une image réelle, non une image médiane.

**Recalage.** Toute image lue comme plateau est recalée sur l'image de calibration. Dans
l'enveloppe convexe des huit coins agrandie de 12 %, jusqu'à 400 coins de Shi-Tomasi (qualité
0,01, espacement 7 pixels) sont suivis par Lucas-Kanade pyramidal (fenêtre 21, quatre niveaux, au
plus 30 itérations, ε = 0,01). Un point est gardé s'il revient à moins d'un pixel de son départ au
suivi retour ; il en faut dix. Une similitude est cherchée par RANSAC (seuil 3 pixels, confiance
0,995, au plus 2000 tirages, générateur déterministe d'OpenCV), puis une homographie est ajustée
aux points retenus par moindres carrés et au plus dix pas de Gauss-Newton. Moins de dix points
retenus, un plateau envoyé derrière l'horizon ou une surface multipliée ou divisée par plus de
deux, et l'image n'est pas lue.

**Redressement.** L'image redressée fait 660×520 pixels (table, barre, table), par interpolation
bilinéaire en float32 dans l'ordre de calcul d'OpenCV, noire hors du cadre. Chaque flèche est une
bande de 80×260 pixels (la flèche et 15 pixels de chaque côté), réduite par moyenne de surface à
40×128 ; les bandes du bas sont retournées, pour que la bande commence toujours par le bord du
plateau. La barre est une bande de 80×520 réduite à 40×256. Pour chaque flèche, la part de la
bande qui tombe dans le cadre est notée : une flèche vue à moins de 50 % ne compte pas.

Les réseaux
-----------

Les poids sont en float32 au format safetensors, servis avec l'application ; leurs noms et leurs
formes sont vérifiés au chargement. Une convolution est 3×3, de même taille, suivie d'un ReLU ;
un *pool* est un maximum 2×2 de pas 2.

.. list-table::
   :header-rows: 1
   :widths: 18 30 52

   * - Réseau
     - Entrée
     - Couches et sortie
   * - Pions
     - bande 40×128 BGR, ``(x/255 − 0,45)/0,25``
     - convolutions 3→24→24, *pool*, 24→48→48, *pool*, 48→64→64, *pool*, 64→96→96, *pool* ;
       linéaire 1536→128 ; deux têtes : couleur (vide, foncé, clair) et « au moins *k* pions »
       pour *k* = 1 à 15 (sigmoïdes, cumul rendu monotone). Sortie : 48 log-probabilités,
       3 couleurs × 0 à 15 pions.
   * - Barre
     - bande 40×256
     - même tronc ; linéaire 3072→128 ; deux têtes de 5 classes (log-softmax). Sortie : foncé et
       clair, 0 à 4 pions chacun.
   * - Détecteur de dés
     - luminance à demi-échelle, pion de rayon 20
     - convolutions 1→16 (pas 2), 16→24, 24→32 (pas 2), 32→48 (dilatation 2), 48→48, 48→48
       (dilatation 2), 1×1 48→1 puis sigmoïde. Sortie : une carte de probabilité de pas 4.
   * - Lecteurs de dés A et B
     - vignette 32×32 en luminance
     - convolutions 1→16, *pool*, 16→32, *pool*, 32→64, 64→64 ; carte d'attention 1×1, moyenne
       pondérée par softmax ; linéaire 64→7, log-softmax. Sortie : faces 1 à 6 et « pas un dé ».

Orientation
-----------

La couleur du joueur 1 vient de la calibration ; le décodeur doit encore savoir de quel côté est
le jan et si le joueur 1 joue en bas ou en haut. Pour chacune de ces quatre orientations, chaque
image de repos est comparée à la position de départ : sur chaque flèche vue, l'écart entre le
nombre de pions lu (le plus probable) et celui du départ, par couleur. Les dix images les plus
proches du départ sont sommées ; l'orientation de plus petit total l'emporte. Une égalité, ou un
jan placé à l'opposé de la calibration, et l'assistant ne décode pas.

Pour le coup lu pendant la saisie, le plateau de la transcription est connu : les deux sens du
joueur 1 sont comparés sur l'image, et l'orientation n'est retenue que si la lecture reste à moins
de 22,6 du plafond (voir plus bas) et dépasse de 10 la meilleure lecture en miroir.

Le décodeur
-----------

Le décodeur cherche la suite de pas la plus vraisemblable : à chaque événement, un jet et le
plateau qu'il laisse, ou un faux événement ; entre deux événements, au plus un jet manqué ; et des
mises en place d'une nouvelle partie. Le score d'un chemin est la somme des log-probabilités
ci-dessous, toutes de poids 1.

**Lecture tempérée.** Le plateau a 26 places, les 24 flèches et les deux barres. Une place a 31
contenus : vide, ou de 1 à 15 pions de l'un ou l'autre joueur ; une barre n'en a que cinq, les
autres valent −50. Les log-probabilités lues sont normalisées, divisées par 1,5, renormalisées,
puis mélangées avec l'uniforme : ``ln(0,97·p + 0,03/K)``, *K* valant 31 pour une flèche, 5 pour
une barre.

**Erreur persistante.** Un lecteur qui se trompe sur une place se trompe d'ordinaire tant que la
place ne change pas. Un *séjour* est le contenu d'une place depuis l'image où il y est arrivé ;
il est lu juste ou faux en entier. Sur les images d'un séjour, ``S[c]`` est la somme des lectures
du contenu *c*, et le séjour vaut ``ln((1−a)·e^S[c] + a·e^S[rival])``, où le rival est le meilleur
autre contenu et ``a = 0,0346``.

**Paramètres comptés.** Ils viennent des matchs de mise au point : faux événement 179/789, jet
manqué 84/636 (6/18 pour le jet d'ouverture, 0,5 pour un événement en trou), nouvelle partie
15/789.

**Un pas.** À chaque événement :

1. chaque hypothèse reçoit ``ln(1 − 15/789)`` ; deux hypothèses de nouvelle partie sont ajoutées à
   partir de la meilleure, avec ``ln(15/789)``, position de départ, l'un ou l'autre joueur au
   départ ;
2. l'image de repos avant l'événement est comptée ;
3. un faux événement ajoute ``ln(179/789)`` et laisse le plateau ;
4. un jet *r* ajoute ``ln(1 − 179/789) + ln(1 − p_manqué) + vraisemblance(r)``, plus ``ln(0,001)``
   pour un double sur la position de départ ;
5. chaque plateau légal *k* que ce jet laisse (règles de ``LegalMoves`` : le plus de dés
   possible, le plus grand quand un seul se joue ; sans coup, le plateau reste) ajoute l'a priori
   du moteur ``prior[k]`` s'il est allumé, et le trait passe ;
6. un jet manqué juste avant l'événement coûte ``ln(p_manqué) + ln(π) + prior[k]`` ; sur la
   position de départ les doubles en sont exclus et ``ln(36/30)`` est ajouté. Les trois meilleurs
   peuvent ensuite jouer à l'événement.

Les hypothèses de même plateau et même trait sont fusionnées ; les 64 meilleures, rangées en
comptant l'image suivante, sont gardées. Un pas est écrit dès que toutes les hypothèses le
partagent ; à la fin, le meilleur chemin l'emporte. Un décodage qui repart d'une correction part
du plateau de la transcription, avec le joueur au trait, et oublie les séjours antérieurs.

**L'a priori du moteur.** Grebe évalue à 0 ply l'équité de chaque plateau légal, comme dans un
match en 9 points à 9-9, videau à 1 et centré, quel que soit le score réel. Avec ``E*`` la
meilleure et *n* plateaux : ``w_k = exp(−(E* − E_k)/0,5)`` et
``prior[k] = ln(0,5·w_k/Σw + 0,5/n)``. Sur une partie finie, l'a priori vaut 0 pour chaque
plateau.

**Le décodage sans a priori.** Un second décodage, a priori éteint, avance avec le premier. À
chaque pas où ils diffèrent, le pas du premier est marqué *changé par l'a priori* et le second
repart du plateau écrit. Pour un coup, le coup vu est aussi cherché directement : sur les images
qui suivent l'événement, le jet et le plateau de meilleur score sans a priori ; s'il dépasse le
coup choisi, il est noté comme *vu* et le coup est marqué changé.

La carte de doute
-----------------

Chaque coup proposé reçoit seize traits, puis une probabilité d'être faux par régression
logistique : ``z = biais + Σ w_i·(x_i − moyenne_i)/échelle_i``, ``p = 1/(1 + e^−z)`` ; un trait
non défini prend une valeur de remplacement. Les coefficients sont embarqués dans le binaire
(``pkg/blunderdb/assist/doubt.json``) ; le biais vaut −3,209 et le seuil 0,0878.

Les images du trait vont de l'événement du coup à celui du pas suivant (trois images s'il n'y en a
pas). Le résidu d'un plateau sur une image est la somme, sur les places, de l'écart entre la
meilleure lecture et celle du contenu du plateau.

.. list-table::
   :header-rows: 1
   :widths: 25 75

   * - Trait
     - Définition
   * - ``resid1``, ``resid``
     - résidu du plateau d'arrivée sur la première image, et en moyenne sur les images
   * - ``before``
     - résidu de l'arrivée moins celui du départ, sur la première image, borné à ±12
   * - ``count``, ``dcount``
     - écart entre les totaux de pions lus et tenus, puis entre leurs variations
   * - ``dice_rank``, ``dice_gap``, ``dice_logp``
     - rang du jet choisi parmi les 21, écart au meilleur, sa log-vraisemblance
   * - ``missed``, ``missed_near``
     - jet manqué ; nombre de jets manqués à moins de cinq événements
   * - ``prior_gap``
     - écart entre le meilleur a priori et celui du coup
   * - ``margin_play``, ``margin_roll``
     - avance sur le meilleur autre plateau du même jet, et d'un autre jet, bornée à ±12
   * - ``skipped``, ``unshown``, ``changed``
     - événements sautés ; aucune image ; coup changé par l'a priori

Un coup est **incertain** s'il est un jet manqué ou s'il n'a aucune image ; **à vérifier** s'il a
été changé par l'a priori, si l'a priori est éteint, si la carte a été ajustée avec un autre
moteur que celui du binaire, ou si sa probabilité dépasse le seuil ; **sûr** sinon. La carte vise
au plus deux coups sûrs faux sur cent quand tout ce qui les précède est juste.

Des pas aux propositions
------------------------

**L'ancre.** Le décodage commence après la dernière action de l'utilisateur, sur le plateau de la
transcription ; en début de partie, sur la position de départ, sans joueur au trait imposé.

**Les jets saisis.** Un jet saisi à la main est apparié à un événement si son repère tombe entre
1,5 s avant et 5 s après le début de l'événement ; les paires sont formées par écart croissant à
« début + 2 s », une à une, et une paire qui remonte le temps est retirée. Le décodage s'arrête au
premier jet saisi après le point de départ.

**L'écriture.** Un coup vu prend le début de son événement pour repère ; un jet manqué, la fin de
l'événement précédent. Un coup écrit après la fin d'une partie est ignoré.

**La fin de partie supposée.** Quand une nouvelle partie commence avant que la précédente soit
finie, ou quand la vidéo s'arrête sur une partie dont l'assistant a proposé le dernier jet, Grebe
lit le dernier plateau, sans videau ni score. Si le joueur au trait a moins de 50 % de chances de
gagner, il abandonne. Sinon l'assistant écrit, dans cet ordre de préférence, un double du joueur
au trait refusé par l'autre, puis un abandon de l'autre ; il garde la première fin que les règles
acceptent, même quand le joueur au trait gagnerait un gammon : dans les vidéos mesurées, le joueur
très en avance a doublé et l'autre a refusé. Le niveau de l'abandon est gammon ou backgammon quand Grebe le donne à au moins une
chance sur deux, simple sinon. Ces actions sont incertaines.

**La fusion.** Les propositions remplacent celles qui suivent l'ancre ; les actions de
l'utilisateur restent, rangées par repère, l'utilisateur avant l'assistant au même instant.

Le coup lu pendant la saisie
----------------------------

Quand un jet est saisi à la main, l'image de repos d'avant le jet (choisie parmi au plus douze
instants) et des images prises toutes
les 0,5 s à partir de 1 s après le jet, une par fenêtre de 3 s, jusqu'au jet suivant (au plus
2 minutes), sont lues comme plateaux. Le score d'un plateau est la somme des lectures brutes de
ses places vues, comparée au plafond, la somme des meilleures lectures. Les candidats sont les
coups légaux du jet ; le rival est le meilleur de : second coup, coup à moitié joué, plateau
d'avant le jet. Un coup est **lu nettement** s'il dépasse le rival de 6 (log naturel) et reste à
moins de 22,6 du plafond ; il est alors choisi et écrit *à vérifier*. Une image où un plateau
d'après la réponse de l'adversaire domine de 6 et reste à moins de 10 du plafond montre la suite
du jeu ; quand deux telles images montrent la même réponse, la lecture s'arrête.

Limites
-------

- Les décisions de videau, les abandons et le score ne sont jamais lus à l'image ; seul le double
  refusé ou l'abandon de fin de partie supposée est écrit, et toujours incertain.
- L'a priori suppose un score de 9-9 et un videau centré ; sa température et son mélange ont été
  réglés sur les équités de gammonNet, non de Grebe.
- Un seul jet manqué est envisagé entre deux événements.
- Une flèche porte au plus 15 pions lus, une barre 4.

Format de la trace
------------------

La trace est un objet JSON de version 1 ; les tableaux sont des float32 ou int32 petit-boutistes
codés en base64. ``durationMs`` est la durée ; ``dice`` porte ``radius``, ``ms`` (instants des
images lues), ``peaks`` (8 × (x, y, hauteur) par image), ``logp`` (8 × 7 par image), ``black``
(instants des images noires) et ``endMs`` ; ``view`` porte ``homeRight``, ``player1Bottom`` et
``player1Light`` ; chaque élément de ``rests`` porte ``previousEndMs``, ``rollMs``, ``ms``,
``points`` (24 × 48), ``bar`` (10) et ``seen`` (24). Le bureau et le démon (``serve
--transcription``, route ``/v1/transcriptions.assist``) décodent cette trace par le même code :
une même trace donne les mêmes propositions.
