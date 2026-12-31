.. _cmd_mode:

Liste des commandes
===================

La ligne de commande, située dans la barre d'état, s'ouvre en appuyant sur la
touche *ESPACE*. Lors de la saisie d'une commande, une liste de suggestions
apparaît automatiquement : la touche *TAB* (ou *MAJ-TAB*) parcourt les
propositions et complète la commande, tandis que *ÉCHAP* referme la liste (un
second *ÉCHAP* ferme la ligne de commande). Les touches *HAUT* et *BAS* restent
réservées à l'historique des commandes.

.. _cmd_global:

Opérations globales
-------------------

.. csv-table::
   :header: "Commande", "Action"
   :widths: 10, 40
   :align: center

   "new, ne, n", "Crée une nouvelle base de données."
   "open, op, o", "Ouvre une base de données existante."
   "open_group, og", "Ouvre une base de données dans un nouveau groupe d'onglets, la base courante restant ouverte dans le sien (voir :ref:`groupes_bibliotheques`)."
   "import_db, idb", "Fusionne une autre base de données dans celle-ci : affiche le panneau Autres bases et y lance *De : Fichier…* (voir :ref:`guide_fusionner_base`)."
   "import_archive, iar", "Importe une archive papier de matchs : la page HTML exportée, ou des scans et des photos de ses feuilles (voir :ref:`panneau_matchs`)."
   "import_document, idoc", "Ouvre l'assistant d'import de document : un PDF, une image de page ou un relevé, les défauts et le sens de jeu confirmés une fois, les entrées à vérifier, puis l'import dans une collection (voir :ref:`assistant_import_document`)."
   "export_db, edb", "Exporte vers une nouvelle base de données : affiche le panneau Autres bases et y lance *Vers : Fichier…*, qui exporte ce que la barre d'échange a choisi."
   "quit, q", "Ferme blunderDB."
   "help, he, h", "Ouvre l'aide de blunderDB."
   "meta", "Affiche les métadonnées de la base de données."
   "eval, epc", "Ouvre le panneau Eval (Effective Pip Count, probabilité de gain et verdict de videau en bearoff). ``epc`` est l'ancien nom de ce panneau, conservé."
   "transcribe, tr", "Ouvre le panneau Transcription : les brouillons de matchs en cours de saisie, et de quoi en commencer un."
   "direct", "Ouvre le panneau Tournois pour diriger un tournoi, et le referme. Quand une direction y est ouverte, la zone principale montre le tournoi à la place du plateau ; tout autre onglet ramène le plateau."
   "reference, ref", "Affiche/cache le panneau Données de référence : MET, points de prise, valeurs du gammon, vue agrégée et nombres de Neil (voir :ref:`panneau_reference`)."
   "met", "Ouvre le panneau Données de référence sur la table d'équité de match Kazaross-XG2."
   "sm, cm", "Ouvre la vue Scores du panneau Eval : la décision de la position courante à tous les scores d'un match de 3 à 15 points (voir :ref:`eval_cartes`). ``cm`` est l'ancien nom de la matrice du videau, conservé."
   "jets", "Ouvre la vue Jets du panneau Eval : le meilleur coup et l'équité des 21 jets de la position, et leurs réponses (voir :ref:`eval_cartes`)."
   "tags", "Ouvre le vocabulaire de tags : les tags utilisés dans cette base, avec le nombre de positions, cliquables pour lancer la recherche."
   "log", "Ouvre le journal d'activité : les deux cents dernières lignes du fichier de journal, avec de quoi les copier pour les joindre à un rapport, ou ouvrir le dossier qui les contient."
   "train", "Ouvre le panneau Entraînement. Avec un argument, ouvre et démarre : ``train scores`` (la fiche de score d'un score tiré au sort ; ``train tp`` et ``train takepoint`` sont des synonymes), ``train pips`` (le compte de pions des deux camps ; ``train pip`` est un synonyme), ``train bearoff`` (l'EPC des deux camps sur une position engendrée ; ``train epc`` est un synonyme), ``train evaluation`` (les chances de gain et l'action de videau d'une position engendrée, en partie d'argent), ``train decision`` (une décision analysée de la liste parcourue : le coup se joue sur le plateau, l'action de videau se choisit dans le panneau ; ``train quiz`` est un synonyme), ``train opening`` (le coup d'ouverture ou la réponse d'une partie à un score, selon le jet mémorisé au lanceur, joué sur le plateau et jugé contre le livre d'ouverture ; ``train ouverture`` et ``train book`` sont des synonymes)."
   "duel", "Ouvre le panneau Duel : un match contre le Bot, arbitré par blunderDB (voir :ref:`panneau_duel`)."
   "tp2, tp2_live, tp2_last, tp4, tp4_live, tp4_last", "Ouvre le panneau Données de référence sur l'onglet Points de prise, qui réunit les tables des videaux 2 et 4, en course longue et en dernier lancer : ces six commandes ouvrent le même onglet."
   "gv1, gv2, gv4", "Ouvre le panneau Données de référence sur l'onglet Valeurs du gammon, qui réunit les tables des videaux 1, 2 et 4 : ces trois commandes ouvrent le même onglet."

.. _cmd_positions:

Positions et navigation
-----------------------

.. csv-table::
   :header: "Commande", "Action"
   :widths: 10, 20
   :align: center

   "import, i", "Importe une ou plusieurs positions/matchs par fichier (xg, xgp, sgf, mat, txt, bgf). Avec un argument — ``import XGID=…``, ``import OGID=…`` ou ``import ArkID=…`` — lit l'identifiant plutôt que d'ouvrir un sélecteur de fichiers, pour le cas où il arrive d'un message, d'un forum ou d'un script."
   "arkid", "Copie l'ArkID de la position affichée. ``arkid ?`` ou ``help arkid`` ouvre la :ref:`fiche ArkID <fiche_arkid>`."
   "delete, del, d", "Supprime la position courante (confirmation demandée) ; la suppression passe par la corbeille et reste annulable trente jours."
   "jobs, calculs", "Ouvre le panneau Calculs : les tâches de fond en cours, en attente et terminées de toutes les bibliothèques."
   "trash", "Ouvre la corbeille : ce qui a été supprimé, avec de quoi le restaurer."
   "resume", "Liste les imports que rien n'a terminé (arrêt de l'application) et reprend celui qu'on choisit, en désignant à nouveau le dossier ou les fichiers."
   "[number]", "Aller à la position d'indice indiqué."
   "[number]%", "Aller à ce pourcentage de la liste : ``0%`` la première position, ``50%`` le milieu, ``100%`` la dernière."
   "analyze, an", "Ouvre le lancement d'une analyse sur ce qui est parcouru : le résultat de la recherche, la collection, le match ou la bibliothèque."
   "grid, gr", "Ouvre la planche-contact : la liste parcourue en grille de mini-plateaux, une page de vingt-quatre à la fois ; choisir une vignette ouvre sa position."
   "list, l", "Afficher l'analyse de la position courante."
   "comment, co", "Afficher/écrire des commentaires."
   "rollout, ro [fast|standard]", "Lance le rollout de la position courante (réglage choisi dans l'onglet Moteurs de la configuration, ou le préréglage nommé) et ouvre le panneau Analyse. ``ro search [fast|standard]`` le lance sur la liste affichée, après confirmation avec le total ; ``ro stop`` arrête le rollout en cours. ``rapide`` est un synonyme de ``fast`` et ``recherche`` de ``search``."
   "history, hi", "Ouvrir le panneau de recherche (l'historique de recherche se trouve dans son onglet *Historique*)."
   "stats, st", "Afficher/masquer le panneau de statistiques."
   "match, ma", "Afficher/cacher le panneau des matchs."
   "collection, coll", "Afficher/cacher le panneau des collections."
   "lesson, le [N | edit [N]]", "Sans argument, liste les leçons de la base dans la barre d'état ; ``le N`` ouvre la leçon N à sa première étape ; ``le edit`` ouvre l'éditeur de leçons, ``le edit N`` sur la leçon N (voir :ref:`lecons`)."
   "study, sq", "Ouvre la file d'étude transversale : vos blunders que rien n'a encore traités, du plus coûteux au moins coûteux (voir :ref:`file_etude_transversale`)."
   "#tag1 tag2 ...", "Etiqueter la position courante."
   "e", "Charger toutes les positions de la base de données."
   "blunders, bl [n]", "Charger les pires erreurs (équité/MWC) dans la vue d'analyse, selon le filtre courant des statistiques. Un nombre optionnel choisit combien en charger (``bl 50``) ; par défaut 10."
   "m", "Naviguer dans le dernier match visité."

.. _cmd_edition:

Édition et recherche
--------------------

.. csv-table::
   :header: "Commande", "Action"
   :widths: 10, 20
   :align: center

   "write, wr, w", "Enregistre la position courante."
   "write!, wr!, w!", "Mettre à jour la position courante."
   "s", "Chercher des positions avec des filtres. Refusé dans une collection ou un match, où il remplacerait la liste étudiée : la barre d'état renvoie alors vers ``ss``."
   "ss", "Chercher parmi les positions affichées : résultats courants, collection ouverte ou match en cours de revue."
   

.. _cmd_filter:

Filtres de recherche
--------------------

Cette table est la référence de la grammaire de recherche : la ligne de
commande, la bibliothèque de filtres et le drapeau ``--query`` de
``blunderdb search`` lisent tous les mêmes jetons. La colonne *Équivalent
CLI* donne, quand il existe, le drapeau de ``search`` qui fait la même chose
(voir :ref:`cli`) ; un tiret signale un filtre que seule la grammaire
exprime.

Six jetons ne portent pas leur valeur : ils la lisent sur le plateau de
recherche. ``cube`` et ``score`` reprennent le videau et le score qui y sont
posés, ``d`` le type de décision, ``D`` et ``D1`` les dés, ``x`` la structure
dessinée dans l'onglet *Sauf*. Un lancer ne s'écrit donc jamais dans le
jeton : ``D65`` n'existe pas, seule la forme d'exclusion porte ses chiffres
(``xD65``). En ligne de commande, où il n'y a pas de plateau, ces jetons se
comparent à un plateau vide ; ce sont les drapeaux de la troisième colonne
qu'il faut y employer.

Un seul jeton **classe** au lieu de restreindre : ``like`` ordonne le
résultat par distance croissante à une position cible, et tous les autres
jetons restreignent l'ensemble ainsi classé.

Les erreurs et les équités se comptent en **millièmes d'équité** — les
*millipoints* de la table ci-dessous : ``E>100`` retient les coups qui ont
coûté au moins un dixième de point, un point valant 1000 millièmes.

Deux recherches complètes :

* ``s p>30 w40,60 xco`` — plus de 30 pips de retard, entre 40 % et 60 % de
  chances de gain, aucun commentaire.
* ``s ph:race E>50 co:xg`` — en course, un coup ayant coûté au moins 50
  millièmes, et un commentaire venu d'eXtreme Gammon.

.. _cmd_filter_pos:

.. csv-table::
   :header: "Requête", "Action", "Équivalent CLI"
   :widths: 8, 26, 10
   :align: center

   "cube, cub, cu, c", "La position vérifie la configuration du cube.", "``--cube``"
   "score, sco, sc, s", "La position vérifie le score.", "``--score1`` ``--score2``"
   "d", "La position vérifie le type de décision (pion ou cube).", "``--decision``"
   "dd", "La décision est un videau de type Double / No Double (et non une réponse Take / Pass). Implique une décision de videau.", "``--cube-response double``"
   "dr", "La décision est une réponse Take / Pass. Implique une décision de videau ; avec ``dd``, ``dr`` l'emporte.", "``--cube-response takepass``"
   "D", "La position vérifie le lancer de dés (les deux dés, peu importe l'ordre).", "``--dice 6,5``"
   "D1", "La position vérifie le lancer de dés sur le premier dé uniquement (la valeur du premier dé apparaît sur l'un des deux dés de la position).", "``--dice 6``"
   "xD65", "La position n'a **pas** été jouée avec le lancer 6-5 (peu importe l'ordre). La valeur est indiquée dans le jeton ; répétable pour exclure plusieurs lancers (``xD65 xD54``).", "—"
   "nc", "La position est sans contact.", "—"
   "ph:race", "La position est dans une phase de jeu donnée : ``opening`` (ouverture), ``middlegame`` (milieu de partie), ``race`` (course) ou ``bearoff`` (sortie des pions). Répétable (``ph:race ph:bearoff``). L'étiquette est calculée à partir du plateau, jamais modifiable ; la commande ``blunderdb repair`` la recalcule.", "``--phase``"
   "gt:holding", "La position relève d'un plan de jeu donné, du point de vue du joueur au trait : ``race``, ``bearin`` (rentrée ou sortie face à une ancre), ``crunch``, ``backgame``, ``mutualholding``, ``holding``, ``contact`` ; ``acepoint``, ``blitz`` et ``primevprime`` restent acceptés mais ne sont plus calculés. Répétable (``gt:holding gt:mutualholding``). Étiquette dérivée comme la phase : calculée à partir du plateau, jamais modifiable, recalculée par ``blunderdb repair``.", "``--game-type``"
   "#prime", "La position porte ce **tag** dans l'un de ses commentaires. Un tag est un ``#mot`` écrit dans la prose ; rien ne le déclare. La comparaison est délimitée, donc ``#prime`` ne trouve pas ``#priming`` — c'est toute la différence avec le filtre de texte, qui cherche une sous-chaîne. Répétable, et les tags se **cumulent** (``#prime #backgame`` demande les deux) : une position porte plusieurs tags, donc en nommer deux veut dire « les deux ».", "—"
   "n>x", "La position a été rencontrée au moins x fois dans la base — le nombre de décisions prises sur elle, tous matchs et tous joueurs confondus ; avec ``pl``, ``pl!`` ou ``op``, seules les occurrences de ce joueur comptent. Formes ``n>3``, ``n<2``, ``n3,10`` et ``n4`` (exactement quatre).", "—"
   "M", "La position ou celle miroir vérifie les filtres.", "—"
   "i", "La position a été importée seule, et non apportée par l'import d'un match.", "``--individual``"
   "fl", "La position a été marquée (*flag*) dans le logiciel d'origine, lors de l'import d'un match eXtreme Gammon.", "``--flagged``"
   "x", "La position ne contient aucun pion de la structure d'exclusion (onglet *Sauf* du panneau de recherche).", "—"
   "p>x", "Le joueur a au moins x pips de retard à la course.", "``--pip-min``"
   "p<x", "Le joueur a au plus x pips de retard à la course.", "``--pip-max``"
   "px,y", "Le joueur a entre x et y pips de retard à la course.", "``--pip-min`` ``--pip-max``"
   "P>x", "Le joueur a une course au moins de x pips.", "—"
   "P<x", "Le joueur a une course au plus de x pips.", "—"
   "Px,y", "Le joueur a une course entre x et y pips.", "—"
   "e>x", "L'équité (en millipoints) de la position est supérieure à x.", "—"
   "e<x", "L'équité (en millipoints) de la position est inférieure à x.", "—"
   "ex,y", "L'équité (en millipoints) de la position est comprise entre x et y.", "—"
   "E>x", "L'erreur du coup joué par le joueur 1 (en millipoints) est supérieure à x.", "``--move-error-min``"
   "E<x", "L'erreur du coup joué par le joueur 1 (en millipoints) est inférieure à x.", "``--move-error-max``"
   "Ex,y", "L'erreur du coup joué par le joueur 1 (en millipoints) est comprise entre x et y.", "``--move-error-min`` ``--move-error-max``"
   "mg>x", "**Difficulté de la décision** : l'écart (en millipoints, l'échelle de ``E``) entre le meilleur choix et le suivant dans l'analyse enregistrée est supérieur à x : une décision évidente. Coup de pions : les deux meilleurs coups ; double : pas de double contre doubler ; prise : prendre contre passer. Une position sans analyse ou à un seul candidat ne répond jamais. ``E`` mesure le joueur, ``mg`` la position : ``E<1 mg<20`` retient les décisions serrées bien jouées.", "``--margin``"
   "mg<x", "L'écart entre le meilleur choix et le suivant est inférieur à x millipoints : une décision serrée.", "``--margin``"
   "mgx,y", "L'écart entre le meilleur choix et le suivant est compris entre x et y millipoints, bornes comprises.", "``--margin``"
   "tm>x", "Le joueur 1 a mis plus de x secondes à décider (coup ou videau ; x peut être décimal). Un coup dont la durée est inconnue ne répond jamais. Avec ``E``, la durée et l'erreur sont celles du même coup joué.", "—"
   "tm<x", "Le joueur 1 a mis moins de x secondes à décider.", "—"
   "tmx,y", "Le joueur 1 a mis entre x et y secondes à décider, bornes comprises.", "—"
   "w>x", "Le joueur a des chances de gain supérieures à x %.", "``--winrate-min``"
   "w<x", "Le joueur a des chances de gain inférieures à x %.", "``--winrate-max``"
   "wx,y", "Le joueur a des chances de gain comprises entre x % et y %.", "``--winrate-min`` ``--winrate-max``"
   "g>x", "Le joueur a des chances de gammon supérieures à x %.", "—"
   "g<x", "Le joueur a des chances de gammon inférieures à x %.", "—"
   "gx,y", "Le joueur a des chances de gammon comprises entre x % et y %.", "—"
   "b>x", "Le joueur a des chances de backgammon supérieures à x %.", "—"
   "b<x", "Le joueur a des chances de backgammon inférieures à x %.", "—"
   "bx,y", "Le joueur a des chances de backgammon comprises entre x % et y %.", "—"
   "W>x", "L'adversaire a des chances de gain supérieures à x %.", "—"
   "W<x", "L'adversaire a des chances de gain inférieures à x %.", "—"
   "Wx,y", "L'adversaire a des chances de gain comprises entre x % et y %.", "—"
   "G>x", "L'adversaire a des chances de gammon supérieures à x %.", "—"
   "G<x", "L'adversaire a des chances de gammon inférieures à x %.", "—"
   "Gx,y", "L'adversaire a des chances de gammon comprises entre x % et y %.", "—"
   "B>x", "L'adversaire a des chances de backgammon supérieures à x %.", "—"
   "B<x", "L'adversaire a des chances de backgammon inférieures à x %.", "—"
   "Bx,y", "L'adversaire a des chances de backgammon comprises entre x % et y %.", "—"
   "o>x", "Le joueur a au moins x pions sortis.", "``--off1-min``"
   "o<x", "Le joueur a au plus x pions sortis.", "—"
   "ox,y", "Le joueur a entre x et y pions sortis. ``ox`` seul : exactement x pions sortis.", "—"
   "O>x", "L'adversaire a au moins x pions sortis.", "``--off2-min``"
   "O<x", "L'adversaire a au plus x pions sortis.", "—"
   "Ox,y", "L'adversaire a entre x et y pions sortis.", "—"
   "k>x", "Le joueur a au moins x pions arriérés.", "—"
   "k<x", "Le joueur a au plus x pions arriérés.", "—"
   "kx,y", "Le joueur a entre x et y pions arriérés.", "—"
   "K>x", "L'adversaire a au moins x pions arriérés.", "—"
   "K<x", "L'adversaire a au plus x pions arriérés.", "—"
   "Kx,y", "L'adversaire a entre x et y pions arriérés.", "—"
   "z>x", "Le joueur a au moins x pions dans la zone.", "—"
   "z<x", "Le joueur a au plus x pions dans la zone.", "—"
   "zx,y", "Le joueur a entre x et y pions dans la zone.", "—"
   "Z>x", "L'adversaire a au moins x pions dans la zone.", "—"
   "Z<x", "L'adversaire a au plus x pions dans la zone.", "—"
   "Zx,y", "L'adversaire a entre x et y pions dans la zone.", "—"
   "bo>x", "Le joueur a au moins x blots dans l'outfield.", "—"
   "bo<x", "Le joueur a au plus x blots dans l'outfield.", "—"
   "box,y", "Le joueur a entre x et y blots dans l'outfield.", "—"
   "BO>x", "L'adversaire a au moins x blots dans l'outfield.", "—"
   "BO<x", "L'adversaire a au plus x blots dans l'outfield.", "—"
   "BOx,y", "L'adversaire a entre x et y blots dans l'outfield.", "—"
   "bj>x", "Le joueur a au moins x blots dans le jan.", "—"
   "bj<x", "Le joueur a au plus x blots dans le jan.", "—"
   "bjx,y", "Le joueur a entre x et y blots dans le jan.", "—"
   "BJ>x", "L'adversaire a au moins x blots dans le jan.", "—"
   "BJ<x", "L'adversaire a au plus x blots dans le jan.", "—"
   "BJx,y", "L'adversaire a entre x et y blots dans le jan.", "—"
   "``t'mot1;mot2;...'``", "Les commentaires de la position contiennent au moins un des mots.", "—"
   "co", "La position porte un commentaire, quel qu'en soit le contenu.", "``--has-comment``"
   "xco", "La position ne porte aucun commentaire.", "``--no-comment``"
   "co:user", "La position porte un commentaire d'une provenance donnée : ``user`` (écrit par vous), ``xg``, ``gnubg``, ``bgf`` (apporté par l'import d'un match) ou ``unknown``. Répétable (``co:xg co:gnubg``).", "``--comment-origin``"
   "``au'Alice'``", "La position porte un commentaire signé de cet auteur (nom entier, sans distinction de casse).", "``--comment-author``"
   "``m'motif1,motif2,...'``", "Les meilleurs coups de pions contenant au moins un des motifs.", "—"
   "``m'ND,DT,DP,...'``", "Les meilleures décisions de videau de No Double/Take, Double Take, Double Pass.", "—"
   "T>x", "Date d'ajout de la position à la base après x (AAAA/MM/JJ). Ce n'est pas la date du match (``md``) : l'ajout la fixe et la fusion de deux bases la conserve.", "—"
   "T<x", "Date d'ajout de la position à la base avant x (AAAA/MM/JJ). Ce n'est pas la date du match (``md``).", "—"
   "Tx,y", "Date d'ajout de la position entre x et y (AAAA/MM/JJ).", "—"
   "max", "Rechercher dans le match d'identifiant x (ex: ma3).", "``--match-ids``"
   "max,y", "Rechercher dans les matchs d'identifiants x à y (ex: ma2,5).", "``--match-ids``"
   "tnx", "Rechercher dans le tournoi d'identifiant x (ex: tn1).", "``--tournament-ids``"
   "tnx,y", "Rechercher dans les tournois d'identifiants x à y (ex: tn1,3).", "``--tournament-ids``"
   "tn'nom'", "Rechercher dans les tournois dont le nom est ``nom`` : la casse est ignorée et ``*`` remplace n'importe quelle suite de caractères (ex: ``tn'open*'``).", "``--tournament-name``"
   "rd:x", "Rechercher dans les matchs de la ronde x (ex: ``rd:3``, ``rd:Finale``) : le texte de la ronde est comparé sans tenir compte de la casse, ``*`` remplace n'importe quelle suite de caractères. Répétable (``rd:1 rd:2``) : l'une ou l'autre.", "``--round``"
   "ml:x", "Le match a une longueur de x points. Formes ``ml:7``, ``ml:5,9``, ``ml>5`` et ``ml<9`` (bornes comprises).", "``--match-lengths``"
   "aw:x", "Le joueur est à x-away du gain du match, quelle que soit sa longueur. Formes ``aw:4``, ``aw:2,5``, ``aw>3`` et ``aw<5`` (bornes comprises). Le Crawford et l'après-Crawford comptent tous deux pour 1 point (``aw:1`` les retient) ; le money n'est jamais retenu. Avec ``M``, ``aw`` et ``AW`` s'échangent.", "``--away``"
   "AW:x", "L'adversaire est à x-away du gain du match, dans les formes de ``aw``. ``aw:2 AW:4`` : le joueur mène 2-away contre 4-away ; ``aw:4 AW:4`` : les deux joueurs sont à 4-away.", "``--opponent-away``"
   "cr", "La position est jouée dans le jeu Crawford : un joueur est à 1-away, le videau est mort.", "``--crawford game``"
   "pcr", "La position est jouée après le jeu Crawford : un joueur est à 1-away, le videau est vivant. ``AW:1 pcr`` : l'adversaire est à 1-away en après-Crawford. ``cr`` et ``pcr`` ensemble ne retiennent rien.", "``--crawford post``"
   "md:x..y", "**Date du match**, lue dans la colonne ``match_date`` de la position (la date du plus ancien match qui l'atteint), et non la date de création de l'analyse (``T``). Chaque borne est une année, un mois ou un jour (``2024``, ``2024-06``, ``2024-06-15``) et couvre toute sa durée, bornes comprises : ``md:2024-01..2024-12`` va du 1er janvier au 31 décembre 2024. Formes ``md:2024`` (toute l'année), ``md>2024-06`` et ``md<2024-06``. Le séparateur ``/`` vaut ``-`` (``md:2024/06``).", "``--match-date``"
   "idx", "Rechercher la position d'identifiant x (ex: id12).", "``--position-ids``"
   "idx,y", "Rechercher les positions d'identifiants x à y (ex: id5,10).", "``--position-ids``"
   "``pl'nom'``", "Rechercher les positions issues d'un match impliquant le joueur indiqué, sur l'un ou l'autre camp (ex: ``pl'Alice'``). La casse est ignorée et ``*`` remplace n'importe quelle suite de caractères (``pl'Ali*'``).", "``--player``"
   "``pl!'nom'``", "Seulement les décisions prises par ce joueur : le joueur au trait est celui qui occupe le camp de ce nom dans le match (joueur 1 ou joueur 2). Même règles de casse et de joker que ``pl``.", "``--player`` ``--seat-only``"
   "``op'nom'``", "Seulement les matchs où ce joueur est l'adversaire de celui de ``pl`` (``pl'Alice' op'Bob'`` : Alice contre Bob, de l'un ou l'autre côté ; avec ``pl!``, les seules décisions d'Alice). Sans ``pl``, ``op`` seul désigne un joueur à l'un ou l'autre camp, comme ``pl``. Mêmes règles de casse et de joker.", "``--opponent``"
   "pr>x", "Le **PR du match** du joueur qui a pris la décision est d'au moins x, lu dans les statistiques par match au camp de ce joueur (pas le PR de l'adversaire) ; un match sans PR est exclu. Formes ``pr>8``, ``pr<5`` et ``pr4,9``, bornes comprises ; x peut être décimal.", "``--pr``"
   "ad:xg", "Moteur et profondeur de l'analyse enregistrée pour la position. Moteurs : ``xg``, ``gnubg``, ``bgblitz``, ``hedgehog``, ``gammonnet``, ``grebe`` (début du nom du moteur, casse ignorée). Profondeurs : ``3ply`` (exactement 3 plis), ``3ply+`` (au moins 3 plis), ``book`` (livre d'ouvertures), ``rollout`` (rollout, y compris XG Roller, Roller+ et Roller++). Les niveaux Quick et Smart de Grebe comptent pour 1 et 2 plis. Les étiquettes sont comparées telles quelles : ``ad:3ply`` confond le 3-ply d'XG et celui de gammonNet, qui cherche un pli de plus. Répétable : les moteurs sont des alternatives, les profondeurs aussi, et un moteur et une profondeur doivent tous deux convenir (``ad:xg ad:gnubg ad:3ply+``). Seule l'analyse principale de la position est lue (le videau quand il y en a un, sinon le meilleur coup) : les autres sources gardées à côté d'elle ne sont pas cherchées.", "``--analysis``"
   "like, like42, like<1, like42<1", "Classe le résultat par distance croissante, en jets, à une position cible, au lieu de le restreindre : ``like`` prend la position courante, ``like42`` celle d'indice 42 ; sans plafond écrit, la recherche va jusqu'à deux jets, ou moins si le réglage de l'onglet *Interface* le baisse, ``like<1`` s'arrête à un, ``like42<1`` combine la cible et le plafond. Au-delà de deux jets, la recherche est refusée, comme une forme étoilée (``like42*``) qui n'existe plus. Voir :ref:`panneau_recherche`.", "—"

Les valeurs ``pl``, ``pl!``, ``op``, ``tn``, ``au``, ``m`` et ``t`` s'ouvrent par un guillemet ou une apostrophe et se ferment par l'un des deux. Un jeton qui garde un guillemet sans former une valeur complète est ignoré, et ``blunderdb search --query`` le signale. Un tag peut contenir une apostrophe (``#l'ouverture``), jamais un guillemet. Le point-virgule est le séparateur des listes d'identifiants et de tags : il ne figure dans aucune valeur, et ``ma1;2`` n'est pas un jeton (écrire ``ma1 ma2``).

.. _cmd_transcription_call:

Transcrire depuis un terminal
-----------------------------

La ligne de commande n'a pas de commande de transcription : les gestes se
tapent dans l'onglet *Transcription*. Hors de l'application, ils passent par
``blunderdb call`` (:ref:`headless_transcription`), par exemple
``blunderdb call transcriptions.apply --db base.db --if-match 3 --json
'{"id":1,"gesture":{"Kind":"validate"}}'``. ``--if-match`` nomme la révision
rendue par l'appel précédent ; chaque appel est sa propre session, sans
``sessionId`` ni annulation d'un appel à l'autre.

.. _cmd_misc:

Commandes diverses
------------------

.. csv-table::
   :header: "Commande", "Action"
   :widths: 10, 40
   :align: center

   "clear, cl", "Efface l'historique des commandes."
