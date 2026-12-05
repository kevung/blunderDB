# Audit frontend, lot C : écarts au plan

Branche `test/audit-front-c`. Ce qui diffère de `audit-tests-frontend.md` :

- **keyboardService** passe de 11 à 2 fichiers, pas 1. Dix fichiers forment
  `keyboardService.test.js`, avec un jeu de mocks commun (`vi.hoisted`) et un `describe` par
  geste. `globalShortcuts` reste à part : il garde les vrais positionService, clipboardService
  et databaseService, et mocke libraryGroupStore.
- **e2e search-escape-leaves-field** : aucun vitest ne vérifiait qu'Échap retire le focus d'un
  champ, ce que fait le répartiteur. Le test est ajouté dans keyboardService.test.js avant le
  retrait de l'e2e.
- **positionService.enterEvalMode T9-T10 et evalBoardMemory** : modeMachine ne couvrait ni le
  remplacement sur place quand on est déjà dans Eval, ni `sendPositionToEval(null)`, ni la
  mémoire du damier Eval. Ces cas y sont versés : 4 tests, dont les 2 de mémoire, réécrits.
  Le `beforeEach` de modeMachine appelle désormais `giveEvalContext(null)` pour que le damier
  retenu ne passe pas d'un test à l'autre. T6-T8 étaient bien couverts et sont retirés.
- **searchFilterService** : le test « bare "s" yields no filters and all flags off » est gardé.
  Le corpus ne vérifie pas les valeurs par défaut de `parseSearchCommand`.
- **commandProcessor** : les raccourcis `cu`, `c` et `sc`, ainsi que les guillemets simples
  (`t'…'` et `m'…'`), sont gardés. Le corpus n'a pas ces formes.
- **importService** garde ses 12 fichiers (le plan en comptait 13 et visait 3). Les six mocks
  recopiés passent dans `helpers/importServiceMocks.js`. Chaque fichier y donne les espions
  qu'il pilote et les comportements qui lui sont propres. Fusionner les corps aurait mêlé des
  remises à zéro et des implémentations qui diffèrent : Config de concurrent et de
  pasteToEvalBoard, loadAllPositions d'analysisTab.
- **exportService** garde ses 2 fichiers : la fabrique du mock positionStore de scope lit une
  variable `library` du module.
- **ExportDatabaseModal** passe à 1 fichier. lessons fixe sa liste de leçons par
  `mockResolvedValueOnce` au lieu d'un mock propre.
- **themeStore et boardColorsStore** ne sont pas fusionnés, car leurs mocks Config diffèrent.
  **pageStep** non plus : la fusion allongeait le fichier.
- **Aide** : helpFocus rejoint helpSearch, qui a le même mock, et loadFailure rejoint
  allLanguages dans `helpModal.test.js`. HelpModal.escaping et helpModal.noDecompressionStream
  restent à part, avec des mocks différents.
- **format.timezone** reste à part : il pose `TZ` avant tout `Date`.
- **TabbedPanel « l'ordre par défaut »** est gardé. Il vérifie l'ordre rendu par le composant et
  la visibilité par défaut, pas seulement le catalogue de tabOrder.
- **e2e view-tabs-layout** reste à part : son mock (parties, largeur de panneau) diffère du
  `beforeEach` de view-tabs-bar. panel-size rejoint zoom-layout, et toolbar-hints rejoint
  view-tabs-bar avec panel-new, en un seul test.
- **e2e autocomplete** est gardé : la redondance est faible et le gain nul.
- **e2e des thèmes** : les cinq specs deviennent `theme.spec.js`, avec un démarrage par thème (8),
  plus le thème système (2) et la chrome (2). Encre, modale et bouton natif restent vérifiés
  sur clair et sombre seulement, comme avant.

Bilan, de `main` à la branche : 10 470 → 8 756 lignes dans les fichiers touchés, soit −1 714.
Les appels `test`/`it` littéraux passent de 598 à 495. Le vitest complet est vert (438 fichiers,
5 397 tests). Les specs e2e touchées passent (theme, zoom-layout, view-tabs-bar).
