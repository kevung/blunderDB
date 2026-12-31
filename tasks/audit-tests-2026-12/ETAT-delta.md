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

## Objectif précisé (utilisateur, 2026-12-30)

Socle réduit au strict minimum, chaque test répond à une question ou à un problème précis, et
la CI s'en trouve accélérée. Classer par coût en temps, pas seulement par lignes.

## Plan

1. Mesure globale par test : `go test -json ./...` et vitest par fichier. Durées CI par shard.
2. Une zone par ouvrier Opus, en commençant par les plus lentes (transcript/transcription,
   database, direction/service, document, cli, rollout, arkqr, grebe, storage/sqlite,
   document/structure). Pour chaque test coûteux : la question à laquelle il répond. Le réduire
   (fixture plus petite, graine, table) s'il garde sa question, sinon proposer de le retirer.
3. Une branche par zone, sans fusion des suppressions dans main avant la validation de la liste.

## Premiers chiffres (HEAD, sans -race, local)

transcript 261 s, transcription 242 s ; 5 tests en font 280 s :
TestAssistWithdrawKeepsTheTypedRolls 90, TestAssist_GesturesAPanelMeets 72,
TestDoubledRollIsRepairedByDeleteAndFlip 43, TestFlipOnwardTwiceIsIdentity 40,
TestAssist_ADoubleOfTheUserWaitsForItsAnswer 34.

## Règle

Aucune suppression en masse sans liste validée par l'utilisateur. Accélérer un test sans
perte de garde, ou réparer la CI, ne demande pas d'accord.

## Correction de la mesure (2026-12-30)

testdata/tournois/ (174 matchs) et testdata/Quiz.db ne sont pas suivis : les tests qui
parcourent testdata mesurent localement autre chose que sur la CI (17 fichiers). Hors ces
tests, transcript+transcription passent de 293 s à 677 s (local, -race) : nouveaux TestAssist_*
(~250 s) et second décodage sans a priori (4e47ac008, voulu) qui double les tests existants.

## Chemin critique CI (run vert 14db2d550)

test-postgres (rest) 25 min (storage/postgres 1 446 s sur 1 800 de délai), test (rest) 20 min
(arkqr 621, syncremote 410, mcp 358, direction/service 308, printsheet 270, capture 258),
macos 18, rest-transcript 15 (pics > 20 : rouge).

## Ouvriers lancés (Opus), commits A (accélération) et B (suppression) séparés

- test/accel-transcription : transcript, transcription.
- test/accel-postgres : storage/postgres.
- test/accel-rest : arkqr, syncremote, mcp, direction/service, printsheet, capture.
A se fusionne si la suite est verte ; B attend la validation de l'utilisateur.

## Décisions de l'utilisateur (2026-12-31)

- Porte d'intégration contre XG (ADR-0014) : reconstruite, paramétrée par le moteur (Grebe
  maintenant, PureTD 5L de #1151 ensuite), hors CI comme avant ; ADR amendée, pas caduque ;
  premier passage de Grebe = base, échecs consignés, jamais de seuil assoupli. À lancer APRÈS
  les trois zones (ouvrier Opus).
- `neural.Encode` et ses 5 tests gardés : référence de kernel_identity_test.go et du fuzz du
  réseau ; un commentaire dit pourquoi il reste (même passe que la porte).

## Rapports des zones (2026-12-31)

CI lancée par workflow_dispatch sur les seuls commits A, fusion si verte et plus rapide :

| branche A | run | gain local (-race, machine chargée) |
|---|---|---|
| test/accel-rest-a (b7eec036a^) | 52861179291 | mcp 237→56, syncremote 469→292 |
| test/accel-postgres-a (c68812774) | 52862959354 | storage/postgres 2 416→630 |
| test/accel-transcription-a (f855e2f12) | 52863797987 | transcription 646→160, transcript 466→259 |

Suppressions B, en attente de la validation de l'utilisateur :
- b7eec036a TestPDFMultiMatchHasNoBlankPage (tenu par TestPDFSynthMatchesTogetherHaveNoBlankPage
  et TestPDFGoNoBlankPageBetweenFullSheets) ;
- 7d1e97ea6 TestCollectionTenantIsolation, TestAnalysisTenantIsolation (tenus par
  storagetest/tenant_isolation.go:202 et :252) ;
- f9a9e33c7 TestRandomGesturesUndoneAndRedone (tenu par TestTranscriptGesturesSeeded et le fuzz).

Non retenu : le coût quadratique de Replay signalé par l'ouvrier n'est pas une régression
(depuis bbcac79f0, septembre ; l'interface tient un Replayer incrémental).
Si transcript reste > 300 s sous couverture : sortir -coverpkg de rest-transcript, ou
TestLegalMatchHasNoInconsistency à 2 matchs (perd la partie de Crawford) — à arbitrer.

Validation de l'utilisateur (2026-12-31) : les quatre suppressions B sont acceptées. Les
branches complètes (A+B) passent vet et golangci-lint. Fusion des branches complètes dans main
quand la CI de leur branche A est verte ; prévenir la session « État d'avancement » avant,
et lui signaler test/accel-transcription dans main dès que c'est fait (sa file en dépend).

## Fusionné (2026-12-31)

test/accel-transcription, test/accel-rest et test/accel-postgres sont dans main et poussés
(origin/main 577d6b62e, avec #1113 et #1145/#1146 de l'autre session). CI des branches A :
rest-transcript 9 min (transcript 835→535 s, transcription 883→505 s). Build macOS annulé
faute de runner, sans étape lancée. Worktrees et branches retirés.

## En cours

Ouvrier Opus de la porte XG multi-moteurs, sur la branche test/porte-xg-moteurs. Il ajoute
aussi le commentaire de neural.Encode et amende l'ADR-0014 et tasks/audit-tests.md.

## Porte XG fusionnée (2026-12-31)

5712467ad : pkg/blunderdb/engine/analyst/gate (TestIntegrationGate, BLUNDERDB_GATE=1,
BLUNDERDB_GATE_ENGINE, BLUNDERDB_GATE_LEVEL, BLUNDERDB_GATE_LIMIT), hors CI. ADR-0014 amendée,
commentaire de neural.Encode, tasks/audit-tests.md à jour. Base Grebe 2-ply : 669 décisions en
90 s ; critère 1 : 2 échecs dans la partie Crawford [1,5] (4-3 bar/22 21/17 0,0552, identique
à gammonNet ; 5-2 21/16 13/11 0,0827) ; critère 2 : 0 ND↔DP ; critère 3 : 0 absent.
Les coups sont désormais comparés par plateau (engine.SamePlay) : l'ancienne comparaison par
notation écartait 47 coups sur 152.

## Reste à décider par l'utilisateur

1. Porte rouge sur ces deux coups (comme pour gammonNet, ADR-0014) ou exceptions connues.
2. engine/grebe/testdata/ ajouté par l'ouvrier à la liste « Ne se retirent jamais » de
   tasks/audit-tests.md (fusionné, non demandé) : à confirmer.

Chantier de nettoyage du delta : CLOS une fois ces deux points tranchés.
