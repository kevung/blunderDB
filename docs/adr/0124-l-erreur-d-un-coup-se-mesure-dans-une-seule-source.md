# L'erreur d'un coup de pions se mesure dans une seule source

Statut : acceptée.
Amende l'ADR-0113 : la vue fusionnée reste celle qu'il décrit, mais elle n'est plus lue pour
noter un coup ; et son §3 (fusion sans condition, source absente ajoutée) ne vaut plus sur une
vue multi-moteurs sans sources (§5 ci-dessous). L'ADR-0046 (seuils erreur/blunder) s'applique désormais à l'erreur définie ici.

## Contexte

La vue fusionnée d'une analyse de pions (`CheckerAnalysis`, `engine.MergeCheckerMoves`) garde,
pour chaque coup, l'évaluation la plus profonde, tous moteurs confondus, puis mesure chaque
erreur depuis son premier élément. L'erreur d'un coup y peut soustraire une équité gammonNet
à une équité XG : les biais propres à chaque moteur (réseau, table d'équités, gammons)
deviennent une « erreur » du joueur. Le videau n'a pas ce défaut : une analyse par moteur,
erreur calculée dans chacune.

La mesure sur une base réelle (`tasks/erreur-meme-moteur/MESURE.md`) : 192 positions sur
64 363 gardent plusieurs sources, toutes XG + gammonNet 2-ply ; 49 de leurs 192 coups joués
changent d'erreur (de −218 à +58 mp), 11 changent de catégorie à 20/80. Dans 47 cas sur 49 la
cause est la comparaison des **profondeurs de deux moteurs** : XG évalue ses candidats faibles
en « 1-ply », `AnalysisDepthRank` place le « 2-ply » de gammonNet au-dessus, et la fusion garde
l'équité gammonNet face au meilleur coup XG. Un 2-ply gammonNet n'est pas plus profond qu'un
1-ply XG : les libellés de deux moteurs ne se comparent pas. Aucun test ne rougit : la règle
est silencieuse, les chiffres changent.

## Décision

1. **Source de référence** d'une position : la première de `AllCheckerAnalyses` dans l'ordre
   de `engine.SortCheckerSources` (XG, puis GNUbg, puis les autres dans l'ordre où ils sont
   venus, ADR-0129 §3 ; la plus profonde d'abord dans un moteur). Sans sources conservées, la vue est sa propre source, lue telle quelle :
   les erreurs qu'une source unique a écrites ne sont pas recalculées.
2. **L'erreur d'un coup joué** est meilleur − équité **dans la source de référence seule**,
   telle qu'elle y a été écrite : mesurée avant l'arrondi des équités au millième, elle n'est pas
   refaite depuis les équités arrondies, qui la décaleraient d'un millième. Une source est donc
   classée quand elle arrive, avant d'être arrondie, et relue telle quelle ; seule une source
   qui ne porte pas les erreurs de son premier coup est classée à la lecture
   (`RankCheckerMovesDepthFirst`). Deux coups ex æquo au millième sont donc classés sur leur
   équité non arrondie, celle de la source à son arrivée. Une autre source n'y change rien, qu'elle vienne avant ou
   après. Une seule fonction la
   choisit, `engine.ScoringCheckerMoves` ; tout ce qui note un coup la lit :
   `best_move_equity_error`, `move.decision_error_mp`, les statistiques de match, les notes de
   la transcription, le filtre `E>x`, `--error-min` de la CLI, le quiz, l'explication d'une
   erreur, les feuilles imprimées, la carte Anki, et les seuils de l'ADR-0046. Elle choisit la
   source par le plateau que le coup laisse depuis sa position, quand celle-ci est connue :
   « 13/10 10/7* » est le « 13/7* » d'une analyse. Le coût des options de la décision
   (difficulté, ADR-0076) et le meilleur coup affiché à côté de l'erreur (transcription,
   relevé, fiche imprimée) viennent de cette même source : la marque « évitable » compare deux
   chiffres d'un seul moteur. La marge d'une position (filtre `mg`) se lit dans la source de
   référence (`engine.ReferenceCheckerMoves`), comme le coup forcé (`is_forced`), qui décide si
   la décision compte au PR.
3. **Coup joué absent de la référence** : la première autre source, dans le même ordre, qui l'a
   évalué ; l'erreur est alors calculée entièrement dans celle-ci. Aucune : le coup n'est pas
   noté. Jamais d'erreur entre deux sources.
4. **La vue fusionnée reste un affichage** et n'est plus lue pour noter. `AnalysisDepthRank`
   y compare encore des libellés de moteurs différents pour choisir l'évaluation montrée ;
   cette comparaison ne produit plus aucune erreur.
5. **Vue fusionnée multi-moteurs sans sources** (écrite avant 2.58.0) : laissée telle quelle,
   faute de pouvoir reconstituer ce que chaque moteur a dit ; aucune n'a été mesurée. Le
   verdict d'un moteur embarqué n'y entre pas (`engine.MixesEngines`) : il ne pourrait se
   ranger que parmi les coups où se mesurent les erreurs. Un lot la compte refusée, mais ne
   l'annonce pas parmi les positions à analyser : aucun lancement ne la change.
   La même garde vaut pour toute fusion, quel que soit le moteur — analyse enregistrée ou
   collée (`storage.MergeSavedAnalysis`), import (`mergeAnalysis`, `deepenAnalysis` du paquet
   `ingest`), par `engine.KeepsMixedView` : ses coups remplaceraient une
   évaluation importée ou se rangeraient parmi celles où se mesurent les erreurs. Le cube, les
   coups joués et les rollouts qu'elle apporte s'y ajoutent. Une vue n'est mêlée que si deux
   moteurs y figurent : des étiquettes qui ne diffèrent que par la casse ou la version, et un
   coup sans étiquette à côté de ceux de XG (à toute version), sont un seul moteur.
6. **Recalcul** : le schéma 2.64.0 ne change aucune table. Son pas SQLite décode les analyses
   de pions et ne réécrit que celles qui gardent plusieurs sources : `best_move_equity_error`,
   les coups joués, et les `match_stats` des matchs dont un coup a changé. PostgreSQL fait le
   même travail en différé (migration 081, `Storage.BackfillDeferred`) : une page par
   transaction liée à son locataire, un curseur qui avance dans cette transaction, la clé
   `checker_sources_rescored` à la fin ; le démarrage du démon n'attend pas. Chaque écriture
   nomme le blob lu : une analyse réécrite entre la lecture et l'écriture est laissée, ses
   coups aussi. Le journal de
   synchronisation est muet pendant le recalcul : il ne date aucun objet.
7. **Plancher de lecteur 2.64.0** (`domain.CheckerScoringReaderVersion`) pour une base qui
   garde des sources par moteur : posé par le pas 2.64.0 lui-même et par toute écriture d'une
   telle analyse (`RaiseReaderFloorForAnalysis`). Sur SQLite, le pas le pose dès qu'il trouve
   une telle analyse. Sur PostgreSQL, la migration 081 le pose sans attendre la passe différée
   dès que le plancher stocké atteint 2.58.0 (celui des sources par moteur) : un démon
   2.58-2.63 encore en service pendant un déploiement progressif ne note plus rien. Une base
   à 2.58.0 ou plus pour une autre raison est relevée aussi : un binaire ancien refusé, jamais
   une erreur fausse. Un binaire de 2.58 à 2.63 lit ces analyses mais en
   noterait les coups d'un moteur à l'autre, et rien ne les noterait de nouveau. Une base sans
   sources reste lisible dès 2.50.

## Conséquences

- Sur la base mesurée, 49 coups changent d'erreur, tous dans un même match ; la somme des
  erreurs des 192 coups joués à ces positions passe de 3 830 à 3 153 mp.
- Le meilleur coup affiché par la liste fusionnée du panneau d'analyse peut différer de celui
  qui note le coup ; la bande « plusieurs moteurs » montre déjà le meilleur coup de chaque
  moteur.
- Le filtre `E>x` et les notes de la transcription recherchent le coup joué par le plateau
  qu'il laisse, comme la colonne stockée : ils ne peuvent plus diverger de celle-ci.
- Les colonnes de chances (`player1_win_rate`…) restent lues sur la vue fusionnée : elles ne
  notent rien.

## Rejeté

- **Corriger la seule comparaison de profondeurs dans la fusion** : la vue mêlerait encore des
  équités de moteurs différents dès qu'un coup n'est évalué que par l'un d'eux.
- **Rejouer la dérivation complète** (`recountDecisions`, `finishRederivedColumns`) : elle
  décode et compare toutes les analyses pour un changement qui n'en touche que quelques-unes,
  et supprime toutes les `match_stats`.
