package cql

import (
	"testing"

	"github.com/lgbarn/pgn-extract-go/internal/engine"
)

const (
	italianGame = "1. e4 e5 2. Nf3 Nc6 3. Bc4 Bc5 4. O-O Nf6 *"

	// A pawn takes another one en passant, and a knight takes the pawn back.
	enPassantGame = "1. e4 a6 2. e5 d5 3. exd6 Nc6 4. dxc7 Qxc7 *"

	// White has a queen, a rook and a knight from three pawns. The last move is mate.
	promotionGame = `[FEN "8/PPP4k/8/8/8/8/8/K7 w - - 0 1"]
[SetUp "1"]

1. a8=Q Kg7 2. b8=R Kf7 3. c8=N Kf6 *`

	longCastlingGame = "1. d4 d5 2. Nc3 Nc6 3. Bf4 Bf5 4. Qd2 Qd7 5. O-O-O O-O-O *"

	mateGame = "1. f3 e5 2. g4 Qh4# 0-1"

	variationGame = `1. e4 (1. d4 d5 (1... Nf6 2. c4) 2. c4) 1... e5 2. Nf3 (2. f4 exf4 3. Nf3) 2... Nc6 *`

	nullMoveGame = "1. e4 -- 2. d4 e5 *"
)

func TestMoveBetweenSquares(t *testing.T) {
	checkGame(t, italianGame, []matchCase{
		{"e2--e4", true},
		{"e2--e3", false},
		{"cql(matchcount 1) e2--e4", true},
		{"initial N--", false}, // only the next move counts
		{"cql(matchcount 8) --", true},
		{"cql(matchcount 1) N--c6", false}, // the knight that moves to c6 is black
		{"cql(matchcount 1) n--c6", true},
		{"cql(matchcount 1) n--f6", true},
		{"cql(matchcount 2) n--", true},
		{"cql(matchcount 4) A--", true},
		{"A--a", false},
		{"[x]", false},
		{"cql(matchcount 2) [Bb]--c4|c5", true},
		{"cql(matchcount 7) ~B--", true},
		{"x=up 2 Pe2 Pe2--x", true},
		{"\u2659\u2015\u2015e4", true}, // the documentation uses these signs
		{"terminal --", false},
	})
}

func TestCaptures(t *testing.T) {
	checkGame(t, enPassantGame, []matchCase{
		{"cql(matchcount 3) [x]", true},
		{"cql(matchcount 2) P[x]", true},
		{"cql(matchcount 2) --[Aa]", true}, // the square is empty when a pawn takes en passant
		{"P[x]p", true},
		{"q[x]Pc7", true},
		{"P[x]q", false},
		{"P\u00d7pc7", true},
	})
}

func TestEnPassant(t *testing.T) {
	checkGame(t, enPassantGame, []matchCase{
		{"--(enpassant)", true},
		{"cql(matchcount 1) enpassant", true},
		{"enpassant enpassantsquare == d5 to == d6 from == e5", true},
		{"cql(matchcount 8) enpassantsquare == []", true},
		{"cql(matchcount 1) legal --(enpassant)", true},
		{"legal --(enpassant) d5 & p", true},
		{"legal --(enpassant) c7 & P", false},
	})
}

func TestPromotions(t *testing.T) {
	checkGame(t, promotionGame, []matchCase{
		{"cql(matchcount 3) --=A", true},
		{"--=Q", true},
		{"--=q", true}, // the color has no meaning
		{"--=B", false},
		{"cql(matchcount 2) --=[RBN]", true},
		{`cql(matchcount 2) --="RBN"`, true},
		{"P--a8=Q", true},
		{"P--b8=Q", false},
		{"P--=N({N & c8})", true},
		{"cql(matchcount 1) legal P--=N P == 1 wtm", true},
		{`x="NB" P--=x`, true},
		{`x="B" P--=x`, false},
	})
}

func TestMoveTargets(t *testing.T) {
	checkGame(t, italianGame, []matchCase{
		{"--(ply == 1)", true},
		{"P--e4(p attackedby A)", false},
		{"x=N--(to) x == f3", true},
		{"x=N--(to) x == c3", false},
		{"cql(matchcount 1) x=A--(from) x == f1", true},
		{"--(--(--(N--f3)))", false}, // the third move is Nf3, not the fourth
		{"--(--(N--f3))", true},
		{"N--f3(n--c6(B--c4))", true},
		{"N--f3(n--c6(B--b5))", false},
	})
	checkGame(t, mateGame, []matchCase{
		{"q--h4(mate)", true},
		{"q--h4(check mate q->K)", true},
		{"q--h4(stalemate)", false},
		{"P--(mate)", false},
	})
}

func TestCastling(t *testing.T) {
	checkGame(t, italianGame, []matchCase{
		{"--(o-o)", true},
		{"--(o-o-o)", false},
		{"--(castle)", true},
		{"cql(matchcount 1) o-o", true},
		{"cql(matchcount 1) castle", true},
		{"K--g1", true}, // castling is a move of the king and of the rook
		{"R--f1", true},
		{"R--g1", false},
		{"K--f1", false},
	})
	checkGame(t, longCastlingGame, []matchCase{
		{"cql(matchcount 2) o-o-o", true},
		{"o-o", false},
		{"o-o-o from == [e1,a1] to == [c1,d1]", true},
		{"o-o-o from == [e8,a8] to == [c8,d8]", true},
		{"o-o-o from == [e8,a8] to == [c1,d1]", false},
	})
}

// The squares of a castling move depend on the move filter around them. The expected
// values come from https://gadycosteff.com/cql/contextualcastling.html.
func TestSquaresOfCastling(t *testing.T) {
	const beforeCastling = "cql(matchcount 1) ply == 6 "
	checkGame(t, italianGame, []matchCase{
		{beforeCastling + "x=--(from) x == [h1,e1]", true},
		{beforeCastling + "x=h1--(from) x == h1", true},
		{beforeCastling + "x=R--(from) x == h1", true},
		{beforeCastling + "x=--f1(from) x == h1", true},
		{beforeCastling + "x=R--f1(from) x == h1", true},
		{beforeCastling + "x=K--(from) x == e1", true},
		{beforeCastling + "x=K--(to) x == g1", true},
		{beforeCastling + "x=--(currentposition:from) x == [h1,e1]", true},
		{beforeCastling + "x=R--(currentposition:from) x == [h1,e1]", true},
		{beforeCastling + "path R-- x=to x == f1", true},
		{beforeCastling + "path K-- x=from x == e1", true},
		{beforeCastling + "path focus R -- x=from x == h1", true},
		{beforeCastling + "path focus R -- x=from x == [h1,e1]", false},
	})
}

func TestNullMove(t *testing.T) {
	checkGame(t, nullMoveGame, []matchCase{
		{"cql(matchcount 1) nullmove", true},
		{"nullmove from == e8 to == e8", true},
		{"--(nullmove)", true},
		{"move null", true},
		{"move null from k", true},
		{"nullmove ply == 2", true},
	})
	checkGame(t, italianGame, []matchCase{{"nullmove", false}, {"move null", false}})
}

func TestLegalMoveFilters(t *testing.T) {
	checkGame(t, italianGame, []matchCase{
		{"cql(matchcount 1) legal --(o-o) ply == 6", true},
		{"legal --(o-o) ply == 4", false}, // the bishop is still on f1
		{"initial legal N--", true},
		{"initial legal R--", false},
		{"initial legal --e4", true},
		{"initial legal e4--", false},
		{"initial countmoves legal -- == 20", true},
		{"initial countmoves -- == 1", true},
		{"initial countmoves R-- == 0", true},
		{"initial countmoves legal N-- == 4", true},
		{"terminal countmoves -- == 0", true},
	})
	// The knight is pinned, so its moves are only pseudolegal.
	checkPosition(t, "4k3/4r3/8/8/8/8/4N3/4K3 w - - 0 1", []matchCase{
		{"legal N--", false},
		{"pseudolegal N--", true},
		{"countmoves pseudolegal N-- == 6", true},
		{"countmoves legal N-- == 0", true},
		{"countmoves legal K-- == 4", true}, // d1, f1, d2, f2
		{"countmoves pseudolegal K-- == 4", true},
	})
	checkPosition(t, "7k/P7/8/8/8/8/8/K7 w - - 0 1", []matchCase{
		{"countmoves legal P-- == 1", true}, // the four pieces of a promotion count as one move
		{"countmoves legal -- == 4", true},
	})
	checkPosition(t, "r3k2r/8/8/8/8/8/8/R3K2R w Kq - 0 1", []matchCase{
		{"legal --(o-o)", true},
		{"legal --(o-o-o)", false},
		{"legal --(castle)", true},
	})
}

func TestCurrentMove(t *testing.T) {
	checkGame(t, italianGame, []matchCase{
		{"initial currentmove --", false},
		{"cql(matchcount 8) currentmove --", true},
		{"currentmove N--f3 ply == 3", true},
		{"currentmove N--f3 ply == 4", false},
		{"cql(matchcount 4) currentmove A--", true},
		{"currentmove --(o-o)", true},
		{"currentmove [x]", false},
	})
	checkGame(t, enPassantGame, []matchCase{
		{"cql(matchcount 6) not currentmove [x]", true}, // nine positions, and three captures
		{"currentmove q[x]P", true},
	})
}

func TestMoveFilter(t *testing.T) {
	checkGame(t, italianGame, []matchCase{
		{"move from P to e4", true},
		{"move from P to e3", false},
		{"initial move from . == e2", true},
		{"initial move to . == e4", true},
		{"cql(matchcount 1) move o-o", true},
		{"move o-o-o", false},
		{"move castle from Ke1 to g1", true},
		{"move castle from R", false}, // the old filter sees only the king
		{"cql(matchcount 1) move previous from n to f6", true},
		{"move previous to _ from [Nn]", true},
		{"initial move previous", false},
		{"cql(matchcount 1) move legal o-o", true},
		{"initial move legal count == 20", true},
		{"initial move legal from N count == 4", true},
		{"initial move legal from K count == 0", true},
		{"initial move to . from N legal == [a3,c3,f3,h3]", true},
		{"initial move to . from N legal > 3", true},
		{"move capture .", false},
		{"cql(matchcount 9) move legal", true},
		{"cql(matchcount 8) move primary", true},
	})
	checkGame(t, enPassantGame, []matchCase{
		{"move enpassant", true},
		{"move enpassantsquare d5", true},
		{"move enpassantsquare d4", false},
		{"move enpassant from Pe5 to d6 capture p", true},
		{"cql(matchcount 1) move legal enpassant", true},
		{"cql(matchcount 1) move capture q == []", false},
		{"move capture P == c7", true},
	})
	checkGame(t, promotionGame, []matchCase{
		{"cql(matchcount 3) move promote A", true},
		{"cql(matchcount 1) move promote r", true},
		{"move from Pc7 promote [BN]", true},
		{"move from Pc7 promote [BR]", false},
	})
}

func TestDiscoveredCheckExample(t *testing.T) {
	// The bishop moves and gives a check. The rook behind it also gives check.
	const game = `[FEN "2k5/8/8/8/8/2B5/2R5/K7 w - - 0 1"]
[SetUp "1"]

1. Bf6 Kd7 2. Rd2+ *`
	checkGame(t, game, []matchCase{
		{"cql(matchcount 1) {A & ~move to . previous} attacks k", true},
		{"{A & ~move to . previous} attacks k ply == 1", true},
		{"{A & ~move to . previous} attacks k ply == 3", false},
		{"check ply == 3", true},
	})
}

// Official CQL allows only the kind of the move after "legal", such as (o-o).
func TestFiltersAfterPossibleMoves(t *testing.T) {
	checkPosition(t, "6rk/6pp/7N/8/8/8/6B1/6K1 w - - 0 1", []matchCase{
		{"legal N--(mate)", true}, // Nf7
		{"legal N--f7(mate smotheredmate)", true},
		{"legal N--g4(mate)", false},
		{"legal B--(mate)", false},
		{"countmoves legal --(mate) == 1", true},
		{"countmoves legal N--(not mate) == 3", true}, // Nf5, Ng4 and Nxg8
		{"legal N--(ng8)", false},
		{"legal N[x]r({[Rr]} == [])", true},
	})
	checkPosition(t, "7k/P7/8/8/8/8/8/K7 w - - 0 1", []matchCase{
		{"legal P--=R(check)", true},
		{"legal P--=N(check)", false},
		{"countmoves legal P--(check) == 1", true}, // the queen and the rook are one move
		{"countmoves legal P--(Na8) == 1", true},
	})
	checkPosition(t, "4k3/8/8/8/8/8/8/4K2R w K - 0 1", []matchCase{
		{"legal K--g1(R == f1)", true},
		{"legal R--f1(o-o to == f1)", true},
		{"legal --(o-o check)", false},
	})
	// The knight is pinned.
	checkPosition(t, "4k3/4r3/8/8/8/8/4N3/4K3 w - - 0 1", []matchCase{
		{"legal N--(Nf4)", false},
		{"pseudolegal N--(Nf4 r->K)", true},
	})
}

func TestPossibleMovesAfterPossibleMoves(t *testing.T) {
	// White mates in two moves: Kf7 Kh7, Rh1.
	checkPosition(t, "7k/8/5K2/8/8/8/8/R7 w - - 0 1", []matchCase{
		{"legal --(mate)", false},
		{"legal K--f7(countmoves legal -- == 1 legal k--h7(legal R--h1(mate)))", true},
		{"legal --(not stalemate not legal --(not legal --(mate)))", true},
		{"legal R--(not stalemate not legal --(not legal --(mate)))", false},
	})
	checkPosition(t, engine.InitialFEN, []matchCase{
		// The second search starts from the position before the move, and does not change it.
		{"legal P--e4(parent: {legal P--d4(Pd4 Pe2)} Pe4 Pd2)", true},
		{"legal P--e4(legal p--e5(Pe4 pe5) pe7)", true},
	})
}

func TestPlaceOfPossibleMoves(t *testing.T) {
	checkGame(t, italianGame, []matchCase{
		{"initial legal --(ply == 1 btm parent: initial)", true},
		{"initial countmoves legal --(terminal variation) == 20", true}, // the game does not go on from there
		{"initial legal --(child)", false},
		{"initial legal --(find ply == 2)", false},
		{"ply == 4 legal --(find <-- all wtm == 3)", true},
		{"initial legal P--e4(currentposition == position 1)", false}, // equal, but not in the game
		{"initial legal P--e4({currentposition & position 1} == .)", true},
		{"initial legal P--(x=currentposition Pa4) x: Pa4", true},
		{"initial legal P--(x=currentposition Pa3) legal P--(y=currentposition Pa4) x != y x: Pa3 y: Pa4", true},
		{"initial piece x=Ng1 legal N--(x == h3)", true},
		{"initial piece x=Ng1 legal N--(x == h3) x == g1", true},
		{"initial legal --({path --*} == 0)", true},
		{"initial legal --(path --)", false},
	})
	// Nf3 brings back the first position for the second time, Nf6 for the third time.
	checkGame(t, "1. Nf3 Nf6 2. Ng1 Ng8 3. Nf3 Nf6 4. Ng1 *", []matchCase{
		{"terminal legal --(repetition == 3)", true},
		{"terminal legal --(repetition == 4)", false},
	})
}
