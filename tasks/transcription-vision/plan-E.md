# Étape E — transcription assistée dans blunderDB : plan des tranches

Décision de cadre : ADR-0126 (acceptée le 2026-12-17) — portage dans le binaire. Tout reste derrière
`VISION_AVAILABLE` (`frontend/src/vision/available.js`, vrai seulement sous `make dev`), sauf les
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

### F0 — Banc de fidélité (vision-proto + blunderDB, Opus, M)

- Livre : les exports de référence du niveau 1 pour les huit matchs ; les deux mesures préalables
  (sans a priori et sans recalage, pour information) ; l'outil d'export des images de la webview (page de dev derrière
  `VISION_AVAILABLE`, à côté de `VisionBenchExport`) ; le verdict du niveau 2 sur la source
  d'images, avec la chaîne Python. Les seuils ci-dessus figés dans `coulisses/e-f0/JOURNAL.md`
  avant toute mesure.
- Fichiers : `~/src/vision-proto/export/` ; `frontend/src/services/visionBenchExport.js`,
  `VisionBenchExport.svelte` ; fixtures sous `pkg/blunderdb/assist/testdata/` et
  `frontend/src/__tests__/fixtures/vision/`.
- Tests : rejeu Python de l'export = sorties de la campagne (contrôle IDENTIQUE sur
  `plein_n1_N29x.pkl`) ; vitest de l'export.
- Doc : aucune (dev).
- Porte : niveau 2 tenu, sinon on corrige la source avant P1.

### E1 — Provenance et gestes (blunderDB, Opus, M)

- Livre : `Action.Assist {State, Reason}` ; `FormatVersion` 4 et sa montée ; `assist_propose
  {At, Actions}` (remplace les Propositions après `At`, garde les actions de l'utilisateur,
  fusionnées par Repère, un double avant un jet au même instant), `assist_withdraw {At, To}`,
  `assist_accept {To}` ; correction en place et Entrée acceptent ; position d'arrivée sans pas →
  pas du coup légal qui y mène, sinon illégale et marquée ; provenance à quatre valeurs (saisie
  ou corrigée, acceptée une à une, acceptée en bloc, non relue) ; à Terminer, le seul bit
  *vérifié* par coup (vrai pour les deux premières), réservé à P10 : bump de `DatabaseVersion`,
  `migrate_X_to_Y`, colonne SQLite et PostgreSQL, hors des exports ; `Summary` compte
  Propositions et douteuses.
- Fichiers : `pkg/blunderdb/transcript/{transcript.go,apply.go,upgrade.go,replay.go}`, nouveau
  `assist.go` ; `pkg/blunderdb/transcription/` ; `pkg/blunderdb/database/db_migration.go`,
  `storage/sqlite/schema_sqlite.go`, `storage/postgres/migrations/` ; `openapi.yaml`.
- Tests : `transcript/assist_test.go` (gestes, fusion par Repère, annulation d'un lot, saisie de
  l'utilisateur jamais touchée, montée 3 → 4) ; fuzz des gestes ; Match identique avec et sans
  provenance hors bit *vérifié* ; bit vrai seulement pour saisie, correction et acceptation une à
  une ; `migration_test.go` ; contrat des deux backends ; export sans le bit ;
  `internal/cli/parity_test.go` (`call` et `/v1`, 409).
- Doc : `mode_headless.rst` + huit `.po`.

### E2 — Les Propositions dans le panneau (blunderDB, Sonnet, M)

- Livre : rendu des sûres et des douteuses, raison en infobulle, compteur cliquable,
  précédente et suivante douteuse, « accepter jusqu'ici », « retirer les propositions »,
  avertissement compté à Terminer, interrupteur « Assistant » (sans effet tant que P2 n'est pas
  là). Le rendu des Propositions vaut quelle que soit leur source.
- Fichiers : `TranscriptionPanel.svelte`, `TranscriptView.svelte`, `TranscriptionModeBadge.svelte`,
  `TranscriptionTheatre.svelte`, `services/transcriptionKeys.js`, `i18n`.
- Tests : `TranscriptionPanel.assist.test.js` (montage ; sans Proposition, rendu et effets de
  touches identiques à avant) ; `transcriptionKeys` ; e2e `transcription-assist.spec.js` sur un
  brouillon importé avec Propositions ; budgets d'ux de la saisie manuelle inchangés.
- Doc : `doc-a-republier.md`.

### P1 — Lecteur de pions en JS (blunderDB + vision-proto, Opus, L)

- Livre : couches (conv 3×3, BatchNorm repliée, ReLU, max-pool, linéaire), chargeur safetensors
  (poids float32) ; poids N1 « tous » exportés par vision-proto ; rectification des deux tables et
  bandes ; image de repos médiane ; le chargeur lit un modèle par (sorte, version), version 0 =
  poids du binaire, pour que P10 n'ait qu'à ajouter une source ; mode 8 coins de `VideoCalibration` et
  clic sur un pion du joueur 1. La rectification reçoit l'homographie du recalage (P1b).
- Fichiers : `frontend/src/vision/nets/`, `vision/geometry/`, `VideoCalibration.svelte`,
  `services/videoCalibration.js` ; `frontend/public/vision/` (poids) ;
  `~/src/vision-proto/export/safetensors.py`.
- Tests : niveau 1 de F0 (vitest contre torch) ; montage de la calibration (9 gestes exactement,
  réutilisée sans geste) ; `vision.architecture.test.js` (aucun runtime d'inférence).

### P1b — Recalage des images (blunderDB + vision-proto, Opus, L) — après P1

- F0 l'a gardé : sans lui, N299 demande 3 interventions de plus et N291 5, pour 1 au plus permise.
- Méthode : 400 coins de Shi-Tomasi au plus sur l'image de calibration, dans l'enveloppe des deux
  tables élargie de 12 %, suivis par Lucas-Kanade pyramidal dans l'image puis en retour (gardés à moins
  de 1 px de leur départ). Une similitude par RANSAC à 3 px dit lesquels ont bougé ensemble ;
  l'homographie est ajustée sur eux par moindres carrés. Avec une homographie tirée au RANSAC, comme dans
  la chaîne Python, des coins du rebord ou de la table envoyaient des cases du plateau à 15 à 40 px de leur
  place. Le suivi de coins remplace SIFT ; avec l'homographie au RANSAC, la chaîne Python était dans la
  tolérance du niveau 2 (N297 23, N299 32, N291 + N293 89).
- Livre : `prepareRegistration(image, tables)`, une fois sur l'image de calibration (`player1.ms`), et
  `registerFrame(référence, image)` → `{ homography, points, inliers }`, l'homographie dans la
  convention de `rectifyBoard`. `homography` est null quand le plateau n'est pas retrouvé (moins de
  10 coins suivis ou d'accord, plateau retourné ou d'aire changée du double) : l'appelant ne lit
  pas l'image, il ne la prend jamais pour une image sans mouvement.
- Branché dans le Worker du lecteur de pions (`checkerWorkerCore.js`), donc hors du fil de la page, et nulle part ailleurs :
  la chaîne Python ne recale que l'image de repos choisie, juste avant de la redresser. La passe des dés lit l'image telle
  quelle, comme le choix de l'image de repos. Un message `calibrate` porte l'image des coins ; `board` recale sur elle.
- Image non recalée : aucune lecture, et aucune autre image n'est essayée à sa place. Pour un jet saisi, la fenêtre compte comme
  lue sans lecture ; pour la passe des repos, l'événement n'a pas de repos ; pour la couleur, rien à recaler.
- Les repos gardés dépendent de l'image des coins : `calibrationMs` entre dans leur signature, et leur version de chaîne monte à 2.
  Le cache des dés ne change pas.
- Fichiers : `frontend/src/vision/geometry/{registration,opticalFlow}.js`, `vision/checkerWorkerCore.js`.
- Tests : contre OpenCV sur images synthétiques (`vision-proto/export/recalage_js.py`) ; images réelles
  et niveau 2 hors du dépôt (`coulisses/e-f0/p1b/`, variante `m`).
- Mesure contre la position vraie du plateau, sur 1 315 images de repos de N291, N293, N297 et N299 : 10 images ont
  un coin à plus de 8 px (un quart de case), contre 71 avec l'homographie au RANSAC et 128 avec SIFT.
- Niveau 2 avec ce code : N297 23, N299 32, N291 50, N293 39, soit 144 interventions, autant qu'avec SIFT.
- Coup proposé (P2), sept matchs, 1 446 coups, sans puis avec recalage : sûres justes 1 125 puis 1 260 au jet suivant, fausses 3
  et 3 ; R3, dont la caméra bouge, passe de 70 à 139. Sur ces 16 055 lectures, aucune n'a été refusée, mais
  plusieurs sont fausses : 28 s'écartent de plus de 12 px de la médiane de leur coup, 26 sur N299 ; quatre regardées, quatre décalées.
  Aucune « sûre » fausse n'en sort sur les coups regardés (85, 86, 151 et 195).
- Durée dans un Worker sous WebKitGTK, machine chargée : 0,11 à 0,19 s par image (médianes), pour 0,9 à 1,0 s de lecture entière, et 0,2 à
  0,5 s une fois pour l'image des coins. Par jet saisi, une image par fenêtre de 3 s ; par match, une par événement, soit moins d'une minute
  pour 300.
- Réserve : quand les coins d'accord sont peu nombreux ou presque alignés, l'homographie reste indéterminée
  et peut partir à plus de 50 px (2 images sur 2 438, huit matchs). `inliers` ne le signale pas de façon sûre.
- Garde à trancher avant P7, sur un match neuf : refuser une image dont l'homographie s'écarte de plus de 12 px de la similitude
  aux coins. Ce seuil a été choisi sur ces mêmes matchs.
- Défauts du coup proposé, corrigés sans toucher à un seuil : la réponse adverse se confirme sur une seconde image, et entre les deux seule
  une image aussi nette dans l'autre sens la contredit (N299, coup 68) ; quand l'adversaire ne peut jouer aucun de ses jets, le coup
  suivant du même joueur tient lieu de réponse (R1, coup 191) ; un « sûr » passe à vérifier dès qu'une image n'a pas de plateau retrouvé ; la calibration note
  l'instant du premier clic et recommence si la vidéo a bougé. Mêmes sept matchs, en échantillon : 1 261 sûres justes et 2 fausses au
  jet suivant, 1 137 et 3 avec 15 s d'avance, aucune fausse nouvelle.
- Reste, quand l'adversaire peut danser sans y être forcé : compter aussi le coup suivant du joueur gagne 87 sûres justes à
  15 s d'avance, mais en rend deux fausses (N291 coup 70, R1 coup 164). Cause : l'adversaire qui rentre après une frappe peut
  laisser le plateau d'un autre coup du même jet ; la première image le met à vérifier, la deuxième oublie ce doute. Garder ce doute
  d'abord, et le mesurer sur un match neuf.
- Réserves de la relecture sur le coup proposé, traitées sans toucher à un seuil. Mêmes sept matchs, en échantillon : 1 261 sûres justes et
  2 fausses au jet suivant, 1 137 et 3 avec 15 s d'avance.
  - les deux images qui terminent la lecture doivent montrer une même réponse ; une autre réponse prend la place de la première ;
  - « plateau non retrouvé » est transmis à Go (`Reading.notFound`), qui seul met le coup à vérifier ;
  - calibration interrompue : « La vidéo a bougé » ; le premier clic est ignoré tant que la vidéo cherche son image.
- Reste, à trancher avant P7 : un « sûr » faux est possible quand une tête imite une réponse sur un coup d'essai et que le vrai coup
  n'est jamais vu nettement avant la réponse adverse. Ne protéger le coup que d'une seule image peu nette le corrige, mais coûte une sûre
  juste sur 1 261 au jet suivant et, ajouté au code livré, 70 sur 1 137 à 15 s d'avance (6 %), pour une fausse de moins : règle
  écrite, mesurée, retirée. À juger sur un match neuf.
- Reste : le premier clic de la calibration est ignoré sans signe tant que la vidéo cherche son image.

### P2 — Proposition du coup sur les jets saisis (blunderDB, Opus, L) — première tranche utile

- Livre : assistant activé, quand l'utilisateur tape un jet, une seconde `<video>` cachée lit
  l'intervalle qui suit jusqu'au jet suivant, en tire l'image de repos et les log-probabilités
  des cases ; Go choisit parmi les coups légaux de ce jet (`TranscriptionCandidates`, ADR-0111
  règle de discrimination, sans équité) et écrit une Proposition de coup, avec son doute tiré de
  la marge entre premier et second candidat, calibrée par vision-proto sur les huit matchs (même
  cible de taux d'erreur des sûres). La validation implicite par le jet suivant prend ce coup au
  lieu de la ligne 0 du moteur seulement s'il est sûr.
- Fichiers : `frontend/src/vision/assistPass.js`, `TranscriptionPanel.svelte` ;
  `pkg/blunderdb/assist/discriminate.go` ; `transcription.Service`.
- Tests : Go, sur cases Python : coup choisi = celui du lecteur Python ; vitest de la passe ;
  e2e sur une courte vidéo de fixture.
- Mesure d'information : coups proposés justes, taux d'erreur des sûres, sur R1-R4.

### P3 — Lecteur de dés et cache (blunderDB, Opus, L)

- Livre : détecteur et lecteurs de dés, balayage d'échelle sur 80 images, pics, cache à 4 img/s
  sur toute la vidéo dans plusieurs Workers ; reprise après interruption ; durée mesurée (cible :
  moins que la durée de la vidéo ; Wasm SIMD seulement si la cible n'est pas tenue).
- Fichiers : `frontend/src/vision/nets/dice.js`, `assistPass.js`, `worker.js`.
- Tests : niveau 1 (vitest contre torch) ; reprise ; niveau 2 sur le cache.

### P4 — Trace, événements, orientation en Go (blunderDB, Opus, M)

- Livre : la trace, format 1 (`assist.ParseTrace`, qui la vérifie ; `buildTrace` l'écrit, son JSON est
  aussi le fichier d'un banc) ; les événements (`Trace.Events` : t0, t1, log-probabilités moyennes
  par dé, et les images et pics dont ils viennent) ; l'orientation sans position connue
  (`OrientFromStarts`, à côté de `Orient` : les deux rendent une `View`) ; la passe des repos
  (`restPass.js`), gardée dans IndexedDB, qui lit le plateau avant chaque événement.
- Ce que la vidéo n'a pas montré est dans `DiceCache.Unseen` : aucun événement n'y veut pas dire
  « pas de dés ». `Black` et `EndMS` en donnent la raison ; `Trace.RestsOf` rend nil pour un événement
  sans image de repos lisible.
- Seule méthode exposée : `TranscriptionEvents`, du bureau, entre les deux passes. Le reste sort avec
  `Service.Assist` (P5).
- Fichiers : `pkg/blunderdb/assist/{trace,events,orientation}.go` ;
  `frontend/src/vision/{restPass,trace,passStore}.js`.
- Tests : événements et orientation identiques à Python, sur la fenêtre de N297 en CI et sur les huit
  matchs avec `BLUNDERDB_ASSIST_MATCHES=<vision-proto>/export/sorties go test ./pkg/blunderdb/assist
  -run WholeMatches`.
- Réserve : la passe des repos capture toutes les images entre deux événements, comme la référence ;
  elle parcourt donc à nouveau l'essentiel de la vidéo. Durée à mesurer en P7.
- Réserve : `chooseRest` tourne sur le fil de la page. Dix minutes sans événement la gèlent 1,8 s, une
  heure 12 s avec 276 Mo de vignettes.

### P5 — Décodeur en Go (blunderDB, Opus, XL)

- Livre : vraisemblance des dés (`des_vrais`), erreur persistante, faisceau (K 64, M 3),
  nouvelle partie et coup manqué, fin de partie avant la sortie → double refusé supposé ;
  décodage depuis une ancre ; coups définitifs rendus au fil de l'eau ;
  terme a priori e1 (gammonNet en processus, avec cache) et, par coup, le candidat qu'aurait
  choisi la lecture visuelle seule ; `Service.Assist(trace, ancre, options)` sur le bureau,
  `call`, `/v1` ; recalage.
- Doit appeler `Trace.Dice.Unseen()` : `TranscriptionEvents` ne rend pas les trous. Un jet peut manquer
  dans un trou, et un repos pris avant un trou ne montre pas forcément le plateau du jet qui le suit.
- Fichiers : `pkg/blunderdb/assist/{decoder,dice,persist}.go`, `transcription/assist.go`,
  `internal/server/handlers_transcriptions.go`, `internal/gui/`.
- Tests : niveau 1 sur traces Python, a priori allumé (référence) puis éteint (information) :
  décodage complet identique, rejeu assisté (oracle porté en test) aux mêmes comptes ; parité ; bench de recalage.
- Doc : `mode_headless.rst` + huit `.po` (`transcriptions.assist`).
- Référence figée : décodeur S5a « d+a+e1 » (`desv=1 persist=1 apriori=1`, K 64, M 3), lecteur N1, gel T1
  `16a6826`, mode assisté `acc/assiste_inc.py`. Rejeu : `tools/vision/decoder_reference.py` écrit la
  référence de chaque match dans un dossier hors du dépôt, puis
  `BLUNDERDB_ASSIST_MATCHES=<dossier> go test ./pkg/blunderdb/assist -run WholeMatches -timeout 60m`.
- En CI, la fidélité tient sur un match que personne n'a joué : `tools/vision/synthetic_reference.py` tire une
  trace au hasard et garde ce que Python en décode (`testdata/synthetic.json`, a priori allumé et éteint). Le
  test compare la suite des coups et le score, à la précision du float32 des dés.
- Deux écarts voulus avec Python, et leurs seules exceptions, écrites dans les tests : une de plus ou de moins
  les fait échouer. Chacune disparaît une fois l'entrée en cause prise à Python.
  - Le masque des cases hors de l'image est indexé par point en Go, par case en Python (bogue de la référence).
    Seul R1 a de telles cases : 6 étapes de son décodage a priori allumé diffèrent.
  - Le softmax des dés arrondit le dernier bit d'un float32 autrement, ce qui départage les chemins à égalité
    exacte, a priori éteint : 2 étapes du décodage de N297, et le rejeu de R1, qui demande 14 interventions
    contre 13.
- Un jet saisi ou inséré à la main reçoit un Repère dès que la vidéo est prête. `Service.Assist` refuse donc
  de repartir d'un jet qui n'en a pas (`ErrNoRepere`) plutôt que de proposer un doublon. Restent sans Repère
  un jet saisi avant d'attacher la vidéo, ou d'un brouillon importé : P7 dit alors à l'utilisateur quoi faire.
- Ce que `Service.Assist` rend à P6-P8 : des lots à poser par `assist_propose`, chacun dans l'état de P6 ; les fins de
  partie supposées (`uncertain`, raison `gameEnd`, une clé à mettre en mots) ; `seen`, le coup des images seules
  là où l'a priori en a changé ; `until`, le premier jet de l'utilisateur, où le décodage s'arrête.
- Réserve : le bureau renvoie la trace entière à chaque recalage (`StartTranscriptionAssist`). À mesurer en P7.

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

#### Mesure de P6 (2026-12-21), une seule passe après la règle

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

**Règle tenue.** Au-dessus de 2 % en valeur observée : R2 et N293. Aucun match n'a assez de sûrs pour prouver seul
qu'il est sous 2 % : le meilleur intervalle monte encore à 2,8 %.

- **Sans correction** (décodage complet, information) : 66 sûrs faux sur 1199, 5,5 % [4,3-7,0] ; N293 11,0 %, N299 7,9 %,
  R2 6,2 %, R3 5,3 %, N291 4,2 %, R1 3,2 %, R4 1,6 %, N297 0. Les 2 % ne valent donc que pour un coup dont tout ce qui
  précède est juste. Après une erreur non corrigée, le décodeur se trompe avec assurance.
- **Pour P7** : ne pas présenter comme acquis les sûrs qui suivent un coup douteux non vérifié (parcours dans l'ordre,
  recalage après chaque correction) ; ne pas proposer d'accepter en bloc les sûrs au-delà du premier douteux.
- A priori éteint : carte non mesurée, aucun coup n'est sûr.
- Un incertain sans raison (`reason` vide) est un coup non vu : l'infobulle reste à mettre en mots.
- Réserve : le lecteur, le décodeur et ses réglages R1-R4 datent d'avant ; à réajuster à chaque changement de réseau.
- Rejeu : `BLUNDERDB_ASSIST_MATCHES=<réf.> BLUNDERDB_ASSIST_TRAITS=<dossier> go test ./pkg/blunderdb/assist -run
  TraitsOfEveryPlay -timeout 60m`, puis `doubt/fit.py <dossier> pkg/blunderdb/assist/doubt.json` de vision-proto, puis
  `tools/vision/synthetic_reference.py`. Traits et rapport : `~/bkgm/bancs/assist-p6`.

### P7 — Activation complète (blunderDB, Sonnet, M)

- Livre : assistant activé en cours de transcription → Propositions de tout le reste du match ;
  recalage automatique sur correction ou insertion avant des Propositions, suite grisée pendant le
  calcul ; progression des passes ; désactivation qui arrête tout.
- Doit arrêter le décodage (`CancelTranscriptionAssist`) quand l'utilisateur change de base ou ferme le
  brouillon : le bureau ne l'arrête que pour un nouveau décodage, et ses lots iraient au brouillon du même
  numéro dans l'autre base.
- Doit sortir `chooseRest` (et les vignettes) du fil de la page, dans un Worker, sans plafonner le nombre
  d'images comparées : la référence les compare toutes, un plafond choisirait d'autres repos.
- Tests : vitest et e2e (activation en cours, désactivation pendant un calcul, saisie de videau
  gardée pendant un recalage) ; niveau 3 de la porte de fidélité sur N297 et N299.
- Doc : `doc-a-republier.md`.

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
- Doc : réglage et liste décrits dans `doc-a-republier.md` (manuel et raccourcis, à publier avec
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
- Doc : `doc-a-republier.md`.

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
- Doc : `doc-a-republier.md` (export, accord, contenu).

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
