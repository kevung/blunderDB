// Package pdfgo is a prototype: it draws the print sheets of printsheet — the
// match sheet, the position list, the paper archive of arkqr — straight to
// PDF in pure Go (github.com/signintech/gopdf, TrueType faces embedded as
// subsets), without a web engine, so that the desktop app on every system,
// the CLI and the daemon could print the same PDF.
//
// It starts from printsheet's data (MatchSheet, PositionList, arkqr.Code),
// not from its HTML, and ports the fitting script of printsheet.Document:
// the body from printsheet.BodySizes' largest size down to the smallest
// until a sheet fits, the positions moved to a back sheet with the header
// repeated, the transcription run as text, the positions spread over further
// sheets, an entry taller than a sheet cut at the last word of its comments
// that fits, and the line by line layout of a list. A Report says what was
// decided, page by page. No production path calls it yet.
package pdfgo
