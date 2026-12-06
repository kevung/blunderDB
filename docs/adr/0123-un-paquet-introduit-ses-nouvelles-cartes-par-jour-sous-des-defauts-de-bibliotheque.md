# Un paquet introduit ses nouvelles cartes par jour, sous des défauts de bibliothèque

Statut : acceptée.
Remplace les règles 1 et 2 de l'ADR-0026 et leurs « Rejected » (plafond quotidien de nouvelles
cartes, défauts globaux surchargeables par paquet). Les règles 3 à 9 de l'ADR-0026 tiennent.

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
   planifient avec les mêmes nombres.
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
- Rejeté : un plafond de révisions par jour — il cache des cartes dues et fabrique un retard.
- Rejeté : le fuseau de l'utilisateur transmis au démon — le démon n'a pas d'utilisateur
  (ADR-0005) ; un locataire qui vit ailleurs règle son début de journée.

## Garde

`pkg/blunderdb/storage/storagetest/contract_anki_deck.go`,
`pkg/blunderdb/domain/anki_settings_test.go`,
`pkg/blunderdb/database/migration_test.go` (`TestMigrate_2_62_0_to_2_63_0_AnkiOwnSettings`),
`frontend/src/__tests__/AnkiPanel.sessionLimit.test.js`.
