package structure

import (
	"math"
	"testing"
)

// drawLetter inks an X (two diagonals) or an O (an elliptic ring) of the
// given box and stroke into ink, w wide, at row y0.
func drawLetter(ink []bool, w, y0, lw, lh, stroke, c int) {
	cx, cy := float64(lw)/2, float64(lh)/2
	for y := 0; y < lh; y++ {
		for x := 0; x < lw; x++ {
			fx, fy := float64(x)+0.5, float64(y)+0.5
			on := false
			if c == letterO {
				r := math.Hypot((fx-cx)/cx, (fy-cy)/cy)
				on = r <= 1 && r >= 1-float64(stroke)/cx
			} else {
				// Distance to each diagonal of the box.
				a, b := float64(lh), float64(lw)
				d1 := math.Abs(a*fx-b*fy) / math.Hypot(a, b)
				d2 := math.Abs(a*fx+b*fy-a*b) / math.Hypot(a, b)
				on = d1 <= float64(stroke)/2 || d2 <= float64(stroke)/2
			}
			if on {
				ink[(y0+y)*w+x] = true
			}
		}
	}
}

func stackPiece(c, k, lw, lh int) letterPiece {
	ink := make([]bool, lw*lh*k)
	for i := 0; i < k; i++ {
		drawLetter(ink, lw, i*lh, lw, lh, 6, c)
	}
	return letterPiece{b: box{0, 0, lw, lh * k}, ink: ink}
}

func TestReadLetter(t *testing.T) {
	for _, c := range []int{letterX, letterO} {
		pc := stackPiece(c, 1, 34, 30)
		got, _, ok := pc.letterIn(0, 30)
		if !ok || got != c {
			t.Errorf("letter %d read as %d, %v", c, got, ok)
		}
	}
}

func TestCutLetterStack(t *testing.T) {
	aspects := [2]float64{30.0 / 34, 30.0 / 34}
	for _, c := range []int{letterX, letterO} {
		for k := 1; k <= 5; k++ {
			got, ok := stackPiece(c, k, 34, 30).cut(aspects)
			if !ok || len(got) != k {
				t.Fatalf("%d letters %d: read %v, %v", k, c, got, ok)
			}
			for _, g := range got {
				if g != c {
					t.Fatalf("%d letters %d: read %v", k, c, got)
				}
			}
		}
	}
	// A piece of no whole number of letters is not read.
	pc := stackPiece(letterO, 2, 34, 30)
	pc.b.y1 -= 22
	pc.ink = pc.ink[:34*pc.b.h()]
	if got, ok := pc.cut(aspects); ok {
		t.Fatalf("a letter and a quarter read as %v", got)
	}
}

// A document that draws no filled checker and letters stacked from its
// points' bases is read as letters, each its own class, and a column whose
// letters are not read is named.
func TestReadLetterDocument(t *testing.T) {
	var rds []*boardReading
	for i := 0; i < letterLeast+1; i++ {
		rd := &boardReading{inkGrey: 0.1}
		rd.cols = make([]column, 24)
		for j := range rd.cols {
			rd.cols[j].discs = []disc{{mean: 0.8}, {mean: 0.9}}
		}
		l := &letterReading{}
		l.cols[0] = &letterRun{pieces: []letterPiece{stackPiece(letterX, 2, 34, 30)}}
		l.cols[5] = &letterRun{pieces: []letterPiece{stackPiece(letterO, 1, 34, 30), stackPiece(letterO, 2, 34, 30)}}
		l.cols[12] = &letterRun{pieces: []letterPiece{stackPiece(letterO, 1, 34, 30)}}
		l.cols[13] = &letterRun{pieces: []letterPiece{stackPiece(letterX, 1, 34, 30)}}
		l.cols[20] = &letterRun{pieces: []letterPiece{{b: box{0, 0, 34, 12}, ink: make([]bool, 34*12)}}}
		rd.letters = l
		rds = append(rds, rd)
	}
	if !readLetterDocument(rds) {
		t.Fatal("hollow document not read as letters")
	}
	rd := rds[0]
	if !rd.lettered || rd.letterless {
		t.Fatalf("lettered %v, letterless %v", rd.lettered, rd.letterless)
	}
	count := func(j int) (n int, grey float64) {
		for _, x := range rd.cols[j].discs {
			n++
			grey = x.mean
		}
		return
	}
	if n, g := count(0); n != 2 || g != letterGreyX {
		t.Errorf("column 0: %d discs of grey %v", n, g)
	}
	if n, g := count(5); n != 3 || g != letterGreyO {
		t.Errorf("column 5: %d discs of grey %v", n, g)
	}
	if len(rd.cols[20].discs) != 1 || !rd.cols[20].discs[0].unread {
		t.Errorf("column 20: %+v", rd.cols[20].discs)
	}
	cl := letterClasses()
	a := assembleWith(rd, cl, "BR")
	named := false
	for _, d := range a.doubts {
		named = named || d.kind == "letters unread" && d.j == 8
	}
	if !named {
		t.Errorf("unread letters not named: %+v", a.doubts)
	}
	// A document with filled checkers is left alone.
	filled := &boardReading{inkGrey: 0.1, cols: make([]column, 24)}
	filled.cols[0].discs = []disc{{mean: 0.1}, {mean: 0.9}}
	if readLetterDocument([]*boardReading{filled}) {
		t.Error("a document with filled checkers was read as letters")
	}
}
