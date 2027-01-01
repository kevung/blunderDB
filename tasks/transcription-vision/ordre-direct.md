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

## Reste à faire

1. **Porte** : bilan de `ordre1`. Si elle ne tient pas (faux ou sûrs faux en hausse, sûrs en baisse), essayer le
   fond par tranche causal (fond de la tranche précédente) avant d'allonger la fenêtre.
2. Série `ordre2` (instantané de la tranche 2, au calme, charge < 10) : délai calibration → première trace
   provisoire (`temps.json` : `timings.firstPartialMs`, `partiels` = [ms depuis le début, lu jusqu'à, repos]) ;
   décodage de `res/ordre2_<M>.partiel1.json` par `outils/banc decode` pour les premières propositions.
3. Direct simulé : `un.sh <tag> <front> <M> direct=1` (ou `direct=4`). Mesurer retard jet → proposition
   (instant d'horloge × rate − `readToMs` des partiels), retours en arrière (`direct.backs`, `depths`), qualité à
   chaud (décoder chaque partiel), part de propositions corrigées ensuite.
4. Panneau : décoder les traces provisoires (`partial`) avec `open: true`, propositions provisoires remplacées à
   la trace suivante, sans doublon ; la finale décode comme aujourd'hui. Pas encore fait : le panneau ignore
   `partial`.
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
