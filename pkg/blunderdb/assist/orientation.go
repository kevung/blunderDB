package assist

import (
	"slices"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
)

// viewLead is the lead of the calibration's sense over its mirror, in natural
// log units like the thresholds of Discriminate.
const viewLead = 10

// startRests is how many pictures at rest, the closest to the opening position,
// vote for the side the checkers move round the board.
const startRests = 10

// Orient finds which side of the picture player 1 sits on, from a reading of a
// board the draft knows. ok is false when the board is not what the picture
// shows, or when it is seen the other way round: the corners were clicked in an
// order that mirrors the board.
func Orient(b domain.Board, r Reading, v View) (view View, ok bool, err error) {
	if err := r.check(); err != nil {
		return v, false, err
	}
	best := func(homeRight bool) (View, float64) {
		down, up := v, v
		down.HomeRight, up.HomeRight = homeRight, homeRight
		down.Player1Bottom, up.Player1Bottom = true, false
		d, u := r.score(&b, down), r.score(&b, up)
		if d >= u {
			return down, d
		}
		return up, u
	}
	view, score := best(v.HomeRight)
	_, mirrored := best(!v.HomeRight)
	return view, r.ceiling()-score <= fitGap && score-mirrored >= viewLead, nil
}

// StartView is what the openings of a whole match say of the View.
type StartView struct {
	View View
	// Gaps is, for each sense the board can be seen in, how many checkers the
	// pictures closest to an opening differ from it. The senses are named by the
	// corner of the dark side's ace point: bottom right, bottom left, top right,
	// top left.
	Gaps [4]int
}

// OrientFromStarts finds the View from pictures at rest alone, no board being
// known: the opening position shows up once a game and fits one sense only.
// Player 1's colour is taken from v, the calibration. ok is false without any
// picture, when two senses fit as well, or when the one that fits mirrors the
// calibration.
func OrientFromStarts(rests []Reading, v View) (start StartView, ok bool, err error) {
	opening := domain.InitializePosition().Board
	var senses [4]View
	for s := range senses {
		// The corner names the dark side's ace point, the View player 1's side.
		darkBottom := s&2 == 0
		senses[s] = View{HomeRight: s&1 == 0, Player1Bottom: darkBottom != v.Player1Light, Player1Light: v.Player1Light}
	}
	gaps := make([][4]int, len(rests))
	for i, r := range rests {
		if err := r.check(); err != nil {
			return StartView{View: v}, false, err
		}
		seen := r.likeliest()
		for s, view := range senses {
			gaps[i][s] = r.checkerGap(&opening, view, &seen)
		}
	}
	slices.SortStableFunc(gaps, func(a, b [4]int) int { return slices.Min(a[:]) - slices.Min(b[:]) })
	for _, g := range gaps[:min(startRests, len(gaps))] {
		for s := range g {
			start.Gaps[s] += g[s]
		}
	}
	// Without a picture every sense ties.
	least, tied := 0, false
	for s := 1; s < len(senses); s++ {
		switch {
		case start.Gaps[s] < start.Gaps[least]:
			least, tied = s, false
		case start.Gaps[s] == start.Gaps[least]:
			tied = true
		}
	}
	start.View = senses[least]
	return start, !tied && start.View.HomeRight == v.HomeRight, nil
}

// likeliest is the checkers of each colour, dark then light, on each band.
func (r Reading) likeliest() (seen [bands][2]int) {
	for band := range seen {
		cells := r.Points[band*colors*counts : (band+1)*colors*counts]
		top := 0
		for i, p := range cells {
			if p > cells[top] {
				top = i
			}
		}
		if color := top / counts; color > 0 {
			seen[band][color-1] = top % counts
		}
	}
	return seen
}

// checkerGap is how many checkers seen differs from b by, on the bands in the picture.
func (r Reading) checkerGap(b *domain.Board, v View, seen *[bands][2]int) int {
	gap := 0
	for i := 1; i <= bands; i++ {
		band := v.bandOf(i)
		if r.Seen[band] < minSeen {
			continue
		}
		var want [2]int
		if pt := b.Points[i]; pt.Checkers > 0 {
			want[v.colorOf(pt.Color)] = pt.Checkers
		}
		for color, n := range seen[band] {
			gap += max(n-want[color], want[color]-n)
		}
	}
	return gap
}
