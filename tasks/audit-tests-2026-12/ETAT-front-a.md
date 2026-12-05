# Audit frontend, lot A : écarts au plan

Branche `test/audit-front-a`. Ce qui diffère de `audit-tests-frontend.md` :

- **boardPlay « un coup à moitié joué n'enregistre rien, même validé »** est gardé : il appelle la
  validation, ce que le test homonyme de directPlay ne fait pas.
- **copyMat et matModalFocus** sont fusionnés dans `TranscriptionPanel.matDialog.test.js`, pas dans
  barMenus, dont les mocks (FakeVideoPane, App) diffèrent.
- **TranscriptView** garde ses 5 fichiers. Ils partagent `helpers/transcript.js` (`transcriptOf`,
  `blankPosition`, `openGame`) ; postCrawford garde sa fixture propre.
- **documentImport** passe à 3 fichiers, pas 2 : calibrate rejoint documentImport.test ; add et
  replay ont des `DocumentSheet` incompatibles et restent séparés.
- **Harnais** (`helpers/transcriptionPanel.js`, `transcriptionKeys.js`, `matchPanelDatabase.js`) :
  aucune remise à zéro des stores. Chaque `beforeEach` garde la sienne, qui varie d'un fichier à
  l'autre. MatchPanel.confirmDelete garde son propre mock.
- **videoRate.test.js** est réduit et non supprimé : la liste clairsemée, AltGr (Ctrl+Alt) et Meta
  n'atteignent aucun test de panneau.
- **Budgets de touches** : cube garde un test (redouble, qui couvre aussi double + prise). turn en
  garde 5, un par ligne distincte d'ux.md §4.1 : n-ième coup, validation portée par le tour suivant,
  meilleur coup désigné et enregistré en deux touches (deux tests fondus en un), dernier coup avec
  Entrée, dé relu en deux touches. « Aucun tour ne
  dépasse son budget » est retiré : il comptait ses propres frappes.
- **Épinglages de constantes de la vision** : gardés. automata relie `T` aux seuils réels, et les
  tests de bornes d'overlay supposent `HOLD_SECONDS = 1`.
