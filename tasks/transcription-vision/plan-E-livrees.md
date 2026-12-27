# Étape E — tranches livrées

Suite de `plan-E.md`, qui garde le cadre, la porte de fidélité, la règle et la mesure du doute (P6), et les tranches à
faire. Ici, ce que F0 à P5 ont livré, leurs mesures et leurs réserves ; « ci-dessus » y renvoie à `plan-E.md`. Ce qui reste
à trancher avant l'activation est repris dans la section P7 de `plan-E.md`.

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
- Doc : `doc/source/manuel_matchs.rst`.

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

### P6 — premières mesures du doute, sous gammonNet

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
