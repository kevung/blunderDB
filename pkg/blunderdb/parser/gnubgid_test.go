package parser

import (
	"errors"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
)

// An ArkID or a GNUbg identifier reaches its decoder however it is pasted,
// and the response names the format read.
func TestParsePositionReadsArkIDAndGNUbgID(t *testing.T) {
	const ark, gnubg = "[34]65:x2(ySQmLhfA)S3Qm3L3hf3", "4HPwATDgc/ABMA:cIkFAAAAAAAE"
	wantArk, err := domain.DecodeArkID(ark)
	if err != nil {
		t.Fatal(err)
	}
	wantGNUbg, err := domain.DecodeGNUbgID(gnubg)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		text, format string
		want         domain.Position
	}{
		{ark, FormatArkID, wantArk},
		{"ArkID=[34]65:x2(ymhf)m3hf3(SQLA)S3QL3\n", FormatArkID, wantArk},
		{"look at this\n  " + ark + "  \nthanks", FormatArkID, wantArk},
		{gnubg, FormatGNUbgID, wantGNUbg},
		{"GNU Backgammon  Position ID: 4HPwATDgc/ABMA\n                 Match ID   : cIkFAAAAAAAE\n", FormatGNUbgID, wantGNUbg},
		{"set gnubgid " + gnubg, FormatGNUbgID, wantGNUbg},
	}
	for _, c := range cases {
		res, err := ParsePosition(c.text)
		if err != nil {
			t.Fatalf("ParsePosition(%q): %v", c.text, err)
		}
		if res.Format != c.format || res.Position != c.want {
			t.Errorf("ParsePosition(%q) = %s %+v", c.text, res.Format, res.Position)
		}
		if c.format == FormatGNUbgID && (res.Analysis == nil || res.Analysis.AnalysisType != "") {
			t.Errorf("a GNUbg ID carries no analysis, got %+v", res.Analysis)
		}
	}

	res, err := ParsePosition("4HPwATDgc/ABMA")
	if err != nil || res.Format != FormatGNUbgID || res.Position.PlayerOnRoll != domain.Black {
		t.Errorf("Position ID alone = %v %+v", err, res)
	}
}

func TestParsePositionNamesTheFormat(t *testing.T) {
	for text, format := range map[string]string{
		"XGID=-b----E-C---eE---c-e----B-:0:0:1:00:0:0:0:0:10": FormatXGID,
		"11ccccchhhjjjjj:66666888dddddoo:N0N:51:W::0:0:7:":    FormatOGID,
	} {
		res, err := ParsePosition(text)
		if err != nil {
			t.Fatalf("ParsePosition(%q): %v", text, err)
		}
		if res.Format != format {
			t.Errorf("ParsePosition(%q).Format = %q, want %q", text, res.Format, format)
		}
	}
}

func TestParsePositionRefusesWithoutIdentifier(t *testing.T) {
	for _, text := range []string{"Bonjour, une question de videau", "//////////////"} {
		if _, err := ParsePosition(text); !errors.Is(err, ErrNoPosition) {
			t.Errorf("ParsePosition(%q) = %v, want ErrNoPosition", text, err)
		}
	}
}
