# Étape E — transcription assistée dans blunderDB : plan des tranches

Décision de cadre : ADR-0126 (proposée) — portage dans le binaire. Tout reste derrière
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
| Recalage SIFT + RANSAC (`geometrie.Recaleur`) | à écrire (SIFT, ~1 500 lignes) ou à retirer | — | **webview si F0 le garde** | F0 mesure la chaîne Python sans recalage d'abord |
| Image de repos médiane (`repos.choisit`) | trivial | — | **webview** | pixels |
| Lecteur de pions + barre (`pions/reseau.Case`, 1,8 + 2,6 Mo) | inférence à écrire (conv 3×3, BN, ReLU, pool, linéaire) | — | **webview** | quelques centaines d'images par match : coût négligeable |
| Détecteur + 2 lecteurs de dés (`g_model`, 0,28 + 2×0,1 Mo), balayage d'échelle | mêmes couches ; ~14 000 images par heure de vidéo | — | **webview** | la passe lourde ; Workers en parallèle, Wasm SIMD si besoin |
| Pistes d'événements (`fusion/pistes.py`) sur le cache de dés | possible | **oui** | **Go** | nombres seulement ; testable sur la trace Python |
| Orientation h (`orientation_d.py`) | possible | **oui** | **Go** | nombres ; c1 est un geste |
| Vraisemblance des dés (`des_vrais`), erreur persistante, décodeur en faisceau (`s5a/decodeur.py`, `partie_video.py`) | second jeu de règles | `LegalMoves` déjà là | **Go** | ADR-0045 règle 9 ; probablement ×10 plus rapide que Python, recalage en secondes |
| A priori gammonNet e1 | — | `gammonnet` déjà là | **Go, éteint** | ADR-0108 règle 4 |
| Carte de doute S4 (logistique) | — | trivial | **Go** | ses traits sont internes au décodeur |

Les paquets : `frontend/src/vision/nets/` (inférence, chargeur safetensors float16, ADR-0110
règle 3), `frontend/src/vision/assistPass.js` (les deux passes qui produisent la trace) ;
`pkg/blunderdb/assist/` (trace, événements, orientation, décodeur, doute, sans SQL ni pixel) ;
`pkg/blunderdb/transcript/` (provenance, gestes) ; `transcription.Service.Assist`.

**La trace d'observations** (format versionné, JSON + tableaux float32 en base64) : `frames`
(instant, 8 pics du détecteur, log-probabilités des lecteurs de dés par pic), puis, après les
événements, `rests` (intervalle, instant de l'image retenue, log-probabilités du lecteur de pions
et de barre par case). Elle reste sur le poste (IndexedDB) et s'exporte en fichier pour les bancs.

**Ce qui reste dans vision-proto** : l'apprentissage, l'export des poids en safetensors float16,
la carte S4 réajustée, les traces et sorties de référence du banc de fidélité. Jamais une
dépendance d'exécution.

## La porte de fidélité (tranche F0, avant toute autre)

Le chiffre de 12 % ne vaut que pour le décodeur mesuré. Trois niveaux, chacun localise un écart :

1. **Par composant, mêmes entrées.** vision-proto exporte, pour R1-R4, N291, N293, N297, N299 :
   images d'entrée échantillonnées (vignettes de dés, cases rectifiées), sorties de chaque
   réseau, cache de dés, événements (t0, t1), orientation, sortie du décodage complet
   (`plein_*.pkl`) et rejeu du mode assisté (oracle de la campagne). Tolérances du portage :
   réseaux, |Δ log-probabilité| ≤ 1e-3 et argmax identique sur 100 % des entrées ; pistes,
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

F0 fait aussi deux mesures préalables dans vision-proto, sans réglage :
- **décodeur sans a priori** (`apriori=0`, lecteur N1) sur les huit matchs : c'est la référence
  du portage par défaut et le chiffre de la question à l'utilisateur ;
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
≈ 1,3 Go. En Go, sans a priori, la trace étant déjà calculée, on attend quelques secondes : la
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
| F0 | Banc de fidélité et références Python (sans a priori, sans recalage) | M + ~12 h de calcul | Opus | — |
| E1 | Provenance et gestes `assist_*` dans le moteur | M | Opus | — |
| E2 | Les Propositions dans le panneau, interrupteur, navigation du doute | M | Sonnet | E1 |
| P1 | Lecteur de pions et de barre en JS, deux tables, 9 gestes | L | Opus | F0 |
| P2 | Proposition du coup sur les jets saisis (première tranche utile) | L | Opus | P1, E2 |
| P3 | Lecteur de dés en JS et passe du cache de dés | L | Opus | F0 |
| P4 | Trace d'observations, pistes d'événements et orientation en Go | M | Opus | P3 |
| P5 | Décodeur en faisceau en Go, `Service.Assist`, recalage | XL | Opus | P4, E1 |
| P6 | Carte de doute S4 réajustée et portée | M | Opus | P5 |
| P7 | Activation complète : propositions de tout le match, recalage dans le panneau | M | Sonnet | P5, P6, E2 |
| P8 | A priori gammonNet, réglage séparé éteint | S | Opus | P5 |
| P9 | Journal du temps d'utilisateur et mesure de E | S + mesure | Sonnet (mesure Opus) | P7 |

Total : environ 25 à 40 jours d'ouvrier.

### F0 — Banc de fidélité (vision-proto + blunderDB, Opus, M)

- Livre : les exports de référence du niveau 1 pour les huit matchs ; les deux mesures préalables
  (sans a priori, sans recalage) ; l'outil d'export des images de la webview (page de dev derrière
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
  pas du coup légal qui y mène, sinon illégale et marquée ; Terminer n'écrit rien de `assist` ;
  `Summary` compte Propositions et douteuses.
- Fichiers : `pkg/blunderdb/transcript/{transcript.go,apply.go,upgrade.go,replay.go}`, nouveau
  `assist.go` ; `pkg/blunderdb/transcription/` ; `openapi.yaml`.
- Tests : `transcript/assist_test.go` (gestes, fusion par Repère, annulation d'un lot, saisie de
  l'utilisateur jamais touchée, montée 3 → 4) ; fuzz des gestes ; Match identique avec et sans
  provenance ; `internal/cli/parity_test.go` (`call` et `/v1`, 409).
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
  float16 ; poids N1 « tous » exportés par vision-proto ; rectification des deux tables et
  bandes ; image de repos médiane ; recalage seulement si F0 l'a gardé ; mode 8 coins de
  `VideoCalibration` et clic sur un pion du joueur 1.
- Fichiers : `frontend/src/vision/nets/`, `vision/geometry/`, `VideoCalibration.svelte`,
  `services/videoCalibration.js` ; `frontend/public/vision/` (poids) ;
  `~/src/vision-proto/export/safetensors.py`.
- Tests : niveau 1 de F0 (vitest contre torch) ; montage de la calibration (9 gestes exactement,
  réutilisée sans geste) ; `vision.architecture.test.js` (aucun runtime d'inférence).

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

- Livre : format versionné de la trace, lecture et validation ; `pistes` (paires simultanées,
  t0, t1, log-probabilités moyennes) ; orientation h ; passe 2 (images de repos par intervalle)
  déclenchée par les événements ; stockage IndexedDB et export.
- Fichiers : `pkg/blunderdb/assist/{trace,events,orientation}.go` ; `assistPass.js`.
- Tests : `go test` sur les caches Python des huit matchs : événements et orientation identiques.

### P5 — Décodeur en Go (blunderDB, Opus, XL)

- Livre : vraisemblance des dés (`des_vrais`), erreur persistante, faisceau (K 64, M 3),
  nouvelle partie et coup manqué, fin de partie avant la sortie → double refusé supposé ;
  décodage depuis une ancre ; coups définitifs rendus au fil de l'eau ;
  `Service.Assist(trace, ancre)` sur le bureau, `call`, `/v1` ; recalage.
- Fichiers : `pkg/blunderdb/assist/{decoder,dice,persist}.go`, `transcription/assist.go`,
  `internal/server/handlers_transcriptions.go`, `internal/gui/`.
- Tests : niveau 1 sur traces Python sans a priori : décodage complet identique, rejeu assisté
  (oracle porté en test) aux mêmes comptes ; parité ; bench de recalage.
- Doc : `mode_headless.rst` + huit `.po` (`transcriptions.assist`).

### P6 — Doute calibré (vision-proto + blunderDB, Opus, M)

- Livre : la carte S4 réajustée sur le décodeur porté sans a priori, en laissant chaque match de
  côté ; règle écrite avant mesure : **taux d'erreur des sûres ≤ 2 %**, au plus petit nombre de
  douteuses ; incertaines : actions écrites sans être vues. Coefficients embarqués en Go.
- Tests : AUC et Brier par match laissé de côté ; taux d'erreur des sûres ; Go = Python sur les
  traits et les probabilités.

### P7 — Activation complète (blunderDB, Sonnet, M)

- Livre : assistant activé en cours de transcription → Propositions de tout le reste du match ;
  recalage automatique sur correction ou insertion avant des Propositions, suite grisée pendant le
  calcul ; progression des passes ; désactivation qui arrête tout.
- Tests : vitest et e2e (activation en cours, désactivation pendant un calcul, saisie de videau
  gardée pendant un recalage) ; niveau 3 de la porte de fidélité sur N297 et N299.
- Doc : `doc-a-republier.md`.

### P8 — A priori, réglage éteint (blunderDB, Opus, S)

- Livre : le terme e1 (T 0,5, λ 0,5) porté, désactivé par défaut, réglage du poste.
- Tests : allumé, rejeu assisté identique à la référence Python avec a priori.

### P9 — Journal et mesure de E (blunderDB Sonnet ; mesure Opus)

- Livre : journal de session du poste (IndexedDB, hors base) : frappes, clics, assistant allumé
  ou non, attentes ; export ; puis la mesure du critère sur un match neuf, protocole figé avant.
- Tests : vitest du journal.

## Ordre

1. F0 et E1 en parallèle.
2. E2 (après E1) ; P1 et P3 en parallèle (après F0).
3. **P2 : première tranche utile** — le lecteur de pions propose le coup des jets saisis, avec son
   doute, dans le panneau actuel.
4. P4, puis P5 (le gros morceau), P6 et P8.
5. P7, puis P9.

## Question pour l'utilisateur

**Faut-il allumer l'a priori gammonNet dans le décodeur ?** Par défaut, il reste éteint (ADR-0108
règle 4). Ce que son absence coûte, d'après la campagne (S5a, R1-R4, ancien lecteur, mode assisté
sans videau) : **126 corrections contre 119, soit +7 (+6 %)**. Au décodage complet, le rappel des
blunders tombe de 0,62 à 0,49 : la synchronisation tient mieux avec l'a priori. Aucune mesure sans
a priori n'existe sur 291, 293, 297, 299 ni avec le lecteur N1 ; F0 la produit. Sur 297 et 299,
il faut s'attendre à environ 12,4 % et 14,6 % au lieu de 11,7 % et 13,8 %.

Tout le reste a une valeur par défaut, modifiable sans retour : seuil des sûres (≤ 2 %
d'erreurs), critère de réussite (temps actif divisé par deux), Propositions gardées à la
désactivation, acceptation par correction ou Entrée, aucune Proposition de videau hors des fins de
partie supposées.
