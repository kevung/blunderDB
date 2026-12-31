# Étude : remplacer Grebe par PureTD 5L (#1151)

Étude de faisabilité, sans code de production. L'évaluation externe qui a motivé
l'issue est confidentielle : elle n'est ni citée ni chiffrée ici. Les chiffres de l'amont
cités viennent de son dépôt public ; ceux marqués « mesuré » viennent de cette machine
(Ryzen 7 PRO 6850U, 8 cœurs / 16 fils, AVX2 sans AVX-512).

## REPRISE

- 2026-12-31, ÉTAT : **étude terminée.** Seule réserve : les temps du noyau (§4 bis) ont été
  pris deux fois sous charge, faute de machine au calme. Pour un chiffre précis, refaire la
  passe sur une machine réservée avec la commande ci-dessous.
  - Faits : lecture (§1 à §3, §5, §6), vitesse (§4), justesse contre XG (§7.4) et contre gnubg
    2-ply en money (§7.5), écarts du noyau (§4 bis), plan (§8).
  - Pour refaire les temps : quand aucun `xvfb-run`, `wk.py` ou `WebKitWebProcess` ne tourne, lancer
    `cd ~/src/puretd-amont/build-etude && NOYAU_TEMPS_SEUL=1 bash
    ~/src/blunderDB-etude-puretd/tasks/puretd/banc-c/mesures.sh noyau`, noter la charge
    (`charge.log`), copier `k_temps.txt` dans `noyau-temps-2026-12-31.txt` et compléter le
    tableau des temps du §4 bis.
- Matériel :
  - amont dans `~/src/puretd-amont` (HEAD `8761df7`) ; bibliothèques C, binaires et résultats
    dans `build-etude/` ;
  - variante sans FMA : `c_api/backend_simdnofma.c`, construction décrite en tête de
    `mesures.sh` ;
  - banc Go : `banc/main.go.txt` (à renommer en `.go` pour le construire) ; pilote C
    `banc-c/ptd_banc.c` ; juge gnubg `banc-c/juge_gnubg.py` ; statistiques
    `banc-c/temps.py`, `compare.py`, `bootstrap.py` ;
  - échantillon : 1 200 décisions XG Roller++ de match (graine 20261231) et leurs 1 200
    jumeaux money.
- Variantes de Grebe (hors dépôt) : on remplace `grebe/puretd-prob5-512-512-256-256.bin` par
  l'export format 1 (`outils/pt2bin.py.txt`), on passe `tileWidth` à 1024, on construit, puis
  `git checkout pkg/blunderdb/engine/grebe`.

## 1. Ce que l'amont fournit

Dépôt `alexstrehl/puretd`, licence MIT pour le code **et** les poids : `LICENSE` ; les
exceptions de `README.md` (fin) ne concernent que des correctifs de gnubg et d'Open Sage pour
les bancs, rien de ce qu'on embarquerait.

**« 5L » = les deux réseaux « Wide 5L »** de `README.md:22` et `:24`, couches
cachées `[768, 768, 256, 256, 256]`, ReLU, ~1,07 M paramètres, rangés dans
`best_models/experimental/` (`README.md:17` : « evaluate better but run slower ») :

| réseau | fichier | md5 | entrées | sorties |
|---|---|---|---|---|
| cubeful 5L | `cubeful_money_768_768_256_256_256.pt` | `16039ea7` | 200 = 196 Tesauro + 3 propriété du videau (centré / à moi / à lui) + `is_cube_action` (`README.md:59`) | 1, linéaire : équité **money** cubeful par unité de videau, du point de vue du joueur à agir (`README.md:61`) |
| prob5 5L | `cubeless_prob5_768_768_256_256_256.pt` | `b8d4306c` | 196 | 5 sigmoïdes : P(gain), P(g gammon), P(g bg), P(p gammon), P(p bg), puis bornes d'emboîtement (`model.py:270`) |

Faits établis sur les fichiers (lecture des `train_params` des points de contrôle) :

- **Le cubeful est money seulement**, et entraîné **sous Jacoby** (`jacoby: True`, beavers et
  raccoons aussi pour le 5L, pas pour le 4L). Sous Jacoby, une partie gagnée videau centré vaut 1
  (`modes.py:203`) : la valeur apprise d'une position à videau centré est une valeur
  *Jacoby*. Le réseau n'a aucune entrée Jacoby ni score ni niveau du videau. Il n'y a **aucun
  modèle de match** dans l'amont (`README.md:3`, `:255`, `c_api/README.md:6` : « 2-ply, match
  play … are out of scope »).
- **Prob5 est cubeless money** (`README.md:128`), même encodage 196 que Grebe.
- Grebe embarque le prob5 **4L** `ac95a983` (ancienne version, `best_models/history/`) : son
  fichier est identique au bit à l'export format 1 de ce point de contrôle (md5 `88249ae3`).
  Le 4L courant de l'amont est `1cbd8a17`, plus fort de 3,3 mEq/partie selon l'amont
  (`best_models/experimental/README.md`).
- Écart de force publié par l'amont (0-ply contre 0-ply, money) : 5L contre 4L de référence,
  +19,8 mEq/partie en cubeful, +10,1 en prob5 ; coût par décision ×1,8 à ×2,3
  (`experiments/capacity/README.md`, tableau « Results »).

### Plis

L'amont suit la numérotation de gnubg (`README.md`, Attribution) : **0-ply = le réseau seul sur
chaque coup candidat ; 1-ply = chaque candidat est développé sur les 21 jets, chaque jet
répondu par le meilleur coup adverse à 0-ply** (`c_api/puretd.c:731` `value1k`, `:953`
`select1`). Grebe compte de même (`grebe/doc.go` : « 0 is the bare network »).

| amont / gnubg / Grebe | XG | Grebe |
|---|---|---|
| 0-ply | 1-ply | Instant |
| 1-ply | 2-ply | Quick (au contact ; 2-ply en course pure) |
| 2-ply | 3-ply | Smart |

Différences de recherche qui comptent pour la vitesse et la justesse :

- **Filtre de racine** : l'amont garde les candidats à moins de 0,08 du meilleur à 0-ply
  (`c_api/puretd.c:990` ; ce n'est pas le défaut de l'API, c'est le réglage de ses bancs),
  5,7 candidats sur 20,5 en moyenne d'après l'amont (`c_api/README.md:143`). Grebe garde
  les 8 premiers (`grebe/grebe.go:15`).
- **Videau** : l'amont décide à 0 ou 1-ply avec le réseau cubeful (`puretd.c:1217`) ; Grebe
  décide **toujours à 2-ply** (`grebe/grebe.go:25`, `cubePly = 2`), au Quick comme au Smart.
- **Feuilles cubeful** : à 1-ply l'amont donne à l'adversaire sa décision de videau à chaque
  feuille par le réseau lui-même (`puretd.c:912` `flush1`) ; Grebe la reconstruit par
  Janowski (efficacités 0,76 / 0,66 / 0,70, `grebe/grebe.go:19-21`) sur les probabilités prob5,
  pour chaque niveau de videau du sous-arbre.
- **Tables** : l'amont n'a plus de table de sortie (« bearoff tables removed », commit
  `5a91406`) ni de cache d'évaluation (`experiments/benchmarks/README.md:115`) ; Grebe a une
  table unilatérale, une table bilatérale exacte et un cache de feuilles.

## 2. Embarquer en Go : ce qui existe déjà

Grebe a déjà porté de l'amont la passe avant tuilée creuse (`grebe/tiles.go`, depuis
`nn_simd.c` : panneaux de 16 unités, seules les entrées non nulles d'une tuile sont visitées),
l'encodage 196 et le format BGNN. Restent à porter pour PureTD :

1. **Largeur 768** : `tileWidth = 512` (`grebe/tiles.go:29`) est une borne et un masque ; à
   1024 le réseau 5L tourne dans Grebe et rend l'équité de l'amont à 2·10⁻⁷ près (contrôlé).
2. **Réseau cubeful** : 200 entrées et sortie linéaire. `neural.Load` refuse tout ce qui n'est
   pas prob5 à 196 entrées (`neural/network.go:116-125`) ; il faut un chargeur du format 2
   (`BGNV`, nom d'encodeur) et la colonne de videau.
3. **Couche 0 par différences** (NNUE, `c_api/README.md:52`) : l'amont calcule la couche 0
   d'un successeur comme celle du parent plus les quelques entrées changées. Grebe ne le fait
   pas. Gain attendu modéré (la couche 0 fait ~14 % des multiplications du 5L).
4. **Arithmétique** : l'amont fusionne (FMA) ; blunderDB l'interdit (ADR-0106,
   `engine/neural/CLAUDE.md`). Comme pour Grebe, l'accord sera « à la précision flottante
   près » (tolérance 1e-5 sur les équités, celle des tests de parité de l'amont,
   `c_api/README.md`, Parity), pas au bit. Sans CGO : rien n'empêche, Grebe le prouve.
5. **Recherche** : `select0`, `select1`, `select1_root`, `flush1`, `value1_pair`,
   `money_decision` — environ 600 lignes de `puretd.c` utiles, plus la génération des coups
   (Grebe a la sienne, à recouper : même ensemble de coups attendu, ordre différent, donc
   les égalités peuvent se départager autrement).
6. **Multicœur** : l'amont n'a qu'un moteur par fil, sans fork intra-décision ; le fork de
   Grebe (`parallel.go`, budget `cores`) se réutilise tel quel sur les candidats.

## 3. Licence

MIT, même auteur que la part PureTD déjà déclarée dans `THIRD_PARTY.md` et `NOTICE.grebe`.
Les poids 5L (≈4,3 Mo chacun en float32, 8,6 Mo les deux) suivent la même licence. À ajouter :
une ligne `THIRD_PARTY.md` pour les deux fichiers et leur md5 d'origine.

## 4. D'où vient l'écart de vitesse (mesuré)

Mesuré le 2026-12-31 vers 01 h, avec une charge de 1,2 à 2,1 (`charge.log`, pas de mesure à
refaire). Les 300 mêmes positions réelles : 150 coups et 50 videaux de match, 70 coups et 30
videaux en jumeaux money. Un cœur (`GOMAXPROCS=1` pour Grebe, un fil pour l'amont). Temps en
ms par décision, moyenne / médiane :

| moteur | coups match | videaux match | coups money | videaux money |
|---|---|---|---|---|
| Grebe Instant (0-ply, 4L) | 0,3 / 0,1 | 0,0 | 0,3 / 0,1 | 0,0 |
| Grebe Quick (1-ply, videau 2-ply, 4L) | 23,9 / 10,5 | 33,5 / 25,5 | 26,9 / 10,3 | 32,6 / 24,9 |
| Grebe Smart (2-ply, 4L) | 267,7 / 231,5 | 33,2 / 27,1 | 267,1 / 247,2 | 32,1 / 23,8 |
| Grebe Quick, réseau prob5 5L | 44,2 / 20,0 | 62,4 / 47,6 | 50,6 / 18,5 | 62,9 / 46,9 |
| amont cubeful 5L 0-ply | 0,2 / 0,1 | 0,0 | 0,2 / 0,1 | 0,0 |
| amont cubeful 5L 1-ply, filtre 0,08 | 41,8 / 11,3 | 9,1 / 7,8 | 37,9 / 12,8 | 9,2 / 7,4 |
| amont cubeful 5L 1-ply, pleine largeur | 154,4 / 48,4 | 9,2 / 7,9 | 167,5 / 51,3 | 9,2 / 7,3 |
| amont cubeful 4L 1-ply, filtre 0,08 | 18,4 / 5,4 | 3,9 / 3,4 | 16,5 / 5,9 | 4,0 / 3,3 |
| amont prob5 5L 1-ply, filtre 0,08 | 20,9 / 8,2 | — | 18,4 / 7,8 | — |

Multicœur, mêmes 300 décisions : Grebe Quick met 8,1 s sur un cœur, 2,6 s quand une décision
se répartit sur 8 cœurs (×3,1), et 2,8 s avec 8 décisions en parallèle (×2,9). L'amont
cubeful 5L 1-ply met 9,7 s sur un fil et 4,3 s sur 8 fils (×2,25). Sur ce portable, aucun des
deux ne passe à l'échelle au-delà de ×3.

**Ce que ça établit :**

1. **À profondeur égale et réseau égal, l'amont n'est pas plus rapide que notre Grebe.**
   - Au 0-ply, les deux sont à 0,1–0,3 ms.
   - Au 1-ply sur les coups, la médiane est la même (Grebe 4L 10,5 ms, amont 4L 5,4 ms, amont
     5L 11,3 ms).
   - La moyenne de l'amont est plus haute. Dans les courses de fin de partie, il n'a pas de
     table de sortie, et quand les candidats sont à égalité son filtre les garde tous.
   - Le noyau Go de Grebe soutient donc la comparaison avec le C de l'amont.
2. **Le seul gain structurel est le videau** : 9 ms (5L, 1-ply) contre 33 ms (Grebe, 2-ply).
   Il vient de la profondeur, pas du code.
3. **Le 5L coûte environ 2× le 4L** partout (Grebe Quick : 23,9 contre 44,2 ms).
4. **D'où vient alors « beaucoup plus rapide à force égale » :** de la profondeur. PureTD
   0-ply coûte 0,2 ms, soit 100 à 1 000 fois moins que Grebe Quick ou Smart. Si son 0-ply 5L
   joue aussi bien que Grebe Quick, c'est son réseau qui porte la force, pas son code. Le §7
   le vérifie contre XG.
5. Le filtre de racine compte : la pleine largeur coûte 3,7× le filtre à 0,08.

## 4 bis. Les optimisations de calcul interdites ou délicates

Mesuré le 2026-12-31 avec `mesures.sh noyau`, sur les mêmes 300 positions réelles, avec les
5L cubeful et prob5, à 0 et 1-ply. La référence est l'arithmétique de blunderDB : sans FMA,
couche 0 complète. Fichiers : `noyau-ecarts-2026-12-31.txt` pour les écarts,
`noyau-temps-*.txt` pour les temps.

**Écarts numériques** (scores de tous les candidats, `PTD_ALLSCORES=1`) :

| variante | choix différents | \|Δ\| max sur une équité | identité au bit, 1 fil contre 8 fils |
|---|---|---|---|
| (a) FMA seul | 0 / 1 200 | 3,6e-6 (prob5 0-ply), 8,4e-7 (cubeful 1-ply) | oui, 300/300 partout |
| (b) couche 0 par différences seule | 0 / 1 200 | 2,9e-6 | oui |
| (c) FMA et différences | 0 / 1 200 | 3,3e-6 | oui |

Ces écarts sont 30 fois sous le seuil de quasi-égalité de l'amont (1e-4) et 10 000 fois sous la
plus petite erreur rapportée par une analyse (0,001). Chez l'amont, le nombre de fils ne change
aucun bit, quelle que soit la variante. Chaque fil a son propre moteur et il n'y a pas de cache.

**Temps.** Deux passes complètes ont été faites, mais aucune n'a eu une machine au calme.
- Première passe sous une charge de 7 à 9 : `noyau-temps-charge-2026-12-31.txt`.
- Reprise après la fin de la mesure vidéo, mais pendant les tests d'une autre session (charge
  de 4 à 21) : `noyau-temps-reprise-2026-12-31.txt`.

Écart de temps par rapport à l'amont tel quel (FMA et différences) :

| variante | 1 fil, passe 1 / reprise | 8 fils, passe 1 / reprise |
|---|---|---|
| sans FMA, avec différences | +17 à +41 % / −9 à +10 % | +12 à +18 % / +8 à +29 % |
| sans FMA et sans différences (arithmétique blunderDB) | +17 à +40 % / −10 à +21 % | +11 à +18 % / +16 à +28 % |
| avec FMA, sans différences | −3 à +10 % / −20 à −2 % | +4 à +10 % / −2 à +5 % |

Ce qu'on peut affirmer malgré le bruit (environ ±15 % d'une passe à l'autre sur un fil) :

- le FMA fait gagner de l'ordre de 10 à 25 %, le signal le plus stable étant celui des 8 fils ;
- les différences de couche 0 ne font rien gagner de mesurable ;
- un chiffre précis demande une machine réservée.

Ce qu'on sait sans mesurer :

- **(a) FMA.** Une seule opération au lieu de deux, un arrondi au lieu de deux : l'écart
  attendu est de l'ordre de l'ulp par somme, ~1e-6 sur une équité, très en dessous de tout
  écart de décision (les quasi-égalités de l'amont se comptent à 1e-4). Le gain n'est pas
  garanti : le noyau creux est surtout limité par la lecture des poids, pas par le calcul.
  C'est exactement ce que la mesure dira.
- **(b) Couche 0 par différences.** La valeur d'un successeur se calcule à partir de la
  pré-activation de son *parent* plus les entrées changées. Le résultat dépend donc du chemin
  qui a mené à la position (~1e-6, `c_api/README.md:52`), et non de la position seule.
  L'amont n'a pas de cache et donne un moteur par fil : chez lui, le nombre de cœurs ne
  change rien (la mesure 1 fil contre 8 fils le vérifiera). Chez nous, le cache de feuilles de
  Grebe (`grebe/leaf.go:251`) suppose qu'une valeur ne dépend que du plateau et du camp au
  trait. Une transposition atteinte par deux parents donnerait deux valeurs ; avec un cache
  partagé entre les cœurs d'une décision fourchue (ADR-0093), celle qui s'inscrit la première
  dépend de l'ordonnancement, donc le résultat dépendrait du nombre de cœurs. **Il est
  acceptable seulement** si les valeurs calculées par différences ne vont jamais dans un
  cache commun, ou si l'on ne met en cache que des valeurs complètes. L'amont s'en sert à
  1-ply, où chaque réponse est la feuille d'un seul candidat : sans cache, (b) y est sûr.
- **Option « FMA partout »** (fusion imposée sur toutes les plateformes, parité au bit gardée
  entre elles) :
  - *Processeurs exclus si on construit en `GOAMD64=v3`* : le binaire refuse de démarrer sur
    tout x86-64 sans AVX2/FMA3. Cela concerne les Intel d'avant Haswell (2013), les AMD d'avant
    Piledriver/Excavator (FMA3 chez AMD à partir de 2012, AVX2 à partir de 2015), et les
    Pentium/Celeron/Atom sans AVX jusqu'aux cœurs Gracemont. arm64 a toujours le FMA (macOS
    Apple Silicon, Linux arm64) : aucun processeur exclu de ce côté.
  - *Sans exclure* : garder le binaire par défaut et écrire `math.FMA` dans les noyaux. Go la
    compile en une instruction sur arm64 et en `GOAMD64=v3`. En v1, il fait un test de
    processeur à l'exécution et prend le repli logiciel exact (même résultat au bit) quand le
    FMA manque. Ce repli coûte des dizaines de ns par opération contre moins d'une : sur une
    machine sans FMA, le réseau deviendrait de l'ordre de 50 à 100× plus lent. Analyse juste,
    mais inutilisable en pratique sur ces machines. Les noyaux en assembleur (`tiles_amd64.s`)
    prendraient `VFMADD231PS` derrière le même test, et il faudrait un noyau NEON `FMLA` sur
    arm64.
  - *À re-figer* : renverser `TestEngineEmitsNoFusedMultiplyAdd` (il exigerait la fusion dans
    les noyaux et l'interdirait ailleurs, ou partout selon le périmètre choisi) ; re-figer
    `TestEvaluationBitsMatchThePinnedDigest`, `kernel_identity_test.go`, les golds et les
    tolérances de `grebe/reference_test.go`. Il faut aussi amender les ADR-0024 et 0106, et
    donner une nouvelle version de moteur (les analyses stockées diffèrent dans les derniers
    bits ; l'identité du moteur les sépare, ADR-0019).
  - *Arbitrage* : ne vaut que si (a) mesure un gain net. Si le gain est faible, le noyau sans
    fusion de Grebe reste le bon choix. Un moteur PureTD neuf peut alors commencer directement
    avec l'arithmétique de blunderDB, et l'accord avec l'amont se juge à une tolérance de 1e-5,
    comme Grebe aujourd'hui.

## 5. Match play avec un réseau cubeful money

Le réseau cubeful ne sait rien du score : ni des valeurs de gammon au score, ni du videau mort,
ni de Crawford, ni de la MET. Il n'est **pas** utilisable tel quel en match (le relevé pilote
le confirme : sur deux videaux de match, ses décisions money contredisent XG). Pistes :

- **A. Machinerie de Grebe, réseau prob5 5L** (recommandée pour le match) : on garde la
  recherche, Janowski au score et la MET Kazaross de Grebe, on remplace seulement le réseau
  4L par le 5L. Coût : ~2× par évaluation. Mesurable aujourd'hui (`banc-p5L`). Ne satisfait
  pas à la lettre l'exigence 3 (« décisions par le cubeful ») : en match, la valeur cubeful
  vient du modèle de videau, pas d'un réseau.
- **B. Efficacité de videau propre à la position** : en money, chercher le `x` de Janowski
  pour lequel le prob5 5L redonne l'équité du cubeful 5L (sous Jacoby, puisqu'il a appris
  ainsi), puis appliquer ce `x` dans la valeur de match de Grebe. Deux réseaux par feuille
  (~2× le coût de A), une résolution scalaire. Non éprouvé : à mesurer contre A et XG.
- **C. Janowski au score sans recherche Grebe** : 1-ply de l'amont avec, aux feuilles, la
  valeur de match Janowski de Grebe à la place du réseau cubeful. Plus rapide que A (pas de
  videau 2-ply) mais même modèle de videau que A à moindre profondeur.
- **D. Réseau de match entraîné** : c'est le chantier annoncé de l'amont ; hors de portée ici
  (entraînement GPU), à suivre.

La justesse de A, B, C se mesure avec le même banc ; seule A est déjà construite.

## 6. Partage cubeful / cubeless demandé

- **Money** : décisions (tri des candidats, videau) par le cubeful 5L ; chances de gain par le
  prob5 5L ; afficher l'équité cubeful (réseau cubeful) et l'équité cubeless (prob5). Coût :
  le prob5 s'évalue seulement sur les coups affichés et à la racine du videau, pas dans la
  recherche : marginal.
- **Écueil Jacoby** : le cubeful a appris sous Jacoby. Une session money **sans** Jacoby
  (`has_jacoby = 0`) recevrait des valeurs Jacoby à videau centré. Options : refuser le
  cubeful hors Jacoby (repli sur A), ou mesurer l'écart. Les beavers sont dans
  l'entraînement du 5L mais pas dans `money_decision` (`puretd.c:121`) : la réponse
  « beaver » reste à dériver (seuil −0,5 sur l'équité, comme Grebe `UnderBeaver`).
- **Match** : il n'existe pas de cubeful de match ; les décisions viennent de la piste
  retenue au §5, et l'écart cubeful − cubeless reste affichable (cubeless : prob5 et MET).
- **Échelle** : le cubeful donne une équité money par unité de videau, déjà l'échelle stockée
  par blunderDB en money (ADR-0019) ; au score, l'échelle normalisée vient de la MET.

## 7. Protocole de validation

### 7.1 Base : la porte XG multi-moteurs

On s'appuie sur la porte d'intégration contre XG qu'une autre session construit
(`test/porte-xg-moteurs`, hors CI, ADR-0014 amendée) : un moteur en paramètre, critères
ADR-0014 — aucun désaccord de coup qui coûte plus de 0,05 d'équité selon XG, aucune
contradiction pas de double ↔ double-passe, au plus 5 % de coups choisis absents des
candidats ; le premier passage de Grebe sert de base. Le moteur PureTD s'y branche par le
registre `analyst` comme Grebe ; on ne la reconstruit pas. Le banc de cette étude
(`banc/`) n'en est que le pilote.

### 7.2 Ce qu'il faut y ajouter

1. **Match par groupes de score** : rapporter chaque critère par groupe (DMP et Crawford et
   après, 2-4 away, plus long) ; un moteur passe s'il ne fait pas pire que la base Grebe dans
   **chaque** groupe, pas seulement en moyenne (un score ignoré se cache dans une moyenne).
2. **Money** : le corpus n'a **aucune** décision money analysée par XG (constaté : 0 coup,
   0 videau money à toute profondeur). Juge money : Grebe 2-ply (Smart), et si l'on veut un
   juge indépendant, gnubg 2-ply en oracle de développement (THIRD_PARTY le permet). Positions :
   les plateaux des décisions de match rejoués en money (jumeaux), avec et sans Jacoby.
3. **Équités, pas seulement décisions** : pour chaque décision, |équité cubeful moteur −
   équité XG| du coup joué et des trois équités du videau ; **et** |équité cubeless moteur −
   cubeless XG| (XG stocke les deux). Le critère cubeless détecte un prob5 mal branché que les
   décisions cubeful cacheraient.
4. **Cohérence interne** : cubeful − cubeless (la valeur du videau) de même signe et du même
   ordre que chez XG ; en money, équité cubeful centrée ≥ cubeless − ε (un videau à soi ne
   coûte pas).
5. **Parité de port** (avant tout le reste, comme ADR-0011) : sorties du réseau Go contre
   l'amont C sur ≥ 10 000 positions, écart max 1e-5 ; décisions 0/1-ply identiques sauf
   quasi-égalités (scores des deux choix à moins de 1e-4).

### 7.3 Critères d'acceptation proposés

Sur ≥ 1 000 coups et ≥ 1 000 videaux de match XG Roller++ (tirage fixe ; le corpus en a
12 101 et 2 423) et autant de jumeaux money :

| critère | match (juge XG) | money (juge Grebe 2-ply) |
|---|---|---|
| coups : perte moyenne | ≤ celle de Grebe Quick + 0,3 mill. (IC 95 % apparié) | ≤ 1,5 mill. |
| coups : perte ≥ 0,05 | aucune de plus que Grebe | aucune |
| videau : contradictions ND↔DP | 0 | 0 |
| videau : accord du verdict | ≥ Grebe − 1 point dans chaque groupe de score | ≥ 95 % |
| videau : erreurs ≥ 0,05 | ≤ Grebe | ≤ 1 % |
| équité cubeless, écart moyen | ≤ Grebe | ≤ 10 mill. contre prob5 4L de Grebe |
| vitesse (même machine, un cœur) | ≥ 3× Grebe Quick, à force égale | idem |

### 7.4 Résultats du pilote (2026-12-31, `score-2026-12-31.txt`)

1 200 décisions de match jugées par XG Roller++ (600 coups, 600 videaux) et leurs 1 200
jumeaux money (même plateau, money, Jacoby, videau conservé), jugés par Grebe Smart. Il
s'agit de la perte moyenne en millièmes, avec l'accord sur le meilleur choix. Les 8 à 25 coups
« hors liste » (choix introuvable parmi les candidats XG, surtout des égalités en course
perdue) sont exclus. Aucun écart entre deux lignes de Grebe n'est significatif à cette taille :
l'IC à 95 % apparié de #1105 était de ±0,32 mill. pour 1 164 coups.

| moteur | coups match (XG) | videaux match (XG) | coups money (Grebe 2) | videaux money (Grebe 2) |
|---|---|---|---|---|
| Grebe Quick 4L (en service) | 78,3 % · 1,90 | 89,2 % · 0,73 · 2 ≥ 0,05 | 86,8 % · 0,79 · max 32 | référence |
| Grebe Smart 4L (en service) | 81,6 % · 1,42 | id. | référence | référence |
| Grebe Quick, prob5 5L (piste A) | 78,5 % · 1,72 | 89,5 % · 0,63 · 1 ≥ 0,05 | 88,2 % · 0,66 · max 32 | 95,5 % · 0,23 |
| Grebe Smart, prob5 5L (piste A) | 82,4 % · 1,32 | id. | 94,3 % · 0,16 | 95,5 % · 0,23 |
| Grebe Quick, prob5 4L courant `1cbd8a17` | 76,7 % · 2,19 | 89,4 % · 0,75 | 87,3 % · 0,69 | 96,5 % · 0,14 |
| amont cubeful 5L 0-ply | 67,4 % · 6,58 · 12 ≥ 0,05 | 62,0 % · 25,3 · 85 ≥ 0,05 | 79,0 % · 2,05 · max 59 | 85,3 % · 7,17 · max 334 |
| amont cubeful 5L 1-ply | 69,7 % · 4,61 · 11 ≥ 0,05 | 65,7 % · 22,7 · 76 ≥ 0,05 | 84,5 % · 0,94 · max 46 | 90,7 % · 0,88 · max 58 |
| amont cubeful 4L 1-ply | 72,4 % · 4,54 | 64,8 % · 22,7 | 84,8 % · 0,94 | 90,5 % · 0,95 |
| amont prob5 5L 0-ply (cubeless) | 70,3 % · 4,26 | — | 80,7 % · 2,43 | — |
| amont prob5 5L 1-ply (cubeless) | 74,2 % · 3,14 | — | 85,8 % · 1,40 | — |

Lecture :

1. **En match, le cubeful money ne se défend pas.** Sur le videau, il perd 30 fois plus que
   Grebe, avec 76 à 85 erreurs ≥ 0,05 contre 2. Sur les coups, il perd 2,4 à 3,5 fois plus
   (contradictions ND↔DP nombreuses : la porte de l'ADR-0014 tomberait au premier passage).
   C'est attendu, puisqu'il ignore le score, mais c'est désormais mesuré.
2. **En money, PureTD 1-ply se place juste derrière Grebe Quick, jugé par Grebe Smart.** Sur les
   coups, 0,94 contre 0,79 mill. Le juge est partial : il partage le réseau 4L et le modèle de
   videau de Grebe. Il faut un juge indépendant (gnubg 2-ply ou rollouts XG money) avant de
   conclure. **PureTD 0-ply n'égale pas Grebe Quick** dans ce banc (2,05 mill., max 59).
   Ce banc ne confirme donc pas la parité de force en 0-ply : il faut le juge indépendant pour
   trancher.
3. **Piste A (prob5 5L dans Grebe)** : meilleure partout, d'un cheveu, et pour un coût de ×2.
   - Coups de match, Quick : 1,72 contre 1,90.
   - Videau de match : 0,63 contre 0,73, avec 1 erreur ≥ 0,05 au lieu de 2.
   - Écarts non significatifs à cette taille.
   - Le 4L courant de l'amont est, lui, moins bon que celui qu'embarque Grebe sur ce banc de
     match (2,19).

Ces chiffres sont un pilote. La porte XG multi-moteurs (§7.1) les refera avec ses critères.

### 7.5 Juge money indépendant : gnubg 2-ply (`juge-gnubg-2026-12-31.txt`)

gnubg 1.08.003, 2-ply cubeful, Jacoby, sans beaver. Il a jugé **l'échantillon money complet** :
600 coups et 600 videaux, 2 s par décision en moyenne, aucune erreur. Les choix de chaque
moteur ont tous été retrouvés dans la liste complète des coups de gnubg. Les chiffres sont des
pertes moyennes en millièmes, avec un IC bootstrap à 95 % (4 000 tirages, appariés sur les
mêmes décisions) de la différence avec Grebe Quick, le moteur en service.

| moteur | coups : perte [IC] | Δ contre Grebe Quick | videaux : perte [IC] | Δ contre Grebe Quick |
|---|---|---|---|---|
| Grebe Quick 4L | 2,13 [1,52 ; 2,81] | — | 0,68 [0,30 ; 1,16] | — |
| Grebe Smart 4L | 1,57 [1,03 ; 2,20] | −0,56 [−1,06 ; −0,04] **signif.** | 0,68 | 0 (même videau) |
| piste A, Quick 5L | 1,65 [1,16 ; 2,20] | −0,48 [−0,96 ; −0,05] **signif.** | 1,17 [0,67 ; 1,75] | +0,49 [+0,20 ; +0,85] **signif. (pire)** |
| piste A, Smart 5L | 1,37 [0,89 ; 1,91] | −0,76 [−1,29 ; −0,25] **signif.** | 1,17 | +0,49 **signif. (pire)** |
| amont cubeful 5L 0-ply | 3,69 [2,79 ; 4,65] | +1,56 [+0,71 ; +2,52] **signif. (pire)** | 7,32 [5,19 ; 9,70], 30 ≥ 0,05 | +6,64 **signif. (pire)** |
| amont cubeful 5L 1-ply | 2,71 [1,80 ; 3,81] | +0,58 [−0,32 ; +1,68] non signif. | 1,38 [0,83 ; 2,00] | +0,71 [+0,28 ; +1,19] **signif. (pire)** |
| amont cubeful 4L 1-ply | 2,60 | +0,47 non signif. | 1,27 | +0,59 **signif. (pire)** |
| amont prob5 5L 1-ply | 2,63 | +0,50 non signif. | — | — |

Lecture :

1. **Avec un juge indépendant, PureTD n'est pas plus fort que Grebe en money.**
   - 0-ply est nettement plus faible, sur les coups (+1,6 mill.) comme au videau (+6,6 mill.,
     30 erreurs ≥ 0,05 contre 2).
   - 1-ply fait jeu égal sur les coups (non significatif). Il est moins bon au videau
     (+0,7 mill., significatif), alors que son videau 1-ply est 3,6× plus rapide que celui de
     Grebe (2-ply).
   - **La parité de force en 0-ply n'est pas reproduite sur ces positions.**
2. **La piste A améliore les coups de façon significative et dégrade le videau money de façon
   significative.** Le modèle de videau de Grebe (efficacités 0,76 / 0,66 / 0,70) a été réglé
   avec le réseau 4L. Avec un autre réseau, il faudrait le régler de nouveau. Contre XG en
   match, la piste A n'a pas dégradé le videau (§7.4).
3. **Réserve** : gnubg 2-ply est un juge de profondeur égale à celle de Grebe Smart (l'ADR-0014
   l'écarte comme arbitre pour cette raison). Il départage les moteurs plus faibles que lui
   (0-ply, 1-ply), mais il départage mal Smart et la piste A Smart.


## 8. Plan en tranches

**Conclusion des mesures : ne pas remplacer Grebe par PureTD.** Les chiffres viennent du §4, du
§7.4 et du §7.5 :

- à profondeur égale, le code de l'amont n'est pas plus rapide que notre Grebe ;
- le 0-ply de PureTD est nettement plus faible en money (juge gnubg) ;
- le 1-ply de PureTD fait jeu égal sur les coups, est moins bon au videau, et ne sait pas jouer
  en match.

Ce qui vaut la peine d'être pris, dans l'ordre :

1. **T1 — Réseau prob5 5L dans Grebe, au choix de l'utilisateur (piste A).** Le gain est
   significatif sur les coups money (−0,5 mill. au Quick) et du même ordre en match contre XG.
   Le coût est de ×2. `tileWidth` passe à 1024 et le poids est embarqué (+4,3 Mo). C'est un
   moteur `analyst` distinct (« Grebe 5L »), car ses analyses diffèrent. Condition de sortie :
   la porte XG multi-moteurs en match.
2. **T2 — Régler le modèle de videau de Grebe pour le 5L.** La piste A dégrade le videau money
   de +0,5 mill. (significatif). Il faut régler de nouveau les efficacités (0,76 / 0,66 / 0,70),
   comme pour le 4L, contre XG, puis vérifier avec gnubg en money. T1 n'est proposé par défaut
   qu'après T2.
3. **T3 — Videau à 1-ply en option rapide.** Aujourd'hui, Grebe prend le videau à 2-ply
   (33 ms) ; à 1-ply, il prendrait environ 9 ms. C'est le seul gain de vitesse structurel
   observé. À mesurer en justesse avant de l'offrir. C'est une décision de produit
   (« Grebe Rapide »).
4. **T4 — FMA dans les noyaux, si l'utilisateur l'accepte.** Le gain est de 15 à 25 % à 1-ply
   (à confirmer à charge basse), pour des écarts inférieurs à 4e-6 et aucune décision changée.
   Cela suppose d'amender les ADR-0024 et 0106, de choisir entre `GOAMD64=v3` (processeurs
   exclus) et `math.FMA` avec repli logiciel, puis de figer à nouveau le digest et les golds
   (§4 bis). Pas de couche 0 par différences : elle n'apporte rien de mesurable et menace
   l'invariant du cache (ADR-0093).
5. **Pas de moteur PureTD cubeful** tant que l'amont n'a pas de réseau de match. À rouvrir
   quand ce chantier de l'amont aboutira ; le banc de cette étude se rejoue tel quel.

Ce qui reste de Grebe dans tous les cas : tout le moteur. Cela comprend les tables de sortie
unilatérale et bilatérale exacte, les rollouts (`engine/rollout/player_grebe.go`), l'a priori de
l'assistant de transcription (`assist/prior.go`), la MET et le modèle de videau de match. Sur
l'affichage de l'équité cubeless à côté de la cubeful (exigence 3) : Grebe calcule déjà les
deux (`CubelessEquity`, `CubefulEquity` de `Candidate`) ; afficher les deux côte à côte ne
demande pas PureTD.
