package arkqr

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/transcript"
)

// The measures of the codec on a real library, which the repository does
// not hold. The library is first written out as JSON by TestDumpArchiveCorpus
// (arkqr_test), from a copy of the database opened read-only:
//
//	BLUNDERDB_ARKQR_DUMP=copy.db BLUNDERDB_ARKQR_CORPUS=corpus.json go test -tags measure ./pkg/blunderdb/arkqr -run Dump
//	BLUNDERDB_ARKQR_CORPUS=corpus.json go test -tags measure ./pkg/blunderdb/arkqr -run External -v
const externalCorpus = "BLUNDERDB_ARKQR_CORPUS"

func loadExternal(t testing.TB) []Match {
	path := os.Getenv(externalCorpus)
	if path == "" {
		t.Skip(externalCorpus + " unset")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var ms []Match
	if err := json.Unmarshal(b, &ms); err != nil {
		t.Fatal(err)
	}
	return ms
}

func replayInfo(x Match) []transcript.ActionInfo { return transcript.Replay(x.Doc, 0).Actions }
