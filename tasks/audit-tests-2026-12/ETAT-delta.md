# Audit du delta de tests (23-27 décembre) : état de reprise

Branche `test/nettoyage-delta`, worktree `../blunderDB-tests-delta`.
Demande (2026-12-30) : vérifier les régressions des 172 commits co-signés Opus 5.6
(6f9fbd3c4..1c75a7cda), puis nettoyer les tests pour un socle optimal.

## Constats

- CI build rouge sur main (1c75a7cda) : shard `rest-transcript` au délai de 20 min
  (`-race`, couverture atomique). Durées CI des paquets : transcript 658 s → 835 s → délai,
  transcription 310 s → 883 s → délai, du 21 au 27 décembre.
- Nightly `notebook` rouge depuis le 25 : `analyze --ply 0` refusé par Grebe (1-ply et 2-ply
  seulement, changement voulu et documenté). Corrigé ici : `--ply 1`, à vérifier en local.
  `rolls` et `scoremap` acceptent toujours `--ply 0` (vérifié sur le binaire).
- Local, `go test ./...` : tout vert sauf `document/structure` au délai par défaut de 10 min
  sous charge (sur la CI, 400-660 s dans son shard, non touché par le delta).
- vitest : 6 203 verts, 1 échec `MatchPanel.budget` (délai de 5 s sous charge, à relancer seul).
  lint et prettier verts.

## En cours

- Mesure test par test, `-race`, HEAD contre 6f9fbd3c4 : scratchpad `new.json` et `old.json`.
- Audit en lecture seule du delta hors transcript/transcription :
  `audit-delta-2026-12-30.md` (à venir).

## Règle

Aucune suppression en masse sans liste validée par l'utilisateur. Accélérer un test sans
perte de garde, ou réparer la CI, ne demande pas d'accord.
