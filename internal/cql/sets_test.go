package cql

import (
	"testing"

	"github.com/lgbarn/pgn-extract-go/internal/engine"
)

// Most expected values in this file are examples from https://gadycosteff.com/cql/.

func TestDesignators(t *testing.T) {
	checkPosition(t, engine.InitialFEN, []matchCase{
		{"R == [a1,h1]", true},
		{"R == [a1,a8]", false},
		{"[Rr] == [a1,h1,a8,h8]", true},
		{"Ra1 == a1", true},
		{"Ra2", false},
		{"Ra2 == []", true},
		{"[Pp]d-e1-8 == [d2,e2,d7,e7]", true},
		{"_ == a-h3-6", true},
		{"[nb] == [b-c8,f-g8]", true},
		{"[Ak] == {A | e8}", true},
		{"[Aa_] == .", true},
		{"A[b-h2,d5,e-f7-8] == b-h2", true},
		{". == a-h1-8", true},
		{"[a1,h1,a8,h8] == {a1|h1|a8|h8}", true},
		{"[ab][12] == a-b1-2", true},
		{"[a-c]7 == a-c7", true},
		{"b[2-3] == b2-3", true},
	})
}

func TestUnicodeDesignators(t *testing.T) {
	checkPosition(t, engine.InitialFEN, []matchCase{
		{"\u2656\u265c == [a1,h1,a8,h8]", true}, // the white and the black rook
		{"\u2656a1 == a1", true},
		{"\u2659\u265fd-e1-8 == [d2,e2,d7,e7]", true},
		{"\u25a1 == a-h3-6", true},
		{"\u25b3 == a-h1-2", true},
		{"\u25b2 == a-h7-8", true},
		{"\u25ed == [a-h1-2,a-h7-8]", true},
		{"\u25a6 == a-h1-8", true},
	})
}

func TestSetOperators(t *testing.T) {
	checkPosition(t, engine.InitialFEN, []matchCase{
		{"{A & a-h2} == P", true},
		{"{R | N} == [a-b1,g-h1]", true},
		{"~A == a-h3-8", true},
		{"~[] == .", true},
		{"P in A", true},
		{"A in P", false},
		{"[] in P", true},
		{"A in {. attacked by A}", false}, // no piece protects the rooks in the corners
		{"A | ~B & Q | q == {A | {{~B} & Q} | q}", true},
	})
}

func TestSetComparisons(t *testing.T) {
	checkPosition(t, engine.InitialFEN, []matchCase{
		{"P == 8", true},
		{"8 == P", true},
		{"#P == 8", true},
		{"P > 8", false},
		{"P >= 8", true},
		{"P != 8", false},
		{"P == p", false}, // the sets, not the numbers of pieces
		{"#P == #p", true},
		{"4 <= P < 9", true},
		{"4 <= P < 8", false},
		{"Ra2 == Rb2", true}, // two empty sets
		{"Ra2 != Rb2", false},
		{"R != N", true},
		{"R == r == 2", true}, // R == (r == 2), and the value of r == 2 is 2
		{"R == r == 3", false},
	})
}

func TestDirections(t *testing.T) {
	checkPosition(t, engine.InitialFEN, []matchCase{
		{"{up 1 d4} == d5", true},
		{"{up 3 d4} == d7", true},
		{"{up 1 3 d4} == d5-7", true},
		{"{up d4} == d5-8", true},
		{"{down d4} == d1-3", true},
		{"{left 1 [d4,e5]} == [c4,d5]", true},
		{"{left [d4,e5]} == [a-c4,a-d5]", true},
		{"{right a1-8} == b-h1-8", true},
		{"{right 1 a-h2} == b-h2", true},
		{"{right 6 7 a-h2} == [g2,h2]", true},
		{"{up -2 d4} == d2", true},
		{"{right -1 1 d4} == c-e4", true},
		{"{up 0 d4} == d4", true},
		{"{vertical 3 d4} == [d1,d7]", true},
		{"{horizontal 0 1 d4} == c-e4", true},
		{"{horizontal -1 0 d4} == c-e4", true},
		{"{diagonal 1 d4} == [e5,c5,c3,e3]", true},
		{"{orthogonal d4} == [a-c4,d5-8,e-h4,d1-3]", true},
		{"{anydirection 1 d4} == {. attackedby d4 | c-e3-5 & ~d4}", true},
		{"{northeast 3 d5} == g8", true},
		{"{northwest 1 b2} == a3", true},
		{"{southwest 1 g2} == f1", true},
		{"{southeast 2 a8} == c6", true},
		{"{up 1 P} == a-h3", true},
		{"{up N} == [b2-8,g2-8]", true},
		{"{right 1 [Rq]} == [b1,e8]", true},
		{"{diagonal diagonal h1} == {light .}", true},
		{"x=3 {up x d4} == d7", true},
	})
}

func TestAttacks(t *testing.T) {
	checkPosition(t, engine.InitialFEN, []matchCase{
		{"d1->e2", true},
		{"Q->e2", true},
		{"e2->d3", true},
		{"Q->d4", false},
		{"Ng1->f3", true},
		{"{P->f3} == [g2,e2]", true},
		{"{A->f3} == [g2,e2,g1]", true},
		{"{P<-N} == [e2,d2]", true},
		{"P attacks f3", true},
		{"{P attackedby N} == [e2,d2]", true},
		{"{P attacked by N} == [e2,d2]", true},
		{"p->a5", false}, // a pawn does not attack the square in front of it
		{"{p->a6} == b7", true},
		{"a1->a1", false},
	})
	checkPosition(t, "rnbqkbnr/8/8/8/8/8/8/RNBQKBNR w KQkq - 0 1", []matchCase{
		{"Q->d8", true},
		{"Q->q", true},
		{"B->g5", true},
		{"R->b8", false},
	})
}

func TestAttackChains(t *testing.T) {
	checkPosition(t, engine.InitialFEN, []matchCase{
		{"d1->d2->d7", true},
		{"B->P->g5", true},
		{"Q->d2->d7->d8", true},
		{"h1->h2->h4->h7->h8", true},
		{"h1->g1->f1->e1", true},
		{"Q->d2->d7->e7", false},
		{"h1->h3->h7->h8", false}, // the pawn on h2 is on the way
		{"d7<-d2<-d1", true},
		{"{A->P->d7} == d1", true},
		{"{A->P->[d7,e3]} == [c1,d1]", true},
		{"{d3-7<-d2<-d1} == d3-7", true},
	})
	// The rook on e1 pins the knight.
	checkPosition(t, "4k3/8/4n3/8/8/8/8/K3R3 w - - 0 1", []matchCase{
		{"R->n->k", true},
		{"{R->n->k} == e1", true},
		{"{k<-n<-R} == e8", true},
		{"R->(n->k)", false}, // the knight does not attack its king
	})
}

func TestPins(t *testing.T) {
	// The rooks on the e-file pin each other, and the bishop pins the knight.
	const fen = "4k3/3n1r2/4r3/1B6/8/8/4R3/4K3 w - - 0 1"
	checkPosition(t, fen, []matchCase{
		{"pin", true},
		{"pin == [e2,e6,d7]", true},
		{"pin from R == e2", true},
		{"pin from A == [e2,b5]", true},
		{"pin from B through n == b5", true},
		{"pin from Q", false},
		{"pin through a == [e6,d7]", true},
		{"pin through A >= 1", true},
		{"pin through A >= 2", false},
		{"pin to K == e1", true},
		{"pin to [Kk] == [e1,e8]", true},
		{"pin through r to k == e6", true},
		{"pin to _ == []", false},
		{"pin > 2", true},
		{"pin > 3", false},
	})
}

func TestRays(t *testing.T) {
	// After 1. e4 e5 2. Nf3 Nc6.
	const fen = "r1bqkbnr/pppp1ppp/2n5/4p3/4P3/5N2/PPPP1PPP/RNBQKB1R w KQkq - 2 3"
	checkPosition(t, fen, []matchCase{
		{"ray diagonal (c6 e4 f3)", true},
		{"ray diagonal (n P N)", true},
		{"ray (e1 e4 e5 e8)", true},
		{"ray up (K P p k)", true},
		{"ray up (K _ P p _ k)", true},
		{"ray down (K P p k)", false},
		{"ray right (r b q k)", true},
		{"ray northeast (R P p p r)", true},
		{"ray diagonal (B P h6)", true},
		{"ray (Q c2)", true},
		{"ray orthogonal (K P)", true},
		{"ray (K p)", false}, // the pawn on e4 is between them
		{"{ray up (K P p k)} == e8", true},
		{"{ray vertical (P p)} == [a7,b7,d7,e5,g7,h7]", true}, // knights are on the c-file and the f-file
	})
}

func TestXray(t *testing.T) {
	const fen = "4k3/8/4n3/8/8/2B5/3P4/K3R3 w - - 0 1"
	checkPosition(t, fen, []matchCase{
		{"xray (R n k)", true},
		{"{xray (R n k)} == e8", true},
		{"xray (B P e1)", true},
		{"xray (R P k)", false},
		{"xray (R k)", false}, // the knight is between them
	})
}

func TestBetween(t *testing.T) {
	checkPosition(t, engine.InitialFEN, []matchCase{
		{"between(a1 h7) == []", true},
		{"between(a1 c3) == b2", true},
		{"between(a1 b1) == []", true},
		{"between(R r) == [a2-7,h2-7]", false}, // also the squares between a1 and h8
		{"between(a1 a8|h1) == [a2-7,b-g1]", true},
		{"between(a1 a1) == []", true},
	})
}

func TestPieceProperties(t *testing.T) {
	checkPosition(t, engine.InitialFEN, []matchCase{
		{"power A == 39", true},
		{"power [Aa] == 78", true},
		{"power K == 0", true},
		{"power _ == 0", true},
		{"power [RN] == 16", true},
		{"power [BQ]c-d1 == 12", true},
		{"type a2 == 1", true},
		{"type b8 == 2", true},
		{"type c1 == 3", true},
		{"type a8 == 4", true},
		{"type Q == 5", true},
		{"type k == 6", true},
		{"type e4 == 0", true},
		{"type P == 1", false}, // more than one square
		{"type Ra2 == 0", false},
		{"colortype q == -5", true},
		{"colortype Q == 5", true},
		{"colortype e4 == 0", true},
		{`typename e8 == "K"`, true},
		{`typename e4 == "_"`, true},
		{`piecename e8 == "k"`, true},
		{`piecename e1 == "K"`, true},
		{`piecename P == "P"`, false},
		{"pieceid e4", false},
		{"pieceid e1", true},
		{"pieceid e1 == pieceid K", true},
		{"pieceid e1 == pieceid k", false},
	})
}

func TestSquareProperties(t *testing.T) {
	checkPosition(t, engine.InitialFEN, []matchCase{
		{"rank a1 == 1", true},
		{"rank c3 == 3", true},
		{"file c3 == 3", true},
		{"file h8 == 8", true},
		{"rank R == 1", false}, // two squares
		{"file [] == 0", false},
		{"makesquare(1 4) == a4", true},
		{`makesquare "b3" == b3`, true},
		{"makesquare(2 + 3 3 + 4) == e7", true},
		{"makesquare(9 1)", false},
		{"makesquare(1 0)", false},
		{`makesquare "i3"`, false},
		{"light B == f1", true},
		{"dark B == c1", true},
		{"{dark .} == {diagonal 0 7 diagonal 0 7 a1}", true},
		{"{light .} == 32", true},
	})
}

func TestIteration(t *testing.T) {
	// The four pieces on the h-file attack the king. The rooks attack only two of them.
	checkPosition(t, "2k5/R6B/7n/5K2/7N/7q/8/7R w - - 0 1", []matchCase{
		{"{square x in h1-8 x->K} == [h3,h4,h6,h7]", true},
		{"{square x in h1-8 {R->x x->K}} == [h3,h7]", true},
	})
	checkPosition(t, "4k3/r6P/7r/8/7N/3n3q/8/R2K3R w - - 0 1", []matchCase{
		{"{square x in h1-8 r->x} == [h4,h5,h7]", true},
		{"square all x in P N->x", false},
		{"square all x in Pa1 N->x", true}, // there is no pawn on a1
		{"square all x in n k->x", false},
		{"square all x in [Rr] power x == 5", true},
		{"{piece x in [Rr] x->_} == [a1,h1,a7,h6]", true},
		{"piece all x in A x->_", true},
		{"piece all x in A x->a", false},
		{"{piece x in . type x == 6} == [d1,e8]", true}, // only squares with a piece count
		{"{square x in . type x == 0} == _", true},
		{"{x[element]R x->r} == a1", true},
		{"{[Aa]x[element]R x->r} == a1", true},
		{"[forall]x[element]R x->_", true},
		{"[forall]x[element]R x->r", false},
		{"[forall][Aa]x[element]R x->_", true},
		{"{\u25edx\u220aR x\u2192r} == a1", true},
		{"\u2200x\u220aR x\u2192r", false},
	})
}

func TestPawnStructures(t *testing.T) {
	// White: a2, c2, c4, e5, f4, h6. Black: a7, d7, e6, g7.
	checkPosition(t, "4k3/p2p2p1/4p2P/4P3/2P2P2/8/P1P5/4K3 w - - 0 1", []matchCase{
		{"passedpawns == []", true},
		{"isolatedpawns == [a2,c2,c4,h6,a7,g7]", true},
		{"doubledpawns == [c2,c4]", true},
		{"connectedpawns == [e5,f4,d7,e6]", true},
	})
	checkPosition(t, "4k3/p7/7P/2p5/2P5/3p4/8/4K3 w - - 0 1", []matchCase{
		{"passedpawns == [h6,d3,a7]", true},
		{"passedpawns & P == h6", true},
	})
}

func TestMatesWithoutWaste(t *testing.T) {
	tests := []struct {
		name, fen string
		cases     []matchCase
	}{
		{
			// Each square beside the king has one guard, and all pieces take part.
			"ideal mate", "8/8/8/8/8/1K6/8/k1Q5 b - - 0 1",
			[]matchCase{{"mate", true}, {"puremate", false}},
		},
		{
			"two rooks", "k6R/6R1/8/8/8/8/8/4K3 b - - 0 1",
			[]matchCase{
				{"mate", true},
				{"puremate == [a8,g7,h8]", true},
				{"modelmate == [a8,g7,h8]", true},
				{"idealmate", false}, // the white king does not take part
			},
		},
		{
			"a knight that does nothing", "k6R/6R1/8/8/8/8/8/4K2N b - - 0 1",
			[]matchCase{{"puremate == [a8,g7,h8]", true}, {"modelmate", false}},
		},
		{
			"two guards for one square", "k6R/6R1/8/8/5B2/8/8/4K3 b - - 0 1",
			[]matchCase{{"mate", true}, {"puremate", false}},
		},
		{
			// The knight gives check, and black pieces block all squares beside the king.
			"smothered mate", "6rk/5Npp/8/8/8/8/8/6K1 b - - 0 1",
			[]matchCase{{"puremate == [f7,g8,g7,h7,h8]", true}, {"modelmate", true}, {"idealmate", false}},
		},
		{
			"no mate", "k6R/8/8/8/8/8/8/4K3 b - - 0 1",
			[]matchCase{{"mate", false}, {"puremate", false}, {"modelmate", false}, {"idealmate", false}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) { checkPosition(t, tt.fen, tt.cases) })
	}
}

func TestStalematesWithoutWaste(t *testing.T) {
	tests := []struct {
		name, fen string
		cases     []matchCase
	}{
		{
			"the queen alone", "k7/8/1Q6/8/8/8/8/4K3 b - - 0 1",
			[]matchCase{
				{"stalemate", true},
				{"purestalemate == [a8,b6]", true},
				{"modelstalemate == [a8,b6]", true},
				{"idealstalemate", false}, // the white king does not take part
			},
		},
		{
			"the king and a pawn", "4k3/4P3/4K3/8/8/8/8/8 b - - 0 1",
			[]matchCase{{"purestalemate == [e8,e7,e6]", true}, {"idealstalemate == [e8,e7,e6]", true}},
		},
		{
			"two guards for b8", "k7/8/1Q6/4B3/8/8/8/4K3 b - - 0 1",
			[]matchCase{{"stalemate", true}, {"purestalemate", false}},
		},
		{
			"a blocked pawn takes part", "k7/8/1Q6/8/8/7p/7P/7K b - - 0 1",
			[]matchCase{{"purestalemate == [a8,b6,h3]", true}, {"modelstalemate", true}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) { checkPosition(t, tt.fen, tt.cases) })
	}
}
