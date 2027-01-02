.. _historique:

Historique des versions
=======================

Les versions sont classées de la plus récente à la plus ancienne, une puce par
changement, et chaque version se termine par les renvois vers les pages qui
décrivent en détail ce qu'elle a apporté. Une puce qu'une version ultérieure a
défaite porte la mention de celle qui l'a remplacée : elle raconte l'histoire du
logiciel, elle ne décrit pas la version installée.

Après une mise à jour
---------------------

La migration du schéma de la base est **automatique** à l'ouverture, et **sans
retour** : une base migrée n'est plus lisible par une version antérieure de
blunderDB, d'où la sauvegarde préalable (:ref:`annexe_db_migration`). Le reste
ne se fait pas tout seul, parce qu'aucune de ces données n'est rétroactive :

- **Reprendre avec Grebe les analyses du moteur précédent** (0.69.0, facultatif).
  Il n'analyse plus rien et ses analyses ne sont jamais périmées :
  ``blunderdb analyze --others --query 'ad:gammonnet'``, ou *Analyser…* avec
  *Aussi celles d'une autre source*, ajoute celles de Grebe, qui passent devant.
- **Revenir à la table d'équité Kazaross-XG2** (0.69.0). Sous une autre table,
  les analyses de Grebe à un score de match sont hors des statistiques :
  ``blunderdb met --use 0``, puis ``blunderdb analyze --others``.
- **Réimporter les fichiers XG et BGBlitz pour leurs équités de videau**
  (0.69.0). Le fichier ``.xg`` rend l'équité sans videau du double telle qu'XG
  l'a évaluée, le fichier ``.bgf`` d'un match toutes ses équités de videau.
- **Recalculer les erreurs après un second moteur** (0.69.0). Dans un match
  analysé par deux moteurs, une erreur pouvait s'écarter d'un millième :
  ``blunderdb repair``, puis ``blunderdb repair --stats``.
- **Réimporter les fichiers source pour obtenir la chance** (0.33.0). Les matchs
  importés avant portent un tiret dans la colonne *Chance*, et un tiret n'est
  pas un zéro. Les formats qui ne transportent pas la chance (BGF, Jellyfish
  ``.mat``) n'en fourniront jamais.
- **Réimporter les fichiers XG pour obtenir les marques** (0.30.0). Les
  marques posées dans eXtreme Gammon rejoignent la base au réimport, sans
  toucher aux commentaires ni aux analyses existants.
- **Analyser les positions sans analyse** (0.34.0), depuis l'interface, par
  ``blunderdb analyze`` ou en mode serveur : il comble les positions qui n'ont
  aucune analyse, sans jamais écraser une analyse importée.
- **Relancer ce rattrapage** (0.39.0). La migration efface
  les verdicts gammonNet d'une prise ou d'un refus, calculés comme une décision
  du receveur ; le rattrapage les récrit comme la décision du doubleur avant le
  double.
- **Réparer les matchs dont les joueurs ont été inversés** (0.40.0). Avant
  0.40.0, l'inversion remplaçait les positions du match par d'autres, sans
  analyse : ``blunderdb match repair --list`` trouve les matchs qui diffèrent de
  leur fichier source, et ``match repair --id`` ou le bouton ⟲ de la fiche les
  réécrit depuis ce fichier.
- **Réparer les chances des coups collés depuis XG** (0.67.0). Jusqu'à 0.66.1,
  un texte XG où le joueur du haut avait le trait rangeait les chances de
  chaque coup du mauvais côté : ``blunderdb repair --xg-checker-sides``, ou la
  ligne *Chances des coups XG inversées* de l'onglet *Maintenance*, les
  rétablit.
- **Recopier les ArkID notés avant 0.67.0**. Un ArkID écrit par une version
  antérieure numérote l'adversaire depuis la sortie du joueur au trait et se
  relit comme une autre position ; le recopier depuis la position dans
  blunderDB. Les codes des feuilles imprimées ne sont pas concernés.

0.70.0 (2027-01-02)
-------------------

- **La vidéo d'un match** : la fiche d'un match garde le fichier local, un **lien internet** lu quand le fichier est introuvable sur le poste, et le début et la fin du match dans la vidéo. Le lecteur s'ouvre au début du match et se met en pause à sa fin ; l'assistant de transcription ne lit que ce qui est entre les deux. Le menu vidéo du brouillon pose ces bornes à l'instant courant ; en ligne de commande, ``match video``, en mode serveur, ``matches.setVideo``.
- **Des propositions pendant la lecture** : l'assistant pose des propositions provisoires à mesure qu'il lit la vidéo, les premières en une à deux minutes après la calibration sur les matchs vérifiés ; celles de la vidéo lue en entier les remplacent.
- **Des propositions sûres sous Grebe** : la carte de doute est refaite sous l'a priori de Grebe, et l'assistant propose de nouveau des coups sûrs ; elle vise au plus deux coups sûrs faux sur cent quand tout ce qui les précède est juste.
- **Un doute gradué** : l'info-bulle d'un coup douteux donne, en pour cent, la chance qu'il ne soit pas celui joué ; sa marque est pâle sous 20 %, pleine de 20 à 50 %, rouge au-delà.
- **La revue par exception** : le compteur « 3 / 17 » parcourt les seules décisions à vérifier, doute de l'assistant, tour manquant, score qui ne suit pas et long silence avant un jet. *ENTREE* confirme et passe à la suivante, *u* et *MAJ-U* y vont sans confirmer, et la vidéo joue chaque fois du jet au coup. *Accepter le reste* accepte les autres en bloc.
- **Suivre et piloter la lecture** : une ligne donne l'étape (*2/4*), l'avancement, le temps restant et le nombre de décisions écrites et à vérifier ; ⏸ met en pause, ▶ reprend, ⏹ éteint l'assistant. La lecture continue sur un autre onglet, avec un témoin dans la barre d'état ; une vidéo qui cesse de répondre est rouverte au même instant.
- **La valeur du videau à la fin d'une partie** : sur une fin de partie proposée, *1*, *2*, *4* ou *8* disent la valeur du videau, *+* la double et *−* la divise ; la fin est acceptée et les doubles pris qui y mènent s'écrivent en propositions à vérifier.
- **Le videau dans le théâtre** : la barre du haut du mode théâtre propose **Doubler**, **Prendre**, **Passer** et **Abandonner** quand ils répondent à quelque chose, avec le repère de la décision du curseur.
- **Deux corrections d'un geste** au clic droit d'un jet : « **Double, prise avant ce coup** » note un double et sa prise oubliés ; « **Dés puis abandon** » note un joueur qui lance puis abandonne, et retire le reste de la partie. Un seul *CTRL-Z* défait chacune.
- **Recaler l'instant d'une décision** : *,* et *.* déplacent son repère de 0,25 seconde ; *c* tient la décision du curseur pendant que l'on cherche le bon instant dans la vidéo, et *v* le pose.
- **Plusieurs décisions à la fois** : *MAJ*-clic et *CTRL*-clic sélectionnent des décisions, *Suppr* ou *x* les retire, un seul *CTRL-Z* les rend. Une insertion au milieu du document continue d'insérer jusqu'à un déplacement du curseur ou la fin de la partie.
- **La calibration montre où cliquer** : un schéma du plateau, en mode théâtre le petit plateau, montre le coin attendu ; les contrôles du lecteur s'effacent pendant les neuf clics.
- **Le sens de jeu** : le réglage *Sens de jeu* fait circuler les pions dans le sens antihoraire, par défaut, ou horaire, sur tous les plateaux de l'interface ; *CTRL-GAUCHE* et *CTRL-DROITE* le changent, et il est conservé d'un lancement à l'autre.
- **Compatibilité** : la base passe au schéma 2.70.0 à l'ouverture. Les versions qui pouvaient la rouvrir la rouvrent encore, mais n'y voient que le fichier de la vidéo, sans lien ni bornes.
- **Corrections notables** : « Doubler » est éteint là où le moteur interdit le double ; une panne du lecteur vidéo ou un instant illisible n'arrête plus la lecture de l'assistant ; un fichier mal multiplexé est nommé au lieu d'une lecture interrompue ; la loupe de calibration suit le pointeur sous le zoom de l'interface ; le petit plateau ne couvre plus le coin à cliquer ; le panneau Calculs rend le résultat entier d'une analyse reprise ; un double-clic dans une liste ouvre la ligne cliquée.
- Voir :ref:`panneau_transcription`, :ref:`Assistant de transcription <transcription_assistant>`, :ref:`annexe_transcription`, :ref:`manuel_interface`, :ref:`raccourcis` et :ref:`cli_matchs_chapitre`.

0.69.0 (2026-12-26)
-------------------

- **Grebe est le moteur d'analyse** : `Grebe <https://github.com/chalkstreamdev/grebe>`__, de BackgammonDB, porté en Go, fait toutes les analyses, les rollouts, les cartes des scores, des jets et du videau, le Duel, l'entraînement et le classement des coups pendant la transcription, au score du match avec la table Kazaross-XG2.
- **Trois niveaux** : le 0-ply répond aussitôt, puis le panneau Eval affine en 1-ply (Quick) ; les analyses par lot se font en 2-ply (Smart). Une réponse 0-ply n'est jamais enregistrée. Au-delà de 2-ply, un rollout prend le relais.
- **Grebe remplace gammonNet** : les analyses, les rollouts et les Duels de l'ancien moteur restent lisibles sous ce nom et comptent dans les statistiques. Ses niveaux 3-ply et 4-ply et le réglage d'élagage disparaissent ; un réglage 0 ou 1-ply devient 1-ply, un réglage plus profond 2-ply.
- **Analyser depuis ce que l'on regarde** : *Analyser…* se trouve sur un match, un tournoi, une collection, une sélection de positions et le résultat d'une recherche, comme la commande ``analyze`` (``an``). La fenêtre donne le nombre de positions, la durée quand ce poste l'a déjà mesurée, et le choix entre 1-ply, 2-ply et un rollout Rapide ou Standard ; *Aussi celles d'une autre source* ajoute l'avis de Grebe à côté d'une analyse importée. En ligne de commande : ``analyze --match``, ``--tournament``, ``--position``, ``--query`` et ``--others``.
- **Le résultat d'une analyse se retrouve** : la tâche compte les positions analysées, les erreurs jouées, les refus avec leur motif et les échecs avec leur raison ; chaque compte ouvre ses positions, et *Relancer* reprend ce qui a manqué.
- **Le panneau Calculs à côté du plateau** : il ne recouvre plus l'écran et range les analyses à part des tâches de service, avec la vitesse et le temps restant. Une analyse en pause laisse passer les suivantes ; une analyse arrêtée par la fermeture de l'application se reprend à la réouverture de sa bibliothèque.
- **Assistant de transcription, expérimental** : décoché par défaut, il se coche dans les paramètres, onglet *Interface*. Sur une vidéo locale filmée par une caméra fixe, calibrée en neuf clics, il propose les jets et les coups du match ; tout ce qu'il propose est à vérifier (voir :ref:`détail <transcription_assistant>`).
- **À savoir avant la mise à jour** : le schéma passe à 2.69.0 et la première ouverture répare les analyses de la base, de l'ordre de six minutes par million d'analyses. Une base qui contient une analyse de videau ne s'ouvre plus ensuite avec une version antérieure, pas plus qu'un Duel en cours que Grebe a repris : en garder une copie.
- **Ce qui ne se répare pas sur place** : réimporter les fichiers ``.xg`` rend l'équité sans videau du double telle qu'XG l'a évaluée, réimporter les ``.bgf`` d'un match rend ses équités de videau. Après l'analyse d'un match par un second moteur, ``blunderdb repair``, puis ``blunderdb repair --stats``, rétablit des erreurs décalées d'un millième.
- **Une seule table d'équité courante** : une table importée se lit encore, mais seule Kazaross-XG2 peut devenir la courante. Une base qui en utilise une autre la garde, et les analyses de Grebe à un score de match n'y comptent pas dans les statistiques : ``blunderdb met --use 0``, puis ``blunderdb analyze --others``, les y ramènent.
- **Scripts et mode serveur** : demander l'ancien moteur ou un élagage est une erreur, en ligne de commande (``--engine``, ``--prune-k``) comme sur les routes ``gammonnet.*``, qui gardent leur nom et répondent 400 à un autre moteur que Grebe et à un ``pruneK`` non nul. ``gammonnet.analyzeMissing`` et ``gammonnet.sweepStale`` demandent une portée, ``"library": true`` pour tout le tenant. Dans le JSON de ``analyze --compare``, le champ ``gammonNet`` devient ``computed``, et ``engine`` et ``level`` nomment le moteur comparé et son niveau.
- **Corrections notables** : les équités sans videau sont celles du joueur au trait, y compris après un double, et ne restent plus à zéro ; un rollout d'XG ne s'affiche plus « 100 », ni XG Roller+ « XG Roller », ni XG Roller « Book » ; une sortie écrite « 2/0 » dans un ``.mat`` retrouve son erreur et compte au PR ; les équités de videau d'un match BGBlitz ne sont plus des chances de gagner le match ; un second moteur ne décale plus l'erreur donnée par le premier ; le bilan d'import affiche de nouveau les positions nouvelles et *Analyser maintenant* ; *Échap* ferme la fenêtre après un clic sur l'un de ses boutons.
- Voir :ref:`Lancer une analyse <lancer_analyse>`, :ref:`manuel_interface`, :ref:`manuel_eval`, :ref:`cli_analyse_chapitre`, :ref:`cli_met` et :ref:`headless`.

0.68.0 (2026-12-21)
-------------------

- **Changer de camp jusqu'à la fin de la partie** : dans la transcription, le clic droit sur une action propose « Changer de camp d'ici à la fin de la partie ». Après un jet oublié ou tapé deux fois, cette action et toutes les suivantes de la partie changent de joueur, coups retournés, doubles, prises, passes et abandons compris ; le gagnant de la partie et le score des suivantes changent avec elles, et les instants de la vidéo restent.
- **Une annulation par tour** : *CTRL-Z* défait un tour entier, les dés, le choix du coup et sa validation ; tant que le jet n'est pas validé, il retire un dé à la fois. Les déplacements du curseur, à la main ou par la vidéo, ne coûtent aucune annulation : annuler ramène le curseur là où la chose annulée a été faite.
- **Un coup montré n'est pas un coup choisi** : un coup que la vidéo ne fait que montrer a un contour sans fond plein ; un jet, un geste de videau ou un abandon ne le remplacent jamais et s'écrivent au bout du document. Un coup choisi, par un clic sur sa cellule, *h* ou *l*, se corrige sur place. Un double-clic dans l'analyse choisit le coup.
- **La vidéo revient au bout** : *FIN*, ou un clic sur l'indicateur **Coup N**, ramène le curseur au bout du document et la vidéo où elle était avant la relecture, à défaut au dernier repère.
- **L'abandon sur un jet tapé** : des dés tapés sans *ENTREE*, puis *r*, font abandonner celui qui a lancé ; son jet est noté et le coup proposé ou choisi est effacé. Le coup validé par *ENTREE*, c'est le joueur suivant qui abandonne. L'invite nomme celui qui abandonne.
- **Le plateau joue les deux dés d'un pion** : cliqué une seconde fois, le même pion joue l'autre dé, même quand le moteur écrit le coup par un autre chemin. En sortie, un clic prend le dé exact du pion avant un dé plus grand.
- **Compatibilité** : la base passe au schéma 2.66.0 à l'ouverture ; chaque coup d'un match enregistré par la transcription y garde un bit *vérifié*, qui ne change ni l'analyse, ni les statistiques, ni les exports, et les versions de blunderDB qui peuvent rouvrir la base ne changent pas. Un brouillon de transcription enregistré par 0.68.0 ne se rouvre pas avec une version antérieure. En mode serveur et par ``call``, ``resign`` et ``forfeit`` sur un jet dont aucun ``validate`` n'a écrit le coup sont ceux du camp qui a lancé : le vainqueur de la partie change par rapport à 0.67.0.
- **Corrections notables** : changer de camp s'arrête à la fin de la partie une fois les camps corrigés ; tant que la vidéo est revenue derrière le dernier repère, ni *ENTREE* ni un dé n'en prennent l'instant ; *Suppr* sur un jet tapé en bout de document l'efface et laisse le curseur au bout ; *s* retourne aussi les pas du coup ; une touche tapée avant la fin du coup précédent attend son tour ; une fenêtre ouverte garde son *Échap* quand le brouillon change dessous.
- Voir :ref:`panneau_transcription`, :ref:`raccourcis` et :ref:`headless`.

0.67.0 (2026-12-14)
-------------------

- **L'ArkID numérote chaque camp depuis sa propre sortie** : ``f`` est le point 6 du joueur au trait, ``F`` le point 6 de l'adversaire, et la position de départ s'écrit ``(ymhfYMHF)m3hf3M3HF3``, les mêmes lettres dans les deux casses. Un ArkID écrit par une version antérieure se relit comme une autre position.
- **Une position collée depuis XG se souvient de son orientation** : en y revenant, elle est dessinée comme dans XG, le joueur au trait en haut ou en bas selon l'écran d'XG. Le réglage *Position collée* de la configuration choisit entre *comme dans la source* et *joueur au trait en bas*, et le changer redessine aussitôt la position.
- **L'orientation du board au clic droit** : sur une position de la bibliothèque, le menu du board propose joueur au trait en haut ou en bas et plateaux de sortie à gauche ou à droite, comme *CTRL-HAUT*, *CTRL-BAS*, *CTRL-GAUCHE* et *CTRL-DROITE*.
- **Les chances des coups XG se réparent** : ``blunderdb repair --xg-checker-sides`` et la ligne *Chances des coups XG inversées* de la maintenance rétablissent les analyses de coups collées depuis XG dont les chances étaient du mauvais côté ; une analyse douteuse est listée et laissée telle quelle.
- **Corrections notables** : un texte XG où le joueur du haut a le trait s'affiche comme dans XG ; les chances des coups collés depuis XG restent du côté du joueur au trait.
- Voir :ref:`glossaire`, :ref:`manuel_interface`, :ref:`raccourcis` et :ref:`cli_repair`.

0.66.0 (2026-12-14)
-------------------

- **Le joueur au trait en haut ou en bas** : *CTRL-HAUT* affiche le joueur au trait en haut du board pour les positions de la bibliothèque, *CTRL-BAS* le remet en bas ; en action de videau, le preneur passe en bas. Seul l'affichage change, et le panneau d'analyse suit le board. Un texte collé depuis XG garde l'orientation d'XG.
- **Les chances de videau XG se réparent** : ``blunderdb repair --xg-cube-sides`` et la ligne *Chances de videau XG inversées* de la maintenance rétablissent les analyses de videau collées depuis XG avec O au trait dont les chances étaient du mauvais côté.
- **L'en-tête de provenance mène au match** : au-dessus du board, un clic sur le tournoi et la date ouvre le match au coup qui a joué la position, et le badge *+N* ouvre la liste de tous les matchs qui l'ont jouée.
- **Une profondeur d'analyse pour la transcription** : un réglage de l'onglet gammonNet de la configuration fixe la profondeur des coups candidats proposés pendant la transcription, 0-ply par défaut, jusqu'à 2-ply ; les autres analyses gardent leurs réglages, et le match enregistré est analysé à la profondeur d'analyse habituelle.
- **Corrections notables** : un collage XG d'une action de videau garde les chances du joueur au trait de son côté ; une vidéo tournée de côté ne recouvre plus les boutons du volet vidéo quand l'interface est agrandie ; le petit plateau du mode théâtre suit le thème ; les boutons de copie du panneau vidéo copient la bonne commande.
- Voir :ref:`raccourcis`, :ref:`guide_utilisateur` et :ref:`manuel`.

0.65.0 (2026-12-07)
-------------------

- **Le panneau Autres bases, poste d'échange** : une barre *Quoi* → *Vers* → *Copier* copie la position affichée, la liste parcourue, le lot ou toute la base vers une autre base ouverte ; avant la copie, elle dit ce qu'elle ajoute et ce qui est déjà là, et chaque nombre ouvre ses positions. Le menu *Envoyer* d'un match sélectionné envoie toute la sélection au lot.
- **Une nouvelle base depuis le panneau** : *+ Nouvelle base…* crée une base vierge, l'ouvre dans un nouveau groupe sans changer la base active et en fait la destination de la copie ; un fichier existant ou ouvert n'est jamais remplacé.
- **Les familles qui partent se choisissent** : *Familles ▸* coche analyses, coups joués, commentaires, matchs, transcriptions, alias, tournois, collections, paquets Anki et leçons, comme les options de ``blunderdb transfer`` ; une famille décochée reste dans la base de départ, et l'aperçu en tient compte.
- **Fusion et export passent par le panneau** : *De : Fichier…* fusionne un fichier ``.db`` ou ``.dbx`` dans la base active, avec son aperçu et ses familles, et *Fichier…* au bout de *Vers* ouvre l'export ; *CTRL-MAJ-I* (``idb``) et *CTRL-MAJ-S* (``edb``) y mènent. La fusion lit le fichier en place, même dans un dossier en lecture seule.
- **Une liste en ligne de commande** : ``export`` et ``transfer`` prennent ``--position-ids`` et ``--search`` pour ne copier que les positions nommées ou trouvées par une recherche.
- **L'erreur d'un coup se mesure dans un seul moteur** : XG s'il a jugé la position, sinon GNU Backgammon, sinon un autre ; statistiques, transcription, filtres et seuils d'erreur la lisent, et la difficulté, le meilleur coup et la carte Anki viennent du même moteur. La migration du schéma 2.64.0 recalcule les positions jugées par plusieurs moteurs.
- **Anki : nouvelles cartes par jour** : un quota de nouvelles cartes par jour, dont la journée commence à 4 h ; six réglages ont une valeur par défaut commune à la bibliothèque, dans l'onglet *Révision espacée* de la configuration, et chaque paquet peut garder sa valeur propre.
- **Reprendre la vérification d'un document** : fermée avant l'import, la vérification reste proposée par la puce **Vérification inachevée**, et **Reprendre** rouvre la planche sur l'entrée où elle était restée. La planche est plus compacte, et *Ctrl+Z* défait aussi un contexte posé en masse, depuis la grille comme depuis la planche.
- **L'ArkID dans l'interface** : l'onglet *ArkID* de la configuration affiche une pastille au-dessus du plateau, qu'un clic copie et dont chaque lettre surligne son point, met les lettres ArkID sur les points du plateau et ouvre la fiche ArkID (``arkid ?``).
- **Une seule palette par image exportée** : *Images exportées* peint plateau, texte et bande d'analyse comme à l'écran, ou sur fond clair quel que soit le thème.
- **Le panneau Calculs** défile d'un seul tenant, et son groupe *Terminés* se replie tant qu'une tâche est en cours ou en attente.
- **Mode serveur : aperçu et retrait d'un résultat** : ``directions.previewCorrection`` et ``directions.previewWithdrawal`` montrent ce que laisserait une correction ou un retrait, sans rien écrire ; ``directions.withdrawResult`` retire un résultat saisi par erreur et signale les matchs déjà lancés à partir de lui.
- **Windows** : une variante ``-noupx``, non compressée, est publiée à côté de l'exécutable, pour l'antivirus qui bloque ce dernier.
- **Corrections notables** : à l'égalité exacte de *pas de double* et de *double, passe*, une position où *double, prise* vaut plus se lit « trop bon, passe », et un refus juste n'y compte plus comme une erreur (``blunderdb repair`` récrit les analyses en base) ; la recherche dans l'aide ne peint que les occurrences à l'écran ; les feuilles imprimées lisent les libellés français de XG ; annuler un export ferme le fichier avant de le retirer.
- Voir :ref:`vue_ailleurs`, :ref:`cli_transfer`, :ref:`panneau_anki`, :ref:`assistant_import_document`, :ref:`configuration`, :ref:`headless_direction` et :ref:`annexe_windows_malware`.

0.64.0 (2026-12-05)
-------------------

- **L'import d'un document en trois étapes** : l'assistant montre **1 Lecture**, **2 Vérification** et **3 Import**, occupe la hauteur de la fenêtre et s'ouvre sur une étape dès le choix du fichier. La planche de vérification place chaque diagramme d'origine, recadré avec le videau, les dés et la légende qui l'entourent, à côté de la position lue ; ses filtres (*À vérifier*, *Vérifiées*, *Sûres, non vues*, *Rejetées*, *Toutes*, puis *Doute sur* par cause) sont regroupés, et l'étape Import compte ce qui sera importé. **Importer un document…** passe parmi les outils de la barre, avec une icône de livre.
- **La position lue s'édite en place** : un clic sur une flèche pose un pion, un clic droit en retire un, *Maj+clic* pose un pion de l'autre camp et la molette monte ou descend la pile ; les champs sous les plateaux changent dés, trait, videau et score, et **Valider, corrections comprises** écrit la correction.
- **Corrections de masse** : sur une sélection (*Maj+clic*, *Ctrl+clic*, *Ctrl+A*), une barre pose dés, videau, trait et score et valide toutes les entrées en une écriture ; *V*, *U* et *R* valident, retirent le verdict ou rejettent la sélection, et *Ctrl+Z* annule la dernière action de masse. Un contexte se pose aussi sur une plage de pages, les entrées restant à vérifier ; *G* montre douze paires à valider d'un coup, et *S* valide une famille par échantillon. En ligne de commande : ``document verify --dice``, ``--cube``, ``--turn``, ``--score``, ``--pages``, ``--to-verify``, ``--sampled`` et ``--reject``, et ``document import --partial``.
- **Vérifier pendant la lecture** : les entrées des pages déjà lues se vérifient pendant que la lecture continue ; une entrée provisoire est marquée, et à la fin une ligne dit les verdicts reportés sur le relevé final, les entrées perdues et le contexte reproposé (``document analyze --live``).
- **Saisie à la chaîne au clavier** : les deux chiffres des dés valident l'entrée, *0* la valide sans dés et *Entrée* telle qu'elle est montrée ; *T*, *C* et *M* changent trait, videau et score, *P* pose le score jusqu'à une page, et *.* refait la dernière correction. Une file range les entrées à traiter par cause de doute, sans changer l'ordre de la collection.
- **Une correction se rejoue sur sa famille** : corriger le chiffre d'un pion de pile ou la face d'un videau propose de rejouer la règle sur les entrées qui portent le même doute sur la même marque ; *F* les relit, elles restent à vérifier, et *Ctrl+Z* les rend telles qu'elles étaient lues (``document verify --replay``).
- **Repli assisté** : quand la lecture rend peu, **⌖ Calibrer** ouvre une étape sur une page du document (plateau, un pion de chaque camp, côté du jan, une pile, place des pips), puis **Relire** relit tout le document sous ce profil, gardé dans le relevé (``document analyze --calibration``).
- **Rien de lu ne se perd** : le bouton **+** ouvre la page entière pour tracer la zone d'un diagramme que la lecture a manqué, et **Relire la zone** la lit ; **Annuler** garde les entrées des pages déjà lues, et une lecture arrêtée reprend ses pages lues d'un cache local. Les pages d'un livre scanné se lisent en parallèle, et les positions importées suivent l'ordre du livre, quelle que soit la séance d'import.
- **Une détection plus large** : les dés dessinés se lisent sur l'image, un videau en chiffres clairs sur un carré plein aussi ; les pions dessinés en lettres X et O se lisent, comme les pions noirs pâles et la hauteur d'une pile donnée par un chiffre clair sur le pion foncé ; le cadre est prouvé par les pointes, et la légende donne le camp au trait et le jet, lu comme les faces d'un dé.
- **Export PDF amélioré** : feuilles de match, listes de positions et archive papier s'écrivent en PDF A4 par blunderDB lui-même, le même sous Linux, Windows et macOS, avec les écritures latine, grecque, cyrillique et japonaise ; le PDF garde ses codes de réimport en fichier joint. ``match sheet``, ``sheet`` et ``archive export`` l'écrivent quand ``--output`` finit par ``.pdf``, le mode serveur avec ``"format": "pdf"`` ; un tournoi s'imprime aussi par le clic droit sur sa ligne.
- **Stats : catégories mesurables** : une carte classe vos décisions par des critères lus sur le plateau — structure (ouverture, course, sortie, barre, ancres tenues et subies), écart de pips — puis par le thème de chaque erreur, avec la précision mesurée de chaque thème ; l'écart est compté par rapport à la base ramenée à votre niveau, une référence calculée en fond avec sa progression (``stats categories``).
- **Stats : plans de jeu fiables** : blitz, amorce contre amorce et ace-point ne sont plus calculés, leurs règles se trompant sur deux positions sur cinq ou plus ; leurs jetons restent acceptés par ``gt:`` et ``--game-type``. Une base est ré-étiquetée à l'ouverture quand les règles changent.
- **« Trop bon » reconnu** : les analyses d'eXtreme Gammon, GNUbg, HedgeHog et BGBlitz distinguent « trop bon pour doubler » de « pas de double », et le coup non évalué que XG ajoute n'est plus un candidat ; ``blunderdb repair`` récrit les analyses déjà en base, et une erreur de videau sur une position trop bonne a son thème.
- **Recherche PostgreSQL plus rapide** : sur une base de 15,6 millions de positions, le 95e centile d'une recherche d'erreur passe d'environ 34 s à 0,4 s, celui d'une structure avec une erreur de 39 s à 2,4 s, avec un gain de 20 s à 2,3 s, et avec une bande de pips de 18 s à 0,16 s.
- **Tri multi-critères** : *Maj+clic* sur un en-tête ajoute la colonne comme critère suivant ou inverse son sens, dans les tableaux triables (analyse, statistiques, tournois, carte des lancers) ; le rang du critère s'affiche dans l'en-tête et le tri est retenu.
- **La légende des graphes d'un match est retenue** : les joueurs décochés dans la légende du panneau Match le restent d'une session à l'autre, match par match.
- **Huit thèmes et un onglet Couleurs** : *référence*, *crème léger*, *sobre*, *graphite*, *nuit*, *monochrome*, *contraste élevé* et *imprimable* ; l'onglet *Couleurs* règle aussi la barre et le contour des pions, et la case exclue d'une recherche *Sauf* se marque en magenta.
- **Duel** : une bande porte Pile, Abandonner, Pause et Annuler ; **Répéter** rejoue le même Duel en série, avec un bilan ; une cadence personnalisée se joue sans enregistrement, les pions du Bot glissent saut par saut, un halo autour des dés valide le coup, et sans base ouverte le Duel se joue en mémoire.
- **Corrections notables** : un XGID copié depuis blunderDB écrit le plafond de videau 10, comme XG, qui n'annonce plus de videau invalide ; le score d'une position jouée reste celui de sa partie ; l'objectif de progression des Stats s'enregistre et se relit.
- Voir :ref:`assistant_import_document`, :ref:`cli_document`, :ref:`categories_mesurables`, :ref:`configuration`, :ref:`duel_serie` et :ref:`cli_repair`.

0.63.0 (2026-11-28)
-------------------

- **Documents rédigés lus** : l'import d'un document lit aussi les diagrammes des fichiers DOCX, ODT, EPUB et des pages HTML, image par image dans l'ordre du texte, le texte voisin recoupant les pips et les dés ; un fichier Word 97-2003 est refusé avec la proposition de l'enregistrer en PDF ou en DOCX.
- **Planche de vérification** : l'assistant d'import d'un document montre chaque diagramme à côté du plateau redessiné ; *V* valide, *E* corrige, les compteurs filtrent les entrées, et le relevé se garde à côté du document pour reprendre plus tard ; ``blunderdb document verify`` fait de même en ligne de commande.
- **Lecture d'un document suivie et annulable** : la lecture affiche sa progression et le temps restant, *Annuler* l'arrête, et les pips imprimés loin du plateau ou après une lettre de camp se lisent.
- **Le panneau Calculs porte les longues tâches** : la lecture d'un document, l'export, l'archive papier et les impressions y montrent leur progression et s'y annulent.
- **Feuilles imprimées en PDF réimportable** (Linux) : l'interface imprime ses feuilles en PDF A4 qui portent leur code de réimport ; l'import d'archive relit ce PDF.
- **Sélection multiple de matchs** : *Ctrl+clic* et *Maj+clic* sélectionnent plusieurs matchs, que l'on imprime ou met en archive papier d'un geste ; un tournoi s'imprime aussi.
- **Panneau Eval** : l'évaluation la plus profonde de chaque position se réaffiche sans recalcul ; un sélecteur de profondeur réévalue la position ou les seuls coups sélectionnés ; deux icônes remettent la position de départ ou vident le plateau.
- **Carte des jets** : sélectionner un jet pose ses dés et dessine son meilleur coup sur le plateau, le fil d'Ariane montre les jets en petits dés, et les autres coups se déplient.
- **Carte des scores** : un clic sur une case des pions évalue les coups candidats à ce score ; la grille se lit en ordre croissant.
- **Copier une collection entière** : une collection se copie d'un geste, vers une nouvelle collection ou à la suite d'une collection existante, dans l'ordre de la source et sans doublon.
- **Recherche par motif de coup plus rapide** : le motif se préfiltre sur le meilleur coup de chaque analyse, gardé dans une colonne dérivée ; le bureau remplit cette colonne à l'ouverture de la base, le mode serveur PostgreSQL en arrière-plan après l'ouverture du service, et la recherche reste juste pendant ce rattrapage.
- Voir :ref:`cli_document`, :ref:`manuel_eval`, :ref:`manuel_matchs`, :ref:`manuel_bibliotheque` et :ref:`manuel_partage`.

0.62.0 (2026-11-27)
-------------------

- **Moteur de tournoi Nicomaque 0.12.0** : une consolante se joue en parallèle du tableau principal, et la direction peut renoncer à une consolante tant qu'aucun de ses matchs n'est lancé ; un renoncement trop tardif est refusé en le disant.
- **La simulation joue dans la salle demandée** : le nombre de tables borne la simulation d'un tournoi, un match attend qu'une table se libère, et la durée estimée est celle de cette salle ; l'avertissement ``tables_exceeded`` disparaît, faute d'objet.
- **Mode serveur : un geste refusé répond 422** : un geste de direction bien formé que les règles ou le moteur refusent répond ``422`` avec le code ``refused``, ``details.reason`` inchangé ; une requête mal formée reste un ``400`` ``invalid``.
- **Tri par pips d'une recherche de structure plus rapide en PostgreSQL** : sous l'isolement par tenant, une recherche de structure triée par pips lit des index partiels par bande de pips ; au 95e centile, elle passe d'environ 1,8 s à 0,1 s sur une base de 15,6 millions de positions.
- Voir :ref:`manuel_tournois` et :ref:`headless`.

0.61.0 (2026-11-27)
-------------------

- **Le videau dessiné se lit mieux dans un document** : un carré vierge est lu comme un videau centré quand le document le dessine ainsi ailleurs, et les dés ne sont retenus que confirmés par un jet ou un coup écrit dans le texte (:ref:`cli_document`).
- **Diagrammes en police de plateau Snowie** : les PDF dont les diagrammes sont dessinés avec une police de plateau de Snowie se lisent d'après la forme des glyphes, les pips imprimés confirmant la lecture.
- **Plateau de sortie lu** : le plateau de sortie dessiné en barres complète le compte d'un camp, mais seulement quand les pips imprimés le confirment.
- **Pions en lettres refusés en le disant** : un document dont les pions sont dessinés en lettres X et O n'est pas lu, et la cause est nommée sur chaque diagramme.
- **Légende et score lus dans l'image** : la légende d'un diagramme et son score se lisent dans l'image, et le score n'est retenu que s'il est lu en entier.
- **Flèches de coup et comptes du plateau** : une flèche de coup n'est plus prise pour un pion, ni un nombre de quinze ou moins imprimé à côté du plateau pour des pips.
- **Décodeurs JPEG 2000 et JBIG2 environ 3,5 fois plus rapides** : les PDF scannés qui portent ces images s'ouvrent plus vite.
- **Archive papier, format 2** : un match tient dans environ un tiers d'octets en moins, donc dans moins de codes ; les pages imprimées au format 1 se lisent toujours (:ref:`cli_import_export_chapitre`).
- Voir :ref:`cli_document` et :ref:`cli_import_export_chapitre`.

0.60.0 (2026-11-26)
-------------------

- **ArkID, une position en texte lisible** : ``blunderdb arkid`` écrit et lit une position dans la notation textuelle de blunderDB, lisible et prononçable (:ref:`cli_arkid`), à partir d'un XGID, d'un OGID ou d'un ArkID.
- **Archive papier d'une base** : ``blunderdb archive export`` et ``archive import``, et la boîte *Archive papier…* du panneau Matchs, impriment les matchs en pages A4 de codes QR sans texte, puis les relisent depuis la page HTML exportée ou depuis des scans et des photos des feuilles ; l'import s'ouvre aussi depuis la liste des matchs vide, par ``import_archive`` en mode commande, et le démon le propose.
- **Feuille de match imprimable** : *Imprimer…* met un match sur une page A4 sans diagramme, avec son en-tête, le PR, les erreurs et le temps de chaque joueur, la transcription coup par coup, et les positions à revoir en ArkID, numérotées comme dans la transcription.
- **Listes de positions imprimables, avec leur code de réimport** : ``blunderdb sheet`` et ``positions.sheet`` impriment une liste de positions en ArkID, que le panneau Bibliothèque offre aussi ; un code accompagne la feuille et permet de la réimporter.
- **Import d'un document** : ``blunderdb document analyze`` lit un PDF (diagrammes d'eXtreme Gammon reconnus par leurs glyphes, PDF scannés, dossier d'images de pages ou image seule) et en dresse le relevé des positions, importable en collection ; le lecteur de structure, en Go pur, lit les diagrammes, leurs pips imprimés et leur contexte. Chaque entrée porte deux certitudes, une entrée lue sur un scan n'est jamais donnée pour sûre, et ce qui n'a pas été lu est nommé.
- **Images JPEG 2000 et JBIG2** : les PDF qui portent ces images (``JPXDecode``, ``.jp2`` et ``.j2k``, JBIG2) se lisent sans bibliothèque externe, avec des bornes de mémoire et de temps ; une page refusée n'empêche pas de lire les autres.
- **Assistant graphique de l'import de document** : l'interface guide l'import d'un document pas à pas, avec une revue des entrées douteuses, les refus expliqués et les notes traduites.
- **Défauts appris par document** : quand un document n'imprime pas son contexte (sens de jeu, score, cube), le défaut le plus sûr est proposé et se confirme à part, une seule fois pour le document ; l'import assisté propose un repli quand la lecture ne suffit pas.
- **Carte des jets** : pour une position, les 21 jets avec le meilleur coup, l'équité et le marché perdu de chacun (``blunderdb rolls``), dans le panneau d'évaluation.
- **Carte des scores** : la meilleure décision de cube à tous les scores d'un match, Crawford compris (``blunderdb scoremap``).
- **Les cartes se calculent en fond et se gardent** : un cache garde les cartes des jets et des scores, un précalcul en fond prépare celles du jet suivant, et le calcul affiché passe devant les autres sur les cœurs de la machine.
- **Panneau Calculs** : une puce unique de la barre d'état résume les tâches de fond (analyses, rollouts, imports, maintenance, transferts) ; son panneau les range en cours, en attente et terminées, par bibliothèque, avec pause, annulation, priorité et le compte des cœurs utilisés. Un travail demandé pendant un autre prend sa place dans la file de la bibliothèque.
- **Corrections notables** : l'ouverture d'une base tenue par une autre instance est refusée en le disant, et la bibliothèque vide n'est pas touchée ; une couche texte OCR invisible ne passe plus pour la police de plateau d'eXtreme Gammon.
- Voir :ref:`cli_arkid`, :ref:`panneau_matchs`, :ref:`liste_imprimable`, :ref:`assistant_import_document`, :ref:`cli_document`, :ref:`eval_cartes`, :ref:`cli_scoremap`, :ref:`cli_rolls` et :ref:`manuel_interface`.

0.59.0 (2026-11-21)
-------------------

- **Les piles d'étude dans la liste des positions** : ``blunderdb search`` ajoute une colonne *Decks* (clé ``decks`` en JSON) et ``blunderdb list positions`` une ligne ``Decks:``, qui nomment les piles d'étude ayant une carte de la position ; le mode serveur les rend par ``positions.listFields`` (champ ``decks``).
- **Le meilleur coup sur les coups d'un match** : en mode serveur, ``matches.moves`` et ``matches.movesByMatch`` rendent à côté de l'erreur ``best_move`` et ``best_cube_action``, ce que l'analyse enregistrée classe en tête pour la décision ; absents sans analyse.
- **Les piles d'une page de positions se lisent par un index** (migration 075 sur PostgreSQL), aussi en SQLite ; le schéma ne change pas.
- Voir :ref:`cli_bibliotheque_chapitre` et :ref:`api_reference`.

0.58.0 (2026-11-21)
-------------------

- **Le résultat d'un match est conservé** : l'import garde le score final et le vainqueur, la migration les déduit pour les matchs déjà présents. La liste du panneau Matchs porte une colonne **Résultat** (les points du vainqueur en gras, un match inachevé en gris), ``blunderdb list matches`` affiche le résultat ou ``unfinished``.
- **Trier les matchs par PR** : la colonne **PR** du panneau Matchs se trie sur toute la bibliothèque, comme ``blunderdb list matches --sort pr1`` ; le tri s'offre aussi sur le PR du joueur principal (alias compris) et sur celui de son adversaire. Un match sans PR vient en dernier dans les deux sens.
- **Les chances de gagner le match au fil des décisions** : un troisième graphique de l'onglet *Graphes* d'un match trace les chances de gagner du premier joueur, de la meilleure option au coup joué, une erreur marquée d'un point. ``blunderdb match`` les donne en ``json`` (``win_trace``) et en ``text``, le mode serveur par ``stats.matchWinTrace``.
- **Histogramme des durées de décision** : à côté du résumé des durées, l'onglet *Graphes* compte les décisions de chaque joueur par tranche de durée, et un clic sur une tranche ouvre ses décisions l'une après l'autre ; la sortie ``text`` de ``blunderdb match`` et ``stats.matchTimeSummary`` livrent les mêmes tranches.
- **Chaque évaluation de pions est gardée par source** : quand plusieurs moteurs ou profondeurs ont évalué une position (XG, GNU Backgammon, gammonNet, rollout), la vue fusionnée « la plus profonde gagne » reste, et l'analyse porte aussi ce qu'a dit chaque source, ``allCheckerAnalyses`` en mode serveur. Réimporter une source déjà tenue n'écrit rien.
- **L'origine d'un tournoi** : la colonne **Origine** du panneau Tournois dit d'où vient le tournoi (« importé », « plateforme », « club »…), se renseigne dans le formulaire d'édition, entre dans le filtre de la liste et part avec le tournoi à l'export et à la synchronisation ; ``tournaments.updateOrigin`` la change en mode serveur.
- **Deux critères de provenance pour les collections vivantes** : ``s i`` garde les positions apportées une à une plutôt qu'avec un match, ``s fl`` celles que le logiciel d'origine avait marquées ; les deux se combinent avec tout autre critère.
- **La liste des positions porte l'erreur jouée, la date et les collections** : ``blunderdb search`` et ``blunderdb list positions`` ajoutent les colonnes *Error* (l'équité perdue par la décision jouée), *Date* et *Collections* ; le mode serveur les rend par ``positions.listFields``.
- **Recherche plus rapide sur les grandes bases PostgreSQL** : une structure triée par pips se lit dans l'ordre par un index qui porte ses masques, et par bandes de pips en tri croissant (migrations 071 et 074) ; un filtre de joueur, d'adversaire, de tournoi ou de longueur joint à un filtre rarement vrai lit d'abord les autres filtres ; une occupation de fin de partie se lit par son index quand son compte de pips en laisse peu ; une distance au-delà de la plus longue longueur de match admise ne rend rien sans lecture.
- **Mode d'exécution des requêtes PostgreSQL** : ``BLUNDERDB_POSTGRES_QUERY_EXEC_MODE`` le choisit ; par défaut ``cache_describe``, qui ne laisse aucun plan nommé en mémoire sur les connexions du pool.
- **Simulation d'un tournoi, verdict reproductible** (nicomaque 0.10.0) : ``directions.simulate`` compte le travail du premier ``run``, sans chronomètre, et refuse un format trop lourd (``too_heavy``) du même verdict sur toute machine ; les poules suivent le tirage du moteur, et la recherche d'appariement d'un suisse par rondes entre dans le compte au lieu d'une borne sur le nombre de rondes.
- **Compatibilité** : une base qui a reçu une évaluation de pions de plusieurs sources (schéma 2.58.0) ou un résultat de match (schéma 2.59.0) ne se rouvre plus avec blunderDB 0.57.0 ou une version antérieure ; une base qui n'en a reçu aucun, si.
- **Corrections notables** : la conversion de l'équité en chances de gagner le match donne les mêmes chiffres sur toutes les architectures (arm64 et amd64 récents compris).
- Voir :ref:`manuel_matchs`, :ref:`manuel_tournois`, :ref:`panneau_collections`, :ref:`metrique_trace_mwc`, :ref:`cli`, :ref:`api_reference` et :ref:`headless_postgres`.

0.57.0 (2026-11-16)
-------------------

- **Coller un identifiant GNU Backgammon** : le collage et ``positions.parseText`` lisent l'ID de position seul, l'ID de position suivi de l'ID de match (``4HPwATDgc/ABMA:cIkFAAAAAAAE``) et les deux lignes *Position ID* / *Match ID* que GNU Backgammon copie ; la réponse de ``positions.parseText`` nomme le format lu (``xgid``, ``ogid`` ou ``gnubgid``), et un texte sans XGID, OGID ni ID GNUbg est refusé en le disant.
- **Recherche plus rapide sous PostgreSQL** : les filtres de blot se décident en SQL (quatre index partiels, migration 069), le filtre d'erreur lit sa fenêtre par deux branches bornées, les filtres de joueur, d'adversaire, de tournoi et de longueur de match par une marche bornée, deux colonnes rarement vraies ensemble par une sonde bornée, et une structure n'écrit plus de condition neutre. Une forme de filtre de blot illisible (``bo3``) est désormais refusée au lieu de ne rien rendre.
- Voir :ref:`manuel_eval`, :ref:`panneau_recherche` et :ref:`api_reference`.

0.56.0 (2026-11-13)
-------------------

- **La relation « proche » compte des jets légaux** : la distance de deux positions est le plus petit nombre de jets légaux qui mènent de la structure de pions de l'une à celle de l'autre. ``like<n>`` rend les positions à ``n`` jets au plus de la cible (2 par défaut et au maximum), la même structure à 0 en tête, et ne complète jamais avec des positions plus lointaines ; un ordre que la base ne sert pas est refusé. La classe, l'exclusion du match de la cible et la forme étoilée ``like*`` disparaissent.
- **« like » ne se sert que dans une recherche classée, et se refuse ailleurs** : une requête portant ``like`` passée à une collection, à une analyse par requête ou à la validation d'un filtre est refusée, en le disant, au lieu d'être ignorée et de rendre toute la base. Une collection vivante qui porte ``like`` s'ouvre vide, le dit, et sa requête se retire à la main ; exportée ou transférée, elle part figée et vide. Un paquet de répétition espacée fondé sur une recherche qui porte ``like`` garde ses positions au lieu de rejouer la requête. Une recherche enregistrée en ``like*`` (par exemple ``like42*`` ou ``like42<12*``) est reconnue et refusée au rejeu : rouvrez-la, retirez l'étoile et tout seuil ``<n>`` hérité, compté jusqu'ici en pions-pas (``like42``), pour la relancer classée. Un seuil ``<n>``, comme le plafond de l'onglet *Interface*, se compte désormais en jets ; au-delà de 2, la recherche est refusée, et un ``like<1`` ou ``like<2`` enregistré vaut désormais 1 ou 2 jets, une portée plus large. Les refus sont dits dans la langue de l'interface.
- **Confirmer une liste de propositions d'un coup, en mode serveur** : ``directions.confirmProposals`` enregistre la liste telle que le directeur l'a lue, dans une transaction et à un instant commun, tout ou rien ; les refus portent un code stable dans ``error.details.reason`` (voir :ref:`headless_direction_gestures`).
- **Recherche plus rapide sous PostgreSQL** : un filtre de structure combiné à un autre filtre lit sa page par une sonde bornée dans l'ordre des identifiants, le filtre de temps de décision ne lit que les coups chronométrés (index partiel ``idx_move_timed``, migration 068 ; 2 030 ms à 1,4 ms au banc de 15,6 millions de positions pour un tenant sans coup chronométré), et la question « le tenant a-t-il déjà des lignes ? » de l'import se lit par la clé.
- **Un import ne retire plus les statistiques des matchs dont il partage une position** : les statistiques d'un match déjà calculé restent en place au lieu d'être recalculées par le premier lecteur.
- **Dépannage de la lecture vidéo sous Linux** : avec ``gst-libav`` 1.28.9, le décodeur H.264 ``avdec_h264`` fait échouer les déplacements dans la vidéo ; le contournement (écarter ce décodeur) est décrit dans le manuel des matchs.
- Voir :ref:`panneau_recherche`, :ref:`panneau_collections`, :ref:`headless_direction_gestures`, :ref:`api_reference` et :ref:`manuel_matchs`.

0.55.0 (2026-11-13)
-------------------

- **Une recherche se lit page après page, par un curseur** : en mode serveur, ``search.page`` et ``search.idsPage`` rendent une page de ``limit`` résultats et le curseur de la suivante (``nextCursor``, vide après la dernière page) ; ``blunderdb search --cursor`` fait de même en ligne de commande. Une page lointaine coûte ce que coûte la première, pour chaque tri offert, et une position enregistrée entre deux pages ne fait ni doublon ni trou. Au banc de 5 millions de positions, la page à 192 000 résultats triée par erreur passe de 331 ms à 6,3 ms ; au banc de 8,1 millions, la première page du filtre ``E>50`` passe de 1 461 ms à 43 ms.
- **Un tenant neuf s'importe vite dans une base PostgreSQL déjà grosse** : sous RLS, les statistiques de match, la lecture des analyses des positions jouées et la datation des positions atteignent chaque table par sa clé. Au banc de 3,1 millions de positions et 39 tenants, l'import dans un tenant neuf passe de 0,31 à plus de 4,5 fichiers par seconde, et le calcul des statistiques d'un match de 4 575 ms en moyenne à 16 ms.
- Voir :ref:`api_reference`, :ref:`headless` et :ref:`cli`.

0.54.0 (2026-11-13)
-------------------

- **Exporter sans la provenance** : ``blunderdb export --provenance=false``, comme ``"omitProvenance": true`` en mode serveur, pour l'export comme pour le transfert, copie les positions et leurs analyses sans ce qui nomme le match d'origine : ni joueurs, ni coups et décisions de videau joués, ni matchs, tournois, transcriptions ou alias. Une requête enregistrée ne part que réécrite par l'analyseur de requêtes, sans aucun jeton qui lirait ce qui reste à la source, et les commentaires ne partent que demandés par ``--comments``.
- **Les gestes de nicomaque 0.9 en mode serveur** : sous ``serve --direction``, les routes ``directions.*`` servent la phase à appariement manuel (``directions.startMatch`` avec ``round``, ``directions.placeBye``, ``directions.cancelBye``), les demi-exemptions du suisse par rondes (``directions.giveHalfBye``, ``directions.cancelHalfBye``), le remplacement et l'échange d'inscrits (``directions.replaceParticipant``, ``directions.replacePair``, ``directions.swapParticipants``). Le panneau Direction nomme les formats suisse par rondes et appariement manuel, et le barrage final entre poules.
- **Un tournoi qui a reçu un geste de nicomaque 0.9** (demi-exemption, remplacement ou échange d'inscrits, phase manuelle, suisse par rondes) ne se rouvre pas avec blunderDB 0.53.1 ou une version antérieure ; la base et la liste des tournois, elles, s'y ouvrent.
- **« Est-ce que je joue ? » par l'API** : ``directions.statuses`` rend, pour chaque inscrit, son état en codes (``playing``, ``bye``, ``qualified``, ``eliminated``…), sa phase, ses vies restantes et, pendant un match, sa table et son adversaire ; ``directions.freeSlots`` rend les places d'exemption qu'un retardataire peut encore prendre.
- **Simuler un format de tournoi** : ``directions.simulate`` joue une configuration sans tournoi ni base, pour un effectif et un nombre de tables donnés, et rend la durée (déciles 10, 50 et 90), la fin estimée, le nombre de tables qu'il faut pour que personne n'attende et le nombre de matchs par joueur. Une requête trop lourde est refusée avant tout calcul.
- Corrections notables : un geste de transcription illisible ou refusé rend ``400`` avec son motif, et non plus ``500`` ; le démon est construit avec Go 1.27.4, qui corrige une faille de ``net/http`` (GO-2026-6859).
- Voir :ref:`headless_direction`, :ref:`headless_direction_gestures`, :ref:`headless` et :ref:`cli`.

0.53.0 (2026-11-09)
-------------------

- **Abandonner face à un double en transcription** : quand un double attend sa réponse, le bouton « Abandonner » s'allume pour le répondant, comme *r* puis *1*, *2*, *3* ou *4*. Un abandon simple, gammon ou backgammon vaut le videau d'avant l'offre, comme une passe ; l'abandon du match donne la partie et le match au doubleur.
- **Un clic dans la transcription pose le curseur d'un seul geste** : cliquer une cellule, ou appuyer sur *Fin*, déplace le curseur en un appel et un rendu du plateau, au lieu d'un par cellule franchie ; du bout au début d'un match de tournoi, le clic prenait plus d'une seconde. L'annulation le défait en un pas.
- Corrections notables : sous PostgreSQL sans ``--rls``, le mode par défaut de ``serve``, les statistiques par match, le score des coups à l'import, la recherche, Anki, l'entraînement et la maintenance nomment leur tenant dans leurs jointures ; depuis 0.51.0, ces requêtes parcouraient l'index de tous les tenants, et l'import ralentissait à mesure que la base grandissait.
- Voir :ref:`panneau_transcription`, :ref:`raccourcis` et :ref:`headless`.

0.52.0 (2026-11-09)
-------------------

- **gammonNet v1.9.0 analyse avec un réseau plus grand** : le réseau par défaut est ``strehl-prob5-768-768-256-256-256``, à cinq couches ; ``strehl-prob5-512-512-256-256`` reste embarqué à côté, sans servir aucune analyse. Une analyse gammonNet écrite par la version précédente est périmée : ``blunderdb analyze --stale``, ou la ligne *Analyses gammonNet périmées* de l'onglet *Maintenance*, la récrit. *(Remplacé en 0.69.0 : Grebe est le seul moteur d'analyse.)*
- **Le livre d'ouverture est calculé au réglage standard** : ses 32 scores (13 836 lignes) sont des rollouts de 1296 parties tronquées à 11 demi-coups, et non plus au réglage rapide. L'exercice Ouverture, ``train opening`` et les routes ``openingbook.*`` jugent contre ce livre ; sur les vingt scores de la grille, 28 meilleurs coups d'ouverture sur 480 changent, chaque fois pour un coup voisin.
- **Une vidéo mal multiplexée se répare d'elle-même** : quand le volet vidéo trouve des sauts fautifs dans un fichier .webm ou .mkv et que ``ffmpeg`` est installé, il en écrit une copie réparée sans réencodage, à côté de l'original ou dans le cache de blunderDB, puis la lit au même instant ; l'original n'est ni modifié ni supprimé.
- **Abandonner le match en transcription** : « Le match » rejoint les options d'abandon (*r* puis *4*, aussi dans le mode théâtre). L'adversaire gagne la partie en cours pour les points qui le mènent à la longueur du match, aucune action ne peut suivre, et le match s'enregistre et s'exporte gagné par lui.
- Corrections notables : une synchronisation dont l'envoi est arrêté par le plafond du serveur (402) n'affiche plus « Jamais synchronisée » quand la réception a abouti, et l'échec d'écriture de la date n'efface plus la raison de l'arrêt.
- Voir :ref:`panneau_matchs`, :ref:`manuel_entrainement`, :ref:`raccourcis` et :ref:`synchronisation_distante`.

0.51.0 (2026-11-06)
-------------------

- **Une bibliothèque se synchronise avec un serveur distant** : l'onglet *Synchronisation* des paramètres reçoit l'adresse du serveur et un jeton personnel, gardé dans le trousseau du système ; l'envoi puis la réception se font au démarrage ou sur demande, une page à la fois, la modification la plus récente l'emportant.
- **Une limite du serveur n'arrête pas la réception** : quand un plafond refuse l'envoi, l'envoi seul est suspendu et la réception continue ; un envoi trop gros est divisé jusqu'à un enregistrement, et ce qu'un serveur refuse reste listé dans l'onglet et retenté à chaque passage.
- **La recherche tient sur de très grosses bases** : une page se coupe sur les identifiants, ``search.countUpTo`` compte jusqu'à une borne, et de nouveaux index servent les filtres d'erreur, de plateau complet et de taux de gain.
- **Une base occupe environ moitié moins de place sur PostgreSQL** : colonnes plus étroites, journal des changements plus léger, clés fusionnées ; au démarrage, la migration réécrit au plus 512 Mo de positions et nomme l'étape manuelle au-delà.
- **Le journal se coupe pour un tenant** : ``changeset.setJournalOff`` l'arrête, ``changeset.export`` et ``changeset.import`` refusent alors par un code nommé, et le rallumer rend les objets écrits pendant la coupure.
- **La base reste au schéma 2.57.0** : les migrations de cette version ajoutent des index et rétrécissent des colonnes, sans changer le format d'un fichier SQLite.
- Voir :ref:`synchronisation_distante`, :ref:`headless` et :ref:`annexe_db_migration`.

0.50.0 (2026-11-05)
-------------------

- **La synchronisation couvre les paquets Anki, les transcriptions et les tournois** : ``changeset.export`` et ``changeset.import`` les échangent, avec les cartes d'un paquet, dans les deux sens ; à égalité de date, chaque famille fusionne sans perdre de donnée.
- **Un transfert sans commentaires n'emporte rien de privé** : ni la note du match, ni le nom du fichier source, ni le lien vidéo, ni le commentaire d'un tournoi ne partent ; le match reçu reste importé.
- **L'import est plus rapide sur PostgreSQL** : les positions s'écrivent par groupes, les statistiques d'un tenant se calculent dès ses premières lignes, et une position née d'un match daté porte la date du match.
- **Chaque fichier refusé à l'import porte un code stable** (``unknown_format``, ``truncated``, ``corrupt``, ``too_large``, ``empty`` ou ``internal``) en plus de son texte ; ``?report=deferred`` omet le rapport du dernier événement et ``imports.report`` le rend à la demande.
- **L'espace disque des imports est borné** : l'option ``--max-spool-bytes`` fixe ce que les imports en cours occupent ensemble, et une archive qui dépasse ce qu'elle annonce est refusée et effacée.
- **Une base passe au schéma 2.57.0** à l'ouverture.
- Corrections notables : ``imports.batch`` garde le tenant de la requête sous RLS, et ``imports.db`` n'échoue plus avec ``out of shared memory`` sur une base volumineuse.
- Voir :ref:`headless` et :ref:`annexe_db_migration`.

0.49.0 (2026-11-02)
-------------------

- **Deux bibliothèques se synchronisent** : côté serveur, ``changeset.export`` et ``changeset.import`` échangent ce qui a changé depuis un curseur, page par page, la dernière écriture gagnant. Une mise en corbeille voyage comme telle, et une note écrasée par l'import reste dans la corbeille.
- **Un dessin par position** : ``positions.drawing`` et ``positions.setDrawing`` posent des flèches et des cases sur une position ; le dessin suit les commentaires dans l'export et le transfert.
- **Le lien d'une variante à son origine** : ``positions.setDerivedFrom``, ``positions.derivedFrom`` et ``positions.variants`` disent de quelle position une autre est née, et par quel coup.
- **Un libellé par position** : ``positions.publicId`` et ``positions.setPublicId`` posent un libellé que blunderDB conserve sans l'interpréter.
- **Leçons et articles en Markdown** : ``lessons.markdown`` les exporte en texte, ``lessons.importMarkdown`` les crée depuis ce texte.
- **Une base passe au schéma 2.55.0** à l'ouverture, et tient désormais un journal de ses changements.
- Voir :ref:`headless` et :ref:`annexe_db_migration`.

0.48.0 (2026-11-02)
-------------------

- **L'application s'ouvre directement** : l'écran d'accueil disparaît ; le plateau et les panneaux sont visibles dès le démarrage, avec ou sans base. La dernière base se rouvre seule, et une base se crée ou s'ouvre depuis la barre d'outils ou l'état vide d'un panneau.
- **Des propositions pour les métadonnées d'une transcription** : l'événement et le lieu proposent ceux des matchs déjà en base, les plus fréquents d'abord ; le transcripteur propose les noms de joueurs. Choisir une proposition ne remplit que son champ, et un texte absent de la liste reste tel que tapé. En mode serveur, ``stats.matchTextValues`` rend ces valeurs.
- **Import d'une base .db : compter, puis plafonner** : ``import --type database --analyze`` et ``imports.dbAnalyze`` comptent ce que le fichier apporterait sans rien importer. ``--max-positions N`` et ``max_positions`` emportent au plus *N* positions ; un match, une collection, une leçon ou un paquet Anki qui touche une position laissée de côté est laissé de côté en entier, et un import ultérieur sans plafond apporte complet ce qui manquait. En mode serveur, le premier événement ``progress`` d'``imports.db`` annonce ``total_positions`` avant toute écriture.
- **Côté serveur** : ``training.generateBearoff`` et ``training.generateEvaluation`` rendent des questions des exercices Bearoff et Évaluation avec leur vérité (EPC ; chance de gain, verdict du videau, régime), à partir de la source ``pool``, ``board`` ou ``library`` du tenant. Une ``seed`` rend les questions rejouables ; le nombre de questions par appel est borné (50 et 10) et Évaluation passe par les travailleurs d'analyse partagés, comptée dans le quota d'analyse.
- ``transcribe --marks`` écrit le manifeste des repères des vidéos locales, une ligne JSON par coup horodaté ; ``--match`` le limite à un match.
- **Un identifiant stable pour chaque objet** : la base passe au schéma 2.51.0 ; chaque position, commentaire, collection, match, transcription, leçon et carte Anki porte un UUID, et les identifiants entiers ne changent pas. Deux bases migrées séparément donnent le même UUID à un même objet.
- **Corrections notables** : un match gagné en transcription n'attend plus rien : le plateau reste sur la dernière position, au score de la dernière partie, aucune action ne s'écrit à la suite, et la relecture et les corrections restent possibles ; le zoom ne fait plus disparaître les lignes des listes ; la fiche d'un match se redimensionne par une poignée, et sa largeur est retenue ; un quiz et ``duel move`` reconnaissent un coup au plateau qu'il atteint, quelle que soit sa notation ; un dossier surveillé nomme la base qu'il refuse parce qu'elle demande un blunderDB plus récent ; une position, une collection ou un commentaire restauré depuis la corbeille retrouve son UUID.
- Voir :ref:`panneau_matchs`, :ref:`cli` et :ref:`headless`.

0.47.0 (2026-10-26)
-------------------

- **Une base ouverte par 0.47.0 ne sert plus aux versions antérieures** : elle passe au schéma 2.50.0, sans retour, et n'est plus utilisable avec blunderDB 0.46.x ou une version plus ancienne. Gardez une copie du fichier avant de l'ouvrir si vous devez encore vous en servir avec une ancienne version. La migration recalcule les colonnes d'analyse et de coup de toute la base (:ref:`annexe_db_migration`).
- **La migration se suit et s'annule** : avec *CTRL-O* comme dans un nouveau groupe, la barre d'état affiche l'étape en cours et sa progression, et *Échap* l'annule. Après une ouverture annulée ou échouée, *CTRL-O* rouvre la bibliothèque que le groupe portait.
- **Une base plus récente que le binaire est refusée** : chaque base note la version de schéma minimale qu'un blunderDB doit lire pour l'ouvrir ; en deçà, l'interface, la ligne de commande, ``serve`` et ``migrate`` refusent de l'ouvrir, et un import refuse une source trop récente, avec un message traduit qui donne la version requise. La base reste intacte.
- **Recherche par distance au gain** : ``aw`` borne les points qu'il reste au joueur pour gagner le match, ``AW`` ceux de l'adversaire, quelle que soit la longueur du match (``aw:2 AW:4``, ``aw<5``) ; ``cr`` retient le jeu Crawford, ``pcr`` les jeux qui le suivent. En ligne de commande : ``--away``, ``--opponent-away`` et ``--crawford game|post``.
- **Recherche par difficulté de la décision** : ``mg`` borne l'écart, en millipoints, entre le meilleur choix et le suivant dans l'analyse enregistrée (``mg<20`` : une décision serrée, ``mg>100`` : une évidence) ; ``E<1 mg<20`` retient les décisions serrées bien jouées. En ligne de commande : ``--margin``.
- **Les écritures d'un autre programme sont relues** : ce que ``blunderdb`` en ligne de commande ou un démon ``serve`` écrit dans une bibliothèque ouverte apparaît dans l'interface quand la fenêtre revient au premier plan, ou quelques secondes après la fin de l'écriture.
- **Retraits** : la base d'exemple (commande ``demo``) et les visites guidées (commande ``tour``) ; le bouton *Noter les coups* de l'onglet *Maintenance*, ``repair --move-errors`` et la route ``matches.scoreMoves``, sans objet puisque l'erreur d'un coup joué est tenue à chaque écriture.
- **Corrections notables** : une décision de videau compte une fois, quelle que soit sa graphie (« Double No » est lu comme pas de double) ; les coups copiés avec les matchs comptent dans les colonnes d'analyse ; la signature et l'origine d'un commentaire traversent l'export JSON ; l'export ``.apkg`` est plus rapide et consomme moins de mémoire ; le bandeau de fin d'un rollout reste affiché ; le compactage d'une base attend un ``serve`` ou un ``migrate`` ouvert sur le même fichier ; ``analyses.save``, ``analyses.merge`` et ``analyses.load`` du mode serveur se comportent comme l'application ; sur PostgreSQL, une écriture refusée pour un tenant renvoie son erreur.
- Voir :ref:`cmd_mode`, :ref:`groupes_bibliotheques` et :ref:`cli_bibliotheque_chapitre`.

0.46.0 (2026-10-23)
-------------------

- **gammonNet v1.8.1, en demi-précision** : le réseau embarqué est stocké en float16 (format BGN6) et l'application pèse 1,1 Mo de moins. Le moteur change de version : toute analyse gammonNet enregistrée auparavant est périmée, et ``blunderdb analyze --stale`` ou la ligne *Analyses gammonNet périmées* de l'onglet *Maintenance* la récrit. *(Remplacé en 0.69.0 : Grebe est le seul moteur d'analyse.)*
- **Les mêmes évaluations sur toutes les machines** : une analyse gammonNet donne le même résultat au bit près sur un processeur x86-64 ou ARM (arm64). *(Remplacé en 0.69.0 : Grebe est le seul moteur d'analyse.)*
- **Le panneau Autres bases** (*CTRL-MAJ-A*, qui remplace l'onglet Ailleurs) est le poste d'échange entre les bases ouvertes : pour chacune, il dit si la position y est *présente*, *absente* ou *présente avec une autre analyse*, et la copie dans un sens ou dans l'autre (*Copier vers …*, *Récupérer depuis …*) sans écraser l'analyse que la base d'arrivée tient déjà. Le lot, en bas du panneau, remplace le panier : *MAJ-B* et le groupe *Envoyer* du menu contextuel y mettent positions, matchs et tournois, copiés en une fois vers la base d'arrivée choisie.
- **Le panneau Autres bases suit la sélection** : pour le match, le tournoi, la collection ou la leçon sélectionné dans son panneau, il dit si chaque autre base le contient déjà, avec ce qu'il y contient, et propose de le copier. ``blunderdb elsewhere --match``, ``--tournament``, ``--collection`` ou ``--lesson`` et la route ``across.objectElsewhere`` répondent de même.
- **Annuler une copie** : chaque copie de la session entre deux bases — position, match, tournoi, collection ou lot — s'annule depuis la barre d'état (*Annuler la copie (n)*), la plus récente d'abord. L'annulation ne retire que ce que la copie a créé, et se refuse si ce qu'elle a créé a changé depuis.
- **L'écran partagé coupe la seule zone du plateau en deux** : chaque volet garde sa base et son côté, le volet actif est cerné de sa couleur et l'autre atténué ; un clic ou *CTRL-ALT-← / →* change de volet, glisser une position d'un volet sur l'autre la copie, et les panneaux comme la barre d'état suivent la base active.
- **Le menu contextuel en sous-menus** : le plateau et les lignes des panneaux Matchs, Tournois et Collections tirent leurs actions d'un même catalogue, rangées en sous-menus (▸) que les flèches du clavier parcourent. *Marquer vue* ou *Démarquer* selon que la position est marquée, *Copier l'ID GNUbg* donne l'ID de position et de match que GNU Backgammon charge, *Ouvrir le match à ce coup* ouvre le premier match qui a joué la position. ``blunderdb gnubgid`` et la route ``positions.gnubgId`` calculent le même ID.
- **Les onglets** : quand ils ne tiennent plus dans la largeur, la rangée défile entre deux flèches, un dégradé marque le bord où des onglets sont cachés et le menu *Toutes les vues* (*∨*) liste les vues de chaque base. Glisser un onglet réordonne les vues de son groupe, glisser un en-tête de groupe déplace le groupe entier.
- **CTRL-S enregistre aussi l'évaluation gammonNet affichée** dans le panneau Eval : le verdict du plateau (les coups avec des dés, le videau sinon) est écrit avec la position ; une analyse que la base tient déjà est conservée telle quelle.
- **Les nombres de Neil exacts pour chaque n de 3 à 25** dans le panneau Données de référence, en fraction exacte, les points d'ancrage en caractères droits et les valeurs interpolées en italique.
- **Transcription** : les coups candidats d'un jet sont tous ses coups légaux, classés au 0-ply ; le bouton *Importer* (touche *i* dans la liste des brouillons) ouvre un fichier ``.mat`` ou un document de transcription comme brouillon, ce que fait aussi la route ``transcriptions.import`` ; l'état d'une transcription rendu par le serveur porte ``video_source``, les repères et les durées de chaque action.
- **Statistiques** : ``stats summary`` et la route ``stats.summary`` rendent la part publique des statistiques, sans les pires erreurs ni le détail par match ; ``stats windows --by-phase`` (``stats.prByWindow``) découpe chaque fenêtre par phase de jeu ; ``list --type timeerrors --ids`` (``stats.timeErrors``) se restreint à une liste de matchs ; la route ``stats.tournamentReviews`` rend la revue de plusieurs joueurs en un appel.
- **Direction de tournoi** : un barème de prix en pourcentages se paie à l'unité, par la méthode du plus fort reste ; la somme versée égale la somme à distribuer arrondie, et un barème décroissant donne des montants décroissants.
- Corrections notables : la commande ``#tag`` garde le ``#`` dans le commentaire, que la recherche ``#tag`` retrouve, et n'ajoute pas une étiquette déjà présente, ponctuation finale comprise ; le rattrapage d'analyse comble aussi les positions dont l'analyse ne porte que l'XGID ; changer de groupe ne fait plus bouger le plateau.
- Voir :ref:`vue_ailleurs`, :ref:`menu_contextuel_actions`, :ref:`groupes_bibliotheques`, :ref:`panneau_reference`, :ref:`panneau_transcription`, :ref:`diriger_un_tournoi` et :ref:`headless`.

0.45.0 (2026-10-21)
-------------------

- **Plusieurs bibliothèques ouvertes à la fois** : chaque base ouverte forme un groupe d'onglets, sous un en-tête de couleur au nom du fichier, et cliquer un onglet d'un autre groupe active sa bibliothèque et cette vue d'un seul geste. *CTRL-MAJ-O* ou ``open_group`` ouvre une base dans un nouveau groupe, *CTRL-MAJ-Page préc.* / *Page suiv.* passent d'une bibliothèque à l'autre ; l'import, le dossier surveillé et l'analyse par lots restent attachés à la bibliothèque qui les a lancés.
- **Copier d'une bibliothèque dans une autre** : une position, un match, une collection ou une leçon glissés sur l'en-tête d'un autre groupe y sont copiés en fond ; *MAJ-B* remplit un panier versé en une fois, et un cadenas interdit d'écrire dans un groupe. ``blunderdb transfer`` et la route ``across.transferPull`` du serveur font la même copie.
- **L'onglet Ailleurs** (*CTRL-MAJ-A*) dit, pour la position affichée, ce qu'en savent les autres bibliothèques ouvertes : analyse jugée avec les seuils de la bibliothèque active, table d'équité différente signalée, commentaires et leur signataire, matchs où elle a été jouée, positions voisines ; tenir la touche *x* dessine la position de l'autre bibliothèque à la place du plateau. ``blunderdb elsewhere`` et la route ``across.positionElsewhere`` en sont les autres formes.
- **L'écran partagé** (bouton ◫, *CTRL-MAJ-X*) montre côte à côte le groupe actif et une visionneuse en lecture d'un autre groupe ; cliquer la visionneuse échange les rôles. Il demande au moins 1280 pixels de large.
- **Synchroniser deux machines** : un export incrémental (``export --type database --incremental``) n'emporte que ce qui est entré depuis le précédent export vers la même destination, et le dossier surveillé fusionne les ``.db`` qui y arrivent ; seuls les ajouts voyagent.
- **Les commentaires sont signés** : un export marqué signe vos commentaires avec votre identité d'émetteur, et le destinataire voit qui les a écrits et s'ils ont été altérés en chemin.
- **Le panneau Données de référence** (*CTRL-MAJ-R*, ``reference`` ou ``ref``) réunit la MET Kazaross-XG2, les points de prise (videaux 2 et 4, vivant et mort côte à côte), les valeurs du gammon (videaux 1, 2 et 4), une vue agrégée par score et les nombres de Neil, consultables sans base et pendant un Duel ; ``met``, ``tp…`` et ``gv…`` l'ouvrent sur leur onglet.
- **Exporter une leçon en page HTML autonome** : titre, description, chaque étape avec son texte et son plateau, l'analyse de chaque position repliée comme une réponse de quiz. ``blunderdb lesson export --html`` et la route ``lessons.html`` du serveur produisent la même page.
- **Afficher un tournoi sur le réseau du club** : la Direction lance un petit serveur web et montre le QR code de son adresse ; un téléphone du même réseau y suit l'arbre, les appariements, les résultats et le classement, mis à jour toutes les dix secondes.
- **Plus rapide** : l'application démarre plus vite et pèse 3 Mo de moins ; le filtre E (``E>n``) ne compare plus les coups de chaque position, les statistiques d'étude (``stats effect``), les exports CSV et l'export d'une base vont plus vite, et l'export écrit des analyses environ cinq fois plus petites ; le panneau Matchs garde son tri et son filtre d'une bascule à l'autre, et l'aide intégrée se rouvre sans attendre. Les statistiques par match d'une base se calculent en fond dès l'ouverture, au lieu de retenir les panneaux Tournois et Joueurs.
- **Côté serveur** : ``blunderdb call --backend remote --dsn <URL>`` fait passer ses appels par un démon ``serve`` ; le démon SQLite chargé répond 503 avec ``Retry-After`` au lieu d'une erreur interne, ``--heavy-slots`` borne les lectures lourdes simultanées, et les statistiques par match se remplissent au démarrage. ``blunderdb migrate`` copie par lots (sept minutes au lieu de plus de deux heures sur une base de 300 000 positions) et emporte aussi les leçons.
- Corrections notables : rouvrir l'aide intégrée ne la fige plus ; modifier, supprimer ou figer une collection inexistante est refusé comme tel par le serveur, et non plus par une erreur interne ou un faux succès.
- Voir :ref:`groupes_bibliotheques`, :ref:`vue_ailleurs`, :ref:`synchroniser_deux_machines`, :ref:`panneau_reference`, :ref:`lecons`, :ref:`diriger_un_tournoi`, :ref:`cli_transfer` et :ref:`headless`.

0.44.0 (2026-10-19)
-------------------

- **L'exercice Ouverture choisit entre deux modes** : *Catégories XG* (*Money*, *DMP*, *Gammon save* et *Gammon go*, combinables) ou *Match en 5*, qui tire un score à égalité parmi les vingt-cinq scores d'un match en 5 points, DMP et parties Crawford compris, sans score à choisir. La grille des scores de match en 7 disparaît.
- **Le livre d'ouverture embarqué tient les vingt-cinq scores d'un match en 5** : 2-4, 4-2, 2-5, 5-2, 3-5, 5-3 et les parties Crawford 1-3, 3-1, 1-5 et 5-1 s'ajoutent ; ``blunderdb openingbook`` et les routes ``openingbook.*`` du serveur les servent comme les autres scores.
- **Côté serveur** : ``search.find`` trie par compte de pips et par date, ``analyses.queueStatus`` décrit la file d'analyse, les statistiques se filtrent par adversaire, ``positions.setIndividuallyImported`` lève la marque « apportée à la main » d'une position, et ``matches.lastVisited`` rend le dernier match visité, non plus le dernier importé ; ``blunderdb stats`` prend ``--opponent``.
- Voir :ref:`panneau_entrainement`, :ref:`cli_openingbook` et :ref:`api_reference`.

0.43.0 (2026-10-18)
-------------------

- **L'exercice Ouverture tire par catégories** : *Money*, *DMP*, *Gammon save* (l'ouvreur à 1 away Crawford, le répondeur à 2 away) et *Gammon go* (l'inverse), une catégorie à égalité avec les autres puis un de ses scores ; la consigne nomme la catégorie à côté du score. La grille des scores de match en 7 reste une option, décochée d'emblée, parce que de 4 à 7 away les meilleurs coups changent à peine d'un score à l'autre.
- **Le livre d'ouverture embarqué tient la partie d'argent et le DMP** : ``blunderdb openingbook`` et les routes ``openingbook.*`` du serveur les servent comme les autres scores.
- Voir :ref:`panneau_entrainement`, :ref:`cli_openingbook` et :ref:`metrique_livre_ouverture`.

0.42.0 (2026-10-17)
-------------------

- **Quel coup à ce score ? L'exercice Ouverture** : l'onglet Entraînement pose le coup d'ouverture (*1st roll*) ou la réponse (*2nd roll*) d'une partie à un score, joué au plateau et jugé contre un livre d'ouverture embarqué, calculé par les rollouts de blunderDB sur vingt scores ; tout coup à égalité avec le meilleur est juste, et en *2nd roll* le coup d'ouverture déjà joué est tiré parmi ceux-là. Le verdict est une marque juste ou faux et le tableau des candidats du livre. ``train opening``, ``blunderdb openingbook`` et les routes ``openingbook.*`` du serveur en sont les autres formes.
- **ENTRÉE enchaîne les questions d'entraînement** : pendant une *Décision* ou une *Ouverture*, ENTRÉE valide le coup joué au plateau, où que soit le focus hors d'un champ, d'un bouton ou d'une fenêtre, puis passe à la question suivante, ou termine la séance, une fois le verdict affiché ; deux appuis rapprochés ne notent pas la réponse deux fois.
- **Côté serveur** : la route ``matches.byPosition`` liste les matchs où un coup a été joué sur une position, et l'import d'un fichier XG dans une base PostgreSQL fait deux fois moins de requêtes par position et va deux fois plus vite.
- Corrections notables : un fichier de match dont une position porte seize pions d'un camp est refusé par le serveur comme invalide, et non plus par une erreur interne.
- Voir :ref:`panneau_entrainement`, :ref:`raccourcis`, :ref:`cli_openingbook`, :ref:`metrique_livre_ouverture` et :ref:`api_reference`.

0.41.0 (2026-10-16)
-------------------

- **Lire une position depuis une capture d'écran** : coller, glisser ou ouvrir une capture du plateau d'eXtreme Gammon sur le plateau d'édition en lit les pions, les dés, le videau et le score, sans modèle appris ; les lectures douteuses sont cerclées sur le plateau et rien n'est enregistré avant le geste habituel. ``blunderdb capture`` et la route ``positions.fromImage`` du serveur en sont les autres formes.
- **Le joueur principal et la fenêtre Gérer les joueurs** : l'étoile d'un joueur le désigne comme joueur principal, placé au siège 1 à l'import, et propose d'inverser en une fois les matchs où il joue en face ; la fenêtre liste les joueurs avec leurs alias (× défait une fusion) et leurs nombres de matchs, qui ouvrent ces matchs. ``blunderdb players main`` et ``players matches`` ainsi que les routes ``players.main.*`` en sont les autres formes. Dans le panneau Tournois, le PR et le MWC d'une ligne sont ceux du joueur principal dès qu'il y a joué.
- **Importer une base reprend aussi les matchs** : avec leurs parties, coups, analyses et origine, les tournois (avec leur Direction et leur Rencontre), les brouillons de transcription et les alias de joueurs, sans doublon et sans rien changer au réimport du même fichier ; une collection vivante ou un filtre enregistré qui désigne des lignes par leur numéro est renuméroté pour la base qui reçoit. ``blunderdb import --type database`` et le serveur font de même.
- **Un aperçu avant d'exporter** : la fenêtre d'export compte, famille par famille, ce que le fichier contiendra, avant de l'écrire ; ``blunderdb export --plan`` et la route ``exports.plan`` en donnent le même compte. Un tournoi choisi emporte toujours ses matchs, et la Direction et la Rencontre d'un tournoi partent avec lui.
- **Annuler la dernière révision Anki** : le bouton **Annuler** de la révision, ou la touche *u*, reprend la dernière note de la séance et remontre la carte ; ``blunderdb anki card --action undo`` et la route ``anki.undoReview`` du serveur font le même geste.
- **La recherche gammonNet s'étale sur les cœurs libres** : gammonNet v1.8.0 découpe une recherche à 2 plis et plus sur plusieurs cœurs, avec les mêmes chiffres que sur un seul ; tous les calculs d'un processus (analyse, lot, panneaux, serveur) puisent dans un seul budget de cœurs, et le serveur compte à une unité le temps de chaque cœur qu'elle occupe. *(Remplacé en 0.69.0 : Grebe est le seul moteur d'analyse.)*
- **Cocher les joueurs dans la légende des graphes d'un match** : décocher un joueur masque ses marques dans les trois graphes, et le survol, le clic et les flèches ne visent plus que l'autre ; le réglage est retenu par match.
- **Les comptes des statistiques ouvrent leurs positions** : les panneaux Biais, Avant/après et Temps ajoutent à chaque compte de décisions une colonne *Positions* qui ouvre les positions distinctes concernées.
- **Une transcription plus lisible** : la touche chiffrée dit son effet par un indicateur de mode (Saisie ou Édition) et l'effet d'*Entrée* ; les flèches du plateau suivent le coup écrit dans la décision sous le curseur, en gris, et un pas illégal est dessiné en rouge pointillé ; choisir la première ligne de l'analyse remplace la décision.
- **La vidéo ne fige plus l'application** : le volet vidéo reprend sa lecture après un saut qui n'aboutit pas, ne recharge jamais une vidéo en pause, et nomme les greffons GStreamer manquants ; un fichier ``.webm`` ou ``.mkv`` mal multiplexé est annoncé à l'ouverture avec la commande ``ffmpeg`` qui le répare sans réencodage.
- Corrections notables : un coup joué est apparié à ses candidats par le plateau où il arrive et non par sa notation, de sorte que deux coups de même forme mais de prises différentes ne sont plus confondus ; une capture d'écran à échelle fractionnaire est lue juste ; une vidéo en pause n'est plus rechargée.
- Voir :ref:`manuel`, :ref:`raccourcis`, :ref:`cli`, :ref:`headless` et :ref:`api_reference`.

0.40.0 (2026-10-12)
-------------------

- **La recherche gammonNet à 3 et 4 plis va plusieurs fois plus vite** : une seule réplique par nœud intérieur, et une racine étagée qui ne pousse à la pleine profondeur que les meilleurs candidats d'un classement à 2 plis ; le moteur passe à gammonNet v1.7.0. Toute analyse gammonNet écrite avant est périmée et se récrit par la ligne *Analyses gammonNet périmées* de l'onglet *Maintenance* ; un rollout dont la politique joue à 3 plis ne donne plus les mêmes chiffres. *(Remplacé en 0.69.0 : Grebe est le seul moteur d'analyse.)*
- **Une analyse gammonNet s'annule en cours de recherche** : la barre d'état affiche sa profondeur et sa progression, et son bouton d'annulation interrompt aussi une recherche profonde déjà commencée, dans l'interface, la ligne de commande et le serveur.
- **L'onglet Maintenance** de la configuration montre l'état de santé de la base, une ligne par opération (positions sans analyse, analyses gammonNet périmées, matchs sans statistiques, espace récupérable…) avec son compte, sa dernière exécution et son action ; rien n'y est lancé tout seul, et ``blunderdb maintenance`` et les routes ``maintenance.*`` du serveur en sont les autres formes. Ouvrir une base n'y écrit plus rien : les statistiques d'un match se calculent à leur première lecture ou depuis cet onglet.
- **Une seule opération longue écrit dans la base à la fois** : pendant une opération de maintenance, une analyse gammonNet ou un rollout, une autre action est refusée avec le nom de celle qui occupe la base, et une analyse automatique (après un import, une transcription ou un Duel) attend son tour.
- **L'export Anki .apkg** : un paquet d'étude ou une collection s'écrit en paquet Anki ``.apkg``, que l'application Anki importe sur ordinateur ou téléphone (AnkiDroid, AnkiMobile) ; chaque position devient une carte, le plateau, le score, le videau et les dés au recto, le meilleur coup ou la bonne décision de videau, son équité et l'erreur du coup joué au verso. Le bouton d'export du panneau Anki, ``blunderdb anki export`` et la route ``anki.exportApkg`` du serveur en sont les trois formes, et un réexport met les cartes à jour dans Anki au lieu de les dupliquer.
- **Le Duel part d'où l'on veut** : la bande d'en-tête du panneau Duel règle le Départ — la position initiale, ou le plateau édité comme dans le panneau Eval, son score et les champs du score ne faisant qu'un —, joue les dés du plateau ou les fait relancer, et place la décision de videau avant ou après le lancer ; *Une seule partie* arrête le Duel à la fin de sa première partie, pour s'entraîner à un score. ``blunderdb duel create`` prend ``--away``, ``--reroll``, ``--after-cube`` et ``--single-game``.
- **Les cadences en minutes par point** : Standard (2 min par point + 12 s), Speed (0,4 min par point + 10 s) ou une cadence enregistrée sous un nom ; la réserve de chaque joueur se rapporte à la longueur du match, ou à ce qui reste à jouer depuis un score de départ.
- **Le pipcount masqué pendant un Duel** : décoché au lancement, il reste caché même par le bouton de la barre d'outils ou *P*, et revient à la sortie du Duel.
- **Faire pivoter la vidéo** : le bouton ⟳ de la barre vidéo, présent aussi dans la barre du mode théâtre, ou la touche *o* tourne la vidéo d'un quart de tour, fichier local comme lien YouTube ; l'angle est retenu pour le brouillon, sur cet ordinateur.
- **La date d'un tournoi déduite de ses matchs** : un tournoi sans date prend celle de son plus ancien match, affichée en grisé et proposée par le formulaire d'édition, sans être écrite dans la base ; chaque ligne du panneau Tournois commence par # et Date comme dans le panneau Matchs, et la Progression range les tournois dans l'ordre chronologique.
- **La fiche du match dans le panneau Tournois** : un clic sur un match d'un tournoi affiche sous la table la fiche du panneau Matchs, avec ses onglets, et un champ de filtre restreint la liste des tournois à la frappe.
- **Toute la bibliothèque s'exporte de la même façon partout** : la nouvelle fenêtre d'export — une ligne par famille avec son compte, le fichier choisi en dernier —, ``blunderdb export --type database`` et le serveur emportent les mêmes familles : matchs avec leurs brouillons de transcription et les alias de leurs joueurs et événements, collections, tournois, paquets Anki avec ou sans leur historique de révision (``--anki-history``, cartes suspendues comprises), chacune pouvant être retirée ou restreinte à des identifiants (``--match-ids``, ``--tournament-ids``…). Une collection vivante ou un filtre enregistré qui désigne des positions, des matchs ou des tournois par leur numéro est renuméroté pour le fichier, et une collection vivante y est évaluée sous le plafond de 5 000 positions ; le fichier source et la vidéo locale d'un match partent réduits à leur nom, une URL de vidéo sans les identifiants qu'elle porte. Une liste filtrée n'exporte que les matchs où ses positions ont été jouées, chacun avec toutes ses positions.
- **Réparer un match depuis son fichier source** : le bouton ⟲ de la ligne *Fichier source* de la fiche, ou ``blunderdb match repair``, relit le fichier et réécrit les positions, les analyses et les erreurs du match comme un import neuf, en gardant ce qui a été saisi depuis (tournoi, noms, inversion des joueurs, commentaires, transcription, vidéo et repères) et les analyses plus profondes ; ``match repair --list`` trouve les matchs qui diffèrent de leur fichier, et la route ``matches.repair`` fait le même geste sur le serveur.
- **Le panneau Stats** : un seul filtre, partagé par tous les onglets, avec un champ joueur qui cherche à la frappe ; le filtre de dates compte son dernier jour en entier, et le filtre *Moteur* est un menu des moteurs présents dans les analyses de la base (``blunderdb stats engines``). Chaque tableau se trie et se filtre par colonne (``>500``, ``3-7``…), et son tri est retenu. Chaque compte ouvre exactement ce qu'il compte — matchs, tournois, positions, blunders —, la ligne d'un joueur le place dans le filtre, et l'en-tête d'un match, la barre d'analyse et un tournoi ouvrent Stats sur eux ; ``blunderdb stats matches`` et ``stats tournaments`` donnent les matchs et les tournois qu'un chiffre compte. Le classement quitte l'onglet Corpus pour l'onglet Joueurs, trié par PR (``stats ranking`` le donne toujours en ligne de commande) ; la ligne survolée d'un tableau est teintée.
- **La fenêtre Fusion de joueurs reste ouverte** entre deux fusions ; *Fermer* ou *ÉCHAP* la referme.
- **La danse se saisit d'une touche dans la Transcription** : quand le joueur au trait est sur la barre, *f* saisit un jet qui ne le fait pas rentrer — le premier, non-doubles d'abord — et la main passe sans coup à taper ; hors de la barre, ou si tous les jets rentrent, rien n'est saisi et la barre d'état le dit.
- **L'abandon se saisit d'une touche dans la Transcription** : *r* ouvre le choix du niveau (simple, gammon, backgammon) ; dans le mode théâtre, une petite fenêtre le propose, et les touches *1*, *2* et *3* le valident.
- **Le coup se joue sur le mini-plateau du mode théâtre** : mêmes gestes que sur le plateau, clic droit pour reprendre le coup ; les flèches du coup précédent s'effacent dès le premier pas.
- **La case Post-Crawford de la Transcription** apparaît au score de départ quand un joueur est à L-1 ; chaque marque d'incohérence de la transcription affiche sa raison.
- **L'échelle de l'interface se règle au clavier** : *Ctrl++*, *Ctrl+-* et *Ctrl+0* l'agrandissent, la réduisent et la rétablissent, comme dans un navigateur ; l'interface zoomée occupe toute la fenêtre.
- **Le rollout passe sur MAJ-R** ; *r* reste la position aléatoire.
- Corrections notables : inverser les joueurs d'un match, en 0.39.0 et avant, remplaçait ses positions par d'autres, sans analyse, et retirait ses décisions du PR, de la MWC et de L₇ ; l'inversion ne touche plus qu'aux noms et aux sièges et garde les analyses et les chiffres au bit près, et un match déjà abîmé se répare depuis son fichier source par ``match repair`` ou le bouton ⟲ de sa fiche. gammonNet ne déborde plus sur un doublet aux très nombreux coups, qui faisait échouer un rollout non tronqué ; la courbe « PR par match » s'affiche sous Linux ; un compte de positions du panneau Stats quitte le mode match avant d'ouvrir sa liste ; ouvrir un tournoi depuis Stats le sélectionne dans le panneau Tournois ; la carte d'un export ``.apkg`` nomme la partie Crawford et post-Crawford ; le mini-plateau du mode théâtre suit l'orientation du plateau principal ; un clic sur l'historique de la transcription n'est plus déplacé par la vidéo qui joue, et les sauts vidéo sont bornés et sérialisés ; une correction ne laisse plus de pions surnuméraires, et la chaîne des positions suivantes est recalculée après une modification.
- Voir :ref:`manuel`, :ref:`cli` et :ref:`headless`.

0.39.0 (2026-10-10)
-------------------

- **La vidéo d'un match** : un fichier local ou un lien YouTube s'attache à un match, et le panneau Matchs ouvre la vidéo une seconde avant le jet de la décision étudiée (icône de la ligne ou touche *v*).
- **La vidéo à côté du plateau** : la zone du plateau se partage entre la vidéo et le plateau, de part et d'autre d'une poignée dont la place est retenue ; ⇄ ou la poignée choisit le côté de la vidéo, *[* et *]* règlent sa vitesse, qu'un grand indicateur affiche au centre de la vidéo.
- **La Transcription suit une vidéo** : le volet vidéo pose les repères de chaque action (instant du jet, instant de l'action), *ESPACE*, *MAJ* avec les flèches, *v* et *MAJ-V* pilotent la lecture et les repères, un clic sur une cellule amène la vidéo à son repère, et le Curseur suit la vidéo pendant la lecture.
- **La durée de chaque coup** se lit dans une colonne de la transcription, déduite des repères ; un coup sans instant d'action a une durée estimée, affichée comme les autres.
- **La barre de la Transcription** se lit en trois groupes : les brouillons, la saisie avec le menu *Vidéo* (fichier local, lien YouTube, retirer la vidéo), puis *Terminer*, *Abandonner* et un menu ⋯ qui tient le texte et l'export ``.mat``.
- **Le mode théâtre** : *F11* passe la fenêtre en plein écran avec la vidéo, un mini-plateau flottant par-dessus, le clavier de saisie restant actif.
- **La fiche d'un match en onglets** : l'en-tête et la synthèse du bilan par joueur restent en haut, et dessous les onglets *Transcription*, *Graphes*, *À revoir*, *Détails*, *Infos* et *Stats* défilent chacun seul ; l'onglet choisi est retenu, et les graphiques se partagent la hauteur de l'onglet *Graphes*.
- **Le bilan du match** : les décisions à revoir, le résultat ajusté de la chance converti en MWC, le rythme des erreurs (précipitées ou réfléchies, à la médiane des durées du joueur) et le PR et la perte L₇ avec leurs intervalles ; ``blunderdb match --format summary`` et la route ``stats.matchReview`` le donnent aussi.
- **La perte MWC rapportée à un match en 7 points** (L₇) se lit à côté du PR dans la liste des matchs, les statistiques du match, les tournois, le tableau de bord et la progression, ainsi que dans ``blunderdb stats``, ``stats progression`` et ``match``.
- **La difficulté de chaque décision** et l'**erreur évitable** : la transcription et le graphique de perte les montrent, et l'en-tête du match donne par joueur la difficulté, l'excès, le ratio et le nombre d'erreurs évitables.
- **Un intervalle à 95 %** accompagne le PR et chaque cellule des ventilations, rééchantillonné par matchs.
- **Le bilan d'un tournoi** : le bouton *Bilan* du panneau Tournois compare le tournoi d'un joueur à son niveau habituel, ventilé par ronde, par rang de décision, aux scores de pression et par rythme, puis par familles d'erreurs ; ``blunderdb stats tournament`` et le serveur le donnent aussi.
- **La carte Plan d'étude** du tableau de bord classe les familles d'erreurs par MWC récupérable, et chacune alimente la file d'étude, un quiz ou un paquet Anki ; ``blunderdb stats plan`` en est la forme en ligne de commande.
- **Avant/après l'étude et biais signés** : le tableau de bord mesure si ce qui a été étudié coûte moins en match, et dans quel sens le joueur se trompe ; ``blunderdb stats effect`` et ``stats biases`` les donnent aussi.
- **Les positions de référence** : le bouton *Proposer…* du panneau Collections propose les positions à étudier sur une portée (base, match en cours, tournoi, filtre des Statistiques), pour en faire une collection, un paquet Anki ou un quiz ; ``blunderdb collection suggest`` en est l'autre forme.
- **Un match passe par la corbeille** : supprimé, il se restaure à l'identique, avec son numéro, sa date d'import, ses parties, ses analyses et ses positions ; ``blunderdb trash delete --kind match`` fait le même geste.
- **Une page Métriques** donne la définition, la formule et les limites de chaque mesure : erreur, PR, perte MWC, difficulté, intervalles, bilans, plan d'étude, positions de référence, avant/après et biais.
- **Un coup se saisit au plateau de la même façon partout** : dans le Duel, l'Entraînement, la réponse au damier d'Anki et la Transcription, un clic sur un pion le joue avec le dé de gauche encore libre, un clic sur les dés intervertit leur ordre puis valide le coup achevé, comme *ENTRÉE*, et le clic droit reprend le coup en cours ; la saisie source puis destination disparaît.
- **Anki et l'Entraînement valident au plateau** : *ENTRÉE* ou un clic sur les dés juge le coup joué, à la place du bouton *Valider*.
- **La Transcription demande les dés avant le coup** : sans dés saisis, le damier ne joue rien ; les deux dés saisis, le coup se joue au plateau comme dans les autres modes.
- **Évaluer dans un nouvel onglet** : le clic droit sur le plateau ouvre une vue *Variante de #n* dans le panneau Eval, sur la position affichée, et la vue d'origine garde sa position, sa liste et son analyse ; chaque vue retrouve son propre plateau d'Eval.
- **Le défi** : le bouton *Défi* de la barre d'outils (touche *m*) recouvre l'analyse du panneau Analyse jusqu'à un clic, à chaque changement de position ; en revue de match, il masque aussi les marques, les pertes et la difficulté de la liste des coups.
- **Chaque compte de positions s'ouvre d'un clic** : les colonnes *Positions* et *Bourdes* des ventilations, les familles du plan d'étude (devenu une liste d'actions *Étudier*, *Quiz*, *Anki*), les compteurs d'un paquet Anki (dues, nouvelles, en cours, en révision), le compte d'un tournoi et les marques d'une partie chargent exactement les positions comptées.
- **Les panneaux partagent une même bande d'en-tête** : titre, compteur et filtres à gauche, action primaire au bout droit (*Rechercher*, *Démarrer*, *Jouer*…) ; la Recherche range *Critères*, *Historique* et *Enregistrés* dans sa bande.
- **Une collection vivante se crée avec sa requête** : ``blunderdb collection create --query`` et la route ``collections.create`` ; ``collection evaluate`` la lit entière jusqu'à 5 000 positions en donnant le total réel, et un paquet Anki tiré d'une collection vivante rejoue sa requête à chaque séance.
- **Le formulaire Metadata de la Transcription** occupe le corps du brouillon, en deux colonnes quand la largeur le permet, la transcription restant visible ; le même bouton ou *ÉCHAP* rend la saisie.
- **La recherche de l'aide** compte et surligne les occurrences à la frappe.
- **Schéma 2.41.0** : la source vidéo du match et les repères de chaque coup ; chaque coup porte l'erreur de sa propre décision, et le PR des matchs déjà en base se recalcule selon les règles d'eXtreme Gammon. La migration depuis 2.36.0 est automatique à l'ouverture et sans retour possible (:ref:`annexe_db_migration`).
- Corrections notables : gammonNet analyse une prise ou un refus comme la décision du doubleur avant le double, rollouts compris, et la migration efface les verdicts gammonNet périmés de ces positions ; le PR compte les coups forcés, les décisions de videau et les erreurs non notées comme eXtreme Gammon ; un fichier ``.xg`` tronqué est refusé avec le code ``invalid`` ; le son coupé et le volume de la vidéo survivent à un changement de vitesse ; un glissé parti d'une boîte de dialogue et relâché sur le fond ne la ferme plus ; chaque onglet de la configuration garde sa position de défilement.
- Voir :ref:`manuel`, :ref:`metriques`, :ref:`cli` et :ref:`headless`.

0.38.0 (2026-10-06)
-------------------

- **Le Duel** : un match entier se joue contre le Bot, qui joue la politique de gammonNet, sous l'arbitrage de blunderDB — dés tirés d'un germe dont l'empreinte SHA-256 est publiée à la création, règles, score et horloges tenus par l'application. Un onglet Duel, le bouton « Jouer » de la barre d'outils et le mode DUEL ; match de 1 à 25 points ou session en argent, départ de la position initiale, de la position au plateau ou d'un score choisi, Duel suspendu puis repris. ``blunderdb duel`` et les routes ``duels.*`` du serveur en sont les deux autres formes. *(Remplacé en 0.69.0 : Grebe est le seul moteur d'analyse.)*
- **Le Duel se joue au plateau** : avant le lancer, un clic sur le plateau ou sur les dés les lance et un clic sur le videau propose de doubler ; un clic sur un pion le joue, un clic sur les dés intervertit leur ordre ou valide le coup, comme *ENTRÉE* ou *ESPACE*, et le clic droit reprend le coup en cours ou ouvre le menu du Duel (Pile, abandon, suspension, arrêt).
- **La Cadence et la durée de décision** : une réserve par joueur et un délai gratuit à chaque tour, le temps écoulé étant noté ou faisant perdre le match. Chaque décision d'un Duel porte sa durée, que la revue affiche (colonne *Durée*, résumé par joueur, graphique), que la recherche filtre avec ``tm>x``, combinable avec ``E>x``, et que l'onglet Statistiques croise avec l'erreur.
- **L'origine d'un Match joué ici** se relit en tête de sa transcription : départ, cadence, perte au temps ou arrêt, niveau du Bot et version de gammonNet dont il a joué la politique, germe révélé et son SHA-256, de quoi recalculer chaque lancer sans faire confiance à blunderDB.
- **La Pile** : la touche *b*, le marque-page de la barre d'outils ou un double-clic hors du plateau met la position affichée de côté, dans tous les modes, et le même geste l'en retire ; un marque-page au coin du plateau le montre. ``blunderdb collection pile`` fait le même geste.
- **Les rollouts se lancent d'un clic droit**, depuis la table des coups du panneau Analyse comme depuis le panneau Eval, sur une sélection de coups (*Ctrl+clic*, *Maj+clic*) ou sur la décision de videau, avec un réglage — Rapide, Standard ou Libre — conservé d'une session à l'autre. Le même menu copie la position avec son analyse, ou avec les coups sélectionnés.
- **Sans base ouverte**, le panneau Eval pose, colle, évalue, roule et copie une position, l'onglet Entraînement offre *Scores*, *Pions*, *Bearoff* et *Évaluation*, et ``import XGID=…`` pose la position sur le plateau brouillon.
- **Le clic droit hors du plateau** propose *Effacer la position* et *Position de départ* en édition et en Eval ; sur un coup joué au plateau (quiz, Transcription), son menu commence par *Recommencer*.
- **Les invites du Duel** se posent au milieu de la moitié droite du plateau, à l'échelle typographique de l'application ; le joueur 1 reste en bas quel que soit le joueur au trait, et l'empreinte du germe se lit en infobulle de la ligne d'invite.
- **Abandonner, suspendre, annuler** : le menu du Duel abandonne le match, le met en pause ou l'annule ; en argent, l'abandon perd la partie en simple à la valeur du videau. Un match en points ne s'enregistre qu'entier, et le germe d'un Duel en suspens ne sort par aucun export.
- **Le sélecteur de niveau du Bot dit la profondeur** de chaque niveau, lue dans la table de gammonNet. *(Remplacé en 0.69.0 : Grebe est le seul moteur d'analyse.)*
- **Le Duel se joue contre un Côté externe** : un Côté externe déclare le Bot qui joue derrière lui (``--side external:<configuration>@<engine>``, ``sides[i].declared``), l'origine du Match le relit comme déclaré par le client et non attesté ; avec le **germe combiné** (``--combined-seed``, ``duel contribute``, ``duels.contribute``), l'apport de chaque Côté externe s'ajoute au germe scellé et les lancers en sortent, formule publiée.
- **Plusieurs Duels ouverts à la fois** : ouvrir un Duel n'en suspend aucun autre, et un Duel ouvert fait courir ses horloges jusqu'à ce qu'on le suspende, arrêt ou plantage du processus compris ; le bureau garde un seul Duel au plateau et suspend celui qu'il quitte, sans toucher à ceux qu'un serveur ou la ligne de commande tient ouverts sur la même base.
- **La transcription d'un match** gagne les colonnes *Videau*, *Jeu* et *Horloge* ; la cadence et la banque de temps figurent dans les informations du match, et une case de temps sans durée porte un tiret.
- **La barre d'état** : le lien des blunders lance la recherche, et ses deux chiffres sont des liens distincts, les blunders de la liste à l'écran et ceux de la bibliothèque entière.
- **Le moteur passe à gammonNet v1.6.0** (réseau strehl-prob5-512-512-256-256) ; les coups légaux sortent dans l'ordre de l'amont, petit dé d'abord. *(Remplacé en 0.69.0 : Grebe est le seul moteur d'analyse.)*
- **Matérialiser une transcription** d'un seul appel, en mode strict : ``blunderdb transcribe --materialize`` et la route ``transcriptions.materialize`` écrivent le Match, ou refusent la première Action fautive en donnant son rang et son motif, sans rien écrire.
- **Schéma 2.36.0** : les tables du Duel, la durée de chaque décision, le Bot déclaré, les apports des Côtés externes et l'état ouvert de chaque Duel. La migration depuis 2.31.0 est automatique à l'ouverture et sans retour possible (:ref:`annexe_db_migration`).
- Corrections notables : un fichier d'import illisible est refusé avec le code ``invalid``, ``internal`` restant réservé aux pannes ; sous Windows, un compactage rétrécit bien le fichier, ou dit pourquoi il n'a pas pu ; *CTRL-C* n'est plus disputé par la copie du navigateur intégré, et *CTRL-X CTRL-X* copie l'évaluation gammonNet en mode EVAL.
- Voir :ref:`manuel`, :ref:`cli` et :ref:`headless`.

0.37.0 (2026-10-05)
-------------------

- **La transcription** d'un match papier : un onglet et un mode TRANSCRIBE où le match se saisit coup par coup — dés, triangle des 21 jets, coup joué au plateau ou tapé en notation, videau, correction en place, brouillon durable repris après un plantage. ``blunderdb transcribe`` et les routes ``transcriptions.*`` du serveur en sont les deux autres formes.
- **La Direction de tournoi** : un tournoi de club se mène depuis le panneau Tournoi — annuaire des joueurs, propositions d'appariements confirmées d'un geste, grille des tables et fiches de résultat, arbres et tableau des vies, classement, prix et dotation, page murale de la salle, feuilles imprimables, Rencontres à plusieurs épreuves dans une salle partagée. ``blunderdb tournament`` et ``serve --direction`` en sont les deux autres formes.
- **L'entraînement** : un onglet Entraînement (Scores, Pions, Bearoff, Évaluation, Décision) et son journal, un mode quiz dont le PR est sur l'échelle du jeu réel, les questions ratées reprises en paquet ou en collection, une file d'étude des blunders non traités, l'explication de l'erreur au dos de la carte Anki, des cartes de score et des décisions de videau en deux cartes.
- **Les Leçons** : un parcours rédigé au bureau, lu depuis l'application, la ligne de commande (``blunderdb lesson``) ou le serveur, exporté avec la base ; la progression ne s'écrit que sur un geste explicite de l'élève.
- **La recherche interroge un corpus** : jetons de joueur, d'adversaire, de tournoi, de ronde, de longueur, de date et de PR, ``like`` qui classe les positions semblables, plan de jeu ``gt:``, vocabulaire de tags, phrase en toutes lettres traduite en jetons, filtres favoris épinglés, palette de commandes floue (CTRL-MAJ-P), planche-contact en mini-plateaux et collections vivantes.
- **Le panneau Stats** gagne l'onglet Corpus (face-à-face, PR par fenêtre, classement, alias de joueurs et d'événements, doublons probables), deux joueurs côte à côte, les erreurs récurrentes par plan de jeu, le découpage par phase, étiquette et score, un objectif de progression, un rapport HTML autonome et l'export CSV ; un match importé sans analyse obtient un PR.
- **L'évaluateur passe à gammonNet v1.4.0** — filtre de coups en triplet, *beaver* et *raccoon* en money game seulement — et gagne des **rollouts** tronqués, cubeful et reproductibles, stockés comme seconde analyse, les moteurs côte à côte, la matrice du videau à tous les scores d'un match, et une table d'équité de match importée d'un ``.xml`` gnubg, propre à chaque base. *(Remplacé en 0.69.0 : Grebe est le seul moteur d'analyse.)*
- **L'import** devient parallèle, avec un mode masse pour les gros lots, un journal et la reprise d'un lot interrompu, un dossier surveillé, les matchs HedgeHog ``.ogxm``, l'OGID d'OpenGammon et les métadonnées d'en-tête XG (Elo, transcripteur, commentaires) ; un doublon exact apporte ses analyses plus profondes.
- **Les commentaires sont signés** : le réglage « Votre nom » (``--author`` en ligne de commande) nomme leur auteur, qui voyage à l'export.
- Dans l'interface : un écran d'accueil, quatre thèmes nommés, l'image du plateau en SVG, une aide où l'on cherche, une suppression annulable, des seuils d'erreur réglables par bibliothèque, et une bibliothèque, une recherche et une liste de matchs parcourues par fenêtres, sans tout charger.
- **Un assistant par MCP** : l'application et le serveur offrent leurs outils à un assistant (Model Context Protocol). Côté serveur : une file d'analyse partagée entre tenants, des quotas (dont un quota d'octets stockés), le flux d'événements ``/v1/events``, une page web de consultation, le partage de paquets Anki et de collections entre tenants, et un client Python engendré.
- **Schéma 2.31.0** : dates en entiers, position et analyse en binaire, libellés d'action codés — une base plus légère. La migration depuis 2.18.0 est automatique à l'ouverture et sans retour possible (:ref:`annexe_db_migration`).
- Corrections notables : un ``.mat`` tronqué ou un ``.txt`` BGBlitz sans position est refusé au lieu d'entrer à moitié, les marques XG d'un doublon sont gardées, un verdict gammonNet garde les coups joués, sous PostgreSQL un refus d'écriture ne révèle plus ce qu'un autre tenant détient, et le bouton de la page murale de la Direction l'ouvre dans le navigateur du système, un échec étant signalé.
- Voir :ref:`manuel`, :ref:`cli` et :ref:`headless`.

0.36.0 (2026-09-05)
-------------------

- Le binaire **maigrit de 7,3 Mo** : les tables de sortie ne sont plus embarquées ni téléchargées, mais calculées à la première ouverture, en arrière-plan et en silence — identiques octet pour octet à celles de gnubg, empreinte SHA-256 vérifiée. La table étendue TS-06-11 se calcule dans l'onglet *Bearoff* au lieu d'un téléchargement de 1,2 Go.
- **Les tournois se remplissent à l'import** : un match entre dans le tournoi que son fichier nomme, créé au besoin ; un match déjà rangé n'est jamais déplacé.
- **Une seule grammaire de recherche**, désormais lisible depuis la ligne de commande (``blunderdb search --query``) autant que depuis l'application.
- La ligne de commande gagne ``--format json`` sur neuf commandes, la **complétion pour bash, zsh et fish**, la commande ``repair`` et les sous-commandes ``anki card`` et ``anki log``.
- Les onglets **Raccourcis** et **Commandes** de l'aide intégrée sont engendrés depuis les pages du manuel qui les décrivent : ils ne peuvent plus prendre de retard sur elles, et deviennent des tableaux, sans encarts. L'onglet **Manuel** de l'aide reste un résumé, distinct du manuel complet en ligne. Trois visites guidées de plus (Eval, Anki, Stats). *(Visites guidées retirées en 0.47.0.)*
- Un **binaire Linux arm64**, livré en archive, ``.deb``, ``.rpm`` et paquet AUR.
- Le panneau **Eval** retrouve le plateau sur lequel on l'a quitté, distingue l'équité *money* de l'équité *match*, et se parcourt au clavier.
- Côté serveur : **contrat d'API engendré du code** (``openapi.yaml`` et son annexe, 135 routes), identifiant de corrélation par requête, métriques de travail en vol, compression des flux NDJSON (13,5 % de la taille), et les deux appels qui dépassent le tenant — vidange et purge — passent sous ``/ops/``.
- **Schéma 2.18.0** : Jacoby et beaver quittent l'identité de la position, si bien qu'une même position d'argent n'entre plus deux fois par des portes différentes. La migration est automatique à l'ouverture et sans retour possible (:ref:`annexe_db_migration`).
- Corrections notables : le volet de détail du panneau Matchs n'occupe plus la moitié de l'écran quand rien n'est sélectionné, la première partie d'un transcript se replie comme les autres, MAJ-J et MAJ-K changent de vue depuis n'importe quel panneau, et huit raccourcis « afficher/cacher » cachent enfin.
- Voir :ref:`cli`, :ref:`headless` et :ref:`manuel`.

0.35.0 (2026-09-02)
-------------------

- La ligne de commande gagne deux familles : ``blunderdb collection`` (lister, afficher, créer, renommer, supprimer, exporter une collection) et ``blunderdb anki`` (paquets, statistiques, prévision des révisions, resynchronisation d'un paquet).
- Le mode serveur est publié en **image Docker** (``ghcr.io/kevung/blunderdb-serve``, amd64 et arm64), gagne la route ``maintenance.vacuum`` et **filigrane ses exports** avec l'identité d'émetteur du serveur (``--identity-dir``).
- L'évaluateur gammonNet **value ses feuilles avec le videau** : au score, les verdicts de la recherche se rapprochent de ceux d'eXtreme Gammon. *(Remplacé en 0.69.0 : Grebe est le seul moteur d'analyse.)*
- Chaque release livre désormais les **manifestes winget et Homebrew** et un bundle Flatpak, en plus des paquets Debian, RPM et AUR.
- Dans l'interface, la bibliothèque est **paginée** (une base de 50 000 positions ne charge plus tout en mémoire à chaque rafraîchissement), les fenêtres modales partagent un même socle (focus, Échap, accessibilité), le plateau ne redessine que ce qui change, et la police japonaise embarquée est réduite à son sous-ensemble utile (5,5 Mo de moins).
- Corrections notables : une base importée par « Importer une base » gardait des positions invisibles aux filtres et dédoublées au second import (réparé à l'ouverture), le bouton Fusionner de la fenêtre de fusion des joueurs restait grisé, l'export du serveur était vide, et sous Windows la suppression de la base bearoff téléchargée et ``create --force`` échouaient.
- Voir :ref:`cli`, :ref:`headless` et :ref:`manuel`.

0.34.0 (2026-09-02)
-------------------

- Un **évaluateur embarqué** : gammonNet, porté en Go et compilé dans blunderDB, évalue n'importe quelle position hors ligne, sans XG ni gnuBG — réseau de neurones, recherche 0 à 2-ply avec élagage, décision de videau selon Janowski et la table d'équité de match de blunderDB, et une recherche qui honore le score du match. *(Remplacé en 0.69.0 : Grebe est le seul moteur d'analyse.)*
- Le panneau Bearoff devient le panneau **Eval** : il présente les faits de la position (chances de gain, gammon et backgammon des deux camps, équité) puis la seule décision que le plateau demande, sur une grille stable et sans défilement ; les équités de match sont **normalisées** et le verdict « trop bon pour doubler » redevient visible.
- L'évaluation est **progressive** : 0-ply immédiat au geste, puis 2-ply au repos, annulable par tout nouveau geste, l'étiquette de profondeur disant toujours celle qui a produit le chiffre.
- Le plateau entier, les dés et le score s'y éditent, au clic comme au clavier, et une position de la bibliothèque entre dans le panneau et en ressort.
- Sur une course au-delà de la base bi-face, un troisième régime **évalué** fournit le verdict de videau au score que le panneau ne donnait pas.
- Un onglet **gammonNet** de la configuration sépare la profondeur d'affichage de la profondeur d'analyse.
- Après un import, un **lot d'analyse** borné, visible, annulable et reprenable comble les positions sans aucune analyse, sans jamais écraser une analyse importée ; le **rattrapage d'une bibliothèque** existante se lance depuis l'interface, par la nouvelle commande ``blunderdb analyze`` ou en mode serveur.
- Corrections notables : la réponse à un videau importée d'eXtreme Gammon héritait de l'analyse du doubleur sans être retournée, la notation des coups des Blancs et des entrées de barre suit gnuBG et XG, la profondeur d'une analyse gnuBG est lue correctement, et la taille du panneau latéral est mémorisée.
- Voir :ref:`panneau_epc`, :ref:`manuel` et :ref:`cli`.

0.33.0 (2026-08-26)
-------------------

- Le panneau Stats gagne un onglet **Joueurs** : les trois onglets précédents décrivent un joueur, celui-ci les compare tous, une ligne par joueur de la base — matchs, victoires/défaites, décisions comptées, PR global / pions / videau, Snowie Error Rate, blunders et chance. Le tableau se trie par n'importe quelle colonne, se restreint aux dates d'une compétition par les filtres habituels, et un clic sur une ligne bascule sur le détail du joueur. Un tiret y signale une valeur jamais mesurée, jamais un zéro. Le tableau est également disponible en ligne de commande (``blunderdb list --type players``, en texte, JSON ou CSV) et en mode serveur.
- La **chance** de chaque lancer est désormais conservée en base et affichée : chance moyenne par lancer, en millièmes de point, signée. Elle est lue à l'import depuis les fichiers eXtreme Gammon comme depuis gnuBG. Elle n'est pas rétroactive — les matchs importés auparavant portent un tiret, et il faut réimporter les fichiers source pour la récupérer ; les formats qui ne la transportent pas (BGF, Jellyfish ``.mat``) n'en fourniront jamais.
- L'onglet **Erreurs** indique désormais dans quel *sens* se trompent les décisions de videau, et non plus seulement combien elles coûtent : une ligne *Offrir* (doubles manqués, doubles prématurés) et une ligne *Répondre* (passes à tort, prises à tort), les deux séparées à dessein puisqu'un même joueur peut doubler tard et prendre large. Chaque case porte son nombre, l'infobulle l'équité perdue, et le clic charge les positions correspondantes.
- Nouvelle commande **Compacter la base**, qui récupère l'espace laissé par les suppressions : bouton dans les paramètres et sous-commande ``blunderdb vacuum``. Elle ne se déclenche jamais toute seule.
- Ergonomie : les actions destructives demandent confirmation, une recherche en cours est signalée, une commande inconnue reçoit un message au lieu du silence, et les onglets, panneaux dockés et petites fenêtres se pilotent entièrement au clavier. La recherche est par ailleurs sensiblement plus rapide.
- Corrections notables : les non-doubles étiquetés « Double No » par gnuBG étaient comptés comme des doubles, ce qui faussait le PR videau (une base déjà constituée se répare sans réimport, en mode serveur) ; le filtre joueur rétrécissait à tort le dénominateur du Snowie Error Rate ; les exports écrivaient un schéma périmé ; et ``blunderdb vacuum`` ouvrait l'interface graphique au lieu de compacter la base.
- Voir :ref:`stats` et :ref:`cli`.

0.32.0 (2026-08-09)
-------------------

- Le panneau EPC devient le panneau **Bearoff** et gagne l'analyse de course complète. *(Renommé panneau Eval en 0.34.0.)*
- Sur une position de bearoff pur, il affiche — en plus de l'EPC, du pip count, du wastage et du nombre moyen de lancers de chaque joueur, désormais présentés en tableau avec une ligne Δ signée — les probabilités de gain des deux joueurs et les équités money (cubeless, sans double, double/prend, double/passe, avec l'écart de chaque décision à la meilleure) ainsi que la **meilleure décision de videau**.
- Deux régimes clairement distingués : *exact* (lecture dans une base two-sided ; base TS-06-06 de GNUbg intégrée, couvrant jusqu'à 6 pions par joueur) et *estimé* (convolution calibrée, marge d'erreur affichée — le verdict de videau n'est jamais estimé).
- La base étendue TS-06-11 (verdict exact jusqu'à 11 pions par joueur, 1,2 Go) se télécharge depuis le nouvel onglet *Bearoff* de la configuration, avec vérification d'intégrité et reprise des téléchargements interrompus ; un fichier ``.bd`` two-sided quelconque de gnubg peut aussi être désigné. *(Remplacé en 0.36.0 : la table se calcule sur la machine, plus aucun téléchargement.)*
- **Mode défi** pour l'entraînement : les résultats se masquent à chaque modification et se révèlent zone par zone, d'un clic.
- Édition entièrement au plateau : pions des deux jans, joueur au trait (clic sur le rectangle sortie/score) et position du videau (clic sur le videau).
- Le clic sur le plateau est désormais exact à toute échelle d'interface (un clic sur le point 1 pouvait atterrir sur le point 2).
- Nouvelle commande ``blunderdb epc`` en ligne de commande et option ``--bearoff-ts`` du mode serveur.
- Une nouvelle section du manuel, « Méthodologie et hypothèses du panneau Bearoff », énonce exhaustivement les hypothèses derrière chaque valeur affichée. *(Section renommée avec le panneau en 0.34.0.)*
- Voir :ref:`panneau_epc` et :ref:`epc_methodologie`.

0.31.0 (2026-08-04)
-------------------

- Diffusion d'une base à des tiers : deux mécanismes indépendants, tous deux facultatifs et choisis au moment de l'export.
- Le **filigrane d'origine** inscrit dans le fichier ce qu'il est et d'où il vient, signé par une identité d'émetteur créée toute seule au premier usage ; la marque est infalsifiable, se lit en tête du panneau Métadonnées (ou par ``blunderdb info``, sans jamais écrire dans le fichier) et ne consigne rien du côté de celui qui reçoit la base — aucun journal, aucun suivi.
- La **protection par mot de passe** produit un fichier ``.dbx`` chiffré (AES-256-GCM, clé dérivée par Argon2id), vérifié à chaque ouverture, dont l'en-tête reste lisible en clair ; l'identité s'exporte et s'importe en un seul fichier depuis les préférences.
- Fenêtre d'export refondue : un seul écran au lieu de quatre, rappel de ce qui part réellement (les positions affichées), part couverte de chaque collection signalée en rouge lorsqu'elle est partielle, tournois exportables seulement avec leurs matchs — et un export trois fois plus rapide.
- Fenêtre de configuration réorganisée en trois onglets (Interface, Couleurs du plateau, Identité d'émetteur), de taille et de position stables.
- Panneau Métadonnées redisposé en une seule grille.
- Le panneau Journal, qui ne recevait que l'écho des commandes, est retiré.
- Corrections notables : un mot de passe erroné n'ouvre plus une base protégée, les champs des fenêtres modales ne perdent plus le focus au clic, le calcul des indicateurs PR/MWC ne plante plus sur une partie d'argent, et les fichiers temporaires (``-wal``, ``-shm``, verrou) sont nettoyés à la fermeture.
- Voir :ref:`diffusion_controlee` et :ref:`manuel`.

0.30.0 (2026-07-26)
-------------------

- Recherche par commentaire : le filtre « Texte de recherche » devient le filtre « Commentaire » et propose trois modes exclusifs — *contient le texte* (comportement précédent, jeton ``t""mot1;mot2""``), *a un commentaire* (jeton ``co``) et *sans commentaire* (jeton ``xco``) — pour retrouver d'un geste les positions annotées, ou au contraire celles qu'il reste à commenter.
- Positions marquées dans eXtreme Gammon : les marques (*flags*) posées lors de l'analyse d'un match XG sont désormais lues à l'import et retrouvables par le filtre « Marquée » (jeton ``fl``), combinable avec tous les autres critères ; une décision de videau marquée donne deux positions marquées, le double et la prise/passe.
- Le marquage n'étant pas rétroactif, il suffit de réimporter le fichier ``.xg`` concerné pour que ses marques rejoignent la base, sans toucher aux commentaires ni aux analyses existants.
- Corrections notables : le PR affiché sur le badge d'un tournoi se rapporte au joueur de référence et non plus au cumul des deux joueurs, les paquets Anki fondés sur une recherche respectent de nouveau les filtres de cette recherche au lieu de reprendre toute la base, et un blocage de la recherche combinant certains filtres (texte, date, erreur du coup joué) est corrigé.
- Voir :ref:`cmd_mode` et :ref:`manuel`.

0.29.0 (2026-07-18)
-------------------

- Export d'un match au format Jellyfish/gnubg (``.mat``) depuis l'interface (panneau Matchs) comme en ligne de commande, avec la route serveur correspondante — pratique pour rejouer un match dans un autre logiciel de backgammon.
- Recherche : nouveau discriminateur « dés exclus » (jeton ``xD65``, plusieurs autorisés) qui écarte les positions dont le lancer correspond à un jet donné.
- Ouverture concurrente sécurisée : une base déjà ouverte en écriture dans une autre fenêtre de blunderDB s'ouvre désormais en lecture seule (navigation, recherche et analyse possibles, modifications désactivées, mention « [lecture seule] » dans la barre de titre) au lieu de risquer une corruption.
- Provenance des positions : hors mode match, la barre d'informations au-dessus du plateau indique le match — et son tournoi — d'où provient la position étudiée, avec un badge « +N » lorsqu'elle apparaît dans plusieurs matchs.
- Robustesse accrue face à l'environnement : repli automatique lorsqu'une police, le presse-papier ou la dernière base ouverte ne sont pas disponibles.
- Un rechargement explicite de la bibliothèque (``CTRL-R``, bouton de la barre d'outils ou commande ``e``) rouvre le panneau d'analyse de la position affichée.
- Corrections notables : suppression d'un blocage à l'export de grosses bases, bouton « Aucun » de l'export qui n'exportait pas réellement aucun match, filtre par commentaire multi-mots, dédoublonnage de l'événement et du tournoi dans la barre d'informations, et divers ajustements d'affichage.
- Voir :ref:`cmd_mode`, :ref:`panneau_matchs` et :ref:`manuel`.

0.28.0 (2026-07-15)
-------------------

- Panneau de recherche : filtre unifié « Matchs & Tournois » remplaçant les champs de saisie d'identifiants par une fenêtre de sélection (listes à cocher filtrables par texte, boutons *Tout*/*Aucun*, cocher un tournoi coche ses matchs membres) — plus rapide sur les grosses bases, l'onglet Matchs et la vue Tournois ne recalculent plus les indicateurs PR/MWC que pour les matchs affichés ; ``cli list --type tournaments`` comble l'écart de parité correspondant.
- Nouveau filtre « Importée individuellement » (case à cocher du groupe Autre, ou jeton ``i`` en ligne de commande, ``s i`` ; disponible aussi en CLI via ``--individual``) pour retrouver une position enregistrée ou importée seule plutôt que noyée dans un import de match.
- Correction d'une perte de données : la suppression d'un match ne supprime plus les positions individuellement importées, mises en collection ou intégrées à un paquet Anki que ce match contenait aussi.
- Mode serveur (headless) : six nouvelles méthodes pour le planificateur Anki à répétition espacée — journal des révisions (``anki.reviewLog``), prévision des cartes dues (``anki.forecast``), suspension / mise en veille / suppression de carte (``anki.suspendCard``, ``anki.buryCard``, ``anki.removeCard``) et ajustement automatique du taux de rétention visé d'un paquet vers son taux de réussite observé (``anki.optimizeParams``, remplacé en 0.36.0 par ``anki.retention``, qui mesure le taux observé sans jamais écrire la cible) ; nouvelle méthode ``tenant.purge`` pour supprimer définitivement les données d'un tenant sur un déploiement PostgreSQL multi-utilisateurs ; nouvelles méthodes ``matches.list`` (filtrage/tri/pagination) et ``stats.matchBadges`` (indicateurs PR/MWC bornés à une liste de matchs).
- Distribution Linux native : paquets ``.deb``/``.rpm``, qui conservent le bit d'exécution perdu lors du téléchargement du binaire brut.
- Import : après l'import d'un match, l'onglet Matchs s'affiche et les positions importées sont immédiatement visibles ; après l'import d'une position isolée (fichier XGP, position BGBlitz, fichier de position texte, position collée ou lot de positions), l'onglet Analyse s'ouvre directement sur la position importée, au lieu de l'onglet Matchs ; correction du collage d'une analyse eXtreme Gammon en français ou en allemand depuis macOS, qui restait vide (accents décomposés par le presse-papier du système).
- Voir :ref:`headless`, :ref:`cmd_mode` et :ref:`telecharge_install`.

0.27.0 (2026-06-13)
-------------------

- Panneau Anki : ajout d'un mode « entraînement libre » (*cram*), accessible par le bouton *Cram* à côté de *Study*, qui présente des positions aléatoires du paquet sans modifier le planning de révision espacée — idéal pour s'échauffer avant un tournoi ou réviser intensément un paquet sans en perturber l'ordonnancement.
- Recherche : nouvelle commande ``blunders`` (alias ``bl``) qui charge directement les pires erreurs (équité/MWC) dans la vue d'analyse, avec un nombre optionnel pour en choisir la quantité (``bl 50``) ; nouveau filtre par joueur ``pl'nom'`` qui retrouve toutes les positions issues d'un match impliquant un joueur donné, sur l'un ou l'autre camp ; et des info-bulles, au survol de chaque filtre du panneau de recherche, indiquant le jeton de commande correspondant.
- Mode serveur (headless) : nouvelles méthodes ``matches.movesByMatch`` (tous les coups d'un match en un seul appel) et ``positions.epc`` (Effective Pip Count des deux joueurs).
- Voir :ref:`panneau_anki` et :ref:`cmd_mode`.

0.26.0 (2026-06-09)
-------------------

- Réglages d'affichage de l'interface dans la fenêtre de configuration : un curseur d'échelle pour agrandir ou réduire l'ensemble de l'interface, et un choix de position des panneaux (en bas, sur le côté ou automatique) afin de mieux exploiter les écrans larges.
- Ajout d'une barre d'informations au-dessus du plateau rappelant les joueurs et le contexte du match (événement, lieu, ronde, date, longueur).
- À l'ouverture d'une base, le panneau des matchs est affiché d'emblée et la revue débute sur la première position.
- Les raccourcis clavier sont désormais indépendants de la disposition du clavier (AZERTY, QWERTY, QWERTZ…).
- Correction du décodage XGID (indicateurs Jacoby/Beaver et valeur du videau).
- Ajout des onglets de vues multiples : plusieurs espaces de travail indépendants (liste de positions, position courante, recherche) avec les raccourcis *CTRL-T* (nouvelle vue), *CTRL-W* (fermer), *CTRL-PageUp*/*CTRL-PageDown* (changer de vue) et renommage par double-clic sur l'onglet.
- Voir :ref:`configuration` et :ref:`onglets_vues`.

0.25.0 (2026-06-07)
-------------------

- Mode serveur (headless) : deux nouvelles méthodes pour reconstruire une position sans l'enregistrer — ``positions.fromXGID`` décode une chaîne XGID en position, et ``positions.fromXGP`` lit un fichier de position unique ``.xgp``.
- Voir :ref:`headless`.

0.24.0 (2026-06-06)
-------------------

- Ajout d'une image conteneur (Docker) pour le mode headless : un point d'entrée dédié ``serve`` et un ``Dockerfile.serve`` produisant un binaire statique sans interface graphique, afin de déployer le moteur de blunderDB comme service derrière un reverse-proxy.
- Voir :ref:`headless`.

0.23.0 (2026-06-05)
-------------------

- Ajout de visites guidées de l'interface (tour général, recherche, matchs, tournois), rejouables depuis la barre d'outils ou la commande ``tour``, et d'une base d'exemple chargeable par la commande ``demo`` pour découvrir l'outil sans importer ses propres parties. *(Retirées en 0.47.0.)*
- Personnalisation des couleurs du plateau (fond, bordure, flèches, pions, dés, videau) depuis la fenêtre de configuration.
- Autocomplétion de la ligne de commande (touche *TAB*).
- Panneau de recherche : contrôle explicite du type de décision (Pions / Videau), avec un sous-type Double / Pas de double ou Prise / Passe pour les décisions de cube, synchronisé avec le plateau ; le videau proposé est affiché au centre du plateau pour les décisions de prise/passe.
- Recherche d'une position par son identifiant (filtre ``id``).
- Correction de l'attribution de l'erreur de videau au joueur 1.

0.22.0 (2026-06-02)
-------------------

- Ajout d'un mode headless (serveur), avancé et facultatif, qui complète l'application de bureau : un démon ``serve`` exposant le moteur en HTTP + JSON, un backend PostgreSQL multi-utilisateur avec cloisonnement par tenant (et Row-Level Security en option), une commande ``migrate`` pour transférer une base SQLite vers PostgreSQL, et un dispatcher générique ``call`` donnant accès en ligne de commande à toutes les opérations de stockage.
- Import de positions uniques depuis de nouveaux formats (eXtreme Gammon ``.xgp``, BGBlitz texte, bibliothèque native ``.db``) avec enrichissement des doublons entre formats.
- Corrections : les panneaux ne provoquent plus d'erreur lorsqu'aucune base n'est ouverte et le panneau Commentaires ne boucle plus à l'ouverture.
- Voir :ref:`headless`.

0.21.0 (2026-06-01)
-------------------

- Internationalisation de l'interface : l'intégralité de blunderDB (barre d'outils, panneaux, messages, aide) peut désormais être affichée au choix en anglais, français, allemand, italien, espagnol, finnois, japonais, grec ou russe.
- Ajout d'une fenêtre de configuration, accessible par un bouton en forme de rouage dans la barre d'outils, permettant de sélectionner la langue.
- Le choix de la langue est conservé d'une session à l'autre.
- Voir :ref:`configuration`.

0.20.0 (2026-05-31)
-------------------

- Ajout de la structure d'exclusion *Except* au panneau de recherche : exclut les positions contenant l'un des pions dessinés, avec marqueur « doit être vide » (double-clic) et nombre de pions par point non limité (commande x).
- Ajout de l'option « premier dé uniquement » au filtre de lancer de dés (variante D1, option CLI --dice).
- Panneau Commentaires : focus automatique du champ de saisie à l'ouverture et boutons éditer / supprimer toujours visibles.
- Correction du filtre « Search Text » qui ne trouvait pas tous les tags de commentaires.

0.19.0 (2026-05-07)
-------------------

- Ajout du panneau Stats : indicateurs PR (Performance Rating), Snowie Error Rate et MWC cost (Match Winning Chance cost), barre de filtre (joueur, tournoi, dates, type de décision, longueur de match), onglet Dashboard avec cartes de niveau / PR glissant / top blunders, onglet Progression avec courbe par tournoi et scatter plot par match, onglet Erreurs avec répartition par action de videau et histogramme des magnitudes.
- Drill-down interactif vers les positions / matchs / tournois depuis tous les indicateurs.
- Toggle PR / MWC instantané.
- Commande CLI list --type stats.
- Alignement des indicateurs PR / Snowie ER / MWC sur eXtremeGammon et gnuBG (seuil 0.16 d'équité pour les cubes proches).
- Correction du calcul de cube_error pour les décisions Double/Pass.
- Documentation du modèle de statistiques (:ref:`stats_parity`).
- Voir :ref:`stats`.

0.18.0 (2026-04-20)
-------------------

- Refactoring majeur du code : découpage de db.go (10k lignes) en 19 fichiers spécialisés, extraction de 7 modules de service depuis App.svelte (4888→469 lignes), consolidation des stores modaux/panneaux.
- Migration complète vers Svelte 5 runes.
- Remplacement de 9 modales de tableau par un composant générique DataTableModal.
- Ajout d'ESLint + Prettier + vitest (125 tests frontend) avec CI.
- Conformité WCAG 2.1 AA (focus visible, rôles ARIA, navigation clavier).
- Passage du mutex Database en RWMutex pour un meilleur parallélisme en lecture.
- Documentation CLI complète (CLI_USAGE.md + Sphinx FR/EN).
- Réécriture du README.
- Correction de tous les avertissements ESLint (46→0) et Vite (6→0).

0.17.0 (2026-04-20)
-------------------

- Optimisation du stockage : compression zlib des données d'analyse (~80% de réduction), encodage compact des positions (~90% de réduction de la taille).
- Ajout de 5 index manquants pour améliorer les performances de recherche.
- Correction de la recherche par erreur de cube.
- Correction du mode EDIT après une recherche sans résultats.
- Restauration de l'état du panneau de recherche lors du changement d'onglets.
- Suppression de 62 instructions de débogage des chemins critiques.

0.16.0 (2026-04-18)
-------------------

- Schéma de base de données v2.0.0 : déduplication des positions via hash Zobrist, colonnes de filtrage dénormalisées, préfiltre de motifs bitboard, journalisation WAL (:ref:`annexe_db_migration`).
- Import par lot >=3x plus rapide, recherche filtrée <=100 ms sur 10k+ positions.
- NOTE : les fichiers DB créés avec la v0.16.0 ne peuvent pas être ouverts par les versions plus anciennes ; les anciennes DB sont migrées automatiquement sur place (faire une sauvegarde d'abord).

0.15.0 (2026-03-31)
-------------------

- Export de la position en image PNG dans le presse-papier (board seul via Ctrl+X, ou board avec analyse via Ctrl+X Ctrl+X).

0.14.0 (2026-03-30)
-------------------

- Panneau Anki dédié pour l'étude par répétition espacée (algorithme FSRS).
- Import des commentaires depuis les fichiers XG.

0.13.0 (2026-03-28)
-------------------

- Simplification de l'interface : la navigation dans les matchs et les collections se fait directement via les panneaux.
- Ligne de commande intégrée dans la barre d'état.
- Panneau Console renommé en panneau Log. *(Panneau retiré en 0.31.0.)*
- Panneau Bearoff dédié dans le panneau inférieur.
- Copier/coller de position dans le panneau de recherche.
- Glisser-déposer pour réordonner les collections, les positions dans les collections, et les matchs dans les tournois.
- Colonne tournoi dans le panneau des matchs avec édition inline.
- Affichage automatique du panneau d'analyse après une recherche.

0.12.0 (2026-03-19)
-------------------

- Import de fichiers de position eXtreme Gammon (XGP) avec analyse.

0.11.0 (2026-03-06)
-------------------

- Filtre de recherche dans les positions courantes.
- Ajout de filtres par match et par tournoi.
- Effacement automatique du plateau lors de l'ouverture du panneau de recherche.

0.10.0 (2026-02-25)
-------------------

- Import de matchs depuis eXtreme Gammon (XG/XGP), GNUbg (SGF), Jellyfish (MAT/TXT) et BGBlitz (BGF/TXT).
- Navigation dans les matchs : parcours des coups d'un match importé, avec mise en évidence du coup joué.
- Panneau des matchs : liste, tri, édition inline, permutation des joueurs, assignation de tournoi.
- Import par dossier récursif et import par glisser-déposer.
- Calculateur EPC (Effective Pip Count) avec base de données de bearoff GNUbg intégrée. *(Remplacé en 0.36.0 : la table est calculée sur la machine, plus aucune n'est embarquée.)*
- Collections : regroupement personnalisé de positions.
- Tournois : regroupement de matchs par événement.
- Sauvegarde et restauration de l'état de session (dernière recherche, position courante).
- Migration automatique du schéma de base de données.
- Affichage multi-moteurs dans l'analyse.
- Filtre d'erreurs/blunders du joueur 1 dans les recherches.
- Export de la base de données avec sélection granulaire (matchs, collections, tournois, coups joués).
- Bouton de navigation dans les matchs.
- Compte de course (pipcount) dans la navigation des matchs.
- Interface en ligne de commande (CLI) complète.
- Réouverture automatique de la dernière base de données.
- Amélioration de la barre d'outils et des icônes.

0.9.0 (2025-11-02)
------------------

- Correction de bug de la bibliothèque de filtres.
- Import/export de base de données.
- Affichage de flèches pour les coups sélectionnés.
- Raccourcis clavier pour l'import/export.

0.8.0 (2025-05-03)
------------------

- Possibilité de cacher le compte de course.
- Chargement d'une position aléatoire.

0.7.0 (2025-02-16)
------------------

- Prise en charge du japonais et de l'allemand dans les exports de XG.

0.6.0 (2025-02-13)
------------------

- Ajout de la bibliothèque de filtres.
- Affichage de la version de la base de données dans les métadonnées.

0.5.0 (2025-02-04)
------------------

- Ajout de nouveaux filtres (miroir, non contact, jan blot, outfield blot).

0.4.0 (2025-02-03)
------------------

- Résolutions de bugs divers.
- Ajout d'une icône pour blunderDB.
- Corrections de filtres.
- Ajout du support de MacOS.

0.3.0 (2025-01-27)
------------------

- Résolutions de bugs divers.
- Sauvegarde automatiquement le dimensionnement de la fenêtre.
- Importe les éventuels commentaires depuis XG.

0.2.0 (2025-01-06)
------------------

- Résolutions de bugs divers.
- Ajout de tables de matchs/TP/GV.
- Ajout de filtres de recherche (coups, décision de videau, date).
- Ajout de métadonnées sur les positions.
- Fonction d'import/export entre instances de blunderDB.
- Ajout de fonction de métadonnées sur les bases de données.
- Introduction des numéros de versions (base de données et application).

0.1.0 (2024-12-31)
------------------

- Création version bêta.
