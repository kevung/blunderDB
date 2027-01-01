.. _headless:

============================
Mode headless (serveur)
============================

.. note::

   Cette section décrit un **mode avancé et facultatif** de blunderDB,
   destiné aux déploiements sur serveur, au multi-utilisateur et à
   l'automatisation. **L'usage normal et recommandé de blunderDB reste
   l'application de bureau** décrite dans les chapitres précédents. Si vous
   utilisez blunderDB seul, sur votre ordinateur, vous n'avez pas besoin de ce
   mode : vous pouvez ignorer ce chapitre sans rien perdre des fonctionnalités
   d'analyse.

Vue d'ensemble
==============

Le même binaire ``blunderdb`` peut, en plus de l'application de bureau et des
commandes en ligne (voir :ref:`cli`), fonctionner en **mode headless** :
sans interface graphique, piloté entièrement en ligne de commande ou par le
réseau. Ce mode regroupe trois usages :

* **le démon** ``serve`` — expose le moteur de blunderDB comme un service
  HTTP + JSON, pour faire tourner une base partagée sur un serveur et y
  accéder à plusieurs ;
* le dispatcher générique ``call`` — appelle n'importe quelle opération de
  stockage directement, en local, pour le scripting et les tests ;
* la commande ``migrate`` — transfère une base SQLite mono-utilisateur vers
  un backend PostgreSQL multi-utilisateur.

Ces trois usages s'appuient sur une **couche de stockage** commune qui sait
parler à deux backends : **SQLite** (le format de fichier ``.db`` habituel de
l'application de bureau) et **PostgreSQL** (pour les déploiements serveur
multi-utilisateurs).

.. _headless_serve:

Le démon ``serve``
==================

``blunderdb serve`` lance le moteur comme un service HTTP qui répond en JSON.
Il permet d'héberger une base de positions sur une machine et d'y accéder
depuis plusieurs clients.

.. code-block:: bash

   # sqlite
   blunderdb serve --db database.db --addr 127.0.0.1:8080

   # postgres
   blunderdb serve --backend postgres \
       --dsn "postgres://user:pass@host:5432/blunderdb?sslmode=disable" \
       --addr 127.0.0.1:8080

.. note::

   ``sslmode=disable`` ne convient qu'à un réseau privé de confiance — une base
   dans un conteneur voisin, sur un réseau qui n'a de route ni vers l'hôte ni
   vers l'Internet. Pour une base distante, ``sslmode=require`` chiffre la
   liaison et ``verify-full`` vérifie en plus le certificat du serveur et son
   nom d'hôte. Les autres chaînes de connexion de cette page portent
   ``sslmode=disable`` pour la même raison : elles décrivent toutes un réseau
   privé.

.. warning::

   **Le démon n'effectue aucune authentification.** Il fait confiance à
   l'en-tête de requête ``X-Tenant-ID`` et **doit** tourner derrière un
   reverse-proxy (nginx, Caddy…) chargé de l'authentification. **Ne l'exposez
   jamais directement sur l'Internet public.**

   ``X-Tenant-ID`` est l'**entier** du tenant (``1``, ``2``, ``42``…) : c'est
   au reverse-proxy de faire correspondre le compte authentifié à cet entier.
   Un nom (``alice``) est refusé avec ``400 invalid``, jamais converti.

L'en-tête facultatif ``X-User-Name`` nomme la personne derrière la requête : il
signe les commentaires qu'elle écrit (``comments.add``, l'outil MCP
``comment_position``), et le démon le croit sans le vérifier, comme
``X-Tenant-ID``. Sans lui, le commentaire n'a pas d'auteur — jamais le tenant,
qui partirait avec un export. Un import ne signe pas au nom de qui importe : les
notes d'un fichier XG sont signées « XG », celles d'un autre fichier de son
transcripteur, celles d'une base ``.db`` de leur auteur d'origine.

**Options:**

.. list-table::
   :header-rows: 1
   :widths: 22 12 40

   * - Option
     - Défaut
     - Signification
   * - ``--db <chemin>``
     - –
     - fichier SQLite (raccourci pour ``--backend sqlite --dsn <chemin>``)
   * - ``--backend <type>``
     - ``sqlite``
     - backend de stockage : ``sqlite`` ou ``postgres``
   * - ``--dsn <chaîne>``
     - ``$BLUNDERDB_DSN``
     - chaîne de connexion du backend
   * - ``--addr <hôte:port>``
     - ``:8080``
     - adresse d'écoute
   * - ``--log-level <niveau>``
     - ``info``
     - niveau de journalisation : ``debug|info|warn|error``
   * - ``--metrics``
     - ``true``
     - expose ``/metrics`` (format Prometheus)
   * - ``--web``
     - ``false``
     - sert la page web de consultation sous ``/app/`` ; **éteinte par
       défaut**, voir plus bas
   * - ``--direction``
     - ``false``
     - sert les gestes de direction de tournoi et d'événement ; **éteints
       par défaut**, voir :ref:`headless_direction_gestures`
   * - ``--mcp-write``
     - ``false``
     - offre les outils d'écriture de ``/mcp`` ; **éteints par défaut**,
       voir :ref:`headless_mcp`
   * - ``--transcription``
     - ``false``
     - sert les gestes de transcription (``transcriptions.create``,
       ``apply``, ``finish``…) ; **éteints par défaut**, voir
       :ref:`headless_transcription`
   * - ``--duel``
     - ``false``
     - sert les gestes d'un Duel (``duels.create``, ``act``, ``stop``…) ;
       **éteints par défaut**, voir :ref:`headless_duel`
   * - ``--transcription-ttl <durée>``
     - ``30m``
     - ferme une session de transcription inactive depuis plus longtemps
   * - ``--cors-allow-origin <origine>``
     - –
     - active CORS pour cette origine, une liste d'origines séparées par des
       virgules, ou ``*`` (désactivé par défaut) ; la réponse ne reflète que
       l'origine de la requête si elle figure dans la liste, avec
       ``Vary: Origin``
   * - ``--rate-limit-rps <n>``
     - ``50``
     - limite de requêtes par seconde et par tenant (0 = désactivé) ; activée
       par défaut à une valeur généreuse plutôt que sur option, pour qu'un
       fichier compose qui ne pense qu'à la base de données n'hérite pas d'un
       démon sans aucune limite
   * - ``--rate-limit-burst <n>``
     - ``100``
     - taille du seau de jetons pour les pics de requêtes
   * - ``--quota-positions <n>``
     - ``0``
     - positions qu'un tenant peut stocker, vérifiées au début d'un import :
       une fois la borne atteinte, l'import est refusé (413,
       ``storage_quota_exceeded``) ; ``positions.save`` et les autres écritures
       unitaires ne sont pas bornées ; 0 = illimité
   * - ``--quota-bytes <n>``
     - ``0``
     - octets qu'un tenant peut occuper sur disque (tables et index),
       vérifiés au début d'un import comme ``--quota-positions`` (413,
       ``storage_quota_exceeded``) ; 0 = illimité
   * - ``--quota-analysis-seconds <n>``
     - ``0``
     - secondes CPU de calcul du moteur par tenant et par jour UTC (429,
       ``quota_exceeded``) ; 0 = illimité
   * - ``--quota-imports <n>``
     - ``0``
     - imports d'un même tenant en cours à la fois (429, ``quota_exceeded``) ;
       0 = illimité
   * - ``--max-spool-bytes <n>``
     - ``0``
     - espace disque que les imports en cours occupent ensemble, tous tenants
       confondus (429 au-delà) : un envoi réserve deux fois sa taille déclarée,
       un lot ce que son archive annonce ; 0 = quatre fois le plus gros envoi
       admis
   * - ``--analysis-workers <n>``
     - ``0``
     - travailleurs du moteur que partagent les balayages et les évaluations
       de tous les tenants ; une recherche s'étale sur les travailleurs
       inactifs ; 0 = un par cœur
   * - ``--heavy-slots <n>``
     - ``0``
     - lectures de toute la bibliothèque servies à la fois (voir ci-dessous) ;
       0 = une par paire de cœurs sur SQLite, sans borne sur PostgreSQL ;
       -1 = sans borne
   * - ``--analysis-weights <liste>``
     - (vide)
     - ``tenant=poids,…`` : positions servies à un tenant à chaque tour des
       travailleurs partagés ; un tenant absent de la liste pèse 1
   * - ``--rls``
     - ``false``
     - PostgreSQL : active la Row-Level Security par tenant (défense en
       profondeur, sur option)
   * - ``--read-tenants``
     - ``false``
     - honore l'en-tête ``X-Read-Tenants`` des lectures ``across.*`` ;
       désactivé, il est refusé (``400``) — voir :ref:`headless_tenants_lus`
   * - ``--bearoff-ts <fichier>``
     - –
     - base de bearoff two-sided (``.bd``) optionnelle élargissant la table
       TS-06-06 pour l'analyse de course du point d'accès EPC ; le démon ne
       télécharge jamais de base — voir :ref:`headless_bearoff`
   * - ``--identity-dir <répertoire>``
     - –
     - répertoire de l'identité de signature du démon (créée au premier
       usage) ; nécessaire pour qu'``exports.sqlite`` puisse apposer un
       filigrane — voir plus bas
   * - ``--identity-name <nom>``
     - –
     - nom que porte cette identité : celui que lit le destinataire d'un
       export filigrané et de chaque commentaire signé ; vide, le nom
       enregistré est gardé (``blunderdb-serve`` à la création). Renommer ne
       change pas la clé, donc pas l'empreinte
   * - ``--import-dir <répertoire>``
     - –
     - répertoire de la machine du démon que ``imports.batch`` peut lire par
       chemin ; désactivé par défaut (un lot n'arrive alors que sous forme
       d'archive) — voir plus bas
   * - ``--ops-addr <hôte:port>``
     - –
     - sert la famille ``/ops/`` (``maintenance.vacuum``, ``tenant.purge``)
       sur une adresse **séparée** de ``--addr``, et l'en retire ; vide (le
       défaut) les laisse sur l'écouteur principal, où c'est au proxy de
       refuser le préfixe — voir :ref:`headless_ops_routes`
   * - ``--pprof-addr <hôte:port>``
     - –
     - expose ``net/http/pprof`` sur une adresse **séparée** de ``--addr``
       (désactivé par défaut) ; débogage uniquement — ces points d'accès
       n'ont aucune notion de tenant et permettent de récupérer un profil
       mémoire ou CPU du processus entier, jamais à exposer publiquement ni
       sur la même adresse que ``/v1``

Toutes les options sauf ``--db`` et ``--transcription-ttl`` peuvent aussi être
fournies par variable d'environnement (``BLUNDERDB_BACKEND``, ``BLUNDERDB_DSN``,
``BLUNDERDB_ADDR``, ``BLUNDERDB_LOG_LEVEL``, ``BLUNDERDB_METRICS``,
``BLUNDERDB_WEB``, ``BLUNDERDB_DIRECTION``, ``BLUNDERDB_MCP_WRITE``,
``BLUNDERDB_TRANSCRIPTION``, ``BLUNDERDB_DUEL``, ``BLUNDERDB_CORS_ALLOW_ORIGIN``,
``BLUNDERDB_RATE_LIMIT_RPS``, ``BLUNDERDB_RATE_LIMIT_BURST``,
``BLUNDERDB_QUOTA_POSITIONS``, ``BLUNDERDB_QUOTA_BYTES``,
``BLUNDERDB_QUOTA_ANALYSIS_SECONDS``, ``BLUNDERDB_QUOTA_IMPORTS``,
``BLUNDERDB_ANALYSIS_WORKERS``, ``BLUNDERDB_HEAVY_SLOTS``,
``BLUNDERDB_ANALYSIS_WEIGHTS``, ``BLUNDERDB_RLS``,
``BLUNDERDB_READ_TENANTS``, ``BLUNDERDB_TS_PATH``, ``BLUNDERDB_IDENTITY_DIR``,
``BLUNDERDB_IDENTITY_NAME``, ``BLUNDERDB_IMPORT_DIR``, ``BLUNDERDB_OPS_ADDR``, ``BLUNDERDB_PPROF_ADDR``) :
un drapeau explicite reste prioritaire sur la variable correspondante.

Le démon n'a **pas** d'option de répertoire de données : il écrit ses tables de
bearoff dans ``$XDG_DATA_HOME/blunderdb``, ou à défaut
``~/.local/share/blunderdb``. C'est donc ``XDG_DATA_HOME`` qui les déplace —
voir :ref:`headless_bearoff`.

La table de seaux du limiteur de débit porte elle-même un plafond dur
(10 000 tenants distincts) : au-delà, chaque nouveau tenant évince le seau le
moins récemment utilisé plutôt que de laisser la table croître sans limite —
utile si un client envoie beaucoup de valeurs ``X-Tenant-ID`` distinctes,
volontairement ou non, entre deux purges périodiques des seaux inactifs.

``blunderdb serve`` refuse tout argument positionnel imprévu (au-delà du seul
``serve`` initial qu'un ``ENTRYPOINT`` déjà réduit au binaire nu laisse
passer) : sans cette vérification, un drapeau placé après un tel argument
était silencieusement ignoré — ``docker run image serve --addr :9090``,
réflexe naturel puisque l'``ENTRYPOINT`` de l'image vaut déjà ``serve``,
démarrait sur ``:8080`` sans un mot.

Points d'accès
--------------

Le service expose des points d'accès d'exploitation, toujours présents :

* ``GET /healthz`` — vivacité (le processus tourne) ;
* ``GET /readyz`` — disponibilité (le stockage répond et son schéma est à la
  version attendue) ;
* ``GET /metrics`` — métriques Prometheus (si ``--metrics`` est actif) ;
* ``GET /app/`` — la page web de consultation (si ``--web`` est actif).

.. _page_web:

La page web de consultation
---------------------------

``blunderdb serve --web`` sert une page sous ``/app/`` : une bibliothèque
consultable depuis une tablette ou un téléphone, sans installer quoi que ce
soit.

Elle sait faire **quatre choses**, et cette liste est la décision, pas une
étape :

* **consulter** une position, son analyse et son plateau ;
* **chercher**, avec la même grammaire de jetons que la ligne de commande de
  l'application ;
* **réviser** un paquet Anki — réponse dévoilée et note donnée ;
* **afficher un tournoi**, en lecture seule : l'onglet *Tournoi* montre la page
  d'affichage d'une Direction (arbre, appariements, résultats, classement), la
  même que celle que le bureau écrit dans son dossier d'affichage, et la
  rafraîchit toutes les dix secondes par lecture conditionnelle
  (``If-None-Match`` : un 304 tant que rien n'a changé). ``/app/?tournoi=<id>``
  n'affiche que ce tournoi, sans menu — l'adresse à projeter ou à partager.

Elle ne sait pas éditer une position, importer, supprimer, gérer les
collections, les matchs ou la configuration, ni saisir quoi que ce soit dans un
tournoi, et elle ne le saura pas. Une fonctionnalité qui manque ici n'est pas un manque : c'est le
périmètre.

**Elle est éteinte par défaut, et ce défaut est la décision.** Le démon
n'authentifie personne : il fait confiance à l'en-tête ``X-Tenant-ID`` et doit
tourner derrière un mandataire qui authentifie. Livrer une interface
atteignable par un navigateur, allumée d'office, inviterait exactement le
déploiement que cette règle interdit.

Le bureau sert lui-même l'affichage d'un tournoi sur le réseau local, sans
``serve`` : la Direction lance sur demande un serveur qui n'expose que la page
web et ``directions.pageHtml`` pour le seul tournoi choisi — toute autre adresse
de la page renvoie vers l'affichage de ce tournoi, jamais vers l'application
complète —, pose lui-même le tenant, et montre le QR code de l'adresse (voir le manuel, *L'affichage du
tournoi*). Il n'authentifie personne non plus : quiconque est sur le réseau local
lit la page.

La page **n'envoie aucun tenant** : c'est le mandataire qui pose l'en-tête,
comme pour n'importe quel autre client. En développement local, et là
seulement, ``/app/?tenant=1`` permet d'en nommer un — ce qui ne change rien à
la sécurité d'un démon qui accepte déjà cet en-tête de quiconque. Ouverte sans
mandataire, la page se charge, mais ses appels de données sont refusés : elle
l'écrit en toutes lettres (« cette page se sert derrière un mandataire… »)
plutôt que de rester blanche, et le démon le rappelle dans son journal au
démarrage.

Les fichiers de la page sont servis **sans tenant**, à dessein : un navigateur
doit pouvoir charger la page avant que le mandataire ne lui attribue quoi que
ce soit, et une page ne contient aucune donnée.

Vivacité et disponibilité répondent à deux questions différentes. ``/healthz``
répond toujours 200 dès que le processus sert des requêtes, sans jamais
interroger le stockage : un orchestrateur redémarre le conteneur dont la
vivacité échoue, et une base momentanément injoignable ne doit pas relancer en
boucle un démon sain. ``/readyz`` répond 503 (avec ``status`` à ``down`` ou
``version_mismatch``) tant que la base ne répond pas ou que son schéma n'est
pas celui du binaire : le trafic est simplement détourné jusqu'à ce qu'elle
revienne.

La sous-commande ``blunderdb healthcheck`` (présente aussi dans le binaire
``serve`` de l'image conteneur) effectue une requête ``GET /readyz`` sur le
démon local et rend ``0`` s'il est disponible, ``1`` sinon ; l'adresse est
celle de ``--addr`` ou de ``BLUNDERDB_ADDR``, par défaut ``:8080``. C'est le
``HEALTHCHECK`` de l'image Docker, et elle vaut tout autant dans un script ou
une unité systemd :

.. code-block:: bash

   blunderdb healthcheck --addr 127.0.0.1:8080 && echo ready

La surface métier suit le schéma ``POST /v1/<famille>.<méthode>`` (par exemple
``/v1/positions.save``, ``/v1/matches.get``). Les familles couvrent les
positions, analyses, matchs, commentaires, collections, tournois, cartes Anki,
filtres, sessions, historique (recherche et commandes), recherche,
métadonnées, réglages de bibliothèque, statistiques, import et export. Les endpoints de listing
renvoient un flux NDJSON (un objet JSON par ligne). Le serveur s'arrête
proprement sur ``SIGINT`` / ``SIGTERM``.

Une erreur rend l'enveloppe ``{"error":{"code":…,"message":…}}``. Le code
``not_found`` dit qu'une ressource nommée n'existe pas ; ``unknown_route``,
lui aussi en 404, dit que le démon ne sert pas la méthode appelée : un client
et un démon de versions différentes, ou une famille que le démon ne sert
qu'avec un drapeau. Un client ne conclut à l'absence d'une donnée que sur
``not_found``.

``positions.save`` rend ``{"id":…,"created":…}``. ``created`` vaut ``true``
pour le seul appel qui a inséré la position, et c'est l'écriture elle-même qui
le dit : un client qui copie une position puis son analyse, et doit défaire la
copie après un échec, ne supprime la position que s'il l'a créée, sans la
course d'un ``positions.exists`` préalable.

.. _headless_versionnage:

Ce que ``/v1`` promet
~~~~~~~~~~~~~~~~~~~~~

Un client écrit contre ``/v1`` doit continuer de fonctionner. La règle tient en
trois lignes, et elle est plus utile écrite que devinée :

* **Ce qui existe ne change pas de sens.** Une route de ``/v1`` n'est ni
  renommée, ni supprimée, ni resignifiée. Un champ de requête ou de réponse
  n'est ni renommé, ni retiré, ni changé de type.
* **Ce qui s'ajoute s'ajoute.** Une route nouvelle, un champ **optionnel** de
  requête, un champ nouveau dans une réponse : un client qui les ignore
  continue de marcher, c'est la définition retenue de « compatible ». Un client
  doit donc ignorer les champs qu'il ne connaît pas plutôt que de les refuser.
* **Le reste, c'est** ``/v2``. Rendre obligatoire un champ qui ne l'était pas,
  changer une unité, changer le sens d'un code d'erreur : ce sont des ruptures,
  et elles vivent sous un autre préfixe, à côté de ``/v1``, le temps que les
  clients traversent.

Deux précisions qui ont leur importance. Les routes ``/ops/`` ne sont **pas**
couvertes : elles servent à l'exploitation d'un déploiement, changent avec lui,
et ne sont pas une API pour des programmes tiers. Et le **contrat lui-même est
généré** depuis la table de routes du démon (``openapi.yaml``,
:ref:`api_reference`) : il ne peut pas décrire autre chose que ce que le
serveur sert.

.. _headless_lecons:

Les leçons
~~~~~~~~~~

Les leçons (:ref:`lecons`) se lisent et s'écrivent sous le tenant de l'appelant
par quatorze routes : ``/v1/lessons.list``, ``lessons.get`` (la leçon et ses
étapes, dans l'ordre), ``lessons.create``, ``lessons.update``,
``lessons.delete``, ``lessons.addStep``, ``lessons.updateStep``,
``lessons.removeStep``, ``lessons.reorderSteps``, ``lessons.setStepDone``
(``{"id": <étape>, "done": true|false}``, le geste « étape faite » du lecteur,
écrit sous son propre tenant) et ``lessons.doneSteps`` (la date de ce geste par
étape) ; ``lessons.html`` (``{"id": <leçon>, "language": "fr"}``) rend la leçon en une page HTML autonome, plateaux compris ; ``lessons.markdown`` et ``lessons.importMarkdown`` échangent du Markdown (ci-dessous). La suppression d'une leçon est définitive et laisse les collections et
les positions que ses étapes montraient. Les outils MCP ``list_lessons`` et ``lesson`` les lisent.

``lessons.markdown`` (``{"ids": [<leçon>, …]}``) rend des leçons en un texte
Markdown (``markdown``) : ``# nom``, la description, puis une section ``## titre``
par étape ; un article est une leçon sans étape. ``lessons.importMarkdown``
(``{"markdown": "…"}``) crée une leçon par document, en une seule transaction, et
rend leurs ``ids``. Le Markdown ne porte que le texte : une étape importée ne
montre ni plateau ni collection. Un bloc de code qu'aucune clôture ne ferme est
refusé.

``documents.importReleve`` (``{"releve": {…}, "collection": "…", "acceptComplete": false, "fallback": false, "force": false}``)
importe le relevé d'un document dans une collection, comme
``blunderdb document import`` : mêmes règles, même transaction, une entrée ni
sûre ni vérifiée répond 400 sans rien écrire. Avec ``"fallback": true``, la
réponse compte dans ``fallback`` les entrées importées sous le contexte que porte
leur position. Le démon reçoit un relevé ; il ne lit aucun document. Un relevé lu
sous un repli assisté garde son profil dans son en-tête (``document.calibration``,
:ref:`cli_document_calibration`) ; le démon le valide comme le reste du relevé.

.. _headless_transcription:

Transcrire par l'API
~~~~~~~~~~~~~~~~~~~~

La famille ``transcriptions.*`` permet à un client externe de transcrire un
match geste par geste, avec la même logique que le bureau. Les lectures
(``list``, ``get``, ``exportMat``, ``losses``) sont toujours servies. Les
gestes (``create``, ``open``, ``editMatch``, ``apply``, ``undo``, ``redo``,
``candidates``, ``close``, ``finish``, ``abandon``, ``materialize``,
``import``) ne le sont qu'avec ``serve --transcription``
(``Config.Transcription`` pour un hôte qui embarque le moteur) : sans ce
drapeau, ces routes répondent 404.

``create`` et ``open`` rendent l'état du brouillon, sa ``revision`` et un
``sessionId``. ``apply``, ``undo``, ``redo``, ``close`` et ``finish`` nomment
ce ``sessionId`` : absent → **400**, session expirée ou inconnue → **410** ; le
client rouvre alors le brouillon (``open``), curseur en fin de document.
``abandon`` ne nomme pas de session : il supprime le brouillon sous la seule
révision de ``If-Match``.
Chaque geste qui écrit porte la révision vue en dernier dans l'en-tête
``If-Match`` et rend la suivante :

* ``If-Match`` absent → **428** ;
* révision périmée → **409** ; l'enveloppe d'erreur donne la révision
  courante (``details.revision``) et l'état frais du brouillon
  (``details.state`` : document, révision, session et curseur), que le client
  affiche avant de rejouer son geste s'il tient encore.

La révision n'avance que quand le document change (en-tête et actions) :
déplacer le curseur ou entrer un dé de l'action en cours n'écrit rien et rend
la même révision. Une session est celle du brouillon, pas celle d'un client :
``open`` rend la session vivante quand il y en a une, et les onglets ou postes
qui la partagent partagent aussi le curseur et la pile d'annulation.

``undo`` et ``redo`` comptent en tours, non en gestes. Les gestes d'un tour
écrit (``enter_die``, ``clear_dice``, ``select_candidate``, ``enter_play``,
``validate``) s'annulent ensemble ; tant qu'il n'est pas écrit, chaque ``undo``
retire un dé. Un geste qui ne fait que déplacer le curseur (``cursor_back``,
``cursor_forward``, ``cursor_to``, ``seek_cursor``, ``correct``) ne compte pas.
``undo`` rend aussi le curseur où la chose annulée a été faite.

La session ne garde que la pile d'annulation, le curseur et la saisie en
cours : le brouillon est écrit après chaque geste qui le change, une session
perdue (inactivité, redémarrage, autre instance) ne perd aucun geste.
``transcriptions.get`` rend la révision en ``ETag`` et répond 304 à un
``If-None-Match`` qui la nomme.

L'état rend le suivi vidéo tel que le bureau l'affiche, sans recalcul côté
client : ``annotated.document.header.video_source`` est la vidéo à laquelle
renvoient les repères ; chaque ``annotated.actions[i]`` porte ses repères
(``roll_tick_ms``, ``tick_ms``, en millisecondes depuis le début de la vidéo)
et les durées qu'ils donnent (``decision_ms``, ``cube_decision_ms``), avec
``decision_estimated`` quand la durée d'un coup est une borne haute estimée
jusqu'à l'action suivante. Une clé inconnue est absente.

``candidates`` (``id``, ``sessionId``) rend les coups légaux du jet en cours de
saisie, les deux dés entrés (sinon **400**) : tous, sans plafond, classés au
0-ply par Grebe, du meilleur au moins bon, comme dans le panneau de
transcription du bureau. Chaque coup porte ``index`` (celui
que nomme ``select_candidate``), sa notation, ses pas, son rang et son
évaluation (``analysis``). Si le classement échoue (match presque
joué), ``unranked`` est vrai et les coups suivent l'ordre du générateur. Ce
classement ne décompte pas le quota d'analyse et ne le consulte pas ; il passe
par les mêmes workers que les évaluations, à son tour parmi les tenants, et
n'est pas soumis à la porte des lectures lourdes (``--heavy-slots``).

``finish`` enregistre le Match et supprime le brouillon, ``abandon`` le
supprime sans Match, ``close`` ne libère que la session. ``editMatch`` ouvre un
brouillon sur un Match existant et rend, pour un match importé, le décompte
des analyses et commentaires que la transcription ne garde pas
(``losses.lossy``). L'analyse du match enregistré se lance par
``gammonnet.analyzeMissing``.

``materialize`` écrit un Match d'un seul appel à partir d'un document
d'actions (``header`` et ``actions``, dés compris), sans brouillon ni session,
sous ``Idempotency-Key``. Il applique la machine de règles comme l'arbitre du
Duel : la première action refusée arrête tout, rien n'est écrit, et l'erreur
(**400**) donne son rang à partir de 0 (``details.rank``, -1 pour l'en-tête),
sa nature (``details.kind``) et son motif (``details.detail``). Le Match est
celui que donneraient ``create``, un ``apply`` par action puis ``finish`` : mêmes
empreintes, aucune origine « jouée ici ». La durée de décision d'une action
(``decision_ms``, ``cube_decision_ms``) est reportée sur son coup ; absente,
elle reste inconnue. La réponse est celle de ``finish``.

``import`` ouvre un nouveau brouillon sur un document écrit ailleurs, sous
``Idempotency-Key`` : soit le texte d'un fichier ``.mat`` (``mat``), soit les
actions d'un document de transcription (``actions``, avec facultativement
``header``, ``format_version`` et ``next_score`` : le document d'un brouillon
s'envoie tel quel) — l'un des deux, sinon **400**. Contrairement à ``materialize``, rien n'est refusé pour une
incohérence : elle est gardée et marquée, et le client la corrige avant
``finish``. Seul est refusé (**400**, rien n'est écrit) ce qu'aucune relecture
ne peut lire : un ``.mat`` sans partie, un format de document plus récent, une
sorte d'action inconnue, un joueur, un dé ou un point hors du plateau ;
``details.rank`` donne alors le rang de l'action fautive (-1 pour l'en-tête).
Un document sans ``format_version`` est lu dans le format courant. La réponse
est celle de ``create`` : l'état du brouillon, sa révision et son
``sessionId``.

Une action écrite par un assistant est une *proposition* : elle porte
``assist`` (``state`` : ``sure``, ``check`` ou ``uncertain`` ; ``reason``, une
clé, ``prior`` ou ``gameEnd``, ou un texte libre ; ``seen``, joint à la raison
``prior`` ; ``wrong``, la chance de 0 à 1 que le coup proposé ne soit pas celui
joué, tout ce qui le précède étant juste, absente hors d'un coup décodé sous
l'a priori du moteur). Une action sans ``assist`` est un fait de l'utilisateur, qu'aucune
proposition ne modifie. Trois gestes de ``apply`` les manient, sous la même
révision et la même pile d'annulation que les autres :

* ``assist_propose`` (``At``, ``Actions``) remplace les propositions situées à
  partir du rang ``At`` par ``Actions``, chacune portant ``assist`` (sinon
  **400**). Les faits de l'utilisateur situés là restent tels quels, et les
  propositions s'intercalent entre eux par repère (``roll_tick_ms`` d'un jet,
  ``tick_ms`` sinon ; au même instant, un double précède un jet). Un coup
  proposé peut ne donner que ``board_after`` : le moteur retrouve les pas du
  coup légal qui y mène, sinon le coup reste illégal et marqué ;
* ``assist_withdraw`` (``At``, ``To``) retire les propositions des rangs
  ``At`` à ``To`` exclu : une seule, ou toutes. Là où l'utilisateur a saisi le
  jet (``play_only``), seul le coup s'en va : le jet et son repère restent, le
  coup devient ``unrecorded`` ;
* ``assist_accept`` (``To``) accepte en bloc les propositions situées avant le
  rang ``To`` : l'action garde ``accepted: "bulk"``.

``assist``, servi sous le même drapeau, décode la vidéo d'un brouillon (``id``)
à partir du rang ``at`` et rend les propositions à poser : il n'écrit rien. Le
corps porte ``trace``, les nombres tirés des images de la vidéo (dés vus,
plateau au repos avant chaque jet), et jamais une image. La réponse est en
NDJSON, un lot par ligne dès que plus rien dans la suite de la vidéo ne peut le
changer ; le client pose chaque lot, le dernier compris, par ``assist_propose``
avec ses ``at`` et ``actions``, le premier sous la ``revision`` rendue, chaque
suivant sous celle du geste précédent.

* Ce qui précède ``at`` est tenu pour acquis : après une correction, rappeler
  ``assist`` au rang qui la suit et abandonner la requête en cours. Fermer la
  requête arrête le calcul.
* Le décodage s'arrête au premier jet saisi par l'utilisateur après ``at``. Le
  dernier lot (``done``) donne alors son rang dans ``until``.
* Chaque lot porte ``to``, que le client passe à ``assist_propose`` avec
  ``hasTo`` à vrai : le lot ne remplace que les propositions de ``at`` à ``to``
  exclu, celles qu'il a dépassées. Les autres restent jusqu'à ce qu'un lot les
  atteigne ; le dernier retire celles d'avant le jet où il s'arrête.
* Chaque coup porte dans ``assist.state`` un degré de confiance calculé pour lui :
  ``sure``, ``check`` (à vérifier) ou ``uncertain``, un coup écrit sans que la vidéo
  montre son jet ou le plateau qu'il laisse. ``sure`` suppose juste tout ce qui
  précède : après une erreur laissée en place, un coup ``sure`` peut être faux. Avec
  ``noPrior``, aucun coup n'est ``sure``.
* Quand la vidéo montre une nouvelle partie sans la fin de la précédente, un double
  refusé, ou un abandon si le videau l'interdit, est proposé en ``uncertain``, avec
  la raison ``gameEnd``. Aucune autre action de videau n'est proposée.
* Le moteur favorise légèrement les bons coups, ce qui peut changer le coup ou le jet
  lu, et même ajouter ou retirer un jet. ``seen`` donne, pour chaque coup dont le jet
  ou le coup a changé, le jet (``dice``) et le coup que les images seules auraient fait
  choisir ; ``noPrior`` à vrai laisse le moteur de côté.
* Un coup changé par le moteur porte ``assist.reason`` ``prior`` et, dans
  ``assist.seen``, la notation du coup que les images seules auraient fait choisir,
  précédée de son jet s'il est autre (``22: 13/11 6/4(3)``). Quand le moteur n'a fait
  qu'ajouter ou retirer un jet à côté du coup, ``assist.seen`` peut manquer.
  Un coup changé ne peut pas être ``sure`` : une proposition, un choix ou un document
  importé qui le dit donne **400**.
* Un double sans réponse, un coup inconnu ou un plateau qui ne compte pas quinze
  pions par camp avant ``at``, une trace illisible ou un calibrage qui ne
  correspond pas au plateau vu donnent **400**.
* Le dernier jet avant ``at`` doit avoir un instant dans la vidéo
  (``roll_tick_ms``, à défaut ``tick_ms``). Sans lui, l'endroit d'où repartir est
  inconnu et la réponse est **400**.

Ce calcul passe par les mêmes workers que les évaluations et ne décompte pas le
quota d'analyse.

Un tenant ne décode qu'une vidéo à la fois. Une seconde requête attend la fin de la
première, cinq secondes au plus, puis reçoit ``503``, code ``unavailable``,
``details.reason`` ``assist_busy``, avec ``Retry-After`` : elle se rejoue telle
quelle.

Le serveur décode quatre vidéos en même temps au plus, tous tenants confondus.
Au-delà, l'attente et la réponse sont les mêmes.

Un assistant peut aussi choisir le coup du jet en cours de saisie :
``select_candidate`` portant ``Assist`` (``state``, ``reason``, ``seen``). La saisie garde
cette provenance (``entry.assist`` dans l'état rendu) et tout geste qui finit le
tour, ``validate`` ou un geste de videau, écrit le coup comme proposition.
``validate`` avec ``Confirmed`` à vrai, ou un ``select_candidate`` sans
``Assist``, en fait une saisie de l'utilisateur ; un ``state`` vide rend la
ligne au moteur. Ce choix n'ajoute rien à la pile d'annulation et reste sans
effet sur une correction en place.

``Steps``, joint au rang ``Candidate`` de ``select_candidate``, nomme le coup : un
rang qui en désigne un autre est refusé (**400**).

``validate`` sur une proposition laissée telle quelle l'accepte seule
(``accepted: "one"``) ; la corriger en place en fait une saisie de
l'utilisateur. ``undo`` défait un lot de propositions en une fois.
``list`` compte, par brouillon, les propositions non relues (``proposals``) et,
parmi elles, les douteuses (``doubtful`` : ``check`` ou ``uncertain``). À
``finish``, chaque coup du Match garde un seul bit, *vérifié*, vrai pour une
saisie, une correction ou une proposition acceptée seule ; il ne change ni
l'analyse, ni les statistiques, ni le ``.mat``, et aucun export ne l'emporte.
``editMatch`` rend un coup non vérifié avec ``accepted: "bulk"``, pour qu'un
nouveau ``finish`` ne le tienne pas pour vérifié. Un brouillon écrit dans ce format (``format_version`` 4) ne se
rouvre pas avec une version antérieure de blunderDB.

.. warning::

   Le démon n'authentifie personne : ouvrir l'écriture, c'est la confier au
   proxy (:ref:`headless_proxy_deployment`). Un rôle « transcripteur » est une règle du
   proxy sur le préfixe ``/v1/transcriptions.``, pas une notion du démon.

.. _headless_duel:

Jouer un Duel par l'API
~~~~~~~~~~~~~~~~~~~~~~~

La famille ``duels.*`` pilote un Duel une Action à la fois, avec la même
logique que le bureau. Les lectures (``list``, ``get``) sont toujours servies.
Les gestes (``create``, ``open``, ``act``, ``flag``, ``suspend``, ``stop``,
``forfeit``, ``discard``) ne le sont qu'avec ``serve --duel`` : sans ce drapeau, ces routes
répondent 404.

``create`` reçoit la longueur du match (ou une session en argent), le Départ,
les deux Côtés (``{"kind": "external"}``, ou ``{"kind": "bot", "level":
"2-ply"}`` — ou ``0-ply``, ``1-ply``, la profondeur à laquelle Grebe joue ;
``instant`` vaut encore ``0-ply``, ``normal`` et ``thorough`` valent ``2-ply`` ; un Côté ou un niveau
inconnu est refusé en **400**), la Cadence et les noms. Deux Bots jouent le
match entier dans l'appel qui crée le Duel ; une session en argent entre deux
Bots, qui ne finirait jamais, est refusée en **400**. ``act`` joue une Action —
``roll``, ``double``, ``take``, ``pass``, ``move`` ou ``resign`` — et nomme son
Côté (``play.side``, 0 ou 1, obligatoire : absent → **400**) : le démon
n'authentifie personne, c'est le client qui répond de qui joue pour qui. La
réponse rend l'état du Duel au prochain point où un Côté externe décide, avec
les Actions survenues entre-temps (lancers, coups forcés, Actions d'un Bot).
Une Action que les règles refusent est un **400** et n'écrit rien.

Un Duel commencé contre l'ancien moteur se poursuit avec Grebe à la même profondeur, et
l'origine du Match nomme les deux moteurs ; une fois que Grebe y a joué, une
version antérieure du démon ne l'ouvre plus.

Un Côté externe peut déclarer le Bot qui joue derrière lui, un Bot
que le client fait jouer chez lui : ``{"kind": "external", "declared":
{"configuration": "2-ply", "engine": "Grebe 483a344b"}}``, deux textes d'au plus 64
octets. Sans nom donné, le joueur prend celui du Bot (``Grebe 2-ply`` ; l'ancien
moteur et la configuration quand ``engine`` n'est qu'un numéro de version).
L'Arbitre traite ce Côté comme tout Côté externe. L'origine du Match
(``matches.origin``) porte la déclaration à part, dans ``declared_bots``, comme
déclarée par le client et non attestée : ``bot_level`` et ``bot_engine`` ne
nomment que le Bot que l'Arbitre a fait jouer lui-même.

Avec ``"combinedSeed": true``, ``create`` publie l'empreinte et n'en fait pas
plus : le Duel attend l'apport de chaque Côté externe à son germe
(``awaitingContribution``), sans lancer ni horloge, et une Action de jeu avant
eux est refusée en **400**. ``duels.contribute`` (``id``, ``side`` 0 ou 1,
``contribution``, 1 à 64 octets) l'apporte une fois par Côté ; un second apport,
celui d'un Côté délégué ou un apport sans germe combiné sont refusés en
**400**, et le dernier apport lance les dés. Les lancers sortent alors du germe
effectif, le HMAC-SHA256 du germe scellé sur l'apport de chaque Côté, dans
l'ordre des joueurs, précédé de sa longueur sur 4 octets gros-boutiens.
L'origine du Match porte les apports (``contributions``) et le germe effectif
(``roll_seed``) : tout se recalcule depuis le germe révélé.

Tout geste sur un Duel existant porte la révision vue en dernier dans
``If-Match`` : absent → **428**, périmée → **409**, y compris pour un second
client qui a lu la même révision qu'un premier déjà passé. Un tenant peut avoir
**plusieurs Duels ouverts** à la fois, chacun avec ses horloges qui courent :
ouvrir l'un n'en suspend aucun autre, et le calcul d'un Bot ne retient que son
propre Duel. Un geste sur un Duel en suspens l'ouvre dans la même écriture.
« Ouvert » est écrit dans le brouillon : ``list`` le lit là, un Duel ouvert le
reste après un redémarrage du démon, et deux démons sur une même base voient
les mêmes Duels ouverts, la révision départageant leurs gestes. ``get`` rend
la révision en ``ETag`` et répond 304 à un ``If-None-Match`` qui la nomme.

Le germe des dés ne sort par aucune route avant la fin : l'état en porte
l'empreinte, et le germe n'est révélé qu'avec le Match que la fin du Duel
écrit (``ended.diceSeed``). ``discard`` jette le Duel : rien n'en est écrit. Les gestes sont annoncés sur ``/v1/events``
(filtre ``duel``). Sous ``blunderdb call``, un Duel n'a ni Cadence ni durée de
décision : chaque appel est son propre processus.

``forfeit`` abandonne le match pour un Côté (``side``, 0 ou 1, obligatoire) :
la partie en cours va à l'autre Côté pour les points qui le portent à la
longueur du match — en argent, une simple à la valeur du videau — et le Match
s'écrit gagné par lui. ``stop`` avec ``keep`` vrai écrit en argent le Match tel
qu'il est, la partie en cours sans vainqueur ; sur un match en points non
terminé, il est refusé en **400** et le Duel reste ouvert : le Match ne s'écrit
qu'entier, et le Duel se suspend, s'abandonne, ou s'arrête avec ``keep`` faux,
qui le jette. Arrêter n'est pas abandonner. Sous une Cadence dont le
dépassement fait perdre le match (``timeOut`` à ``lose_match``), la perte au
temps vaut abandon du Côté dont le temps est écoulé : en points, le Match
s'écrit gagné par l'autre à la longueur.

L'export n'y fait pas exception : ``exports.sqlite`` n'emporte aucun Duel en
suspens, même quand il porte sur le tenant entier, puisque son germe est
chacun des lancers à venir. Le Match d'un Duel terminé part avec son origine,
germe révélé. Seul ``migrate`` emporte les Duels en suspens avec leur germe,
pour qu'ils se reprennent sur PostgreSQL avec les mêmes dés.

.. warning::

   Le démon n'authentifie personne : qui atteint ces routes joue pour l'un
   ou l'autre Côté. Une règle du proxy sur le préfixe ``/v1/duels.`` décide
   qui le peut (:ref:`headless_proxy_deployment`).

.. _headless_client_python:

Un client Python
~~~~~~~~~~~~~~~~

``clients/python/`` contient un client minimal, sans dépendance hors
bibliothèque standard — le démon parle POST et JSON, ce que ``urllib`` et
``json`` couvrent entièrement :

.. code-block:: python

   from blunderdb import Client

   api = Client("http://127.0.0.1:8080", tenant=1)
   print(api.metadata_counts())

   for position in api.positions_list({"limit": 10}):
       print(position["id"])

Il est en **deux moitiés, et c'est voulu**. ``_generated.py`` porte une méthode
par route, engendrée depuis la table de routes du démon par
``go run ./cmd/openapi-gen`` : une surface écrite à la main dériverait le jour
où une route est ajoutée, et personne ne s'en apercevrait avant qu'un
utilisateur ne le fasse. ``client.py`` porte le transport — la session,
l'en-tête de tenant, l'enveloppe d'erreur, la lecture du NDJSON — et il est
écrit à la main. Ce qui change avec l'API est engendré ; ce qui change avec le
jugement ne l'est pas.

Les noms de méthode sont ``famille_opération`` en snake_case :
``/v1/positions.loadByIds`` devient ``positions_load_by_ids()``. La
famille est conservée parce que plusieurs familles partagent un nom
d'opération (``list``, ``delete``), et qu'un ``list()`` nu entrerait en
collision.

``events()`` suit ``/v1/events`` et rend un dictionnaire par message (voir
:ref:`headless_events`).

Un échec lève ``APIError``, qui porte l'enveloppe du démon telle quelle : le
``code`` (ce sur quoi un programme branche), le ``message`` (ce qu'une personne
lit), le statut HTTP et les détails.

.. _headless_bootstrap:

Embarquer le moteur dans un programme Go
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~

``pkg/blunderdb/server.Bootstrap`` ouvre le stockage et rend un jeu de
gestionnaires **dans le processus appelant**, sans écouter sur un port. C'est
la porte d'entrée d'un parent de confiance — gammonGo — qui veut la
bibliothèque de positions sans faire tourner un démon à côté ni parler HTTP à
lui-même.

Ce que cela suppose est explicite : le parent est **de confiance**. Il n'y a
pas de tenant à vérifier, pas d'en-tête à valider, pas de limiteur de débit —
ces choses appartiennent au démon parce qu'il fait face à un réseau, et
l'ADR-0005 dit pourquoi. Un programme qui embarque le moteur choisit lui-même
son tenant et répond de ses appels.

``Config.EnableDirection`` ouvre les gestes de direction de tournoi dans le
moteur embarqué, comme ``serve --direction`` le fait pour le démon ; ils sont
fermés par défaut.

.. _headless_direction:

Direction de tournoi et événements
----------------------------------

Les tournois dirigés au poste de travail et les événements qui les regroupent
(``rencontre`` dans l'API et ses routes ``/v1/rencontres.*``) se lisent par l'API, sous le tenant de l'appelant, avec le même code que le
poste de travail. La lecture est toujours servie ; les gestes (saisir un
résultat, appairer, créer un événement) ne le sont que sous ``serve --direction``
(:ref:`headless_direction_gestures`).

* ``directions.list`` et ``directions.directory`` lisent tout le tenant : la
  liste des tournois dirigés, l'annuaire des joueurs.
* Les autres ``directions.*`` prennent ``{"tournamentId": N}`` :
  ``directions.get`` (la vue complète : propositions, classement, matchs en
  cours), ``directions.participants``, ``directions.freeParticipants``,
  ``directions.tableGrid``, ``directions.freeSlots`` (les places d'exemption
  qu'un retardataire peut encore prendre), ``directions.brackets``, ``directions.standings``,
  ``directions.standingsCsv``, ``directions.history`` (filtres facultatifs
  ``player`` et ``match``), ``directions.clock``, ``directions.slots``,
  ``directions.lastDecision``, ``directions.pageHtml`` et
  ``directions.pairingSheetHtml`` (avec ``round``).
* ``directions.statuses`` (``tournamentId``, et ``ids`` pour ne lire que
  certains inscrits) répond à « est-ce que je joue ? » : pour chaque inscrit,
  ``kind`` (``playing``, ``bye``, ``qualified``, ``undecided``,
  ``eliminated``, ``winner``, ``withdrawn`` ou ``not_entered``), la phase, la
  section, le tour et un ``label`` en codes, jamais en phrases, les vies
  restantes (``lives``) et, quand un match est en cours, ``matchId``,
  ``table`` et ``opponent``. Un identifiant qui n'est pas inscrit est omis.
* ``rencontres.list``, puis ``rencontres.get`` et ``rencontres.pageHtml``
  avec ``{"id": N}``. ``rencontres.pageHtml`` rend la page murale de l'événement,
  un document HTML autonome dans le champ ``html`` : un écran mural l'affiche
  et la relit périodiquement.
* ``rencontres.ranking`` rend le classement de saison, comme ``blunderdb
  tournament ranking --season`` : ``rencontreId``, ``from``, ``to``, ``points``,
  ``participation`` et ``elo``, tous facultatifs ; sans ``rencontreId`` ni
  période, tous les tournois dirigés du tenant comptent.

Les pages sont rendues en français, la langue du moteur de direction. Un
tournoi qui n'est pas dirigé, ou qui appartient à un autre tenant, répond
``404``.

**Lectures conditionnelles.** Chacune de ces routes rend un en-tête ``ETag``.
Renvoyé dans ``If-None-Match``, il obtient ``304`` sans corps tant que rien de
ce que la route lit n'a changé. Toute écriture change l'``ETag`` aussitôt : un
geste dans le tournoi ou dans un tournoi du même événement, le rattachement
d'un match, un brouillon démarré depuis un emplacement, le renommage d'un
tournoi, la modification de l'événement. Répondre ``304`` ne rejoue aucun tournoi,
ce qui rend peu coûteuse une page murale qui interroge toutes les quelques
secondes. Seul ce qui dépend de l'heure fait exception : les propositions,
l'horloge et les pages sont calculées au moment de la lecture, et un ``ETag``
vaut donc au plus une minute. Un client qui relit voit ainsi passer une
échéance ou une pause dans la minute.

Ces routes sont des ``POST``. Pour ce verbe, la RFC 9110 (§13.1.2) répond
``412`` à un ``If-None-Match`` vérifié. Le démon répond pourtant ``304`` : le
corps de la requête ne porte que les paramètres d'une lecture sans effet, qui
se comporte comme un ``GET``. La forme ``If-None-Match: *`` est refusée
(``400``), car elle ne désigne aucune réponse que le client aurait déjà. Une
requête invalide (``round`` négatif, par exemple) est refusée avant toute
condition.

.. code-block:: bash

   curl -si -X POST http://127.0.0.1:8080/v1/rencontres.pageHtml \
     -H 'X-Tenant-ID: 1' -d '{"id":1}' | grep -i '^etag'
   curl -si -X POST http://127.0.0.1:8080/v1/rencontres.pageHtml \
     -H 'X-Tenant-ID: 1' -H 'If-None-Match: W/"…"' -d '{"id":1}'
   # HTTP/1.1 304 Not Modified

Comme le reste de ``/v1``, ces routes n'authentifient personne : derrière le
proxy (:ref:`headless_proxy_deployment`), quiconque atteint le préfixe
``/v1/directions.`` d'un tenant lit ses tournois, noms des joueurs compris. Un
proxy qui réserve ces lectures à certains utilisateurs le fait par une règle
sur ce préfixe et sur ``/v1/rencontres.``.

.. _headless_direction_gestures:

Les gestes de direction
~~~~~~~~~~~~~~~~~~~~~~~

``blunderdb serve --direction`` ouvre les gestes que le poste de travail fait
sur un tournoi dirigé et sur un événement. Sans ce drapeau, ces routes
répondent ``404``, comme absentes. ``call`` les sert toujours.

* ``directions.create`` (``tournamentId``, ``config``, ``seed``),
  ``directions.setConfig`` et ``directions.previewConfig`` (``config``, la
  configuration au format JSON du moteur) ;
* les inscriptions : ``directions.enterParticipants`` (``players``),
  ``directions.addParticipant`` (``name``, ``club``, ``rating`` ; avec
  ``section`` et ``key``, un retardataire prend une place d'exemption ; avec
  ``id``, l'inscription garde l'identifiant donné, refusé s'il est déjà pris),
  ``directions.updateParticipant``, ``directions.withdraw``,
  ``directions.reinstate``, ``directions.makeAbsent``,
  ``directions.makeAvailable``, ``directions.addPair``,
  ``directions.updatePair``, ``directions.replaceParticipant`` (``id``, le
  joueur remplacé, qui n'a encore joué aucun match ; ``name``, ``club``,
  ``rating`` et ``newId`` pour le remplaçant ; une paire de double y est
  refusée), ``directions.replacePair`` (``id``, la paire remplacée ;
  ``members`` et ``rating`` pour la nouvelle paire, dont les deux personnes
  remplacent les anciennes dans l'annuaire), ``directions.swapParticipants``
  (``a``, ``b``, deux joueurs qui n'ont encore joué aucun match échangent leurs
  places) ;
* le déroulement : ``directions.confirmProposal`` (``action``, telle que
  ``directions.get`` la propose), ``directions.confirmAllProposals``,
  ``directions.startMatch``, ``directions.enterResult``,
  ``directions.enterForfeit``, ``directions.moveMatchToTable``,
  ``directions.cancelMatch``, ``directions.correctResult``,
  ``directions.close``, ``directions.reopen``, ``directions.addNote``,
  ``directions.attachMatch``, ``directions.detachMatch`` ;
* l'aperçu et le retrait d'un résultat : ``directions.previewCorrection``
  (même corps que ``directions.correctResult``) et
  ``directions.previewWithdrawal`` (``matchId``) rendent, sous le même
  ``If-Match``, la vue que le geste laisserait, les annulations de réparation
  en tête des propositions, sans rien écrire ; ``directions.withdrawResult``
  (``matchId``) retire un résultat saisi par erreur : le match redevient en
  cours. Le retrait est refusé dès que le résultat a déjà servi, avec
  ``details.reason`` : tournoi clos (``tournament_closed``), phase du match
  close (``phase_closed``), joueur du match retiré du tournoi, retrait différé
  compris (``player_withdrawn``), match lancé depuis par un des deux joueurs ou
  match d'une ronde suisse ultérieure (``later_match``), exemption d'une ronde
  ultérieure (``later_bye``), consolante ouverte ou abandonnée sur la ronde du
  match (``side_phase_opened``). Un résultat qui a servi se corrige par
  ``directions.correctResult``. Dans une consolante ouverte, ses propres
  résultats se retirent ;
* la confirmation d'une liste : ``directions.confirmProposals`` (``actions``,
  les propositions telles que ``directions.get`` les montre) les enregistre
  toutes au même instant, de sorte que les matchs lancés ensemble forment un
  seul lot, ou n'en enregistre aucune. Une proposition tenue en attente
  (``reason`` valant ``waiting_table``, ``player_unavailable`` ou
  ``player_busy``) n'est pas confirmable : la liste qui en contient une est
  refusée. Ce que la liste fait naître, la file après un repêchage ou le
  tirage de la phase suivante, est proposé dans la réponse et n'est jamais
  confirmé d'office ;
* la raison d'un refus : le ``422 refused`` d'un geste refusé porte, quand la cause est
  l'une de celles-ci, un code stable dans ``details.reason`` :
  ``table_taken`` (la table est occupée, dans ce tableau ou dans un autre de
  la Rencontre), ``player_busy`` (un joueur est en match dans un autre
  tableau), ``no_such_table``, ``table_outside`` (la table n'est dans aucune
  salle du tableau), ``table_closed`` (table réservée ou gardée pour
  quelqu'un d'autre), ``proposal_held`` et ``proposal_changed`` (une
  proposition de la liste est tenue en attente, ou n'est plus proposée telle
  quelle). Le message reste destiné à la lecture, le code à la décision ;
* les autres raisons : ``repechage_pending`` (un tirage ou un passage à la
  phase suivante est listé alors qu'un repêchage entre candidats à égalité
  attend le choix du directeur), ``empty_list`` (liste vide),
  ``invalid_action`` (une proposition renvoyée est illisible) et
  ``engine_refused`` (les règles du moteur refusent l'événement, le message
  dit lequel) ;
* les rondes de la phase en cours : dans une phase à appariement manuel
  (``manual``), le directeur pose chaque match par ``directions.startMatch``
  avec ``round`` (``0`` : la dernière ronde ; la suivante l'ouvre) et chaque
  exemption par ``directions.placeBye`` (``id``, ``round``), qu'il retire par
  ``directions.cancelBye`` ; une autre phase refuse ``round``. Dans un suisse
  par rondes (``swiss_rounds``), ``directions.giveHalfBye`` (``id``,
  ``round``, obligatoire) enregistre qu'un joueur ne jouera pas cette ronde et
  y reçoit un demi-point, et ``directions.cancelHalfBye`` le retire tant que la
  ronde n'est pas ouverte ;
* l'événement : ``rencontres.create``, ``rencontres.update``,
  ``rencontres.attach``, ``rencontres.detach``, ``rencontres.trash``,
  ``rencontres.setTableOutOfService``, ``rencontres.setBreaks`` ;
* les propriétés des tables : ``rencontres.setTables`` (``id``, ``tableSettings``,
  une entrée par table qui en porte : numéro, nom, salle, réservée, attitrée à),
  ``rencontres.setEventRooms`` (``id``, ``tournamentId``, ``rooms``, les salles
  où l'épreuve joue ; aucune, c'est toutes les tables) et ``directions.setTables``
  (``tournamentId``, ``tableSettings``) pour une épreuve qui joue seule.

Un geste de tournoi rend la vue complète du tournoi, comme ``directions.get`` ;
un geste d'événement rend l'événement. Le service réécrit ensuite les pages
d'affichage dans le dossier que la base désigne, comme au poste de travail.
Une page qui ne peut pas s'écrire (dossier disparu, disque plein) n'annule pas
le geste : la réponse porte un en-tête ``Direction-Page-Warning`` par page non
écrite (``tournament 3``, ``rencontre 2``), sans le chemin du serveur, et le
poste de travail l'affiche dans sa barre d'état.

Un geste que les règles refusent (nom vide, table occupée, tournoi qui n'a pas
commencé, configuration rejetée par le moteur) rend ``422``, code
``refused``, avec le motif ; une requête mal formée (corps illisible, champ
manquant) reste un ``400 invalid``. Une
panne du démon ou de sa base rend ``500``, sans détail : le motif reste dans le
journal du démon.

**Simuler un format.** ``directions.simulate`` joue un format sans tournoi ni
base : ``config`` (la configuration du moteur), ``players`` (un effectif, de 2
à 512, ou une liste d'inscrits avec ``id`` et ``rating``), ``tables``,
``start``, ``runs`` (30 par défaut, 200 au plus) et ``seed``. La réponse rend
``runs``, ``matches``, ``minutesP10``, ``minutesP50``, ``minutesP90``,
``estimatedEnd``, ``peakTables``, ``matchesPerPlayerMin``,
``matchesPerPlayerMax`` et ``warnings``, une liste de codes. Une même requête
rend la même réponse. La simulation joue dans la salle de ``tables`` : un match
apparié attend qu'une table se libère, et ``peakTables``, le plus de matchs
joués à la fois, ne dépasse jamais le nombre de tables. Sans version ni ``If-Match``.

Le premier ``run``, joué avec le ``seed`` de la requête, décide : son travail
est compté, non chronométré, et un format dont ce tournoi demande plus que ce
qu'un processeur ordinaire calcule en trois dixièmes de seconde est refusé par
``503``, code ``unavailable``, ``details.reason`` ``too_heavy``, sans
``Retry-After``, dès que le compte dépasse ce seuil. La même requête reçoit le
même verdict sur toute machine, quel que soit ``runs``. Elle est bien formée
mais trop lourde : réduisez l'effectif, les poules, les vies, les rondes ou le
format. Un format admis rend toujours ce premier ``run`` ; les suivants
s'arrêtent deux secondes après le début du calcul, et la réponse est alors
partielle : elle porte le code ``time_budget`` et s'appuie sur les
``runs`` joués, dont le nombre dépend de la machine. Un ``run`` que le moteur
ne mène pas à son terme est écarté sous le code ``run_failed`` : les chiffres
s'appuient sur les autres. Une requête mal
formée ou hors bornes rend ``400``, quelle que soit la charge.

Les bornes d'une simulation sont des refus, prononcés avant tout calcul : 512
joueurs, 200 ``runs``, 16 phases, des matchs en 99 points, 100 vies, 4096
tables, 4096 matchs tirés d'un coup par une phase (les poules d'un
``round_robin`` telles que le moteur les tire, l'effectif réparti également :
une poule unique de 91 joueurs au plus, deux poules de 50 pour 100 joueurs en
poules de 91, des poules de 17 pour 512 joueurs) et un corps de 1 Mio (``413``
au-delà). ``directions.create`` ne borne ni l'effectif, ni les vies, ni les
poules ; la simulation, si : rien n'y est dimensionné par la requête, et le
tirage d'une grande poule, qui ne s'interrompt pas, occuperait le processeur et
la mémoire hors du budget. Sous ces bornes, c'est le travail qui tranche : une
poule unique de 40 joueurs, un tableau de 512 ou une double élimination de 256
rendent ``too_heavy`` ; une poule unique de 30 joueurs, une double élimination
de 128, un tableau de 256 ou 200 joueurs en poules de 4 sont admis. Les durées suivent le
``min_per_point`` de la configuration (8 minutes par défaut) et, avec un ``start``, sautent ses pauses
(``breaks``) comme le fait ``directions.clock`` ; sans ``start``, une pause,
qui est une date, n'est pas comptée. Sont aussi refusés (``400``) un format
qui ne joue aucun match avec cet effectif, un tournoi simulé de plus d'un an
et un ``start`` dont la fin sort du calendrier.

Le compte inclut la recherche d'appariement d'un ``swiss_rounds``, que le
moteur compte en pas : un grand suisse dont les rondes approchent l'effectif, ou un
club qui dépasse la moitié du champ avec ``avoid_clubs``, cherche longtemps une
ronde sans revanche, et rend ``too_heavy`` sur ce compte, sans borne sur le
nombre de rondes.

Les deux places de calcul sont celles du processus, tous tenants confondus : un
tenant qui en tient une n'en prend une seconde que si aucun autre n'attend, et
celui qui n'en tient aucune attend la suivante, trois secondes au plus. Sans
place, la réponse est ``503``, code ``unavailable``, ``details.reason``
``simulation_busy``, avec ``Retry-After`` : la même requête se rejoue telle
quelle. Cette attente s'ajoute au budget de calcul : de bout en bout une
simulation peut prendre jusqu'à cinq secondes, et l'hôte règle son délai
d'attente au-dessus. Un appelant qui abandonne pendant l'attente n'est pas une
panne : rien n'est écrit, et le journal porte ``499``.

Tant que le tournoi n'est pas fini, ``directions.clock`` rend, à côté de
``estimatedEnd``, ``estimatedEndEarly`` et ``estimatedEndLate`` : les 10\ :sup:`e`
et 90\ :sup:`e` centiles de la même prévision.

**Version obligatoire.** Toute lecture d'un tournoi ou d'un événement rend un
en-tête ``Direction-Version``, et tout geste le renvoie dans ``If-Match`` :

* sans ``If-Match`` (ou avec ``*``), le geste est refusé : ``428`` ;
* si quelqu'un a écrit depuis cette lecture, le geste est refusé : ``409``. Le
  champ ``details`` de l'erreur porte l'état frais et sa ``version`` : le
  client relit, puis rejoue son geste s'il reste valable ;
* sinon le geste s'applique et rend la nouvelle version dans
  ``Direction-Version``.

La comparaison se fait dans la transaction du geste, sous un verrou de la base
(verrou consultatif PostgreSQL par tournoi ou par événement, verrou d'écriture
SQLite) : de deux gestes envoyés sur la même lecture, un seul s'applique, qu'ils
passent par un même démon, par deux démons sur une même base PostgreSQL, ou par
le poste de travail et ``call`` sur un même fichier. Le geste écrit tout ou
rien. Un tournoi joué dans un événement a la
version de son événement, si bien qu'un geste dans une épreuve sœur la change
aussi. ``directions.create`` et ``rencontres.create`` ne visent rien
d'existant et ne prennent pas de version.

**Idempotence.** Un geste qui porte un en-tête ``Idempotency-Key`` ne
s'applique qu'une fois : renvoyé avec la même clé, il rend la première réponse,
avec ses en-têtes (``Direction-Version`` compris) et
``Idempotency-Replayed: true``. Un double clic ou une reprise réseau ne saisit
pas deux résultats ; deux envois simultanés de la même clé n'exécutent le geste
qu'une fois. Seule une réponse réussie est retenue.

* La clé est liée au corps de la requête : la même clé avec un autre corps rend
  ``422``.
* Le rejeu passe avant le contrôle de version : il rend la réponse retenue sans
  ``428`` ni ``409``, même si la version a bougé depuis.
* Les clés vivent en mémoire, dans chaque instance du démon, pendant 24 heures,
  au plus 1 000 par tenant : un redémarrage les oublie, et une autre instance
  ne les connaît pas.

.. code-block:: bash

   curl -si -X POST http://127.0.0.1:8080/v1/directions.get \
     -H 'X-Tenant-ID: 1' -d '{"tournamentId":3}' | grep -i '^direction-version'
   curl -s -X POST http://127.0.0.1:8080/v1/directions.enterResult \
     -H 'X-Tenant-ID: 1' -H 'If-Match: "…"' -H 'Idempotency-Key: t4-r2' \
     -d '{"tournamentId":3,"matchId":"m7","winner":"aa","scoreA":7,"scoreB":3}'

.. warning::

   Le démon n'authentifie personne (ADR-0005). Avec ``--direction``,
   quiconque le proxy laisse passer saisit des résultats. Le moteur ne connaît
   aucun rôle (directeur, arbitre, lecteur) : un rôle est une règle du proxy,
   qui réserve ``/v1/directions.`` et ``/v1/rencontres.`` aux directeurs, ou
   n'y laisse passer que les lectures. Ne lancez jamais ``--direction`` sur un
   démon joignable sans ce proxy, même sur le Wi-Fi d'un club.

.. _headless_events:

Être prévenu des gestes : ``/v1/events``
~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~

``GET /v1/events`` est un flux *Server-Sent Events* (``text/event-stream``) :
un message par geste validé du tenant, publié après l'écriture en base, jamais
pour un geste refusé ou annulé. Le message dit ce qui a bougé et sa nouvelle
version, pas l'état : le client relit ce qu'il affiche, avec
``If-None-Match``.

* ``event: rencontre`` — ``rencontreId``, ``tournamentIds`` (les épreuves de
  l'événement, avant et après le geste) et ``version`` ;
* ``event: direction`` — ``tournamentId`` et ``version``, pour un tournoi
  joué hors de tout événement ;
* ``event: transcription`` — ``transcriptionId`` et ``revision`` ; un
  brouillon abandonné ou terminé porte ``removed`` (et ``matchId`` pour
  Terminer).

``removed: true`` signale ce qui n'existe plus. La route n'est servie qu'avec
``--direction``, ``--transcription`` ou ``--duel`` : sans eux, le démon n'écrit rien qu'il
aurait à annoncer, et ``/v1/events`` répond ``404``. Comme toute route
``/v1/``, elle exige ``X-Tenant-ID`` : un abonné n'entend que son tenant. Un
tenant tient au plus 16 flux ouverts à la fois ; au-delà, ``429``. Le poste de
travail emprunte le même service mais n'y branche aucun bus : ses gestes ne
sont pas annoncés.

Les paramètres ``tournament``, ``rencontre``, ``transcription`` et ``duel`` (identifiants
séparés par des virgules, ou répétés) restreignent l'abonnement : un message
passe s'il nomme l'un d'eux. Un tournoi d'un événement reçoit les messages de
son événement. Un paramètre inconnu ou un identifiant invalide rend ``400``.

.. code-block:: bash

   curl -N http://127.0.0.1:8080/v1/events?rencontre=2 -H 'X-Tenant-ID: 1'

**Pas d'historique.** Le démon ne garde aucun message. Tout flux s'ouvre sur
``event: resync``, avec un ``id`` : le client a pu manquer des gestes avant de
se connecter, ou entre deux connexions, et relit tout ce qu'il affiche. Le
motif est ``reconnected`` quand la requête porte ``Last-Event-ID``,
``subscribed`` sinon. Un abonné trop lent, dont la
file de 64 messages est pleine, est déconnecté après le même ``resync`` : il
ne retarde jamais un geste. Le flux annonce un délai de reconnexion de
3 secondes.

**À travers un proxy.** Un commentaire ``: ping`` part toutes les 25 secondes
pour qu'un proxy ne coupe pas un flux silencieux ; ``X-Accel-Buffering: no``
demande à nginx de ne pas le mettre en tampon. Le flux n'est pas compressé,
échappe au délai des requêtes ordinaires et ne compte qu'une requête pour la
limitation de débit. L'arrêt du démon ferme tous les flux ; un abonnement
demandé pendant l'arrêt reçoit ``503``.

**Plusieurs instances.** Sur SQLite, une seule instance tient la base : le bus
en mémoire suffit. Sur PostgreSQL, dès que ``--direction`` ou
``--transcription`` est actif, chaque instance relaie ses gestes aux autres par
``LISTEN/NOTIFY``, sur le canal ``blunderdb_events`` : un abonné relié à une
instance entend un geste validé sur une autre, ou passé par ``call`` sur la
même base. Le tenant voyage dans la notification et l'instance qui la reçoit ne
la remet qu'aux abonnés de ce tenant. Chaque instance ouvre deux connexions de
plus (``application_name`` ``blunderdb-events-…`` pour l'écoute,
``blunderdb-notify-…`` pour l'envoi) ; une instance qui ne peut pas écouter au
démarrage refuse de démarrer. ``call`` annonce sans écouter, et sert sa
requête même s'il ne peut pas annoncer.

Tout rôle autorisé à se connecter peut émettre sur ce canal, sous ``--rls``
aussi. Une notification reçue n'est crue que si son tenant est valide et sa
sorte connue ; le reste est journalisé et ignoré. Une notification forgée peut
au pire faire relire leurs données aux abonnés d'un tenant.

* La notification part après l'écriture en base, comme le message local. Deux
  pertes restent sans ``resync`` : une instance tuée entre l'écriture et la
  notification, et un arrêt qui ne peut pas envoyer en 2 secondes ce qui reste
  en file. Le geste est validé, mais les flux déjà ouverts sur les autres
  instances ne l'apprennent qu'à la reconnexion de leur client.
* Une connexion d'écoute perdue est rétablie, avec une attente croissante de
  250 ms à 30 s. Les gestes des autres instances passés pendant la coupure
  sont perdus : à la reprise, chaque abonné de l'instance reçoit un ``resync``
  de motif ``missed``. Une notification trop longue pour PostgreSQL
  (8 000 octets), ou qu'une instance n'a pas pu envoyer, arrive aux autres
  comme ce même ``resync`` pour le tenant concerné.
* Les ``id`` du flux sont propres à chaque instance. Un client qu'un
  répartiteur de charge envoie vers une autre instance n'en tire rien : le
  ``resync`` qui ouvre tout flux lui fait relire ce qu'il affiche.

.. _headless_bearoff:

Les bases de bearoff
--------------------

Le démon calcule ses deux tables par défaut au démarrage, en arrière-plan
(TS-06-06 pour le verdict de videau, OS-06 pour l'EPC) : environ six secondes
d'un cœur, une fois, dans son répertoire de données —
``$XDG_DATA_HOME/blunderdb``, ou à défaut ``~/.local/share/blunderdb``. Rien
n'est téléchargé et rien
n'est embarqué dans le binaire (`ADR-0027 <https://github.com/kevung/blunderDB/blob/main/docs/adr/0027-bearoff-databases-are-generated-not-shipped-and-verified-against-gnubg.md>`__).
Si ce dossier est en lecture seule, les tables sont tenues en mémoire pour la
durée du processus : le service démarre, il paie simplement le calcul à chaque
redémarrage.

Un domaine plus large ne se calcule pas au démarrage — TS-06-11 pèse 1,2 Go et
prend des minutes, ce n'est pas quelque chose qu'un service décide seul. C'est
à l'opérateur de le fabriquer, avec la CLI, dans le volume que le démon lira :

.. code-block:: bash

   # generate
   blunderdb bearoff generate --ts 6x11 --data-dir /srv/data/blunderdb

   # serve
   XDG_DATA_HOME=/srv/data blunderdb serve --db database.db
   blunderdb serve --db database.db \
       --bearoff-ts /srv/data/blunderdb/gnubg_ts6x11.bd

Le premier lancement laisse le démon trouver la table tout seul dans son
répertoire de données ; le second la désigne par son chemin, où qu'elle soit.
``--data-dir`` est une option des sous-commandes ``bearoff``, jamais de
``serve``.

``blunderdb bearoff list --data-dir /srv/data/blunderdb`` dit ce que le volume
contient et ce que chaque domaine coûterait ; ``blunderdb bearoff verify`` sort
en erreur sur une table corrompue, ce qui en fait une sonde de démarrage
utilisable telle quelle. Voir :ref:`cli` pour le détail.

.. _headless_ops_routes:

Les routes d'exploitation
-------------------------

Deux appels ne s'arrêtent pas au tenant qui les passe, et vivent donc sous un
préfixe à part, ``POST /ops/<famille>.<méthode>`` :

* ``/ops/maintenance.vacuum`` (backend SQLite) réécrit **tout** le fichier,
  données de tous les tenants comprises, et tient un verrou d'écriture pendant
  l'opération ;
* ``/ops/tenant.purge`` (backend PostgreSQL) détruit les données d'un tenant,
  et le tenant détruit est celui que nomme l'en-tête que l'appelant contrôle.

Le démon n'authentifie personne (voir plus bas) : une route joignable par un
tenant est une route que **tout** tenant peut appeler. Le préfixe existe pour
que le proxy puisse refuser les deux d'une seule règle. **Ne jamais exposer**
``/ops/`` **par le proxy public.** Sous nginx, la règle tient en une ligne du
bloc ``server`` ; sous Caddy, en deux lignes du site :

.. code-block:: nginx

   location /ops/    { return 403; }
   location /metrics { return 403; }

.. code-block:: text

   @closed path /ops/* /metrics
   respond @closed 403

L'option ``--ops-addr <hôte:port>`` va plus loin : les deux routes quittent
alors l'adresse ``--addr`` et ne sont plus servies que sur ce second
écouteur, à lier sur une interface d'administration. Sans cette option, elles
restent sur l'écouteur principal et c'est au proxy de les bloquer.

Ces routes exigent l'en-tête ``X-Tenant-ID`` comme toutes les autres — une
purge nomme le tenant qu'elle détruit, elle en a besoin plus que quiconque.
Seules les sondes (``/healthz``, ``/readyz``) et ``/metrics`` s'en passent.

C'est pourquoi la règle de refus ci-dessus couvre aussi ``/metrics`` : n'exigeant
aucun tenant, il est lisible par quiconque atteint le démon, et il publie la
taille de la base et le travail en cours, tous tenants confondus. Il se consulte
depuis la machine du démon, ou par un chemin que le proxy réserve à
l'exploitation. Le troisième point à ne jamais exposer n'est pas une route mais
un écouteur : celui de ``--pprof-addr``, qui n'a aucune notion de tenant et
livre un profil du processus entier. Il se lie à une interface
d'administration, jamais publié par le proxy.

Ce qui n'est **pas** passé sous ``/ops/`` : ``/v1/gammonnet.sweepStale``. Le
rattrapage est coûteux mais il est cadré au tenant appelant ; ce sont la
limite de débit et les jauges de travail en vol qui le bornent, pas une
frontière de confiance.

Le contrat complet — chaque méthode, sa requête et sa réponse — est généré
depuis le code source et versionné : ``openapi.yaml`` à la racine du dépôt
(format OpenAPI, schémas compris) et son annexe lisible, :ref:`api_reference`
(tableau famille par famille). Les deux sont régénérés par
``go run ./cmd/openapi-gen`` et un test dédié échoue si l'un des deux prend du
retard sur les routes réellement enregistrées.

Chaque requête ``/v1`` accepte un corps JSON (``Content-Type:
application/json``, ou aucun en-tête — un corps d'un autre type est refusé
avec ``400 invalid`` plutôt que d'échouer sur un message d'analyse JSON
confus) ; une méthode connue appelée avec le mauvais verbe HTTP répond
``405``, l'en-tête ``Allow`` nommant le seul verbe accepté. Les méthodes de
liste qui acceptent un ``limit`` refusent au-delà de 1000 lignes par page
(``400 invalid``) plutôt que d'honorer une valeur sans plafond.

Les familles listantes acceptent toutes ``limit`` et ``offset`` :
``positions.list``, ``positions.listIds``, ``matches.list``, ``search.find``,
``anki.reviewLog``, ``comments.listAll``,
``tournaments.list`` et ``collections.positions``. Les deux valent zéro par
défaut, ce qui veut dire ce que cela a toujours voulu dire : tout. **Il n'y a
pas de plafond implicite** — un flux n'est pas retenu en mémoire, donc une
liste sans borne coûte du temps et de la bande passante mais jamais l'équilibre
du démon, alors qu'une limite par défaut silencieuse ferait lire à un client
une liste tronquée en la croyant complète. Ce que ces deux paramètres apportent
est la possibilité de paginer, à qui le veut.

Chaque connexion TCP est bornée en lecture/écriture par requête — un budget
généreux pour les appels ordinaires, bien plus large pour les routes qui
streament (listes NDJSON, imports/exports, rattrapage d'analyses) — et leur
nombre simultané est plafonné, au-delà duquel une connexion supplémentaire
attend qu'une des premières se libère plutôt que de recevoir sans limite un
fil d'exécution par connexion. Un arrêt gracieux (``SIGINT``/``SIGTERM``)
annule d'abord tout import et tout rattrapage d'analyses en cours — chacun
répond par un dernier évènement ``{"event":"cancelled"}`` plutôt que de voir
sa connexion coupée sans explication — avant de fermer le serveur dans le
délai de grâce habituel. Le fichier temporaire d'un import téléversé ne
retient de l'extension d'origine que celles connues du démon
(``.xg``, ``.xgp``, ``.sgf``, ``.mat``, ``.bgf``, ``.ogxm``, ``.txt``, ``.db``,
``.dbx``), et l'ensemble des imports simultanés — tous tenants confondus —
partage un quota global d'octets déposés sur disque : au-delà, un nouvel
import est refusé (``too many requests``) plutôt que de laisser croître sans
borne l'occupation de ``$TMPDIR``.

``/v1/imports.json`` relit un export JSON de blunderDB en comblant les vides :
l'analyse qu'il porte ne s'écrit que sur une position qui n'en a pas encore,
sans jamais remplacer une analyse existante, et les rollouts des deux côtés
sont gardés.

La famille ``search`` offre trois portes sur la même recherche.
``search.find`` prend l'objet de filtres complet, champ par champ.
``search.query`` prend une requête écrite dans le langage de la barre de
commande de l'application (``s cube p>30 E>50``, décrit dans
:doc:`cmd_mode`) et streame les mêmes positions ; c'est la seule façon
d'atteindre depuis le réseau les filtres qui n'ont pas de champ évident —
motif de coup, texte de commentaire, joueur, date, dés exclus, zones et
blots. ``search.parse`` ne cherche rien : elle répond ce qu'une requête veut
dire — les filtres qu'elle dénote, sa forme canonique (deux requêtes
équivalentes ont la même, ce qui rend une recherche enregistrée comparable)
et ses diagnostics.

Une requête portant un jeton que rien ne reconnaît est refusée
(``400 invalid``, le jeton nommé) plutôt qu'exécutée en réduisant la
recherche en silence. Un jeton compris mais sans effet ici — ``x``, qui
active la structure d'exclusion, laquelle est un plateau et non du texte —
voyage dans l'en-tête ``X-BlunderDB-Query-Diagnostics`` afin que le corps
reste du NDJSON de positions pour tous les clients existants.

``positions.listFields`` rend, pour une page d'identifiants, ce qu'une table
de positions affiche à côté du plateau : ``analysed``, ``playedErrorMp``
(l'erreur jouée, en millipoints), ``date`` et ``matchDated``, puis deux
listes de ``{id, name}`` — ``collections``, dans l'ordre de la
bibliothèque, et ``decks``, les piles d'étude qui ont une carte de la
position, dans l'ordre de leur création. Une liste vide vaut ``[]``, jamais
``null``. ``search.page`` rend les mêmes lignes quand on lui demande
``listFields``. Le coût est un nombre fixe de requêtes par page, quelle que
soit sa longueur.

Deux méthodes de la famille ``positions`` décodent une position sans
l'enregistrer : ``positions.fromXGID`` reconstruit une position à partir d'une
chaîne XGID, et ``positions.fromXGP`` à partir d'un fichier de position unique
``.xgp``.

``POST /v1/exports.sqlite`` exporte tout le tenant courant — positions,
collections, matchs, tournois (avec leur Direction et leur Rencontre), leçons,
transcriptions, alias, analyses, commentaires, coups joués, bibliothèque de
filtres et paquets Anki — dans un fichier SQLite ouvrable tel
quel par le poste de travail. Le corps JSON de la requête est optionnel ; il
porte les options d'export de la fenêtre d'export et de ``blunderdb export``,
sous les mêmes noms et lues de la même façon, si bien qu'un même jeu
d'options écrit le même fichier par les trois voies. Un champ absent garde
sa valeur par défaut, celle de toute la bibliothèque : ``wholeLibrary``,
chaque ``include…`` et ``includeAnkiHistory`` valent ``true``. Une option
``include…`` à ``false`` retire sa famille (``includeMatches``,
``includeCollections``, ``includeTournaments``, ``includeLessons``,
``includeAnkiDecks``, ``includeFilterLibrary``, ``includeTranscriptions``,
``includeAliases``, ``includeAnalysis``, ``includeComments``,
``includePlayedMoves``) ; une liste d'identifiants la restreint à ces éléments
(``matchIDs``, ``collectionIDs``, ``tournamentIDs``, ``lessonIDs``,
``deckIDs``). Avec ``"wholeLibrary": false``, seules partent les positions
nommées par ``positionIDs`` (ou toutes avec ``allPositions``), les matchs où
elles ont été jouées, et ce que les listes d'identifiants désignent ;
``includeCollectionPositions`` y ajoute les positions des collections
choisies, et une option ``include…`` restée vraie sans liste emporte encore
toute sa famille quand elle n'a pas besoin de positions nommées (leçons,
bibliothèque de filtres). ``watermark`` / ``watermarkNote`` apposent un
filigrane signé de l'identité propre du démon (``--identity-dir``) — sans ces
champs, l'export ne porte aucun filigrane ; les demander sans identité
configurée échoue avec le code ``invalid``, comme un ``password`` : le démon
ne rend pas de conteneur chiffré. Un export filigrané signe aussi chaque
commentaire écrit dans le tenant et pas encore signé, avec la même identité :
elle est **une pour tous les tenants**, si bien que la signature atteste que le
commentaire vient de ce serveur, pas de quel tenant ni de quelle personne
(nom réglable par ``--identity-name``). ``positions`` remet des positions entières,
enregistrées ou non, à la place de ``positionIDs``. ``metadata`` est refusé :
le démon n'écrit dans le fichier que sa date de création et le filigrane.
``"incremental": true`` n'exporte que ce qui est entré dans le tenant depuis
le dernier export incrémental sous le même ``syncCursor`` (``default`` s'il
est absent), et avance ce repère dans le tenant quand le fichier est construit
(voir :ref:`synchroniser_deux_machines`). Le repère avance **avant** que le
client ait reçu le fichier : un téléchargement interrompu ne se rejoue pas en
renvoyant la même requête, qui ne porterait plus ces lignes. Pour rattraper,
demandez un export entier (sans ``incremental``), ou un export incrémental
sous un nouveau ``syncCursor``, qui repart de zéro ; l'import étant
idempotent, ce recouvrement ne crée aucun doublon. Sur PostgreSQL, un import
concurrent peut rendre visibles après coup des lignes numérotées sous le
repère : un repère n'y est donc tenu pour sûr qu'une fois finies toutes les
transactions de la base en cours quand il a été lu, quelle que soit leur durée,
et chaque export incrémental renvoie aussi ce que portait le précédent.
L'en-tête de compte rendu porte ``"syncHeld": true`` quand des lignes ont été
écartées : le repère n'a alors pas avancé. ``exportPath`` est ignoré. Une clé
que les options ne connaissent pas, ou écrite avec une autre casse
(``collectionIds``), est refusée avec le code ``invalid``, qui la nomme. La
réponse porte, dans l'en-tête ``X-Blunderdb-Export-Report``, le compte en JSON
de ce que le fichier contient, famille par famille. ``POST /v1/exports.plan``
prend le même corps et rend ces comptes avant tout export, avec les
collections vivantes qui partiraient figées et les paquets « recherche » dont
la source perdrait une partie ; il n'écrit rien. ``POST /v1/exports.planIds``
rend une page des identifiants derrière l'un de ces comptes : ``export`` porte
le corps d'``exports.sqlite``, ``family`` la famille, ``offset`` et ``limit``
la page (1000 identifiants au plus).

``"omitProvenance": true`` (``--provenance=false`` en ligne de commande, pour
l'export comme pour le transfert) retire ce qui nomme le match d'origine : les
analyses partent sans joueurs ni coups et décisions de videau joués, aucun
match, tournoi, transcription ni alias ne part, et nommer un match ou un
tournoi est refusé (``invalid``).

Sans provenance, une requête enregistrée ne part jamais telle qu'elle est
écrite : elle part réécrite par l'analyseur de requêtes — seuls les jetons qu'il
a lus voyagent, dans leur forme canonique (``c`` devient ``cube``) — ou elle ne
part pas. La collection vivante part alors figée sur les positions qu'elle
sélectionne à la source, le filtre enregistré reste, et le paquet de recherche
garde ses positions sans sa requête.

Ne part pas la requête qui lit ce qui reste à la source : le match (``pl``,
``op``, ``tn``, ``au``, ``ma``, ``rd:``, ``ml``, ``md``, ``pr``, ``n``, ``i``),
un texte libre (``t"…"``), le coup joué et son temps (``E``, ``tm``, ``mg``,
``dr``, ``dd`` : sans les coups joués, la requête sélectionnerait d'autres
positions à l'arrivée) ou, quand les commentaires ne partent pas, un commentaire
(``co``, ``xco``, ``co:``, ``#tag``). Ne part pas non plus celle qui porte un
jeton inconnu ou ignoré (un second ``m"…"``), ou une valeur hors de la forme
attendue : un mot à la place d'un nombre, un moteur après ``ad:``.

Ne part pas davantage le classement sur une position enregistrée
(``like<n>``) : il nomme une ligne de cette base, qui ne désigne rien à
l'arrivée ; ``like`` seul, sur un plateau
dessiné, ne lit que ce plateau et part. Avec les commentaires, un ``#tag`` ne
part que s'il figure dans un commentaire emporté, et une liste ``id`` n'est
faite que de nombres. La source d'un paquet de recherche ne garde, à tout
export, que ``ids``, ``command``, ``position`` (le plateau dessiné, sans
l'identifiant de la position dont il vient), ``library`` et, avec la
provenance, ``payload``.

Le fichier ne porte ni le ``user`` ni la ``description`` du producteur. Les
commentaires sont du texte libre : ils ne partent que demandés par leur nom
(``"includeComments": true``, ``--comments``). Le nom et la description d'une
collection, comme le nom d'un filtre ou d'un paquet, sont aussi du texte libre
et partent tels quels : n'y écrivez pas ce que l'envoi doit taire.
``export --type matches`` et ``--type mat`` refusent ``--provenance=false`` : un
match est la provenance.

**Importer un dossier ou un corpus** se fait par ``imports.batch``, qui passe
par le même pipeline que ``blunderdb import --type batch`` : mêmes matchs,
mêmes empreintes ``canonical_hash``, un doublon n'est écrit qu'une fois. L'appel
rend aussitôt ``{"importId": …, "files": N}`` et l'import continue en tâche de
fond, le temps qu'il faut. Le lot arrive sous l'une de ces deux formes :

* une **archive** ``.zip`` ou ``.tar`` envoyée en multipart (champ ``file``) ; seuls les
  fichiers importables en sont extraits ; l'archive est bornée par
  ``ImportMaxBodyBytes`` (512 Mio par défaut), son contenu décompressé au
  double ;
* un **chemin local au démon**, ``{"path": "corpus", "recursive": true}``, lu
  dans le répertoire que l'opérateur a ouvert avec ``--import-dir``. Sans cette
  option, tout chemin est refusé (code ``invalid``) ; avec elle, un chemin qui
  sort du répertoire, lien symbolique compris, l'est aussi. Le démon n'authentifie
  personne : nommer un répertoire, c'est laisser tout appelant y lire des
  fichiers de match. C'est la voie des gros corpus, qu'on ne pousse pas par
  HTTP.

Un match déjà en base n'est pas réécrit, mais ses analyses plus profondes que
celles rangées les remplacent ; ``?skip_duplicates=true``, accepté par
``imports.batch`` comme par l'import d'un fichier, l'ignore sans rien en
reprendre que les marques, comme ``--skip-duplicates`` en ligne de commande.

``Idempotency-Key`` est accepté : rejouer l'appel avec la même clé rend le même
``importId`` (en-tête ``Idempotency-Replayed: true``) sans relancer l'import. Pour
un lot reçu en archive, la clé désigne le lot, pas le contenu de l'archive.

Deux limites tiennent à PostgreSQL. L'archive d'un lot est comptée à la taille
logique de ses entrées (trous des archives creuses compris) : une somme qui
déborde, ou des octets écrits au-delà de ce que le lot a réservé, la fait
refuser (400) et efface ce qui avait été écrit. Le rôle de la base doit être
propriétaire des tables, ou détenir ``MAINTAIN`` (PostgreSQL 17) : sinon les
statistiques du premier import d'un tenant ne sont pas calculées, ce que le
serveur journalise une fois par processus (``import statistics skipped``) et
que l'import mesure en plans plus lents jusqu'au passage de l'autovacuum.
Enfin, un ``imports.db`` qui analyse plus de positions déjà présentes et sans
analyse que la table des verrous n'en contient (``max_locks_per_transaction`` ×
``max_connections``, soit environ 6 400 aux réglages par défaut) échoue en bloc
avec une erreur qui le dit (``out of shared memory``, SQLSTATE 53200) : relever
``max_locks_per_transaction`` ou importer en fichiers plus petits.

Chaque fichier refusé porte un ``code`` stable en plus de son texte, dans le
statut comme dans le rapport (l'import d'un fichier le rend en ``import_code``
dans son événement d'erreur) : ``unknown_format``, ``truncated``, ``corrupt``,
``too_large``, ``empty`` ou ``internal``. Un doublon n'est pas une erreur : le
rapport le compte à part. L'import d'un fichier accepte ``?report=deferred`` :
son dernier événement omet alors le rapport, que ``imports.report`` rend à la
demande.

``imports.batch.status`` (``{"importId": …}``) rend l'état (``receiving``,
``running``, ``done``, ``cancelled`` ou ``failed``) et la progression
mesurée par le pipeline : fichiers traités, matchs importés, doublons, fichiers en
erreur, positions, octets lus, débit, durée restante estimée. Les cent premières
erreurs sont listées avec leur fichier, le total est exact. Un lot terminé reste
lisible une heure. ``imports.batch.cancel`` l'arrête : les groupes de fichiers
déjà validés restent dans la base, le groupe en cours est annulé.
``imports.report`` rend, d'après le ``batchId`` du statut, le rapport de fin
d'import. ``imports.files`` (``{"batchId": …}``) rend le journal du lot : pour
chaque fichier, son chemin, sa taille, sa date, son empreinte SHA-256 et le
résultat (``new``, ``duplicate``, ``enriched`` ou ``error``) avec le match
obtenu ou le message. Pour continuer un lot interrompu, ``imports.batch``
accepte ``"resume": <batchId>`` (champ ``resume`` d'un envoi multipart) : les
fichiers déjà journalisés avec le même chemin, la même taille et la même date
sont sautés sans être lus, ceux de même contenu sont lus mais pas analysés.

.. code-block:: bash

   curl -X POST http://127.0.0.1:8080/v1/imports.batch \
        -H 'X-Tenant-ID: 7' -F file=@corpus.zip
   curl -X POST http://127.0.0.1:8080/v1/imports.batch.status \
        -H 'X-Tenant-ID: 7' -H 'Content-Type: application/json' \
        -d '{"importId":"3f9c…"}'

**Copier une collection d'un tenant à l'autre** passe par le client (la lire
sur place, sans copie, est l'affaire de ``across.collectionsList``,
:ref:`headless_tenants_lus`) : le tenant qui donne appelle
``exports.sqlite`` avec ``"wholeLibrary": false`` et ``collectionIDs``,
``includeCollectionPositions`` pour emporter leurs positions, sans leçons, ni
filtres, ni historique Anki (et un filigrane, pour que le receveur sache d'où
vient le fichier) ; le tenant qui reçoit envoie le fichier
à ``imports.db``. Chaque requête porte son propre ``X-Tenant-ID`` ; le proxy
décide qui a le droit de faire l'une et l'autre. À l'import, une collection
rejoint celle du même nom chez le receveur, ou est créée ; ses positions s'y
ajoutent à la suite, sans doublon. Une collection vivante du receveur ne
reçoit aucune position : sa requête fait son contenu. Un paquet Anki se
partage de même, avec ``deckIDs`` : le receveur l'étudie à neuf, ses cartes
toutes nouvelles ; un paquet dont il tient déjà le nom est laissé tel quel,
cartes et calendrier compris, si bien qu'importer deux fois le même fichier ne
change rien. L'import d'une base dans l'application de bureau suit les mêmes
règles.

``imports.db`` relit aussi les matchs avec leurs parties et leurs coups (un
match que le receveur tient déjà, même empreinte, n'est pas recopié), les
tournois (par nom), les brouillons de transcription et les alias, avec les
dates qu'ils portaient dans la source. La requête d'une collection vivante est
renumérotée vers les lignes du receveur, ou figée quand une ligne qu'elle
désigne manque ; arrivée sur une liste manuelle du même nom, elle laisse cette
liste telle quelle et est signalée. La réponse compte chaque famille :
``matches``, ``skippedDuplicates``, ``tournaments``, ``transcriptions``,
``aliases``, ``livingCollectionsFrozen``, ``livingCollectionsOnManual``, et
``unreadable`` quand la base reçue est trop ancienne pour porter une famille.

Le premier événement ``progress`` d'``imports.db`` arrive avant toute écriture
et porte ``total_positions``, le nombre de positions que l'import va traiter ;
chaque événement suivant le répète, de quoi afficher *n / N* et un temps
restant. Le paramètre ``max_positions`` (``/v1/imports.db?max_positions=5000``)
emporte au plus ce nombre de positions, prises parmi les premières du fichier
dans l'ordre de leur identifiant d'origine. Un match, une collection, une leçon
ou un paquet Anki qui touche une position laissée de côté est laissé de côté en
entier, de même qu'une position que plus rien ne tiendrait après l'import ; un
import ultérieur sans plafond apporte donc complet ce qui manquait. L'événement
``done`` compte ce qui a été laissé de côté : ``positions_left_out``,
``matches_left_out``, ``collections_left_out``, ``lessons_left_out``,
``decks_left_out``. Annulé (``imports.cancel``) ou en erreur, l'import n'écrit
aucune ligne : la fusion entière tient dans une transaction.
``imports.dbAnalyze`` reçoit le même fichier et rend, sans rien importer, ce
qu'il apporterait : ``positions`` et ``positionsHeld`` (celles que le tenant
tient déjà), ``matches`` et ``matchesKnown``, ``collections``, ``lessons``,
``decks``, ``sourceVersion`` et ``unreadable`` ; un fichier illisible ou que
l'import refuserait y est refusé (400), comme ``import --type database
--analyze`` en ligne de commande.

.. code-block:: bash

   curl -X POST http://127.0.0.1:8080/v1/exports.sqlite \
        -H 'X-Tenant-ID: 7' -H 'Content-Type: application/json' \
        -d '{"wholeLibrary":false,"collectionIDs":[4],"includeCollectionPositions":true,
             "includeLessons":false,"includeFilterLibrary":false,"includeAnkiHistory":false,
             "watermark":"Club de Lyon"}' -o ouvertures.db
   curl -X POST http://127.0.0.1:8080/v1/imports.dbAnalyze \
        -H 'X-Tenant-ID: 2' -F file=@ouvertures.db
   curl -X POST http://127.0.0.1:8080/v1/imports.db \
        -H 'X-Tenant-ID: 2' -F file=@ouvertures.db

La famille ``training`` tient le journal de l'onglet Entraînement :
``training.save`` ajoute une séance (``exercise``, ``seedSource``, comptes,
``items``) et rend son ``id`` (``Idempotency-Key`` accepté) ;
``training.sessions`` relit les séances, la plus récente d'abord (``exercise``
et ``limit`` facultatifs) ; ``training.numberStats`` agrège les items d'un
exercice par type de nombre ; ``training.missed`` rend les positions ratées,
chacune une fois, la plus récemment ratée d'abord (``exercise``, ``sessionId``
et ``limit`` facultatifs). Un item de Décision porte sa position
(``positionId``), la réponse donnée (``answer``) et son coût en millipoints
(``errorMp``, absent hors délai). Les questions, elles, sont tirées par le
client.

``training.generateBearoff`` et ``training.generateEvaluation`` tirent des
questions des exercices Bearoff et Évaluation, avec leur vérité, pour un client
qui fait travailler quelqu'un devant son propre plateau : rien n'est conservé,
l'horloge et la correction restent au client. Le corps est ``source``
(``"pool"``, les formes canoniques ; ``"board"``, le voisinage de ``position``,
qui est la graine ; ``"library"``, les positions du tenant listées dans
``positionIds``, prises telles quelles, une question chacune), ``count`` (1 par
défaut, au plus 50 pour Bearoff et 10 pour Évaluation, ignoré pour
``"library"`` qui en rend une par identifiant) et ``seed`` (``seed + count - 1`` au plus 2^52). La
question *i* se tire de ``seed + i`` : la même requête et la même ``seed``
rendent les mêmes questions, et la question *i* seule se rejoue avec
``count`` 1 et la ``seed`` qu'elle porte ; ``seed`` à 0 en tire une, rendue dans
chaque question. La réponse est ``{"questions": [...]}``, chaque question
portant ``seed``, ``positionId`` (source ``"library"``), ``generated``,
``refusal`` (une graine hors du domaine est un refus nommé dans la réponse, non
une erreur : ``notBearoff``, ``tooFewCheckers``, ``emptyBoard``, ``noTable``,
``notAGame``, ``notMoneyCubeDecision``, ``notEvaluable``), ``source``,
``plies``, ``position`` et la vérité : ``epc`` pour Bearoff ; ``winChance``
(en pourcent), ``cubeVerdict``, ``cubeAnswer`` (``nd``, ``dt`` ou ``dp``),
``regime``, ``depth`` et ``epc`` pour Évaluation. La source ``"library"`` lit le
tenant (un identifiant inconnu répond 404) ; ``"pool"`` ne lit rien. Bearoff
est un parcours de table de quelques microsecondes, exécuté sur la requête.
Chaque question d'Évaluation, dont la vérité se calcule à 2 plis, est une unité
des travailleurs d'analyse partagés : elle attend son tour de tenant, est
comptée dans le quota d'analyse (qui, une fois épuisé, refuse l'appel en 429,
ou abrège une réponse en cours, qui rend alors moins de questions que
``count``).

La famille ``openingbook`` sert l'exercice Ouverture du panneau Entraînement :
un jet d'ouverture, ou une réponse, à jouer à un score donné, jugé d'après le
livre embarqué dans le binaire, calculé par blunderDB. Ce livre n'appartient à
aucun tenant : tous tirent dans le même et sont jugés contre lui, sans lecture
ni écriture dans la base. ``openingbook.status`` (corps ``{}``) rend le nombre
de lignes du livre (``lines``) et les scores qu'il tient (``scores``, dans
l'ordre de la grille, ``"money"`` pour le jeu à l'argent).
``openingbook.question`` tire une question ; ``roll`` (``"first"``, le coup
d'ouverture, par défaut, ou ``"second"``, la réponse après un coup
d'ouverture à égalité avec le meilleur à ce score), ``scores``, ``openings`` (``"31"``),
``replies`` (``"52"``, pour ``"second"``) et ``seed`` sont facultatifs, une
liste vide laissant tout permis et ``seed`` à 0 tirant depuis l'horloge. Elle
rend ``roll``, ``opening``, ``score``, ``position`` (le plateau à jouer),
``xgid`` et ``candidates`` (le nombre de coups classés par le livre), plus
``openingPlay`` et ``reply`` pour une réponse. Sur un
livre vide, ou une restriction qui ne laisse rien, la réponse est un succès
portant ``{"empty": true}``, non une erreur. ``openingbook.grade`` juge une
réponse : ``opening``, ``score`` et, pour une réponse, ``openingPlay`` et
``reply`` de la question, plus le coup joué (``board``, le plateau laissé, ou
``notation``, ``board`` l'emportant) ; ``openingPlay`` vide juge le coup
d'ouverture. Sans ``board`` ni ``notation`` (hors délai),
le verdict se réduit à la correction. Il porte ``legal``, ``notation``,
``played`` (l'indice dans ``ranked``, -1 si le livre ne classe pas ce coup),
``right`` (le coup est à égalité avec le meilleur), ``ranked`` (chaque
candidat contre le meilleur), ``signature`` et ``games`` (réglages et nombre de
parties du rollout). Une ligne que le livre ne contient pas répond 400. Le client
journalise la séance par ``training.save`` comme les autres exercices, avec
``exercise`` égal à ``opening``.

``gammonnet.evaluate`` évalue une position nue (``position`` ou ``xgid``), sans
rien lire ni écrire dans le tenant : avec dés, les meilleurs coups
(``candidates``, 5 par défaut, au plus 20), ou les seuls coups de ``moves``
(au plus 20), classés entre eux ; sans dés, la décision de videau.
Le niveau se donne par ``level`` (``0-ply``, ``1-ply`` par défaut, ``2-ply``) ou par
``ply``, de 0 à 2. La réponse porte ``decision``, ``depth`` et les coups (``moves``)
ou le videau (``cube``) ; ``builtInMet`` y est vrai quand le score est valorisé avec
Kazaross-XG2 alors que la table courante du tenant en est une autre.

``gammonnet.rolls`` donne les 21 jets d'une position nue (``position`` ou
``xgid``) dont le joueur au trait n'a pas lancé : pour chaque jet, le meilleur
coup, l'équité et, si le joueur a accès au videau, le marché perdu — comme la
commande :ref:`rolls <cli_rolls>`. Avec ``dice`` (deux dés) et ``move`` (un coup
légal, vide pour une danse), la position est d'abord jouée et la réponse porte
sur les jets de l'adversaire. ``ply`` va de 0 à 2 (2 par défaut). Rien n'est lu
dans le tenant hors l'identité de sa table d'équités, rien n'y est écrit.

Le démon ne précalcule pas en fond les réponses d'une carte des jets, comme le
fait l'application de bureau : chaque carte est une requête, calculée sur les
workers d'analyse partagés et imputée au quota du tenant qui la demande. Un
calcul en fond survivrait à la requête, sans calcul affiché auquel céder ses
cœurs, et consommerait le quota d'un tenant pour des cartes qu'il n'a pas
demandées. Le client qui veut descendre vite demande lui-même les cartes
suivantes, ``ply`` 0 ou 1 d'abord : le cache des cartes du tenant les sert
ensuite, et une carte plus profonde reprend à la dernière profondeur connue.

``gammonnet.scoreMap`` donne la meilleure décision d'une position nue
(``position`` ou ``xgid``) à chaque score d'un match de ``matchLength`` points
(impair, de 3 à 15, 9 par défaut) : avec dés, par case, le meilleur coup, son
équité, le deuxième coup et l'écart ; sans dés, le verdict de videau de
``gammonnet.cubeMatrix`` — comme la commande :ref:`scoremap <cli_scoremap>`.
Le videau de la position est gardé ; une case où il ne peut pas se trouver est
refusée (``refused``, avec sa raison). Avec dés, une case à 1-away contre plus
est la partie Crawford (``crawford`` vaut ``true``) ; une case de videau reste
post-Crawford. ``ply`` va de 0 à 2 (2 par défaut).

``gammonnet.cubeMatrix`` donne ce verdict sans dés, à chaque score d'un match de
``matchLength`` points (7 par défaut) ; son ``ply`` vaut **0** par défaut. Dans ces deux
grilles, ``searched`` vaut ``true`` sur une sortie de pions courte dont la valeur vient d'une
recherche et non de la table exacte de sortie (voir :ref:`cubematrix
<cli_cubematrix>`). Les trois cartes portent aussi ``builtInMet``.

La famille ``anki`` gagne six méthodes qui étendent le planificateur à
répétition espacée (FSRS) : ``anki.reviewLog`` (journal de chaque révision —
notation et résultat FSRS — pour les statistiques de rétention et un
historique fidèle), ``anki.forecast`` (projection du nombre de cartes dues sur
les prochains jours, cartes en retard comprises), ``anki.suspendCard`` /
``anki.buryCard`` / ``anki.removeCard`` (retirer une carte de la file de
révision temporairement ou définitivement) et ``anki.retention`` (taux de
réussite mesuré sur les révisions d'un paquet, lu en regard de la cible que son
propriétaire a fixée).

``anki.undoReview`` (``cardId``) annule la dernière révision d'une carte : la
carte retrouve exactement son état d'avant cette note (échéance, intervalle,
stabilité, difficulté, compteurs), la note quitte le journal, et la réponse est
la carte restaurée, avec sa position. Rappelée, elle remonte d'une note de
plus. Sans révision à annuler — carte jamais notée, toutes ses notes déjà
annulées, ou note enregistrée avant le schéma 2.42.0 —, elle refuse par un
``409`` dont le message contient « the card has no review to undo » ; une carte
d'un autre tenant est un ``404``. Comme ``anki.reviewCard``, elle accepte un
``Idempotency-Key`` : rejouée, elle n'annule pas une note de trop.

.. note::

   ``anki.retention`` remplace ``anki.optimizeParams``, qui ajustait la cible
   vers le taux observé et pouvait l'écrire. La cible de rétention est un
   **choix** sur le compromis charge/qualité, le taux mesuré en est le
   **résultat**, et asservir l'un à l'autre est le mécanisme que les auteurs de
   FSRS écartent. La méthode mesure, sans jamais écrire.

La famille ``stats`` fournit ``stats.playerTable``, qui renvoie une ligne de
statistiques par joueur (matchs, victoires/défaites, décisions comptées, PR
global / pions / videau, Snowie Error Rate, erreurs, blunders et chance) sur
les matchs retenus par le filtre transmis. Comme dans l'interface graphique, ce
tableau n'honore du filtre que la période, les tournois et la longueur des
matchs : la sélection d'un joueur et le type de décision sont ignorés, puisque
le tableau porte sur tous les joueurs et ventile déjà pions et videau en
colonnes distinctes. Le champ ``luck_known`` indique si la chance a été mesurée
pour ce joueur ; ``luck_rate_mp`` ne doit pas être lu quand il vaut ``false``,
une chance inconnue n'étant pas une chance nulle.

``stats.report`` rend dans le champ ``html`` le rapport HTML autonome du filtre
transmis (``filter``), celui de l'interface graphique et de ``blunderdb stats
report`` ; ``language`` choisit sa langue (anglais par défaut).

Le filtre transmis aux méthodes ``stats`` accepte, à côté de ``PlayerName``, un
champ ``PlayerAliases`` : les autres orthographes sous lesquelles la même
personne a signé. Le nom d'un joueur étant saisi à la main dans chaque fichier,
une même personne apparaît couramment sous plusieurs graphies, et un filtre qui
n'en retient qu'une calcule sur une partie des matchs sans que rien n'ait l'air
anormal. Le champ est purement additif : les décisions de n'importe lequel des
noms sont retenues. Fusionner les noms en base (``MergePlayers``) est l'autre
réponse, à réserver aux bases qu'on n'a pas reçues de quelqu'un d'autre —
elle réécrit les matchs de tout le monde.

Deux méthodes complètent la parité avec l'interface graphique :
``stats.tournamentBadges`` renvoie, pour chaque tournoi de la base, l'indicateur
affiché sur sa vignette (PR du joueur de référence), et ``matches.findByHash``
indique si un match donné est déjà présent, à partir des deux empreintes de
détection de doublon — de quoi éviter un import redondant avant de l'engager.
``matches.duplicates`` liste les paires de matchs que les dés disent
identiques — mêmes dés sous d'autres noms, ou version tronquée puis complétée —
comme ``repair --duplicates``, sans rien fusionner ; une paire aux mêmes dés
porte ses ``pairings``, les alias à passer à ``players.alias.set`` pour chaque
lecture de qui est qui.

Les autres graphies d'un joueur ou d'un événement se gèrent par
``players.alias.list``, ``players.alias.set`` (``{"alias": …, "canonical": …}``),
``players.alias.remove`` (``{"alias": …}``, renvoie ``removed``) et
``players.alias.suggest`` (les noms qui ne diffèrent que par la casse, les
accents, la ponctuation ou l'ordre des mots, sans rien enregistrer) ; les mêmes
sous ``events.alias.*`` pour les événements. ``matches.mergePlayers`` crée ces
alias plutôt que de réécrire les matchs. Un import enregistre le nom canonique
(les empreintes gardent les noms du fichier), et ``stats.compute``,
``stats.playerTable``, ``stats.playerNames`` et la recherche par joueur lisent
toutes les graphies comme une seule personne.
``players.main.get`` renvoie le joueur principal, ``players.main.plan``
(``{"name": …}``) les matchs que sa désignation inverserait (``swap``) et ceux
qu'elle laisserait (``refused``), ``players.main.set`` le désigne et les inverse
en une transaction, ``players.main.clear`` le retire sans rien inverser ; un
import ultérieur le place en joueur 1. ``players.matchIds`` renvoie les matchs
d'un joueur sous toutes ses graphies.

Le champ ``winner`` d'une partie, reçu par ``matches.createGame`` et renvoyé par
``matches.games``, a un seul codage : ``1`` pour le joueur 1, ``-1`` pour le
joueur 2, ``0`` pour une partie inachevée. Un client qui envoie encore ``0``,
``1`` ou ``-1`` au sens de gnubg (``0`` pour le joueur 1, ``1`` pour le
joueur 2) inscrit le gagnant inverse.

``analyses.repair`` recalcule les colonnes dénormalisées d'une analyse (dont
``cube_error``) à partir de son analyse complète, et renvoie le nombre de
lignes **réellement** corrigées. Ces colonnes ne sont qu'une projection : une
erreur de projection se répare donc sans réimporter les fichiers source.
L'opération est explicite et n'est jamais déclenchée toute seule — ni à
l'ouverture d'une base, ni par une migration, le schéma n'étant pas en cause.
Une analyse illisible est laissée telle quelle plutôt que remise à zéro. Le cas
d'usage connu : les non-doubles étiquetés « Double No » par gnuBG, dont la
lecture était fautive avant la version 0.33.0 et qui portaient l'erreur d'un
double qui n'a jamais eu lieu.

La famille ``met`` gère les tables d'équité de match du tenant :
``met.list`` les liste ; ``met.import`` en enregistre une depuis un fichier XML
de gnuBG, en texte (``source``, déjà décodé : un fichier déclaré ISO-8859-1 y
est relu octet par octet) ou en octets bruts (``source_base64``, à préférer
pour tout fichier qui n'est pas en UTF-8) ; ``name`` sert quand le fichier n'en
nomme aucune. Une table dont les valeurs sont déjà là est rendue telle quelle,
avec ``already_held`` à vrai. Seuls UTF-8, US-ASCII et ISO-8859-1 sont lus ;
tout autre encodage est refusé avec un message qui le nomme ; ``met.setCurrent``
(``{"id": 0}``) rend courante la table intégrée Kazaross-XG2, la seule avec laquelle
Grebe valorise un score : tout autre identifiant répond 400, et un tenant dont la table
courante est déjà une autre la garde jusque-là ; ``met.ofAnalysis``
(``{"position_id": N}``) rend la table dont l'analyse de la position a été
valorisée, la table courante et ``different``, vrai quand une analyse de match
a été valorisée avec une autre table que la courante — elle est alors écartée
des comparaisons.

La :ref:`corbeille <corbeille>` a sa famille ``trash``.
``trash.deletePosition``, ``trash.deleteCollection``, ``trash.deleteComment``
et ``trash.deleteMatch`` suppriment en gardant de quoi restaurer, et rendent
l'``id`` de l'entrée de corbeille ; ``positions.delete``, ``matches.delete`` et
les autres suppressions restent définitives. ``trash.list`` (``kind``, ``limit``, ``offset``) et
``trash.count`` la lisent, ``trash.restore`` (``{"id": N}``) remet une entrée
en place et rend l'``id`` de ce qui revient, avec ``warnings`` : ce qu'une
restauration réussie n'a pas pu remettre, chacun avec un ``code`` stable
(``direction_slot_taken``, ``direction_slot_gone``, ``tournament_gone``) et un
``message`` en anglais. ``trash.discard`` en efface une, et
``trash.empty`` efface les entrées plus anciennes que ``olderThanDays`` jours
(``0`` vide tout) et rend leur nombre (``purged``).

La famille ``changeset`` synchronise deux bibliothèques par leur journal.
``changeset.export`` (``cursor``, ``limit``) rend une page : ``records``, le
``cursor`` à redonner tel quel, et ``more`` tant que l'échange n'est pas fini ;
une page ne sépare jamais un objet de ce à quoi il renvoie. Un curseur vide
repart du début. Une réponse ``410`` dit que ce journal ne peut pas continuer
depuis ce curseur (sauvegarde restaurée ailleurs, curseur pris avant
l'ajout d'une famille au journal) : repartez d'un curseur vide,
l'import absorbe la répétition. ``changeset.import`` (``records``) fusionne, la
dernière écriture gagnant, et rend le rapport : ``added``, ``modified``,
``removed``, ``older``, ``conflicts``, et ``missing`` pour une référence qui
n'a pas pu être placée. Une note écrasée par l'import reste dans la corbeille.
Le journal porte les positions (avec leur analyse), les matchs, les collections,
les notes, les leçons, les transcriptions, les tournois et les paquets Anki avec
leurs cartes et leur planning. Un tournoi voyage avec son en-tête, sa note et ses
dates ; le rattachement d'un match à un tournoi et sa place dans la liste restent
propres à chaque bibliothèque. Les familles sans corbeille (leçons, transcriptions,
tournois, paquets, cartes) s'effacent quand un pair les met en corbeille.
À égalité de date, chaque famille fusionne les deux contenus de la même façon des deux côtés
et n'efface rien que l'autre garde : la note ou la description qui manque d'un côté
est reprise, deux notes sont gardées ensemble, la révision la plus avancée l'emporte.
``skipped``, dans la page exportée, compte les objets du journal dont le contenu n'a pas pu être lu ;
une collection dont la requête désigne des lignes par leur numéro (``id12``, ``ma3``) ne voyage pas.

**Serveur de synchronisation.** L'onglet *Synchronisation* des paramètres
(voir :ref:`synchronisation_distante`) tient la bibliothèque ouverte au même
état qu'un serveur distant, quel qu'il soit, pourvu qu'il réponde aux deux
mêmes appels que ``blunderdb serve``, sous l'adresse que l'utilisateur colle
(son ``<base>`` peut porter un préfixe, par exemple ``https://hôte/api``) :

* ``POST <base>/v1/changeset.export`` avec ``{"cursor": {…}, "limit": N}`` rend
  ``200`` et ``{"cursor": {…}, "more": bool, "records": […]}``. Le curseur est
  opaque, ``{}`` repart du début ; ``limit`` ne dépasse pas 1000 (l'application
  en demande 500). Un enregistrement est ``{"seq", "uuid", "family", "op",
  "changed_at", "payload"?}``. Le serveur doit pouvoir rendre un curseur qu'il a
  émis, et répondre ``410`` quand il ne peut plus en reprendre un. Un serveur
  qui ne veut pas porter un enregistrement trop gros rend une page vide dont le
  curseur le dépasse et qui le nomme : ``"skipped": [{"family", "uuid",
  "size"}]``. Sans cela, une page d'un seul enregistrement est servie quelle
  que soit sa taille.
* ``POST <base>/v1/changeset.import`` avec ``{"records": […]}`` (au plus 500
  enregistrements, ceux d'un ``changeset.export``) fusionne, la dernière
  écriture gagnant, et rend ``200`` et le rapport (``applied``, ``added``,
  ``modified``, ``removed``, ``older``, ``conflicts``, ``missing``,
  ``unsupported``). Un enregistrement répété ne change rien.
* Chaque requête porte ``Authorization: Bearer <jeton>`` et
  ``Content-Type: application/json``. Le jeton ne figure jamais dans l'adresse.
  ``401`` ou ``403`` : jeton refusé ; ``413`` avec le code ``payload_too_large``
  ou ``record_too_large`` : envoi trop gros pour le serveur (tout autre ``413``,
  d'un mandataire par exemple, arrête le passage sans rien enjamber) ; ``400``
  de code ``invalid_body`` : corps coupé ou trop lent ; ``429`` : débit
  atteint ; ``410`` sur l'export : curseur périmé ; tout autre échec porte
  l'enveloppe ``{"error": {"code", "message"}}`` des appels ci-dessus.

L'application envoie d'abord, puis reçoit, une page à la fois. Elle garde deux
curseurs par serveur et par bibliothèque : celui du journal local (ce que le
serveur a déjà) et celui du serveur (ce qui est déjà fusionné ici), chacun
avancé une fois sa page réglée. Un curseur refusé par un journal (``410``, ou
périmé en local) repart du début, l'import absorbant la répétition. Les
enregistrements reçus reviennent à l'envoi suivant, que le serveur absorbe de
la même façon.

Sur ``413 payload_too_large`` ou une coupure en cours d'envoi, l'application
divise la page par deux jusqu'à un enregistrement. Un enregistrement seul que
le serveur refuse pour sa taille (code explicite), ou qui ne passe pas, est mis
de côté : il est conservé avec son type et son identifiant dans l'état de
synchronisation, retenté à chaque passage et listé dans l'écran de
synchronisation. De même pour un enregistrement que le serveur déclare enjambé
à l'export. Le serveur doit donc lire un corps lentement envoyé : le délai de
lecture se renouvelle tant que l'envoi progresse.

Trois marques s'ajoutent à une position : ``changeset.export`` les emporte toutes
les trois, l'export et le transfert le dessin et le lien d'origine, sans le libellé.
``positions.drawing`` et ``positions.setDrawing`` (``{"id": N, "marks": […]}``)
lisent et remplacent son dessin : des flèches et des cases, 40 au plus ; une liste
vide l'efface. ``positions.setDerivedFrom`` (``{"id": N, "derivedFrom": {"fromId":
<origine>, "move": "13/7"}}``, ``null`` pour effacer) la déclare variante d'une
autre position ; ``positions.derivedFrom`` lit ce lien et ``positions.variants``
la liste de ses variantes. Une boucle ou une origine absente est refusée.
``positions.publicId`` et ``positions.setPublicId`` lisent et posent un libellé
que blunderDB conserve sans jamais l'interpréter.

``positions.sourceMoverSide`` et ``positions.setSourceMoverSide`` (``{"id": N,
"side": "top"}``, ``"bottom"``, ``""`` pour effacer) lisent et posent le côté où
le logiciel source dessinait le joueur au trait d'une position collée : une
propriété d'affichage, hors de l'empreinte, que ni l'export ni le journal
n'emportent.

``gammonnet.analyzeMissing`` déclenche le rattrapage des analyses du tenant
courant : écrire une analyse pour chaque position qui n'en a aucune
(`ADR-0013 <https://github.com/kevung/blunderDB/blob/main/docs/adr/0013-evaluations-fill-gaps-an-imported-analysis-is-never-overwritten.md>`__,
`ADR-0015 <https://github.com/kevung/blunderDB/blob/main/docs/adr/0015-blunderdb-serve-operates-on-a-library-it-does-not-expose-an-evaluator.md>`__).
C'est une opération de **bibliothèque** — elle lit et écrit des
positions et des analyses stockées. La réponse est un flux NDJSON (``started``, ``progress``, puis
``done`` ou ``error``/``cancelled``), sur le même modèle que les points
d'accès d'import ; ``gammonnet.analyzeMissing.cancel`` (avec le ``job_id`` reçu
dans l'évènement ``started``) annule un rattrapage en cours et sert
indifféremment pour un rattrapage ou une réanalyse (ci-dessous). C'est la même
opération que le déclenchement automatique après import et le geste explicite
de l'interface graphique, et que la sous-commande ``blunderdb analyze`` (voir
:ref:`cli`) — trois formes, une seule logique.

``gammonnet.sweepStale`` est le pendant de ``analyzeMissing`` pour la
réanalyse plutôt que le comblement : chaque position dont l'analyse est
entièrement issue du moteur demandé mais périmée — une version de moteur plus
ancienne que celle en cours d'exécution, ou un niveau différent de celui
demandé — est réévaluée à ce niveau. Le prédicat de péremption
est partagé avec le même lot de l'interface graphique et de
``blunderdb analyze --stale`` (aucune duplication de la logique entre les
trois modes) ; une position portant une analyse XG, GNUbg ou BGBlitz n'est
jamais touchée — la protection
d'`ADR-0013 <https://github.com/kevung/blunderDB/blob/main/docs/adr/0013-evaluations-fill-gaps-an-imported-analysis-is-never-overwritten.md>`__
reste inconditionnelle. Même forme NDJSON qu'``analyzeMissing``, et
l'évènement final de chacune des deux routes porte la répartition
``evaluated``/``refused``/``failed`` : une position que le moteur refuse
d'évaluer (un match presque joué) compte comme ``refused``, pas ``failed`` — elle
n'est jamais retentée en vain sur la passe suivante, contrairement à une
position réellement en échec.

L'évènement final compte aussi, parmi les ``evaluated``, celles dont le score a été
valorisé avec Kazaross-XG2 alors que la table courante du tenant en est une autre
(``builtInMet``) ; ``builtInMetNotice`` dit alors qu'elles sont hors des statistiques,
avec leur match, et comment les y ramener : ``met.setCurrent`` à 0, puis
``analyzeMissing`` avec ``"cover": "other"``. Parmi les ``refused``, ``refusedRange``
compte les matchs presque joués. ``recourse``, ``refusedBeaver`` et ``refusedTable``
restent dans la réponse et valent toujours 0.

``noMove`` compte à part les jets sans coup légal, où il n'y a rien à analyser.

``gammonnet.analyzeMissing`` et ``gammonnet.sweepStale`` acceptent une portée, une
seule à la fois : ``matches``, ``tournaments`` ou ``positions`` (listes
d'identifiants), ou ``query``, une recherche. Tout le tenant se demande par
``"library": true`` ; un corps qui ne nomme rien, une liste ou une
recherche vide, un champ inconnu répondent ``invalid``, un match ou un tournoi absent ``not_found``.
``"cover": "other"`` ajoute à ``analyzeMissing`` les positions qu'une autre source a
analysées et que le moteur n'a pas : son analyse s'ajoute à la leur, qui garde la première
place, sauf devant le moteur des versions précédentes, où Grebe passe en premier. Une position dont
l'analyse mêle plusieurs moteurs sans dire ce que chacun a dit reste telle quelle,
comptée dans ``refused`` et ``refusedMixed``. L'évènement
final compte dans ``errors`` et liste dans ``errorIds`` les positions évaluées où
une décision jouée coûte au moins le seuil *Erreur* du tenant. ``failedReason`` donne la
raison du dernier échec.

Les routes ``gammonnet.*`` gardent leur nom et sont jouées par Grebe, le seul moteur.
Elles acceptent ``engine`` (``Grebe``) ; un autre moteur répond 400, comme un
``pruneK`` non nul, l'élagage propre à l'ancien moteur ; absent ou à 0, ``pruneK`` est sans effet. Le niveau se donne par ``level`` (``1-ply``, Quick ;
``2-ply``, Smart) ou par ``ply``, seul reconnu par les cartes. ``analyzeMissing`` et ``sweepStale`` acceptent
1 et 2 (2 par défaut) et refusent en 400 le 0-ply, réponse instantanée qui n'est jamais
enregistrée ; ``evaluate``, ``compare`` et les cartes acceptent 0, 1 et 2. Un niveau que
Grebe n'a pas répond 400. ``sweepStale`` ne réanalyse que les entrées de Grebe ;
celles du moteur des versions précédentes restent telles quelles.
``evaluate`` répond 400 à une position que Grebe refuse (un match presque joué, un
score à plus de 64 points).

``gammonnet.compare`` compare Grebe aux analyses importées du tenant, sans rien
écrire, comme ``blunderdb analyze --compare`` (voir :ref:`analyze --compare <analyze_compare>`). Sans
``level`` ni ``ply``, elle se fait en **2-ply** ; sans ``limit``, elle parcourt toute la
bibliothèque, ce qui est long et s'impute au quota d'analyse du tenant. La réponse porte
``engine``, ``level``, les comptes d'accord, le coût des désaccords et, dans
``worst``, la réponse importée (``stored``), le moteur qui l'a écrite (``engine``) et
celle de Grebe (``computed``). ``gathered`` est le nombre de positions réunies, et
``quotaExceeded`` est vrai quand le quota s'est épuisé avant la dernière.

``rollout.position`` joue une position de la bibliothèque (``positionId``) par
un :ref:`rollout <cli_rollout>` et rend, pour chaque candidat, l'équité, son
intervalle à 95 % et la JSD ; ``rollout`` porte les réglages (``fast``,
``standard`` ou ``standard,ply=1``…), ``engine`` le moteur qui joue les parties
(``Grebe``, le seul), ``store`` enregistre le rollout terminé
comme une seconde analyse, à côté de celle que porte la position, qu'il ne
remplace jamais. Une position nue (un XGID) est refusée : le démon opère sur une
bibliothèque. ``rollout.filter`` est la forme en lot de
``blunderdb analyze --rollout`` : les positions que choisit ``query`` (le
langage de la recherche) et qui ne portent pas encore de rollout aux mêmes
réglages sont jouées l'une après l'autre et enregistrées au fil de l'eau, en
flux NDJSON (``started``, ``progress`` après chaque série de parties, puis
``done``, ``cancelled`` ou ``quota_exceeded``) ; ``rollout.filter.cancel`` l'annule avec son
``job_id``. Un tenant ne mène qu'un lot à la fois, rollout ou analyse.
``rollout.list`` lit les rollouts enregistrés d'une position.

Corrélation et métriques métier
--------------------------------

Chaque requête reçoit un identifiant de corrélation : celui que le client (ou
un reverse-proxy) envoie dans l'en-tête ``X-Request-Id``, sinon un
identifiant généré, dans les deux cas renvoyé sur la même en-tête de la
réponse et ajouté à la ligne de journal de fin de requête (champ
``request_id``). Un ``traceparent`` (`W3C Trace Context
<https://www.w3.org/TR/trace-context/>`__) éventuellement présent est relayé
tel quel dans cette même ligne de journal — le démon ne l'analyse ni ne le
valide, il n'embarque aucune bibliothèque de traçage : c'est un pont pour
corréler ces journaux avec un pipeline de traçage qui tournerait en amont,
rien de plus.

Au-delà du volume de requêtes et de leur latence, ``/metrics`` publie des
jauges sur le travail en vol, invisible autrement à un import ou un lot
d'analyse bloqué (une seule requête très longue, pas beaucoup de requêtes) :

* ``blunderdb_imports_inflight`` — imports en cours, tous tenants confondus ;
* ``blunderdb_import_spool_bytes`` — octets actuellement réservés sur le
  quota de spool d'import (voir ``--rate-limit-*`` plus haut pour le
  pendant requêtes/seconde) ;
* ``blunderdb_gammonnet_sweep_inflight`` — rattrapages d'analyses en cours,
  tous tenants confondus ;
* ``blunderdb_database_size_bytes`` — taille du fichier SQLite principal, ou
  ``pg_database_size`` sous PostgreSQL (base entière, pas par tenant, comme
  les jauges de pool de connexions ci-dessous) ; absente tant qu'aucune
  mesure n'a encore été publiée.

Un profil mémoire ou CPU du processus est accessible en démarrant avec
``--pprof-addr <hôte:port>`` (``net/http/pprof``) : désactivé par défaut, et
volontairement sur une adresse séparée de ``--addr`` puisque ces points
d'accès n'ont aucune notion de tenant.

.. _headless_docker:

Compression des flux
---------------------

Les listes NDJSON répètent les mêmes noms de champs à chaque ligne. Le démon
les compresse quand le client l'accepte : envoyez ``Accept-Encoding: gzip`` et
la réponse revient en ``Content-Encoding: gzip``. Mesuré sur une liste de
matchs : **13,5 %** de la taille d'origine sur mille lignes, 14,6 % sur cent.

La compression ne change rien au caractère incrémental du flux — chaque
enregistrement est poussé au client comme avant, il est seulement compressé en
chemin. Elle ne s'applique qu'aux réponses NDJSON, JSON et texte : un export de
base ou un conteneur ``.dbx`` est déjà compressé, le regzipper ne ferait que le
grossir. ``Accept-Encoding: gzip;q=0`` la refuse explicitement.

Un seul tenant sur SQLite
--------------------------

Le backend SQLite n'a **pas** de colonne de tenant : toutes les données y sont
dans les mêmes tables, sans cloison. Le démon refuse donc, sur ce backend, tout
``X-Tenant-ID`` autre que ``1`` — accepter les autres reviendrait à servir à
chacun les lignes de tous derrière un en-tête qui prétend le contraire. Un
déploiement qui a réellement plusieurs tenants a besoin du backend PostgreSQL.

.. _headless_tenants_lus:

Lire plusieurs tenants
----------------------

Un coach qui lit les matchs de ses élèves, un club qui partage une bibliothèque :
la relation entre ces comptes vit chez l'hôte qui les authentifie, jamais dans le
démon. Le proxy l'exprime par l'en-tête ``X-Read-Tenants``, une liste de tenants
séparés par des virgules (``X-Read-Tenants: 2, 3``), qu'il pose à côté de
``X-Tenant-ID``. Le démon lui fait confiance comme à ``X-Tenant-ID`` et
n'autorise rien lui-même
(`ADR-0063 <https://github.com/kevung/blunderDB/blob/main/docs/adr/0063-une-lecture-peut-porter-sur-les-tenants-que-le-proxy-liste.md>`__).

La fonction est **désactivée par défaut**, et désactivée veut dire refusée : tant
que le démon n'est pas lancé avec ``--read-tenants`` (ou
``BLUNDERDB_READ_TENANTS=true`` ; ``Config.TrustReadTenants`` pour un hôte qui
embarque le moteur), toute requête qui porte un ``X-Read-Tenants`` non vide est
refusée (``400``), quelle que soit la route. Ne l'activer qu'une fois le proxy
configuré pour retirer toute valeur envoyée par le client et poser lui-même la
liste.

Seules les lectures ``/v1/across.*`` regardent cet en-tête. Sur toute la
liste : ``across.searchFind``, ``across.matchesList``, ``across.statsCompute`` et
``across.playerTable`` ; elles lisent ``X-Tenant-ID`` d'abord, puis chaque tenant
listé dans l'ordre de l'en-tête, 64 tenants distincts au plus en tout. Sur un
tenant de la liste, nommé avec l'id : ``across.matchesGet``,
``across.matchMovePositions`` (les positions d'un match, coup par coup, par
pages ``limit`` / ``offset``) et
``across.analysesLoadByIds`` ; un tenant absent de la liste y est refusé. Chaque
résultat porte son tenant d'origine (``"tenant": "2"``), car un id n'est unique
que dans son tenant ; une position porte aussi son hachage Zobrist
(``"zobrist"``), qui désigne le même plateau dans tous les tenants. ``limit``
s'applique à chaque tenant ; 0 vaut 1000, et davantage est refusé. Dans un flux
NDJSON, une erreur sur un tenant tardif arrive en dernière ligne, après les
résultats des tenants déjà lus : le flux entier est alors en échec.

.. code-block:: bash

   curl -s http://127.0.0.1:8080/v1/across.matchesList \
     -H 'Content-Type: application/json' \
     -H 'X-Tenant-ID: 1' -H 'X-Read-Tenants: 2, 3' -d '{"limit":20}'

Toute écriture reste dans ``X-Tenant-ID`` : aucune route hors ``across.*`` ne
lit ``X-Read-Tenants``, et la seule de cette famille qui écrit,
``across.transferPull`` (:ref:`mode_headless_transfert`), écrit chez
``X-Tenant-ID``. Sans l'en-tête, une lecture ``across.*`` ne porte que sur
``X-Tenant-ID``. Un en-tête mal formé (un nom, un élément vide, plus de 64
tenants) ou envoyé sur plusieurs lignes refuse la requête entière, quelle que
soit la route. Sur SQLite, qui n'a qu'un tenant, la liste ne peut contenir que
``1`` : l'en-tête n'y élargit rien. Ces routes sont propres au serveur : le
bureau et ``call`` n'ont qu'un tenant.

Une requête ``across.*`` coûte jusqu'à 64 lectures au stockage, mais la limite
de débit (``--rate-limit-rps``) ne la compte qu'une fois, pour ``X-Tenant-ID`` :
dimensionner la base et cette limite en conséquence, ou faire borner la liste par
le proxy. Le journal d'accès d'une route ``across.*`` porte la liste reçue
(champ ``read_tenants``). L'en-tête ne figure pas parmi les en-têtes CORS
autorisés : seul le proxy l'écrit, jamais un navigateur.

Cinq lectures servent le club et le coach, sur la même liste
(`ADR-0065 <https://github.com/kevung/blunderDB/blob/main/docs/adr/0065-club-et-coach-lisent-a-travers-les-tenants-et-n-ecrivent-que-chez-soi.md>`__) :

- **commentaires du coach** : le coach range chez lui la position d'un élève
  (``positions.save`` sous son propre ``X-Tenant-ID``, même hachage) et la
  commente (``comments.add``) ; rien n'est écrit chez l'élève.
  ``across.commentsByZobrist`` (``{"zobrists": [...]}``, 1000 hachages au plus)
  rend les commentaires que chaque tenant lu a écrits sur ces plateaux, chacun
  avec son tenant, l'id de la position chez lui et son origine ;
- **ailleurs** : ``across.positionElsewhere`` (``{"zobrist": H}`` ou
  ``{"position": {...}}``, ``neighbours``, ``maxDistance``) rend, pour chaque
  tenant lu autre que ``X-Tenant-ID``, ce qu'il sait de ce plateau : l'id de
  sa copie, son analyse, ses commentaires, les matchs où il a été joué et ses
  plateaux voisins. Les coups sont jugés avec les seuils de ``X-Tenant-ID`` ;
  une analyse faite avec une autre table d'équité est signalée
  (``otherMet``). ``blunderdb elsewhere`` fait la même lecture sur des
  fichiers ;
  ``across.objectElsewhere`` (``{"kind": "match", "id": N}``, ou
  ``tournament``, ``collection``, ``lesson``, ``deck``) dit si chacun de ces tenants
  contient cet objet de ``X-Tenant-ID``, sous la clé où une copie le
  fusionnerait (empreinte du match, nom sinon), avec son id et ce qu'il
  contient ;
- **bibliothèque partagée** : ``across.collectionsList`` liste les collections
  des tenants lus, ``across.collectionPositions`` (``tenant``,
  ``collectionId``) les positions de l'une d'elles, chacune avec son hachage. La
  bibliothèque est lue sur place, jamais copiée : partager une collection par
  fichier (export puis import) en donne au contraire une copie au receveur ;
- **classement de club** : ``across.clubRanking`` fusionne les tables de joueurs
  des tenants lus en un seul classement, meilleur PR d'abord, sur le filtre de
  statistiques donné (``filter.DateFrom`` et ``filter.DateTo`` pour une
  période). Chaque ligne porte son tenant ; un nom n'est jamais fusionné d'un
  tenant à l'autre. ``players`` (paires ``tenant``, ``name``) ne garde que ces
  joueurs, ``minDecisions`` écarte ceux qui ont moins de décisions comptées ; à
  PR égal, le rang est partagé, et une ligne sans décision comptée a le rang 0.
  ``filter.TournamentIDs`` y est refusé (``400``) : un id de tournoi ne vaut
  que dans son tenant. La réponse est une page (``limit``, 100 par défaut, 1000
  au plus ; ``offset``) avec ``total``, le nombre de lignes du classement
  entier. Ce n'est pas le classement de saison des tournois dirigés.

.. _mode_headless_transfert:

Tirer une copie d'un tenant lu
------------------------------

``across.transferPull`` copie une partie d'un tenant de la liste
``X-Read-Tenants`` dans ``X-Tenant-ID`` : c'est la commande ``transfer`` de la
ligne de commande (:ref:`cli_transfer`), entre deux tenants. Le corps nomme le
tenant source (``tenant``, qui doit figurer dans la liste) et, sous
``export``, la sélection, avec les clés du corps de ``exports.sqlite``
(``includeMatches``, ``collectionIDs``…) ; sans ``export``, tout le tenant est
copié. La copie se fusionne comme l'import d'une base ``.db`` : une position
déjà présente est reconnue à son hachage, un match, une collection ou une leçon
déjà présents ne sont pas dupliqués, si bien que tirer de 2 vers 1 puis de 1
vers 2 ne crée aucun doublon. La réponse compte ce qui a été lu (``exported``)
et ce que le tenant en a pris (``imported``). Les positions suivent les règles
de ``transfer`` : dès qu'une liste d'IDs est donnée, seules partent celles
qu'atteignent les familles retenues ; une collection part avec ses membres ; un
match nommé emporte la fiche de son tournoi, pas ses autres matchs. Sous
``export``, ``positionIDs`` (liste d'IDs) ou ``search`` (requête de recherche,
la même que ``--search`` de la ligne de commande) restreint la copie à ces
positions, sans match ni collection que le corps ne nomme pas ; le corps de
``exports.sqlite`` les lit de la même façon. Un ID que
le tenant source ne contient pas, ou une requête qui ne trouve rien, est refusé (``400``). Pour copier la
collection 3 et ses positions, rien d'autre :

.. code-block:: bash

   curl -s http://127.0.0.1:8080/v1/across.transferPull \
     -H 'Content-Type: application/json' \
     -H 'X-Tenant-ID: 1' -H 'X-Read-Tenants: 2' \
     -d '{"tenant":"2","export":{"collectionIDs":[3],"includeMatches":false,"includeTournaments":false,"includeLessons":false,"includeAnkiDecks":false}}'

Le transfert est toujours **tiré** par le tenant qui reçoit, jamais poussé chez
un autre : on lit à travers les tenants et on n'écrit que chez soi
(`ADR-0102 <https://github.com/kevung/blunderDB/blob/main/docs/adr/0102-un-transfert-est-un-export-fusionne-par-l-import-natif.md>`__).
Rien n'est écrit qui dise d'où vient la copie, ni chez l'un ni chez l'autre :
``watermark``, ``password``, ``incremental`` et ``metadata`` sont refusés
(``400``), comme un tenant absent de la liste ou le tenant lui-même. Un
transfert compte comme un import du tenant qui reçoit (``--quota-imports``,
``--quota-positions``, ``--quota-bytes``) et s'interrompt à l'arrêt du démon.

.. _headless_sauvegarde:

Sauvegarde et restauration
---------------------------

Quatre gestes, selon ce qu'on veut récupérer.

**Tout, sous PostgreSQL** — ``pg_dump`` est l'outil, et blunderDB n'a rien à
ajouter :

.. code-block:: bash

   pg_dump --format=custom --file=blunderdb.dump "postgres://…"
   pg_restore --dbname="postgres://…" blunderdb.dump

**Tout, sous SQLite en conteneur** — le fichier est ouvert en mode WAL (le
démon encode ``journal_mode(WAL)`` dans sa chaîne de connexion, pour toutes les
connexions du pool) : à côté de ``blunderdb.db`` vivent un ``-wal`` et un
``-shm``, et les écritures les plus récentes sont dans le ``-wal``. Copier le
seul ``.db`` d'un démon en marche donne donc un fichier incomplet, sans que
rien ne le signale. Deux façons sûres :

* **arrêter le démon, puis copier le volume entier** — à l'arrêt les trois
  fichiers sont cohérents, et c'est le volume, pas le ``.db`` seul, qui est
  l'unité à sauvegarder ;
* **ne pas copier le fichier du tout** : ``/v1/exports.sqlite`` (ci-dessous)
  écrit un ``.db`` complet pendant que le démon tourne, et c'est le seul geste
  qui ne demande aucune interruption.

``/ops/maintenance.vacuum`` replie bien le WAL dans le fichier principal avant
de le réécrire, mais il ne gèle pas la base : l'écriture qui suit repart dans le
WAL. C'est une commande de compactage, pas une méthode de sauvegarde.

**Un tenant seul** — ``/v1/exports.sqlite`` écrit la base d'un tenant dans un
fichier ``.db`` ordinaire, celui que l'application de bureau ouvre :

.. code-block:: bash

   curl -X POST http://127.0.0.1:8080/v1/exports.sqlite \
     -H "X-Tenant-ID: 42" -o tenant-42.db

Cette commande s'exécute **sur la machine du démon** : elle vise l'écouteur
local, court-circuite le proxy, et pose donc elle-même l'en-tête du tenant.
Depuis l'extérieur, c'est le proxy qu'on interroge, et le tenant est celui du
compte authentifié — l'en-tête n'est pas à donner, le proxy efface celui du
client avant d'injecter le sien :

.. code-block:: bash

   curl -u alice:… -X POST \
     https://blunderdb.example.com/v1/exports.sqlite -o tenant-alice.db

**Remettre ce fichier en place** — ``migrate`` le recopie sous le tenant voulu :

.. code-block:: bash

   ./blunderdb migrate --from tenant-42.db --to "postgres://…" --tenant-id 42

``migrate`` refuse d'écrire dans un tenant qui contient déjà quelque chose, et
dit quoi (« 128 positions, 3 matchs ») ; ``--on-conflict skip`` passe outre et
laisse la déduplication par empreinte Zobrist fusionner les positions.

``migrate`` copie aussi les leçons, avec leurs étapes dans l'ordre ; une étape
renvoie vers les collections et les positions déplacées.

Ce que ``migrate`` **ne copie pas**, et qu'il annonce en fin de course avec le
compte exact : les paquets Anki et leurs cartes, la bibliothèque de filtres,
les historiques de recherche et de commandes, et l'état de session. Ce sont des
données d'usage de l'application de bureau ; les positions auxquelles elles
renvoient, elles, ont bien été déplacées.

Les **seuils d'erreur et de blunder**, eux, sont copiés : ce ne sont pas des
données d'usage mais l'habitude de lecture dont dépendent les comptes, et un
tenant qui compterait autrement que le fichier dont il vient ferait de la
migration un changement de sens muet.

Le tenant règle les siens par ``POST /v1/librarySettings.load`` et
``/v1/librarySettings.save``. Contrairement à ``metadata``, qui est une
infrastructure globale exposée en lecture seule, la table des réglages porte un
``tenant_id`` et vit sous Row-Level Security : un tenant qui écrit ses seuils
n'atteint que ses propres lignes.

.. _headless_poste_serveur:

Le poste de travail et le serveur
----------------------------------

L'application de bureau ouvre des **fichiers** ``.db``, pas des URL : elle ne se
connecte à aucun démon ``serve``, et il n'existe nulle part de champ où saisir
une adresse. Le serveur et le poste de travail échangent des fichiers, en deux
gestes symétriques :

* **du serveur vers le poste** — ``POST /v1/exports.sqlite`` écrit tout le
  tenant courant dans un ``.db`` que l'application de bureau ouvre tel quel
  (voir :ref:`headless_sauvegarde`) ;
* **du poste vers le serveur** — ``blunderdb migrate`` recopie un ``.db`` sous
  le tenant voulu (voir :ref:`headless_migrate`).

Rien de ce qu'un tenant stocke n'est visible à un autre, sauf par les lectures
``across.*``, et seulement sur les tenants que le proxy liste dans
``X-Read-Tenants`` sous ``serve --read-tenants`` (:ref:`headless_tenants_lus`).
Toute autre requête ne connaît que le tenant que le proxy lui a posé. Un
entraîneur qui veut voir les matchs de ses élèves a donc trois chemins, tous
explicites :

* lire leurs matchs par ``across.*``, le proxy listant les tenants des élèves ;
* lui ouvrir dans le proxy un compte supplémentaire, associé au tenant de
  l'élève : c'est la table de correspondance du proxy, jamais le démon, qui
  décide du tenant qu'une session voit ;
* lui demander un export — le ``.db`` produit par ``exports.sqlite`` ou par la
  fenêtre d'export de l'application de bureau — et l'ouvrir sur son propre
  poste.

Déploiement avec Docker
-----------------------

Le dépôt fournit un ``Dockerfile.serve`` qui construit une image conteneur
minimale du démon : seul le binaire ``serve`` est compilé (Go pur, sans
interface graphique et sans CGO, donc lié statiquement), puis placé dans une
image *distroless*.

.. code-block:: bash

   # build
   docker build -f Dockerfile.serve -t blunderdb-serve .

   # run
   docker run --rm -p 127.0.0.1:8080:8080 \
       -e BLUNDERDB_DSN="postgres://user:pass@host:5432/blunderdb?sslmode=disable" \
       blunderdb-serve

La construction se lance depuis la racine du dépôt, et le backend par défaut de
l'image est ``postgres``.

L'image écoute sur le port 8080 et se configure par variables d'environnement
(``BLUNDERDB_BACKEND``, ``BLUNDERDB_DSN``, ``BLUNDERDB_ADDR``,
``BLUNDERDB_RLS``). Elle déclare un ``HEALTHCHECK`` qui lance toutes les
30 secondes ``blunderdb healthcheck`` (une requête sur ``/readyz`` — l'image
*distroless* n'a ni ``curl`` ni shell) : ``docker ps`` affiche l'état
``healthy`` ou ``unhealthy`` du conteneur, et Compose ou un orchestrateur
peuvent attendre que le démon soit disponible avant de démarrer ce qui en
dépend.

.. _headless_docker_image:

Image publiée
~~~~~~~~~~~~~

Il n'est pas nécessaire de construire l'image soi-même : chaque version
publiée de blunderDB pousse la sienne sur le registre GitHub (GHCR), sous le
nom ``ghcr.io/kevung/blunderdb-serve``. Deux étiquettes sont disponibles :
le numéro de la version, figé à jamais sur cette image, et ``latest``, qui suit
la dernière version publiée. Toute la documentation les note
``ghcr.io/kevung/blunderdb-serve:<version>`` : c'est le numéro d'une version
publiée qui prend la place de ``<version>``, et c'est cette forme, jamais
``latest``, qu'un déploiement de production épingle. L'image est fournie pour
``linux/amd64`` et ``linux/arm64`` ; Docker choisit l'architecture de l'hôte.

.. code-block:: bash

   # pull
   docker pull ghcr.io/kevung/blunderdb-serve:<version>

   # postgres
   docker run --rm -p 127.0.0.1:8080:8080 \
       -e BLUNDERDB_DSN="postgres://user:pass@host:5432/blunderdb?sslmode=disable" \
       ghcr.io/kevung/blunderdb-serve:<version>

   # sqlite
   docker run --rm -p 127.0.0.1:8080:8080 \
       -v blunderdb-data:/data \
       -e BLUNDERDB_BACKEND=sqlite -e BLUNDERDB_DSN=/data/blunderdb.db \
       ghcr.io/kevung/blunderdb-serve:<version>

``/data`` est le point de montage que l'image prépare, avec les droits de son
utilisateur non privilégié, et son ``XDG_DATA_HOME`` : le volume qu'on y monte
ne sert pas qu'à la base, les tables de bearoff y sont calculées une fois,
dans ``/data/blunderdb``, et retrouvées aux démarrages suivants. Sans volume,
elles sont recalculées à chaque démarrage du conteneur — quelques secondes —
et le démon le dit au démarrage s'il ne peut pas les écrire (*could not
prepare the bearoff tables; the exact regime will be unavailable*), auquel cas
il sert normalement, avec le seul régime estimé sur les positions de sortie.

L'image porte les étiquettes OCI usuelles (``org.opencontainers.image.source``,
``.version``, ``.revision``, ``.licenses``) : ``docker inspect`` dit de quel
commit et de quelle version elle provient. Elle est construite par l'intégration
continue à partir du ``Dockerfile.serve`` du dépôt, exactement comme ci-dessus ;
construire localement ou tirer l'image publiée donne le même binaire.

.. warning::

   Comme le démon lui-même, le conteneur n'effectue **aucune
   authentification** (`ADR-0005 <https://github.com/kevung/blunderDB/blob/main/docs/adr/0005-serve-daemon-delegates-authentication.md>`__) : il fait confiance à l'en-tête
   ``X-Tenant-ID`` tel qu'il le reçoit. Il doit être placé derrière un
   reverse-proxy chargé de l'authentification, qui fixe cet en-tête lui-même,
   et ne jamais être exposé directement sur l'Internet public. Les exemples
   ci-dessus publient le port sur ``127.0.0.1`` seulement pour cette raison,
   et ``--addr`` se lie de même à ``127.0.0.1`` : le proxy est sur la même
   machine.

.. _headless_proxy_deployment:

Déploiement derrière un proxy authentifiant
--------------------------------------------

L'`ADR-0005 <https://github.com/kevung/blunderDB/blob/main/docs/adr/0005-serve-daemon-delegates-authentication.md>`__
fait du reverse-proxy **toute** la frontière de sécurité du démon :
lui seul authentifie l'appelant, lui seul a le droit de poser l'en-tête
``X-Tenant-ID``, et il doit **retirer** systématiquement toute valeur envoyée
par le client avant d'y injecter le tenant authentifié — sans quoi n'importe
qui peut se faire passer pour n'importe quel tenant en le nommant lui-même.
Le modèle de menace tient en une phrase : le démon suppose un réseau interne
de confiance, et quiconque le joint directement est, pour lui, le tenant
qu'il prétend être.
Le dépôt fournit un exemple complet, prêt à lancer, dans le répertoire
`deploy/ <https://github.com/kevung/blunderDB/tree/main/deploy>`__. Il vit dans
le dépôt git, pas dans l'image conteneur : il faut donc **cloner le dépôt**, ou
télécharger les deux fichiers reproduits ci-dessous ainsi que
`deploy/.env.example <https://github.com/kevung/blunderDB/blob/main/deploy/.env.example>`__
dans un même répertoire.

Le fichier Compose met Caddy — authentification HTTP Basic de démonstration —
devant ``blunderdb-serve`` et PostgreSQL, Row-Level Security activée. Seul Caddy
publie un port : les deux autres services vivent sur un réseau Docker déclaré
``internal: true``, qui n'a de route ni vers l'hôte ni vers l'Internet, quels
que soient les ``ports:`` qu'une modification ultérieure leur ajouterait.

.. literalinclude:: ../../deploy/docker-compose.yml
   :language: yaml
   :caption: deploy/docker-compose.yml

Le ``Caddyfile`` authentifie, associe le compte authentifié à l'entier du tenant
(``map``), puis l'injecte dans ``X-Tenant-ID`` **après** avoir explicitement
effacé toute valeur reçue du client : la garde ``header_up X-Tenant-ID ""``
précède l'injection, de sorte qu'un en-tête envoyé par le client ne peut
atteindre le démon quelles que soient les modifications ultérieures du fichier.

Il en va de même pour ``X-Read-Tenants`` (:ref:`headless_tenants_lus`) : le
proxy retire celui du client, et ne le pose que s'il connaît la relation entre
les comptes ; les exemples du dépôt n'en connaissent aucune et le retirent
toujours.

.. literalinclude:: ../../deploy/Caddyfile
   :language: text
   :caption: deploy/Caddyfile

Deux autres fichiers complètent le répertoire :
`deploy/nginx-tenant-proxy.conf <https://github.com/kevung/blunderDB/blob/main/deploy/nginx-tenant-proxy.conf>`__
reprend le même schéma en extrait nginx (``proxy_set_header X-Tenant-ID ""``
puis ``proxy_set_header X-Tenant-ID $tenant_id``, avec le bloc
``map $remote_user $tenant_id``), pour qui a déjà un nginx en place ;
`deploy/README.md <https://github.com/kevung/blunderDB/blob/main/deploy/README.md>`__
énonce le modèle de menace et ce qu'il ne faut jamais faire.

L'authentification HTTP Basic du ``Caddyfile`` est une démonstration, pas une
recommandation de production : elle se remplace par ``forward_auth`` vers un
fournisseur d'identité réel (OIDC, SSO d'entreprise…), qui authentifie puis
transmet l'identité au même endroit du fichier. Les deux mots de passe et les
deux comptes de la table de correspondance sont à remplacer de même.

`deploy/Caddyfile.oidc <https://github.com/kevung/blunderDB/blob/main/deploy/Caddyfile.oidc>`__
en est la recette OpenID Connect : Caddy interroge oauth2-proxy
(``forward_auth`` sur ``/oauth2/auth``), qui répond 202 avec l'adresse du
compte connecté dans ``X-Auth-Request-Email``, ou renvoie vers la page de
connexion du fournisseur. Le bloc ``map`` associe cette adresse à l'entier du
tenant, et la même garde ``header_up X-Tenant-ID ""`` précède l'injection.
Le service oauth2-proxy à ajouter au fichier Compose figure en tête du
fichier.

Quotas par tenant
~~~~~~~~~~~~~~~~~

Une instance partagée borne ce que chaque tenant lui prend avec
``--quota-positions``, ``--quota-bytes``, ``--quota-analysis-seconds`` et
``--quota-imports`` (sans option, rien n'est borné). Le temps de calcul compte chaque calcul du
moteur demandé par le tenant : ``gammonnet.analyzeMissing``,
``gammonnet.sweepStale``, ``gammonnet.compare``, ``gammonnet.cubeMatrix``,
``gammonnet.evaluate``, ``gammonnet.rolls``, ``gammonnet.scoreMap``,
``rollout.position`` et ``rollout.filter``. Il se
compte en secondes CPU : le temps écoulé de chaque calcul, plus celui des
travailleurs inactifs sur lesquels sa recherche s'est étalée, si bien qu'un
calcul réparti sur tous les cœurs coûte autant que le même travail mené
position par position. Une fois le temps du jour
épuisé, ces routes répondent 429 avec le code ``quota_exceeded``. Un balayage
ou un ``rollout.filter`` en cours garde ce qu'il a enregistré et finit sur
l'évènement ``quota_exceeded`` au lieu de ``done`` ; un ``rollout.position``
interrompu répond 429 et n'enregistre rien ; une comparaison interrompue rend
ce qu'elle a replié avec ``quotaExceeded: true`` et, dans ``gathered``, le
nombre de positions qu'elle devait examiner. Le compte repart à zéro à minuit
UTC et vit en mémoire : un redémarrage du démon le remet à zéro. Le quota de
positions est vérifié au début d'un import, qui n'est pas interrompu en route :
un tenant peut le dépasser d'autant que ses imports en cours ajoutent.
``positions.save`` et les autres écritures unitaires ne le vérifient pas.
Le quota d'octets se vérifie au même moment et avec la même latitude. Sous
SQLite, une base ne tient qu'une bibliothèque : le tenant occupe les pages
vivantes du fichier. Sous PostgreSQL, les tenants partagent les tables et
aucune ligne ne porte sa taille : l'espace de chaque table (index compris) se
répartit au prorata des lignes, si bien qu'un tenant qui tient le tiers des
lignes d'une table se voit compter le tiers de son espace. C'est une
estimation, qui suit les statistiques du planificateur.
Chaque refus porte dans ``details`` la borne (``quota``, ``limit``) et l'usage
(``used``). ``tenants.quota`` rend au tenant appelant les bornes et son
usage : positions stockées, octets occupés (``storedBytes``), secondes de calcul du jour, imports en cours.

Les quotas sont une comptabilité du démon, pas une frontière : ils
s'appliquent au tenant que le proxy a posé dans ``X-Tenant-ID``.

Tous les calculs du moteur passent par une seule file d'analyse : balayages
(``gammonnet.analyzeMissing``, ``gammonnet.sweepStale``), évaluations
(``gammonnet.evaluate``), comparaisons (``gammonnet.compare``), matrices de
videau (``gammonnet.cubeMatrix``), cartes des jets (``gammonnet.rolls``), cartes des scores
(``gammonnet.scoreMap``) et rollouts (``rollout.position``,
``rollout.filter``). C'est un
jeu de travailleurs du moteur (``--analysis-workers``), chacun avec son
chercheur réutilisé, qui prennent les positions une à une en faisant le tour
des tenants qui ont du travail. Deux tenants qui balaient en même temps se
partagent les cœurs au lieu de les réclamer chacun ; une évaluation demandée
pendant le balayage d'un autre tenant attend une position, pas tout le
balayage. Une recherche menée quand des travailleurs sont inactifs (une
évaluation seule, la fin d'un balayage) s'étale sur eux, sans jamais dépasser
``--analysis-workers`` cœurs ; son résultat ne change pas d'un bit. Avec ``--analysis-weights 7=3``, le tenant ``7`` reçoit trois
positions par tour quand un autre en reçoit une. Les travaux d'un même tenant
passent dans l'ordre où ils sont arrivés. Un rollout prend son tour partie
par partie : un rollout long d'un tenant n'empêche pas la requête courte d'un
autre d'être servie avant sa fin, et ses résultats ne changent pas (ils ne
dépendent que des réglages et de la graine). Chaque position, case ou partie
calculée est imputée au quota de secondes de calcul de son tenant. Pendant
l'arrêt du démon, une évaluation, une matrice de videau ou un rollout
``rollout.position`` encore dans la file répond ``503`` (code ``unavailable``),
sans rien enregistrer.

**Scénario complet, de zéro à un démon qui répond :**

.. code-block:: bash

   git clone https://github.com/kevung/blunderDB.git
   cd blunderDB/deploy
   cp .env.example .env    # POSTGRES_PASSWORD
   docker compose up -d --build

   # 401
   curl -i http://localhost:8080/v1/metadata.counts -d '{}'

   # 200
   curl -u alice:demo-password http://localhost:8080/v1/metadata.counts -d '{}'
   curl -u alice:demo-password -H "X-Tenant-ID: 999" \
        http://localhost:8080/v1/metadata.counts -d '{}'

   docker compose logs blunderdb-serve
   docker compose down -v

La première requête est rejetée par Caddy, avant même d'atteindre le démon. Les
deux suivantes sont authentifiées comme « alice », que la table de
correspondance associe au tenant 1 : elles renvoient le même corps
(``{"positions":0,"analyses":0,"matches":0,…}``) et le journal du démon porte
``tenant=1`` pour l'une comme pour l'autre — la valeur 999 envoyée par le client
n'a pas survécu à la garde du ``Caddyfile``. Ce scénario a été rejoué tel quel.

Pour tirer l'image publiée plutôt que de la construire, remplacer dans
``docker-compose.yml`` les trois lignes ``build:`` du service
``blunderdb-serve`` par une ligne ``image:``, puis lancer
``docker compose up -d`` sans ``--build`` :

.. code-block:: yaml

   blunderdb-serve:
     image: ghcr.io/kevung/blunderdb-serve:<version>
     restart: unless-stopped

Le fichier Compose publie le port de Caddy sur toutes les interfaces
(``8080:80``) : c'est ce qu'on attend d'un proxy, qui est là pour être joint. Ce
qui ne doit jamais être publié, c'est le démon — et il ne l'est pas, il n'a
aucun ``ports:``.

.. _headless_mise_a_jour:

Mettre à jour un déploiement
-----------------------------

Le schéma est migré automatiquement au démarrage, et cette migration est **à
sens unique** : une base migrée vers un schéma récent n'est plus lisible par une
version antérieure de blunderDB (voir :ref:`annexe_db_migration`). L'ordre des
gestes compte donc.

#. **Sauvegarder d'abord**, avant tout le reste : c'est la seule marche arrière
   (voir :ref:`headless_sauvegarde`).
#. **Tirer l'étiquette de la version voulue**, jamais ``latest`` en production.
   ``latest`` suit la dernière version publiée : le déploiement qui l'épingle
   change de version au gré des redémarrages, sans qu'on l'ait décidé ni que la
   sauvegarde de l'étape 1 soit forcément récente.
#. **Redémarrer le démon** sur la nouvelle image. Il migre le schéma avant de
   servir la moindre requête ; si la migration échoue, il s'arrête sur
   l'erreur plutôt que de servir une base à moitié migrée.
#. **Vérifier la sonde de disponibilité.** ``GET /readyz`` répond ``200`` et
   ``{"status":"ready","version":"…"}`` quand le stockage répond et que son
   schéma est celui du binaire ; ``503`` et ``{"status":"down"}`` quand la base
   est injoignable ; ``503`` et
   ``{"status":"version_mismatch","version":"…","expected":"…"}`` quand les deux
   schémas diffèrent — la réponse nomme celui de la base et celui que le binaire
   attend. ``blunderdb healthcheck`` rend le même verdict en code de retour.

Sous la sécurité au niveau des lignes (``--rls``), le premier démarrage d'une
version qui ajoute une dérivation calculée par le démon, comme la provenance des
analyses, parcourt une fois les lignes de tous les tenants : chaque lot verrouille
brièvement les tables qu'il touche, et les requêtes des tenants attendent la fin
du lot. Si une table reste occupée plus de cinq secondes, le démon démarre quand
même et reprend ce parcours au démarrage suivant ; une fois le parcours achevé,
les démarrages suivants ne verrouillent plus rien.

Un ``version_mismatch`` qui persiste après le redémarrage, c'est le retour en
arrière : un binaire plus ancien devant une base déjà migrée. Il n'existe pas de
migration descendante ; c'est la sauvegarde de l'étape 1 qu'il faut restaurer.

.. important::

   **Avant d'activer** ``--read-tenants`` **sur un déploiement existant**, mettre
   à jour le proxy : un proxy configuré avant cet en-tête ne retire que
   ``X-Tenant-ID`` et transmettrait tel quel un ``X-Read-Tenants`` envoyé par le
   client, qui lirait alors d'autres tenants. Sans l'option, le démon refuse cet
   en-tête : un proxy qui le laisse passer se voit à ses réponses ``400``.

.. _headless_postgres:

Backend PostgreSQL et multi-utilisateurs
========================================

Pour un déploiement partagé, blunderDB peut stocker les données dans
**PostgreSQL** plutôt que dans un fichier SQLite. Le backend est sélectionné
par ``--backend postgres`` et la chaîne de connexion ``--dsn``. Le schéma est
créé et migré automatiquement au démarrage.

Les données sont **cloisonnées par tenant** (locataire) : chaque requête porte
l'identifiant de son tenant (en-tête ``X-Tenant-ID``, un entier décimal
positif comme ``1`` ou ``42``), ce qui permet à plusieurs utilisateurs de
partager la même instance sans voir les données des autres. Un identifiant qui
n'est pas un tel entier — un nom comme ``alice`` ou ``default``, ``0``, ``007``
— est refusé avec ``400 invalid`` : c'est le reverse-proxy qui associe un
compte à son entier, le démon ne devine jamais.

Row-Level Security
------------------

L'option ``--rls`` active en complément la **Row-Level Security** de
PostgreSQL. À chaque démarrage, le démon installe sur chaque table portant un
``tenant_id`` une politique ``tenant_isolation`` qui ne laisse passer que les
lignes du tenant nommé par le paramètre de session
``current_setting('app.tenant_id')``, et la force jusqu'au propriétaire de la
table (``FORCE ROW LEVEL SECURITY``). Ce paramètre est posé sur la connexion à
sa sortie du pool et remis à zéro à son retour ; une connexion sans tenant ne
voit aucune ligne et n'en insère aucune. C'est une défense en profondeur
facultative, désactivée par défaut : le filtrage par tenant du code applicatif
reste en place dans les deux cas.

* **Le rôle de connexion doit être ordinaire** : ni superutilisateur, ni
  ``BYPASSRLS``. PostgreSQL laisse ces deux-là traverser toutes les politiques
  sans un mot, et l'isolation redevient celle du code applicatif seul. Ce même
  rôle doit en revanche posséder les tables, puisque c'est lui qui exécute les
  ``ALTER TABLE`` et les ``CREATE POLICY``.
* **Le ré-étiquetage des plans de jeu exige un rôle qui voit toutes les
  lignes** : quand une version change les règles qui classent les positions par
  plan de jeu, le démon ré-étiquette au démarrage les positions de tous les
  tenants. Un rôle qui ne possède pas les tables et n'a pas ``BYPASSRLS`` n'en
  voit aucune : le ré-étiquetage n'aboutit pas, les positions gardent leurs
  anciens plans, et le démon journalise l'échec à chaque démarrage.
* **Sur une base déjà peuplée, il n'y a rien à migrer** : la pose des politiques
  est du DDL idempotent, rejoué à chaque démarrage après la migration de schéma.
  Aucune donnée n'est déplacée, aucune ligne réécrite ; activer ou retirer
  ``--rls`` n'est qu'un redémarrage.
* **Le coût est mesuré** : sur la lecture d'une position, 101,8 µs sans, 177,0 µs
  avec, soit **+73,8 %** — même conteneur, mêmes lignes, deux pools ne
  différant que par ce drapeau. Il se paie sur chaque emprunt de connexion au
  pool (pose puis remise à zéro du paramètre) et sur le prédicat que chaque
  requête traverse en plus, jamais sur le volume de données.

Ouvrir et fermer un tenant
--------------------------

Il n'y a **rien à créer** côté serveur : un tenant n'est pas un enregistrement,
c'est l'entier que portent ses lignes. La base n'a pas de table des tenants et
le démon n'en tient aucune liste — ouvrir un compte, c'est ajouter une entrée à
la table de correspondance du proxy, et le premier écrit du membre fait exister
son tenant.

Un tenant vide répond comme une base vide, sans erreur : ``metadata.counts``
renvoie des zéros et les listes ne renvoient rien.

Quand un tenant est décommissionné, ``POST /ops/tenant.purge`` supprime
définitivement toutes ses données (positions, matchs, collections, historique,
etc.) sur le tenant courant (celui porté par ``X-Tenant-ID``), **ainsi que son
état de session** (dernière recherche, dernière position, onglets ouverts —
les lignes de la table ``session_state`` portant ce tenant) : l'opération
s'exécute dans une seule transaction, est idempotente (aucune erreur à purger
un tenant déjà vide ou à répéter l'appel) et n'affecte aucun autre tenant. Elle
efface les lignes de ce tenant dans **toutes** les tables qui en portent un et
ne laisse que ce qui n'appartient à personne : la table ``metadata``, dont la
ligne globale de version de schéma, et le journal des migrations. Le tenant
purgé redevient donc exactement un tenant vide, et son entier se réattribue.
Elle n'est disponible qu'avec le backend PostgreSQL — elle renvoie une erreur
``invalid`` sur un backend SQLite, qui n'a pas de notion de tenant.

Compactage et pool de connexions
--------------------------------

``POST /ops/maintenance.vacuum`` compacte le fichier SQLite du
daemon — le pendant de la ligne « Espace récupérable » de l'onglet *Maintenance*
de l'interface graphique
et de la commande ``blunderdb vacuum`` (voir :ref:`cli`), avec la même garde
d'espace disque — et renvoie les tailles avant et après (``sizeBefore``,
``sizeAfter``, en octets). Elle n'est disponible qu'avec le backend SQLite ;
sur PostgreSQL, qui n'a pas de fichier à compacter, elle renvoie une erreur
``invalid``.

Le pool de connexions PostgreSQL se règle par variable d'environnement :
``BLUNDERDB_POSTGRES_MAX_CONNS`` (50 par défaut), ``BLUNDERDB_POSTGRES_MIN_CONNS``
(5), ``BLUNDERDB_POSTGRES_MAX_CONN_LIFETIME`` (``1h``),
``BLUNDERDB_POSTGRES_HEALTH_CHECK_PERIOD`` (``30s``),
``BLUNDERDB_POSTGRES_CONNECT_TIMEOUT`` (``5s`` — au-delà, une base injoignable
échoue vite plutôt que de bloquer sur le délai TCP du système
d'exploitation) et ``BLUNDERDB_POSTGRES_MAX_CONN_IDLE_TIME`` (``30m`` — une
connexion ouverte pour un pic de trafic ne reste pas indéfiniment dans le
pool une fois le pic passé). Chaque valeur est une durée au format Go
(``5s``, ``30m``, ``1h``) ; absente ou invalide, elle retombe sur son défaut.
Quand ``--metrics`` est actif, l'état du pool est exposé en continu sur
``/metrics`` : ``blunderdb_pg_pool_acquired`` (connexions actuellement
utilisées), ``_idle`` (disponibles), ``_max`` (plafond configuré) et
``_wait_count`` (nombre cumulé d'``Acquire`` ayant dû attendre une connexion
libre).

``BLUNDERDB_POSTGRES_QUERY_EXEC_MODE`` choisit le mode d'exécution des
requêtes du pool : ``cache_describe`` (par défaut), ``cache_statement``,
``describe_exec``, ``exec`` ou ``simple_protocol`` (les noms de pgx). Par
défaut le moteur ne prépare pas de plan nommé côté serveur : en
``cache_statement``, chaque texte SQL distinct (listes ``IN`` et insertions
multi-lignes de taille variable) laisse un plan en mémoire sur la connexion
jusqu'à sa fermeture. Une valeur inconnue fait échouer le démarrage ; un
``default_query_exec_mode`` donné dans l'URL de connexion l'emporte sur la
variable.

Avec le backend SQLite, le daemon ouvre une connexion par cœur, dix au moins
(le bureau en garde dix). Les requêtes qui parcourent toute la bibliothèque
(``stats.*``, ``search.count``, ``search.find``, ``search.ids``,
``search.query``, ``search.indexOf``, ``matches.list``) s'exécutent au plus
une par paire de cœurs, deux au moins, pour laisser des connexions aux
lectures d'une seule ligne (``--heavy-slots`` fixe un autre nombre ; sur
PostgreSQL elles ne sont bornées que si on le donne) ; les suivantes attendent
leur tour, au plus 20 s et huit par place, puis reçoivent ``503`` (code ``unavailable``) avec un
en-tête ``Retry-After``. Une écriture qui n'obtient pas la base, tenue par un
autre écrivain au-delà de son attente, reçoit la même réponse : rien n'a été
écrit, la requête peut être reprise telle quelle.

Au démarrage, un daemon SQLite calcule en arrière-plan les statistiques par
match qui manquent (la ligne ``stats.matches`` de la maintenance) ; une
lecture de statistiques arrivée pendant ce calcul l'attend, puis lit le
résultat.

.. _headless_migrate:

Migrer une base SQLite vers PostgreSQL
======================================

``blunderdb migrate`` copie une base SQLite mono-utilisateur vers un backend
PostgreSQL, sous un tenant choisi — l'entier que le reverse-proxy enverra dans
``X-Tenant-ID`` pour cet utilisateur — c'est le chemin pour « téléverser » une
bibliothèque de bureau vers un déploiement serveur.

.. code-block:: bash

   blunderdb migrate \
       --from sqlite:///path/to/database.db \
       --to   "postgres://user:pass@host:5432/db?sslmode=disable" \
       --tenant-id 42

   # --dry-run
   blunderdb migrate --from sqlite:///path/to/database.db \
       --tenant-id 42 --dry-run

La migration copie les **positions, leurs analyses et commentaires, les matchs
(parties + coups), les tournois (avec leurs liens de match) et les collections
(avec leur composition)**, ainsi que les tables d'équité de match (la courante
et celle dont chaque analyse a été valorisée), en réattribuant les clés
primaires et étrangères, le
tout dans une **seule transaction** côté destination : l'opération est atomique
(un échec laisse la destination intacte, il suffit de relancer). Les positions,
leurs analyses et les coups sont écrits par lots. La progression et le bilan
final sont émis en NDJSON sur la sortie standard ; chaque famille copiée laisse
en outre une ligne dans le journal (sortie d'erreur) avec son nombre de lignes
et sa durée. Si la base source est assez ancienne pour nécessiter sa propre mise
à niveau de schéma sur place, celle-ci s'exécute d'abord et émet ses propres
événements ``"schema-migration"`` (phase/effectué/total) avant que la copie ne
commence.

Pendant la copie, la transaction tient un verrou ``SHARE UPDATE EXCLUSIVE``
sur les tables de positions, d'analyses, de matchs, de parties et de coups :
deux ``migrate`` simultanés, même vers des tenants différents, passent l'un
après l'autre et l'autovacuum les laisse de côté ; les lectures et écritures du
démon ne sont pas bloquées. Le rôle du DSN doit pouvoir lancer ``ANALYZE`` sur
ces tables — en être propriétaire, être superutilisateur ou, depuis
PostgreSQL 17, détenir le droit ``MAINTAIN`` — sinon ``migrate`` s'arrête avant
de rien copier.

.. list-table::
   :header-rows: 1
   :widths: 24 12 40

   * - Option
     - Défaut
     - Signification
   * - ``--from <uri>``
     - –
     - base SQLite source (``sqlite:///<chemin>`` ou un simple chemin)
   * - ``--to <dsn>``
     - –
     - DSN PostgreSQL de destination (``postgres://…``)
   * - ``--tenant-id <n>``
     - –
     - tenant de destination, un entier décimal positif (obligatoire sauf en
       ``--dry-run`` ; un nom comme ``mon-tenant`` est refusé)
   * - ``--dry-run``
     - –
     - compte ce qui serait copié sans rien écrire
   * - ``--on-conflict <politique>``
     - ``""``
     - ``""`` interrompt si le tenant a déjà des données ; ``skip`` fusionne
       (déduplication des positions par hash Zobrist)

.. note::

   Ne sont pas migrés les états applicatifs : decks/cartes Anki,
   bibliothèque de filtres, historique de recherche et de commandes, et
   métadonnées de session ; ``migrate`` en annonce le compte en fin de course.
   Les seuils d'erreur et de blunder, eux, sont copiés (voir
   :ref:`headless_sauvegarde`).

.. _headless_call:

Le dispatcher générique ``call``
================================

En complément des sous-commandes historiques (:ref:`cli`), ``blunderdb call``
expose **toutes** les opérations de stockage directement, en local. Il passe
par les mêmes gestionnaires que le démon ``serve`` : le comportement est donc
identique à ``POST /v1/<famille>.<méthode>``. C'est utile pour le scripting et
les tests d'intégration.

.. code-block:: bash

   # --list
   blunderdb call --list

   # read
   blunderdb call metadata.counts --db database.db
   blunderdb call positions.list  --db database.db --json '{"limit":10}'
   blunderdb call matches.get     --db database.db --json '{"id":1}'

   # write
   blunderdb call positions.save  --db database.db --json '{"position":{...}}'
   blunderdb call matches.delete  --db database.db --json '{"id":42}'

   # a gesture of a tournament Direction, with the version a read printed
   blunderdb call directions.enterResult --db database.db --if-match '…' \
     --json '{"tournamentId":3,"matchId":"m7","winner":"aa"}'

**Options:**

.. list-table::
   :header-rows: 1
   :widths: 22 14 40

   * - Option
     - Défaut
     - Signification
   * - ``--db <chemin>``
     - –
     - fichier SQLite (raccourci pour ``--backend sqlite --dsn <chemin>``)
   * - ``--backend <type>``
     - ``sqlite``
     - ``sqlite``, ``postgres`` ou ``remote``
   * - ``--dsn <chaîne>``
     - ``$BLUNDERDB_DSN``
     - chaîne de connexion du backend ; avec ``remote``, l'URL d'un démon
       ``serve``
   * - ``--header "Nom: valeur"``
     - –
     - avec ``remote`` : en-tête envoyé au démon à chaque appel, par exemple
       le jeton du proxy (répétable)
   * - ``--timeout <durée>``
     - ``1m``
     - avec ``remote`` : délai de connexion et d'attente des en-têtes de la
       réponse du démon, puis d'un silence du corps (aucun octet reçu pendant
       cette durée) ; ``0`` garde la valeur par défaut, une durée négative
       supprime toute borne
   * - ``--scope <n>``
     - ``1``
     - tenant, un entier décimal positif (envoyé comme ``X-Tenant-ID`` ; un
       nom comme ``alice`` est refusé)
   * - ``--json <chaîne>``
     - ``{}``
     - corps de la requête au format JSON
   * - ``--json-file <chemin>``
     - –
     - lit le corps de la requête depuis un fichier
   * - ``--list``
     - –
     - affiche toutes les méthodes ``<famille>.<méthode>`` et quitte
   * - ``--if-match <version>``
     - –
     - version envoyée en ``If-Match``, exigée par les gestes de direction
       (:ref:`headless_direction_gestures`) et de transcription
       (:ref:`headless_transcription`)

Avec ``--backend remote``, ``call`` ne lit aucune base : ses gestionnaires
passent par l'API ``/v1`` du démon que nomme ``--dsn`` (une URL
``http://hôte:port`` ou ``https://…``), avec le tenant de ``--scope`` et les
en-têtes de ``--header`` (``X-Tenant-ID`` y est refusé : le tenant est
``--scope``). ``--db`` et ``--backend remote`` s'excluent. Le démon ne
s'authentifie pas ; le proxy placé devant lui décide : un refus du proxy
(HTTP 401 ou 403) se lit « refused » et renvoie à ``--header``, une limite
(HTTP 429, ``rate_limited``) se lit comme telle, et seul un démon injoignable
ou muet au-delà de ``--timeout`` se lit « daemon unavailable ». Un démon plus
ancien qui ignore ``withPlayed`` rend l'analyse sans les coups joués : la
réponse sort telle quelle et ``call`` le signale sur la sortie d'erreur.

Une méthode dont le stockage n'a pas de route ``/v1`` (une transaction, un
service de Direction, de Rencontre, de Duel, de table de match, de
transcription) ne passe pas par ``--backend remote`` : l'erreur le dit, le
processus sort en code non nul et ``call`` imprime sur la sortie d'erreur la
requête à envoyer au démon (``POST <dsn>/v1/<méthode>``). Il en va de même des
exports (``exports.sqlite``, ``exports.json``, ``exports.plan``, y compris
incrémentaux) : appelez le démon directement.

``call`` sert les gestes de transcription sans drapeau : il travaille sur un
fichier local, comme la CLI. Chaque appel est un processus neuf, donc sa propre
session : le ``sessionId`` peut être omis, et il n'y a pas d'annulation d'un
appel à l'autre.

La réponse JSON (ou le flux NDJSON pour les endpoints ``*.list``) est écrite
sur la sortie standard. En cas d'erreur, le processus se termine avec un code
non nul et l'enveloppe ``{"error":{…}}`` est imprimée sur la sortie standard
pour rester analysable (par exemple avec ``jq``) ; il en va de même d'une
erreur qui survient au milieu d'un flux. Une réponse qui porte un
en-tête ``Direction-Version`` l'imprime sur la sortie d'erreur : c'est la
valeur que le geste suivant passe à ``--if-match``. ``call`` sert les gestes de
direction sans drapeau, comme la CLI, puisqu'il s'exécute en local.

.. _headless_mcp:

Outils pour un assistant IA (MCP)
=================================

blunderDB n'embarque aucun modèle de langage : il offre ses outils à
l'assistant que vous utilisez déjà (Claude Code, Claude Desktop, un client
local), par le *Model Context Protocol*. L'assistant cherche, lit et explique ;
blunderDB répond avec ses propres chiffres.

Les outils passent par les mêmes gestionnaires que ``/v1`` et ``call`` :

.. list-table::
   :header-rows: 1
   :widths: 30 70

   * - Outil
     - Ce qu'il rend
   * - ``database_overview``
     - comptes, période des matchs, version du schéma, joueurs fréquents
   * - ``search_positions``
     - positions d'une recherche dans la grammaire de la barre de commande
       (décrite dans l'outil), avec sa forme canonique
   * - ``search_comments``, ``position_comments``, ``saved_searches``
     - commentaires contenant des mots ; tous les commentaires d'une position,
       chacun avec son auteur ; recherches enregistrées
   * - ``get_position``
     - une position, son analyse (meilleurs coups ou videau), le coup joué et
       le commentaire
   * - ``explain_error``
     - le thème de l'erreur, son coût en millipoints et la meilleure décision
   * - ``similar_positions``, ``decode_position``, ``legal_moves``,
       ``race_epc``
     - positions voisines ; lecture d'un XGID ; coups légaux ; EPC de course
   * - ``list_players``, ``player_aliases``, ``player_stats``,
       ``recurring_errors``, ``training_stats``, ``training_missed``
     - joueurs ; leurs alias et les graphies proposées ; PR global, pions,
       videau, par phase ; erreurs qui reviennent ; PR du quiz et rétention
       Anki contre le PR réel ; positions ratées au quiz
   * - ``head_to_head``, ``pr_by_window``, ``player_ranking``
     - face-à-face de deux joueurs ; PR par fenêtre calendaire ; classement
       par PR
   * - ``list_matches``, ``get_match``, ``list_tournaments``
     - matchs, détail d'un match, tournois
   * - ``list_collections``, ``collection_positions``, ``study_decks``
     - collections et leurs positions ; paquets de révision
   * - ``list_lessons``, ``lesson``
     - leçons ; les étapes d'une leçon, dans l'ordre
   * - ``quiz_draw``, ``quiz_grade``
     - tire une position sans sa réponse, puis note la réponse donnée
   * - ``evaluate``
     - évaluation par Grebe d'une position donnée en texte, à 0, 1 (défaut) ou
       2 plis, sans l'enregistrer : meilleurs coups ou décision de videau
   * - ``anki_next``
     - la prochaine carte due d'un paquet de révision
   * - ``transcribe_list``, ``transcribe_get``, ``transcribe_mat``
     - transcriptions de matchs ; détail d'une transcription ; son texte
       ``.mat``
   * - ``direction_list``, ``direction_standings``, ``direction_season``
     - tournois dirigés ; classement d'un tournoi ; classement de saison
   * - ``rollout``
     - rollout d'une position de la base : équité, intervalle à 95 % et JSD
       par candidat
   * - ``club_matches``, ``club_match_positions``, ``club_comments``,
       ``club_library``, ``club_library_positions``, ``club_ranking``
     - lectures à travers les tenants que liste le proxy
       (:ref:`headless_tenants_lus`) : matchs des élèves, positions d'un match
       avec leur hachage, commentaires écrits sur ces plateaux, bibliothèque
       partagée, classement de club ; sans ``X-Read-Tenants``, ce tenant seul

Seuls ces outils écrivent — ``save_position``, ``comment_position`` (qui
signe de l'argument ``author``, sinon de l'en-tête ``X-User-Name``),
``create_collection``, ``add_to_collection``, ``anki_review``, qui note une
carte tirée par ``anki_next``, et les gestes de transcription
``transcribe_create``, ``transcribe_open``, ``transcribe_apply``,
``transcribe_undo``, ``transcribe_redo`` et ``transcribe_finish``, servis
seulement par un démon lancé avec ``--transcription`` ; chaque geste qui
change le brouillon nomme sa session et la révision vue en dernier, et une
révision périmée est refusée comme pour un client direct — et ils ne sont
offerts que sur demande :
``--write`` en local, ``--mcp-write`` sur le démon. Tous les autres ne font que
lire ; ``rollout`` gagne cependant, quand l'écriture est offerte, l'argument
``store``, qui enregistre le rollout à côté de l'analyse de la position. Aucun
outil n'efface.

**En local**, l'assistant lance ``blunderdb mcp`` sur un fichier (voir
:ref:`cli`). Pour Claude Code :

.. code-block:: bash

   claude mcp add blunderdb -- blunderdb mcp --db /chemin/vers/base.db

**Sur le démon**, les mêmes outils répondent en HTTP sur ``POST /mcp``
(transport *streamable HTTP*, sans session). Comme ``/v1``, ``/mcp`` exige
``X-Tenant-ID`` et chaque outil travaille dans ce tenant ; un programme qui
embarque ``pkg/blunderdb/server`` le sert aussi. Le démon n'authentifie
personne (ADR-0005) : ``/mcp`` se protège au proxy comme ``/v1``, et
``--mcp-write`` s'y décide comme ``--direction``. Chaque appel ``/v1`` que
fait un outil repasse par toute la chaîne du démon : il est journalisé, compté
dans les métriques et imputé à la limite de débit du tenant, en plus de la
requête ``/mcp`` qui le porte. Un appel d'outil coûte donc plusieurs requêtes ;
aucune n'en est exemptée.

Comme ``call``, ``blunderdb mcp`` migre le schéma d'une base ancienne à
l'ouverture, même sans ``--write``.
