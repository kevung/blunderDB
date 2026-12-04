# Audit des tests Go hors database/storage/ingest — blunderDB (2026-12-04)

Audit en lecture seule : aucune suite n'a été lancée et rien n'a été modifié. Zone couverte : 619 fichiers `*_test.go`, 105 245 lignes.
Méthode : `grep '^func Test'`, lecture par plages et `git log` par fichier. Cinq sous-audits ont été menés en parallèle ; leurs rapports détaillés suivent, avec un tableau par fichier dans chacun.
Seules les lignes « suppressions sûres » ont été vérifiées par grep sur le test couvrant. Les estimations de lignes sont des ordres de grandeur.

## Synthèse

| zone | fichiers | lignes | CRITIQUE (l.) | UTILE (l.) | REDONDANT (l.) | FUTILE (l.) | FUSIONNABLE (l.) | supprimables |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| internal/server/** | 128 | 19 432 | 6 728 | 10 841 | 940 | 274 | 447 | ≈1 100–1 250 (6 %) |
| engine/** (dont gammonnet) | 126 | 22 572 | 12 818 | 5 725 | (dans CRIT.) | 1 370 | 757 | ≈1 876 (8 %) |
| cli, gui, cmd, config, applog | 103 | 17 362 | 3 659 | 10 027 | 384 | 145 | 3 147 | ≈1 425 (8 %) |
| document/**, transcript, transcription, videomux, capture, pdfattach, mets | 109 | 20 994 | 12 150 | 6 900 | ~40 | 0 | ~50 | ≈100 (<0,5 %) |
| autres pkg/blunderdb (domain, duel, arkqr, direction, migrate, syncremote, issuance…) | 152 | 24 812 | 11 488 | 11 305 | 145 | 193 | 1 113 | ≈780 (3 %) |
| **Total** | **≈618** | **≈105 200** | **≈46 800 (45 %)** | **≈44 800 (43 %)** | | | | **≈5 300–5 400 (≈5 %)** |

Il reste environ 2 800 lignes de **sondes de mesure** : ce sont des tests sans assertion, conditionnés par une variable d'environnement ou par `-short`.
- Celles qu'une ADR, la doc ou `tasks/` cite ne sont pas à supprimer. Il faut les sortir de la suite avec `//go:build measure` (engine : 1 326 l. ; document : 1 498 l.).
- Celles que rien ne cite sont FUTILES et supprimables (engine : ≈1 325 l. ; arkqr : 193 l.).

**Verdict honnête.** Cette zone est dense. Environ 88 % des lignes sont CRITIQUES ou UTILES, et le gain réaliste est d'environ 5 % (≈5 300 lignes) :
- les sondes de mesure orphelines représentent ≈1 500 lignes ;
- des tests de route ou de CLI refont un contrat déjà couvert par `database`/`storage` ou par le smoke test des routes (≈1 000 lignes) ;
- des condensations en tables représentent ≈2 000 lignes ;
- le reste se compose de petits doublons.

Les décodeurs hostiles (PDF, JBIG2, JPEG 2000, TrueType), les golds gammonnet, la bit-identité des noyaux, les formats d'identifiants, issuance, migrate et syncremote, ainsi que la confiance X-Tenant-ID, sont à garder tels quels.
Le gisement de 260 k lignes se trouve donc surtout ailleurs : frontend, database, storage, ingest.

### Suppressions sûres les plus nettes (test couvrant vérifié)
- `internal/server/call_test.go:TestCallRouteCoverage` → `routes_smoke_test.go:TestRoutesSmoke_EmptyBody`.
- `internal/server/server_test.go:TestTenantHeaderRequiredOnV1` → `TestRoutesSmoke_TenantRequired`. `TestReadyzVersionMatches` → `TestHealthcheck_Ready`. `TestTenantHeaderReachesCatchAll` et `TestUnknownRouteHasItsOwnCode` sont identiques ; on en garde un.
- `internal/cli/cli_vacuum_test.go` (entier) → `database/db_vacuum_test.go:TestVacuum_ReclaimsSpaceAfterDeletes`.
- `internal/cli/cli_test.go` : `TestCLI_Search` et `TestCLI_SearchJSON` → `cli_search_parity_test.go:TestSearchOutputParity` ; `TestCLI_Verify` → `cli_verify_test.go:TestCLI_Verify_ReportsOrphans`. `TestCLI_ExportNoData` n'a pas d'assertion ; `TestCLI_Version` et `TestCLI_Help` sont futiles.
- `internal/cli/cli_arkid_test.go` → `domain/arkid_test.go:TestArkIDExamples`. `cli_reencode_test.go` → `db_reencode_test.go:TestReencodeAnalyses_RewritesLegacyRows`.
- `internal/gui/gammonnet_race_test.go` : 3 tests sur 4 → `gammonnet_eval_test.go:TestEvaluateGammonNetRaceRegimes`.
- `pkg/blunderdb/domain/xgid_test.go` : `TestDecodeXGIDFull`, `TestDecodeXGIDMoneyGame` et `TestDecodeXGIDJacobyBeaver` → les cas de `xgid_corpus.json` dans `TestDecodeXGIDContract`.
- `pkg/blunderdb/syncremote/contract_test.go:TestAStaleReceivedCursorRestartsFromAnEmptyOne` → `sync_test.go:TestStaleRemoteCursorRestartsFromTheBeginning`.
- `engine/gammonnet` : `TestParallelSearchIsBitIdentical` (2-ply), `TestParallelProbsIsBitIdentical` et `TestConcurrentSearchesAgree` → `parallel_test.go:TestParallelSearchFingerprint` et `TestSharedBudgetSearchesAgree`.
- `engine` `met_test.go` : 5 petits tests ConvertEMG → `TestMoneyGameSentinelIsNotAMatch`, `TestConvertEMGLossToMWCLoss_RoundTrip` et `TestEquityToMWC`.
- `document/pdf/scan_test.go:TestScanJPX` : la partie positive est couverte par `TestScanJPXOracle`, qui compare au pixel près. On garde le cas « flux cassé ».
- Sondes engine non citées : `cache_persistence_measure`, `cost_probe`, `cube_measure`, `deep_filter_measure`, `sparsity_measure`, `parallel_probe` et `TestComputeCubeMatrix_Cost`.
  - Avant suppression, il faut déplacer leurs aides partagées : `medianOf`, `envInt`, `coldCaches`, `quantile`.
  - Correction à l'affirmation du sous-audit : `cache_persistence_measure` n'est écarté que par `-short`. La nuit tourne en `-short` (`nightly.yml` gammonnet-race-full), donc il ne s'exécute qu'au build des **tags**, avec un cache d'environ 240 Mo et sans assertion.
- arkqr : `external_test.go`, `dump_ext_test.go` et `essai_test.go:TestEssaiArchiveGrille` sont des outils sous variable d'environnement, sautés partout.

### Condensations principales
- server : les 7 `Import*EndToEnd` passent en table (−110 l.). Le format Prometheus passe en sortie de référence (−60 l.). Une seule aide `postAs` au lieu de trois, et un montage de serveur partagé (−150 l.).
- cli : le contrat « stdout = un seul JSON » de `cli_format_json_test.go` (−110 l.), les codes de retour de `cli_import_test.go` (−90 l.), clamp/sanitize de `config_test.go` (−100 l.) et les imports par format de `cli_test.go`.
- engine : staleness (−70), compare (−60), gamephase (−50), CubeActionError (−30), bitboards (−30), libellés de cube → `testdata`.
- pkg : dans `domain/position_match_pairs_test.go`, le joueur 2 est dérivé par `Mirror()` (−120). `server/embed_test.go` passe en table (−70). Les tests ArkID, GNUbgID et OGID du parser aussi (−60).
- transcript : les tests money de `machine_test.go` passent en table (−25). `late_cube` et `forfeit_gesture` sont versés dans `forfeit_double` (−25).

## Benchmarks (33 dans la zone, sur ≈90 dans le dépôt)

Garde CI : job `benchstat` de `nightly.yml`.
- Commande : `go test -bench=. -short` sur `storage/sqlite`, `storage/sqlshared` et `engine/gammonnet`.
- Comparaison : `scripts/bench-compare.sh` contre `tasks/bench/baseline.txt`, ±10 % sur la moyenne géométrique de sec/op.
- `fuzz.yml` (macOS arm64) lance aussi un benchstat go/neon de `BenchmarkEvaluateBatchKernel`, informatif, sans seuil.

| benchmark | statut |
|---|---|
| gammonnet : LevelSolveBisection, LevelSolveClosed, BuildLevels, BuildLevelAnchors, CubeDecisionAtScore, CubeDecisionMoney, AnalysisBatchThroughput, NotationPhase, Encode, EvaluateBatchKernel, EvaluateBatchKernelPartial, EvaluateBatchKernelSiblings, Evaluate, EvaluateBatch, SortByEquity, LegalPlays (16) | **GARDÉS** : dans la baseline, comptent dans la moyenne géométrique |
| gammonnet : Decision2Ply, Decision2PlyMatch, Decision2PlyCorpus, Decision2PlyCorpusAlternate, ProbsSerial2Ply, ProbsParallel2Ply (6) | **Jamais en CI** : `b.Skip` sous `-short`. Outils manuels de mesure 2-ply. Garder 2 ou 3 au plus ; Decision2PlyCorpus et sa variante Alternate se fondent en un benchmark à sous-cas |
| direction `BenchmarkOpen` ; direction/service `BenchmarkSimulate_HeaviestFirstRun` ; jpx `BenchmarkWorstCase` | Orphelins de la CI, mais **cités comme source d'une constante** (doc.go : 318 événements en ~32 ms ; `simulateMaxRunCost` ; budgets JPEG 2000 en ns/pixel). À garder : documentation exécutable |
| middleware `BenchmarkCompress_SmallJSON`, `_NDJSON` ; arkqr `BenchmarkEncode`, `BenchmarkDecode` ; jbig2 `BenchmarkDecode` ; jpx `BenchmarkDecode` ; pdf `BenchmarkScan` ; transcription `BenchmarkClickFarCellWalk`, `BenchmarkClickFarCellJump` (9) | **Orphelins** : aucune CI ni script ne les lance. Ils ont servi à mesurer un perf commit ponctuel (pool gzip, format 2 arkqr, décodeurs rapides, clic d'un geste). Supprimables sans perte de garde (≈150 l.). Les garder seulement si on les branche sur la garde benchstat |

## Fuzz (27 dans le dépôt, 19 dans cette zone)

- Toutes les cibles rejouent leurs graines à chaque push : shard `fuzz-seeds` de `build.yml`, découverte automatique de `^func Fuzz`.
- Le fuzzing réel est hebdomadaire (`fuzz.yml`), avec une matrice à tenir à jour à la main. **Quatre cibles en sont absentes**, contrairement à la règle de l'en-tête de `fuzz.yml` (« the matrix must list every func Fuzz ») : `domain.FuzzDecodeArkID`, `document/jpx.FuzzDecode`, `document/jpx/internal/j2k.FuzzDecode` et `videomux.FuzzCheck`.
  - Elles ne sont jamais fuzzées au-delà de leurs graines. Il faut les ajouter à la matrice, pas les supprimer : ce sont des décodeurs d'entrées hostiles.
- Les autres cibles de la zone sont CRITIQUES : décodeurs d'entrées non fiables (XGID, OGID, codec et analyse binaire, BGNN, Decide, RPC, RunCall, PDF, JBIG2, TrueType, gestes de transcript, parser, searchquery). Aucune n'est à supprimer.

---
# Détail par zone


# Zone internal/server/** — audit des tests (128 fichiers, 19 432 lignes, 392 Test*)

## 1. Classement

| fichier | lignes | classe | raison (une ligne) | lignes supprimables |
|---|---|---|---|---|
| trust_boundary_test.go | 529 | CRITIQUE | masquage des erreurs internes, X-Read-Tenants opt-in, annulation d'import inter-tenant, plafond de corps (nés de correctifs) | 0 |
| routes_smoke_test.go | 355 | CRITIQUE | test générique sur Paths(): toute route /v1 derrière X-Tenant-ID, jamais 500/catch-all sur {}, forme de réponse déclarée | 0 |
| routes_parity_test.go | 37 | CRITIQUE | parité: toute route montée est dans Paths() (vue par TestDatabaseParity) ou justifiée | 0 |
| call_test.go | 318 | CRITIQUE | parité `call` local/distant; TestCallRouteCoverage redondant avec TestRoutesSmoke_EmptyBody; 3 tests StdoutResponseWriter fusionnables | 50 |
| middleware/tenant_test.go | 185 | CRITIQUE | format X-Tenant-ID (ADR-0005), mono-tenant refuse les autres, auteur X-User-Name | 0 |
| middleware/tenant_read_test.go | 133 | CRITIQUE | X-Read-Tenants: refusé sauf confiance, borne incluant l'écrivain | 0 |
| middleware/logging_test.go | 156 | CRITIQUE | TestCORS_DoesNotAllowReadTenants (confiance) + journalisation des causes; reste UTILE | 0 |
| deploy_recipes_test.go | 22 | CRITIQUE | les recettes de proxy effacent X-Read-Tenants | 0 |
| duel_seed_test.go | 78 | CRITIQUE | aucune route ne divulgue la graine d'un Duel (parcours de la table de routes) | 0 |
| handlers_tenant_test.go | 213 | CRITIQUE | (postgres) purge et isolation des tenants nommés, sessions | 0 |
| handlers_tenant_format_test.go | 81 | CRITIQUE | isolation SQLite des filtres; TestTenantHeaderNamedIsRejected redondant avec TestTenant_MalformedValues (garder 1 cas d'intégration; commentaire faux) | 25 |
| handlers_session_test.go | 113 | CRITIQUE | session isolée par tenant (scénario partagé PG); routes metadata d'écriture absentes | 0 |
| handlers_across_test.go | 384 | CRITIQUE | lectures multi-tenant: ordre, tenant de chaque élément, bornes, en-tête malformé | 0 |
| handlers_across_club_test.go | 221 | CRITIQUE | club: tenant non listé jamais lu, refus sans X-Read-Tenants | 0 |
| handlers_across_postgres_test.go | 264 | CRITIQUE | idem sous RLS, id d'un autre tenant listé | 0 |
| handlers_across_elsewhere_test.go | 52 | UTILE | route elsewhere; NeedsABoard recoupe contract_elsewhere "NeedsABoard" | 10 |
| handlers_transfer_test.go | 40 | CRITIQUE | transfer.pull ne lit que l'ensemble de lecture | 0 |
| handlers_transfer_postgres_test.go | 496 | CRITIQUE | transfert inter-tenant sous RLS sans doublon ni perte (dessin, dérivation, provenance); OmitProvenance recoupe ingest TestTransfer_OmitProvenance | 0 |
| handlers_share_postgres_test.go | 251 | CRITIQUE | partage collection/deck entre tenants, refus d'un objet d'autrui | 0 |
| handlers_analyses_parity_test.go | 212 | CRITIQUE | parité Database / daemon / remote sur analyses.merge+load | 0 |
| handlers_analyses_parity_postgres_test.go | 15 | CRITIQUE | même scénario sur PG | 0 |
| handlers_analyses_loadbyids_test.go | 111 | UTILE | ordre, ids inconnus, répétés (forme lot HTTP) | 0 |
| handlers_analyses_loadbyids_postgres_test.go | 37 | CRITIQUE | isolation tenant | 0 |
| handlers_list_fields_postgres_test.go | 39 | CRITIQUE | isolation tenant des decks | 0 |
| handlers_directions_postgres_test.go | 61 | CRITIQUE | isolation tenant des lectures de direction | 0 |
| handlers_direction_gestures_postgres_test.go | 111 | CRITIQUE | deux instances, course, isolation sous PG (scénarios partagés) | 0 |
| handlers_transcriptions_postgres_test.go | 48 | CRITIQUE | isolation tenant | 0 |
| handlers_training_generate_postgres_test.go | 36 | CRITIQUE | génération bornée au tenant | 0 |
| import_rows_postgres_test.go | 363 | CRITIQUE | empreintes des lignes écrites par un import, batch sous RLS (né d'un correctif) | 0 |
| handlers_imports_test.go | 694 | CRITIQUE | formats d'import XG/GnuBG/BGF/OGXM/.db/XGP/BGF-texte, filigrane d'export (ADR-0007); 7 tests EndToEnd fusionnables; TestImportRegistryTenantScoping redondant | 130 |
| handlers_import_batch_test.go | 325 | CRITIQUE | parité CLI, chemin hors racine refusé, reprise par journal | 0 |
| handlers_export_options_test.go | 213 | CRITIQUE | export: historique/transcriptions, refus mot de passe/clé inconnue, omitProvenance | 0 |
| handlers_xgid_test.go | 198 | CRITIQUE | XGID/OGID -> position, sentinelle Crawford (correctif) | 0 |
| handlers_met_test.go | 90 | CRITIQUE | MET Latin-1 décodé une fois (correctif) | 0 |
| handlers_changeset_test.go | 70 | UTILE | export/import de journal par HTTP (seule couverture HTTP du paquet changeset) | 0 |
| handlers_archive_test.go | 60 | UTILE | aller-retour archive par HTTP | 0 |
| handlers_gammonnet_test.go | 360 | CRITIQUE | analyzeMissing/sweepStale: comble le trou, garde les rollouts, réponse = décision du doubleur; 2 petits cas fusionnables | 20 |
| handlers_training_test.go | 145 | UTILE | journal d'entraînement, évaluation selon la MET du tenant | 0 |
| handlers_training_generate_test.go | 191 | UTILE | rejeu par graine, bornes 400/404; *Sources redondants avec engine/race et engine/training | 70 |
| handlers_gammonnet_rolls_test.go | 73 | UTILE | rolls + cache des cartes par tenant | 0 |
| handlers_gammonnet_scoremap_test.go | 34 | UTILE | bornes anti-DoS de scoreMap; fusionnable avec cubematrix | 10 |
| handlers_gammonnet_cubematrix_test.go | 22 | UTILE | borne de profondeur | 0 |
| handlers_gammonnet_exclusive_test.go | 80 | UTILE | un balayage par tenant, StartExclusive | 0 |
| handlers_rollout_test.go | 222 | UTILE | rollouts: stockage/filtre, annulation, équité du pool | 0 |
| handlers_direction_gestures_test.go | 828 | UTILE | protocole If-Match/428/409, idempotence, chaîne de versions, porte simulate; bornes de TestDirectionSimulate recoupent service TestSimulate_Bounds | 20 |
| handlers_directions_test.go | 614 | UTILE | lectures + ETag; seuls tests de Service.Statuses (aucun dans direction/service) | 0 |
| handlers_direction_confirm_list_test.go | 295 | UTILE | confirmation de lot, rollback, course (scénarios partagés PG) | 0 |
| handlers_direction_instances_test.go | 183 | UTILE | deux instances SQLite | 0 |
| handlers_direction_review_test.go | 86 | UTILE | chaque geste rend sa version | 0 |
| gesture_error_test.go | 91 | UTILE | échec ≠ refus (correctifs) | 0 |
| handlers_transcriptions_test.go | 526 | UTILE | protocole 428/409/410, ETag, matérialisation, candidats | 0 |
| handlers_transcriptions_import_test.go | 102 | UTILE | import idempotent | 0 |
| events_test.go | 501 | UTILE | SSE: resync, plafond par tenant, arrêt, déconnexion, pas de gzip | 0 |
| events_postgres_test.go | 15 | UTILE | même suite sur PG | 0 |
| events_instances_postgres_test.go | 186 | UTILE | diffusion entre deux instances | 0 |
| quota_test.go | 405 | UTILE | quotas par tenant; TestQuotaPositionsHelpSaysWhatIsChecked teste à moitié un texte d'aide | 10 |
| idempotency_test.go | 255 | UTILE | rejeu, portée tenant (critique), TTL/LRU; FailedAttemptNotCached fusionnable | 20 |
| idempotency_guard_test.go | 209 | UTILE | 422 sur clé réutilisée, concurrence, plafond par tenant | 0 |
| analysis_pool_test.go | 260 | UTILE | équité multi-tenant du pool, annulation | 0 |
| analysis_pool_maps_test.go | 64 | UTILE | équité pendant une phase cartes | 0 |
| analysis_queue_test.go | 53 | UTILE | état de file | 0 |
| admission_test.go | 77 | UTILE | porte lourde (correctifs) | 0 |
| import_spool_test.go | 290 | UTILE | réservation disque, archives creuses | 0 |
| handlers_domain_test.go | 393 | UTILE | aller-retour positions, collections vivantes (parité); 4 tests d'enveloppe futiles ou redondants | 70 |
| server_test.go | 171 | REDONDANT | TenantHeaderRequiredOnV1, ReadyzVersionMatches, Healthz, ReachesCatchAll recouverts; garder MetricsEndpoint, UnknownRouteEnvelope | 60 |
| errors_test.go | 99 | UTILE | cause dans le log, NotFound masque le pilote, busy retryable | 0 |
| errors_gzip_test.go | 70 | UTILE | cause journalisée avec/sans gzip (correctif) | 0 |
| collections_notfound_test.go | 63 | UTILE | id inconnu = 404 sur toutes les routes collection (correctif) | 0 |
| handlers_comments_carried_test.go | 29 | UTILE | auteur signé trop long refusé (correctif) | 0 |
| handlers_paging_test.go | 54 | UTILE | plafond de page sur chaque route de liste (générique) | 0 |
| handlers_search_cursor_test.go | 72 | UTILE | curseur forgé = 400 jamais 500 (correctif) | 0 |
| handlers_search_cursor_postgres_test.go | 10 | UTILE | idem PG | 0 |
| handlers_search_query_test.go | 168 | UTILE | parse/diagnostics, refus de requêtes illisibles | 0 |
| handlers_list_fields_test.go | 156 | REDONDANT | sémantique couverte par contract_list_fields testPositionListFields; garder plafond 400 et []≠null | 50 |
| handlers_match_list_test.go | 244 | FUTILE | badges et moveGrades sur base vide = câblage déjà vu par le smoke; FilterSortPaginate et FindByHash UTILE | 70 |
| handlers_match_best_play_test.go | 124 | REDONDANT | contract_best_play testMatchMovesBestPlay; garder les noms de champs JSON | 60 |
| handlers_export_plan_test.go | 102 | REDONDANT | contract_export_plan testExportPlanMatchesReport; garder 1 cas de mapping du corps | 55 |
| handlers_export_incremental_test.go | 49 | UTILE | export incrémental par HTTP (parité avec internal/cli/export_incremental_test) | 0 |
| handlers_collections_copy_test.go | 105 | UTILE | logique dans contract_collection_copy; ajoute 400/404 et idempotence | 0 |
| handlers_drawing_test.go | 71 | UTILE | set/get/clear + 400 sans écriture; sémantique dans contract_drawings | 0 |
| handlers_derivation_test.go | 126 | UTILE | champ absent ≠ null (bug de décodage) + 404 | 0 |
| handlers_public_id_test.go | 55 | FUSIONNABLE | set/get/clear, même gabarit que drawing | 25 |
| handlers_arkid_test.go | 52 | FUSIONNABLE | ArkID couvert par domain/arkid_test; ne garde que le paramètre expanded; gabarit serveur dupliqué | 20 |
| handlers_legalmoves_test.go | 70 | REDONDANT | coups légaux couverts par domain/moves_test; garder le 400 | 45 |
| handlers_epc_test.go | 90 | REDONDANT | arithmétique EPC = engine/epc_test TestComputeEPC; garder nil hors bearoff + 400 | 50 |
| handlers_openingbook_test.go | 70 | UTILE | livre absent/présent | 0 |
| handlers_lessons_markdown_test.go | 58 | REDONDANT | storagetest/lessonmd CheckLessonMarkdown + CheckLessonImportAtomic; garder le 400 | 20 |
| handlers_anki_undo_test.go | 53 | UTILE | contract_anki testAnkiUndoReviewRestoresState + mapping 409 | 15 |
| handlers_anki_apkg_test.go | 57 | UTILE | export .apkg par HTTP | 0 |
| handlers_filters_test.go | 57 | REDONDANT | contract_misc testFilterPins + checkFilterIsolation; garder le 404 | 30 |
| handlers_stats_report_test.go | 30 | FUTILE | cherche "<!doctype html>" dans un rapport déjà testé par internal/cli/cli_stats_views_test | 30 |
| handlers_stats_summary_test.go | 32 | UTILE | le résumé n'embarque pas les champs lourds | 0 |
| handlers_matches_mat_test.go | 64 | UTILE | export .mat par HTTP re-parsé | 0 |
| handlers_match_repair_test.go | 69 | UTILE | repair par upload | 0 |
| handlers_match_sheet_test.go | 72 | FUSIONNABLE | 3 tests -> 1 table (défauts, options partielles, plafond) | 15 |
| handlers_position_sheet_test.go | 79 | UTILE | défauts, refus, réimport | 0 |
| handlers_sheet_pdf_test.go | 65 | UTILE | PDF avec codes de réimport | 0 |
| handlers_documents_test.go | 83 | UTILE | import de relevé + repli | 0 |
| handlers_capture_test.go | 108 | UTILE | fromImage + attente de créneau | 0 |
| handlers_xgp_test.go | 82 | UTILE | format XGP par HTTP | 0 |
| handlers_duels_test.go | 293 | UTILE | gestes Duel, révision, redémarrage; 2 tests de refus fusionnables | 15 |
| handlers_health_test.go | 90 | UTILE | maintenance.run stream + créneau partagé | 0 |
| handlers_maintenance_test.go | 33 | UTILE | vacuum refusé sur PG | 0 |
| handlers_maintenance_sqlite_test.go | 44 | UTILE | vacuum SQLite, données intactes | 0 |
| handlers_tenant_sqlite_test.go | 52 | UTILE | purge refusée sur SQLite, données intactes | 0 |
| healthcheck_test.go | 105 | UTILE | sonde docker (URL, ready/not ready/étranger) | 0 |
| serve_test.go | 197 | UTILE | flags/env de serve, identité, backfill différé | 0 |
| options_test.go | 50 | UTILE | IdleTimeout câblé (correctif); applyDefaults teste un littéral | 12 |
| pprof_test.go | 97 | UTILE | listener pprof séparé et arrêté | 0 |
| ratelimit_server_test.go | 113 | UTILE | limiteur câblé, désactivé par défaut | 0 |
| metrics_cardinality_test.go | 57 | UTILE | labels de chemin bornés (bout en bout) | 0 |
| webstatic_test.go | 65 | UTILE | fichiers web sans tenant, données avec | 0 |
| routes_ops_test.go | 115 | UTILE | routes /ops séparables, POST seul, tenant requis | 0 |
| main_test.go | 24 | UTILE | TestMain (chdir) | 0 |
| bench_import_postgres_test.go | 491 | UTILE | banc (skip sans corpus/DSN) hors périmètre; ses helpers servent import_rows_postgres_test | 0 |
| call_fuzz_test.go | 77 | FUZZ | ne contient qu'un Fuzz (traité ailleurs) | 0 |
| routes_fuzz_test.go | 125 | FUZZ | ne contient qu'un Fuzz (traité ailleurs) | 0 |
| handlers/health_test.go | 106 | UTILE | readyz/healthz unitaires | 0 |
| middleware/compress_test.go | 208 | UTILE | gzip, flux incrémental, pool (contient 2 Benchmark) | 0 |
| middleware/metrics_test.go | 112 | REDONDANT | UnknownPathsShareOneLabel = metrics_cardinality TestMetrics_PathLabelsAreBounded; garder statut/durée | 40 |
| middleware/ratelimit_test.go | 123 | UTILE | seau par tenant, éviction LRU | 0 |
| middleware/requestid_test.go | 101 | UTILE | assainissement (injection de log), traceparent | 0 |
| metrics/metrics_test.go | 268 | FUSIONNABLE | exposition Prometheus: 4 tests de format -> 1 golden | 60 |
| openapigen/openapigen_test.go | 50 | CRITIQUE | openapi.yaml/doc/client Python à jour | 0 |
| openapigen/parse_test.go | 82 | UTILE | parseur AST = Paths() réel | 0 |
| openapigen/gestures_test.go | 101 | UTILE | contrat If-Match/409/428 déclaré | 0 |
| openapigen/docs_routes_test.go | 44 | UTILE | la doc headless ne cite que des routes réelles | 0 |
| webui/webui_test.go | 79 | UTILE | page + repli SPA | 0 |

(Chemins relatifs à `internal/server/`.)

## 2. Totaux par classe

| classe | fichiers | lignes | supprimables |
|---|---|---|---|
| CRITIQUE | 34 | 6 728 | 225 |
| UTILE | 77 | 10 841 | 252 |
| REDONDANT | 9 | 940 | 410 |
| FUSIONNABLE | 4 | 447 | 120 |
| FUTILE | 2 | 274 | 100 |
| FUZZ seul | 2 | 202 | 0 |
| **Total** | **128** | **19 432** | **~1 110** |

À part : gabarit dupliqué (voir §4.6), ~150 lignes de plus. Total réaliste : **~1 100 à 1 250 lignes (6 %)**.

## 3. Suppressions sûres (test → test qui couvre)

Tests génériques vérifiés : `routes_smoke_test.go` parcourt `srv.Paths()` : TestRoutesSmoke_TenantRequired (400 + enveloppe sans X-Tenant-ID, sur chaque route) et TestRoutesSmoke_EmptyBody (jamais de 500 ni de catch-all, statut cohérent avec le code, Content-Type conforme au type de handler). `routes_parity_test.go:TestRoutes_EveryServedRouteIsAccountedFor` + `internal/cli/parity_test.go:TestDatabaseParity` tiennent la parité route ↔ méthode Database ↔ commande CLI. Ces tests rendent inutile tout test de route qui ne vérifie que « répond 200 / n'est pas la route fourre-tout (catch-all) ».

- `call_test.go:TestCallRouteCoverage` → `routes_smoke_test.go:TestRoutesSmoke_EmptyBody` (même boucle `{}` sur Paths(), le smoke vérifie plus).
- `server_test.go:TestTenantHeaderRequiredOnV1` → `routes_smoke_test.go:TestRoutesSmoke_TenantRequired` (toutes les routes, pas seulement positions.list).
- `server_test.go:TestTenantHeaderReachesCatchAll` ≡ `handlers_domain_test.go:TestUnknownRouteHasItsOwnCode` (même requête, même assertion) : en supprimer un.
- `server_test.go:TestReadyzVersionMatches` → `healthcheck_test.go:TestHealthcheck_Ready` (vrai daemon, /readyz) + `handlers/health_test.go:TestReady_OK`.
- `server_test.go:TestHealthz` → `handlers/health_test.go:TestLive_NeverTouchesStorage` + `middleware/tenant_test.go:TestTenant_PublicPathsBypassTheGate`.
- `handlers_imports_test.go:TestImportRegistryTenantScoping` → `trust_boundary_test.go:TestImportRegistry_ScopeByEquality` (même registre, cas plus durs) et `TestImportCancel_CrossTenantHTTP`.
- `handlers_tenant_format_test.go:TestTenantHeaderNamedIsRejected` (7 sous-cas) → `middleware/tenant_test.go:TestTenant_MalformedValues` (mêmes valeurs alice/default/0/-1/007/1.0, plus le message qui nomme le format). Garder un seul cas d'intégration. Son commentaire décrit un autre test (refus mono-tenant) : à corriger.
- `handlers_match_list_test.go:TestStatsMatchBadgesHTTP`, `TestStatsTournamentBadgesHTTP`, `TestStatsMatchMoveGradesHTTP` : base vide → 200 et liste vide, soit le câblage déjà vérifié par TestRoutesSmoke_EmptyBody. La sémantique est dans `pkg/blunderdb/database/stats_badges_test.go`.
- `handlers_domain_test.go:TestMetadataCounts` (présence d'un champ) → TestRoutesSmoke_EmptyBody + `storagetest/contract_misc.go:testMetadataCounts`.
- `handlers_domain_test.go:TestLoadMissingReturnsNotFound` → `collections_notfound_test.go:TestCollectionRoutes_UnknownIDIsNotFound` + `errors_test.go:TestErrorBodyFor_NotFoundHidesDriverText`.
- `handlers_stats_report_test.go:TestStatsReportRoute` (cherche "<!doctype html>") → `internal/cli/cli_stats_views_test.go`.
- `middleware/metrics_test.go:TestMetrics_UnknownPathsShareOneLabel` → `metrics_cardinality_test.go:TestMetrics_PathLabelsAreBounded` (même propriété de bout en bout, avec la vraie liste de routes).
- `handlers_training_generate_test.go:TestGenerateBearoffSources`, `TestGenerateEvaluationSources` → `engine/race/generate_test.go:TestTheLibrarySourceKeepsThePositionAsItIs`, `TestTheBoardSourceNeverAsksTheSeedItself`, `TestAContactSeedIsRefusedByName`, et leurs équivalents dans `engine/training/evaluation_test.go`.
- Réductions (garder la seule assertion propre au HTTP, retirer la sémantique de stockage) :
  - `handlers_export_plan_test.go:TestExportPlanAgreesWithExportReport` → `storagetest/contract_export_plan.go:testExportPlanMatchesReport` ; garder 1 cas.
  - `handlers_match_best_play_test.go:TestMatchMovesBestPlayHTTP` → `storagetest/contract_best_play.go:testMatchMovesBestPlay` ; garder les noms de champs JSON.
  - `handlers_list_fields_test.go` → `storagetest/contract_list_fields.go:testPositionListFields` ; garder le plafond 400 et `[]` plutôt que `null`.
  - `handlers_filters_test.go:TestFilterSetPinned` → `storagetest/contract_misc.go:testFilterPins` + `tenant_isolation.go:checkFilterIsolation` ; garder le 404.
  - `handlers_lessons_markdown_test.go` → `storagetest/lessonmd.go:CheckLessonMarkdown` / `CheckLessonImportAtomic` ; garder le 400.
  - `handlers_epc_test.go` → `engine/epc_test.go:TestComputeEPC` (le pip 48 refait l'arithmétique) ; garder le nil hors bearoff et le 400.
  - `handlers_legalmoves_test.go` → `domain/moves_test.go` ; garder le 400.
  - `handlers_anki_undo_test.go` → `storagetest/contract_anki.go:testAnkiUndoReviewRestoresState` ; garder le 409.

## 4. Condensations proposées

1. **`handlers_imports_test.go`** : TestImportXGEndToEnd, GnuBG, BGF, OGXM, NativeDB, XGPPosition, BGFTextPosition → une table `{route, fixture, matches attendus, re-import = doublon}`. Gain ~110 lignes.
2. **Enveloppes d'erreur de `handlers_domain_test.go` et `server_test.go`** : TestVoidHandlerReturnsOK, TestInvalidJSONBody, TestUnknownRouteEnvelope et le cas catch-all → une table `{chemin, corps, statut, code}`. Gain ~50 lignes, en plus des suppressions du §3.
3. **`metrics/metrics_test.go`** : TestWritePrometheus_Format, _DatabaseSizeOmittedUntilSet, _EmptyRegistryStillExposesHeaders, _IsSortedAndStable → une sortie de référence (fichier golden). Gain ~60 lignes.
4. **Routes set/get/clear** : `handlers_public_id_test.go` + `handlers_drawing_test.go` (+ la partie set/get de `handlers_arkid_test.go`) → une table. Gain ~45 lignes.
5. **Petits refus** : `idempotency_test.go:TestIdempotency_FailedAttemptNotCached` + `idempotency_guard_test.go:TestIdempotency_ServerErrorNotCached` (4xx/5xx non mis en cache) ; `handlers_duels_test.go:TestDuelCreateUnknownSideIsInvalid` + `TestDuelActWithoutASideIsInvalid` ; `handlers_gammonnet_scoremap_test.go` + `handlers_gammonnet_cubematrix_test.go` (bornes) ; `handlers_match_sheet_test.go` (3 → 1) ; `call_test.go` : 3 tests StdoutResponseWriter. Gain ~90 lignes au total.
6. **Gabarit** : 35 fichiers ouvrent `sqlite.Open(":memory:")` et `New()` en ligne avec leur propre `post` (arkid, legalmoves, openingbook, epc…). Trois aides identiques coexistent : `postAs` (`handlers_session_test.go`), `postAsTenant` (`handlers_analyses_loadbyids_test.go`) et `postTenant` (build-tag postgres). Une aide non taguée suffit, avec `newTestServer`. Gain ~150 lignes, sans perte de couverture.

## 5. Verdict

La zone est dense et dans l'ensemble saine. Elle a déjà les tests génériques qu'il faut : smoke piloté par `Paths()`, parité route/Database/CLI, graine Duel sur toute la table, plafond de page sur toutes les listes, OpenAPI à jour. Les tests de confiance X-Tenant-ID / X-Read-Tenants (middleware, trust_boundary, across*, *_postgres) sont CRITIQUES et à garder tels quels. Les protocoles propres au daemon (If-Match/428/409/410, idempotence, SSE, quotas, pool équitable) n'ont pas d'autre couverture. Le gras se trouve dans une quinzaine de tests de routes qui refont la sémantique du contrat de stockage ou du moteur, et dans un résidu de tests de câblage antérieurs au smoke test (server_test, badges, TestCallRouteCoverage). Suppression réaliste : ~1 100 à 1 250 lignes sur 19 400 (6 %). Rien de critique n'est touché.


# Zone `pkg/blunderdb/engine/**` : audit des tests Go

126 fichiers `_test.go`, 22 572 lignes. Lecture seule, aucune suite lancée.

Contexte CI utile au classement : `build.yml` lance gammonnet en `-short` sauf sur les tags. `nightly.yml` lance `go test ./...` **sans** `-short`, et `fuzz.yml` lance `TestSearchMatchesTheGoldFile` (`BLUNDERDB_GOLD`). Un test sans assertion gardé seulement par `testing.Short()` tourne donc chaque nuit et à chaque tag.

Classes ajoutées au brief, faute de mieux :
- **MESURE** : instrument d'étude gardé par une variable d'environnement (`BLUNDERDB_*`), qui n'assère rien ou presque, mais qu'une ADR ou la doc cite comme recette. À garder, ou à sortir de la suite si l'on accepte de perdre la recette.
- **SUPPORT** : aide de test, sans test.
- **BENCH** / **FUZZ** : le fichier ne contient que des Benchmark ou des Fuzz.

## 1. Tableau

| fichier | lignes | classe | raison (une ligne) | lignes supprimables |
|---|---:|---|---|---:|
| aliases_test.go, main_test.go, race_on/off_test.go | 55 | SUPPORT | alias de types, TestMain (chdir), constante raceEnabled | 0 |
| analysis_upgrade_test.go | 111 | CRITIQUE | correction au décodage des verdicts importés (données) | 0 |
| analysisbin_test.go | 439 | CRITIQUE | format binaire des analyses : aller-retour, couverture des champs, version inconnue, bombe | 0 |
| analysiscodec_batch_test.go | 53 | UTILE | une entrée corrompue est signalée dans le décodage concurrent | 0 |
| analysiscodec_bomb_test.go | 205 | CRITIQUE | plafond de décompression zlib/zstd (sécurité à l'import) | 0 |
| analysiscodec_golden_test.go | 91 | CRITIQUE | blobs zstd de référence décodés octet pour octet | 0 |
| analysiscodec_test.go | 168 | FUSIONNABLE | 4 `TestCubeActionError_*` en une table ; libellés en partie doublons de cube_labels | 50 |
| cube_labels_test.go | 25 | CRITIQUE | une seule table de libellés partagée avec le frontend | 0 |
| analysismerge_test.go | 120 | CRITIQUE | fusion des analyses importées (perte de coups ou d'actions) | 0 |
| arkid_hash_test.go | 38 | CRITIQUE | ArkID et Zobrist : même ligne quel que soit le joueur au trait | 0 |
| bitboards_test.go | 128 | FUSIONNABLE | masques stockés et lus par la recherche ; 3 tests OccupancyMasks en une table | 30 |
| checkersources_test.go | 158 | CRITIQUE | sources par moteur dans la charge binaire et version du blob | 0 |
| codec_columns_test.go | 496 | CRITIQUE | colonnes stockées, forme compacte, recompression | 0 |
| codec_fuzz_test.go | 91 | FUZZ | Fuzz uniquement | 0 |
| decision_margin_test.go | 47 | UTILE | déjà en table, dense | 0 |
| epc_test.go | 97 | CRITIQUE | valeurs EPC de référence ; `TestPositionBearoff` et `TestCombination` testent des aides internes | 30 |
| explain_test.go | 226 | UTILE | explications : silence, sens, dialectes de notation | 0 |
| gamephase_test.go | 143 | FUSIONNABLE | 8 cas de ClassifyGamePhase à mettre en une table | 50 |
| gametype_test.go | 189 | UTILE | bornes sourcées, symétrie miroir | 0 |
| met_equity_mwc_test.go | 35 | CRITIQUE | ancrages de l'échelle normalisée (ADR-0019) | 0 |
| met_table_test.go | 138 | CRITIQUE | import d'une MET gnubg : refus, Latin-1, empreinte | 0 |
| met_test.go | 430 | CRITIQUE | table Kazaross publiée, antisymétrie, raccord Zadeh ; 5 petits tests doublons | 50 |
| movenotation_test.go | 162 | UTILE | coup canonique, prises, dialectes | 0 |
| positioncodec_state_test.go | 32 | CRITIQUE | état binaire et forme compacte du plateau, sur 2 000 plateaux | 0 |
| quiz_test.go | 157 | UTILE | notation des réponses de quiz | 0 |
| similarity_test.go | 80 | UTILE | métrique de similarité | 0 |
| xg_counting_test.go | 184 | UTILE | colonnes forcé, cube serré, coup joué | 0 |
| zobrist_test.go | 344 | CRITIQUE | stabilité et équivalences du hachage Zobrist, champs exclus (ADR-0001/0028) | 0 |
| bearoffgen/checkpoint_test.go | 128 | CRITIQUE | pause et reprise donnent le même fichier ; point de reprise tronqué refusé | 0 |
| bearoffgen/onesided_test.go | 166 | CRITIQUE | identité octet pour octet avec gnubg (oracle large par env) | 0 |
| bearoffgen/position_test.go | 68 | UTILE | bijection de l'index | 0 |
| bearoffgen/twosided_test.go | 270 | CRITIQUE | identité avec gnubg, parallèle = série, reprise | 0 |
| bearoffgen/verify_test.go | 225 | UTILE | vérification des tables ; boucle de monotonie écrite deux fois | 15 |
| gammonnet/bearoff_floor_measure_test.go | 337 | MESURE | env, n'assère rien, cité par ADR-0027 | 0 |
| gammonnet/bitparity_test.go | 88 | CRITIQUE | empreinte `evaluationDigest` (ADR-0106) | 0 |
| gammonnet/cache_persistence_measure_test.go | 152 | FUTILE | n'assère rien, ~240 Mo, tourne chaque nuit et à chaque tag (garde `-short` seulement) | 152 |
| gammonnet/cancel_test.go | 170 | UTILE | annulation sans effet sur le résultat | 0 |
| gammonnet/compare_test.go | 190 | FUSIONNABLE | 7 `TestCompareOne_*` de même forme | 60 |
| gammonnet/cost_probe_test.go | 69 | FUTILE | env, « asserts nothing », cité nulle part | 69 |
| gammonnet/counters_test.go | 126 | UTILE | compteurs ; `TestKernelNameNamesARealPath` est un getter | 14 |
| gammonnet/cube_beaver_test.go | 105 | CRITIQUE | beaver dans Decide | 0 |
| gammonnet/cube_closedform_measure_test.go | 386 | CRITIQUE | mal nommé : forme close contre bissection et conventions (vraies assertions), puis Benchmarks | 0 |
| gammonnet/cube_efficiency_measure_test.go | 374 | MESURE | env, étude citée par ADR-0029 | 0 |
| gammonnet/cube_fuzz_test.go | 136 | FUZZ | FuzzDecide uniquement | 0 |
| gammonnet/cube_gold_test.go | 396 | CRITIQUE | gold du videau contre upstream | 0 |
| gammonnet/cubematrix_test.go | 210 | UTILE | grille des scores ; `TestComputeCubeMatrix_Cost` n'a que des Logf, hors `-short` | 22 |
| gammonnet/cube_measure_test.go | 207 | FUTILE | env, « n'assère rien », non cité ; ~15 lignes d'aides à déplacer (`medianOf`, `envInt`) | 192 |
| gammonnet/cube_test.go | 402 | CRITIQUE | courbe live, Crawford, Jacoby, TooGood ; `TestCubeOwnerMirror` et `TestMatchStateSwap` triviaux | 25 |
| gammonnet/decision_cost_bench_test.go | 65 | BENCH | Benchmarks uniquement | 0 |
| gammonnet/deep_filter_measure_test.go | 470 | FUTILE | env, « asserts nothing », non cité | 470 |
| gammonnet/domaineval_met_test.go | 77 | CRITIQUE | MET au bord du domaine | 0 |
| gammonnet/domaineval_plays_test.go | 69 | UTILE | EvaluatePlays d'accord avec la recherche complète | 0 |
| gammonnet/domaineval_reuse_test.go | 82 | CRITIQUE | searcher réutilisé bit pour bit | 0 |
| gammonnet/domaineval_test.go | 492 | CRITIQUE | normalisation à chaque score, Crawford, TooGood (3 commits de correctif) | 0 |
| gammonnet/encoding_test.go | 233 | CRITIQUE | encodage des entrées du réseau | 0 |
| gammonnet/eval_measure_test.go | 296 | MESURE | env ; recette des chiffres de manuel_eval.rst (ADR-0012) | 0 |
| gammonnet/filter_test.go | 126 | UTILE | régimes du filtre comme gn_search.c | 0 |
| gammonnet/fma_test.go | 89 | CRITIQUE | aucune FMA émise (ADR-0106) | 0 |
| gammonnet/gold_corpus_test.go | 361 | CRITIQUE | corpus gold synchronisés | 0 |
| gammonnet/gold_test.go | 218 | CRITIQUE | parité de recherche (env, lancé par fuzz.yml) | 0 |
| gammonnet/integration_gate_test.go | 481 | CRITIQUE | porte d'intégration contre XG et gnubg (env, ADR-0014) ; aides partagées | 0 |
| gammonnet/kernel_avx2_amd64_test.go | 42 | CRITIQUE | ni FMA ni frame pointer dans le noyau généré | 0 |
| gammonnet/kernel_bench_test.go | 118 | BENCH | Benchmarks uniquement | 0 |
| gammonnet/kernel_identity_test.go | 504 | CRITIQUE | bit-identité des noyaux (ADR-0024) | 0 |
| gammonnet/kernel_live_units_test.go | 54 | CRITIQUE | saut des unités mortes, bit pour bit | 0 |
| gammonnet/kernel_neon_arm64_test.go | 72 | CRITIQUE | NEON sans FMA (arm64 seulement) | 0 |
| gammonnet/legalcount_test.go | 23 | UTILE | enregistrement qui distingue un coup forcé d'une décision | 0 |
| gammonnet/mapcache_test.go | 347 | UTILE | cache des cartes : bit pour bit, éviction, copies | 0 |
| gammonnet/mapphases_test.go | 234 | UTILE | phases des cartes, annulation | 0 |
| gammonnet/moves_capacity_test.go | 103 | CRITIQUE | capacité du générateur sur le pire double | 0 |
| gammonnet/moves_diff_test.go | 261 | CRITIQUE | générateurs d'accord avec domain, table des jets | 0 |
| gammonnet/moves_order_test.go | 216 | CRITIQUE | ordre des coups légaux comme upstream | 0 |
| gammonnet/multicore_probe_test.go | 120 | MESURE | env, cité par ADR-0093 et ADR-0120 | 0 |
| gammonnet/network_fuzz_test.go | 174 | UTILE | Fuzz plus TestLoadBGNNSeeds | 0 |
| gammonnet/network_half_test.go | 91 | CRITIQUE | float16 exhaustif, BGN6 strict | 0 |
| gammonnet/parallel_claim_test.go | 391 | CRITIQUE | réquisition des cœurs (ADR-0120) ; contient une sonde env citée | 0 |
| gammonnet/parallel_probe_test.go | 282 | FUTILE | env, « asserts nothing », non cité ; garder `coldCaches` et `quantile` (~30 l.) | 252 |
| gammonnet/parallel_test.go | 239 | CRITIQUE | `TestParallelSearchFingerprint` (ADR-0093) | 0 |
| gammonnet/parity_test.go, parity_alternate_test.go | 168 | CRITIQUE | parité du réseau contre la référence | 0 |
| gammonnet/policy_test.go | 216 | CRITIQUE | politique contre le corpus de référence | 0 |
| gammonnet/position_test.go | 242 | CRITIQUE | orientation des points ; plus des Benchmarks | 0 |
| gammonnet/prefetch_test.go | 243 | UTILE | préchargement bit pour bit, dédoublonnage, panic | 0 |
| gammonnet/race_on/off_test.go, testbearoff_test.go | 42 | SUPPORT | aides | 0 |
| gammonnet/rankallplays_test.go | 107 | UTILE | searcher mutualisé = searcher neuf, en concurrence | 0 |
| gammonnet/referential_test.go | 123 | CRITIQUE | EquityScale (ADR-0019) | 0 |
| gammonnet/response_test.go | 47 | CRITIQUE | la réponse est la décision du doubleur vue de l'autre côté | 0 |
| gammonnet/rollmap_test.go | 285 | UTILE | carte des jets | 0 |
| gammonnet/root_stage_test.go | 253 | CRITIQUE | composition écrite dans la spec | 0 |
| gammonnet/scoremap_test.go | 263 | UTILE | carte des scores (3 commits de correctif) | 0 |
| gammonnet/search_cube_test.go | 157 | CRITIQUE | recherche avec videau, Crawford | 0 |
| gammonnet/search_levels_test.go | 173 | CRITIQUE | somme de contrôle des niveaux, accord avec gammonNet | 0 |
| gammonnet/search_probs_test.go | 293 | CRITIQUE | Probs ; `TestParallelProbsIsBitIdentical` doublon | 45 |
| gammonnet/search_test.go | 431 | CRITIQUE | ouvertures, cache ; 2 tests de parallélisme ou concurrence en doublon | 90 |
| gammonnet/sparsity_measure_test.go | 190 | FUTILE | env, « n'assère rien », non cité | 190 |
| gammonnet/staleness_test.go | 128 | FUSIONNABLE | contenu critique (protège les analyses importées), 7 petits tests | 70 |
| gammonnet/supersede_test.go | 60 | CRITIQUE | garde les entrées des autres moteurs et les rollouts | 0 |
| gammonnet/terminal_test.go | 293 | CRITIQUE | positions terminales, MET de l'enjeu | 0 |
| gammonnet/threeply_measure_test.go | 199 | MESURE | env, étude 3-ply citée ; aide utilisée par deep_filter | 0 |
| gammonnet/tile_test.go | 174 | CRITIQUE | pas de débordement de tuile dans le noyau | 0 |
| race/convolve_beyond_test.go | 180 | CRITIQUE | correction hors du jan contre un oracle (env) | 0 |
| race/convolve_test.go | 113 | CRITIQUE | convolution contre l'exact embarqué | 0 |
| race/epc_parity_test.go | 196 | UTILE | oracle de l'ancienne implémentation, 6 000 plateaux ; barre | 0 |
| race/eval_test.go | 280 | CRITIQUE | trois régimes de course (ADR-0012) | 0 |
| race/generate_histogram_test.go | 259 | UTILE | répartition contre de vraies courses (hors `-short`) | 0 |
| race/generate_test.go | 448 | UTILE | générateur d'exercices de bearoff | 0 |
| race/main_test.go, testsupport_test.go | 42 | SUPPORT | aides | 0 |
| race/money_test.go | 123 | CRITIQUE | verdicts money, TooGood atteignable | 0 |
| race/twosided_test.go | 148 | CRITIQUE | plans et verdicts identiques à gnubg | 0 |
| reach/reach_test.go | 204 | UTILE | coups et distance contre un oracle | 0 |
| rollout/gauge_test.go | 146 | CRITIQUE | jauge contre les rollouts XG (hors `-short` et `-race`) | 0 |
| rollout/norace_test.go, race_test.go | 13 | SUPPORT | aides | 0 |
| rollout/rollout_test.go | 492 | CRITIQUE | reproductibilité, échelle du cube possédé, DMP, réponse | 0 |
| rollout/spec_test.go | 89 | UTILE | spec et signatures | 0 |
| training/cost_test.go | 117 | UTILE | budget par question (ADR-0041 r.5) ; 6 commits de stabilisation | 0 |
| training/evaluation_histogram_test.go | 243 | UTILE | histogramme des pips (hors `-short`) | 0 |
| training/evaluation_test.go | 401 | UTILE | générateur Évaluation (noms parallèles à race/generate, autre code) | 0 |
| training/race_on/off_test.go | 14 | SUPPORT | aides | 0 |

## 2. Totaux par classe

| classe | fichiers | lignes | lignes supprimables |
|---|---:|---:|---:|
| CRITIQUE | 62 | 12 818 | 240 |
| UTILE | 31 | 5 725 | 51 |
| FUSIONNABLE | 5 | 757 | 260 |
| FUTILE | 6 | 1 370 | 1 325 |
| MESURE (env, citée) | 5 | 1 326 | 0 |
| FUZZ / BENCH seuls | 4 | 410 | 0 (hors périmètre) |
| SUPPORT | 13 | 166 | 0 |
| **Total** | **126** | **22 572** | **≈ 1 876 (8 %)** |

Fichiers qui ne contiennent que des Fuzz : `codec_fuzz_test.go`, `gammonnet/cube_fuzz_test.go`. Que des Benchmarks : `gammonnet/decision_cost_bench_test.go`, `gammonnet/kernel_bench_test.go`. `cube_closedform_measure_test.go` en contient surtout, mais ses deux Test assèrent vraiment.

## 3. Suppressions sûres

**Instruments sans assertion, cités par aucune ADR ni aucune doc** (vérifié par grep dans `docs/adr`, `doc/source` et `tasks/BACKLOG.md`) :
- `gammonnet/cache_persistence_measure_test.go`, tout le fichier : `TestMeasureCacheAcrossDecisions` et sa variante `Unbounded`. Seule la garde `-short` les écarte : ils tournent donc chaque nuit et à chaque tag (2-ply sur 16 décisions, deux fois, et un cache de ~240 Mo) sans rien asserter. Le commentaire d'en-tête dit déjà la conclusion. À défaut de suppression, les passer sous variable d'environnement.
- `gammonnet/cost_probe_test.go:TestProbeDecisionCost`.
- `gammonnet/cube_measure_test.go:TestMeasureCubeShare`. Déplacer d'abord `medianOf` et `envInt`, dont dépendent `cube_efficiency_measure` et `deep_filter_measure`. Les aides `measureCorpus`, `timeCubeDecision`, etc. ne servent qu'à `sparsity_measure`, à supprimer avec lui.
- `gammonnet/deep_filter_measure_test.go:TestDeepFilterMeasure` et `TestDeepCubeMeasure`.
- `gammonnet/sparsity_measure_test.go:TestMeasureSparsityByNetwork` et `TestMeasureNetworkCost`.
- `gammonnet/parallel_probe_test.go` : `TestProbeParallelSpeedup`, `TestProbeRollCost`, `TestProbeMachineCeiling`, `TestProbeCacheHitRate`. Garder `coldCaches` et `quantile`, utilisés par `multicore_probe`, `parallel_claim` et `eval_measure`.
- `gammonnet/cubematrix_test.go:TestComputeCubeMatrix_Cost` : que des `t.Logf`, hors `-short`.

**Doublons** :
- `met_test.go:TestConvertEMGLossToMWCLoss_MoneyGame` et `_NegativeMatchLength`. Couverts par `met_test.go:TestMoneyGameSentinelIsNotAMatch`, qui boucle sur les longueurs 0, −1, 99999 et horizon+1.
- `met_test.go:TestConvertEMGLossToMWCLoss_Crawford`, `_ZeroError` et `TestNormalMatchEquityIsUnchanged`. Couverts par `met_test.go:TestConvertEMGLossToMWCLoss_RoundTrip` (cas « Crawford 1v3 », « 7pt even », signe positif) et par `met_equity_mwc_test.go:TestEquityToMWC` (écart = perte convertie).
- `gammonnet/search_test.go:TestParallelSearchIsBitIdentical` (2-ply). Couvert par `parallel_test.go:TestParallelSearchFingerprint`, chemin « normal » : 2-ply, 6 cas, 6 et NumCPU ouvriers, bit pour bit. Le cas limite de 64 ouvriers reste dans `TestParallelSearchIsBitIdenticalOnePly`, à conserver car il tourne en `-short`.
- `gammonnet/search_probs_test.go:TestParallelProbsIsBitIdentical`. Couvert par `parallel_test.go:TestParallelSearchFingerprint`, chemin « probs-ply3 » : même fonction Probs, plus profond, fourches imbriquées.
- `gammonnet/search_test.go:TestConcurrentSearchesAgree` (8 searchers concurrents à 1-ply). Couvert par `parallel_test.go:TestSharedBudgetSearchesAgree` (searchers concurrents à 2-ply contre la série) et par `rankallplays_test.go:TestRankAllPlaysConcurrentPooledMatchesFresh`.

**Futiles** :
- `epc_test.go:TestCombination` et `TestPositionBearoff` : aides internes, couvertes par les valeurs de référence de `epc_test.go:TestComputeEPC`, puisqu'un mauvais index donne un mauvais EPC.
- `gammonnet/cube_test.go:TestCubeOwnerMirror` et `TestMatchStateSwap` : un échange de champs, déjà exercé à chaque miroir de `cube_gold_test.go:TestCubeDecideMatchesTheGoldFile`.
- `gammonnet/counters_test.go:TestKernelNameNamesARealPath` : un getter. La sélection du noyau est tenue par `kernel_identity_test.go:TestResolveKernelRefusesWhatItCannotProvide`.

## 4. Condensations proposées

| où | quoi | en quoi | gain |
|---|---|---|---:|
| analysiscodec_test.go | `TestCubeActionError_DoublingDecisions`, `_NoDouble`, `_Responses`, `_Unrecognized` | une table `{action, attendu, ok}` | ~30 |
| analysiscodec_test.go | `TestCanonicalCubeAction_ImporterLabels` | verser ses libellés absents (`nd`, `dt`, `dp`, variantes d'espaces, `garbage`) dans `testdata/cube_action_labels.json`, déjà lu par `cube_labels_test.go` et par le frontend | ~20 |
| gamephase_test.go | les 8 `TestClassifyGamePhase_*` | une table `{nom, noirs, blancs, sortis, phase}` | ~50 |
| gammonnet/staleness_test.go | les 7 `TestIsStaleAnalysis*` | une table `{analyse, profondeur cible, périmé}` | ~70 |
| gammonnet/compare_test.go | les 7 `TestCompareOne_*` | une table `{stocké, coup gammonNet, même, refusé, coût}` | ~60 |
| bitboards_test.go | les 3 `TestOccupancyMasks_*` | une table `{plateau, occ1, occ2, pt1, pt2}` | ~30 |
| bearoffgen/verify_test.go | la boucle de monotonie de `TestDomain_NamesAndSizes` (un face) et de `TestEstimate_SizesAndCostsGrowWithTheDomain` (deux faces) | une aide appelée sur `OneSidedCandidates()` et sur `Candidates()` | ~15 |
| epc_test.go | `TestZeroCheckers` | un cas de la table de `TestComputeEPC` ; ôter aussi le `t.Logf` bavard | ~10 |

Instruments MESURE à garder, parce qu'une ADR ou la doc les cite comme recette : `eval_measure` (chiffres de manuel_eval.rst), `threeply_measure`, `multicore_probe`, `parallel_claim:TestProbeVisibleLatencyUnderBatch`, `bearoff_floor_measure` (ADR-0027) et `cube_efficiency_measure` (ADR-0029). Ils ne coûtent rien en CI. On pourrait les sortir de la suite vers un `cmd/` d'étude, mais ce serait un changement de rangement, pas un gain de couverture.

## 5. Verdict

La zone est dense et presque toute critique. Bit-identité des noyaux, golds contre upstream, parité avec gnubg octet pour octet, échelle d'équité, Zobrist, formats de stockage : il n'y a là rien à couper sans affaiblir un invariant de `engine/gammonnet/CLAUDE.md`. Le vrai gisement, ~1 300 lignes, est fait d'instruments de mesure sans assertion et cités nulle part, dont un (`cache_persistence_measure`) tourne chaque nuit pour rien. Le reste se ramène à ~550 lignes de doublons et de condensations en table, surtout dans `met_test.go`, les tests de parallélisme d'avant `TestParallelSearchFingerprint`, et quatre petits fichiers de tests unitaires écrits un cas par fonction.


# Zone CLI / GUI / cmd / config — audit des tests Go

103 fichiers *_test.go, 17 362 lignes. Aucun Benchmark ni Fuzz dans la zone. Rien n'a été modifié dans le dépôt, aucune suite lancée.

## 1. Classement

| fichier | lignes | classe | raison (une ligne) | lignes supprimables |
|---|---|---|---|---|
| internal/cli/parity_test.go | 811 | CRITIQUE | parité CLI/GUI/serveur par réflexion sur chaque méthode de Database (37 correctifs) | 0 |
| internal/cli/export_parity_test.go | 397 | CRITIQUE | même export GUI/CLI/démon comparé table par table | 0 |
| internal/cli/cli_search_parity_test.go | 126 | CRITIQUE | sortie de search figée octet par octet (golden), tous formats | 0 |
| internal/cli/cli_transfer_test.go | 308 | CRITIQUE | transfert/export sans provenance refusé (ADR-0007) | 0 |
| internal/cli/cli_elsewhere_test.go | 268 | CRITIQUE | l'autre fichier est lu, jamais écrit ni migré (rien côté destinataire) | 0 |
| internal/cli/cli_repair_test.go | 85 | CRITIQUE | repair réhache les positions Crawford (hachage Zobrist) | 0 |
| internal/cli/cli_import_database_test.go | 106 | CRITIQUE | import .db identique au bureau/démon, idempotent | 0 |
| internal/cli/cli_dispatch_test.go | 38 | CRITIQUE | IsCommand couvre handlers() : sinon la commande ouvre la GUI | 0 |
| internal/cli/cli_archive_test.go | 101 | CRITIQUE | format archive papier : export puis réimport | 0 |
| internal/cli/cli_test.go | 867 | FUSIONNABLE | mélange : 13 tests redondants/futiles, imports par format et create à mettre en table | 305 |
| internal/cli/cli_format_json_test.go | 350 | FUSIONNABLE | 7 tests « stdout = un seul JSON » identiques → une table ; RenderResults_Formats redondant | 155 |
| internal/cli/cli_import_test.go | 311 | FUSIONNABLE | contrat des codes de retour (9 tests quasi identiques) → 2 tables | 90 |
| internal/cli/cli_stats_test.go | 226 | FUSIONNABLE | en-têtes littéraux ; MWC/BackwardCompat/FormatJSONViaCLIRun redondants | 100 |
| internal/cli/cli_completion_test.go | 87 | FUSIONNABLE | 5 tests de littéraux de scripts → 1 table ; garder TestCommandNames_IncludesEveryHandler | 35 |
| internal/cli/cli_verify_test.go | 163 | REDONDANT | logique couverte par db_verify_test.go ; garder un test de rendu | 80 |
| internal/cli/cli_vacuum_test.go | 70 | REDONDANT | db_vacuum_test.go:TestVacuum_ReclaimsSpaceAfterDeletes | 65 |
| internal/cli/cli_arkid_test.go | 29 | REDONDANT | domain/arkid_test.go:TestArkIDExamples (mêmes chaînes) | 25 |
| internal/cli/cli_reencode_test.go | 29 | REDONDANT | database/db_reencode_test.go:TestReencodeAnalyses_RewritesLegacyRows | 25 |
| internal/cli/cli_interrupt_test.go | 45 | FUTILE | NilOnInterrupt teste un nil ; le cas signal n'est pas testable | 10 |
| internal/cli/cli_document_test.go | 490 | UTILE | politique d'import d'un relevé (--accept-complete, --fallback), 7 correctifs | 0 |
| internal/cli/cli_tournament_test.go | 574 | UTILE | sous-commandes tournament (verify code retour, move, hall, tables) | 0 |
| internal/cli/cli_collection_test.go | 357 | UTILE | contrats CSV/JSON scriptables, export avec transcriptions et mot de passe | 0 |
| internal/cli/cli_duel_test.go | 321 | UTILE | un appel = un processus (ADR-0072), révision périmée refusée | 0 |
| internal/cli/cli_anki_test.go | 311 | UTILE | en-têtes CSV/JSON des commandes anki et stats plan | 0 |
| internal/cli/cli_transcribe_test.go + _write + _marks + _import | 460 | UTILE | relecture/rejeu de transcription .mat, refus de source ambiguë | 0 |
| internal/cli/cli_bearoff_test.go | 209 | UTILE | verify échoue sur table corrompue, generate idempotent | 0 |
| internal/cli/cli_lesson_test.go | 180 | UTILE | cycle de vie, HTML autonome sans script ni réseau | 0 |
| internal/cli/cli_search_query_test.go + cli_search_corpus_flags_test.go | 273 | UTILE | drapeaux ≡ jetons du langage de requête, curseur complet | 0 |
| internal/cli/cli_stats_views_test.go + cli_stats_tournament_test.go | 247 | UTILE | formes JSON (objet vs liste), rapport autonome, merge/swap | 0 |
| internal/cli/export_incremental_test.go + export_plan_test.go | 207 | UTILE | export incrémental porte le nouveau commentaire ; plan = rapport | 0 |
| internal/cli/cli_players_test.go | 127 | UTILE | chance non mesurée = champ vide, pas 0 | 0 |
| internal/cli/cli_list_export_test.go + cli_list_window_test.go | 154 | UTILE | export entier (pas la limite 10 de list), durée inconnue vide | 0 |
| internal/cli/cli_rollout_test.go | 118 | UTILE | --store puis analyze reprend ; échec d'écriture = code non nul | 0 |
| internal/cli/cli_export_mat_test.go | 102 | UTILE | sémantique --file/--dir du .mat propre au CLI | 0 |
| internal/cli/cli_comment + capture + collection_suggest + training + tournament_proposals | 381 | UTILE | règles de commande (score obligatoire sur capture, auteur, repêchage) | 0 |
| internal/cli/cli_match_* (histogram, metadata, repair, review, win_trace) | 215 | UTILE | rendu de match : temps inconnu absent, erreur de review remontée | 0 |
| internal/cli/cli_openingbook + rolls + scoremap + maintenance + sheet_pdf | 241 | UTILE | petites commandes moteur/maintenance, bornes refusées | 0 |
| internal/cli/cli_doc_sync_test.go | 95 | UTILE | contrat doc : chaque commande a sa section dans cli*.rst | 0 |
| internal/cli/cli_stats_fixtures_test.go + main_test.go | 106 | UTILE | aides et TestMain (chdir), aucun test | 0 |
| internal/gui/libraries_test.go | 626 | CRITIQUE | groupes de bibliothèques, verrous, réouverture : perte de données (9 correctifs) | 0 |
| internal/gui/transfer_test.go | 360 | CRITIQUE | transfert sans doublon, annulation ne reprend que ce qu'elle a ajouté | 0 |
| internal/gui/gammonnet_eval_test.go | 320 | CRITIQUE | régimes de course, refus hors horizon MET (ADR-0019) | 0 |
| internal/gui/elsewhere_test.go | 113 | CRITIQUE | lecture des groupes en attente par hachage, sans écriture | 0 |
| internal/gui/sync_test.go | 379 | UTILE | jeton jamais dans un journal, états de synchro persistés | 0 |
| internal/gui/tournamentdisplay_test.go | 336 | UTILE | n'expose que la page nommée, ETag/304 ; QRDataURI_IsAPNG futile | 7 |
| internal/gui/bearoff_status_test.go | 309 | UTILE | table corrompue = manquante, estimation des domaines | 0 |
| internal/gui/media_test.go + media_unix + media_repair | 547 | UTILE | ne sert que les vidéos ouvertes, refuse FIFO, CORS | 0 |
| internal/gui/shutdown_test.go | 256 | UTILE | arrêt : annule les tâches avant de fermer, pas de double attente | 0 |
| internal/gui/gammonnet_batch_test.go + jobs_test.go | 460 | UTILE | priorités des tâches ; légère redite Visible/InteractiveSearch | 20 |
| internal/gui/maintenance + rollout + gammonnet_queue + gammonnet_maps + long_ops | 798 | UTILE | files d'attente, annulation, bornes identiques au CLI | 0 |
| internal/gui/identity_test.go | 229 | FUSIONNABLE | 9 tests d'identité → 3 ; round-trip en partie couvert par issuance_test.go | 80 |
| internal/gui/pure_helpers_test.go | 246 | FUSIONNABLE | IsDirectory/PathExists = os.Stat ; DeleteFile/Collect/ReadFile → tables | 115 |
| internal/gui/gammonnet_race_test.go | 93 | REDONDANT | 3 tests = cas de gammonnet_eval_test.go:TestEvaluateGammonNetRaceRegimes | 65 |
| internal/gui/versioncheck_test.go | 100 | FUTILE | TrimPrefix, décodage JSON hors code, test sans assertion | 58 |
| internal/gui/bound_methods_test.go | 195 | UTILE | surface exposée à la webview figée (17 correctifs) | 0 |
| internal/gui/clipboard_test.go | 107 | UTILE | choix du presse-papiers ; Exhaustive recoupe la table | 15 |
| internal/gui/assistant + mcphost | 195 | UTILE | clé dans le trousseau, refus cross-origin et adresse distante sans consentement | 0 |
| internal/gui/petits (help, csv_export, legal_moves, plays, training_generate, sheet_pdf, open_local_page, viewer, main_test) | 377 | UTILE | gardes de chemin, forme pour le frontend | 0 |
| internal/applog/applog_test.go | 136 | UTILE | rotation du journal | 0 |
| config_test.go | 831 | FUSIONNABLE | 10 clamps/sanitize → 1 table ; 5 getters/littéraux futiles ; rechargements à replier | 175 |
| cmd/help-gen/*_test.go (help_gen, doc_versions, keynames) | 466 | UTILE | bundles d'aide à jour, traductions complètes, pas de version future | 0 |
| cmd/serve/main_test.go | 70 | UTILE | dispatch du démon autonome | 0 |
| cmd/blunderdb-loadtest/scenario_test.go | 164 | UTILE | retry sur 503, attentes par tenant | 0 |
| cmd/blunderdb-synthdb/synth_test.go | 64 | UTILE | variantes non dédupliquées | 0 |

## 2. Totaux par classe (lignes du tableau ; plusieurs lignes regroupent de petits fichiers homogènes)

| classe | lignes du tableau | lignes de test | lignes supprimables |
|---|---|---|---|
| CRITIQUE | 13 | 3 659 | 0 |
| UTILE | 36 | 10 027 | 42 |
| FUSIONNABLE | 8 | 3 147 | 1 055 |
| REDONDANT | 5 | 384 | 260 |
| FUTILE | 2 | 145 | 68 |
| **Total** | 64 (103 fichiers) | **17 362** | **≈ 1 425 (≈ 8 %)** |

## 3. Suppressions sûres (test → ce qui le couvre)

internal/cli/cli_test.go :
- `TestCLI_Export` → `cli_test.go:TestCLI_ExportRoundTrip` (même export, avec réimport) et `export_parity_test.go:TestExportParity_GUICLIAndDaemon`.
- `TestCLI_Verify` → `cli_verify_test.go:TestCLI_Verify_ReportsOrphans` (lance verify sur une base saine et attend « Verification complete! »).
- `TestCLI_Info` (littéral d'en-tête) → `TestCLI_InfoJSON` + `TestCLI_InfoCountsAreExactUnlessEstimated`.
- `TestCLI_ShowStats` → `cli_stats_test.go:TestCLIStats_TextFormat` (même appel showStats, assertions plus fortes).
- `TestCLI_Search`, `TestCLI_SearchJSON` → `cli_search_parity_test.go:TestSearchOutputParity` (cas checker-page-json, all-json, all-table figés) + `cli_format_json_test.go:TestSearch_MachineFormatsOwnStdout`.
- `TestCLI_MatchJSON` (assertion « contient "match" ou "player1_name" ») → `cli_match_win_trace_test.go:TestMatchOutputsCarryWinTrace` et `cli_duel_test.go:TestCLI_MatchShowsItsOrigin` (match --format json décodé).
- `TestCLI_ImportBatch` (≥ 1 match) → `cli_import_test.go:TestCLI_ImportBatch_PartialFailureDefaultsToSuccess` / `_DuplicatesOnlyIsASuccess`.
- `TestCLI_ExportNoData` : FUTILE, n'asserte rien (l'erreur est « acceptable »).
- `TestCLI_Version`, `TestCLI_Help` : FUTILE ; l'aide est gardée par `cli_dispatch_test.go:TestUsageListsEveryCommand`.
- `TestCLI_ListStats_TournamentIDsErrorUnwraps` : FUTILE, fige un `%w` interne.
- helper `min()` : intégré au langage depuis Go 1.21.

internal/cli, autres fichiers :
- `cli_format_json_test.go:TestRenderResults_Formats` → `TestSearchOutputParity` (formats table/json/xgid figés octet par octet).
- `cli_stats_test.go:TestCLIStats_BackwardCompat` → `TestCLIStats_TextFormat` ; `TestCLIStats_FormatJSONViaCLIRun` → `TestCLIStats_JSONFormat` (+ le contrat « stdout = JSON » de cli_format_json) ; `TestCLIStats_MWCMetric` = littéral « MWC ».
- `cli_vacuum_test.go` (fichier entier) → `pkg/blunderdb/database/db_vacuum_test.go:TestVacuum_ReclaimsSpaceAfterDeletes` ; le --db manquant relève de la validation partagée déjà testée par `cli_test.go:TestCLI_MissingRequiredFlags`.
- `cli_arkid_test.go:TestArkIDCommand` → `pkg/blunderdb/domain/arkid_test.go:TestArkIDExamples` (mêmes chaînes `[34]65:x2(ySQmLhfA)…`) ; l'existence de la commande est tenue par `parity_test.go`.
- `cli_reencode_test.go:TestCLI_Reencode_RewritesLegacyAnalyses` → `pkg/blunderdb/database/db_reencode_test.go:TestReencodeAnalyses_RewritesLegacyRows`.
- `cli_interrupt_test.go:TestWithInterruptibleContextNilOnInterrupt` : FUTILE (vérifie qu'un nil ne panique pas).

internal/gui :
- `gammonnet_race_test.go:TestEvaluateGammonNetRaceEvaluatedRegimeNoDice`, `…EvaluatedAtMatchScore`, `…ExactDomainStaysExact` → cas « estimated, money », « estimated, at a score », « exact, money » de `gammonnet_eval_test.go:TestEvaluateGammonNetRaceRegimes`. Garder `TestEvaluateGammonNetRacePopulatedAlongsideMoves` (dés posés), ou en faire un 5e cas de la table.
- `versioncheck_test.go:TestGithubRelease_TagNameVPrefixStripped` (teste strings.TrimPrefix), `TestIsPackageManaged_NoEnvVarFallsBackToPathHeuristic` (aucune assertion), `TestCheckForUpdate_ParsesGitHubResponse` (décode via http.Get du test, pas via CheckForUpdate) : FUTILE.
- `pure_helpers_test.go:TestIsDirectory`, `TestPathExists` : enveloppes de os.Stat, FUTILE.
- `tournamentdisplay_test.go:TestQRDataURI_IsAPNG` : préfixe de chaîne, FUTILE.

config_test.go :
- `TestDefaultBoardColors` (littéral), `TestNewConfigHasBoardColors`, `TestGetBoardColorsDefaultsEmpty`, `TestNewConfigHasDefaultUIScale`, `TestGetUIScaleDefaultsEmpty` → `TestConfigRoundTripEmptyFieldsKeepDefaults` (vérifie GetBoardColors et GetUIScale par défaut après rechargement).

## 4. Condensations proposées

| tests | en quoi | gain |
|---|---|---|
| cli_test.go : `TestCLI_ImportXG/SGF/MAT/BGF`, `_ImportDuplicate`, `_ImportNonexistentFile`, `_ImportCorruptFile` | une table {fichier, erreur attendue} | ~60 |
| cli_test.go : `TestCLI_Create`, `_CreateExistingNoForce`, `_CreateForce` | une table {fichier préexistant, --force, erreur} | ~30 |
| cli_test.go : `TestCLI_SearchDice`, `_SearchNoResults` + cli_format_json `TestParseSearchFlags_*` (4) | une table sur parseSearchFlags (dés valides/invalides, commentaires exclusifs, --db manquant) | ~30 |
| cli_format_json_test.go : `TestCLI_VacuumJSON/VerifyJSON/CreateJSON/EditJSON/DeleteJSON/ExportPositionsJSON/AnalyzeJSON_NothingToDo` + cli_test `TestCLI_InfoJSON` | une table {args, champ attendu} sur le contrat « stdout = un seul document JSON » | ~110 |
| cli_import_test.go : 4 `TestCLI_ImportPosition_*` (codes de retour) et 5 `TestCLI_ImportBatch_*` | deux tables {contenu du dossier, --fail-on-error, erreur attendue} | ~90 |
| cli_completion_test.go : Bash/Zsh/Fish/UnknownShell/RequiresOneArg | une table {args, marqueur attendu ou erreur} | ~35 |
| cli_verify_test.go : 3 tests (orphelins, dérive de schéma, compteurs) dont la logique est dans `db_verify_test.go:TestCountOrphans/TestCheckSchema_…/TestCheckCounters_…` | un seul test de rendu : plante les trois défauts, un verify, trois lignes attendues | ~80 |
| config_test.go : `TestClampUIScale`, `TestSanitizePanelPosition`, `TestSanitizePageStep`, `TestClampPanelHeight`, `TestClampPanelWidth`, `TestSanitizeDuelAnimation`, `TestClampGammonNetPly`, `TestClampGammonNetPruneK`, `TestClampMapMatchLength`, `TestClampGammonNetCandidates` | une table {fonction, entrée, attendu} | ~100 |
| config_test.go : `TestDuelFormSurvivesReload`, `TestTableSortsSurviveReload`, `TestSyncSettingsSurviveARestartAndHoldNoToken` | champs ajoutés à `TestConfigRoundTripLoadSave` | ~40 |
| gui/identity_test.go : 9 tests | 3 tests : cycle (absent → nommé → renommé garde l'empreinte → régénéré change l'empreinte, nom vide refusé/défaut) ; import avec et sans phrase de passe (table) ; remplacement | ~80 |
| gui/pure_helpers_test.go : `TestDeleteFile*` (4), `TestCollectImportableFiles*` (3), `TestReadFileContent*` (2) | trois tables | ~60 |
| gui/clipboard_test.go : `TestChooseClipboardRungExhaustive` | boucle intégrée à `TestChooseClipboardRung` | ~15 |
| gui/jobs_test.go `TestVisibleComputation_HoldsTheBackgroundBatch` / gammonnet_batch_test.go `TestInteractiveSearch_HoldsTheBackgroundBatchUntilItEnds` | ajouter beginVisibleComputation comme 4e propriétaire de la boucle | ~20 |
| gui/versioncheck_test.go : `TestIsPackageManaged_FlatpakEnvVar`, `_ChannelEnvVar` | une table | ~8 |

## 5. Verdict

La zone est saine sur l'essentiel : `parity_test.go`, `export_parity_test.go`, `cli_search_parity_test.go`, `cli_dispatch_test.go`, les tests de transfert, de provenance et d'« Elsewhere » (lu, jamais écrit) et ceux des groupes de bibliothèques de la GUI tiennent directement des invariants de CLAUDE.md et sont à garder tels quels. Les tests de commandes CLI récents (document, duel, tournament, anki, collection) testent des politiques propres au CLI ou des contrats CSV/JSON pour scripts, et non une méthode de Database déjà couverte : ils sont utiles. Le gras est concentré dans les premiers fichiers, écrits avant les tests de parité et de golden (`cli_test.go`, `cli_format_json_test.go`, `cli_stats_test.go`, `config_test.go`) et dans quelques fichiers GUI (race, versioncheck, pure_helpers, identity). Environ 1 400 lignes (8 %) peuvent partir sans perte de garde.


# Zone document / transcript / transcription / videomux / capture / pdfattach / mets — audit des tests Go

Périmètre : 109 fichiers `*_test.go`, 20 994 lignes. Lecture par plages ; un échantillon de chaque paquet a été lu en
entier (analyze_progress, review, workers, pdf/scan, pdf/golden, jpx/golden, jpx/jpx, j2k, raster, replay, gestures_fuzz,
post_crawford x2, gestures (swap), drafts, canonical_hash, videomux, capture/jpeg2000, jbig2/adversarial). Les autres fichiers
ont été classés d'après leurs noms de tests, leur taille, leurs commentaires d'en-tête et `git log` (motifs fix/correctif).

## 1. Tableau

| fichier | lignes | classe | raison (une ligne) | lignes supprimables |
|---|---:|---|---|---:|
| capture/capture_test.go | 229 | CRITIQUE | lecture de position par photo (format d'import), garde des images trop grandes / sans plateau | 0 |
| capture/jpeg2000_test.go | 18 | UTILE | le point d'entrée d'une requête ne décode jamais du JPEG 2000 (surface hostile) ; complète jpx:TestNotRegistered à un autre niveau | 0 |
| document/add_test.go | 115 | UTILE | ajout manuel d'un diagramme manqué, refus, zone illisible conservée | 0 |
| document/analyze_documents_test.go | 356 | CRITIQUE | import DOCX/ODT : images lues, Word ancien refusé, bombe zip refusée | 0 |
| document/analyze_images_test.go | 648 | CRITIQUE | bout en bout images → relevé (5 commits de correctif) ; JPEG 2000 refusé/annulé/budget par page | 0 |
| document/analyze_progress_test.go | 170 | UTILE / FUSIONNABLE | progression et annulation ; TestAnalyzeProgressCancel et ...PDFStartsOnOpening se replient dans les deux autres | 25 |
| document/analyze_scans_test.go | 46 | UTILE | PDF scanné, couche texte invisible non prise pour une police de plateau | 0 |
| document/calibration_test.go | 151 | UTILE | analyse calibrée et son refus | 0 |
| document/internal/parallel/parallel_test.go | 36 | UTILE | chaque indice une fois, panique remontée à l'appelant | 0 |
| document/jbig2/adversarial_test.go | 390 | CRITIQUE | entrées hostiles JBIG2 (ré-exports, auto-référence, budget, arrêt borné via slack()) | 0 |
| document/jbig2/jbig2_test.go | 277 | CRITIQUE | oracle de décodage, refus, budget, malformés | 0 |
| document/jbig2/{bench,race_on,slack}_test.go | 55 | — | Benchmark seul / aides de latence (hors classement) | 0 |
| document/jpx/bypass_test.go | 326 | CRITIQUE | contournements d'en-tête, pire cas arrêté, aucun décodeur enregistré dans `image` (le gros du fichier = générateur de flux hostile) | 0 |
| document/jpx/golden_test.go | 93 | CRITIQUE | empreintes de décodage JPEG 2000 | 0 |
| document/jpx/jpx_test.go | 204 | CRITIQUE | Inspect refuse / accepte, budget du conteneur, boîtes JP2 ; **latence fragile** (voir §4) | 0 |
| document/jpx/internal/j2k/jpeg2000_test.go | 176 | CRITIQUE | sans perte bit-exact contre la référence, avec perte à tolérance | 0 |
| document/jpx/{race_on,slack}_test.go | 23 | — | aides | 0 |
| document/pdf/golden_test.go | 167 | CRITIQUE | empreintes de rendu de page (fax, JPX, JBIG2, flate, masques, rotation) | 0 |
| document/pdf/scan_test.go | 417 | CRITIQUE / partiellement REDONDANT | oracles pixel par pixel ; partie positive de TestScanJPX couverte par TestScanJPXOracle | 15 |
| document/pdf/reader_test.go | 222 | CRITIQUE | réparation des offsets, xref en flux, structures hostiles, rotation | 0 |
| document/pdf/jbig2_test.go | 109 | CRITIQUE | JBIG2 comme image, masque, masque doux contre bitmap de référence | 0 |
| document/pdf/jpx_zbp_test.go | 82 | CRITIQUE | correctif : bit-planes nuls bornés (arrêt borné, slack) | 0 |
| document/pdf/fork_test.go | 88 | UTILE | correctif : lecteurs forkés lisent pareil | 0 |
| document/pdf/{fuzz,race_on,slack}_test.go | 72 | — | Fuzz seul / aides | 0 |
| document/releve_test.go | 279 | CRITIQUE | format du relevé (JSON) : exemple, aller-retour, refus, version 1, montée de structure | 0 |
| document/replay_test.go | 273 | UTILE | proposition de rejeu (figure, cube, entrées non lues) | 0 |
| document/review_test.go | 123 | UTILE | revue/repli ; TestDoubtFieldsAreClosed garde la traduction des catégories de doute | 0 |
| document/snowieboard_test.go | 597 | CRITIQUE | police TrueType de Snowie, bombe composite bornée, budget, annulation ; **latence fragile** (§4) | 0 |
| document/verify_test.go | 233 | CRITIQUE | vérification, sidecar et verdicts encodés/décodés (perte de données) | 0 |
| document/workers_test.go | 41 | UTILE | correctif : mémoire cgroup v2 / v1 / sans limite | 0 |
| document/xgboard_test.go | 389 | CRITIQUE | fixture PDF XG régénérée (TestFixtureIsCurrent), analyse, table | 0 |
| document/measure_test.go | 87 | INSTRUMENT | TestMeasureDeepCube, sauté sans BLUNDERDB_DOCUMENT_BOOKS — mesure, pas test | 0 (à sortir) |
| document/measure_reglage_test.go | 225 | INSTRUMENT | TestMeasureContextOnPages, sauté sans BLUNDERDB_MEASURE_* | 0 (à sortir) |
| document/structure/measure_test.go | 406 | INSTRUMENT | TestMeasureStructure, sauté sans BANC/PARITY (newPDFPages sert à measure_context) | 0 (à sortir) |
| document/structure/measure_reglage_test.go | 206 | INSTRUMENT | TestMeasureReglage, sauté sans TIRAGE/LIVRES | 0 (à sortir) |
| document/structure/measure_scans_test.go | 251 | INSTRUMENT | TestMeasureScans, sauté sans BANC | 0 (à sortir) |
| document/structure/measure_context_test.go | 50 | INSTRUMENT | sauté sans BLUNDERDB_CONTEXT_* | 0 (à sortir) |
| document/structure/diagnose_locate_test.go | 141 | INSTRUMENT | diagnostic, sauté sans BLUNDERDB_DIAG_* | 0 (à sortir) |
| document/structure/words_gen_test.go | 132 | INSTRUMENT | générateur de words, sauté sans BLUNDERDB_GEN_WORDS ; `inkBox` sert à context_cited_test | 0 (à sortir) |
| document/structure/synth_test.go | 914 | CRITIQUE | bout en bout sur livre synthétique (8 commits de correctif) ; TestWriteSyntheticNoPips (19 l.) est un écrivain sauté | 0 |
| document/structure/trays_test.go | 416 | CRITIQUE | plateaux/15 pions (5 correctifs sur 6 commits) | 0 |
| document/structure/context_test.go, context_cited_test.go, context_squares_test.go | 898 | CRITIQUE | lecture du contexte (cube, dés, score, signe money) — détermine la position importée | 0 |
| document/structure/numbers_test.go, numbers_heavy_test.go | 519 | CRITIQUE | lecture des pips / numéros ; abstention plutôt qu'erreur (correctifs) | 0 |
| document/structure/caption_test.go, hints_test.go, letters_test.go, lines_test.go, pale_test.go, locate_bar_test.go | 1 044 | UTILE | cas de lecture nés de pages réelles (flèches, hachures, diagrammes pâles, barre) ; plusieurs nés de correctifs | 0 |
| document/structure/raster_test.go | 268 | UTILE | primitives d'image contre oracle brut (filtres, étiquetage, rééchantillonnage) — couvertes indirectement par TestSyntheticBook mais localisent la panne | 0 |
| document/structure/ahead_test.go, once_test.go | 204 | UTILE | lecture parallèle identique, annulation, pas d'attente sur contexte annulé (garde d'interblocage 10 s, pas une latence) | 0 |
| document/structure/scanned_test.go, shape_test.go, normalize_test.go | 201 | UTILE | PDF scanné bout en bout, forme de glyphe, normalisation ligne à ligne | 0 |
| document/structure/race_{on,off}_test.go | 12 | — | aides | 0 |
| mets/mets_test.go | 203 | CRITIQUE | tables d'équité de match : stockage unique, fusion par empreinte, table intégrée ↔ 0 (correctifs) | 0 |
| pdfattach/pdfattach_test.go | 96 | CRITIQUE | format : pièce jointe PDF aller-retour, après xref en flux | 0 |
| videomux/videomux_test.go | 111 | UTILE | détection de clusters WebM, fichier tronqué/étranger, commande de remux citée par OS ; TestCheckFile_RealRecording (15 l.) sauté sans échantillon local | 0 |
| videomux/repair_test.go | 195 | UTILE | réparation par ffmpeg, repli cache, annulation sans résidu, erreur explicite | 0 |
| videomux/synthetic_test.go | 126 | UTILE | BlockGroups, tailles inconnues | 0 |
| transcript/gestures_fuzz_test.go | 695 | CRITIQUE | modèle de gestes avec aller-retour .mat et durable sur graines fixes (4 correctifs) | 0 |
| transcript/mat_test.go, frommat_lastgame_test.go | 475 | CRITIQUE | format .mat : rejeu, aller-retour de rendu, « ? », dernière partie inachevée (correctifs) | 0 |
| transcript/replay_test.go | 546 | CRITIQUE | rejeu, cube à travers un match, rejeu incrémental = complet ; TestPackageIsPure garde la couche ; **TestReplayLatency fragile** (§4) | 0 |
| transcript/machine_test.go | 438 | CRITIQUE | règles de match (Crawford, Jacoby, plafond, beaver, forfait) — arithmétique du score | ~25 (fusion) |
| transcript/declared_score_test.go, post_crawford_test.go, upgrade_test.go | 664 | CRITIQUE | score déclaré et post-Crawford survivent au .mat ; montée de version des documents (perte de données) | 0 |
| transcript/gestures_test.go | 732 | UTILE / FUSIONNABLE | gestes sur le document ; TestSwapPlayersKeepsAnOrdinaryRoll se fond dans ...IsTheSameMatchFromTheOtherSide | 12 |
| transcript/correction_test.go, continuation_test.go, rejeu_test.go, inplace_test.go, cursor_to_test.go, hole_test.go, chaine_test.go | 1 623 | UTILE | édition en place, correction en amont, curseur, pile d'annulation (plusieurs nés de correctifs) | 0 |
| transcript/inconsistency_test.go, legal_match_test.go, dice_coherent_test.go | 384 | UTILE | incohérences détectées sans faux positif (legal_match sauté en -short ; complément déterministe du fuzz) | 0 |
| transcript/late_cube_test.go, match_end_test.go, forfeit_double_test.go, forfeit_gesture_test.go | 396 | UTILE / FUSIONNABLE | fin de partie/match, cube tardif, forfait face à un double | ~25 (fusion) |
| transcript/timecode_test.go | 445 | UTILE | repères vidéo et durées déduites, sans rien déplacer à l'édition | 0 |
| transcript/reselect_test.go | 75 | UTILE | liste de candidats indépendante de l'ordre des dés | 0 |
| transcript/race_{on,off}_test.go | 14 | — | aides | 0 |
| transcription/canonical_hash_test.go | 90 | CRITIQUE | hachage canonique : un match transcrit = le même fichier importé (pas de doublon) | 0 |
| transcription/service_test.go, review_test.go | 477 | CRITIQUE | sessions : conflits de révision, isolation par tenant, expiration sans perte | 0 |
| transcription/import_test.go, materialize_test.go, finish_tournament_test.go, post_crawford_test.go, timecode_test.go | 819 | CRITIQUE | import .mat/BOM, Materialize = Create+Apply+Finish, refus sans écriture, aller-retour en base | 0 |
| transcription/candidates_test.go, drafts_test.go | 109 | UTILE | classement par notation, échec du moteur ; classification refus → ErrInvalid (correctifs) | 0 |
| transcription/cursor_to_bench_test.go | 61 | — | Benchmarks seuls | 0 |

## 2. Totaux par classe

| classe | fichiers | lignes | lignes supprimables |
|---|---:|---:|---:|
| CRITIQUE | 49 | ~12 150 | ~40 (fusions machine_test, TestScanJPX) |
| UTILE (dont FUSIONNABLE partiel) | 41 | ~6 900 | ~60 |
| REDONDANT (tests isolés, comptés dans leur fichier) | 3 tests | ~40 | ~40 (inclus ci-dessus) |
| FUTILE | 0 | 0 | 0 |
| INSTRUMENT (mesures sautées sans variables d'env.) | 8 | 1 498 | 0 à supprimer ; 1 498 à sortir du `go test` |
| aides / Benchmark / Fuzz seuls | 13 | ~240 | 0 |
| **total** | **109** | **20 994** | **~100 réellement supprimables** |

## 3. Suppressions sûres

- `pdf/scan_test.go:TestScanJPX` — moitié positive (trois sondes de pixels sur fixture.jp2) couverte exactement par
  `pdf/scan_test.go:TestScanJPXOracle` (fixture.jp2, tolérance 0, chaque pixel contre `jpxWant`). Garder seulement le cas
  « flux JPEG 2000 cassé → page ignorée et nommée » (le déplacer dans TestScanJPXRefusals). Gain ~15 l.
- `analyze_progress_test.go:TestAnalyzeProgressCancel` — le premier-page-lu-puis-annulé est couvert par
  `analyze_progress_test.go:TestAnalyzeCancelKeepsPagesRead` (sous-cas testdata/sans-pips, vérifie `Partial`). Seule
  assertion propre : aucun rapport après l'annulation → l'ajouter (2 l.) à KeepsPagesRead. Gain ~14 l.
- `analyze_progress_test.go:TestAnalyzeProgressPDFStartsOnOpening` — à replier dans `checkProgress` (assertion sur le
  premier rapport : étape Examine, page 0, total connu) appelé par TestAnalyzeProgressPDF. Gain ~12 l.
- `gestures_test.go:TestSwapPlayersKeepsAnOrdinaryRoll` — **pas** redondant tel quel (la fixture de
  `TestSwapPlayersIsTheSameMatchFromTheOtherSide` n'a aucun lancer ordinaire, seulement premiers coups et cube) ; ajouter un
  coup ordinaire à cette fixture rend la boucle « dés inchangés hors premier coup » couvrante, puis supprimer. Gain ~12 l.

Aucun test FUTILE trouvé : pas de test de littéral, de getter ou de texte d'aide dans la zone. `TestRemuxCommand` teste
une chaîne mais c'est la citation shell par OS (apostrophes, `$`, Windows) — un vrai comportement.

## 4. Condensations proposées et fragilités

Condensations :
- `transcript/machine_test.go` : TestMachineJacoby, TestMachineMoneyCeiling, TestMachineNoBeaver, TestMachineForfeitMoney
  (règles money, 85 l.) → une table `{règle, départ, gestes, attendu}`. Gain ~25 l.
- `transcript/late_cube_test.go` : TestCubeActionAfterTheEndOfAGameStaysInIt + TestDoubleTypedAfterTheEndOfAGameStaysInIt
  → une table sur le geste tapé ; et `forfeit_gesture_test.go` (59 l.) fondu dans `forfeit_double_test.go`. Gain ~25 l.
- Prolifération de petits fichiers d'un test dans `transcript/` (legal_match, reselect, hole, cursor_to, chaine,
  forfeit_*, late_cube, match_end) : les regrouper par thème n'économise que les en-têtes (~8 l. chacun) — optionnel.

Instruments (1 498 l.) : `TestMeasure*`, `TestDiagnoseLocate`, `TestGenerateWords`, `TestMeasureDeepCube`,
`TestMeasureContextOnPages` sont des bancs de mesure cités par `tasks/mesure-import-document-2026-11.md`, toujours
sautés en CI. Ne pas les supprimer ; les mettre sous `//go:build measure` (déplacer `inkBox` de words_gen_test.go vers un
fichier d'aide, il sert à context_cited_test.go) : le binaire de test normal ne les compile plus.

Latences fragiles (bornes d'horloge murale sans `slack()`, alors que jbig2/jpx/pdf ont `slack()` pour -race et -cover) :
- `document/jpx/jpx_test.go:TestInspectRefuses` — `time.Since(start) > time.Second` par refus, non mis à l'échelle.
- `document/snowieboard_test.go:TestCompositeBombIsBounded` — `d > time.Second`, non mis à l'échelle (le paquet
  `document` n'a pas de slack()).
- `transcript/replay_test.go:TestReplayLatency` — plafond 500 ms en temps CPU, désactivé sous -race mais pas sous -cover ;
  le test voisin `TestReplayIncrementalCostsOneAction` montre la bonne méthode (compter les actions rejouées, pas mesurer).
  Proposer d'appliquer `slack()` aux deux premiers et la même dispense de couverture au troisième.
Les autres bornes (jbig2 adversarial, jpx bypass, pdf jpx_zbp avec slack ; ahead_test 10 s ; repair_test 10 s) sont saines.

## 5. Verdict

Zone dense et utile : ce sont des décodeurs de formats hostiles (PDF, JBIG2, JPEG 2000, TrueType) et le moteur de
transcription .mat, gardés par des oracles pixel par pixel, des empreintes, un modèle de gestes à graines fixes et des
tests nés de correctifs ; il n'y a presque rien à supprimer (~100 lignes, < 0,5 %). Le seul gain notable est
structurel : 1 498 lignes d'instruments de mesure à sortir du `go test` par une étiquette de build, et trois bornes de
latence à rendre robustes.


# Audit des tests Go — zone pkg/blunderdb (hors database, storage, ingest, engine, document, transcript*, videomux, capture, pdfattach, mets)

152 fichiers, 24 812 lignes. Lecture seule, aucune suite lancée. « HORS » = fichiers sans test (Benchmark/Fuzz seuls, helpers, constantes de build, outil sous tag), hors périmètre.

## 1. Tableau

| fichier (pkg/blunderdb/…) | lignes | classe | raison | lignes supprimables |
|---|---:|---|---|---:|
| anki/schedule_test.go | 228 | UTILE | ordonnancement des cartes (intervalles, rechute, horodatages illisibles refusés) | 0 |
| apkg/apkg_test.go | 489 | CRITIQUE | format d'export .apkg (schéma Anki 11, identité de note stable, octets stables, export n'écrit rien) | 0 |
| apkg/cards_internal_test.go | 53 | UTILE | verso des cartes : coup joué et pas d'un coup | 0 |
| arkqr/codec_test.go + golden_test.go + positions_test.go + frame_test.go + plays_ref_test.go + corpus_ext_test.go + scan_formats_test.go | 1159 | CRITIQUE | format d'archive papier QR : aller-retour, golden, taille figée par version, générateur figé vs domaine, refus JP2 (sécurité) | 0 |
| arkqr/essai_test.go | 520 | UTILE | essai impression-pliage-scan nocturne, fixe les seuils du correctif 807a30e5a ; TestEssaiArchiveGrille (48 l.) n'est qu'un balayage sous variable d'env. | 48 |
| arkqr/external_test.go + dump_ext_test.go | 193 | FUTILE | outils de mesure sous variables d'env. (corpus externe absent du dépôt), jamais exécutés en CI : à déplacer en cmd/ ou supprimer | 193 |
| arkqr/bench_test.go + race_on_test.go | 47 | HORS | Benchmarks seuls / constante de build | 0 |
| assistant/bench_test.go + demo_test.go | 167 | HORS | mesure d'un modèle réel sous tag assistantbench (outil, pas un test) + son assistant de fixture | 0 |
| assistant/corpus_test.go | 76 | UTILE | le corpus de phrases couvre chaque langue et chaque requête attendue se parse | 0 |
| assistant/session_test.go | 205 | UTILE | écriture soumise à confirmation, clé API jamais répétée, avertissement de confidentialité des presets distants | 0 |
| bulkload/bulkload_postgres_test.go | 554 | CRITIQUE | chargement massif = import ordinaire, reprise sans doublon, rôle loader confiné au bon tenant | 0 |
| bulkload/cli_test.go | 18 | UTILE | refus d'une limite mémoire inutilisable | 0 |
| changeset/families_more_test.go | 12 | UTILE | ordre des révisions de carte entre les deux formats de date (bug réel de 0.49) | 0 |
| direction/direction_test.go + journal_compat_test.go | 688 | CRITIQUE | journal append-only rejoué, état jamais stocké, ancien journal toujours lisible (perte de données) | 0 |
| direction/clock_test.go + bracketwall_test.go + room_test.go + tables_test.go + upcoming_test.go + engineversion_test.go | 556 | UTILE | horloge de jeu, tables/salles, annonce ; version du moteur = go.mod (enregistrée avec chaque direction) | 0 |
| direction/labeler_test.go | 214 | FUSIONNABLE | rendu des codes moteur ; assertions sur des chaînes FR traduites (fragile) ; 4 petits tests à mettre en table | 25 |
| direction/memstore_test.go + replay_bench_test.go | 164 | HORS | magasin mémoire de test / Benchmark seul | 0 |
| direction/service/ (confirm_list, atomic_internal, finish, gesture, hall, notify, notify_internal, pages_internal, rencontre_page, repechage, rounds, season_rank, service, status, tables, tables_review) | 2980 | UTILE | gestes de direction de tournoi : tout-ou-rien, publication après commit, salles et tables, repêchage ; nombreux correctifs | 0 |
| direction/service/simulate_test.go + simulate_cost_test.go | 611 | UTILE | bornes de la simulation au travail compté (série de correctifs) ; TestSimulate_BudgetIsTwoSeconds teste une constante | 6 |
| direction/service/export_test.go + race_off_test.go + race_on_test.go | 21 | HORS | exports de test / constantes de build | 0 |
| domain/xgid_contract_test.go + ogid_contract_test.go + ogid_fuzz_test.go + arkid_test.go + gnubgid_test.go + gnubgid_decode_test.go | 1233 | CRITIQUE | identifiants de position XGID/OGID/ArkID/GNUbgID contre corpus de référence (AnkiGammon, gnubg), correctifs #360 #411 | 0 |
| domain/xgid_test.go | 145 | REDONDANT | TestDecodeXGIDFull, TestDecodeXGIDMoneyGame, TestDecodeXGIDJacobyBeaver = cas du corpus xgid_corpus.json ; garder RoundTripBoard et Errors | 78 |
| domain/moves_test.go | 428 | CRITIQUE | LegalMoves (règle du plus grand dé, notation relative, dédoublonnage : 5 correctifs) ; 6 petits cas à mettre en table | 40 |
| domain/position_match_test.go + playresolve_test.go + import_helpers_test.go + mwc7_test.go | 697 | CRITIQUE | Mirror/NormalizeForStorage (entrée du hachage), scores away/Crawford, arithmétique MWC/Elo | 0 |
| domain/position_match_pairs_test.go | 268 | FUSIONNABLE | 5 paires P1/P2 dont la table P2 recopie la P1 à la main : la dériver par Mirror() | 120 |
| domain/domain_test.go | 230 | FUSIONNABLE | TestSearchOrderByClause/TestMatchOrderByClause comparent des littéraux SQL (seuls le repli et le départage total comptent) ; IncludeFilter/ContainsAny utiles | 20 |
| domain/analysis_depth_test.go + anki_score_test.go + anki_source_test.go + away_filter_test.go + duplicate_pairings_test.go + except_dice_test.go + match_result_test.go + ratio_interval_test.go + rollout_test.go + source_metadata_test.go + tags_test.go | 494 | UTILE | prédicats et helpers purs ; analysis_depth : 3 tests d'une même fonction à fondre (≈15 l.) | 15 |
| domain/xgid_fuzz_test.go | 39 | HORS | Fuzz seul | 0 |
| duel/ (bot, cadence, clock_trace, combined, duel, memory, open, origin, outcome, start) | 2236 | UTILE | dés fonction de la graine (dérivation figée), horloge et temps perdu, abandon/forfait, duels concurrents | 0 |
| events/events_test.go + events/pgnotify/* | 367 | UTILE | bus par portée, abonné lent abandonné, resync, transport PG | 0 |
| issuance/issuance_test.go + container_test.go + comment_test.go | 998 | CRITIQUE | ADR-0007 : allow-list CarriedMetadataKeys, filigrane jamais copié, conteneur v1/v2, identité atomique ; deux mini-fusions possibles | 27 |
| issuance/issuancetest/issuancetest_test.go | 49 | UTILE | garde contre l'écriture dans le vrai dossier d'identité | 0 |
| jobs/jobs_test.go | 397 | UTILE | file de tâches par bibliothèque : priorité, préemption, pause, annulation | 0 |
| lessonmd/lessonmd_test.go | 109 | CRITIQUE | format Markdown de leçon : rendu puis lecture = identité, clôtures | 0 |
| maintenance/maintenance_test.go | 137 | UTILE | statut, refus, journalisation de l'opération | 0 |
| mcp/mcp_test.go | 669 | CRITIQUE | lecture seule par défaut, outils HTTP au tenant de la requête, porte X-Tenant-ID, garde anti-rebinding | 0 |
| mcp/display_test.go + lesson_test.go | 110 | UTILE | outils d'affichage refusent avant d'appeler l'écran ; leçons | 0 |
| migrate/ (batch, duel, lesson, main_player, main, match_chunk, met, migrate_postgres, pile, remap, stats_parity_postgres, tenant, unreadable) | 1635 | CRITIQUE | SQLite→PostgreSQL sans perte : lots/chunks, remap d'identifiants, MET, parité des stats ; ouverture PG dupliquée 4× | 25 |
| openingbook/book_test.go + exercise_test.go + generate_test.go | 575 | UTILE | livre d'ouvertures embarqué couvre la grille, tirage et notation, reprise de génération ; TestDefault_EmbeddedBookLoads redondant | 5 |
| parser/parse_contract_test.go + parser_crawford_test.go + parser_internal_checker_test.go + parser_language_test.go + parser_nfd_test.go | 550 | CRITIQUE | parseur de presse-papiers = contrat partagé avec le GUI, sentinelle Crawford, NFD, langue XG | 0 |
| parser/arkid_test.go + gnubgid_test.go + ogid_test.go | 196 | FUSIONNABLE | « lit le format X / refuse un X mal formé » répété par format : une table (texte, format, refus) | 60 |
| parser/parser_fuzz_test.go + searchquery/searchquery_fuzz_test.go | 116 | HORS | Fuzz seuls | 0 |
| printsheet/pdfgo_test.go + pdfgo_defects_test.go + fixtures_test.go + match_render_test.go + pdfgo/fallback_test.go | 776 | UTILE | PDF : aller-retour de l'archive, pas de page blanche, rien hors page ; TestMatchOptionsJSON teste le décodage JSON standard | 11 |
| printsheet/export_test.go | 14 | HORS | exports de fixtures | 0 |
| progress/progress_test.go | 38 | UTILE | Throttle garde premier/dernier/changement de total ; ReportWithoutReporterIsANoop et ReachesTheReporter = câblage trivial | 13 |
| report/lesson_test.go + report_test.go | 186 | UTILE | labels Go = catalogues du frontend, échappement du texte importé, diagramme | 0 |
| rollouts/rollouts_test.go | 58 | UTILE | une analyse valorisée remplace une profondeur antérieure (correctif) | 0 |
| searchquery/corpus_test.go + parity_test.go + living_test.go + refusal_code_test.go | 723 | CRITIQUE | langage de recherche partagé GUI/CLI : corpus commun avec le JS, aller-retour généré, codes de refus contractuels | 0 |
| server/embed_test.go | 205 | FUSIONNABLE | chaque champ de Config atteint internal/server.Options (API de gammonGo) : 6 tests au même squelette → une table | 70 |
| server/embed_backfill_postgres_test.go + embed_events_postgres_test.go | 376 | UTILE | remplissages différés arrêtés au Close, relais des gestes | 0 |
| syncremote/contract_test.go + server_contract_test.go + skipped_test.go + sync_test.go + helpers_test.go | 1556 | CRITIQUE | synchronisation sans perte : 413 divisé, enregistrements mis de côté puis relâchés, curseurs, jeton jamais redirigé ; un doublon | 23 |
| watch/watch_test.go | 247 | UTILE | dossier surveillé : stabilisation, fichier réécrit, dossier illisible | 0 |

## 2. Totaux par classe

| classe | fichiers | lignes | lignes supprimables |
|---|---:|---:|---:|
| CRITIQUE | 54 | 11488 | 115 |
| UTILE | 75 | 11305 | 98 |
| FUSIONNABLE | 7 | 1113 | 295 |
| REDONDANT | 1 | 145 | 78 |
| FUTILE | 2 | 193 | 193 |
| HORS | 13 | 568 | 0 |
| **total** | 152 | 24812 | 779 |

Classement par fichier dominant : les lignes supprimables d'un groupe CRITIQUE/UTILE viennent de tests isolés listés ci-dessous.

## 3. Suppressions sûres

| test à supprimer | couvert par | lignes |
|---|---|---:|
| domain/xgid_test.go:TestDecodeXGIDFull | domain/xgid_contract_test.go:TestDecodeXGIDContract, cas « 13pt match, checker decision » (même XGID `a--aB-BBA--…:64:2:0:0:13:10`, DeepEqual de toute la Position + score) | 44 |
| domain/xgid_test.go:TestDecodeXGIDMoneyGame | TestDecodeXGIDContract, cas « money game, Jacoby only » (même XGID) | 15 |
| domain/xgid_test.go:TestDecodeXGIDJacobyBeaver | TestDecodeXGIDContract, cas « Jacoby + Beaver » (même XGID) et les cas de match à champ 7 = 1 (hasJacoby/hasBeaver = 0) | 19 |
| syncremote/contract_test.go:TestAStaleReceivedCursorRestartsFromAnEmptyOne | syncremote/sync_test.go:TestStaleRemoteCursorRestartsFromTheBeginning (même 410 sur un curseur reçu non vide, en HTTP réel, données vérifiées) | 23 |
| openingbook/book_test.go:TestDefault_EmbeddedBookLoads | openingbook/book_test.go:TestDefault_EmbeddedBookCoversTheGrid (s'arrête sur l'erreur de Default()) | 5 |
| direction/service/simulate_test.go:TestSimulate_BudgetIsTwoSeconds | rien : teste une constante (`SimulateBudget == 2s`) | 6 |
| printsheet/match_render_test.go:TestMatchOptionsJSON | rien : teste le décodage JSON standard d'une struct | 11 |
| progress/progress_test.go:TestReportWithoutReporterIsANoop, TestReportReachesTheReporter | rien : câblage trivial ; TestThrottle… reste | 13 |
| arkqr/external_test.go (TestExternalSizes, TestExternalCosts), arkqr/dump_ext_test.go:TestDumpArchiveCorpus | aucun test : outils de mesure sous BLUNDERDB_ARKQR_*, sans corpus dans le dépôt, sautés partout. À déplacer en `cmd/` si les mesures doivent rester reproductibles | 193 |
| arkqr/essai_test.go:TestEssaiArchiveGrille | balayage sous BLUNDERDB_ESSAI_GRILLE, sauté partout ; TestEssaiArchiveSansDefaut et TestEssaiArchiveSeuilsDeReference gardent les seuils | 48 |

Même nature que l'outil arkqr, mais classé HORS : assistant/bench_test.go (tag `assistantbench`, modèle réel) ne tourne jamais en CI. C'est un outil légitime dont dépend la recommandation du manuel : à garder ou à déplacer, pas à compter comme test.

## 4. Condensations proposées

| tests | en quoi | gain |
|---|---|---:|
| domain/position_match_pairs_test.go : les 5 paires TestMatchesPlayer1X / TestMatchesPlayer2X | une table par prédicat ; le cas P2 se dérive du cas P1 par `Mirror()` et la casse du filtre, au lieu d'une seconde table recopiée à la main (le commentaire de tête le dit déjà) | ≈120 |
| server/embed_test.go : TestBootstrapServesHealthz, AppliesCORSAllowOrigin, AppliesMaxBodyBytes, TrustReadTenants, TranscriptionGestures, DirectionGestures | une table `{Config, méthode, chemin, en-têtes, statut attendu}` sur un seul helper Bootstrap+ServeHTTP (garder la vérif des noms d'en-têtes exportés) | ≈70 |
| parser/arkid_test.go, gnubgid_test.go, ogid_test.go | une table `{texte, format attendu, position ou erreur}` : lecture, nom du format, refus | ≈60 |
| domain/moves_test.go : TestLegalMovesBearOffOverage, Dance, OneCheckerRace, LargerDie, LargerDieOverageBearOffStillLegal, SmallerDieExactBearOffIsNotTheLargerDie | table `{position, dés, nb de coups, coup attendu}` ; garder à part Invariants, DedupIgnoresEmptyPointColour, OutputIsStable, Notation* (nés de correctifs) | ≈40 |
| issuance : TestDefaultUnwrapPath + TestDefaultUnwrapPathNeverOverwritesTheContainer + TestProtectedPath ; TestCarriedTranscriptVideoSource dans la table de TestCarriedVideoSourceAndFileName (enveloppe de 4 lignes ; y porter les cas `C:\…` et ` http… ` absents de la table) | deux tables | ≈27 |
| direction/labeler_test.go : DirectorsPhaseNameWins, TermTakesItsCount, RepechageReadsAsTheEngine, UnknownCodeShowsItself | une table `{label/note, attendu}` | ≈25 |
| migrate/migrate_postgres_test.go : les 4 `postgres.Open + Migrate` recopiés | un helper `openPG(t)` | ≈25 |
| domain/domain_test.go : TestSearchOrderByClause + TestMatchOrderByClause | ne garder que le repli d'une clé inconnue (liste blanche anti-injection) et la présence du départage `id`, au lieu de comparer chaque littéral SQL | ≈20 |
| domain/analysis_depth_test.go : 3 tests de AnalysisDepthRank | une table | ≈15 |

## 5. Verdict

La zone est dense et utile : environ 93 % des lignes gardent un invariant (formats XGID/OGID/ArkID/GNUbgID contre des corpus de référence externes, allow-list et filigrane de l'ADR-0007, migration SQLite→PG sans perte, sync, porte tenant du MCP, rôle loader du bulkload) ou un comportement né d'une série de correctifs (direction, simulate, LegalMoves, duel). Le gain réaliste est d'environ 780 lignes (≈3 %). Un quart vient d'outils de mesure arkqr déguisés en tests, la moitié de condensations sans perte de couverture (paires miroir, embed, parseurs), et seuls 4 tests sont de vrais doublons (3 dans xgid_test, 1 dans syncremote). Les tests de direction/ et duel/ sont longs mais chacun porte un cas métier distinct : je n'y propose rien au-delà d'un test de constante.
