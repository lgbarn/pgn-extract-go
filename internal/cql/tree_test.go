package cql

import "testing"

func TestPlaceInGame(t *testing.T) {
	checkGame(t, italianGame, []matchCase{
		{"cql(matchcount 1) initial", true},
		{"initial == initialposition", true},
		{"cql(matchcount 1) terminal", true},
		{"terminal ply == 8", true},
		{"initial ply == 0", true},
		{"ply == 9", false},
		{"initial movenumber == 1", true},
		{"ply == 1 movenumber == 1", true}, // after 1. e4 it is still move 1
		{"ply == 2 movenumber == 2", true},
		{"cql(matchcount 9) ply == positionid", true},
		{"cql(matchcount 9) mainline", true},
		{"variation", false},
		{"position 3: N & f3", true},
		{"position 2: N & f3", false},
		{"position 9", false},
		{"position -1", false},
		{"position ply + 1 == child", true},
		{"cql(matchcount 9) currentposition == position ply", true},
	})
}

func TestStartNumbers(t *testing.T) {
	const game = `[FEN "4k3/8/8/8/8/8/8/4K2R b K - 3 40"]
[SetUp "1"]

40... Kd7 41. O-O *`
	checkGame(t, game, []matchCase{
		{"initial movenumber == 40 ply == 0", true},
		{"ply == 1 movenumber == 41", true},
		{"initial btm", true},
		{"ply == 1 wtm", true},
		{"ply == 1 sidetomove == 1", true},
		{"initial sidetomove == -1", true},
		{"initial sidetomove == black", true},
		{"initial sidetomove == white", false},
	})
}

// The game is 1. e4 (1. d4 d5 (1... Nf6 2. c4) 2. c4) 1... e5 2. Nf3 (2. f4 exf4 3. Nf3)
// 2... Nc6, with 5 positions in the main line, 5 in the first variation and 3 in the last.
func TestVariations(t *testing.T) {
	checkGame(t, variationGame, []matchCase{
		{"cql(variations matchcount 13) .", true},
		{"cql(matchcount 5) .", true},
		{"cql(variations matchcount 5) mainline", true},
		{"cql(variations matchcount 8) variation", true},
		{"cql(variations matchcount 8) depth > 0", true},
		{"cql(variations matchcount 2) depth == 2", true},
		{"depth == 1", false},
		{"cql(variations matchcount 4) terminal", true},
		{"cql(variations matchcount 3) secondary", true},
		{"cql(variations matchcount 9) primary", true},
		{"cql(variations) initial countmoves -- == 2", true},
		{"cql(variations) initial child(1): Pd4", true},
		{"cql(variations) initial child(0): Pe4", true},
		{"cql(variations) initial child(2)", false},
		{"cql(variations) initial child == child(0)", true},
		{"cql(variations) Pd4 nf6 parent: {Pd4 pd7}", true},
		{"cql(variations) initial parent", false},
		// White starts each of the variations except 1... Nf6, which is inside another one.
		{"cql(variations matchcount 5) virtualmainline", true},
	})
	checkGame(t, "1. e4 (1. d4 d5) 1... c5 (1... e5 2. Nf3 (2. f4 d6) 2... d6) *", []matchCase{
		{"cql(variations matchcount 6) virtualmainline", true}, // the start, e4, c5, e5, Nf3, d6
		{"cql(variations) virtualmainline Pf4", false},
		{"cql(variations) virtualmainline Pd4", false},
		{"cql(variations matchcount 4) try", true}, // d4, d5, f4, d6
	})
}

// The king cannot go to e3, so the main line ends after 1... e5. The moves of the variation
// then get the next numbers.
func TestNumbersAfterAnIllegalMove(t *testing.T) {
	checkGame(t, "1. e4 e5 2. Ke3 (2. Nf3 Nc6) *", []matchCase{
		{"cql(variations) position 2: {pe5 mainline}", true},
		{"cql(variations) position 3: {Nf3 variation}", true},
		{"cql(variations) position 4: {nc6 variation}", true},
		{"cql(variations) position 5", false},
	})
}

func TestPositionRelations(t *testing.T) {
	const pair = "cql(variations) initial x={find {depth == 2 terminal}} y={find {mainline Nf3}} "
	checkGame(t, variationGame, []matchCase{
		{pair + "x: {Pc4 nf6} y: ply == 3", true},
		{pair + "lca(x y) == initialposition", true},
		{pair + "distance(x y) == 6", true},
		{pair + "distance(x x) == 0", true},
		{pair + "distance(initialposition y) == 3", true},
		{pair + "ancestor(initialposition y)", true},
		{pair + "ancestor(y initialposition)", false},
		{pair + "ancestor(y y)", false},
		{pair + "ancestor(x y)", false},
		{pair + "descendant(y initialposition)", true},
		{pair + "descendant(x y)", false},
		{pair + "initialposition [<] y", true},
		{pair + "y [<] y", false},
		{pair + "y [<=] y", true},
		{pair + "y [>] initialposition", true},
		{pair + "y [>=] x", false},
		{pair + "{initialposition [<] y}: ply == 0", true}, // the value is the left side
		{pair + "initialposition \u227a y", true},
		{pair + "y \u227d y", true},
		{pair + "x < y", false}, // the number of the variation is higher
		{pair + "x > y", true},
	})
}

func TestPositionIntersection(t *testing.T) {
	// The example of https://gadycosteff.com/cql/intersection.html.
	checkGame(t, "1. e4 e5 2. Nf3 Nc6 *", []matchCase{
		{"x=position 0 y=position 2 {x & y} == ~[e2,e4,e7,e5]", true},
		{"x=position 0 y=position 2 {x & y} == 60", true},
		{"x=position 0 y=position 1 {x & y} == 60", false},
		{"x=position 3 y=position 3 {x & y} == .", true},
	})
}

func TestAtPosition(t *testing.T) {
	checkGame(t, italianGame, []matchCase{
		{"initial child: Pe4", true},
		{"initial child: child: Pe4 & pe5", false}, // the two squares are not the same
		{"initial child: child: {Pe4 pe5}", true},
		{"parent: parent: initial", true},
		{"initial parent: check", false},
		{"cql(matchcount 8) 0 < parent: #A", true},
		{"cql(matchcount 1) 5 != parent: #A initial", true}, // != matches without a value
		{"initial 5 == parent: #A", false},
		{"cql(matchcount 9) initialposition: ply == 0", true},
	})
	// A piece variable stands for the piece also at another position.
	checkGame(t, promotionGame, []matchCase{
		{"initial S=currentposition piece x in Pa7 {find {x & a8 S: x == a7}}", true},
		{"initial S=currentposition piece x in Pa7 {find {x & a8 S: x == a8}}", false},
	})
}

func TestFind(t *testing.T) {
	checkGame(t, checksGame, []matchCase{
		{"initial find check", true},
		{"initial {find check}: ply == 1", true},
		{"ply == 2 {find check}: ply == 3", true},
		{"ply == 3 {find check}: ply == 3", true}, // the current position counts
		{"initial find mate", false},
		{"initial {find all check} == 4", true},
		{"initial find all check > 3", true},
		{"initial find all check > 4", false},
		{"initial find all mate", false},
		{"initial {find 0 1000 mate} == 0", true},
		{"initial find 4 check", true},
		{"initial find 3 check", false},
		{"initial find 1 3 check", false},
		{"terminal {find <-- not check}: ply == 8", true},
		{"terminal {find <-- all check} == 4", true},
		{"terminal {find quiet all <-- check} == 4", true},
		{"ply == 3 {find <-- all check} == 2", true},
		{"initial {find <-- all check}", false},
	})
	// The main line comes before its variations.
	checkGame(t, variationGame, []matchCase{
		{"cql(variations) initial {find Nf3}: mainline", true},
		{"cql(variations) initial {find Pc4}: depth == 1", true},
		{"cql(variations) initial {find all Nf3} == 3", true},
		{"cql(variations) initial {find all Pc4} == 2", true},
		{"cql(variations) terminal nc6 {find <-- all Pd4}", false}, // back to the start, not to other lines
	})
}

func TestEcho(t *testing.T) {
	// The position after 3. Ng1 Ng8 is the start position again.
	const game = "1. Nf3 Nf6 2. Ng1 Ng8 3. e4 *"
	const same = "{source & target} == . "
	checkGame(t, game, []matchCase{
		{"echo(source target) {" + same + "}", true},
		{"cql(matchcount 2) echo(source target) {" + same + "}", true}, // 0 with 4, and 4 with 0
		{"cql(matchcount 1) echo(source target) {source < target " + same + "}", true},
		{"cql(matchcount 1) echo(source target) {" + same + "ply == 4 source: ply == 0}", true},
		{"echo(source target) {" + same + "distance(source target) == 4}", true},
		{"echo(source target) {" + same + "distance(source target) == 3}", false},
		{"cql(matchcount 6) echo(source target) in all {" + same + "}", true}, // each one with itself
		{"initial 5 == echo(source target) distance(source target)", true},    // the maximum
		{"echo quiet (source target) {" + same + "}", true},
	})
}
