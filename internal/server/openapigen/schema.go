package openapigen

import (
	"sort"
	"strconv"
	"strings"
)

// Schema is a minimal JSON-schema node: just the OpenAPI 3 vocabulary this
// codebase's Req/Resp structs use, not a general-purpose builder.
type Schema struct {
	Ref                  string // "#/components/schemas/X"; when set, every other field is ignored by the renderer
	Type                 string // "object" | "array" | "string" | "integer" | "number" | "boolean"
	Format               string // e.g. "int64", "double"
	Nullable             bool
	Items                *Schema
	Properties           map[string]*Schema
	PropOrder            []string // Properties' keys, in field declaration order (maps don't remember it)
	AdditionalProperties *Schema  // set for a map[K]V type
	Description          string
}

// Components accumulates every named schema referenced by a route, keyed by
// component name ("domain.Position" → "domain_Position": "." is not legal in
// a component name).
type Components struct {
	schemas map[string]*Schema
}

func newComponents() *Components {
	return &Components{schemas: make(map[string]*Schema)}
}

// Names returns every registered component name, sorted.
func (c *Components) Names() []string {
	names := make([]string, 0, len(c.schemas))
	for n := range c.schemas {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

func (c *Components) Get(name string) *Schema { return c.schemas[name] }

// componentName sanitizes a Go type name for use as an OpenAPI component
// name: "domain.Position" -> "domain_Position". A bare local type name
// (no ".") is left as-is.
func componentName(goName string) string {
	return strings.ReplaceAll(goName, ".", "_")
}

// resolveSchema converts a Go type's source text (as exprText renders it)
// into a Schema, registering every named struct it references into comps.
// An empty typeText (body-less or unclassified route) returns nil.
func resolveSchema(typeText string, types map[string]typeInfo, comps *Components) *Schema {
	t := strings.TrimSpace(typeText)
	if t == "" {
		return nil
	}

	if strings.HasPrefix(t, "*") {
		inner := resolveSchema(t[1:], types, comps)
		if inner == nil {
			return nil
		}
		// Strict JSON Schema forbids siblings of $ref, but OpenAPI tooling
		// tolerates "nullable"; this is a reference document, not a gate.
		cp := *inner
		cp.Nullable = true
		return &cp
	}
	if strings.HasPrefix(t, "[]") {
		return &Schema{Type: "array", Items: resolveSchema(t[2:], types, comps)}
	}
	if strings.HasPrefix(t, "map[") {
		if end := strings.Index(t, "]"); end > 0 {
			valueType := t[end+1:]
			return &Schema{Type: "object", AdditionalProperties: resolveSchema(valueType, types, comps)}
		}
	}
	if t == "struct{}" {
		return &Schema{Type: "object"}
	}
	if s, ok := primitiveSchema(t); ok {
		return s
	}

	// A qualified name (domain.Position, storage.Collection, race.Eval, …):
	// this package never parses the referenced package, so it is an opaque
	// object stub, registered once.
	if strings.Contains(t, ".") {
		name := componentName(t)
		if comps.Get(name) == nil {
			desc := "Opaque: see the Go type " + t + " (defined outside internal/server, not expanded here)."
			if note := opaqueNotes[t]; note != "" {
				desc += " " + note
			}
			comps.schemas[name] = &Schema{Type: "object", Description: desc}
		}
		return &Schema{Ref: "#/components/schemas/" + name}
	}

	// A bare local identifier: a named struct (positionReq, idResp, …), a
	// type alias, or an unresolved name this parser has never seen (kept as
	// a bare opaque stub rather than failing the whole generation).
	info, known := types[t]
	if !known {
		name := componentName(t)
		if comps.Get(name) == nil {
			comps.schemas[name] = &Schema{Type: "object", Description: "Unresolved local type " + t + "."}
		}
		return &Schema{Ref: "#/components/schemas/" + name}
	}
	if info.underlying != "" {
		return resolveSchema(info.underlying, types, comps)
	}

	name := componentName(t)
	if comps.Get(name) != nil {
		return &Schema{Ref: "#/components/schemas/" + name} // already built (or being built — breaks a cycle)
	}
	// Register a placeholder first so a field that refers back to this same
	// type (however unlikely in this codebase) resolves to a $ref rather
	// than recursing forever.
	comps.schemas[name] = &Schema{Type: "object"}
	props := make(map[string]*Schema, len(info.fields))
	order := make([]string, 0, len(info.fields))
	for _, f := range promotedFields(info, types) {
		fs := resolveSchema(f.GoType, types, comps)
		if fs == nil {
			continue
		}
		if f.Optional {
			cp := *fs
			cp.Nullable = true
			fs = &cp
		}
		props[f.Name] = fs
		order = append(order, f.Name)
	}
	comps.schemas[name] = &Schema{Type: "object", Properties: props, PropOrder: order}
	return &Schema{Ref: "#/components/schemas/" + name}
}

// primitiveSchema maps a Go builtin scalar type name to its OpenAPI
// primitive shape.
func primitiveSchema(t string) (*Schema, bool) {
	switch t {
	case "string":
		return &Schema{Type: "string"}, true
	case "bool":
		return &Schema{Type: "boolean"}, true
	case "float32":
		return &Schema{Type: "number", Format: "float"}, true
	case "float64":
		return &Schema{Type: "number", Format: "double"}, true
	case "int", "int8", "int16", "int32", "uint", "uint8", "uint16", "uint32", "uintptr", "byte", "rune":
		return &Schema{Type: "integer", Format: "int32"}, true
	case "int64", "uint64":
		return &Schema{Type: "integer", Format: "int64"}, true
	case "any", "interface{}", "json.RawMessage":
		return &Schema{Type: "object", Description: "Arbitrary JSON value."}, true
	}
	return nil, false
}

// quoteYAML renders s as a YAML double-quoted scalar: descriptions may hold
// ':', '#' or newlines, unsafe in plain style.
func quoteYAML(s string) string {
	return strconv.Quote(s)
}

// opaqueNotes says, for an opaque type a client must still write by hand, what
// its body holds; doc/source/mode_headless.rst says it in full.
var opaqueNotes = map[string]string{
	"domain.ExportOptions": "The export options of the desktop and the CLI, under their exact JSON names: " +
		"wholeLibrary, allPositions, positionIDs, search (a query whose positions are the list), positions, the include… switches, collectionIDs, matchIDs, " +
		"tournamentIDs, lessonIDs, deckIDs, watermark, watermarkNote. A key left out keeps the whole-library " +
		"preset; an unknown key, metadata or password is refused with invalid; exportPath is ignored.",
	"storage.TournamentReview": "Every pr_interval and usual_interval is a 95 % interval: available, low, high and units " +
		"(independent units: the games of one match for a round, the matches for any aggregate, cells included). " +
		"low and high mean nothing unless available is true, which needs at least 3 units that do not all agree; " +
		"otherwise only units is set. A PR interval's low is floored at 0. Each cell of by_rank, by_pressure " +
		"and by_clock is always present, in a fixed order (by_rank: four slices of the player's counted decisions in each match, " +
		"30 each, the last open; by_pressure: dmp, crawford, post_crawford, other; by_clock: quick, considered), " +
		"with decisions the counted decisions behind the tournament side (usual_decisions behind the usual side); " +
		"a cell nobody played has decisions 0, pr 0 and no interval. A versus verdict is worse, better or usual " +
		"from its delta interval, and insufficient, with delta, low and high meaningless, when either side lacks an " +
		"interval or has fewer than 20 decisions (for mwc7_versus, 20 decisions carrying an MWC loss), or the usual " +
		"level is unavailable.",
	"assist.Trace": "the numbers a client drew from the pictures of a video, never a picture. version is 1; durationMs the " +
		"length of the video; dice holds radius, ms (int32), peaks (8 of x, y and height a picture) and logp (7 a peak: the faces " +
		"1 to 6, then no die), black the instants of black pictures and endMs where the pictures stop early; view holds homeRight " +
		"and player1Light; rests, one for each roll shown, hold previousEndMs, rollMs, ms, points (24 bands of 3 colours by 16 " +
		"counts), bar (2 of 5) and seen (24). Arrays are little-endian float32 (ms: int32) in base64, log-probabilities natural.",
	"transcription.AssistBatch": "a run of Propositions nothing later in the video can change, to record with assist_propose: " +
		"revision the draft was read at, at, to (the gesture's To, with HasTo: the Propositions from to on stay; " +
		"absent, all from at on are replaced), actions, seen (index, dice, steps and notation of the roll and play the pictures " +
		"alone show where the engine's prior changed them), ms reached of durationMs, done on the last one, until the slot of the user's roll that " +
		"stopped it, in the draft once that last batch is recorded.",
	"transcript.Action": "one act of the transcription, in the document's format (format_version 4). An Action " +
		"carrying assist is a Proposition of an assistant: assist.state is sure, check or uncertain (the last two " +
		"doubtful), assist.reason free text; without assist it is a fact of the user. accepted says how a former " +
		"Proposition became one: one (validated on its own) or bulk (assist_accept).",
	"transcript.Gesture": "Kind names the gesture; only the fields it reads are sent. assist_propose (At, Actions, " +
		"each carrying assist; To with HasTo) replaces the Propositions from At on, with HasTo those of [At, To) " +
		"only, and keeps the user's Actions there, merged by Repère; a proposed play giving only board_after gets the steps of the legal play reaching it. " +
		"assist_withdraw (At, To) removes the Propositions of [At, To). assist_accept (To) accepts in bulk every " +
		"Proposition before To; with Reviewed it is refused while a Proposition before To is still to check in annotated.review. delete_many (Slots) removes those Actions in one step to undo. double_take_before (At) writes the double of the side that rolls and the other side's take before that roll, in one step to undo, where annotated.actions[At].may_double is true. cube_value (At, Cube) states the cube, 1, 2, 4…, at the end of the game whose pass or resignation (or the double the pass answers) At names: on a pass the value before the offer, on a resignation the one its level multiplies; the end becomes the user's, and the doubles and takes reaching the value are written as uncertain Propositions (assist.reason cubeValue), before the last rolls of the game the turns allow, in one step to undo; typed again, they are replaced, and assist_propose neither replaces nor repeats them. resign_after_roll (At, Level) keeps the roll At without its play, writes the resignation of the side that rolled after it and removes the rest of its game, in one step to undo. validate on a Proposition left as it is accepts it on its own.",
	"transcription.Candidates": "side and dice of the roll being entered (dice high first) and candidates, every legal " +
		"play, each with index (what select_candidate names), notation, steps, rank (1 for the best, 0 when unranked) " +
		"and analysis, its 0-ply evaluation (equity, equityError from the best, chances). Ranked plays come best " +
		"first; unranked true lists them in the generator's order. An empty list is a dance.",
	"transcription.State": "id, revision, sessionId, canUndo, canRedo, moved (after an undo or a redo, the kind of the gesture it took " +
		"back or gave again) and annotated, the draft replayed as the desktop draws it. annotated.review lists, in document order, " +
		"where the review by exception stops: each item an index with reasons (doubtful, hole, score, silence) while still to check, " +
		"or done once accepted on its own. annotated.document.header.video_source is the media the Repères refer to (absent when none is " +
		"attached). Each annotated.actions[i] carries its Repères roll_tick_ms and tick_ms (milliseconds from the " +
		"start of the media) and the durations they give, decision_ms and cube_decision_ms, with " +
		"decision_estimated when a checker play's duration is an upper bound estimated up to the next action; " +
		"a key is absent when unknown.",
}

// promotedFields is info's fields as encoding/json writes them: an embedded
// struct's fields in its place, an embedded type this parser does not know
// left out.
func promotedFields(info typeInfo, types map[string]typeInfo) []Field {
	var out []Field
	for _, f := range info.fields {
		if !f.Embedded {
			out = append(out, f)
			continue
		}
		if inner, ok := types[strings.TrimPrefix(f.GoType, "*")]; ok && inner.name != info.name {
			out = append(out, promotedFields(inner, types)...)
		}
	}
	return out
}
