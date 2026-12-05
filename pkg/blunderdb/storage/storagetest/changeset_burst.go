package storagetest

// A burst of writes on one object dates each past the last, so its stamps run
// ahead of the clock by more than clockSlack: the peer takes the record as made
// now. An edit the peer makes after it has to reach the writer, and both have
// to end on it.
func scenarioBurstThenPeerEdit(p *csPair) {
	t := p.t
	p.catchUp()
	tid, err := p.a.Tournaments().Create(p.ca, p.sa, "Burst", "", "")
	if err != nil {
		t.Fatal(err)
	}
	p.send()
	for i := range 2000 {
		if err := p.a.Tournaments().UpdateComment(p.ca, p.sa, tid, "a"+string(rune('a'+i%26))); err != nil {
			t.Fatal(err)
		}
	}
	if err := p.a.Tournaments().UpdateComment(p.ca, p.sa, tid, "from-a"); err != nil {
		t.Fatal(err)
	}
	p.send()
	u := famUUID(t, p.a, p.ca, p.sa, "tournament", tid)
	idb := famIDMust(p, p.b, p.cb, p.sb, "tournament", u)
	if err := p.b.Tournaments().UpdateComment(p.cb, p.sb, idb, "from-b"); err != nil {
		t.Fatal(err)
	}
	p.back()
	p.replay()
	ga, _ := p.a.Tournaments().Get(p.ca, p.sa, tid)
	gb, _ := p.b.Tournaments().Get(p.cb, p.sb, idb)
	if ga.Comment != "from-b" || gb.Comment != "from-b" {
		t.Errorf("after the burst: a holds %q, b holds %q, want both %q", ga.Comment, gb.Comment, "from-b")
	}
	// Further rounds send the same change: the date it leaves with does not grow.
	held := p.entry(p.a, p.ca, p.sa, u).ChangedAt
	p.back()
	p.replay()
	p.back()
	if got := p.entry(p.a, p.ca, p.sa, u).ChangedAt; got != held {
		t.Errorf("rounds raised the date: %s, then %s", held, got)
	}
}
