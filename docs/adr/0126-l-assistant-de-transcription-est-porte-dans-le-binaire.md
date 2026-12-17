# ADR-0126 — L'assistant de transcription est porté dans le binaire : les pixels dans la webview, le décodeur en Go, ses actions marquées dans le brouillon

Statut : proposée.
Prolonge : ADR-0108 (cadre de la vision, inchangé, règle 4 comprise), ADR-0110 (format des poids).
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
recalage SIFT. Ce qui ne lit que des nombres : les pistes d'événements tirées du cache de dés,
l'orientation, le décodeur en faisceau, la carte de doute S4 (régression logistique). Go ne
décode aucune vidéo sans CGO (`cmd/serve` est en Go pur) ; la webview, elle, lit le `<video>`.

## Décision

1. **Les pixels dans la webview, tout le reste en Go.** Les trois réseaux, la rectification,
   l'image de repos et le recalage tournent dans le Worker de vision (`frontend/src/vision/`,
   sans import Svelte, inférence écrite à la main, ADR-0108 règle 2), poids float16 en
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
   tient le résultat assisté de N297/N299 à une action près par match. Les seuils et le banc
   sont dans `tasks/transcription-vision/plan-E.md` ; ce banc est la porte de la première
   tranche.
4. **L'a priori gammonNet est un réglage séparé, éteint.** ADR-0108 règle 4 tient : le
   décodeur porté choisit sans équité. L'a priori e1 (température 0,5, λ 0,5) est porté comme
   un terme que l'on peut allumer, éteint par défaut ; l'allumer est une décision de
   l'utilisateur, qui amenderait la règle 4. L'équité peut en revanche *augmenter le doute*
   (trait Δéq de la carte S4) : elle montre un blunder, elle ne le choisit jamais.
5. **Une Action porte sa provenance.** Une action écrite par l'assistant est une
   *Proposition* : elle porte `assist`, son état et sa raison. Toute action sans `assist` est un
   fait de l'utilisateur. La provenance est une donnée du brouillon (format du document 4, pas
   `DatabaseVersion`, ADR-0045 règle 1) et ne survit pas à Terminer (ADR-0044 règle 3).
6. **Trois gestes, sur le contrat de tout le monde.** `assist_propose` remplace les
   Propositions situées après une ancre par une nouvelle suite et garde à leur place, par ordre
   de Repère, les actions de l'utilisateur qui s'y trouvent. `assist_withdraw` retire les
   Propositions d'un intervalle (une, ou en bloc). `assist_accept` fait des Propositions des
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
8. **Activer, désactiver, annuler, dans le panneau actuel.** L'interrupteur « Assistant » est
   sur la barre du panneau ; il n'existe que si `VISION_AVAILABLE` est vrai. Activé, l'assistant
   propose après la dernière action et se recale depuis toute correction ou insertion de
   l'utilisateur placée avant des Propositions. Désactivé, plus rien n'est calculé ni proposé ;
   les Propositions écrites restent marquées jusqu'à leur retrait ou leur acceptation, et un
   brouillon sans Proposition se comporte exactement comme aujourd'hui. `Ctrl+Z` défait un lot
   comme tout geste ; après réouverture, `assist_withdraw` reste. Terminer avec des douteuses
   non relues en dit le nombre, cliquable, sans rien empêcher (ADR-0044 règle 2).

## Conséquences

- Les modèles s'apprennent dans `vision-proto`, hors du binaire (ADR-0108 règle 7) ; ce dépôt
  devient le laboratoire et la référence de fidélité, jamais une dépendance d'exécution.
- Poids embarqués : environ 2,5 Mo en float16 dans `frontend/dist` ; paramètres du décodeur et
  de la carte (quelques kilo-octets) embarqués en Go.
- `transcript.FormatVersion` passe à 4 ; `openapi.yaml` régénéré ; `mode_headless.rst` et ses
  huit `.po` décrivent les gestes `assist_*` et `transcriptions.assist`, publics. Ce que le
  bureau montre de l'assistant va dans `tasks/transcription-vision/doc-a-republier.md` tant que
  l'interrupteur reste fermé.
- Le critère de réussite de l'étape E est le temps d'utilisateur, mesuré sur le poste.
- Rejetés : un processus Python annexe ou un client externe comme moteur de l'assistant
  (règle d'autosuffisance) ; un runtime d'inférence (ADR-0108) ; les réseaux en Go (pas de
  décodage vidéo en Go pur, et des images à faire passer par le pont) ; le décodeur en JS (un
  second jeu de règles, ADR-0045 règle 9) ; un second éditeur ou un panneau « assisté »
  (exigence 4) ; la provenance hors du brouillon (une Proposition doit rester identifiable
  après réouverture, en CLI et sur le démon) ; un pourcentage affiché (ADR-0108 règle 5) ;
  l'a priori allumé par défaut.

## Garde

À écrire avec les premières tranches : `pkg/blunderdb/transcript/assist_test.go` (provenance,
gestes, annulation, fusion par Repère, rien au Match terminé) ;
`pkg/blunderdb/assist/fidelity_test.go` (traces Python → sorties identiques) ;
`frontend/src/__tests__/vision.fidelity.test.js` (réseaux contre les log-probabilités de
torch) ; `frontend/src/__tests__/TranscriptionPanel.assist.test.js` (assistant éteint : rendu
et frappes inchangés sur un brouillon sans Proposition).
