package domain

import "testing"

func TestAnalysisDepthRank(t *testing.T) {
	// Strictly increasing. Plies rank numerically ("2-ply" >= "10-ply" as
	// strings), an unlabelled analysis loses to any ply, XG codes beat every ply.
	ladder := []string{"", "0-ply", "1-ply", "2-ply", "10-ply", "Book", "XG Roller", "XG Roller+", "XG Roller++", "Rollout"}
	for i := 1; i < len(ladder); i++ {
		if AnalysisDepthRank(ladder[i-1]) >= AnalysisDepthRank(ladder[i]) {
			t.Errorf("%q must rank below %q", ladder[i-1], ladder[i])
		}
	}
	for _, label := range []string{"Rollout", "rollout 1296"} {
		if AnalysisDepthRank(label) <= AnalysisDepthRank("10-ply") {
			t.Errorf("%q must rank above 10-ply", label)
		}
	}
	for _, label := range []string{"", "  ", "n/a", "-ply", "x-ply"} {
		if got := AnalysisDepthRank(label); got != -1 {
			t.Errorf("AnalysisDepthRank(%q) = %d, want -1", label, got)
		}
	}
	// Grebe's named levels stand among the plies, above any engine's 0-ply.
	if q, s := AnalysisDepthRank("Quick"), AnalysisDepthRank("Smart"); q <= AnalysisDepthRank("0-ply") || s <= q || s > AnalysisDepthRank("2-ply") {
		t.Errorf("Quick ranks %d and Smart %d", q, s)
	}
	// Shown, they read as those plies; every other label reads as it is.
	for label, want := range map[string]string{"Quick": "1-ply", "Smart": "2-ply", "2-ply": "2-ply", "XG Roller": "XG Roller", "": ""} {
		if got := AnalysisDepthText(label); got != want {
			t.Errorf("AnalysisDepthText(%q) = %q, want %q", label, got, want)
		}
	}
	// A bare gnuBG integer is a ply count the parser could not name.
	if AnalysisDepthRank("3") != 3 {
		t.Errorf("bare integer: got %d, want 3", AnalysisDepthRank("3"))
	}
}
