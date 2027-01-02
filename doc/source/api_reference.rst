.. _api_reference:

Contrat d'API
=============

Cette annexe est générée depuis le code source (``go run ./cmd/openapi-gen``,
voir ``openapi.yaml`` à la racine du dépôt pour le contrat complet, schémas
compris) : ne pas éditer directement, la prochaine génération écraserait toute
modification. Chaque famille regroupe les méthodes ``POST /v1/<famille>.<méthode>``
exposées par le démon (voir :ref:`headless`), avec leur forme de réponse
(JSON, ou NDJSON pour une liste en flux) et, quand elle existe, la mention de
l'en-tête ``Idempotency-Key`` optionnel.

.. code-block:: text

   across
     POST /v1/across.analysesLoadByIds             JSON
     POST /v1/across.clubRanking                   JSON
     POST /v1/across.collectionPositions           NDJSON
     POST /v1/across.collectionsList               NDJSON
     POST /v1/across.commentsByZobrist             NDJSON
     POST /v1/across.matchMovePositions            NDJSON
     POST /v1/across.matchesGet                    JSON
     POST /v1/across.matchesList                   NDJSON
     POST /v1/across.objectElsewhere               JSON
     POST /v1/across.playerTable                   JSON
     POST /v1/across.positionElsewhere             JSON
     POST /v1/across.searchFind                    NDJSON
     POST /v1/across.statsCompute                  JSON
     POST /v1/across.transferPull                  custom
   analyses
     POST /v1/analyses.delete                      JSON
     POST /v1/analyses.load                        JSON
     POST /v1/analyses.loadByIds                   JSON
     POST /v1/analyses.merge                       JSON
     POST /v1/analyses.queueStatus                 custom
     POST /v1/analyses.repair                      JSON
     POST /v1/analyses.repairXGCheckerSides        JSON
     POST /v1/analyses.repairXGCubeSides           JSON
     POST /v1/analyses.save                        JSON
   anki
     POST /v1/anki.buryCard                        JSON
     POST /v1/anki.createDeck                      JSON
     POST /v1/anki.createStudyDeck                 JSON
     POST /v1/anki.deckPositionCount               JSON
     POST /v1/anki.deckPositionIds                 JSON
     POST /v1/anki.deckPositions                   NDJSON
     POST /v1/anki.deckStats                       JSON
     POST /v1/anki.defaults                        JSON
     POST /v1/anki.deleteDeck                      JSON
     POST /v1/anki.exportApkg                      custom
     POST /v1/anki.filteredPositionCount           JSON
     POST /v1/anki.filteredPositionIds             JSON
     POST /v1/anki.forecast                        JSON
     POST /v1/anki.indexOfDeckPosition             JSON
     POST /v1/anki.indexOfFilteredPosition         JSON
     POST /v1/anki.linkedCard                      JSON
     POST /v1/anki.listDecks                       NDJSON
     POST /v1/anki.nextCard                        JSON
     POST /v1/anki.removeCard                      JSON
     POST /v1/anki.resetDeck                       JSON
     POST /v1/anki.retention                       JSON
     POST /v1/anki.reviewCard                      JSON  (Idempotency-Key)
     POST /v1/anki.reviewLog                       NDJSON
     POST /v1/anki.reviewsByGameType               JSON
     POST /v1/anki.saveDefaults                    JSON
     POST /v1/anki.suspendCard                     JSON
     POST /v1/anki.sync                            JSON
     POST /v1/anki.syncWithPositions               JSON
     POST /v1/anki.undoReview                      JSON  (Idempotency-Key)
     POST /v1/anki.updateDeck                      JSON
     POST /v1/anki.updateDeckParams                JSON
   changeset
     POST /v1/changeset.export                     JSON
     POST /v1/changeset.import                     JSON
     POST /v1/changeset.setJournalOff              JSON
   collections
     POST /v1/collections.addPosition              JSON
     POST /v1/collections.addPositions             JSON
     POST /v1/collections.collectionsOf            NDJSON
     POST /v1/collections.copy                     JSON  (Idempotency-Key)
     POST /v1/collections.copyPosition             JSON
     POST /v1/collections.countPositions           JSON
     POST /v1/collections.create                   JSON  (Idempotency-Key)
     POST /v1/collections.delete                   JSON
     POST /v1/collections.evaluate                 JSON
     POST /v1/collections.freeze                   JSON
     POST /v1/collections.get                      JSON
     POST /v1/collections.indexOfPosition          JSON
     POST /v1/collections.list                     NDJSON
     POST /v1/collections.movePosition             JSON
     POST /v1/collections.positionIds              JSON
     POST /v1/collections.positionIndexMap         JSON
     POST /v1/collections.positions                NDJSON
     POST /v1/collections.removePosition           JSON
     POST /v1/collections.removePositions          JSON
     POST /v1/collections.reorder                  JSON
     POST /v1/collections.reorderPositions         JSON
     POST /v1/collections.setFilter                JSON
     POST /v1/collections.suggest                  JSON
     POST /v1/collections.update                   JSON
   comments
     POST /v1/comments.add                         JSON
     POST /v1/comments.byPosition                  NDJSON
     POST /v1/comments.delete                      JSON
     POST /v1/comments.deleteForPosition           JSON
     POST /v1/comments.listAll                     NDJSON
     POST /v1/comments.search                      NDJSON
     POST /v1/comments.tags                        JSON
     POST /v1/comments.text                        JSON
     POST /v1/comments.update                      JSON
   directions
     POST /v1/directions.addNote                   JSON  (Idempotency-Key)  (If-Match)
     POST /v1/directions.addPair                   JSON  (Idempotency-Key)  (If-Match)
     POST /v1/directions.addParticipant            JSON  (Idempotency-Key)  (If-Match)
     POST /v1/directions.attachMatch               JSON  (Idempotency-Key)  (If-Match)
     POST /v1/directions.brackets                  JSON  (ETag)
     POST /v1/directions.cancelBye                 JSON  (Idempotency-Key)  (If-Match)
     POST /v1/directions.cancelHalfBye             JSON  (Idempotency-Key)  (If-Match)
     POST /v1/directions.cancelMatch               JSON  (Idempotency-Key)  (If-Match)
     POST /v1/directions.clock                     JSON  (ETag)
     POST /v1/directions.close                     JSON  (Idempotency-Key)  (If-Match)
     POST /v1/directions.confirmAllProposals       JSON  (Idempotency-Key)  (If-Match)
     POST /v1/directions.confirmProposal           JSON  (Idempotency-Key)  (If-Match)
     POST /v1/directions.confirmProposals          JSON  (Idempotency-Key)  (If-Match)
     POST /v1/directions.correctResult             JSON  (Idempotency-Key)  (If-Match)
     POST /v1/directions.create                    JSON  (Idempotency-Key)
     POST /v1/directions.detachMatch               JSON  (Idempotency-Key)  (If-Match)
     POST /v1/directions.directory                 JSON  (ETag)
     POST /v1/directions.enterForfeit              JSON  (Idempotency-Key)  (If-Match)
     POST /v1/directions.enterParticipants         JSON  (Idempotency-Key)  (If-Match)
     POST /v1/directions.enterResult               JSON  (Idempotency-Key)  (If-Match)
     POST /v1/directions.freeParticipants          JSON  (ETag)
     POST /v1/directions.freeSlots                 JSON  (ETag)
     POST /v1/directions.get                       JSON  (ETag)
     POST /v1/directions.giveHalfBye               JSON  (Idempotency-Key)  (If-Match)
     POST /v1/directions.history                   JSON  (ETag)
     POST /v1/directions.lastDecision              JSON  (ETag)
     POST /v1/directions.list                      JSON  (ETag)
     POST /v1/directions.makeAbsent                JSON  (Idempotency-Key)  (If-Match)
     POST /v1/directions.makeAvailable             JSON  (Idempotency-Key)  (If-Match)
     POST /v1/directions.moveMatchToTable          JSON  (Idempotency-Key)  (If-Match)
     POST /v1/directions.pageHtml                  JSON  (ETag)
     POST /v1/directions.pairingSheetHtml          JSON  (ETag)
     POST /v1/directions.participants              JSON  (ETag)
     POST /v1/directions.placeBye                  JSON  (Idempotency-Key)  (If-Match)
     POST /v1/directions.previewConfig             JSON
     POST /v1/directions.previewCorrection         JSON  (Idempotency-Key)  (If-Match)
     POST /v1/directions.previewWithdrawal         JSON  (Idempotency-Key)  (If-Match)
     POST /v1/directions.reinstate                 JSON  (Idempotency-Key)  (If-Match)
     POST /v1/directions.reopen                    JSON  (Idempotency-Key)  (If-Match)
     POST /v1/directions.replacePair               JSON  (Idempotency-Key)  (If-Match)
     POST /v1/directions.replaceParticipant        JSON  (Idempotency-Key)  (If-Match)
     POST /v1/directions.setConfig                 JSON  (Idempotency-Key)  (If-Match)
     POST /v1/directions.setTables                 JSON  (Idempotency-Key)  (If-Match)
     POST /v1/directions.simulate                  JSON
     POST /v1/directions.slots                     JSON  (ETag)
     POST /v1/directions.standings                 JSON  (ETag)
     POST /v1/directions.standingsCsv              JSON  (ETag)
     POST /v1/directions.startMatch                JSON  (Idempotency-Key)  (If-Match)
     POST /v1/directions.statuses                  JSON  (ETag)
     POST /v1/directions.swapParticipants          JSON  (Idempotency-Key)  (If-Match)
     POST /v1/directions.tableGrid                 JSON  (ETag)
     POST /v1/directions.updatePair                JSON  (Idempotency-Key)  (If-Match)
     POST /v1/directions.updateParticipant         JSON  (Idempotency-Key)  (If-Match)
     POST /v1/directions.withdraw                  JSON  (Idempotency-Key)  (If-Match)
     POST /v1/directions.withdrawResult            JSON  (Idempotency-Key)  (If-Match)
   documents
     POST /v1/documents.importReleve               JSON
   duels
     POST /v1/duels.act                            custom
     POST /v1/duels.contribute                     custom
     POST /v1/duels.create                         JSON  (Idempotency-Key)
     POST /v1/duels.discard                        custom
     POST /v1/duels.flag                           custom
     POST /v1/duels.forfeit                        custom
     POST /v1/duels.get                            custom
     POST /v1/duels.list                           JSON
     POST /v1/duels.open                           custom
     POST /v1/duels.stop                           custom
     POST /v1/duels.suspend                        custom
   events
     POST /v1/events.alias.list                    JSON
     POST /v1/events.alias.remove                  JSON
     POST /v1/events.alias.set                     JSON
     POST /v1/events.alias.suggest                 JSON
   exports
     POST /v1/exports.archive                      custom
     POST /v1/exports.json                         custom
     POST /v1/exports.plan                         JSON
     POST /v1/exports.planIds                      JSON
     POST /v1/exports.sqlite                       custom
   filters
     POST /v1/filters.delete                       JSON
     POST /v1/filters.list                         NDJSON
     POST /v1/filters.loadEditPosition             JSON
     POST /v1/filters.loadExcludePosition          JSON
     POST /v1/filters.save                         JSON
     POST /v1/filters.saveEditPosition             JSON
     POST /v1/filters.saveExcludePosition          JSON
     POST /v1/filters.setPinned                    JSON
     POST /v1/filters.update                       JSON
   gammonnet
     POST /v1/gammonnet.analyzeMissing             custom
     POST /v1/gammonnet.analyzeMissing.cancel      custom
     POST /v1/gammonnet.compare                    custom
     POST /v1/gammonnet.cubeMatrix                 custom
     POST /v1/gammonnet.evaluate                   custom
     POST /v1/gammonnet.rolls                      custom
     POST /v1/gammonnet.scoreMap                   custom
     POST /v1/gammonnet.sweepStale                 custom
   history
     POST /v1/history.clear                        JSON
     POST /v1/history.load                         JSON
     POST /v1/history.save                         JSON
   imports
     POST /v1/imports.archive                      custom
     POST /v1/imports.batch                        custom
     POST /v1/imports.batch.cancel                 JSON
     POST /v1/imports.batch.status                 JSON
     POST /v1/imports.bgf                          custom
     POST /v1/imports.cancel                       custom
     POST /v1/imports.db                           custom
     POST /v1/imports.dbAnalyze                    custom
     POST /v1/imports.files                        JSON
     POST /v1/imports.gnubg                        custom
     POST /v1/imports.json                         custom
     POST /v1/imports.list                         JSON
     POST /v1/imports.ogxm                         custom
     POST /v1/imports.position                     custom
     POST /v1/imports.report                       JSON
     POST /v1/imports.studyQueue                   JSON
     POST /v1/imports.xg                           custom
   lessons
     POST /v1/lessons.addStep                      JSON  (Idempotency-Key)
     POST /v1/lessons.create                       JSON  (Idempotency-Key)
     POST /v1/lessons.delete                       JSON
     POST /v1/lessons.doneSteps                    JSON
     POST /v1/lessons.get                          JSON
     POST /v1/lessons.html                         JSON
     POST /v1/lessons.importMarkdown               JSON  (Idempotency-Key)
     POST /v1/lessons.list                         JSON
     POST /v1/lessons.markdown                     JSON
     POST /v1/lessons.removeStep                   JSON
     POST /v1/lessons.reorderSteps                 JSON
     POST /v1/lessons.setStepDone                  JSON
     POST /v1/lessons.update                       JSON
     POST /v1/lessons.updateStep                   JSON
   librarySettings
     POST /v1/librarySettings.load                 JSON
     POST /v1/librarySettings.save                 JSON
   maintenance
     POST /ops/maintenance.vacuum                  custom
     POST /v1/maintenance.cancel                   custom
     POST /v1/maintenance.count                    JSON
     POST /v1/maintenance.ids                      JSON
     POST /v1/maintenance.reencode                 custom
     POST /v1/maintenance.run                      custom
     POST /v1/maintenance.status                   JSON
   matches
     POST /v1/matches.byPosition                   JSON
     POST /v1/matches.count                        JSON
     POST /v1/matches.createGame                   JSON
     POST /v1/matches.createMove                   JSON
     POST /v1/matches.delete                       JSON
     POST /v1/matches.duplicates                   JSON
     POST /v1/matches.exportMat                    custom
     POST /v1/matches.findByHash                   JSON
     POST /v1/matches.games                        NDJSON
     POST /v1/matches.get                          JSON
     POST /v1/matches.lastVisited                  JSON
     POST /v1/matches.list                         NDJSON
     POST /v1/matches.mergePlayers                 JSON
     POST /v1/matches.movePositions                NDJSON
     POST /v1/matches.moves                        NDJSON
     POST /v1/matches.movesByMatch                 NDJSON
     POST /v1/matches.movesByPosition              JSON
     POST /v1/matches.origin                       JSON
     POST /v1/matches.repair                       custom
     POST /v1/matches.save                         JSON
     POST /v1/matches.setLastVisitedPosition       JSON
     POST /v1/matches.setVideo                     JSON
     POST /v1/matches.setVideoSource               JSON
     POST /v1/matches.sheet                        JSON
     POST /v1/matches.swapPlayers                  JSON
     POST /v1/matches.update                       JSON
     POST /v1/matches.updateComment                JSON
   met
     POST /v1/met.import                           JSON
     POST /v1/met.list                             JSON
     POST /v1/met.ofAnalysis                       JSON
     POST /v1/met.setCurrent                       JSON
   metadata
     POST /v1/metadata.counts                      JSON
     POST /v1/metadata.countsEstimate              JSON
     POST /v1/metadata.version                     JSON
   openingbook
     POST /v1/openingbook.grade                    JSON
     POST /v1/openingbook.question                 JSON
     POST /v1/openingbook.status                   JSON
   pile
     POST /v1/pile.state                           JSON
     POST /v1/pile.toggle                          JSON
   players
     POST /v1/players.alias.list                   JSON
     POST /v1/players.alias.remove                 JSON
     POST /v1/players.alias.set                    JSON
     POST /v1/players.alias.suggest                JSON
     POST /v1/players.main.clear                   JSON
     POST /v1/players.main.get                     JSON
     POST /v1/players.main.plan                    JSON
     POST /v1/players.main.set                     JSON
     POST /v1/players.matchIds                     JSON
   positions
     POST /v1/positions.arkId                      JSON
     POST /v1/positions.count                      JSON
     POST /v1/positions.delete                     JSON
     POST /v1/positions.derivedFrom                JSON
     POST /v1/positions.drawing                    JSON
     POST /v1/positions.epc                        JSON
     POST /v1/positions.exists                     JSON
     POST /v1/positions.explain                    JSON
     POST /v1/positions.fromArkID                  JSON
     POST /v1/positions.fromImage                  custom
     POST /v1/positions.fromOGID                   JSON
     POST /v1/positions.fromXGID                   JSON
     POST /v1/positions.fromXGP                    JSON
     POST /v1/positions.gnubgId                    JSON
     POST /v1/positions.indexOf                    JSON
     POST /v1/positions.legalMoves                 JSON
     POST /v1/positions.list                       NDJSON
     POST /v1/positions.listFields                 JSON
     POST /v1/positions.listIds                    JSON
     POST /v1/positions.load                       JSON
     POST /v1/positions.loadByIds                  JSON
     POST /v1/positions.parseText                  JSON
     POST /v1/positions.publicId                   JSON
     POST /v1/positions.reclassifyPhases           JSON
     POST /v1/positions.repairCrawford             JSON
     POST /v1/positions.save                       JSON  (Idempotency-Key)
     POST /v1/positions.setDerivedFrom             JSON
     POST /v1/positions.setDrawing                 JSON
     POST /v1/positions.setIndividuallyImported    JSON
     POST /v1/positions.setPublicId                JSON
     POST /v1/positions.setSourceMoverSide         JSON
     POST /v1/positions.sheet                      JSON
     POST /v1/positions.similar                    JSON
     POST /v1/positions.sourceMoverSide            JSON
     POST /v1/positions.update                     JSON
     POST /v1/positions.variants                   JSON
   quiz
     POST /v1/quiz.gradeChecker                    JSON
     POST /v1/quiz.gradeCheckerMove                JSON
     POST /v1/quiz.gradeCube                       JSON
   rencontres
     POST /v1/rencontres.attach                    JSON  (Idempotency-Key)  (If-Match)
     POST /v1/rencontres.create                    JSON  (Idempotency-Key)
     POST /v1/rencontres.detach                    JSON  (Idempotency-Key)  (If-Match)
     POST /v1/rencontres.get                       JSON  (ETag)
     POST /v1/rencontres.list                      JSON  (ETag)
     POST /v1/rencontres.pageHtml                  JSON  (ETag)
     POST /v1/rencontres.ranking                   JSON
     POST /v1/rencontres.setBreaks                 JSON  (Idempotency-Key)  (If-Match)
     POST /v1/rencontres.setEventRooms             JSON  (Idempotency-Key)  (If-Match)
     POST /v1/rencontres.setTableOutOfService      JSON  (Idempotency-Key)  (If-Match)
     POST /v1/rencontres.setTables                 JSON  (Idempotency-Key)  (If-Match)
     POST /v1/rencontres.trash                     JSON  (Idempotency-Key)  (If-Match)
     POST /v1/rencontres.update                    JSON  (Idempotency-Key)  (If-Match)
   rollout
     POST /v1/rollout.filter                       custom
     POST /v1/rollout.filter.cancel                custom
     POST /v1/rollout.list                         JSON
     POST /v1/rollout.position                     custom
   search
     POST /v1/search.count                         JSON
     POST /v1/search.countUpTo                     JSON
     POST /v1/search.find                          NDJSON
     POST /v1/search.ids                           JSON
     POST /v1/search.idsPage                       JSON
     POST /v1/search.indexOf                       JSON
     POST /v1/search.page                          JSON
     POST /v1/search.parse                         JSON
     POST /v1/search.query                         custom
   searchHistory
     POST /v1/searchHistory.deleteEntry            JSON
     POST /v1/searchHistory.list                   NDJSON
     POST /v1/searchHistory.save                   JSON
   session
     POST /v1/session.clear                        JSON
     POST /v1/session.load                         JSON
     POST /v1/session.save                         JSON
   stats
     POST /v1/stats.analysisEngines                JSON
     POST /v1/stats.biases                         JSON
     POST /v1/stats.breakdownPositionCounts        JSON
     POST /v1/stats.categories                     JSON
     POST /v1/stats.categoryPositions              JSON
     POST /v1/stats.compute                        JSON
     POST /v1/stats.dateRange                      JSON
     POST /v1/stats.headToHead                     JSON
     POST /v1/stats.matchBadges                    JSON
     POST /v1/stats.matchDecisionLosses            JSON
     POST /v1/stats.matchDetail                    JSON
     POST /v1/stats.matchIds                       JSON
     POST /v1/stats.matchMoveGrades                JSON
     POST /v1/stats.matchReview                    JSON
     POST /v1/stats.matchTextValues                JSON
     POST /v1/stats.matchTimeSummary               JSON
     POST /v1/stats.matchWinTrace                  JSON
     POST /v1/stats.playerContrast                 JSON
     POST /v1/stats.playerNames                    JSON
     POST /v1/stats.playerTable                    JSON
     POST /v1/stats.positionIdsByMatch             JSON
     POST /v1/stats.positionIdsBySelection         JSON
     POST /v1/stats.positionIdsByTournament        JSON
     POST /v1/stats.prByWindow                     JSON
     POST /v1/stats.ranking                        JSON
     POST /v1/stats.rebuildMatchStats              JSON
     POST /v1/stats.recurringErrors                JSON
     POST /v1/stats.report                         JSON
     POST /v1/stats.studyEffect                    JSON
     POST /v1/stats.studyIds                       JSON
     POST /v1/stats.studyPlan                      JSON
     POST /v1/stats.studyPlanIds                   JSON
     POST /v1/stats.studyPlanQueue                 JSON
     POST /v1/stats.summary                        JSON
     POST /v1/stats.timeErrors                     JSON
     POST /v1/stats.tournamentBadges               JSON
     POST /v1/stats.tournamentIds                  JSON
     POST /v1/stats.tournamentReview               JSON
     POST /v1/stats.tournamentReviews              JSON
     POST /v1/stats.training                       JSON
   study
     POST /v1/study.backlog                        JSON
     POST /v1/study.isStudied                      JSON
     POST /v1/study.setStudied                     JSON
   tenant
     POST /ops/tenant.purge                        custom
   tenants
     POST /v1/tenants.quota                        JSON
   tournaments
     POST /v1/tournaments.addMatch                 JSON
     POST /v1/tournaments.create                   JSON  (Idempotency-Key)
     POST /v1/tournaments.delete                   JSON
     POST /v1/tournaments.get                      JSON
     POST /v1/tournaments.list                     NDJSON
     POST /v1/tournaments.matches                  NDJSON
     POST /v1/tournaments.removeMatch              JSON
     POST /v1/tournaments.reorderMatches           JSON
     POST /v1/tournaments.setMatchByName           JSON
     POST /v1/tournaments.tournamentOf             JSON
     POST /v1/tournaments.update                   JSON
     POST /v1/tournaments.updateComment            JSON
     POST /v1/tournaments.updateOrigin             JSON
   training
     POST /v1/training.generateBearoff             custom
     POST /v1/training.generateEvaluation          custom
     POST /v1/training.missed                      JSON
     POST /v1/training.numberStats                 JSON
     POST /v1/training.save                        JSON  (Idempotency-Key)
     POST /v1/training.sessions                    JSON
   transcriptions
     POST /v1/transcriptions.abandon               JSON  (Idempotency-Key)  (If-Match)
     POST /v1/transcriptions.apply                 JSON  (Idempotency-Key)  (If-Match)
     POST /v1/transcriptions.assist                NDJSON
     POST /v1/transcriptions.candidates            JSON
     POST /v1/transcriptions.close                 JSON
     POST /v1/transcriptions.create                JSON
     POST /v1/transcriptions.editMatch             JSON
     POST /v1/transcriptions.exportMat             JSON
     POST /v1/transcriptions.finish                JSON  (Idempotency-Key)  (If-Match)
     POST /v1/transcriptions.get                   custom
     POST /v1/transcriptions.import                JSON  (Idempotency-Key)
     POST /v1/transcriptions.list                  JSON
     POST /v1/transcriptions.losses                JSON
     POST /v1/transcriptions.materialize           JSON  (Idempotency-Key)
     POST /v1/transcriptions.open                  JSON
     POST /v1/transcriptions.redo                  JSON  (Idempotency-Key)  (If-Match)
     POST /v1/transcriptions.undo                  JSON  (Idempotency-Key)  (If-Match)
   trash
     POST /v1/trash.count                          JSON
     POST /v1/trash.deleteCollection               JSON
     POST /v1/trash.deleteComment                  JSON
     POST /v1/trash.deleteMatch                    JSON
     POST /v1/trash.deletePosition                 JSON
     POST /v1/trash.discard                        JSON
     POST /v1/trash.empty                          JSON
     POST /v1/trash.list                           JSON
     POST /v1/trash.restore                        JSON
   events
     GET  /v1/events                               SSE


Idempotence
-----------

La plupart des méthodes n'ont besoin d'aucun mécanisme particulier : les
lectures sont sans effet de bord, et les écritures de ``positions.*`` sont
idempotentes dans leur effet grâce au hachage Zobrist du contenu — enregistrer
deux fois la même position renvoie la même ligne, jamais un doublon. 63 méthodes
acceptent un en-tête ``Idempotency-Key`` optionnel : celles dont deux appels
sont deux effets distincts, et ``positions.save``, dont la réponse dit si
l'appel a créé la position (``created``) et le dirait faux si elle était
rejouée après une réponse perdue. Un appel rejoué avec la même clé renvoie le
résultat de la première tentative au lieu de répéter son effet — voir la marque
« (Idempotency-Key) » dans le tableau ci-dessus. Aucune autre méthode n'a besoin ou n'accepte cet en-tête.

Lectures conditionnelles
------------------------

Les méthodes marquées « (ETag) » rendent un en-tête ``ETag``. Le renvoyer dans
``If-None-Match`` obtient une réponse ``304`` sans corps tant que rien de ce que la
méthode lit n'a changé — voir :ref:`headless_direction`.

Enregistrer et lire une analyse
-------------------------------

``analyses.save`` enregistre l'analyse telle quelle et remplace celle que la
position portait : rien de l'ancienne n'est gardé. ``analyses.merge`` la fond dans
l'analyse enregistrée, en une transaction, comme le font le bureau et la ligne de
commande : les coups candidats des deux (par notation), l'analyse du videau de
chaque moteur, l'union des coups joués, les rollouts des deux, la date de création
de l'analyse enregistrée. ``analyses.load`` rend l'analyse telle qu'enregistrée ;
avec ``withPlayed`` à ``true``, ses coups et actions de videau joués sont joints à ceux
que les matchs ont joués dans la position, et ses analyses du videau viennent XG
en tête, comme les lit le bureau. Chaque réponse d'``analyses.load`` porte l'en-tête
``X-Blunderdb-With-Played`` : un démon qui ne le rend pas ignore ``withPlayed`` et rend
l'analyse sans les coups des matchs.

``checkerAnalysis`` est la vue fusionnée des coups candidats : pour chaque coup,
l'évaluation la plus profonde. Quand plusieurs sources ont évalué la position (un
moteur à une profondeur, un rollout étant une profondeur à part), l'analyse porte
aussi ``allCheckerAnalyses`` : une entrée par source, avec son moteur
(``analysisEngine``), sa profondeur (``analysisDepth``) et ses propres coups
(``moves``), XG en tête, comme ``allCubeAnalyses`` pour le videau. Le champ est
absent quand une seule source a évalué la position : ``checkerAnalysis`` est alors
cette source, même quand ses coups portent plusieurs profondeurs (XG déroule ses
meilleurs coups et évalue les autres moins profond). Une source importée de nouveau
remplace sa propre entrée.

Quand ``allCheckerAnalyses`` est absent et que les coups de ``checkerAnalysis`` portent
plusieurs ``analysisEngine``, la position a été analysée par plusieurs moteurs sous un
schéma antérieur à 2.58.0 : chaque coup y porte l'évaluation la plus profonde, et ce
qu'a dit chaque moteur seul n'est plus connu. Aucune source n'est alors disponible, et
un nouvel import ne la reconstruit pas.

Lire les coups d'un match
-------------------------

Chaque coup que rendent ``matches.moves`` et ``matches.movesByMatch`` est jugé par
l'analyse enregistrée de sa position, sans qu'aucun moteur ne soit lancé par la
lecture. ``error_mp`` est l'équité que le coup joué a perdue, en millipoints.
``best_move``, sur un coup de pions, est le premier coup candidat de l'analyse,
dans sa notation, du point de vue du joueur au trait — celui qui a joué le coup ;
il est rendu même quand le coup joué n'est pas parmi les candidats.
``best_cube_action``, sur une action de videau, est la moins coûteuse des deux
décisions qu'avait ce joueur : ``Double`` ou ``No Double`` pour le joueur qui pouvait
doubler (trop fort pour doubler donne ``No Double``), ``Take`` ou ``Pass`` pour
celui à qui le videau a été proposé. Elle est rangée par les erreurs mêmes dont
``error_mp`` est tiré, jamais par le libellé de meilleure action que porte
l'analyse : importé, ce libellé peut contredire les équités qu'il accompagne. À
coût égal, c'est la décision jouée.

Sans analyse du type voulu, les trois champs sont absents. ``error_mp`` l'est
aussi quand le coup joué ne figure pas parmi les candidats, alors que ``best_move``
est rendu. Une position atteinte par plusieurs matchs y nomme le même meilleur coup.

Un client affiche « mieux » seulement quand ``error_mp`` est présent et non
nul ; il ne compare pas le coup joué à ``best_move`` ou ``best_cube_action`` :
deux notations d'un même coup peuvent différer, et deux coups d'égale équité
coûtent 0 l'un comme l'autre.

Repères d'une transcription
---------------------------

Un geste de ``transcriptions.apply`` peut porter l'instant de la vidéo où il est
fait, en millisecondes depuis le début du média : ``TickMS``, lu seulement quand
``HasTick`` vaut ``true`` (0 est un instant). ``enter_die`` en fait le repère du
jet (la première touche de dé compte), ``enter_play``, ``validate``, ``dance``,
``double``, ``take``, ``pass`` et ``resign`` le repère de l'action, sur une
action nouvelle seulement : une correction en place garde les repères qu'elle avait.
Le geste ``set_timecode`` pose ``TickMS`` (avec ``HasTick``) et ``RollTickMS`` (avec
``HasRollTick``) sur l'action du curseur ; une valeur négative efface le repère. Le
geste ``set_video`` attache la source vidéo nommée par ``VideoSource`` (URL http(s) ou
chemin local), une chaîne vide la détache ; ``set_header`` la pose aussi quand son
en-tête en nomme une, sans jamais l'effacer.

Le geste ``seek_cursor`` pose le curseur sur l'action de rang ``At``, la fin du
document au-delà de la dernière, sans rien écrire ni s'empiler sur la pile
d'annulation : c'est ainsi que le curseur suit une vidéo en lecture. Avec
``Shown``, l'action n'est que montrée (``annotated.shown``) : un dé, un geste
de videau ou un abandon s'écrivent au bout du document au lieu de la remplacer ;
``dance`` y est refusé, faute de jet. Tout autre geste qui la vise la choisit, ``cursor_to`` compris. Sans
``Shown``, l'action est choisie, et la saisie la corrige sur place.

``resign`` et ``forfeit`` sur un jet dont aucun ``validate`` n'a écrit le coup
sont ceux du camp qui a lancé : le jet est noté sans coup, puis l'abandon. Un
geste qui nomme l'autre camp (``Side`` avec ``HasSide``) garde le coup choisi.
``annotated.resign_side`` dit à tout instant qui abandonnerait. ``flip_side``
retourne les pas du coup avec le camp, et laisse l'action chargée : un ``double``,
un ``take`` ou un ``pass`` qui suit se pose après un coup de pions.
``flip_onward`` fait de même de l'action du curseur et de toutes les suivantes,
jusqu'à la fin de sa partie : un jet oublié ou tapé deux fois les laisse toutes au
mauvais joueur. Repères et propositions y restent.

``delete`` retire l'action du curseur ; ``delete_many`` retire d'un seul geste, donc
d'une seule annulation, les actions dont ``Slots`` donne les rangs.
``double_take_before`` écrit de même, devant le jet de rang ``At``, le double de son
joueur et la prise de l'autre, sans repère : leur ``roll_tick_ms`` dans le document est
l'instant de ce jet, qui les y tient, jamais le leur ; il est refusé là où l'action annotée ne
porte pas ``may_double``. ``resign_after_roll`` dit que le joueur du jet de rang
``At`` a abandonné sans le jouer, au niveau ``Level`` (1 simple, 2 gammon,
3 backgammon) : le jet reste sans coup, l'abandon le suit, et le reste de sa partie est
retiré, d'une seule annulation ; les parties suivantes restent.
``cube_value`` dit la valeur du videau (``Cube`` : 1, 2, 4…) à la fin de la partie dont
``At`` nomme la passe ou l'abandon, ou le double auquel la passe répond : sur une passe, la
valeur avant l'offre ; sur un abandon, celle que son niveau multiplie. La fin devient celle de
l'utilisateur ; les doubles et prises qui atteignent la valeur sont écrits en propositions
incertaines (raison ``cubeValue``), devant les derniers jets de la partie que les tours
permettent, d'une seule annulation. Retaper la valeur les remplace ; ``assist_propose`` ne
les retire ni ne les répète. Une insertion
validée au milieu du document rouvre une saisie (``annotated.entry``, ``replacing``
à ``false``) devant l'action suivante, jusqu'à la fin de la partie ou un pas du
curseur ; son champ ``turn_missing`` dit qu'il manque un tour à cet endroit.

Un double, une prise, une passe ou un abandon écrit sans instant
reçoit de même un ``roll_tick_ms`` qui le place : le milieu entre les repères des actions
qui l'entourent, l'instant du videau qu'il suit, ou le dernier repère plus une
milliseconde en fin de document. Ce n'est pas son instant : aucune durée ne s'en déduit,
et décoder à nouveau la vidéo le laisse derrière le jet qui le précédait.

Une ``decision_ms`` accompagnée de ``decision_estimated`` est une estimation : un coup
sans repère d'action, mesuré du jet au premier instant de l'action suivante.

L'état rendu porte la source dans ``header.video_source``, les repères de chaque
action dans ``roll_tick_ms`` et ``tick_ms``, et, sur chaque action annotée, les durées
``decision_ms`` et ``cube_decision_ms`` : mesurées par l'Arbitre quand elles le sont,
sinon déduites des repères. Un repère antérieur au précédent est marqué par
l'incohérence ``timecode_backwards`` et laisse inconnues les durées qui en dépendent.
