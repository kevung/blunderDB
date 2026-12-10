package parser

import (
	"math"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
)

// XG writes a cube decision from the side of the player on roll: "Player"
// is the doubler, whichever of X and O that is. The stored record keeps that
// side (Player = the player on roll, as the XG match import and the Analysis
// panel read it), so an O-on-roll paste must not trade the two players.
// XGID field 3 = -1: O on roll, 72 pips against X's 93.
const oOnRollXGID = "XGID=-ABBBCBA------b---bbBcbbb-:0:0:-1:00:0:0:0:7:6"

var oOnRollCubeTexts = map[string]string{
	"en": oOnRollXGID + `

X:Player 1   O:Player 2
Score is X:0 O:0 7 point match
Cube: 1
O on roll, cube action

Analyzed in XG Roller++
Player Winning Chances:   69.61% (G:1.53% B:0.02%)
Opponent Winning Chances: 30.39% (G:0.41% B:0.01%)

Cubeless Equities: No Double=+0.394, Double=+0.788

Cubeful Equities:
       No double:     +0.585 (-0.092)
       Double/Take:   +0.677
       Double/Pass:   +1.000 (+0.323)

Best Cube action: Double / Take

eXtreme Gammon Version: 2.19`,
	"fr": oOnRollXGID + `

X:Joueur 1   O:Joueur 2
Le score est X:0 O:0 match en 7 pt(s)
Videau: 1
O: lance ou double

Analysé avec XG Roller++
Chance de gain du joueur: 69,61% (G:1,53% B:0,02%)
Chance de gain de l'adversaire: 30,39% (G:0,41% B:0,01%)

Equités sans videau: Pas de double=+0,394, Double=+0,788

Equités avec videau
       Pas de double: +0,585 (-0,092)
       Double/Prend:  +0,677
       Double/Passe:  +1,000 (+0,323)

Meilleur action du videau: Double / Prend

eXtreme Gammon Version: 2.19`,
	"de": oOnRollXGID + `

X:Spieler 1   O:Spieler 2
Cube: 1
O am Zug, Dopplerwürfel Aktion

Analysiert in XG Roller++
Spieler Gewinnchancen: 69,61% (G:1,53% B:0,02%)
Gewinnchancen des Gegners: 30,39% (G:0,41% B:0,01%)

Equities ohne Dopplerwürfel: Nicht Doppeln=+0,394, Doppeln=+0,788

Equities mit Dopplerwürfel
       Nicht Doppeln: +0,585 (-0,092)
       Doppeln/Annehmen: +0,677
       Doppeln/Ablehnen: +1,000 (+0,323)

Beste Dopplerwürfel Aktion Doppeln / Annehmen

eXtreme Gammon Version: 2.19`,
	"ja": oOnRollXGID + `

X:プレーヤー 1   O:対戦相手 2
キューブ: 1

Analyzed in XG Roller++
Player Winning Chances:   69.61% (G:1.53% B:0.02%)
Opponent Winning Chances: 30.39% (G:0.41% B:0.01%)

Cubeless Equities: No Double=+0.394, Double=+0.788

Cubeful Equities:
       ノーダブル: +0.585 (-0.092)
       ダブル/テイク: +0.677
       ダブル/パス: +1.000 (+0.323)

ベストキューブアクション： ダブル/テイク

eXtreme Gammon Version: 2.19`,
}

func TestCubePasteKeepsThePlayerOnRollAsPlayer(t *testing.T) {
	for lang, text := range oOnRollCubeTexts {
		t.Run(lang, func(t *testing.T) {
			res, err := ParsePosition(text)
			if err != nil {
				t.Fatalf("ParsePosition: %v", err)
			}
			if res.Position.PlayerOnRoll != domain.White {
				t.Fatalf("PlayerOnRoll = %d, want White (O)", res.Position.PlayerOnRoll)
			}
			d := res.Analysis.DoublingCubeAnalysis
			if d == nil {
				t.Fatal("no cube analysis")
			}
			for _, c := range []struct {
				name      string
				got, want float64
			}{
				{"PlayerWinChances", d.PlayerWinChances, 69.61},
				{"PlayerGammonChances", d.PlayerGammonChances, 1.53},
				{"PlayerBackgammonChances", d.PlayerBackgammonChances, 0.02},
				{"OpponentWinChances", d.OpponentWinChances, 30.39},
				{"OpponentGammonChances", d.OpponentGammonChances, 0.41},
				{"OpponentBackgammonChances", d.OpponentBackgammonChances, 0.01},
				{"CubelessNoDoubleEquity", d.CubelessNoDoubleEquity, 0.394},
				{"CubelessDoubleEquity", d.CubelessDoubleEquity, 0.788},
				{"CubefulNoDoubleEquity", d.CubefulNoDoubleEquity, 0.585},
				{"CubefulDoubleTakeEquity", d.CubefulDoubleTakeEquity, 0.677},
				{"CubefulDoublePassEquity", d.CubefulDoublePassEquity, 1.0},
			} {
				if math.Abs(c.got-c.want) > 1e-9 {
					t.Errorf("%s = %v, want %v", c.name, c.got, c.want)
				}
			}
		})
	}
}
