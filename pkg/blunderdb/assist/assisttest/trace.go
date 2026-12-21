// Package assisttest draws the trace of a video nobody filmed, for the tests of
// what reads one. It shows what it is told to, without a doubt.
package assisttest

import (
	"encoding/binary"
	"encoding/json"
	"math"

	"github.com/kevung/blunderdb/pkg/blunderdb/assist"
	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
)

const (
	// RollMS is how long the dice lie on the board.
	RollMS = 3000
	// EveryMS is the time from a roll to the next one, when nothing else is asked.
	EveryMS = 10000

	stepMS  = 250
	peaks   = 8
	classes = 7
	bands   = 24
	counts  = 16
	doubt   = -9
)

// Roll is a roll the video shows, and the board at rest before it.
type Roll struct {
	// MS is the instant the dice fall, a multiple of 250.
	MS     int64
	Dice   [2]int
	Before domain.Board
	// Leaning, when there is one, is the board the picture shows a little better than
	// Before: it hesitates wherever the two differ.
	Leaning *domain.Board
	// LeaningDice, when there are, are the faces the dice look a little more like.
	LeaningDice [2]int
}

// Trace is the JSON of the trace showing rolls, in order. Nothing is read of the
// video over unseen.
func Trace(rolls []Roll, unseen ...assist.Span) []byte {
	end := int64(EveryMS)
	if n := len(rolls); n > 0 {
		end = rolls[n-1].MS + 2*RollMS
	}
	var ms, heights, logp []byte
	next := 0
	for at := int64(0); at < end; at += stepMS {
		if hidden(at, unseen) {
			continue
		}
		for next < len(rolls) && at > rolls[next].MS+RollMS {
			next++
		}
		ms = binary.LittleEndian.AppendUint32(ms, uint32(at))
		for k := range peaks {
			x, y, height, face, other := 0., 0., 0., 7, 0
			if next < len(rolls) && at >= rolls[next].MS && k < 2 {
				// The dice never fall twice at the same place.
				x, y, height, face = float64(20+next*37%700+k*30), float64(20+next*61%400), 0.9, rolls[next].Dice[k]
				if other = rolls[next].LeaningDice[k]; other == face {
					other = 0
				}
			}
			heights = floats(heights, x, y, height)
			for c := 1; c <= classes; c++ {
				switch {
				case other == 0:
					logp = floats(logp, likely(c == face))
				case c == face:
					logp = floats(logp, -0.75)
				case c == other:
					logp = floats(logp, -0.65)
				default:
					logp = floats(logp, doubt)
				}
			}
		}
	}
	type rest struct {
		Previous *int64 `json:"previousEndMs"`
		Roll     int64  `json:"rollMs"`
		MS       int64  `json:"ms"`
		Points   []byte `json:"points"`
		Bar      []byte `json:"bar"`
		Seen     []byte `json:"seen"`
	}
	rests := []rest{}
	for i, r := range rolls {
		one := rest{Roll: r.MS, MS: r.MS - stepMS, Seen: floats(nil, whole[:]...)}
		one.Points, one.Bar = picture(r.Before, r.Leaning)
		if i > 0 {
			previous := rolls[i-1].MS + RollMS
			one.Previous = &previous
		}
		rests = append(rests, one)
	}
	out, err := json.Marshal(map[string]any{
		"version": assist.TraceVersion, "durationMs": end,
		"dice":  map[string]any{"radius": 8, "ms": ms, "peaks": heights, "logp": logp, "black": []int64{}},
		"view":  assist.View{HomeRight: true},
		"rests": rests,
	})
	if err != nil {
		panic(err)
	}
	return out
}

var whole = func() (out [bands]float64) {
	for i := range out {
		out[i] = 1
	}
	return out
}()

func hidden(at int64, spans []assist.Span) bool {
	for _, s := range spans {
		if at >= s.FromMS && at < s.ToMS {
			return true
		}
	}
	return false
}

func likely(yes bool) float64 {
	if yes {
		return -0.001
	}
	return doubt
}

// picture is b seen from player 1's side, who has the dark checkers and bears off
// on the right.
func picture(b domain.Board, leaning *domain.Board) (points, bar []byte) {
	for band := range bands {
		point := 13 + band
		if band >= 12 {
			point = 24 - band
		}
		cell := cellOf(b.Points[point])
		other := cell
		if leaning != nil {
			other = cellOf(leaning.Points[point])
		}
		for i := range 3 * counts {
			switch {
			case cell == other:
				points = floats(points, likely(i == cell))
			case i == cell:
				points = floats(points, -0.75)
			case i == other:
				points = floats(points, -0.65)
			default:
				points = floats(points, doubt)
			}
		}
	}
	for _, on := range [2]int{b.Points[domain.BlackBar].Checkers, b.Points[domain.WhiteBar].Checkers} {
		for n := range 5 {
			bar = floats(bar, likely(n == on))
		}
	}
	return points, bar
}

func cellOf(p domain.Point) int {
	if p.Checkers == 0 {
		return 0
	}
	return (1+p.Color)*counts + p.Checkers
}

func floats(out []byte, values ...float64) []byte {
	for _, v := range values {
		out = binary.LittleEndian.AppendUint32(out, math.Float32bits(float32(v)))
	}
	return out
}
