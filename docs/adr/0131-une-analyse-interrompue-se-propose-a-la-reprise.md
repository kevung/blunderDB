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
   ne repartent jamais seules.
2. **Elle se note dans un fichier du poste** (`analyses.json`, à côté de la configuration), et non
   dans la bibliothèque : une base transmise dirait ce que son lecteur a calculé, et une base en
   lecture seule ne pourrait rien noter. Le fichier garde 32 entrées au plus.
3. **On garde la définition, pas la liste** : portée, couverture, moteur, niveau. Reprendre,
   c'est rassembler de nouveau, donc ne trouver que ce qui manque encore.
4. **Une entrée appartient à une bibliothèque, pas à un chemin.** Elle porte une empreinte ; un
   autre fichier au même endroit ne se voit rien proposer, et la reprise la vérifie encore.
5. **Une tâche préemptible en pause rend la bibliothèque** à qui attend, puis reprend sa place dans
   la file. Un lot de rollouts, qui ne se rend pas entre deux positions, la garde : la rendre
   perdrait les parties de la position en cours.
6. **La durée se compte par nature de position** (contact ou course, pions ou videau) : le débit
   est mesuré et retenu par nature, et la durée d'une portée suit sa composition.
7. **Un jet sans coup légal n'est pas une position sans analyse** (`batch.Unanalysed`). Il n'y a
   rien à y décider ; compté, il revenait à chaque lot et le compte n'atteignait jamais zéro.

## Conséquences

- La reprise ne suit pas la bibliothèque sur un autre poste.
- Compter les positions sans analyse les décode : c'est le prix du point 7. Le démon
  (`analyses.queueStatus`), interrogé en boucle, garde le compte SQL, qui comprend ces jets.
