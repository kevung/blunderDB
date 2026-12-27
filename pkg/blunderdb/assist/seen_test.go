package assist

import (
	"context"
	"errors"
	"math"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
)

// torn is a picture that shows b, hesitating with a wherever the two differ.
func torn(v View, a, b board) *Reading {
	r := &Reading{Points: make([]float32, pointsSize), Bar: make([]float32, barSize), Seen: make([]float32, bands)}
	cell := func(point int, b *board) int {
		n := int(b[point])
		switch {
		case n < 0:
			return v.bandOf(point)*colors*counts + (1+v.colorOf(domain.Black))*counts - n
		case n > 0:
			return v.bandOf(point)*colors*counts + (1+v.colorOf(domain.White))*counts + n
		}
		return v.bandOf(point) * colors * counts
	}
	for i := range r.Points {
		r.Points[i] = -12
	}
	for i := range r.Bar {
		r.Bar[i] = -12
	}
	r.Bar[0], r.Bar[barCounts] = -0.01, -0.01
	for point := 1; point <= bands; point++ {
		r.Seen[point-1] = 1
		if a[point] != b[point] {
			r.Points[cell(point, &a)] = -0.75
		}
		r.Points[cell(point, &b)] = -0.65
	}
	return r
}

// The pictures lean towards a blunder, the prior towards the book play: the decoder
// takes the latter and says what it saw.
func TestDecode_SaysWhatThePicturesAlonePrefer(t *testing.T) {
	const roll = 2 // 3-1
	best, blunder := openingBoard, openingBoard
	best[8], best[6], best[5] = -2, -4, -2 // 8/5 6/5
	// 13/10 6/5.
	blunder[13], blunder[10], blunder[6], blunder[5] = -4, -1, -4, -1
	v := View{HomeRight: true, Player1Bottom: true}
	events := make([]Event, 2)
	for i := range events {
		events[i].Frames, events[i].Peaks = []int{0}, [2][]int{{0}, {0}}
		for die, face := range rolls[roll] {
			for f := range events[i].LogP[die] {
				events[i].LogP[die][f] = -12
			}
			events[i].LogP[die][face-1] = -0.01
		}
	}
	cache := &DiceCache{MS: []int64{0}, found: make([]float32, 3*peaks), logp: make([]float32, classes*peaks)}
	for _, prior := range []bool{true, false} {
		weighed, err := newDecoder(context.Background(), cache, events, []*Reading{torn(v, openingBoard, openingBoard), torn(v, best, blunder)}, v, counted, newPlayCache(), prior, sideBySide)
		if err != nil {
			t.Fatal(err)
		}
		d := &Decoder{events, weighed}
		var got []Play
		if err := d.Decode(context.Background(), Anchor{Board: openingBoard.domain(), Side: domain.Black, NewGame: true}, func(p []Play) bool { got = append(got, p...); return true }); err != nil {
			t.Fatal(err)
		}
		if len(got) == 0 || got[0].Dice != rolls[roll] {
			t.Fatalf("prior %v: %+v", prior, got)
		}
		p := got[0]
		if !prior {
			if packed(p.After) != blunder || p.Seen != nil {
				t.Errorf("without a prior: %+v", p)
			}
			continue
		}
		if packed(p.After) != best || p.Seen == nil || packed(p.Seen.Result.Board) != blunder || p.SeenDice != p.Dice {
			t.Errorf("with the prior: %v, seen %+v", p.Steps, p.Seen)
		}
	}
}

// tornRoll is an event that shows a, hesitating with b; their first die is the same.
func tornRoll(t0, t1 int64, a, b int) Event {
	e := sureEvent(t0, t1, a)
	e.LogP[1][rolls[a][1]-1], e.LogP[1][rolls[b][1]-1] = -0.9, -0.55
	return e
}

// The dice and the pictures lean towards a blunder of another roll, the prior towards
// the book play: no such play is ever sure, however sure the map, and the roll seen is
// told with its play.
func TestDecode_SaysWhichRollThePicturesAlonePrefer(t *testing.T) {
	const twos, sixTwo = 6, 10
	if rolls[twos] != [2]int{2, 2} || rolls[sixTwo] != [2]int{2, 6} {
		t.Fatalf("rolls %v and %v", rolls[twos], rolls[sixTwo])
	}
	start := openingBoard
	start[8], start[6], start[5] = -2, -4, -2 // 8/5 6/5
	book, blunder := start, start
	book[24], book[18], book[13], book[11] = -1, -1, -4, -1           // 24/18 13/11
	blunder[13], blunder[11], blunder[6], blunder[4] = -4, -1, -1, -3 // 13/11 6/4(3)
	events := []Event{tornRoll(10000, 13000, sixTwo, twos), sureEvent(20000, 23000, 2)}
	cache := &DiceCache{MS: []int64{0}, found: make([]float32, 3*peaks), logp: make([]float32, classes*peaks)}
	fittedOnPrior(t)
	fitted.Threshold = 1
	for _, prior := range []bool{true, false} {
		rests := []*Reading{torn(fromBelow, start, start), torn(fromBelow, book, blunder)}
		weighed, err := newDecoder(context.Background(), cache, events, rests, fromBelow, counted, newPlayCache(), prior, sideBySide)
		if err != nil {
			t.Fatal(err)
		}
		var got []Play
		if err := (&Decoder{events, weighed}).Decode(context.Background(), Anchor{Board: start.domain(), Side: domain.Black, NewGame: true}, func(p []Play) bool { got = append(got, p...); return true }); err != nil {
			t.Fatal(err)
		}
		if len(got) == 0 {
			t.Fatalf("prior %v: no play; dice %v", prior, weighed.dice[0])
		}
		p := got[0]
		if !prior {
			if packed(p.After) != blunder || p.Dice != rolls[twos] || p.Seen != nil {
				t.Errorf("without a prior: %+v", p)
			}
			continue
		}
		if packed(p.After) != book || p.Dice != rolls[sixTwo] {
			t.Fatalf("with the prior: %v %v", p.Dice, p.Steps)
		}
		if p.Doubt != Check {
			t.Errorf("a roll the prior changed is %s", p.Doubt)
		}
		if p.Seen == nil || p.SeenDice != rolls[twos] || packed(p.Seen.Result.Board) != blunder || p.Seen.Notation != "13/11 6/4(3)" {
			t.Errorf("seen %v %+v", p.SeenDice, p.Seen)
		}
	}
}

// Two rolls may leave the same board, one of them only by a blunder. The prior then
// chooses the roll and moves no checker: the board says nothing of it, the play does.
func TestDecode_SaysWhichRollLeavesTheBoardThePicturesPrefer(t *testing.T) {
	const fiveOne, sixOne = 4, 5
	if rolls[fiveOne] != [2]int{1, 5} || rolls[sixOne] != [2]int{1, 6} {
		t.Fatalf("rolls %v and %v", rolls[fiveOne], rolls[sixOne])
	}
	var start board
	start[6], start[1], start[blackOff] = -1, -1, 13
	start[24], start[whiteOff] = 2, 13
	left := start // one checker off: all 5-1 can do, and a blunder with 6-1, which wins
	left[6], left[blackOff] = 0, 14
	events := []Event{tornRoll(10000, 13000, fiveOne, sixOne), sureEvent(20000, 23000, 2)}
	cache := &DiceCache{MS: []int64{0}, found: make([]float32, 3*peaks), logp: make([]float32, classes*peaks)}
	rests := []*Reading{torn(fromBelow, start, start), torn(fromBelow, left, left)}
	d, err := newDecoder(context.Background(), cache, events, rests, fromBelow, counted, newPlayCache(), true, sideBySide)
	if err != nil {
		t.Fatal(err)
	}
	defer func(m doubtModel) { fitted = m }(fitted)
	fitted.Threshold = 1
	var first *judged
	if err := d.settle(context.Background(), 0, []*hypothesis{startAt(0, start, player1)}, true, func(steps []judged) bool {
		first = &steps[0]
		return false
	}); err != nil {
		t.Fatal(err)
	}
	if first == nil || first.step.board != left || first.step.roll != fiveOne {
		t.Fatalf("with the prior: %+v", first)
	}
	if seen, roll, other := d.seenAlone(&first.at, first.step, first.next); !other || roll != sixOne || seen != left {
		t.Errorf("the pictures prefer %v, roll %d, %v", other, roll, seen)
	}
	p := (&Decoder{events, d}).play(first)
	if p.Doubt != Check || !p.Changed || p.Seen == nil || p.SeenDice != rolls[sixOne] || packed(p.Seen.Result.Board) != left {
		t.Errorf("%s, seen %v %+v", p.Doubt, p.SeenDice, p.Seen)
	}
}

// The prior makes a hesitant last roll no roll at all, where the pictures alone would
// have played it: the play before is the only one left to say so.
func TestDecode_ARollLeftOutAtTheEndIsToldByTheLastPlay(t *testing.T) {
	const threeOne, fourTwo, sixTwo = 2, 8, 10
	if rolls[threeOne] != [2]int{1, 3} || rolls[fourTwo] != [2]int{2, 4} || rolls[sixTwo] != [2]int{2, 6} {
		t.Fatalf("rolls %v, %v and %v", rolls[threeOne], rolls[fourTwo], rolls[sixTwo])
	}
	book := openingBoard
	book[8], book[6], book[5] = -2, -4, -2 // 8/5 6/5
	events := []Event{sureEvent(10000, 13000, threeOne), tornRoll(20000, 23000, fourTwo, sixTwo)}
	cache := &DiceCache{MS: []int64{0}, found: make([]float32, 3*peaks), logp: make([]float32, classes*peaks)}
	rests := []*Reading{torn(fromBelow, openingBoard, openingBoard), torn(fromBelow, book, book)}
	for _, prior := range []bool{true, false} {
		d, err := newDecoder(context.Background(), cache, events, rests, fromBelow, counted, newPlayCache(), prior, sideBySide)
		if err != nil {
			t.Fatal(err)
		}
		var got []Play
		if err := (&Decoder{events, d}).Decode(context.Background(), Anchor{Board: openingBoard.domain(), Side: domain.Black, NewGame: true}, func(p []Play) bool { got = append(got, p...); return true }); err != nil {
			t.Fatal(err)
		}
		if want := map[bool]int{true: 1, false: 2}[prior]; len(got) != want {
			t.Fatalf("prior %v: %d plays, want %d", prior, len(got), want)
		}
		if got[0].Changed != prior || got[0].Seen != nil || prior && got[0].Doubt != Check {
			t.Errorf("prior %v: %+v", prior, got[0])
		}
	}
}

// A board out of the decoder's tables is refused; were one to get through, the panic
// reaches the caller, not the goroutine of a worker that nobody recovers.
func TestDecode_ABadBoardStaysWithItsCaller(t *testing.T) {
	d := doubtfulMatch(2)
	bad := openingBoard
	bad[10], bad[6] = -15, 5
	if err := (&Decoder{make([]Event, 2), d}).Decode(context.Background(), Anchor{Board: bad.domain(), Side: domain.Black}, nil); !errors.Is(err, ErrBadBoard) {
		t.Errorf("got %v", err)
	}
	d.each = func(ctx context.Context, n int, unit func(int)) error {
		return sideBySide(ctx, n, func(int) { unit(n) })
	}
	defer func() {
		if recover() == nil {
			t.Error("the panic of a unit was lost")
		}
	}()
	_ = d.run(context.Background(), 0, []*hypothesis{startAt(0, openingBoard, player1)}, false, func([]*node) bool { return true })
}

// The prior leaves a roll out just before the board is set up again, and no play comes
// after to tell it: the one before does.
func TestDecode_ARollLeftOutBeforeALastNewGameIsTold(t *testing.T) {
	const threeOne, fourTwo, sixTwo = 2, 8, 10
	book := openingBoard
	book[8], book[6], book[5] = -2, -4, -2 // 8/5 6/5
	blur := sureEvent(30000, 33000, threeOne)
	for die := range blur.LogP {
		for f := range blur.LogP[die] {
			blur.LogP[die][f] = float32(math.Log(1. / 6))
		}
	}
	events := []Event{sureEvent(10000, 13000, threeOne), tornRoll(20000, 23000, fourTwo, sixTwo), blur}
	cache := &DiceCache{MS: []int64{0}, found: make([]float32, 3*peaks), logp: make([]float32, classes*peaks)}
	rests := []*Reading{torn(fromBelow, openingBoard, openingBoard), torn(fromBelow, book, book), torn(fromBelow, openingBoard, openingBoard)}
	weighed, err := newDecoder(context.Background(), cache, events, rests, fromBelow, counted, newPlayCache(), true, sideBySide)
	if err != nil {
		t.Fatal(err)
	}
	var got []Play
	if err := (&Decoder{events, weighed}).Decode(context.Background(), Anchor{Board: openingBoard.domain(), Side: domain.Black, NewGame: true}, func(p []Play) bool { got = append(got, p...); return true }); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[1].Kind != PlayNewGame || !got[0].Changed || got[0].Doubt == Sure {
		t.Errorf("%+v", got)
	}
}
