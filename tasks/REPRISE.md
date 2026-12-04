# Reprise — 2026-12-04 (après-midi) : programme avant la 0.64.0

État de reprise aussi en issue GitHub #1056 (mise à jour à chaque fusion) ; branches en cours poussées.

Décisions de l'utilisateur (2026-12-04) :
- Mode « Sauf » : sa propre couleur, accordée à la case exclue du plateau → ouvrier `style/sauf-couleur`.
- #1049 : NON (fermée, pas de journalisation des positions ré-étiquetées).
- Recherche PostgreSQL lente : à traiter AVANT la 0.64.0, banc `ssh unger@192.168.1.18` (`~/bmab-banc`),
  avec la remesure de `aw` → ouvrier `perf/recherche-pg`.
- Import de document AVANT la release : fin de lecture visible et plus rapide (`readNumbers`) + reste
  de `ERGONOMIE-2026-12.md` → ouvrier `feat/import-doc-fin-ergonomie`.
- Hygiène des types : résorber au maximum les ~1070 erreurs svelte-check → lot par zone, après
  `fix/ci-main-vert` (CI de main rouge : commentaires, budget de types, 4 e2e).
- Audit des tests : tout validé, voir `tasks/audit-tests-2026-12/DECISION.md` (D maintenant, le reste après 0.64.0).
- #1039 : maquette C VALIDÉE (recos acceptées, décisions en commentaire de #1039) → ouvrier `feat/stats-piste-c`.

---

# Reprise — 2026-12-04 (nuit) : passage des panneaux aux thèmes

Planche Composants validée par l'utilisateur le 2026-12-03 (boutons en lavis, plus de halo
autour des dés du Duel : zone de clic invisible seule). Décisions consignées dans
`tasks/themes/JETONS.md`. Lots traités par `/traiter-lot`, un ouvrier par lot, revue Opus.

- **Fusionnés et poussés** : lot 0 (boutons en lavis, encre locale du destructif en sombre,
  dés), 1 (Évaluation, jeton `--color-played`), 2 (Recherche et bibliothèque), 3 (Stats :
  séries, `--grade-*`, presse-papiers en thème clair fixe), 4 (Matchs, `--color-cube-row`),
  5 (Entraînement), 6 (Transcription et vidéo). `.color-token-budget` : 62 → 5.
- **Lots 7 (Direction de tournoi) et 8 (palette du plateau)** : fusionnés et poussés après
  un renvoi de revue chacun. Le lot 8 ajoute `bar` et `outline` à la palette persistée
  (`omitempty`, une ancienne config se charge telle quelle) ; numéros de points et ombre suivent
  la page, hors palette. `bar`/`outline` absents de l'onglet Couleurs : à décider.
- **2026-12-04, fusionnés et poussés** : jeton `--color-exclude` (magenta) du mode « Sauf » ;
  case exclue du plateau en magenta (`MARKS_ON_LIGHT/DARK`) ; texte du plateau en thème sombre
  (pips, scores, sortis, videau : encre explicite, C-X C-X par `snapshotBoardSVG`, test
  `boardTextContrast`). Décision : lavande des lignes de videau validée.
- **2026-12-04 (jour), fusionnés et poussés** : `feat/couleurs-barre-contour` (barre et contour
  dans l'onglet Couleurs ; valeur de thème suivie sans être figée, `pinned` = réglages seuls,
  tenue au redémarrage et à la réinitialisation) puis `feat/plateaux-sombres-b` (tapis clair pour
  Graphite, Nuit, Monochrome ; fond du plateau peint ; bascule du bureau sous `system`).
- **Décisions de l'utilisateur (plateaux B, 2026-12-04)**, maquette page « Plateaux B — à trancher »
  (artefact Design 13bd537e) : flèches de coups foncées (`#a8381a`, `#3d3d3d`, `#2c5aa8`) à liseré
  blanc sur les tapis moyens ; contour de Nuit `#37465f` validé ; migration des palettes enregistrées
  identiques à l'ancienne palette du thème (toute couleur modifiée → intacte) ; impression toujours
  dans la palette « Imprimable » (copie et export d'image gardent l'écran). FUSIONNÉ (a900f744a) :
  `boardTone` sombre/moyen/clair, `MARKS_ON_MID` (illégal `#a3245c`), migration dans
  `initBoardColors` ; l'impression ne dessine aucun plateau (`printsheet`), rien à faire.
  Fragile : tapis B à 0,19 pour un seuil de 0,18.
- **Import de document** : diagnostic fait (`tasks/import-document/DIAGNOSTIC-2026-12-04.md`). Décision de
  l'utilisateur (2026-12-04) : enchaîner (1) mesures sur machine calme (Robertie 501, Magriel 1976),
  (2) « Opening » : progression immédiate + passes préalables supprimées — ouvrier sur
  `feat/import-doc-ouverture`, (3) lecture des pages en parallèle + `normalize` allégé, relevé
  identique octet pour octet sur les 18 livres. (2) FUSIONNÉ (936c6dede, premier signal 2,5 s → 0,13 s).
  (1)+(3) : ouvrier Opus sur `feat/import-doc-parallele` (worktree `../blunderDB-import-doc-parallele`),
  FUSIONNÉ (60ee5d550) après une revue Opus et un renvoi : ×2,6 à 4 ouvriers (Robertie 89 → 32 s,
  Magriel 347 → 130 s, 2 Go) ; budgets de décodage par page (déterministes, plus de limite par livre) ;
  ouvriers = min(GOMAXPROCS/2, mémoire, 4), 2 si mémoire inconnue, cgroup v2 respecté ; 18/18 relevés
  identiques à main (Masterclass déjà en échec → #1055). `readNumbers` (≈ 10 s, sans progression) non fait.
- **Plateau sous `system` FUSIONNÉ** (bug utilisateur : appli claire, plateau sombre) : palette affichée =
  plateau du thème résolu + réglages de l'utilisateur (`BoardColors.Set`, Go `config.go`) ; ADR-0038
  point 3 amendé. Copie des fichiers `wails dev` non commités : scratchpad `wails-local/local.diff`
  (régénérés par `wails dev`, inutile de les restaurer).
- **Recherche `aw` FUSIONNÉE** (14b2a613d) : `awayGameCond` + refus `ErrScoreOfPlayedPosition` ; la revue a
  corrigé les parties au score initial ≥ longueur (BMAB match 18214), gardées. p95 non remesuré après ce
  correctif ; recette mochy de #965 à rejouer côté gammonGo.
- **Suite demandée** : fluidité, suivi et vitesse de l'import de document — commencer par mesurer
  (temps et mémoire par phase et par page sur un livre long), inventorier ce qui reste des
  propositions de `tasks/import-document/ERGONOMIE-2026-12.md`, puis proposer un lot chiffré.
- **Piège** : sous plusieurs ouvriers, la machine sature (charge 45-68) et vitest échoue par délais
  et budgets de temps ; relancer seuls les fichiers en échec avant de conclure.
- **Littéraux à zéro FUSIONNÉ** (`.color-token-budget` = 0) : voile de dépôt en `--color-primary`/`--color-on-primary`,
  message en édition de `CommentPanel` en `--color-mark`. Reste la release 0.64.0 (accord de l'utilisateur).
- **Question ouverte à l'utilisateur** : le mode « Sauf » de la Recherche est en `--color-danger`
  (rouge réservé au destructif) : lui donner son propre jeton ?
- Un `wails dev` tournait dans le checkout principal : `go.mod`, `go.sum`, `wailsjs/` et
  `package.json.md5` modifiés, non commités — ne pas les committer.

---

# Reprise — 2026-12-03 (soir)

État de main (1bfd65761) au 3 décembre, pour reprendre depuis GitHub sur un autre poste.
Rien n'est en cours : aucune branche ouverte, tout est fusionné et poussé.

## Fusionné dans ce lot (pour la 0.64.0)

- Import de document clos : modale qui tient dans la fenêtre, ouverture immédiate, Annuler
  effectif, ajout manuel de bout en bout, collection de destination ; piles chiffrées. Mesure
  finale sur la réserve verte : 0 sûre fausse sur 54 (#1052 fermée, rapport en commentaire).
- Duel : cadence personnalisée ; réglages Animation et « valider par clic sur le fond » dans ⚙ ;
  Trace retirée ; boutons de videau sur le plateau ; bande de partie (Pile, Abandonner ▾, Pause,
  Annuler) ; Duel en série (Répéter N, bilan). Résultat d'une partie fixé par l'Arbitre Go
  (`duel.Ending` : Winner, Result, Points ; `Decision.ResignPoints`).
- Éval/Scores sans encarts ; phrases d'aide → infobulles.
- Thèmes, étape 1 : 8 thèmes, jetons par rôle, styles partagés (`tasks/themes/JETONS.md`).
- Correctif PostgreSQL du ré-étiquetage des plans de jeu (#1038) : lots ensemblistes par tenant,
  aucun verrou long, curseur de reprise `metadata.game_type_relabel_pending`.

## Avant la release 0.64.0 (décision utilisateur : release complète et propre)

1. Valider la planche « Composants » de la maquette Design (artboards `Comp-*`, page Ambiances).
2. Basculer tous les panneaux aux nouveaux thèmes, lot par lot selon `tasks/themes/JETONS.md`
   (un ouvrier par lot, revue, fusion) jusqu'à ne plus avoir de couleur en dur.
3. Release 0.64.0 (skill `release-blunderdb`), publication avec accord.

## En attente d'une décision de l'utilisateur

- #1049 : journaliser ou non dans `change_log` les positions ré-étiquetées (presque toute la
  bibliothèque sur une grosse base). Piste : `set_config('blunderdb.applying_at', …)` dans la
  transaction du lot, comme le rattrapage best_move.
- Recherche PostgreSQL lente sur le banc BMAB smith (case O3 de gammonGo #3479, moteur
  1bfd65761) : p95 structure+pips 7,2 s, structure+gain 7,7 s, structure+erreur 4,8 s (cible
  250 ms), une erreur sur « exact », n < 102 sur les cas structure+. L'accès à smith demande
  l'accord de l'utilisateur ; dans la 0.64.0 ou après, à trancher.

## Pièges

- Tests PostgreSQL : `-tags postgres`, sinon ils ne tournent pas.
- Conflits `help/*.bin` : régénérer par `make help` (`.venv/bin` dans le PATH), jamais à la main.
- Un `git stash` local (« artefacts locaux make dev », go.mod en Wails 2.17.0) n'est que sur le
  poste d'origine : à jeter.

---

# Reprise — 2026-11-26

État de main au 26 novembre, pour reprendre depuis GitHub sur un autre poste.

## État

- Lot du 2026-11-26 **clos** : toutes ses issues sont fusionnées (#987-#997 et #1006). Release
  **0.60.0** préparée sur `release/0.60.0` (détail : `git log --oneline 0.59.0..main`) :
  - **Cartes des jets et des scores** : trois paliers 0 → 1 → 2 plis, cache, précalcul en fond de
    la carte un jet plus bas, priorité aux calculs affichés (ADR-0120), panneau Calculs.
  - **ArkID**, **archive papier** en codes QR, **feuille de match** et **listes de positions**
    imprimables avec leur code de réimport (#987).
  - **Import de document** : relevé v2, lecteur de structure, PDF scannés, assistant graphique avec
    revue, défauts appris par document, JPEG 2000 et JBIG2 en Go pur (#993, #997).
- Issues ouvertes : #998-#1005 (défauts de lecture de l'import de document trouvés par la
  mesure), #846 (poste Windows), #858 et #870 (vision).

## CI

- Cycle d'import de transcript cassé (paquet `matrender`) ; #973 et #976 fermées.
- `document/structure` tourne dans son propre lot, sans `-race`.
- Proposé, non fait : `TestImportStoredRowsAreStable` dans le job `test-postgres` de `build.yml`
  (≈ 35 s). Autres suivis : `tasks/BACKLOG.md`.

## #959 — fusionnée le 20

Détail des mesures au banc : corps de la PR #959 et `~/bmab-banc/RAPPORT-959.md` sur mochy. Banc
laissé en schéma 072, réglages levés ; sauvegarde d'avant montée :
`~/bmab-banc/sauvegarde/pgdata-nvme-0.55.0-avant-959-20261120`. Suites : #965 (tri par pips ASC
sur structure, p95 518 ms pour ≤ 250 ; filtre de match × colonne rare au-dessus de la borne).
Suivi possible, non exigé : une fonction `SECURITY DEFINER` qui ne monte que
`min_reader_version`, au lieu de `INSERT, UPDATE` sur `metadata` pour `blunderdb_loader`.

## Chantier vision — en pause, bloqué hors dépôt

Fait jusqu'au 2 nov. : lot V0, V1.0, lot V1 livré (noyau Worker, géométrie, automates,
calibration, ligne de temps, dHash de l'overlay, doc) ; la vision est exclue des versions
publiées (857d10d17).

- **V1.7 (#858) rouge** : détection census F1 0,046 contre les Repères (match 285), gain de
  navigation 2,4 % ; après #868 et réglage par rejeu, 0,37 pour un hasard de 0,28.
- **Détecteur de dés appris (#870)**, insensible à la couleur, trois matériels (v1/v2 BMAB Paris,
  v3 match 286, v4 match 287) : la détection dépasse le hasard sur matériel non vu avec deux
  matériels à l'entraînement (F1 0,54–0,60 contre 0,35–0,38) ; la **lecture des valeurs ne suit
  pas** (8–22 % de paires exactes) ; 4–6 faux positifs/min. Pas de révision des ADR-0109/0110,
  pas de fusion V1/V2.
- **Avant de trancher** : un 4ᵉ matériel, le lecteur mesuré seul sur des dés bien localisés,
  plus de jets étiquetés en valeurs sur v3 et v4.
- Prototypes (`~/src/vision-proto/`) et notes de banc (`~/bkgm/bancs/`) : accessibles de
  nouveau ; la campagne `~/bkgm/bancs/campagne-materiels/ETAT.md` fait foi (fusion pions + dés).

## Prochaines étapes

1. **Lot suivant proposé : #998-#1005**, les défauts de lecture de l'import de document trouvés
   par la mesure : pions dessinés en lettres X/O (#998), videau dessiné (#999), plateau de sortie
   (#1000), dés comptés dans l'image (#1001), contexte en légende sans couche texte (#1002),
   police Snowie (#1003), Masterclass (#1004), score imprimé non lu en entier (#1005).
2. Essai réel imprimer-plier-scanner de l'archive papier.
3. Vision (#858, #870) et #846 : en pause, inchangés.

## Pièges

- Conflits `.po` de `mode_headless` : prendre l'union des msgid, puis `doc-po-update`.
- e2e : port libre, `--workers=1`, `--timeout=40000`.
- `npm run check:types` local compte environ 4 erreurs de plus que la CI ; `fake-indexeddb`
  manquant dans `node_modules` fait échouer deux tests vision : `npm install`.
