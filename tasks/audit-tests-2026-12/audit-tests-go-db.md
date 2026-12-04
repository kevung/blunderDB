# Audit des tests : database, storage/**, ingest

Lecture seule, rien n'a été modifié. Périmètre mesuré : 464 fichiers `_test.go` (81 864 lignes), dont database 46 685, storage 22 763 et ingest 12 416. À cela s'ajoutent 33 671 lignes de suite de contrat dans `storage/storagetest/*.go`, qui sont des fichiers non `_test.go`. Le total est donc d'environ 115 500 lignes de test.

## Méthode et signaux

- J'ai inventorié chaque fichier : nombre de lignes, de `Test`, de `Benchmark` et de `Fuzz`, nombre de commits, et le sujet du commit de naissance. Parmi les fichiers nés d'un commit identifiable, 139 viennent d'un `fix`, 184 d'un `feat` et 43 d'un `perf` ; 45 sont nés d'un déplacement de paquet.
- Temps mesurés avec `go test -json -short -count=1 -parallel 4` hors PostgreSQL et sans `-race`. Résultats : database 256 s, storage/sqlite 174 s (ChangeSet 73 s et contrat 61 s), ingest 104 s, storage/remote 27 s, le reste moins de 1 s. Aucun test futile ne pèse dans le temps : les migrations prennent 103 s en tout, chacune 4 s au plus. Une suppression fera gagner de la lecture et de la maintenance, pas du temps de CI.
- J'ai cherché les tests sans assertion, ceux dont le corps est surtout fait de `t.Log` ou de `fmt.Print`, les tests conditionnés par une variable d'environnement, et les benchmarks absents de toute porte de CI. La porte benchstat nocturne ne couvre que `storage/sqlite`, `storage/sqlshared` et `engine/gammonnet`, plus `BenchmarkScale_`.
- Vérifié dans le code : `Database` délègue presque partout en une ligne à `d.store.X()` (`db_anki.go`, `db_collection.go`, `db_tournament.go`, `db_match.go:181` pour DeleteMatch). Un test CRUD sur `Database` reteste donc le contrat, sur un seul backend.

## Tableau

Les lignes « supprimables » donnent l'estimation des lignes retirées ou économisées par condensation. Un tiret signifie : rien à retirer.

### database

| Fichier / groupe | Classe | Raison | Suppr. |
|---|---|---|---|
| `debug_cube_test.go` | FUTILE | `fmt.Println` d'un parse XG, aucune assertion | 41 |
| `check_import_debug_test.go` | FUTILE | `fmt.Printf` par ligne et un `t.Logf` de comptes ; l'import seul est vérifié | 56 |
| `score_check_test.go` | FUTILE | Tableau imprimé en `t.Logf`, aucune vérification de valeur | 61 |
| `count_positions_test.go` · `TestDiagnosePositionDifferences` | FUTILE | Diagnostic : 12 `t.Logf`, les seuls `Fatal` portent sur les erreurs d'import | 164 |
| `count_positions_test.go` · `TestCountPositionsAfterImports` | FUSIONNABLE | Parité entre formats, à joindre à la table entre formats proposée plus bas | (voir gnubg) |
| `xg_stats_reference_test.go` | FUTILE | 10 `t.Logf` de PR et de MWC, aucune comparaison ; la référence XG est tenue par `stats_parity_test.go` et `mwc7_reference_test.go` | 84 |
| `stats_reference_test.go` | FUTILE | Vérifie la cohérence interne des JSON de `testdata`, pas le code | 66 |
| `db_stats_test.go` · `TestBuildStatsWhereClause_*` (6 tests) | FUTILE | `buildStatsWhereClause` n'existe que dans l'oracle `stats_legacy_oracle_test.go:145` : ces tests testent du code de test | 150 |
| `db_stats_test.go` · `TestComputeStats_*` et `GetAllPlayerNames` | UTILE | Biais d'agrégation, MWC entre match et money, ordre | – |
| `schema_test.go` · `PositionColumns`, `Indexes`, `SavePositionColumns`, `DatabaseVersion` | FUTILE | Listes littérales de colonnes ; couvertes par `TestSchemaParity_*`, et la version par une cinquantaine de tests de migration | 164 |
| `schema_test.go` · `TestOpen_RepairsPositionsWithoutScalars` | CRITIQUE | Réparation du hash et repli des doublons sans perte | – |
| `analysis_compression_test.go` · `CompressDecompressRoundTrip`, `DecompressRawJSON`, `RecompressAnalysisData` | REDONDANT | Codec désormais dans `engine/`, couvert par `engine/analysiscodec_golden_test.go`, `_bomb_test.go` et `codec_fuzz_test.go` | 131 |
| `analysis_compression_test.go` · `TestAnalysisCompressionSavings` | FUTILE | Seuil de taux de compression ; ne protège aucun comportement | 80 |
| `analysis_compression_test.go` · `Migrate_2_2_0_to_2_3_0`, `ImportV220IntoV230`, `ExportWritesCompressed`, `SaveAndLoad` | CRITIQUE | Migration et import d'anciens fichiers | – |
| `migration_test.go` · `TestMigrationFromV100` à `V160` (7) et `TestCurrentVersionNoMigration` | REDONDANT | `TestSchemaParity_MigratedVsFresh` ouvre chaque fixture 1.x par `OpenDatabase` et compare tout le schéma. Garder la vérification de version dans ce test | 226 |
| `migration_test.go` · migrations qui ne font qu'ajouter du schéma : `2_13→2_14 Flagged`, `2_19→2_20 MaxCube`, `2_19→2_22 TrainingJournal`, `2_28→2_29 Lessons`, `2_31→2_32 Duel`, `2_33→2_34 BotEngine`, `2_34→2_35 ExternalSides`, `2_35→2_36 DuelOpen`, `2_46→2_47 CommentSignature` | REDONDANT | Ajout de table ou de colonne sans aucune transformation de données ; la forme et les défauts sont comparés par `TestSchemaParity_MigratedVsFresh` | 435 |
| `migration_test.go` · une cinquantaine de migrations qui transforment des données (backfill, rehash ADR-0028, gagnant, reprise après annulation, dérivations, verdicts, dates NULL, etc.) | CRITIQUE | Une base ancienne ouverte aujourd'hui passe par ces étapes ; une régression y perd des données en silence. Plusieurs sont nées de correctifs | – |
| `migration_test.go` · code répété : `createOldDatabase`, ALTER, version forcée, Close, Open, `CheckDatabaseVersion` (36 + 37 + 59 + 100 occurrences) | FUSIONNABLE | Un helper `openAt(t, "2.42.0", func(db))` ferait gagner 10 à 12 lignes par test | 550 |
| `migration_test.go` · `TestOpenDatabaseMissing{FilterLibrary,CanonicalHash,MultipleTables}` | FUSIONNABLE | Même scénario, à mettre en une table | 90 |
| `migration_registry_test.go`, `schema_parity_test.go`, `migration_2_31_fk_test.go`, `migration_v2_46_test.go`, `migrate_hook_test.go`, `reader_floor_test.go` | CRITIQUE | Continuité de la chaîne, parité des schémas, plancher de lecture | – |
| `migration_2_31_parity_test.go` (511) et `migration_2_31_reference_test.go` (277) | UTILE, à décider | Oracle « tel que d'abord écrit » d'une étape désormais figée. Il couvre aussi le chemin de repli ADD/DROP/RENAME, mais ne protège plus que contre une retouche du code ancien ; `TestMigrate_2_30_0_to_2_31_0` reste | (788) |
| `stats_legacy_oracle_test.go` (941), `stats_storage_parity_test.go` (243), parité dans `db_stats_drilldown_test.go` (~60) | REDONDANT, à décider | Ancien SQL des stats gardé comme oracle d'un refactor terminé, réécrit à chaque correctif de stats : 8 des 12 commits du fichier sont des fix ou des feat de stats. La parité entre backends est tenue par `storage/postgres/stats_parity_postgres_test.go` (PostgreSQL contre `Database`, donc SQLite) ; le comportement par `storagetest/contract_stats*.go` (1 573 l.) ; la vérité externe par `stats_parity_test.go` (références XG et GnuBG). Après suppression, adapter les quelques appels `legacy*` de `swap_players`, `cancel`, `undated_match`, `db_import_db` et `match_read_parity` | (1 244) |
| `search_legacy_test.go` (762) et ancienne implémentation, plus `TestSearch_Equivalence_*` dans `search_rewrite_test.go` (environ 425) | REDONDANT, à décider | Deux oracles d'une réécriture de la recherche, faite il y a longtemps. Couverture actuelle : `storagetest/contract_search*.go` (plus de 1 000 l., trois backends) et `search_paths_parity_test.go` | (1 187) |
| `search_rewrite_test.go` · `PaginationStable` et `PrimePattern_BitboardOnly` | UTILE | Comportement de pagination et du motif de prime | – |
| `anki_test.go` (21 tests CRUD et révision) | REDONDANT | Délégation d'une ligne ; couverts par `storagetest/contract_anki.go` (822 l., trois backends) et `anki/schedule_test.go` | 529 |
| `collection_test.go`, sauf `TestExport_ThresholdsDoNotTravel` | REDONDANT | CRUD délégué ; couvert par `storagetest/contract_collections.go` | 315 |
| `tournament_test.go`, sauf `TestExportDatabase_TournamentCarriesAliases` | REDONDANT | CRUD délégué ; couvert par `storagetest/contract_tournament*.go` | 290 |
| `delete_match_test.go` (6 tests) | REDONDANT | `DeleteMatch` se réduit à `store.Matches().DeleteCascade` ; tous les cas de rétention (individuel, marqué, carte Anki, commentaire utilisateur, partagé, collection, leçon) sont dans `storagetest/contract_match_delete.go:testMatchDeleteCascadeRetention`, sur les trois backends. Garder un test de câblage d'une trentaine de lignes, car le bug de 2026-07 était un chemin GUI qui contournait la règle | 580 |
| `gnubg_import_test.go` (1 421), `mat_position_test.go` (399) | CRITIQUE et FUSIONNABLE | Formats d'import, avec une vraie valeur. Mais 5 comparaisons croisées du même match (XG/SGF, MAT/TXT, TXT/XG, MAT/XG, comptes) refont chacune leurs requêtes. `TestCompareXGvsSGFImport` fait 457 lignes et 25 logs. À remplacer par une table unique : même match en {xg, sgf, mat, txt} → mêmes plateaux, dés et métadonnées | 700 |
| `export_test.go` (24 tests) | CRITIQUE et FUSIONNABLE | Seule matrice de bout en bout des options d'export. Les 10 tests `No*`/`With*` répètent le même gabarit (créer, exporter, rouvrir, compter) : une table option → tables vides ou pleines suffit | 350 |
| `bearoff_conversion_test.go` | FUSIONNABLE | 9 cas écrits à la main avec un `t.Log("passed")` chacun → une table | 60 |
| `canonical_hash_test.go`, `object_uuid_test.go`, `db_crawford_test.go`, `swap_players_test.go`, `db_issuance_test.go`, `provenance_test.go`, `filelock*_test.go`, `lock_guard_test.go`, `memory_pool_test.go`, `file_pool_pragmas_test.go`, `db_verify_test.go`, `db_vacuum_test.go`, `db_sync_test.go`, `db_written_elsewhere_test.go`, `db_hold_test.go`, `cancel_test.go`, `open_cancel_test.go`, `db_ctx_cancellation_test.go` | CRITIQUE | Zobrist et rehash, identité des objets, filigrane (ADR-0007), verrou de fichier, RWMutex, annulation | – |
| `stats_parity_test.go`, `mwc7_reference_test.go`, `match_stats_fill_test.go`, `stats_badges*_test.go`, `db_study_impact_test.go`, `match_decision_losses_test.go`, `match_win_trace_test.go` | CRITIQUE | Échelle d'équité et chiffres comparés à XG et GnuBG | – |
| `db_import_*_test.go` (2 326), `db_gammonnet*_test.go` (1 094), `db_rollout_test.go`, `duplicate_flags_test.go`, `db_analysis_cube_merge_test.go` | CRITIQUE ou UTILE | Import d'une base, fusion des analyses, aucune perte de rollout ; la plupart sont nés de correctifs | – |
| `db_direction_*`, `db_rencontre*` (34 fichiers, 6 965 l.) | UTILE | Seuls tests des prix, têtes de série, arbres et horloge : `direction/` ne les teste pas. Ces règles casseraient en silence. Condensation modeste par fixtures communes | ~350 (faible confiance) |
| `db_transcription*_test.go` (3 155) | UTILE, en partie REDONDANT | Façade de `transcription.Service` (déjà 7 894 l. dans `transcription/` et `transcript/`). Annuler/refaire, premier coup et conflits recoupent `transcription/service_test.go` et `review_test.go` ; à comparer cas par cas | non chiffré |
| `db_transcription_fuzz_test.go` | UTILE | Fuzz des gestes de saisie | – |
| `test_helpers_test.go`, `main_test.go`, `race_*_test.go`, `action_code_helper_test.go`, `db_transcription_helpers_test.go` | (support) | Helpers | – |
| Autres petits fichiers de database (search_*, db_position_*, db_lesson, db_duel, db_trash, db_copy, db_document, db_paper_archive, db_match_sheet, db_long_ops…) | UTILE | Un comportement chacun, souvent né d'un correctif ; denses | – |
| `benchmark_test.go` (518, 17 benchs), `search_window_benchmark_test.go` (119), `library_open_benchmark_test.go` (98), `BenchmarkComputeStats` (~40) | Outil de mesure | Absents de toute porte de CI ; les deux derniers exigent une base externe (`BLUNDERDB_SEARCH_DB`). Ne protègent rien. À supprimer, ou à déplacer vers un outil de mesure si quelqu'un s'en sert (`tasks/bench/search-windows.md`) | 775 |
| `scale_benchmark_test.go` | Outil de mesure, gardé | Exécuté chaque nuit (`BenchmarkScale_`) | – |

### storage

| Fichier / groupe | Classe | Raison | Suppr. |
|---|---|---|---|
| `storagetest/*.go` (33 671 l. ; 321 entrées dans `contract.go`, plus changeset et isolation) | CRITIQUE | Parité des trois backends (SQLite, PostgreSQL, distant) ; c'est le socle de la zone. 284 helpers de fixture distincts, environ 70 `Matches().Save` et 212 `Positions().Save` écrits à la main ; une bibliothèque de fixtures commune ferait gagner quelques pourcents | ~1 500 (faible confiance, hors total ferme) |
| `sqlite/sqlite_test.go`, `postgres/postgres_test.go` (contrat, migrations PostgreSQL), `remote/remote_test.go` | CRITIQUE | Points d'entrée du contrat sur chaque backend | – |
| `sqlite/{filters,session,history,metadata}_sqlite_test.go` | REDONDANT | Couverts par `storagetest/contract_misc.go` (`testFilterSaveAndList`, `testCommandHistory`, `testSearchHistory`, `testSessionSaveLoad`, `testSessionMultiScope`, `testMetadataCounts`) | 332 |
| `sqlite/anki_sqlite_test.go` (471) et `postgres/anki_postgres_test.go` (427) | FUSIONNABLE | Mêmes 8 à 9 tests copiés dans chaque backend. Seuls `Forecast`, `Retention` et `NewDeckMaximumInterval` manquent au contrat : les y verser et supprimer les deux copies | 600 |
| `sqlite/matches_sqlite_test.go` (250), `postgres/matches_postgres_test.go` (483), `sqlite/tournaments_sqlite_test.go` (179), `postgres/tournaments_postgres_test.go` (184) | FUSIONNABLE ou REDONDANT | Échange et fusion de joueurs (`contract_match_swap`), dernière visite (`contract_match_visit`), suppression en cascade (`contract_match_delete`) déjà dans le contrat ; mettre le reste (MovesByMatch, SetMatchByName, Reorder) au contrat, une seule fois | 500 |
| `postgres/*plan*_test.go` et sondes (13 fichiers, 2 316 l.) | UTILE et FUSIONNABLE | Gardent la forme des plans pour une base multi-tenant : une régression de performance serait silencieuse. Mais trois parseurs d'EXPLAIN (`executedNode`, `readNode`, `planNode`) et une fixture par fichier : un helper commun et une table requête → index attendu suffiraient | 700 |
| `postgres/rls_*`, `tenant_*`, `*_migration_postgres_test.go`, `objectuuid_postgres_test.go`, `purge_*`, `index_parity_test.go`, `stats_parity_postgres_test.go`, `derived_rules*`, `compact_storage_postgres_test.go`, `move_dating`, `syncfence`, `changelog`, `changeset*` | CRITIQUE | Isolation par tenant, migrations sous RLS, parité des index et des stats entre backends, ordre de purge | – |
| `postgres/derived_rules_lock_postgres_test.go` · `TestMeasureReclassify`, `postgres/bench_import_xg_test.go`, `postgres/bench_test.go` | Outil de mesure | Conditionnés par une variable d'environnement (`BLUNDERDB_RECLASSIFY_MEASURE`, `BLUNDERDB_BENCH_XG`) ou benchmarks hors porte de CI | 480 |
| `sqlite/stats_readonly_test.go`, `written_elsewhere_test.go`, `vacuum_sqlite_test.go`, `swap_gate_test.go`, `busy_retry_test.go`, `write_lock_test.go`, `dsn_test.go`, `concurrent_test.go`, `schema_sqlite_test.go`, `recluster_embed_test.go`, `matches_unmigrated_test.go`, `nomigrator/`, `migrateprogress/` | CRITIQUE ou UTILE | Lecture seule sans écriture (ADR-0007), PRAGMAs sur tout le pool, BUSY, porte de swap ; tous nés de correctifs | – |
| `sqlite/bench*_test.go`, `written_elsewhere_bench_test.go` | Outil de mesure, gardé | Dans la porte benchstat nocturne | – |
| `sqlshared/search_build_where_test.go` (373) | FUSIONNABLE, en partie FUTILE | Vérifie surtout le texte SQL produit (`strings.Contains`), un détail qui casse à chaque réécriture ; le comportement est exécuté par `contract_search*.go`. Garder les 4 ou 5 qui fixent une sémantique (liste vide → rien ; Away au-delà de la longueur ; une structure n'écrit pas de masque nul) | 200 |
| `sqlshared/*scan_error*_test.go`, `fakeexecer_test.go` | UTILE | Nés du correctif « erreurs de scan silencieuses » : sans eux, des stats fausses passeraient sans erreur | – |
| `sqlshared/` (reste), `storage/*_test.go` (racine, 1 516 l.), `searchfilter/`, `remote/client_test.go` | UTILE | Fonctions pures (biais, difficulté, plan d'étude, résumé de stats, filtre), courtes et denses | – |

### ingest

| Fichier / groupe | Classe | Raison | Suppr. |
|---|---|---|---|
| `import_fuzz_test.go`, `bgfmap_fuzz_test.go`, `xgtrunc`, `xg_size_limit`, `import_refusal`, `import_faux_succes`, `checker_count*`, `nonfinite`, `wrap_invalid`, `import_error_code` | CRITIQUE | Robustesse des formats d'import ; presque tous nés de correctifs | – |
| `gnubg_*`, `xg_*`, `bgf_*`, `ogxm_test.go`, `mat_export_test.go`, `json_test.go`, `match_hash_reference_test.go`, `winner_encoding_test.go`, `cube_verdict_labels_test.go`, `comment_author_test.go` | CRITIQUE | Formats d'import et d'export, encodage du gagnant, hachage des matchs | – |
| `transfer*_test.go` (1 551), `export_parity_test.go`, `sqlite_export_test.go`, `merge_test.go`, `duplicate*_test.go`, `enrich*_test.go`, `db_*_test.go`, `sync_test.go`, `collect_test.go`, `pipeline_lock_test.go` | CRITIQUE | Ne rien perdre au transfert, à l'export ou à l'import d'une base ; exporteur unique pour la GUI, la CLI et le serveur | – |
| `export_*_test.go` (une douzaine de petits fichiers : dates, alias, filtres, uuid, video, scores, historique Anki, transcriptions, plancher…) | CRITIQUE, un peu FUSIONNABLE | Chacun dit ce qu'un export emporte, sans perte. Chacun réécrit l'enchaînement exporter → rouvrir → lire ; un helper commun suffirait | 250 |
| `BenchmarkReEnrichIdenticalMatch`, `BenchmarkReimport*`, `storage/reference_test.go:BenchmarkSuggestReferences` | Outil de mesure | Hors porte de CI | 90 |

## Totaux par classe (estimations)

| Classe | Lignes supprimables ou condensables |
|---|---|
| FUTILE (sûr) | ≈ 870 |
| Outils de mesure hors CI (pas des tests) | ≈ 1 350 |
| REDONDANT (sûr, couvreur nommé) | ≈ 2 830 |
| REDONDANT, à décider (oracles de refactor) | ≈ 2 430 (+ 788 pour l'oracle 2.31) |
| FUSIONNABLE (gain ferme) | ≈ 4 000 |
| FUSIONNABLE (faible confiance : fixtures de storagetest, direction) | ≈ 1 850 |
| **Total ferme** | **≈ 11 500 sur environ 115 500 (≈ 10 %)** |

Dans l'ensemble, la zone est dense et utile. Les tests nés de correctifs dominent, la suite de contrat est le bon socle, et les migrations qui transforment des données se justifient : des bases anciennes existent encore. Le gras se concentre à quatre endroits :

1. Les copies de tests dans chaque backend, et dans `Database`, qui précèdent la suite de contrat.
2. Les oracles de refactors terminés.
3. Les tests de diagnostic qui ne vérifient rien.
4. Les benchmarks qu'aucune porte n'exécute.

## Suppressions sûres

Ces suppressions sont sans perte de protection.

FUTILE :
- `database/debug_cube_test.go` (fichier entier)
- `database/check_import_debug_test.go` (fichier entier)
- `database/score_check_test.go` (fichier entier)
- `database/xg_stats_reference_test.go` (fichier entier)
- `database/stats_reference_test.go` (fichier entier)
- `database/count_positions_test.go` : `TestDiagnosePositionDifferences`
- `database/db_stats_test.go` : les 6 `TestBuildStatsWhereClause_*`
- `database/schema_test.go` : `TestSchemaV200_{PositionColumns,Indexes,SavePositionColumns,DatabaseVersion}`
- `database/analysis_compression_test.go` : `TestAnalysisCompressionSavings`

REDONDANT, avec le test qui couvre :
- `TestMigrationFromV100` à `V160` et `TestCurrentVersionNoMigration` → `TestSchemaParity_MigratedVsFresh`, à qui il faut ajouter une ligne qui vérifie la version.
- Les 9 tests de migration qui n'ajoutent que du schéma (liste dans le tableau) → `TestSchemaParity_MigratedVsFresh`.
- `database/anki_test.go` → `storagetest/contract_anki.go` et `anki/schedule_test.go`.
- `database/collection_test.go` (sauf le test d'export) → `storagetest/contract_collections.go`.
- `database/tournament_test.go` (sauf le test d'export des alias) → `storagetest/contract_tournament*.go`.
- `database/delete_match_test.go` → `storagetest/contract_match_delete.go:testMatchDeleteCascadeRetention`. Garder un test de câblage de `Database.DeleteMatch`.
- `analysis_compression_test.go` : les 3 tests du codec → `engine/analysiscodec_{golden,bomb}_test.go` et `codec_fuzz_test.go`.
- `storage/sqlite/{filters,session,history,metadata}_sqlite_test.go` → `storagetest/contract_misc.go`.

Outils de mesure : supprimer ou déplacer `database/benchmark_test.go`, `search_window_benchmark_test.go`, `library_open_benchmark_test.go`, `postgres/bench_test.go`, `postgres/bench_import_xg_test.go` et `TestMeasureReclassify`. Les garder seulement si quelqu'un les lance à la main.

## Condensations proposées

1. **Copies propres à chaque backend → contrat** : anki, matches, tournaments en SQLite et en PostgreSQL. Verser au contrat les seuls cas qui y manquent (Forecast, Retention, MaximumInterval, MovesByMatch, SetMatchByName, Reorder), puis supprimer les six fichiers. Gain ≈ 1 100.
2. **Helper de migration** `openAt(t, version, mutate)` : retirer la colonne, forcer la version, fermer, rouvrir, vérifier `DatabaseVersion`. Gain ≈ 550 sur `migration_test.go`.
3. **Table unique de parité entre formats** : le même match en xg, sgf, mat et txt doit donner les mêmes plateaux, dés, cube et métadonnées. Elle remplace les 5 comparaisons de `gnubg_import_test.go`, `mat_position_test.go` et `count_positions_test.go`. Gain ≈ 700.
4. **Matrice des options d'export** en table, dans `export_test.go`. Gain ≈ 350.
5. **Plans PostgreSQL** : un parseur d'EXPLAIN commun et une table requête → index attendu, sans parcours non borné. Gain ≈ 700.
6. **`sqlshared/search_build_where_test.go`** : ne garder que les assertions de sémantique. Gain ≈ 200.
7. Petites tables : `TestOpenDatabaseMissing*` (≈ 90), `bearoff_conversion_test.go` (≈ 60), helper exporter-rouvrir pour `ingest/export_*` (≈ 250).

## À décider : les oracles

Ces fichiers protègent l'équivalence avec du code qui n'existe plus en production. Ils doublent le coût de chaque correctif de stats ou de recherche.
- **Oracle des stats** : `stats_legacy_oracle_test.go`, `stats_storage_parity_test.go` et la parité de `db_stats_drilldown`, soit ≈ 1 244 lignes. Ce qui couvre déjà : `stats_parity_postgres_test.go` pour la parité entre backends, `contract_stats*.go` pour le comportement, `stats_parity_test.go` pour les références XG et GnuBG. Le seul risque est la parité SQLite/PostgreSQL quand le job `test-postgres` ne tourne pas.
- **Oracle de la recherche** : `search_legacy_test.go` et la copie dans `search_rewrite_test.go`, soit ≈ 1 187 lignes. Ce qui couvre déjà : `contract_search*.go` sur les trois backends.
- **Oracle 2.31** : `migration_2_31_{parity,reference}_test.go`, soit 788 lignes. L'étape est figée ; l'oracle ne protège plus que contre une retouche du code ancien.
