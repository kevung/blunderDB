# Audit des tests frontend de blunderDB (lecture seule, 2026-12-04)

Périmètre : 500 fichiers vitest (73 193 lignes, environ 4 200 appels `it`/`test` littéraux ; les 5 546 tests comptent aussi les `.each`) et 91 specs e2e (9 235 lignes).

Méthode :
- Un digest par fichier (sujet du commit de création, titres `describe` et `it`) a été produit, puis réparti en trois lots lus par trois agents en parallèle.
- Les fichiers ont ensuite été ouverts par plages là où le titre ne suffisait pas.
- J'ai vérifié trois affirmations par sondage. Le corpus de recherche partagé avec Go compte bien 128 cas, dont `o5`, `K3` et `tn`. StatsDashboardTab.test réécrit bien dans le test les fonctions qu'il teste (l. 116-152). Les blocs budget de transcriptionKeys existent, mais ils sont moins tautologiques que ne le dit le lot A (voir le §4).
- Aucune suite n'a été lancée. Les durées par fichier ne sont pas disponibles : le seul rapport présent, playwright-report/results.json, ne couvre que les 2 specs de capture d'écran.

Les digests sont dans /tmp/claude-1000/s/769969994392/scratchpad/ : digest.txt pour l'ensemble, digest_A.txt, digest_B.txt et digest_C.txt pour les lots.

## Verdict d'ensemble

**Le socle est dense et utile.** On ne trouve aucun snapshot. Il y a très peu d'assertions de classe CSS ou de style : le maximum est de 8 `toHaveClass` dans PanelTable. Les tests i18n sont globaux (toutes les locales, clés orphelines, placeholders), pas clé par clé. Une grande part des fichiers est née d'un `fix`.

Le gisement ne se trouve pas dans les assertions. Il se trouve dans **le harnais recopié** : `vi.mock` de `Database.js`, `annotated()`, `openedPanel()`, `press()`, `settle()`, recopiés de 10 à 23 fois par famille. La fabrique partagée `src/__mocks__/wails.js` existe pourtant, mais seuls 11 fichiers l'utilisent.

Estimation prudente du gain :

| | lignes | part des 73 k |
|---|---|---|
| Suppressions sûres (redondant ou futile) | ~1 700 | ~2,3 % |
| Fusions, surtout du harnais partagé | ~4 700 | ~6,4 % |
| **Total** | **~6 400** | **~9 %** |

En nombre de fichiers, les fusions feraient passer le frontend d'environ 500 à environ 380 fichiers. Aucun test né d'un correctif n'est supprimé, et aucun composant ne perd son seul test de montage.

## Tableau par fichier ou famille

### Lot A : transcription, match, vidéo, vision, import de document (115 fichiers, 19 485 lignes)

| fichier ou famille | classe | raison | supprimable |
|---|---|---|---|
| TranscriptionPanel.* + TranscriptionTheatre.boardPlay (27 f., 6 495 l.) | CRITIQUE + FUSIONNABLE | Couvre le clavier, le focus, le conflit 409 et la perte de brouillon. Environ 3 300 lignes de mise en place : `annotated` est redéfini 23 fois, `openedPanel` 18 fois. | ~1 000 (harnais) |
| TranscriptionPanel.copyMat, .matModalFocus (1 test chacun, plus de 65 l. de mise en place) | FUSIONNABLE → barMenus | matModalFocus est né d'un fix : on le garde. | ~120 |
| TranscriptionPanel.barMenus « .mat text opens the dialog » | REDONDANT | Couvert par TranscriptionPanel.mouse « le bouton de la barre ouvre la modale… » | ~10 |
| TranscriptionPanel.boardPlay « sans jet saisi… », « coup à moitié joué… » | REDONDANT | Couvert par TranscriptionPanel.directPlay, mêmes titres. | ~15 |
| TranscriptionPanel.creation « un double se saisit tel quel » | REDONDANT | Couvert par transcriptionKeys.firstPlay, même titre. | ~9 |
| transcriptionKeys.* (9 f., 1 687 l.), transitions | CRITIQUE | Machine à touches d'ux.md §3, Échap, Ctrl laissé au répartiteur. | — |
| transcriptionKeys.*, blocs « budget » (turn, cube ×3, cubeMouse, mouse, firstPlay, resign) | REDONDANT (à confirmer) | Doublés par e2e transcription-budgets.spec.js. Dans mouse, l'arithmétique KLM porte sur des constantes du test (`expect(21).toBeLessThan(36)`). | ~150 |
| transcriptionKeys.*, harnais `key` / `typed` / `driver` | FUSIONNABLE | Un helper commun. | ~200 |
| transcriptionPlay, transcriptionSave, TranscriptionMetadata | CRITIQUE | Coup joué au plateau (ADR-0052), Terminer et Abandonner, écriture au blur. | 0 |
| TranscriptView.* (5 f., 758 l.) | UTILE + FUSIONNABLE | Fixtures de document recopiées ; .hole est né d'un fix. | ~150 |
| transcribedArrows, transcriptFlaws.sync | UTILE | Flèches d'un coup illégal ; synchronisation des règles avec i18n. | 0 |
| MatchPanel.* (16 f., 2 201 l.) | CRITIQUE/UTILE + FUSIONNABLE | Virtualisation de 50 000 lignes, suppression confirmée, focus de modale. Environ 1 170 lignes de mise en place ; reactivity T1-T7 se met en `test.each`. | ~600 |
| MatchPanel.detailPaneOnDemand ↔ e2e match-panel-detail-on-demand | REDONDANT (une paire) | Même assertion : garder le vitest. | voir e2e |
| MatchInfoBar.refit | UTILE | Doublé par l'e2e match-info-bar-refits-board, mais il couvre en plus « navigating… dispatches nothing ». | 0 |
| MatchSelection.component, MatchSheet.component | CRITIQUE | Ctrl et Maj+clic, Échap sur la fiche, pas d'id DOM partagé. | 0 |
| MatchSheet, matchSheetService, matchSheetWidth, MatchCharts, MatchTimeHistogram, METComponents, mwc7, repairMatch, winTrace | UTILE | Montages et impression. | 0 |
| matchTable « four section headers present in order » | FUTILE | Liste littérale. | ~5 |
| matchListStore + matchListIDs | UTILE + FUSIONNABLE | | ~10 |
| documentImport.test | CRITIQUE | Annulation, Ctrl+Z, Échap qui quitte l'étape. | 0 |
| documentImport.add / calibrate / replay (+ archive à part) | UTILE + FUSIONNABLE | Environ 80 lignes de mocks chacun. | ~150 |
| documentSheetCell, CubeVerdictTable.rules | UTILE (le second se met en table) | | ~15 |
| VideoPane | CRITIQUE | Fichier bloqué, son coupé, URL libérées ; nés de fix. | 0 |
| VideoStage, videoFollow, videoResume, videoRotation, youtubePlayerPage | UTILE | youtubePlayerPage contrôle l'origine des messages. | 0 |
| videoRate.test.js | REDONDANT | VideoPane « steps its speed by quarters… », TranscriptionPanel.video et MatchPanel.video « [ ] … AltGr ». | 36 |
| vision.available.panel / .pane | CRITIQUE | La vision reste hors des versions publiées. | 0 |
| vision.homography.test.js | REDONDANT/FUSIONNABLE | Le test 1 est identique à geometry/homography « pixel origin to infinity » ; les tests 2 et 3 vont dans geometry/homography. | ~35 |
| vision.* (automata, census, clock, facade, journal, overlay, timeline, session…), VideoCalibration, vision/geometry/* | UTILE (outil de dev) | Dense. Deux épinglages de constantes et rectify « calibrates… » (qui n'asserte que `ok`) sont futiles. | ~11 |
| vision.noInferenceDependency + noSvelteImport | UTILE + FUSIONNABLE | Gardes d'architecture. | ~10 |

### Lot B : stats, Anki, entraînement, analyse/Eval, duel, direction, tournois (169 fichiers, 22 326 lignes)

| fichier ou famille | classe | raison | supprimable |
|---|---|---|---|
| **StatsPanel.integration.test.js** (426) | REDONDANT + FUTILE | N'appelle que `refreshStats` et `positionLoader`, déjà couverts par statsStore.test et positionLoader.test. Le bloc « three tabs exist » compare un littéral à lui-même. | 426 |
| **StatsDashboardTab.test.js** (296) | FUTILE | `cardValue`, `rollingAvail`, `fmtBlunderError` et `decisionLabel` sont réécrits dans le test (l. 116-152), sans aucun rendu : le mock se teste lui-même. Les drill-down sont un doublon de positionLoader.test. | ~276 |
| StatsPanel.test.js (119) | REDONDANT + FUTILE | Lectures et écritures de store, `PANEL.STATS === 'stats'`. Garder « opening another panel closes this one », à déplacer vers un test d'uiStore. | ~105 |
| statsStore.test « initial state » | FUTILE | Couvert par statsFilter « default filter carries every field ». Le reste (réponses périmées) est UTILE. | 25 |
| StatsCorpusTab « engine and minimum depth reach the filter » | REDONDANT | Couvert par StatsFilterBarProvenance. | 14 |
| StatsFilterBar{NoDb,Provenance,Refresh,Showcase} | UTILE (fix) + FUSIONNABLE | Quatre installations pour un même composant. | ~100 |
| StatsDashboardTab.blunders + statsCountLinks + StatsDrillLinks | UTILE + FUSIONNABLE | Remplacent le StatsDashboardTab.test futile. | ~80 |
| StatsProgressionTab.{goal,render}, StatsCorpusTab(+.open) | UTILE + FUSIONNABLE | | ~90 |
| Autres Stats* (Breakdowns, ErrorsTab.render, reactivity, playersWaitFill, PlayersTab, StudyLoop, StudyPlan…) | UTILE | Montages, anti-boucle (fix), comptes cliquables. | 0 |
| gradeBands | UTILE, verbeux | Se met en `test.each` ; « has 6 bands » est un littéral. | ~35 |
| analysisStore.emptyAnalysis | en partie FUTILE | `toHaveLength(18)` et la valeur initiale sont des littéraux. | ~15 |
| AnkiPanel.* (6 f., 1 044 l.) | UTILE + FUSIONNABLE | Le même mock `Database.js` d'environ 30 entrées est répété 6 fois. answer recoupe en partie l'e2e anki-answer-reveal. | ~250 |
| ankiService.* (6 f., 770 l.) | UTILE (fix) + FUSIONNABLE | `canStudy` est testé deux fois. | ~150 |
| EvalPanel* (8 f., 1 149 l.) | CRITIQUE (Ctrl-S, C-X C-X, Échap) + FUSIONNABLE | Deux tests d'ordre DOM pur. Cible : 2 fichiers (EvalEffect garde ses fake timers à part). | ~200 |
| AnalysisPanel.* + rolloutKey | CRITIQUE (focus, fix) + FUSIONNABLE | | ~60 |
| analysisRows(.parity), cubeDecision, cubeAction, evalCache, decisionLoss, decisionTime, rollout | CRITIQUE | Une seule échelle d'équité (ADR-0019), parité image/table. Dense. | 0 |
| trainingTabService (1 132), trainingTab (600), quizPlay, trainingOpening… | CRITIQUE/UTILE | Journal écrit ou non, jugement, Crawford. | 0 |
| TrainingPanel + .keys | CRITIQUE + FUSIONNABLE | | ~80 |
| duel*, DuelPanel (14 f.) | UTILE/CRITIQUE, presque tous des fix | Petite fusion possible : forfeit, start, pipcount, locks. | ~50 |
| directionSaveCsv.test.js | REDONDANT | Couvert par l'e2e direction-save-csv (fichier identique au CSV copié). | 37 |
| directionStandingsView.close, 3 tests « clore » | REDONDANT | Couverts par directionView.actions « clore sans match… » et « clore avec des matchs… ». | 28 |
| __tests__/directionDrag.test.js | REDONDANT en partie | Le swap est couvert par services/directionDrag.test.js ; verser le cas « sans table » (fix) dans ce fichier. | ~8 |
| directionView.*, directionStandingsView.*, directionNetworkDisplay.*, directionPlayersView.*, directionHistoryView.* | CRITIQUE/UTILE + FUSIONNABLE | | ~165 |
| directionQueueKeys, directionFullscreen, directionGridKeys, ResultCard.keys, sim-focus-* | CRITIQUE | Clavier, focus, Échap. Plus fins que les e2e. | 0 |
| autres direction* (Menus, Labels, Search, Hall, TableProperties, Settings…) | UTILE | Montage de chaque vue. | 0 |
| TournamentPanel(+matchSheet, selection), TheatreMiniBoard.* | CRITIQUE/UTILE + FUSIONNABLE | | ~100 |
| CubeActionRow, ManagePlayersModal, LessonBar, LessonEditorModal, Assistant*, webTournamentView | UTILE/CRITIQUE | Montages ; le bac à sable de l'iframe est couvert. | 0 |

### Lot C : clavier, recherche, positions, import, bibliothèques, i18n, aide, thèmes, plateau (216 fichiers, 31 382 lignes)

| fichier ou famille | classe | raison | supprimable |
|---|---|---|---|
| keyboardService.* (11 f., 1 202 l.) | CRITIQUE + FUSIONNABLE | 7 sur 11 sont nés d'un fix. Chacun recopie un préambule d'environ 60 lignes. | ~450 |
| keyDispatch, shortcutMap, keys, keyNames, keyboardShortcuts.sync, zoomKeys, escapeReachesOverlays, panelKeyboardGuard, panelFocus, focusTrap | CRITIQUE | Répartiteur, AZERTY, parité entre la doc et les raccourcis, Échap d'abord. | 0 |
| importService.* (13 f., 1 679 l.) | CRITIQUE/UTILE + FUSIONNABLE | Les mêmes 5 ou 6 `vi.mock` partout. Cible : 3 fichiers (drop, batch, position). | ~350 |
| commandProcessor.test, `parseFilters` à jeton unique (~60 tests) | REDONDANT | Couverts par searchQueryCorpus.test (testdata/search_query_corpus.json, 128 cas partagés avec Go). Garder stripQuotedTokens, `fl`/`co`, `id` ≠ `i`, xD mal formé, le combiné, processCommand et `#tag`. | ~200 |
| commandProcessor.exclude.test.js | REDONDANT | Cas du corpus `… x` → `excludeStructure`. | 30 |
| searchFilterService.test l. 437-553 | REDONDANT | Couvert par searchQueryCorpus et searchQuery.property (« all three agree »). | ~90 |
| searchQueryCorpus, searchQuery.property, filterModel, searchCancellation, subSearchDisplayedList, pinnedFilters… | CRITIQUE | Parité de grammaire avec Go, Échap pendant une recherche. | 0 |
| SearchPanel.* (escape, replaySearchFilters, saveFilterDialog ; replayLike à part) | CRITIQUE + FUSIONNABLE | | ~90 |
| positionService.enterEvalMode T6, T7-T10 + evalBoardMemory | REDONDANT en partie | Couverts par modeMachine « exitEvalMode restaure… recharge l'analyse » et « une position existante entre dans le panneau Eval ». À verser dans modeMachine. | ~100 |
| les 4 petits positionService.* | UTILE (fix) + FUSIONNABLE | | ~60 |
| modeMachine, scratchBoardSave, viewStore(.evalTab), sessionService, positionList(.paged), positionLoader, positionRefusal, positionWrites.libraryLeft… | CRITIQUE | Automate de modes, perte du brouillon, fenêtres d'ids. | 0 |
| databaseService(.heldElsewhere), libraryGroupStore, transferService, splitService, elsewhereService, outsideWritesService | CRITIQUE | Écritures dans la bonne base (fix). | 0 |
| groupActivityStore.* (3) | CRITIQUE + FUSIONNABLE | | ~30 |
| ExportDatabaseModal.* (3) + exportService.* (2) | CRITIQUE + FUSIONNABLE | Focus (fix), portée, filigrane. | ~105 |
| ImportProgressModal(s).*, FileImportProgressModal.* | UTILE + FUSIONNABLE | | ~40 |
| helpModal.*, HelpModal.escaping, helpFocus, helpSearch | CRITIQUE + FUSIONNABLE | XSS, repli Go. Garder help.safety et helpVocabulary.sync à part. | ~40 |
| i18n.locales « help bundles », i18nMergedLocales test 2, i18nMessageBlock « clé par clé » | REDONDANT | Couverts par helpModal.allLanguages et i18n.locales « has exactly the English key set ». | ~33 |
| i18n.fallback, .reactivity, .startup, i18nKeys.sync, i18nOrphanKeys.sync, i18n.frenchWords | CRITIQUE/UTILE | Contrôles globaux, rien de clé par clé. | ~10 |
| themes, boardTextContrast, themeNumbers, groupColors.contrast | CRITIQUE | Contraste AA sur les 8 thèmes. | 0 |
| themeStore.* (2), boardColorsStore | UTILE + FUSIONNABLE | | ~20 |
| colorTokens.sync, fontScale.sync | UTILE | Plafond global de littéraux (ADR-0031/0008), pas une taille de police une par une. | 0 |
| StatusBar.reactivity T4 (« flush DOM < 150 ms ») et T5 | FUTILE / REDONDANT | Un chronomètre fragile qui ne protège aucun comportement ; T5 ≈ T2. Fusionner avec StatusBar.blunderThreshold. | ~60 |
| TabbedPanel.a11y / activePanel / homeEnd | CRITIQUE + FUSIONNABLE | L'ordre par défaut recoupe tabOrder. | ~55 |
| ConfigModal.*, format.*, pageStep*, commandPalette + CommandPalette.render | UTILE + FUSIONNABLE | Le « constat » de format.timezone ne protège rien. | ~105 |
| boardGeometry « cohérence clic ↔ dessin », « contre-exemple 90 % » | REDONDANT | Couverts par boardInteractions « every point, orientation… » et « CSS-scaled canvas (90 %) ». | ~25 |
| boardInteractions, boardMove, boardScene, Board.redraw, Board.contextMenu, boardOrientation, xgidContract… | CRITIQUE | Souris, grammaire du coup (ADR-0086), parité XGID avec Go. | 0 |
| logger.perf tests 3-4, autofocus.test.js | FUTILE | Ni enjeu ni comportement protégé. | ~37 |
| panelDefaults.sync, wailsMock.sync | UTILE | Parité avec config.go et les bindings. | 0 |
| Composants montés (Modal, ModalHost, Toolbar.wiring, JobsModal, CollectionPanel, PanelTable, ViewTabs.a11y…) et services purs (≈ 60 fichiers) | UTILE | Montage exigé par la règle, avec du comportement réel. | 0 |

## E2E : les 91 specs

### Instables connus

| spec | constat | recommandation |
|---|---|---|
| transcription-arrows.spec.js (60 l., 1 test) | Retouché le 2026-12-04 (couleurs du thème). Recoupe transcribedArrows.test et TranscriptionPanel.arrows.test pour la logique. Ce qui est propre à l'e2e : la couleur réelle du dessin sur le canvas. | Garder pour le rendu ; à défaut de stabilité, réduire l'assertion à la couleur et laisser la logique au vitest. |
| eval-without-database.spec.js (169 l., 2 parcours longs) | Parcours de bout en bout : coller, évaluer, rollout, copier, image, recherche et retour. Sa longueur explique sa fragilité. | CRITIQUE (flux sans base). Le scinder en 2 ou 3 tests courts réduirait les relances. |
| library-transfer.spec.js (74 l.) | Glisser une position vers l'autre groupe. Correctif du 2026-11-26 : « attendre la position sur le plateau ». | CRITIQUE (copie entre bases, refus d'un groupe verrouillé), impossible en jsdom (DnD réel). À garder. |

`retries: 2` en CI masque ces instabilités. Seuls screenshot.spec.js et screenshot-panels.spec.js (291 l.) sont exclus de la suite, par `test.skip` sans SCREENSHOT=1 : c'est voulu (capture documentaire).

### E2E qui doublent un vitest

| e2e | vitest | verdict |
|---|---|---|
| transcription-import (40 l.) | TranscriptionPanel.import.test (5 tests, plus riche) | e2e REDONDANT, supprimable. |
| direction-search (79 l.) | directionSearch.test (18 tests : / , modificateurs, champ de saisie) | e2e REDONDANT ; garder au plus un test de parcours. |
| search-escape-leaves-field (46 l.) | SearchPanel.escapeReachesDispatcher.test | REDONDANT ; c'est un fix, mais le vitest monte le vrai répartiteur. |
| escape-closes-overlays (78 l.) | escapeReachesOverlays.test (mêmes 3 surcouches, plus l'ordre de priorité) | REDONDANT : le vitest exerce déjà le vrai Svelte 5 et son `stopPropagation`. |
| match-panel-detail-on-demand (58 l.) | MatchPanel.detailPaneOnDemand | REDONDANT ; garder le vitest (lot A). |
| match-info-bar-refits-board (68 l.) | MatchInfoBar.refit | Doublé, mais la mesure du plateau est réelle seulement en navigateur : garder l'e2e si l'enjeu est la géométrie, sinon le vitest. |
| duel-start (49 l.) | duelStart.test | Recoupement partiel ; e2e UTILE comme seul parcours Duel. |
| direction-save-csv (64 l.) | directionSaveCsv.test | Garder l'e2e, supprimer le vitest (voir le lot B). |
| direction-queue-keys, direction-menus, direction-fullscreen, direction-drag | directionQueueKeys, directionMenus, directionFullscreen, services/directionDrag | Recoupement partiel. Les e2e testent le vrai Tab, Maj+F10, le pointeur et le chevauchement de la barre d'état, ce que jsdom ne voit pas. Garder, sans élargir. |
| autocomplete, command-palette | commandProcessor, CommandPalette.render | command-palette vérifie les couleurs du thème : garder. autocomplete est une redondance faible. |

### E2E à condenser

- **Thèmes** : chrome-theme, color-scheme-theme, modal-theme, primary-button-theme et root-ink-theme (282 l.) sont CRITIQUES (lisibilité exigée). Ils se fusionnent en un `theme.spec.js` paramétré par thème (un seul `goto` par thème). Gain : environ 100 lignes et 4 démarrages.
- **Mise en page** : view-tabs-layout, panel-size, panel-new et toolbar-hints (petits, 1 ou 2 tests) se fusionnent avec view-tabs-bar et zoom-layout. Gain : environ 60 lignes.
- **Direction** : direction-layout et direction-layout-targets ; direction-hall-view et direction-hall-768. Gain : environ 60 lignes.
- **Transcription** : transcription-layout (43 tests de géométrie, CRITIQUE, impossible en jsdom), transcription-budgets (CRITIQUE, budgets de gestes) et transcription-monkey (invariants à graine) sont denses et utiles. À garder.

**Total supprimable côté e2e : environ 290 lignes par suppression** (transcription-import, direction-search réduit, search-escape-leaves-field, escape-closes-overlays, match-panel-detail-on-demand) **et environ 220 lignes par fusion.**

## Totaux par classe (en volume, approximatif)

| classe | vitest (lignes) | commentaire |
|---|---|---|
| CRITIQUE | ~35 000 | Clavier, modes, recherche et parité Go, plateau, positions, bibliothèques, transcription, équité, thèmes. |
| UTILE | ~30 000 | Montages, services purs, vision (outil de dev), stats, direction. |
| FUSIONNABLE (boilerplate récupérable) | ~4 700 | Inclus dans les deux lignes ci-dessus. |
| REDONDANT | ~1 000 | Corpus de recherche, StatsPanel.integration, blocs budget, videoRate, positionService/modeMachine… |
| FUTILE | ~700 | StatsDashboardTab.test, StatsPanel.test, chronomètre de StatusBar, littéraux épars, autofocus, logger.perf. |

## Suppressions sûres (avec leur couvreur)

1. **StatsPanel.integration.test.js** (426) : couvert par statsStore.test `refreshStats()`, positionLoader.test (`loadPositionsFromStatsSelection`, `loadPositionsFromTournament`, `openTournamentInPanel`) et StatsErrorsTab.render (clics de barre).
2. **StatsDashboardTab.test.js** (~276) : il teste des copies locales des fonctions. Le montage reste assuré par StatsDashboardTab.blunders, statsCountLinks et StatsDrillLinks.
3. **StatsPanel.test.js** (~105) : déplacer d'abord « opening another panel closes this one ».
4. **commandProcessor.test**, tests `parseFilters` à jeton unique (~200), et **commandProcessor.exclude.test.js** (30) : couverts par searchQueryCorpus.test.
5. **searchFilterService.test l. 437-553** (~90) : couvert par searchQueryCorpus et searchQuery.property.
6. **Blocs budget de transcriptionKeys.*** (~150) : couverts par e2e transcription-budgets. Réserve : ces blocs vivent au niveau de la machine et échouent plus tôt et plus vite que l'e2e. Seule l'arithmétique KLM sur des constantes du test (mouse) est franchement futile. Je supprimerais celle-ci et garderais un seul test de budget par fichier.
7. **positionService.enterEvalMode T6-T10 et evalBoardMemory** (~100) : couverts par modeMachine.
8. **videoRate.test.js** (36) : couvert par VideoPane et *.video (AltGr).
9. **vision.homography.test.js** (~35) : test 1 en double ; les tests 2 et 3 vont dans geometry/homography.
10. **directionSaveCsv.test.js** (37) : couvert par e2e direction-save-csv. Les 3 tests « clore » de directionStandingsView.close (28) sont couverts par directionView.actions.
11. **Petits redondants** : boardGeometry (2 tests), i18n (3 tests), TranscriptionPanel (4 tests), StatsCorpusTab (1), statsStore « initial state », __tests__/directionDrag (verser son cas fix).
12. **Petits futiles** : StatusBar.reactivity T4/T5, autofocus.test.js, logger.perf 3-4, format.timezone « le constat », gradeBands « has 6 bands », analysisStore.emptyAnalysis (littéraux), matchTable « section headers », rectify « calibrates… ».
13. **e2e** : transcription-import, search-escape-leaves-field, escape-closes-overlays, match-panel-detail-on-demand ; direction-search réduit à un test.

## Condensations proposées, par gain

| famille → cible | gain |
|---|---|
| TranscriptionPanel.* (27) → `helpers/transcriptionPanelHarness.js` (annotated, state, press, openedPanel, settle, remise à zéro des stores) ; copyMat et matModalFocus → barMenus | ~1 120 |
| MatchPanel.* (16) → `helpers/matchPanelHarness.js` ; reactivity en `test.each` | ~600 |
| keyboardService.* (11) → keyboardService.test.js, un `describe` par geste, en gardant les titres des fix | ~450 |
| importService.* (13) → 3 fichiers (drop, batch, position) sur `__mocks__/wails.js` | ~350 |
| AnkiPanel.* (6) → AnkiPanel.test.js, avec un mock Database partagé ; ankiService.* (6) → ankiService.test.js | ~400 |
| EvalPanel* (8) → EvalPanel.test.js + EvalPanel.effect.test.js | ~200 |
| transcriptionKeys.* (9), helper `key` / `typed` / `driver` | ~200 |
| Stats : FilterBar (4→1), DashboardTab (3→1), ProgressionTab (2→1), CorpusTab (2→1) | ~310 |
| direction : View (4→1), StandingsView (3→1), NetworkDisplay, PlayersView, HistoryView | ~165 |
| TranscriptView.* (5→1), documentImport (4→2) | ~300 |
| positionService.* (petits → 1 ; Eval → modeMachine) | ~160 |
| ExportDatabaseModal + exportService (5→2), SearchPanel (3→1), TabbedPanel (3→1) | ~240 |
| TournamentPanel (3→1), TrainingPanel (2→1), AnalysisPanel (4+1→1), duel (4→1), TheatreMiniBoard (2→1) | ~290 |
| Petites familles : aide, modales d'import, groupActivityStore, ConfigModal, format, themeStore, pageStep, i18n, commandPalette, StatusBar, vision guards, matchListIDs | ~330 |

Levier transversal : généraliser `src/__mocks__/wails.js` (`create*Mock()`, déjà protégé par wailsMock.sync), que seuls 11 fichiers utilisent. C'est le geste qui débloque la plupart des fusions ci-dessus.

## Remarques hors du périmètre

- Beaucoup d'en-têtes de fichiers de test racontent un historique (numéro d'issue, arbitrage daté), ce que CLAUDE.md proscrit. Ils gonflent aussi le préambule.
- Composants qui n'apparaissent dans aucun import de test : ActiveLibraryMark, AnalysisView, AnswerMask, BoardSituationBanner, CorrectionPanel, CreditModal, DocumentAddDiagram, DocumentCalibrate, DocumentVerifySheet, ElsewherePanel, GoToPositionModal, LogModal, MatchChart, MatchStatsTable, MetadataPanel, PickList, PositionPrintModal, ProtectedCopyModal, ScoreCard, SplitViewer, StudyQueueBar, TagsModal, VideoTimeline, WebApp, et une vingtaine d'autres (44 au total). Ils sont peut-être montés par un parent, mais la règle « monter chaque composant » n'est pas vérifiée pour eux. C'est le seul manque de couverture relevé.
- `utils/moveItem.js` et `moveItem` de `utils/reorder.js` sont deux fonctions homonymes : un doublon de code.
