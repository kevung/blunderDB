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
  aurait écrit, noms des niveaux d'XG compris. Une base source ou une entrée de corbeille sans
  marque est du schéma 2.66 ou d'avant.
- **Un changement ou un enregistrement JSON sans marque peut porter une valeur juste**, relayée par
  un pair ancien. Les niveaux et le double d'XG n'y sont refaits que si l'analyse prouve son âge :
  par une entrée d'XG que plus rien n'écrit (code de niveau nu, équité du double recopiée), ou par
  sa date, antérieure à la première version publiée qui écrit juste (`rightSince`). Une version
  ancienne continue d'écrire faux après cette date : plus récente, elle ne prouve rien.
  `scripts/release.sh` écrit cette date avec cette version ; tant qu'elle est vide, aucune version
  publiée n'écrit juste et tout ce qui n'a pas de marque est réparé. La CI refuse une version
  suivante sans elle.
- **Un doute ne se transmet pas comme une certitude.** Il ne s'enregistre pas (ADR-0007), il se
  relit : une analyse que la réparation ordinaire changerait encore, ou qu'un import de fichier XG
  nomme « Book » (le livre, ou l'ancien nom d'un XG Roller), part sous la marque `unknown`, que
  personne ne répare ni ne tient pour juste. Un « XG Roller » lu juste dans son fichier porte aussi
  cette marque : elle ne lui retire rien.
- **À la synchronisation, une même évaluation garde la meilleure de ses deux copies**, que l'âge de
  celle qui arrive soit douteux ou prouvé. Même évaluation : mêmes moteur, chances et équités aux
  arrondis près, sous un même niveau ou deux noms d'un même niveau. Le choix se fait valeur par
  valeur, juste avant l'écriture (`former.Settle`) :
  - niveau : « Book » < « XG Roller » < « XG Roller+ », « 100 » < « Rollout », « 12 » < « 3-ply » ;
    décidé sur une source entière, tous ses coups, et jamais quand une des deux copies porte
    l'évaluation sous les deux noms : deux niveaux d'XG donnent les mêmes chiffres à un coup
    trivial, et les deux restent ;
  - équité sans videau du double : trace d'une version antérieure < déduite des chances < donnée par
    la source ;
  - erreur d'un coup : déduite des équités arrondies < mesurée avant l'arrondi, depuis le même
    meilleur coup ; à équités arrondies égales, l'ordre de la source prime sur celui des notations.

  L'ordre ne dépend pas du côté : deux bibliothèques qui s'échangent une évaluation finissent
  identiques, et un second passage ne change rien. Une évaluation différente suit la règle
  ordinaire, la dernière écriture l'emporte.
- **La réparation d'une valeur reçue ne contredit pas la même évaluation tenue ici.** Un « XG
  Roller » juste, passé par un pair ancien et revenu sans marque, n'est pas renommé sur son seul
  âge ; une équité du double refaite ici depuis les chances n'apprend rien à qui en tient déjà une.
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
- D'un pair resté en 0.68.0 après la date de la première version juste, ce qui n'est pas prouvé
  reste tel que reçu quand le receveur ne tient pas déjà la même évaluation : « XG Roller » peut y
  être un XG Roller+, « Book » un XG Roller, et l'équité sans videau du double le double de celle
  sans double au lieu de son prix au score (3 % des analyses
  de videau d'XG, jusqu'à 1,26 d'écart).
  Une équité du double donnée par XG et valant par hasard une ou deux fois l'autre, à un score, ne se
  distingue pas de cette faute : par un pair intermédiaire, elle cède à celle que font les chances
  (0,5 % des analyses de videau, 0,015 d'écart au plus sur 30 matchs).
  Le fichier réimporté les corrige ; mettre le pair à jour en arrête la source.
- Une analyse de gammonNet synchronisée par un pair ancien est valuée par la table intégrée, sous
  laquelle le receveur la range : le changement ne nomme pas sa table.

Rejeté : récrire les analyses BGBlitz avec notre table, qui donnerait un chiffre que BGBlitz n'a pas
calculé ; relancer une évaluation, coûteuse et qui changerait les chances ; relever
`MinReaderVersion`, qui fermerait aussi des bases sans rien à protéger.
