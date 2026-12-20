package assist

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
)

type array struct {
	Shape []int  `json:"shape"`
	B64   string `json:"b64"`
}

func (a array) floats(t *testing.T) []float32 {
	t.Helper()
	raw, err := base64.StdEncoding.DecodeString(a.B64)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]float32, len(raw)/4)
	for i := range out {
		out[i] = math.Float32frombits(binary.LittleEndian.Uint32(raw[4*i:]))
	}
	return out
}

func readJSON(t testing.TB, path string, into any) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, into); err != nil {
		t.Fatal(err)
	}
}

// boardOf reads the campaign's board: player 1 negative, its point i at i, its
// bar at 25, the checkers borne off at 26 and 27.
func boardOf(cells []int) domain.Board {
	b := domain.Board{Bearoff: [2]int{cells[26], cells[27]}}
	for i := range b.Points {
		b.Points[i] = domain.Point{Color: domain.None}
		if n := cells[i]; n < 0 {
			b.Points[i] = domain.Point{Checkers: -n, Color: domain.Black}
		} else if n > 0 {
			b.Points[i] = domain.Point{Checkers: n, Color: domain.White}
		}
	}
	return b
}

// viewOf translates the campaign's orientation h and colour of player 1.
func viewOf(h, c1 int) View {
	return View{HomeRight: h&1 == 0, Player1Bottom: (h&2 == 0) == (c1 == 0), Player1Light: c1 == 1}
}

// The Python chain's choice on the same readings: same play, same margin, same gap.
func TestBestPlay_IsThePythonReadersOnN297(t *testing.T) {
	var trace struct {
		Pions struct {
			N    array `json:"n"`
			Logp array `json:"logp"`
			Bar  array `json:"logpb"`
			Seen array `json:"vu"`
		} `json:"pions"`
		Orientation struct{ H, C1 int } `json:"orientation"`
	}
	readJSON(t, "testdata/f0/N297.trace.json", &trace)
	var want struct {
		Moves []struct {
			Event, Player, Plays int
			Before, Chosen       []int
			Dice                 [2]int
			Margin               *float64
			Gap                  float64
		}
	}
	readJSON(t, "testdata/f0/N297.moves.json", &want)
	if len(want.Moves) < 10 {
		t.Fatalf("%d moves in the fixture", len(want.Moves))
	}
	points, bar, seen := trace.Pions.Logp.floats(t), trace.Pions.Bar.floats(t), trace.Pions.Seen.floats(t)
	v := viewOf(trace.Orientation.H, trace.Orientation.C1)
	for _, m := range want.Moves {
		e := m.Event
		r := Reading{Points: points[e*pointsSize : (e+1)*pointsSize], Bar: bar[e*barSize : (e+1)*barSize], Seen: seen[e*bands : (e+1)*bands]}
		pos := domain.Position{Board: boardOf(m.Before), Dice: m.Dice, PlayerOnRoll: domain.Black}
		if m.Player < 0 {
			pos.PlayerOnRoll = domain.White
		}
		plays := domain.LegalMoves(&pos)
		if len(plays) != m.Plays {
			t.Fatalf("event %d: %d plays, the campaign has %d", e, len(plays), m.Plays)
		}
		at, score, second := bestPlay(plays, r, v)
		if got, want := plays[at].Result.Board.Points, boardOf(m.Chosen).Points; got != want {
			t.Errorf("event %d: %s is not the campaign's play", e, plays[at].Notation)
		}
		if gap := r.ceiling() - score; math.Abs(gap-m.Gap) > 1e-3 {
			t.Errorf("event %d: gap %.4f, want %.4f", e, gap, m.Gap)
		}
		if m.Margin != nil && math.Abs(score-second-*m.Margin) > 1e-3 {
			t.Errorf("event %d: margin %.4f, want %.4f", e, score-second, *m.Margin)
		}
	}
}

// seeing is a reading that shows b as v says, each band's other answers rival
// natural logs below.
func seeing(b domain.Board, v View, rival float32) Reading {
	r := Reading{Points: make([]float32, pointsSize), Bar: make([]float32, barSize), Seen: make([]float32, bands)}
	for i := range r.Points {
		r.Points[i] = -rival
	}
	for i := range r.Bar {
		r.Bar[i] = -rival
	}
	for i := 1; i <= bands; i++ {
		band := v.bandOf(i)
		r.Seen[band] = 1
		at := band * colors * counts
		if pt := b.Points[i]; pt.Checkers > 0 {
			at += (1+v.colorOf(pt.Color))*counts + pt.Checkers
		}
		r.Points[at] = 0
	}
	r.Bar[v.colorOf(domain.Black)*barCounts+b.Points[25].Checkers] = 0
	r.Bar[v.colorOf(domain.White)*barCounts+b.Points[0].Checkers] = 0
	return r
}

var seat = View{HomeRight: true, Player1Bottom: true, Player1Light: true}

func opening(a, b int) domain.Position {
	p := domain.InitializePosition()
	p.Dice, p.PlayerOnRoll, p.DecisionType = [2]int{a, b}, domain.Black, domain.CheckerAction
	return p
}

func after(t *testing.T, pos domain.Position, notation string) (int, domain.Position) {
	t.Helper()
	for i, p := range domain.LegalMoves(&pos) {
		if p.Notation == notation {
			return i, p.Result
		}
	}
	t.Fatalf("no play %s", notation)
	return 0, pos
}

func TestOrient(t *testing.T) {
	pos := opening(3, 1)
	for _, truth := range []View{seat, {HomeRight: true, Player1Light: true}, {Player1Bottom: true}, {}} {
		r := seeing(pos.Board, truth, 12)
		clicked := View{HomeRight: truth.HomeRight, Player1Light: truth.Player1Light}
		if got, ok, err := Orient(pos.Board, r, clicked); err != nil || !ok || got != truth {
			t.Errorf("%+v: got %+v %v %v", truth, got, ok, err)
		}
		clicked.HomeRight = !clicked.HomeRight
		if got, ok, _ := Orient(pos.Board, r, clicked); ok {
			t.Errorf("%+v: corners clicked in a mirrored order accepted as %+v", truth, got)
		}
	}
	_, other := after(t, pos, "8/5 6/5")
	if _, ok, _ := Orient(other.Board, seeing(pos.Board, seat, 12), seat); ok {
		t.Error("a board the picture does not show is accepted")
	}
	var even domain.Board
	for i := range even.Points {
		even.Points[i].Color = domain.None
	}
	for _, p := range []int{6, 7} {
		even.Points[p], even.Points[25-p] = domain.Point{Checkers: 3, Color: domain.Black}, domain.Point{Checkers: 3, Color: domain.White}
	}
	if _, ok, _ := Orient(even, seeing(even, seat, 12), seat); ok {
		t.Error("a board that reads the same mirrored names a side")
	}
}

func TestDiscriminate(t *testing.T) {
	pos := opening(3, 1)
	made, afterMade := after(t, pos, "8/5 6/5")
	other, afterOther := after(t, pos, "24/23 13/10")
	reply := afterMade
	reply.Dice, reply.PlayerOnRoll = [2]int{4, 2}, domain.White
	_, replied := after(t, reply, "8/4 6/4")
	half := pos.Board
	half, _ = moveChecker(half, domain.Black, domain.CheckerStep{From: 8, To: 5})
	far := pos.Board
	far.Points[24], far.Points[2] = domain.Point{Color: domain.None}, domain.Point{Checkers: 2, Color: domain.Black}
	far.Points[13], far.Points[3] = domain.Point{Color: domain.None}, domain.Point{Checkers: 5, Color: domain.Black}
	shifted := afterMade.Board
	shifted.Points[19], shifted.Points[20] = shifted.Points[20], shifted.Points[19]
	shifted.Points[17], shifted.Points[15] = shifted.Points[15], shifted.Points[17]

	// Nearly as well the answer to 8/5 6/5 as another play with the opponent's checkers astray.
	betweenAt, between := after(t, pos, "8/5 5/4")
	_, wide := after(t, reply, "24/22 13/9")
	for _, p := range []int{1, 3, 12, 16} {
		between.Board.Points[p] = wide.Board.Points[p]
	}
	see := func(b domain.Board) Reading { return seeing(b, seat, 12) }
	// One band read as what no board of this roll has there.
	worn := func(b domain.Board) Reading {
		b.Points[5] = domain.Point{Checkers: 5, Color: domain.White}
		return see(b)
	}
	trial, tried := after(t, pos, "24/23 6/3")
	answerToTrial := tried
	answerToTrial.Dice, answerToTrial.PlayerOnRoll = [2]int{4, 2}, domain.White
	_, headOnTrial := after(t, answerToTrial, "8/4 6/4")
	answerToTrial.Dice = [2]int{3, 1}
	_, otherHead := after(t, answerToTrial, "8/5 6/5")
	// worn, where the board of the tried play differs from it.
	wornTrial := func(b domain.Board) Reading {
		b.Points[10] = domain.Point{Checkers: 5, Color: domain.White}
		return see(b)
	}
	// The tried play leads its answer by less than a play must lead its rivals.
	hardlyAhead := seeing(tried.Board, seat, 12)
	for _, p := range []int{4, 6, 8} {
		band := seat.bandOf(25 - p)
		pt := headOnTrial.Board.Points[25-p]
		at := band * colors * counts
		if pt.Checkers > 0 {
			at += (1+seat.colorOf(pt.Color))*counts + pt.Checkers
		}
		hardlyAhead.Points[at] = -1
	}
	// One checker of the tried play is back in hand, and one of the opponent's is misread.
	lifted, _ := moveChecker(pos.Board, domain.Black, domain.CheckerStep{From: 24, To: 23})
	lifted, _ = moveChecker(lifted, domain.White, domain.CheckerStep{From: 12, To: 15})
	lost := Reading{NotFound: true}
	for name, c := range map[string]struct {
		readings []Reading
		want     Verdict
	}{
		"the play at rest":                          {[]Reading{see(afterMade.Board)}, Verdict{Index: made, State: Sure}},
		"no picture":                                {nil, Verdict{Index: -1, State: Check, Reason: ReasonNoPlay}},
		"not played yet":                            {[]Reading{see(pos.Board)}, Verdict{Index: -1, State: Check, Reason: ReasonNoPlay}},
		"half made":                                 {[]Reading{see(half)}, Verdict{Index: -1, State: Check, Reason: ReasonNoPlay}},
		"half made, read faintly":                   {[]Reading{seeing(half, seat, 8)}, Verdict{Index: -1, State: Check, Reason: ReasonNoPlay}},
		"no legal play looks like it":               {[]Reading{see(far)}, Verdict{Index: -1, State: Check, Reason: ReasonNoPlay}},
		"the rest of the board is elsewhere":        {[]Reading{see(shifted)}, Verdict{Index: -1, State: Check, Reason: ReasonNoPlay}},
		"tried, then another":                       {[]Reading{see(afterOther.Board), see(pos.Board), see(afterMade.Board)}, Verdict{Index: made, State: Sure}},
		"tried, then taken back":                    {[]Reading{see(afterMade.Board), see(pos.Board)}, Verdict{Index: -1, State: Check, Reason: ReasonNoPlay}},
		"the board changes into nothing":            {[]Reading{see(afterOther.Board), see(far)}, Verdict{Index: other, State: Check, Reason: ReasonUnsettled}},
		"half made after a play":                    {[]Reading{see(afterOther.Board), see(half)}, Verdict{Index: other, State: Check, Reason: ReasonUnsettled}},
		"the opponent answers":                      {[]Reading{see(afterMade.Board), see(replied.Board), see(replied.Board), see(afterOther.Board)}, Verdict{Index: made, State: Sure, Answered: true}},
		"answered once, then the game goes on":      {[]Reading{see(afterMade.Board), see(replied.Board), see(far)}, Verdict{Index: made, State: Sure}},
		"answered, a hand, then answered":           {[]Reading{see(afterMade.Board), see(replied.Board), see(far), see(replied.Board)}, Verdict{Index: made, State: Sure, Answered: true}},
		"a head on the trial play, then another":    {[]Reading{see(tried.Board), see(headOnTrial.Board), see(afterMade.Board)}, Verdict{Index: made, State: Sure}},
		"a head on the trial play, which stays":     {[]Reading{see(tried.Board), see(headOnTrial.Board), see(tried.Board)}, Verdict{Index: trial, State: Sure}},
		"a head on the trial play, then taken back": {[]Reading{see(tried.Board), see(headOnTrial.Board), see(pos.Board)}, Verdict{Index: -1, State: Check, Reason: ReasonNoPlay}},
		"a head on the trial play, another unseen":  {[]Reading{see(tried.Board), see(headOnTrial.Board), see(replied.Board), see(replied.Board)}, Verdict{Index: trial, State: Check, Reason: ReasonUnsettled}},
		"a head, then another play read faintly":    {[]Reading{see(tried.Board), see(headOnTrial.Board), worn(afterOther.Board), worn(afterOther.Board)}, Verdict{Index: other, State: Sure}},
		"two heads unlike, then another play":       {[]Reading{see(tried.Board), see(headOnTrial.Board), see(otherHead.Board), see(afterMade.Board), see(afterMade.Board)}, Verdict{Index: made, State: Sure}},
		"two heads unlike, the second one stays":    {[]Reading{see(tried.Board), see(headOnTrial.Board), see(otherHead.Board), see(otherHead.Board)}, Verdict{Index: trial, State: Sure, Answered: true}},
		"a head twice, the play clear in between":   {[]Reading{see(tried.Board), see(headOnTrial.Board), see(tried.Board), see(headOnTrial.Board)}, Verdict{Index: trial, State: Sure}},
		"answered, the play hardly ahead, answered": {[]Reading{see(tried.Board), see(headOnTrial.Board), hardlyAhead, see(headOnTrial.Board)}, Verdict{Index: trial, State: Sure, Answered: true}},
		"answered, the play read loosely, answered": {[]Reading{see(tried.Board), see(headOnTrial.Board), wornTrial(tried.Board), see(headOnTrial.Board)}, Verdict{Index: trial, State: Sure, Answered: true}},
		"a hand, then the answer seen once":         {[]Reading{see(tried.Board), see(far), see(headOnTrial.Board)}, Verdict{Index: trial, State: Sure}},
		"two heads unlike, a hand after each":       {[]Reading{see(tried.Board), see(headOnTrial.Board), see(far), see(otherHead.Board), see(far)}, Verdict{Index: trial, State: Sure}},
		"board not found after the play":            {[]Reading{see(tried.Board), lost}, Verdict{Index: trial, State: Check, Reason: ReasonNotFound}},
		"board not found before any play":           {[]Reading{lost, see(tried.Board)}, Verdict{Index: trial, State: Sure}},
		"board not found, then the play again":      {[]Reading{see(tried.Board), lost, see(tried.Board)}, Verdict{Index: trial, State: Sure}},
		"board not found, then the answer":          {[]Reading{see(tried.Board), lost, see(headOnTrial.Board)}, Verdict{Index: trial, State: Sure}},
		"a head, board not found, then a hand":      {[]Reading{see(tried.Board), see(headOnTrial.Board), lost, see(far)}, Verdict{Index: trial, State: Check, Reason: ReasonUnsettled}},
		"a head, board not found, a hand, a head":   {[]Reading{see(tried.Board), see(headOnTrial.Board), lost, see(far), see(headOnTrial.Board)}, Verdict{Index: trial, State: Sure}},
		"a head, a hand, board not found, a head":   {[]Reading{see(tried.Board), see(headOnTrial.Board), see(far), lost, see(headOnTrial.Board)}, Verdict{Index: trial, State: Sure}},
		"hardly told apart, board not found":        {[]Reading{seeing(afterMade.Board, seat, 1), lost}, Verdict{Index: made, State: Check, Reason: ReasonClose}},
		"taken back half way looks like an answer":  {[]Reading{see(tried.Board), seeing(lifted, seat, 4)}, Verdict{Index: trial, State: Check, Reason: ReasonUnsettled}},
		"an answer hardly told apart from the play": {[]Reading{see(afterMade.Board), seeing(replied.Board, seat, 1.9)}, Verdict{Index: made, State: Check, Reason: ReasonClose}},
		"another play, or the answer to this one":   {[]Reading{see(afterMade.Board), seeing(between.Board, seat, 4)}, Verdict{Index: made, State: Check, Reason: ReasonUnsettled}},
		"an answer read loosely":                    {[]Reading{see(afterMade.Board), worn(replied.Board)}, Verdict{Index: made, State: Check, Reason: ReasonUnsettled}},
		"a hand, then the opponent's answer":        {[]Reading{see(afterMade.Board), see(far), see(replied.Board), see(replied.Board)}, Verdict{Index: made, State: Sure, Answered: true}},
		"hardly told apart, a hand, then an answer": {[]Reading{seeing(afterMade.Board, seat, 1), see(far), see(replied.Board), see(replied.Board)}, Verdict{Index: made, State: Check, Reason: ReasonUnsettled, Answered: true}},
		"hardly told apart, then another play":      {[]Reading{seeing(afterMade.Board, seat, 1), seeing(between.Board, seat, 4)}, Verdict{Index: betweenAt, State: Sure}},
		"hardly told apart from another play":       {[]Reading{seeing(afterMade.Board, seat, 1)}, Verdict{Index: made, State: Check, Reason: ReasonClose}},
	} {
		got, err := Discriminate(pos, c.readings, seat)
		if err != nil || got != c.want {
			t.Errorf("%s: got %+v, %v, want %+v", name, got, err, c.want)
		}
	}
	if _, err := Discriminate(pos, []Reading{{}}, seat); err == nil {
		t.Error("an empty reading is read")
	}
}

// boardWith holds the checkers given by point, the bar of White being 0.
func boardWith(black, white map[int]int) domain.Board {
	var b domain.Board
	for i := range b.Points {
		b.Points[i].Color = domain.None
	}
	for p, n := range black {
		b.Points[p] = domain.Point{Checkers: n, Color: domain.Black}
	}
	for p, n := range white {
		b.Points[p] = domain.Point{Checkers: n, Color: domain.White}
	}
	b.Bearoff = [2]int{15, 15}
	for _, pt := range b.Points {
		if pt.Checkers > 0 {
			b.Bearoff[pt.Color] -= pt.Checkers
		}
	}
	return b
}

// An opponent who cannot play any roll leaves the board to the same player, whose
// next play must not read as another play of this roll. One who may enter keeps
// the turn: what is not his play does not confirm the one before.
func TestDiscriminate_OpponentOnTheBar(t *testing.T) {
	onBar := map[int]int{0: 2, 19: 4, 20: 3, 21: 3, 22: 3}
	for name, c := range map[string]struct {
		board       domain.Board
		play, next  string
		roll        [2]int
		once, twice Verdict
	}{
		"shut out": {
			boardWith(map[int]int{1: 2, 2: 2, 3: 2, 4: 2, 5: 2, 6: 3, 8: 1}, onBar), "8/3 3/off", "6/1 6/3", [2]int{5, 3},
			Verdict{State: Sure}, Verdict{State: Sure, Answered: true},
		},
		"one point open": {
			boardWith(map[int]int{1: 2, 2: 2, 3: 2, 4: 2, 6: 4, 13: 3}, onBar), "13/8 13/10", "8/2 6/1", [2]int{6, 5},
			Verdict{State: Check, Reason: ReasonUnsettled}, Verdict{State: Check, Reason: ReasonUnsettled},
		},
	} {
		pos := domain.Position{Board: c.board, Dice: [2]int{5, 3}, PlayerOnRoll: domain.Black, DecisionType: domain.CheckerAction}
		at, played := after(t, pos, c.play)
		c.once.Index, c.twice.Index = at, at
		next := played
		next.Dice, next.PlayerOnRoll = c.roll, domain.Black
		_, gone := after(t, next, c.next)
		first, then := seeing(played.Board, seat, 12), seeing(gone.Board, seat, 12)
		if got, err := Discriminate(pos, []Reading{first, then}, seat); err != nil || got != c.once {
			t.Errorf("%s: got %+v, %v, want %+v", name, got, err, c.once)
		}
		if got, err := Discriminate(pos, []Reading{first, then, then}, seat); err != nil || got != c.twice {
			t.Errorf("%s, seen twice: got %+v, %v, want %+v", name, got, err, c.twice)
		}
	}
}

// The known board orients the reading of the next one, and a calibration it
// contradicts reads nothing.
func TestReadPlay(t *testing.T) {
	pos := opening(3, 1)
	made, afterMade := after(t, pos, "8/5 6/5")
	upside := View{HomeRight: true, Player1Light: true}
	known := seeing(pos.Board, upside, 12)
	req := PlayRequest{Position: pos, View: seat, Known: &known, Readings: []Reading{seeing(afterMade.Board, upside, 12)}}
	if got, err := ReadPlay(req); err != nil || !got.Oriented || got.View != upside || got.Verdict.Index != made || got.Verdict.State != Sure {
		t.Errorf("got %+v, %v", got, err)
	}
	req.View.HomeRight = false
	if got, err := ReadPlay(req); err != nil || got.Oriented || got.Verdict.Index != -1 {
		t.Errorf("a mirrored calibration: got %+v, %v", got, err)
	}
}
