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
   Un registre liste les moteurs du binaire, gammonNet en tête : c'est le défaut. Un appelant
   passe des `Settings` (moteur, niveau, élagage, candidats) et ne connaît aucun moteur.
2. **Un niveau est un nom**, jamais un nombre de plis. Il porte l'étiquette de profondeur sous
   laquelle il s'enregistre et dit s'il est assez rapide pour un geste. gammonNet nomme les siens
   « 0-ply » à « 4-ply ».
3. **Une capacité absente n'est pas une erreur** : beaver, table au choix, élagage. Un moteur à
   table fixe ne reçoit pas celle de la bibliothèque et son verdict s'enregistre avec un `met_id`
   nul, qui se lit Kazaross-XG2 (ADR-0068) : sa table doit être celle-là. C'est le cas de Grebe ;
   une autre table fixe devra être marquée. Ce que le panneau ajoute à la décision (chances avant le jet, course) est une
   interface facultative.
4. **Deux moteurs, un par source d'analyse.** Péremption et remplacement sont des méthodes de
   `engine.Identity` : un moteur ne périme et ne remplace que ses propres entrées. Le remplacement
   suit l'étiquette du verdict écrit. Une ligne dont la vue principale porte l'entrée d'un autre
   moteur n'est jamais périmée, moteur embarqué compris ; une source présente seulement dans
   `AllCheckerAnalyses` ou `AllCubeAnalyses` n'empêche pas la péremption, et le remplacement la
   garde.
5. **Une seule échelle sort de la couture** : celle de l'ADR-0019.
6. **Un seul budget de cœurs** (`ProcessCores`) et une seule place de lot par bibliothèque, quel
   que soit le moteur. Une annulation s'enveloppe dans `context.Canceled`.
7. **Un moteur est porté en Go**, ni cgo ni WASM : le démon se construit sans CGO, le binaire
   reste autosuffisant, et les mêmes bits sortent de chaque plateforme (ADR-0106).
8. **Restent sur gammonNet directement** : rollouts, Duel, transcription et son assistant, cartes
   de scores, de jets et de videau, questions d'entraînement, comparaison avec les analyses
   importées. Tous tiennent à sa recherche, pas seulement à son verdict.

## Conséquences

- Ajouter un moteur : son paquet, son adaptateur dans `analyst`, une ligne du registre, et
  son dialecte de notation (écrit-il « * » sur une frappe ?) dans `engine.EngineMarksHits` et son
  double `engineMarksHits` de `frontend/src/utils/moveNotation.js`. L'offrir à
  l'utilisateur est un travail à part : aucun écran, drapeau ni route ne propose de choix ici.
- Une étiquette de profondeur sans « -ply » est inconnue de `domain.AnalysisDepthRank` : le moteur
  qui en introduit une lui donne son rang, sinon la fusion la classe sous toutes les autres.
- Les requêtes qui gardent `analysis.met_id` ne nomment que gammonNet, seul à avoir une table au
  choix ; un second moteur qui l'aurait devrait y entrer.
- `analysttest.Fake`, moteur factice sans aucune capacité, passe par le lot, le panneau et le
  démon : il tient les appelants à n'en connaître aucun.
- Rejeté : un entier de plis commun, où un palier Smart n'a pas de valeur honnête ; une péremption
  commune aux deux moteurs, qui ferait réécrire l'un par l'autre au changement de défaut ; un
  processus externe par moteur.
