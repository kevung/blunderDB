# Réseaux de vision : entrées et sorties de référence (F0)

`n297-nets.json`, écrit par `~/src/vision-proto/export/exporte.py fixtures` : le code de la
campagne recalcule les réseaux sur des entrées de N297 et vérifie ses sorties contre ses caches
(`ecart_au_cache`). Tolérance du portage : |Δ log-probabilité| ≤ 1e-3 et argmax identique.

- `pions` : 24 bandes BGR d'un événement (entrée du lecteur de cases), `logp` (24, 3, 16).
- `barre` : la bande de barre, `logpb` (2, 5).
- `des.detecteur` : une image luma à mi-échelle (entrée du détecteur), sa carte (sigmoïde).
- `des.lecteurs` : vignettes 32×32 aux 8 pics de trois images, moyenne des log-softmax des deux
  lecteurs (7 classes, la dernière est le rejet).

Tableaux : `{shape, dtype, b64}`, petit-boutiste, ordre C.
