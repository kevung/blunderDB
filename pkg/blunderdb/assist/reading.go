package assist

import (
	"errors"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
)

const (
	bands      = 24
	colors     = 3 // empty, dark, light
	counts     = 16
	barCounts  = 5
	pointsSize = bands * colors * counts
	barSize    = 2 * barCounts
)

// minSeen is the share of a band the picture must cover for it to say anything.
const minSeen = 0.5

// Reading is the checker reader's answer on one picture of the board at rest:
// natural log-probabilities.
type Reading struct {
	// MS is the instant of the picture in the video.
	MS int64 `json:"ms"`
	// Points holds, for each of the 24 bands, 3 colours by 16 counts. Bands run
	// along the top row then the bottom row, left to right, the bottom player's
	// side being down.
	Points []float32 `json:"points"`
	// Bar holds, for the dark then the light checkers, the counts 0 to 4.
	Bar []float32 `json:"bar"`
	// Seen is the share of each band the picture covers.
	Seen []float32 `json:"seen"`
	// NotFound: nothing could be read at MS, the board not being found there. The
	// rest is then empty.
	NotFound bool `json:"notFound,omitempty"`
}

// View says how the reading's bands and colours map to the board.
type View struct {
	// HomeRight: the bottom player bears off on the right of the picture.
	HomeRight bool `json:"homeRight"`
	// Player1Bottom: player 1 sits on the bottom side.
	Player1Bottom bool `json:"player1Bottom"`
	// Player1Light: player 1 has the light checkers.
	Player1Light bool `json:"player1Light"`
}

// ErrBadReading reports a reading that is not 24 bands and a bar.
var ErrBadReading = errors.New("assist: a reading holds 24 bands of 48 values, a bar of 10 and 24 shares")

func (r Reading) check() error {
	if len(r.Points) != pointsSize || len(r.Bar) != barSize || len(r.Seen) != bands {
		return ErrBadReading
	}
	return nil
}

// bandOf is the band that shows point i of player 1's numbering.
func (v View) bandOf(i int) int {
	p := i
	if !v.Player1Bottom {
		p = 25 - i
	}
	column := 12 - p
	if p > 12 {
		column = p - 13
	}
	if !v.HomeRight {
		column = 11 - column
	}
	if p <= 12 {
		return 12 + column
	}
	return column
}

// colorOf is the reader's colour of a side's checkers: 0 dark, 1 light.
func (v View) colorOf(side int) int {
	if (side == domain.Black) == v.Player1Light {
		return 1
	}
	return 0
}

// score is the log-likelihood of board under the reading; bands out of the
// picture say nothing.
func (r Reading) score(b *domain.Board, v View) float64 {
	sum := 0.0
	for i := 1; i <= bands; i++ {
		band := v.bandOf(i)
		if r.Seen[band] < minSeen {
			continue
		}
		at := band * colors * counts
		if pt := b.Points[i]; pt.Checkers > 0 {
			at += (1+v.colorOf(pt.Color))*counts + min(pt.Checkers, counts-1)
		}
		sum += float64(r.Points[at])
	}
	return sum + r.barScore(b, v, domain.Black, 25) + r.barScore(b, v, domain.White, 0)
}

func (r Reading) barScore(b *domain.Board, v View, side, slot int) float64 {
	return float64(r.Bar[v.colorOf(side)*barCounts+min(b.Points[slot].Checkers, barCounts-1)])
}

// ceiling is the best score any arrangement of checkers could reach: how far a
// board falls below it says how badly the picture contradicts that board.
func (r Reading) ceiling() float64 {
	sum := 0.0
	for band := range bands {
		if r.Seen[band] >= minSeen {
			sum += highest(r.Points[band*colors*counts : (band+1)*colors*counts])
		}
	}
	return sum + highest(r.Bar[:barCounts]) + highest(r.Bar[barCounts:])
}

func highest[F float32 | float64](values []F) float64 {
	top := values[0]
	for _, v := range values[1:] {
		top = max(top, v)
	}
	return float64(top)
}
