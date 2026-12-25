# ADR-0128 — Un moteur d'analyse se choisit par une couture unique

Statut : acceptée.
Précise : ADR-0013 (une évaluation comble un trou), ADR-0113 (une source par moteur).
Voir aussi : ADR-0019, ADR-0068, ADR-0093, ADR-0106, ADR-0120.

## Contexte

gammonNet était appelé en dur partout où une position s'évalue. Un second moteur, Grebe, doit
s'y brancher avec un usage interchangeable. Il diffère de gammonNet : son réseau et sa recherche
sont les siens, ses niveaux ont un nom (Quick, Smart) et non un nombre de plis, il ne connaît pas
le beaver et a sa propre table d'équité de match.

## Décision

1. **Une couture : `engine/analyst`.** `Engine` (identité, capacités, niveaux, fabrique) et
   `Evaluator` (évaluer une position, évaluer des coups nommés, lier à un contexte, temps prêté).
   Un registre liste les moteurs du binaire, le moteur par défaut en tête. Un appelant
   passe des `Settings` (moteur, niveau, élagage, candidats) et ne connaît aucun moteur.
2. **Un niveau est un nom**, jamais un nombre de plis. Il porte l'étiquette de profondeur sous
   laquelle il s'enregistre et dit s'il est assez rapide pour un geste. gammonNet nomme les siens
   « 0-ply » à « 4-ply ».
3. **Une capacité absente se refuse là où elle changerait la réponse**, jamais approchée en
   silence. Sans beaver, une décision d'argent où l'adversaire en ferait un est refusée ; sans
   table au choix, un score de match sous une autre table l'est aussi, position par position :
   l'argent reste évalué ; un niveau, un nombre de plis ou un élagage que le moteur n'a pas est une
   erreur (`Choice.Choose`, seule lecture d'un choix pour les trois modes). Le verdict d'un moteur
   à table fixe s'enregistre avec un `met_id` nul, qui se lit Kazaross-XG2 (ADR-0068) : sa table
   doit être celle-là. C'est le cas de Grebe ; une autre table fixe devra être marquée. La ligne « avant le jet » du
   panneau et la course se lisent sur le verdict du même moteur sans les dés (`PreRoller`,
   `RaceOf`).
4. **Deux moteurs, un par source d'analyse.** Péremption et remplacement sont des méthodes de
   `engine.Identity` : un moteur ne périme et ne remplace que ses propres entrées. Le remplacement
   suit l'étiquette du verdict écrit. Une ligne dont la vue principale porte une analyse importée
   n'est jamais périmée ; l'entrée d'un autre moteur embarqué ne l'empêche pas de l'être, où
   qu'elle se tienne. Une source présente seulement dans `AllCheckerAnalyses` ou
   `AllCubeAnalyses` n'empêche pas la péremption, et le remplacement la garde. Le préfiltre lit
   les lignes de tous les moteurs embarqués, la colonne n'en nommant qu'un. Un lot ne comble
   toujours qu'un trou (ADR-0013) : seul l'enregistrement d'un verdict affiché ajoute un moteur à
   côté de l'autre, si la même table a servi aux deux. `met_id` suit le moteur que nomment les
   colonnes de la ligne.
5. **Une seule échelle sort de la couture** : celle de l'ADR-0019.
6. **Un seul budget de cœurs** (`ProcessCores`) et une seule place de lot par bibliothèque, quel
   que soit le moteur. Une annulation s'enveloppe dans `context.Canceled`.
7. **Un moteur est porté en Go**, ni cgo ni WASM : le démon se construit sans CGO, le binaire
   reste autosuffisant, et les mêmes bits sortent de chaque plateforme (ADR-0106).
8. **Grebe est le moteur par défaut**, Quick (1-ply) à l'écran et Smart (2-ply) pour un lot. En
   match, ses coups sont au moins aussi proches d'XG Roller++ que ceux de gammonNet 2-ply et son
   videau quatre fois plus. `analyst.Default` et `Choice.Choose` en sont la seule définition, pour
   les trois modes. « Par défaut » et « gammonNet » sont deux notions :
   - une demande sans moteur qui nomme ce que seul gammonNet possède (un nombre de plis, un
     élagage, 0, 3 ou 4-ply) est une demande à gammonNet ;
   - une étiquette absente ou inconnue désigne gammonNet (`Author`), quel que soit le défaut ;
   - un réglage déjà choisi est conservé : une profondeur gammonNet enregistrée sans nom de moteur
     est un choix de gammonNet, son absence dit que rien n'a été choisi.
9. **Un refus de Grebe va à gammonNet quand personne n'a choisi Grebe, et seulement alors.**
   `Settings.Unchosen`, que pose `Choice.Choose`, le dit ; `Settings.NewEvaluator` en est la
   seule application, donc la même pour l'écran, les lots, l'import, le Duel, la CLI, le démon et
   MCP. L'analyse porte le nom, la table et la profondeur de gammonNet (2-ply), et le bilan compte ces
   positions à part (`recourse`). Un moteur choisi répond seul : le refus est compté par motif
   (`Refusals`) et son texte nomme gammonNet.
   - Une passe se termine : le verdict de gammonNet retire l'entrée périmée du moteur demandé
     (`Supersede`), une entrée à un score de match n'est pas périmée sous une table que son moteur
     ne prend pas, et un refus n'est ni recalculé ni recompté par motif tant que le processus vit
     (`RefusalMemo`). Une nouvelle commande CLI, elle, réexamine ce qu'un moteur choisi refuse.
   - Un joueur qui ne peut pas doubler n'est pas un refus : la position reçoit ses chances et son
     équité, moyenne des 21 jets du même moteur, et aucun double.
   - La table de Grebe se prolonge comme celle de gammonNet (Zadeh au-delà de 25 points). Reste
     refusé un score si déséquilibré que l'échelle normalisée s'y confond en float32.
   - Pour un appelant du démon qui ne nomme pas de moteur, `analyzeMissing`, `sweepStale` et
     `evaluate` passent de gammonNet à Grebe ; `sweepStale` laisse les entrées de gammonNet ;
     `level` seul choisit le premier moteur qui a ce niveau. Restent des 400 : un niveau, un
     nombre de plis ou un élagage que le moteur nommé n'a pas, et, pour `evaluate`, une position
     que le moteur nommé, ou les deux, refusent. Une table d'équité n'en est plus un pour un lot.
10. **Restent sur gammonNet directement** : Duel, transcription et son assistant, cartes
   de scores, de jets et de videau, questions d'entraînement, comparaison avec les analyses
   importées. Tous tiennent à sa recherche, pas seulement à son verdict. Les rollouts ont leur
   propre couture, plus étroite (`rollout.player`, ADR-0060 §9).

## Conséquences

- Ajouter un moteur : son paquet, son adaptateur dans `analyst`, une ligne du registre, et
  son dialecte de notation (écrit-il « * » sur une frappe ?) dans `engine.EngineMarksHits` et son
  double `engineMarksHits` de `frontend/src/utils/moveNotation.js`.
  La ligne de commande, les routes et l'interface le proposent alors d'elles-mêmes ; un palier de
  plus à un moteur ne demande que son nom dans `Levels` et son rang (ci-dessous).
- **Un niveau s'affiche par sa profondeur, s'enregistre sous son nom.** Un joueur choisit une
  profondeur : « 1-ply (Quick) » et « 2-ply (Smart) » dans un menu, « Grebe 2-ply » pour désigner
  une analyse. L'étiquette en base et l'identité du moteur ne changent pas. La règle est dans
  `domain.AnalysisDepthText` et son double `frontend/src/utils/depthLabel.js` ; la profondeur
  affichée est aussi un synonyme du niveau pour la CLI et le démon.
- Sans niveau donné, un moteur autre que gammonNet prend son plus rapide à l'écran et son plus
  fort pour un lot (`Choice.Batch`), dans les trois modes.
- **Un lot évalue tout coup joué** (`Analyze`), au-delà des candidats demandés et du filtre du
  moteur : une décision sans équité sort des statistiques sans avertir.
- Une ligne que deux moteurs partagent n'est périmée que sous la table qui l'a évaluée
  (`batch.StaleAnalysisIDs`) : une vue ne classe pas des équités de deux tables.
- Le premier chiffre d'un geste est toujours celui de gammonNet 0-ply, seul niveau `Instant` : le
  moteur d'affichage le remplace au repos, sous son nom, et s'annule. Cartes de scores et de jets,
  transcription et entraînement restent à gammonNet.
- Une étiquette de profondeur sans « -ply » est inconnue de `domain.AnalysisDepthRank` : le moteur
  qui en introduit une lui donne son rang, sinon la fusion la classe sous toutes les autres.
  Quick et Smart valent 1 et 2 plis.
- Les requêtes qui gardent `analysis.met_id` ne nomment que gammonNet, seul à avoir une table au
  choix ; un second moteur qui l'aurait devrait y entrer.
- `analysttest.Fake`, moteur factice sans aucune capacité, passe par le lot, le panneau et le
  démon : il tient les appelants à n'en connaître aucun.
- Rejeté : un entier de plis commun, où un palier Smart n'a pas de valeur honnête ; une péremption
  commune aux deux moteurs, qui ferait réécrire l'un par l'autre au changement de défaut ; un
  processus externe par moteur.
