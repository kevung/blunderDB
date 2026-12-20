# ADR-0127 — Une annulation est un tour de la transcription, jamais un déplacement du curseur

Statut : acceptée (décision de l'utilisateur).
Précise : ADR-0045 règle 1 (la pile en mémoire), ADR-0126 règle 7 (les gestes de l'assistant).
Voir aussi : ADR-0050, ADR-0057, ADR-0082, ADR-0092.

## Contexte

La pile comptait les gestes envoyés au moteur : deux dés, un choix et une validation coûtaient
trois à quatre `Ctrl+Z`, chaque pas du curseur un de plus. Après quelques déplacements, la frappe
ne défaisait rien de visible, et l'interface rattrapait en JavaScript les étapes que personne
n'avait tapées. `call` et `/v1` ne voyaient pas la même pile que l'écran.

## Décision

1. **La pile vit dans `transcript.Editor` et compte des étapes**, une par `undo`. Bureau, CLI et
   serveur la partagent ; l'interface envoie un `undo` par frappe et n'en déduit rien.
2. **Un tour écrit est une étape** : dés, dés retapés, choix et validation s'annulent et se
   rétablissent ensemble. De même une correction, une insertion, une suppression, une action de
   videau, un abandon, un changement de camp, un changement d'en-tête ou un lot de l'assistant.
3. **Un jet non écrit s'annule un dé à la fois**, son effacement compris. Le choix d'un coup suit
   le dernier dé ; sur une décision écrite, le choix non validé est une étape.
4. **Un déplacement du curseur n'en est jamais une**, à la main ou par la vidéo, et ne fait rien
   perdre de ce qui peut être rétabli. Il ne compte que s'il abandonne des dés tapés : une
   annulation les rend, tant que rien d'autre n'a été tapé.
5. **Annuler ramène le curseur là où la chose a été faite**, et le Replay ne l'en tire pas. Un
   jet tapé sur une Action montrée par la vidéo a été écrit au bout : c'est là qu'on revient.
6. **Un videau sur un coup en attente fait deux étapes** : le videau, puis le coup qu'il a validé.
   Un abandon, qui n'en valide pas, rend le jet et le coup tels qu'ils étaient ; le jet s'annule
   ensuite dé par dé.
7. **Ce qui arrive pendant la frappe passe dessous** : un lot de l'assistant ou l'en-tête reçu
   entre deux dés s'annule après le jet, jamais à la place du dernier dé.

## Conséquences

- La pile n'est toujours pas écrite : un brouillon d'avant se lit sans conversion, un conflit de
  révision ou une session perdue la vide.
- Une étape garde le document d'avant et celui d'après ; les Actions inchangées sont partagées.
- Rejeté : regrouper dans le panneau (la pile du serveur resterait en gestes) ; un délai qui
  fusionne les frappes proches (frappes lentes et rapides ne s'annuleraient pas pareil) ; vider
  ce qui peut être rétabli à chaque déplacement.

## Garde

`pkg/blunderdb/transcript/editor_test.go`, `gestures_fuzz_test.go`
(`TestRandomGesturesUndoneAndRedone`), `shown_test.go`,
`frontend/src/__tests__/TranscriptionPanel.rollInFlight.test.js`,
`frontend/tests/e2e/transcription-corrections.spec.js`.
