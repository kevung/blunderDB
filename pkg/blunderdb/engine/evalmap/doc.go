// Package evalmap answers one position many times over: at every score of a
// match (ScoreMap, CubeMatrix) and after each of the 21 rolls (RollMap). It
// asks an engine through analyst's seam, so that a cell is what the panel gives
// for that position at that level.
//
// A map is a progressive evaluation (ADR-0132): the whole of it at the instant
// level, then again at each deeper one up to the level asked for, every cell
// saying the depth that gave it. ctx is the map's: once it is done the search in
// flight stops and no cell is handed out any more. A Cache keeps the phases
// computed, in memory only.
//
// The maps over scores never read an exact bear-off table
// (analyst.Settings.Searched): the engine holds one a score, tens of megabytes
// each, and a map asks up to 225 of them. In a short bear-off a cell may
// therefore answer another verdict than the panel, whose one score fills its
// table: 2 % of the cube decisions compared, at a cost of up to 0.18. Such a
// cell says so (CubeMatrixCell.Searched).
// A roll map has one score, and reads it.
package evalmap
