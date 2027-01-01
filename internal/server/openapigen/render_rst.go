package openapigen

import (
	"fmt"
	"sort"
	"strings"
)

// rstIntro/rstOutro are the annex's only translatable prose: the route table
// is a code-block, which gettext skips, so adding a route never touches the
// eight .po catalogues.
const rstIntro = `.. _api_reference:

Contrat d'API
=============

Cette annexe est générée depuis le code source (` + "``go run ./cmd/openapi-gen``" + `,
voir ` + "``openapi.yaml``" + ` à la racine du dépôt pour le contrat complet, schémas
compris) : ne pas éditer directement, la prochaine génération écraserait toute
modification. Chaque famille regroupe les méthodes ` + "``POST /v1/<famille>.<méthode>``" + `
exposées par le démon (voir :ref:` + "`headless`" + `), avec leur forme de réponse
(JSON, ou NDJSON pour une liste en flux) et, quand elle existe, la mention de
l'en-tête ` + "``Idempotency-Key``" + ` optionnel.

`

const rstOutroTemplate = `
Idempotence
-----------

La plupart des méthodes n'ont besoin d'aucun mécanisme particulier : les
lectures sont sans effet de bord, et les écritures de ` + "``positions.*``" + ` sont
idempotentes dans leur effet grâce au hachage Zobrist du contenu — enregistrer
deux fois la même position renvoie la même ligne, jamais un doublon. %d méthodes
acceptent un en-tête ` + "``Idempotency-Key``" + ` optionnel : celles dont deux appels
sont deux effets distincts, et ` + "``positions.save``" + `, dont la réponse dit si
l'appel a créé la position (` + "``created``" + `) et le dirait faux si elle était
rejouée après une réponse perdue. Un appel rejoué avec la même clé renvoie le
résultat de la première tentative au lieu de répéter son effet — voir la marque
« (Idempotency-Key) » dans le tableau ci-dessus. Aucune autre méthode n'a besoin ou n'accepte cet en-tête.

Lectures conditionnelles
------------------------

Les méthodes marquées « (ETag) » rendent un en-tête ` + "``ETag``" + `. Le renvoyer dans
` + "``If-None-Match``" + ` obtient une réponse ` + "``304``" + ` sans corps tant que rien de ce que la
méthode lit n'a changé — voir :ref:` + "`headless_direction`" + `.

Enregistrer et lire une analyse
-------------------------------

` + "``analyses.save``" + ` enregistre l'analyse telle quelle et remplace celle que la
position portait : rien de l'ancienne n'est gardé. ` + "``analyses.merge``" + ` la fond dans
l'analyse enregistrée, en une transaction, comme le font le bureau et la ligne de
commande : les coups candidats des deux (par notation), l'analyse du videau de
chaque moteur, l'union des coups joués, les rollouts des deux, la date de création
de l'analyse enregistrée. ` + "``analyses.load``" + ` rend l'analyse telle qu'enregistrée ;
avec ` + "``withPlayed``" + ` à ` + "``true``" + `, ses coups et actions de videau joués sont joints à ceux
que les matchs ont joués dans la position, et ses analyses du videau viennent XG
en tête, comme les lit le bureau. Chaque réponse d'` + "``analyses.load``" + ` porte l'en-tête
` + "``X-Blunderdb-With-Played``" + ` : un démon qui ne le rend pas ignore ` + "``withPlayed``" + ` et rend
l'analyse sans les coups des matchs.

` + "``checkerAnalysis``" + ` est la vue fusionnée des coups candidats : pour chaque coup,
l'évaluation la plus profonde. Quand plusieurs sources ont évalué la position (un
moteur à une profondeur, un rollout étant une profondeur à part), l'analyse porte
aussi ` + "``allCheckerAnalyses``" + ` : une entrée par source, avec son moteur
(` + "``analysisEngine``" + `), sa profondeur (` + "``analysisDepth``" + `) et ses propres coups
(` + "``moves``" + `), XG en tête, comme ` + "``allCubeAnalyses``" + ` pour le videau. Le champ est
absent quand une seule source a évalué la position : ` + "``checkerAnalysis``" + ` est alors
cette source, même quand ses coups portent plusieurs profondeurs (XG déroule ses
meilleurs coups et évalue les autres moins profond). Une source importée de nouveau
remplace sa propre entrée.

Quand ` + "``allCheckerAnalyses``" + ` est absent et que les coups de ` + "``checkerAnalysis``" + ` portent
plusieurs ` + "``analysisEngine``" + `, la position a été analysée par plusieurs moteurs sous un
schéma antérieur à 2.58.0 : chaque coup y porte l'évaluation la plus profonde, et ce
qu'a dit chaque moteur seul n'est plus connu. Aucune source n'est alors disponible, et
un nouvel import ne la reconstruit pas.

Lire les coups d'un match
-------------------------

Chaque coup que rendent ` + "``matches.moves``" + ` et ` + "``matches.movesByMatch``" + ` est jugé par
l'analyse enregistrée de sa position, sans qu'aucun moteur ne soit lancé par la
lecture. ` + "``error_mp``" + ` est l'équité que le coup joué a perdue, en millipoints.
` + "``best_move``" + `, sur un coup de pions, est le premier coup candidat de l'analyse,
dans sa notation, du point de vue du joueur au trait — celui qui a joué le coup ;
il est rendu même quand le coup joué n'est pas parmi les candidats.
` + "``best_cube_action``" + `, sur une action de videau, est la moins coûteuse des deux
décisions qu'avait ce joueur : ` + "``Double``" + ` ou ` + "``No Double``" + ` pour le joueur qui pouvait
doubler (trop fort pour doubler donne ` + "``No Double``" + `), ` + "``Take``" + ` ou ` + "``Pass``" + ` pour
celui à qui le videau a été proposé. Elle est rangée par les erreurs mêmes dont
` + "``error_mp``" + ` est tiré, jamais par le libellé de meilleure action que porte
l'analyse : importé, ce libellé peut contredire les équités qu'il accompagne. À
coût égal, c'est la décision jouée.

Sans analyse du type voulu, les trois champs sont absents. ` + "``error_mp``" + ` l'est
aussi quand le coup joué ne figure pas parmi les candidats, alors que ` + "``best_move``" + `
est rendu. Une position atteinte par plusieurs matchs y nomme le même meilleur coup.

Un client affiche « mieux » seulement quand ` + "``error_mp``" + ` est présent et non
nul ; il ne compare pas le coup joué à ` + "``best_move``" + ` ou ` + "``best_cube_action``" + ` :
deux notations d'un même coup peuvent différer, et deux coups d'égale équité
coûtent 0 l'un comme l'autre.

Repères d'une transcription
---------------------------

Un geste de ` + "``transcriptions.apply``" + ` peut porter l'instant de la vidéo où il est
fait, en millisecondes depuis le début du média : ` + "``TickMS``" + `, lu seulement quand
` + "``HasTick``" + ` vaut ` + "``true``" + ` (0 est un instant). ` + "``enter_die``" + ` en fait le repère du
jet (la première touche de dé compte), ` + "``enter_play``" + `, ` + "``validate``" + `, ` + "``dance``" + `,
` + "``double``" + `, ` + "``take``" + `, ` + "``pass``" + ` et ` + "``resign``" + ` le repère de l'action, sur une
action nouvelle seulement : une correction en place garde les repères qu'elle avait.
Le geste ` + "``set_timecode``" + ` pose ` + "``TickMS``" + ` (avec ` + "``HasTick``" + `) et ` + "``RollTickMS``" + ` (avec
` + "``HasRollTick``" + `) sur l'action du curseur ; une valeur négative efface le repère. Le
geste ` + "``set_video``" + ` attache la source vidéo nommée par ` + "``VideoSource``" + ` (URL http(s) ou
chemin local), une chaîne vide la détache ; ` + "``set_header``" + ` la pose aussi quand son
en-tête en nomme une, sans jamais l'effacer.

Le geste ` + "``seek_cursor``" + ` pose le curseur sur l'action de rang ` + "``At``" + `, la fin du
document au-delà de la dernière, sans rien écrire ni s'empiler sur la pile
d'annulation : c'est ainsi que le curseur suit une vidéo en lecture. Avec
` + "``Shown``" + `, l'action n'est que montrée (` + "``annotated.shown``" + `) : un dé, un geste
de videau ou un abandon s'écrivent au bout du document au lieu de la remplacer ;
` + "``dance``" + ` y est refusé, faute de jet. Tout autre geste qui la vise la choisit, ` + "``cursor_to``" + ` compris. Sans
` + "``Shown``" + `, l'action est choisie, et la saisie la corrige sur place.

` + "``resign``" + ` et ` + "``forfeit``" + ` sur un jet dont aucun ` + "``validate``" + ` n'a écrit le coup
sont ceux du camp qui a lancé : le jet est noté sans coup, puis l'abandon. Un
geste qui nomme l'autre camp (` + "``Side``" + ` avec ` + "``HasSide``" + `) garde le coup choisi.
` + "``annotated.resign_side``" + ` dit à tout instant qui abandonnerait. ` + "``flip_side``" + `
retourne les pas du coup avec le camp, et laisse l'action chargée : un ` + "``double``" + `,
un ` + "``take``" + ` ou un ` + "``pass``" + ` qui suit se pose après un coup de pions.
` + "``flip_onward``" + ` fait de même de l'action du curseur et de toutes les suivantes,
jusqu'à la fin de sa partie : un jet oublié ou tapé deux fois les laisse toutes au
mauvais joueur. Repères et propositions y restent.

` + "``delete``" + ` retire l'action du curseur ; ` + "``delete_many``" + ` retire d'un seul geste, donc
d'une seule annulation, les actions dont ` + "``Slots``" + ` donne les rangs.
` + "``double_take_before``" + ` écrit de même, devant le jet de rang ` + "``At``" + `, le double de son
joueur et la prise de l'autre, sans repère : leur ` + "``roll_tick_ms``" + ` dans le document est
l'instant de ce jet, qui les y tient, jamais le leur ; il est refusé là où l'action annotée ne
porte pas ` + "``may_double``" + `. ` + "``resign_after_roll``" + ` dit que le joueur du jet de rang
` + "``At``" + ` a abandonné sans le jouer, au niveau ` + "``Level``" + ` (1 simple, 2 gammon,
3 backgammon) : le jet reste sans coup, l'abandon le suit, et le reste de sa partie est
retiré, d'une seule annulation ; les parties suivantes restent.
` + "``cube_value``" + ` dit la valeur du videau (` + "``Cube``" + ` : 1, 2, 4…) à la fin de la partie dont
` + "``At``" + ` nomme la passe ou l'abandon, ou le double auquel la passe répond : sur une passe, la
valeur avant l'offre ; sur un abandon, celle que son niveau multiplie. La fin devient celle de
l'utilisateur ; les doubles et prises qui atteignent la valeur sont écrits en propositions
incertaines (raison ` + "``cubeValue``" + `), devant les derniers jets de la partie que les tours
permettent, d'une seule annulation. Retaper la valeur les remplace ; ` + "``assist_propose``" + ` ne
les retire ni ne les répète. Une insertion
validée au milieu du document rouvre une saisie (` + "``annotated.entry``" + `, ` + "``replacing``" + `
à ` + "``false``" + `) devant l'action suivante, jusqu'à la fin de la partie ou un pas du
curseur ; son champ ` + "``turn_missing``" + ` dit qu'il manque un tour à cet endroit.

Un double, une prise, une passe ou un abandon écrit sans instant
reçoit de même un ` + "``roll_tick_ms``" + ` qui le place : le milieu entre les repères des actions
qui l'entourent, l'instant du videau qu'il suit, ou le dernier repère plus une
milliseconde en fin de document. Ce n'est pas son instant : aucune durée ne s'en déduit,
et décoder à nouveau la vidéo le laisse derrière le jet qui le précédait.

Une ` + "``decision_ms``" + ` accompagnée de ` + "``decision_estimated``" + ` est une estimation : un coup
sans repère d'action, mesuré du jet au premier instant de l'action suivante.

L'état rendu porte la source dans ` + "``header.video_source``" + `, les repères de chaque
action dans ` + "``roll_tick_ms``" + ` et ` + "``tick_ms``" + `, et, sur chaque action annotée, les durées
` + "``decision_ms``" + ` et ` + "``cube_decision_ms``" + ` : mesurées par l'Arbitre quand elles le sont,
sinon déduites des repères. Un repère antérieur au précédent est marqué par
l'incohérence ` + "``timecode_backwards``" + ` et laisse inconnues les durées qui en dépendent.
`

// GenerateAPIReferenceRST renders model as the Sphinx annex
// doc/source/api_reference.rst.
func GenerateAPIReferenceRST(model *Model) string {
	var b strings.Builder
	b.WriteString(rstIntro)
	b.WriteString(".. code-block:: text\n\n")

	families := map[string][]Route{}
	for _, r := range model.Routes {
		families[r.Family] = append(families[r.Family], r)
	}
	familyNames := make([]string, 0, len(families))
	for f := range families {
		familyNames = append(familyNames, f)
	}
	sort.Strings(familyNames)

	idempotentCount := 0
	for _, family := range familyNames {
		routes := families[family]
		sort.Slice(routes, func(i, j int) bool { return routes[i].Pattern < routes[j].Pattern })
		fmt.Fprintf(&b, "   %s\n", family)
		for _, r := range routes {
			shape := "JSON"
			if r.Kind == kindStream {
				shape = "NDJSON"
			} else if r.Kind == kindCustom {
				shape = "custom"
			}
			line := fmt.Sprintf("     %-4s %-40s %s", r.Method, r.Pattern, shape)
			if r.IdempotencyKeySupported {
				line += "  (Idempotency-Key)"
				idempotentCount++
			}
			if r.IfMatchRequired {
				line += "  (If-Match)"
			}
			if r.Conditional {
				line += "  (ETag)"
			}
			fmt.Fprintln(&b, strings.TrimRight(line, " "))
		}
	}
	// The event stream is no <family>.<method> call: the parser does not see it.
	b.WriteString("   events\n")
	fmt.Fprintf(&b, "     %-4s %-40s %s\n", "GET", "/v1/events", "SSE")
	b.WriteString("\n")
	fmt.Fprintf(&b, rstOutroTemplate, idempotentCount)
	return b.String()
}
