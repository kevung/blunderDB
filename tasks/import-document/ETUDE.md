# Import des positions d'un document — étude de conception

Étude du 2026-11-25, sans code de production. Banc hors dépôt : `~/bkgm/bancs/import-document/`
(`JOURNAL.md` tient la reprise), copie poussée sur le dépôt privé `kevung/import-document-banc`
(sans `texte/`, la prose extraite des livres, qui ne quitte pas le poste d'origine). Corpus : `~/bkgm/bibliotheque/livres` (17 PDF, 1 EPUB, 1 DOC).

## REPRISE (2026-11-27, lot #998-#1008 clos) — à lire en premier

Réserve : depuis #996, elle est tirée PAR PAGE (30 % de chaque livre). Le tirage est
`~/bkgm/bancs/import-document/tirage.json` (lecture seule), reconstruit à l'identique par
`scripts/tirage996.go` (math/rand/v2 PCG semé par sha256 du nom de base, une page de réserve si
`Float64() < 0.3`, pages à partir de 1 ; les 42 pages citées dans les issues tombent toutes au
réglage). Copie sur le dépôt privé du banc. Un ouvrier ne lit, ne rend ni ne mesure que des pages
de réglage. Consigne de l'utilisateur : robustesse sur des documents inconnus, aucune règle propre
à un livre, mesure sur tous les livres de réglage, doute nommé plutôt que lecture.

Remesure d'ensemble (2026-12-03, `REMESURE-2026-12.md`) : réglage, 4 261 diagrammes, 1 754 sûres,
0 sûre fausse vue (Deep Cube 1 043/1 043, 29/29 à l'œil) ; premier défaut : la détection
(OC 2019 environ 7 diagrammes sur 10 manqués, Masterclass pages de quiz).

Branche `feat/doc-fin` (2026-12-03, dernière tentative bornée du déchiffrage ; le reste non
détecté passe par l'ajout manuel dans l'interface, décision de l'utilisateur). Banc
`~/bkgm/bancs/import-document/mesure/fin/` (`run8.sh`, `drive.sh`, `compare.py` contre
`detection/lettre_s`, sortie du lecteur identique à main).
- Détection (cible 2) : **on s'arrête là, sans code**. Les chiffres « OC 2019 ≈ 7 sur 10,
  Masterclass pages de quiz » datent d'avant #1046 ; depuis, OC 2019 lit 253 diagrammes
  (100 avant) et Masterclass 191. Revue à l'œil des pages de réglage sans diagramme lu ou à un
  seul : OC 2019, 30 pages vues, 1 manqué (p. 107, plateau barré de cercles gris et de flèches
  qui couvrent le cadre : `frameByPoints` à 0,00) ; Masterclass, 42 pages vues (quiz 3 et 14,
  analyses, pages de texte), 0 manqué. Un cas seul ne justifie pas une règle ; Robertie p. 39
  (ombre de reliure) reste aussi.
- Piles chiffrées (cible 1) : un chiffre découpé en clair sur le dernier pion foncé d'une pile
  est lu (`discLight`, `readStackFigures`). Le disque est coupé à 0,9 rayon, papier hors du
  disque mis à son gris ; un ou deux chiffres d'une ligne, de hauteur 0,48 à 1,14 rayon, au
  milieu du pion (bords à moins de 0,7 rayon du centre) ; deux coupes comme le videau clair ;
  lu avec les chiffres du document, jamais appris. Il ne compte que lu et plus grand que les
  pions dessinés ; le pion est alors jugé par son gris sans le chiffre ; doute nommé si le
  camp n'a pas alors quinze pions. Rien ne change quand il n'est pas lu. Test :
  `TestSyntheticStackFigure` (rouge sur main : 4 pions lus, 3 « sortis » ; vert ensuite).
  Mesure (18 livres de réglage, contre main) : 0 diagramme perdu ou neuf, 0 état changé,
  0 sûre perdue ou changée ; 2 positions changées, Back Checker p. 85 (13 : « 7 ») et
  p. 93 (13 : « 6 »), justes à l'œil (restent à vérifier : pas de pips imprimés, autres
  doutes). Premier passage : un faux « 11 » sur OC 2019 p. 134 (pion trouvé hors de son
  centre sur un plateau penché, les deux coins de papier entre les piles lus comme deux
  « 1 ») → garde du milieu du pion ; BCS et OC 2019 remesurés, faux disparu (la garde ne
  peut que retirer des lectures : les 16 autres livres, déjà identiques, ne bougent pas).
  Reste : BCS p. 116 (« 6 » non lu, flèche de coup au-dessus de la pile), chiffres foncés
  sur pion clair (voie `marked` inchangée), petits chiffres sous 15 pixels.

Branche `fix/doc-sortis` (#1051, prête à revoir, 2026-12-03, non fusionnée). Constat : les
« videaux » de Magriel 1976 et Magriel-Roberts sont des pions sortis en lettres X (ou O) empilés à
côté du cadre ; chaque lettre seule a de l'encre dans ses quatre coins, donc passe pour un carré.
Premier correctif (a02d36d89, `sidesDrawn` + `offMarks` : carré de côté sans valeur lue, sans face
nue, côtés < 0,5 → doute `checkers`) : régression, 5 vrais videaux « 2 » à valeur non lue et bord
pointillé ou pâle (Endgame p. 32, 75, 139 ; Bagai p. 134 ; OC 2019 p. 86) perdaient leur doute de
videau. Correctif : la case doit en plus se lire comme une lettre X ou O (`readLetter`, gabarits
`xo.bin` du lecteur de lettres, jamais appris), elle ou une autre case de même place (`squareKey`)
du même diagramme (une lettre d'une pile mal lue, Magriel 1976 p. 210). Un chiffre non lu n'est
pas une lettre : le carré reste un doute de videau. Test : `TestSyntheticOffBeside` (lettres X
refusées ; videau à côtés pâles, coins foncés, marque non lue, gardé en doute de videau : rouge
sur a02d36d89, vert ensuite). Mesure (passe `lettre_s`, `drive_lettre.sh`, contre `avant_s` =
6e62627fd, 18 livres de réglage) : 0 diagramme, état, position ni sûre changé ; videau changé
seulement Magriel-Roberts 10 et Magriel 1976 26 (19 piles + 7 carrés vierges de coin), tous vus à
l'œil ; Endgame, Bagai, OC 2019 identiques à la base. Les 7 carrés vierges de Magriel 1976
(p. 123 ×2, 124, 348, 349, 406 ×2) passent du doute « where 1 other diagrams print a value » (la
« valeur » était une pile de lettres) au centré d'ADR-0121 : même dessin que les 51 videaux
centrés déjà lus sur la base (coin haut-droite). Règle demandée ensuite (« une face nue en haut ou
en bas n'est jamais lue centrée ») mesurée (passe `apres_cote`, patch `regle_cote_vierge.patch`
dans le banc) et NON appliquée : elle perd 185 lectures centrées vraies (Robertie 256 → 114,
Magriel 1976 51 → 13, Magriel-Roberts 5 → 0, vues à l'œil : carré vide au coin, convention de
ces livres, le cas même d'ADR-0121). Décision à prendre par l'utilisateur.

Branche `feat/doc-detection` (#1046, en cours, 2026-12-03). Diagnostic page par page des 19
manqués cités (réglage seulement, `TestDiagnoseLocate` dessine les composantes et leur rejet ;
banc `~/bkgm/bancs/import-document/mesure/detection/`) : deux causes, aucune propre à un livre.
(1) Cadre refusé faute de deux traits pleins à la barre : OC 2019 (traits pâles, cachés par les
piles voisines, trait unique), Magriel/Roberts p. 363 (moitiés inégales de 3,8 % à cause du
cadre épais). Correctif : `frameByPoints`, entre deux bords écartés d'au moins 60 % de la zone
et 80 % de la hauteur du champ, moitiés égales, largeur de barre qui donne le plus de colonnes
en pointes ; cru à 0,5 (le cadre à traits l'est à 0,4). Vrais plateaux 0,50-0,96, non-plateaux
0,12-0,29, demi-plateau Masterclass 0,42 écarté par la largeur. (2) Moitiés encadrées à part
non appariées : Masterclass (pions, videau, pips de la barre collés à une moitié : largeurs
16 % différentes, rapport 0,65), Jacoby p. 68 (flèche à cheval sur la barre : chevauchement de
7 px). Correctif : second appariement, hors gabarit, largeurs à 25 %, rapport < 0,75,
chevauchement 5 %, le cadre de l'union jugeant. Restant : Robertie p. 39, deux diagrammes
fondus avec l'ombre grise de la reliure (composante pleine page), non traité.
Mesure (réglage, `detection/run.sh`, avant = f0ce2c952) : premier passage, 3 faux diagrammes
(dessins BCS p. 23, Endgame p. 16 et 92) → `frameByPoints` exige un champ bordé de traits en
haut et en bas (acb00c8a0) ; une sûre Masterclass (p. 268) changeait de lecture par les couleurs
apprises sur les nouveaux diagrammes → forme et couleurs apprises sur les seuls plateaux à cadre
tracé (3e00d16bf). Après ce correctif, Masterclass : +18 diagrammes (18/18 vus vrais), +6 sûres,
0 perdue, 0 changée. Version précédente (acb00c8a0), à confirmer sur 3e00d16bf : Magriel/Roberts
+32 (32/32 vus vrais), OC 2017 +4 (4/4), OC 2019 100 → 253 (29 positions changées, avant le
correctif d'apprentissage), Woolsey +15 (+10 sûres), Jacoby +5, Olsen +1 (+1 sûre), Robertie, BCS,
Endgame, Magriel 1976, Boot Camp, Bagai, Deep Cube, FT inchangés. Passe `apres3` (3e00d16bf, tous
les livres de réglage, contre f0ce2c952) : 0 diagramme perdu, 0 état changé, 0 position changée,
0 sûre perdue partout. Gains : Magriel/Roberts 441 → 473, OC 2017 240 → 244, Masterclass
173 → 191 (+6 sûres), Olsen 230 → 231 (+1 sûre), OC 2019 100 → 253 (les 29 changements ont
disparu avec le correctif d'apprentissage), Jacoby 65 → 70, Woolsey 142 → 157 (+10 sûres) ;
autres livres identiques. Vus à l'œil (`sheet.py`) : OC 2019 153/153, Woolsey 15/15, Jacoby 5/5,
Olsen 1/1 vrais plateaux (flèches et cercles d'annotation compris dans le cadre, plateau entier).
Main (#1047, 8a882f338) fusionné dans la branche (conflit `read.go` : champs `inferred` et
`numbered` gardés). Non-régression finale contre 8a882f338 (passes `avant8`/`apres8`,
`drive8.sh`) : sur les 18 livres de réglage, 0 diagramme perdu, 0 état changé, 0 position
changée, 0 sûre perdue, 0 numérotation (`numbered`) changée ; gains identiques à `apres3`
(Bagai ne lit toujours aucune numérotation : inchangé par cette branche). #1046 clos ; reste
Robertie p. 39 (deux diagrammes fondus avec l'ombre de la reliure), non traité.

Fusionné (chaque branche revue en vert, souvent après un ou deux renvois) :
- #999, #1001 (ADR-0121) : videau vierge lu centré seulement s'il est dessiné ainsi au même
  endroit sur au moins trois autres diagrammes et si aucune valeur n'y est imprimée ailleurs ;
  carrés jugés après l'étirement mesuré sur les pions ; dés confirmés par deux citations du texte
  le plus proche du plateau.
- #1002, #1005 : légende lue dans l'image (`caption.go`, gabarits générés depuis dix polices
  libres, reproductibles) ; un jet de légende sans dés dessinés reste un doute ; un score n'est
  lu que recoupé par les pips imprimés.
- #1003 : police de plateau Snowie lue par ses formes (`snowieboard.go`, `ttshape.go`), budget de
  formes par document, police non lue signalée.
- #998, #1000 : pions en lettres refusés avec un doute nommé ; plateau de sortie lu, mais il ne
  rend jamais seul une entrée complète (décision de l'utilisateur) : pips imprimés concordants
  exigés. Écart connu : un diagramme complété par le plateau ne vote plus pour l'emplacement des
  pips (`learnPipSlots`), sans test.
- Optimisations : codec de l'archive papier en format 2 (−34 % d'octets, format 1 toujours lu,
  ADR-0119) ; décodeurs JPEG 2000 et PDF scannés environ 3,5 fois plus rapides, sortie identique.

Fusionné ensuite (issues closes le 2026-11-27, publié dans 0.62.0) :
- #1008 (pips) : branche `feat/doc-pips2` (b7cdacfc3) — garde par poids du trait, un rival
  n'étant excusé que par un gabarit appris du même poids ; le plateau de sortie vote de nouveau
  pour la place des pips. L'ancienne branche `feat/doc-pips` (13a52008b), remplacée, est supprimée.
- #1004 (Masterclass) : branche `feat/doc-masterclass` (20de2c01d, 9eadfbb00) — flèches de coup
  repeintes sur papier blanc, comptes du plateau hors pips, flèche d'au moins 2,5 points ;
  Masterclass 61/60/36/16 → 66/64/32/11, douze autres livres inchangés. Limites dans
  `tasks/mesure-import-document-2026-11.md`.

En attente de revue (2026-11-28) : #1016 (pips loin du plateau), branche `feat/doc-pips-far`,
main fusionné dedans, non fusionnée sur main. Bande lointaine dès une demi-case du bord du
plateau, vue de la bande préférée quand elle voit le nombre seul ou après une lettre ; un nombre
lu à la place des pips au-dessus de 375 n'est pas comparé (doute « pas de pips » au lieu d'une
contradiction). Mesure `TestMeasureContextOnPages`, réglage seulement, 13 livres lus par
l'image, diagramme par diagramme contre 6ac779298 : Back Checker Strategy confirmés 47 → 137
sur 217, pips image 74 → 180 (160 égaux), aucun confirmé en contradiction avec ses pips, aucun
confirmé perdu ; 3 plateaux complétés par les pips imprimés (pile haute, deux pions). Les 12
autres livres : état, plateau, contexte et pips identiques. Contre main 697c069d4 : BCS 0 → 137,
Endgame 12 → 13. Restes BCS : 20 diagrammes à pips lus qui contredisent le plateau (piles hautes,
pions manquants ; désaccord nommé, à vérifier) ; videau blanc sur carré noir non lu.

En attente de revue (2026-11-28) : #1018 (documents rédigés), branche `feat/doc-formats`, non
fusionnée. `AnalyzeWrittenFile` (`analyze_documents.go`) lit DOCX, ODT, EPUB et HTML : chaque
image, dans l'ordre du texte, devient une page du lecteur de structure ; le paragraphe d'avant,
le sien et le suivant forment sa couche texte, posée en colonne à droite de l'image (quatre
points du bord, hors de portée des pips non étiquetés, à portée des « Pips 139 » et des dés),
seulement s'ils contiennent un chiffre, sinon les légendes de l'image restent lues. Page = rang
de l'image, chapitre = titre qui la précède, citation « fig. N » (`Source.Pictures`,
`Releve.ReferenceOf`). HTML : images du dossier de la page et dessous, `data:` ; rien du
réseau. EMF/WMF/SVG nommés, non lus ; `.doc` binaire refusé (`ErrLegacyWord`, propose PDF ou
DOCX) : une lecture OLE sans ordre du texte ni légende n'a pas été jugée raisonnable. Bornes :
fichier 512 Mio comme le PDF, 10 000 entrées zip (signatures comptées avant `archive/zip`),
64 Mio par partie, 1 Gio décompressé en tout. Mesure, sur fixtures fabriquées depuis
`testdata/sans-pips` (réglage, aucun livre ni page de réserve ouverts, l'EPUB du corpus non
plus) : DOCX, ODT, EPUB et HTML rendent exactement les entrées des mêmes images lues en dossier ;
un diagramme sans pips devient sûr avec « Pips N » dans le texte voisin, et des pips faux ne le
confirment pas. Non mesuré : documents rédigés réels (aucun au réglage hormis l'EPUB réservé).

Branche `feat/doc-dice` (2026-11-28, non fusionnée) : valeur des dés lue dans l'image. Dé collé
à une pointe retrouvé (bande des dés, trous bouchés, ouverture par un carré d'un tiers de point,
coins conservés) ; deux faces lues entières (points ronds, même taille, disposition exacte d'une
face, `dieFace`) + trait concordant = jet lu sans le texte, sauf texte ne nommant que d'autres
jets ; un point mangé par le bord = dé non compté (doute), jamais un compte court. Un jet lu
laisse l'entrée « à vérifier » XGID pré-rempli (hors défauts) : aucun « sûr » sans son jet.
Mesure `TestMeasureContextOnPages`, réglage seul, 13 livres, contre main 9946011dc (lus/doutes
dés) : Back Checker 0/29 → 65/16 (vérité oeil `back-checker-compte.md`, 81 diagrammes à dés au
réglage : 65 lus, 16 doutes, 0 silencieux contre 50 avant, 0 dé inventé) ; Endgame 3/77 → 28/63 ;
Opening Concepts 2017 4/46 → 80/16 ; Opening Concepts 2019 1/19 → 21/3 ; Masterclass 42/49 →
84/7 ; Magriel 1976 doutes 7 → 13 (pions-lettres, déjà incertains) ; 7 autres livres identiques ;
aucun autre champ changé. Contrôle à l'oeil : 38 jets BCS + 14 Endgame + 12 OC 2017 + 12
Masterclass + 12 OC 2019 justes (Masterclass/OC en basse résolution) ; un faux trouvé (BCS p. 29,
6-3 lu 6-1, point du 3 mangé par le bord) et corrigé ; 33 diagrammes sans dé détecté : aucun dé
manqué. Écart : réserve de Back Checker non ouverte (refusée par le classifieur) ; dés chiffrés
non lus ; dés mi-blanc mi-noir restent un doute.

Branche `feat/doc-cube` (2026-11-28, fusionnée) : videau en clair sur carré plein lu
(`lightcube.go` : corps plein cherché à côté du champ et sur la barre, coupé du cadre à son
interstice clair, chiffres découpés en clair et lus par les gabarits du document, jamais appris ;
puis règles du videau imprimé) ; jet cité (`Context.DiceCited` : deux faces lues entières et le jet
cité par le texte voisin) → `Entry.RollRead`, les défauts couvrent le reste du contexte, entrée
sûre une fois les défauts confirmés ; jet lu par une seule voie ou dé dessiné non lu : à vérifier.
Mesure `TestMeasureContextOnPages` (réglage seul, 18 livres du tirage ; Deep Cube 1-3 et FT ×2
sans diagramme lu par l'image ; état de l'entrée calculé défauts confirmés), avant = main
c5b645cd7 (sûres, videaux lus, doutes videau) :
- Back Checker : sûres 103 → 86 (9 gagnées, 26 perdues), videaux lus 41 → 101, doutes videau
  2 → 42. Les pertes : le document dessine désormais son videau à côté de 185 diagrammes sur 217,
  et 32 diagrammes où aucun n'est trouvé reçoivent le doute « none is found here » (vu à l'oeil :
  « 64 » gris pâle collé au cadre, réellement dessiné ; avant, centré en silence) ; 10 « 2 » pâles
  non reconnus restent des doutes.
- Masterclass : sûres 76 → 93 (+17), videaux lus 4 → 154, doutes videau 42 → 8 (les « 2 » blancs
  sur noir possédés, en haut ou en bas, sont lus).
- Endgame : sûres 10 → 12 (jets cités). Magriel 1976 : doutes videau 28 → 30 (déjà incertains).
- Robertie, Magriel/Roberts, Opening Concepts 2017, Trice, Bagai, Olsen, OC 2019, Jacoby,
  Woolsey : identiques ; aucun plateau changé.
Contrôle à l'oeil : les 28 nouvelles sûres (contexte : jet, trait, videau) et les 52 videaux
possédés lus + 12 centrés tirés au hasard : tous justes, aucun faux. « $ » de partie libre non lu
(écart) : il ne cause aucun doute aujourd'hui (ses carrés ne sont pas pris pour des videaux) et
le lire comme score toucherait le contexte « read » sans défauts ; il demande des gabarits « $ »
générés depuis les polices libres.

Branche `feat/doc-assiste` (2026-11-28, fusionnée ; mesurée avant la fusion de feat/doc-cube, effet combiné non remesuré) : repli assisté (§2 bis.4, ligne 3b).
Profil montré sur une page (`document.Calibration`, gardé dans `document.calibration` du Relevé,
`structure.Hints`) : champ de jeu, un pion de chaque camp, côté du jan du bas, une pile et son
compte, place des pips. Règle : le profil remplace ce qui ne s'apprend pas, jamais ce qui
s'apprend (sens voté par les pips, pas mesuré sur les piles, place des pips apprise l'emportent)
ni un recoupement (sûr = pips imprimés concordants). Le champ sert de gabarit : un dessin de même
taille (8 %) dont les pointes ne sont pas prouvées est lu encadré ainsi. Non fait : exemple de
pile chiffrée, place du videau (`context.go` tenu par un autre chantier). CLI
`document analyze --calibration`, `Database.AnalyzeDocumentCalibrated`, démon : valide le profil
du Relevé reçu. Interface : bouton « ⌖ Calibrer » après le bilan quand le rendement est bas
(< 3 entrées, moitié incertaines, ou moins d'un quart sûres ou complètes), étape temporaire.
Mesure `TestMeasureContextOnPages` (`BLUNDERDB_MEASURE_CALIBRATION`, réglage seul ; profils
dans `~/bkgm/bancs/import-document/calibration/`, page 20 Robertie, page 17 Woolsey). Gestes pour 100
positions : un par entrée vérifiée seule, deux par famille validée par échantillon, un par
confirmation, un par geste de calibration (ouvrir, glisser, clic, compte, relire : 9), une
position non trouvée compte au moins un geste.

| Livre | Trouvés | Sûres | Faux parmi sûres | 15+15 | Gestes / 100 |
|---|---|---|---|---|---|
| Robertie 501, avant / après | 359 / 359 | 0 / 0 | 0 / 0 | 241 / 241 | 34 / 36 |
| Woolsey, avant / après | 142 / 158 | 78 / 88 | 0 / 0 (10 neuves contrôlées à l'œil, justes) | 40 / 45 | 27 / 23 |
| Magriel 1976 (pions-lettres) | 425 | 0 | — | 0 | non relu |

- Robertie : mêmes 359 plateaux, le doute « sens supposé » disparaît (359 → 0) ; aucun gain de
  gestes, la confirmation du sens coûtait déjà un geste. Un premier essai où la pile montrée
  remplaçait le pas appris changeait 16 plateaux (3 à 16 pions) : d'où la règle ci-dessus.
- Woolsey : 16 diagrammes de plus, trouvés par le gabarit du champ (pointes non prouvées), dont
  10 sûrs, tous justes à l'œil (p. 54, 60, 62, 92-96, 98, 100) ; aucun plateau ancien changé
  sauf un « à vérifier » devenu 15+15.
- Magriel 1976 : le profil n'y peut rien ; deux pions de même gris sont refusés, les lettres ne
  sont pas lues. Il faudrait un lecteur de lettres, pas un profil.

Branche `feat/doc-pale` (2026-11-29, reprise et close le même jour, prête à fusionner) : pions noirs pâles
et videau collé au cadre. Fait : classe sombre recentrée par diagramme (groupe serré hors de la
classe du document, `classes.local`) ; disque clair inégal (écart-type > max(8 × médiane, 0,04))
écarté en haut d'une colonne s'il est seul à la base ou ouvert ; papier entre deux piles qui se
touchent presque (disque clair ouvert au changement de classe, vu des deux bouts) non compté ;
colonnes du cadre encrées sur 4/5 de la hauteur effacées avant la recherche du videau ; chiffres
clairs relus d'une seconde coupe plus épaisse si la première ne lit rien. Mesure
`TestMeasureContextOnPages`, réglage seul, contre main a92145e40 (sûres, incertaines, videaux lus,
doutes videau) : Back Checker 86 → 107, 5 → 1, 101 → 156, 42 → 5 (rangs 28-29, 38, 176 lus ;
p. 19 lue à part, réserve ouverte avec l'accord donné pour ce livre) ; Boot Camp 152 → 153 ;
Robertie, OC 2017, Magriel ×2 : états identiques (Robertie 3 plateaux à vérifier changés, non
contrôlés). Contrôlés à l'œil : 8 plateaux BCS changés (justes ou doutés, aucun faux sûr).
RESTE avant fusion : (1) Masterclass sûres 93 → 90 (5 sûres devenues à vérifier) : non expliqué ;
(2) Endgame : 4 videaux « 2 » lus deviennent un doute (barres du plateau de sortie prises pour un
second videau une fois le cadre effacé ; le garde « corps libéré » ne suffit pas) ; (3) BCS p. 35
haut devient incertain (17 clairs, disque inégal fermé en haut d'une pile) ; (4) livres non encore
mesurés après le dernier commit : Deep Cube, Bagai, Olsen, OC 2019, Jacoby, Woolsey, FT ; (5)
contrôle à l'œil des 21 nouvelles sûres BCS (videau 64/2 lu). Banc de mesure : scripts `run.sh`,
`cmp.py`, `render.py` du scratchpad de la session (non conservés).
Reprise (6964d446c) : les quatre restes levés de façon générale. (1) Endgame : le corps libéré par
l'effacement du cadre n'était couvert que par un corps de n'importe quelle taille ; les barres du
plateau de sortie collées à sa paroi faisaient avec elle un corps surdimensionné qui les disait
« non libérées ». Seul un corps à la taille d'un videau compte désormais : 189 videaux lus
retrouvés, aucun doute ajouté. (2) Masterclass 93 → 90 expliqué : deux pions clairs qu'une flèche
traverse (inégaux, le haut ouvert) étaient écartés en cascade (ouvert, puis seul). La régularité
d'un disque clair ne décide plus que si le gris seul compte plus de quinze clairs ; la classe
sombre locale s'ajoute au centre du document au lieu de le remplacer. (3) BCS p. 35 haut : une
colonne faite seulement de disques clairs inégaux (hachure de la pointe 15) est une hachure — lu
juste (15/15), à vérifier faute de pips imprimés. Rang 193 et p. 20 (réserve) non repris.
Mesure finale `TestMeasureContextOnPages`, réglage seul, contre main a92145e40 (sûres, à vérifier,
incertaines ; videaux lus / doutes videau) : Back Checker 86/126/5 → 107/110/0, 101/42 → 156/5 ;
Masterclass 93/62/18 → 95/68/10 ; Cube Like a Boss 200 → 210 (videaux 108/17 → 117/7) ; Boot Camp
152 → 153 ; Bagai 55 → 56 ; Endgame 12 → 12 (incertaines 12 → 11, videaux 189/59 inchangés) ;
OC 2017 incertaines 68 → 66 ; OC 2019 3 → 2 ; Jacoby 13 → 12 ; Woolsey, Robertie, Magriel ×2 :
sûres inchangées. Deep Cube 1-3 et FT ×2 : aucun diagramme trouvé par ce lecteur avant comme après
(livres vectoriels, autre chemin). Aucune sûre perdue. Contrôle à l'œil des 35 nouvelles sûres
(BCS 21, Olsen 10, Masterclass 2, Boot Camp 1, Bagai 1) : toutes justes (plateau 15/15, videau).
Les changements « à vérifier → à vérifier » ne sont pas contrôlés un à un.

Branche `feat/doc-familles` (2026-11-28, non fusionnée) : une correction devient une règle
rejouée sur sa famille (§2 bis, Replis, point 3). Le lecteur garde la forme de la marque derrière
un doute (`capture.Doubt.Shape`, `structure/shape.go` : grille 12 × 12 ajustée à l'étendue de la
marque, aspect en dixièmes, aucune image) : chiffre d'un pion de pile (« a checker bears a
figure »), face du videau unique dessiné. `document.ProposeReplay` : la correction change le champ
de ce doute (hauteur de la pile, même couleur ; valeur et propriétaire du videau) → règle ; famille
= même doute (motif sans chiffres, donc même côté) et même forme (≤ 8 % des cases). Relecture de ce
champ seul ; jamais moins de pions que la pile n'en dessine, jamais un camp à plus de 15 ; une
entrée jugée n'est pas touchée ; les entrées changées gardent doutes et certitudes (jamais sûres ni
vérifiées). `ApplyReplay` tout ou rien, refusé si une entrée a bougé depuis ; Ctrl+Z = changements
inversés. Database, CLI `document verify --position … --replay`, planche : bouton « Rejouer sur la
famille (n sur m) », touche F. Démon : aucune route de verdict aujourd'hui (comme SetVerdicts).
Sens de jeu : déjà une confirmation d'un geste au niveau du document (`Defaults.Direction`), pas
rejoué par famille.

Mesure `TestMeasureContextOnPages` (réglage seul, 13 livres lus par l'image ; sorties avec
`figures` et `cubeShape`), simulation `simule.py`/`paires.py` du banc (scratchpad de la session) :
- Piles chiffrées : **aucune** pile à pion chiffré détectée sur les pages de réglage des 13 livres
  (0 figure) ; les piles chiffrées connues (Trice, Deep Cube) passent par la voie des pips
  (« short high stack ») ou ne sont pas reconnues comme marquées. Règle des figures non mesurable
  sur le corpus : testée sur données synthétiques seulement.
- Videaux : 40 doutes de videau portent une forme. Familles (≥ 2 membres) au seuil 8 % : Back
  Checker 3 (p. 128, 173, 207 : « 2 » blanc sur carré noir en bas, contrôlés à l'œil, tous 2) ;
  Magriel 1976 4 + 2 et Magriel/Roberts 2 : les « videaux » sont des lettres X/O de pions sortis
  prises pour un carré (faux videau) — une personne n'y corrige pas le videau, donc aucune règle
  ne naît ; aucun rejeu n'y change une entrée.
- Simulation d'une correction par famille (Back Checker, la seule où le videau est réellement à
  corriger) : 2 entrées réparées, **0 dégradée** (contrôle à l'œil), 2 corrections évitées pour 1
  geste (F) ; les 7 autres « 2 » pâles de BCS sont seuls de leur forme (marque abîmée, aspect 6 à
  11) et ne se regroupent pas.
- Marge : sur les 704 videaux lus sans doute (13 livres), aucune paire de valeurs différentes n'a
  la même forme, même au seuil 14 % (20 cases) ; distance minimale entre valeurs différentes d'un
  même livre : 43 cases (64 contre 2, BCS). Au seuil 14 % les familles économiseraient 15
  corrections au lieu de 7, mais le corpus n'a presque que des 64 et des 2 : la séparation 2/4/8
  n'est pas mesurée, d'où le seuil gardé à 8 %.
- Bilan : la mécanique est sûre (0 dégradée) et le rendement sur le réglage est faible, comme la
  mesure 2 le laissait prévoir (« les erreurs ne forment pas de famille ») ; elle vaut pour un livre
  qui répète une marque mal lue.

Branche `feat/doc-lettres` (2026-11-29, non fusionnée) : piles chiffrées et pions en lettres.

Piles chiffrées — constat à l'œil : des livres de réglage en dessinent bien. Back Checker
Strategy p. 85 (pointe 13, cinquième pion noir marqué « 7 » en clair) et p. 116 (« 6 ») ; le
lecteur ne les détecte pas (0 figure sur les 13 livres). Cause vue : le pion chiffré est le
dernier d'une pile noire comptée par sa longueur ; son contour est propre mais l'arête qui le
sépare du pion d'en dessous manque, et le critère de la couronne (≤ 0,1 d'arêtes entre 0,68 et
0,78 du rayon) échoue sur le « 7 » dont la jambe y entre (0,12). Lus seuls, sur ces deux pages,
p. 116 est détectée ; dans la lecture du livre entier (géométrie apprise sur toutes les pages)
aucune des deux. Essai (couronne ≤ 0,18 et recherche sur le dernier pion d'une pile de trois ou
plus) : BCS toujours 0 dans la lecture du livre, Masterclass 4 fausses figures (p. 54, 58, 172,
215 : départ d'une flèche de coup dans le pion du haut, vu à l'œil) et 2 sûres perdues. Essai
retiré : le détecteur reste défaillant, écart ouvert (piste : distinguer une flèche d'un chiffre
par la forme, ou lire le chiffre avec les gabarits du document comme le videau clair).

Pions en lettres (`letters.go`, `xo.bin` : capitales X et O des dix polices libres, étirées à
leur carré, générées par `TestGenerateWords`, reproductibles). Seulement dans un document sans
pion plein (`hollowAbove`, inchangé) : encre grasse (45 % de l'encre au papier, ouverture 3 × 3
qui efface les contours fins des pointes), morceaux de la taille d'une lettre, chaînés depuis la
base de la pointe ; un morceau est coupé en k lettres d'un même genre seulement si une seule
valeur de k rend chaque lettre aux proportions de son genre (apprises sur les lettres seules du
document, ± 25 %) et lue comme ce genre (corrélation ≥ 0,35, avance ≥ 0,30 sur l'autre, trou
pour le O, aucun pour le X). Chaque lettre devient un disque de la classe de son genre ; le reste
du jugement est celui des autres livres. Une colonne non lue : doute nommé « letters drawn there
are not read as X or O » et le diagramme reste incertain.

Mesure `TestMeasureContextOnPages`, réglage seul, 18 livres du tirage, contre main c89104f2a :
- Magriel 1976 : incertaines 425 → 375, à vérifier 0 → 50, complètes (15 + 15) 0 → 5, sûres 0
  (aucun pip imprimé). Les 5 complètes contrôlées à l'œil (p. 55, 56, 71, 79, 276) : plateaux
  justes pointe par pointe. Les 45 autres « à vérifier » portent un camp à moins de quinze
  (pions sortis supposés, doute nommé), non contrôlées une à une.
- Magriel/Roberts : 441 incertaines avant comme après (chaque diagramme garde au moins une
  colonne non lue ; lettres plus petites et plus serrées, non reprises).
- Robertie, Back Checker, Endgame, OC 2017, Boot Camp, Masterclass, Bagai, Olsen, OC 2019,
  Jacoby, Woolsey : identiques diagramme par diagramme ; Deep Cube 1-3 et FT ×2 : aucun
  diagramme par ce lecteur, avant comme après. Aucune sûre perdue, aucune gagnée, 0 faux.
Écarts : lettres sur la barre et pions sortis dessinés en lettres hors du plateau peu lus ; taux
de lecture faible (beaucoup de colonnes nommées) ; autres lettres que X et O non lues.

Suite de l'ancienne reprise ci-dessous (2026-11-30, date erronée, écrite le 2026-11-26).

### Reprise précédente

État de `main` (poussé), tout fusionné, aucune branche ni worktree en attente : tranches 1 à
4 — Relevé et import en Collection ; lecteur à glyphes (Deep Cube : 1 518 positions exactes,
contexte lu) ; lecteur de structure en Go sur images de pages et PDF scannés lus directement
(`pdf.Scan`, dépendance `golang.org/x/image` pour CCITT) ; pips lus dans le texte et dans
l'image ; documentation interne et externe à jour.

Garde-fou en place : une entrée du lecteur de structure n'est jamais « sûre » (le contexte n'est
pas lu) ; elle est « à vérifier » avec le doute « context not read », les pions confirmés par les
pips étant comptés à part (`Entry.CheckersConfirmed`, ligne « Checkers » du résumé). Motif : le
contrôle à l'œil indépendant (`~/bkgm/bancs/import-document/controle/verdicts.txt`) a trouvé 59
plateaux exacts sur 59, mais 13 des 14 positions de Kageyama sans doute portaient un videau 2
possédé non détecté. Pions confirmés par lecture directe du PDF : Trice 181 sur 189, Olsen 322
sur 332, Kageyama 146 sur 353, Mochizuki 121 sur 208, Robertie 0 sur 445 (pas de pips imprimés).
Woolsey ne se lit pas directement (JPEG 2000).

Décisions prises par l'utilisateur le 2026-11-26 :
1. Deux certitudes par entrée (pions, contexte) et défauts de document confirmés une fois :
   c'est le Relevé v2.
2. L'état « 15 + 15 sans doute », distinct de sûr, acceptable en bloc à l'import.

Relevé v2 fait (branche `feat/releve-v2`) : chaque entrée porte `checkers` (sure, to-verify,
uncertain), `complete` (15 + 15 sans doute, sans recoupement) et `context` (read, default,
to-verify, uncertain) ; l'en-tête porte `defaults` (fin de l'XGID après le plateau, description,
`confirmed`). L'état n'est plus écrit : `Releve.StateOf` le dérive — sûr seulement si les pions
sont sûrs et le contexte certifié (lu, ou sous défaut confirmé). Le lecteur de structure écrit
le défaut « videau centré, pas de dés, joueur du bas, money », non confirmé ; un videau ou des
dés dessinés mettent le contexte à vérifier, que la confirmation ne lève pas. `document import
--accept-complete` (et `acceptComplete` du démon, 4e argument de `ImportDocumentReleve`)
accepte en bloc les entrées complètes au contexte certifié et au sens de jeu certain ; le
sens supposé faute de pips est un défaut du document à part (`defaults.direction`), confirmé
par son propre `confirmed` ; le reste est refusé sans `--force`. Un relevé v1 se lit encore (`Upgrade` : sûre → pions sûrs et contexte lu ; entrée
de scan → défaut non confirmé ; autre → contexte à vérifier) ; `analyze` écrit la v2.

Contexte porté (branche `feat/document-contexte`, voir « Contexte en Go » plus bas) : le lecteur
de structure lit videau, dés, trait et bandeau de score, ne déclare « lu » que recoupé et nomme
le reste ; 0 contexte lu faux, mais 0 contexte lu en tout sur les échantillons (aucun livre ne
recoupe à la fois dés, videau et score). Suites, dans l'ordre : lire le videau inversé (64 blanc
sur noir, Mochizuki) et le « $ » de partie libre ; un défaut par document appris (score de
match d'Olsen, Deep Cube) pour que le score lu ne rende plus tout « à vérifier » ; repli assisté (encadrer un
plateau, montrer où sont les pips) ; assistant graphique (tranche 5, forme validée) ; JPEG 2000
(Woolsey ne se lit pas directement) ; mesure finale sur la réserve, jamais ouverte, avec deux
pages web et deux documents choisis par l'utilisateur ; EPUB, DOCX, HTML.

Écarts connus, non corrigés : un import refusé crée le fichier de base s'il n'existait pas ;
l'ADR-0117 promet des vignettes redessinées, pas encore codées ; le GUI ne remonte pas les pages
passées par `pdf.Scan` ; `pkg/blunderdb/transcript` échoue sur `main` (cycle d'import dans un
test), hors de ce chantier.

Push : l'utilisateur a demandé de pousser à la fin si tout est propre et concluant. `main` porte
aussi les commits non poussés d'une autre session (cartes, ordonnanceur) : le lui rappeler.

Banc : `~/bkgm/bancs/import-document/` (git local, `JOURNAL.md` avec sa propre Reprise). Tous les
échantillons de mesure des sept livres de développement sont consommés. Réserve intacte : Bagai,
Jacoby, les deux Magriel, Kageyama « Back Checker » et « Opening Concepts », l'EPUB, le livre FT.

Branche `feat/doc-legende` (#1047, 2026-12-03) : trait et dés lus dans la légende.
- Trait : la couleur nommée par la légende (« Black to play ») devient le trait lu quand la
  numérotation imprimée autour du diagramme, lue pour lui seul (`numberedCorner` : couche texte,
  sinon glyphes comptés, `onesCorner` extrait du vote du document), place le point 1 au jan du
  joueur nommé (sa rangée, côté du jan du document) : convention de la numérotation pour le
  joueur au trait. Le second indice recoupe la correspondance couleur → camp, qui dépend des
  classes et du sens lus. Numérotation de l'autre joueur : doute nommé ; aucune : doute inchangé.
  Validation de la convention sur les diagrammes à dés dessinés (trait lu sans la légende) :
  124/125 concordent (BCS 17/18, Endgame 26/26, OC 2017 81/81) ; le désaccord (BCS p. 126) est
  une numérotation mal lue (BR lue TR), qui laisse le doute.
- Dés : là où la légende énonce un jet (après play/plays/rolls/rolled), les deux glyphes de fin
  de ligne, en un mot ou deux (« 1 1 » espacé par une police à empattements), point final
  écarté (`isStop`, glyphe trop gros pour une marque à 144 dpi), sont lus parmi les faces 1 à 6
  dont les trous concordent (`rollFigure`) : un 8 ne fait plus barrage à un 3. Le jet reste une
  seule source (doute nommé, XGID pré-rempli) : aucun recoupement disponible dans ces livres.
- Essais écartés : six polices libres de plus dans les gabarits (P052, Bookman, Nimbus Roman,
  DejaVu Serif) n'apportent presque rien sur Robertie ; faces apprises sur le document (moyenne
  des glyphes lus sûrement) : apprentissage déséquilibré (une face apprise, sa voisine non), des
  6-5 justes perdus, risque de faux, retiré.
Mesure `TestMeasureContextOnPages`, réglage seul, 18 PDF, contre main 69eb9ffb0, banc
`~/bkgm/bancs/import-document/mesure/legende-1047/` : aucun diagramme perdu ni gagné, aucune sûre
perdue ni changée, aucun état d'entrée changé. Robertie : trait lu 0 → 225, doutes trait 205 → 7,
jets nommés 70 → 133, jets non lus 135 → 99 (doutes dés 206 → 233 : des légendes « 1 1 »
n'étaient pas reconnues du tout). Bagai : jets nommés 8 → 15, non lus 19 → 12. Les 16 autres
PDF : identiques. Doutes trait au total 611 → 413. Contrôle à l'œil : 12 jets Robertie tirés au
hasard et les 7 jets Bagai neufs, tous justes ; les 22 diagrammes de Robertie p. 20-23 (trait et
jets) justes. Écarts : Bagai (27 doutes trait) ne gagne rien, sa numérotation n'est lue sur aucun
diagramme (`labelDigits`, `locate.go`, chantier de la détection) ; FT (263) n'a pas de légende
(le trait n'est que dans la prose) ; « cube owned » (114) hors légende ; Robertie 99 et Bagai 12
jets non lus (2, 3 et 5 de leurs polices mal reconnus) ; aucune sûre gagnée (Robertie sans pips,
jets d'une seule source).

## Synthèse

- But : lire toutes les positions d'un livre, d'un article ou d'une page web que l'utilisateur
  fournit, et les ranger dans l'ordre du document dans une Collection dédiée.
- Un diagramme de livre est un dessin, pas un plateau filmé : un style par livre. Le lecteur est
  `capture` (thèmes, Go pur, sans modèle appris) étendu, pas le lecteur N1 de la vidéo.
- L'exactitude ne vient pas du lecteur seul mais des recoupements que le livre imprime : pips,
  15 pions par camp, légende, coup de la solution.
- Seules les positions entrent en base. Aucune image, aucune capture, aucune prose de l'auteur.

## 1. Ce que contient le corpus

Sondage de la page 60 de huit livres (`pdftotext`, `pdffonts`, `pdfimages`, rendu à 60 dpi).

| Famille | Livres | Lecture |
|---|---|---|
| Police de plateau (texte) | Deep Cube 1-3 (Norberg), 1 546 pages | Décodage des glyphes ; le texte donne aussi score, longueur du match, pips, analyse XG |
| Diagramme d'imprimerie scanné | Robertie 501, Trice, Woolsey, Magriel, Bagai, Jacoby | Thème par livre ; biais, ombre de reliure, double page |
| Capture de logiciel imprimée | Olsen, Mochizuki, Kageyama | Thème XG ou Galaxy |

Sans couche texte : Robertie 501, Bagai, Jacoby, un Kageyama (Opening Concepts, édition
Z-Library). Couche texte mauvaise : Olsen. Le décodage de la police XG est à prouver (tranche 0).

## 2. Règles

1. **Seules les positions entrent en base** : position, dés, videau, score, trait, et la
   référence dans le document (page, libellé comme « Problem 191 »). Aucune image n'est stockée,
   ni en base ni dans le relevé : le relevé garde la page et le rectangle du diagramme, les
   vignettes de vérification sont redessinées depuis le fichier d'origine.
2. **La prose de l'auteur n'est pas importée** : une Collection exportée ou partagée
   l'emporterait.
3. **L'origine de chaque position est gardée.** La description de la Collection porte le
   titre, l'auteur et l'édition du document (ou son URL) ; chaque position porte sa référence
   (page, libellé) en commentaire, pour rester lisible hors de la Collection. Le support exact
   (description, commentaire, champ dédié) se tranche à la tranche 1.
4. **L'analyse n'écrit rien en base.** Elle produit un relevé ; seul l'import du relevé écrit, par
   `SaveIndividualPosition`.
5. **Trois états** (ADR-0108 règle 5) : sûr, à vérifier, incertain. Une position n'est sûre que si
   un recoupement indépendant du lecteur la confirme. Dans le doute, à vérifier.
6. **Le document vient de l'utilisateur** : un fichier local ou une URL qu'il donne. Une URL est
   une page, sans exploration du site. Aucune source n'est nommée ni suggérée.

## 2 bis. Robustesse : un document jamais rencontré

Exigence de l'utilisateur (2026-11-25) : l'outil doit avoir de bonnes chances de marcher sur un
document qu'il n'a pas vu. Un thème par livre n'y répond pas. Conséquences :

1. **Le lecteur cherche la structure, pas un style.** Ce que tout diagramme partage : deux rangées
   de douze pointes alternées, coupées par une barre ; des pions qui sont des disques de deux
   classes, empilés depuis la base d'une pointe. Couleurs, épaisseurs, hachures, sens et
   numérotation ne sont pas supposés.
2. **Le style s'apprend du document lui-même, sans intervention.** Un livre dessine tous ses
   diagrammes de la même façon : la géométrie, les deux classes de pions et l'emplacement des pips
   s'estiment sur l'ensemble des pages puis s'appliquent à chacune. Rien n'est appris ni gardé
   d'un document à l'autre.
3. **Les recoupements ne dépendent d'aucun style** (§3) : ce sont eux qui disent, sur un livre
   inconnu, si la lecture tient. Un style mal compris donne des positions « à vérifier », jamais
   des positions fausses déclarées sûres.
4. **Repli assisté quand le style échappe** : l'utilisateur clique les coins d'un diagramme et
   désigne un pion de chaque camp ; ce profil vaut pour tout le document. L'outil reste utilisable,
   il coûte seulement plus de gestes.
5. **La robustesse se mesure sur une réserve.** Livres de développement : Deep Cube, Robertie 501,
   Trice, Woolsey, Olsen, Mochizuki, Kageyama (Endgame). Réserve, à ne pas ouvrir avant la mesure :
   Bagai, Jacoby, Magriel, Kageyama (Back Checker), l'EPUB, le livre FT, plus deux pages web et
   deux documents que l'utilisateur choisira le jour de la mesure. Critères fixés avant : aucune
   position fausse parmi les sûres ; taux de sûres ; gestes de l'utilisateur pour 100 positions.
   Une réserve ouverte est consommée : la mesure suivante en demande une neuve.

### Replis quand la lecture seule ne suffit pas (demande de l'utilisateur, 2026-11-26)

Trois leviers, du moins coûteux au plus coûteux pour l'utilisateur :

1. **Retrouver l'information autrement.** Une pile douteuse est d'abord détectée et nommée
   (jointive, chiffrée, plafonnée, pâlie). Sa hauteur se cherche alors par une autre voie : sa
   longueur le long de la pointe ; les pips imprimés et le compte de 15, deux équations
   indépendantes ; le coup cité dans la légende ou la solution ; le diagramme voisin, quand un
   livre de référence enchaîne des variantes à un pion près. Une voie qui a servi à déduire ne
   sert plus à vérifier.
2. **Calibration optionnelle, une fois par document.** Gestes simples sur un seul diagramme :
   les coins ; un pion de chaque camp ; le nombre de pions d'une pile haute (donne le pas
   d'empilement) ; un exemple de pile chiffrée et son chiffre ; le sens de jeu ; où sont les pips
   et le videau. Jamais exigée : proposée quand le rendement de l'analyse automatique est bas.
3. **Vérifier par familles, pas une à une.** Les positions à vérifier sont groupées par cause
   (même doute, même forme). L'utilisateur en vérifie quelques-unes par famille :
   - une correction devient une règle rejouée sur toute la famille (« ce signe est un 6 » relit
     toutes les piles portant ce signe) ;
   - si les k premières sont justes, le reste de la famille peut être accepté en bloc, sous un
     état distinct, « validé par échantillon », visible et réversible. Zéro erreur sur k tirages
     borne le taux d'erreur à environ 3/k : c'est une confiance statistique, pas une preuve, et
     l'état ne se confond jamais avec « sûr » ni « vérifié ».
   À mesurer avant de l'offrir : les erreurs se regroupent-elles vraiment par famille, et une
   famille jugée bonne sur un échantillon l'est-elle en entier.

Les thèmes de `capture` restent la voie des captures de logiciels connus (XG, Galaxy). Le lecteur
de structure est un second lecteur, qui rend le même `capture.Reading`.

## 3. Recoupements

- Pips imprimés à côté du diagramme (Trice, Woolsey, XG).
- 15 pions par camp ; barre et pions sortis cohérents.
- Légende : trait et dés (« Black to play 62 »).
- Solution : le coup cité est légal pour la position et les dés.
- Jamais l'équité ni l'avis du moteur (ADR-0108 règle 4).

## 4. Objets

- **Relevé** : fichier texte (JSON) relisible. En-tête : empreinte du fichier source, profil.
  Par entrée : page, rang, chapitre, libellé, position, dés, videau, score, trait, état, doutes
  (`capture.Doubt`), rectangle du diagramme, vérifié ou non. Il porte l'avancement de la
  vérification : un livre se traite en plusieurs séances.
- **Profil du document**, fixé sur le premier diagramme : sens du plateau (jan à gauche ou à
  droite), couleur du joueur du bas, emplacement des pips et du videau, numérotation imprimée.
- **Collection** au nom du document, dans l'ordre de lecture (page, colonne, haut en bas). Les
  chapitres viennent des signets du PDF. Une position répétée dans le livre a un seul hash : à
  trancher à la tranche 1 (une seule appartenance, première occurrence).

## 5. Parcours

1. Déposer un fichier ou coller une URL ouvre l'assistant.
2. Confirmer le profil sur le premier diagramme.
3. Analyse en fond ; trois compteurs cliquables (sûr, à vérifier, incertain).
4. Planche-contact : vignette d'origine à côté du plateau redessiné dans le même sens ; doutes
   entourés ; une touche valide, une autre ouvre EDIT.
5. Import, ouverture de la Collection.

### Forme dans l'interface (validée par l'utilisateur, 2026-11-26) — cible de la tranche 5

Ni bouton dédié ni panneau permanent : l'usage est occasionnel.

- **Entrée** : le geste d'import existant. Un document déposé sur la fenêtre ou choisi par le
  bouton d'import ouvre l'assistant au lieu d'importer directement ; une URL collée suivra le
  même chemin quand les pages web seront lues. Plus une commande du mode commande.
- **Assistant** : une modale temporaire, sur le modèle des modales existantes
  (`ContactSheetModal`, `JobsModal`). Trois moments : profil du document (avec la calibration
  optionnelle si l'analyse rend peu) ; analyse en fond et trois compteurs cliquables ; planche de
  vérification par familles, puis import.
- **Reprise** : tant qu'un relevé est en cours, un compteur cliquable dans la barre d'état
  (« Relevé : 37 à vérifier ») rouvre l'assistant où il a été laissé. Absent sinon.
- **Résultat** : une Collection ordinaire ; l'outil n'a plus d'existence propre après l'import.

À vérifier à la tranche 5 : l'analyse en fond par l'ordonnanceur de calculs (ADR-0115) ; où vit
le relevé en cours — à côté du document plutôt qu'en base (§2 règle 4), avec une mémoire du
poste pour le retrouver, jamais exportée (ADR-0007).

## 6. Intégration

- Paquet neuf `pkg/blunderdb/document` : extraction (pages, images, texte), découpe des
  diagrammes, appel de `capture`, recoupements, relevé. Méthodes sur `Database` (parité).
- CLI : `document analyze <fichier|url> -o releve.json` ; `document import releve.json
  --collection …`, qui refuse une entrée non sûre et non vérifiée sauf `--force`.
- Serveur et MCP : import du relevé seulement en v1 ; pas d'analyse de PDF sur le daemon.
- EPUB, DOCX, HTML : conteneurs d'images et de texte, Go pur. `.doc` binaire : à convertir avant.
- Rendu des pages PDF (décision de l'utilisateur, 2026-11-25) : pdf.js dans la webview pour le
  GUI ; pour le CLI, un rasteriseur externe détecté (ADR-0004) ou un dossier d'images. pdf.js sous
  WebKitGTK reste à vérifier.
- Pas d'OCR généraliste : la couche texte quand elle existe ; sinon lecture de chiffres seulement
  (pips, videau, dés de la légende).
- ADR-0117 : la lecture d'un document est une reconnaissance absolue vérifiée par
  recoupement, en écart à ADR-0108 règles 2 et 3. Accepté dans son principe par l'utilisateur.

## 7. Tranches

| # | Tranche | Mesure |
|---|---|---|
| 0 | Hors dépôt : décoder la police XG de Deep Cube ; vérité exacte ; rasteriser ces pages et mesurer `capture` contre elle | zéro position fausse parmi les sûres ; taux de sûres |
| 1 | Format du relevé, import en Collection, CLI, doc | contrat de stockage, parité |
| 2 | Lecteur à glyphes (Deep Cube en entier) | pips du texte = pips de la position, toutes pages |
| 3 | Lecteur de structure (§2 bis) : redressement, double page, localisation, profil estimé sur le document, comptage par pointe | pips imprimés de Trice et Woolsey ; puis la réserve, en un seul passage |
| 3b | Repli assisté : coins et un pion par camp, profil pour tout le document | gestes pour 100 positions sur un livre où 3 échoue |
| 4 | Lecture des chiffres | même corpus |
| 5 | Assistant GUI : profil, planche-contact, reprise | e2e |
| 6 | HTML et URL, EPUB, DOCX, thèmes XG et Galaxy imprimés | par source |

Premier périmètre : Deep Cube, puis Robertie 501 et Woolsey.

## Résultats

### Tranche 0 (2026-11-26) — banc `~/bkgm/bancs/import-document/`, `JOURNAL.md`

Seuls Deep Cube 1-3 ont été ouverts. La réserve est intacte.

- **Police décodée** : 1 518 pages à diagramme, 1 518 sûres (15 pions par camp, pips calculés =
  pips imprimés des deux côtés). Contrôle à l'œil : 33 pages au hasard et 14 cas rares, toutes
  concordantes. 1 491 positions distinctes. `pdftotext -layout` n'est pas fiable (lignes tracées
  par morceaux) : il faut lire le flux de contenu avec la position de chaque glyphe. Non prouvé,
  faute d'occurrence : pile de plus de 9, barre de plus de 3, videau chez Player 2, dés.
- **`capture` tel quel** (210 pages, 150 et 300 dpi) : 0 exacte, 0 fausse sans doute. Mais il ne
  refuse pas : il prend le tableau d'analyse gris pour un plateau (fit 0,66-0,72, `MinFit` 0,6)
  et rend 13 à 20 doutes. Sur le diagramme découpé : refus. À corriger avant de le brancher sur
  des pages entières.
- **Prototype de lecteur de structure** (`scripts/structure.py`, 150 dpi, un profil par volume) :
  1 421 sûres (93,6 %), toutes exactes ; 97 à vérifier, dont 3 fausses (deux piles chiffrées dans
  le même camp) ; 0 refus. 300 dpi : identique. 100 dpi : presque tout faux mais « à vérifier »,
  aucune sûre fausse — résolution minimale de rendu : 150 dpi.
- **Encore propre à Deep Cube dans le prototype** : pips lus dans le texte, cadre de traits
  pleins, cases, rayon et pas fixés à la main, seuils d'un rendu vectoriel net, pas de lecture des
  chiffres, des pions sortis ni du videau. Jamais essayé hors de Deep Cube.

Suites : le lecteur à glyphes est la voie de Deep Cube (tranche 2) ; le lecteur de structure se
généralise d'abord sur les livres de développement scannés (tranche 3), la réserve restant
fermée.

### Tranches 1 et 2 (2026-11-26) — fusionnées

- Tranche 1 : paquet `pkg/blunderdb/document`, Relevé (position en XGID), import en Collection
  dans l'ordre du document, `document check|import`, route `/v1/documents.importReleve`,
  ADR-0117. Origine sans changement de schéma : description de la Collection, et un commentaire
  par position (« Titre — p. 3, Problème 1 »), réécrit et jamais doublé.
- Tranche 2 : `document analyze` pour les PDF en police de plateau XG ; lecteur PDF minimal en
  bibliothèque standard (`document/pdf`, borné, fuzzé), aucune dépendance. `TestMeasureDeepCube`
  relancé sur `main` : 1 518 diagrammes, 1 518 sûrs, 1 518 identiques à la vérité, environ 1 s par
  volume. Deep Cube n'a ni signets ni libellés : chapitre et libellé y restent vides.

### Lecteur de structure sur scans (2026-11-26) — banc, `JOURNAL.md` D0-D6

Un seul code, aucune valeur par livre, sur Trice, Woolsey et Robertie 501. Échantillon de mesure
tiré avant le développement, passé une fois, vérifié à l'œil diagramme par diagramme (consommé).

| Livre | Présents | Trouvés | Sûres | Sûres fausses | À vérifier exactes / fausses |
|---|---|---|---|---|---|
| Trice | 43 | 43 | 27 | 0 | 10 / 5 (+ 1 incertaine fausse) |
| Woolsey | 41 | 40 | 16 | 0 | 18 / 6 |
| Robertie (sans pips) | 36 | 33 | — | — | 26 / 7 |
| Deep Cube (non-régression) | 1 518 | 1 518 | 1 420 | 0 | 0 / 97 (+ 1 incertaine) |

- Sûreté : aucune sûre fausse. C'est la concordance des pips qui protège, pas la lecture.
- Rendement insuffisant : environ la moitié de sûres sur un scan propre. Causes des 18 lectures
  fausses : pile noire jointive comptée trop courte (7), pile chiffrée (4), pion pâli ou collé au
  cadre (3), pile de plus de 6 plafonnée (2), piles haut et bas qui se touchent (2), barre (1).
- Sans pips imprimés (Robertie), rien n'est sûr : 79 % d'exactes. Les lectures à 15 + 15 pions
  sans doute sont toutes exactes (84 sur 84, trois livres) : confiance intermédiaire plausible,
  à confirmer sur une mesure neuve avant d'en faire un état.
- Localisation : 116 trouvés sur 120, aucun faux positif, ordre de lecture correct.
- Chiffres par gabarits appris sur la numérotation : échec sur Trice (hachures lues comme « 1 »).
- Non lus : pions sortis, videau, chiffre d'une pile. Le sens de jeu sans pips est une
  supposition à faire confirmer. Un cadre sans traits continus serait rejeté en bloc : le repli
  assisté (§2 bis.4) reste nécessaire.

Suite : le compte des piles (jointives, chiffrées, hautes) avant tout portage en Go ; nouvel
échantillon de mesure ; la réserve reste fermée.

### Compte des piles et mesure 2 (2026-11-27) — banc, `JOURNAL.md` D7-D9

Échantillon neuf tiré avant le développement (graine 20261127), code gelé, un passage, 131
diagrammes vérifiés à l'œil. Les deux échantillons sont maintenant consommés.

| Livre | Trouvés | Sûres | Sûres fausses | À vérifier exactes / fausses | Exactes |
|---|---|---|---|---|---|
| Trice | 46 / 46 | 36 (78 %, avant 63 %) | 0 | 9 / 1 | 45 / 46 |
| Woolsey | 42 / 43 | 20 (48 %, avant 40 %) | 0 | 21 / 1 | 41 / 42 |
| Robertie (sans pips) | 43 / 43 | — | — | 36 / 7 | 36 / 43 |
| Deep Cube rasterisé | 1 518 | 1 498 (avant 1 420) | 0 | 9 / 10 | — |

- Parmi les diagrammes qui impriment leurs pips : 36 sûres sur 38 (Trice), 20 sur 21 (Woolsey).
  Le rendement est désormais limité par l'absence de pips (la moitié des diagrammes de Woolsey,
  tout Robertie), plus que par la lecture.
- Changements : pile sombre comptée par sa longueur ; colonne entière partagée au changement de
  classe ; pips employés comme contrainte pour une seule pile ambiguë, la position n'étant sûre
  que si le camp atteint alors 15 pions (seconde équation, indépendante des pips). Deux piles
  ambiguës dans un camp ne sont jamais résolues.
- Lectures à 15 + 15 pions sans doute : 92 sur 92 exactes à la mesure 2, 95 sur 95 sur
  l'ancien échantillon relu, 1 576 sur 1 577 concordantes avec les pips en développement
  (l'exception est une coquille du livre). Toutes les lectures fausses ont un camp à moins de 15.
- Erreurs restantes (10) : pion clair pâle, coupé, collé au cadre ou sous une numérotation (6),
  pion sombre taché (2), deux piles chiffrées dans un camp (1) ; un diagramme non localisé.
- Replis (§2 bis) : la calibration par document ne rapporte rien (aucune erreur ne vient du pas
  d'empilement ni du sens de jeu ; estimé, non rejoué) ; le diagramme voisin non plus (les séries
  de variantes n'ont pas de pips). La vérification par familles tient pour une seule famille :
  « 15 + 15 sans doute », entièrement juste (174 sur 174). Les erreurs ne forment pas de famille
  qu'une correction rejouée réparerait.
- Erratum : deux verdicts à l'œil de la première mesure étaient faux (Robertie, pile de 7 jugée
  6) ; la vérité à l'œil n'est pas infaillible sur les piles hautes.

Décision ouverte, à l'utilisateur : faire de « 15 + 15 sans doute » un état intermédiaire
(compte complet), distinct de sûr, acceptable en bloc après échantillon. Ne vaut pas pour une fin
de partie avec pions sortis.

### Épreuve à l'aveugle sur trois styles jamais vus (2026-11-28) — banc, `JOURNAL.md` E1-E3

Code gelé, 25 pages à diagramme tirées au hasard par livre, un passage, vérité à l'œil.

| Livre | Présents | Trouvés | Sûres | Sûres fausses | À vérifier exactes / fausses |
|---|---|---|---|---|---|
| Olsen | 25 | 25 | 25 | 0 | 0 / 0 |
| Mochizuki | 27 | 5 | 0 | 0 | 3 / 1 (+ 1 incertaine fausse) |
| Kageyama (Endgame) | 51 | 51 | 0 | 0 | 49 / 1 (+ 1 incertaine fausse) |

- La sûreté a tenu sur trois livres neufs. Les deux échecs sont de rendement, pas de justesse :
  un cadre inédit non localisé (Mochizuki : cadre extérieur portant videau et sortie, une boîte
  par moitié) ; des pips imprimés ailleurs que là où on les cherche (Kageyama : dans la rangée de
  numérotation, au droit de la barre) ou dessinés dans l'image sans couche texte (Mochizuki).
- Corrigé ensuite, sans valeur par livre, mais découvert sur ces livres : Kageyama 0 → 80 sûres
  sur le livre ; Mochizuki 5 → 24 trouvés sur 27 ; demi-plateau signalé comme doute ; videau et
  dés détectés par leur forme, valeur non lue. Non-régressions tenues (Deep Cube 1 498 sûres,
  0 fausse ; Trice, Woolsey, Robertie inchangés).
- « 15 + 15 sans doute » : 48 exactes sur 48 ici.
- Leçon pour la calibration (§2 bis, Replis) : les deux gestes qui auraient débloqué ces livres
  sont « encadrer un plateau » et « montrer où sont les pips », pas le pas d'empilement.
- Il ne reste aucun livre de développement neuf : la prochaine mesure consomme la réserve.

Avant d'ouvrir la réserve : lire les chiffres dans l'image (pips, videau) ; le repli assisté ;
la décision sur l'état « 15 + 15 sans doute ».

Portage en Go : entrées = image de page en gris (150 à 300 dpi) et couche texte positionnée si
elle existe ; opérations en boucles simples, aucune bibliothèque d'image. Hors Go aujourd'hui : le
rendu de page (pour un scan, composer les images de la page : JPEG en bibliothèque standard,
CCITT G4 par `golang.org/x/image/ccitt`, rien pour JBIG2) et le texte OCR invisible positionné.

### Nombres lus dans l'image (2026-11-29) — banc, `JOURNAL.md` E4

Lecteur de pips imprimés sans couche texte : glyphes isolés hors du champ, gabarits (numérotation
du diagramme, petite police embarquée de 80 gabarits 20 × 20, auto-apprentissage sur le
document), nombre rendu seulement si tous ses chiffres sont lus ; emplacement des pips appris par
vote sur le livre. Aucune lecture de chiffre n'est choisie d'après les pips calculés.

| Livre | Pips présents | Lus justes | Abstentions | Lus faux |
|---|---|---|---|---|
| Trice | 344 | 326 | 17 | 1 |
| Woolsey | 188 | 179 | 9 | 0 |
| Kageyama | 353 | 217 | 136 | 0 |
| Olsen | 542 | 457 | 85 | 0 |
| Mochizuki | 299 | 238 | 61 | 0 |

- Mochizuki : 0 → 83 sûres par l'image seule. Vérifié à l'œil : 30 sur 30 (Mochizuki), 30 sur 30
  (Olsen). Jamais une sûre par l'image ne contredit une sûre par le texte.
- Texte et image se complètent : l'image rattrape les pips que l'OCR du livre a perdus ou faussés
  (36 sûres de plus chez Trice, 33 chez Kageyama), le texte ceux que l'image n'ose pas lire. Le
  produit doit prendre les deux sources ; si elles se contredisent, à vérifier.
- Une sûre fausse exigerait un plateau mal lu, un nombre mal lu et un écart qui tombe juste des
  deux côtés : de l'ordre de quelques millionièmes par diagramme (estimé, erreurs supposées
  indépendantes).
- Restes : valeur du videau non lue ; chiffres tramés de Kageyama (8/9, 5/6) ; mise en page
  variable d'Olsen. `lire.py`, `plateau.py`, `localise.py` inchangés ; `releve.py` identique sans
  les deux variables nouvelles.

### Tranche 3 (2026-11-29) — fusionnée : lecteur de structure en Go

`pkg/blunderdb/document/structure`, bibliothèque standard seule, sans modèle appris ;
`document analyze` accepte un dossier d'images de pages ou une image. Mesure contre le prototype
(`TestMeasureStructure`, sauté sans variables d'environnement) :

| Livre | Diagrammes | Même plateau | Sûres prototype | Sûres Go |
|---|---|---|---|---|
| Deep Cube rasterisé | 1 518 | — | 1 498 | 1 312 sûres ; 1 489 confirmées par les pips, 0 fausse |
| Trice | 189 | 189 | 146 | 132 |
| Woolsey | 161 | 159 | 91 | 91 |
| Robertie | 445 | 442 | 0 | 0 |
| Olsen | 333 | 333 | 315 | 315 |
| Kageyama (Endgame) | 352 | 344 | 80 | 26 |
| Mochizuki | 218 | 205 | 0 | 0 |

- Les sûres en moins viennent d'une règle plus stricte que celle du prototype : un videau possédé
  ou des dés dessinés sont un doute, puisque leur valeur n'est pas lue.
- Quatre diagrammes de Kageyama sont sûrs en Go et pas dans le prototype : lecture Go juste dans
  les quatre (le prototype voyait un pion sur une pointe vide), l'un recompté par l'orchestrateur.
- 0,2 à 0,8 s par page, 1,5 s sur de très grandes pages.

Limites à lever avant que la lecture d'images serve vraiment :
1. Une image n'a pas de couche texte : depuis le CLI, aucune entrée lue sur image n'est sûre
   aujourd'hui. Il faut porter la lecture des nombres dans l'image (E4) et lire les PDF scannés
   (images de page et texte OCR invisible).
2. **« Sûr » ne certifie que les pions.** Videau, dés, trait et score ne sont pas lus : l'XGID
   écrit porte « videau centré, pas de dés, joueur du bas au trait, money ». Un videau possédé non
   détecté (détection 29 sur 41 chez Kageyama, 7 sur 25 chez Olsen) donnerait une position sûre
   au videau faux. À traiter avant tout import depuis une image : contexte par défaut confirmé
   une fois par document, détection fiable du videau et des dés, lecture de la légende.
3. Le drapeau « 15 + 15 sans doute » et les familles n'ont pas de champ dans le Relevé v1.

### Contexte : videau, dés, trait, score (2026-11-30) — banc, `JOURNAL.md` F

Échantillon de 30 diagrammes par livre scanné, tiré et vérifié à l'œil avant développement, un
passage (consommé) ; Deep Cube sur sa vérité (1 518).

- Chaque livre donne le contexte à sa façon : bandeau texte (Deep Cube, Olsen), dés dessinés dont
  la couleur donne le trait (Kageyama, Mochizuki), légende imprimée dans l'image sans couche
  texte (Robertie), prose (Trice), ou rien (Woolsey).
- **Videau** : une valeur lue n'est jamais fausse (0 sur les sept livres) et aucun videau n'est
  inventé. Mais un videau dessiné n'est pas vu 26 fois sur 175 (Kageyama 15 sur 25, Robertie 8
  sur 30). « Pas de videau trouvé » ne vaut donc jamais « centré ».
- **Dés dessinés** : Mochizuki 11 justes sur 13, 1 faux (4-6 lu 4-1) ; Kageyama 1 sur 6. Aucun dé
  inventé. Des dés lus sans seconde source restent un doute.
- **Score** : lu juste quand un bandeau l'écrit (Deep Cube, Olsen 26 sur 30, 0 faux) ; absent
  ailleurs.
- Règle proposée : un champ est sûr par deux sources concordantes, ou par une lecture cohérente
  (videau : valeur lue cohérente avec sa place) ; sinon il relève d'un **défaut du document** que
  l'utilisateur confirme une fois (« videau au milieu = centré », « joueur du bas, décision de
  videau », « money »), ou il est à vérifier.
- Rendement : aucun diagramme n'a son contexte entièrement sûr par lecture seule (3 chez
  Mochizuki). Sous défauts confirmés : tout Deep Cube, 244 sur 333 chez Olsen, 149 sur 157 chez
  Woolsey ; rien chez Trice, Robertie, Kageyama, Mochizuki, où le contexte change d'un diagramme
  à l'autre.
- Ne s'automatise pas aujourd'hui : la valeur d'un videau possédé dessiné vide (Robertie) ; une
  légende à lire en lettres ; le trait donné seulement par la prose.

Conséquence de conception : une entrée porte deux certitudes distinctes, **pions** et
**contexte**. Le contexte se vérifie d'un coup d'œil sur la planche (videau, dés, trait
redessinés à côté de la vignette) et se prête à la vérification par familles : défauts confirmés
une fois par document, puis seules les exceptions détectées (videau possédé, dés dessinés) sont
montrées. L'import refuse une entrée dont le contexte n'est ni lu, ni sous défaut confirmé, ni
vérifié.

### Contexte en Go (2026-11-30) — branche `feat/document-contexte`

`structure/context.go` (`Diagram.Context`, `readContext`, `missingCubes`). Le banc hors dépôt
n'était pas sur ce poste : vérité Deep Cube par le lecteur à glyphes, contrôle à l'œil par
planches (`TestMeasureContext`, sauté sans `BLUNDERDB_CONTEXT_PDF`/`_PAGES`/`_OUT`).

- Règles : videau lu dans son carré ou le texte (sources concordantes), cohérent avec sa place ;
  aucun videau trouvé dans un document qui en dessine (≥ 1/3 des diagrammes) = doute ; dés lus
  si le texte confirme, trait si couleur et moitié concordent ; score par le bandeau texte,
  attribué par les pips. Lu en partie hors du défaut → `to-verify`, XGID pré-rempli.

| Échantillon | Diagrammes | Videau lu | Dés comptés / lus | Trait lu | Score lu | Contexte lu |
|---|---|---|---|---|---|---|
| Deep Cube v1 p. 1-200 (vérité) | 195 | 0 | 0 | 0 | 192, 0 faux | 0 |
| Kageyama p. 20-120 | 172 | 94 (92 possédés) | 33 / 1 | 33 | 0 | 0 |
| Trice p. 20-100 | 57 | 21 (18 possédés) | 0 | 0 | 0 | 0 |
| Olsen p. 20-120 | 85 | 31 (centrés) | 0 | 0 | 69 | 0 |
| Mochizuki p. 20-120 | 68 | 2 | 48 / 1 | 48 | 0 | 0 |
| Robertie p. 20-80 | 174 | 0 | 0 | 0 | 0 | 0 |

- **Zéro contexte lu faux ; taux de contextes lus : 0 %.** Contrôles à l'œil : 16 videaux de
  Kageyama et 13 de Trice justes ; dés comptés 12/12 (Kageyama) et 12/12 (Mochizuki).
- Kageyama : 52 pions sûrs, aucun sous le défaut pur (avant la règle de document : 7, dont 4 au
  videau 2 possédé non trouvé). Sous défaut pur, vérifiés centrés : Trice 9, Mochizuki 5. Non
  lus : 64 inversé et « $ » (Mochizuki), videaux vides (Robertie), videau du Deep Cube rasterisé.

## Décisions de l'utilisateur (2026-11-25)

- Recommandations suivies : rendu PDF, premier périmètre, ADR neuf.
- Seules les positions entrent en base, pas les captures ni les images (règle 1).
- Le nom ou l'origine du document reste attaché à chaque position, en commentaire ou dans la
  description de la Collection (règle 3).
- L'ordre d'import est l'ordre d'apparition dans le document (§4).
- Robustesse sur un document jamais rencontré (§2 bis).
- 2026-11-26 : replis à prévoir si la lecture ne suffit pas — calibration optionnelle, autre voie
  pour les piles douteuses, vérification par familles (§2 bis, « Replis »).

### Contexte, suite (2026-11-29) — branche `feat/doc-contexte2`

Dés chiffrés (`printedRolls` : légende colorée, « Roll: 6-3 », « Dice: 63 », « 6-3 » seul sur sa
ligne ; lus seulement cités deux fois, trait jamais lu du texte seul), zone de dés non vide
(`emptyDiceZone`, zone apprise des dés trouvés, ≥ 3 diagrammes), légalité du coup cité
(`legalCited` : coup jouable sur la position lue, partie d'un coup permise, `/0` = off ; illégal =
doute « dice »), « $ » par gabarits des dix polices libres (`dollar.bin`, haut ET bas = partie
libre). Mesure `TestMeasureContextOnPages`, réglage seul, contre main a92145e40 (sûres) :
Robertie 0/0, Magriel/Roberts 0/0, Back Checker 86/86, Magriel 1976 0/0, Trice 152/152,
Bagai 55/55, OC 2017 0/0 (1 doute zone sur un incertain), Masterclass 93/93 (score lu 0 → 173 par
les « $ », contexte read 0 → 73, 4 coups illégaux sur des « à vérifier » : vus à l'œil p. 28 et
258, pion noir manqué sous une flèche — vrais), Endgame 12 → 11 (p. 88 corrigée par `/0`, mais 12
doutes « zone » faux sur des diagrammes sans dés, dont p. 205 sûre perdue). Aucun faux parmi les
sûres. Nouveaux jets lus vus à l'œil : Robertie p. 31 (6-5 juste), Magriel/Roberts p. 90 (5-3
juste). Reste : comprendre la marque des 12 doutes zone d'Endgame (sortie de débogage dans le
scratchpad `dbg/03.jsonl`, raison suffixée DBG), Olsen/Jacoby/Woolsey/OC 2019 après la dernière
version non remesurés.

Reprise (2026-11-29). Zone de dés : les 12 doutes faux d'Endgame étaient des morceaux de
pointes et de piles (pointe coupée par un pion, gris d'une pointe hachurée séparé par le seuil,
contour pâle d'un pion, chiffre « 6 » imprimé dans le dernier pion d'une pile). Critère général
`pointInk` : une marque dont chaque ligne tient dans le triangle d'une colonne (largeur d'une
pointe au bord, nulle à mi-champ) ou dans la pile lue sur cette colonne n'est pas un dé. Reste
p. 23 (diagramme en demi-plateau, champ mal situé, déjà « à vérifier »). « $ » d'Olsen : les trois
faux étaient des glyphes coupés par le bord du recadrage (moitié du pion de légende « ● is
Player », lettre « p » de « pip ») ; un « $ » doit désormais être à un dixième de pointe au moins
du bord du recadrage et laisser blanc au moins 30 % de sa boîte (un « $ » gras de Masterclass en
encre 62 %, une moitié de disque 79 %).

Mesure finale (réglage seul, réserve fermée), main a92145e40 → c23d456fa, sûres : Robertie 0/0,
Magriel/Roberts 0/0, Back Checker 86/86, Endgame 12/12, OC 2017 0/0, Magriel 1976 0/0, Trice
152/152, Masterclass 93/93 (score lu 0 → 173, contexte lu 0 → 73, dés lus 84 → 82 par deux coups
cités illégaux), Bagai 55/55, Olsen 200/200 (aucun changement), OC 2019 0/0, Jacoby 0/0, Woolsey
78/78. Deep Cube 1-3 et les deux FT : aucun diagramme trouvé, avant comme après. Aucune sûre
perdue, aucune position sûre changée. Entrées changées vues à l'œil : Endgame p. 48 (« 4-4 » lu
seul sur sa ligne : bruit de la couche OCR, invisible sur l'image — jet faux sur une entrée « à
vérifier », doute nommé ; à corriger : un mot de la couche texte sans encre dessous n'est pas
imprimé), OC 2017 p. 225 (flèche en tirets dans la zone de dés, entrée incertaine : doute
légitime), Masterclass p. 170 et 220 (coups cités illégaux : pions sous les flèches mal lus,
doute juste), p. 28 et 258 vus par la passe précédente.
