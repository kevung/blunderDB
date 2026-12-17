# Étape E — transcription assistée dans blunderDB : plan des tranches

Décision de cadre : ADR-0126 (proposée). Tout reste derrière `VISION_AVAILABLE`
(`frontend/src/vision/available.js`, vrai seulement sous `make dev`), sauf les gestes de l'API,
qui sont génériques et publics. Faits de départ : `~/bkgm/bancs/campagne-materiels/ETAT.md`
(verdict de la mesure finale, 2026-12-17) et `coulisses/finale/JOURNAL.md`.

## Ce qui vit où

| Dans `vision-proto` (Python, torch, hors binaire) | Dans blunderDB |
|---|---|
| La chaîne gelée (gel T1 16a6826 + `coulisses/{d,s5a,fusion,pions,sd_des,acc}`) empaquetée en une commande `assist` | La provenance et le doute sur l'Action, les gestes `assist_*` (`pkg/blunderdb/transcript/`) |
| La préparation de la vidéo (images, événements, lecteurs de dés et de pions) | La résolution d'une position d'arrivée en pas légaux (un seul jeu de règles) |
| Le décodage, le recalage depuis une ancre, l'a priori gammonNet aplati | Le pilote du processus (`internal/gui/assist.go`) et le relais vers `transcription.Service` |
| La carte de doute S4 réajustée, le seuil de « sûre » | L'affichage, la navigation, l'activation, la calibration 8 coins + couleur |
| La traduction plateau 28 cases ↔ `domain.Board`, le camp par la couleur du joueur 1 | Le journal du temps d'utilisateur (poste, hors base) |
| Le refus de toute URL (fichier local seulement, ADR-0108 règle 1) | Les tests de parité CLI / `call` / `/v1` |

## Protocole entre le bureau et le processus (figé par E1 et E0, ensemble)

Lignes JSON sur stdin/stdout, une requête à la fois, annulable :

- `prepare {video, calibration: {ref_ms, G: [[x,y]×4], D: [[x,y]×4]}, player1_color}` →
  `progress {stage, done, total}`… puis `ready`. Le résultat se met en cache à côté de la vidéo,
  dans le cache de `vision-proto` (jamais la base) : une réactivation sur la même vidéo et la
  même calibration repart de `ready`.
- `decode {anchor, document}` : `document` est le brouillon (en-tête et actions) tel que le
  rend `transcriptions.get` ; `anchor` est l'indice de la dernière action à garder. Le processus
  rend `propose {anchor, actions, final}` à mesure que des coups deviennent définitifs (ancêtre
  commun du faisceau) ; `final` à la fin.
- `cancel`, `quit`.

Une action proposée porte : `side`, `kind`, `dice`, `board_after` (la position d'arrivée en
`domain.Board`, sans pas), `roll_tick_ms`, `tick_ms` (début et fin de l'événement), et
`assist: {state, reason}`.

## Parcours de l'utilisateur

1. **Lancement.** Une transcription en cours, ou nouvelle, avec une vidéo locale (ADR-0082). Sur
   la barre du panneau, l'interrupteur « Assistant » (dev seulement). La première activation sur
   une vidéo demande les 9 gestes dans le calque de calibration existant (`VideoCalibration`) : 4
   coins de la table gauche, 4 de la table droite, sur l'image en pause, avec la loupe et les pions
   fantômes ; puis un clic sur un pion du joueur 1. La calibration est gardée par brouillon dans le
   poste, comme aujourd'hui. Puis la préparation tourne (barre de progression, dizaines de
   minutes pour un match d'une heure) ; l'utilisateur peut continuer à transcrire à la main.
2. **Le brouillon proposé.** Les Propositions arrivent derrière la dernière action, en lots. Une
   Proposition sûre est dessinée en atténué ; une douteuse porte une pastille (à vérifier : ambre ;
   incertaine : rouge) et sa raison en infobulle (« dés », « l'a priori a choisi », « fin de
   partie supposée »). La barre compte « N douteuses », cliquable ; deux touches vont à la
   précédente et à la suivante (touches libres prises dans `raccourcis.rst`).
3. **Relecture.** La vidéo joue, le curseur la suit (ADR-0082 règle 3). Sur une erreur :
   - *Début d'un coup* (la moitié des erreurs : un coup posé sur le mauvais événement, un coup
     manqué, un coup en trop) : les gestes actuels, `e` (« dés: coup »), `i`/`a` (insérer, avec le
     Repère de l'instant courant), `x` (supprimer). Cette correction accepte la Proposition, et le
     bureau demande aussitôt un recalage depuis elle ; les Propositions de la suite se grisent
     (« recalage ») jusqu'au nouveau lot. La relecture continue sur ce qui précède, ou sur le
     videau.
   - *Videau* (6 à 8 épisodes) : le décodeur n'en écrit pas, sauf la fin de partie supposée
     (double refusé, incertain), qui se corrige en une touche si c'était un abandon ou une
     prise. Un double accepté se saisit avec les gestes de videau actuels, au curseur, au moment où
     on le voit : il n'est pas une Proposition, le recalage le garde à sa place par son Repère.
   - *Dés* : `e`, ou la frappe des chiffres sur la décision (ADR-0092 règle 2).
4. **Accepter.** Entrée sur une Proposition l'accepte ; « accepter jusqu'ici » accepte d'un coup
   ce qui précède le curseur. Rien n'oblige à accepter : Terminer avec des Propositions douteuses
   non relues en dit le nombre, cliquable.
5. **Annuler.** `Ctrl+Z` défait un lot de Propositions, un recalage, une acceptation, comme tout
   geste. « Retirer les propositions » (depuis le curseur, ou celle du curseur) reste après
   réouverture. Désactiver l'assistant arrête le processus ; les Propositions restent marquées.

## Le recalage : faisable, à quel coût

Le décodeur est une chaîne de Markov sur les événements : repartir de l'état fixé par une
correction équivaut à redécoder tout le match sous cette contrainte (`assiste_d.py`, docstring).
Le mode assisté de la campagne l'a fait 17 et 24 fois par match. Coût mesuré sur machine chargée :
médiane 58-72 s, 9e décile ≈ 270 s, ≈ 1,3 Go. En rendant les coups dès qu'ils sont définitifs, les
premières Propositions du recalage arrivent bien avant la fin. Le recalage est donc faisable, en
tâche de fond, pendant que l'utilisateur relit ce qui précède ou saisit le videau. Un seul
recalage à la fois : une nouvelle correction annule celui en cours et repart d'elle. Ce sont les
actions de l'utilisateur qui contraignent ; les Propositions non acceptées avant l'ancre restent
telles quelles. Sans recalage, le décodage complet (position juste 0,78-0,88) laisse environ deux
fois plus d'erreurs : la tranche E6 le mesure.

## Critère de réussite de E

Mesuré sur un **match neuf**, jamais ouvert par la campagne (297 et 299 sont consommés) :

- l'utilisateur transcrit la première partie à la main, assistant éteint, puis active l'assistant
  pour le reste. Le journal de E7 compte le **temps actif d'utilisateur par action transcrite**
  (frappes et clics, pauses de plus de 30 s retirées ; le calcul de fond ne compte pas) dans les
  deux régimes ;
- **E réussit si le temps actif par action assistée est au plus la moitié du temps manuel**, aucune
  partie n'étant à ressaisir ;
- information : taux de Propositions corrigées, part des erreurs trouvées parmi les douteuses
  (rappel du doute), taux d'erreur parmi les sûres, attente de recalage (médiane, 9e décile),
  blunders du Match final vérifiés contre ceux que l'utilisateur a vus.

## Tranches

Chaque tranche se livre et se teste seule, dans son worktree, branche `feat/vision-e<N>-…`.

### E1 — Provenance et gestes d'assistant dans le moteur (blunderDB, Opus)

- Livre : `Action.Assist *Assist {State, Reason}` ; `FormatVersion` 4 et sa montée ; gestes
  `assist_propose {At, Actions}` (remplace les Propositions après `At`, garde les actions de
  l'utilisateur, fusionnées par Repère, un double avant un jet au même instant), `assist_withdraw
  {At, To}`, `assist_accept {To}` ; correction en place et Entrée acceptent ; une Proposition
  sans pas mais avec `board_after` reçoit les pas du coup légal qui y mène (même choix que les
  candidats), sinon reste illégale et marquée ; Terminer n'écrit rien de `assist` ; `Summary`
  compte les Propositions et les douteuses.
- Fichiers : `pkg/blunderdb/transcript/{transcript.go,apply.go,upgrade.go,replay.go}`, nouveau
  `assist.go` ; `pkg/blunderdb/transcription/` (compteurs) ; `internal/server/handlers_transcriptions.go`
  (rien de neuf : les gestes passent par `apply`) ; `openapi.yaml`.
- Tests : `transcript/assist_test.go` (propose/withdraw/accept, fusion par Repère, annulation et
  rétablissement d'un lot, une correction de l'utilisateur jamais touchée par `assist_propose`,
  montée de format 3 → 4) ; extension du fuzz des gestes ; `finish` : Match identique avec et
  sans provenance ; `internal/cli/parity_test.go` (`call` et `/v1`, 409 sur révision périmée).
- Doc : `mode_headless.rst` + huit `.po` (les trois gestes, publics), ADR-0126 dans la garde.

### E0 — La commande `assist` de vision-proto (vision-proto, Opus) — en parallèle de E1

- Livre : la chaîne gelée empaquetée sans en changer un calcul : `vision-proto assist --stdio`
  (protocole ci-dessus), préparation en cache, décodage depuis une ancre et un document,
  traduction plateau ↔ `domain.Board` et camp par la couleur du joueur 1, fin de partie avant la
  sortie → double + refus supposés, incertains ; coups rendus dès qu'ils sont définitifs.
- Fichiers : `~/src/vision-proto/assist/` (nouveau), copies figées des modules de `coulisses/`.
- Tests : **contrôle IDENTIQUE** : sur N297 et N299, le décodage complet par `assist` redonne
  `d/cache/plein_n1_N29x.pkl` coup pour coup ; le mode assisté rejoué par le protocole (oracle de
  la campagne qui joue l'utilisateur) redonne 23 et 32 actions ; le document rendu s'importe par
  `blunderdb transcribe --import` sans incohérence autre que celles de la vérité.
- Doc : README de vision-proto (installation, configuration de la commande côté blunderDB).

### E5 — Le doute calibré (vision-proto, Opus) — après E0

- Livre : la carte S4 réajustée sur le décodeur gelé (lecteur N1), en laissant chaque match de
  côté sur R1-R4, N291, N293, N297, N299 ; état « sûre » sous un seuil choisi par une règle
  écrite avant la mesure : **taux d'erreur parmi les sûres ≤ 2 %** sur les matchs laissés de côté,
  au plus petit nombre de douteuses ; « à vérifier » forcé quand l'a priori a renversé la
  préférence visuelle ; « incertaine » pour les actions écrites sans les voir. Variantes de
  stabilité (×3 de calcul, AUC 0,83 → 0,89) : gardées seulement si l'attente de recalage reste
  sous 2 min en médiane.
- Fichiers : `~/src/vision-proto/assist/doute.py`, cadre et verdict dans
  `coulisses/e5/JOURNAL.md` de la campagne.
- Tests : AUC et calibration (Brier) par match laissé de côté ; taux d'erreur des sûres ; rappel
  des erreurs parmi les douteuses ; contrôle IDENTIQUE de E0 inchangé (le doute ne change aucun
  coup).

### E2 — Les Propositions dans le panneau (blunderDB, Sonnet)

- Livre : rendu atténué des Propositions sûres, pastilles et raison des douteuses, compteur
  cliquable, précédente/suivante douteuse, « accepter jusqu'ici », « retirer les propositions »,
  avertissement compté à Terminer. Tout cela s'affiche dès qu'un brouillon porte des Propositions,
  d'où qu'elles viennent (un client de l'API peut en écrire) ; sans Proposition, rien ne change.
- Fichiers : `TranscriptionPanel.svelte`, `TranscriptView.svelte`, `TranscriptionModeBadge.svelte`,
  `services/transcriptionKeys.js`, `TranscriptionTheatre.svelte`, `i18n`.
- Tests : `TranscriptionPanel.assist.test.js` (montage ; un brouillon sans Proposition rend et
  répond exactement comme avant : instantané du rendu et des effets de touches) ;
  `transcriptionKeys` (navigation, acceptation) ; e2e `transcription-assist.spec.js` sur un
  brouillon importé avec Propositions ; budgets d'ux inchangés pour la saisie manuelle.
- Doc : `doc-a-republier.md` (panneau, touches), `raccourcis.rst` seulement à l'activation.

### E3 — Le pilote du processus (blunderDB, Opus)

- Livre : `internal/gui/assist.go` : commande lue dans la configuration du poste
  (`BLUNDERDB_ASSIST_CMD`, puis réglage), lancement à l'activation, arrêt à la désactivation, à la
  fermeture du brouillon et à l'arrêt de l'app (contexte, comme les imports) ; relais de `propose`
  en `assist_propose` dans la session du bureau (donc dans la pile d'annulation) ; un seul
  `decode` à la fois, annulé par le suivant ; progression par évènements Wails ; erreur du
  processus affichée, jamais bloquante. Aucun processus sans `VISION_AVAILABLE`.
- Fichiers : `internal/gui/assist.go`, liaison Wails dans `internal/gui/`, `frontend/wailsjs`.
- Tests : faux processus (binaire de test Go qui rejoue un script de lignes JSON) : activation,
  lots, annulation, mort du processus, désactivation pendant un décodage, `-race` ; aucune
  écriture sans révision à jour (409 → nouvelle demande sur l'état frais).
- Doc : `doc-a-republier.md`.

### E4 — Activation et les 9 gestes (blunderDB, Sonnet)

- Livre : interrupteur « Assistant » sur la barre du panneau et du théâtre (dev seulement) ;
  mode 8 coins de `VideoCalibration` (deux tables, mêmes loupe et pions fantômes) et le clic sur
  un pion du joueur 1 ; envoi de la calibration à l'activation ; barre de préparation.
- Fichiers : `VideoCalibration.svelte`, `services/videoCalibration.js`, `vision/geometry/`,
  `TranscriptionPanel.svelte`.
- Tests : montage ; 9 gestes exactement pour une calibration neuve ; calibration réutilisée sans
  geste à la réactivation ; interrupteur absent quand `VISION_AVAILABLE` est faux.
- Doc : `doc-a-republier.md`.

### E6 — Le recalage (blunderDB + vision-proto, Opus)

- Livre : toute correction, insertion ou suppression de l'utilisateur avant des Propositions
  déclenche `decode` depuis elle ; Propositions de la suite grisées pendant le calcul ; lots
  remplacés au fil de l'eau. Mesure d'information : même match rejoué par l'oracle avec et sans
  recalage (corrections, attente).
- Fichiers : `internal/gui/assist.go`, `TranscriptionPanel.svelte`, `vision-proto/assist/`.
- Tests : faux processus (ordre des demandes, annulation, une saisie de videau pendant le recalage
  gardée) ; côté vision-proto, contrôle IDENTIQUE du mode assisté de E0.
- Doc : `doc-a-republier.md`.

### E7 — Le journal du temps d'utilisateur et la mesure de E (blunderDB Sonnet, mesure Opus)

- Livre : journal de session du poste (IndexedDB, comme `vision/journal.js`, hors base, jamais
  exporté avec elle) : frappes, clics, assistant allumé ou non, attentes ; export en fichier par
  `VisionBenchExport`. Puis la mesure du critère sur un match neuf, protocole figé avant.
- Fichiers : `frontend/src/vision/journal.js` ou voisin, `VisionBenchExport.svelte`, script de
  bilan dans la campagne (`coulisses/e7/`).
- Tests : vitest du journal (pauses retirées, deux régimes) ; la mesure rend son verdict par la
  règle écrite avant.

## Ordre

1. E1 et E0 en parallèle (le protocole JSON se fige au début des deux).
2. E5 (après E0) et E2 (après E1) en parallèle.
3. E3 (après E1), puis E4.
4. E6.
5. E7 : le journal peut se livrer dès E2 ; la mesure en dernier, sur un match neuf.

E1 + E0 + E2 suffisent déjà à un essai à la main : `vision-proto assist` en ligne de commande peut
écrire ses Propositions par `blunderdb call transcriptions.apply` dans un brouillon fermé au
bureau, puis on relit au bureau.

## Décisions pour l'utilisateur

1. **Accepter ADR-0126**, qui amende ADR-0108 (décision de l'utilisateur) : les pixels lus hors
   de la webview par un processus annexe Python, ses poids hors de `frontend/dist`, et l'a priori
   gammonNet aplati admis dans le décodeur, tout coup qu'il fait préférer étant marqué à
   vérifier. Sans cet accord, seule l'option (c) reste, au prix d'un portage de plusieurs mois.

Tout le reste a une valeur par défaut, écrite ci-dessus et modifiable sans retour : seuil des
sûres (≤ 2 % d'erreurs), critère de réussite (temps actif par action divisé par deux), les
Propositions gardées à la désactivation, l'acceptation par correction ou par Entrée, aucune
Proposition de videau hors des fins de partie supposées.
