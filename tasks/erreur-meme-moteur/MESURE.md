# Erreur d'un coup mesurée dans une seule analyse : mesure préalable (#1065)

Mesure seulement : aucun code produit ne change. Outil jetable :
`./tasks/erreur-meme-moteur/_mesure` (dossier préfixé `_`, que `./...` ignore).

```bash
go run ./tasks/erreur-meme-moteur/_mesure <copie.db>
```

## Méthode

- Base ouverte en `mode=ro&immutable=1` : aucune écriture, ni WAL ni journal. Les bases de
  l'utilisateur sont d'abord copiées (`sqlite3 'file:…?mode=ro' .backup`) ; l'outil ne tourne que
  sur la copie.
- Pour chaque position de pions (`decision_type = 0`) : l'analyse est décodée par
  `engine.DecodeAnalysisFromStorage`, puis classée en
  une source / vue fusionnée multi-moteurs sans sources conservées (écrite avant 2.58) /
  au moins deux sources conservées (`AllCheckerAnalyses`).
- **Règle actuelle** : `engine.PlayedDecisionColumns` sur la vue fusionnée, exactement ce
  qu'écrit `move.decision_error_mp`. Contrôle : la valeur stockée et ce recalcul coïncident sur
  tous les coups mesurés (0 écart).
- **Règle « même analyse »** : la source de référence est la première après
  `engine.SortCheckerSources` (XG > GNUbg > autres, la plus profonde d'abord) ; ses coups seuls,
  classés par `RankCheckerMovesDepthFirst` (l'ordre du moteur), passent par le même
  `PlayedDecisionColumns`. Variante mesurée aussi : si la référence n'a pas évalué le coup joué,
  la première autre source qui l'a évalué, l'erreur restant calculée dans celle-ci.
- Catégories ADR-0046 : seuils de la bibliothèque (ici 20/80, préréglage XG) et défauts 50/100.

## Bases

| Base | Version | Analyses de coups | ≥ 2 sources | Fusion mixte sans sources |
| --- | --- | ---: | ---: | ---: |
| `~/bkgm/unger.db` (copie), base courante de l'utilisateur | 2.62.0 | 64 363 | **192** | 0 |
| `~/kev.db` (copie) | 2.14.0 | 55 486 | 0 | 0 |
| `~/src/bench-scale/bmab-europe.db` (original, lecture immuable, 14 Go : pas de place pour une copie) | 2.50.0 | 9 659 075 | 0 | 0 |

`bases/live.db` (1.2.0) n'a ni `decision_type` ni `decision_error_mp` : hors mesure. La base
BMAB est entièrement XG (`analysis.analysis_engine = 'XG'` sur les 15,6 M analyses) : aucune
position à plusieurs moteurs n'y est possible.

## Résultats sur `unger.db`

**Positions à plusieurs sources : 192 sur 64 363 (0,30 %)**, toutes à deux moteurs, toutes
XG en référence contre gammonNet v1.9.0 2-ply :

| Référence > autre | Positions |
| --- | ---: |
| XG 4-ply > gammonNet 2-ply | 88 |
| XG 3-ply > gammonNet 2-ply | 71 |
| XG Roller > gammonNet 2-ply | 30 |
| XG Book > gammonNet 2-ply | 3 |

**Coups joués sur ces positions : 192** (sur 73 029 coups de pions de la base, 0,26 %).

- Erreur changée : **49 sur 192 (26 %)**. Plus grande 20, plus petite 29.
- Cause : 47 fois le coup joué figurait dans la vue fusionnée par son évaluation gammonNet
  alors que le meilleur coup était celui de XG. XG évalue ses candidats faibles à une
  profondeur réduite (« 1-ply ») ; la fusion compare les rangs de profondeur entre moteurs
  (`AnalysisDepthRank` : gammonNet « 2-ply » = 2 > XG « 1-ply » = 1) et garde gammonNet. L'erreur
  devient alors « meilleur XG Roller − équité gammonNet ». Les 2 autres écarts valent 1 mp
  (arrondi : l'erreur stockée dans le blob est déjà arrondie).
- Coup joué absent de la référence : 0. La variante avec repli ne change donc rien ici.
- Somme des erreurs de ces 192 coups : **3 830 mp → 3 153 mp (−18 %)**.
- Écart après − avant (mp) : min −218, p1 −108, p10 −8, médiane 0, p90 +1, p99 +29, max +58.
- |écart| non nul : [1,5) 15 ; [5,10) 10 ; [10,20) 9 ; [20,50) 9 ; [50,100) 3 ; [100,200) 2 ;
  ≥ 200 1.

Catégories, seuils 20/80 (ceux de la base) — **11 changements** sur 192 :

| avant \ après | correct | erreur | blunder |
| --- | ---: | ---: | ---: |
| correct | 154 | 1 | 0 |
| erreur | 7 | 14 | 0 |
| blunder | 3 | 0 | 13 |

Catégories, seuils 50/100 (défauts) — **4 changements** sur 192 :

| avant \ après | correct | erreur | blunder |
| --- | ---: | ---: | ---: |
| correct | 169 | 1 | 0 |
| erreur | 1 | 10 | 0 |
| blunder | 2 | 0 | 9 |

Lecture : la règle actuelle gonfle surtout les erreurs (10 erreurs ou blunders sur 11
redeviennent « correct » à 20/80) ; trois « blunders » de la base n'en sont pas selon XG seul.

## Résultats sur `bmab-europe.db`

9 659 075 analyses de coups décodées (0 indécodable), toutes à une seule source ; aucune vue
fusionnée multi-moteurs, aucune position à plusieurs sources, donc aucun coup touché. Une base
d'import XG pur ne change pas : la règle ne concerne que les positions analysées par plusieurs
moteurs (import d'un même match depuis XG et GNUbg, analyse gammonNet ajoutée…).

## Ce que la mesure dit pour l'ADR

1. L'ampleur est faible en volume (0,3 % des positions d'une base réelle) mais forte par coup
   touché (un quart des erreurs changent, jusqu'à 218 mp), et invisible aux tests : c'est bien
   une règle silencieuse.
2. Le défaut ne vient pas seulement du mélange des équités mais de la **comparaison des
   profondeurs entre moteurs** : un « 2-ply » gammonNet n'est pas plus profond qu'un « 1-ply »
   XG. C'est lui qui fait entrer l'équité d'un autre moteur dans la liste.
3. Les bases antérieures à 2.58 mesurées n'ont aucune vue fusionnée multi-moteurs sans
   sources : le cas « sources perdues » existe en théorie, pas dans ces données.
4. Le coup joué absent de la source de référence ne s'est pas présenté ; la règle doit
   néanmoins le trancher (un moteur qui ne liste que ses N meilleurs candidats le produira).

### Règle proposée

- **Source de référence** d'une position : la première de `AllCheckerAnalyses` selon
  `SortCheckerSources` (XG, puis GNUbg, puis les autres ; la plus profonde d'abord dans un
  moteur). Sans `AllCheckerAnalyses`, la vue est sa propre source (`CheckerSourcesOf`).
- **Erreur d'un coup joué** = meilleur − équité **dans la source de référence seule**, classée
  comme le moteur la classe (`RankCheckerMovesDepthFirst`) : c'est la valeur de
  `move.decision_error_mp`, de `best_move_equity_error`, des statistiques, filtres et seuils
  ADR-0046.
- **Coup joué absent de la référence** : première autre source, dans le même ordre, qui l'a
  évalué, l'erreur calculée entièrement dans cette source ; aucune : non noté. Jamais
  d'erreur entre deux sources.
- **Vue fusionnée** : reste un affichage (avec sélecteur de source), n'écrit plus d'erreur ;
  ses `EquityError` ne sont plus lues pour noter un coup.
- **Vue fusionnée multi-moteurs sans sources** (bases antérieures à 2.58) : laissée telle
  quelle, faute de pouvoir reconstituer chaque moteur ; 0 cas mesuré.
- Recalcul : un pas de migration qui rejoue `RescorePlayedDecisions` sur les seules positions
  à ≥ 2 sources (192 ici), puis invalide leurs `match_stats` ; même pas côté PostgreSQL.
