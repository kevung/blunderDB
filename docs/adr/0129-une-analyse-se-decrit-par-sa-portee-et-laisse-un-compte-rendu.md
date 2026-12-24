# ADR-0129 — Une analyse se décrit par sa portée et laisse un compte rendu

Statut : acceptée.
Précise : ADR-0013 (une évaluation comble un trou), ADR-0113 (une source par moteur), ADR-0115
(registre de tâches).
Voir aussi : ADR-0046, ADR-0068, ADR-0120, ADR-0124, ADR-0128.

## Contexte

Une analyse par lot se lançait depuis la maintenance, sur toute la bibliothèque. Finie, elle ne
menait nulle part : ni aux positions évaluées, ni aux erreurs trouvées, ni à la raison d'un refus.
L'interface, la ligne de commande et le démon rassemblaient chacun leurs positions.

## Décision

1. **Une portée (`batch.Scope`) décrit le lot** : des matchs, des tournois, des positions ou une
   recherche, un seul des quatre ; aucun, la bibliothèque entière. `batch.Gather` en tire les
   positions, seule définition pour les trois modes.
2. **Une couverture dit lesquelles évaluer** : `missing`, celles sans aucune évaluation ; `other`,
   en plus, celles qu'une autre source a évaluées et le moteur demandé non ; `stale`, celles dont
   l'entrée de ce moteur est périmée. Aucune ne remplace l'entrée d'une autre source.
3. **À côté d'une autre source, un moteur répond seul.** Là où une analyse existe, le refus de
   Grebe n'appelle pas gammonNet : le recours comble un trou, il n'ajoute pas une source que
   personne n'a demandée. Une position évaluée sous une autre table d'équité que celle du moteur
   est laissée de côté.
4. **Une portée est une définition, pas une liste** : rassemblée de nouveau après un arrêt, elle
   donne ce qui reste. Relancer une tâche, c'est relancer sa portée, sans journal.
5. **Un lot laisse un compte rendu (`batch.Record`)** : les positions évaluées, refusées par motif,
   échouées, quelle que soit la fin du lot. Chaque compte affiché ouvre ses positions.
6. **Une erreur trouvée** est une décision jouée dans un match de la bibliothèque, comptée par les
   statistiques, dont le coût atteint le seuil *Erreur* de la bibliothèque
   (`StatsStore.ErrorsAmong`), parmi les seules positions que le lot vient d'évaluer.
7. **Une analyse demandée ne chasse personne.** Elle prend place dans la file de sa bibliothèque
   devant les lots automatiques ; un lot automatique, lui, remplace le précédent.
8. **La durée annoncée vient de cette machine** : le débit du dernier lot au même moteur et au
   même niveau, pauses et attentes déduites, au-delà de 32 positions. Sans mesure, rien ne
   s'affiche. Il vit dans la configuration du poste, jamais dans la bibliothèque.

## Conséquences

- Le registre (`jobs.Info.Detail`) transporte le compte rendu sans le lire : un autre genre de
  tâche peut porter le sien.
- Portée et compte rendu vivent en mémoire, le temps que la tâche soit listée. Les reprendre après
  une fermeture demandera de les écrire ; la portée est sérialisable, le compte rendu
  n'est pas nécessaire à la reprise.
- Les identifiants d'un compte rendu ne valent que dans le fichier où le lot a tourné : une
  bibliothèque fermée ou remplacée le refuse.
