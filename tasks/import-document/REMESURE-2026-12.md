# Remesure d'ensemble de l'import de documents — 2026-12

Suivi #1027. Lecteur mesuré : `main` à d6708fad6 (pale + contexte2 + lettres + assisté + videau
réunis). Référence : a92145e40 (avant `feat/doc-pale`). Pages de réglage seulement
(`tirage.json`) : aucune page de réserve lue, rendue ni mesurée.

## Protocole

- `TestMeasureContextOnPages`, un livre à la fois, trois lectures au plus en parallèle. Les livres
  en police de plateau (Deep Cube 1-3, FT ×2) passent désormais par `measureBoardFont` : glyphes
  des seules pages de réglage, comme `AnalyzePDF` ; ce chemin n'a pas changé depuis a92145e40
  (seul `structure/` a bougé), il n'est mesuré qu'une fois.
- État d'une entrée : celui qu'un import accepterait après confirmation des défauts appris
  (lecteur d'image) ; pour les livres en police de plateau, sans défaut confirmé.
- Banc hors dépôt : `~/bkgm/bancs/import-document/mesure/remesure-2026-12/` (`run.sh`,
  `compare.py`, `dc_eval.py`, `planche.py`, `pages.py`, `ftsheet.py`, sorties `apres/` `avant/`,
  planches). Appariement avant/après par page et recouvrement de cadre.
- Vérité : Deep Cube par `verite.jsonl` (automatique, champ par champ). Ailleurs, à l'œil :
  planches « diagramme recadré | lecture dessinée » et pages tirées au hasard avec les cadres lus
  (manqués, faux).

## Synthèse par livre (réglage)

Colonnes : diagrammes trouvés ; sûres / à vérifier / incertaines ; 15+15 complets ; videau lu
(doutes) ; dés lus (doutes) ; score lu ; contexte lu. « a→b » : a92145e40 → main.

| Livre | Trouvés | Sûres | À vérifier | Incert. | Complets | Videau lu (doutes) | Dés lus (doutes) | Score | Contexte |
|---|---:|---:|---:|---:|---:|---|---|---:|---:|
| Robertie 501 | 359 | 0 | 358 | 1 | 241 | 256 (103) | 0 (205→206) | 0 | 0 |
| Magriel/Roberts | 441 | 0 | 0 | 441 | 0 | 5 (11) | 0 (5→6) | 0 | 0 |
| Back Checker Strategy | 217 | 86→107 | 126→110 | 5→0 | 184→190 | 101→156 (42→5) | 65 (16) | 0 | 0 |
| Endgame Technique | 248 | 12 | 224→225 | 12→11 | 82 | 189 (59) | 28 (63→65) | 0 | 0 |
| Opening Concepts 2017 | 240 | 0 | 172→174 | 68→66 | 157→159 | 6 (1) | 80 (16→17) | 0 | 0 |
| Magriel 1976 | 425 | 0 | 0→50 | 425→375 | 0→5 | 51 (30) | 0 (13) | 0 | 0 |
| Boot Camp | 179 | 152→153 | 27→26 | 0 | 125 | 65→66 (5→4) | 0 | 0 | 0 |
| Deep Cube 1-3 | 1 043 | 1 043 | 0 | 0 | — | vérité : 0 faux | vérité : 0 faux | 0 faux | 1 043 |
| Masterclass | 173 | 93→95 | 62→68 | 18→10 | 119→122 | 154→155 (8) | 84→82 (7→18) | 0→173 | 0→72 |
| Bagai | 126 | 55→56 | 70→69 | 1 | 108 | 51 (5) | 0 (27) | 0 | 0 |
| Cube Like a Boss (Olsen) | 230 | 200→210 | 30→20 | 0 | 185 | 108→117 (17→7) | 0 | 221 | 0 |
| FT (deux PDF, Snowie) | 273 | 0 | 245 | 28 | — | (7) | — | — | 0 |
| Opening Concepts 2019 | 100 | 0 | 97→98 | 3→2 | 58 | 1 (5) | 21 (3) | 0 | 0 |
| Jacoby | 65 | 0 | 52→53 | 13→12 | 0 | 0 | 0 | 0 | 0 |
| Woolsey | 142 | 78 | 63 | 1 | 118→119 | 0 | 0 | 0 | 0 |
| **Total** | **4 261** | **1 719→1 754** | **1 526→1 559** | **1 016→948** | 1 377→1 394 | 987→1 053 (293→245) | 278→276 (355→371) | 221→394 | 1 043→1 115 |

Avant → après : aucun diagramme perdu ni gagné (appariement exact sur les 13 livres lus par
l'image), aucune sûre perdue, aucune sûre dont la position change ; 35 sûres gagnées (BCS 21,
Olsen 10, Masterclass 2, Boot Camp 1, Bagai 1), déjà contrôlées une à une à la fusion de
`feat/doc-pale`. Positions changées hors sûres : Magriel 1976 360 (lettres lues), Magriel/Roberts
160 (lettres partielles, toujours incertaines), BCS 17, ailleurs ≤ 9.

FT : 245 à vérifier faute de score imprimé (« the board font prints no score ») et de trait
(aucun dé dessiné) ; mesure faite sans défauts confirmés (le chemin police de plateau n'en
apprend pas dans ce banc) — à refaire défauts confirmés.

## Exactitude

- **Deep Cube 1-3** (vérité, réglage) : 1 043 / 1 043 trouvés, 0 manqué, 0 hors vérité, 1 043 sûrs,
  XGID identiques (plateau, videau, possesseur, trait, dés, score, longueur : 0 faux).
- **Sûres contrôlées à l'œil** (tirage au hasard, graine 7) : BCS 5, Endgame 4 (dés 4-3, videau 2
  possédé), Boot Camp 4, Masterclass 4 (dés 5-4, 2-2 vus ; 3-1 non tranché à cette résolution),
  Bagai 4, Olsen 4 (score 0-0/7), Woolsey 4 : **29 / 29 justes, 0 faux**. Plateaux, videaux,
  barres et pions sortis compris.
- **Complets / à vérifier contrôlés** : OC 2017 3/3, OC 2019 3/3, FT 5/5, Robertie 2/2 justes
  (plateau) ; Magriel 1976 : les 5 complets déjà contrôlés justes à la fusion de
  `feat/doc-lettres` ; **Jacoby 0/3** (plateau lu très incomplet, doute nommé « checkers »).
- **Diagrammes trouvés / manqués / faux** (pages de réglage tirées, deux tirages : pages à
  diagramme + pages sans, puis six pages au hasard pour cinq livres) — aucun faux diagramme vu :

| Livre | Diagrammes vus | Trouvés | Manqués |
|---|---:|---:|---:|
| Opening Concepts 2019 | 17 | 5 | **12** (p. 15 ×2, 54, 66, 91, 163 ×2, 169, 186, 196 ×2, 208) |
| Masterclass | 6 | 3 | **3** (p. 130, 345, 367 : quiz et planches d'analyse) |
| Robertie | 23 | 21 | 2 (p. 39 : diagrammes gris) |
| Jacoby | 5 | 4 | 1 (p. 68 : flèches en pointillé) |
| Magriel/Roberts | 6 | 5 | 1 (p. 363 : cadre épais) |
| OC 2017, BCS, Endgame, Boot Camp, Bagai, Magriel 1976, Olsen, Woolsey | 35 | 35 | 0 |

- **Dés** : 276 jets lus ; sur l'échantillon, tous ceux vus sont justes (Endgame, Masterclass) ;
  le contrôle complet de `feat/doc-dice` (0 dé inventé sur 81 diagrammes BCS, 64 jets vus justes)
  reste la référence. Score : 394 lus (Masterclass 173, Olsen 221), justes sur l'échantillon.

## Défauts restants, par fréquence

| # | Défaut | Diagrammes touchés (réglage) | Effort |
|---|---|---|---|
| 1 | **Diagrammes non trouvés** : OC 2019 environ 7 sur 10 (de l'ordre de 200 à 250 au réglage, extrapolé de 17), Masterclass environ 1 sur 2 sur les pages de quiz/analyse (ordre de 100), Robertie gris, Jacoby fléché, Magriel/Roberts cadre épais | ≈ 350 | Élevé : localisation (`locate.go`) à diagnostiquer page par page ; aucune cause commune vue |
| 2 | **Trait non lu** (doutes « turn » ; légende au trait par la seule couleur, pas de dé dessiné) | 611 doutes | Moyen : lire le trait dans la légende (« Black to play ») recoupé par un second indice |
| 3 | **Magriel/Roberts** : lettres serrées non lues, 441 incertaines | 441 | Élevé : coupe des lettres plus petites, mêmes gabarits |
| 4 | **Magriel 1976** : 375 incertaines (colonnes de lettres non lues, pions sortis en lettres), aucun pip imprimé donc aucune sûre | 375 | Moyen à élevé |
| 5 | **Dés nommés dans la légende non lus** (Robertie « Black to play 64 » : 206 doutes) et dés en doute ailleurs | 371 doutes | Moyen : la légende est lue (#1002) mais pas la police de Robertie ; gabarits générés |
| 6 | **Robertie 358 à vérifier** sans pips imprimés : sens supposé, aucune sûre possible sans pips | 358 | Hors lecteur : calibration (un geste) ou confirmation par famille |
| 7 | **Videau en doute** (Robertie 103 boîtes vides, Endgame 59) | 245 | Faible à moyen : boîte vide possédée de Robertie, règle documentaire |
| 8 | **FT : score non imprimé, trait** — 245 à vérifier | 245 | Faible : mesurer défauts confirmés (le défaut money/score couvre peut-être tout) |
| 9 | **Jacoby** : plateaux lus incomplets (pions creux sur pointes sombres), 0/3 justes, 12 incertains | 65 | Élevé |
| 10 | Piles chiffrées non détectées (BCS p. 85, 116 ; constat de `feat/doc-lettres`) | rares | Moyen |

Aucun de ces défauts ne produit de sûre fausse : tous sont des doutes nommés ou des absences.

## Verdict

Réglage, 18 PDF, 4 261 diagrammes trouvés : 1 754 sûres (41 %), 1 559 à vérifier, 948
incertaines ; contre a92145e40 : +35 sûres, −68 incertaines, 0 sûre perdue, 0 sûre changée.
Exactitude : Deep Cube 1 043/1 043 exacts ; 29/29 sûres justes à l'œil ailleurs ; 0 faux
diagramme vu. Le premier défaut n'est plus la lecture mais la **détection** : 19 manqués sur 92
diagrammes vus (OC 2019 et Masterclass surtout).
