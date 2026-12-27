# ADR-0050 — Supprimer recule sur la décision précédente, et une partie rouverte se continue sur place

Statut : acceptée.
Voir aussi : ADR-0045 règle 4, ADR-0049, ADR-0054.

## Contexte

Suppr laissait le curseur sur l'Action suivante (puis le Replay le posait sur le double trait
créé), et ne faisait rien en bout de document. Une passe corrigée en prise rouvre la partie,
mais la cellule suivante est le premier coup de la partie d'après : la suite tapée l'écrasait.

## Décision

1. **Suppr (et `x`) retire la décision en cours d'édition et recule sur la précédente**,
   chargée pour correction. Sur une Action écrite, elle disparaît ; sur une insertion ouverte
   ou un créneau de continuation, seule la saisie est abandonnée. Un jet tapé en bout de
   document est effacé et le curseur reste là : reculer d'un même geste mettrait le jet retapé
   sur la décision d'avant. En bout de document sans rien de tapé, Suppr recule sur la dernière Action, et
   pressée encore, la supprime. Sur la première Action, le curseur reste sur ce qui suit. Seul
   un brouillon vide répond « aucune action sous le curseur ».
2. **Une correction qui laisse sa partie ouverte, quand l'Action suivante ouvrait la partie
   d'après, ouvre un créneau d'insertion juste après elle**, au camp que la suite propose
   (après une prise, le doubleur). Le premier coup de la partie suivante reçoit le score
   dérivé auquel elle commençait, comme score annoncé (ADR-0053) : il garde sa frontière, et
   la partie continuée ne l'absorbe pas — elle reste inachevée tant que la suite n'est pas
   tapée. Ce score ne suit pas une fin de partie tapée ensuite : un écart avec le nouveau
   score dérivé est marqué.
3. **Une insertion ne continue que tant qu'un tour manque devant l'Action suivante**
   (`turnMissing`) : deux tours de suite du même camp, un double sans réponse, une réponse sans
   double, le doubleur qui n'a pas encore rejoué après la prise, ou une partie reprise (règle 2)
   qui n'est pas finie. Sinon, et quand la partie se termine, le curseur se pose sur la décision
   suivante, chargée comme par une marche. Rouvrir après chaque insertion laissait une
   ligne vide de trop une fois l'alternance rétablie. **Tant que le curseur est là par l'insertion**
   (`Document.Inserts`, jamais écrit, rendu dans `annotated.inserts`), le contenu tapé ensuite —
   dé, danse, coup à la main, videau, abandon — s'insère devant cette décision et ne la remplace
   jamais : qui rattrape un passage ne compte pas ses tours. Aucune case vide n'est dessinée ; la
   décision n'a qu'un contour. Un pas, un clic, le choix d'une ligne ou `correct` lèvent l'état, et
   la correction en place reprend. La règle vit dans le moteur : un client n'a pas à la refaire.
4. **Ces gestes tiennent le curseur** (`Document.HoldCursor`, lu par `Editor.From`) : le Replay
   ne le tire pas vers une Incohérence ; le double trait laissé est marqué devant lui. Les gestes
   qui n'écrivent rien : ADR-0054 règle 1.

5. **Plusieurs décisions se retirent d'un seul geste** (`GestureDeleteMany`, rangs nommés) : une
   étape d'annulation, un seul Replay, une seule conséquence pour l'assistant — arrêt si une
   Proposition en fait partie (lu des rangs supprimés), sinon un nouveau décodage depuis la première. Le curseur recule sur
   la décision d'avant la première.

## Conséquences

- `transcript.Apply` : `GestureDelete` recule (`stepBack`) ; `record` appelle `continueGame`
  après un remplacement et consulte `gameEndsAt` avant et après lui, qui rejoue le préfixe —
  seulement pour une écriture au milieu du document, jamais pour l'ajout en bout.
- Supprimer le premier coup d'une partie passe son score annoncé (ADR-0053) à l'Action
  suivante de la même partie ; insérer devant lui le reprend sur l'Action insérée.
- Rien de ce qui est enregistré ne change.

## Garde

`pkg/blunderdb/transcript/continuation_test.go`, `correction_test.go`, `insert_gap_test.go`,
`gestures_fuzz_test.go` (`checkInserted`), `../transcription/insertion_keys_test.go`,
`delete_many_test.go`, `frontend/src/__tests__/TranscriptionPanel.selection.test.js`.
