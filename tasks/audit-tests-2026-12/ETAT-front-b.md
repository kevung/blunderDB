# Audit frontend, lot B : écarts au plan

Branche `test/audit-front-b`. Ce qui diffère de `audit-tests-frontend.md` :

- **AnkiPanel** garde ses 6 fichiers. Ils partagent `helpers/ankiPanelHarness.js` (le mock
  `Database.js` paramétré par le deck joué, et `settle`). Chaque fichier garde ses stores et ses
  mocks propres : positionService dans sessionLimit, App dans exportApkg. Les fondre aurait mêlé
  des remises à zéro qui diffèrent d'un fichier à l'autre.
- **ankiService** passe à 4 fichiers, pas 1. sessionLimit rejoint ankiService.test, et le
  `canStudy` en double est retiré. livingCap rejoint setAside dans `ankiService.deck.test.js`, car
  leurs mocks sont identiques. scoreCard (positionService réel) et showCard (Count/List à deux
  positions, `leaveStudiedModeForList`) restent séparés.
- **EvalPanel** passe à 4 fichiers, pas 2 :
  - Verdict, ImageCopy, MoveNavigation et Depth forment `EvalPanel.test.js`.
  - AddPosition et BoardResets forment `EvalPanel.board.test.js` : ils montent par
    `enterEvalMode` et mockent les bindings par `importOriginal`.
  - Rollout reste à part : il mocke clipboardService et les bindings de rollout, et ses imports
    sont dynamiques.
  - EvalEffect garde ses fake timers à part.
  - Les « deux tests d'ordre DOM pur » n'ont pas été identifiés.
- **AnalysisPanel et rolloutKey** passent à 2 fichiers, pas 1. selectedMoveCleanup reste à part :
  il remplace `nextPosition` de positionService et importe keyboardService dynamiquement.
- **TournamentPanel** passe à 2 fichiers, pas 1. selection rejoint matchSheet dans
  `TournamentPanel.matches.test.js`. TournamentPanel.test a son propre mock `Database.js`, d'une
  autre forme.
- **StatsDrillLinks** n'est pas fusionné avec StatsDashboardTab : il mocke positionLoader et
  chart.js, alors que StatsDashboardTab.test passe par le vrai positionLoader.
- **TrainingPanel** garde ses 2 fichiers. keys mocke les dépendances de keyboardService
  (clipboard, import, export, databaseService, positionService) et un trainingTabService
  différent.
- **directionNetworkDisplay** garde ses 2 fichiers : les mocks de runtime et d'App diffèrent
  (événements capturés ou non, appels de démarrage enregistrés).
- **duelLocks** reste hors de `duelService.test.js` : il recharge ses modules (`vi.resetModules`)
  à chaque test.
- **directionStandingsView.close** : le « il dit combien » n'était pas tenu par
  directionView.actions. L'assertion y est ajoutée avant le retrait.
- **StatsPanel « opening another panel closes this one »** : aucun test d'uiStore n'existait, donc
  `uiStore.test.js` est créé pour le recevoir.
- **e2e direction-search** est réduit à un test. Son application dans la vue (onglet Joueurs
  filtré, table focalisée sans fiche ou avec) passe à directionView.test.js.
