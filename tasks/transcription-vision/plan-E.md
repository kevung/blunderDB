# Étape E — transcription assistée dans blunderDB : plan des tranches

Décision de cadre : ADR-0126 (acceptée le 2026-12-17) — portage dans le binaire. Tout reste derrière
le réglage expérimental « Assistant de transcription », décoché par défaut, sauf les
gestes `assist_*` et `transcriptions.assist` de l'API, génériques et publics. Faits de départ :
`~/bkgm/bancs/campagne-materiels/ETAT.md` (mesure finale du 2026-12-17),
`coulisses/finale/JOURNAL.md`, `coulisses/s5a/JOURNAL.md`.

## Répartition par composant

Contrainte qui tranche : Go ne décode aucune vidéo sans CGO (`cmd/serve` est en Go pur) ; tout ce
qui lit un pixel est donc dans la webview. Tout ce qui ne lit que des nombres va en Go, où sont
déjà les règles (`LegalMoves`), gammonNet et la machine de transcription, et où la fidélité se
teste en `go test` sur des traces Python.

| Composant (Python) | Webview (JS, Worker) | Go | Retenu | Pourquoi |
|---|---|---|---|---|
| Extraction 480 lignes, 4 img/s (`extract.py`, ffmpeg) | `sampler.js`, `clock.js` existent (Worker, seeks exacts, banc V0.1) | impossible sans CGO | **webview** | seul lieu des pixels ; écart de source à mesurer (F0) |
| Rectification des deux tables, 8 coins | `vision/geometry/` (homographie, `rectify.js`) existe pour une table | — | **webview** | réutilise le socle ; passer à deux tables |
| Recalage : coins de Shi-Tomasi, Lucas-Kanade aller-retour, RANSAC (à la place du SIFT de `geometrie.Recaleur`) | `vision/geometry/registration.js` | — | **webview (P1b)** | F0 l'a gardé : sans lui, le mode assisté sort de la tolérance |
| Image de repos médiane (`repos.choisit`) | trivial | — | **webview** | pixels |
| Lecteur de pions + barre (`pions/reseau.Case`, 1,8 + 2,6 Mo) | inférence à écrire (conv 3×3, BN, ReLU, pool, linéaire) | — | **webview** | quelques centaines d'images par match : coût négligeable |
| Détecteur + 2 lecteurs de dés (`g_model`, 0,28 + 2×0,1 Mo), balayage d'échelle | mêmes couches ; ~14 000 images par heure de vidéo | — | **webview** | la passe lourde ; Workers en parallèle, Wasm SIMD si besoin |
| Pistes d'événements (`fusion/pistes.py`) sur le cache de dés | possible | **oui** | **Go** | nombres seulement ; testable sur la trace Python |
| Orientation h (`orientation_d.py`) | possible | **oui** | **Go** | nombres ; c1 est un geste |
| Vraisemblance des dés (`des_vrais`), erreur persistante, décodeur en faisceau (`s5a/decodeur.py`, `partie_video.py`) | second jeu de règles | `LegalMoves` déjà là | **Go** | ADR-0045 règle 9 ; probablement ×10 plus rapide que Python, recalage en secondes |
| A priori gammonNet e1 | — | `gammonnet` déjà là | **Go, allumé par défaut, réglable** | ADR-0126 décision 4 |
| Carte de doute S4 (logistique) | — | trivial | **Go** | ses traits sont internes au décodeur |

Les paquets : `frontend/src/vision/nets/` (inférence, chargeur safetensors, poids float32, ADR-0110
règle 3), `frontend/src/vision/assistPass.js` (les deux passes qui produisent la trace) ;
`pkg/blunderdb/assist/` (trace, événements, orientation, décodeur, doute, sans SQL ni pixel) ;
`pkg/blunderdb/transcript/` (provenance, gestes) ; `transcription.Service.Assist`.

**La trace d'observations** (format versionné, JSON + tableaux float32 en base64) : `frames`
(instant, 8 pics du détecteur, log-probabilités des lecteurs de dés par pic), puis, après les
événements, `rests` (intervalle, instant de l'image retenue, log-probabilités du lecteur de pions
et de barre par case). Elle reste sur le poste (IndexedDB) et s'exporte en fichier pour les bancs.

**Ce qui reste dans vision-proto** : l'apprentissage, l'export des poids en safetensors float32,
la carte S4 réajustée, les traces et sorties de référence du banc de fidélité. Jamais une
dépendance d'exécution.

## La porte de fidélité (tranche F0, avant toute autre)

Le chiffre de 12 % ne vaut que pour le décodeur mesuré. Trois niveaux, chacun localise un écart :

1. **Par composant, mêmes entrées.** vision-proto exporte, pour R1-R4, N291, N293, N297, N299 :
   images d'entrée échantillonnées (vignettes de dés, cases rectifiées), sorties de chaque
   réseau, cache de dés, événements (t0, t1), orientation, sortie du décodage complet
   (`plein_*.pkl`) et rejeu du mode assisté (oracle de la campagne). Tolérances du portage :
   réseaux, |Δ log-probabilité| ≤ 1e-3 et argmax identique sur 100 % des entrées (lecteur de
   pions sur images réelles, hors CI : le seuil de 1e-3 ne porte que sur les issues de
   probabilité > 1e-3, amendement du 2026-12-19 ; en deçà, l'arrondi float32 de la référence
   torch dépasse déjà ce seuil ; l'argmax reste identique partout) ; dés, de l'image au
   cache : les six points ci-dessous ; pistes,
   orientation, décodeur et rejeu assisté : **identiques** sur la même trace (même suite de
   coups, mêmes comptes d'actions par match).
2. **Source d'images.** Les images lues dans la webview (`<video>` → canvas 854×480 aux mêmes
   instants que `extract.py`) sont injectées dans la chaîne **Python** inchangée. La chaîne
   Python lit des JPEG issus d'un réencodage x264 crf 16 ; la webview lit l'original : un écart
   est attendu. Tolérance : paire de dés retenue identique sur ≥ 99 % des événements, argmax des
   cases identique sur ≥ 99,5 %, mode assisté sur N297 et N299 à **+1 action au plus par match**,
   total des six matchs de développement à +2 % au plus. Échec → on corrige la source (mise à
   l'échelle, instants, lissage du canvas), pas les modèles.
3. **Bout en bout.** La chaîne portée, sur les images de la webview : mêmes tolérances qu'au
   niveau 2, contre la référence Python.

**Les six points des dés** (adoptés le 2026-12-20). De l'image au cache, 1e-3 n'est pas tenable :
Python s'en écarte autant de lui-même sans oneDNN. Le portage est fidèle si :

1. réseaux, sur vignettes identiques : |Δ log-probabilité| ≤ 1e-3, argmax 100 % ;
2. pics : position à 1e-3 px près, hauteur à 1e-5 près ;
3. |Δ probabilité| ≤ 0,02 par classe ;
4. argmax : aucun changement à hauteur ≥ 0,5 ; ailleurs, seulement si la marge de Python est < 0,02 ;
5. pics retenus, images sûres et leurs valeurs : identiques ;
6. lectures au-delà de 1e-3 : au plus 1,1 fois celles du témoin, Python sans oneDNN.

Toutes les références de fidélité se prennent **a priori allumé** (`apriori=1`, le décodeur
mesuré et le réglage par défaut). F0 fait aussi deux mesures préalables dans vision-proto, sans
réglage :
- **décodeur sans a priori** (`apriori=0`, lecteur N1) sur les huit matchs : information
  seulement, pour le réglage éteint et pour chiffrer ce que l'a priori apporte avec N1 ;
- **chaîne sans recalage SIFT** (homographie identité) : si le mode assisté reste dans la
  tolérance du niveau 2, le recalage n'est pas porté.

Garde : le niveau 1 vit en CI (`go test`, vitest, fixtures de quelques Mo sous `testdata/`) ; les
niveaux 2 et 3 sont des bancs rejoués à chaque changement des réseaux ou de la passe.

## Parcours de l'utilisateur

1. **Lancement.** Une transcription en cours ou neuve, avec une vidéo locale. L'interrupteur
   « Assistant » (dev seulement) sur la barre du panneau. La première activation sur une vidéo
   demande les 9 gestes dans le calque de calibration existant (`VideoCalibration`) : 4 coins de
   chaque table, avec la loupe et les pions fantômes, puis un clic sur un pion du joueur 1. La
   calibration est gardée par brouillon sur le poste, comme aujourd'hui. Les passes tournent sur
   une seconde `<video>` cachée, sans gêner la lecture ; la saisie manuelle continue.
2. **Propositions.** Elles arrivent derrière la dernière action. Une Proposition sûre est
   dessinée atténuée ; une douteuse porte une pastille (à vérifier : ambre ; incertaine : rouge)
   et sa raison en infobulle (« dés », « coup », « fin de partie supposée »). La barre compte « N
   douteuses », cliquable ; deux touches vont à la précédente et à la suivante (touches libres
   prises dans `raccourcis.rst`).
3. **Relecture et correction.** La vidéo joue, le curseur la suit (ADR-0082 règle 3).
   - *Début d'un coup* (la moitié des erreurs) : les gestes actuels, `e`, `i`/`a` (Repère de
     l'instant courant), `x`. La correction accepte la Proposition et lance un recalage depuis
     elle ; la suite se grise jusqu'au nouveau lot.
   - *Videau* (6 à 8 épisodes) : le décodeur n'en écrit pas, sauf la fin de partie supposée
     (double refusé, incertaine), corrigée en une touche si c'était un abandon ou une prise. Un
     double accepté se saisit avec les gestes de videau actuels ; ce n'est pas une Proposition,
     et le recalage le garde à sa place par son Repère.
   - *Dés* : `e`, ou les chiffres sur la décision (ADR-0092 règle 2).
4. **Accepter.** Entrée sur une Proposition ; « accepter jusqu'ici » pour ce qui précède le
   curseur. Terminer avec des douteuses non relues en dit le nombre, cliquable.
5. **Annuler.** `Ctrl+Z` défait un lot, un recalage, une acceptation. « Retirer les
   propositions » (celle du curseur, ou depuis le curseur) reste après réouverture. Désactiver
   arrête les calculs ; les Propositions restent marquées.

## Le recalage

Le décodeur est une chaîne de Markov sur les événements : repartir de l'état fixé par une
correction équivaut à redécoder tout le match sous cette contrainte (docstring de
`coulisses/d/assiste_d.py`). En Python, sur machine chargée : médiane 58-72 s, 9e décile ≈ 270 s,
≈ 1,3 Go. En Go, gammonNet dans le même processus et la trace déjà calculée, on attend quelques secondes : la
tranche P5 le mesure. Les premières Propositions partent dès que les coups sont définitifs
(ancêtre commun du faisceau). Un recalage à la fois ; une nouvelle correction annule le précédent.
Sans recalage, le décodage complet laisse environ deux fois plus d'erreurs (position juste 0,78
à 0,88).

## Critère de réussite de E

Sur un **match neuf**, jamais ouvert par la campagne (297 et 299 sont consommés) : l'utilisateur
transcrit la première partie à la main, assistant éteint, puis l'active pour le reste. Le journal
de P9 compte le **temps actif par action transcrite** (frappes et clics ; pauses de plus de 30 s
retirées ; le calcul de fond ne compte pas). **E réussit si ce temps, avec l'assistant, est au
plus la moitié du temps manuel**, sans aucune partie à ressaisir. Information : Propositions
corrigées, rappel du doute (part des erreurs parmi les douteuses), taux d'erreur des sûres,
attente de recalage.

## Tranches

Coûts en jours d'ouvrier : S ≤ ½, M 1-2, L 3-5, XL 5-8 ; calcul machine à part.

| # | Tranche | Coût | Modèle | Dépend de |
|---|---|---|---|---|
| F0 | Banc de fidélité, références Python a priori allumé (mesures sans a priori et sans recalage pour information) | M + ~12 h de calcul | Opus | — |
| E1 | Provenance et gestes `assist_*` dans le moteur | M | Opus | — |
| E2 | Les Propositions dans le panneau, interrupteur, navigation du doute | M | Sonnet | E1 |
| P1 | Lecteur de pions et de barre en JS, deux tables, 9 gestes | L | Opus | F0 |
| P1b | Recalage des images sur celle de la calibration | L | Opus | P1 |
| P2 | Proposition du coup sur les jets saisis (première tranche utile) | L | Opus | P1, E2 |
| P3 | Lecteur de dés en JS et passe du cache de dés | L | Opus | F0 |
| P4 | Trace d'observations, pistes d'événements et orientation en Go | M | Opus | P3 |
| P5 | Décodeur en faisceau en Go, `Service.Assist`, recalage | XL | Opus | P4, E1 |
| P6 | Carte de doute S4 réajustée et portée | M | Opus | P5 |
| P7 | Activation complète : propositions de tout le match, recalage dans le panneau | M | Sonnet | P5, P6, E2 |
| P8 | A priori : réglage, coups basculés à vérifier, liste | M | Opus | P5, E2 |
| P9 | Journal du temps d'utilisateur et mesure de E | S + mesure | Sonnet (mesure Opus) | P7 |
| P10 | Apprentissage local sur les transcriptions vérifiées | XL | Opus | P9 |
| P11 | Paquet de contribution : vignettes vérifiées partagées volontairement avec le mainteneur | L | Opus | P10 |

Total : environ 33 à 55 jours d'ouvrier, dont P10 5 à 8 et P11 3 à 5.

Les tranches F0 à P5, livrées, sont dans `plan-E-livrees.md` : contenu, mesures, réserves.

### P6 — Doute calibré (vision-proto + blunderDB, Opus, M)

- Livre : la carte S4 réajustée sur le décodeur porté, a priori allumé, en laissant chaque match de
  côté ; règle écrite avant mesure : **taux d'erreur des sûres ≤ 2 %**, au plus petit nombre de
  douteuses ; incertaines : actions écrites sans être vues. Coefficients embarqués en Go.
- Tests : AUC et Brier par match laissé de côté ; taux d'erreur des sûres ; Go = Python sur les
  traits et les probabilités.

#### Règle d'acceptation de P6, écrite avant toute mesure

Rien de ce bloc ne change après les chiffres : ni seuil, ni matchs, ni traits, ni population.

- **Matchs** : les huit de la campagne, R1-R4, N291, N293, N297, N299, aucun écarté. *Réglage* : R1-R4 ont servi à
  régler le décodeur (température, plancher, a priori, étalonnage), et leurs marques aux lecteurs, chacun lu par un
  lecteur appris sans lui. *Neutres* : N291, N293, N297, N299 n'ont servi ni aux lecteurs ni aux réglages.
- **Population** : le rejeu assisté (l'utilisateur corrige la première erreur, le décodeur repart de là), a priori
  allumé, paramètres du match laissé de côté pour R1-R4. Chaque coup proposé (jet vu ou manqué) jugé par la vérité
  compte une fois ; il est faux si c'est la première erreur d'un tour. Une nouvelle partie fausse n'est pas une
  Proposition : sa faute compte au coup qui la suit.
- **Incertain**, sans calcul : jet sans événement, coup qu'aucune image ne montre avant le suivant, fin de partie supposée.
- **À vérifier**, sans calcul : coup que l'a priori du moteur a changé.
- **Sûr** : un autre coup dont P(faux) est sous le seuil ; à vérifier au-dessus.
- **Carte** : logistique de S4 (`coherence/valide.py`, `ajuste` : traits centrés réduits, λ = 1, médiane pour un trait
  absent), réajustée sur les traits du décodeur porté. De S4 : écart des images au plateau (première, moyenne), plateau
  d'avant contre plateau d'après, compte de pions lu et sa variation, rang, écart et log-probabilité du jet, jet sans
  événement, coups manqués alentour (cinq événements avant, et le suivant), a priori du coup. Retirés, faute d'entrée
  dans le binaire : mains, accord de variantes (décodage ×3), fenêtre glissante de l'a priori. Ajoutés, internes au
  décodeur : marge sur le meilleur autre coup du même jet, marge sur le meilleur autre jet, événements écartés autour,
  absence d'image, coup changé par l'a priori. Marges et « avant contre après » bornés à ±12.
- **Seuil** : pour chaque match laissé de côté, carte et seuil ne viennent que des sept autres ; le seuil est le plus
  haut où, sur leurs prédictions croisées (un match de côté parmi les sept), la borne supérieure à 95 % (unilatérale,
  Clopper-Pearson) du taux d'erreur des sûrs reste ≤ 2 %. Le seuil embarqué suit la même règle sur les huit.
- **Tenue** si, matchs laissés de côté : (a) taux d'erreur des sûrs, les huit réunis, ≤ 2 % ; (b) de même sur les quatre
  neutres réunis ; (c) aucun match dont l'intervalle à 95 % soit entièrement au-dessus de 2 % ; (d) il y a des sûrs.
  Sinon P6 est rouge. Tout match au-dessus de 2 % en valeur observée est nommé, même si la règle est tenue.
- **Information**, hors règle : le même calcul sur le décodage complet, sans aucune correction, où une erreur non
  corrigée fausse la suite.

#### Première mesure de P6 (2026-12-21), une seule passe après la règle

Rejeu assisté, chaque match laissé de côté ; interventions identiques à celles de Python sur les huit. IC de
Clopper-Pearson à 95 %.

| Match | Usage | Coups | Faux | Incertains | Basculés | Sûrs | Sûrs faux | IC | AUC | Brier (constante) |
|---|---|---|---|---|---|---|---|---|---|---|
| R1 | réglage | 215 | 17 | 30 | 1 | 131 (61 %) | 0 (0,0 %) | 0,0-2,8 | 0,961 | 0,041 (0,073) |
| R2 | réglage | 314 | 49 | 62 | 11 | 145 (46 %) | 3 (2,1 %) | 0,4-5,9 | 0,853 | 0,101 (0,132) |
| R3 | réglage | 179 | 15 | 18 | 3 | 115 (64 %) | 1 (0,9 %) | 0,0-4,7 | 0,897 | 0,062 (0,077) |
| R4 | réglage | 237 | 17 | 9 | 1 | 189 (80 %) | 3 (1,6 %) | 0,3-4,6 | 0,867 | 0,046 (0,067) |
| N291 | neutre | 304 | 43 | 34 | 18 | 172 (57 %) | 2 (1,2 %) | 0,1-4,1 | 0,885 | 0,088 (0,121) |
| N293 | neutre | 294 | 31 | 19 | 6 | 233 (79 %) | 6 (2,6 %) | 1,0-5,5 | 0,857 | 0,078 (0,094) |
| N297 | neutre | 183 | 15 | 15 | 0 | 82 (45 %) | 0 (0,0 %) | 0,0-4,4 | 0,963 | 0,046 (0,075) |
| N299 | neutre | 217 | 24 | 16 | 3 | 168 (77 %) | 3 (1,8 %) | 0,4-5,1 | 0,932 | 0,059 (0,098) |
| Réglage | | 945 | 98 | 119 | 16 | 580 (61 %) | 7 (1,2 %) | 0,5-2,5 | 0,895 | 0,066 (0,093) |
| Neutres | | 998 | 113 | 84 | 27 | 655 (66 %) | 11 (1,7 %) | 0,8-3,0 | 0,890 | 0,071 (0,100) |
| **Tous** | | 1943 | 211 | 203 | 43 | 1235 (64 %) | 18 (1,5 %) | 0,9-2,3 | 0,892 | 0,069 (0,097) |

**Règle tenue** ; carte remplacée par celle de la deuxième mesure. Au-dessus de 2 % en valeur observée : R2 et N293.
Aucun match n'a assez de sûrs pour prouver seul qu'il est sous 2 % : le meilleur intervalle monte encore à 2,8 %.

#### Deuxième mesure de P6 (2026-12-21), sur les mêmes huit matchs

C'est une **deuxième mesure sur les mêmes matchs**, sous la règle ci-dessus, dont rien n'a changé : ni seuil, ni population,
ni matchs, ni traits. Son motif est la violation d'une règle, pas les chiffres, qui la tenaient déjà : le code ne comparait que
les coups d'un même jet, et un coup dont l'a priori avait changé le **jet** sortait sûr (N293, événement 279 : 6-2 écrit pour
2-2 ; R4, événement 180), contre la règle 4 de l'ADR-0126 et le « à vérifier, sans calcul » ci-dessus. La comparaison porte
maintenant sur les coups de tous les jets, dés compris. Seul le trait « coup changé par l'a priori » a bougé ; carte et seuils
sont réajustés comme avant.

| Match | Usage | Coups | Faux | Incertains | Basculés, avant puis après | Sûrs, avant puis après | Sûrs faux, avant | Sûrs faux, après | IC, après | AUC | Brier (constante) |
|---|---|---|---|---|---|---|---|---|---|---|---|
| R1 | réglage | 215 | 17 | 30 | 1 puis 4 | 131 puis 120 (56 %) | 0 (0,0 %) | 0 (0,0 %) | 0,0-3,0 | 0,955 | 0,046 (0,073) |
| R2 | réglage | 314 | 49 | 62 | 11 puis 22 | 145 puis 148 (47 %) | 3 (2,1 %) | 3 (2,0 %) | 0,4-5,8 | 0,849 | 0,103 (0,132) |
| R3 | réglage | 179 | 15 | 18 | 3 puis 6 | 115 puis 126 (70 %) | 1 (0,9 %) | 1 (0,8 %) | 0,0-4,3 | 0,896 | 0,062 (0,077) |
| R4 | réglage | 237 | 17 | 9 | 1 puis 6 | 189 puis 191 (81 %) | 3 (1,6 %) | 3 (1,6 %) | 0,3-4,5 | 0,872 | 0,045 (0,067) |
| N291 | neutre | 304 | 43 | 34 | 18 puis 32 | 172 puis 173 (57 %) | 2 (1,2 %) | 2 (1,2 %) | 0,1-4,1 | 0,873 | 0,093 (0,121) |
| N293 | neutre | 294 | 31 | 19 | 6 puis 11 | 233 puis 238 (81 %) | 6 (2,6 %) | 6 (2,5 %) | 0,9-5,4 | 0,873 | 0,071 (0,094) |
| N297 | neutre | 183 | 15 | 15 | 0 puis 4 | 82 puis 131 (72 %) | 0 (0,0 %) | 0 (0,0 %) | 0,0-2,8 | 0,963 | 0,048 (0,075) |
| N299 | neutre | 217 | 24 | 16 | 3 puis 6 | 168 puis 169 (78 %) | 3 (1,8 %) | 2 (1,2 %) | 0,1-4,2 | 0,931 | 0,061 (0,098) |
| Réglage |  | 945 | 98 | 119 | 16 puis 38 | 580 puis 585 (62 %) | 7 (1,2 %) | 7 (1,2 %) | 0,5-2,4 | 0,894 | 0,068 (0,093) |
| Neutres |  | 998 | 113 | 84 | 27 puis 53 | 655 puis 711 (71 %) | 11 (1,7 %) | 10 (1,4 %) | 0,7-2,6 | 0,893 | 0,071 (0,100) |
| **Tous** |  | 1943 | 211 | 203 | 43 puis 91 | 1235 puis 1296 (67 %) | 18 (1,5 %) | 17 (1,3 %) | 0,8-2,1 | 0,894 | 0,070 (0,097) |

**Règle tenue.** Au-dessus de 2 % en valeur observée : R2 (3 sur 148) et N293. Des 49 coups basculés en plus, 29 étaient faux.

- **Limite, les traits.** Les tests de S4 dont viennent les traits ont été arrêtés avant calcul, mais *triés* le 2026-11-09 en
  regardant R1-R4 : gardés ceux dont l'AUC y dépassait 0,5 dans le même sens sur trois matchs sur quatre. Sur R1-R4 la mesure
  est donc optimiste. Aucun des quatre neutres n'a servi à ce tri : N291 et N293 ont été ouverts le 2026-11-21, N297 et N299 le
  2026-12-17. N291 et N293 ont ensuite servi à juger des variantes du décodeur, dont aucune n'est dans celui porté (gel du 21). Les traits ajoutés par P6 ont
  été écrits avant toute mesure, mais par qui connaissait déjà les comptes d'erreurs de P5 sur les huit.
- **Limite, la correction.** Le défaut corrigé a été trouvé en regardant N293 et R4 : ces deux-là ne sont plus neutres pour lui.
  Seul un match neuf (P9) donnera un taux sans ce biais.
- **Sans correction** (décodage complet, information) : 71 sûrs faux sur 1257, 5,6 % [4,4-7,1] ;
  R1 3,5 % ; R2 8,4 % ; R3 5,6 % ; R4 1,6 % ; N291 4,8 % ; N293 10,8 % ; N297 0,0 % ; N299 7,9 %.
  Première mesure : 66 sur 1199, 5,5 % [4,3-7,0]. Les 2 % ne valent donc que pour un coup dont tout ce qui précède est juste. Après une
  erreur non corrigée, le décodeur se trompe avec assurance.
- **Restait hors de la comparaison** : l'a priori qui change la *suite d'événements* (un jet manqué ajouté ou retiré avant le coup), et
  non le jet ou le coup d'un même événement. Parmi les sûrs partis du même plateau dans les deux décodages, quatre étaient
  touchés : R4, événements 125 et 254 ; N293, 214 et 251. Traité par la troisième mesure.
- **L'utilisateur qui se fie aux sûrs** (information, hors de la règle ; `TestWholeMatches_TrustedWhereSure`, `doubt/trusted.py`).
  Il corrige un coup faux s'il est à vérifier ou incertain, et le décodeur repart de là ; une erreur sûre reste en place et la
  suite se décode par-dessus. Chaque match est jugé par la carte ajustée sans lui :

  | Match | Corrections | Sûrs | Sûrs faux | IC |
  |---|---|---|---|---|
  | R1 | 14 | 120 | 1 (0,8 %) | 0,0-4,6 |
  | R2 | 37 | 146 | 3 (2,1 %) | 0,4-5,9 |
  | R3 | 12 | 127 | 1 (0,8 %) | 0,0-4,3 |
  | R4 | 15 | 189 | 3 (1,6 %) | 0,3-4,6 |
  | N291 | 36 | 172 | 1 (0,6 %) | 0,0-3,2 |
  | N293 | 24 | 235 | 6 (2,6 %) | 0,9-5,5 |
  | N297 | 13 | 131 | 0 (0,0 %) | 0,0-2,8 |
  | N299 | 23 | 169 | 4 (2,4 %) | 0,6-5,9 |
  | **Tous** | 174 | 1289 | 19 (1,5 %) | 0,9-2,3 |

  Ce compte saute les coups omis : 19 est un minimum, la troisième mesure les compte.
  Une erreur sûre se propage donc peu : la suite fausse devient vite douteuse, et la première correction remet le bon plateau.
  Cela suppose un utilisateur qui regarde chaque douteux, dans l'ordre, et rétablit alors le vrai plateau, même si une erreur
  d'avant reste.
- **Pour P7** : ne pas présenter comme acquis les sûrs qui suivent un coup douteux non vérifié (parcours dans l'ordre,
  recalage après chaque correction) ; ne pas proposer d'accepter en bloc les sûrs au-delà du premier douteux.
- A priori éteint : carte non mesurée, aucun coup n'est sûr.
- Un incertain sans raison (`reason` vide) est un coup non vu : l'infobulle reste à mettre en mots.
- Réserve : le lecteur, le décodeur et ses réglages R1-R4 datent d'avant ; à réajuster à chaque changement de réseau.
- Rejeu : `BLUNDERDB_ASSIST_MATCHES=<réf.> BLUNDERDB_ASSIST_TRAITS=<dossier> go test ./pkg/blunderdb/assist -run
  TraitsOfEveryPlay -timeout 60m`, puis `doubt/fit.py <dossier> pkg/blunderdb/assist/doubt.json <rapport> <cartes>` de vision-proto, puis
  `tools/vision/synthetic_reference.py`. Usage confiant : `BLUNDERDB_ASSIST_DOUBTS=<cartes>` en plus, `-run TrustedWhereSure`, puis
  `doubt/trusted.py <dossier>`. Traits et rapports : `~/bkgm/bancs/assist-p6` (première mesure),
  `assist-p6-2` (deuxième).

#### Suite d'événements changée par l'a priori : règle choisie avant la troisième mesure

Écrit avant tout chiffre de cette mesure : ni compte de sûrs, ni erreurs.

- **Comparaison.** Un second décodage, a priori éteint, avance avec le premier. Un coup est *changé par l'a priori*, donc
  à vérifier, si l'étape suivante du second n'est pas exactement la même : événement, jet vu ou manqué, joueur, dés,
  plateau d'arrivée. La comparaison par images sur le seul coup (`seenAlone`) reste : l'une ou l'autre suffit.
- **Fautes sans coup.** Un jet que l'a priori retire est imputé au coup suivant, ou au dernier coup s'il n'y en a pas ; un
  début de partie changé, au premier coup de la partie, comme dans la règle d'acceptation.
- **Plateaux différents : le second décodage repart du coup écrit.** À chaque écart, il repart du plateau que le premier
  vient d'écrire, avec ce que les images ont montré jusque-là. Deux étapes comparées partent donc toujours du même plateau.
- **Pourquoi.** « Sûr » se dit déjà d'un coup dont tout ce qui précède est juste. L'écart lui-même est à vérifier ; vérifié,
  le plateau d'où part la suite est un fait, et la question redevient celle de l'ADR : *de ce plateau*, les images seules
  auraient-elles choisi autre chose ? Si le plateau était faux, l'utilisateur corrige et tout est décodé à nouveau.
- **Écartée : tout coup parti d'un autre plateau est à vérifier.** Plus simple à dire, mais elle désigne la mauvaise chose.
  Sans a priori, un décodage qui a perdu le fil le reste souvent jusqu'à la partie suivante : des dizaines de coups que
  l'a priori n'a pas changés seraient marqués pour une seule bascule, et la liste « a priori » (P8) n'en serait plus une.
  Coût connu d'avance : les 13 % de sûrs qui ne partent pas du même plateau.
- **Écartée aussi : tenir ces coups pour inchangés**, faute de comparaison. Contraire à la règle 4 de l'ADR-0126.
- **Au fil de l'eau.** Un coup n'est rendu que lorsque les deux décodages sont fixés sur lui : son état ne change plus.

#### Troisième mesure de P6 (2026-12-21), sur les mêmes huit matchs

Même règle d'acceptation, dont rien n'a changé ; seul le trait « coup changé par l'a priori » a bougé, par la règle ci-dessus.
Carte et seuils réajustés comme avant. « Avant » est la deuxième mesure.

| Match | Usage | Coups | Faux | Incertains | Basculés, avant puis après | Sûrs, avant puis après | Sûrs faux, avant | Sûrs faux, après | IC, après | AUC | Brier (constante) |
|---|---|---|---|---|---|---|---|---|---|---|---|
| R1 | réglage | 215 | 17 | 30 | 4 puis 15 | 120 puis 166 (77 %) | 0 (0,0 %) | 0 (0,0 %) | 0,0-2,2 | 0,955 | 0,046 (0,073) |
| R2 | réglage | 314 | 49 | 62 | 22 puis 45 | 148 puis 162 (52 %) | 3 (2,0 %) | 3 (1,9 %) | 0,4-5,3 | 0,860 | 0,105 (0,132) |
| R3 | réglage | 179 | 15 | 18 | 6 puis 13 | 126 puis 127 (71 %) | 1 (0,8 %) | 0 (0,0 %) | 0,0-2,9 | 0,912 | 0,060 (0,077) |
| R4 | réglage | 237 | 17 | 9 | 6 puis 12 | 191 puis 193 (81 %) | 3 (1,6 %) | 3 (1,6 %) | 0,3-4,5 | 0,887 | 0,044 (0,067) |
| N291 | neutre | 304 | 43 | 34 | 32 puis 39 | 173 puis 183 (60 %) | 2 (1,2 %) | 3 (1,6 %) | 0,3-4,7 | 0,864 | 0,097 (0,121) |
| N293 | neutre | 294 | 31 | 19 | 11 puis 23 | 238 puis 233 (79 %) | 6 (2,5 %) | 4 (1,7 %) | 0,5-4,3 | 0,889 | 0,068 (0,094) |
| N297 | neutre | 183 | 15 | 15 | 4 puis 6 | 131 puis 132 (72 %) | 0 (0,0 %) | 0 (0,0 %) | 0,0-2,8 | 0,960 | 0,047 (0,075) |
| N299 | neutre | 217 | 24 | 16 | 6 puis 14 | 169 puis 172 (79 %) | 2 (1,2 %) | 4 (2,3 %) | 0,6-5,8 | 0,937 | 0,060 (0,098) |
| Réglage |  | 945 | 98 | 119 | 38 puis 85 | 585 puis 648 (69 %) | 7 (1,2 %) | 6 (0,9 %) | 0,3-2,0 | 0,902 | 0,068 (0,093) |
| Neutres |  | 998 | 113 | 84 | 53 puis 82 | 711 puis 720 (72 %) | 10 (1,4 %) | 11 (1,5 %) | 0,8-2,7 | 0,898 | 0,072 (0,100) |
| **Tous** |  | 1943 | 211 | 203 | 91 puis 167 | 1296 puis 1368 (70 %) | 17 (1,3 %) | 17 (1,2 %) | 0,7-2,0 | 0,900 | 0,070 (0,097) |

**Règle tenue.** Au-dessus de 2 % en valeur observée : N299 (4 sur 172). Des 76 coups basculés en plus, 32 étaient faux.

- **Coût.** Sous la carte de la deuxième mesure, 14 sûrs sur 1296 (1,1 %) deviennent « à vérifier » : R3/156 ; R4/125, 167, 254,
  304 ; N291/58 ; N293/152, 162, 214 et deux coups à 251 ; N299/25, 162, 167. Quatre étaient faux. La règle écartée en aurait pris
  environ 170. Après réajustement, il y a plus de sûrs qu'avant : le trait sépare mieux et le seuil remonte.
- **Limite.** C'est la troisième lecture des mêmes matchs, et la règle a été choisie en connaissant quatre cas de R4 et N293.
- **Sans correction** (décodage complet, information) : 79 sûrs faux sur 1327, 6,0 % [4,7-7,4] ; N293 11,1 %, N299 10,0 %,
  R2 7,7 %, N291 6,2 %, R3 5,6 %, R1 2,5 %, R4 2,1 %, N297 0,0 %.
- **L'utilisateur qui se fie aux sûrs** (information, hors de la règle). Le rejeu compte maintenant les coups omis, sautés sans
  bruit auparavant : un sûr qui en suit un compte comme faux ; un coup omis en fin de partie est compté à part, parce que la fin
  supposée est incertaine et que l'utilisateur la regarde. « Avant » est la deuxième mesure recomptée ainsi, qui annonçait 19 (1,5 %).

  | Match | Corrections, avant puis après | Sûrs, avant puis après | Sûrs faux, avant | Sûrs faux, après | IC, après | Omis en fin de partie |
  |---|---|---|---|---|---|---|
  | R1 | 14 puis 14 | 120 puis 166 | 1 (0,8 %) | 1 (0,6 %) | 0,0-3,3 | 0 |
  | R2 | 37 puis 37 | 146 puis 159 | 4 (2,7 %) | 4 (2,5 %) | 0,7-6,3 | 4 |
  | R3 | 12 puis 12 | 127 puis 129 | 1 (0,8 %) | 1 (0,8 %) | 0,0-4,2 | 1 |
  | R4 | 15 puis 14 | 189 puis 191 | 3 (1,6 %) | 5 (2,6 %) | 0,9-6,0 | 0 |
  | N291 | 36 puis 35 | 172 puis 182 | 1 (0,6 %) | 2 (1,1 %) | 0,1-3,9 | 2 |
  | N293 | 24 puis 24 | 235 puis 232 | 7 (3,0 %) | 7 (3,0 %) | 1,2-6,1 | 3 |
  | N297 | 13 puis 13 | 131 puis 132 | 0 (0,0 %) | 0 (0,0 %) | 0,0-2,8 | 0 |
  | N299 | 23 puis 21 | 169 puis 174 | 4 (2,4 %) | 8 (4,6 %) | 2,0-8,9 | 0 |
  | **Tous** | 174 puis 170 | 1289 puis 1365 | 21 (1,6 %) | 28 (2,1 %) | 1,4-3,0 | 10 |

  Les 10 coups omis en fin de partie sont les mêmes avant et après : R2 (70 deux fois, 224 deux fois), R3/155, N291/157 et 173,
  N293 (151 deux fois, 250). Les 4 sûrs qui suivent un coup omis viennent tous juste après un sûr faux : c'est peut-être la même faute
  comptée deux fois, 24 (1,8 %) sans eux. **Cet usage passe donc un peu au-dessus de 2 %**, surtout par N299 : le seuil remonté donne
  plus de sûrs, et une erreur laissée en place en entraîne d'autres. Les 2 % de la règle ne le couvrent pas.
- **Temps et mémoire**, décodage complet de N297 sur 4 fils, états compris : 31 s puis 35 s (+12 %) ; mémoire inchangée, environ
  240 Mo au plus haut ; 58 lots dans les deux cas, premier lot en moins de 1 s, plus longue attente entre deux lots 2,2 s.
- **Reste hors de vue** : un jet retiré n'est dit que par le coup voisin, sans son jet ni son instant ; la raison est `prior`, sans `seen`.
- Traits, cartes et rapports : `~/bkgm/bancs/assist-p6-3`.

#### Quatrième mesure de P6 : sous l'a priori de Grebe (#1133, point 4) — écrit avant tout chiffre

- **Pourquoi.** L'a priori est passé de gammonNet à Grebe (0-ply, mêmes température et part égale) : la carte ne nomme pas
  son a priori, donc rien n'est sûr (ADR-0126, règle 7). Traits, « changé » et suites décodées changent ; tout est refait.
- **Règle d'acceptation inchangée**, celle de P6 : matchs, population, traits, choix du seuil, conditions (a) à (d). Une seule
  passe. Non tenue : la carte n'est pas embarquée, l'ancienne reste, sans `prior`.
- **Paramètres du décodeur inchangés** : réglés sous gammonNet (R1-R4), ils ne sont pas réajustés ici.
- **Code mesuré** : le second décodage de la troisième mesure, avec deux fautes sans coup que sa relecture a trouvées muettes : un jet
  retiré avant une dernière nouvelle partie se dit sur le coup d'avant ; un jet retiré juste avant un jet saisi par
  l'utilisateur, sur la dernière Proposition d'avant (hors du rejeu, qui n'en a pas).
- **Usage confiant** : information, hors de la règle, coups omis comptés, comme à la troisième mesure.
- Il n'y a plus de compte Python à égaler, l'a priori de Python étant gammonNet : le décodeur est tenu par le match synthétique.

**Résultats** (2026-12-27), une seule passe. « Avant » est la troisième mesure, sous gammonNet.

| Match | Coups | Faux | Incertains | Basculés | Sûrs, avant puis après | Sûrs faux, avant puis après | IC, après | AUC | Brier (constante) |
|---|---|---|---|---|---|---|---|---|---|
| R1 | 215 | 17 | 28 | 15 | 166 puis 166 (77 %) | 0 puis 0 (0,0 %) | 0,0-2,2 | 0,957 | 0,047 (0,073) |
| R2 | 314 | 50 | 63 | 45 | 162 puis 161 (51 %) | 3 puis 3 (1,9 %) | 0,4-5,3 | 0,858 | 0,106 (0,134) |
| R3 | 179 | 15 | 18 | 14 | 127 puis 126 (70 %) | 0 puis 0 (0,0 %) | 0,0-2,9 | 0,919 | 0,058 (0,077) |
| R4 | 237 | 17 | 9 | 12 | 193 puis 187 (79 %) | 3 puis 2 (1,1 %) | 0,1-3,8 | 0,887 | 0,044 (0,067) |
| N291 | 304 | 43 | 34 | 39 | 183 puis 186 (61 %) | 3 puis 6 (3,2 %) | 1,2-6,9 | 0,865 | 0,098 (0,121) |
| N293 | 294 | 32 | 19 | 21 | 233 puis 232 (79 %) | 4 puis 4 (1,7 %) | 0,5-4,4 | 0,866 | 0,073 (0,097) |
| N297 | 183 | 15 | 15 | 7 | 132 puis 132 (72 %) | 0 puis 0 (0,0 %) | 0,0-2,8 | 0,965 | 0,045 (0,075) |
| N299 | 217 | 24 | 17 | 15 | 172 puis 170 (78 %) | 4 puis 3 (1,8 %) | 0,4-5,1 | 0,938 | 0,058 (0,098) |
| Réglage | 945 | 99 | 118 | 86 | 648 puis 640 (68 %) | 6 puis 5 (0,8 %) | 0,3-1,8 | 0,903 | 0,068 (0,094) |
| Neutres | 998 | 114 | 85 | 82 | 720 puis 720 (72 %) | 11 puis 13 (1,8 %) | 1,0-3,1 | 0,890 | 0,072 (0,101) |
| **Tous** | 1943 | 213 | 203 | 168 | 1368 puis 1360 (70 %) | 17 puis 18 (1,3 %) | 0,8-2,1 | 0,895 | 0,070 (0,098) |

**Règle tenue, carte embarquée** (`prior` : `grebe-483a344b-d6bd25f1`, seuil 0,0878). Au-dessus de 2 % en valeur observée : N291
(6 sur 186). Sur les neutres, l'observé (1,8 %) est sous la cible sans que l'intervalle l'exclue au-dessus.

- **Limite.** Quatrième lecture des mêmes huit matchs ; seul un match neuf donnera un taux sans biais.
- **Sans correction** (décodage complet, information) : 76 sûrs faux sur 1312, 5,8 % [4,6-7,2] ; N293 10,4 %, R2 9,2 %, N299 9,0 %,
  N291 6,7 %, R3 5,6 %, R1 1,9 %, R4 1,6 %, N297 0,0 %.
- Traits, cartes, rapports et binaires de mesure : `~/bkgm/bancs/assist-p6-4` ; ajustement : vision-proto `fae9b68`.

### P7 — Activation complète (blunderDB, Sonnet, M) — LIVRÉE, derrière le réglage expérimental

- Livre : assistant activé en cours de transcription → `services/assistTrace.js` lit la vidéo une fois (dés, événements par
  `TranscriptionEvents`, repos, trace) sur un `<video>` caché, pose la demande au rang qui suit la dernière action de
  l'utilisateur, et `assistDecoding.js` pose les lots. Progression dans `AssistProgress.svelte` (passes en %, calcul, propositions,
  problème : couleur, jet sans Repère, échec). Éteindre, changer de brouillon ou le fermer arrête les passes
  (`AbortSignal`, Worker et `<video>` fermés) et le décodage (`CancelTranscriptionAssist`, que le nettoyage de l'effet du
  panneau envoie aussi au changement de base, la demande étant remise à `null`).
- Recalage (`services/assistRecalc.js`) : correction ou insertion avant des Propositions → nouvelle demande au rang qui suit, la
  plus ancienne des deux ancres si la précédente n'a pas fini ; retrait d'une Proposition ou annulation d'un lot → `stopped`, rien
  ne repart ; confirmation d'une Proposition → rien (aussi pendant un décodage : `onlyMarksBefore`) ; suite grisée
  (`data-stale`) jusqu'au premier lot. `left` est rangé par base et par brouillon.
- Parcours dans l'ordre : « accepter jusqu'ici » s'arrête avant la première Proposition non sûre et y mène le Cursor
  (`acceptUpToPlan`) ; les sûres qui la suivent sont soulignées en pointillé et leur info-bulle le dit (`data-follows`).
- Coup non vu (`uncertain`, raison vide) : infobulle « coup non vu » (`transcription.assist.reason.unseen`).
- `chooseRest` et les vignettes vivent dans le Worker du lecteur de pions (`thumbnail`, `choose`), sans plafond d'images
  comparées ; `restPass.js` reçoit un `comparer`. `assistPass.js` (P2) garde son plafond de 12 images : c'est le repos d'avant un
  jet, pas celui de la passe complète.
- `ErrNoRepere` : « Jet sans repère », info-bulle qui dit de poser le Repère avec Maj+V ; le décodage repart de lui-même.
- Mesures (cette machine, Chromium, vidéo synthétique 854×480, aucun réseau) : passe des repos 24,2 s pour 5 min de vidéo avec un
  événement toutes les 20 s, soit 26 ms par image et 922 images (77 % de la vidéo) ; environ 4 min pour une partie de 51 min, plus
  0,1 à 0,2 s par repos lu. Trace d'une heure : 7,3 Mo (14 ms de `JSON.stringify`, 0,37 s de construction une seule fois), 6 Mo
  lus par Go en 0,21 s ; deux heures 14,5 Mo, 0,36 s. Renvoyer la trace entière à chaque recalage coûte donc moins d'une
  demi-seconde hors passage du pont Wails, non mesuré ici : pas de protocole à changer.
- Non fait, faute d'un match neuf ou d'un banc : garde de recalage à 12 px ; vrai taux d'erreur des « sûres » (P2) ; garder le doute
  de la première image quand l'adversaire peut danser ; niveau 3 de la porte de fidélité sur N297 et N299 (les vidéos sont
  sur disque, la chaîne complète dans la webview n'a pas de banc écrit : il demande les huit coins de chaque match) ; durée de
  la seconde passe sur une vraie vidéo et sous WebKitGTK.
- Double de l'utilisateur sans réponse avant l'ancre : rien n'est demandé à Go (`awaitsAnswer`), état `unanswered` ; la réponse,
  ou le double défait, repose une demande.
- Tests : vitest (`assistRecalc`, `assistTrace`, `transcriptionAssist`, `TranscriptionPanel.activation`, `assistDecoding`,
  `vision.checkerWorker`, `vision.trace`) ; e2e `transcription-activation.spec.js` (activation en cours, désactivation pendant un calcul,
  saisie de videau pendant un décodage).
- Doc : `doc/source/manuel_matchs.rst`.

### P8 — A priori : réglage, coups basculés, liste (blunderDB, Opus, M) — dès que P5 existe

- Livre : réglage « A priori du moteur » dans le panneau de configuration, **allumé par défaut**
  (dev seulement tant que la vision l'est) ; chaque coup où le candidat choisi diffère de celui de
  la lecture visuelle seule porte « à vérifier », raison « a priori », avec dans l'infobulle les
  deux coups (choisi, vu) ; la liste de ces coups se parcourt par la navigation du doute de E2,
  filtrée sur cette raison, avec son compte cliquable. Éteindre le réglage relance le décodage
  sans le terme, depuis l'ancre courante.
- Fichiers : `pkg/blunderdb/assist/decoder.go` (drapeau de bascule), panneau de configuration
  (`frontend/src/components/`, réglage du poste), `TranscriptionPanel.svelte`,
  `services/transcriptionKeys.js`, `i18n`.
- Tests : Go, rejeu assisté identique à la référence Python dans les deux réglages ; un coup
  basculé n'est jamais « sûr » ; vitest du filtre et du compte ; e2e : réglage éteint puis
  rallumé, liste parcourue.
- Rendu à P7 : poser `transcriptionDecodingStore` (`{id, trace, at}`) suffit à décoder le brouillon ouvert,
  assistant allumé (`services/assistDecoding.js` : lots posés, reprise après `until`, arrêt à la fermeture). Le
  réglage redécode depuis l'ancre de la dernière demande. Pendant un décodage, tout changement du document
  (correction, confirmation, retrait, annulation) le fait repartir seul de l'ancre, après une seconde sans
  changement. Une fois `decoded` posé, plus rien ne repart : P7 doit poser une nouvelle demande, au rang qui
  suit, après chaque correction ou insertion avant des Propositions, mais aussi après une confirmation, un
  retrait, une annulation ou un rétablissement, et une saisie en fin de document. Si la demande en place n'a
  pas `decoded`, garder la plus ancienne des deux ancres : le premier lot a déjà retiré ce qui la suit.
  Ce qui restait à décoder n'est retenu qu'en mémoire : après un redémarrage, partir du début du trou.
- Exigences pour P7, avant toute activation :
  - retirer une Proposition ou annuler un lot arrête le décodage jusqu'à une nouvelle demande ; aujourd'hui il repart
    et les repropose, contre l'exigence 3 de l'ADR-0126 (toute modification de l'assistant s'annule) ;
  - confirmer un coup déjà posé, avant le rang du prochain lot, ne relance rien : ni les rangs ni les plateaux n'ont
    changé, et un décodage complet dure de l'ordre d'une minute ;
  - `left` (`assistDecoding.js`) est rangé par numéro de brouillon : le ranger aussi par base.
- Doc : réglage et liste décrits dans `doc/source/manuel_matchs.rst` (manuel et raccourcis, à publier avec
  la vision).

### P9 — Journal et mesure de E (blunderDB Sonnet ; mesure Opus)

- Livre : journal de session du poste (IndexedDB, hors base) : frappes, clics, assistant allumé
  ou non, attentes ; export ; puis la mesure du critère sur un match neuf, protocole figé avant.
- Tests : vitest du journal.

### P10 — Apprentissage local (blunderDB, Opus, XL) — tranche tardive

- Livre : apprentissage sur les seuls coups *vérifiés* de la base (bit de E1), jamais sur une
  Proposition acceptée en bloc, en trois niveaux livrés dans cet ordre :
  1. calibration (8 coins, couleur) mémorisée par matériel, proposée à la calibration suivante ;
  2. recalibrage de la carte de doute sur les coups vérifiés ;
  3. réajustement des lecteurs de pions et de dés dans le Worker (rétropropagation écrite à la
     main sur les têtes, puis éventuellement les dernières couches), entrées recalculées depuis
     la vidéo locale aux Repères des coups vérifiés.
  Jamais de réentraînement du décodeur, de ses paramètres ni de l'a priori. Adoption : le
  nouveau modèle doit faire au moins aussi bien que le précédent sur la dernière transcription
  vérifiée, mise de côté ; sinon l'ancien reste. Historique des versions, retour à toute version
  antérieure jusqu'aux poids du binaire.
- Fichiers : table des poids appris (bump de `DatabaseVersion`, SQLite et PostgreSQL, cache de la
  base hors des exports ordinaires, ADR-0007), `pkg/blunderdb/assist/learn.go`,
  `frontend/src/vision/nets/train.js`, chargeur de P1, panneau de configuration (versions,
  retour arrière).
- Tests : gradient contre torch (différences finies) ; refus d'un modèle moins bon ; retour
  arrière ; aucun coup non vérifié dans les données ; export ordinaire sans la table ;
  `migration_test.go`.
- Doc : `doc/source/manuel_matchs.rst`.

### P11 — Paquet de contribution (blunderDB + outil du mainteneur, Opus, L) — après P10

- Livre : un export volontaire, depuis l'app, d'un fichier « paquet de contribution » : les
  vignettes recadrées de cases et de dés et leurs étiquettes, tirées des seules actions
  vérifiées (la même sélection que P10), plus en option les traces d'observations (nombres,
  sans image) pour les événements. Jamais la vidéo entière, ni une image de la salle ou d'un
  visage. L'utilisateur choisit les matchs, voit le contenu et un court texte d'accord avant
  l'écriture ; il envoie le fichier lui-même : l'app n'émet rien sur le réseau.
- Côté mainteneur, hors du binaire (vision-proto) : ingestion des paquets, contrôle de
  cohérence (une contribution fausse ou incohérente est écartée), réentraînement du modèle
  commun, adoption seulement s'il bat le modèle livré sur un banc fixe, livraison des poids
  dans une release (ADR-0110).
- On partage des données, pas des poids : des lecteurs ajustés sur des matériels différents se
  moyennent mal ; les poids appris par P10 restent un cache de la base, jamais exporté (ADR-0007).
- Tests : le paquet ne contient que des actions vérifiées ; aucune image hors des vignettes ;
  export ordinaire inchangé ; refus d'un paquet incohérent à l'ingestion.
- Doc : `doc/source/manuel_matchs.rst` (export, accord, contenu).

## Ordre

1. F0 et E1 en parallèle.
2. E2 (après E1) ; P1 et P3 en parallèle (après F0) ; P1b après P1.
3. **P2 : première tranche utile** — le lecteur de pions propose le coup des jets saisis, avec son
   doute, dans le panneau actuel.
4. P4, puis P5 (le gros morceau), **aussitôt P8**, puis P6.
5. P7, puis P9.
6. P10, puis P11.

## Décisions de l'utilisateur (2026-12-17)

- ADR-0126 acceptée.
- A priori gammonNet allumé par défaut, réglable dans le panneau de configuration ; les coups
  qu'il fait basculer sont à vérifier et forment une liste. Chiffre de la campagne (S5a, R1-R4) :
  rappel des blunders au décodage complet 0,49 sans, 0,62 avec ; mode assisté 126 corrections
  sans, 119 avec.
- Apprentissage local sur les transcriptions vérifiées, en tranche tardive (P10).

Valeurs par défaut, modifiables sans retour : seuil des sûres (≤ 2 % d'erreurs), critère de
réussite (temps actif divisé par deux), Propositions gardées à la désactivation, acceptation par
correction ou Entrée, aucune Proposition de videau hors des fins de partie supposées.
