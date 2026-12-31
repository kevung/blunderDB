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

## 6. Lecture d'un seul flux (branche feat/lecture-flux, 2026-12-31)

Depuis `preload='metadata'` (pas de copie dans /var/tmp), chaque instant coûte une requête : la passe des
dés tombe à 10,8 img/s sur G. Deux voies essayées sous WebKitGTK 2.54.4, Xvfb, HOME isolé, sink nul,
`MemoryMax=5G`, serveur de banc Node (plages, sans freinage).

**Lecture accélérée + `requestVideoFrameCallback` : écartée.** À 4×, 811 rappels pour 1 273 images
(`presentedFrames` les compte toutes, les rappels suivent l'écran) : 35 % des instants manqués.

**WebCodecs dans un Worker : retenue** (`frameStream.js`, `frameStreamWorker.js`, `mp4Index.js`,
`yuv.js`). L'index MP4/MOV est lu par plages ; le décodeur reçoit au plus 8 images d'avance et s'arrête
à celle qui règle le dernier instant demandé. Sans ces deux freins, le décodeur de WebKit saute des
images (constaté : une image sur neuf rendue). Chaque instant ne reçoit que l'image attendue d'après
l'index (dernière dont l'instant ne dépasse pas la cible) ; sinon, recherche dans le `<video>`. Instant
isolé (plus de 2 s du précédent) : recherche, moins chère que de repartir d'une image clé (≈ 220 ms).
La première image du flux est comparée au `<video>` (écart > 3 niveaux : flux écarté). Trace d'essai
dans `localStorage` contre le gel de WebCodecs vu sur NVIDIA.

Conversion à nous, coefficients BT.601 de `glcolorconvert` (1,164 / 1,596 / 0,391 / 0,813 / 2,018),
chroma interpolée au centre : le `<video>` de WebKitGTK applique BT.601 même à une vidéo marquée
BT.709. Écart au `<video>` sur la vignette 160×120 : 0,04 niveau (G, 640×480), 0,04 (D, 1280×720,
réduite par `drawImage` comme le `<video>`) ; au pixel, ±1 niveau au plus, 89 % identiques.

Passe des dés entière sur G (4 211 s, 16 845 images), machine calme (charge 0,6 à 4,7, aucune mesure
PureTD en cours) :

| | préparation | lecture | total | événements |
|---|---|---|---|---|
| 0.69.0 (`preload='auto'`, sauts) | 38 s | 36,5 img/s | 499 s | 304 (référence, deux passes identiques) |
| flux | 75 s | **50,4 img/s** | **410 s** | 304, dont **12 bornes différentes** |

Écart de l'instant rendu à l'instant visé : au plus 323 ms (un trou de la vidéo, l'image rendue est bien
celle que montre une recherche), aucune image sautée, aucune copie dans /var/tmp. La préparation
(482 instants épars) reste aux recherches, d'où 75 s au lieu de 38.

**Non tenu : les événements ne sont pas identiques.** 12 événements sur 304 changent de borne (fusion ou
coupure, ex. 1 086,0-1 097,0 + 1 097,75-1 118,5 → 1 086,0-1 118,5), par des images qui diffèrent d'un
niveau au plus. L'égalité au pixel avec le `<video>` n'est pas atteignable : elle dépend de
l'interpolation du GPU. Lequel est juste se juge sur les matchs vérifiés.
