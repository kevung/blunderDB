# Vitesse de l'assistant de transcription — où passe le temps

Issue #1137, partie D. Mesures seulement, rien n'est optimisé dans l'application. Banc et prototypes
jetables, hors dépôt : `~/bkgm/bancs/vitesse-assistant-2026-12-27/` (`outils/`, journaux dans `res/`).

## Reprise

Les séries au calme sont dans `res/calme2.log` (`outils/suite3.sh`, chaque mesure attend une charge < 10,
25 minutes au plus). Les chiffres ci-dessous, sauf mention, viennent d'une machine à 30-60 de charge :
ils valent pour les écarts et les rapports, pas pour les durées.

## Relevé sous charge

- Passe des dés (961 images) : 182 s en 640×480 (charge 2 → 30), 332 s en 1280×720 (charge 30 → 45).
- Choix du rayon, avant la première image lue : 52 s et 91 s. C'est un coût fixe : 80 images × 13 rayons.
- `requestVideoFrameCallback` rappelle sur ce poste (AMD), visible ou en `visibility: hidden`.
- WebCodecs marche ici : `isConfigSupported` répond, là où le banc V0.1 (NVIDIA) gelait la page.
- Noyau SIMD f64 : bit à bit celui d'aujourd'hui. Winograd entier en f32 : 3 fois plus rapide, écart
  des log-probabilités 0,012 au plus sur les images d'essai.
- Prototype combiné (tranches WebCodecs, réseaux SIMD, une seule lecture) : 113 s au lieu de 211 s en
  640×480, toutes deux sous charge ; 20 événements sur 21 retrouvés, 480 cases sur 480 lues pareil.
