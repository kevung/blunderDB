# ADR-0133 — gammonNet quitte le binaire et reste un auteur

Statut : acceptée. Remplace ADR-0011, ADR-0022, ADR-0029 et ADR-0104.
Voir aussi : ADR-0013 (une évaluation comble un trou), ADR-0024 et ADR-0106 (noyaux, bits),
ADR-0128 (couture des moteurs).

## Contexte

Grebe fait toute nouvelle analyse, tout nouveau rollout et tout nouveau Duel. Le port de
gammonNet ne servait plus qu'à être nommé : ses réseaux, sa recherche, son modèle de videau et ses
fichiers de référence alourdissaient chaque binaire et chaque suite de tests sans répondre à
personne. Les bibliothèques, elles, gardent ce qu'il a écrit.

## Décision

1. **Le moteur est supprimé**, réseaux compris. Le code qui en dérive et sert encore reste où il
   est, avec ses notices : `engine/neural` (encodage, noyaux), `engine/board` (règles, état de
   match, échelle d'équité).
2. **Son identité reste.** `engine.Retired()` nomme gammonNet : ses étiquettes gardent leur
   auteur, leur rang, leur table d'équité de match et leurs règles SQL. Une analyse, un rollout ou
   un Duel de gammonNet se lit, se filtre, s'exporte et se synchronise comme avant. Un rollout
   dont les réglages ne nomment aucun moteur est de lui, et n'est jamais prolongé.
3. **Le demander est une erreur**, dite par son nom, dans la CLI, l'API et MCP : aucun autre
   moteur ne répond à sa place.
4. **Les noms publics ne changent pas** : routes `gammonnet.*`, événements, métriques, variable
   `BLUNDERDB_GAMMONNET_KERNEL`. Les renommer casserait des clients pour un mot.
5. Un test qui veut des données de gammonNet lit des valeurs figées, jamais un moteur.

## Conséquences

- Une analyse de gammonNet n'est plus reproductible par blunderDB ; elle l'est par une version
  antérieure, ou par gammonNet lui-même.
- Le repli, le refus sous beaver et le refus par table n'ont plus de moteur pour les porter : le
  compte rendu d'un lot les perd, l'API les rend à zéro.
- Les invariants des noyaux et du parallélisme vivent dans `engine/neural/CLAUDE.md`.
