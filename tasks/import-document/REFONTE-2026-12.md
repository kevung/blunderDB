# Refonte de l'assistant d'import de document (décembre 2026)

Branche `feat/import-doc-refonte`, partie de `feat/import-doc-cadre` (cadre fixe sans
défilement). Maquettes validées : artifact claude.ai `43d8cb0b-…` (Main, Import, Petite,
Grille, Bande, Lecture, Parcours).

## Décisions

- **Trois étapes** : Lecture → Vérification → Import ; l'import a son écran (`step` dans le
  store, `setStep`). Pied : avancement à gauche, « Continuer vers l'import → », puis
  « ← Vérification » et « Importer N positions ».
- **Filtres regroupés** (`SHEET_GROUPS` dans `documentImportStore.js`), une partition des sept
  compteurs, testée (`documentImport.refonte.test.js`) :
  - À vérifier = `to-verify` + `uncertain` (= `TO_TREAT`) ;
  - Vérifiées = `verified` + `sampled` ;
  - Sûres, non vues = `sure` + `complete` ;
  - Rejetées = `rejected` ; Toutes = aucun filtre.
  `complete` (15 + 15 pions sans doute, contexte certifié) quitte `TO_TREAT` : l'étape Import le
  prend sur la case « Sûres, pas encore vues » (= `acceptComplete`, cochée par défaut).
- **Contexte par défaut en pastilles françaises**, tirées de `defaults.context` (parseContext),
  sans les champs que le document imprime (`defaults.printed`) ; le sens de jeu porte
  « supposé » / « confirmé ». « C'est juste » = `ConfirmDocumentReleve`. « Modifier » ouvre la
  vue Par champ, plage couvrant tout le document (les défauts eux-mêmes ne sont pas réécrits).
- **Édition en place** : `PositionEditor` reçoit `counting` ; `attachBoardInteractions` gagne
  `deps.counting` et `applyCheckerStep` (clic +1, clic droit −1, Maj l'autre camp, molette).
  Le brouillon (XGID) est un `$derived` réinscriptible ; « Valider » passe par `correctEntry`
  (proposition de rejeu comprise) quand il diffère de la lecture, sinon par le verdict.
- **Écritures de masse** : un appel Go neuf, `document.SetContext` / `Database.SetDocumentContext`
  / `document verify --dice --cube --turn --score [--pages a-b] [--to-verify]`. Le démon n'a
  aucune route document (parité déclarée dans `parity_test.go`, comme `SetDocumentVerdicts`).
- **Vue Par champ** : la vignette est le diagramme recadré dans sa page (`DocumentDiagramImage`),
  pas un extrait du seul champ : le backend n'en fournit pas.

## Avancement

- [x] Go : SetContext + CLI + liaison GUI (commit cff503f7d).
- [x] Front : étapes, pastilles, filtres, édition en place, barre de masse, Par champ, Import.
- [ ] e2e : trois étapes, édition en place, barre de masse ; cadre aux deux tailles.
- [ ] Doc utilisateur + `.po` + `make help`.
