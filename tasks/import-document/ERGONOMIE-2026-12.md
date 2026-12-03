# Essai ergonomique de l'import de document — 2026-12-03

Application réelle construite depuis `main` (d6708fad6, `make build`), lancée sous Xvfb 1600 × 1000,
sans gestionnaire de fenêtres, `HOME`/`XDG_*` isolés, sink audio nul. Interface en anglais (langue
par défaut d'un profil neuf). Pilotage clavier/souris par `xdotool`.

Documents : uniquement des pages de réglage (`tirage.json`, extraites par `qpdf` dans des PDF
de travail, si bien que « p. 1 » dans la planche est la 1re page extraite, pas la page du livre) :

| Document | Pages du livre (réglage) | Entrées | Sûres à la lecture |
|---|---|---|---|
| Robertie 501 | 40-61 (14 p.) | 51 | 0 (10 en 15 + 15 après confirmation) |
| Deep Cube 1 | 30-52 (14 p.) | 14 | 14 (police de plateau) |
| Boot Camp (Trice) | 60-77 (14 p.) | 8 | 5 après confirmation |
| Deep Cube 2 | 90 p. à partir de 20 | lu en < 14 s | — (sert au test d'annulation) |
| Back Checker | 128, 130, 173-175, 207-209 | 12 | 0 (1 en 15 + 15) |

Captures (hors dépôt : elles montrent des diagrammes des livres) :
`~/bkgm/bancs/import-document/ergonomie-2026-12/`, noms cités entre crochets.

**Non terminé** (plafond d'appels atteint) : la correction rejouée par famille (touche F). Elle a
été préparée sur Back Checker (famille « 2 » blanc sur carré noir, p. 128/173/207) : correction
du videau écrite sur la 1re entrée du filtre « cube 2 » [48a, 48-bcs-ecrit], résultat (barre
« Replay on family ») non relu. Robertie, essayé d'abord, ne propose rien : ses videaux sont des
carrés vierges, sans marque gardée — conforme au manuel.

## Ce qui marche

- **Ctrl-I** ouvre le sélecteur commun ; un PDF y part vers l'assistant sans autre geste [07, 09].
- **Progression** : page lue / total, diagrammes trouvés, temps restant ; estimation juste à
  ±10 s sur Robertie (75 s pour 14 pages scannées) [09, 10].
- **Annulation** par Échap pendant la lecture : immédiate, « Reading cancelled. » dans la barre
  d'état, aucun relevé laissé [31-33].
- **Reprise** : rouvrir Robertie après import rouvre la planche instantanément, verdicts gardés
  (Verified 3) [40].
- **Confirmation des défauts** : un geste fait passer 10/51 (Robertie) et 7/8 (Boot Camp) entrées
  en 15 + 15 ou sûres [14, 36].
- **V / avance** : la validation passe à la suivante à traiter ; **Ctrl+A puis V** valide toute la
  liste filtrée en une écriture, avec **Undo (3) Ctrl+Z** proposé [37, 38].
- **Filtres par cause** (cube, dés, pions, pips…) avec comptes : isolent les 7 entrées « checkers »
  de Robertie en un clic [19].
- **Lecture** : sur les entrées regardées à l'œil (Robertie 151-153, Boot Camp p. 1), pions justes ;
  le doute est bien posé là où le dessin est ambigu (colonne 13/12 de Robertie [19]).
- **Correction par XGID tapé** : le plateau suit le champ (score 2-4 en 7 → « 5 away / 3 away »),
  Entrée écrit et valide [e12, e13].
- **Videau et dés** dans le plateau éditable : un clic sur le videau le donne au joueur du bas à 2,
  un clic sur les dés pose 2-1 [e123].
- **Arrivée en base** : collection nommée d'après le document, positions présentes et ouvrables
  depuis l'onglet Collections [21-23, 26, 39].

## Frictions et bugs

Gravité : **G** grave (bloque ou fait importer faux), **M** moyenne (coûte des gestes à chaque
entrée), **F** faible.

### B1 — Les pions ne s'éditent pas dans la planche (G)
Étapes : Robertie, filtre « checkers », E ; clic gauche sur une pointe vide (9), clic droit, clic
sur le haut d'une pile (12), appui-glisser-relâcher. Aucun effet, compte « 15 / 15 » inchangé
[e678, e910]. Dans le même plateau, videau et dés réagissent [e123]. La seule correction de pions
possible est de réécrire l'XGID à la main. Hypothèse non vérifiée : `fillCheckersBetween`
(`utils/boardInteractions.js`) ne trouve pas de pointe (`checkerAt` → −1) parce que la
conversion des coordonnées ignore la mise à l'échelle CSS du SVG de `PositionEditor`
(`width: 100%`), alors que le videau a sa propre boîte.

### B2 — Le champ XGID de correction s'ouvre sur « XGID=XGID=… » (M)
Étapes : n'importe quelle entrée, E [20-edition, 41]. `startEdit`
(`DocumentVerifySheet.svelte`) préfixe `XGID=` à `entry.position`, qui le porte déjà. Copier ce
champ donne un XGID invalide ; le premier geste au plateau le réécrit proprement.

### B3 — Taper vite dans le champ XGID perd des caractères (M)
Étapes : E, Ctrl+A, coller un XGID complet frappé à 12 ms par touche : le champ s'arrête à
« …:0:0: » [c-e11]. À 150 ms par touche, tout passe [e12]. Le plateau relit chaque frappe et
réémet son XGID dans le champ pendant la frappe.

### B4 — Le recadrage coupe le videau et la légende (G pour le contexte)
Robertie : l'original est recadré au cadre du plateau ; le videau, dessiné à droite hors du
cadre, n'apparaît que comme un trait [13, 16] ; la légende (« Problem 151: Should Black
double? ») qui donne le trait et la décision n'apparaît jamais. Les doutes « cube » (19) et
« player on roll » (21) ne peuvent donc pas être tranchés depuis la planche : il faut rouvrir le
PDF ailleurs. Back Checker, dont le videau est dans le cadre, se vérifie bien [46, 47].

### B5 — Un diagramme manqué est invisible et ne peut pas être ajouté (G)
Robertie p. 40-41 (1re page extraite) : six diagrammes imprimés, cinq vignettes sous « p. 1 »
[12]. Rien ne signale un manque (ni compte attendu par page, ni vignette de page), et aucun geste
ne permet d'ajouter le diagramme oublié.

### F1 — La grille G est illisible (M)
Seize paires à 1600 × 1000, chaque demi-vignette fait ~70 × 50 px : impossible d'y compter des
pions [18]. La modale reste à ~900 px de large au centre d'un écran de 1600 et la liste de
vignettes garde sa colonne pendant la grille.

### F2 — La planche demande de défiler pour chaque entrée (M)
Original et plateau redessiné sont empilés verticalement (le manuel les dit « à côté ») ; avec
l'en-tête de prose (défauts, sens de jeu, deux cases, collection : ~400 px), le plateau redessiné
et les boutons V/E/R sont sous le pli à 1000 px de haut [12, 13]. Après une action de masse, le
défilement revient en haut [38].

### F3 — Les puces de cause changent de place après chaque verdict (M)
Elles sont triées par compte : « cube 19 » passe de la 1re à la 5e place après une correction
[41, 42]. Un clic fait de mémoire tombe à côté ; j'ai ainsi coché par erreur « Accept the entries
of 15 + 15 » quand l'en-tête a bougé [20-edition, 1re prise].

### F4 — Les compteurs ne suivent pas (F)
- L'en-tête garde le bilan de lecture : « bootcamp: 8 entries (sure 5, to verify 3…) » alors que
  les puces disent To verify 0 / Verified 3 [38].
- Après confirmation du sens de jeu, chaque entrée affiche encore « direction of play » en rouge
  et la puce garde son compte (18) [14].
- Barre d'état : « 0 positions » après l'import de 3, puis 17, puis 25 positions [22, 23, sb] ;
  le message « Reading cancelled. » reste affiché pendant la lecture suivante [35].

### F5 — Rien à l'écran entre le choix du fichier et la modale (F)
2 à 4 s sans retour après « Open » [08] ; puis, page 14/14 atteinte, ~30 s de « Reading the
document… » sans temps restant ni étape nommée [11].

### F6 — Annuler perd toute la lecture (M sur un livre entier)
Échap à la page 5/14 ne garde rien ; rouvrir relit depuis la page 1 [31-35]. Sur un livre de
400 pages scannées (~35 min au rythme de Robertie), une annulation coûte tout.

### F7 — Le bilan d'import n'est pas cliquable (F)
« Collection robertie501: 3 positions added, 0 repeated » est du texte : pas de lien vers la
collection ni vers les positions ajoutées [21] ; Entrée ne ferme pas ce bilan (le focus n'y est
pas) [39].

### F8 — Les raccourcis se perdent après un clic sur un bouton (F)
Après « Confirm the defaults », V ne fait rien tant qu'on n'a pas recliqué une vignette [15, 16] ;
même chose après un clic sur une case à cocher.

### F9 — Plateau de police : cadre blanc vide à la place de l'original (F)
Deep Cube 1 : 14 sûres, chaque « original » est un rectangle blanc et la liste montre des cadres
vides [25]. Le manuel dit « pas de vignette » ; un cadre vide se lit comme un chargement raté, et
une sûre ne peut pas être contrôlée à l'œil.

### F10 — Score au plateau éditable : clic gauche sans effet en money (F)
Clic gauche sur « unlimited » : rien [e123]. Dans `applyScoreClick`, le clic gauche *diminue* le
score (plancher −1), le droit l'augmente, à l'inverse de `guide_utilisateur.rst` (« clic gauche
pour augmenter »). Pas vérifié sur le plateau principal.

### F11 — Collection : positions sans renvoi à la source (F)
La collection importée liste « 1, 2, 3 » [23] : ni page ni numéro de problème, alors que le
relevé les connaît.

## Propositions (mécanismes, classées)

1. **Pions éditables** (B1) : corriger la conversion de coordonnées de `PositionEditor` ; test
   vitest qui monte le composant à une largeur CSS ≠ 360 et clique une pointe.
2. **Recadrage élargi** (B4) : rogner sur l'emprise diagramme + marge où le lecteur a cherché
   videau, dés et légende (il connaît ces zones) ; à défaut, touche **P** qui bascule la vignette
   sur la page entière, centrée sur le diagramme.
3. **Diagramme manqué** (B5) : vignette de page (miniature cliquable) en tête de chaque groupe
   « p. N », et geste « ajouter un diagramme ici » par glisser de coin à coin, réutilisant l'étape
   Plateau de **Calibrer**.
4. **Disposition côte à côte, plein écran** (F1, F2) : modale à la largeur de la fenêtre,
   original et plateau en deux colonnes, en-tête des défauts replié en une ligne
   « Défauts : centré · sans dés · bas au trait · money [Confirmer] » ; grille G sans la colonne
   de vignettes, 2 × 4 paires à 1600 px.
5. **XGID** (B2, B3) : ne préfixer que si absent ; ne pas réécrire le champ tant qu'il a le focus.
6. **Puces stables** (F3) : ordre fixe (pions, videau, dés, trait, score, pips, sens), compte
   mis à jour sur place, puce grisée à 0.
7. **Compteurs vivants** (F4) : en-tête calculé depuis les verdicts ; doute « direction of play »
   retiré des entrées dès la confirmation ; rafraîchir le compte de positions de la barre d'état
   après un import de document.
8. **Lecture reprenable** (F6) : écrire le relevé partiel page par page ; Annuler garde les pages
   lues et la réouverture reprend à la suivante.
9. **Bilan cliquable** (F7) : « 3 positions » ouvre la collection, focus sur **Close**.
10. **Focus rendu à la planche** après tout clic de bouton ou de case dans la modale (F8).
11. **Plateau de police** (F9) : montrer le rendu de la page à l'emprise du diagramme, même
    sans vignette extraite.
12. **Provenance visible** (F11) : colonne « source » (page, numéro lu dans la légende) dans la
    liste de collection.

## Essai touche F — 2026-12-03 (main e10d2b5bd)

Même méthode (Xvfb 1600 × 1000, HOME isolé, ALSA nul, xdotool). Documents : Magriel 1976, 33 pages
de réglage (93, 297-343 réglage seulement) → 68 entrées ; Masterclass, 32 pages de réglage
(80-130) → 25 entrées. Captures : `~/bkgm/bancs/import-document/ergonomie-2026-12/f/`.

**Interrompu** (plafond d'appels) : filtres de doute (une capture, 29-30, non lue), badge
« ⏸ » après Annuler (#1044) non essayé — la lecture Masterclass (32 p., texte) finit en 12 s,
trop vite pour Annuler ; il faut un PDF scanné long (Deep Cube 2).

### Pourquoi F ne se voit pas sur un vrai livre (mesure, pas impression)

Sur les 18 livres de réglage (`mesure/detection/apres8`, 4 507 entrées) : 32 marques gardées,
**toutes des videaux** (aucun chiffre de pile), 8 dans une famille (`SameShape` ≤ 11 cases),
**0 famille où deux membres ont une position**. Or `ProposeReplay` saute l'entrée corrigée sans
position lue (`!ok1`) et les membres sans position (`splitXGID` échoue → ni changés, ni comptés
dans `Family`). Donc F n'est proposable sur aucun livre de réglage.
- Masterclass, Woolsey, BCS : familles absentes (distances 13-40 > 11 ; Woolsey 0 marque).
- Magriel 1976 : la seule famille à 4 (p. 302/310/315/322) n'a que des entrées sans position ;
  la famille « haut » (p. 93/339) : une avec, une sans.
- Et ces « videaux » de Magriel 1976 / Magriel-Roberts sont des **pions sortis empilés à côté du
  cadre** (« OO », « XX ») lus comme un carré [p30, p-07, p-09 dans `docs/`] : la correction juste
  garde le videau centré, aucune règle n'en naît.

### Mécanisme exercé sur une entrée rendue artificiellement lisible

Relevé retouché à la main (rang 64 : position inventée, valide), correction volontairement
fausse sur le rang 2 (videau 2 au joueur du bas) [16-17] :
- **Barre** : « Replay on the family (1 of 1) F » apparaît sous la navigation [18] — mais la
  planche a déjà avancé à l'entrée suivante : la barre parle d'une correction qu'on ne voit plus.
- **F** : une écriture, rang 64 passe à `1:1` (videau seul, cube max gardé), reste à vérifier
  [19, 21] ; barre → « Undo (1) Ctrl+Z ».
- **Ctrl+Z** : rang 64 rendu tel que lu (`0:0`), barre retirée [22]. Le rang 2 reste corrigé.
- **Aide** : raccourci `f` et `Ctrl-Z` listés (onglet Shortcuts), paragraphe « Replayed
  correction » au manuel [25, 26].

### Constats

| # | Gravité | Constat | Proposition |
|---|---|---|---|
| F-1 | bloquant | F ne peut jamais être proposé sur le réglage (0 famille à deux membres positionnés ; entrée sans position exclue comme source et comme membre, sans le dire) | appliquer la règle au **champ** même sans position complète (le videau d'une entrée sans position est lisible à part) ; compter ces membres dans « of N » |
| F-2 | bloquant (en amont) | les « videaux » des familles Magriel sont des pions sortis empilés : la famille naît d'une fausse détection | refuser un carré quand des pions sortis sont comptés au même endroit (le lecteur a déjà « 2 OFF ») |
| F-3 | gênant | correction écrite sans famille rejouable (rang 2 au 1er passage) : rien ne dit qu'une règle est née mais n'a personne à changer | même barre, grisée : « Rejouer : 0 sur 1 (1 sans position) » |
| F-4 | gênant | la barre ne dit ni la règle (« videau → 2 bas ») ni les pages touchées ; l'avance a déjà quitté l'entrée corrigée | libellé « Rejouer videau = 2 (bas) sur 1 entrée · p. 30 », pages cliquables |
| F-5 | gênant | après F, l'entrée changée n'est marquée que par la sélection (cadre bleu sur sa vignette, hors écran) ; aucun repère « rejouée » sur l'entrée | sauter à la 1re entrée changée ; pastille « rejouée depuis p. 1 » tant qu'elle n'est pas jugée |
| F-6 | mineur | Ctrl+Z défait le rejeu mais la proposition F disparaît (pas de refaire) | garder `replay` après Ctrl+Z |
| F-7 | mineur | `?` ne fait rien dans la planche : l'aide n'est lisible qu'après fermeture de l'assistant | `?` ouvre l'aide sur `raccourcis_document_sheet` par-dessus la modale |
| F-8 | mineur | le doute nommé sous le plateau dit « cube » sans sa raison (« carré en haut, chiffres non reconnus ») | raison en `title` ou repliable sous le nom du champ |
| F-9 | mineur | l'en-tête compte une entrée vérifiée comme « sure 1 » alors que le filtre dit « Verified 1 » | même vocabulaire que les compteurs |
| F-10 | mineur, à confirmer à la main | une touche envoyée juste après un clic de vignette est perdue (2/2 sous xdotool, sans délai) — `busy` pendant le chargement ? | ignorer `busy` pour la navigation, ou mettre la touche en file |
| F-11 | mineur | l'éditeur réécrit le dernier champ XGID `10` → `0` au premier clic sur le plateau | garder le champ lu |

## Essai planche, ajout à la main, annulation — 2026-12-03 (main 825228fac + fix/doc-ergo2)

Xvfb (conteneur Alpine, socket partagé), xdotool, HOME isolé ; fenêtres 1600 × 1000 puis 1100 × 750.
Documents de réglage seulement : OC 2019 (p. 101-111 hors réserve), Robertie 501 (40 p. puis 119 p.
de réglage). Captures : `~/bkgm/bancs/import-document/ergonomie-2026-12/g/`.

Vérifié corrigé sur main : B1 (pions éditables), B2 (un seul `XGID=`), B4 (légende et videau
visibles), F2 (côte à côte), F4 (barre d'état « 1 positions »), F5 (temps restant), F7 (bilan
cliquable), badge ⏸ « pages 1–12 / 40 » après Annuler sur scan long.

Trouvé et corrigé ici :
- **Boutons hors de la modale** : la planche utilisait la taille `panel` de `Modal` (hauteur fixe
  70vh, sans marge) ; le contenu débordait. Nouvelle taille `sheet` (largeur fenêtre, hauteur libre).
- **Rien à l'écran au début** (Ctrl+I, dépôt) : `importPDFs` triait le PDF (`IsBlunderDBArchive`
  lit tout le fichier : 2,3 s pour 37 Mo) avant d'ouvrir l'assistant, qui le retriait. Un seul PDF
  va désormais droit à l'assistant, fenêtre ouverte d'abord.
- **Annuler sans effet** : pendant ce tri, aucune tâche Go n'est annulable ; `CancelImport` ne
  touchait rien et la lecture partait quand même. Le drapeau d'annulation est relu avant la lecture.
- **Diagramme manqué** (OC 2019 p. 5, plateau annoté de flèches) : la page sans entrée n'avait pas
  de « + » ; la zone tracée finissait sur « no diagram read in the zone shown ». Désormais : les
  pages sans entrée ont leur ligne et leur « + » ; une zone non lue devient une entrée sans
  position (doute « checkers ») ; le plateau éditable s'ouvre aussitôt sur la position de départ
  sous le contexte par défaut ; Entrée écrit et vérifie. Bout en bout : 1 position importée.
- Pendant l'ajout, le pied « Annuler / Importer » de l'assistant est masqué (deux Annuler).
- Original plafonné à 46vh : boutons V/E/R au-dessus du pli.
- Collection : liste des collections existantes au champ, infobulle.
- Lien du bilan : la collection s'ouvrait vide (lignes non chargées hors du panneau).

Reste : rouvrir un document dont la lecture a été annulée relit depuis la page 1 (pas de reprise).
