# Réseaux de vision : entrées synthétiques et sorties de référence

`synthetic-nets.json`, écrit par `~/src/vision-proto/export/exporte.py reseaux <dossier>` : les
entrées sont dessinées à graine fixe (disques, dés, bruit), jamais tirées d'une vidéo, et les
sorties sont celles des réseaux d'origine dans torch. Tolérance du portage :
|Δ log-probabilité| ≤ 1e-3 et argmax identique.

- `pions` : 16 bandes BGR (entrée du lecteur de cases), `logp` (16, 3, 16).
- `barre` : 6 bandes de barre, `logpb` (6, 2, 5).
- `des.detecteur` : deux images luma (entrée du détecteur), l'une de taille impaire, et leurs
  cartes (sigmoïde).
- `des.lecteurs` : 24 vignettes 32×32, `logp_par_lecteur` de chaque lecteur et `logp`, leur moyenne
  (7 classes, la dernière est le rejet).

Tableaux : `{shape, dtype, b64}`, petit-boutiste, ordre C.

Les poids (`frontend/public/vision/`) s'écrivent par `export/safetensors.py exporte <dossier> f4`.
Ils sont en float32 : arrondis en float16, aucun des cinq réseaux ne tient la tolérance.

`synthetic-dice-chain.json`, écrit par `~/src/vision-proto/export/chaine_des.py synthetique
<dossier>` : six images dessinées à graine fixe (`images_bgr`) et ce que la chaîne Python inchangée
rend de la vidéo qu'elles forment, répétées par périodes de `periode` tous les `pas_ms`, les trois
dernières à partir de la seconde tranche de cinq minutes. `notes` : la note de chaque rayon essayé ;
`des` : le rayon retenu, puis pics `P` et lectures `lp` d'une image de chaque sorte, à l'instant `ms`.
Tolérance : la même, et 1e-3 pixel sur les pics.
