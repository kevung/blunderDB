.. _a_propos:

À propos
========

.. _contacts:

Contacts
--------

Auteur: Kévin Unger <blunderdb@proton.me>.
Vous pouvez aussi me trouver sur Heroes sous le pseudo postmanpat.

J'ai développé blunderDB initialement pour mon usage personnel afin de
pouvoir détecter des motifs dans mes erreurs. Mais il est très agréable
d'avoir un retour surtout quand on a dépensé un paquet d'heures de
conception, codage, débuggage... Aussi n'hésitez pas à m'écrire pour
faire part de votre retour d'expérience. Tous les retours (constructifs)
sont bienvenus.

Voici plusieurs manières de discuter:

* rejoindre le serveur Discord de blunderDB: https://discord.gg/DA5PpzM9En

* m'écrire un mail à blunderdb@proton.me,

* discuter avec moi, si on se retrouve dans un tournoi,

* sur Github,

  * ouvrir un ticket: https://github.com/kevung/blunderDB/issues

  * pour des corrections de bugs ou des propositions d'amélioration,
    créer une pull request.

Les tickets ouverts sont regroupés par `jalon
<https://github.com/kevung/blunderDB/milestones>`__ sur GitHub. Les idées se
discutent dans les `Discussions — catégorie Idées
<https://github.com/kevung/blunderDB/discussions/categories/ideas>`__, et
chaque version publiée est annoncée dans la `catégorie Annonces
<https://github.com/kevung/blunderDB/discussions/categories/announcements>`__.

Faire un don
------------

Si vous appréciez blunderDB et que vous voulez soutenir les développements passés et futurs, vous pouvez

* me payer un verre si on a le plaisir de se rencontrer!

* faire un petit don par PayPal à l'adresse blunderdb@proton.me

Remerciements
-------------

Je dédie ce petit logiciel à ma compagne Anne-Claire et notre tendre
fille Perrine. Je tiens à remercier tout particulièrement quelques amis:

* *Tristan Remille*, de m'avoir initié au backgammon avec joie et
  bienveillance; de montrer la Voie dans la compréhension de ce
  merveilleux jeu; de continuer à m'encourager malgré mes piètres
  tentatives de mieux jouer.

* *Nicolas Harmand*, joyeux camarade depuis maintenant plus d'une dizaine
  d'années dans de chouettes aventures, et un fantastique partenaire de jeu
  depuis qu'il a choppé le virus du backgammon.

Crédits
-------

blunderDB embarque du code, des données et des polices d'autres personnes.
L'inventaire complet, avec le texte des licences, est le fichier
``THIRD_PARTY.md`` livré avec chaque paquet (``/usr/share/doc/blunderdb/``)
et présent à la racine du `dépôt
<https://github.com/kevung/blunderDB/blob/main/THIRD_PARTY.md>`__.
L'essentiel :

* le moteur d'analyse est `Grebe <https://github.com/chalkstreamdev/grebe>`__
  (BackgammonDB, licence MIT), porté en Go. Il reprend des parties de
  *HedgeHog*, d'*Eran Lambooij* (MIT), et le réseau de neurones et la table de
  sortie à une face de *PureTD*, d'*Alexander Strehl* (`alexstrehl/puretd
  <https://github.com/alexstrehl/puretd>`__, MIT) ;

* `gammonNet <https://github.com/kevung/gammonNet>`__ (MIT), bâti sur un autre
  réseau d'*Alexander Strehl*, a écrit les analyses des versions précédentes,
  et des parties du code de blunderDB en dérivent ;

* le moteur de tournoi **Nicomaque** est l'œuvre de *Nicolas Harmand*
  (`kevung/nicomaque
  <https://github.com/kevung/nicomaque>`__) : il tient le format,
  les appariements, les tableaux et le classement d'un tournoi dirigé depuis
  blunderDB. Sa `documentation <https://kevung.github.io/nicomaque/>`__ est publiée en ligne,
  en français et en anglais ;

* la table d'équité de match Kazaross-XG2 est l'œuvre de *Neil Kazaross*, comme
  les nombres de Neil, son raccourci de tête, publiés par *Kit Woolsey* dans
  `Match Equity Table <https://bkgm.com/articles/GOL/demo/equity.htm>`__
  (GammOnLine, 1999) et résumés par `pion.ch
  <https://pion.ch/backgammon/mem-met.php>`__ ;

* les tables de take points et de valeurs de gammon sont tirées de *The Theory
  of Backgammon* de *Dirk Schiemann* ;

* les tables de bearoff unilatérale (6 points, 15 pions, pour l'EPC) et
  bilatérale (6 points, 6 pions, pour les verdicts de videau en course) sont
  calculées par blunderDB lui-même, par un portage de l'outil ``makebearoff``
  de `GNU Backgammon <https://www.gnu.org/software/gnubg/>`__ ; le résultat
  est identique octet pour octet à celui de gnubg, dont l'empreinte SHA-256
  sert de référence. GNUbg est un logiciel libre sous licence GPL ;

* les fichiers de match sont lus par `xgparser
  <https://github.com/kevung/xgparser>`__, `gnubgparser
  <https://github.com/kevung/gnubgparser>`__, `bgfparser
  <https://github.com/kevung/bgfparser>`__ et `ogxmparser
  <https://github.com/kevung/ogxmparser>`__ (MIT) ;

* côté Go : `modernc.org/sqlite <https://gitlab.com/cznic/sqlite>`__
  (BSD-3-Clause), `pgx <https://github.com/jackc/pgx>`__, `Wails
  <https://wails.io>`__ et `go-fsrs
  <https://github.com/open-spaced-repetition/go-fsrs>`__ (MIT) ;

* côté interface : `Svelte <https://svelte.dev>`__, `two.js
  <https://two.js.org>`__ et `Chart.js <https://www.chartjs.org>`__ (MIT) ;

* les polices `Nunito <https://github.com/googlefonts/nunito>`__ et `Noto Sans
  JP <https://fonts.google.com/noto/specimen/Noto+Sans+JP>`__ (SIL Open Font
  License 1.1).
