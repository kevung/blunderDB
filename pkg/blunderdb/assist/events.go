package assist

import (
	"cmp"
	"slices"
	"sort"
)

// The tracks of the campaign's chain, for pictures stepMS apart. They belong to
// version 0 of the dice networks.
const (
	// trackHeat is the least height of a peak worth following.
	trackHeat = 0.1
	// trackMove is how far, in pixels, a die lying still may be found from one
	// picture to the next, exclusive.
	trackMove = 5
	// trackGapMS is how long a track survives without its peak.
	trackGapMS = 1500
	// trackLongMS is the longest a die lies there; beyond, it is part of the scenery.
	trackLongMS = 60000
	// pairMS is the least time two dice lie there together.
	pairMS = 1000
	// pairPictures is the least number of pictures showing both dice.
	pairPictures = 4
	// pairApart is the least distance, in pixels, between two dice.
	pairApart = 8
	// pairScore is the least sum of the weaker die's heights.
	pairScore = 2
)

// Event is two dice lying on the board together: most likely a roll, sometimes
// something that looks like one.
type Event struct {
	// T0 and T1 are the first and last instants, in ms, of the pair.
	T0 int64 `json:"t0"`
	T1 int64 `json:"t1"`
	// LogP is, for each die, the mean log-probability of the faces 1 to 6.
	LogP [2][faces]float32 `json:"-"`
	// Frames are the pictures showing both dice, as rows of the DiceCache, and
	// Peaks the peak of each die on each of them.
	Frames []int    `json:"-"`
	Peaks  [2][]int `json:"-"`
	// Score is the sum of the weaker die's heights over Frames.
	Score float64 `json:"-"`
}

// sighting is a track's peak on one picture.
type sighting struct {
	frame, peak int
	height      float64
}

type track struct {
	x, y   float32
	t0, t1 int64
	seen   []sighting
}

// events finds the pairs of dice over the whole cache, in the order of the
// video. Two rolls of the same value in a row stay two events. What the cache
// did not see is in Unseen: no event there is not the same as no dice.
func (c *DiceCache) events() []Event {
	pairs := c.pairs(c.tracks())
	slices.SortStableFunc(pairs, func(a, b Event) int {
		return cmp.Or(cmp.Compare(a.T1, b.T1), cmp.Compare(a.T0, b.T0))
	})
	kept := bestDisjoint(pairs)
	for i := range kept {
		for die := range kept[i].LogP {
			kept[i].LogP[die] = c.meanFaces(kept[i].Frames, kept[i].Peaks[die])
		}
	}
	return kept
}

// tracks follows each peak through time: a die lies still, what only looks like
// one for an instant does not.
func (c *DiceCache) tracks() []*track {
	var all, alive []*track
	for frame, t := range c.MS {
		alive = slices.DeleteFunc(alive, func(p *track) bool { return t-p.t1 > trackGapMS })
		taken := make(map[*track]bool, peaks)
		for _, k := range c.byHeight(frame) {
			x, y, height := c.Peak(frame, k)
			if height < trackHeat {
				break
			}
			var best *track
			nearest := float32(trackMove)
			for _, p := range alive {
				if d := max(abs(p.x-x), abs(p.y-y)); !taken[p] && d < nearest {
					best, nearest = p, d
				}
			}
			if best == nil {
				best = &track{t0: t}
				alive = append(alive, best)
				all = append(all, best)
			}
			best.x, best.y, best.t1 = x, y, t
			best.seen = append(best.seen, sighting{frame: frame, peak: k, height: float64(height)})
			taken[best] = true
		}
	}
	return slices.DeleteFunc(all, func(p *track) bool { return p.t1-p.t0 > trackLongMS })
}

// byHeight is the peaks of a picture, the highest first.
func (c *DiceCache) byHeight(frame int) []int {
	order := make([]int, peaks)
	for k := range order {
		order[k] = k
	}
	slices.SortStableFunc(order, func(a, b int) int {
		_, _, ha := c.Peak(frame, a)
		_, _, hb := c.Peak(frame, b)
		return cmp.Compare(hb, ha)
	})
	return order
}

func abs(v float32) float32 { return max(v, -v) }

// pairs is every two tracks that could be the two dice of a roll.
func (c *DiceCache) pairs(tracks []*track) []Event {
	slices.SortStableFunc(tracks, func(a, b *track) int { return cmp.Compare(a.t0, b.t0) })
	var out []Event
	for i, p := range tracks {
		for _, q := range tracks[i+1:] {
			if q.t0 > p.t1 {
				break
			}
			e := Event{T0: max(p.t0, q.t0), T1: min(p.t1, q.t1)}
			if e.T1-e.T0 < pairMS || max(abs(p.x-q.x), abs(p.y-q.y)) < pairApart {
				continue
			}
			for a, b := 0, 0; a < len(p.seen) && b < len(q.seen); {
				switch u, v := p.seen[a], q.seen[b]; {
				case u.frame < v.frame:
					a++
				case u.frame > v.frame:
					b++
				default:
					e.Frames = append(e.Frames, u.frame)
					e.Peaks[0] = append(e.Peaks[0], u.peak)
					e.Peaks[1] = append(e.Peaks[1], v.peak)
					e.Score += min(u.height, v.height)
					a, b = a+1, b+1
				}
			}
			if len(e.Frames) >= pairPictures && e.Score >= pairScore {
				out = append(out, e)
			}
		}
	}
	return out
}

// bestDisjoint is the pairs, none overlapping another, whose scores add up
// highest. pairs come by their end.
func bestDisjoint(pairs []Event) []Event {
	best := make([]float64, len(pairs)+1)
	before := make([]int, len(pairs))
	for n, e := range pairs {
		before[n] = sort.Search(n, func(i int) bool { return pairs[i].T1 >= e.T0 })
		best[n+1] = max(best[n], best[before[n]]+e.Score)
	}
	out := []Event{}
	for n := len(pairs); n > 0; {
		if best[n] == best[n-1] {
			n--
			continue
		}
		out = append(out, pairs[n-1])
		n = before[n-1]
	}
	slices.Reverse(out)
	return out
}

// meanFaces sums in float32, in the order of the pictures, as the reference does.
func (c *DiceCache) meanFaces(frames, peak []int) (mean [faces]float32) {
	for i, frame := range frames {
		for face, lp := range c.Classes(frame, peak[i])[:faces] {
			mean[face] += lp
		}
	}
	for face := range mean {
		mean[face] /= float32(len(frames))
	}
	return mean
}
