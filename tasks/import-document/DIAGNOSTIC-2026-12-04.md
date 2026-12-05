# Import d'un livre PDF : ouverture lente, lecture lente — diagnostic (2026-12-04)

Lecture du code sur `main` (e7da3fb9e), **sans aucune mesure chronométrée** (machine chargée par
d'autres ouvriers). Les durées citées viennent des notes déjà consignées (ETUDE.md,
ERGONOMIE-2026-12.md) ; tout gain annoncé ici est une **estimation à vérifier** par le plan de la
section 5.

Signalement : (a) la fenêtre reste longtemps sur « Opening » ; (b) puis la progression s'affiche ;
(c) la lecture page à page est lente.

## 1. Chemin complet, du clic à la planche

Une seule fenêtre : `DocumentImportModal`. « Opening » n'est pas une autre modale : c'est l'étape
affichée tant qu'aucun événement de progression n'a donné un nombre de pages
(`frontend/src/components/DocumentImportModal.svelte:65`, clé `documentImport.stage.opening` =
« Opening the document… »). (b) est la même fenêtre une fois le premier événement arrivé.

| # | Phase | Où | Thread / parallélisme | Progression |
|---|---|---|---|---|
| F0 | Ctrl-I / dépôt → un seul PDF va droit à l'assistant | `services/importService.js:476-479`, `services/paperArchiveService.js:154-161` | JS | — |
| F1 | Fenêtre ouverte, phase `reading`, étape « Opening » | `services/documentImportService.js:180-183` | JS | aucune |
| G1 | **Tri archive** : `IsBlunderDBArchive` → `ingest.IsArchiveFile` lit **tout le fichier** (`os.ReadFile`), passe la regex `arkqr.payloadRe` sur tous les octets, puis `pdfattach.Files` passe `objRe.FindAllIndex` sur tout le PDF et cherche un dictionnaire par objet | `documentImportService.js:186`, `internal/gui/sheet_pdf.go:57`, `pkg/blunderdb/ingest/archive.go:497-515`, `arkqr/qr.go:132`, `pdfattach/pdfattach.go:218-250` | 1 goroutine (appel Wails) | aucune ; mesuré **2,3 s pour 37 Mo** (ERGONOMIE, essai g) → ~3,5 s pour Robertie (55 Mo) |
| G2 | Relevé gardé : `LoadDocumentReleve` → `LoadSidecar` ; si un `.releve.json` existe, `SourceSHA256` relit tout le PDF | `documentImportService.js:199`, `database/db_document.go:140-151`, `document/verify.go:243-263` | 1 goroutine | aucune |
| G3 | `AnalyzeDocument` → `tracked` → `beginCancellableImport` → `AnalyzeFile` → `AnalyzePDFFile` : **3e lecture du fichier** (`io.ReadAll`), `pdf.Open` (xref), `sha256` du fichier | `database/db_document.go:50-72`, `document/analyze_images.go:52-87`, `document/analyze.go:108-161` | 1 goroutine | aucune |
| G4 | **Passe glyphes sur toutes les pages** : `rd.Page`, `rd.Fonts`, `rd.Glyphs` (interprète du flux de contenu), `readPage` (police XG), `readSnowiePage` (`findSnowieGrids`) | `document/analyze.go:168-215` | 1 goroutine, séquentielle | **aucune sur un scan** : `opts.report` n'est appelé que si police de plateau ou entrée trouvée (`analyze.go:208-210`) |
| G5 | Livre scanné → `analyzeScans` → `structure.ReadHinted` | `document/analyze_scans.go:19-24` | 1 goroutine | — |
| G6 | Passe 1 (apprentissage du style) : pages lues une à une jusqu'à 30 plateaux à cadre tracé (`minLearned`), gardées en `memo` | `structure/structure.go:366-404` | séquentielle | `report(i+1, …)` **après chaque page** → fin de « Opening » après la **1re page lue** |
| G7 | Par page (`readPageAt`, `structure.go:293-312`) : `pdfScans.Page` → `pdf.ScanContext` (interprète **à nouveau** le flux de contenu, décode chaque image — JPEG stdlib, JPX, JBIG2, CCITT —, la peint dans un `image.Gray` à 150-300 dpi) ; `loadPage` → `fromImage` (raster `float32`) → `normalize` (fond par max 4×4, `windowFilter` 25, `uniformFilter` 9, `resample` **plein format en `float64`**, division) ; `locate` ; `extractNumbers` par zone ; `extractCaptions` si pas de couche texte | `analyze_scans.go:103-121`, `pdf/scan.go:88-196`, `structure/structure.go:245-264`, `structure/raster.go:22-135`, `structure/locate.go:398` | décodeurs JPX (`jpx/internal/j2k/tile.go:311`, `dwt.go:268,275`), échantillons (`pdf/scan.go:419`) et peinture (`pdf/scan.go:859`) en `parallel.For` sur GOMAXPROCS ; **tout le reste séquentiel** (JPEG stdlib, normalisation, localisation, nombres) | — |
| G8 | Passe 2 : pages restantes (`readPageAt`) puis `readBoard` par zone ; ne garde aucun raster (seulement colonnes, carrés, nombres) | `structure.go:416-460` | séquentielle | `report` après chaque page, limité à 4/s (`ThrottledProgress`, `db_document.go:64`) → `EventsEmit("document-analyze:progress")` (`internal/gui/app.go:158`, `import_files.go:22`) |
| G9 | **Fin** (étape « Assembling the Relevé… ») : `readLetterDocument`, `readNumbers` (chiffres du document), **4 `releve` complets** (un par coin, `corners`) + `learnPipSlots`, `keepSquares`, `readStackFigures`/`cubeFigures`/`offMarks` par plateau, `releve` final, `captionWords`, `contextEnvs`, `readContext` par plateau, `missingCubes` | `structure.go:462-533` | séquentielle | **aucune** entre la dernière page et la fin |
| G10 | `structureEntry`, `learnDefaults`, `Validate`, `Encode` JSON ; retour Wails (chaîne JSON) | `analyze_scans.go:38-56`, `db_document.go:66-71` | 1 goroutine | — |
| F2 | `keep` → `SaveDocumentReleve` (Decode + écriture atomique) si lecture complète ; `load` → `SummarizeDocumentReleve`, `ReviewDocumentReleve`, `DocumentSheet` en `Promise.all` (3 Decode du même JSON, 3 goroutines Wails) | `documentImportService.js:211-214, 84-95, 129-135` | 3 goroutines courtes | — |
| F3 | Vignettes : `DocumentDiagramImage` → `cropImage` → `pageScan`, cache d'**une** page | `database/db_document.go:268-278`, `document/verify.go:362-443` | à la demande | — |

Ce qui est recalculé ou copié :
- le fichier est lu **3 fois** en entier (G1, G3, plus G2 quand un relevé existe) et son SHA-256
  calculé 1 ou 2 fois ;
- le flux de contenu de chaque page est interprété **2 fois** (G4 `Glyphs`, G7 `ScanContext`) ;
- chaque page passe par 4 grands tableaux plein format : `image.Gray` (1 o/px), `fromImage`
  (4 o/px), `up` de `normalize` (**8 o/px**, `raster.go:128`), sortie de `normalize` (4 o/px) — à
  300 dpi sur une page lettre (≈ 8,4 Mpx) ≈ **140 Mo** transitoires par page, plus ceux de `locate` ;
- aucun modèle n'est rechargé par page : les gabarits (chiffres, mots, X/O, dollar) sont des
  `sync.OnceValue` (`caption.go:99,111`, `letters.go:49`, `context_marks.go:156,166`) ;
- aucun moteur d'analyse (gammonNet) n'est appelé pendant la lecture ; aucune écriture en base
  avant l'import (bouton Importer, `ImportDocumentReleve`).

## 2. (a) Ce qui tient « Opening » avant la première progression

Rien ne bloque l'interface (chaque appel Wails tourne dans sa goroutine) ; la fenêtre est
simplement **muette** jusqu'à la fin de la 1re page de G6. Elle attend, dans l'ordre :

1. **G1, le tri archive** : lecture complète + deux regex sur tout le binaire, ~3,5 s sur Robertie
   (extrapolé de 2,3 s / 37 Mo). Pour savoir si un PDF est une archive blunderDB il suffit de
   chercher une pièce jointe (`/EmbeddedFile`) — ce que `pdf.Open` sait déjà localiser via le
   catalogue — au lieu de scanner tous les objets.
2. **G4, la passe glyphes sur toutes les pages**, sans aucun événement : sur un livre scanné de
   400 pages elle interprète 400 flux de contenu et la couche OCR avant de lire la moindre image.
   Durée non mesurée (proportionnelle au nombre de pages et au volume de la couche texte).
3. **G3 + la 1re page de G6** : 3e lecture et SHA-256 du fichier, `pdf.Open`, puis une page entière
   décodée et localisée (de l'ordre de 5 s par page sur Robertie : 75 s pour 14 pages, ERGONOMIE).

Pour l'afficher tout de suite (sans changer la lecture) :
- émettre `Progress{Page: 0, Pages: n}` dès `pdf.Open` (`analyze.go:141`) et pendant G4 (une
  étape nommée « text layer » ou simplement page k/n) ; le front passe alors en « reading » ;
- remplacer G1 pour un PDF par un test de pièce jointe sur le `pdf.Reader` (ou le lancer en
  parallèle de G3/G4 et n'en tenir compte qu'au retour) ;
- lire le fichier une seule fois (G1, G3 partagent les octets ; G2 réutilise le SHA de G3).

## 3. (c) Leviers d'accélération

Constat de fond : **la lecture d'un livre scanné tourne sur un seul cœur**, à l'exception des
décodeurs JPX/JBIG2 et de la peinture des images. Rien n'est « déjà au maximum » : aucun
parallélisme par page n'existe, donc aucune borne mémoire n'est en jeu aujourd'hui. Sur la machine
de l'utilisateur (Ryzen 7 PRO 6850U, 8 cœurs / 16 fils, 14 Go), seuls 1 à 2 fils travaillent.

Nature des phases :
- **CPU** : décodage d'image (JPEG stdlib séquentiel ; JPX/JBIG2 déjà parallèles), `locate`,
  `extractNumbers`/`extractCaptions` (gabarits), passe G9 ;
- **mémoire (bande passante)** : `fromImage`, `normalize` (4 tableaux plein format, dont un
  `float64`), filtres — chaque page traverse ~140 Mo ;
- **I/O** : négligeable une fois le fichier en cache, mais lu 3 fois (G1-G3).

Classement (gain estimé / risque / coût) :

| Rang | Levier | Endroit | Gain estimé | Risque | Coût |
|---|---|---|---|---|---|
| 1 | **Pages lues en parallèle** (G7 : scan + normalisation + `locate` + nombres) par un pool de N ouvriers, résultats **consommés dans l'ordre** des pages → sortie identique. Passe 1 : précharger les pages en avance et garder dans `memo` celles lues au-delà des 30 échantillons (la passe 2 en a besoin de toute façon). `pdf.Reader` n'est pas sûr entre goroutines (`cache`, `objStm`, `fonts`, `decoded`, `jpx`/`jbig2` budgets, `ctx` posé par `ScanContext` : `pdf/reader.go:88-105`, `pdf/scan.go:88-90`) → un `Reader` par ouvrier sur les mêmes octets (`Open` ne copie pas), ou verrou autour de `ScanContext` si le décodage n'est pas dominant | `structure/structure.go:366-460`, `document/analyze_scans.go:96-121` | ×3 à ×5 sur la phase pages (8 cœurs ; JPX déjà parallèle en gagne moins) | faible sur le résultat si l'ordre est gardé ; budget `MaxDecoded` par lecteur à repenser ; `go test -race` | moyen |
| 2 | **Normalisation allégée** : `up` plein format `float64` (`raster.go:128`) remplacé par une interpolation ligne à ligne ; `fromImage` qui travaille directement depuis l'`image.Gray` ; à terme raster `uint8`/`uint16` hors des étapes qui exigent le flottant | `structure/raster.go:22-135` | 10-30 % par page (estimation), surtout ~**−70 Mo de pic par page**, ce qui fixe le nombre d'ouvriers du levier 1 | moyen : la sortie doit rester bit à bit (le code émule déjà l'arrondi `float32`, `raster.go:125-127`) | faible à moyen |
| 3 | **Supprimer les passes inutiles avant les pages** : G1 par test de pièce jointe sur le `Reader`, une seule lecture du fichier, G4 fondue dans l'ouvrier de page (un seul `content` + interprétation par page, glyphes et images ensemble) | `ingest/archive.go:497-515`, `document/analyze.go:108-215`, `pdf/scan.go:94-100` | −3 à −5 s fixes + durée de G4 (à mesurer) ; c'est surtout (a) | faible pour G1 ; moyen pour la fusion G4/G7 (deux lecteurs, XG et structure, se partagent la page) | faible / moyen |
| 4 | **Fin parallèle** (G9) : les 4 `releve` par coin (`structure.go:474-479`) indépendants ; `readContext` par plateau (`:517-524`) et la boucle `imagePips`/`readStackFigures` (`:485-500`) par plateau, à condition qu'ils n'écrivent que leur plateau ; plus une progression pendant G9 | `structure/structure.go:462-533` | dépend de la mesure : ERGONOMIE (F5) notait ~30 s de « Reading the document… » après 14/14 pages sur Robertie, avant les correctifs — à remesurer, c'est peut-être le premier poste sur un livre entier | moyen (état partagé à vérifier : `envs`, `prof`) | moyen |
| 5 | **Lecture reprenable** (proposition 8 d'ERGONOMIE, non faite) : relevé partiel écrit page par page, réouverture reprenant à la page suivante. Ne raccourcit pas la lecture, mais la rend fractionnable et supprime la perte d'une annulation | `documentImportService.js:211-213` (un relevé partiel n'est pas gardé), `document/analyze.go` / `structure.ReadHinted` (point de reprise) | perçu : fort sur 400 pages | moyen (le style appris en passe 1 doit être gardé dans le relevé pour reprendre à l'identique) | moyen |
| 6 | Décodeur JPEG plus rapide ou décodage en niveaux de gris seulement (Robertie : JPEG RVB 1653×2338 à 200 dpi ; seul le Y sert, `raster.go:37-39`) | `pdf/scan.go` (`picture`/`samples`) | 5-15 % sur les livres JPEG (estimation) | faible | moyen |
| 7 | Résolution de lecture plus basse (`MaxScanDPI` 300, `pdf/scan.go:37-38`) | — | fort (quadratique) | **élevé** : touche la lecture des chiffres et le 0 sûre fausse ; à n'envisager qu'avec la remesure complète du réglage | faible |

Mémoire et parallélisme : la règle « au plus 12 calculs vision » (≈ 670 Mo chacun) vaut pour la
campagne vision, pas pour l'import. Pour le levier 1, N doit se fixer sur le **pic mesuré par
ouvrier** (estimation 200-300 Mo aujourd'hui, ~150 Mo après le levier 2) :
`N = min(GOMAXPROCS/2, (mémoire disponible − 3 Go) / pic)`, soit 4 à 6 sur cette machine, en
gardant à l'esprit que l'application, la base et le WebView occupent déjà une partie des 14 Go.
`parallel.For` des décodeurs JPX utilise déjà GOMAXPROCS : avec N ouvriers il faudra borner son
découpage (ou accepter la sursouscription, sans effet mémoire notable).

## 4. Propositions d'ERGONOMIE-2026-12.md

| # | Proposition | État | Preuve |
|---|---|---|---|
| 1 | Pions éditables (B1) | fait | 404bf7776 ; vérifié essai g |
| 2 | Recadrage élargi (B4) | fait | f00cec329 ; vérifié essai g |
| 3 | Diagramme manqué : « + » par page, zone tracée | fait (geste) ; pas de miniature de page en tête de groupe | f00cec329, 7a3565bb5 |
| 4 | Côte à côte, plein écran ; grille G 2 × 4 | côte à côte fait (404bf7776, taille `sheet` 7a3565bb5) ; grille G non vérifiée | — |
| 5 | XGID : préfixe unique (B2), champ non réécrit pendant la frappe (B3) | fait | 404bf7776 ; `DocumentVerifySheet.svelte:234-240` |
| 6 | Puces stables | fait | 404bf7776 |
| 7 | Compteurs vivants | fait | 404bf7776, 4e36dff64 ; F4 vérifié essai g |
| 8 | **Lecture reprenable** | **pas fait** : Annuler garde les entrées lues dans la séance (e10d2b5bd, #1044), mais un relevé partiel n'est pas gardé (`documentImportService.js:211-213`) et la réouverture relit depuis la page 1 | essai g, « Reste » |
| 9 | Bilan cliquable | fait | 6a5198552 ; vérifié essai g |
| 10 | Focus rendu à la planche | fait | 404bf7776 ; `DocumentImportModal.svelte:81-86` |
| 11 | Plateau de police : rendu de page à l'emprise | autrement : plateau redessiné sans cadre vide | 6a5198552 |
| 12 | Provenance visible dans la collection | fait | 6a5198552 |
| F-1 … F-9, F-11 (essai touche F) | faits | 60d69c54e, 4e36dff64, b8b41cb62 |
| F-10 | touche perdue juste après un clic de vignette | non vérifié | — |
| F5 | « rien à l'écran » puis ~30 s muettes en fin | fenêtre ouverte d'emblée et étapes nommées (6a5198552, 7a3565bb5) ; **mais** G1, G4 et G9 restent sans progression : c'est le (a) du signalement | ce document |

## 5. Plan de mesure (machine calme)

Règle du banc : **pages de réglage seulement** (`~/bkgm/bancs/import-document/tirage.json`).
Les PDF de réglage extraits pour l'essai ergonomique de Robertie n'ont pas été gardés ; seuls
`ergonomie-2026-12/f/docs/magriel76-reglage.pdf` et `masterclass-reglage.pdf` (33 et 32 pages)
existent.

Documents (deux familles de codage, les deux plus longs utiles) :
- **Robertie 501** — `~/bkgm/bibliotheque/livres/501 Backgammon Problems (Bill Robertie) (Z-Library).pdf`,
  175 p., 55 Mo, JPEG RVB 200 dpi, le plus lent connu (~5 s/page) → 119 pages de réglage ;
- **Magriel 1976** — `~/bkgm/bibliotheque/livres/Backgammon -- Magriel, Paul -- 1976 -- …Anna’s Archive.pdf`,
  424 p., 23 Mo, JPX 360 dpi + masque JBIG2 → 290 pages de réglage (le plus long scanné).

Préparation (une fois) :
```bash
B=~/bkgm/bancs/import-document; M=$B/mesure/perf-2026-12; mkdir -p $M
python3 -I - "$B/tirage.json" "$M" <<'EOF'
import json,sys
t=json.load(open(sys.argv[1]))['livres']
for key,name in [('501 Backgammon Problems (Bill Robertie) (Z-Library).pdf','robertie'),
                 ([k for k in t if 'Magriel, Paul -- 1976' in k][0],'magriel76')]:
    open(f"{sys.argv[2]}/{name}.pages",'w').write(','.join(map(str,sorted(t[key]['reglage']))))
EOF
qpdf --empty --pages "<chemin Robertie>" $(cat $M/robertie.pages) -- $M/robertie-reglage.pdf
qpdf --empty --pages "<chemin Magriel 1976>" $(cat $M/magriel76.pages) -- $M/magriel76-reglage.pdf
go build -o $M/blunderdb .    # depuis le dépôt (frontend/dist présent)
```
(`reserve` et `reglage` sont des listes de pages numérotées à partir de 1.)

Instrumentation existante :
- `TestMeasureScans` (`structure/measure_scans_test.go:112-248`) : temps total, **temps de
  composition (`Scan`) par page**, pic RSS, tas final — mais il lit les pages du prototype
  (`tmp/nb/nr_<livre>.jsonl`), pas forcément le réglage : à filtrer par `tirage.json` avant usage ;
- `BenchmarkScan` (`pdf/golden_test.go:155`), `jpx`/`jbig2` `BenchmarkDecode` : décodeurs seuls ;
- aucun pprof, aucun journal par phase dans le chemin de production.

Mesures (chaque commande seule sur la machine, 3 répétitions, `GOTMPDIR` non exporté) :
1. **Bout en bout + mémoire** :
   `/usr/bin/time -v $M/blunderdb document analyze $M/robertie-reglage.pdf -o $M/r.json`
   → temps mur, temps CPU user/sys (rapport = parallélisme effectif), « Maximum resident set size ».
2. **Profil CPU et mémoire par fonction** : petit test temporaire (hors commit, dans le banc ou une
   branche) qui appelle `document.AnalyzeFile` sous `runtime/pprof` (CPU + `heap` en fin de chaque
   phase), ou `go test -tags measure ./pkg/blunderdb/document/structure -run TestMeasureScans -cpuprofile cpu.out
   -memprofile mem.out` avec `BLUNDERDB_DOCUMENT_BANC=$B BLUNDERDB_DOCUMENT_ONLY=robertie` ;
   lire `go tool pprof -top -cum cpu.out` (parts de `ScanContext`/`image/jpeg`, `normalize`,
   `locate`, `extractNumbers`, `extractCaptions`, G9).
3. **Phases chronométrées** : horodatage temporaire (même branche jetable) aux frontières G1, G3,
   G4 (début/fin), 1re page G6, fin G6, fin G8, fin G9, `Encode` ; et pour chaque page : durée de
   `ScanContext`, de `fromImage+normalize`, de `locate`, des nombres, avec `runtime.ReadMemStats`
   (`HeapInuse`, `TotalAlloc`) avant/après.
4. **CPU par cœur** : `mpstat -P ALL 1` (paquet sysstat) ou `pidstat -t -p <pid> 1` pendant la
   mesure 1 → confirme le fil unique hors JPX.
5. **Ouverture dans l'application** : `IsArchiveFile` seul sur les deux PDF complets (petit
   programme Go dans le scratchpad important `ingest`) ; puis l'application réelle (Xvfb, HOME
   isolé, recette d'ERGONOMIE) en relevant le temps entre « Open » et le premier
   `document-analyze:progress` (journal du front, `logger`).

Chiffres à relever, par livre : temps mur total ; durée de chaque phase G1-G10 ; temps par page
(médiane, p90, max) et sa ventilation décodage / normalisation / localisation / nombres ; pic RSS et
pic transitoire par page (ce qui fixe N pour le levier 1) ; CPU user ÷ mur ; part de G9 ; nombre de
diagrammes (pour rapporter G9 au plateau). Contrôle de non-régression pour toute optimisation :
relevé JSON identique octet pour octet sur les 18 livres de réglage (`mesure/remesure-2026-12/compare.py`).
