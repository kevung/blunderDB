package assist

// newDecoder weighs the events of a video and the boards at rest before them.
func newDecoder(c *DiceCache, events []Event, rests []*Reading, v View, p params, cache *playCache, prior bool, each eachFunc) *decoder {
	n := len(events)
	d := &decoder{params: p, dice: make([][nRolls]float64, n), rests: newPersistence(rests, v, p),
		shown: make([]bool, n), gap: make([]bool, n), stale: make([]bool, n), cache: cache, prior: prior, each: each}
	for i, e := range events {
		d.dice[i] = c.rollsOf(e)
		d.shown[i] = rests[i] != nil
	}
	end := int64(0)
	unseen := c.Unseen()
	for i, e := range events {
		for len(unseen) > 0 && unseen[0].ToMS <= end {
			unseen = unseen[1:]
		}
		for _, s := range unseen {
			if s.FromMS >= e.T0 {
				break
			}
			if s.ToMS-s.FromMS >= pairMS {
				d.gap[i] = true
				d.stale[i] = d.stale[i] || rests[i] != nil && rests[i].MS <= s.FromMS
			}
		}
		end = e.T1
	}
	return d
}
