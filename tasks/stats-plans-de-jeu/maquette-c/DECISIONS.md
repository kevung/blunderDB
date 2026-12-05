# Maquette C (#1039) : choix à valider

Ouvrir `index.html` dans un navigateur : la page est autonome et ses données sont embarquées.
Un bouton en haut bascule entre la variante 1 (liste) et la variante 2 (matrice).

Données : `~/src/bench-scale/bmab-europe.db`, ouverte en lecture seule, soit 9 842 274
décisions comptées (prédicat `countedExpr`). Joueur de référence : celui qui a le plus de
matchs, anonymisé en « Joueur A » (102 522 décisions, 713 matchs, PR 5,22 ; PR de la base 6,87).
Pour régénérer : `outil_maquette.go.txt` (à placer dans `cmd/zzmaquette/main.go`), puis
`python3 genere.py base.json joueur.json index.html`.

## Ce qui est mesuré, ce qui ne l'est pas

- Phase : la valeur recalculée est égale à `game_phase` pour 9 842 274 décisions sur 9 842 274.
- Écart de pips : la valeur recalculée est égale à `|pip_diff|` pour 9 842 274 décisions sur
  9 842 274.
- Ancres et barre : lues sur le plateau. Aucune colonne stockée ne permet de les recouper.
- Précision des thèmes et des plans : reprise de l'AUDIT (§2 et §6), sur 15 positions jugées
  par catégorie. Aucun nouveau jugement n'a été fait.
- Cible PR 4,5 et échéance de 12 semaines : valeurs d'exemple saisies, marquées comme telles
  sur la page.
- Comparaison à des joueurs de niveau voisin : **non calculée**.

## Décisions

1. **Variante.** Choisir entre la liste étiquetée (V1 : structure × thème, triée par PR en jeu ;
   76 familles retenues pour le joueur A) et la matrice (V2 : structure × écart de pips ; le
   thème n'apparaît que dans un bandeau). Si les deux sont gardées, décider où va la matrice :
   Tableau de bord ou Ventilations.
2. **Grain de V1.** Garder le croisement structure × thème, ou croiser un seul axe à la fois
   (le bouton « Grouper par » montre les deux).
3. **Partition ou axes libres.** La structure est une partition qui suit un ordre fixe :
   ouverture, puis barre (la vôtre, puis celle de l'adversaire), puis ancres tenues (0, 1, ≥ 2)
   × ancres subies (0, ≥ 1), puis course et sortie. Faut-il garder cet ordre, ou laisser les
   axes se recouper comme des filtres indépendants ?
4. **Tranches de pips.** Les tranches sont en pips absolus : ≥ 20, 6-19, ±5, 6-19, ≥ 20, en
   avance ou en retard. Faut-il garder ces bornes, ou passer à des tranches en pourcentage
   du compte de pips ?
5. **Sens de « précision ».** Un critère mécanique est exact par construction. La précision ne
   peut donc masquer que les thèmes et les plans nommés. Faut-il l'afficher comme sur la page
   (badge « exact » ou « x % », calculé sur 15 positions jugées), et faut-il aussi masquer ce
   qui a trop peu d'erreurs ?
6. **Seuils de masquage.** Sur la page, une catégorie est masquée si sa précision est sous
   85 % (le critère de la piste A) ou si elle compte moins de 5 erreurs (`StudyPlanMinErrors`).
   Seul « gammon sous-estimé » (80 %) tombe sous le seuil de précision : il est masqué partout.
   Pour le joueur A, 27 familles sur 103 sont masquées : 9 de gammon et 20 de moins de
   5 erreurs, dont 2 entrent dans les deux cas. Faut-il garder ces deux seuils ?
7. **Taux « juste » ou taux « non faux ».** Un douteux compte comme juste sur la page. En ne
   comptant que les justes, blots tombe à 80 % et passif à 73 %, donc sous le seuil.
8. **Référence de l'écart.** La page compare le joueur à la base, ramenée à son propre niveau
   (PR de la base dans la catégorie × PR du joueur / PR de la base) : l'écart montre une
   faiblesse relative. Comparé à la base brute, le joueur A est meilleur partout et rien
   n'est à viser. Faut-il garder cette référence, ou calculer des joueurs de niveau voisin
   (non fait) ?
9. **Objectif.** La page affiche le PR glissant sur 10 matchs, la pente des 30 derniers matchs
   en PR par semaine, la projection à l'échéance et la ligne de cible. Les cases « Viser »
   remplissent la jauge de l'écart à combler. Faut-il garder la taille de la fenêtre (10 et
   30) et ce lien entre familles et objectif ?
10. **Plan de jeu en filtre secondaire.** Les puces de plan affichent leur précision ; contact
    est marqué « résiduel, non mesuré ». Faut-il garder contact comme filtre, ou le retirer
    puisque la structure le découpe ?
11. **« sans thème ».** 56 % des erreurs de pions n'ont aucun thème. Elles restent des lignes
    nommées par leur seule structure, et occupent les premiers rangs. Faut-il les garder ainsi,
    ou les réunir en une seule ligne ?
