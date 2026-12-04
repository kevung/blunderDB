# Décision (utilisateur, 2026-12-04)

Validé : A (suppressions sûres), B (condensations), C (sondes citées sous `//go:build measure`),
D (ajouts : 4 cibles fuzz dans `fuzz.yml`, montage des 44 composants non montés, stabiliser les
e2e instables puis retirer `retries: 2`), et suppression des trois oracles (stats, recherche,
migration 2.31).

Calendrier : D tout de suite ; A, B, C et les oracles APRÈS la release 0.64.0, en lots par zone
(Go base/stockage, Go autres, frontend), CI verte à chaque étape. Les suppressions Stats attendent
la fusion de la piste C.
