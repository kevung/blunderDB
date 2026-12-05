# Thèmes et ambiances — les jetons de couleur

Étape 1 du chantier « thèmes et ambiances » : un jeu de jetons **par rôle**, une valeur par
thème, des contrastes mesurés. La source des valeurs est `frontend/src/utils/themes.js`
(`THEMES`, `UI_COLOR_TOKENS`) ; `frontend/src/tokens.css` déclare les mêmes jetons avec la
valeur de la Référence (ce que la page montre avant tout script, et la page du démon).
`frontend/src/__tests__/themes.test.js` mesure chaque contraste listé ici : une valeur qui
descend sous son plancher fait échouer la suite. Décisions amont : ADR-0031 (une palette,
migration progressive), ADR-0038 (un thème porte une palette de plateau, l'utilisateur garde
le dernier mot).

## Les huit thèmes

| id persisté | libellé (fr) | schéma | ambiance |
|---|---|---|---|
| `light` | Référence | clair | l'interface historique, corrigée (mieux/pire lisibles, Scores sourds) |
| `cream` | Crème léger | clair | la Référence adoucie, plateau presque blanc |
| `sober` | Sobre | clair | gris bleutés, un seul accent |
| `dark` | Graphite | sombre | sombre neutre ; c'est lui que `system` choisit sous un bureau sombre |
| `night` | Nuit | sombre | sombre bleuté |
| `mono` | Monochrome | sombre | gris seulement, sauf le rouge sourd du destructif et les marques du plateau |
| `contrast` | Contraste élevé | clair | noir sur blanc, texte ≥ 7:1, frontières noires |
| `print` | Imprimable | clair | ce qui survit à une imprimante noir et blanc ; le sens est dans la forme |

`system` suit `prefers-color-scheme` (Référence ou Graphite). Les identifiants `light` et `dark`
sont les clés déjà enregistrées dans les configurations : ils ne suivent pas les libellés.
Néon est écarté.

## Règles

1. **Jamais la couleur seule.** Une couleur double toujours une forme ou un texte : ▲/▼ pour
   mieux/pire, la lettre A/B/C dans une case de la carte des Scores, le libellé d'un bouton
   destructif (« Supprimer », « Abandonner le match »), le pointillé et le cercle d'un pas illégal,
   le nom du joueur à côté de sa série. Monochrome et Imprimable sont la preuve : tout doit y
   rester lisible sans teinte.
2. **Texte ≥ 4,5:1** sur chaque fond où il se pose ; **élément ≥ 3:1** (pictogramme, bord de
   contrôle, anneau de focus, marque sur le plateau). Mesure WCAG 2.x, couleur opaque (l'alpha
   des flèches n'est pas compté).
3. **Rouge = ce qui détruit.** `--color-danger` habille Supprimer, Abandonner/Forfait, Annuler
   *le match*, Régénérer l'identité. Le bouton **Annuler** d'une boîte de dialogue reste le
   bouton **neutre**. Le bouton principal est l'action de la boîte, pas l'accent partout.
4. **Sobriété.** Les aplats (Scores, cartes, séries) sont des tons sourds, mélangés à la
   surface ; aucune saturation qui jure avec l'interface. L'accent est unique par thème.
5. **Une marque sur le plateau a un liseré.** Aucune couleur ne tient 3:1 à la fois contre
   les flèches claires et les flèches sombres d'un plateau : chaque marque (flèche,
   doute, case exclue) est posée sur un liseré (`halo`) de l'encre opposée au plateau.
   La marque tient 3:1 contre son liseré, et l'un des deux tient 3:1 contre chaque fond
   (fond, flèches claires et sombres, pions des deux couleurs).
6. **Une image exportée a une seule palette** : celle de l'écran par défaut (jetons résolus à
   l'export : plateau, textes autour, bande d'analyse), ou toute en Référence si le réglage
   *Images exportées* vaut *fond clair* (`utils/exportPalette.js`). Le diagramme de rapport,
   rendu hors écran, garde `BOARD_BACKGROUND`.
7. **Un jeton nouveau** va dans les huit thèmes, dans `UI_COLOR_TOKENS` et dans `tokens.css`
   (le test l'exige), et ici avec son rôle.

## Jetons par rôle

### Fonds

| jeton | rôle |
|---|---|
| `--color-page` | la fenêtre derrière les panneaux, l'entour du plateau (`html`) |
| `--color-chrome` | barres d'outils, barre d'état, en-têtes de panneau |
| `--color-surface` | boîtes de dialogue, cartes, lignes de tableau, champs |
| `--color-surface-alt` | survol, ligne alternée, onglet inactif |
| `--color-selection` | ligne ou élément sélectionné (le texte reste `--color-text`) |
| `--color-played` | ligne du coup joué (tableaux de candidats et de videau) : lavis de `--color-success` sur la surface, ≥ 1,15:1 contre sélection, ligne alternée, survol et surface ; texte ≥ 4,5:1 |
| `--color-cube-row` | ligne d'une décision de videau dans la feuille de match : lavis lavande sous `--color-text` (≥ 4,5:1, aussi au survol), ≥ 1,15:1 contre surface, sélection, ligne alternée, survol et `--color-played` |
| `--color-row-hover` | dérivé : 7 % d'accent dans la surface |
| `--color-overlay` | voile derrière une boîte modale ou la palette de commandes |
| `--shadow-elevated` | ombre d'une boîte, d'un menu, d'une liste déroulante (un filet en Contraste/Imprimable) |

### Encres et traits

| jeton | rôle |
|---|---|
| `--color-text` | texte courant, titres |
| `--color-text-muted` | texte secondaire, aide, compteurs (≥ 4,5:1, pas un gris décoratif) |
| `--color-icon` | pictogrammes (≥ 3:1) |
| `--color-border` | filet décoratif entre deux zones, sans contraste dû |
| `--color-control-border` | le bord qui fait d'un champ ou d'un bouton un contrôle (≥ 3:1) |
| `--color-focus` | anneau de focus clavier, global dans `style.css` (`:focus-visible`) |

### Actions

| jeton | rôle |
|---|---|
| `--color-primary` / `--color-on-primary` | accent unique : lien, onglet actif, action principale |
| `--color-danger` / `--color-on-danger` | action destructive, erreur de saisie |
| `--color-exclude` | mode « Sauf » de la Recherche : encre, bord et lavis (10 % bandeau, 16 % bouton et badge), jamais un aplat ; jeton propre au mode Sauf, distinct de `--color-danger` par la teinte (ΔE Lab ≥ 20 testé) ; la case exclue du plateau (`--board-exclude`) en est le pendant (voir Marques) |

Les trois boutons : **neutre** (surface, `--color-control-border`, encre), **principal**
(`.primary` : lavis de `--color-primary` sur la surface, 14 % en clair et 26 % en sombre, bord
`--color-primary`, texte encre), **destructif** (`.danger` : lavis de `--color-danger`, 12 % en
clair et 24 % en sombre, bord et texte `--color-danger`, semi-gras ; survol : lavis +8 points ; appui : lavis du survol et anneau intérieur ; en schéma
sombre, l'encre est `color-mix(--color-danger 50 %, --color-text)`, car `--color-danger` seul
tombe sous 4,5:1 sur son lavis).
Pas d'aplat saturé : la rangée de boutons reste dans une plage de teintes resserrée, l'écart
passe par le liseré et la couleur du texte (validé sur la planche Composants). Imprimable garde
son destructif en contour gras souligné.

### États et données

| jeton | rôle |
|---|---|
| `--color-warning` / `--color-success` | avertissement, réussite, en texte (toujours avec un mot ou un signe) |
| `--color-better` / `--color-worse` | mieux / pire en texte, toujours avec ▲ / ▼ |
| `--color-player1` / `--color-player2` | séries d'un joueur dans les graphiques de match, avec son nom |
| `--color-mark` / `--color-on-mark` | occurrence trouvée dans l'aide intégrée |
| `--color-series-2` / `--color-series-3` | deuxième (pointillé) et troisième (points) série d'un graphique de Stats à plusieurs séries, avec sa légende ; la première est `--color-primary` |
| `--grade-1..6` | les six niveaux de jeu des graphiques de progression, du meilleur au pire : bande à 10 % sur la surface, pastille de légende à 25 % ; le nom du niveau est toujours écrit |
| `--map-better` / `--map-worse` / `--map-neutral` | aplats de la carte des jets (mélangés au neutre) |
| `--map-play-1..3` / `--map-play-other` | Scores A, B, C, autres (mélangés à la surface, lettre toujours présente) |
| `--color-on-map` | toute encre posée sur un aplat `--map-*` — lettres, signes, écart d'équité (distingué de la lettre par la graisse, jamais par un gris), pastille de légende ; lettres et signes posés sur un aplat `--map-*` : 4,5:1 sur chacun, aux deux bornes du mélange avec la surface (12 % et 60 %) |
| `--color-tooltip` / `--color-tooltip-border` | surface et bord d'une bulle d'aide propre à l'application |
| `--shadow-tooltip` | relief de cette bulle (filet 1 px en Contraste, aucun en Imprimable) |
| `--td-event-0..5` | couleur d'une épreuve dans la Salle, par rang dans la Rencontre (modulo 6) : liseré 3:1 sur la surface et la surface alternée, texte 4,5:1 sur son lavis à 15 % ; le nom court l'accompagne toujours |
| `--group-color-1..6` / `--group-text` | teinte d'un groupe de bibliothèques et encre posée dessus (en-tête actif) : 4,5:1, teinte 3:1 sur la surface ; en Monochrome et Imprimable la clarté seule sépare les six (≥ 1,2:1) |

### Sur le plateau (`THEMES[x].marks`, et en CSS `--board-*`)

| clé | rôle |
|---|---|
| `candidate` | flèche d'une ligne de l'analyse |
| `record` | flèche du coup écrit (transcription), neutre |
| `engine` | flèche de la ligne pointée pendant la transcription |
| `illegal` | pas illégal — en plus pointillé et cerclé |
| `halo` (`--board-mark-halo`) | liseré sous toute marque : sombre sur plateau clair, blanc sur plateau sombre |
| `mark` (`--board-mark`) | toute surbrillance de sélection, de destination ou de glisser à venir |
| `doubt` (`--board-doubt`) | ce qu'une lecture de capture n'a pas tranché |
| `exclude` (`--board-exclude`) | case interdite d'une structure « Sauf » |

Teintes d'Okabe-Ito (vermillon, bleu, gris, vert bleuté, orangé) : distinctes pour les trois
daltonismes courants ; `candidate` et `illegal` ne se distinguent que par la forme (pointillé,
cercle), ce que la règle 1 exige de toute façon. Les pions en vol de l'animation du Duel
prennent les couleurs de pions de la palette du plateau, pas de jeton à eux. Les horloges du
Duel et l'invite centrée sont de l'interface posée sur une surface : `--color-primary`,
`--shadow-elevated`.

Le liseré est déduit du plateau réellement affiché, non du thème : `marksForBoard(marks, board)`
choisit l'encre opposée à la luminance moyenne du fond et des deux flèches. `themeStore` le
recalcule à chaque changement de thème ou de palette (`boardColorsStore`) et le publie dans
`boardMarksStore`, d'où le plateau le lit ; un plateau sombre posé sous un thème clair reçoit donc
un liseré blanc. Les tons de base (`mark`, `doubt`, `exclude`) suivent le même jeu : sous un
plateau sombre ils prennent les valeurs de `MARKS_ON_DARK`, car l'ambre du doute (`#e69f00`) ne
fait que 2,25:1 contre un liseré blanc. Seuls les gris propres à Monochrome et Imprimable restent.
Le test pose les deux palettes sous les huit thèmes : chaque marque tient 3:1 contre son liseré.

**Décision (2026-12-04)** : le mode « Sauf » a sa propre couleur, accordée à la case exclue : même teinte orchidée (≈ 301°, saturation ≈ 50 %), seule la luminance change pour tenir l'encre sur le lavis. Thèmes clairs `#822b81`, contraste élevé `#632162`, thèmes sombres `#de9cdd` (anciens prunes `#a3236b`/`#9a2a66`/`#ff8fc8`/`#8a0058`). Monochrome et Imprimable gardent leurs gris, comme leur case exclue. Aucun élément du mode Sauf n'utilise `--color-danger`.

La case exclue est le pendant du mode « Sauf » : même magenta que `--color-exclude` (`#d94fd6` sur plateau clair, `#b335b2` sur sombre ; l'encre du bouton en est la même teinte, ajustée en luminance, éclairci pour tenir 3:1 contre le liseré et les pions noirs), de sorte que le bouton « Sauf » et la case hachurée se répondent. Elle reste distincte du rose d'`illegal` (`#e84882`, ΔE Lab ≈ 45, plancher testé à 30) et des autres marques (≥ 58). Monochrome et Imprimable gardent leurs gris.

## Valeurs révisées

- **Dés à valider (Duel)** : plus aucun halo dessiné. La zone de clic sur les dés reste
  (`duel-dice-halo`, invisible) avec Entrée ; la transparence des dés joués suffit à signaler
  que le coup est prêt.
- **Monochrome** : cinq niveaux étagés pour les aplats des cartes (`--map-*` du plus clair au plus
  sombre), `--color-primary` gris `#bfbfbf` (plus clair, l'aplat teinté du bouton principal tombe sous 4,5:1 au survol ou à l'appui ; le test calcule les trois états), avertissement et réussite distincts (`#bfbfbf`, `#e0e0e0`) ;
  le doute et la case exclue passent en gris, leur forme (anneau, hachures) les distingue.
- **Contraste élevé** : hiérarchie rétablie, `--color-chrome` `#e0e0e0`, `--color-surface-alt`
  `#f2f2f2`, texte secondaire `#404040` (plus de noir partout).
- **Imprimable** : fond alterné `#f2f2f2`, ligne choisie `#dcdcdc` (≥ 1,2:1 contre le fond alterné, texte
toujours à 4,5:1 dessus ; testé) ; l'action destructive est un contour gras souligné,
  non un aplat (une encre pleine serait celle de l'action principale).
- **Cartes** : aplats des thèmes sombres assombris, `--map-better` de Contraste et `--map-better`
  d'Imprimable recalés pour que `--color-on-map` tienne 4,5:1.
- `--color-border` de Référence passe de `#dddddd` à `#cccccc` (bord de champs non migrés).

## Valeurs par thème

| jeton | light | cream | sober | dark | night | mono | contrast | print |
|---|---|---|---|---|---|---|---|---|
| `--color-page` | `#f7f0e6` | `#f8f4ee` | `#eef2f7` | `#1f2023` | `#141a24` | `#1c1c1c` | `#ffffff` | `#ffffff` |
| `--color-chrome` | `#f5f5f5` | `#f5f5f4` | `#f6f8fb` | `#26272b` | `#1a2230` | `#232323` | `#e0e0e0` | `#ffffff` |
| `--color-surface` | `#ffffff` | `#ffffff` | `#ffffff` | `#222327` | `#172030` | `#202020` | `#ffffff` | `#ffffff` |
| `--color-surface-alt` | `#f7f7f7` | `#f6f6f6` | `#f4f7fa` | `#292a2f` | `#1c2638` | `#272727` | `#f2f2f2` | `#f2f2f2` |
| `--color-selection` | `#fdf3e1` | `#fbf0dc` | `#e3ecf7` | `#3b3527` | `#273a57` | `#3a3a3a` | `#ffe9a8` | `#dcdcdc` |
| `--color-text` | `#333333` | `#333333` | `#26303b` | `#e4e4e6` | `#e3e9f2` | `#e6e6e6` | `#000000` | `#111111` |
| `--color-text-muted` | `#666666` | `#646464` | `#5a6776` | `#a3a4a9` | `#9aa8bd` | `#a6a6a6` | `#404040` | `#444444` |
| `--color-icon` | `#444444` | `#4a4a4a` | `#46525f` | `#c4c5ca` | `#c0cbdb` | `#c8c8c8` | `#000000` | `#333333` |
| `--color-border` | `#cccccc` | `#dedcd8` | `#d8dfe8` | `#3a3c41` | `#2c3749` | `#3a3a3a` | `#000000` | `#999999` |
| `--color-control-border` | `#8a8a8a` | `#8c8984` | `#7d8898` | `#75777e` | `#6a7a92` | `#777777` | `#000000` | `#666666` |
| `--color-primary` | `#1976d2` | `#1f6fb5` | `#2f62a3` | `#7ab8ff` | `#7ab8ff` | `#bfbfbf` | `#0032a0` | `#333333` |
| `--color-on-primary` | `#ffffff` | `#ffffff` | `#ffffff` | `#111111` | `#0f141c` | `#111111` | `#ffffff` | `#ffffff` |
| `--color-focus` | `#1976d2` | `#1f6fb5` | `#2f62a3` | `#7ab8ff` | `#7ab8ff` | `#ffffff` | `#0032a0` | `#000000` |
| `--color-danger` | `#b3261e` | `#b3261e` | `#a8322a` | `#ff8a80` | `#ff8a80` | `#f0a49c` | `#a80000` | `#000000` |
| `--color-on-danger` | `#ffffff` | `#ffffff` | `#ffffff` | `#111111` | `#0f141c` | `#111111` | `#ffffff` | `#ffffff` |
| `--color-exclude` | `#822b81` | `#822b81` | `#822b81` | `#de9cdd` | `#de9cdd` | `#f0a8cc` | `#632162` | `#444444` |
| `--color-warning` | `#8a5a00` | `#8a5a00` | `#7d5a10` | `#e6b75c` | `#e6b75c` | `#bfbfbf` | `#5c3b00` | `#333333` |
| `--color-success` | `#2e7d32` | `#2e7d32` | `#2f6f45` | `#7cc68a` | `#7cc68a` | `#e0e0e0` | `#0a5214` | `#333333` |
| `--color-better` | `#1565c0` | `#1565c0` | `#2f62a3` | `#7ab8ff` | `#7ab8ff` | `#ffffff` | `#0032a0` | `#000000` |
| `--color-worse` | `#b4500a` | `#b4500a` | `#ad5612` | `#ffa35c` | `#ffa35c` | `#bdbdbd` | `#7a3300` | `#555555` |
| `--color-player1` | `#1565c0` | `#1565c0` | `#2f62a3` | `#7ab8ff` | `#7ab8ff` | `#ffffff` | `#0032a0` | `#000000` |
| `--color-player2` | `#b4500a` | `#b4500a` | `#ad5612` | `#ffa35c` | `#ffa35c` | `#bdbdbd` | `#7a3300` | `#555555` |
| `--color-series-2` | `#e65100` | `#e65100` | `#ad5612` | `#ffa35c` | `#ffa35c` | `#9e9e9e` | `#7a3300` | `#555555` |
| `--color-series-3` | `#2e7d32` | `#2e7d32` | `#2f6f45` | `#7cc68a` | `#7cc68a` | `#787878` | `#0a5214` | `#777777` |
| `--grade-1` | `#2e7d32` | `#2e7d32` | `#2e7d32` | `#3f9a45` | `#3f9a45` | `#545454` | `#2e7d32` | `#bdbdbd` |
| `--grade-2` | `#64a032` | `#64a032` | `#64a032` | `#78b83e` | `#78b83e` | `#707070` | `#64a032` | `#a0a0a0` |
| `--grade-3` | `#c8a01e` | `#c8a01e` | `#c8a01e` | `#d9b22c` | `#d9b22c` | `#8c8c8c` | `#c8a01e` | `#838383` |
| `--grade-4` | `#e67814` | `#e67814` | `#e67814` | `#f08a2a` | `#f08a2a` | `#a8a8a8` | `#e67814` | `#666666` |
| `--grade-5` | `#c83c1e` | `#c83c1e` | `#c83c1e` | `#e0502f` | `#e0502f` | `#c4c4c4` | `#c83c1e` | `#4a4a4a` |
| `--grade-6` | `#b71c1c` | `#b71c1c` | `#b71c1c` | `#d03030` | `#d03030` | `#e0e0e0` | `#b71c1c` | `#2e2e2e` |
| `--color-mark` | `#ffd54a` | `#ffd54a` | `#f5d77a` | `#ffd54a` | `#ffd54a` | `#f0f0f0` | `#ffd54a` | `#dddddd` |
| `--color-on-mark` | `#000000` | `#000000` | `#000000` | `#000000` | `#000000` | `#000000` | `#000000` | `#000000` |
| `--map-better` | `#4f8fd6` | `#4f8fd6` | `#5a86bf` | `#3676c5` | `#3676c5` | `#737373` | `#3675d4` | `#777777` |
| `--map-worse` | `#e08a52` | `#e08a52` | `#d08850` | `#bd5525` | `#bd5525` | `#262626` | `#c85000` | `#bbbbbb` |
| `--map-neutral` | `#d6d6d6` | `#dedcd8` | `#dfe5ec` | `#4d4d4d` | `#3a4659` | `#444444` | `#d0d0d0` | `#eeeeee` |
| `--map-play-1` | `#9ec5f0` | `#b3ddd2` | `#b0d9d4` | `#4d7e74` | `#4a7e76` | `#606060` | `#6fa8dc` | `#d9d9d9` |
| `--map-play-2` | `#f6c48f` | `#9a8fc9` | `#998fc6` | `#7468a8` | `#7468a8` | `#505050` | `#f0a150` | `#a6a6a6` |
| `--map-play-3` | `#a8d8a0` | `#d6b263` | `#d3b46e` | `#89723f` | `#897242` | `#3c3c3c` | `#7cc47f` | `#7a7a7a` |
| `--map-play-other` | `#d3b4ea` | `#e2e2e2` | `#dfe5ec` | `#3a3c41` | `#2c3749` | `#2e2e2e` | `#b4a7d6` | `#f2f2f2` |
| `--color-on-map` | `#000000` | `#000000` | `#000000` | `#ffffff` | `#ffffff` | `#ffffff` | `#000000` | `#000000` |
| `--color-tooltip` | `#ffffff` | `#ffffff` | `#ffffff` | `#222327` | `#172030` | `#202020` | `#ffffff` | `#ffffff` |
| `--color-tooltip-border` | `#8a8a8a` | `#8c8984` | `#7d8898` | `#75777e` | `#6a7a92` | `#777777` | `#000000` | `#666666` |
| `--shadow-tooltip` | `0 2px 6px rgba(0, 0, 0, 0.15)` | `0 2px 6px rgba(0, 0, 0, 0.15)` | `0 2px 6px rgba(0, 0, 0, 0.15)` | `0 2px 8px rgba(0, 0, 0, 0.5)` | `0 2px 8px rgba(0, 0, 0, 0.5)` | `0 2px 8px rgba(0, 0, 0, 0.5)` | `0 0 0 1px #000000` | `none` |
| `--group-text` | `#ffffff` | `#ffffff` | `#ffffff` | `#111111` | `#111111` | `#000000` | `#ffffff` | `#ffffff` |
| `--group-color-1` | `#3b6ea8` | `#3b6ea8` | `#3b6ea8` | `#7fb0e8` | `#7fb0e8` | `#777777` | `#0032a0` | `#747474` |
| `--group-color-2` | `#9a5422` | `#9a5422` | `#9a5422` | `#e0a070` | `#e0a070` | `#8c8c8c` | `#8a2c00` | `#626262` |
| `--group-color-3` | `#2f7349` | `#2f7349` | `#2f7349` | `#78c08e` | `#78c08e` | `#a2a2a2` | `#006400` | `#505050` |
| `--group-color-4` | `#8a4f9e` | `#8a4f9e` | `#8a4f9e` | `#c49ae0` | `#c49ae0` | `#bababa` | `#5a1e8c` | `#3f3f3f` |
| `--group-color-5` | `#a83b5c` | `#a83b5c` | `#a83b5c` | `#e88ea8` | `#e88ea8` | `#d5d5d5` | `#a8004e` | `#2d2d2d` |
| `--group-color-6` | `#6b7a2e` | `#6b7a2e` | `#6b7a2e` | `#b4c06a` | `#b4c06a` | `#f3f3f3` | `#4a5a00` | `#161616` |
| `--td-event-0` | `#1976d2` | `#1976d2` | `#1976d2` | `#64b5f6` | `#64b5f6` | `#777777` | `#0032a0` | `#747474` |
| `--td-event-1` | `#c2571a` | `#c2571a` | `#c2571a` | `#ff9a5c` | `#ff9a5c` | `#8c8c8c` | `#8a2c00` | `#626262` |
| `--td-event-2` | `#2e7d32` | `#2e7d32` | `#2e7d32` | `#66bb6a` | `#66bb6a` | `#a2a2a2` | `#006400` | `#505050` |
| `--td-event-3` | `#7b3fa0` | `#7b3fa0` | `#7b3fa0` | `#ba8bdc` | `#ba8bdc` | `#bababa` | `#5a1e8c` | `#3f3f3f` |
| `--td-event-4` | `#b0306a` | `#b0306a` | `#b0306a` | `#f06292` | `#f06292` | `#d5d5d5` | `#a8004e` | `#2d2d2d` |
| `--td-event-5` | `#8a6d00` | `#8a6d00` | `#8a6d00` | `#d4b13a` | `#d4b13a` | `#f3f3f3` | `#5c4400` | `#161616` |
| marks.`candidate` | `#e0603a` | `#e0603a` | `#e0603a` | `#e0603a` | `#e0603a` | `#e0603a` | `#e0603a` | `#e0603a` |
| marks.`record` | `#888888` | `#888888` | `#888888` | `#888888` | `#888888` | `#888888` | `#888888` | `#888888` |
| marks.`engine` | `#4a88e0` | `#4a88e0` | `#4a88e0` | `#4a88e0` | `#4a88e0` | `#4a88e0` | `#4a88e0` | `#4a88e0` |
| marks.`illegal` | `#e84882` | `#e84882` | `#e84882` | `#e84882` | `#e84882` | `#e84882` | `#e84882` | `#e84882` |
| marks.`halo` | `#141414` | `#141414` | `#141414` | `#ffffff` | `#ffffff` | `#ffffff` | `#141414` | `#141414` |
| marks.`mark` | `#009e73` | `#009e73` | `#009e73` | `#00916a` | `#00916a` | `#8c8c8c` | `#009e73` | `#808080` |
| marks.`doubt` | `#e69f00` | `#e69f00` | `#e69f00` | `#b87a00` | `#b87a00` | `#b87a00` | `#e69f00` | `#808080` |
| marks.`exclude` | `#d94fd6` | `#d94fd6` | `#d94fd6` | `#b335b2` | `#b335b2` | `#666666` | `#d94fd6` | `#777777` |

`--color-overlay` : noir à 50 % (Référence), 40-45 % teinté (Crème, Sobre, Imprimable), 60 %
(sombres, Contraste). `--shadow-elevated` : ombre portée sur les thèmes clairs et sombres, filet
plein de 2 px noir (Contraste) ou 1 px gris (Imprimable) — une ombre ne s'imprime pas.

Palette de plateau proposée par chaque thème : `THEMES[x].board` (fond, filet, flèches,
pions, dés, videau). Les clés `bar`, `num`, `shadow` et les contours de pions de la maquette
n'ont pas de place dans `BOARD_COLOR_KEYS` (persistées côté Go) : elles attendent une étape
qui étende la palette persistée.

### Plateaux des thèmes sombres : le tapis clair

Graphite, Nuit et Monochrome posent leur plateau en gris moyen (« tapis clair ») au lieu d'un
fond sombre : les pions noirs et blancs s'y détachent tous deux, ce que ne permettait pas un
fond proche du pion noir. Le fond du plateau est désormais peint (sous les pointes). Le plateau
devient clair au sens de `isLightBoard` : le liseré des marques suit (`marksForBoard`).
Aucun jeton d'interface ne change.

**Marques sur un tapis moyen.** `boardTone` classe le plateau affiché (moyenne de luminance du
fond et des deux pointes) : sombre ≤ 0,18, clair > 0,4, moyen entre les deux. Le seuil sombre
est celui d'avant, ce qui garde les marques des plateaux clairs et sombres (test de
non-régression). Sur un tapis moyen, `marksForBoard` prend un troisième jeu, `MARKS_ON_MID` :
remplissage foncé opaque, candidat `#a8381a`, coup joué `#3d3d3d`, moteur `#2c5aa8`, illégal
`#a3245c` (framboise foncé : 2,1:1 contre le tapis, 7,1:1 contre le liseré, ΔE ≥ 30 contre les
trois autres et contre la case exclue), liseré `#ffffff` ; `mark`, `doubt`, `exclude` sont ceux
du liseré blanc. Les gris propres à Monochrome restent (≥ 3,4:1 sur le blanc). Une palette
réglée par l'utilisateur dans ces tons prend le même jeu.

**Migration des palettes enregistrées.** Choisir un thème enregistrait sa palette entière.
`initBoardColors` reconnaît une palette exactement égale à celle que Graphite (versions
publiées : fond `#2a2a2a`), ou Graphite, Nuit, Monochrome au tapis sombre posaient (barre et
contour absents ou égaux au fond et à la bordure, casse ignorée) : non réglée, elle prend le
plateau du thème courant, enregistré une fois. Toute couleur modifiée la garde.

**Impression.** Aucune impression ne dessine de plateau : les feuilles (positions, match,
archive papier) sont des PDF bâtis en Go, une position écrite en ArkID et en code de réimport
(`printsheet/doc.go`). La palette « Imprimable » n'a donc aucun chemin d'impression à servir ;
copie et export d'image gardent le rendu écran.

| thème | fond | point1 | point2 | pion 1 | pion 2 | contour | bordure |
|---|---|---|---|---|---|---|---|
| Graphite | `#8c8e92` | `#5f6165` | `#77797d` | `#0b0b0d` | `#f8f8fa` | `#434549` | `#16171a` |
| Nuit | `#808fa8` | `#53627b` | `#697891` | `#090d13` | `#f4f8fd` | `#37465f` | `#0d1219` |
| Monochrome | `#8e8e8e` | `#616161` | `#797979` | `#0b0b0b` | `#f8f8f8` | `#454545` | `#141414` |

Mesuré par `themes.test.js` sous les huit thèmes : pion ≥ 3:1 contre fond, point1 et point2 ;
contour ≥ 2:1 contre chaque pion (la pile se lit pion par pion) ; flèches ≥ 1,3:1 contre le
fond ; marques ≥ 3:1 sur leur liseré.

## Contrastes mesurés

Plancher 4,5:1 pour les paires de texte, 3:1 pour `icon`, `control-border`, `focus` et les
marques. « plateau (min) » : le pire, sur fond, flèche claire, flèche sombre, pion 1 et pion 2,
du meilleur de la marque et de son liseré.

| paire | light | cream | sober | dark | night | mono | contrast | print |
|---|---|---|---|---|---|---|---|---|
| text/surface | 12.6 | 12.6 | 13.4 | 12.4 | 13.4 | 13.1 | 21.0 | 18.9 |
| text/surface-alt | 11.8 | 11.7 | 12.4 | 11.3 | 12.4 | 12.0 | 17.9 | 18.9 |
| text/chrome | 11.6 | 11.6 | 12.6 | 11.8 | 13.1 | 12.6 | 17.9 | 18.9 |
| text/page | 11.2 | 11.5 | 11.9 | 12.8 | 14.3 | 13.7 | 21.0 | 18.9 |
| text/selection | 11.5 | 11.2 | 11.2 | 9.6 | 9.4 | 9.1 | 17.5 | 16.3 |
| text-muted/surface | 5.7 | 5.9 | 5.8 | 6.3 | 6.8 | 6.7 | 21.0 | 9.7 |
| text-muted/surface-alt | 5.4 | 5.5 | 5.4 | 5.8 | 6.3 | 6.1 | 17.9 | 9.7 |
| text-muted/chrome | 5.3 | 5.4 | 5.4 | 6.0 | 6.6 | 6.5 | 17.9 | 9.7 |
| primary/surface | 4.6 | 5.3 | 6.2 | 7.6 | 7.9 | 13.1 | 10.7 | 12.6 |
| on-primary/primary | 4.6 | 5.3 | 6.2 | 9.1 | 8.9 | 15.1 | 10.7 | 12.6 |
| danger/surface | 6.5 | 6.5 | 6.7 | 6.9 | 7.2 | 8.1 | 7.9 | 21.0 |
| on-danger/danger | 6.5 | 6.5 | 6.7 | 8.3 | 8.1 | 9.4 | 7.9 | 21.0 |
| exclude/surface | 8.0 | 8.0 | 8.0 | 7.4 | 7.7 | 8.7 | 10.9 | 9.7 |
| exclude/lavis 10 % | 6.8 | 6.8 | 6.8 | 6.1 | 6.4 | 7.0 | 9.1 | 8.2 |
| exclude/lavis 16 % (surface) | 6.2 | 6.2 | 6.2 | 5.4 | 5.6 | 6.1 | 8.1 | 7.4 |
| exclude/lavis 16 % (surface-alt) | 5.8 | 5.7 | 5.7 | 4.9 | 5.2 | 5.6 | 7.4 | 6.7 |
| encre destructif/lavis repos | 5.4 | 5.4 | 5.5 | 5.8 | 6.2 | 6.1 | 6.2 | 15.9 |
| encre destructif/lavis survol et appui | 4.7 | 4.7 | 4.8 | 4.9 | 5.2 | 5.1 | 5.3 | 13.1 |
| warning/surface | 5.9 | 5.9 | 6.3 | 8.4 | 8.8 | 11.5 | 10.1 | 12.6 |
| success/surface | 5.1 | 5.1 | 6.0 | 7.7 | 8.0 | 11.5 | 9.4 | 12.6 |
| better/surface | 5.8 | 5.8 | 6.2 | 7.6 | 7.9 | 16.3 | 10.7 | 21.0 |
| worse/surface | 5.1 | 5.1 | 5.1 | 8.0 | 8.3 | 8.7 | 9.1 | 7.5 |
| player1/surface | 5.8 | 5.8 | 6.2 | 7.6 | 7.9 | 16.3 | 10.7 | 21.0 |
| player2/surface | 5.1 | 5.1 | 5.1 | 8.0 | 8.3 | 8.7 | 9.1 | 7.5 |
| séries 2 et 3/surface (min) | 3.8 | 3.8 | 5.1 | 7.7 | 8.0 | 3.7 | 9.0 | 4.5 |
| text-muted/bande de niveau à 10 % (min) | 4.8 | 5.0 | 4.9 | 5.2 | 5.6 | 5.2 | 8.7 | 8.1 |
| text/pastille de niveau à 25 % (min) | 8.1 | 8.1 | 8.6 | 7.3 | 7.9 | 6.5 | 9.0 | 9.0 |
| on-mark/mark | 14.9 | 14.9 | 14.9 | 14.9 | 14.9 | 14.9 | 14.9 | 15.5 |
| icon/surface | 9.7 | 8.9 | 8.0 | 9.1 | 10.0 | 9.7 | 21.0 | 12.6 |
| icon/chrome | 8.9 | 8.1 | 7.5 | 8.7 | 9.7 | 9.4 | 17.9 | 12.6 |
| control-border/surface | 3.5 | 3.5 | 3.6 | 3.5 | 3.7 | 3.6 | 21.0 | 5.7 |
| control-border/surface-alt | 3.2 | 3.2 | 3.3 | 3.2 | 3.5 | 3.3 | 17.9 | 5.7 |
| focus/surface | 4.6 | 5.3 | 6.2 | 7.6 | 7.9 | 16.3 | 10.7 | 21.0 |
| focus/page | 4.1 | 4.8 | 5.5 | 7.9 | 8.4 | 17.0 | 10.7 | 21.0 |
| mark.candidate/halo | 5.2 | 5.2 | 5.2 | 6.5 | 6.5 | 6.5 | 5.2 | 5.2 |
| mark.candidate/plateau (min) | 3.6 | 3.6 | 3.3 | 3.3 | 3.3 | 3.3 | 5.9 | 5.9 |
| mark.record/halo | 5.2 | 5.2 | 5.2 | 10.9 | 10.9 | 10.9 | 5.2 | 5.2 |
| mark.record/plateau (min) | 3.6 | 3.6 | 3.3 | 3.3 | 3.3 | 3.3 | 5.9 | 5.9 |
| mark.engine/halo | 5.2 | 5.2 | 5.2 | 6.7 | 6.7 | 6.7 | 5.2 | 5.2 |
| mark.engine/plateau (min) | 3.5 | 3.5 | 3.3 | 3.3 | 3.3 | 3.3 | 5.9 | 5.9 |
| mark.illegal/halo | 5.0 | 5.0 | 5.0 | 7.1 | 7.1 | 7.1 | 5.0 | 5.0 |
| mark.illegal/plateau (min) | 3.4 | 3.4 | 3.2 | 3.3 | 3.3 | 3.3 | 5.7 | 5.7 |
| mark.mark/halo | 5.4 | 5.4 | 5.4 | 4.0 | 4.0 | 3.4 | 5.4 | 4.7 |
| mark.mark/plateau (min) | 3.7 | 3.7 | 3.4 | 3.3 | 3.3 | 3.2 | 6.1 | 5.3 |
| mark.doubt/halo | 8.2 | 8.2 | 8.2 | 3.6 | 3.6 | 4.3 | 8.2 | 4.7 |
| mark.doubt/plateau (min) | 5.6 | 5.6 | 5.2 | 3.3 | 3.3 | 3.3 | 8.5 | 5.3 |
| mark.exclude/halo | 5.3 | 5.3 | 5.3 | 5.2 | 5.2 | 5.7 | 5.3 | 4.1 |
| mark.exclude/plateau (min) | 3.6 | 3.6 | 3.4 | 3.3 | 3.3 | 3.3 | 6.0 | 4.7 |

## Inventaire des surfaces colorées

Migré dans cette étape (styles partagés) :

- **Boutons** des boîtes (`Modal.svelte`) : principal et destructif en lavis, survol +8 points ;
  `ConfigModal .danger-button` idem, avec sa variante Imprimable. Fait.
- **Modales et palette** : voile `--color-overlay`, ombre `--shadow-elevated` (`Modal`,
  `CommandPalette`, `ContextMenu`, liste de la barre d'état).
- **Focus** : un anneau global `--color-focus` (`style.css`), le sélecteur de réglage le suit.
- **Aide intégrée** : surlignage de recherche `--color-mark`.
- **Entour de la fenêtre** : `html` sur `--color-page` (il restait crème sous les thèmes sombres).
- **Chrome partagé** : poignées de redimensionnement, badge et cadre « Sauf » (`App.svelte`),
  `PickList`, `TabbedPanel`, ligne en édition de `PanelTable`.
- **Plateau** : flèches, doutes de capture, case exclue (canvas, `boardScene.js`,
  `setBoardMarks` appelé par `themeStore`) ; halo des dés à valider (`DuelBoardPrompt`) : fait, rendu invisible (zone de clic seule).
- **Transcription et vidéo** : fait. La zone de dépôt du lecteur (`VideoStage .veil-half`) suit
  `--color-overlay` et `--color-primary` ; les boutons de la barre du dock (`.video-dock-place`)
  sont des boutons de barre ordinaires (`--color-surface`, `--color-text`,
  `--color-control-border`). Le reste est posé sur une image ou sur le noir du théâtre, pas sur
  une surface du thème, et garde des couleurs fixes (exceptions) : le fond noir de la scène
  vidéo, du théâtre et du dock en théâtre (`VideoStage`, `VideoPane`, `TranscriptionTheatre`,
  `VideoDock .in-theatre`, `.mode-badge.dark`), l'encre blanche et les voiles noirs ou blancs
  translucides des pastilles posées sur l'image (`VideoPane` : `.video-rate`, message du
  lecteur ; `VideoStage .video-stage-grip` ; `VideoCalibration` : boutons, sélecteurs, pas),
  l'orange d'alerte de `.calib-btn.alert` et `.calib-lost` (`VideoCalibration`, une alerte sur
  l'image), et les repères de calibration tracés sur l'image (jaune, orange, cyan, contour noir
  et blanc) : aucune teinte de thème ne tient sur toutes les images.
- **Variables jamais définies** remplacées par leur jeton de rôle : `--player1-color`,
  `--player2-color`, `--text-muted`, `--text-secondary`, `--color-error`, `--error-color`,
  `--border-color`, `--panel-bg`, `--bg-color`, `--color-bg`, `--accent`, `--color-accent` ;
  `--color-warning` et `--color-success` existent désormais.

Infobulles : ce sont des `title` natifs, peints par le système (le `color-scheme` du thème
décide clair ou sombre) ; seule l'infobulle du graphique de match (`MatchChart .tip`) est à
nous et passe avec les graphiques. Barre d'état et toasts : déjà sur les jetons.

## Panneaux à migrer, par ordre de priorité

Les composants `Document*.svelte` sont hors de cette étape (un autre chantier les modifie).

1. **Évaluation** — `EvalPanel`, `CandidateMovesTable`, `CubeVerdictTable`, `PositionFactsTable` :
   les couleurs de verdict et d'erreur deviennent `--color-better/worse`, `--map-*`.
2. **Recherche et bibliothèque** — `SearchPanel`, `CollectionPanel`, `MetadataPanel`,
   `ManagePlayersModal`, `EntityAutocomplete`, `GoToPositionModal` (ombre de focus en dur).
3. **Stats (fait)** — `stats/charts/palette.js` (lit les jetons à l'exécution : un canvas ne lit pas
   `var()`), `gradeBands.js`, `StatsErrorsTab`, `StatsTrainingTab`, `StatsProgressionTab`,
   `StatsBreakdownsTab`, `utils/canvasTable.js`.
4. **Matchs** — fait : `MatchSheet` (ligne de videau : `--color-cube-row` ; action et résultat de
   partie en `--color-text` et `--color-text-muted`), `MatchInfoBar` (le disque est un pion :
   palette du plateau, contour `border`), `MatchChart` (infobulle déjà sur `--color-tooltip`),
   `MatchPrintModal` et `PositionPrintModal` (la feuille est un HTML autonome construit par
   `printsheet`, ouvert dans le navigateur, sans le thème de l'écran).
5. **Entraînement** — fait : `AnkiPanel` (pastille d'état de carte : `--color-surface` sous
   `--color-text-muted`, y compris en révision libre ; touche de note en `--color-text-muted`),
   `TrainingPanel` (bouton de lancement : encre
   `--color-on-primary` ; notation fautive : `--color-danger`), `ResignLevelModal` (voile
   `--color-overlay`, ombre `--shadow-elevated`).
6. **Transcription et vidéo** — fait : `TranscriptionTheatre`, `TranscriptionModeBadge`,
   `VideoStage`, `VideoPane`, `VideoDock`, `VideoCalibration` (ses repères sur l'image vidéo gardent des
   couleurs fixes : ils se posent sur une image, pas sur un thème).
7. **Direction de tournoi** — fait : `TableGrid`, `DirectionView`, `ResultCard`, `BracketsView`.
   `--td-event-0..5` et `--group-color-1..6` / `--group-text` sont déclinés par thème (liseré et
   lavis d'épreuve, teinte de groupe sous son encre ; clarté seule en Monochrome et Imprimable).
   Cadre des cartes et pastilles flottantes : `--color-control-border` et `--shadow-elevated` ;
   match lent, bandeau d'avertissements, joueur ailleurs : `--color-warning` (mot présent) ;
   « ! » d'épreuve : encre `--color-warning` semi-grasse, sans aplat ; place ou case « en cours » :
   trait 2 px en `--color-text` (en alerte : `--color-danger`) ; bouton de résultat choisi :
   `--color-on-primary`.
8. **Plateau, palette persistée** — fait : `BOARD_COLOR_KEYS` gagne `bar` (fond de la barre) et
   `outline` (contour des pions, en vol et en pastille) ; les huit thèmes les déclarent
   (`bar` = `background`, `outline` = `border`). Les numéros de points et l'ombre décrivent la
   page, non le plateau : hors palette persistée. Tout texte posé sur la page autour du plateau
   (numéros de points, comptes de pips, pions sortis, scores) prend `--color-text` du thème
   (`setPageInk`, appelé par `themeStore`) ; le diagramme de rapport impose `BOARD_PAGE_INK`,
   l'encre lisible sur `BOARD_BACKGROUND` ; l'export d'image repeint la classe
   `board-page-text` au texte de sa palette, posé sur la page de la même palette. La valeur du
   videau est `readableInk` de `cube`. `boardTextContrast.test.js` retrouve le fond de chaque
   texte par la géométrie de la scène et exige 4,5:1, sous les huit thèmes et avec une palette
   du schéma opposé. `--board-shadow`
   (noir) est déclaré avec les `--board-*` de `tokens.css`. Le texte des compteurs sur pion est
   `readableInk` du pion qu'il recouvre : noir ou blanc, au moins 4,5:1 quelle que soit la
   palette. Le liseré des marques était déjà dérivé du fond réellement affiché
   (`marksForBoard`). Une palette enregistrée avant `bar` et `outline` se charge telle quelle :
   côté Go ils restent vides (`omitempty`), côté interface ils suivent le fond et la bordure de la
   palette, sans rien réécrire. Ces deux clés ne sont pas dans l'onglet Couleurs.

`.color-token-budget` est le plafond des littéraux hexadécimaux restants dans les `<style>` :
chaque étape l'abaisse.
