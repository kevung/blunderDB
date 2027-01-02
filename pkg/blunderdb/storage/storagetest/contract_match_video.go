package storagetest

import (
	"context"
	"errors"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/kevung/blunderdb/pkg/blunderdb/storage"
)

// testMatchVideoRoundTrip: a Match's video source and its Moves' Repères
// (ADR-0082) are read back as written, through every read of a match and its
// moves, and a Match without a video reads them back nil — a NULL read as ""
// or 0 would claim a video, or a Repère at the start of the media. Zero is a
// Repère like any other. ReplaceHeader replaces the source when given one,
// keeps it when given nil and clears it when given "".
func testMatchVideoRoundTrip(t *testing.T, s storage.Storage) {
	ctx := context.Background()
	ms := s.Matches()
	source := "https://example.org/finale.mp4"
	zero, roll, done := int64(0), int64(61_250), int64(64_800)

	write := func(video *string, ticks [][2]*int64) int64 {
		t.Helper()
		matchID, err := ms.Save(ctx, "", &domain.Match{Player1Name: "Alice", Player2Name: "Bob",
			MatchLength: 7, VideoSource: video})
		if err != nil {
			t.Fatalf("Save match: %v", err)
		}
		gameID, err := ms.CreateGame(ctx, "", &domain.Game{MatchID: matchID, GameNumber: 1})
		if err != nil {
			t.Fatalf("CreateGame: %v", err)
		}
		p := checkerPos()
		posID, err := s.Positions().Save(ctx, "", &p)
		if err != nil {
			t.Fatalf("Save position: %v", err)
		}
		for i, tk := range ticks {
			mv := domain.Move{GameID: gameID, MoveNumber: int32(i + 1), MoveType: "checker",
				PositionID: posID, Player: 1, Dice: [2]int32{3, 1}, CheckerMove: "8/5 6/5",
				RollTickMS: tk[0], TickMS: tk[1]}
			if _, err := ms.CreateMove(ctx, "", &mv); err != nil {
				t.Fatalf("CreateMove: %v", err)
			}
		}
		return matchID
	}
	same := func(a, b *int64) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }
	check := func(name string, matchID int64, video *string, ticks [][2]*int64) {
		t.Helper()
		m, err := ms.Get(ctx, "", matchID)
		if err != nil {
			t.Fatalf("%s: Get: %v", name, err)
		}
		if (m.VideoSource == nil) != (video == nil) || (video != nil && *m.VideoSource != *video) {
			t.Errorf("%s: VideoSource = %v, want %v", name, m.VideoSource, video)
		}
		var got [][2]*int64
		for mv, err := range ms.MovesByMatch(ctx, "", matchID) {
			if err != nil {
				t.Fatalf("%s: MovesByMatch: %v", name, err)
			}
			got = append(got, [2]*int64{mv.RollTickMS, mv.TickMS})
		}
		var viaPositions [][2]*int64
		for mp, err := range ms.MovePositions(ctx, "", matchID) {
			if err != nil {
				t.Fatalf("%s: MovePositions: %v", name, err)
			}
			viaPositions = append(viaPositions, [2]*int64{mp.RollTickMS, mp.TickMS})
		}
		for read, rows := range map[string][][2]*int64{"MovesByMatch": got, "MovePositions": viaPositions} {
			if len(rows) != len(ticks) {
				t.Fatalf("%s, %s: %d moves, want %d", name, read, len(rows), len(ticks))
			}
			for i := range ticks {
				if !same(rows[i][0], ticks[i][0]) || !same(rows[i][1], ticks[i][1]) {
					t.Errorf("%s, %s, move %d: Repères %v/%v, want %v/%v",
						name, read, i+1, rows[i][0], rows[i][1], ticks[i][0], ticks[i][1])
				}
			}
		}
	}

	withTicks := [][2]*int64{{&roll, &done}, {nil, &zero}, {nil, nil}}
	withID := write(&source, withTicks)
	check("with a video", withID, &source, withTicks)

	bare := [][2]*int64{{nil, nil}}
	bareID := write(nil, bare)
	check("without a video", bareID, nil, bare)

	m, err := ms.Get(ctx, "", bareID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	local := "/home/alice/videos/finale.mkv"
	m.VideoSource = &local
	if err := ms.ReplaceHeader(ctx, "", bareID, m); err != nil {
		t.Fatalf("ReplaceHeader: %v", err)
	}
	check("after ReplaceHeader", bareID, &local, bare)

	m.VideoSource = nil
	if err := ms.ReplaceHeader(ctx, "", bareID, m); err != nil {
		t.Fatalf("ReplaceHeader(nil): %v", err)
	}
	check("after ReplaceHeader with nil", bareID, &local, bare)

	empty := ""
	m.VideoSource = &empty
	if err := ms.ReplaceHeader(ctx, "", bareID, m); err != nil {
		t.Fatalf(`ReplaceHeader(""): %v`, err)
	}
	check(`after ReplaceHeader with ""`, bareID, nil, bare)

	url := "https://youtu.be/dQw4w9WgXcQ"
	if err := ms.SetVideoSource(ctx, "", bareID, url); err != nil {
		t.Fatalf("SetVideoSource: %v", err)
	}
	check("after SetVideoSource", bareID, &url, bare)
	if err := ms.SetVideoSource(ctx, "", bareID, ""); err != nil {
		t.Fatalf(`SetVideoSource(""): %v`, err)
	}
	check(`after SetVideoSource with ""`, bareID, nil, bare)
	if err := ms.SetVideoSource(ctx, "", 987654321, url); !errors.Is(err, storage.ErrNotFound) {
		t.Errorf("SetVideoSource on an unknown id = %v, want ErrNotFound", err)
	}
}

// testMatchVideoWhole: the link and the interval of a Match's video (ADR-0082
// rule 4) are one whole with its source. Save and SetVideo write them as
// given, a bound at 0 included; ReplaceHeader keeps all of them when the
// source is nil and writes all of them otherwise, so a draft that cleared its
// link or its interval clears them on the Match.
func testMatchVideoWhole(t *testing.T, s storage.Storage) {
	ctx := context.Background()
	ms := s.Matches()
	file, link := "/home/alice/finale.mkv", "https://youtu.be/dQw4w9WgXcQ"
	zero, end := int64(0), int64(3_600_000)
	want := func(name string, id int64, v domain.MatchVideo) {
		t.Helper()
		m, err := ms.Get(ctx, "", id)
		if err != nil {
			t.Fatalf("%s: Get: %v", name, err)
		}
		got := m.Video()
		same := func(a, b *int64) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }
		if got.Source != v.Source || got.URL != v.URL || !same(got.StartMS, v.StartMS) || !same(got.EndMS, v.EndMS) {
			t.Errorf("%s: video = %+v, want %+v", name, got, v)
		}
		if v.URL == "" && m.VideoURL != nil {
			t.Errorf("%s: no link reads back as %q, want nil", name, *m.VideoURL)
		}
	}
	id, err := ms.Save(ctx, "", &domain.Match{Player1Name: "A", Player2Name: "B", MatchLength: 5,
		VideoSource: &file, VideoURL: &link, VideoStartMS: &zero, VideoEndMS: &end})
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	want("saved", id, domain.MatchVideo{Source: file, URL: link, StartMS: &zero, EndMS: &end})

	m, err := ms.Get(ctx, "", id)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	m.VideoSource, m.VideoURL, m.VideoStartMS, m.VideoEndMS = nil, nil, nil, nil
	if err := ms.ReplaceHeader(ctx, "", id, m); err != nil {
		t.Fatalf("ReplaceHeader(nil): %v", err)
	}
	want("after ReplaceHeader with no source", id, domain.MatchVideo{Source: file, URL: link, StartMS: &zero, EndMS: &end})

	m.VideoSource = &file
	if err := ms.ReplaceHeader(ctx, "", id, m); err != nil {
		t.Fatalf("ReplaceHeader: %v", err)
	}
	want("after ReplaceHeader with the source alone", id, domain.MatchVideo{Source: file})

	start := int64(90_000)
	if err := ms.SetVideo(ctx, "", id, domain.MatchVideo{URL: link, StartMS: &start}); err != nil {
		t.Fatalf("SetVideo: %v", err)
	}
	want("after SetVideo", id, domain.MatchVideo{URL: link, StartMS: &start})
	if err := ms.SetVideo(ctx, "", id, domain.MatchVideo{}); err != nil {
		t.Fatalf("SetVideo(empty): %v", err)
	}
	want("after SetVideo with nothing", id, domain.MatchVideo{})
	// Every mode reaches SetVideo, so the refusals live there: nothing is
	// written and the video read back is the one before.
	if err := ms.SetVideo(ctx, "", id, domain.MatchVideo{URL: link, StartMS: &start}); err != nil {
		t.Fatalf("SetVideo: %v", err)
	}
	early, negative := int64(1_000), int64(-1)
	for name, bad := range map[string]domain.MatchVideo{
		"a javascript: link":          {URL: "javascript:alert(1)"},
		"an end before the start":     {URL: link, StartMS: &start, EndMS: &early},
		"an end equal to the start":   {StartMS: &start, EndMS: &start},
		"a negative start":            {StartMS: &negative},
		"a link and a reversed range": {URL: "javascript:alert(1)", StartMS: &start, EndMS: &early},
	} {
		if err := ms.SetVideo(ctx, "", id, bad); !errors.Is(err, storage.ErrInvalid) {
			t.Errorf("SetVideo with %s = %v, want ErrInvalid", name, err)
		}
	}
	want("after the refused SetVideo calls", id, domain.MatchVideo{URL: link, StartMS: &start})
	if err := ms.SetVideoSource(ctx, "", id, file); err != nil {
		t.Fatalf("SetVideoSource: %v", err)
	}
	want("after SetVideoSource", id, domain.MatchVideo{Source: file, URL: link, StartMS: &start})
	// A header written whole goes through the same refusal.
	header, err := ms.Get(ctx, "", id)
	if err != nil {
		t.Fatal(err)
	}
	header.VideoStartMS = &negative
	if err := ms.ReplaceHeader(ctx, "", id, header); !errors.Is(err, storage.ErrInvalid) {
		t.Errorf("ReplaceHeader with a negative start = %v, want ErrInvalid", err)
	}
	want("after the refused ReplaceHeader", id, domain.MatchVideo{Source: file, URL: link, StartMS: &start})
	fresh := *header
	fresh.ID, fresh.MatchHash, fresh.CanonicalHash = 0, "video-refused", "video-refused-canon"
	if _, err := ms.Save(ctx, "", &fresh); !errors.Is(err, storage.ErrInvalid) {
		t.Errorf("Save with a negative start = %v, want ErrInvalid", err)
	}
	if err := ms.SetVideo(ctx, "", 987654321, domain.MatchVideo{URL: link}); !errors.Is(err, storage.ErrNotFound) {
		t.Errorf("SetVideo on an unknown id = %v, want ErrNotFound", err)
	}
}

// testMatchVideoJournal: a change to a Match's video alone — its link, its
// bounds, the source untouched — moves the Match forward in the change
// journal, so a peer receives it.
func testMatchVideoJournal(t *testing.T, s storage.Storage) {
	prov, ok := s.(storage.ChangeJournalProvider)
	uprov, uok := s.(storage.ObjectUUIDProvider)
	if !ok || !uok {
		t.Skip("backend keeps no change journal")
	}
	ctx := context.Background()
	ms := s.Matches()
	file := "/videos/finale.mp4"
	id, err := ms.Save(ctx, "", &domain.Match{Player1Name: "A", Player2Name: "B", MatchLength: 5, MatchHash: "video-journal", VideoSource: &file})
	if err != nil {
		t.Fatal(err)
	}
	u, err := uprov.ObjectUUIDs().ObjectUUID(ctx, "", "match", id)
	if err != nil {
		t.Fatal(err)
	}
	before, err := prov.ChangeJournal().Entry(ctx, "", u)
	if err != nil {
		t.Fatal(err)
	}
	start, end := int64(5_000), int64(60_000)
	for i, v := range []domain.MatchVideo{
		{Source: file, URL: "https://youtu.be/dQw4w9WgXcQ"},
		{Source: file, URL: "https://youtu.be/dQw4w9WgXcQ", StartMS: &start, EndMS: &end},
		{Source: file},
	} {
		if err := ms.SetVideo(ctx, "", id, v); err != nil {
			t.Fatal(err)
		}
		now, err := prov.ChangeJournal().Entry(ctx, "", u)
		if err != nil || now.Seq <= before.Seq || now.Op == storage.ChangeDelete || now.Op == storage.ChangeTrash {
			t.Fatalf("video change %d: %+v after %+v (%v), want the match moved forward", i, now, before, err)
		}
		before = now
	}
}
