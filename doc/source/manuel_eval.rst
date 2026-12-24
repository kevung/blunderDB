.. _manuel_eval:

Évaluation
==========

.. _panneau_epc:

Panneau Eval
------------

Le panneau **Eval** (*CTRL-E*) évalue en direct la position posée sur le
plateau, quelle qu'elle soit ; sur une position de bearoff il se spécialise et
calcule en plus l'EPC (Effective Pip Count). Il est activé en appuyant sur
*CTRL-E*, en cliquant sur l'onglet Eval dans le panneau inférieur, ou en
exécutant la commande ``eval`` ; ``epc``, son ancien nom, l'ouvre aussi. Le
panneau s'est appelé *EPC*, puis *Bearoff*, avant de devenir *Eval* — c'est
donc ici qu'il faut chercher ce qu'une version antérieure appelait le panneau
Bearoff, le nom ne désignant plus que l'onglet de configuration des tables de
sortie.

Le panneau montre toujours la **seule décision** que la position posée sur
le plateau appelle — jamais deux à la fois — et les faits qui vont avec.
Chaque quantité se lit dans l'axe qui lui convient plutôt que dans un axe
unique imposé : la probabilité de gain, de gammon, de backgammon et
l'équité cubeless de chaque joueur, calculées *avant le jet*, se lisent
**par joueur** (bas, haut, puis Δ), à gauche de la décision de videau,
quand aucun dé n'est posé. Les faits et la décision restent côte à côte :
la décision de videau ne passe jamais sous les chiffres qui la justifient,
quelles que soient la langue de l'interface et la position sur le plateau. Dès que des dés sont posés, ces mêmes valeurs
*avant le jet* changent d'axe : elles se lisent **au trait**, en tête de la
liste des coups candidats, sous forme d'une ligne italique *avant le jet* —
pas un coup candidat de plus, un repère contre lequel lire chaque coup.
L'écart entre cette ligne et un coup contient la chance du jet, jamais le
mérite du coup, et elle ne porte donc aucune colonne d'erreur. Sur une
position de bearoff pur, un second tableau, toujours **par joueur** et
toujours présent, dés posés ou non, porte l'EPC, le pip count, le wastage,
le nombre moyen de lancers et l'écart type ; ces cinq colonnes ne migrent
jamais. Les deux tableaux sont empilés et partagent la même grille de
colonnes : mêmes bords, mêmes repères de colonne, une seule colonne de
pastilles — ils se lisent comme un seul objet à deux étages. Au-dessus des
tableaux, la bande d'en-tête porte le titre, le badge de régime et
l'attribution du moteur (la profondeur de la dernière évaluation y figure
aussi), puis, à droite, la case *Défi*, deux petites icônes (*Position de départ*, *Effacer la position*) et le bouton *Ajouter à la base*.
Tant que gammonNet n'a rien rendu, le panneau le dit en une ligne :
« Évaluation… », ou « Posez une position » sur un plateau vide.

Seule la liste des coups candidats défile — la ligne *avant le jet*, elle
aussi, reste épinglée au-dessus d'elle ; le reste du panneau (faits, badge,
décision de videau) reste toujours visible, sans réglage particulier de la
taille du panneau.

Le tableau de faits et la décision sont calculés par un moteur embarqué,
gammonNet ou Grebe, sans XG ni gnubg. Le calcul suit la position sans jamais
figer l'interface : gammonNet 0-ply s'affiche immédiatement à chaque geste,
puis, après une demi-seconde d'immobilité, l'évaluation du **moteur
d'affichage** (Grebe 1-ply par défaut, réglable dans l'onglet *Moteurs*
de la configuration) la remplace en arrière-plan — tout nouveau geste annule
ce calcul de fond. Le moteur et la profondeur affichés dans la bande de badges, ou au sein du badge de régime sur une
position de course, sont toujours ceux qui ont effectivement produit le
chiffre montré, jamais ceux demandés ; la profondeur ne se répète sur chaque
ligne, dans une colonne **Profondeur**, que lorsque les coups viennent de
profondeurs différentes, et la bande donne alors l'étendue (« 2–4-ply »).

Chaque évaluation reste en mémoire le temps de la session : revenir à une
position déjà évaluée — par un autre plateau, une autre vue (*Décision*,
*Scores*, *Jets*) ou un autre score — réaffiche aussitôt le résultat le plus
profond déjà calculé, sans nouvelle recherche. Une position s'y reconnaît à
tout ce qui change l'évaluation (plateau, score, videau, dés, règles de la
séance, moteur, élagage, nombre de candidats, table d'équités de match), et
pour chacune seule l'évaluation la plus profonde est gardée, coup par coup. Ce
cache n'est jamais écrit sur le disque ni exporté.

Le sélecteur de la bande relance l'évaluation affichée avec le moteur et au
niveau choisis, pour ce panneau seulement : le réglage de la configuration ne
change pas, et un changement de position y revient. Le bouton voisin relance
au niveau affiché par le sélecteur ; pendant une relance, il l'arrête, comme *Esc*. Avec des
coups sélectionnés (*Ctrl+clic*, *Maj+clic*, ou un clic), seuls ces coups
sont réévalués, le bouton en portant le nombre ; les autres lignes gardent
leur évaluation et leur profondeur, et le tableau se reclasse. Après une
relance, la colonne **Δ** donne, pour chaque coup réévalué, l'écart de son
équité avec celle qu'il affichait avant. Un coup réévalué seul reçoit
exactement l'équité qu'une évaluation complète à la même profondeur lui
donne. Changer de moteur relance toute la position : les équités de deux
moteurs ne se mêlent pas dans un même classement.

**Ce que Grebe n'évalue pas** : en partie d'argent avec beaver, un double auquel
l'adversaire répondrait par un beaver ; un score de match quand la base
utilise une autre table d'équité que Kazaross-XG2 ; un videau au-delà de 64 ou
un match presque joué (un camp à un point, l'autre à plus de trente). Tant
qu'aucun moteur n'a été choisi, gammonNet évalue ces positions, sous son nom ; si
Grebe a été choisi, le motif s'affiche à la place du verdict, et gammonNet se
choisit au sélecteur de la bande. Les vues *Scores* et *Jets*, les rollouts
et le classement des coups en transcription restent calculés par gammonNet.

L'équité des coups candidats et de la décision de videau suit le score de
la position : en money game elle est exprimée en points, à un score de
match en **équité normalisée** — la même échelle que XG et GNU Backgammon,
où gagner la valeur du videau courant vaut +1 et la perdre −1 — jamais
mélangées dans un même tableau. L'en-tête de la colonne le dit explicitement
plutôt que de laisser deviner l'échelle : « Équité (money) » en money game,
« Équité (match) » à un score de match. Elle tient compte du **videau
vivant** : la
recherche valorise chaque position finale par le modèle de videau (Janowski,
efficacité mesurée) dans l'état du videau de la position, comme le font XG
et GNU Backgammon en évaluation *cubeful*. C'est ce qui rend visibles au
score les effets gammon-go et gammon-save — à 4-away/2-away, le joueur mené
joue 8/2 6/2 sur un 6-4 d'ouverture parce que son double précoce donnera
au gammon la valeur du match, ce qu'une évaluation sans videau ne peut pas
voir. La ligne *avant le jet*, elle, reste une équité **cubeless** : c'est
un fait de la position, pas une décision. L'évaluation n'est jamais
enregistrée : c'est un calcul, pas une analyse. Cliquer un coup
candidat l'affiche sur le plateau sous forme de flèches, exactement comme
dans le panneau Analyse. Le bouton **?** discret, dans la bande de
badges, mène au dépôt du moteur
dont viennent les chiffres,
`gammonNet <https://github.com/kevung/gammonNet>`_ ou
`Grebe <https://github.com/chalkstreamdev/grebe>`_ ; l'attribution complète
de gammonNet (réseau Strehl, configuration gammonNet) figure dans les Remerciements de
l'aide.

Dans le panneau Analyse, un clic sur l'en-tête d'une colonne trie les coups sur elle ; **Maj+clic**
l'ajoute comme critère suivant (ou inverse son sens si elle en est déjà un) : le rang de chaque
critère s'affiche dans l'en-tête, et le tri est retenu d'une session à l'autre.

Le panneau **roule** la position comme le panneau Analyse (voir
:ref:`rollouts`) : *Ctrl+clic* et *Maj+clic* sélectionnent des coups, le
clic droit ouvre le même menu — rollout, copie de la position et de
l'évaluation, ou de la position et des coups sélectionnés —, *Maj+R* lance ou
arrête le rollout et *Échap* l'annule ; une barre fine suit les parties
jouées, et chaque coup roulé porte son résultat dans la colonne **Rollout**
(sans dés, sous la décision de videau). Le plateau étant un brouillon, le
rollout n'est jamais enregistré : il se joue en mémoire, sans base ouverte
comme sur une base en lecture seule, et son résultat ne s'affiche que tant
que le plateau reste le même. Un rollout lancé avant une modification du
plateau ne s'affiche pas sur la nouvelle position.

Les deux icônes à gauche du bouton *Ajouter à la base* remettent le plateau
à la position de départ du backgammon, ou le vident ; elles font ce que font les
mêmes entrées du menu contextuel du plateau. Dans les deux cas le score
reprend l'argent, le videau retourne au centre, les dés sont retirés et le
trait revient au joueur du bas ; l'évaluation affichée est recalculée pour
la nouvelle position.

Le bouton **Ajouter à la base**, en fin de bande de badges, après la case *Défi*, enregistre
dans la base la position posée sur le plateau ; *CTRL-S*, la commande ``w``
et le bouton *Enregistrer la position* de la barre d'outils font de même.
L'évaluation affichée pour ce plateau (les coups quand les dés
sont posés, le videau sinon, avec son moteur et sa profondeur) est enregistrée avec la
position, telle que l'analyse par lot l'aurait écrite : la recherche
``s i ad:gammonnet``, ou ``s i ad:grebe``, retrouve ces positions (en ligne de
commande, ``--individual`` avec ``--analysis gammonnet`` ou ``grebe``). Si la position figurait déjà dans la base avec
une analyse (importée, du même moteur à une autre profondeur, rollout), cette
analyse est conservée telle quelle et la barre d'état dit que l'évaluation
affichée n'a pas été enregistrée ; si seul l'autre moteur embarqué l'avait
analysée, avec la même table d'équité, l'évaluation s'ajoute à la sienne comme
une seconde source ; sans évaluation affichée (moteur en cours
ou position refusée), seule la position est écrite, de même si la table d'équité de
match a changé depuis le calcul, ce que la barre d'état signale. Si l'analyse
automatique est activée, son lot démarre ensuite, comme après un
import. La barre d'état annonce le numéro de la position, y compris quand
elle figurait déjà dans la base : elle y est alors marquée comme importée
seule, et le filtre *Importée seule* (``s i``) la retrouve. Le panneau reste ouvert sur le même plateau, qui reste un plateau
brouillon : on peut déplacer un pion et ajouter la variante, et quitter le
panneau ramène à ce qu'on étudiait. Le bouton est désactivé tant qu'aucune
base n'est ouverte, ou tant que la position ne peut pas être enregistrée
(par exemple la position de départ du panneau, dont le joueur du haut a
sorti tous ses pions) ; son infobulle en donne la raison.

L'utilisateur édite la position des pions sur l'ensemble du plateau,
exactement comme en mode édition : clic gauche place un pion du joueur du
bas, clic droit un pion du joueur du haut. Le second tableau, celui de la
course, n'apparaît que lorsque la position obtenue est un bearoff pur (tous
les pions des deux joueurs dans leur jan) ; sur toute autre position, seul
le tableau des quatre colonnes communes (gain, gammon, backgammon,
cubeless) répond, et la décision porte sur les pions ou sur
un videau générique selon que des dés sont posés.

Dans chaque tableau de faits, une ligne par joueur — repérée par sa pastille
de couleur, le joueur noir étant toujours en bas. Le premier porte, tant
qu'aucun dé n'est posé, le gain, le gammon, le backgammon (probabilités,
sans le signe %) et l'équité cubeless du joueur ; le second, sur une
position de bearoff et dés posés ou non, l'EPC, le pip count, le wastage
(différence entre l'EPC et le pip count), le nombre moyen de lancers et
l'écart type.
Lorsque les deux joueurs ont des valeurs à comparer, une ligne **Δ** donne
les différences *signées* (bas − haut : négatif quand le joueur noir est en
avance). Hors position de course, poser des dés fait donc disparaître les
tableaux de faits eux-mêmes : les quatre colonnes qu'ils portaient viennent
de changer d'axe, au trait, en tête de la liste des coups.

La décision de videau a toujours la même forme, quelle que soit l'origine des
chiffres — table exacte, régime évalué ou évaluation gammonNet ordinaire :
**une ligne par option**, dans l'ordre *pas de double*, *double/prend*,
*double/passe*, avec son équité dans le référentiel de la position et son
écart à la meilleure option. L'ordre ne change jamais, contrairement à la
liste des coups : les trois options portent un nom, c'est donc le nom qu'on
lit, pas le rang. La meilleure se reconnaît à sa mise en valeur et à sa
cellule d'écart laissée vide. Lorsque le videau a déjà été retourné, les
options se lisent *pas de redouble*, *redouble/prend*, *redouble/passe*.

Une dernière ligne donne le **verdict**. Il prend quatre valeurs : *pas de
double*, *double, prend*, *double, passe* et *trop bon pour doubler*, cette
dernière lorsque jouer la position rapporte davantage que d'encaisser le
point : doubler serait alors une erreur pour la raison inverse de celle du
simple *pas de double*. C'est aussi le seul endroit où le panneau dit qu'il
n'y a **pas** de verdict, plutôt que de laisser croire à un calcul en cours :

* *pas de décision* — le régime n'y a pas droit ; le verdict de videau n'est
  jamais estimé (voir le badge *estimé*) ;
* *non évaluable à ce score* — le moteur refuse la position, typiquement un
  score hors de l'horizon de la table d'équité de match, c'est-à-dire un camp
  à plus de 64 points à faire ;
* *videau adverse* et *videau mort (Crawford)* — le videau ne peut pas être
  retourné. Les équités restent affichées, à titre indicatif, mais aucune
  option ne porte d'écart : une erreur, c'est ce que coûte un choix, et il
  n'y a pas de choix.

En money game, les règles **Jacoby** et **Beaver** actives sur la position
apparaissent sous le tableau de videau, en petits badges à côté du verdict
qu'elles changent : le verdict *pas de double* d'une position sous la règle
Jacoby n'est pas le même calcul que sans elle, et rien d'autre à l'écran ne
le disait.

Sous la règle **Beaver**, la ligne *double, prend* vaut la meilleure réponse
de l'adversaire autre que passer : prendre, ou *beaver* — redoubler aussitôt en
gardant le videau, la partie se jouant à quatre fois l'enjeu —, le doubleur
répondant alors par un *raccoon* (huit fois l'enjeu, videau chez lui) quand il
y gagne. Le verdict et les écarts se lisent sur cette ligne, comme sans la
règle ; au score, la règle ne s'applique pas.

Un troisième badge, **Videau max**, apparaît lorsque l'identifiant d'origine
plafonne le videau — au score comme en money game. Celui-là ne décrit pas le
calcul affiché au-dessus : l'évaluateur intégré ne modélise pas de plafond,
et le verdict est donc celui d'un videau libre. C'est justement pourquoi le
badge est là : un videau plafonné est la seule raison visible pour laquelle
blunderDB et eXtreme Gammon peuvent annoncer deux verdicts différents sur la
même position.

Le **joueur au trait** et la **position du videau** s'éditent
directement sur le plateau, comme en mode édition : cliquer le rectangle
bearoff/score d'un joueur lui donne le trait ; cliquer le videau fait
tourner centré → possédé bas → possédé haut (clic droit en sens inverse).
La valeur du videau reste épinglée — en money game les équités sont
exprimées en unités du videau courant, seul son propriétaire compte.
L'analyse est recalculée aussitôt. En régime estimé, le badge lui-même est
cliquable et ouvre directement l'onglet *Bearoff* de la configuration ; son
infobulle explique pourquoi (verdict de videau non estimable,
`ADR-0009 <https://github.com/kevung/blunderDB/blob/main/docs/adr/0009-race-win-chances-are-read-or-convolved-cube-verdicts-are-never-estimated.md>`__) et
comment étendre le domaine exact.

Le **score** s'édite lui aussi directement sur le plateau, comme en mode
édition : clic gauche sur le rectangle score d'un joueur décrémente son
nombre de points à faire, clic droit l'incrémente. Sortir du score *money*
(-1, -1) en éditant un seul camp aligne automatiquement l'autre camp sur la
même valeur plutôt que de laisser un score incohérent. Sur une position de
bearoff en régime *exact*, passer d'un score money à un score de match
laisse la probabilité de gain telle quelle (une lecture en base, valable
quel que soit le référentiel) mais bascule l'équité et le verdict de videau
affichés vers ceux du régime *évalué* — la table exacte étant money par
construction, elle ne sait pas répondre à la question posée au score. Le
badge devient alors composite (« exact (gain) · évalué (videau) ») pour le
dire explicitement.

Les **dés** s'éditent enfin de la même façon, et ce sont eux qui décident de
la question posée : des dés posés font une décision de pions (la liste des
coups candidats), pas de dés une décision de videau. Clic gauche sur un dé
fait monter sa valeur (6 revient à 1), clic droit la fait descendre (1 revient
à 6) ; cliquer un dé sur un plateau qui n'en a pas en pose deux d'un coup —
un seul dé ne serait ni une décision de pions ni une décision de videau.
Cliquer le rectangle d'un joueur retire les dés pour poser une question de
videau, et le clic suivant sur un dé les remet tels qu'ils étaient.

*RETOUR ARRIERE*, ou *Effacer la position* dans le menu d'un clic droit en
dehors du plateau, efface la position : plateau vide, score money (-1, -1),
pas de dés posés — des valeurs propres au panneau Eval, différentes de
celles utilisées en mode édition (7 partout, dés 3-1), pour rester
cohérentes avec ce que le panneau affiche par défaut. *Position de départ*,
dans le même menu, pose les pions d'une partie neuve sur ces mêmes valeurs.

.. _eval_cartes:

Cartes des scores et des jets
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~

Un sélecteur à trois segments en tête du panneau choisit sa vue : **Décision**
(le panneau décrit plus haut), **Scores** et **Jets**. Seule la vue affichée
calcule : les cartes et l'évaluation au repos partagent un seul créneau de
calcul, lancer l'une annule l'autre, et chaque changement de vue relance le
calcul de la vue qui apparaît. Dans les deux cartes, un résultat d'abord
affiché en 0-ply est affiné à la profondeur d'affichage configurée, 2-ply au
plus ; la progression s'écrit « 2-ply : n / N ». Changer de position dans
l'application annule le calcul en cours. Un calcul affiché passe avant les
tâches de fond : pendant qu'il tourne, une analyse gammonNet par lots ou un
rollout en cours *cède* à son prochain point de contrôle, puis reprend (voir
:ref:`le panneau Calculs <manuel_calculs>`).

**Carte des scores.** Une décision de videau n'est pas une propriété du
damier : les mêmes pions, le même compte de pips, se doublent à 2-away/4-away
et ne se doublent pas à 4-away/2-away. La vue Scores montre la décision de la
position à tous les scores d'un match de N points (N impair, de 3 à 15). La
ligne est le nombre de points qu'il reste à faire au joueur au trait
(*Moi*), la colonne celui de son adversaire (*Adversaire*) ; la première
ligne et la première colonne sont le 1-away, comme dans la table du panneau
Référence. Avec des dés, elles sont la partie Crawford, repérée par « C » ;
sans dés, elles sont post-Crawford, repérées par « PC », le videau étant mort
dans la partie Crawford. Une position post-Crawford n'est donc jamais encadrée
sur une case Crawford.

Avec des dés, chaque case porte la lettre du meilleur coup à ce score (A le
plus fréquent de la grille, puis B, C…) et son équité en dessous. Les trois
premiers coups ont chacun une couleur ; à partir du quatrième, un groupe gris
garde sa lettre. La teinte est plus forte quand la marge sur le deuxième coup
est large (0,050 et plus), et « ≈ » marque une marge sous 0,010. Sans dés, la
case dit le verdict de videau — *ND* (pas de double), *D/T* (double, prend),
*D/P* (double, passe), *TG* (trop bon) — avec les mêmes teintes ; la marge
d'un double est la plus petite de celle entre doubler et ne pas doubler et de
celle entre prendre et passer. La case 1-away/1-away, où le videau n'a
aucune valeur, porte *DMP* (double match point). Le score de
la position est encadré. La grille paraît aussitôt à 0-ply, puis à 1-ply si
la profondeur réglée est plus grande ; à 2-ply, elle se raffine ensuite case
par case en partant de ce score. Une case pas encore à la profondeur réglée
est en pointillé. Une case
où le videau de la position ne peut pas se trouver porte un tiret, et son volet
dit pourquoi. Sur une prise ou une passe (videau proposé), chaque case donne
la décision du doubleur à ce score, comme la vue Décision. La
légende à droite a un bouton par coup ou par verdict (lettre ou sigle,
notation, nombre de scores) : un clic met ses cases en évidence. Avec des dés,
le survol d'une case montre son coup sur le plateau. Un clic sur une case
ouvre un volet avec le score, puis, avec des dés, le tableau des coups
candidats à ce score — le même que la vue Décision, d'abord à 0-ply puis à la
profondeur réglée, le survol d'une ligne montrant le coup sur le plateau —,
ou, sans dés, les équités de pas de double, double/prise et double/passe et le
verdict ; un clic sur une autre case interrompt le calcul de la précédente. Le
volet porte aussi **Évaluer**, qui bascule la vue Décision à ce score ; il
passe sous la grille quand le panneau est étroit ; le volet d'une case au
tiret dit *Refusé* et n'a pas **Évaluer**. Le sélecteur *Match en N* choisit
la longueur ; sa valeur par défaut (9) se règle dans la configuration, onglet
*Moteurs*, ligne *Match par défaut*.

Les commandes ``sm`` et ``cm`` ouvrent cette vue. Elle remplace l'ancienne
matrice du videau, dont la grille se calcule toujours hors de l'interface avec
la commande :ref:`cubematrix <cli_cubematrix>` de la ligne de commande.

**Carte des jets.** La vue Jets évalue les 21 jets de la position, dés
ignorés : pour chacun, le meilleur coup, l'équité du joueur au trait après
l'avoir joué, et son écart à la **moyenne** (la moyenne des équités pondérée
par les chances du jet sur 36). Le tableau se trie par colonne ; la grille
6×6 colore chaque jet de l'orange (moins bon) au bleu (meilleur) en passant
par un gris neutre, avec l'écart écrit dans la case. Le **marché perdu**
compte les jets après lesquels un double serait refusé : double/passe, ou trop
bon pour être joué ; la ligne et la case portent « D/P » et un cadre, et le
compte « n/36 » filtre les lignes d'un clic. Il n'existe que si le joueur peut
doubler. L'en-tête donne aussi le meilleur et le pire jet, et l'écart-type.
Un jet sans coup légal s'écrit *Danse*. Les 21 jets paraissent aussitôt à
0-ply, puis à 1-ply si la profondeur réglée est plus grande ; à 2-ply, ils se
raffinent ensuite un à un. Une ligne pas encore à la profondeur réglée est
grisée, sa case en pointillé.

Sélectionner un jet laisse le plateau sur la position *avant* le jet : les dés
du jet y sont posés et son meilleur coup y est dessiné en flèches.
**Réponses ›**, le double-clic ou *ENTRÉE* jouent ce coup : le plateau passe à
la position après lui et la carte aux jets de l'adversaire. Le chevron de la
ligne sélectionnée déplie, sous elle, les autres coups légaux du jet (pas sur
une danse), chacun avec son écart au meilleur, évalués ensemble à 0-ply, ou à
la profondeur plus grande qu'une évaluation de ce jet a déjà atteinte dans le
panneau ; survoler un coup dessine ses flèches, cliquer dessus le joue. Le fil
d'Ariane montre les jets joués depuis la position de départ, en petits dés,
avec un trait de couleur pour le camp qui les a joués (bleu le joueur de la
position de départ, orange son adversaire) ; chaque maillon remonte. Le
dernier maillon, en pointillé, est le jet sélectionné et pas encore joué, ou
deux dés vides sans sélection. La profondeur est sans limite. Changer la position d'une autre
façon remet le fil à zéro. Le menu contextuel d'un coup candidat (Analyse ou
Évaluation) offre *Réponses adverses*, qui ouvre cette vue sur la position
après ce coup (grisé quand la notation du coup peut mener à plusieurs
plateaux), et *Carte des scores*. La commande ``jets`` ouvre la vue.

Une carte déjà calculée tant que blunderDB reste ouvert — des jets ou des
scores, à la profondeur demandée ou à une profondeur qu'un calcul plus profond
a traversée — s'affiche aussitôt, sans nouvelle recherche, et un calcul plus
profond reprend à la dernière profondeur connue. Changer la position, la
profondeur, l'élagage ou la table d'équités de match relance la recherche.

Une fois la carte des jets achevée, blunderDB calcule en fond les cartes un jet
plus bas, pour que **Réponses** s'affiche aussitôt : les réponses aux 21 jets à
0-ply, puis à 1-ply, et celles du seul jet sélectionné à la profondeur réglée.
Le jet sélectionné passe en premier. Ce calcul cède les cœurs au calcul
affiché et aux autres calculs visibles, et s'arrête dès qu'on quitte la carte
ou qu'on descend une autre branche ; sélectionner un autre jet le réoriente
sans refaire les profondeurs déjà achevées, mais une profondeur interrompue en
cours de route est perdue et reprend du début. Un jet dont les réponses sont
prêtes à la profondeur réglée porte un « › » dans le tableau et un trait sous
sa case ; aux autres, **Réponses** affiche aussitôt le 1-ply et raffine
ensuite. Une carte ainsi préparée est, au bit près, celle qu'un calcul direct
donnerait.

.. _panneau_reference:

Panneau Données de référence
~~~~~~~~~~~~~~~~~~~~~~~~~~~~

Le panneau **Données de référence** réunit les tables du score. Il s'ouvre par
*CTRL-MAJ-R* ou la commande ``ref``, sans base ouverte. Les commandes ``met``,
``tp2``, ``tp4`` et leurs variantes ``_live`` / ``_last``, ``gv1``, ``gv2`` et
``gv4`` l'ouvrent sur l'onglet de la table demandée (MET, Points de prise ou Valeurs du gammon ; les variantes d'une même famille ouvrent le même onglet). Les lignes et les colonnes
sont les scores away (les points restants pour gagner le match) : la ligne est le joueur dont on
parle, la colonne son adversaire. Cinq onglets :

* **MET** — la table d'équité de match Kazaross-XG2, de 1-away à 15-away,
  en pour cent de chances de gagner le match ;
* **Points de prise** — au videau 2 (de 2-away à 9-away) et au videau 4
  (de 3-away à 9-away), chacun en deux grilles côte à côte : course longue (videau
  vivant) et dernier lancer (videau mort) ;
* **Valeurs du gammon** — aux videaux 1, 2 et 4 ;
* **Agrégé** — une grille de 2-away à 9-away, dont une légende en tête
  rappelle l'organisation de chaque case. Elle porte trois lignes : le point de
  prise au videau 2 (vivant / mort), au videau 4 (vivant / mort), puis les
  valeurs du gammon aux videaux 1, 2 et 4, en couleur atténuée. Un tiret marque
  une valeur que la table ne définit pas à ce score ;
* **Nombres de Neil** — un raccourci de tête de la MET, dû à Neil Kazaross.

**Les nombres de Neil.** L'équité du meneur s'estime par
E ≃ 50 % + (écart de score) × Neil(*n*), où *n* est l'away du **suiveur**. L'onglet donne le nombre pour chaque *n* de 3 à 25,
en entier et fraction exacte (6½ à 7, 5⅔ à 9, 5⅓ à 10, 4¾ à 12 ; sans glyphe
de fraction, « 3 5⁄12 ») : les points d'ancrage (10 à 3-away, 9 à 4-away,
8 à 5-away, 7 à 6-away, 6 à 8-away, 5 à 11-away, 4 à 15-away, 3½ à 19-away et 3 à 25-away) sont en caractères
droits, les valeurs intermédiaires, obtenues par interpolation linéaire
entre deux ancrages, en italique. Par exemple, à 3-away contre 5-away,
l'estimation est 50 + 2 × 8 = 66 %, et la MET donne 64,8 %. Sous la ligne des
nombres, une grille meneur × suiveur, de 2-away à 15-away : chaque
case donne l'estimation et, en petit, son écart avec la MET Kazaross-XG2, pour
voir où le raccourci dévie. Le raccourci ne tient pas quand le meneur est à 1-away
ou 2-away : la ligne du meneur à 2-away montre la valeur de la MET, en
couleur atténuée et sans écart.

.. _eval_amener_position:

Amener une position dans le panneau Eval
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~

Le panneau s'ouvre par défaut sur une position de bearoff, mais l'étude part
le plus souvent d'une position déjà en main. Quatre gestes l'y amènent :

* **Clic droit sur le plateau**, dans un panneau d'analyse ou pendant la
  navigation d'un match, puis *Évaluer cette position* : le panneau Eval
  s'ouvre directement sur cette position, telle qu'elle est affichée ;
  *Évaluer le miroir de cette position* l'y ouvre vue de l'autre camp. Le
  menu contextuel n'apparaît pas dans le panneau Eval ni dans le panneau
  Recherche, où le bouton droit sert déjà à poser les pions de l'autre
  couleur.

* **Clic droit sur le plateau, puis** *Évaluer dans un nouvel onglet* : une
  nouvelle vue, nommée *Variante de #n* (n étant le numéro de la vue
  d'origine), s'ouvre dans le panneau Eval sur la position affichée, où
  poser librement des variantes. La vue d'origine garde sa position, sa liste
  et son analyse. Ce choix n'est pas offert dans le panneau Transcription.

* **CTRL-C puis CTRL-V** : copier la position depuis le panneau d'analyse,
  puis la coller une fois dans le panneau Eval. Le collage accepte aussi un
  identifiant venu d'ailleurs — un XGID (eXtreme Gammon, GNU Backgammon, une
  autre instance de blunderDB), un OGID (OpenGammon), un ArkID (la notation
  de blunderDB, voir le :ref:`glossaire <glossaire>`) ou un ID GNUbg (GNU
  Backgammon) : il suffit qu'il soit dans le presse-papier.

* **La commande** ``import XGID=…`` (ou ``import OGID=…``, ``import ArkID=…``) pour le cas où
  l'identifiant n'est pas dans le presse-papier mais dans un message, sur un
  forum lu dans un terminal, ou produit par un script. C'est le même verbe
  qu'``import`` tout court : sans argument il ouvre un sélecteur de fichiers,
  avec un argument il lit l'identifiant. Le chemin est ensuite identique à
  celui du collage — même lecture, même déduplication, même ouverture de la
  position importée.

Un OGID ou un ArkID ne porte qu'une position : ni évaluation, ni commentaire. La position
arrive donc sans analyse, exactement comme un XGID nu, et l'évaluateur intégré
peut la combler ensuite.

Un ID GNUbg se colle sous la forme que GNU Backgammon copie : l'ID de position
et l'ID de match joints par deux-points (``4HPwATDgc/ABMA:cIkFAAAAAAAE``), ou
les deux lignes *Position ID* et *Match ID*. L'ID de position seul ne dit ni le
joueur au trait, ni les dés, ni le score : la position arrive alors au trait du
joueur du bas, sans dés, en partie d'argent, videau au centre.

Dans un OGID, la partie Crawford se lit au ``C`` qui suit la longueur du match
(``7C``) : sans lui, un joueur à un point du but est après la Crawford. Dans un
ArkID, c'est le ``c`` qui suit les scores (``[14c]``), avec le même effet.

Un ArkID s'obtient par *Copier l'ArkID* dans le menu d'une position (voir
:ref:`menu_contextuel_actions`), par la commande ``arkid`` (voir :ref:`cli_arkid`) ou, pour
un serveur, par la route ``positions.arkId``. La position collée retombe sur la
même ligne de la base que l'original.

**Une capture d'écran du plateau** (eXtreme Gammon, thème par défaut) se lit de
trois façons : coller l'image (*CTRL-V*), la glisser sur la fenêtre, ou l'ouvrir
par *CTRL-I* (``.png``, ``.jpg``). Aucune base n'est nécessaire. La position lue
arrive sur le plateau d'édition, et elle n'est qu'une proposition : les points et
le videau dont la lecture n'est pas sûre sont cerclés d'orange ; un doute qui ne
se cercle pas (le sens du plateau quand les numéros des points sont hors de
l'image, des dés illisibles) et ce qu'une capture ne montre jamais (le score, le
camp au trait quand les dés sont cachés) sont nommés dans la barre d'état. Corrigez le plateau comme d'habitude, puis
enregistrez par le geste habituel : rien n'est enregistré avant. Une image où
aucun plateau connu n'est reconnu est refusée, avec le motif dans la barre
d'état. La même lecture existe en ligne de commande (``capture``).

Le plateau du panneau Eval est un brouillon : la position y arrive sans son
identifiant de base, de sorte qu'aucune modification faite ici ne peut
réécrire l'enregistrement dont elle provient. Toutes les éditions habituelles
du plateau y restent disponibles (pions, videau, dés, score), et l'évaluation
suit chaque modification.

Dans l'autre sens, *CTRL-C* copie le plateau du panneau Eval dans le
presse-papier, avec un XGID recalculé à partir des pions posés — donc collable
directement dans eXtreme Gammon ou dans une autre instance de blunderDB. Seule
la position voyage : l'évaluation affichée par le panneau n'est pas un
enregistrement de la base et n'accompagne pas la copie.

En quittant le panneau Eval, la position consultée auparavant est restaurée :
le brouillon n'est jamais enregistré tout seul.

Lorsque la position est un bearoff pur (tous les pions des deux joueurs dans
leur jan) et qu'aucun dé n'est posé, la décision de videau affiche, pour le
joueur au trait :

* en régime *exact* : les équités money (cubeless, sans double, double/prend,
  double/passe) et le **verdict de videau money** (pas de double, double/prend,
  double/passe ou trop bon pour doubler) — hors score de match, voir plus
  haut pour le cas du score,

* en régime *évalué* : les mêmes équités et le même verdict à quatre valeurs,
  mais **joués par gammonNet** (recherche + modèle de videau Janowski) plutôt
  que lus dans une table — disponibles **même au score de match**, ce que le
  régime estimé n'a jamais pu offrir ;

* en régime *estimé* : le verdict de videau n'est alors volontairement pas
  affiché — seule la probabilité de gain, dans le tableau de faits,
  accompagnée de sa marge d'erreur, reste disponible.

Dès que des dés sont posés sur une position de course, cette décision de
videau *avant le jet* disparaît — le plateau demande alors une décision de
pions, pas de videau — mais la probabilité de gain, elle, reste un fait de
la position, pas une décision : elle rejoint la ligne *avant le jet* en
tête de la liste des coups, à côté de l'EPC qui, lui, reste affiché juste à
gauche.

Un badge indique le régime : **exact** (valeur lue dans une base de données
two-sided), **évalué · <profondeur>** (joué par gammonNet — la profondeur
affichée est celle qui a effectivement produit le chiffre montré),
**estimé ± marge**, ou, au score de match dans le domaine exact,
**exact (gain) · évalué (videau)** — voir plus haut. Le régime exact l'emporte
partout où il est disponible ; sinon le régime évalué s'affiche dès qu'il a
fini de calculer, remplaçant en place le régime estimé montré pendant
l'attente. Voir :ref:`epc_methodologie` pour la définition précise des trois
régimes et de leurs hypothèses.

**Élargir le domaine exact.** La table calculée au premier lancement couvre
6 pions par joueur. Deux moyens d'aller au-delà, dans l'onglet *Bearoff* de la
configuration :

* calculer une table deux faces plus large — jusqu'à TS-06-15 si la machine a
  la mémoire pour. L'onglet annonce la taille, la mémoire et le temps sur cette
  machine avant de commencer, et le calcul se met en pause et se reprend. Un
  calcul annulé laisse un fichier ``.part`` qui n'est jamais lu comme une
  table ;

* indiquer un fichier ``.bd`` two-sided de gnubg quelconque. La base au
  domaine le plus large l'emporte automatiquement.

**Le plateau du panneau est un brouillon, et il est retenu.** Quitter le
panneau Eval puis y revenir retrouve la position sur laquelle on l'a laissé,
et non le plateau de sortie par défaut : ce dernier n'est servi qu'à la
première ouverture de la session. Envoyer une position de la base vers le
panneau l'emporte sur ce souvenir, et *RETOUR ARRIERE* rend le plateau par
défaut à tout moment. Rien n'est enregistré dans la base au passage — le
brouillon n'a pas d'identité de position, et son évaluation est recalculée à
l'arrivée plutôt que transportée.

**Mode défi.** La case *Défi*, dans la bande d'en-tête, active un mode
entraînement : à chaque modification de la position, les valeurs de trois
zones sont masquées (remplacées par « ··· ») ; un clic sur une zone révèle
cette zone seulement. Sans dés, ce sont la ligne du joueur du bas, la ligne
du joueur du haut et la décision de videau — la
ligne Δ n'apparaît qu'une fois les deux lignes joueurs révélées. Le bloc de
décision garde alors ses trois lignes : ce sont ses valeurs, son verdict et
la mise en valeur de la meilleure option qui disparaissent, faute de quoi
l'exercice se résoudrait en cherchant la ligne en gras. Dés posés
sur une position de course, la ligne EPC de chaque joueur se masque comme
avant, mais la troisième zone couvre alors la ligne *avant le jet* et la
liste des coups **ensemble** : la liste étant classée du meilleur coup au
pire, la révéler partiellement en donnerait déjà la réponse. Dés posés hors
position de course, cette même zone unique couvre à elle seule tout ce que
le panneau affiche. On peut ainsi s'entraîner à estimer l'EPC de chaque
camp, puis à se prononcer sur le videau ou sur le coup à jouer, avant de
vérifier. Le réglage est mémorisé.

.. _eval_sans_base:

**Sans base ouverte.** Le panneau Eval n'a pas besoin de base : on y pose, colle (*CTRL-V*) et modifie une position,
on l'évalue, on la roule, on la copie en texte (*CTRL-C*) ou en image
(*CTRL-X*, et *CTRL-X CTRL-X* avec l'évaluation). Le clic droit dans le
panneau propose aussi *Enregistrer l'image (SVG)…* et *Enregistrer l'image
(PNG)…*. Le plateau de l'onglet Recherche est lui aussi un brouillon : il
s'édite et reçoit un collage sans base, et l'on passe de l'un à l'autre sans
rien perdre ; lancer la recherche, elle, demande une base. Seuls *Ajouter à la
base* et *CTRL-S* exigent une base dans le panneau, et la barre d'état le dit.
Aucune base n'est créée en coulisse. Dans le panneau Eval comme dans l'onglet
Recherche, la commande ``import XGID=…`` (ou ``import OGID=…``, ``import ArkID=…``) pose la position
sur le plateau brouillon, sans base. L'onglet **Entraînement** s'ouvre lui
aussi sans base : *Scores*, *Pions*, *Bearoff* et *Évaluation* sont
disponibles, *Décision* est désactivé avec la raison affichée, et la session
terminée n'est pas enregistrée (le journal l'indique). La Direction de tournoi
exige une base ouverte.

Pour fermer le panneau Eval, appuyer sur *CTRL-E* ou basculer sur un autre onglet.

.. _epc_methodologie:

Méthodologie et hypothèses du panneau Eval
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~

Chaque valeur affichée par le panneau repose sur des hypothèses précises,
énoncées ici exhaustivement.

**Domaine.** La *zone course* — probabilité de gain et verdict de videau — ne
traite que le bearoff pur : tous les pions restants des deux joueurs dans leur
jan intérieur. La position est évaluée *avant le lancer* ; les dés
éventuellement posés sont ignorés.

Les **blocs EPC**, eux, vont plus loin : un camp obtient son
EPC dès que son pion le plus éloigné tient dans la table une face chargée. Avec
la table par défaut (six points) c'est l'ancienne règle du jan ; avec une table
à huit points, calculée depuis l'onglet *Bearoff*, un camp dont un pion est sur
la 8 est traité comme les autres. Rien n'est extrapolé : un pion un point trop
loin n'a simplement pas d'EPC, exactement comme un pion sur la 7 n'en avait pas
avant. Quand la table qui a répondu n'est pas celle à six points, son nom
apparaît dans le coin du bloc course (« OS-08 ») — sans lui, on lirait « six »
par défaut et on croirait le camp entièrement rentré.

**Blocs EPC (toujours exacts).** L'EPC, le nombre moyen de lancers et
l'écart type proviennent de la distribution exacte du nombre de lancers pour
sortir tous les pions, lue dans la base one-sided de GNUbg (6 à 10 points,
15 pions, calculée sur la machine). EPC = lancers moyens × 49/6 (49/6 ≈ 8,167
est la moyenne exacte de pips par lancer, doubles comptés quatre fois) ;
wastage = EPC − pip count. L'unique idéalisation est le *jeu one-sided
optimal* : chaque joueur minimise ses propres lancers en ignorant
l'adversaire — c'est la définition standard de l'EPC.

**Probabilité de gain, régime exact.** Lecture directe dans la base two-sided
disponible la plus large (TS-06-06 calculée au premier lancement, fichier
externe, ou TS-06-11 calculée depuis l'onglet *Bearoff*). Ces bases résultent d'une analyse rétrograde complète sous jeu
two-sided optimal des deux camps : aucune hypothèse supplémentaire, erreur
limitée à la quantification (< 0,002 %).

**Probabilité de gain, régime estimé.** Hors du domaine de la base : la
probabilité est obtenue en convoluant les deux distributions one-sided (le
joueur au trait gagne si son nombre de lancers est inférieur ou égal à celui
de l'adversaire), puis en appliquant une correction polynomiale figée,
calibrée hors ligne contre la base TS-06-11. Trois hypothèses :

* **indépendance** des deux processus de sortie — structurelle en course,
  sans contact il n'y a aucune interaction ;

* **jeu one-sided optimal des deux camps** — c'est *l'approximation* : en
  réalité le joueur mené dévie pour jouer la variance et le meneur pour la
  sécurité. L'effet mesuré est un biais antisymétrique (la convolution
  exagère l'avance du meneur) que la correction absorbe statistiquement ;

* la **correction** a été calibrée et validée sur le domaine de l'oracle
  (jusqu'à 11 pions par joueur). Erreur résiduelle mesurée : écart type
  0,05 %, 99e centile 0,17 %, maximum observé 0,9 % (en points de
  probabilité de gain). **Au-delà de 11 pions par joueur, cette borne est
  extrapolée** — la tendance est monotone mais aucun oracle ne la certifie.

**Équités et verdict de videau (régime exact seulement).** Les équités
affichées sont celles du **money game, sans Jacoby**, dans le référentiel de
la littérature du bearoff. Dans le domaine ≤ 11 pions par joueur, les
gammons sont impossibles (chaque camp a déjà sorti au moins 4 pions) : ce
n'est pas une approximation. Le verdict (pas de double / double, prend /
double, passe) est reconstruit exactement des équités stockées, selon la
règle de GNUbg, validée trait pour trait contre son analyse.

.. note:: Les équités cubeful supposent un **jeu de videau optimal des deux
   camps jusqu'au bout** : les recubes futurs sont intégralement valorisés
   (analyse rétrograde complète). Dans les courses très volatiles de fin de
   partie, la cascade de recubes mange presque tout l'avantage du camp au
   trait — les équités « sans double » et « double/prend » peuvent alors
   être proches de zéro là où un moteur comme XG, dont le modèle de videau
   ne valorise pas cette cascade, affiche des valeurs proches du dead cube
   (par exemple 2 pions sur le point 3 contre 2 pions sur le point 2 :
   62 % de gain, D/T exact +0,006 contre +0,475 chez XG). La **décision**
   affichée, elle, coïncide avec celle des moteurs.

**Probabilité de gain et verdict, régime évalué.** Hors du domaine exact, la
probabilité de gain provient de la sortie brute de gammonNet (recherche 0-ply,
puis à la profondeur configurée, jamais lue dans une table), et le verdict d'un
« Decide » Janowski appliqué à cette sortie — la recherche *joue* la
trajectoire au lieu d'en résumer un instantané, ce qui est précisément ce que
le régime estimé ne pouvait pas faire (voir plus bas) et permet, seul des
trois régimes avec l'exact, un verdict **au score de match**.

Ce régime a été mesuré, pas seulement supposé, contre la table two-sided
intégrée (``TestEvalMeasure``, 4000 décisions money échantillonnées,
paramètres canoniques 2-plis k=12) : accord de verdict money **93,4 %**
(3735/4000), ventilé par distance au point de prise de gammonNet — 61,1 % à
moins de 1 % du point de prise (la zone la plus sensible à un pile ou face),
88,3 % entre 1 et 5 %, 91,5 % entre 5 et 10 %, 94,0 % entre 10 et 20 %,
94,4 % au-delà. Écart de probabilité de gain : moyenne 0,85 %, médiane
0,44 %, 95e centile 3,21 %, maximum 8,30 %. Écart d'équité cubeful : moyenne
0,039, médiane 0,018, 95e centile 0,151, maximum 0,406. La forme est celle
attendue : l'essentiel du désaccord se concentre exactement au point de
prise, où deux méthodes légitimement différentes divergent le plus sur une
décision serrée — pas une erreur diffuse qui coûterait de l'équité partout.

Cette mesure porte sur des décisions **money**, en course. Le verdict au score
de match — que ce régime est seul à savoir rendre — et les positions de contact
n'ont pas de mesure publiée : ce qui précède ne se transporte pas à ces cas.

**Pourquoi pas plus profond que 2 plis ?** Parce que la mesure dit que cela ne
rapporte rien. Une décision de pions à 3 plis évalue le réseau **14 fois plus**
qu'à 2 plis (159 000 évaluations contre 11 400, moyenne sur vingt décisions
réelles) et prend environ 14 fois plus de temps (3,9 s contre 0,27 s sur un
seul cœur de la même machine). Sur quarante décisions réelles rejouées aux
deux profondeurs, la recherche plus profonde a changé d'avis **deux fois**, et
les deux fois le gain qu'elle s'attribuait à elle-même valait au plus 0,0002
d'équité normalisée : deux ordres de grandeur sous 0,020, le seuil à partir
duquel eXtreme Gammon parle d'erreur. Par décision, tous cas confondus, le gain
est de 0,0000.

Les 2 plis restent donc le défaut ; 3 et 4 plis se choisissent dans l'onglet
*Moteurs* de la configuration. À 3 et 4 plis, comme dans GNUbg, seule la
racine compare plusieurs coups : à chaque nœud intérieur, la réplique retenue
est la meilleure à 0 pli, seule approfondie. Il ne s'agit pas de dire que 3 plis ne vaut
rien en général, mais que sur *ce* réseau, avec ce filtre, il ne paie
pas l'attente de quelqu'un devant un panneau. La mesure est reproductible
(``TestThreePlyMeasure``) et la conclusion se rejugera si le réseau change.

**Pourquoi le verdict estimé n'existe-t-il pas ?** Ce qui suit vise
spécifiquement la méthode par *convolution* (régime estimé), pas le régime
évalué ci-dessus : l'équité cubeful est un problème de *trajectoire* (quand
doubler), qu'aucun résumé statistique de la position ne capture — le meilleur
modèle statique mesuré laisse une erreur résiduelle (écart type 0,016
d'équité, maximum 0,20) qui suffit à inverser toutes les décisions serrées.
De même, la conversion du verdict au score de match via une table d'équités
de match a été mesurée insuffisante (12 % de désaccords avec l'analyse
2-ply de GNUbg, avec de vraies bourdes). Un verdict faux affiché avec aplomb
étant pire que pas de verdict, la convolution n'a jamais eu le droit
d'afficher de verdict — c'est une recherche qui joue la trajectoire, pas un
résumé statistique, qui comble ce trou.

.. note:: Les bases de bearoff sont des tables mathématiques immuables.
   blunderDB les calcule lui-même, à l'identique de l'outil ``makebearoff`` de
   GNUbg — octet pour octet — dans l'onglet *Bearoff* de la configuration ou
   avec ``blunderdb bearoff generate``.

