# Traitement dans l'ordre, direct simulé (#1166)

Branche `feat/ordre-direct-1166`, worktree `/home/unger/src/blunderDB-ordre-1166`. Banc : celui de `vitesse.md` §6,
`~/bkgm/bancs/vitesse-assistant-2026-12-31/` (`outils/chain.html` et `outils/un.sh` étendus, voir « Banc »).

## REPRISE (à lire d'abord)

- Tranche 1 (2e4fcf4ab) : rayon et fond pris dans les 120 s qui suivent l'image de la calibration (`SETTINGS_MS`,
  `settingsWindow`), un seul fond pour toute la vidéo ; `CHAIN_VERSION` des dés à 2. **Change les dés lus** : c'est la
  seule tranche qui peut faire bouger la qualité. Série de qualité `ordre1` (instantané `front-ordre1`) lancée le
  2027-01-01 à 17 h 12 sous une charge de 18 à 42 (durées non comparables) ; résultat à juger par
  `outils/bilan.sh ordre1` puis comparer à `bilan-ref` (110 faux, 11 sûrs faux, 865 sûrs).
- Tranche 2 (367b3888e) : `computeTrace` lit dans l'ordre par morceaux de 60 s (`CHUNK_MS`) ; à chaque morceau,
  événements du préfixe, repos des événements finis depuis 20 s (`SETTLED_MS`), trace provisoire vers `onpartial`
  (`assistReadingStore.partial`). Trace finale : mêmes repos (magasin), doit être **identique octet pour octet** à
  celle de `ordre1` (`outils/cmp.py ordre1 ordre2 …`). `AssistRequest.Open` (Go) suspend la clôture de la dernière
  partie tant que la vidéo est lue.
- Tranche 3 : `vision/liveCapture.js`, direct simulé (une image n'est donnée qu'une fois son instant atteint, au
  rythme `rate`) ; compte les retours en arrière et leur profondeur.

## Renvoi 2027-01-02 (relectures opus rouges)

- Dés : lectures provisoires triées par instant ; l'échec d'une trace provisoire (`onRead`) ou de la lecture
  provisoire ne coûte qu'elle. Bornes de vidéo : test d'une lecture bornée (provisoire, réglages, `readToMs`
  dans les bornes, cache identique à une passe sans provisoire).
- Panneau : après une trace partielle, pause/reprise ou ⏹/Assistant relance la lecture ; une demande arrêtée ne
  repart pas d'elle-même (la trace entière lui est rangée pour la demande suivante) ; une trace provisoire en
  échec ne coûte qu'elle ; la reprise (`takesOver`) ne grise rien ; un décodage provisoire en cours finit avant
  que la trace provisoire suivante le remplace ; un décodage `open` n'écrit pas l'avancement.
- Ancre gardée : la trace entière est décodée depuis l'ancre qu'elle aurait eue seule (identité avec `main`).
- Lots identiques : Go n'écrit pas de pas d'annulation (`TestAssistProposeOfAnotherChanceOnlyWritesNothing`).
- Manuel : propositions provisoires pendant la lecture, huit `.po`.
- Erreurs : seul l'échec d'une trace provisoire est passé ; celui d'une trace réglée, ou une erreur que la trace
  réglée rencontrerait aussi (couleur de calibration, quota), arrête la passe tout de suite (`lasting`) ; une
  calibration en échec ferme sa voie (aucun Worker laissé).

## Tranche 1b : deux régimes (reprise du 2027-01-01, soir)

Piste 3 retenue, sur consigne de l'utilisateur (ne jamais dégrader le résultat final) :
- `dicePass.js` redevient celui de `main` (signature, `CHAIN_VERSION` 1, rayon et fonds sur toute la vidéo) : le
  cache et la trace finale sont ceux de `main`. Par-dessus, `provisionalMs` : avant les réglages de toute la vidéo,
  rayon et fond pris dans la fenêtre de 120 s depuis la calibration (`settingsWindow`, 80 + 30 images), puis
  `PROVISIONAL_MS` = 120 s depuis le début lus avec eux, **en mémoire seulement** (jamais dans le cache), chaque
  morceau rendu à `onRead(prefix, to, true)`. Ensuite la passe de `main`, par morceaux, `onRead(…, false)` à partir
  du dernier instant provisoire. Cache déjà réglé : pas de provisoire.
- Test `vision.dicePass` : le cache d'une passe avec provisoire est identique à celui d'une passe sans.
- Panneau : une trace partielle (`partial`) est décodée `open: true` ; la suivante, et la finale, la remplacent
  depuis l'ancre de la précédente. Décodée jusqu'au bout, une demande ouverte ne finit pas l'assistant
  (`decoded` reste indéfini). `requestFrom` garde `open`.
- Rayon à ±1 cran autour des coins : non fait (le worker note toutes les échelles d'un coup ; N291 14 → 12 y
  tiendrait de toute façon).
- `timings.firstSettledPartialMs` : première trace partielle réglée sur toute la vidéo.

Série `ordre3` (instantané `front-ordre3`, 2255ae36a) contre `main3` (`front-main3`, main 371ee09f1) lancée le
2027-01-01 à 21 h 45, par paires du même match, 3 à la fois (script `paires.sh`, fin : `res/paires3.FIN`) ; charge
de départ 3,6, mais les trois passes la montent à ~19 (une autre session lance aussi svelte-check). `chain.html` garde
désormais la dernière trace provisoire (`res/<tag>_<M>.provisoire.json`) et la première réglée (`reglee1.json`) ;
copie d'avant : `chain.html.avant-1166b`. Outil `.banc/props` (hors git) : coups décodés d'une trace depuis le début.

Résultats `ordre3` contre `main3` (2027-01-02) — traces finales **identiques octet pour octet** à `main3` (et à
`ref`) sur R1, N293, N297, R3. N291 `ordre3` : échec à 6 min sous une charge de 72 (autre session), « The string did
not match the expected pattern » ; relancé seul au calme le 2027-01-02 (charge 1 à 5) : trace finale **identique
octet pour octet** à `main3` et à `ref`, premières propositions à 57 s, première trace réglée à 263 s, total 2898 s
(`main3` 3995 s, mais sous charge 55 : non comparable). L'échec de la première passe ne s'est pas reproduit.

| Match | 1res propositions ordre3 s | main3 s | 1re trace réglée s | total ordre3 / main3 s | provisoires (≤ 100 s) | corrigées |
|---|---|---|---|---|---|---|
| R1 | 131 | 5144 | 494 | 5617 / 5142 | 3 | 1 (38,75 s) |
| N293 | 116 | 5697 | 430 | 5578 / 5696 | 4 | 0 |
| N297 | 538 | 5468 | 1376 | 6030 / 5468 | 4 | 0 |
| R3 | 113 | 4697 | 453 | 4943 / 4694 | 0 | 0 |

Premières propositions = première trace partielle avec repos + `banc decode` firstMs. Corrigées : coups décodés
(`.banc/props`) de la dernière trace provisoire, à 20 s ou plus de sa fin, différents du coup de la trace finale au
même événement. Échantillon mince (120 s provisoires). Surcoût total −2 à +10 %, sous charge 13 à 25 : non
conclusif. N297 : la lecture est lente sur cette vidéo (1,7 × la durée en `ref`), d'où 538 s.

Reste : série au calme (charge < 10) — délai calibration → premières propositions contre `main`, identité des
traces finales avec `bilan-ref`, part des propositions provisoires corrigées par la passe finale.

## Porte de la tranche 1 : NON TENUE (2027-01-01, 21 h 30)

`bilan-ordre1/qualite.txt` contre `bilan-ref/qualite.txt` (même juge, carte de P6 ajustée sans le match) :

| Match | rayon ref → ordre1 | faux | sûrs | sûrs faux | AUC |
|---|---|---|---|---|---|
| R1 | 14 → 16 | 20 → 15 | 168 → 165 | 0 → 0 | 0,947 → 0,938 |
| R3 | 16 → 16 | 16 → 20 | 137 → 124 | 4 → 2 | 0,843 → 0,829 |
| N291 | 14 → 12 | 28 → **43** | 201 → **174** | 1 → 5 | 0,872 → 0,853 |
| N293 | 12 → 12 | 33 → 32 | 227 → 217 | 5 → 3 | 0,856 → 0,869 |
| N297 | 12 → 14 | 13 → 9 | 132 → 134 | 1 → 1 | 0,958 → 0,928 |
| **Tous** | | 110 → **119** | 865 → **814** | 11 → 11 | 0,879 → 0,876 |

Le rayon change sur trois matchs sur cinq : deux minutes après la calibration ne le fixent pas comme toute la
vidéo. N291 (rayon 14 → 12) fait l'essentiel de la perte ; N293 et R3, à rayon égal, perdent des sûrs : le fond
unique coûte aussi. Les tranches 2 et 3 ne changent rien aux dés ; elles héritent de ce défaut.

Pistes, dans l'ordre (chacune une série de 5 matchs, ~2 h au calme, 3 à la fois) :
1. Rayon : fenêtre plus longue (5 à 10 min), ou rayons limités à ±1 cran autour de celui que donnent les coins de
   la calibration (`vitesse.md` §5.4) — l'échelle d'un pion se lit sur les coins.
2. Fond par tranche de 5 min, causal : la tranche k lue avec le fond fait sur la tranche k − 1 (la première avec
   celui de la fenêtre), mis à jour au fil de la lecture.
3. Si rien ne tient : garder en a posteriori les réglages sur toute la vidéo (coût fixe de quelques dizaines de
   secondes) et n'appliquer la fenêtre qu'au direct, la passe finale relisant avec les réglages de toute la vidéo.

## Reste à faire

1. **Porte** : non tenue par la tranche 1 (ci-dessus) ; une des pistes, puis `bilan.sh` + `juge.py` (`bilan2.sh`).
2. Série `ordre2` (instantané `front-ordre2` prêt, bb99e49af ; au calme, charge < 10 ; non lancée) : délai calibration → première trace
   provisoire (`temps.json` : `timings.firstPartialMs`, `partiels` = [ms depuis le début, lu jusqu'à, repos]) ;
   décodage de `res/ordre2_<M>.partiel1.json` par `outils/banc decode` pour les premières propositions.
3. Direct simulé : `un.sh <tag> <front> <M> direct=1` (ou `direct=4`). Mesurer retard jet → proposition
   (instant d'horloge × rate − `readToMs` des partiels), retours en arrière (`direct.backs`, `depths`), qualité à
   chaud (décoder chaque partiel), part de propositions corrigées ensuite.
4. Panneau : décoder les traces provisoires (`partial`) avec `open: true` (`DecodingRequest.open`, c992bd059), propositions provisoires remplacées à
   la trace suivante, sans doublon ; la finale décode comme aujourd'hui. Pas encore fait : le panneau ignore
   `partial`. Piège : l'effet du panneau ne redécode pas une demande de même `key`, et une demande finie passe
   à `done` (`finishAssist`) : une provisoire ne doit ni bloquer la finale ni finir l'assistant.
5. Vrai direct sans retour : cache de ce qu'une passe redemande (image de la calibration, image choisie de chaque
   repos, images sans vignette). Les retours mesurés en 3 en donnent la taille.

## Décisions

- Fenêtre des réglages : 120 s depuis la calibration, avancée pour tenir avant la fin. 80 images pour le rayon
  (une toutes les 1,5 s), 30 pour le fond (une toutes les 4 s) : les mêmes nombres qu'une tranche de 5 min
  d'avant, pour des médianes aussi stables. En direct, c'est 120 s d'attente avant la première lecture.
- Le test de fidélité de la passe ne compare plus à la chaîne Python (réglée sur toute la vidéo) mais aux mêmes
  réseaux appelés avec le rayon et le fond de la fenêtre ; le test par rayon garde la comparaison à Python.
- Les repos d'une trace provisoire ne dépendent que de (fin de l'événement précédent, jet) : les lire en route
  ne change pas la trace finale, un événement qui a bougé est relu.

## Banc

- `outils/chain.html` : `onpartial` enregistré (`partiels` dans `temps.json`, premier partiel dans
  `res/<tag>_<M>.partiel1.json`) ; `&direct=<rate>` enveloppe la capture dans `liveCapture` (stats dans
  `temps.json`). Sans effet sur les anciens instantanés. Copie d'avant : `chain.html.avant-1166`.
- `outils/un.sh` : quatrième argument facultatif, ajouté à la requête (`direct=1`).

Série `ordre4` (instantané `front-ordre4`, 4b412d34c : lectures provisoires triées, reprise après pause, arrêts
respectés) le 2027-01-02, N291 R1 R3 **en parallèle** (charge 7 à 61, autres sessions comprises) : traces finales
**identiques octet pour octet** à `main3` et `ref` sur les trois ; phase provisoire sans erreur sous charge (l'échec
« picture 1 at 0 ms, after one at 250 » de N291 ne se reproduit pas) ; premières propositions à 93 s (N291),
105 s (R1), 104 s (R3) ; première trace réglée à 497, 566, 590 s. beebb220a ne touche que le chemin d'erreur.
