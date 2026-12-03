# Étude : tendances humaines exploitables en tournoi (base BMAB)

Issue #1043. Chantier d'étude, aucun code applicatif. Outils sous `tasks/tendances-humaines/outils/`,
sorties brutes `resultats_videau.txt` et `resultats_pions.txt` à côté de ce fichier.

## REPRISE

- État : **contre-expertise en cours** (branche `docs/tendances-humaines-2`). Points à corriger :
  exposition recalculée à coût < 25 mp par l'outil ; gradient refait avec un PR pions seul ;
  taux par fenêtre de double ; IC et réplication par joueur (Q2, Q3, PR ≥ 10) et effectif de
  joueurs par tranche ; sélection des doubles dans la recommandation ; deux erreurs de texte.
  Copie de travail : `~/src/bench-scale/tendances2/` (à supprimer à la fin).
  Fait : outils modifiés (`prepare.py` : PR pions et identifiant de joueur ; `analyse.py` :
  section « contre-expertise »). Reste : relancer, reporter les chiffres, verdict.
- Chaîne reproductible, sur une COPIE de `~/src/bench-scale/bmab-europe.db` (jamais l'original) :
  1. agrégats SQL `pr_seat.csv` (erreurs par match × siège, sémantique `countedExpr`) et
     `chk_class.csv` (pions par match × siège × phase × plan de jeu) — requêtes en annexe ;
     `games.csv` (`id, match_id, game_number, initial_score_1, initial_score_2`),
     `matches.csv` (`id, player1_name, player2_name, match_length, …`) ;
  2. `go run ./tasks/tendances-humaines/outils/_extract -db COPIE -out cube.csv` (une ligne par
     décision de videau humaine, équités ND/DT/DP décodées du blob ; le `_` tient l'outil hors
     de `./...`) ;
  3. `python3 outils/prepare.py OUT` → `decisions.npz` ; `python3 outils/analyse.py OUT` (8 s) ;
     `python3 outils/pions.py OUT`.
- La copie (14 Go) et les sorties intermédiaires de `~/src/bench-scale/tendances/` ont été
  supprimées en fin d'étude.

## Faits du schéma (constatés sur la copie)

- 33 319 matchs, 268 724 parties, 16,6 M coups ; `match_stats` est vide : le PR est recalculé.
- Codes de `move.cube_action` présents : 3 No Double (5,85 M, dont 1,05 M « close »),
  8 Double (148 943, suivi d'une prise), 14 Double/Pass (134 856), 9 Take (148 844),
  10 Pass (134 848). La réponse partage `move_number` avec le double, au même `game_id`, et
  porte les mêmes équités ND/DT/DP, vues du doubleur.
- Prises et passes sont présentes et notées (`decision_error_mp`) : le défaut « take/pass non
  exportés » de gbf n'existe pas ici.
- **Fausse catégorie** : `analysis.best_cube_action` ne prend que 3/4/5 ; « trop bon » est replié
  dans « No Double ». La catégorie vraie est recalculée depuis ND/DT/DP (ND/prise, D/T, D/P,
  trop bon). Tout panneau qui lirait la colonne compterait 131 136 positions « trop bon » comme
  des « pas de double ».
- Positions normalisées côté joueur au trait : `score_1` = away du joueur au trait ;
  `0` = post-Crawford (sentinelle). Crawford re-dérivé des scores initiaux des parties
  (première partie où un camp est à L−1 ; les suivantes sont post-Crawford). 71 décisions de
  videau tombent dans une partie Crawford (incohérence de source) : exclues.
- `position.match_length` est NULL : la longueur vient de `match`. Aucun match d'argent.
- **Sentinelle 999** présente : 5 coups de pions à ≈ 999 000 mp (matchs 1233, 5404, 5657, 18756,
  26930). Exclus par `decision_error_mp < 100000`. Les erreurs de videau culminent à 4 715 mp
  (réelles : équité normalisée au videau avant le double, gammons compris).

## Méthode

**Erreur.** Action fausse au regard de la catégorie vraie ET coût `decision_error_mp > 0`
(accord 99,2 % côté doubleur, 99,96 % côté répondant entre « action fausse » et « coût > 0 » ;
l'écart est fait d'égalités ND = DT). Unité : millipoint (mp) d'équité normalisée au videau
avant le double — l'échelle du PR (PR = 0,5 × mp moyen par décision).

**Ensemble de décisions** (sémantique XG de `countedExpr`) : tout double, toute prise, toute
passe, et tout « pas de double » marqué *close* ou coûteux. 1 620 460 décisions extraites,
1 327 110 retenues.

**PR réel, pas un proxy.** PR du joueur **sur ses autres matchs** (somme des erreurs comptées /
décisions comptées, pions + videau, tous ses matchs sauf celui de la décision), exigé sur au moins
1 000 décisions : la décision prédite n'entre jamais dans le prédicteur. Joueurs identifiés par
le nom normalisé (casse, espaces) ; 82 % des décisions ont un PR. Validité : corrélation de rang
0,71 avec le PR du match lui-même (42 798 sièges ≥ 100 décisions ; la corrélation de Pearson,
0,02, est écrasée par quelques sièges aberrants — d'où des tranches, jamais de régression
linéaire sur le PR). Tranches : < 4 ; 4–5,5 ; 5,5–7,5 ; 7,5–10 ; ≥ 10.

**Score**, Crawford séparé : paire d'away du joueur au trait et de l'adversaire, chaque away en
{2, 3, 4, 5, 6–7, 8+} ; post-Crawford à part (« PC trailer » = l'adversaire est à 1 point).
**Classe de position fiable** : le plan de jeu dérivé (`game_type`, règles gnubg) regroupé en
race, bearin, blitz, prime, holding (dont mutual), back/ace/crunch, contact.
**Marge** : coût de la mauvaise action (|min(DT,DP) − ND| pour le doubleur, |DT − DP| pour le
répondant), en {< 20, 20–50, 50–100, 100–200, ≥ 200} mp. C'est la difficulté de la décision ; elle
est connue du moteur, donc légitime pour un panneau d'Éval.

**Rigueur.** Prévisibilité mesurée hors échantillon (moitiés A/B par match, log-loss, IC par
bootstrap sur les matchs). Cases : effectif ≥ 200 et ≥ 10 erreurs attendues ; test de l'écart
observé/attendu contre le modèle groupe × marge × PR ; Benjamini-Hochberg à 5 %, Bonferroni en
regard ; **réplication** : découverte sur A, confirmation sur B (même sens, BH). IC 95 % de Wilson
pour les taux, IC normaux pour les moyennes de gain ; chaque case de gain est recalculée sur A et
sur B.

## Chiffres

### Taux de base

| groupe | n | erreurs |
|---|---|---|
| doubleur en ND/prise (double trop tôt) | 658 765 | 6,4 % |
| doubleur en D/T (double manqué) | 190 384 | 57,9 % |
| doubleur en D/P (double manqué) | 136 228 | 34,8 % |
| doubleur en trop bon (encaisse trop tôt) | 107 527 | 18,8 % |
| répondant, prise juste (passe fautive) | 122 382 | 17,6 % |
| répondant, passe juste (prise fautive) | 111 824 | 21,1 % |

### Q1 — Prévisibilité au-delà du hasard : oui, mais surtout par la marge

Log-loss sur la moitié B (modèles ajustés sur A) :

| modèle | log-loss | gain vs groupe × marge (mnats/décision, IC 95 %) |
|---|---|---|
| groupe seul | 0,4066 | −29,7 [−30,3 ; −29,0] |
| groupe × marge | 0,3770 | 0 |
| + PR | 0,3683 | +8,7 [+8,2 ; +9,2] |
| + score | 0,3590 | +18,0 [+17,4 ; +18,5] |
| + classe | 0,3629 | +14,1 [+13,5 ; +14,6] |
| + score + classe | 0,3554 | +21,6 [+21,0 ; +22,1] |

La marge (difficulté) apporte 7,3 % de log-loss ; PR, score et classe ensemble encore 5,7 %. Tout
est très au-delà du hasard, mais modeste en absolu.

Effet du niveau (marge 20–100 mp), du PR < 4 au PR ≥ 10 :

- doubles manqués en D/T : 47 % → 79 % ; en D/P : 21 % → 61 % — **fort, monotone** ;
- doubles trop tôt (ND) : 7,5 % → 8,9 % → 7,5 % — **plat** : les faibles ne doublent pas trop tôt
  plus que les forts, ils doublent trop tard ;
- passes fautives : 33 % → 42 % ; prises fautives : 36 % → 44 % — faible sur les décisions serrées ;
  **fort sur les décisions nettes** (marge ≥ 400 mp : passe fautive 2,8 % → 20,5 %, prise fautive
  2,1 % → 13,5 %).

### Q2 — Cases significatives après correction

Groupe × PR × score × classe : **1 152 cases testées, 626 significatives (BH 5 %), 377 en
Bonferroni** (58 attendues par hasard au seuil brut). Réplication : 310 cases découvertes sur A,
**262 confirmées sur B** (85 %).

Les cases les plus fortes sont des **tendances humaines générales**, présentes dans toutes les
tranches de PR, pas des faiblesses propres à un niveau :

| tendance | cases | O/E |
|---|---|---|
| double trop tôt en blitz, 8+a-8+a (et 6–7a) | toutes tranches PR | 1,76 – 1,93 |
| encaisse trop tôt (trop bon doublé) en blitz/contact, 8+a-8+a | PR < 10 | 1,41 – 2,03 |
| double D/P manqué en blitz, 3a contre 5–8+a | PR < 7,5 | 1,95 – 2,72 |
| double D/T manqué post-Crawford, trailer (règle connue : doubler tout de suite) | PR ≥ 4 | 0,38 – 0,71 |
| double D/P manqué en course, 8+a-8+a | PR 4–7,5 | 0,27 – 0,33 |
| double trop tôt contre un adversaire à 3–5a quand on est loin | PR 4–7,5 | 0,27 – 0,34 |

(O/E = erreurs observées / attendues par le modèle groupe × marge × PR ; IC dans
`resultats_videau.txt`.) Une partie de ces cases encode de la théorie connue (post-Crawford) :
significatives, mais rien à exploiter qu'un joueur ne sache déjà.

### Q3 — Gain d'équité de l'exploitation (videau)

Mesuré sur les **doubles réellement offerts** hors norme (catégorie ND/prise ou trop bon), du
point de vue du doubleur : gain réalisé = équité après la réponse humaine (DT si prise, DP si
passe) − ND (l'action optimale contre un répondant parfait). C'est directement
P(réponse fautive) × écart − coût du double hors norme, sans modèle.

Gain moyen par double (mp), IC 95 %, selon le PR du **répondant** et le coût théorique du double :

| répondant | ND, coût < 25 | ND, 25–50 | ND, 50–100 | trop bon, < 25 | trop bon, 25–50 |
|---|---|---|---|---|---|
| PR < 4 | **+15,5** [+11,9 ; +19,2] | −14,6 | −49,8 | **+9,4** [+5,5 ; +13,3] | −23,9 |
| 4–5,5 | **+19,7** [+16,3 ; +23,0] | −3,7 (ns) | −44,5 | **+22,8** [+18,3 ; +27,3] | −1,3 (ns) |
| 5,5–7,5 | **+43,0** [+38,2 ; +47,8] | **+12,9** [+7,0 ; +18,8] | −14,9 | **+38,5** | **+25,0** |
| 7,5–10 | **+52,6** [+45,9 ; +59,3] | **+36,5** [+26,9 ; +46,1] | +1,4 (ns) | **+55,4** | **+53,5** |
| ≥ 10 | **+96,3** [+83,4 ; +109,3] | **+83,9** [+66,5 ; +101,4] | **+54,4** [+38,0 ; +70,8] | **+63,4** | **+42,6** |

En gras : > 0 après BH sur les 40 cases. Chaque case positive est retrouvée, même signe, sur les
deux moitiés A et B. Au-delà de 100 mp de coût, le double hors norme perd dans toutes les
tranches (−111 à −197 mp).

**La fenêtre** (ce qu'un panneau d'Éval peut afficher) : P(réponse fautive) dépend de la marge de
la réponse |DT − DP| et du PR du répondant ; un double hors norme paie si son coût est sous
le seuil P × marge :

| répondant | passe fautive, marge 100–200 | 200–400 | ≥ 400 | seuil (mp) à 200–400 |
|---|---|---|---|---|
| PR < 4 | 22,1 % | 11,0 % | 2,8 % | 32 |
| 5,5–7,5 | 26,6 % | 19,0 % | 7,9 % | 56 |
| ≥ 10 | 39,8 % | 34,0 % | 20,5 % | 100 |

(Tableau complet, prises fautives comprises, dans `resultats_videau.txt`.) À marge égale, un
double hors norme (ND) suscite plus de passes fautives qu'un double juste (D/T) : 22 % contre
16 % à 200–400 mp — effet de surprise ou sélection des doubles offerts.

**Exposition.** ≈ 1,25 position ND close à coût < 25 mp par joueur et par match, ≈ 0,5 trop bon
à coût < 25 mp. Ordre de grandeur contre un répondant PR 7,5–10 : 1,25 × 53 + 0,5 × 55 ≈ 90 mp par
match, soit l'équivalent de **≈ 0,3 point de PR** (148 décisions comptées par joueur et par match) ;
contre un PR < 4 : ≈ 25 mp, ≈ 0,08 point de PR. Borne haute : voir les limites.

### Q4 — Choix de pions « pratiques » (bref)

Erreur aux pions du joueur au trait (mp/décision) par plan de jeu, rapportée à la moyenne de sa
tranche : le **profil est le même à tous les niveaux** — blitz 1,23–1,35, holding 1,21–1,30,
back/ace/crunch 1,10–1,20, contact 1,04, prime 0,82–0,86, bearin 0,27–0,29, course 0,08–0,09
(35/35 cases significatives, BH). L'écart entre niveaux est donc le plus grand là où tout le
monde se trompe : PR ≥ 10 moins PR < 4 = 19,9 mp/décision en blitz, 15,0 en back game,
14,8 en contact, 10,6 en prime, 3,9 en bearin, 1,3 en course.

Ce qui en sort est une maxime connue (« plus fort : complexifier, plus faible : simplifier »),
chiffrée. Le gain d'un choix pratique n'est **pas mesurable** ici : il faudrait, pour chaque coup
candidat, la classe et la difficulté de la position laissée et leur coût d'équité — la base ne
garde que la position jouée. Aucune case exploitable n'est retenue pour les pions.

## Limites

- **Biais d'échantillon BMAB** : matchs de tournoi transcrits, joueurs européens surtout
  confirmés ; les PR ≥ 10 ne font que 7,5 % des décisions. Le PR vient des mêmes analyses XG que
  les erreurs (pas de PR externe indépendant).
- **Sélection des doubles offerts** : le gain de Q3 est mesuré sur les positions où un humain a
  doublé (12,7 % des positions ND à coût < 25 mp). Leur composition par plan de jeu est proche
  de l'ensemble (contact 60 % contre 58 %, blitz 19 % contre 18 %), mais le doubleur a pu
  sentir une passe venir : l'exposition annoncée est une borne haute.
- Équités cubeful supposent un jeu ultérieur optimal : les erreurs futures, plus nombreuses chez
  le plus faible et doublées par le videau, ne sont pas comptées (elles favorisent plutôt le plus
  fort des deux).
- Les noms des joueurs ne sont pas dédoublonnés au-delà de la casse et des espaces.
- Tout est en équité normalisée, pas en MWC : un gain de 50 mp ne vaut pas le même MWC à tous
  les scores.

## Verdict et recommandation

1. **Fenêtre de videau exploitable dans le panneau Éval — à construire.** C'est le seul résultat
   à la fois chiffré, répliqué et actionnable : pour la position à l'écran, ND/DT/DP donnent le
   coût du double hors norme et la marge de la réponse ; une table marge × tranche de PR tirée
   de cette étude donne P(réponse fautive) et le seuil de rentabilité. Contre un adversaire
   PR ≥ 7,5, un double hors norme de coût < 50 mp rapporte +36 à +96 mp ; contre un PR < 4,
   seulement sous 25 mp (+15). Afficher le seuil, pas un conseil.
2. **Carte des erreurs humaines par niveau — utile, à petit prix, sous condition** : recalculer
   la catégorie depuis ND/DT/DP (jamais `best_cube_action`), exclure la sentinelle, séparer le
   post-Crawford, afficher effectifs et IC. Les tendances fortes sont générales (blitz long :
   doubles trop tôt et encaisses trop tôt) ; la vraie variable de niveau est le **double manqué**.
3. **Entraînement ciblé — oui** : les doubles manqués (D/T, D/P) sont l'erreur qui dépend le plus
   du niveau ; tirer les positions où le joueur dépasse l'attendu de sa tranche.
4. **Profil d'adversaire individuel — non.** Un joueur a ≈ 24 décisions de videau comptées par
   match : ses taux par case (groupe × marge × score × classe) seraient du bruit. Seule la
   tranche de PR porte l'information ; la saisir (ou la lire de la base) suffit à la fenêtre du
   point 1.
5. **Choix de pions pratiques — non** au-delà d'une indication qualitative (Q4) : rien de
   mesurable sans l'évaluation des positions laissées par chaque candidat.

## Annexe : agrégats SQL

```sql
-- pr_seat.csv : erreurs comptées par match x siège (countedExpr, sentinelle exclue)
SELECT g.match_id, mv.player,
  sum(mv.move_type=1) n_chk, sum(CASE WHEN mv.move_type=1 THEN mv.decision_error_mp ELSE 0 END) e_chk,
  sum(mv.move_type=2) n_cube, sum(CASE WHEN mv.move_type=2 THEN mv.decision_error_mp ELSE 0 END) e_cube
FROM move mv JOIN game g ON g.id=mv.game_id JOIN position p ON p.id=mv.position_id
JOIN analysis a ON a.position_id=p.id
WHERE mv.decision_error_mp < 100000 AND (
  (p.decision_type=0 AND a.is_forced=0 AND mv.decision_error_mp IS NOT NULL) OR
  (p.decision_type=1 AND (mv.cube_action IN (4,5,8,9,10,11,12,13,14,15,18,19,24,25,26,27,28,29,30,31,33,34,37,38)
                          OR mv.is_close_cube=1)))
GROUP BY 1,2;
-- chk_class.csv : pions par match x siège x phase x plan de jeu
SELECT g.match_id, mv.player, p.game_phase, p.game_type, count(*) n, sum(mv.decision_error_mp) e,
  sum(mv.decision_error_mp>=50) n50, sum(mv.decision_error_mp>=100) n100
FROM move mv JOIN game g ON g.id=mv.game_id JOIN position p ON p.id=mv.position_id
JOIN analysis a ON a.position_id=p.id
WHERE mv.decision_error_mp < 100000 AND p.decision_type=0 AND mv.move_type=1 AND a.is_forced=0
  AND mv.decision_error_mp IS NOT NULL
GROUP BY 1,2,3,4;
```
