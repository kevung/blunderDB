# 0130 — Les équités sans videau sont au joueur au trait

Statut : acceptée

## Contexte

Une analyse de videau mêle deux points de vue : ses chances sont au joueur au trait, ses équités
avec videau et son verdict au doubleur (ADR-0083). Les deux équités sans videau n'avaient pas de
règle écrite. Chaque source les remplissait à sa façon : zéro pour gammonNet et Grebe, l'équité du
doubleur sur une réponse importée d'XG, l'équité « pas de double » recopiée (ou doublée) à la place
de celle du double pour XG et gnubg, une chance de gagner le match pour BGBlitz.

## Décision

- **Les deux équités sans videau sont au joueur au trait, comme les chances**, normalisées par le
  videau d'avant le double. Celle du double vaut la même partie à deux fois la mise : le double de
  la première en money, pas à un score. `engine/cubeless` tient la règle, sans réseau, à l'usage du
  stockage et de l'import ; un test la tient égale à `gammonnet.EquityScale`.
- **Ce que la source dit prime sur ce qui se calcule.** XG évalue la position doublée à part :
  l'équité du double vient de ces chances-là (`EvalDouble`). L'équité que porte ce champ est à la
  mise d'avant le double et ne sert pas. gnubg et BGBlitz n'évaluent pas le double : ses chances
  la donnent.
- **BGBlitz écrit un match en chances de gagner le match**, avec videau comme sans. Un `.bgf`
  donne l'équité sans videau des deux façons (`eqCubeLess`, `emg`) : leur rapport à la chance
  après un refus rend l'écart gain-perte de la table de BGBlitz, et les quatre valeurs sont
  normalisées par lui (ADR-0019). Notre table ne sert que là où ce rapport s'annule. Le texte de
  BGBlitz imprime ses équités avec videau déjà normalisées, mais son équité sans videau au money
  à tout score : elle est refaite depuis les chances qu'il imprime à côté.
- **Une base ancienne est réparée depuis ses propres chances, sans recherche**, quand la ligne
  prouve ce qui s'est passé : zéros de gammonNet, de Grebe et de HedgeHog (OGXM) ; équité « pas
  de double » retrouvée par le calcul, au signe près sur une réponse, à côté d'un double qui la
  recopie. Une ligne que les chances n'expliquent pas reste. La passe est paginée, reprise, sans
  effet la seconde fois.
- **Ne sont pas récrits** : un collage d'XG ; une analyse BGBlitz à un score, valuée par la table de
  BGBlitz ; une analyse gammonNet dont la table n'est plus dite par la base. Le fichier source les
  corrige : un `.xg` ou un `.bgf` journalisé avant la réparation est décodé une fois de plus, et une
  analyse de mêmes moteur, profondeur et chances prend ses équités sans videau, et toutes ses
  équités pour BGBlitz.
- **Ce qui entre après la migration porte le schéma sous lequel il a été écrit** : entrée de
  corbeille, changement synchronisé, enregistrement JSON (`schemaVersion`), base source.
  `engine/former` lui donne, une fois et seulement si ce schéma est antérieur, ce que la migration
  aurait écrit, noms des niveaux d'XG compris. Sans marque, l'entrée vient d'une version publiée
  jusqu'au schéma 2.66. Un changement synchronisé sans marque peut pourtant porter une valeur
  juste, relayée par un pair ancien : « XG Roller » n'y est renommé que si l'analyse prouve son âge
  (sa date, un code de niveau nu, une équité sans videau que plus rien n'écrit).
- **Sous PostgreSQL la passe est différée, pas la valeur** : tant qu'elle est due, une analyse plus
  ancienne que la migration est réparée à la lecture, donc avant toute fusion, et une analyse
  écrite est datée au plus tôt de la migration. La passe distingue ainsi ce qu'elle doit de ce qui
  est juste.
- **Le plancher de lecture monte à 2.69.0 avec la première analyse de videau écrite**
  (`CubelessReaderVersion`). Un binaire antérieur en écrirait de fausses, que rien ne réparerait :
  la passe est finie. `MinReaderVersion` ne bouge pas, comme pour ADR-0113 et ADR-0114 : une
  bibliothèque sans analyse de videau reste lisible par 2.50.

## Conséquences

- Après migration, l'équité du double d'une analyse XG vient des chances « pas de double » ; le
  fichier réimporté rend celle d'XG. Sur un corpus de 67 237 analyses XG, 92 % sont à moins
  de 0,010, 99,3 % à moins de 0,050, l'écart le plus grand est 0,188. Tout le reste est égal.
- Une bibliothèque migrée sans aucune analyse de videau, rouverte et remplie par un binaire
  antérieur, garderait des équités fausses jusqu'au réimport : même limite que celle de 2.68.0.
- Les équités avec videau d'un match BGBlitz (`.bgf`) déjà en base sont des chances de gagner le
  match, et les erreurs de videau qui en découlent sont trop petites : dix fois à 3-away 3-away,
  videau au centre. Elles ne se réparent pas sur place. La faute se
  prouve (un refus n'y vaut pas 1), mais la ligne ne garde que trois décimales d'une chance et pas
  la chance après une perte : l'équité serait à 0,01 près au mieux, sous une autre table. Le
  `.bgf` réimporté rend tout ; aucune migration ne s'en charge.
- Une analyse de gammonNet synchronisée par un pair ancien est valuée par la table intégrée, sous
  laquelle le receveur la range : le changement ne nomme pas sa table.

Rejeté : récrire les analyses BGBlitz avec notre table, qui donnerait un chiffre que BGBlitz n'a pas
calculé ; relancer une évaluation, coûteuse et qui changerait les chances ; relever
`MinReaderVersion`, qui fermerait aussi des bases sans rien à protéger.
