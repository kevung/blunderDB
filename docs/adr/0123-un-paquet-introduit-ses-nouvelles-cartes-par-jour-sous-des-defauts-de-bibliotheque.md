# Un paquet introduit ses nouvelles cartes par jour, sous des défauts de bibliothèque

Statut : acceptée.
Remplace les règles 1 et 2 de l'ADR-0026 et leurs « Rejected » (plafond quotidien de nouvelles
cartes, défauts globaux surchargeables par paquet), et la seconde phrase de sa règle 7 pour un
paquet qui suit le défaut (règle 5 ci-dessous). Les règles 3 à 6, 8 et 9 de l'ADR-0026 tiennent,
ainsi que la première phrase de sa règle 7 (un an d'intervalle maximal par défaut).

## Contexte

L'ADR-0026 tenait qu'un paquet fini n'a pas besoin de jour : un plafond quotidien ne mordrait
jamais. L'usage l'a démenti : un paquet créé depuis une collection de 300 positions rend ses 300
cartes « dues » au premier lancement, et ce nombre décourage avant la première carte. Le corpus
est fini, mais la séance du premier jour ne l'est pas pour la personne qui le révise. Et régler
paquet par paquet ce qui vaut pour tous oblige à refaire les mêmes réglages à chaque création.

## Décision

1. **Les nouvelles cartes sont plafonnées par jour**, 50 par défaut. Une carte nouvelle est
   introduite le jour de sa première note ; le compte du jour lit le journal des révisions
   (`anki_review_log`, `state = 0`), si bien qu'annuler cette note la rend au quota. Aucun
   plafond sur les révisions ni sur l'apprentissage : une carte due n'est jamais cachée.
   Bachoter ignore le quota, comme il ignore la limite de séance (ADR-0026 règles 2 et 4) :
   il tire au hasard sans planifier, et ce qu'il sert n'est pas une introduction.
   `nil` est « sans plafond », `0` « aucune nouvelle carte » (même distinction que
   `session_limit`, ADR-0026 règle 3).
2. **Le jour commence à 4 h, heure locale de la machine qui sert la carte**, réglable (0 à 23).
   Le démon `serve` compte dans le fuseau de son processus. Une révision faite à 2 h appartient
   à la veille, comme dans Anki.
3. **La limite par séance demeure** (ADR-0026 règle 2, sans son « jamais par jour ») : les deux
   bornes se cumulent, la plus étroite arrête.
4. **Six réglages ont un défaut de bibliothèque** : nouvelles cartes par jour, cartes par
   séance, début de journée, rétention visée, intervalle maximal, flou. Ils vivent avec les
   réglages de la bibliothèque (ADR-0046) : même base, même nombre partout, propres à chaque
   locataire du démon, jamais exportés.
5. **Un paquet surcharge réglage par réglage** : `anki_deck.own_settings` nomme les réglages
   propres au paquet ; les autres suivent le défaut, et changer le défaut les change. Le
   stockage rend toujours la valeur en vigueur, de sorte que CLI, interface et serveur
   planifient avec les mêmes nombres. Un défaut changé vaut pour les révisions à venir des
   paquets qui le suivent ; aucune carte déjà planifiée n'est déplacée (ADR-0026 règle 8). Un
   paquet qui veut garder sa valeur quoi que devienne le défaut la rend propre.
6. **Un paquet existant garde son comportement** : à la migration, sa rétention, son intervalle
   maximal, son flou et sa limite de séance deviennent des surcharges là seulement où ils
   diffèrent du défaut. Le plafond de nouvelles cartes, lui, s'applique aux paquets existants :
   c'est la décision.
7. **Trois compteurs** par paquet, comme Anki : nouvelles du jour (sur les nouvelles
   restantes), en apprentissage, à revoir. Chacun ouvre les positions qu'il compte.

## Conséquences

- `anki_deck` gagne `new_per_day`, `day_start_hour` et `own_settings`, dans les trois foyers du
  schéma ; les défauts sont des lignes `anki.*` de la table des réglages de bibliothèque.
- `UpdateDeckParams` prend un `domain.AnkiDeckSettings` (valeurs et réglages propres) ; le
  contrat de stockage expose `AnkiDefaults` / `SaveAnkiDefaults`.
- La file (`NextCard`) ne sert une carte nouvelle que s'il reste du quota du jour.
- Pas de plancher lecteur : un binaire antérieur à 2.63.0 ouvre la base, ignore les trois
  colonnes et planifie avec les valeurs qu'il connaît, sans plafond quotidien. Ce qu'il écrit
  dans un paquet (rétention, intervalle, flou, limite) n'en fait pas une surcharge : la valeur
  écrite reste en colonne, mais le paquet continue de suivre le défaut pour les réglages qu'il
  ne nomme pas. Choix assumé : bloquer l'ouverture coûterait plus que ce retour au défaut.
- Un pair antérieur à 2.63.0 envoie ses paquets sans `own` : à l'application, le paquet reçu ne
  possède aucun réglage et suit les défauts de la bibliothèque qui le reçoit ; les surcharges
  qu'il portait sont perdues, et il faut rendre ces réglages propres de nouveau. Même choix :
  synchroniser avec un pair ancien reste possible, au prix de ces surcharges.
- Rejeté : un plafond de révisions par jour — il cache des cartes dues et fabrique un retard.
- Rejeté : le fuseau de l'utilisateur transmis au démon — le démon n'a pas d'utilisateur
  (ADR-0005) ; un locataire qui vit ailleurs règle son début de journée.

## Garde

`pkg/blunderdb/storage/storagetest/contract_anki_deck.go`,
`pkg/blunderdb/domain/anki_settings_test.go`,
`pkg/blunderdb/database/migration_test.go` (`TestMigrate_2_62_0_to_2_63_0_AnkiOwnSettings`),
`pkg/blunderdb/storage/postgres/anki_pace_migration_postgres_test.go` (rattrapage sous RLS forcée,
sans entrée de journal),
`frontend/src/__tests__/AnkiPanel.sessionLimit.test.js`.
