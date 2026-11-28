// Package pdfgo draws the print sheets of printsheet — the match sheet, the
// position list, the paper archive of arkqr — straight to PDF in pure Go
// (github.com/signintech/gopdf, TrueType faces embedded as subsets), without
// a web engine: the desktop app on every system, the CLI and the daemon
// print the same PDF, and cmd/serve still builds without CGO (ADR-0122).
//
// It starts from printsheet's data (MatchSheet, PositionList, arkqr.Code),
// not from its HTML, and follows the rules of the fitting script of
// printsheet.Document: the body from printsheet.BodySizes' largest size down
// to the smallest until a sheet fits, the positions moved to a back sheet
// with the header repeated, the transcription run as text then continued on
// a further sheet, the positions spread over further sheets, an entry taller
// than a sheet cut at the last word of its comments that fits, the line by
// line layout of a list and its answers on the back. A Report says what was
// decided, page by page. Every PDF carries its reimport codes as an attached
// file (pdfattach), read back by ingest.ReadArchive.
package pdfgo
