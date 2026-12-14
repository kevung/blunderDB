# ArkID est l'écriture textuelle lisible et canonique d'une position

Statut : acceptée.
Voir aussi : ADR-0001 (identité par l'empreinte Zobrist), ADR-0028 (règles de session hors de l'identité).

## Contexte

Une position s'échange sous trois écritures qui ne sont pas faites pour être lues : l'XGID
(eXtreme Gammon), le GNUbg ID (deux chaînes base64) et l'OGID (une lettre par pion, plateau
absolu, points marqués au lieu de scores « à combien »). Aucune ne se prononce ni ne se
relit à l'œil. blunderDB veut une écriture qu'un joueur lit à voix haute et vérifie, sans
perdre l'identité d'une position (ADR-0001).

## Décision

1. **Une grammaire, `[score]dés:videau(portes)reste`**, écrite du côté du joueur au trait : les
   minuscules sont ses pions, les majuscules ceux de l'adversaire, et chaque camp numérote ses
   points depuis sa propre sortie (amendement « chaque camp depuis sa sortie ») : `f` est le
   point 6 du joueur au trait, `F` le point 6 de l'adversaire, soit le point 19 du joueur au
   trait. `A`…`W` sont les points 1 à 23, `Y` le point 24, `Z` la barre, `X` est le videau. La
   position de départ s'écrit `(ymhfYMHF)m3hf3M3HF3`. Une lettre est l'initiale d'un animal (le bestiaire du
   glossaire) : le moyen mnémotechnique est la raison d'être de la notation.
2. **Le point de vue est celui du stockage.** Une position est stockée du côté du joueur au
   trait (`NormalizeForStorage`), l'ArkID s'écrit depuis cette forme et se relit en elle : la
   position collée retombe sur la même empreinte Zobrist, quelle que soit la couleur du joueur
   au trait dans la source.
3. **Lecture tolérante, écriture stricte.** Le lecteur prend la forme compacte et la forme
   développée, un ordre libre et plusieurs groupes de parenthèses ; l'écrivain produit
   toujours la forme compacte canonique (la développée sur demande), dont l'ordre, dans les
   portes comme dans le reste, est par camp : `z` puis les minuscules du point 24 au point 1,
   puis `Z` puis les majuscules du point 24 au point 1. Deux écritures de la
   même position par blunderDB sont identiques au caractère près ; c'est ce qui permet de
   comparer deux ArkID comme deux chaînes.
4. **Le score est celui de la position**, un *Away score* (CONTEXT.md) : deux chiffres accolés
   si les deux sont de 9 au plus, `a-b` sinon, `[$]` à l'argent, un `c` pour la partie
   Crawford, rien après la Crawford. Les sentinelles se décodent dans les deux sens ; aucune
   longueur de match n'est inventée.
5. **Ce que la notation ne porte pas, elle ne le suppose pas** : les règles de session (Jacoby,
   castor) et le plafond du videau restent à zéro à la lecture, comme pour l'OGID
   (ADR-0028) ; un videau au centre se lit à 1 sans exposant.
   Un videau **proposé** (position de réponse, `IsResponsePosition` : au centre, de valeur
   non nulle, ADR-0083) s'écrit `X`, l'exposant s'il dépasse 1, puis `?` (`X?` : proposé à 2) et
   se relit au centre à cette valeur, de sorte que l'empreinte est conservée ; `x?` est refusé.
   Ce que la notation ne sait pas écrire sans le perdre — dés d'une décision de videau, videau
   central au-dessus de 1 sur une décision de pions — est refusé par l'encodeur.
6. **Une seule place dans le code, `domain.EncodeArkID` / `DecodeArkID`**, à côté des autres
   codecs ; l'ArkID est proposé partout où l'XGID l'est (commande `arkid`, `--format arkid`
   de `search` et de `capture`, route `positions.arkId` / `positions.fromArkID`, copie du
   menu d'une position, collage et `import`, arguments de position des commandes d'analyse).
   `parser.ParsePosition` le lit comme un OGID : une position, aucune analyse.

## Conséquences

- Aucun changement de schéma, aucun changement de l'empreinte (`engine.init` intact).
- La numérotation par camp est une rupture nette, sans marqueur de version : un ArkID écrit
  avant elle se relit selon la règle actuelle, donc en une autre position ou en erreur.
- Le bestiaire est de la documentation traduite par langue, pas du code : les lettres sont
  les mêmes partout. Le français et l'anglais sont aussi une donnée de l'interface (voir
  l'amendement).
- Une position qu'aucun ArkID ne sait écrire (argent pour un seul joueur, plus de quinze pions
  par camp) est refusée avec une erreur ; elle n'est jamais tronquée.

## Amendement — le bestiaire français et anglais est aussi une donnée de l'interface

La conséquence « le bestiaire est de la documentation, pas du code » ne tient plus pour deux
langues. L'interface montre l'animal d'une lettre (fiche ArkID, survol d'un point du plateau
principal) : le bestiaire français et l'anglais sont une donnée du frontend
(`frontend/src/utils/arkBestiary.js`), et toute autre langue de l'interface lit l'anglais,
dont les initiales sont celles des lettres. Les autres traductions du glossaire restent de la
documentation.

Le glossaire reste le texte de référence : `arkBestiary.test.js` compare la table de
`glossaire.rst` et ses `msgstr` anglais à la donnée, et échoue dès qu'ils divergent.

L'ArkID affiché et sa forme développée viennent de l'encodeur du domaine (`App.ArkID`) ; le
découpage en champs pour la coloration se fait en frontend sur la chaîne écrite, parce qu'il
est purement lexical et que la grammaire de l'écriture est fixée ici.

## Amendement — chaque camp depuis sa sortie

Les majuscules suivaient la numérotation du joueur au trait : le point 6 de l'adversaire
s'écrivait `S`, et la lettre ne désignait plus, pour lui, le point que l'animal rappelle. La
raison d'être de la notation étant mnémotechnique (§1), chaque camp est désormais numéroté
depuis sa propre sortie : la minuscule de `p` est le point `p` du joueur au trait, la majuscule
de `q` le point `q` de l'adversaire (le point `25-q` du joueur au trait). L'ordre canonique
devient celui de chaque camp, l'un après l'autre (§3). Seule l'écriture change : la forme
normalisée (le joueur au trait est Noir) et l'empreinte Zobrist restent celles de §2.

La rupture est nette, sans marqueur de version (conséquences) : un marqueur alourdirait chaque
écriture pour relire des chaînes qu'aucune base ne stocke — l'ArkID se calcule depuis la
position, il n'est jamais enregistré. Les codes de réimport des feuilles imprimées
(`arkqr`) ne portent pas le texte ArkID mais les cases du plateau normalisé ; une feuille
imprimée avant se relit donc juste. Seul le texte ArkID imprimé ou copié avant, retapé à la
main, se lit autrement.
