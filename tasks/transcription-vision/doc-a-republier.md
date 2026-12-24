# Documentation de la vision, à republier à l'activation

La documentation publiée ne décrit que ce qui est disponible. Le jour où `VISION_AVAILABLE`
(`frontend/src/vision/available.js`) passe à vrai, remettre ce texte, puis les huit `.po`
(`doc/CLAUDE.md`) et `make help`.

## `doc/source/manuel_matchs.rst`

Avant le paragraphe « Des repères se déduisent les **durées** de décision » :

```rst
.. _transcription_vision:

**La vue du plateau et la ligne de temps.** Le bouton de calibration de la barre
vidéo demande neuf clics dans l'image : les coins des deux tables, en
faisant le tour du plateau dans la numérotation du joueur du bas (points 1, 6, 7,
12, 13, 18, 19 puis 24), puis un pion du joueur 1 posé sur une flèche. La vidéo
se met en pause et une marge entoure l'image : un coin hors du cadre s'y clique.
Les
calibrations sont nommées et retenues pour la vidéo, et le bouton ◌ affiche des
pions fantômes pour vérifier le calage. Quand le stream affiche un
overlay de score ou de position, le bouton ▭ de la même barre en trace la zone :
deux clics sur deux coins opposés, puis ▭✕ pour l'oublier. Une zone trop petite
pour être surveillée est refusée (« Calibration échouée »). L'analyse de la
vidéo suit alors le plateau et cette zone ; elle n'écrit rien dans le
brouillon.

Sous la vidéo, une **ligne de temps** place les événements que l'analyse a
relevés : jet, repos et reprise des dés, début et fin de partie, plateau perdu ou
retrouvé, overlay modifié. Un clic sur un marqueur amène la vidéo à cet instant,
lecture ou pause conservée ; son info-bulle donne l'événement et son état. La
**forme** dit la certitude : un cercle pour un événement sûr, un losange pour un
événement à vérifier, un triangle pour un événement incertain ; la couleur ne
fait que la doubler. *g* saute au marqueur suivant et *MAJ-G* au précédent, tous
états confondus.

Le premier dé saisi d'une action pose le repère du jet à l'instant où les dés se
sont immobilisés sur la table, quand ce repos est sûr et date d'au plus une
minute ; sinon, ou si le plateau est hors de vue, il garde l'instant courant.

Deux indicateurs signalent ce que l'analyse ne peut garantir. **Vue perdue**
apparaît dans la barre de calibration tant que le plateau calibré n'est plus
dans l'image. Le pictogramme ◐ au-dessus de la vidéo signale, pendant trente
secondes, que l'overlay a changé sans qu'un événement de la partie l'explique :
la zone tracée ne correspond peut-être plus à la partie et se retrace par ▭.
```

## `doc/source/raccourcis.rst`

Dans la table du panneau de transcription, entre `[ / ] (vidéo attachée)` et `o (vidéo attachée)` :

```rst
   "g / MAJ-G (vidéo attachée)", "Sauter au marqueur suivant / précédent de la ligne de temps sous la vidéo, lecture ou pause conservée (:ref:`détail <transcription_vision>`)."
```

Dans la même table, après la ligne `g / MAJ-G` :

```rst
   "u / MAJ-U (propositions de l'assistant)", "Aller à la proposition douteuse suivante / précédente, en bouclant ; après un clic sur le nombre « a priori », aux seuls coups changés par l'a priori du moteur (:ref:`détail <transcription_assistant>`)."
```

## `doc/source/manuel_matchs.rst` : l'assistant de transcription

À la suite du texte de la vue du plateau :

```rst
.. _transcription_assistant:

**L'assistant de transcription.** Le bouton *Assistant* de la barre du panneau l'allume
ou l'éteint à tout moment ; il est retenu sur ce poste. Éteint, l'assistant ne propose
rien et le panneau est celui de la saisie manuelle. Ce que l'assistant écrit est une
*proposition* : une action en italique, marquée de la forme de son état, un cercle
(sûre), un losange (à vérifier) ou un triangle (incertaine) ; l'info-bulle de la cellule
en donne la raison. Les deux derniers états sont les propositions *douteuses*.

Tant qu'il reste une proposition, une ligne au-dessus de la transcription les compte ;
le nombre de douteuses se clique et mène à la suivante, comme *U* et *MAJ-U*. Une
proposition s'accepte seule (*Entrée*, ou *Accepter*, quand le Cursor est dessus) ou se
retire seule ; *Accepter jusqu'ici* accepte en bloc les propositions jusqu'à la cellule
courante, sans jamais dépasser la première qui n'est pas sûre : il s'arrête avant elle et
y mène le Cursor. *Retirer les propositions* les retire toutes. Corriger une proposition la
remplace par la saisie de l'utilisateur, qui n'est jamais touchée par ces gestes.
*CTRL-Z* défait un lot comme n'importe quel geste. *Terminer* annonce le nombre de
propositions non relues, dont les douteuses, sans rien interdire : elles passent dans le
Match telles quelles.
```

À la suite, pour la lecture du coup :

```rst
**Le coup lu sur la vidéo.** Sur une vidéo locale calibrée, l'assistant lit le coup de
chaque jet saisi pendant la lecture. La calibration demande neuf clics : les huit coins des deux
tables, puis un pion du joueur 1 ; une calibration plus ancienne se refait par *Calibrer (9 clics)*, à côté
du bouton *Assistant*. La lecture porte sur l'image après le jet, le choix sur les seuls
coups légaux de ce jet ; l'équité n'y entre pas.

À côté du bouton s'affiche le coup lu. Précédé d'un cercle, il est sûr : il est présélectionné
et le jet suivant (ou un geste de videau) l'enregistre comme proposition. Précédé d'un
losange, il est à vérifier : le cliquer le choisit, sinon le jet suivant enregistre la
première ligne de la liste, comme sans l'assistant. *Entrée* et tout choix d'une ligne
sont une saisie de l'utilisateur : ils arrêtent la lecture de ce jet et l'emportent
toujours. Le dernier coup d'une partie se valide par *Entrée*.

L'assistant ne propose rien quand le plateau connu ne correspond pas à l'image (calibration à
refaire, caméra déplacée), quand le pion cliqué n'en est pas un, ou quand la vidéo ne
fournit pas d'image.
```

À la suite, pour l'a priori du moteur :

```rst
**L'a priori du moteur.** En décodant la vidéo, l'assistant favorise légèrement les bons
coups. Le réglage *A priori du moteur* (Paramètres, onglet *gammonNet*) l'éteint : les
images et les règles décident alors seules. Il est allumé par défaut et retenu sur ce
poste. Le changer pendant une transcription assistée arrête le décodage en cours et le
reprend du même endroit avec le nouveau réglage ; les saisies de l'utilisateur restent.

Un coup que les images seules n'auraient pas donné est toujours *à vérifier* ; son
info-bulle donne la raison « a priori » et les deux coups, le choisi et le vu. La ligne
des propositions en affiche le nombre : le cliquer mène au suivant et restreint *U*,
*MAJ-U*, ◀ et ▶ à ces coups. Cliquer le nombre de douteuses les rend à toutes.
```

À la suite, pour l'activation en cours de transcription :

```rst
**Allumer l'assistant en cours de transcription.** Sur une vidéo locale calibrée, allumer
l'assistant lit toute la vidéo une fois (les dés, puis le plateau avant chaque jet), sur un
second lecteur caché et sans gêner la saisie ; à côté du bouton, le pourcentage de chaque
passe, puis « Calcul… » et « Propositions… ». Les propositions de tout le reste du match,
à partir de la dernière action de l'utilisateur, se posent ensuite au fil de l'eau. Ce qui a
été lu reste sur le poste : rallumer l'assistant, ou rouvrir la vidéo, ne la relit pas.
Éteindre l'assistant, changer de brouillon ou le fermer arrête tout ; les propositions déjà
posées restent marquées.

Corriger ou insérer une action avant des propositions décode la suite depuis elle : les
propositions qui suivent se grisent jusqu'au premier lot nouveau. Il en va de même pour une
saisie en fin de document. Un double attend sa réponse : « Double sans réponse » reste affiché
jusqu'à ce que la prise ou le refus soit saisi, puis le décodage repart. Confirmer une proposition ne change rien et ne relance rien ;
en retirer une ou défaire un lot arrête le décodage jusqu'à la prochaine saisie, ou
jusqu'à ce que l'assistant soit rallumé.

Une proposition *sûre* suppose juste tout ce qui la précède : celles qui suivent une
proposition à vérifier ou incertaine sont soulignées en pointillé tant qu'elle n'est pas
relue. Relire dans l'ordre, du premier au dernier douteux, est le parcours prévu. Un
coup « non vu » est incertain : le décodeur n'a trouvé aucune image où il se joue.

Quand un jet n'a pas de repère dans la vidéo (saisi avant de la rattacher, ou importé), le
panneau dit « Jet sans repère » : le Cursor sur ce jet, poser son repère avec *MAJ-V* à son
instant dans la vidéo ; le décodage repart de lui-même.
```
