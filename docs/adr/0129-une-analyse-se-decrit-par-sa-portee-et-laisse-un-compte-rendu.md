# ADR-0129 — Une analyse se décrit par sa portée et laisse un compte rendu

Statut : acceptée.
Précise : ADR-0013 (une évaluation comble un trou), ADR-0115 (registre de tâches).
Amende : ADR-0113 (§2, la vue principale d'un verdict local) et ADR-0124 (§1, l'ordre des sources).
Voir aussi : ADR-0046, ADR-0068, ADR-0120, ADR-0124, ADR-0128.

## Contexte

Une analyse par lot se lançait depuis la maintenance, sur toute la bibliothèque. Finie, elle ne
menait nulle part : ni aux positions évaluées, ni aux erreurs trouvées, ni à la raison d'un refus.
L'interface, la ligne de commande et le démon rassemblaient chacun leurs positions.

## Décision

1. **Une portée (`batch.Scope`) décrit le lot** : des matchs, des tournois, des positions ou une
   recherche, un seul des quatre ; aucun, la bibliothèque entière. `batch.Gather` en tire les
   positions, seule définition pour les trois modes. Une portée donnée vide est refusée : un script
   dont la liste est vide balaierait tout. Un match ou un tournoi absent est dit absent, et non
   déjà analysé.
2. **Une couverture dit lesquelles évaluer** : `missing`, celles sans aucune évaluation ; `other`,
   en plus, celles qu'une autre source a évaluées et le moteur demandé non ; `stale`, celles dont
   l'entrée de ce moteur est périmée. Aucune ne remplace l'entrée d'une autre source.
3. **À côté d'une autre source, un moteur répond seul.** Là où une analyse existe, le refus de
   Grebe n'appelle pas gammonNet : le recours comble un trou, il n'ajoute pas une source que
   personne n'a demandée. **Son verdict ajoute un avis et ne prend pas la place d'un autre.** Il
   devient la source principale, celle que lisent colonnes, statistiques et recherche, là où il
   n'y en a pas ou s'il remplace la sienne ; sinon la vue principale ne bouge pas et il ne se lit
   que parmi les sources (`AllCheckerAnalyses`, `AllCubeAnalyses`). Une seule règle pour les pions
   et le videau, `engine.Identity.leads` : XG, puis GNUbg, puis le moteur en place. Elle vaut pour
   tout verdict d'un moteur embarqué : lot, Eval enregistrée, CLI, démon. Un import garde la
   sienne (ADR-0013). Une position évaluée sous une autre table d'équité que celle du moteur
   est laissée de côté.
4. **Une portée est une définition, pas une liste** : rassemblée de nouveau après un arrêt, elle
   donne ce qui reste. Relancer une tâche, c'est relancer sa portée, sans journal.
5. **Un lot laisse un compte rendu (`batch.Record`)** : les positions évaluées, refusées par motif,
   échouées, et celles que gammonNet a évaluées à la place de Grebe, quelle que soit la fin du lot.
   Chaque compte affiché ouvre ses positions ; une position supprimée depuis en sort. Un échec
   garde sa raison, et un lot où tout est refusé ou échoué ne se dit pas « Fini ».
6. **Une erreur trouvée** est une décision jouée dans un match de la bibliothèque, comptée par les
   statistiques, dont le coût atteint le seuil *Erreur* de la bibliothèque
   (`StatsStore.ErrorsAmong`), parmi les seules positions que le lot vient d'évaluer.
7. **Une analyse demandée ne chasse personne.** Elle prend place dans la file de sa bibliothèque
   devant les lots automatiques ; un lot automatique, lui, remplace le précédent.
8. **La durée annoncée vient de cette machine** : le débit du dernier lot au même moteur et au
   même niveau, pauses et attentes déduites, au-delà de 32 positions. Sans mesure, rien ne
   s'affiche. Il vit dans la configuration du poste, jamais dans la bibliothèque.

## Conséquences

- `stale` laisse de côté une entrée posée à côté d'une analyse importée, pions et videau
  (ADR-0128 §4) : la passe ne lit pas les lignes que la colonne attribue à un import.
- Le registre (`jobs.Info.Detail`) transporte le compte rendu sans le lire : un autre genre de
  tâche peut porter le sien.
- Portée et compte rendu vivent en mémoire, le temps que la tâche soit listée. Les reprendre après
  une fermeture demandera de les écrire ; la portée est sérialisable, le compte rendu
  n'est pas nécessaire à la reprise.
- Les identifiants d'un compte rendu ne valent que dans le fichier où le lot a tourné : une
  bibliothèque fermée ou remplacée le refuse. Elle se reconnaît à son ouverture
  (`database.Opening`), pas à son chemin, où un autre fichier peut avoir pris sa place.
- La fenêtre de lancement lit une portée par couverture ; une lecture que rien n'attend plus est
  annulée. Les autres sources de la bibliothèque entière ne se lisent que demandées.
- L'erreur SQLite 8714 (`IOERR_IN_PAGE`) vient de la projection du fichier `-shm`, tronqué ou
  réécrit par un programme qui n'est pas SQLite (copie, synchronisation, restauration sur une
  bibliothèque ouverte). Un lecteur SQLite, même en boucle, ne la provoque pas. L'interface le dit,
  les PRAGMA n'y changeraient rien.
