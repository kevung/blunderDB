# ADR-0131 — Une analyse interrompue se propose à la reprise, depuis un fichier du poste

Statut : acceptée.
Précise : ADR-0129 (portée d'une analyse), ADR-0115 (registre de tâches), ADR-0093 (priorités).
Voir aussi : ADR-0007 (rien n'est enregistré côté destinataire).

## Contexte

Fermer l'application arrête un lot. Ce qu'il a écrit reste, mais ce qu'il visait est perdu : il
faut se rappeler la portée, le moteur et le niveau. Une analyse mise en pause gardait de son côté
la bibliothèque et bloquait celles qui attendaient.

## Décision

1. **Une analyse demandée se note au lancement et s'efface à la fin**, annulation comprise. Il ne
   reste que celles que la fermeture, ou un arrêt brutal, a interrompues ; elles se proposent, elles
   ne repartent jamais seules. Une note appartient à son analyse tant qu'elle tourne, et ne se
   propose pas ; reprendre rend la même note à la nouvelle analyse, sans en écrire une seconde.
2. **Elle se note sur le poste** (un fichier par analyse dans `analyses/`, à côté de la
   configuration), et non dans la bibliothèque : une base transmise dirait ce que son lecteur a
   calculé, et une base en lecture seule ne pourrait rien noter. Un fichier par analyse, pour que
   deux instances n'aient jamais à récrire ce que l'autre a noté ; un fichier abîmé ou d'un autre
   format est ignoré et laissé en place. Le dossier garde 32 analyses lisibles au plus.
3. **On garde la définition, pas la liste** : portée, couverture, moteur, niveau. Reprendre,
   c'est rassembler de nouveau, donc ne trouver que ce qui manque encore. Aucun nom de joueur n'y
   figure : celui d'un match ou d'un tournoi se relit dans la bibliothèque. Quand la fermeture
   arrête une analyse, la note reçoit en plus son compte rendu (les identifiants par issue) et le
   nombre de positions restantes : la reprise rend compte de l'ensemble et l'offre dit ce qui
   reste. Ce compte rendu ne décide pas de ce qui est évalué. Après un arrêt brutal, il manque.
4. **Une entrée appartient à une bibliothèque, pas à un chemin.** Elle porte l'identifiant et
   l'UUID de la position et du match les plus récents. Un identifiant ne
   sert jamais deux fois : un fichier qui a ces deux objets à leur place, ou dont le journal dit
   qu'ils ont été supprimés, descend de la bibliothèque du lancement. Une bibliothèque refaite au
   même endroit ou une copie plus ancienne, même enrichie depuis, ne se voit rien proposer. L'entrée
   porte aussi une empreinte de l'UUID derrière chaque identifiant de la portée, relue avant toute
   proposition et toute écriture ; un seul qui désigne autre chose fait refuser. Tout se lit par
   clé primaire, sans décoder une position : 4000 matchs coûtent une vingtaine de millisecondes, et
   la fermeture interrompt la lecture.
5. **Une reprise travaille sur ce qui existe encore de sa portée** (`AnalysisRun.Resumed`), et ne
   se propose plus quand il n'en reste rien. Partout ailleurs, à l'écran, à la ligne de commande et
   au démon, un identifiant absent fait tout refuser et tous les absents sont nommés : une faute de
   frappe ne se lit pas comme une position déjà analysée.
6. **Une tâche préemptible en pause rend la bibliothèque** à qui attend, puis reprend sa place dans
   la file. Un lot de rollouts, qui ne se rend pas entre deux positions, la garde : la rendre
   perdrait les parties de la position en cours.
7. **La durée se compte par nature de position** (contact ou course, pions ou videau) : le débit
   est mesuré et retenu par nature, et la durée d'une portée suit sa composition.
8. **Un jet sans coup légal n'est pas une position sans analyse** (`batch.Unanalysed`). Il n'y a
   rien à y décider ; compté, il revenait à chaque lot et le compte n'atteignait jamais zéro.

## Conséquences

- La reprise ne suit pas la bibliothèque sur un autre poste.
- Dans le doute, rien n'est proposé : une analyse arrêtée pendant que son empreinte se lit n'est
  pas notée.
- Une copie faite après le dernier import, puis remise en place, garde l'offre : les identifiants y
  désignent les mêmes objets, et ce qui manque se rassemble de nouveau.
- Compter les positions sans analyse les décode : c'est le prix du point 8. Le démon
  (`analyses.queueStatus`), interrogé en boucle, garde le compte SQL, qui comprend ces jets.
