# Refonte de la planche de vérification — conception validée (2026-11-28)

Validée par l'utilisateur (« ok pour ta recommandation »). Demande : valider en masse si besoin,
naviguer aisément entre les diagrammes détectés, corriger dans la modale (feat/sheet-edit).

## Disposition
- Gauche : vignettes de tous les diagrammes, ordre du document, groupées par page ; pastille
  d'état (sûr, compte complet 15+15, à vérifier, douteux, vérifié, validé par échantillon, rejeté).
- Filtres cumulables (compteurs cliquables) + filtre par cause de doute (dés, videau, score, pile, pips).
- Droite : diagramme courant, original | plateau redessiné ; correction sur place par le composant
  éditeur de feat/sheet-edit.

## Navigation
J/K, flèches ; N = prochain à traiter (saute sûrs et vérifiés) ; Début/Fin ; clic vignette ;
saut à une page ; repère « 12 / 87 · p. 42 ». Après V ou correction écrite : avance automatique
au suivant à traiter (actif par défaut).

## Masse
- Sélection : clic, Maj+clic plage, Ctrl+clic, Ctrl+A (filtre courant) ; actions : valider,
  dévalider, rejeter (R, faux diagramme non importé).
- Mode grille (G) : 12 paires original + redessiné ; Espace marque un écart ; valider le reste.
- Famille par échantillon : k = 10 tirés au hasard (20 au-delà de 200) ; zéro erreur → reste en
  « validé par échantillon » (distinct de vérifié, visible, réversible) ; une erreur → la famille
  reste à vérifier.
- Ctrl+Z annule la dernière action de masse.
- Bouton d'import : compte sûrs + vérifiés + validés par échantillon ; le reste au compteur de reprise.

## Code
Appel Go groupé (verdicts du Relevé en une écriture), exposé GUI/CLI. Le Relevé gagne les états
rejeté et validé par échantillon (anciennes versions refusent, comme `pictures`).
Lancement : après fusion de feat/sheet-edit (même fichier).
