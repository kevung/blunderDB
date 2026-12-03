# Audit du panneau Stats : plans de jeu, thèmes, « Set a goal »

Audit sans correctif, base d'une discussion. Rien n'est décidé ici.

- Base : copie de `~/src/bench-scale/bmab-europe.db` (16,5 M décisions, schéma 2.50.0),
  ouverte en lecture seule (`mode=ro`).
- Échantillon : une décision sur 50 (`move.id % 50 = 7`) dont l'erreur dépasse le seuil Erreur
  (`decision_error_mp >= 50`) : **16 657 erreurs** (12 429 de pions, 4 228 de videau).
- Le plan de jeu stocké est identique au recalcul par `engine.ClassifyGameType` du code actuel
  (0 écart sur 16 657) : l'audit juge bien les règles en vigueur.
- Outil : `outil_audit.go.txt` (à replacer dans `cmd/zzaudit/main.go` pour le relancer).
  Sortie brute, avec les 15 positions tirées par catégorie : `echantillons.txt`.
- Notation des diagrammes : `X` = joueur au trait, `O` = adversaire, chaque camp compté depuis
  **son propre** point de vue (`O[24:1]` = un pion adverse sur le point 1 de X).

## 1. Inventaire

### Où les catégories s'affichent

| Onglet | Bloc | Axe de classement |
|---|---|---|
| Dashboard | Plan d'étude (`StatsStudyPlan.svelte`) | famille = plan de jeu × thème, classée par MWC récupérable |
| Dashboard | Effet de l'étude (`StatsStudyEffect.svelte`) | mêmes familles |
| Dashboard | Biais (`StatsBiases.svelte`) | take/pass, doubles, blots — mesurés, hors de cet audit |
| Errors | Erreurs récurrentes (`StatsRecurringErrors.svelte`) | plan de jeu × nature × thème, classé par coût PR |
| Breakdown | Par plan de jeu (`StatsBreakdownsTab.svelte:26-29`) | plan de jeu seul (`unknown` masqué) |

Au plus 10 plans × (4 thèmes de pions + 4 cases de videau) = **80 groupes possibles**, plus un
groupe « sans thème » par plan. Pour un seul joueur de la base (7 276 erreurs), on compte
55 familles distinctes (videau regroupé en une seule), dont 49 ont au moins 5 erreurs : le
plan d'étude et les erreurs récurrentes en affichent des dizaines.

### Plans de jeu : `pkg/blunderdb/engine/gametype.go`

Un seul libellé par position, celui du joueur au trait, la première règle qui s'applique
l'emporte (`classifyForBlack`, l. 66-140). Les seuils sont dans `gametype.go:27-49` ; les jetons
sont dans `domain/domain.go:1361-1415`.

| Ordre | Plan | Ligne | Règle | Source |
|---|---|---|---|---|
| R1 | over | 68 | un camp a sorti 15 pions | gnubg |
| R2 | race | 73 | plus de contact | gnubg |
| R3 | bearin | 80 | pion le plus reculé de X ≤ 6 et O a une ancre dans le jan de X | convention |
| R4 | crunch | 87 | ≤ 6 pions de X hors de ses points 1-2, **pions sortis non comptés** | gnubg CLASS_CRASHED |
| R5 | backgame | 95 | ≥ 2 ancres de X dans le jan adverse (19-24) | concept sourcé |
| R6 | acepoint | 102 | ancre sur 24 seulement et X en retard de ≥ 20 pips | convention (20) |
| R7 | blitz | 110 | ≥ 3 points faits dans le jan de X et (O sur la barre ou un blot de O dans le jan de X) | convention (3) |
| R8 | primevprime | 118 | les deux camps ont ≥ 4 points consécutifs et `trapped()` des deux côtés | convention (4) |
| R9 | holding / mutualholding | 126 | ancre de X sur 18-21 ; « mutuel » si O en a une sur ses 18-21 | proposition P5 |
| R10 | contact | 139 | tout le reste, y compris l'ouverture | résiduel |

### Thèmes : `pkg/blunderdb/engine/explain.go`

Ils sont calculés à la volée pour chaque erreur (`sqlshared/stats_recurring.go:178-190`). Rien
n'est dit sous 60 mp (`ExplainMinCostMP`, l. 48). Le premier thème qui s'applique l'emporte.

| Ordre | Thème | Ligne | Règle |
|---|---|---|---|
| 1 | gammon | 88 | le meilleur coup a ≥ 4 pp de **gains** gammon de plus (`PlayerGammonChance`) |
| 2 | blots | 100 | le coup joué laisse ≥ 2 blots de plus que le meilleur |
| 3 | point | 105 | le meilleur coup a **au moins un** point de jan de plus |
| 4 | passive | 115 | le meilleur laisse plus de blots et gagne ≥ 3 pp de victoires |
| videau | 4 cases | `ExplainCube` l. 133 / `cubeTheme` | direction de l'erreur (sens mécanique, juste par construction) |

### Plan d'étude : `storage/study_plan.go`

Une famille entre dans le plan avec au moins 5 erreurs (`StudyPlanMinErrors`, l. 18) et un
intervalle de MWC récupérable au-dessus de 0. Les autres familles sont listées comme
« provisoires » (`StatsStudyPlan.svelte:127`).

## 2. Précision mesurée

On a tiré 15 positions par catégorie et jugé chacune à l'œil : juste, faux ou douteux. La
colonne « Proxy » applique un critère automatique à **toute** la catégorie, pour vérifier
l'échantillon.

### Plans de jeu (150 positions)

| Plan | Part des erreurs | Juste | Faux | Douteux | Taux de faux | Proxy, sur toute la catégorie |
|---|---:|---:|---:|---:|---:|---|
| race | 1,9 % | 15 | 0 | 0 | 0 % | — |
| bearin | 0,4 % | 15 | 0 | 0 | 0 % | — |
| holding | 10,5 % | 11 | 0 | 4 | 0 % | 14 % des positions : X en avance de ≥ 10 pips |
| mutualholding | 4,3 % | 12 | 0 | 3 | 0 % | 30 % des positions : X en avance de ≥ 10 pips |
| backgame | 3,2 % | 12 | 2 | 1 | 13 % | 28 % des positions : retard < 40 pips |
| crunch | 1,0 % | 9 | 5 | 1 | 33 % | 56 % ont déjà sorti des pions |
| blitz | **26,6 %** | 6 | 6 | 3 | 40 % | 60 % sans pion adverse sur la barre |
| acepoint | 3,4 % | 3 | 6 | 6 | 40 % | — |
| primevprime | 2,8 % | 4 | **11** | 0 | **73 %** | 59 % sans pion réellement enfermé derrière une prime |
| contact | **45,9 %** | 11 | 4 | 0 | 27 % (plan manqué) | catégorie résiduelle |
| **Total** | | 98 | 34 | 18 | **23 %** | pondéré par le volume : **≈ 27 %** des erreurs mal nommées |

Pourquoi les faux, règle par règle :

- **primevprime**, défaut du code. `trapped()` (`gametype.go:270-289`) vérifie seulement qu'un
  point adverse fait se trouve devant le pion le plus reculé, sans regarder où est la prime.
  Il répond donc presque toujours oui en jeu de contact. Exemples : n°1, 9, 12 et 15 ; dans
  aucun, le pion n'est derrière la prime.
- **blitz**. (a) X est lui-même sur la barre, attaqué et non attaquant (n°1 avec deux pions
  sur la barre, n°4). (b) L'adversaire tient une ou deux ancres dans le jan de X : il ne peut
  plus être blitzé (n°5, 6, 9, 14). (c) Trois points faits suffisent, et n'importe quel blot
  adverse resté en arrière compte : en début de partie, cela désigne n'importe quel pion arrière
  dédoublé.
- **acepoint**. La règle se déclenche en début de partie, quand X n'a simplement pas encore bougé
  ses pions arrière et que l'adversaire a pris 20 pips d'avance sur quelques jets (n°1, 4, 5, 6,
  11). Elle ne voit pas non plus qu'une ancre sur le 18 fait de la position un holding game (n°15).
- **crunch**. Comme les pions sortis ne sont pas comptés, une prise pendant la sortie (bear-off
  avec contact, 5 à 8 pions sortis) est classée crunch (n°2, 6, 8, 12, 14). Le commentaire de
  `activeCheckers` dit l'inverse de l'effet obtenu.
- **backgame**. Deux ancres prises tôt, avec un retard de 10 à 12 pips, ne font pas un backgame
  (n°11, 14).
- **contact**. La catégorie fourre-tout absorbe 46 % des erreurs sans rien en dire. Elle cache
  aussi des plans nets que les règles ratent : rentrer ses pions face à une ancre alors que le
  pion le plus reculé de X dépasse encore le 6 (n°5, 9), un jeu sur le point 2 (n°13, la règle
  ne connaît que le 24), jouer contre un backgame (n°7).

### Thèmes de pions (60 positions)

| Thème | Erreurs de pions | Juste | Faux | Douteux | Taux de faux | Proxy, sur toute la catégorie |
|---|---:|---:|---:|---:|---:|---|
| gammon | 15,4 % | 9 | 3 | 3 | 20 % | 20 % : le meilleur coup gagne autant ou plus de victoires que de gammons ; 5 % : X est à 1 point du match, ses gammons ne comptent pas ; 27 % : « blots » ou « point » s'appliquait aussi |
| blots | 9,1 % | 12 | 0 | 3 | 0 % | — |
| point | 5,8 % | 14 | 0 | 1 | 0 % | 35 % : un seul point d'écart et le coup joué a aussi plus de blots |
| passive | 13,1 % | 11 | 0 | 4 | 0 % | — |
| **aucun** | **56,5 %** | | | | | erreurs non expliquées |

Les thèmes sont fiables quand ils parlent : 3 faux sur 60, soit 5 %, tous « gammon » (n°1, 10
et 13, où la perte de victoires domine). Mais ils ne parlent que pour 43 % des erreurs de
pions. Le défaut est l'ordre des règles : gammon passe avant blots et point, et la règle ne
regarde que les gains gammon, jamais les gammons concédés.

## 3. Recouvrements et catégories vides

**Plans de jeu.** 2 078 erreurs sur 16 657 (12,5 %) satisfont plusieurs règles ; seul l'ordre
décide de leur libellé :

| Recouvrement | Erreurs | Gagnant |
|---|---:|---|
| blitz + holding | 1 007 | blitz |
| blitz + primevprime | 393 | blitz |
| backgame + holding | 319 | backgame |
| primevprime + holding | 135 | primevprime |
| acepoint + blitz | 121 | acepoint |
| backgame + blitz | 118 | backgame |

**Catégories quasi vides.** Sur toutes les erreurs : bearin 0,4 %, crunch 1,0 %, race 1,9 %
(les erreurs de course sont petites et passent rarement le seuil). Les familles de la course
sont vides par construction : course × blots, course × point et course × gammon totalisent
5 erreurs sur 16 657, et un blot ne coûte rien sans contact. `over` n'apparaît jamais ;
`unknown` est masqué dans Breakdown mais reste possible ailleurs.

**Concentration.** Contact et blitz regroupent 72,5 % des erreurs : sur dix plans, deux portent
presque tout, et l'un des deux est faux deux fois sur cinq.

**Thèmes.** Le coût est déjà découpé par direction pour le videau. Pour les pions, gammon
masque blots ou point dans 27 % de ses cas.

## 4. « Set a goal » (onglet Progression)

### Ce que le code fait

`StatsProgressionTab.svelte:35-75, 193-226` et `services/goalService.js` : l'utilisateur saisit
une cible de PR et un nombre de semaines, qui sont stockés dans les métadonnées de la base
(`goal_pr`, `goal_weeks`, `goal_set_at`). La page affiche ensuite le PR courant et une tendance
calculée par moindres carrés.

### Ce qui ne marche pas

Deux défauts bloquants, reproduits par un test jetable sur une base `:memory:` qui rejoue le
chemin de `saveGoal` :

1. **Appliquer échoue toujours.** `saveGoal` relit `LoadMetadata()`, y ajoute la cible, puis
   renvoie tout le dictionnaire à `SaveMetadata`. Or `LoadMetadata` contient `database_version`,
   une clé réservée au schéma depuis d4d180783 (2026-10-25), et `SaveMetadata` refuse alors
   toute l'écriture : `storage: invalid argument: key "database_version" is reserved to the
   schema` (`sqlshared/metadata.go:80`). Côté interface, `applyGoal` n'a pas de `catch`. Le
   formulaire reste ouvert sans aucun message : l'utilisateur clique « Apply » et rien ne se
   passe. `clearGoal` échoue de la même manière.
2. **Même enregistrée, la cible ne serait jamais relue.** `LoadMetadata`
   (`database/db_schema.go:97-120`) ne renvoie que `user`, `description`, `dateOfCreation` et
   `database_version` ; c'était déjà le cas à la création de la fonctionnalité (requête
   `WHERE key IN (...)`, afcd0be62). `loadGoal` ne lit donc jamais de cible : l'objectif n'a
   jamais survécu à un changement d'onglet. `TestMetadata_HeaderKeys` vérifie justement que
   les autres clés sont filtrées. Les tests de `goalService.test.js` ne portent que sur
   `suggestTarget` et `trend`, jamais sur l'enregistrement.

### Ce qui n'est pas clair, une fois réparé

- L'échéance en semaines n'est utilisée nulle part : la projection porte sur la moitié du
  nombre de matchs (`pointsAhead = n/2`, l. 57), pas sur des semaines.
- Le « PR courant » est celui du **dernier match** seul, une valeur très bruitée. « Reached »
  s'affiche après un seul bon match.
- La tendance porte sur tous les matchs du filtre, pas sur la période écoulée depuis
  `goal_set_at`.
- L'objectif appartient à la base, mais la série dépend du filtre Stats. Sans filtre joueur,
  elle mélange tous les joueurs de la base (cas d'une base de référence).
- Aucune ligne de cible n'apparaît sur les graphiques : l'objectif n'est qu'une phrase, ce qui
  va contre la préférence pour des mécanismes plutôt que de la prose.
- Avec la métrique « perte de MWC », l'objectif reste exprimé en PR sans que la page le dise.

## 5. Pistes de refonte (à discuter)

### A. Moins de plans, mais fiables

Garder les plans sourcés ou mesurés juste à ≥ 85 % : race, bearin (à renommer « rentrée ou
sortie face à une ancre »), holding, mutualholding, backgame. Corriger crunch en comptant les
pions sortis. Verser blitz, primevprime et acepoint dans contact tant que leurs règles ne sont
pas refaites. Les familles passent de 80 à environ 40.

- Coût : faible. Règles dans `gametype.go`, `GameTypeRulesVersion` relevé, `blunderdb repair`
  recalcule la colonne (pas de changement de schéma). Les jetons restent lisibles dans les
  filtres enregistrés. Documentation et 8 `.po` pour les libellés retirés.
- Risque : contact grossit encore (vers 75 % des erreurs) ; il faut le découper (piste C).

### B. Règles refaites et calibrées, avec un jeu de référence en CI

- **blitz** : X n'est pas sur la barre, O n'a aucune ancre dans le jan de X, au moins 2 pions
  de O sont sur la barre ou en blot dans ce jan.
- **primevprime** : un pion réellement derrière chaque prime (critère `realTrap` de l'outil).
- **acepoint** : O a avancé (phase hors ouverture, ou au plus N pions de O hors de son jan),
  ancre sur 24 ou 23.
- **crunch** : compter les pions sortis.

Les 150 positions jugées ici deviennent la graine d'un fichier sous `testdata/`, avec un seuil
de précision par plan vérifié par un test.

- Coût : moyen. Il faut juger environ 300 positions de plus, et chaque futur seuil devient
  mesurable. Même recalcul par `repair` que pour la piste A.

### C. Classer par des critères mesurables et montrer la confiance

- Remplacer l'axe « plan de jeu » des familles par des axes que la position mesure sans
  interprétation : phase (déjà stockée), écart de pips par tranche, ancres tenues ou subies,
  pions sur la barre.
- Chaque catégorie affiche son critère comme une étiquette (« ≥ 3 points · adversaire sur la
  barre ») et sa précision mesurée sur le jeu de référence.
- Une catégorie sous le seuil reste masquée par défaut, et le plan d'étude se limite aux 8
  thèmes ; le plan de jeu devient un filtre secondaire.
- Coût : élevé. Interface, i18n en 9 langues, manuel, nouveau calcul de familles côté storage
  (parité CLI, GUI et serveur). C'est la piste la plus alignée sur « des mécanismes, pas de la
  prose » et sur un joueur de match.

### Pour « Set a goal », quelle que soit la piste

- Faire passer l'objectif par une API dédiée sur `Database` (lecture et écriture des trois
  clés), exposée au CLI, au GUI et au serveur, au lieu du dictionnaire d'en-tête. Afficher
  l'erreur si l'écriture échoue. Ajouter un test qui enregistre puis relit l'objectif.
- PR courant = moyenne glissante des N derniers matchs.
- Projection à l'échéance en semaines, sur les matchs joués depuis `goal_set_at`.
- Ligne de cible tracée sur le graphique par match.
- Coût : faible. Une demi-journée et un test.

## 6. Piste A appliquée : remesure

Règles `heuristique_v2` (`gametype.go`) : blitz, primevprime et acepoint ne sont plus calculés
(jetons toujours acceptés par `gt:` et `--game-type`) ; crunch compte les pions sortis comme
hors des points 1 et 2 ; bearin se lit « rentrée ou sortie face à une ancre ». Même échantillon
(16 657 erreurs, `move.id % 50 = 7`), même outil, sur une copie de la base. Les 150 positions
jugées au §2 sont reclassées : celles qui gardent leur plan gardent leur verdict ; les 9 qui
entrent dans holding ont été jugées à leur tour (5 justes, 3 douteuses, 1 fausse : blitz n°15,
X attaque un adversaire sur la barre). Le taux de faux pondéré combine le verdict de chaque
provenance avec son volume.

| Plan | Avant : part | Après : part | Après : jugées (J/F/D) | Taux de faux, avant → après |
|---|---:|---:|---:|---:|
| race | 1,9 % | 1,9 % | 15 / 0 / 0 | 0 % → 0 % |
| bearin | 0,4 % | 0,4 % | 15 / 0 / 0 | 0 % → 0 % |
| holding | 10,5 % | 16,6 % | 16 / 1 / 7 | 0 % → ≈ 7 % (pondéré : 920 venus de blitz × 1/5) |
| mutualholding | 4,3 % | 5,0 % | 12 / 0 / 3 | 0 % → ≤ 13 % (109 venues de blitz et primevprime, non tirées) |
| backgame | 3,2 % | 3,2 % | 12 / 2 / 1 | 13 % → 13 % |
| crunch | 1,0 % | 0,5 % | 9 restantes, 0 fausse | 33 % → 0 % ; proxy « pions sortis ou ≤ 6 en jeu » 56 % → 10 % |
| blitz, primevprime, acepoint | 32,8 % | 0 % | — | 40-73 % → retirés |
| contact | 45,9 % | **72,5 %** | — | 27 % → ≈ 33 % de plans manqués (estimation) |

Transitions (erreurs) : blitz → contact 3 412, → holding 920, → mutualholding 98 ;
primevprime → contact 388, → holding 74, → mutualholding 10 ; acepoint → contact 544,
→ holding 22, → mutualholding 1 ; crunch → contact 81 (les 5 faux du §2 en font partie).
L'estimation pour contact ajoute aux 27 % d'avant les vrais blitz (environ la moitié des
blitz versés), ace-point et amorces qui y tombent désormais.

- Familles : 58 distinctes, 52 avec au moins 5 erreurs → **40 distinctes, 33** avec au moins 5.
- Tout plan nommé reste sous 15 % de faux ; holding et mutualholding portent la marge
  d'incertitude des positions versées.
- Contact pèse maintenant près des trois quarts des erreurs : la piste C (le découper par des
  critères mesurables) est la suite attendue.
- Une base étiquetée par `heuristique_v1` est ré-étiquetée à l'ouverture (clé de métadonnée `game_type_rules`, cache dérivé jamais exporté) : en tâche de fond avec progression sur le bureau, avant la commande en CLI, au démarrage du serveur (SQLite et PostgreSQL).
