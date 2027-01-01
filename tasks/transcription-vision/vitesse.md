# Vitesse de l'assistant de transcription : où passe le temps

Issue #1137, partie D, mesuré le 2026-12-27. Rien n'est optimisé dans l'application. Le banc et les
prototypes sont jetables et hors dépôt : `~/bkgm/bancs/vitesse-assistant-2026-12-27/` (`outils/` :
`run.sh` lance une mesure, `patch.py` pose les chronomètres sur une copie de `frontend/src/vision`,
`juge.mjs` compare deux passes ; journaux dans `res/`).

## En bref

- Aujourd'hui, deux postes se valent : prendre les images une à une, et le détecteur de dés (80 à 90 %
  du temps d'un Worker). En accélérer un seul bute sur l'autre.
- Le prototype qui combine tout prend 94 s au lieu de 259 s en 640×480, et 117 s au lieu de 222 s en
  1280×720, pour 4 minutes de vidéo. Pour 70 minutes : environ 19 min au lieu de 47 à 56, et 24 min au
  lieu de 45.
- Trois gains : réseaux en WebAssembly SIMD, images par WebCodecs, une seule lecture de la vidéo.
- Lire en accéléré ou avec plusieurs `<video>` ne rapporte rien ici.

## Conditions

WebKitGTK 2.54.4 (`webkit2gtk-4.1`, politique GPU de l'application) sous Xvfb, Ryzen 7 PRO 6850U,
16 fils, GPU AMD ; WebKit n'annonce que 8 cœurs à la page. Décodage logiciel (pas de `gst-plugin-va`).
Deux extraits de 240 s, copiés sans réencodage, une image clé toutes les 15 images :

- **A** : H.264 640×480, 24 img/s, 1,1 Mbit/s ; rayon retenu 12.
- **B** : H.264 1280×720, 30 img/s, 4 Mbit/s ; rayon retenu 14.

**La machine n'a pas été au calme.** D'autres calculs la tenaient entre 15 et 40 de charge ; attendre une
charge sous 10 a échoué pendant 25 minutes. Une seule mesure est partie d'une charge de 2 (A, première
ligne), montée à 30 avant la fin. Les durées sont donc des majorants, à ± 25 % ; les rapports entre deux
lignes voisines et les écarts d'images sont plus sûrs. `performance.now()` a un pas de 1 ms.

## 1. Où passe le temps aujourd'hui

| Extrait (charge) | choix du rayon et fond | lecture des dés | repos | total | × durée |
|---|---|---|---|---|---|
| A (2 → 30) | 52 s | 130 s | 30 s | 212 s | 0,88 |
| A (15 → 31) | 71 s | 161 s | 27 s | 259 s | 1,08 |
| B (28 → 26) | 72 s | 122 s | 29 s | 222 s | 0,93 |
| B (30 → 43) | 91 s | 241 s | 73 s | 405 s | 1,69 |

La première colonne est un coût fixe par vidéo : 80 images lues à 13 rayons. Elle pèse 30 % d'un extrait
de 4 minutes, 2 à 3 % d'un match.

Passe des dés, 960 images, en ms (A à charge 15 → 31, B à 28 → 26) :

| Par image | A p50 | A p95 | A total | B p50 | B p95 | B total |
|---|---|---|---|---|---|---|
| attente du seek | 41 | 88 | 43 s | 78 | 127 | 77 s |
| présentation (`requestVideoFrameCallback`) | 6 | 15 | 6 s | 7 | 15 | 7 s |
| `drawImage` | 25 | 53 | 27 s | 34 | 49 | 34 s |
| `getImageData` | 3 | 6 | 3 s | 3 | 5 | 3 s |
| contrôle de l'image | 1 | 2 | 1 s | 1 | 2 | 1 s |
| **une image, en tout** | 78 | 145 | 81 s | 124 | 184 | 123 s |
| **attente d'un Worker libre** | 44 | 294 | 80 s | 0 | 1 | 0 s |
| écriture IndexedDB (par lot de 40) | 19 | 39 | 0,5 s | 11 | 21 | 0,3 s |

Dans les 4 Workers, en parallèle (le total est à diviser par 4) :

| Par image | A p50 | A p95 | A total | B p50 | B p95 | B total |
|---|---|---|---|---|---|---|
| mise à l'échelle | 24 | 58 | 28 s | 20 | 28 | 19 s |
| détecteur | 546 | 947 | 572 s | 364 | 452 | 349 s |
| les 8 pics, lecteurs a et b | 39 | 84 | 44 s | 30 | 39 | 29 s |

Le détecteur travaille à une échelle où un pion fait 20 pixels : son coût suit (20 / rayon)², d'où un A
plus cher que B malgré une image plus petite.

Passe des repos (A 21 événements, 176 images ; B 18 et 194). Une image s'y prend comme ci-dessus. Par
événement, le plateau coûte 907 ms en A et 615 en B (p50), dont les 24 bandes 624 / 426, le recalage
129 / 99, le redressement 82 / 63, la barre 51 / 33. Vignette : 1 à 2 ms ; choix : 4 ms ; IndexedDB : 5 à 8 ms.
Ces extraits ne redemandent que 18 et 20 % des images ; un match à longues attentes en relit bien plus
(77 % à l'essai du 26 décembre).

## 2. Les pistes

### a. Lecture continue accélérée — écartée

`requestVideoFrameCallback` rappelle sur ce poste, même sous `visibility: hidden` : le « muet » du banc
V0.1 ne vaut que pour la machine NVIDIA. Images identiques au pixel à celles des seeks.

| | A 1× | A 2× | A 4× | B 1× | B 2× | B 4× |
|---|---|---|---|---|---|---|
| instants manqués | 0 / 160 | 0 / 160 | 55 / 160 | 0 / 160 | 75 / 160 | 158 / 160 |

Les seeks font déjà 2,8× en A et 1,8× en B, sans rien manquer. `requestAnimationFrame` à 2× : une image
sur deux est fausse.

### b. Plusieurs `<video>` — écartée

| | 1 | 2 | 4 | 2 en lecture 2× | 4 en lecture 2× |
|---|---|---|---|---|---|
| A, img/s | 11,1 | 9,3 | 9,7 | 7,8 | 8,8 |
| B, img/s | 7,3 | 8,2 | 7,1 | 5,5 | 4,7 |

Les images restent identiques, mais l'attente de chaque seek croît avec le nombre de vidéos, et en
lecture continue la moitié des instants ou plus manquent : la présentation passe par un seul chemin.

### c. WebCodecs — retenue

`VideoDecoder` répond dans un Worker (H.264 supporté, images I420), là où V0.1 gelait. Il faut lire le
conteneur soi-même (≈ 40 lignes pour MP4 / MOV dans le prototype). Décodage de toutes les images, dans
l'ordre, et conversion d'une sur six ou sept :

| | seek | WebCodecs + `drawImage` | WebCodecs + conversion à nous | 4 décodeurs |
|---|---|---|---|---|
| A, img/s rendues | 11,1 | 20,8 | **43,1** (303 décodées/s) | 31,1 |
| B, img/s rendues | 7,3 | 8,2 | **13,7** (108 décodées/s) | 14,1 |

Le fil de la page est libéré. La conversion à nous (`copyTo` en I420, bicubique de ffmpeg, matrice, en
SIMD) évite la gestion des couleurs du navigateur, qui change la luminance de 3 niveaux.

Écart moyen de luminance (vignette 160×120, niveaux sur 255), sur 200 images :

| | contre le `<video>` d'aujourd'hui | contre ffmpeg, donc l'apprentissage |
|---|---|---|
| `<video>` A / B | 0 | 1,27 / 2,10 |
| WebCodecs + `drawImage` A / B | 2,92 / 2,06 | 1,65 / 1,94 |
| WebCodecs + conversion à nous A / B | 0,10 / 2,24 | 1,30 / **1,08** |

Aucune image d'un autre instant. En 1280×720, la conversion à nous est deux fois plus près des images de
l'apprentissage que ce que l'application lit aujourd'hui (voir 3).

### d. Une seule lecture — retenue

Les instants des repos sont ceux de la passe des dés : la vignette se calcule au passage (1 à 2 ms) et
seule l'image choisie est reprise. Reste une image par événement au lieu de 8 à 11 ici. Gain estimé sur
ces extraits : 7 s sur 27 en A, 16 s sur 29 en B ; il croît avec la part d'images relues. Mêmes images,
donc aucun écart. Vignettes : 19 Ko par image, 322 Mo pour 70 minutes, à mettre dans IndexedDB ou à garder
par fenêtres.

### e. 4, 6, 8 Workers — peu

Réseaux seuls, rayon 12, img/s (charge ≈ 30) :

| Workers | 1 | 2 | 4 | 6 | 8 |
|---|---|---|---|---|---|
| JS d'aujourd'hui | 1,8 | 3,4 | 6,7 | 9,8 | 13,8 |
| SIMD f32 | 4,2 | 8,2 | 13,4 | 21,8 | 21,6 |

Le banc isolé suit jusqu'à 6 ou 8, mais la chaîne combinée ne passe que de 94 à 91 s entre 4 et 8, pour
0,6 Go de plus. Mêmes résultats quel que soit le nombre.

### f. Réseaux en WebAssembly SIMD — retenue

Un Worker, ms par image (p50, rayon 12) :

| | détecteur | un lecteur | image entière | écart max des log-probabilités |
|---|---|---|---|---|
| JS | 450 | 18 | 512 | 0 |
| `multiply()` en f64 | 341 | 15 | 405 | **0, bit à bit** |
| `multiply()` en f32 | 299 | 12 | 352 | 0,02 |
| Winograd entier en f32 | 194 | 7 | 232 | 0,004 (0,07 sur les deux extraits entiers) |

`multiply()` seul ne suffit pas : les transformées de Winograd, en JS, deviennent le reste. Le Winograd
entier va 2,2 fois plus vite ; les 24 bandes du plateau, environ 2 fois. Sur les deux extraits entiers,
ses événements, repos et cases sont ceux d'aujourd'hui (tableau 3). Le module pèse 15 Ko.

Seul, il ne gagne que là où le réseau limite : lecture des dés 161 → 94 s en A, aucun gain en B
(122 → 131 s, à la charge près), où c'est le seek qui limite ; le temps processeur baisse d'un tiers.

## 3. Tout combiné

Prototype `rapide.html` : 4 Workers décodent chacun leur tranche par WebCodecs, convertissent, lisent les
dés en SIMD et gardent la vignette ; puis un décodage par événement.

| | rayon et fond | lecture | repos | total | mémoire du processus web |
|---|---|---|---|---|---|
| A aujourd'hui | 71 s | 161 s | 27 s | 259 s | 0,8 Go |
| A combiné | 33 s | 55 s | 4 s | **94 s** | 1,2 à 1,6 Go |
| B aujourd'hui | 72 s | 122 s | 29 s | 222 s | 0,9 Go |
| B combiné | 40 s | 71 s | 4 s | **117 s** | 2,1 Go |

Le réseau y tient encore 72 à 89 % du temps des Workers. La mémoire est celle d'un prototype : images non
réutilisées, 96 Mo réservés d'avance par module.

Accord des lectures ; « deux dés » compte les images où la première chaîne lit deux dés à plus de 90 % :

| | mêmes dés, images à deux dés | événements retrouvés | cases lues pareil |
|---|---|---|---|
| A : aujourd'hui → SIMD f32 | 289 / 289 | 21 / 21 | 504 / 504 |
| B : aujourd'hui → SIMD f32 | 727 / 728 | 18 / 18 | 432 / 432 |
| A : aujourd'hui → combiné | 281 / 289 | 20 / 21 | 480 / 480 |
| B : aujourd'hui → combiné | 327 / 728 | 18 / 18, plus 2 | 432 / 432 |
| A : images ffmpeg → aujourd'hui | 276 / 283 | 20 / 20, plus 1 | |
| A : images ffmpeg → combiné | 275 / 283 | 20 / 20 | |
| B : images ffmpeg → aujourd'hui | 325 / 691 | 18 / 20 | |
| B : images ffmpeg → combiné | **508 / 691** | 19 / 20, plus 1 | |

En 1280×720, la réduction de `drawImage` éloigne aujourd'hui les images de celles de l'apprentissage. La
conversion à nous en rapproche la lecture. Ces comparaisons disent l'accord entre chaînes, pas la justesse :
aucune vérité n'a été consultée. Changer la source des images est à juger sur les matchs vérifiés.

## 4. Risques

| | Linux | Windows (WebView2) | macOS (WKWebView) |
|---|---|---|---|
| WebAssembly SIMD | processeur avec AVX exigé par WebKit : garder le JS en repli | présent, non essayé | Safari 16.4 au moins, sinon repli |
| WebCodecs | a gelé tout le processus web sur la machine NVIDIA (V0.1) | attendu (Chromium 94), non essayé | Safari 16.4 au moins ; réservé aux contextes sûrs, à vérifier sous `wails://` |
| une seule lecture | aucun | aucun | aucun |

Rien n'a été essayé sous Windows ni macOS. Un gel ne se rattrape pas par un délai : avant le premier essai
de WebCodecs, écrire un drapeau, l'effacer au succès, et rester aux seeks s'il est encore là au lancement
suivant. MKV et WebM demandent un autre lecteur de conteneur ; à défaut, les seeks. AV1 non essayé.

## 5. Ordre recommandé

1. **Winograd entier en SIMD f32**, JS en repli. Résultats inchangés à l'événement près, isolé dans
   `nets/layers.js`, et condition du reste.
2. **Une seule lecture** pour les deux passes : aucun écart, aucun risque de plateforme, et le gain tient
   même là où WebCodecs manque.
3. **WebCodecs par tranches, conversion à nous**, MP4 / MOV d'abord, seeks en repli. C'est le plus gros gain
   en 1280×720, mais les images changent : porte sur les matchs vérifiés avant de livrer, et
   `CHAIN_VERSION` à augmenter.
4. **Moins de rayons essayés** (autour de celui que donnent les coins de la calibration) : 30 à 70 s de
   moins avant la première lecture. Non essayé.
5. Workers : rester à 4 ; en essayer 6 une fois la mémoire réduite.

Pour 70 minutes (coût fixe compté une fois, le reste × 17,5, aux charges mesurées) :

| | A 640×480 | B 1280×720 |
|---|---|---|
| aujourd'hui | 47 à 56 min | 45 min |
| après 1 | 37 min | 45 à 51 min |
| après 1, 2 et 3 | **19 min** (0,27×) | **24 min** (0,34×) |

Une vidéo qui relit 77 % de ses images ajoute aujourd'hui 14 à 21 min (calculé), que l'étape 2 supprime. Au
calme, les deux colonnes baisseraient ; de combien n'est pas mesuré.

## 6. Mesures sur les matchs vérifiés (2026-12-31)

Banc jetable hors dépôt : `~/bkgm/bancs/vitesse-assistant-2026-12-31/` (`outils/` : `chain.html` appelle `computeTrace` de
l'application tel quel, sur un instantané du frontend de chaque étape ; `un.sh` / `serie.sh` lancent WebKitGTK 4.1 sous Xvfb,
HOME isolé, sink nul, trois matchs à la fois au plus ; `banc` (Go, `.banc/` exclu de git) donne les événements comme
`TranscriptionEvents` et chronomètre `NewDecoder` + `Decode` depuis le début ; `convertit.py` fait de la trace un dossier de
match pour `TestWholeMatches_TraitsOfEveryPlay` ; `juge.py` juge chaque match avec la carte de P6 ajustée sans lui).

### Ce qui manque ou ne passe pas

- **N299** : la vidéo n'est plus sur le disque (`v35-match299/video.webm` pointe sur un fichier effacé).
- **R2 et R4** (AV1 en WebM) : la chaîne actuelle s'arrête, deux fois de suite et au même instant, sur « the seek timed out »
  (R2 à 7062 ms, R4 vers 191 s), au calme comme sous charge. C'est un défaut de la chaîne sur ces fichiers, pas du banc ; non
  corrigé ici. Restent **cinq matchs : R1, R3, N291, N293, N297**.
- Un premier passage de N293 s'est arrêté sans message (sous une charge de 57) ; relancé au calme, il a abouti.

### Méthode

- La vérité est celle de P6 (`assist-p5/<M>/oracle.json`), appariée aux événements Python ; elle est reportée sur les
  événements de la webview par recouvrement des intervalles (un coup sur un événement Python va à l'événement webview qui le
  recouvre le plus ; sans recouvrement, il passe « avant » le suivant : un coup par match au plus).
- Chaque match est jugé par la carte de P6 ajustée sans lui sur les traces Python (`fit.py`, cartes de l'étape ci-dessous) :
  la carte embarquée n'a vu aucune trace de la webview. Le réajustement à cinq matchs seulement ne tient pas (séparation
  complète, aucun sûr) : il n'est pas utilisé.
- **Contrôle** : `main` (169c16832) sur les traces Python des huit matchs redonne `assist-p6-4/mesure.txt` à l'identique
  (tous : 1943 coups, 213 faux, 1360 sûrs, 18 sûrs faux, AUC 0,895). Les tableaux de `plan-E-livrees.md` (P6) datent de
  l'a priori gammonNet ; sous Grebe, la référence est `assist-p6-4`. Rien n'a été recalé.
- Durées : « premières propositions » = trace complète (dés, événements, repos) + `NewDecoder` + premier lot de `Decode` ;
  « total » = trace + décodage entier. Le décodage est mesuré par `banc`, hors webview. La machine n'était pas au calme : la
  charge est notée à chaque match, les durées en dépendent du simple au double.

### Référence : `main`, chaîne de la webview

Qualité (rejeu assisté, chaque match jugé par la carte ajustée sans lui) ; entre parenthèses, les traces Python des mêmes
matchs :

| Match | Coups | Faux | Incertains | Basculés | Sûrs | Sûrs faux | IC 95 % | AUC |
|---|---|---|---|---|---|---|---|---|
| R1 | 215 | 20 (17) | 17 (28) | 16 | 168, 78 % (166) | 0 (0) | 0,0-2,2 | 0,947 (0,957) |
| R3 | 181 | 16 (15) | 21 (18) | 8 | 137, 76 % (126) | 4 (0) | 0,8-7,3 | 0,843 (0,919) |
| N291 | 304 | 28 (43) | 25 (34) | 44 | 201, 66 % (186) | 1 (6) | 0,0-2,7 | 0,872 (0,865) |
| N293 | 293 | 33 (32) | 19 (19) | 21 | 227, 77 % (232) | 5 (4) | 0,7-5,1 | 0,856 (0,866) |
| N297 | 182 | 13 (15) | 13 (15) | 8 | 132, 73 % (132) | 1 (0) | 0,0-4,1 | 0,958 (0,965) |
| **Tous** | 1175 | 110 (122) | 95 (114) | | 865, 74 % (842) | 11, 1,3 % (10, 1,2 %) | 0,6-2,3 | 0,879 (0,896) |

La chaîne de la webview fait moins de faux que les traces Python (110 contre 122) et autant de sûrs faux à un près ; R3
en concentre quatre.

Durées, en secondes (charge au début → à la fin) :

| Match (charge) | vidéo | rayon et fond | lecture des dés | événements | repos | décodage, 1er lot | premières propositions | total | × durée |
|---|---|---|---|---|---|---|---|---|---|
| R1 (10 → 5) | 3025 | 102 | 1896 | 0,4 | 629 | 1,6 | 2630 | 2650 | 0,88 |
| R3 (57 → 10) | 3416 | 278 | 5357 | 0,7 | 754 | 2,4 | 6394 | 6410 | 1,88 |
| N291 (37 → 10) | 4369 | 299 | 5980 | 1,4 | 1298 | 3,1 | 7587 | 7634 | 1,75 |
| N293 (5 → 6) | 4033 | 152 | 2268 | 0,5 | 723 | 1,0 | 3147 | 3180 | 0,79 |
| N297 (28 → 12) | 3065 | 216 | 4136 | 0,3 | 847 | 0,6 | 5202 | 5220 | 1,70 |

Le décodage pèse peu : 0,6 à 3 s jusqu'au premier lot, 18 à 47 s en tout. Les premières propositions attendent la trace
entière : dés 75 à 80 %, repos 14 à 24 %.

### Étape 2 : Winograd en WebAssembly SIMD float32 (c26ca7213)

Charge 10 à 18 pendant toute la série. Qualité :

| Match | Coups | Faux | Incertains | Basculés | Sûrs | Sûrs faux | IC 95 % | AUC |
|---|---|---|---|---|---|---|---|---|
| R1 | 215 | 20 | 17 | 16 | 168 | 0 | 0,0-2,2 | 0,947 |
| R3 | 181 | 16 | 21 | 8 | 137 | 4 | 0,8-7,3 | 0,842 |
| N291 | 304 | 28 | 26 | 43 | 200 (201) | 1 | 0,0-2,8 | 0,871 |
| N293 | 293 | 33 | 20 | 21 | 226 (227) | 5 | 0,7-5,1 | 0,856 |
| N297 | 182 | 13 | 13 | 8 | 132 | 1 | 0,0-4,1 | 0,958 |
| **Tous** | 1175 | 110 | 97 | | 863 (865) | 11 | 0,6-2,3 | 0,879 |

**Porte non tenue à la lettre** : faux et sûrs faux égaux, mais deux sûrs de moins (N291 et N293, un chacun, devenus
incertains). Écart des log-probabilités en float32 ; à décider : accepter, ou sommes en f64 (`multiply()` f64, bit à bit
selon le prototype, moins rapide).

Durées (s) : total 20 901 contre 25 093 ; lecture des dés 16 194 contre 19 636 ; rayon et fond 656 contre 1047 ; repos
3908 contre 4251. La référence a tourné sous des charges de 5 à 60, celle-ci de 10 à 18 : l'écart n'est pas un gain
mesuré. Il faut relancer la référence au même régime (elle doit aussi redonner ses propres résultats, contrôle de
déterminisme).

### Étape 2 bis : Winograd SIMD exact, en float64 (024221746)

Le noyau refait les opérations float64 de `winogradConv` (JS) dans le même ordre : une voie f64x2 par sortie, sommée dans
l'ordre des entrées, transformées en float64, biais et ReLU comme le JS, `-ffp-contract=off`. Ses sorties sont **celles du
JS au bit près** (nouveau test : trois couches, bords, dilatations 1 à 3, panneaux incomplets ; `toEqual`). La tolérance
des log-probabilités du test de fidélité des dés revient à 1e-3, et `CHAIN_VERSION` des dés et des repos à leurs valeurs
de `main` : les lectures en cache restent valables, puisqu'elles sont les mêmes.

Vitesse (Node, convolution 32 → 32 sur 64 × 64, charge 5) : JS 8,9 ms, SIMD float64 2,6 ms (× 3,4), SIMD float32 1,7 ms
(× 5,5). On garde un peu plus de la moitié du gain du float32, sans rien changer aux décisions.

Contrôle sur l'extrait A (4 min, charge 34, les trois en même temps) : traces de `main`, du SIMD exact et de la lecture
unique **identiques octet pour octet** (et identiques au passage de `main` de l'après-midi). Repos : 68,7 s (`main`),
63,7 s (SIMD exact), 33,7 s (lecture unique).

### Étape 3 : triplets au même moment

La machine ne retombe pas au calme (une campagne diceFork tient environ trois cœurs en continu). Plutôt que trois séries
l'une après l'autre sous des charges différentes, chaque match passe en **triplet** : `main`, SIMD exact et lecture
unique lancés ensemble (`outils/triplets.sh`, instantanés `front-ref`, `front-simdx`, `front-lux`), un match après
l'autre. Les trois d'un triplet subissent la même charge ; le premier fini libère des cœurs pour les deux autres, ce qui
réduit l'écart mesuré (biais prudent). Les traces doivent être identiques à celles de la référence (`outils/cmp.py`) :
c'est à la fois le contrôle de déterminisme et la porte de qualité, plus stricte que le tableau.

**Premier passage des triplets** (31/12 21 h 30 → 1/1 4 h, charge 29 au départ, puis 2 à 14 ; occupation machine 64 à
98 %). Trois passes se sont arrêtées sans message, sans vidage mémoire ni fin du processus web signalée (`main` N297,
`main` N291, SIMD exact R3) : le même arrêt muet qu'avait subi N293 au premier passage de la référence, donc un défaut du
banc, pas d'un instantané. `un.sh` note désormais le code de sortie et la fin de stderr ; ces trois triplets repassent.

Déterminisme et porte, sur tout ce qui a abouti : traces **identiques octet pour octet** à celles de la référence de
l'après-midi (`main` ×2, SIMD exact ×4, lecture unique ×5). Lecture unique jugée en entier (`bilan-lux1`) : **110 faux,
11 sûrs faux, 865 sûrs**, match par match égal à la référence. **Porte tenue** pour la lecture unique ; pour le SIMD
exact, tenue sur les quatre matchs passés (traces identiques), R3 en cours.

Durées des deux triplets complets (s ; premières propositions = trace + `NewDecoder` + premier lot) :

| Match (charge) | vidéo | | dés | repos | premières propositions | × durée | mémoire web Mo |
|---|---|---|---|---|---|---|---|
| N293 (29 → 12) | 4033 | `main` | 4171 | 853 | 5030 | 1,25 | 817 |
| | | SIMD exact | 4203 | 745 | 4954 | 1,23 | 987 |
| | | lecture unique | 4181 | 273 | 4464 | 1,11 | 1022 |
| R1 (12 → 5) | 3025 | `main` | 3104 | 700 | 3813 | 1,26 | 814 |
| | | SIMD exact | 3052 | 658 | 3718 | 1,23 | 1011 |
| | | lecture unique | 3046 | 214 | 3272 | 1,08 | 979 |

- **Repos** : la lecture unique les divise par trois (1552 → 487 s) ; c'est le seul gain visible ici, −12,5 % sur les
  premières propositions.
- **Dés** : les trois instantanés d'un triplet lisent les dés dans le même temps, à 1,03 × la durée de la vidéo, alors
  que `main` seul avait lu R1 en 0,63 ×. Le SIMD exact consomme pourtant 21 à 27 % de temps CPU de moins dans le
  processus web (N293 : 16 208 → 11 907 s ; R1 : 10 651 → 8 410 s). Trois passes à la fois saturent la machine et la
  lecture des dés y est cadencée par autre chose que la convolution : le triplet compare bien les repos, pas les dés.
- **Mémoire** : pic du processus web 0,8 Go (`main`) contre 1,0 Go (SIMD exact et lecture unique) ; le surcroît vient
  du noyau (tampons float64 des spectres et des tuiles), la lecture unique n'ajoute rien de mesurable (ses vignettes
  vont dans IndexedDB).

**Second passage** (triplets N297, R3, N291). SIMD exact R3 identique à la référence : **porte du SIMD exact tenue sur
les cinq matchs** (traces identiques octet pour octet, donc mêmes 110 faux, 11 sûrs faux, 865 sûrs). `main` N297 et
N291 sont retombés, encore sans trace : « A connection to the bus can't be made », sortie 1. Cause : `xvfb-run -a` lancé
trois fois au même instant donne le même numéro d'écran à deux passes ; la plus lente perd son serveur X quand l'autre
finit (`ref1 N297` s'arrête à 01:35:48, l'instant même où le triplet suivant démarre). `un.sh` prend désormais un écran
par passe (`-n 100 + PID % 800`). Ces deux triplets de `main` n'ont pas été refaits : la série seule ci-dessous tranche
mieux, et la qualité de `main` sur ces matchs est celle de l'après-midi.

Dans tous les triplets, les trois instantanés lisent les dés dans le même temps à la seconde près (R3 : 2539, 2541,
2538 s, charge 2). Sur les cinq, SIMD exact contre lecture unique : dés 17 341 contre 17 305 s, repos 3205 contre 1002 s,
premières propositions 20 586 contre 18 362 s (−10,8 %).

### Étape 4 : série seule au calme, R1, deux tours (1/1, charge 1,2 à 2,5)

Une passe à la fois, dans l'ordre `main`, SIMD exact, lecture unique, deux fois (`outils/solo.sh`). Les six traces sont
identiques à la référence ; les deux tours se recoupent à 1 % près.

| R1 (vidéo 3025 s) | rayon et fond | dés | repos | premières propositions | × durée | CPU web s | mémoire web Mo |
|---|---|---|---|---|---|---|---|
| `main` | 66 / 68 | 1715 / 1706 | 516 / 516 | 2239 / 2230 | 0,74 | 3722 / 3707 | 821 / 784 |
| SIMD exact | 61 / 61 | 1680 / 1682 | 483 / 483 | 2170 / 2173 | 0,72 | 2977 / 2975 | 964 / 930 |
| lecture unique | 61 / 60 | 1683 / 1679 | 101 / 100 | 1793 / 1787 | 0,59 | 2699 / 2667 | 974 / 1019 |

- **SIMD exact** : −20 % de CPU dans le processus web, mais −2 % seulement sur les dés et −3 % sur les premières
  propositions. La convolution n'est plus ce qui cadence la passe des dés.
- **Lecture unique** : repos divisés par cinq (516 → 100 s), **premières propositions −20 %** (2235 → 1790 s,
  0,74 → 0,59 × la durée de la vidéo), qualité identique.
- **Mémoire** : +150 Mo pour le noyau SIMD (tampons float64 dans sa mémoire WebAssembly), +40 Mo de plus pour la lecture
  unique ; pic du processus web autour de 1 Go.

### Ce qui cadence désormais la passe des dés

Les dés se lisent au même rythme quel que soit le coût des réseaux : à 0,56 × la vidéo au calme, à 1,03 × en triplet. Or
`frameCapture.js` fait une recherche à la fois, 4 images par seconde de vidéo, et attend après chaque `seeked` la
présentation de l'image (`requestVideoFrameCallback`), jusqu'à `PRESENT_TIMEOUT_MS` = 150 ms ; une page masquée n'en
signale aucune. Soit jusqu'à 0,6 s d'attente par seconde de vidéo, hors recherche : c'est l'ordre de grandeur mesuré.
Prochain levier, non traité ici car il touche aux images lues : plusieurs éléments vidéo en parallèle sur des tranches,
ou une présentation qui n'attend pas le délai quand le canvas contrôle déjà l'image.

### Après contre-revue : le magasin des vignettes ne peut plus faire échouer l'assistant

Une écriture, une lecture ou un effacement des vignettes qui échoue (quota plein sous WebKitGTK : ~19 ko par image, ~320 Mo
pour 70 min) est noté une fois et la passe continue sans elles ; les repos reprennent alors les images. Les vignettes sont
effacées aussi après annulation ou échec, sans attendre l'effacement pour rendre la trace ; celles des autres brouillons
sont oubliées à l'ouverture. Leur signature porte la version de `restThumbnail`, le nombre d'instants et le dernier.
Le noyau retenu (SIMD ou JS) est journalisé une fois par fil. Trace de l'extrait A identique à la référence.

### Étape 5 : ne plus attendre la présentation (2027-01-01)

**Diagnostic** (`presentation/` du banc, `outils/diag.html` : par instant, durée de la recherche, image lue dès `seeked`,
image lue après la présentation ou le délai, image lue 400 ms plus tard). L'hypothèse ci-dessus ne tient qu'à moitié :
sous le banc, `requestVideoFrameCallback` rappelle pour 85 à 98 % des instants, un tour d'affichage après `seeked`
(p50 7 ms) ; le délai de 150 ms n'est atteint que là où il ne rappelle pas, par plages (23 instants d'affilée sur R1
sous charge). Ce qui cadence la passe, c'est la recherche elle-même : R1 est en H.264 à 24 img/s avec une image clé
toutes les 5,625 s, et chaque recherche exacte décode depuis la précédente (7 ms juste après une clé, 250 ms juste
avant ; p50 151 ms au calme).

| 1500 instants, pas de 750 ms, charge ~40 | R1 | N291 | N297 |
|---|---|---|---|
| rappel de présentation reçu | 1474 | 1277 | 1422 |
| attente de la présentation, somme | 6 s | 37 s | 15 s |
| recherches, somme | 495 s | 311 s | 403 s |
| image lue dès `seeked` peinte et différente de celle d'après la présentation | **0** | **0** | **0** |
| image lue dès `seeked` vide (rien de peint) | 28 | 224 | 79 |
| image peinte identique à la précédente | 0 | 0 | 0 |

Sur 4500 instants, sous forte charge, l'image peinte dès `seeked` est toujours la bonne ; quand elle n'est pas encore
là, l'affichage est vide, jamais l'image d'avant. L'attente pèse 2 à 11 % de la capture.

**Changement** (`frameCapture.js`) : l'image est lue dès `seeked` ; elle est gardée si elle est peinte et que son
empreinte (FNV-1a des pixels) diffère de celle de l'image que l'élément montrait avant la recherche — seule image qu'un
affichage en retard puisse montrer. Vide, noire ou identique, elle est relue après la présentation, comme avant. Pas
d'empreinte connue (premier instant, élément renouvelé, vidéo déplacée par ailleurs) : chemin d'avant. Le faux
`late` du banc de tests (affichage qui garde l'image d'avant) reste vert et rougit si la comparaison d'empreinte
saute ; un nouveau test rougit si la lecture dès `seeked` saute. Les images rendues ne changent pas : `CHAIN_VERSION`
ne bouge pas.
