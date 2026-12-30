package cql

import "testing"

func TestPawnWeaknesses(t *testing.T) {
	tests := []struct {
		name, fen string
		cases     []matchCase
	}{
		// The black pawn on c5 controls d4, and the pawn on e4 cannot protect d3 any more.
		{"backward pawn", "4k3/8/8/2p5/4P3/3P4/8/4K3 w - - 0 1", []matchCase{{"backwardpawns == d3", true}}},
		{"nothing controls the next square", "4k3/8/8/8/4P3/3P4/8/4K3 w - - 0 1", []matchCase{{"backwardpawns", false}}},
		{"another pawn can protect it", "4k3/8/8/2p5/4P3/3P4/2P5/4K3 w - - 0 1", []matchCase{{"backwardpawns & d3", false}}},
		{"a pawn on the same rank", "4k3/8/8/2p5/8/3PP3/8/4K3 w - - 0 1", []matchCase{{"backwardpawns & d3", false}}},
		{"an isolated pawn is not backward", "4k3/8/8/2p5/8/3P4/8/4K3 w - - 0 1", []matchCase{{"backwardpawns", false}}},
		{"black pawn", "4k3/8/3p4/4p3/2P5/8/8/4K3 w - - 0 1", []matchCase{{"backwardpawns == d6", true}}},

		// The example of https://www.chessprogramming.org/Hanging_Pawns.
		{"hanging pawns", "8/pp3ppp/4p3/8/2PP4/8/P4PPP/8 w - - 0 1", []matchCase{{"hangingpawns == [c4, d4]", true}}},
		{"one of them went on", "8/pp3ppp/4p3/8/2P5/3P4/P4PPP/8 w - - 0 1", []matchCase{{"hangingpawns", false}}},
		{"a pawn beside them", "8/pp3ppp/4p3/8/2PP4/4P3/P5PP/8 w - - 0 1", []matchCase{{"hangingpawns", false}}},
		{"an enemy pawn on the file", "8/pp1p1ppp/4p3/8/2PP4/8/P4PPP/8 w - - 0 1", []matchCase{{"hangingpawns", false}}},
		{"black hanging pawns", "8/p4ppp/8/2pp4/8/4P3/PP3PPP/8 w - - 0 1", []matchCase{{"hangingpawns == [c5, d5]", true}}},

		// The example of https://www.chessprogramming.org/Pawn_Islands.
		{"islands", "8/8/pp1pp1pp/8/8/PPP2PPP/8/8 w - - 0 1", []matchCase{
			{"pawnislands black == 3", true}, {"pawnislands white == 2", true},
			{"flipcolor pawnislands white == 3", true},
		}},
		{"no pawns", "4k3/8/8/8/8/8/8/4K3 w - - 0 1", []matchCase{{"pawnislands white == 0", true}}},
		{"each second file", "4k3/8/8/8/8/8/P1P1P1P1/4K3 w - - 0 1", []matchCase{{"pawnislands white == 4", true}}},
		{"doubled pawns are one island", "4k3/8/8/8/8/P7/P7/4K3 w - - 0 1", []matchCase{{"pawnislands white == 1", true}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) { checkPosition(t, tt.fen, tt.cases) })
	}
	checkErrors(t, map[string]string{
		"pawnislands == 2":   `expected "white" or "black"`,
		"halfopenfiles & R":  `expected "white" or "black"`,
		"pawnislands both>1": `expected "white" or "black"`,
	})
}

func TestFiles(t *testing.T) {
	checkPosition(t, "4k3/pp3ppp/8/8/8/8/PPP3P1/4K3 w - - 0 1", []matchCase{
		{"openfiles == [d-e][1-8]", true},
		{"halfopenfiles white == [f1-8, h1-8]", true},
		{"halfopenfiles black == c[1-8]", true},
		{"flipcolor {halfopenfiles white == c[1-8]}", true},
	})
	checkPosition(t, "4k3/8/8/8/8/8/8/4K3 w - - 0 1", []matchCase{
		{"openfiles == .", true}, {"halfopenfiles white", false},
	})
}

func TestOutposts(t *testing.T) {
	tests := []struct {
		name, fen, query string
		want             bool
	}{
		{"knight with a pawn behind it", "4k3/pp6/8/3N4/4P3/8/8/4K3 w - - 0 1", "outposts == d5", true},
		{"a pawn can still attack it", "4k3/2p5/8/3N4/4P3/8/8/4K3 w - - 0 1", "outposts", false},
		{"the enemy pawn has gone past", "4k3/8/8/3N4/2p1P3/8/8/4K3 w - - 0 1", "outposts == d5", true},
		{"no pawn protects it", "4k3/8/8/3N4/8/8/8/4K3 w - - 0 1", "outposts", false},
		{"third rank", "4k3/8/8/8/8/3N4/4P3/4K3 w - - 0 1", "outposts", false},
		{"fourth rank", "4k3/8/8/8/3N4/4P3/8/4K3 w - - 0 1", "outposts == d4", true},
		{"seventh rank", "4k3/3R4/4P3/8/8/8/8/4K3 w - - 0 1", "outposts == d7", true},
		{"eighth rank", "3R3k/4P3/8/8/8/8/8/4K3 b - - 0 1", "outposts", false},
		{"black knight", "4k3/8/8/2p5/3n4/8/8/4K3 w - - 0 1", "outposts == d4", true},
		{"black on its sixth rank", "4k3/8/8/8/4p3/3n4/8/6K1 w - - 0 1", "outposts == d3", true},
		{"black on its third rank", "4k3/2p5/3n4/8/8/8/8/4K3 w - - 0 1", "outposts", false},
		{"pawns and kings do not count", "4k3/8/8/2PK4/1P2P3/8/8/8 w - - 0 1", "outposts", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) { checkPosition(t, tt.fen, []matchCase{{tt.query, tt.want}}) })
	}
}

func TestBishops(t *testing.T) {
	// c1 and d8 are dark squares, and f1 and c8 are light squares.
	checkPosition(t, "2bqk3/8/8/8/8/8/8/2B1KB2 w - - 0 1", []matchCase{
		{"bishoppair == [c1, f1]", true}, {"oppositebishops", false},
	})
	checkPosition(t, "2b1k3/8/8/8/8/8/8/2B1K3 w - - 0 1", []matchCase{{"oppositebishops", true}, {"bishoppair", false}})
	checkPosition(t, "2b1k3/8/8/8/8/8/8/4KB2 w - - 0 1", []matchCase{{"oppositebishops", false}})
	checkPosition(t, "2b1k3/8/8/8/8/8/8/B1B1K3 w - - 0 1", []matchCase{{"oppositebishops", false}, {"bishoppair", false}})
	checkPosition(t, "4k3/8/8/8/8/8/8/2B1K3 w - - 0 1", []matchCase{{"oppositebishops", false}})
}

func TestCastled(t *testing.T) {
	const game = "1. e4 e5 2. Nf3 d6 3. Bc4 Be6 4. O-O Nc6 5. d3 Qd7 6. a3 O-O-O 7. a4 Kb8 *"
	checkGame(t, game, []matchCase{
		{"position 6 : castled", false},
		{"position 7 : castled == g1", true},
		{"position 7 : castled o-o-o", false},
		{"position 11 : oppositecastling", false},
		{"position 12 : castled == [g1, c8]", true},
		{"position 12 : castled o-o == g1", true},
		{"position 12 : castled o-o-o == c8", true},
		{"position 12 : oppositecastling", true},
		{"terminal castled o-o-o == b8", true}, // the king went on after it castled
	})
	checkGame(t, "1. e4 e5 2. Nf3 Nf6 3. Bc4 Bc5 4. O-O O-O *", []matchCase{
		{"terminal castled == [g1, g8]", true}, {"oppositecastling", false},
	})
}

func TestSymmetrical(t *testing.T) {
	checkGame(t, "1. e4 e5 2. Nf3 Nc6 *", []matchCase{
		{"position 0 : symmetrical", true},
		{"position 1 : symmetrical", false},
		{"position 2 : symmetrical", true},
		{"position 4 : symmetrical", false}, // the knights are on f3 and c6
	})
}

func TestRepetition(t *testing.T) {
	const shuffle = "1. Nf3 Nf6 2. Ng1 Ng8 3. Nf3 Nf6 4. Ng1 Ng8 *"
	checkGame(t, shuffle, []matchCase{
		{"position 0 : repetition == 1", true},
		{"position 4 : repetition == 2", true},
		{"position 5 : repetition == 2", true},
		{"position 8 : repetition == 3", true},
		{"repetition >= 4", false},
		{"position 8 : halfmoveclock == 8", true},
	})
	checkGame(t, "1. e4 e5 2. Nf3 Nf6 3. Ng1 Ng8 4. Nf3 Nf6 5. Ng1 Ng8 *", []matchCase{
		{"position 2 : halfmoveclock == 0", true},
		{"position 3 : halfmoveclock == 1", true},
		{"terminal repetition == 3", true}, // no pawn can take e5 or e4 after 1. e4 e5
	})
	// After 1... d5 White can take en passant, so this position does not come back.
	checkGame(t, `[FEN "4k1n1/3p4/8/4P3/8/8/8/4K1N1 b - - 0 1"]`+"\n\n1... d5 2. Nf3 Nf6 3. Ng1 Ng8 4. Nf3 Nf6 5. Ng1 Ng8 *", []matchCase{
		{"position 5 : repetition == 1", true},
		{"terminal repetition == 2", true},
	})
	// The kings move, so the right to castle is lost.
	checkGame(t, `[FEN "r3k3/8/8/8/8/8/8/4K2R w Kq - 0 1"]`+"\n\n1. Ke2 Ke7 2. Ke1 Ke8 3. Ke2 Ke7 4. Ke1 Ke8 *", []matchCase{
		{"position 4 : repetition == 1", true},
		{"terminal repetition == 2", true},
	})
}

func TestMobility(t *testing.T) {
	checkPosition(t, "4k3/8/8/3p4/8/8/3R4/4K3 w - - 0 1", []matchCase{
		{"mobility R == 11", true}, // a2-c2, e2-h2, d1, and d3-d5
	})
	checkPosition(t, "4k3/8/8/8/8/8/P7/N3K3 w - - 0 1", []matchCase{
		{"mobility N == 2", true},
		{"mobility P == 2", true},
		{"mobility [NP] == 4", true},
		{"mobility Q == 0", true},
	})
	checkPosition(t, "4k3/8/8/8/8/1p1p4/2P5/4K3 w - - 0 1", []matchCase{
		{"mobility P == 4", true}, // c3, c4, and both captures
	})
	checkPosition(t, "4k3/8/8/8/2n5/8/2P5/4K3 w - - 0 1", []matchCase{{"mobility P == 1", true}})
	checkPosition(t, "4k3/8/8/8/8/2n5/2P5/4K3 w - - 0 1", []matchCase{{"mobility P == 0", true}})
	checkGame(t, `[FEN "4k3/3p4/8/4P3/8/8/8/4K3 b - - 0 1"]`+"\n\n1... d5 *", []matchCase{
		{"position 0 : mobility P == 1", true},
		{"position 1 : mobility P == 2", true}, // e6, and en passant on d6
	})
}

func TestSignature(t *testing.T) {
	checkPosition(t, "4k2r/8/8/8/8/8/P7/R3K3 w - - 0 1", []matchCase{
		{`signature == "KRPvKR"`, true},
		{`signature == "KRvKRP"`, false},
		{`flipcolor signature == "KRvKRP"`, true},
		{`signature ~~ "^KR(P*)vKR$"`, true},
	})
	checkGame(t, "*", []matchCase{{`signature == "KQRRBBNNPPPPPPPPvKQRRBBNNPPPPPPPP"`, true}})
}
