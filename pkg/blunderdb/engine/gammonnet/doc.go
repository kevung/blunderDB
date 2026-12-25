// SPDX-License-Identifier: MIT

// Package gammonnet is a Go port of the gammonNet evaluator's search and cube
// model (https://github.com/kevung/gammonNet, MIT), with the weights it runs on.
//
// It ports two gammonNet C modules (ADR-0011): gn_search (the expectiminimax
// over the 21 rolls) and gn_cube (the Janowski cube model). gn_encoding and
// gn_infer are in engine/neural; the position, its legal plays and the match
// state in engine/board. The match equity table is blunderDB's own
// (engine.GnuBGGetME), not a re-ported gn_met.c; see cube.go.
//
// # The boundary
//
// A domain.Position is converted to a board.Position once, on entry; nothing inside
// allocates per evaluation or calls back into domain.
//
// # Attribution
//
// The weights are `strehl-prob5-768-768-256-256-256` (NetworkName), with
// `strehl-prob5-512-512-256-256` embedded beside it (AlternateNetworkName), by
// Alexander Strehl (alexstrehl/puretd, MIT, weights at commit
// c373141), redistributed by gammonNet v1.9.0 in their float16 form (BGN6). "gammonNet" names the configuration, not the weights.
// LICENSE.gammonNet and NOTICE.gammonNet travel with this package.
package gammonnet
