# État de l'audit des tests, zone database / storage / ingest

Branche `test/audit-go-db`. Les suppressions sont faites ; l'audit ne supprime plus de test.

## Condensations B reportées

Elles réduisent des tests qui passent et protègent ; aucune n'est faite, aucune n'est urgente.

- **`openAt(t, version, mutate)`** dans `database/migration_test.go` : retirer la colonne, forcer la version, fermer, rouvrir, vérifier `DatabaseVersion`. Gain estimé ≈ 550 lignes.
- **Parité entre formats** : une table unique (même match en xg, sgf, mat, txt → mêmes plateaux, dés, cube, métadonnées) à la place des comparaisons de `gnubg_import_test.go`, `mat_position_test.go` et `count_positions_test.go`. Gain ≈ 700.
- **Parseur d'EXPLAIN commun** pour les plans PostgreSQL, avec une table requête → index attendu. Gain ≈ 700.
- **Helper exporter-rouvrir** pour `ingest/export_*`. Gain ≈ 250.

## Migrations gardées

Trois fichiers de test de migration restent, chacun pour un risque que le contrat ne voit pas :

- `database/migration_2_31_resume_test.go` : reprise après annulation de l'étape 2.31, comparée à une ouverture non coupée (types déclarés et valeurs des colonnes d'action comprises).
- `database/migration_2_31_fk_test.go` : clés étrangères de l'étape 2.31.
- `database/migration_v2_46_test.go` : étape 2.46.

Le plan classait trois migrations « schéma seul » ; leurs tests sont gardés : BotEngine, ExternalSides et DuelOpen. Leur ALTER porte sur des tables absentes des fixtures 1.x, donc `TestSchemaParity_MigratedVsFresh` ne les couvre pas.

## Contrat

Les cas versés au contrat par cette branche tournent sous SQLite et PostgreSQL : `Search/NoContactFilter`, `Match/MovePositionsOrderAndPlayers`, et la suppression d'un match qui emporte analyse, commentaire d'import et analyses de coups (`Match/DeleteCascadeAnalyses`, non servi par le backend distant). Les deux premiers passent aussi sur le backend distant.
