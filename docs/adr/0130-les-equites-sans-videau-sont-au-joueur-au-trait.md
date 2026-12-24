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
- **Une base ancienne est réparée depuis ses propres chances, sans recherche**, quand la ligne
  prouve ce qui s'est passé : zéros de gammonNet et de Grebe ; équité « pas de double » retrouvée
  par le calcul, au signe près sur une réponse, à côté d'un double qui la recopie. Une ligne que
  les chances n'expliquent pas reste. La passe est paginée, reprise, sans effet la seconde fois.
- **Ne sont pas récrits** : un collage d'XG ; une analyse BGBlitz à un score, valuée par la table de
  BGBlitz ; une analyse gammonNet dont la table n'est plus dite par la base. Le fichier source les
  corrige : un `.xg` ou un `.bgf` journalisé avant la réparation est décodé une fois de plus, et une
  analyse de mêmes moteur, profondeur et chances prend ses équités sans videau.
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

Rejeté : récrire les analyses BGBlitz avec notre table, qui donnerait un chiffre que BGBlitz n'a pas
calculé ; relancer une évaluation, coûteuse et qui changerait les chances ; relever
`MinReaderVersion`, qui fermerait aussi des bases sans rien à protéger.
