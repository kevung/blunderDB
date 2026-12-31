// SPDX-License-Identifier: MIT

// Package gate holds the integration gate (ADR-0014): an analysis engine of
// the registry replays real analysed matches at their own scores and cubes,
// and XG's stored equities judge its answers. It has no code outside its test;
// the gate is a step before a merge that touches an engine, run by hand
// (BLUNDERDB_GATE=1), never by `go test ./...` or the CI.
package gate
