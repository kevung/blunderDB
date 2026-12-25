package cli

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"strings"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/analyst"
	"github.com/kevung/blunderdb/pkg/blunderdb/engine/evalmap"
)

// runCubeMatrix handles the cubematrix command: the cube verdict at every
// away × away score of a match, for one position given as an XGID. Pure
// computation, no database: evalmap, as the GUI and
// daemon call it.
func (cli *CLI) runCubeMatrix(args []string) error {
	cmd := flag.NewFlagSet("cubematrix", flag.ContinueOnError)

	format := cmd.String("format", "text", "Output format: text, json")
	length := cmd.Int("match-length", 7, "Match length the grid spans (1-25)")
	ply := cmd.Int("ply", 2, "Search depth for every cell (0-2)")
	cmd.Int("prune-k", 0, "Refused: no engine prunes")
	jobs := cmd.Int("jobs", 0, "Decisions searched at once (0 = automatic)")

	cmd.Usage = func() {
		fmt.Fprintln(cli.stdout(), "Usage: blunderdb cubematrix [options] <XGID|OGID|ArkID>")
		fmt.Fprintln(cli.stdout())
		fmt.Fprintln(cli.stdout(), "Show the cube verdict at every score of a match: for each away × away")
		fmt.Fprintln(cli.stdout(), "cell, whether this position is a double and whether it is a take.")
		fmt.Fprintln(cli.stdout(), "The position's own score is ignored — the grid replaces it — but its")
		fmt.Fprintln(cli.stdout(), "cube is kept, so the answer is about this cube, not a centred one.")
		fmt.Fprintln(cli.stdout())
		fmt.Fprintln(cli.stdout(), "Every cell is its own search: the engine is match-aware, so a single")
		fmt.Fprintln(cli.stdout(), "search read through different match equities would be wrong exactly")
		fmt.Fprintln(cli.stdout(), "where the score matters. The grid is post-Crawford throughout.")
		fmt.Fprintln(cli.stdout(), "A cell marked * (\"searched\": true in JSON) is the value of a search")
		fmt.Fprintln(cli.stdout(), "where evaluate reads an exact bearoff table: the two can differ.")
		fmt.Fprintln(cli.stdout())
		fmt.Fprintln(cli.stdout(), "Options:")
		cmd.PrintDefaults()
		fmt.Fprintln(cli.stdout())
		fmt.Fprintln(cli.stdout(), "Examples:")
		fmt.Fprintln(cli.stdout(), "  blunderdb cubematrix 'XGID=-b----E-C---eE---c-e----B-:0:0:1:00:0:0:0:7:10'")
		fmt.Fprintln(cli.stdout(), "  blunderdb cubematrix --match-length 5 --format json '<XGID>'")
		fmt.Fprintln(cli.stdout(), "  blunderdb cubematrix '11ccccchhhjjjjj:66666888dddddoo:N0N::W::0:0:7:'  # an OGID")
	}

	if err := cmd.Parse(args); err != nil {
		return err
	}
	if cmd.NArg() != 1 {
		cmd.Usage()
		return fmt.Errorf("expected exactly one XGID, OGID or ArkID argument")
	}
	if *length < 1 || *length > 25 {
		return fmt.Errorf("match length must be between 1 and 25")
	}

	settings, err := mapSettings(cmd, *ply)
	if err != nil {
		return err
	}

	pos, err := domain.DecodePositionID(cmd.Arg(0))
	if err != nil {
		return fmt.Errorf("invalid XGID, OGID or ArkID: %w", err)
	}

	matrix, err := evalmap.ComputeCubeMatrix(context.Background(), pos, nil, *length, settings, evalmap.LocalExec(*jobs, settings))
	if err != nil {
		return err
	}

	if *format == "json" {
		enc := json.NewEncoder(cli.stdout())
		enc.SetIndent("", "  ")
		return enc.Encode(matrix)
	}
	cli.printCubeMatrix(matrix)
	return nil
}

// mapSettings reads --ply and --prune-k of the map commands, the width only when
// it is on the command line: an engine that prunes nothing refuses it.
func mapSettings(fs *flag.FlagSet, ply int) (analyst.Settings, error) {
	r := evalmap.Request{Ply: ply}
	fs.Visit(func(f *flag.Flag) {
		if g, ok := f.Value.(flag.Getter); ok && f.Name == "prune-k" {
			n, _ := g.Get().(int)
			r.PruneK = &n
		}
	})
	return r.Settings()
}

// cubeMatrixGlyphs names the verdicts in the few characters a grid can
// afford. The legend is printed under the grid rather than trusted to memory.
var cubeMatrixGlyphs = map[string]string{
	"no_double":        "ND",
	"double_take":      "DT",
	"double_pass":      "DP",
	"too_good":         "TG",
	evalmap.VerdictDMP: "DMP",
}

// printCubeMatrix renders the grid: rows are the doubling side's away score,
// columns the opponent's, so reading across a row answers "I need N, they
// need what?" — the question a player actually asks at the table.
func (cli *CLI) printCubeMatrix(m evalmap.CubeMatrix) {
	byScore := make(map[[2]int]evalmap.CubeMatrixCell, len(m.Cells))
	for _, c := range m.Cells {
		byScore[[2]int{c.AwayOnRoll, c.AwayOpponent}] = c
	}

	fmt.Fprintf(cli.stdout(), "Cube matrix, %d-point match, %s (rows: away on roll, columns: away opponent)\n\n",
		m.MatchLength, m.Level)

	var header strings.Builder
	header.WriteString("     ")
	for j := 1; j <= m.MatchLength; j++ {
		fmt.Fprintf(&header, "%4d", j)
	}
	fmt.Fprintln(cli.stdout(), header.String())

	searched := false
	for i := 1; i <= m.MatchLength; i++ {
		var row strings.Builder
		fmt.Fprintf(&row, "%4d ", i)
		for j := 1; j <= m.MatchLength; j++ {
			cell := byScore[[2]int{i, j}]
			glyph := "  ?"
			if !cell.Refused {
				glyph = " " + cubeMatrixGlyphs[cell.Verdict] + searchedMark(cell.Searched)
				searched = searched || cell.Searched
			}
			fmt.Fprintf(&row, "%4s", glyph)
		}
		fmt.Fprintln(cli.stdout(), row.String())
	}

	fmt.Fprintln(cli.stdout())
	fmt.Fprintln(cli.stdout(), "ND no double   DT double, take   DP double, pass   TG too good   DMP double match point, no cube   ? not evaluable")
	cli.printSearchedLegend(searched)
	for _, c := range m.Cells {
		if c.Refused {
			fmt.Fprintf(cli.stdout(), "  %d-away/%d-away: %s\n", c.AwayOnRoll, c.AwayOpponent, c.Reason)
		}
	}
}

// searchedMark follows a cell whose value is a search's where an exact bearoff
// table holds the position (evalmap.CubeMatrixCell.Searched).
func searchedMark(searched bool) string {
	if searched {
		return "*"
	}
	return ""
}

func (cli *CLI) printSearchedLegend(any bool) {
	if any {
		fmt.Fprintln(cli.stdout(), "* a search, not the exact bearoff table")
	}
}
