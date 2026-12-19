# Références du niveau 1 du banc de fidélité (F0)

Écrites par `~/src/vision-proto/export/exporte.py fixtures`, à partir des sorties de la campagne
(`~/bkgm/bancs/campagne-materiels/coulisses`, journal `e-f0/JOURNAL.md`) : a priori gammonNet
allumé, lecteur N1, décodeur figé au gel de T1. Ne pas les régénérer à la main ; le sha256 de
chaque source est dans le fichier.

- `N297.trace.json` : fenêtre 0-300 s de la trace de N297 — cache de dés (`ms`, 8 pics `P`
  (x, y, hauteur), log-probabilités `lp` des lecteurs, 7 classes dont le rejet), événements
  (`t0`, `t1`, `s` (2, 6)), instants des images de repos (aucun pixel), lectures de pions et de barre, détail des dés par
  événement, orientation. Les pistes recalculées sur la fenêtre seule se comparent loin de son bord.
- `N297.decode.json`, `N299.decode.json` : décodage complet (`plein`) et comptes du mode assisté
  du match entier ; la tolérance du portage est l'identité (même suite, mêmes comptes).

Tableaux : `{shape, dtype, b64}`, petit-boutiste, ordre C. Les traces complètes des huit matchs
sont dans `vision-proto/export/sorties/<M>/` (hors git).
