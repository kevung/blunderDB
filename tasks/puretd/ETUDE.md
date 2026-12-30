# Étude : remplacer Grebe par PureTD 5L (#1151)

Étude de faisabilité, sans code de production. L'évaluation externe qui a motivé
l'issue est confidentielle : elle n'est ni citée ni chiffrée ici.

## REPRISE

- 2026-12-31, étape 1 (lecture) : amont cloné dans `~/src/puretd-amont` (HEAD `8761df7`),
  bibliothèque C construite (`build-etude/`, backends `ref` et `simd`), poids 4L et 5L
  exportés sans torch par `pt2bin.py` (lecteur `.pt` à dépickleur restreint, dans le
  bloc-notes de la session ; il reproduit au bit le fichier de Grebe). Aucune mesure de
  vitesse lancée : une mesure vidéo occupe la machine, attendre le feu vert.
- Prochaine étape : lire la recherche et le match de Grebe, puis les mesures.
