# Étude : s'affranchir de l'efficacité de videau fixe en match (#1057)

Étude en lecture seule, 2026-12-05. Aucun fichier du dépôt n'a été modifié, rien n'a été exécuté
dans puretd. Un seul calcul a tourné, un dénombrement en Python dans le scratchpad (§1.4).
Repères : blunderDB `main` à 2d7bfcc0c ; gammonNet `~/src/gammonNet` à 3c73ece ; puretd au
commit 8761df7 (clone en lecture seule).

Les marques **[ÉTABLI]** (lu dans le code ou un document, avec la référence) et **[ESTIMATION]**
(avis ou ordre de grandeur, jamais mesuré) séparent ce qui est sûr de ce qui ne l'est pas.

---

## 0. En bref

1. **L'amont a déjà instruit trois des quatre options.** Ce n'est pas un terrain vierge :
   - (a) est la fiche **T75** de `~/src/gammonNet/PLAN.md:1393-1420`. Elle prévoit le PR-cube par
     classe, puis x1/x2, puis **x = f(pip) en course**, puis une surcouche de volatilité.
     Elle est ouverte, mais aucune mesure T75 n'existe dans `docs/mesures/`.
   - (c) est tranchée sur le plan de l'architecture par l'**ADR-0002 de gammonNet**
     (`docs/adr/0002-fusion-tardive-du-score.md`, acceptée le 2026-08-28) : le score et le videau
     entrent par une **tête après le goulot**, jamais dans le tronc. C'est l'inverse de puretd, qui
     concatène les entrées de videau au tronc.
   - La **preuve d'existence en course** est faite, en money : T80 (`docs/mesures/2026-09-02-T80-videau-exact-distille.md`).
     Un petit réseau cubeful distillé de la table exacte divise par 116 à 1 352 la perte moyenne
     de Janowski aux x mesurés, dans le domaine bilatéral.
   - (b) est **écartée par écrit** : spec `t34-videau-spec.md:312`, « Hors périmètre, décidé :
     le branchement explicite des actions de videau dans l'arbre ». Le motif invoqué est inexact
     (§2.b).
2. **Le x actuel n'a pas été ajusté sur ce genre de position.** Il est ajusté **en money**, sur
   des bearoffs **sans gammon** d'au plus 11 pions par camp (`gnubg_ts6x11.bd`), et par
   **moindres carrés sur tout l'intervalle de p** (`docs/mesures/2026-08-07-T34-ajustement.md`).
   Les résidus y sont structurés, de RMS 0,05 et de max 0,41 au videau centré. La position
   de #1057 a 15 pions par camp, se joue à un score, et la décision se prend à un seuil.
   Trois écarts au domaine d'ajustement, donc. Aucun ne prouve à lui seul la faute de x.
3. **La seule option qui supprime Janowski, c'est (c), ou (d) là où elle s'applique.**
   (b) ne fait que repousser Janowski aux feuilles. gnubg le montre sur #1057 lui-même : il fait
   du videau à chaque nœud, et se trompe encore à 3 et 4 plis.
4. **Recommandation.** Commencer par (d) en petit : une **table exacte de course avec videau
   au score**, sur un domaine réduit. Elle sert d'**oracle sans variance au score**, ce qui
   manque aujourd'hui (tout le videau de match n'est jugé que par ressemblance à gnubg). Ensuite (a) en
   course, calibrée sur cet oracle (T75 étape 3). Ensuite (c) en course (T80 étendu au score).
   (c) en contact vient en dernier, seulement si la carte d'erreur le justifie. (b) ne passe
   qu'avec des feuilles apprises.

---

## 1. Ce qui est établi sur le moteur actuel

### 1.1 Où x entre

- `DefaultEfficiency(owner)` rend 0,566 (possédé), 0,687 (adverse) ou 0,688 (centré),
  `pkg/blunderdb/engine/gammonnet/cube.go:129-138` [ÉTABLI].
- Le modèle est linéaire en x à état et niveau fixés.
  - En money : `janowskiEquity` mélange le mort et le vivant, `cube.go:175-210`.
  - En match : `levelBlend` vaut `(1−x)·dead + x·live`, `cube.go:441-443`.
  - Les points de rupture du vivant se résolvent avec `blend = −1`, c'est-à-dire
    **indépendamment de x** (`resolveLevels`, `cube.go:591-596`) [ÉTABLI].
  - Conséquence : **un x implicite se calcule en forme close** par position et par état,
    `x* = (E_oracle − E_dead)/(E_live − E_dead)`. Utile pour (a), voir §2.a.
- La décision `DecideEx` passe par deux branches :
  - money : `eND`/`eDT` aux lignes `cube.go:803-804`, `eDT` lu au x du **possesseur courant** ;
  - match : `cube.go:844-845`, `levelBlend(&levels[1], …, CubeOpponent, efficiency)` [ÉTABLI].
- Les appelants qui lisent x [ÉTABLI] :
  - `domaineval.go:122` (`cfg.CubeX`) et `domaineval.go:527` (décision) ;
  - `cubematrix.go:257` et `rollmap.go:360` ;
  - `internal/gui/gammonnet_eval.go:408` ;
  - le paquet de rollouts, `pkg/blunderdb/engine/rollout/game.go:163,172,341` ;
  - la politique du Duel, qui a **sa propre copie** `policyEfficiency`, `policy.go:87-94`.

### 1.2 La recherche

- Expectiminimax scalaire : `V(pos,k) = Σ w(roll) · max(−V(play,k−1))`, `search.go:25-27` ;
  implémenté dans `positionEquity`, `search.go:837-877` [ÉTABLI].
- Chaque **feuille** passe par le modèle de videau :
  - `nodeValue` appelle `Value(probs, owner, state, s.cfg.CubeX)`, `search.go:818-827` ;
  - `CubeX` est **fixé à la racine** et `CubeOwner` miroité à chaque pli, `search.go:120-134`,
    avec le miroir aux lignes `search.go:566-567, 629-630, 900` ;
  - ADR-0023 et ADR-0029 en font la règle [ÉTABLI].
- **Aucune branche double/prise/passe dans l'arbre** (ADR-0023 règle 1). Le tri des
  candidats (`rankPlaysShallowKeep`, `valueSweep`, `search.go:546-577, 800-809`) utilise déjà
  la valeur cubeful [ÉTABLI].
- **La décision de videau à N plis n'est pas un calcul de videau à N plis.**
  - `Searcher.Probs`/`probsAt` (`search_probs.go:55-135`) moyenne les **cinq probabilités** le
    long du meilleur coup.
  - Puis `evaluateCube` applique Janowski à cette distribution moyenne, au x de la racine
    (`domaineval.go:506-528`) [ÉTABLI].
  - C'est la phrase de l'issue : « au-dessus de 0-ply, la formule est appliquée aux
    probabilités calculées plus profond ».
- Le cache porte sur la **position seule** et stocke les cinq probabilités
  (`leafValue`, `search.go:1025-1036`). C'est légitime parce que les probabilités ne dépendent
  ni du score ni du videau (ADR-0002 amont, « T3A l'a prouvé au bit ») [ÉTABLI].
- Élagage : un réseau de tri 196→32→5, distillé du réseau principal (`search.go:56-70`), puis
  le filtre en triplet par profondeur (`search.go:79-91`) [ÉTABLI].
- Le port n'utilise **pas** la table bilatérale aux feuilles, alors que l'amont le fait
  (`search.go:813-817` ; ADR-0023 règle 5) [ÉTABLI].

### 1.3 Les règles qui encadrent tout changement

- **Le port suit l'amont.** Un changement du modèle de videau atterrit d'abord dans `gn_cube.c`
  et sa spec, puis ici, puis dans `testdata/cube_gold.bin` (`gammonnet/CLAUDE.md`, première
  puce). Il faut un nouveau `EngineVersion` (`domaineval.go:24`, `policy.go:20`), et toutes
  les analyses stockées deviennent périmées (ADR-0032 règle 3) [ÉTABLI].
- **ADR-0029** : x indexé par état du videau, lu à la racine. Le x par branche a été jugé
  négligeable : 669 décisions, 0 verdict basculé. **Cette mesure porte sur un x par
  possesseur, pas sur un x par position.** Elle ne dit rien contre (a) [ÉTABLI].
- **ADR-0022** rejette « une récursion cubeful à la racine de Decide », réouvrable seulement
  « comme amélioration sur une base correcte » [ÉTABLI].
- **ADR-0009 règle 4** : dans le régime de course, un verdict n'est jamais *estimé*
  (« No summary statistic, calibrated Janowski model … produces a verdict »). Un verdict issu
  d'une recherche qui joue la trajectoire est une autre méthode [ÉTABLI].
  - Un x de course calibré reste dans le cadre, puisqu'il sert une recherche.
  - Le texte est pourtant proche : à relire avant de le présenter comme un « modèle de course
    calibré » [ESTIMATION].

### 1.4 La position de #1057

- XGID `-BBBBCD------------acdcbb-:0:0:-1:00:0:2:0:5:0` [ÉTABLI, issue].
  - Les deux camps sont **entièrement dans leur jan**, 15 pions chacun (59 et 52 pips).
  - C'est un bearoff pur, hors du domaine bilatéral TS-06-11 (≤ 11 pions par camp ;
    C(17,6)² ≈ 1,5·10⁸ paires, cohérent avec 1,23 Go à 8 octets, ADR-0009).
- Dénombrement fait ici (`/tmp/claude-1000/s/613648936318/scratchpad/calc/reach.py`) : les
  positions *dominées*, majorant des positions atteignables, sont **32 221 × 16 732 ≈ 5,4·10⁸
  paires** [ÉTABLI pour le dénombrement ; c'est un majorant de l'atteignable].
- gammonNet 2-ply : ND +0,795, D/T +0,955, donc D/T. Rollout cubeful gnubg (12 960 parties) :
  ND ≈ +0,873, D/T ≈ +1,04, donc D/P. gnubg se trompe de justesse à 3 et 4 plis (ses
  commentaires) [ÉTABLI, issue #1057].
- Avec x = 0,6, `Decide` redonne gnubg 0-ply. C'est le test de la branche
  `fix/gammonnet-1057`, commit f9f95396c, `cube_shortrace_test.go` [ÉTABLI].

### 1.5 Ce qui existe en amont et qui sert directement

| Pièce | Où | Utilité |
|---|---|---|
| Ajustement de x et ses résidus par tranche de p | `docs/mesures/2026-08-07-T34-ajustement.md`, `bench/fit_efficiency.py` | réutilisable pour x(traits) |
| Décision à profondeur contre décision exacte (money) | `bench/cube_at_depth.py`, `docs/mesures/2026-08-08-T34-arbre.md` | banc sans variance |
| Rollout cubeful et au score de gammonNet | `src/gn_rollout.h/.c` (videau vivant, match, troncature) | arbitre « maison », avec son biais |
| Rollouts cubeful de blunderDB | `pkg/blunderdb/engine/rollout/` (ADR-0060) | déjà dans l'app ; décisions de videau internes par Janowski à x fixe (`game.go:172`) |
| Réseau cubeful de course distillé (money) | T80, `models/bearoff_cubeful_code16_256_128.bin` | gabarit de (c) en course |
| Plan du « videau appris » | `docs/etudes/2026-08-19-*.md` (T43-T48, T60-T69), ADR-0002 | architecture, risques, coûts déjà instruits |

T39 a mesuré les deux défauts du chemin actuel : **sous-double de course** et sur-double des
fenêtres fines de contact (`docs/mesures/2026-08-08-T39-fin.md:107-112`) [ÉTABLI]. #1057 est
de la même famille, une course mal jugée par un x global. C'est un rapprochement, pas une
mesure [ESTIMATION].

---

## 2. Question 1 : les quatre chantiers

### (a) Une efficacité qui dépend de la position

**Principe.** Remplacer `DefaultEfficiency(owner)` par `x(owner, traits)`. Les traits sont
course ou contact, pips des deux camps, écart, nombre de pions, nombre de jets restants
(lisible dans la table unilatérale), et éventuellement le score. Deux variantes :

- **x1/x2** (T75 étape 2) : une efficacité pour le doubleur, une pour le preneur.
  Elle cible exactement le seuil D/T/D/P de #1057.
- **régression de x\***. Le modèle étant linéaire en x (§1.1), chaque point d'oracle donne un
  x\* en forme close, par état. On ajuste x = f(traits) par moindres carrés **pondérés près
  des seuils de décision**, pas sur tout l'intervalle de p : l'ajustement T34 minimise la RMS
  globale, alors qu'on se trompe aux seuils.

**Données.**
- Money : la table bilatérale exacte, déjà utilisée par T34 (10 000 positions, minutes)
  [ÉTABLI pour l'existant].
- Au score : **pas de référence exacte aujourd'hui.** Il faut ou bien (d) en petit (§2.d), ou
  bien des rollouts. Les rollouts gnubg sont permis comme **oracle de mesure** (CLAUDE.md
  amont, l. 46).
- Mais la spec exige que x soit « ajusté … contre les équités cubeful exactes … jamais repris
  d'un autre moteur » (`t34-videau-spec.md:113-114`), et T75 que les efficacités restent
  « mesurées sur nos données ».
- **Ajuster x sur des rollouts gnubg est donc une zone grise de la règle.** Je le
  déconseille : mieux vaut nos rollouts (`gn_rollout`, ou le paquet `rollout` de blunderDB),
  ou mieux encore l'oracle exact (d).

**Entraînement.** Aucun : une régression à quelques paramètres. Des heures de calcul
d'oracle [ESTIMATION].

**Inférence.** Négligeable. Quelques traits par feuille (pips en O(26), drapeau de contact)
contre une passe réseau. La chaîne de niveaux ne dépend pas de x (§1.1), donc **aucun
`levelSolve` de plus** [ÉTABLI pour l'indépendance ; ESTIMATION pour « négligeable »].

**Risques.**
- (1) Le plafond structurel subsiste. Un scalaire mesure mal la **dispersion**, et deux
  positions de mêmes cinq probabilités peuvent appeler des décisions opposées (plan amont,
  `2026-08-19-plan-videau-appris.md` §3).
- (2) Le saut de x à la frontière contact/course crée des discontinuités dans l'arbre, que
  le choix de coups peut exploiter. Il faut une fonction continue des traits.
- (3) Le cube gold, les deux corpus gold et `EngineVersion` bougent, toutes les analyses
  deviennent périmées.
- (4) Les règles écrites : ADR-0029 est à réviser, ADR-0009 règle 4 à relire (§1.3).
- (5) Le surajustement à la course courte sans gammon : la composante gammon n'a **aucune
  référence exacte** (T34-ajustement, fin).

**Mesure du gain.**
- Sur l'oracle exact (d) au score, et sur la table bilatérale en money : accord de verdict sur
  les décisions contestées, perte d'équité moyenne et pire cas, avant et après, sans variance.
  C'est le protocole de `bench/cube_at_depth.py`.
- Puis, hors domaine exact (15 pions, courses longues), contre un **corpus de rollouts
  cubeful** stratifié par classe, longueur de course et score. Pour chaque décision : erreur
  d'équité de l'action choisie mesurée par le rollout, intervalle bootstrap.
- Seuls les rollouts dont l'erreur standard est très inférieure à la marge de la décision
  sont retenus. Sur #1057 : SE 0,01 % de MWC pour une marge de 0,37 %, donc décisif.
- Contrôle de non-régression en contact : le corpus T70 et les tête-à-tête T98, si x ne bouge
  qu'en course, ce contrôle doit être nul.

### (b) Le videau à chaque nœud de la recherche (« cubeful n-ply »)

**Principe.** Chaque nœud rend un **petit vecteur** de valeurs, une par état de videau
atteignable (centré à c ; possédé ou adverse à 2c, …), au lieu d'un scalaire. À un nœud
avant le jet où le joueur au trait peut doubler, on prend `max(ND, min(DT, DP))`, avec DT
lu sur le sous-arbre au niveau 2c, adversaire possesseur.

Les feuilles restent `Value()`, donc **Janowski au x des feuilles**. C'est ce que fait
gnubg, d'après sa documentation publique : je n'ai pas lu son code et ne le lirais pas, voir
la règle amont `PLAN.md:241` et T75 « Exclut ».

**Données et entraînement.** Aucun.

**Inférence** [ESTIMATION].
- Les passes réseau ne changent pas : les probabilités et le cache sont partagés entre états.
- L'arithmétique de videau est multipliée par le nombre d'états suivis, environ 2 à 4. En match
  elle pèse déjà 35 % du temps feuille, avant la forme close (ADR-0032, contexte).
- Ordre de grandeur : +30 à +100 % de temps par décision au score, moins en money.
- La décision racine coûte au plus une recherche ; la marche `probsAt` disparaît.

**Risques.**
- (1) **Le gain sur #1057 est douteux.** gnubg fait exactement cela et se trompe encore à 3
  et 4 plis (commentaires de l'issue). La profondeur repousse Janowski d'un pli sans
  l'éliminer [ÉTABLI pour gnubg sur cette position ; la généralisation est une ESTIMATION].
- (2) Dans le domaine exact, la profondeur n'a fait basculer **aucun** verdict sur 8 000
  (T34-arbre, étape 3a). C'était la propagation des probabilités, pas le videau dans
  l'arbre, mais c'est un indice.
- (3) Chantier large : spec §8 à réviser, ADR-0022, ADR-0023 règle 1 et ADR-0029, `probsAt`
  et `positionEquity` à réécrire en vecteurs, les deux gold et les tests de parallélisme
  (`TestParallelSearchFingerprint`) à refaire.
- (4) Le motif écrit dans la spec (« aucun moteur de référence documenté ne le fait pour
  l'évaluation », `t34-videau-spec.md:312-314`) est contredit par gnubg, qui le documente.
  La décision d'exclure tient peut-être, mais pas pour ce motif.

**Mesure du gain.** Le même corpus de rollouts que (a), à profondeur égale. Écart de verdict
contre rollouts entre « Janowski sur probabilités moyennées » et « videau dans l'arbre »,
même x. Le coût est chronométré (règle 3 de l'amont : une performance se mesure).

### (c) Un réseau qui sort directement l'équité avec videau, étendu au match

**Principe.**
- puretd : un réseau à 200 entrées (196 plus le one-hot du possesseur, 3 bits, plus
  `is_cube_action`), une sortie équité par unité de videau.
  - Décision : `V(ND)` contre `2·V(videau chez l'adversaire)`, passe si `> 1`
    (`td_agent.py:942-959`, `c_api/puretd.c:121-127`).
  - Les décisions de videau sont de vraies transitions de TD : l'échantillon
    `(état, persp, is_cube_action=1)` a pour cible la valeur de l'action choisie
    (`trainer.py:162-191`) [ÉTABLI].
- Pour le match, deux voies.
  - **Option A** (puretd, Lin) : contexte à l'entrée du tronc. Le contexte, c'est les
    distances au but, Crawford ou post-Crawford, le niveau du videau en log₂ et le
    possesseur. ~63 entrées de contexte selon l'étude amont.
  - **Option B** (ADR-0002 amont, **déjà décidée**) : tronc aveugle au score, goulot étroit
    (5 probabilités plus quelques auxiliaires, dont la volatilité sur 21 jets), puis une tête
    `(goulot + contexte) → 64 → MWC` sous chaque état de videau.
- **La sortie doit être la MWC**, ou l'équité normalisée, qui en est une fonction affine.
  L'astuce « ×2 » du money (une valeur par unité de videau) **ne vaut plus** : en match la
  MWC n'est pas homogène en l'enjeu.
  - Il faut évaluer la tête au niveau 2c, adversaire possesseur.
  - C'est exactement la chaîne de niveaux de `buildLevels` (`cube.go:535-597`), que le réseau
    remplacerait.

**Données et entraînement**, trois voies dans l'ordre de coût croissant [ESTIMATION sauf
mention] :

1. **Distillation en course depuis l'oracle exact (d).** C'est T80 au score. T80 en money
   l'a fait sur une petite architecture (code de disposition 16, tronc 256-128) [ÉTABLI pour
   la money]. Des heures CPU.
2. **Tête seule, tronc gelé** (marches 1 et 2 de l'ADR-0002). Cible : rollouts maison au score,
   ou TD sur des parties de match jouées par le moteur actuel. Des jours.
3. **Self-play de matchs complet** (marche 3, fermée par l'ADR-0002 tant que 1 et 2 n'ont rien
   montré). Ordre de grandeur, puretd en money : le cubeful depuis un tronc cubeless mûr,
   c'est ~2 M + 25 M + 12 M + 115 M + 44 M ≈ **2·10⁸ épisodes**
   (`experiments/retraining/README.md:168-200`), en plus de l'échelle DMP et cubeless [ÉTABLI
   pour le chiffre]. Le score ajoute une dimension, et la variance d'une mesure de match est
   bien plus forte : l'étude amont parle de ~250 000 parties pour un seul point de
   comparaison. Semaines à mois de machine.

**Inférence.**
- Option B : un tronc plus une tête par contexte, ~1 % du tronc par tête (comptage amont de
  MACs, pas une mesure) ; le cache reste valide.
- Option A : une passe de tronc par contexte (ND, DT, et chaque contexte de l'arbre), et le
  cache doit porter le contexte. Son gain mesuré de ×3,41 est en jeu (ADR-0002 amont).

**Risques.**
- (1) **Silencieux** : le réseau rend des MWC plausibles hors de sa distribution
  d'entraînement (règle 2 de l'amont). Un score rare, comme le post-Crawford à 1-away/9-away,
  peut être faux sans signe.
- (2) La cohérence sous recherche : un videau excellent à 0-ply peut se dégrader à 2-ply
  (T36 l'a mesuré pour les pions).
- (3) La MET implicite peut dériver de Kazaross-XG2. La garder comme **instrument**, jamais
  comme entrée (ADR-0002 amont).
- (4) Le coût de mesure domine le coût d'entraînement (étude amont §2).
- (5) La nomenclature : un tronc réentraîné est un **nouveau réseau**, de force entièrement à
  remesurer (ADR-0002 amont).

**Mesure du gain.**
- En course : l'oracle exact (d), sans variance.
- Ailleurs : les corpus de rollouts de (a).
- Puis des tête-à-tête de matchs contre le moteur actuel et contre gnubg (protocole T35/T98,
  dés appariés, correction de chance).
- B0 contre B (tête sur `prob5` seul, ou sur goulot enrichi) mesure ce que vaut
  « l'efficacité de videau » au sens de la dispersion (ADR-0002 amont).

### (d) En course pure : une table exacte avec videau, au score

**Principe.** Une programmation dynamique sur les paires de positions de course, en ordre
topologique (nombre de pions décroissant). L'état est `(position au trait, position
adverse, niveau du videau, possesseur)`, à un score donné. Les terminaux valent la MET après
gain de c, 2c, … points, Crawford compris. À chaque nœud avant le jet, le joueur qui peut
doubler compare ND et `min(DT, DP)`.

- **Exact au score, sans x ni Janowski.**
- Hypothèse à écrire, comme l'ADR-0009 le fait déjà : le jeu de pions est fixé, par exemple
  le meilleur coup cubeless de la table [ÉTABLI pour l'hypothèse existante ; ESTIMATION pour
  la petitesse de l'erreur qu'elle induit en bearoff pur].
- Le bearoff de jan est sans gammon. Les courses plus longues ne le sont pas toujours ; la
  table unilatérale donne aussi les distributions de gammon.

**Faisabilité, par domaine** [ESTIMATION, à partir des dénombrements] :

| Domaine | Paires | Mémoire par score (≈ 6 valeurs float32 par paire) | Usage |
|---|---|---|---|
| ≤ 8 pions par camp (C(14,6) = 3 003 positions) | 9·10⁶ | ~0,2 Go | **oracle immédiat**, secondes à minutes par score |
| ≤ 11 pions (TS-06-11, C(17,6) = 12 376) | 1,5·10⁸ | ~3,7 Go | faisable en lot, un score à la fois ; pas embarquable pour 625 scores |
| Atteignable depuis #1057 (15 + 15) | ≤ 5,4·10⁸ | ~13 Go | à la limite de la machine (14 Go) ; calcul ponctuel par position, pas interactif |
| 15 pions, toutes paires (C(21,6)² ≈ 2,9·10⁹) | — | ~70 Go par score | infaisable comme table |

- Coût en calcul : environ paires × 21 jets × états de videau. Pour #1057, ~10¹¹ opérations
  élémentaires, des minutes à une heure en C ou Go multi-cœurs [ESTIMATION].
- **Une table embarquée pour tous les scores n'est faisable que sur un petit domaine.** Au-delà,
  (d) est un **outil de calcul ponctuel** ou un **générateur de données**, pour l'oracle de
  (a) et la distillation de (c).

**Risques.**
- (1) Le domaine utile en partie réelle (15 pions, courses longues) est hors de portée d'une
  table, comme pour les tables money actuelles (ADR-0009, « Deferred »).
- (2) L'hypothèse de jeu de pions fixé (one-sided ou cubeless) n'est pas l'optimum cubeful
  au score. L'écart est probablement minime en bearoff pur, et à **mesurer** sur le domaine
  ≤ 8 pions, où l'optimisation jointe des coups est abordable [ESTIMATION].
- (3) Les règles : ADR-0009 règle 1 (« la table money n'est pas convertie au score ») reste
  vraie. C'est une **autre** table, calculée au score, pas une conversion, mais il faudra
  l'écrire. ADR-0023 règle 5 (« pas de raccourci par table exacte ») aussi, si on l'emploie
  aux feuilles.
- (4) Rien ne se persiste dans les bases utilisateur (ADR-0009 règle 5).

**Mesure du gain.** Elle n'en a pas besoin dans son domaine : elle *est* la vérité, sous
l'hypothèse de jeu nommée. Son contrôle de justesse :
- en money, elle doit redonner la table bilatérale gnubg (colonnes possédé, centré, adverse)
  à la quantification près ;
- au score, rejouée en 2-away/2-away, elle doit retrouver les effets connus (re-double
  gratuit du mené, *free drop* post-Crawford) ;
- un rollout de contrôle sur quelques positions.

---

## 3. Question 2 : ce que chaque option change à la recherche

| | Ce qui remonte dans l'arbre | Feuille | Décision racine | Élagage et filtre | Cache | Coût par pli |
|---|---|---|---|---|---|---|
| **Actuel** [ÉTABLI] | un scalaire cubeful par nœud (`search.go:837-877`) | `Value(probs, owner, state, CubeX racine)` (`search.go:818-827`) | Janowski sur `Probs` moyennées (`search_probs.go:55-135`, `domaineval.go:506-528`) | réseau de tri cubeless, puis tri cubeful (`search.go:546-577`) | clé position, 5 probas (`search.go:1025-1036`) | 1 passe réseau par position nouvelle ; arithmétique de videau par feuille |
| **(a) x(traits)** | inchangé | `Value(…, x(feuille))` ; ou x lu à la racine seulement, ce qui garde ADR-0029 en l'état | Janowski au x(racine), ou x1/x2 | inchangés, ordre des coups légèrement déplacé en course | inchangé (x est une fonction de la position, donc mémorisable) | +traits par feuille, négligeable [ESTIMATION] ; pas de `levelSolve` en plus [ÉTABLI] |
| **(b) videau par nœud** | **un vecteur** par nœud, une valeur par état de videau ; à chaque nœud avant le jet, `max(ND, min(DT, DP))` | toujours Janowski | directe : ND et DT sortent de l'arbre ; `probsAt` devient inutile | le filtre doit choisir sur **quel état** classer (l'état réel du nœud) ; le meilleur coup peut différer par état | inchangé (probas partagées) | passes réseau identiques ; arithmétique ×2 à ×4 [ESTIMATION] ; sommes vectorielles dans l'ordre croissant des jets (parallélisme inchangé) |
| **(c) réseau cubeful** | un scalaire (ou un petit vecteur si on ajoute (b)), **sans Janowski** | sortie de la tête au contexte (score, niveau, possesseur, `is_cube_action`) ; la **chaîne `buildLevels` disparaît** | `V(ND)` contre `V(DT au niveau 2c)` : deux évaluations de tête, ou deux recherches partageant le cache | le réseau de tri reste cubeless (il trie des coups) ; tri fin par la tête | option B : clé position, on cache le goulot (5+k flottants) ; option A : clé position + contexte, cache fragmenté | B : +~1 % de MACs par contexte [comptage amont] ; A : ×(nombre de contextes) passes de tronc |
| **(d) table exacte** | en course de son domaine, **pas de recherche** : la table rend le verdict | en recherche de contact, une feuille tombée dans le domaine peut lire la valeur exacte (à décider : ADR-0023 règle 5) | lecture directe | sans objet en course | table hors mémoire, `ReadAt` (comme ADR-0009) ou calcul ponctuel | lecture O(1) si tabulée ; minutes si calculée à la volée |

Notes sur le tableau.

- **Avec (c) façon puretd, le videau dans l'arbre devient bon marché et en partie inutile.**
  - La valeur d'un nœud encodé avec `is_cube_action = 1` contient déjà l'option de doubler de
    celui qui joue ensuite. En 0-ply, puretd met ce bit à la position résultante quand
    l'adversaire peut doubler (`td_agent.py:1143-1152`) [ÉTABLI].
  - Le 1-ply cubeful de puretd simule en plus la décision de videau de l'adversaire au nœud
    suivant (`_choose_checker_oneply_cubeful`, docstring `td_agent.py:1182-1194`) [ÉTABLI].
  - Autrement dit, (b) n'a d'intérêt qu'**avec** (c). Seule, elle multiplie l'arithmétique
    pour repousser Janowski d'un pli.
- Toute option change le cube gold, les corpus gold `search_cube_gold.bin` et
  `EngineVersion`, d'abord en amont (CLAUDE.md du paquet).
  - (a) et (c) déplacent aussi le choix de coups en match, puisque les feuilles sont cubeful
    (ADR-0023).
  - Le Duel (`policy.go`) et les rollouts (`rollout/game.go`) suivent, car ils lisent x
    eux-mêmes (§1.1).

---

## 4. Question 3 : ce qu'il y a à reprendre de puretd

### 4.1 Licence [ÉTABLI]

- MIT, « Copyright (c) 2026 Alex Strehl » (`LICENSE:1-21`), avec des exceptions par fichier
  (`LICENSE:23-31`, `README.md:278`) :
  - `third_party_opponents/gnubg/gnubg_bench/benchpool.patch` : GPL-3.0-or-later ;
  - `third_party_opponents/opensage/opensage_bench/sage_bench.cpp`, `sage_filt_check.cpp` et
    `CMakeLists.txt` : MPL-2.0 ;
  - du code MT19937 dans `c_api/puretd.c` et Adam dans `cuda_graph_step.py` : BSD-3-Clause,
    compatible MIT.
- Les adversaires optionnels sont sous leur propre licence : gnubg GPL-3, gnubg-nn GPL-3,
  Open Sage MPL-2.0, **HedgeHog dont les modèles sont non commerciaux** (`README.md:278`).
- Les poids de `best_models/` ne sont pas exceptés : ils sont sous MIT.
- **gammonNet en dépend déjà.** Le réseau que blunderDB embarque est
  `cubeless_prob5_…` de puretd (`strehl-prob5-*.bin16` dans le paquet). `bg_engine.c` et
  `nn_eval.c` sont compilés en amont (`~/src/gammonNet/THIRD-PARTY.md`), et la notice est dans
  `pkg/blunderdb/engine/gammonnet/NOTICE.gammonNet:11-14`.
- **L'amont a réécrit son historique le 2026-12-02** : les commits épinglés n'existent plus,
  gammonNet versionne des copies vérifiées par manifeste (`THIRD-PARTY.md:36-47`). Toute reprise
  nouvelle s'épingle par empreinte SHA-256, pas par commit.

### 4.2 La règle « pas de constantes d'un autre moteur » [ÉTABLI]

- Spec : x « ajusté … contre les équités cubeful exactes de la table bilatérale … jamais repris
  d'un autre moteur » (`t34-videau-spec.md:112-114`).
- `PLAN.md:239-243` : « aucune constante réglée à la main n'est jamais transcrite » ; pour le
  videau, « ne pas lire la source du tout ». T75 « Exclut la lecture de la source gnubg »
  (`PLAN.md:1407`).
- CLAUDE.md amont : interdit poids et code GNU Backgammon (l. 38). Autorise gnubg **comme
  oracle de mesure** (l. 46) et « code et poids sous MIT, sous réserve de conserver la notice »
  (l. 50).
- ADR-0029 de blunderDB : refuse l'efficacité par classe de gnubg, « forbidden by spec §3 ».
- **Pour puretd, il n'y a pas de conflit sur le fond**, pour deux raisons.
  - puretd n'a **pas** de constante de videau à reprendre : son seuil de passe `> 1` est la
    règle du jeu (passer vaut −1), pas un réglage.
  - Son implémentation de Janowski et ses tables de bearoff ont été **retirées** de l'amont
    « to avoid potential license conflicts » (`THIRD-PARTY.md:46` ; `EXPERIMENTS.md:54,94`).
  - Les hyperparamètres d'entraînement (taux d'apprentissage, volumes) ne sont pas des
    constantes de modèle. En reprendre l'ordre de grandeur est une idée, pas une
    transcription [ESTIMATION sur l'interprétation].
- **Le seul point à surveiller : caler un x, ou entraîner une tête, sur des sorties de gnubg.**
  C'est permis juridiquement (oracle), mais contraire à l'esprit de la spec §3 et de T75. On
  préférera l'oracle exact (d) ou nos propres rollouts.

### 4.3 Ce qui est reprenable, du plus utile au moins utile

1. **Le schéma d'entraînement TD avec actions de videau** : collecte, cibles, enchaînement
   des phases.
   - `trainer.py:149-215` : `_resolve_cube_decision` et `_cube_phase_oneply_gen`. Les
     cibles : D/T donne `v_double_take`, D/P donne +1, ND donne `v_no_double`.
   - `td_agent.py:910-1092` : décisions 0, 1 et 2 plis, réponse au double.
   - Le pipeline DMP → cubeless → cubeful avec démarrages chauds (`--warm-start-cubeful`
     élargit 196 → 200 et garde le tronc ; `README.md:130-153`). C'est le gabarit de la
     marche 3 de l'ADR-0002, en remplaçant l'élargissement d'entrée par une tête.
2. **L'encodage du videau** : `encoding.py:50-55, 136-190`, CubePerspective et
   `is_cube_action`. À **étendre** par le contexte de match (distances, Crawford, niveau). Et
   à **déplacer dans une tête**, si on suit l'ADR-0002 amont.
3. **Les outils** :
   - `tools/distill.py` : distillation maître → élève, cibles scalaires ou prob5, empreintes
     md5, jamais d'écrasement. Gabarit direct pour distiller (d) vers (c).
   - `tools/collect_positions.py` : banques de positions.
   - `experiments/head_to_head/variance.py` : estimateur corrigé de la chance ; il existe aussi
     en amont pour T35.
   - `run.py` : dés appariés.
   - `c_api/` : 0 et 1 pli et videau money en C.
4. **Les modèles** : `cubeful_money_*`, sous MIT, comme référence ou professeur en **money** :
   - un témoin pour le videau money de gammonNet ;
   - un démarrage chaud du tronc pour la tête de match.
   Les modèles `dmp_*` aussi. À épingler par empreinte.
5. **Le banc d'adversaires** :
   - `third_party_opponents/gnubg/gnubg_external.py` pilote le binaire gnubg par son socket de
     joueur externe. Il joue « its own checker play and money cube, Jacoby »
     (`third_party_opponents/README.md`), donc la **money** seulement, tel quel.
   - `gnubg_eval.py` exporte en `.mat` et fait le *preflight* : version, md5 des poids, base de
     bearoff.
   - Ce code est MIT. gnubg s'exécute à côté sous GPL, ce qui revient au statut d'oracle.
   - **À ne pas reprendre** : `benchpool.patch` (GPL), les trois fichiers de banc Open Sage
     (MPL-2.0), les modèles HedgeHog (non commerciaux).

### 4.4 Ce qui n'est pas reprenable [ÉTABLI sauf mention]

- **Rien pour le match.** Les modes sont DMP et money cubeful seulement (`modes.py:160,175`).
  `README.md:3,255` dit le match « planned and actively being worked on ».
  - À surveiller avant de dupliquer [ESTIMATION sur l'opportunité].
- **La convention « par unité de videau » et le « ×2 »** (`README.md:61`, `td_agent.py:953-959`)
  sont propres à la money. Au score, la sortie doit être une MWC par niveau de videau (§2.c).
- **Le seuil de passe `v_double_take > 1.0`** et la branche Jacoby sont money.
  - Au score, le seuil est la MWC du cash au niveau courant : `levels[0].cash`,
    `cube.go:846-847`.
- **L'architecture à l'entrée du tronc** est contraire à l'ADR-0002 amont. Elle est reprenable
  techniquement, mais pas sans réviser cette ADR, dont le coût est chiffré (cache ×3,41,
  facteur ~5 en passes).
- **La table 7 de puretd** (« learned versus heuristic cube handling ») et l'ablation Lin
  (table 8) ne sont **pas reproductibles depuis le dépôt** (`EXPERIMENTS.md:52-58,94`). Leur
  chiffre ne peut pas être cité comme mesure vérifiable.

---

## 5. Recommandation

**Ordre proposé.** Chaque étape est mesurable seule et ne s'engage que si la précédente le
justifie.

1. **Oracle exact de course au score, petit domaine (d-petit).**
   - Une DP sur les paires de bearoff de jan, ≤ 8 pions par camp (9·10⁶ paires), pour une
     poignée de scores : money pour le contrôle, 2a/2a, 3a/5a, 4a/2a, 5a/5a, 7a/7a,
     post-Crawford 1a/3a.
   - Contrôle de justesse : en money, elle redonne la table bilatérale gnubg.
   - Elle s'écrit **dans gammonNet**, puisque l'amont décide du modèle (CLAUDE.md du paquet), et
     sans nommer blunderDB (ADR-0004 amont).
   - Elle donne le premier **juge sans variance au score**.
2. **Mesurer le moteur actuel contre cet oracle** : accord de verdict, perte moyenne, pire cas,
   par score et par longueur de course. Pour la première fois au score, ce sera **mesuré**
   qu'une erreur du type #1057 est systématique en course courte au score, ou ne l'est pas.
   - Si elle l'est : continuer en 3.
   - Si elle ne l'est pas : #1057 relève des 15 pions, hors domaine, ou du jeu de pions.
     Rollout de contrôle avant toute autre étape.
3. **(a) en course : x1/x2 et x = f(longueur de course, owner)**, ajustés sur l'oracle par x\*
   en forme close, pondérés aux seuils. C'est T75 étapes 2 et 3.
   - Validation hors domaine sur un corpus de rollouts (nos rollouts, et gnubg comme témoin
     seulement), contact inchangé.
   - Coût faible, effet immédiat sur la famille de #1057 [ESTIMATION].
4. **(c) en course : T80 étendu au score.** Une petite tête distillée de l'oracle (domaine
   étendu en lot, ≤ 11 pions). Elle remplace (a) en course si elle bat x(traits) d'un
   facteur net, comme T80 l'a fait en money.
5. **(c) en contact** (marches 1 et 2 de l'ADR-0002, tête sur tronc gelé), seulement si la
   carte d'erreur par classe (T77) montre que le videau de contact pèse.
   - La marche 3 (self-play de matchs) reste fermée tant que 1 et 2 n'ont rien montré.
   - Surveiller l'extension « match » annoncée par puretd.
6. **(b)** seulement avec des feuilles de (c). Seule, elle coûte une réécriture de la recherche
   pour un gain que gnubg contredit sur la position même de l'issue.

**Première étape, petite et mesurable.**

- **Écrire la DP exacte « bearoff ≤ 6 pions par camp, un score » et la comparer à
  `Decide`.**
  - ≤ 6 pions : C(12,6) = 924 positions, 8,5·10⁵ paires. Le calcul se fait en secondes.
  - Le score de départ est 3-away/5-away, celui de #1057.
  - Les trois états de videau ; jeu de pions fixé par la table cubeless.
- Livrable : un chiffre et un fichier.
  - **Taux d'accord de verdict et perte moyenne de gammonNet 0-ply (x = 0,688/0,566/0,687)
    contre la vérité exacte**, sur toutes les décisions contestées du domaine.
  - Le même chiffre en money, qui doit retrouver T34-arbre : 97,5 à 98,3 % d'accord
    (`docs/mesures/2026-08-08-T34-arbre.md:62-65`).
  - L'histogramme de x\* implicite en fonction des pips.
- Critère de suite, écrit avant la mesure : si l'accord au score est nettement sous celui de
  la money (par exemple < 95 % sur le contesté), ou si x\* dérive avec les pips, on ouvre
  l'étape 3.
- Coût : un à deux jours de développement, des secondes de calcul [ESTIMATION].

---

## 6. Récapitulatif : établi contre estimé

**Établi**, avec ses références :
- où x entre et qui le lit ; la linéarité en x ; la chaîne de niveaux indépendante de x ;
- la recherche scalaire et la décision racine par probabilités moyennées ; le cache par
  position ;
- le domaine d'ajustement de x (money, sans gammon, ≤ 11 pions, RMS globale) ;
- les décisions et études amont (T75, ADR-0002, T80, spec §8) ;
- les chiffres de #1057 ;
- la licence de puretd et ses exceptions ; puretd déjà embarqué ;
- puretd money seulement ; son Janowski retiré ;
- les volumes d'épisodes du pipeline cubeful de puretd ;
- les dénombrements de paires.

**Estimé**, rien n'est mesuré :
- les coûts en temps de (b) (×2 à ×4 d'arithmétique, +30 à +100 % par décision) et de (d)
  (minutes à une heure pour #1057) ;
- l'innocuité du jeu de pions fixé dans (d) ;
- la négligeabilité du coût de x(traits) ;
- le gain de (a) sur la famille de #1057 ;
- les durées de développement ;
- l'interprétation de la règle « pas de constantes d'un autre moteur » appliquée à puretd ;
- la généralisation « (b) ne corrige pas #1057 » au-delà de la position elle-même.
