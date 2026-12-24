// Package batch says what an analysis batch works on (ADR-0129): the Reach a
// user names — the library, matches, tournaments, a list of positions, a
// search — and, inside it, the Cover, which positions are to be evaluated. The
// desktop, the CLI and the daemon gather their positions here and nowhere else,
// so one description runs the same batch in the three modes.
//
// A Scope is a definition, not a list: gathered again after an interruption, it
// gives what is left to do (ADR-0013's resume, with no journal). What a run did
// is its Record.
package batch
