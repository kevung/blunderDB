# Les feuilles s'impriment en PDF pur Go, pas par le moteur web

Statut : acceptée.

## Contexte

La feuille de match, la liste de positions et l'archive papier sont des pages HTML autonomes
(`printsheet`, `arkqr`) dont un script ajuste la mise en page dans le navigateur. L'interface
les imprimait en PDF par WebKitGTK hors écran, sous Linux seulement : Windows et macOS
enregistraient la page HTML et l'ouvraient dans le navigateur ; la CLI et le serveur ne
rendaient que la page. Un rendu natif par système (WebView2, WKWebView) aurait demandé deux
chemins CGO de plus, chacun avec ses écarts.

Le prototype `printsheet/pdfgo` (étude : `tasks/pdf-pur-go/ETUDE.md`) dessine les mêmes
feuilles à partir des mêmes données, en Go pur (`github.com/signintech/gopdf`, MIT), avec les
règles du script d'ajustement. Comparé à WebKitGTK, il garde le même nombre de pages, le même
corps et les mêmes coupures, 50 à 100 fois plus vite. Il a aussi révélé des défauts du chemin
WebKit : une page blanche après chaque feuille pleine suivie d'une autre, un commentaire de
16 000 caractères qui dépassait le délai de 90 s, la transcription d'un match en 25 points en
partie cachée par le bord, et une coupure fausse des longs commentaires de liste (la hauteur
des colonnes CSS n'est pas recalculée quand le script vide un commentaire).

## Décision

1. **Toute impression PDF passe par `pdfgo`**, sur les trois systèmes et dans les trois modes :
   l'interface (`Start*Sheet`, `StartPaperArchiveExport`), la CLI (`match sheet`, `sheet`,
   `archive export` dont `--output` finit par `.pdf`) et le serveur (`"format": "pdf"`). Le
   chemin WebKitGTK est retiré. La page HTML reste une sortie de la CLI et du serveur.
2. **Le PDF porte ses codes de réimport en pièce jointe** (`pdfattach`), relue par
   `ingest.ReadArchive` ; les codes QR dessinés se relisent au scan.
3. **Les polices sont embarquées, compressées** : Liberation Sans et DejaVu Sans Mono pour le
   latin, le grec et le cyrillique ; Noto Sans JP (OFL) réduite aux kana, aux kanji JIS X 0208
   niveaux 1 et 2, à ses symboles et aux formes pleine chasse. gopdf ne lit que les contours
   `glyf`, d'où une instance TrueType statique.
4. **Un caractère qu'aucune police ne porte n'est jamais une case vide** : le coréen s'imprime
   romanisé, tout autre caractère sous son code (`[U+0645]`), et `Report.Substituted` les nomme
   (la CLI les signale).
5. **Un mot plus large que sa colonne se coupe** (après un trait d'union, sinon où il faut),
   et un texte qui dépasserait une marge est un échec de test.

## Conséquences

- Le binaire grossit de 3,1 Mo (application) et de 2,8 Mo (`cmd/serve`), polices compressées
  et code compris ; `cmd/serve` se construit toujours sans CGO.
- La mise en page n'est plus celle d'un navigateur : la référence est désormais `pdfgo`, tenue
  par ses tests (rien hors page, aller-retour des codes, écritures).
- `phpdave11/gofpdi`, tiré par gopdf et non maintenu, est du code mort ici ; govulncheck le
  surveille.
