# ADR-0126 — L'assistant de transcription est porté dans le binaire : les pixels dans la webview, le décodeur en Go, ses actions marquées dans le brouillon

Statut : acceptée le 2026-12-17 (décision de l'utilisateur) ; règles 7 et 8 révisées le 2026-12-26
(décision de l'utilisateur : essayable dans la version publiée, par un réglage expérimental).
Amende : ADR-0108 règle 4 (l'a priori du moteur, décision 4) et règle 6 (rien n'est appris chez
l'utilisateur, décision 9).
Amende aussi : ADR-0110 règle 3 (poids float32, décision de l'utilisateur du 2026-12-19).
Prolonge : ADR-0108 (cadre de la vision), ADR-0110 (conteneur des poids).
Voir aussi : ADR-0044 (transcrire n'est pas jouer), ADR-0045 (le brouillon), ADR-0057 (l'API de
transcription), ADR-0082 (Repères), ADR-0092 (aucune frappe avalée), ADR-0109 (événements),
ADR-0111 (discrimination entre candidats).

## Contexte

La campagne vision (`~/bkgm/bancs/campagne-materiels/`, mesure finale du 2026-12-17) a gelé un
décodeur dans le prototype Python `vision-proto` (gel T1 16a6826) : lecteur de pions N1,
décodeur d+a+e1 (d : vraisemblance des dés, a : erreur persistante du lecteur, e1 : a priori
gammonNet aplati). Sur deux matchs neufs, en mode assisté (corriger la première erreur, le
décodeur repart de la correction), il faut corriger 11,7 % et 13,8 % des actions, sans aucune
partie à ressaisir, après 9 gestes de saisie : 8 coins des deux tables, la couleur du joueur 1.

blunderDB est un utilitaire complet, unique et autosuffisant (règle absolue de l'utilisateur) :
pas de script externe, pas de poids hors du binaire. Le décodeur doit donc être porté.
L'utilisateur exige en outre :

1. un doute fiable, tiré d'une mesure calibrée, visible, et une navigation d'un élément douteux
   à l'autre ;
2. un assistant qui s'active et se désactive à tout moment d'une transcription en cours, la
   transcription manuelle restant strictement inchangée quand il est éteint ;
3. toute modification de l'assistant annulable, par action ou en bloc, sans perte de la saisie
   manuelle ;
4. aucun second éditeur ni mode parallèle.

La chaîne Python compte deux natures de calcul. Ce qui lit des pixels : trois petits réseaux
(lecteur de pions et de barre, 1,8 et 2,6 Mo en float32 ; détecteur de dés de 0,28 Mo et deux
lecteurs de dés de 0,1 Mo), la rectification des deux tables, l'image de repos médiane, un
recalage par suivi de coins. Ce qui ne lit que des nombres : les pistes d'événements tirées du cache de dés,
l'orientation, le décodeur en faisceau, la carte de doute S4 (régression logistique). Go ne
décode aucune vidéo sans CGO (`cmd/serve` est en Go pur) ; la webview, elle, lit le `<video>`.

## Décision

1. **Les pixels dans la webview, tout le reste en Go.** Les trois réseaux, la rectification,
   l'image de repos et le recalage tournent dans le Worker de vision (`frontend/src/vision/`,
   sans import Svelte, inférence écrite à la main, ADR-0108 règle 2), poids float32 en
   safetensors servis par `frontend/dist` (ADR-0110 règle 3). Ils produisent une **trace
   d'observations** : le cache de dés par image (pics et log-probabilités), puis, par
   intervalle entre événements, les log-probabilités du lecteur de pions par case. La trace
   pèse des kilo-octets à quelques méga-octets ; elle passe le pont, pas les images. Les
   événements, l'orientation, le décodeur, la carte de doute et les Propositions vivent en Go,
   dans un paquet pur (`pkg/blunderdb/assist/`, sans SQL ni pixel), avec `LegalMoves` et
   `gammonnet` du binaire. La trace est une commodité du poste (IndexedDB, ADR-0108 règle 6),
   jamais écrite en base.
2. **Parité par la trace.** `transcription.Service.Assist(trace, ancre)` sert le bureau,
   `call` et `/v1` (`serve --transcription`) : un client qui apporte une trace reçoit les
   mêmes Propositions. Seule la production de la trace exige une webview, comme la lecture
   vidéo (ADR-0082 règle 5). Les tests de fidélité du décodeur tournent en `go test` sur des
   traces produites par la chaîne Python.
3. **Le portage est fidèle ou il n'est pas livré.** Chaque composant porté reproduit sa
   référence Python sur les mêmes entrées (réseaux : écart de log-probabilité ≤ 1e-3, argmax
   identique ; événements et décodeur : sorties identiques). La source d'images de la webview
   est jugée en injectant ses images dans la chaîne Python. La chaîne portée de bout en bout
   tient le résultat assisté de N297/N299, a priori allumé, à une action près par match. Les seuils et le banc
   sont dans `tasks/transcription-vision/plan-E.md` ; ce banc est la porte de la première
   tranche.
4. **L'a priori gammonNet est allumé par défaut, réglable, et ce qu'il fait basculer est
   montré** (amende ADR-0108 règle 4, décision de l'utilisateur). Le décodeur porté utilise
   l'a priori e1 de la campagne (température 0,5, λ 0,5), celui du décodeur mesuré. Un réglage
   du panneau de configuration l'éteint. Allumé, chaque coup que l'a priori a fait basculer,
   c'est-à-dire chaque coup où la lecture visuelle seule aurait choisi un autre candidat, porte
   l'état *à vérifier* avec la raison « a priori ». Ces coups forment une liste que l'on
   parcourt avec la navigation du doute (règle 7), pour une vérification rapide après coup : un
   blunder que l'a priori aurait blanchi n'est pas caché, il est désigné. Le chiffre qui
   justifie ce choix (campagne, S5a, R1-R4) : au décodage complet, le rappel des blunders passe
   de 0,49 sans a priori à 0,62 avec, parce que le décodage garde mieux le fil ; en mode
   assisté, 119 corrections avec contre 126 sans. L'équité sert aussi à *augmenter le doute*
   (trait Δéq de la carte S4).
   Ce que l'a priori fait basculer comprend un jet ajouté ou retiré. Un second décodage, a priori
   éteint, avance avec le premier ; à chaque écart il repart du coup écrit, pour que deux coups se
   comparent toujours depuis le même plateau.
5. **Une Action porte sa provenance, et la vérification survit au Match.** Une action écrite
   par l'assistant est une *Proposition* : elle porte `assist`, son état et sa raison. Toute
   action sans `assist` est un fait de l'utilisateur. Dans le brouillon, la provenance est une
   donnée du document (format 4, pas `DatabaseVersion`, ADR-0045 règle 1). Elle distingue :
   saisie ou corrigée par l'utilisateur ; Proposition acceptée une à une (Entrée) ;
   Proposition acceptée en bloc ; Proposition non relue. À Terminer, chaque coup du Match garde
   un seul bit, *vérifié*, vrai pour les deux premiers cas seulement : c'est la donnée dont
   l'apprentissage local a besoin (règle 9). Ce bit ne change ni l'analyse, ni les
   statistiques, ni le `.mat` (ADR-0044 règle 3) ; il est hors de
   `issuance.CarriedMetadataKeys` et ne voyage pas avec un export.
6. **Trois gestes, sur le contrat de tout le monde.** `assist_propose` remplace les
   Propositions situées après une ancre par une nouvelle suite et garde à leur place, par ordre
   de Repère, les actions de l'utilisateur qui s'y trouvent. Un double et une prise écrits après coup devant un jet
   (`double_take_before`) n'ont pas de Repère ; ils gardent dans `roll_tick_ms` l'instant de ce
   jet, qui les place dans la fusion et n'est ni montré ni enregistré avec le Match. `assist_withdraw` retire les
   Propositions d'un intervalle (une, ou en bloc). Un coup proposé sur un jet saisi par
   l'utilisateur ne perd que le coup (`play_only`) : jet et Repère sont des faits de l'utilisateur,
   que ni le retrait ni un nouveau lot n'enlèvent. `assist_accept` fait des Propositions des
   faits de l'utilisateur jusqu'à un indice. Corriger une Proposition en place, ou la valider
   par Entrée, l'accepte. Une Proposition peut ne donner que la position d'arrivée : le moteur
   retrouve les pas du coup légal qui y mène. Ce sont des gestes ordinaires (`Apply`, révision,
   `If-Match`, 409, ADR-0057) : ils entrent dans la pile d'annulation de la session.
7. **Le doute est une mesure calibrée, en trois états** (ADR-0108 règle 5) : *sûre*, *à
   vérifier*, *incertaine* ; le panneau dit « douteuse » des deux derniers. L'état vient de la
   carte S4 réajustée sur le décodeur porté, en laissant chaque match de côté ; une Proposition
   n'est sûre que sous un seuil où le taux d'erreur mesuré des sûres reste sous la cible du
   plan. Les actions écrites sans être vues (fin de partie avant la sortie des pions, supposée
   double refusé) sont incertaines. Le panneau compte les douteuses, le compte se clique, deux
   touches vont à la précédente et à la suivante.
   La carte ne vaut qu'avec l'a priori sous lequel elle a été ajustée, et le nomme (`prior`) : celle
   qui est embarquée l'a été sous Grebe, à 0-ply. Un autre moteur, une autre version du même ou un
   autre réglage de l'a priori, et aucune Proposition n'est sûre tant qu'elle n'est pas refaite. Elle ne juge pas le coup lu
   pendant la saisie : lu nettement, il est choisi dans la liste et s'écrit *à vérifier*.
   L'acceptation en bloc du panneau ne prend que des sûres : sans aucune, elle n'est pas offerte.
8. **Activer, désactiver, annuler, dans le panneau actuel.** L'interrupteur « Assistant » est
   sur la barre du panneau ; il n'existe que si la case « Assistant de transcription (expérimental) »
   des réglages est cochée. Elle est décochée par défaut, retenue sur le poste et prend effet
   aussitôt ; décochée, rien de l'assistant ne se voit, ne prend de touche ni ne se charge, et ce
   qu'il calculait s'arrête comme à l'extinction. Les outils de banc (exports, Propositions d'essai)
   et l'ancien détecteur d'événements (ligne de temps, `g`, repère calé sur le repos des dés, vue
   perdue, incrustation), qui manque la plupart des lancers, restent réservés au développement.
   Activé, l'assistant
   propose après la dernière action et se recale depuis toute correction ou insertion de
   l'utilisateur placée avant des Propositions. Supprimer une décision ou un groupe, de qui que
   ce soit, retirer une Proposition ou annuler un lot l'arrête, comme annuler ou rétablir une
   suppression : ce qui suit reste écrit et rien n'est décodé à nouveau avant une nouvelle demande
   (le rallumer, ou une correction). Désactivé, plus rien n'est calculé ni proposé ;
   les Propositions écrites restent marquées jusqu'à leur retrait ou leur acceptation, et un
   brouillon sans Proposition se comporte exactement comme aujourd'hui. `Ctrl+Z` défait un lot
   comme tout geste ; après réouverture, `assist_withdraw` reste. Terminer avec des douteuses
   non relues en dit le nombre, cliquable, sans rien empêcher (ADR-0044 règle 2).
9. **L'assistant apprend des transcriptions vérifiées de la base, sans jamais réentraîner le
   décodeur** (amende ADR-0108 règle 6, décision de l'utilisateur). Il n'apprend que des coups
   *vérifiés* (règle 5), jamais d'une Proposition acceptée en bloc. Trois niveaux, dans cet
   ordre : (1) la calibration des 8 coins et de la couleur, mémorisée par matériel ; (2) le
   recalibrage de la carte de doute ; (3) le réajustement des lecteurs de pions et de dés dans
   l'app. Le décodeur, ses paramètres et l'a priori ne sont jamais réentraînés. Un modèle n'est
   adopté que s'il fait au moins aussi bien que le précédent sur la dernière transcription
   vérifiée, mise de côté pour ce test ; sinon l'ancien reste, et l'on peut toujours revenir à
   une version antérieure, jusqu'aux poids embarqués. Les poids appris sont versionnés par base,
   comme un cache de la base : jamais exportés par les exports ordinaires (ADR-0007), jamais
   envoyés nulle part. Dès les premières tranches, le chargeur de poids lit un modèle par
   (sorte, version), dont la version 0 est celle du binaire.

## Conséquences

- Les modèles s'apprennent dans `vision-proto`, hors du binaire (ADR-0108 règle 7) ; ce dépôt
  devient le laboratoire et la référence de fidélité, jamais une dépendance d'exécution.
- Poids embarqués : environ 5 Mo en float32 dans `frontend/dist` (le float16, deux fois plus
  petit, sort de la tolérance de fidélité) ; paramètres du décodeur et
  de la carte (quelques kilo-octets) embarqués en Go.
- `transcript.FormatVersion` passe à 4 ; `openapi.yaml` régénéré ; `mode_headless.rst` et ses
  huit `.po` décrivent les gestes `assist_*` et `transcriptions.assist`, publics ;
  `manuel_matchs.rst` décrit ce que le bureau en montre, expérimental.
- Le critère de réussite de l'étape E est le temps d'utilisateur, mesuré sur le poste.
- Rejetés : un processus Python annexe ou un client externe comme moteur de l'assistant
  (règle d'autosuffisance) ; un runtime d'inférence (ADR-0108) ; les réseaux en Go (pas de
  décodage vidéo en Go pur, et des images à faire passer par le pont) ; le décodeur en JS (un
  second jeu de règles, ADR-0045 règle 9) ; un second éditeur ou un panneau « assisté »
  (exigence 4) ; la provenance hors du brouillon (une Proposition doit rester identifiable
  après réouverture, en CLI et sur le démon) ; un pourcentage affiché (ADR-0108 règle 5) ;
  l'a priori sans la liste des coups qu'il a fait basculer ; apprendre d'une Proposition
  acceptée en bloc ; réentraîner le décodeur sur le poste ; adopter un modèle appris sans le
  comparer au précédent.
- Le bit *vérifié* du coup est un changement de schéma, porté par E1 : bump de
  `DatabaseVersion`, migrations SQLite et PostgreSQL, test de migration. La table des poids
  appris vient avec l'apprentissage local (P10), autre bump.

## Garde

À écrire avec les premières tranches : `pkg/blunderdb/transcript/assist_test.go` (provenance,
gestes, annulation, fusion par Repère, rien au Match terminé) ;
`pkg/blunderdb/assist/fidelity_test.go` (traces Python → sorties identiques) ;
`frontend/src/__tests__/vision.fidelity.test.js` (réseaux contre les log-probabilités de
torch) ; `frontend/src/__tests__/TranscriptionPanel.assist.test.js` (assistant éteint : rendu
et frappes inchangés sur un brouillon sans Proposition).
