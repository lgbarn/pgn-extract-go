package cql

import "testing"

const (
	greekGiftGame = `[FEN "r1bq1rk1/pppn1ppp/4p3/3pP3/1b1P4/2NB1N2/PPP2PPP/R1BQK2R w KQ - 0 1"]
[SetUp "1"]

1. Bxh7+ Kxh7 2. Ng5+ Kg8 3. Qh5 Re8 4. Qh7+ Kf8 5. Qh8+ Ke7 6. Qxg7 Qe8 *`

	// The example of https://gadycosteff.com/cql/focus.html.
	fianchettoGame = "1. d4 d5 2. Nf3 Nf6 3. g3 g6 4. Bg2 Bg7 *"

	// White gives three checks in a row, then waits, then gives one more.
	checksGame = `[FEN "6k1/8/8/8/8/8/1Q6/K7 w - - 0 1"]
[SetUp "1"]

1. Qb3+ Kg7 2. Qb2+ Kg6 3. Qb1+ Kg5 4. Qd1 Kf6 5. Qd4+ *`

	// The rook goes to the four corners. Between its moves the king moves.
	cornersGame = `[FEN "8/8/4k3/8/8/3K4/8/R7 w - - 0 1"]
[SetUp "1"]

1. Rh1 Ke5 2. Rh8 Ke6 3. Ra8 Ke5 *`
)

func TestPathOfMoves(t *testing.T) {
	checkGame(t, greekGiftGame, []matchCase{
		{"path B[x]h7 check k[x]h7 N--g5 check", true},
		{"path B[x]h7 check k[x]h7 N--g5 mate", false},
		{"path B[x]h7 k--g8", false},
		{"cql(matchcount 1) path -- -- == 3", false}, // a path has a value, but two moves only
		{"initial {path -- -- --} == 3", true},
		{"cql(matchcount 13) path --*", true},
		{"cql(matchcount 12) path --", true},
		{"cql(matchcount 11) path -- --", true},
		{"\u22a2 \u2657\u00d7\u265fh7 check \u265a\u00d7h7 \u2658\u2015\u2015g5 check", true},
	})
	// The example of the documentation, with the start of this game: 1. e4 e5 2. Nf3.
	checkGame(t, italianGame, []matchCase{
		{"{path P--e4 not check p--_ -- B->d3} == 3", true},
		{"{path P--e4 not check (p--_ -- B->d3)} == 3", true},
		{"path P--e4 check p--_ -- B->d3", false},
	})
}

func TestPathRepeats(t *testing.T) {
	checkGame(t, checksGame, []matchCase{
		{"initial {path focus Q (-- check)+} == 3", true},
		{"initial {path (Q-- check k--)+} == 6", true},
		{"initial {path (Q-- check k--)+ Q-- not check} == 7", true},
		{"initial {path (Q-- check k--){2}} == 4", true},
		{"initial {path (Q-- check k--){2} Q-- not check}", false},
		{"initial {path (Q-- check k--){1,2}} == 4", true},
		{"initial {path (Q-- check k--){3,}} == 6", true},
		{"initial {path (Q-- check k--){4,}}", false},
		{"initial {path (Q-- check k--){,2}} == 4", true},
		{"initial {path (Q-- check k--)*} == 6", true},
		{"terminal {path (Q-- check k--)*} == 0", true},
		{"initial {path (Q-- check k--)? } == 2", true},
		{"initial {path (Q-- check k--){*} Q-- k--} == 8", true},
		{"initial {path -- check + -- not check} == 2", true}, // the repeat covers the move before it
		{"initial {path -- + } == 9", true},
	})
}

func TestPathFocus(t *testing.T) {
	checkGame(t, fianchettoGame, []matchCase{
		{"initial path focus P -- --", true},
		{"initial {path focus P -- --} == 2", true},
		{"initial path focus P -- -- to == g3", true},
		{"initial path focus P -- -- --", false}, // white has only two pawn moves
		{"initial path focus n --", false},       // the first move must be in focus
		{"path focus n --", true},
		{"\u22a2\u25ce\u2659 \u2015\u2015 \u2015\u2015", true},
	})
	checkGame(t, cornersGame, []matchCase{
		{"x=R path focus x a1--h1 --h8 --a8", true},
		{"flip path focus R h1--a1 --a8 --h8", true}, // the same tour, reflected
		{"path focus R a1--h1 --a8", false},
	})
	checkGame(t, enPassantGame, []matchCase{
		{"path focus Pe5 -- -- q--", false}, // the queen is not in focus
		{"path focus capture Pe5 -- -- q--", true},
		{"{path focus capture Pe5 -- -- --} == 3", true},
	})
}

func TestPathParameters(t *testing.T) {
	checkGame(t, checksGame, []matchCase{
		{"initial {path firstmatch -- *} == 9", true},
		{"initial {path lastposition (Q-- check k--)+}: ply == 6", true},
		{"initial {path max {rank k} -- +} == 8", true}, // after the first move the king is still on g8
		{"initial {path max {rank k} -- -- +} == 7", true},
		// Three places start a series of checks. Two of them are inside the first series.
		{"cql(matchcount 4) path focus Q (-- check)+", true},
		{"cql(matchcount 3) path focus Q nestban (-- check)+", false},
	})
	checkGame(t, variationGame, []matchCase{
		{"cql(variations) initial path primary P--e4", true},
		{"cql(variations) initial path primary P--d4", false},
		{"cql(variations) initial path P--d4", true},
	})
}

func TestNestban(t *testing.T) {
	const query = "path nestban -- -- --"
	checkGame(t, italianGame, []matchCase{
		// A path of three moves can start at 0. The places 1 and 2 are inside it, but its
		// end can start the next one, which is also a complete path: 3 to 6.
		{"cql(matchcount 6) path -- -- --", true},
		{"cql(matchcount 2) " + query, true},
		{query + " ply == 3", true},
		{query + " ply == 1", false},
	})
}

func TestPathStatus(t *testing.T) {
	checkGame(t, checksGame, []matchCase{
		{"path focus Q -- -- {pathcount == 2} {pathcountunfocused == 1}", true},
		{"path focus Q -- -- {pathcount == 3}", false},
		{"ply == 2 path -- -- {pathstart: ply == 2}", true},
		{"ply == 2 path -- -- {pathlastposition: ply == 4}", false}, // the path has no end yet
		{"ply == 2 path -- -- \n\n pathlastposition: ply == 4", true},
	})
}

func TestBlankLineEndsPath(t *testing.T) {
	checkGame(t, italianGame, []matchCase{
		{"initial path --\n--", true},
		{"initial path --\nnot initial", true},
		{"initial path --\n\nnot initial", false}, // the last filter is not a part of the path
	})
}

func TestLine(t *testing.T) {
	checkGame(t, checksGame, []matchCase{
		{"line --> check --> not check --> check --> not check --> check", true},
		{"line --> check --> check", false},
		{"initial line --> not check --> check", true},
		{"initial line --> check", false},
		{"initial {line --> (not check --> check)+} == 6", true},
		{"initial {line --> .*} == 10", true},
		{"initial line 10 100 --> .*", true},
		{"initial line 11 100 --> .*", false},
		{"terminal {line <-- check <-- not check+} == 4", true},
		{"terminal line <-- not check", false},
		{"initial {line --> .{3}} == 3", true},
		{"initial {line --> .{2,4}} == 4", true},
		{"initial {line lastposition --> .{3}}: ply == 2", true},
		{"initial {line singlecolor --> wtm+} == 5", true},
		{"initial {line --> wtm+} == 1", true},
		{"initial line --> move from Q --> move from k? --> check", true}, // zero moves of the king
		{"initial line --> move from Q --> move from k --> check", false},
	})
}

// A line with variations looks only at the move of the line that it follows:
// https://gadycosteff.com/cql/line.html.
func TestLineSeesOnlyItsMove(t *testing.T) {
	const game = `[FEN "8/P6k/8/8/8/8/8/K7 w - - 0 1"]
[SetUp "1"]

1. a8=Q (1. a8=B Kg7) 1... Kg7 2. Qb7+ Kg6 3. Qc7 *`
	checkGame(t, game, []matchCase{
		{"cql(variations) line --> move promote B --> .*", true},
		{"cql(variations) {line --> move promote B --> .*} == 3", true},
		{"cql(variations) {line --> move promote Q --> .*} == 6", true},
		{"cql(variations) {line --> currentposition:{move promote B} --> .*} == 6", true},
		{"{line --> move promote B --> .*}", false}, // without variations there is no bishop
	})
}

func TestConsecutiveMoves(t *testing.T) {
	// The moves Nf3, Nc6 and Bc4 occur in both lines, after different first moves.
	const game = "1. e4 (1. e3 e5 2. Nf3 Nc6 3. Bc4 a6) 1... e5 2. Nf3 Nc6 3. Bc4 h6 *"
	const pair = "cql(variations) x={find {terminal mainline}} y={find {terminal variation}} "
	checkGame(t, game, []matchCase{
		{pair + "consecutivemoves(x y) == 4", true}, // also 1... e5
		{pair + "consecutivemoves(x y) == 3", false},
		{pair + "consecutivemoves 4 10 (x y)", true},
		{pair + "consecutivemoves 5 10 (x y)", false},
		{pair + "consecutivemoves(x x) == 0", true}, // the ancestor is x itself
	})
}
