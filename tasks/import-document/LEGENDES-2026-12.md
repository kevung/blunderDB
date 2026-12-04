# Légendes des diagrammes : ce qui est lu, ce qui pourrait l'être (2026-12)

Question : les légendes imprimées sous ou à côté d'un diagramme (« Black to play 63 », « White on
roll », « Match to 7, Black 2-away », videau) peuvent-elles pré-remplir les dés, le trait, le score
et le videau comme proposition, là où le lecteur ne les remplit pas encore ?

## Méthode

- Code lu : `structure/caption.go`, `context.go`, `context_cited.go`, `context_marks.go`,
  `numbers.go` ; côté document `releve.go`, `analyze_images.go` (`structureEntry`,
  `contextXGID`, `learnDefaults`), `analyze.go` (`readPanel`).
- Mesure : `TestMeasureContextOnPages` (`document/measure_reglage_test.go`), binaire compilé depuis
  `HEAD` de `feat/import-vivant` (855ba82d0, copie `git archive`, sans les modifications en cours
  de `structure.go`/`pagecache.go`), pages de réglage de `tirage.json` seulement, 18 PDF, quatre
  lectures au plus en même temps, `BLUNDERDB_DOCUMENT_WORKERS=1`. Durée : 1 à 770 s par livre.
  Aucune page de réserve lue.
- Source d'un champ : une entrée a lu sa légende si elle porte un doute `dice`/`turn` dont la
  raison dit « named/printed beside the diagram » (famille `dice in caption`) ; c'est le seul
  chemin qui pose des dés ou un trait sans dés dessinés.
- Vérité : `verite.jsonl` ne couvre que Deep Cube 1-3 (1 043 diagrammes, police de plateau) ;
  ces livres n'impriment pas de légende de jet, leur contexte vient du panneau XG. Ailleurs,
  contrôle à l'œil sur planches « diagramme recadré + légende + lecture » (graines fixées).
- Potentiel : couche texte (`pdftotext -layout` des PDF de réglage), lignes de légende par regex
  (`(X|O|Black|Block|White|Dark|Light) (to play|on roll|rolls)`), page par page, plafonnées au
  nombre de diagrammes trouvés sur la page.

## 1. Ce que le lecteur tire déjà du texte voisin

### Livres scannés (`structure/`)

Les mots viennent de la couche texte (PDF natif ou OCR) ; sur une page **sans** couche texte,
`extractCaptions` découpe les lignes imprimées au-dessus et au-dessous du cadre (4 largeurs de
pointe hors du cadre, 2 en travers) et `captionText` ne reconnaît que 13 mots
(`wordList` : Black/White/Dark/Light, to, play, plays, rolls, rolled) et des nombres dont chaque
chiffre est reconnu ; tout autre mot vaut « ? ». Zone de voisinage en couche texte :
`nearWord`, cadre élargi de 8 pointes en travers et 4 en long, et plus près de ce diagramme que
de tout autre de la page (`nearerOther`).

| Champ | Lu dans la légende ? | Certitude |
|---|---|---|
| Dés | Oui, si aucun dé n'est dessiné : `printedDice` → `captionRolls` (couleur ouvrant la légende, « to play/plays/rolls/rolled », jet en fin de ligne), ou « Roll: 6-3 », ou « 6-3 » seul sur sa ligne. En image, `rollFigure` lit les deux chiffres parmi les faces 1-6. | Une source : `Dice` rempli, doute « dice N-N named beside the diagram, none drawn: one source » → XGID pré-rempli, entrée **à vérifier**. Certifié (`DiceRead`) seulement si le texte cite le même jet une 2e fois (coup écrit légal, « to play 41 »). Dés dessinés : comptés dans l'image, certifiés par le texte (`DiceCited`). |
| Trait | Oui, par la couleur de la même légende (`colourOf` : black/dark = 1, white/light = −1, retourné si `!BottomIsDark`). | Lu (`TurnRead`) si la numérotation imprimée du diagramme met le point 1 au jan de ce joueur (`numberedFor`) ; sinon doute « by colour only: one source ». Jamais lu sur le texte seul. |
| Trait sans jet (« White on roll », « Should Black double? ») | **Non** : ni « on roll » ni « double » ne sont reconnus. Seule règle voisine : videau possédé en haut sans dés → trait du haut, doute. | — |
| Score, longueur | Seulement le **panneau** de capture XG en couche texte (`readScore` : « score: 2 pip: 156 7 point match pip: 150 score: 4 »), chaque score attribué par le compte de pips voisin. Signe « $ » dessiné → partie libre (`readMoney`). Aucune phrase (« 2-away », « Match to 7 », « Crawford ») n'est lue. | Lu quand pips et scores concordent ; sinon doute. |
| Videau valeur / possesseur | Valeur : chiffre dans le carré (image) ou nombre de la couche texte dans la zone du videau, deux sources devant concorder ; possesseur : **place** du carré (haut/bas/milieu). Aucune phrase (« Black owns the cube », « X Doubles ») n'est lue. | Lu ou doute « cube drawn ». |

### Documents en police de plateau (`analyze.go`)

`readPanel` lit le panneau imprimé à droite par XG (score du haut, pips, longueur, pips et score du
bas, Crawford) ; trait par la marque de trait, videau et dés par les glyphes. Pas de légende en
prose. FT (police Snowie) : « the board font prints no score ».

### Côté relevé (`releve.go`, `analyze_images.go`)

- `contextXGID` écrit dans l'XGID tout ce que `Context` porte, certifié ou non : un jet d'une
  seule source est donc **déjà une proposition pré-remplie** ; le trait inconnu vaut 1 (bas).
- `Entry.Context` : `read` (tout lu et recoupé), `default` (rien de lu, défauts du document à
  confirmer une fois), `to-verify` (un champ imprimé ou dessiné non certifié : `drawnContext`),
  `uncertain`.
- `Entry.RollRead` : dés et trait certifiés par deux sources (faces entières + citation) ; seule
  exception que les défauts laissent passer.
- `Defaults.Printed` : champ (`cube`, `dice` avec trait, `score`) lu à côté d'au moins un tiers des
  diagrammes ; un champ imprimé non lu laisse l'entrée hors des défauts (`MissingScoreDoubt`).
- Conséquence : une légende lue **fait sortir** l'entrée des défauts (elle passe à vérifier) ;
  une légende non lue la laisse sous les défauts, qui disent « pas de dés, bas au trait, videau au
  centre, partie libre ».

## 2. Mesures (réglage, HEAD 855ba82d0)

Colonnes : diagrammes trouvés ; légendes lues (au moins un doute « beside the diagram ») ; dés
proposés par la légende / jets nommés mais non lus ; trait proposé par la légende / dont confirmé
par la numérotation ; dés certifiés tous chemins (dessinés surtout) ; score lu (match / libre) ;
videau lu / possédé ; contexte des entrées `default` / `to-verify` ; potentiel = lignes de légende
de la couche texte sur les pages à diagramme (dont avec jet / « on roll »).

| Livre | Diag. | Légendes lues | Dés lég. / non lus | Trait lég. / confirmé | Dés certifiés | Score match / libre | Videau lu / possédé | Défaut / à vérif. | Potentiel couche texte |
|---|---:|---:|---|---|---:|---|---|---|---|
| Robertie 501 (image) | 359 | 232 | 133 / 99 | 230 / 225 | 0 | 0 / 0 | 256 / 0 | 87 / 272 | pas de couche texte |
| Magriel/Roberts | 473 | 2 | 2 / 0 | 0 / 0 | 0 | 0 / 0 | 5 / 0 | 464 / 9 | **290** (257 jets, 5 on roll) |
| Back Checker Strategy | 217 | 0 | 0 | 0 | 65 | 0 / 0 | 156 / 34 | 138 / 79 | 1 |
| Endgame Technique | 248 | 1 | 1 / 0 | 0 | 28 | 0 / 0 | 189 / 187 | 32 / 216 | 0 |
| Opening Concepts 2017 | 244 | 0 | 0 | 0 | 83 | 0 / 0 | 6 / 6 | 220 / 24 | 3 |
| Magriel 1976 | 425 | 0 | 0 | 0 | 0 | 0 / 0 | 58 / 0 | 408 / 17 | **289** (253 jets, 10 on roll) |
| Boot Camp | 179 | 0 | 0 | 0 | 0 | 0 / 0 | 66 / 54 | 161 / 18 | **111** (61 jets, 67 on roll) |
| Deep Cube 1-3 (police) | 1 043 | — | — | — | 0 (aucun jet) | 1 043 / 0 | 1 043 / 132 | `read` 1 043 | sans objet |
| Masterclass | 191 | 0 | 0 | 0 | 89 | 0 / 189 ($) | 171 / 39 | 90 / 24 (77 `read`) | 3 |
| Bagai (image) | 126 | 27 | 15 / 12 | 27 / 0 | 0 | 0 / 0 | 51 / 49 | 77 / 49 | pas de couche texte |
| Cube Like a Boss (Olsen) | 231 | 0 | 0 | 0 | 0 | 222 / 0 | 117 / 0 | 215 / 16 | 0 |
| FT ×2 (police Snowie) | 273 | 0 | 0 | 0 | 0 | 0 / 0 | 0 / 100 | 0 / 266 | 0 (score dans les titres de section) |
| Opening Concepts 2019 (image) | 253 | 0 | 0 | 0 | 84 | 0 / 0 | 2 / 2 | 108 / 145 | pas de couche texte |
| Jacoby (image) | 70 | 0 | 0 | 0 | 0 | 0 / 0 | 0 / 0 | 70 / 0 | pas de couche texte |
| Woolsey | 157 | 0 | 0 | 0 | 0 | 0 / 0 | 0 / 0 | 157 / 0 | 0 |
| **Total** | **4 489** | **262** | **151 / 111** | **257 / 225** | 349 | 1 265 / 189 | 2 120 / 603 | 2 227 / 1 135 | **≈ 690** |

(Le total des diagrammes passe de 4 261 à la remesure à 4 489 : détection améliorée depuis,
Magriel/Roberts, OC 2019, Masterclass surtout.)

### Exactitude

- **Deep Cube 1-3 contre `verite.jsonl`** : 1 043 / 1 043 justes pour chaque champ (videau,
  possesseur, trait, dés, deux scores, Crawford, longueur). Pas de légende dans ces livres : le
  panneau et les glyphes font tout.
- **Légendes, à l'œil** (planches tirées parmi les entrées à légende lue) : Robertie 8 tirées
  (graine 11) → 6 jets proposés, **6 justes**, 2 non lus, trait bas 8/8 juste ; Bagai 8 tirées
  (graine 5) → 5 jets proposés, **5 justes**, 3 non lus, trait 8/8 juste (non confirmé, la
  numérotation de Bagai n'est jamais lue). Avec les contrôles de `feat/doc-legende` (12 Robertie,
  7 Bagai, 22 diagrammes Robertie p. 20-23) : **0 jet faux, 0 trait faux** vu sur environ 50.
- **Mauvaise attribution** : vue nulle part dans l'échantillon, alors que le cas se présente : chez
  Robertie la légende du problème précédent est imprimée juste au-dessus du cadre (« Problem 452:
  Black to play 31 » au-dessus du diagramme du 453, lu 51, juste) ; chez Bagai, p. 192, la légende
  de 117A est au-dessus du cadre de 117B (même jet, juste par chance ou par règle, on ne peut
  trancher).
- Score et videau ne viennent jamais d'une légende : rien à mesurer côté légende ; Olsen (222
  « 0-0 en 7 ») et Masterclass ($) ont été contrôlés justes à la remesure.

### Ce que les légendes non lues disent (constats)

- **Magriel ×2** : « X to Play 5-5 », « O to Play 6 - 6 », « X on Roll; X Doubles » : ≈ 290
  légendes par livre sur ~450 diagrammes. Rien n'est lu : `colourOf` ne connaît pas X/O, et
  « 3 - 3 » (trois mots) ne passe pas `reDiceWord`. L'OCR perd parfois un chiffre (« X to Play
  5 » : ≈ 100 cas sur les deux livres).
- **Boot Camp** : légende à droite du cadre, « Black to play 54 », « Black on roll » ; la couche
  OCR écrit « Block » (≈ 90 sur ≈ 100) et « 4l ». Rien n'est lu. Sur les pages à légende, 126
  entrées sont `sure` + contexte `default` avec XGID `…:0:1:00:0:0:0:0:10` : une fois les défauts
  confirmés, **elles entreraient sans dés alors que le livre imprime le jet** (p. 14 « Black to
  play 54 », p. 42 « Black to play 52 »). C'est une erreur silencieuse actuelle, pas un manque.
- **Robertie** : 127 diagrammes sans légende lue ; à l'œil (6 tirés, graine 3) 5 sont « Should
  Black double? Should White take if doubled? » (décision de videau, Noir = bas au trait, pas de
  dés : les défauts sont justes) et 1 « Black to play 53 » manqué. Les 99 jets nommés non lus
  sont des chiffres 2, 3, 5 de sa police mal reconnus (constat de `feat/doc-legende`).
- **Score imprimé en légende** : aucun livre du réglage ne l'imprime diagramme par diagramme hors
  panneau XG (déjà lu). Boot Camp parle de « 4-away/2-away » dans la prose ; FT met le score dans
  les titres de section (« Le score -1 : -4 Crawford ») ; Woolsey 4 mentions. Attribuer un
  titre de section à ses diagrammes est un autre problème (portée d'un titre), pas une légende.
- **Videau en légende** : « X Doubles », « owns the cube » : moins de 10 par livre. Négligeable.
- Jacoby, OC 2019, BCS, Endgame, OC 2017, Woolsey, Olsen : pas de légende de contexte (dés
  dessinés, ou contexte dans la prose : « Black rolls 4-1 again »).

## 3. Conclusion

**Dés et trait : oui, comme proposition, et le mécanisme existe déjà.** Un jet lu dans la légende
est déjà écrit dans l'XGID et l'entrée passe à vérifier avec un doute nommé ; le trait est même
certifié quand la numérotation concorde (225 Robertie). Ce qui manque n'est pas le principe mais
la couverture :

| Extension | Diagrammes (réglage) | Effet sur les entrées |
|---|---:|---|
| X/O comme couleurs (Magriel ×2), jet espacé « 3 - 3 », rejet d'un jet à un chiffre | ≈ 510 jets, ≈ 15 traits seuls | Faible aujourd'hui : ces entrées sont incertaines par leurs pions (lettres) ; le jet est pré-rempli pour la vérification, il ne rend aucune entrée importable. |
| Boot Camp : « Block » toléré en tête de légende, « l » pour 1 dans un jet, « on roll » | ≈ 61 jets, ≈ 67 traits | **Correctif** : ≈ 61 entrées sûres que les défauts certifieraient sans dés passent à vérifier avec le bon jet ; « on roll » confirme le trait des autres. |
| « on roll », « Should Black double? » (couche texte et `wordList` image) | Robertie ≈ 120, Boot Camp ≈ 67, Magriel ≈ 15 | Trait proposé (ou lu si numérotation) sans dés ; confirme les défauts plutôt qu'il ne les contredit. |
| Chiffres de légende de Robertie/Bagai (2, 3, 5) | 111 jets nommés non lus | Jet pré-rempli au lieu d'un doute vide. |
| Score, longueur, videau en légende | ≈ 0 par diagramme | Rien à gagner sur ce corpus. |

Gain attendu : ≈ 690 légendes de plus (de 262 à ≈ 950 sur 4 489 diagrammes), ≈ 570 jets
pré-remplis de plus, mais **presque aucune entrée importable de plus** : un jet d'une seule source
reste à vérifier (règle actuelle, à garder), et les plus gros gisements (Magriel) sont bloqués par
la lecture des pions. Le vrai bénéfice est la justesse : aujourd'hui, une légende non lue laisse
l'entrée sous des défauts qui disent « pas de dés » (Boot Camp : ≈ 61 entrées sûres fausses après
confirmation des défauts).

**Score et videau : non** sur ce corpus ; le panneau XG (déjà lu) est la seule source par
diagramme. Le score de section (FT) relèverait d'une règle de portée de titre, à part.

Risques :
- **Mauvais camp** : la couleur nommée passe par les classes de pions et `BottomIsDark` ;
  pour X/O il faudrait la classe des lettres (`letters.go` : X première classe, O seconde),
  propre à chaque document. Garde : la numérotation (`numberedFor`, 124/125 concordances
  mesurées) ; sans elle, rester doute nommé. Vu : 0 trait faux sur ≈ 50.
- **Légende d'un autre diagramme** : légendes au-dessus et au-dessous de cadres empilés
  (Robertie, Bagai), légende à droite d'un seul de deux diagrammes (Boot Camp p. 42).
  `nearerOther` tranche par la distance au champ ; aucun faux vu, mais un cas ambigu (Bagai
  p. 192) passe sans qu'on sache pourquoi. Garde à ajouter : une légende qui « ouvre » une ligne
  (« Problem N: », « Position 1-17 ») associée au cadre qu'elle suit dans l'ordre du livre, ou
  refus quand deux cadres sont à distance comparable.
- **OCR** : « Block » est un mot anglais ; ne l'accepter qu'en tête de légende suivi de
  « to play »/« on roll ». « X to Play 5 » (chiffre perdu) doit rester « jet non lu ».
- **Défauts appris** : si les légendes deviennent assez nombreuses (≥ 1/3), `learnDefaults`
  pourrait marquer `dice` comme imprimé ; il ne le fait aujourd'hui que pour des dés certifiés
  (`DiceRead && TurnRead`), à garder : une légende d'une source ne doit pas certifier.

Ce qu'il faudrait : (1) `colourOf` étendu par document (X/O selon les classes lues, variantes OCR
en tête de légende) ; (2) « on roll » et « Should X double » dans `captionRolls` et `wordList`
(trait sans dés, doute nommé) ; (3) `reDiceWord` sur trois mots « d - d » et « l » ; (4) une
mesure de contrôle : planches Boot Camp et Magriel à l'œil (≈ 20 chacune) avant fusion, et la
même remesure (`TestMeasureContextOnPages`, 18 PDF) pour vérifier 0 sûre perdue, 0 jet faux.
