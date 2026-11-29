package structure

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
)

// citation is one roll the text beside a diagram names: tagged by a verb
// ("to play 41", "Roll: 6-3"), printed alone on its line ("6-3"), or spent
// by a move written out ("13/7 8/7"), whose notation is then kept so that
// its legality can be judged on the position read.
type citation struct {
	roll [2]int
	move string // the move's notation; empty for a roll named
}

// reBareRoll is a roll printed alone, its two dice joined by a dash: "6-3".
// Two figures run together ("63") are a roll only when a verb tags them:
// alone, they may as well be a pip count or a page.
var reBareRoll = regexp.MustCompile(`^\(?([1-6])-([1-6])\)?[.,:;]?$`)

// reRollTag tags a roll printed with no player: "Roll:", "Dice:". A verb of
// the third person ("rolls", "plays") wants its subject: without it, it is
// the run of a sentence.
var reRollTag = regexp.MustCompile(`(?i)^(roll|dice)[:;]?$`)

// citations are the rolls the text beside a diagram names (words for which
// near holds): a roll tagged by a verb, a roll joined by a dash alone on its
// line, and every move written out whose steps are each one die (textRolls).
func citations(words []Word, near func(Word) bool) []citation {
	var out []citation
	for i, w := range words {
		if !near(w) {
			continue
		}
		if m := reBareRoll.FindStringSubmatch(w.Text); m != nil && aloneOnLine(words, i) {
			out = append(out, citation{roll: rollWord(m)})
			continue
		}
		if i == 0 {
			continue
		}
		m := reDiceWord.FindStringSubmatch(w.Text)
		if m == nil {
			continue
		}
		tag := i - 1
		if reArticle.MatchString(words[tag].Text) && tag > 0 {
			tag--
		}
		if rePlayTag.MatchString(words[tag].Text) {
			out = append(out, citation{roll: rollWord(m)})
		}
	}
	for i := 0; i < len(words); {
		j := i
		var steps []int
		var parts []string
		exact := true
		for ; j < len(words) && near(words[j]); j++ {
			m := reMoveWord.FindStringSubmatch(words[j].Text)
			if m == nil {
				break
			}
			times := 1
			part := playNotation(m[1])
			if m[2] != "" {
				times, _ = strconv.Atoi(m[2])
				part += "(" + m[2] + ")"
			}
			parts = append(parts, part)
			pts := strings.Split(strings.ReplaceAll(strings.ToLower(m[1]), "*", ""), "/")
			for k := 1; k < len(pts); k++ {
				from, to := pointOf(pts[k-1]), pointOf(pts[k])
				d := from - to
				if d < 1 || d > 6 {
					exact = false // a step of two dice
				}
				for range times {
					steps = append(steps, d)
				}
			}
		}
		if j == i {
			i++
			continue
		}
		if r, ok := rollOf(steps); ok && exact {
			out = append(out, citation{roll: r, move: strings.Join(parts, " ")})
		}
		i = j
	}
	return out
}

// playNotation writes a move's part as the rules' notation reads it: a
// checker borne off to 0 goes "off", one entering from 25 from the "bar".
func playNotation(s string) string {
	pts := strings.Split(s, "/")
	for k, x := range pts {
		switch {
		case x == "0" && k > 0:
			pts[k] = "off"
		case x == "25" && k == 0:
			pts[k] = "bar"
		}
	}
	return strings.Join(pts, "/")
}

func rollWord(m []string) [2]int {
	x, _ := strconv.Atoi(m[1])
	y, _ := strconv.Atoi(m[2])
	return [2]int{x, y}
}

// aloneOnLine tells whether the i-th word shares its line with no other.
func aloneOnLine(words []Word, i int) bool {
	return (i == 0 || !sameLine(words[i-1], words[i])) && (i+1 == len(words) || !sameLine(words[i], words[i+1]))
}

// sameRoll tells whether two rolls are one, in either order.
func sameRoll(a, b [2]int) bool { return a == b || a == [2]int{b[1], b[0]} }

// printedRolls are the rolls a diagram that draws no dice prints in their
// place: a caption naming its player ("Black to play 53", captionRolls),
// a verb opening its line and the roll ending it ("Roll: 6-3", "To play
// 63"), or a roll joined by a dash alone on its line ("6-3"). The two last
// name no player (colour 0). A roll in the run of a sentence ("if White
// rolls 63 he") is prose about the position, not its roll, and is not one.
func printedRolls(words []Word, near func(Word) bool) []captionRoll {
	out := captionRolls(words, near)
	for i, w := range words {
		if !near(w) {
			continue
		}
		if m := reBareRoll.FindStringSubmatch(w.Text); m != nil && aloneOnLine(words, i) {
			out = append(out, captionRoll{roll: rollWord(m)})
			continue
		}
		// A tag opening a caption: the first word, or one after a number or
		// a sentence's end, on its line or the line before (a sentence
		// wrapped to the next line is prose: "if White / rolls 15").
		if i > 0 && !opensCaption(words[i-1].Text) {
			continue
		}
		j := i
		if strings.EqualFold(w.Text, "to") && j+1 < len(words) && strings.EqualFold(strings.Trim(words[j+1].Text, ".,:;"), "play") {
			j++
		} else if !reRollTag.MatchString(w.Text) {
			continue
		}
		j++
		if j < len(words) && sameLine(words[j-1], words[j]) && reArticle.MatchString(words[j].Text) {
			j++
		}
		if j >= len(words) || !near(words[j]) || !sameLine(words[j-1], words[j]) {
			continue
		}
		if j+1 < len(words) && sameLine(words[j], words[j+1]) {
			continue
		}
		if m := reDiceWord.FindStringSubmatch(words[j].Text); m != nil {
			out = append(out, captionRoll{roll: rollWord(m)})
		}
	}
	return out
}

// legalCited judges a move cited beside a diagram on the position read:
// legal is the move playable by the player on roll (turn: 1 the bottom
// player, -1 the top one, 0 either) with those dice — every checker it
// moves standing where it starts, every point it lands on open, every hit
// on a blot — as the whole of a play the rules allow or a part of one: a
// book abbreviates a double ("13/9(2)") or splits a play over two lines.
// known is false when the board is no position the rules can play on.
func legalCited(board string, turn int, dice [2]int, move string) (legal, known bool) {
	if board == "" || dice[0] == 0 || dice[1] == 0 {
		return false, false
	}
	turns := []int{turn}
	if turn == 0 {
		turns = []int{1, -1}
	}
	for _, t := range turns {
		pos, err := domain.DecodeXGID(fmt.Sprintf("XGID=%s:0:0:%d:%d%d:0:0:0:0:10", board, t, dice[0], dice[1]))
		if err != nil {
			return false, false
		}
		known = true
		if len(domain.PlayBoards(&pos, move, false)) > 0 {
			return true, true
		}
	}
	return false, known
}

// judgeCited keeps the citations that may confirm the dice read: a move of
// those dice is kept only when legal on the position read for the player on
// roll. A move of those dice that the rules forbid is a strong sign that the
// checkers, the direction of play or the roll were misread: a named doubt,
// never a confirmation. Moves of other dice, of another position or turn of
// the text, are kept as they are: they tell another roll.
func judgeCited(cs []citation, board string, turn int, dice [2]int, add func(string, string, string, ...any)) []citation {
	var out []citation
	for _, c := range cs {
		if c.move != "" && sameRoll(c.roll, dice) {
			if legal, known := legalCited(board, turn, dice, c.move); known && !legal {
				add("dice", "move cited", "the move %s cited beside the diagram is not legal for the position and the roll %d-%d read: checkers, direction or roll misread", c.move, dice[0], dice[1])
				continue
			}
		}
		out = append(out, c)
	}
	return out
}

// agreeing counts the citations of a roll and the distinct rolls cited.
func agreeing(cs []citation, roll [2]int) (agree, distinct int) {
	seen := map[[2]int]bool{}
	for _, c := range cs {
		if sameRoll(c.roll, roll) {
			agree++
		}
		r := c.roll
		if r[0] > r[1] {
			r = [2]int{r[1], r[0]}
		}
		seen[r] = true
	}
	return agree, len(seen)
}
