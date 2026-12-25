# ADR-0132 — Une évaluation visible répond tout de suite, puis s'affine

Statut : acceptée.
Précise : ADR-0013 (une évaluation comble un trou), ADR-0128 (couture des moteurs).
Voir aussi : ADR-0093 (priorités), ADR-0120 (partage des cœurs).

## Contexte

Une décision au niveau choisi prend de quelques dizaines de millisecondes à plusieurs secondes,
quand elle remplit une table de sortie. Attendre devant un plateau vide est inutile : le réseau
seul classe déjà les coups. Mais un chiffre qui change sous les yeux ne doit ni passer pour
définitif, ni défaire ce que l'utilisateur a déjà décidé.

## Décision

1. **Une évaluation affichée donne d'abord une réponse instantanée, puis celle du niveau choisi**
   (`analyst.Refine`, `analyst.Progression`). Le niveau instantané est le réseau nu, sur tous les
   coups légaux ou sur le videau : ni recherche, ni table de sortie exacte.
2. **Elle s'annule dès que la position change**, sur le créneau unique des recherches
   interactives. Après l'annulation, plus rien n'est émis.
3. **Le niveau est toujours affiché avec le chiffre**, et chaque étape dit si une autre suit
   (`Step.Provisional`).
4. **Une étape provisoire n'est jamais enregistrée.** `Analyze` refuse le niveau instantané, un
   lot ne le propose pas, et enregistrer le plateau tant que lui seul a répondu n'écrit pas
   d'évaluation (`EvaluationProvisional`).
5. **Un affinage ne modifie ni un coup validé ni une note déjà donnée.** Il change des chiffres et
   leur ordre, jamais un choix de l'utilisateur.
6. **Restent hors du principe** les lots, les données enregistrées, les statistiques et la vérité
   d'un exercice : un seul niveau, fixé d'avance.

## Conséquences

- Le videau instantané double plus volontiers qu'une recherche : c'est une raison de plus de
  montrer le niveau.
- Un refus de la position termine l'évaluation avant toute étape, puisque tous les niveaux la
  lisent de la même façon.
- Rejeté : enregistrer l'étape provisoire et la remplacer ensuite. Une fermeture entre les deux
  laisserait un 0-ply dans les statistiques.
