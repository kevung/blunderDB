# PDF des feuilles en pur Go — étude du prototype

Le prototype vit dans le paquet `pkg/blunderdb/printsheet/pdfgo` (`MatchPDF`, `ListPDF`,
`ArchivePDF`). Les points d'entrée côté bibliothèque sont `database.MatchSheetPDFGo` et
`database.PaperArchivePDFGo`. Aucun chemin de production ne les appelle encore. Le prototype
repart des données de `printsheet` (`MatchSheet`, `PositionList`, `arkqr.Code` via le nouveau
`ingest.ArchiveCodes`), pas du HTML. Il porte en Go le script d'ajustement de
`printsheet.Document`, avec la même échelle `BodySizes`.

## Bibliothèque

- **`github.com/signintech/gopdf` v0.38.6** : licence MIT, pur Go, maintenue (dernier push le
  2026-11-27). Elle embarque des sous-ensembles TrueType en Identity-H, avec ToUnicode.
- **Écartée** : `go-pdf/fpdf`, archivée depuis 2025.
- **Pourquoi pas un générateur maison** : faisable, mais il faudrait réécrire le sous-ensemble
  de police TrueType, qui est le vrai travail.
- **Réserve** : gopdf tire `phpdave11/gofpdi`, une pseudo-version de 2021 qui sert à importer
  des PDF. C'est du code mort ici.
- **govulncheck** : aucune vulnérabilité dans gopdf ni gofpdi. Les seules alertes viennent de la
  bibliothèque standard du go1.26.0 local.
- **CGO** : `CGO_ENABLED=0 go build ./cmd/serve` passe.
- **Poids** : +2,8 Mo pour un binaire qui appelle les trois fonctions. Il se répartit entre les
  polices (1,58 Mo : Liberation Sans regular, bold et italic, plus DejaVu Sans Mono Bold) et le
  code. `cmd/serve` ne change pas tant qu'il n'appelle rien, grâce à l'élimination du code mort.
- **Polices** : Liberation Sans est sous SIL OFL, DejaVu sous la licence Bitstream Vera. Les deux
  sont compatibles avec la licence MIT et leurs licences sont jointes dans `pdfgo/fonts/`. C'est
  exactement ce que WebKitGTK utilise sous Linux (vérifié avec `pdffonts`), d'où la fidélité.

## Méthode

Le script `compare.sh OUT FONTDIR` rend chaque cas des deux façons. Le premier rendu est la
référence WebKitGTK, produite avec `internal/gui`, tag `sheetpdftest`. Le second est le PDF pur
Go. `diff.py` rastérise ensuite les deux à 100 dpi, applique un flou d'un pixel, puis compte un
pixel comme différent quand l'écart dépasse 48 niveaux de gris. Le **score** est la part de
pixels différents parmi les pixels encrés, en pourcentage : 0 veut dire identique.

Pour chaque page, `img/cmp-<cas>-pN.png` montre la référence, puis le pur Go, puis la
différence : rouge pour ce qui n'existe que dans la référence, bleu pour ce qui n'existe que dans
la version Go.

La taille de corps choisie par le navigateur est lue sur un `::after` blanc sur blanc. Il est
invisible et hors du flux. Les cas sont décrits dans `pkg/blunderdb/printsheet/pdfgo_test.go`.

## Itérations (score page 1 ; réel = matchs de `testdata`)

| itér. | changement | fixture | 7p fr | 7p ja | ru | el | 1 pt | synth ja | liste analyse |
|---|---|---|---|---|---|---|---|---|---|
| 1 | Nimbus Sans Narrow, d'après la pile CSS | 84,0 | 52,5 | 55,2 | 76,7 | 89,5 | 63,2 | 73,6 | 71,9 |
| 2 | Liberation Sans, la police réelle d'après `pdffonts` | 15,8 | 15,8 | 22,2 | 18,8 | 45,9 | 35,9 | 31,1 | 68,9 |
| 3 | titre mis à l'échelle deux fois ; flex-shrink de l'en-tête, du tableau et des têtes de partie | 14,5 | 10,2 | 16,6 | 12,4 | 13,2 | 24,5 | 30,3 | 68,8 |
| 4 | ligne de liste en flex aligné sur la ligne de base | = | = | = | = | = | = | = | = |
| 5 | ascendante et descendante arrondies au pixel CSS, comme WebKit | **12,7** | **10,0** | **16,4** | **12,3** | **12,8** | **24,4** | **31,1** | **39,4** |

L'itération 1 donnait aussi une mauvaise taille de corps (6,5 contre 5,75). Dès l'itération 2,
les feuilles de match ont la même taille. À l'itération 5, les listes coupent aux mêmes lignes
que la référence : 168/168/64 et 336/64, contre 172/171/57 avant.

Je me suis arrêté là. Le reste tient à la rastérisation du texte et à une dérive de moins d'un
pixel par entrée sur les pages pleines, si bien qu'un décalage d'un pixel compte comme une page
« différente ». Les pages 2 et 3 des listes et des matchs ont pourtant le même contenu, la même
taille et les mêmes coupures. Voir `img/cmp-synth-long-game-p2.png` : score 66, rendu presque
identique à l'œil.

## Résultat final par cas

Scores et détails : `scores.json`.

| cas | pages réf. (+ blanches) / Go | corps réf. / Go | score par page | Ko réf. / Go | ms réf.* / Go |
|---|---|---|---|---|---|
| fixture-match | 1 / 1 | 5,75 / 5,75 | 12,7 | 863 / 116 | 6491 / 63 |
| real-7p-fr (QR) | 1 / 1 | 9 / 9 | 10,0 | 435 / 87 | 7528 / 133 |
| real-7p-ja | 1 / 1 | 9 / 9 | 16,4 | 522 / 95 | 8096 / 127 |
| real-gammonnet-ru | 1 / 1 | 8,75 / 8,75 | 12,3 | 637 / 98 | 7643 / 156 |
| real-marseille-el | 1 / 1 | 8,5 / 8,5 | 12,8 | 642 / 108 | 7853 / 131 |
| synth-1pt | 1 / 1 | 9 / 9 | 24,4 | 618 / 84 | 7679 / 17 |
| synth-ja | 1 / 1 | 6 / 6 | 31,1 | 961 / 116 | 9931 / 63 |
| synth-long-game (420 coups) | 2 (+1) / 2 | 5,75, 8,5 / idem | 22,9 · 66,1 | 860 / 116 | 13050 / 91 |
| synth-25pt-long-names (40 parties) | 2 (+1) / **3** | 5,5, 5,5 / 5,5, 9, 5,75 | 76,6 · … | 884 / 154 | 15842 / 271 |
| synth-long-comment (16 000 car.) | **échec** (délai de 90 s) / 4 | — / 9, 9, 5,5, 7,75 | — | — / 127 | > 90 000 / 370 |
| list-analysis (400) | 3 (+2) / 3 | 5,5, 5,5, 8 / 5,5, 5,5, 8 | 39,4 · 78,9 · 92,1 | 879 / 129 | 9212 / 141 |
| list-codes (330, QR) | 3 (+2) / 3 | 5,75, 5,75, 8,25 / …, 8,5 | 34,2 · 71,5 · 93,1 | 906 / 239 | 8314 / 245 |
| list-plain-ru | 2 (+1) / 2 | 5,5, 9 / 5,5, 9 | 30,8 · 78,5 | 642 / 100 | 8685 / 82 |
| list-long (9 000 car.) | 3 (+2) / **2** | 9, 9, 6 / 5,5, 8 | — | 840 / 100 | 5789 / 64 |
| archive (3 matchs) | 1 / 1 | — | 16,5 | 364 / 93 | 4982 / 388 |

\* Les temps de la référence couvrent tout un processus de rendu : démarrage de GTK et de
WebKit, puis la boucle du script. Le temps Go couvre la mise en page et l'écriture du PDF, plus
la lecture de la base pour les cas réels.

## Ce que la comparaison révèle de la référence actuelle (WebKitGTK)

1. **Page blanche** : une page vierge s'insère après chaque feuille pleine suivie d'une autre (les
   colonnes « + blanches »). Ce défaut existe aujourd'hui en production.
2. **Commentaire de 16 000 caractères** : le script de découpe dépasse le délai de 90 s et aucun
   PDF ne sort. Le pur Go s'en sort en 370 ms : le commentaire est coupé au mot et repris sur une
   feuille suivante (`img/go-only-synth-long-comment.png`).
3. **Match en 25 points, 40 parties** : même en texte courant à 5,5 pt, la transcription déborde
   à droite (une 4e colonne est coupée au bord) et en bas. Le navigateur **cache** du contenu.
   Le pur Go va au-delà du script et poursuit la transcription sur une feuille suivante, en-tête
   répété (`spillTranscription`). C'est le seul écart volontaire de décision.
4. **list-long** : la référence laisse la ligne 12 seule sur la page 2, sans son commentaire, et
   reporte tout le commentaire en page 3. Le pur Go coupe en page 1. Ce comportement de `split`
   dans WebKit n'est pas expliqué ; à creuser avant de déclarer l'un ou l'autre correct.

## QR et réimport

`TestPDFGoArchiveRoundTrip` fait un vrai aller-retour, sur PNG produits par `pdftoppm` puis
`Database.ImportPaperArchive` dans une base vide :

- **Archive papier** (3 matchs, 200 dpi) : 3 matchs importés, aucun code manquant, aucun réparé.
- **Feuille de match** (module de 0,33 mm, 300 dpi) : 1 match importé.
- **Liste de 330 positions** (300 dpi) : 330 positions relues.

La charge jointe au PDF par `pdfattach` réimporte aussi le PDF lui-même. Les codes sont tracés
en vecteurs, un rectangle par plage de modules.

`TestPDFGoNothingOffPage` verrouille, sur les 14 cas (polices embarquées), qu'aucun tracé ne
dépasse le bas de sa page.

## Polices et langues

- **Latin, grec et cyrillique** (fr, en, de, es, it, fi, el, ru) : couverts par Liberation Sans
  embarqué, sans repli.
- **Japonais** : il faut une police CJK en TrueType à contours `glyf`. gopdf ne lit pas le CFF,
  donc ni Noto Sans CJK `.ttc` ni les `.otf`.
- **Police de la comparaison** : Noto Sans JP variable, téléchargée depuis google/fonts, sous
  SIL OFL. Elle pèse 9,6 Mo ; la graisse Regular statique, environ 5 Mo ; un sous-ensemble JIS
  niveaux 1 et 2 plus les kana, de l'ordre de 2 à 3 Mo (estimation).
- **Dans le PDF** : seul le sous-ensemble utilisé est embarqué, soit +8 Ko pour la feuille ja.
- **Gras japonais** : il retombe sur la graisse Regular. WebKit fait de même avec
  NotoSansCJKkr-Regular.

## Suite : mise en production (ADR-0122)

Le pur Go remplace l'impression WebKitGTK partout (GUI, CLI `--output *.pdf`, serveur
`"format": "pdf"`) ; `internal/gui/sheet_pdf_linux*.go` et le tag `sheetpdftest` sont retirés,
si bien que `compare.sh` ne peut plus produire la référence (garder un commit antérieur pour
une comparaison).

- **Verso des listes** : porté du script (chaque page de positions suivie de ses réponses, une
  réponse trop longue reprise au recto suivant). Contre WebKit sur 400 positions : 4 pages des
  deux côtés, mêmes coupures (1-100, 101-200…). WebKit y ajoute 3 pages blanches, ce qui casse
  l'appariement recto verso. Une réponse de 30 000 caractères fait dépasser à WebKit son délai.
- **Bloc « pas de code »** : sur la première page, après les lignes, comme le script.
- **Écart list-long, compris** : instrumenté dans WebKit, la ligne longue mesure 9 px (son
  premier fragment dans les colonnes CSS) et la hauteur du bloc `.dl.two` reste à 1 273 px
  quand le script vide le commentaire : WebKit ne recalcule pas la hauteur des colonnes après
  la mutation. `long()` répond donc faux en page 1, et `split()` croit qu'aucun préfixe ne
  tient en page 2 : la ligne y reste seule et tout le commentaire part en page 3. C'est un
  défaut du moteur ; le pur Go fait ce que le script veut (coupe en page 1, suite en page 2).
- **Dérive des pages 2-3** : aucun défaut visible (mêmes coupures, mêmes corps) ; le pur Go
  est désormais la référence.
- **Défaut trouvé en généralisant** : un nom long sans espace (« Hohenzollern-Sigmaringen »)
  dépassait la marge droite de 14,7 mm, donc la feuille. Le test « rien hors page » contrôle
  maintenant la marge droite ; un mot se coupe après un trait d'union, sinon où il faut.
- **Polices** : Noto Sans JP instanciée à 400 puis réduite (kana, JIS X 0208 entier, formes
  pleine chasse : 7 080 glyphes, 2,19 Mo) ; toutes les polices sont embarquées en gzip
  (2,15 Mo contre 3,77). Surcoût : application +3,1 Mo, `cmd/serve` +2,8 Mo.
- **Repli** : coréen romanisé, autre écriture en `[U+XXXX]`, listé dans `Report.Substituted`.

## Avis

**Garder, avec ces réserves.** Les feuilles de match pur Go collent à la référence : même nombre
de pages, même corps, mêmes coupures, avec un score de 10 à 16 sur les matchs réels dans les
quatre écritures testées. Elles sortent 50 à 100 fois plus vite, pèsent 5 à 8 fois moins lourd
et ne cachent jamais de contenu, là où la référence en cache (25 points), échoue (commentaire
long) et ajoute des pages blanches. Les codes QR se relisent.

Coût estimé du reste :

- le verso des listes et le cas « pas de code » : environ 1 jour ;
- l'élucidation de l'écart list-long ;
- le câblage GUI, CLI et serveur avec la documentation des 9 langues : 1 à 2 jours ;
- la police CJK : de +2 à +10 Mo selon le sous-ensemble ; à décider ;
- garder à l'œil `gofpdi`, qui n'est pas maintenu.

La décision de mise en production revient à l'utilisateur, sur les images de `img/`.
