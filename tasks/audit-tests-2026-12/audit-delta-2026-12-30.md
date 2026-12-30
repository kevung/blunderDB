# Audit du delta de tests 6f9fbd3c4..HEAD (2026-12-30)

Lecture seule, méthode de `tasks/audit-tests.md`. Hors périmètre : `pkg/blunderdb/transcript`,
`pkg/blunderdb/transcription`. Aucune couverture mesurée : le critère « aucune ligne perdue »
est à vérifier par `-coverprofile` / `vitest --coverage` à l'application.

## 1. Synthèse

- ~300 fichiers, 3 zones (moteur, Go hors moteur, frontend). Delta déjà serré : 31 candidats,
  **~460 lignes** économisables sûres, **+~165** si l'on tranche l'oracle `neural.Encode`.
- Le plus gros gisement est en e2e (~120 lignes doublées par vitest) et `board/moves_order_test.go`
  (obsolète depuis la suppression des gold gammonNet).
- Retrait gammonNet (cbec5c891, c097dd5dc) : gold, parité, bit-identité, parallélisme,
  annulation, noyaux, cartes ont tous une relève (Grebe, evalmap, board, neural). Deux gardes
  mineures perdues, deux affaiblies, une porte (XG) sans équivalent, et un comportement
  frontend sans garde (§3).
- Aucun test sans assertion ; mesures conditionnées.
- Références pendantes : `tasks/audit-tests.md:27` (liste « Ne se retirent jamais » cite
  `cube_gold.bin`, `gold_test.go`, `TestIntegrationGate`, supprimés), `docs/adr/0014-*.md:48-49`,
  `docs/adr/README.md:31`.

## 2. Candidats

### Moteur (`pkg/blunderdb/engine/`)

| Fichier · test | Case | Preuve | Lignes |
|---|---|---|---|
| `board/moves_order_test.go:161` TestLegalPlaysOrderMatchesUpstream, `:193` TestLegalPlaysOrderOnABearoffTie (+ helpers `:124`, `:142`) | OBSOLÈTE | L'ordre n'était justifié que par les gold gammonNet (en-tête `:12`), supprimés. Consommateurs restants : `board/legalcount.go:41` (compte), `board/resign.go:199` (existence, indépendant de l'ordre). Ensembles gardés par `board/moves_diff_test.go:126`. **Préalable** : y passer `d2 := d1` à `d2 := 1` (jets ordonnés). Garder `dfsOracle` (utilisé par `moves_capacity_test.go:96`). | ~85 |
| `neural/encoding_test.go:200` BenchmarkEncode | FUTILE | `neural.Encode` n'a plus d'appelant en production (Grebe encode par `grebe/leaf.go:165`). | ~20 |
| `neural/encoding_test.go:19,72,118,140,174` (5 tests) | REDONDANT — à trancher | Oracle sans production ; l'encodeur réel est gardé par `grebe/engine_test.go:35` et `grebe/reference_test.go:152`. Autre voie : faire de `Encode` un helper de test. Commentaire périmé `neural/encoding.go:54`. | ~165 |
| `neural/networks_test.go:90` TestShippedWeightsAreFinite | REDONDANT | Un seul réseau embarqué ; un NaN serait vu par `grebe/engine_test.go:464`, `grebe/bits_test.go:36`, `grebe/reference_test.go:152`. | 9 |
| `rollout/exact_test.go:109` map `engines` (utilisée `:118`, `rollout/gauge_test.go:102`) | OBSOLÈTE (structure) | Map à une entrée, reste de la boucle à deux moteurs : aplatir. | ~8 |
| `analyst/grebe_test.go:495` (TestGrebeValuesWithoutACubeDecision) | FUTILE (coût) | `t.Logf` recalcule `beforeTheRoll` (~250 évaluations) alors que la valeur est dans `want` (`:486`). Test non gaté. | 0 |

### Go hors moteur

| Fichier · test | Case | Preuve | Lignes |
|---|---|---|---|
| `internal/server/handlers_gammonnet_test.go:147` TestGammonNetAnalyzeMissingNamesWhatIsAbsent | REDONDANT | `batch.Gather` commun aux trois modes, tenu par `database/db_analysis_scope_test.go:107-114` ; transport NDJSON tenu par `internal/server/analysis_engines_test.go:~337` (TestSweepScopes). | ~26 |
| `handlers_gammonnet_test.go:206` TestGammonNetAnalyzeMissingReportsEvaluatedCount | FUSIONNABLE | Même montage que `:82` ; trois assertions de plus sur le même `last`. | ~20 |
| `handlers_gammonnet_test.go:312` TestGammonNetSweepStaleKeepsRollouts | FUSIONNABLE (garder le fond) | Même séquence que `:234`. Seule garde de `rollouts.SaveRelaunchedAnalysis` (`handlers_gammonnet.go:300`). Commentaire faux `:174` (« end to end », ne teste qu'un 404). | ~20 |
| `internal/server/analysis_engines_test.go:94-99,103,104,106,115` (lignes de TestRoutesChooseTheirEngine) | REDONDANT | Sémantique d'`analyst.Choice` tenue par TestChoose (`engine/analyst/grebe_test.go:499-529`) ; garder une ligne par route + `:105` (ply −1). | ~9 |
| `internal/cli/cli_analyze_engine_test.go:115,124` | REDONDANT (faible) | Doublent `:116`, `:122` et TestChoose `:521-527`. | ~2 |
| `internal/server/analysis_engines_test.go:70` (assertion `fake.GivenMET`) | MAL PLACÉ | Garde dans `analyst.Settings.NewEvaluator` / `fixedTable` (`engine/analyst/analyst.go:135`), déjà tenue par `database/db_analysis_engines_test.go:82` ; à tester dans `engine/analyst` (aucun test de `fixedTable`). | 3 |
| `internal/gui/interrupted_test.go:419` TestFingerprintOfManyMatches | MAL PLACÉ | Ne teste que `database.FingerprintOf`/`SameWork`, sans test dans `database`. Déplacer. Coûteux (4 000 matchs, non gaté). | 0 |
| `internal/gui/gammonnet_race_test.go:15` TestLiveEvaluationRacePopulatedAlongsideMoves | FUSIONNABLE | Une ligne « dés posés » de TestLiveEvaluationRaceRegimes (`gammonnet_eval_test.go:102`). Fichier supprimé. | ~25 |
| `internal/gui/gammonnet_eval_test.go:200` TestLiveEvaluationRaceMatchesCubeAtMatchScore | FUSIONNABLE | Même position et score que la ligne « estimated, at a score » de la même table. | ~20 |
| `internal/gui/analyses_test.go:271` TestNoMoveOfAMatchDeleted | FUSIONNABLE (faible) | Même branche (`analyses.go:370-385`) que `:245`. | ~12 |
| `database/db_analysis_scope_test.go:149` TestAnalysisLeavesMixedEnginesAlone (DeepEqual final) | REDONDANT partiel | Tenu par le contrat `storagetest/contract_verdict_mixed.go:22-95` ; garder `Tally().RefusedMixed` et `EvaluationKept`. | ~4 |
| `internal/server/analysis_engines_test.go:~330` TestSweepScopes (lignes `matches:[0]`, `query:"nonsense!!"`, `tournaments:[]`, `query:""`) | REDONDANT (faible) | Refus de Gather tenus par `db_analysis_scope_test.go:93-104`. | ~1 |

Fichiers `gammonnet_*` restants : testent du code vivant (routes `/v1/gammonnet.*`, événements
`gammonnet-eval:*`) avec Grebe ou Fake ; seul le nom est périmé, à renommer avec la production.

### Frontend

| Fichier · test | Case | Preuve | Lignes |
|---|---|---|---|
| `tests/e2e/transcription-activation.spec.js:123` « un double inséré parmi les Propositions… » | MAL PLACÉ | Même histoire `insertedTake`, plus complète, dans `TranscriptionPanel.activation.test.js:319` (+ `:335`). | ~60 |
| `transcription-activation.spec.js:108` « la saisie d'un videau reste libre… » | MAL PLACÉ | `activation.test.js:298-303` (`KeyD`/`KeyT` pendant le décodage, `engine.left()===0`). | ~14 |
| `transcription-activation.spec.js:96` « éteint pendant un calcul… » | MAL PLACÉ | `activation.test.js:126` ; y ajouter « passe finie après abandon → aucun `StartTranscriptionAssist` » (+3). Garder `:76`, seul témoin de câblage réel. | ~11 |
| `tests/e2e/transcription-assist.spec.js:61` « accepter jusqu'ici ; tout retirer ; Terminer avertit » | MAL PLACÉ | `TranscriptionPanel.assist.test.js:537,547,593`, `activation.test.js:448`. | ~15 |
| `transcription-assist.spec.js:77` « sans Proposition… » | MAL PLACÉ | `TranscriptionPanel.assist.test.js:213` (plus complet). | ~9 |
| `TranscriptionPanel.assist.test.js:537` « accept up to here stops before… » | REDONDANT | `activation.test.js:448` (mêmes assertions, moteur enregistré). | ~9 |
| `TranscriptionPanel.activation.test.js:158` « a change of library stops the decoding » | REDONDANT | Simule le store à la main ; chemin réel tenu par `assist.test.js:525` et `activation.test.js:658`. | ~11 |
| `JobsPanel.test.js:224` « Échap depuis le volet le ferme » | REDONDANT | Même gestionnaire (`JobsPanel.svelte:153`) que `:231`. | ~6 |
| `JobsPanel.test.js:187` (assertion `--group-color-1`) | FUTILE en partie | Détail CSS ; remplacer par la garde manquante de §3. | 0 |
| `TranscriptionPanel.activation.test.js:170` « …and a click on it calibrates again » | FUTILE en partie / nom trompeur | Aucun clic fait ; `tagName==='BUTTON'` est du rendu. Cliquer et vérifier, ou renommer. | 0–2 |
| `tests/e2e/transcription-calibration.spec.js:118` (partie coins 18/19 et ↶) | MAL PLACÉ en partie | `VideoCalibration.test.js:177`, `:266`, `:296`. Garder les clics dans la marge (navigateur réel). | ~12 |
| `ScoreMapView.test.js:135` | FUSIONNABLE (faible) | Réponse tardive et mémoire : `refinedEvaluation.test.js:57,76`. Réduire à `CancelEvaluationAtRest` au changement de cellule. | ~8 |

Montage conservé : `TranscriptionPanel`, `JobsPanel`, `VideoCalibration` restent montés ailleurs.
Aucun `*.sync.test.js` touché.

**Totaux** : moteur ~122 (+165 à trancher), Go hors moteur ~142 (+ déplacements), frontend ~165
(dont ~120 d'e2e). **≈ 430–460 lignes sûres, ≈ 625 avec l'oracle `Encode`.**

## 3. Invariants sans garde (régression de couverture)

| Invariant | Ancien test | Code vivant | État |
|---|---|---|---|
| `"equity":0` reste sérialisé (pas d'`omitempty`) | `gammonnet/scoremap_test.go` TestScoreMapCell_ZeroEquityIsSerialised (supprimé, c097dd5dc) | `evalmap/scoremap.go:36`, `evalmap/rollmap.go:33` | **Perdu** (vérifié : aucun test). Rétablir ~8 lignes dans `evalmap`. |
| Le compteur `job-count` active la bibliothèque de la tâche, le volet reste ouvert | `JobsModal.test.js:206` (supprimé, ne vérifiait déjà que `onClose`) | `JobsPanel.svelte:138-140` (`activateGroup`) | **Sans garde** (vérifié : aucun `activateGroup` dans les tests). À ajouter à la place de l'assertion CSS `JobsPanel.test.js:187`. |
| Porte d'intégration contre XG sur parties réelles | `gammonnet/integration_gate_test.go` TestIntegrationGate (opt-in `BLUNDERDB_GATE`, hors CI) | Grebe | **Sans équivalent** : Grebe n'est jugé que contre ses propres références (`grebe/reference_test.go`) et contre XG sur rollouts seulement (`rollout/gauge_test.go:99`). Décision utilisateur : porte Grebe/XG ou ADR-0014 caduque. |
| Carte de jets : moyenne = parent un ply plus profond (1e-9) | `gammonnet/rollmap_test` TestRollMap_AverageIsTheParentOnePlyDeeper | evalmap / analyst | Affaibli : seulement 0,01 sans décision de videau (`analyst/grebe_test.go:485`). |
| `CertainLoss` (abandon) bit à bit sur tout le corpus | `gammonnet/policy_test` TestPolicyMatchesTheReferenceCorpus | `board/resign.go:240` (sert `duel/bot.go:315`) | Affaibli : 9 cas (`board/resign_test.go:9`). |
| Un moteur à `Capabilities.MET` reçoit la table du tenant (serveur) | `handlers_training_test.go:121` TestGammonNetEvaluateUsesTheTenantsMET | serveur | Latent : aucun moteur livré n'a MET ; tenu côté `database/db_met_tables_test.go:56`. |

Relèves vérifiées (moteur) : gold checker/cube → `grebe/reference_test.go:206,268` ; parité
réseau → `:152`, `neural/network_fuzz_test.go:154` ; bit-identité → `grebe/engine_test.go:464`,
`grebe/bits_test.go:36` ; parallélisme → `grebe/parallel_test.go:38,147`, `cores/cores_test.go` ;
annulation → `grebe/engine_test.go:167`, `grebe/parallel_test.go:84`, `analyst/grebe_test.go:98,560` ;
noyaux → `neural/kernel_identity_test.go`, `grebe/parallel_test.go:118` ; terminal/bearoff →
`rollout/exact_test.go:248`, `grebe/engine_test.go:290,356` ; cartes → `evalmap/*_test.go` ;
péremption → `engine/identity_test.go:13,70`, `analyst/analyst_test.go:43,74` ; domaineval →
`board/matchstate_test.go`, `cubeless/cubeless_test.go:26,71` ; beaver → `analyst/grebe_test.go:319`,
`grebe/instant_test.go:120`. Hors moteur : 28 des 34 tests disparus sont des renommages à corps
équivalent. Frontend : reste de `JobsModal.test.js` repris dans `JobsPanel.test.js` ; tests
`ConfigModal` retirés portaient sur du code supprimé (`PruneK`, `VISION_AVAILABLE`).

## 4. Tests qui ne testent rien

- Aucun test Go ou vitest sans assertion. Les cas sans `t.Error`/`expect` direct assertent dans
  leurs helpers (`grebe/reference_test.go:350`, `neural/kernel_identity_test.go:88,165`,
  `xg_levels_test.go:70`, `jobs_test.go:61`, `decode_test.go:96,103`) ou gardent une absence de
  panique/blocage (`gammonnet_batch_test.go:98`, `analysis_pool_test.go:106`, `merge_test.go:174`).
- Aucun `t.Log` seul, aucun `.skip`/`.todo`/`.only`. Mesures conditionnées (`heavy()`,
  `testing.Short`, env : `assist/TestWholeMatches_*`, `duel/bot_test.go:419,465`).
- Générateurs de captures sans assertion, sautés sauf `SCREENSHOT=1` (voulu) :
  `tests/e2e/screenshot-panels.spec.js:56`, `tests/e2e/transcription-calibration.spec.js:208`.
- Coût non gaté avec assertions : `analyst/grebe_test.go:456`, `internal/gui/interrupted_test.go:419`,
  `internal/server/analysis_engines_test.go:234`.
