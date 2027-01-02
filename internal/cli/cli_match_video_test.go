package cli

import (
	"strconv"
	"testing"
)

// TestCLI_MatchVideo: match video writes what its flags name and keeps the
// rest, refuses an interval ending before its start, and --clear detaches the
// whole video.
func TestCLI_MatchVideo(t *testing.T) {
	cli, dbPath := setupCLIWithDB(t)
	id := strconv.FormatInt(createMatch(t, cli.db, "A", "B", "2025-01-01", 5, 0), 10)
	run := func(args ...string) error {
		return cli.Run(append([]string{"match", "video", "--db", dbPath, "--id", id}, args...))
	}
	if err := run("--source", "/v/finale.mkv", "--url", "https://youtu.be/dQw4w9WgXcQ"); err != nil {
		t.Fatal(err)
	}
	if err := run("--start", "2:15", "--end", "1:04:30"); err != nil {
		t.Fatal(err)
	}
	n, _ := strconv.ParseInt(id, 10, 64)
	m, err := cli.db.GetMatchByID(n)
	if err != nil {
		t.Fatal(err)
	}
	v := m.Video()
	if v.Source != "/v/finale.mkv" || v.URL != "https://youtu.be/dQw4w9WgXcQ" || v.StartMS == nil || *v.StartMS != 135_000 || v.EndMS == nil || *v.EndMS != 3_870_000 {
		t.Fatalf("video %+v", v)
	}
	for _, bad := range [][]string{{"--start", "2:75"}, {"--end", "1:00"}} {
		if err := run(bad...); err == nil {
			t.Errorf("%v: want an error", bad)
		}
	}
	if err := run("--clear"); err != nil {
		t.Fatal(err)
	}
	if m, _ = cli.db.GetMatchByID(n); m.HasVideo() {
		t.Errorf("after --clear the match keeps %+v", m.Video())
	}
}
