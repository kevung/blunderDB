# ADR-0126 — L'assistant de transcription propose des actions marquées dans le brouillon, depuis un processus annexe

Statut : proposée (décision de l'utilisateur attendue : elle amende ADR-0108 règles 2, 4 et 7).
Amende : ADR-0108 règle 2 (où se lisent les pixels), règle 4 (l'a priori du moteur), règle 7
(où vivent les poids).
Voir aussi : ADR-0044 (transcrire n'est pas jouer), ADR-0045 (le brouillon), ADR-0057 (l'API de
transcription), ADR-0082 (Repères), ADR-0092 (aucune frappe avalée), ADR-0108 (cadre de la
vision), ADR-0005 (pas d'authentification).

## Contexte

La campagne vision (`~/bkgm/bancs/campagne-materiels/`, mesure finale du 2026-12-17) a gelé un
décodeur : le prototype Python `vision-proto` (gel T1 16a6826), lecteur de pions N1, décodeur
d+a+e1 à a priori gammonNet aplati. Sur deux matchs neufs, en mode assisté (l'utilisateur
corrige la première erreur, le décodeur repart de la correction), il faut corriger 11,7 % et
13,8 % des actions, sans aucune partie à ressaisir. La saisie humaine tient en 9 gestes : 8
coins des deux tables sur une image, la couleur du joueur 1. Les erreurs restantes : l'événement
où commence un coup (la moitié), les dés, le videau (le décodeur n'en produit pas : 6 à 8
épisodes par match), un peu de découpage des parties. Un recalage après correction prend 58 à
72 s en médiane, 270 s au 9e décile ; le premier décodage environ 5 min jusqu'à la première
erreur, la préparation de la vidéo (événements, lecteur) quelques dizaines de minutes ;
1,2 à 1,4 Go de mémoire.

Ce décodeur est en Python et torch. ADR-0108 voulait tout le pixel dans la webview, une
inférence écrite à la main, les poids dans `frontend/dist`, et jamais l'équité comme a priori.
Le porter (Go, JS ou ONNX) coûterait des mois et invaliderait les mesures : le décodeur mesuré
n'est pas celui qu'on livrerait. L'utilisateur a fixé quatre exigences :

1. le doute est signalé de façon fiable, par une mesure calibrée, visible dans le panneau, et
   l'on navigue d'un élément douteux à l'autre ;
2. l'assistant s'active et se désactive à tout moment d'une transcription en cours ;
   désactivé, la transcription manuelle est strictement inchangée ;
3. toute modification de l'assistant s'annule, par action ou en bloc, sans perdre la saisie
   manuelle ;
4. pas de second éditeur ni de mode parallèle : le système de transcription actuel.

## Options

| | (a) Client externe, brouillon importé | (b) Processus annexe piloté par le bureau | (c) Portage Go/JS |
|---|---|---|---|
| Coût | Faible : `transcriptions.import` existe | Moyen : gestes d'assistant, pilote du processus | Mois : lecteur CNN, décodeur en faisceau, a priori ; tout à remesurer |
| Parité | Totale (import CLI, GUI, `/v1`) | Logique dans `transcript` (les trois) ; seul le transport du processus est au bureau | Totale |
| Distribution | Python hors binaire, lancé à la main | Python hors binaire, lancé par le bureau en dev | Binaire seul |
| ADR-0108 | Règles 2, 4 et 7 amendées | Règles 2, 4 et 7 amendées | Règle 4 amendée |
| Exigence 2 (activer en cours) | Non : un import crée un brouillon neuf | Oui | Oui |
| Exigence 3 (annuler) | Non : écrit par une autre session, hors de la pile d'annulation | Oui | Oui |

(a) seul ne tient ni l'activation en cours de transcription ni l'annulation : un brouillon
importé d'un bloc est un autre brouillon, et des gestes écrits par un processus distant (`call`,
une session par appel) n'entrent pas dans la pile d'annulation du bureau. (c) est le seul
chemin publiable, mais son coût est sans commune mesure avec un résultat qui reste derrière
l'interrupteur de développement.

## Décision

1. **L'assistant est un processus annexe, hors du binaire, piloté par le bureau ; il ne parle
   au moteur que par des gestes de transcription.** Le bureau lance la commande configurée
   (un exécutable de `vision-proto`, trouvé par la configuration du poste, jamais embarqué),
   lui parle en lignes JSON sur stdin/stdout, et applique ce qu'il rend comme des gestes du
   `transcription.Service`, dans la session du bureau. Le processus annexe ne touche pas la
   base. Il ne s'active que là où `VISION_AVAILABLE` est vrai (`frontend/src/vision/available.js`)
   et la commande configurée ; sinon le bureau n'en lance aucun et rien ne paraît.
2. **Une Action porte sa provenance.** Une action écrite par l'assistant est une *Proposition* :
   elle porte `assist`, son état de doute (règle 4) et, s'il y a lieu, la raison. Toute action
   sans `assist` est un fait de l'utilisateur. La provenance est une donnée du brouillon (version
   de format du document, pas `DatabaseVersion`, ADR-0045 règle 1) ; elle ne survit pas à
   Terminer : le Match ne porte rien de l'assistant (ADR-0044 règle 3).
3. **Trois gestes, sur le contrat de tout le monde.** `assist_propose` remplace les
   Propositions situées après une ancre par une nouvelle suite, et garde à leur place, par
   ordre de Repère, les actions de l'utilisateur qui s'y trouvent ; `assist_withdraw` retire
   les Propositions d'un intervalle (une seule, ou en bloc jusqu'à la fin) ; `assist_accept`
   fait de Propositions des faits de l'utilisateur jusqu'à un indice ; toute correction en
   place d'une Proposition, et sa validation explicite par Entrée, l'accepte. Une Proposition
   peut ne donner que la position d'arrivée : le moteur retrouve les pas du coup légal qui y
   mène (un seul jeu de règles, ADR-0045 règle 9), et la garde marquée illégale sinon. Ce sont
   des gestes ordinaires : ils passent par `Apply`, la révision, `If-Match` et le 409
   (ADR-0057), sont exposés par `/v1/transcriptions.apply` sous `--transcription` et par
   `call`, et entrent dans la pile d'annulation de la session qui les applique. Un client
   externe (gammonGo, un script) peut jouer le rôle de l'assistant par l'API ; seul le
   lancement d'un processus est propre au bureau, comme le serveur vidéo de bouclage
   (ADR-0082 règle 5).
4. **Le doute est une mesure calibrée, en trois états.** Chaque Proposition est *sûre*, *à
   vérifier* ou *incertaine* (ADR-0108 règle 5) ; le panneau dit « douteuse » des deux
   derniers. L'état vient de la carte de fiabilité de la campagne (S4 : régression logistique
   sur des traits du décodage, AUC 0,891 sur la première erreur), réajustée sur le décodeur
   gelé en laissant chaque match de côté ; un seuil fait « sûre » une Proposition dont le taux
   d'erreur mesuré sous ce seuil reste sous la cible fixée dans `tasks/transcription-vision/plan-E.md`.
   Sont à vérifier quoi que dise la carte : un coup que l'a priori a fait préférer à la
   lecture visuelle seule (règle 6). Sont incertaines les actions que le décodeur doit écrire
   sans les voir, la fin d'une partie qui s'arrête avant la sortie des pions (un double refusé
   supposé). Le panneau compte les Propositions douteuses, le compte se clique, et deux
   touches vont à la précédente et à la suivante.
5. **Activer, désactiver, annuler.** Activer l'assistant sur une transcription en cours lui
   demande des Propositions après la dernière action ; une correction ou une insertion avant
   des Propositions lui demande un recalage depuis elle, qui remplace les Propositions de la
   suite (règle 3). Désactiver arrête le processus et toute demande : les Propositions déjà
   écrites restent, marquées, jusqu'à leur retrait ou leur acceptation ; aucune frappe ne
   change de sens et le panneau sans Proposition est celui d'aujourd'hui. `Ctrl+Z` défait un
   lot de Propositions comme tout geste ; après réouverture, la pile perdue (ADR-0057 règle 3),
   `assist_withdraw` reste. Terminer avec des Propositions douteuses non relues dit leur
   nombre, cliquable, et n'empêche rien (ADR-0044 règle 2).
6. **Amendements d'ADR-0108.** Règle 2 : les pixels se lisent dans la webview *ou dans le
   processus annexe* ; Go n'en voit toujours aucun. Règle 7 : les poids de l'assistant annexe
   vivent avec lui, hors de `frontend/dist`. Règle 4 : le décodeur admet l'a priori gammonNet
   aplati qu'a validé la campagne (S3 : température 0,5 et λ 0,5 à dés inconnus, garde-fou sur
   le rappel des blunders ; rappel mesuré 9/10 et 8/11 sur les matchs neufs), parce qu'un coup
   que cet a priori fait gagner sur l'image est toujours à vérifier (règle 4) : il n'est pas
   blanchi, il est montré. Les règles 1 (fichier local seulement, jamais YouTube), 3
   (discriminer entre candidats légaux), 5 et 6 (rien d'appris chez l'utilisateur ; la
   calibration des 8 coins reste une commodité du poste, envoyée au processus à
   l'activation) sont inchangées.

## Conséquences

- `transcript.FormatVersion` passe à 4 ; un document de format 3 se lit sans Proposition.
- `openapi.yaml` régénéré ; `mode_headless.rst` et ses huit `.po` décrivent les trois gestes,
  qui sont publics. Ce que le bureau montre de l'assistant va dans
  `tasks/transcription-vision/doc-a-republier.md` tant que l'interrupteur reste fermé.
- Le temps d'utilisateur se mesure sur le poste (journal hors base, ADR-0108 règle 6) : c'est
  le critère de réussite de l'étape E, pas le taux de corrections.
- Un portage (option c) reste possible plus tard sans changer ce contrat : il remplacerait le
  processus, pas les gestes.
- Rejetés : (a) seul (ni activation en cours, ni annulation) ; (c) maintenant (coût, et le
  décodeur livré ne serait pas celui qui a été mesuré) ; un second éditeur ou un panneau
  « assisté » (exigence 4) ; le processus annexe qui écrit la base (concurrence, pile
  d'annulation) ; la provenance tenue hors du brouillon (une Proposition doit rester
  identifiable après réouverture, sur la CLI et le démon) ; un pourcentage de confiance
  affiché (ADR-0108 règle 5).

## Garde

À écrire avec la première tranche : `pkg/blunderdb/transcript/assist_test.go` (provenance,
trois gestes, annulation, fusion par Repère, rien au Match terminé),
`internal/cli/parity_test.go` (les gestes sous `call` et `/v1`),
`frontend/src/__tests__/TranscriptionPanel.assist.test.js` (assistant éteint : aucune
différence de rendu ni de frappe sur un brouillon sans Proposition).
