package domain

import "testing"

// realXGIDBoards are board portions taken from real XG analysis exports. The
// codec must round-trip every one of them losslessly.
var realXGIDBoards = []string{
	"a--aB-BBA--acDa-Ab-db---BA",
	"-aa-B-D-B---dE---c-d---bB-",
	"-aa-B-D-C---bD---c-d--AbbA",
	"aBBABBB--A--A----b-cbBbcb-",
	"-aBBBBB-AA---Ba--bbg---bA-",
	"--a-BBB-B-B--BA---B----dj-",
	"-a--B-DbB---dE-A-c-e----A-",
	"-A--B-DCC----A------bbbcdA",
	"----BaC-B---aD--aa-bcbbBbB",
	"-bB-a-E-Ba-A-C---c-cbbaA-A",
	"----BBB-B---aC----B-B-gdc-",
	"--B-BcBBBB--bA-bBa-c-bb---",
	"--BCEb---BA-----b-bcbBbb--",
	"-b----E-C---eE---c-e----B-",
	"----C-E-A----C-AB------cb-",
}

func TestDecodeEncodeRoundTripBoard(t *testing.T) {
	for _, board := range realXGIDBoards {
		pos, err := DecodeXGID(board + ":0:0:1:00:0:0:0:0:10")
		if err != nil {
			t.Fatalf("DecodeXGID(%q): %v", board, err)
		}
		if got := EncodeXGIDBoard(&pos); got != board {
			t.Errorf("round-trip mismatch:\n  in:  %s\n  out: %s", board, got)
		}
		// Sanity: each player has at most 15 checkers on the board.
		var on [2]int
		for _, p := range pos.Board.Points {
			if p.Color == Black || p.Color == White {
				on[p.Color] += p.Checkers
			}
		}
		if on[Black] > 15 || on[White] > 15 {
			t.Errorf("%q: checker overflow black=%d white=%d", board, on[Black], on[White])
		}
		if pos.Board.Bearoff[Black] != 15-on[Black] || pos.Board.Bearoff[White] != 15-on[White] {
			t.Errorf("%q: wrong bearoff %v (on=%v)", board, pos.Board.Bearoff, on)
		}
	}
}

func TestDecodeXGIDErrors(t *testing.T) {
	cases := []string{
		"",                           // empty
		"XGID=",                      // empty after prefix
		"tooshort:0:0:1:00",          // board not 26 chars
		"a--aB-BBA--acDa-Ab-db---B1", // bad board char '1'
	}
	for _, c := range cases {
		if _, err := DecodeXGID(c); err == nil {
			t.Errorf("DecodeXGID(%q): expected error, got nil", c)
		}
	}
}
