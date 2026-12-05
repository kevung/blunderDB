package structure

import (
	"image"
	"image/draw"
	"strings"
	"testing"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// wordLines lays out lines of words, each line below the last.
func wordLines(lines ...[]string) []Word {
	var out []Word
	for l, ln := range lines {
		for i, x := range ln {
			out = append(out, Word{X0: float64(60 * i), X1: float64(60*i + 50), Y0: float64(20 * l), Y1: float64(20*l + 10), Text: x})
		}
	}
	return out
}

// TestPrintedRolls: a roll printed in the place of dice is a verb opening
// its line and the roll ending it, or a roll joined by a dash alone on its
// line; two figures run together alone are no roll, and a roll in the run
// of a sentence is prose.
func TestPrintedRolls(t *testing.T) {
	all := func(Word) bool { return true }
	cases := []struct {
		lines [][]string
		want  [2]int
		ok    bool
	}{
		{[][]string{{"Roll:", "6-3"}}, [2]int{6, 3}, true},
		{[][]string{{"6-3"}}, [2]int{6, 3}, true},
		{[][]string{{"To", "play", "63"}}, [2]int{6, 3}, true},
		{[][]string{{"Dice:", "41"}}, [2]int{4, 1}, true},
		{[][]string{{"Black", "to", "play", "53"}}, [2]int{5, 3}, true},
		{[][]string{{"63"}}, [2]int{}, false},
		{[][]string{{"if", "White", "rolls", "63", "he", "wins"}}, [2]int{}, false},
		{[][]string{{"the", "6-3", "roll"}}, [2]int{}, false},
		{[][]string{{"a", "cube", "after", "White"}, {"rolls", "15"}}, [2]int{}, false},
		{[][]string{{"Roll", "21", "for", "X"}}, [2]int{}, false},
	}
	for _, c := range cases {
		got := printedRolls(wordLines(c.lines...), all)
		switch {
		case !c.ok && len(got) > 0:
			t.Errorf("%v: printed roll %v read", c.lines, got)
		case c.ok && (len(got) != 1 || got[0].roll != c.want):
			t.Errorf("%v: %v, want %v", c.lines, got, c.want)
		}
	}
}

// startBoard is the starting position, the bottom player upper-case.
const startBoard = "-b----E-C---eE---c-e----B-"

// TestLegalCited: a move cited is judged on the position read: 13/7 8/7 is
// a 6-1 of the starting position, and so is its part 13/7; 13/7 10/7 is
// not (no checker on 10), nor a hit on no blot, nor four checkers moved
// from a point that holds two.
func TestLegalCited(t *testing.T) {
	cases := []struct {
		turn  int
		dice  [2]int
		move  string
		legal bool
	}{
		{1, [2]int{6, 1}, "13/7 8/7", true},
		{-1, [2]int{6, 1}, "13/7 8/7", true},
		{0, [2]int{6, 1}, "13/7 8/7", true},
		{1, [2]int{6, 3}, "13/7 10/7", false},
		{1, [2]int{6, 1}, "13/7", true},
		{1, [2]int{6, 1}, "13/7* 8/7", false},
		{1, [2]int{1, 1}, "24/23(4)", false},
		{1, [2]int{4, 4}, "13/9(2) 6/2(2)", true},
		{1, [2]int{6, 6}, "24/18(2) 13/7(2)", true},
	}
	for _, c := range cases {
		legal, known := legalCited(startBoard, c.turn, c.dice, c.move)
		if !known || legal != c.legal {
			t.Errorf("%s with %v (turn %d): legal %v known %v, want %v", c.move, c.dice, c.turn, legal, known, c.legal)
		}
	}
	if _, known := legalCited("", 1, [2]int{6, 1}, "13/7 8/7"); known {
		t.Error("a move judged with no board")
	}
}

// TestJudgeCited: an illegal move of the dice read is a named doubt and no
// confirmation; a legal one confirms; a move of other dice is kept as
// another roll cited.
func TestJudgeCited(t *testing.T) {
	var doubts []string
	add := func(field, _, format string, a ...any) { doubts = append(doubts, field) }
	if got := citations(wordLines([]string{"4/0", "3/0"}), func(Word) bool { return true }); len(got) != 1 || got[0].move != "4/off 3/off" {
		t.Errorf("bear-off to 0: %+v", got)
	}
	cs := []citation{{roll: [2]int{6, 1}, move: "13/7 8/7"}, {roll: [2]int{6, 3}, move: "13/7 10/7"}, {roll: [2]int{6, 1}}}
	got := judgeCited(cs, startBoard, 1, [2]int{6, 1}, add)
	if agree, _ := agreeing(got, [2]int{6, 1}); agree != 2 || len(doubts) != 0 {
		t.Errorf("legal 6-1: %d agree, doubts %v", agree, doubts)
	}
	got = judgeCited(cs, startBoard, 1, [2]int{6, 3}, add)
	if agree, _ := agreeing(got, [2]int{6, 3}); agree != 0 || len(doubts) != 1 || doubts[0] != "dice" {
		t.Errorf("illegal 6-3: %d agree, doubts %v", agree, doubts)
	}
}

// TestMoneySign: the money sign of a typeface the templates were not drawn
// from (the Go fonts) is read; its figures, an S, a cube's 8 and the half
// of a filled disc a crop cuts are not.
func TestMoneySign(t *testing.T) {
	half := box{0, 0, 18, 36}
	if moneySign(half, func(x, y int) bool { dx, dy := 18-x, 18-y; return dx*dx+dy*dy <= 18*18 }) {
		t.Error("half a filled disc read as a money sign")
	}
	for _, ttf := range [][]byte{goregular.TTF, gobold.TTF} {
		f, err := opentype.Parse(ttf)
		if err != nil {
			t.Fatal(err)
		}
		face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: 40, DPI: 72, Hinting: font.HintingNone})
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range "$0123456789S" {
			img := image.NewGray(image.Rect(0, 0, 80, 80))
			draw.Draw(img, img.Bounds(), image.White, image.Point{}, draw.Src)
			(&font.Drawer{Dst: img, Src: image.Black, Face: face, Dot: fixed.P(20, 55)}).DrawString(string(r))
			x0, y0, x1, y1 := inkBox(img)
			b := box{x0, y0, x1, y1}
			got := moneySign(b, func(x, y int) bool { return img.GrayAt(x0+x, y0+y).Y < 128 })
			if got != (r == '$') {
				t.Errorf("%q read as a money sign: %v", r, got)
			}
		}
	}
}

// TestPointInk: what the scan breaks off a point or a stack is told from a
// die drawn in the dice's band.
func TestPointInk(t *testing.T) {
	// A field 600 across its two halves of 300 (points of 50), 400 along.
	rd := &boardReading{field: [6]float64{0, 300, 350, 650, 0, 400}}
	for top := range 2 {
		for j := range 12 {
			rd.cols = append(rd.cols, column{top: top == 0, j: j})
		}
	}
	rd.cols[2].discs = make([]disc, 3) // top point j=2 holds three checkers
	mark := func(x0, x1, y0, y1 int) inkMark {
		m := inkMark{}
		for y := y0; y < y1; y++ {
			m.rows = append(m.rows, markRow{y, x0, x1})
		}
		return m
	}
	// Point j=1 of the top row is centred at 75: its tip, 30 long, ends at
	// 180, where the triangle is 14 wide.
	tip := inkMark{}
	for y := 150; y < 180; y++ {
		w := (200 - y) / 6
		tip.rows = append(tip.rows, markRow{y, 75 - w/2, 75 + w/2})
	}
	for _, c := range []struct {
		name string
		m    inkMark
		want bool
	}{
		{"a point's tip", tip, true},
		{"the figure in a stack's last checker", mark(118, 132, 130, 150), true},
		{"a die across mid-field", mark(55, 95, 180, 220), false},
		{"a die beside a stack", mark(110, 150, 175, 215), false},
	} {
		if got := rd.pointInk(c.m); got != c.want {
			t.Errorf("%s: pointInk %v, want %v", c.name, got, c.want)
		}
	}
}

// TestSyntheticDiceZone: in a document that draws its dice, a diagram with
// no die and a mark where the dice stand is a named doubt on the dice; a
// diagram with nothing there says no dice in silence, as before.
func TestSyntheticDiceZone(t *testing.T) {
	cases := []ctxOpts{
		{dice: [2]int{6, 3}, diceDark: true},
		{dice: [2]int{5, 2}, diceDark: true},
		{dice: [2]int{4, 1}, diceDark: true},
		{zoneMark: true},
		{},
		{dice: [2]int{3, 1}, diceDark: true},
	}
	ds, _ := contextBook(t, 9, cases)
	for i, d := range ds {
		why := doubtsOn(d)["dice"]
		zone := strings.Contains(why, "where the document draws its dice")
		if zone != cases[i].zoneMark {
			t.Errorf("diagram %d: dice-zone doubt %v, want %v; doubts %v", i+1, zone, cases[i].zoneMark, d.Doubts)
		}
	}
}

// inkBox is the box of an image's ink.
func inkBox(img *image.Gray) (x0, y0, x1, y1 int) {
	b := img.Bounds()
	x0, y0 = b.Dx(), b.Dy()
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			if img.GrayAt(x, y).Y < 128 {
				x0, y0, x1, y1 = min(x0, x), min(y0, y), max(x1, x+1), max(y1, y+1)
			}
		}
	}
	return
}
