// SPDX-License-Identifier: MIT

// Package grebe is a Go port of the Grebe engine
// (https://github.com/chalkstreamdev/grebe, MIT, commit 6c6f970, engine
// version EngineVersion): its Quick and Smart tiers for checker play and the
// cube decision they share, at money and at a match score.
//
// # What it computes
//
// A five-output network values the leaves of a reduced search: every chance
// node picks its move at 0 ply and only the chosen child is searched deeper.
// Beside the averaged probabilities the search carries one cubeful value per
// cube level, with the cube decision of the player on roll at every node below
// the root and, except in the bear-off, at every leaf. Bear-off positions leave
// the network: a one-sided table answers any leaf with both sides home, and a
// two-sided table gives the exact cubeful value of a root position with at most
// six checkers a side.
//
// Depths count as in the reference: 0 is the bare network.
//
// # The boundary
//
// FromDomain converts a domain.Position once, on entry. Every equity that
// leaves the package is on the one scale blunderDB stores (ADR-0019): money
// equity per unit of cube, or normalised equity at a score. Match-winning
// chances stay inside.
//
// # The arithmetic
//
// The reference is C++ in float32, and the port keeps its operations and their
// order. Its forward pass is gammonnet's arithmetic, whose features are the same
// bits but which starts each sum from the bias where the reference adds the
// bias last; that is why equities agree to a tolerance rather than to the bit
// (reference_test.go states it). With AVX2 a kernel of the package's own runs
// it faster to the same bits (tiles.go); elsewhere gammonnet's runs.
// Every product that is summed is rounded on its own, float32(a*b), so that no
// platform fuses it (ADR-0106).
//
// # Concurrency and memory
//
// An Evaluator serves one goroutine; evaluators share the network and the
// bear-off tables. SetCheckpoint is where a caller cancels a decision or parks
// it, at every roll. SetCores lets a decision fork into the free cores of a
// budget without changing a bit of the result (parallel.go).
//
// The two-sided tables fill with what the positions met can reach. Full, which
// takes positions with the six checkers of both sides far back, the money table
// is 17 MB and a match table 23 to 92 MB by the length of the score, 10 MB where
// the cube is dead (the Crawford game, double match point). At rest
// the match tables hold 64 MB together, or the last one alone if it is larger:
// 109 MB with the money table. While decisions run, each may add the table it
// reads.
//
// # Attribution
//
// LICENSE.grebe and NOTICE.grebe carry the notices of Grebe, HedgeHog and
// PureTD and must travel with this package.
package grebe

// EngineVersion names the reference build this package reproduces.
const EngineVersion = "grebe-483a344b-d6bd25f1"
