package cql

import (
	"errors"
	"strings"
	"testing"

	"github.com/lgbarn/pgn-extract-go/internal/engine"
	pgnerrors "github.com/lgbarn/pgn-extract-go/internal/errors"
)

func TestTransformFlipHorizontal(t *testing.T) {
	// Position with white king on g1 (already castled)
	board := engine.MustBoardFromFEN("r1bq1rk1/pppp1ppp/2n2n2/4p3/2B1P3/5N2/PPPP1PPP/RNBQ1RK1 w - - 6 5")

	tests := []struct {
		cql      string
		expected bool
	}{
		// King on g1 should match with flip because b1 mirrored = g1
		{"(flip (piece K g1))", true},
		// Flip should also match K b1 because it checks both g1 (original) and b1 (flipped)
		{"(flip (piece K b1))", true},
		// King NOT on h1, and a1 has nothing after flip
		{"(flip (piece K h1))", false},
	}

	for _, tt := range tests {
		t.Run(tt.cql, func(t *testing.T) {
			query, err := Parse(tt.cql)
			if err != nil {
				t.Fatalf("Parse error: %v", err)
			}

			result := matchesBoard(query, board)

			if result != tt.expected {
				t.Errorf("expected %v, got %v", tt.expected, result)
			}
		})
	}
}

func TestTransformFlipVertical(t *testing.T) {
	// Standard starting position
	board := engine.MustBoardFromFEN("rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1")

	tests := []struct {
		cql      string
		expected bool
	}{
		// White king on e1, flipvertical should also match e8
		{"(flipvertical (piece K e1))", true},
		// Black king on e8, flipvertical should match e1
		{"(flipvertical (piece k e8))", true},
		// Pawn on e2, flipvertical should also match e7
		{"(flipvertical (piece P e2))", true},
	}

	for _, tt := range tests {
		t.Run(tt.cql, func(t *testing.T) {
			query, err := Parse(tt.cql)
			if err != nil {
				t.Fatalf("Parse error: %v", err)
			}

			result := matchesBoard(query, board)

			if result != tt.expected {
				t.Errorf("expected %v, got %v", tt.expected, result)
			}
		})
	}
}

func TestTransformFlipColor(t *testing.T) {
	// Standard starting position
	board := engine.MustBoardFromFEN("rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1")

	tests := []struct {
		cql      string
		expected bool
	}{
		// White king on e1 matches the original pattern
		{"(flipcolor (piece K e1))", true},
		// White pawn on e2 matches the original pattern
		{"(flipcolor (piece P e2))", true},
		// There's no queen on e1 (neither white nor black)
		{"(flipcolor (piece Q e1))", false},
	}

	for _, tt := range tests {
		t.Run(tt.cql, func(t *testing.T) {
			query, err := Parse(tt.cql)
			if err != nil {
				t.Fatalf("Parse error: %v", err)
			}

			result := matchesBoard(query, board)

			if result != tt.expected {
				t.Errorf("expected %v, got %v", tt.expected, result)
			}
		})
	}
}

func TestTransformShift(t *testing.T) {
	// Position with king in corner
	board := engine.MustBoardFromFEN("7k/8/8/8/8/8/8/K7 w - - 0 1")

	tests := []struct {
		cql      string
		expected bool
	}{
		// King on a1, shift should find it at any corner
		{"(shift (piece K a1))", true},
		// Also matches because black king on h8 is a king in a corner
		{"(shift (piece k h8))", true},
		// No pieces in center
		{"(shift (piece K e4))", true}, // Shift can translate to any position
	}

	for _, tt := range tests {
		t.Run(tt.cql, func(t *testing.T) {
			query, err := Parse(tt.cql)
			if err != nil {
				t.Fatalf("Parse error: %v", err)
			}

			result := matchesBoard(query, board)

			if result != tt.expected {
				t.Errorf("expected %v, got %v", tt.expected, result)
			}
		})
	}
}

func TestTransformShiftHorizontal(t *testing.T) {
	// White king on e1
	board := engine.MustBoardFromFEN("8/8/8/8/8/8/8/4K3 w - - 0 1")

	tests := []struct {
		cql      string
		expected bool
	}{
		// King on e1, shifthorizontal should match any file on rank 1
		{"(shifthorizontal (piece K a1))", true},
		{"(shifthorizontal (piece K h1))", true},
		// But not on rank 2
		{"(shifthorizontal (piece K e2))", false},
	}

	for _, tt := range tests {
		t.Run(tt.cql, func(t *testing.T) {
			query, err := Parse(tt.cql)
			if err != nil {
				t.Fatalf("Parse error: %v", err)
			}

			result := matchesBoard(query, board)

			if result != tt.expected {
				t.Errorf("expected %v, got %v", tt.expected, result)
			}
		})
	}
}

func TestTransformShiftVertical(t *testing.T) {
	// White king on e1
	board := engine.MustBoardFromFEN("8/8/8/8/8/8/8/4K3 w - - 0 1")

	tests := []struct {
		cql      string
		expected bool
	}{
		// King on e1, shiftvertical should match any rank on file e
		{"(shiftvertical (piece K e4))", true},
		{"(shiftvertical (piece K e8))", true},
		// But not on file d
		{"(shiftvertical (piece K d1))", false},
	}

	for _, tt := range tests {
		t.Run(tt.cql, func(t *testing.T) {
			query, err := Parse(tt.cql)
			if err != nil {
				t.Fatalf("Parse error: %v", err)
			}

			result := matchesBoard(query, board)

			if result != tt.expected {
				t.Errorf("expected %v, got %v", tt.expected, result)
			}
		})
	}
}

func TestTransformCombined(t *testing.T) {
	// Standard starting position
	board := engine.MustBoardFromFEN("rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1")

	tests := []struct {
		cql      string
		expected bool
	}{
		// Check multiple transformations in combination
		{"(and (piece K e1) (flip (piece K e1)))", true},
		{"(or (flip (piece K g1)) (piece K e1))", true},
	}

	for _, tt := range tests {
		t.Run(tt.cql, func(t *testing.T) {
			query, err := Parse(tt.cql)
			if err != nil {
				t.Fatalf("Parse error: %v", err)
			}

			result := matchesBoard(query, board)

			if result != tt.expected {
				t.Errorf("expected %v, got %v", tt.expected, result)
			}
		})
	}
}

func TestTransformSquaresAndColors(t *testing.T) {
	tests := []struct {
		name string
		fen  string
		cql  string
		want bool
	}{
		{"flipcolor finds black king on mirrored square", "4k3/8/8/8/8/8/8/K7 w - - 0 1", "(flipcolor (piece K e1))", true},
		{"flipcolor does not find black king on same square", "K7/8/8/8/8/8/8/4k3 w - - 0 1", "(flipcolor (piece K e1))", false},
		{"horizontal shift keeps piece color", "K7/8/8/8/8/8/8/4k3 w - - 0 1", "(shifthorizontal (piece K e1))", false},
		{"vertical shift keeps piece color", "K7/8/8/8/8/8/8/4k3 w - - 0 1", "(shiftvertical (piece K e1))", false},
		{"shift drops squares that leave the board", "4k3/8/8/8/8/8/4K3/8 w - - 0 1", "(shift (and (piece K e1) (piece k e8)))", false},
		{"fliphorizontal mirrors a file range", "k6R/8/8/8/8/8/8/K7 w - - 0 1", "(fliphorizontal (piece R [a-h]1))", true},
		{"fliphorizontal range rejects other ranks", "k7/8/8/7R/8/8/8/K7 w - - 0 1", "(fliphorizontal (piece R [a-h]1))", false},
		{"flip mirrors a square block", "k7/8/8/8/8/6N1/8/K7 w - - 0 1", "(flip (piece N [a-c][1-4]))", true},
		{"shiftvertical moves a rank range", "k7/8/8/8/8/8/8/K6R w - - 0 1", "(shiftvertical (piece R h[3-4]))", true},
		{"flipcolor swaps the side to move", "4k3/8/8/8/8/8/8/K7 b - - 0 1", "(flipcolor (and wtm (piece K e1)))", true},
		{"flipcolor rejects the wrong side to move", "4k3/8/8/8/8/8/8/K7 w - - 0 1", "(flipcolor (and wtm (piece K e1)))", false},
		{"flipcolor applies inside a comparison", "kqq5/8/8/8/8/8/8/K7 w - - 0 1", "(flipcolor (> (count Q) 1))", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			query, err := Parse(tt.cql)
			if err != nil {
				t.Fatalf("Parse(%q): %v", tt.cql, err)
			}
			board := engine.MustBoardFromFEN(tt.fen)
			if got := matchesBoard(query, board); got != tt.want {
				t.Errorf("Evaluate(%q) on %q = %v; want %v", tt.cql, tt.fen, got, tt.want)
			}
		})
	}
}

func TestParseTransformNestingCost(t *testing.T) {
	tests := []struct {
		name    string
		cql     string
		wantErr bool
	}{
		{"all flips around one shift", "(flip (flipvertical (flipcolor (shift (piece K e1)))))", false},
		{"horizontal and vertical shift", "(shifthorizontal (shiftvertical (piece K e1)))", false},
		{"many sequential shifts", "(and (shift (piece K e1)) (shift (piece k e8)) (shift (piece Q d1)))", false},
		// Direct nesting needs each version only once, so it costs as much as one transform.
		{"thirteen nested flips", strings.Repeat("(flip ", 13) + "(piece K e1)" + strings.Repeat(")", 13), false},
		{"nested full shifts", "(shift (shift (piece K e1)))", false},
		{"four separate flips are at the limit", strings.Repeat("(flip (and wtm ", 4) + "(piece K e1)" + strings.Repeat("))", 4), false},
		{"five separate flips exceed the limit", strings.Repeat("(flip (and wtm ", 5) + "(piece K e1)" + strings.Repeat("))", 5), true},
		{"separate full shifts", "(shift (and wtm (shift (piece K e1))))", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse(tt.cql)
			if got := errors.Is(err, pgnerrors.ErrCQLSyntax); got != tt.wantErr {
				t.Errorf("Parse(%q) error = %v; want syntax error: %v", tt.cql, err, tt.wantErr)
			}
		})
	}
}

// The expected values come from https://gadycosteff.com/cql/transformformal.html, if a
// comment does not give another source.
func TestNumberOfVersions(t *testing.T) {
	// A filter that contains only squares always matches, so count gives all versions.
	checkPosition(t, "k7/8/8/8/8/8/8/K7 w - - 0 1", []matchCase{
		{"{flip count a1} == 4", true},
		{"{flip count b1} == 8", true},
		{"{flip count e4} == 4", true},
		{"{flip count .} == 1", true},
		{"{shift count a1} == 64", true},
		{"{shiftvertical count [a1,a8]} == 9", true},
		{"{shiftvertical count a1-8} == 1", true},
		{"{shiftvertical count {a1 | a8}} == 1", true},
		{"{shiftvertical count {a1 a8}} == 1", true},
		{"{shifthorizontal count a-h2} == 1", true},
		{"{shiftvertical count a-h2} == 8", true},
		{"{shift count {a1 a3}} == 48", true},
		{"{shift count flip {a1 a3}} == 192", true},
		{"{shift flip count K} == 1", true},
		{"{rotate90 count a1} == 4", true},
		{"{fliphorizontal count a1} == 2", true},
		{"{fliphorizontal count a1-8} == 1", true},
		{"{flipvertical count a1-8} == 2", true},
		{"{flipcolor count {Ka1 ka8}} == 2", true},
		{"{flipcolor count [Kk]} == 1", true},
		{"{flipcolor count Kh1} == 0", true}, // the filter always matches
	})
}

func TestTransformedSquares(t *testing.T) {
	checkPosition(t, engine.InitialFEN, []matchCase{
		{"{flip a1} == [a1,h1,a8,h8]", true},
		{"{flip b4} == [d2,e2,b4,g4,b5,g5,d7,e7]", true},
		{"{flipvertical d3} == [d3,e3]", true},
		{"{fliphorizontal d3} == [d3,d6]", true},
		{"{rotate90 d3} == [d3,f4,e6,c5]", true},
		{"{reversecolor [b-d4,g8]} == [b-d5,g1]", true},
		{"{reversecolor Ke1} == e8", true},
		{"{flipcolor P} == {P | p}", true},
		{"{flipcolor #P} == 8", true},
		{"{flipcolor K} == [e1,e8]", true},
		// flip up 2 right 1 Q: https://gadycosteff.com/cql/direction.html
		{"{flip up 2 right 1 Q} == [f2,e3,c3,b2]", true},
		// U2V3 [a-h2,c4] is [a-h5,e7]: https://gadycosteff.com/cql/shift.html
		{"shift {[a-h2,c4] == [a-h5,e7]}", false}, // both sides move
		{"X=[a-h5,e7] shift {[a-h2,c4] == X}", true},
		{"X=[a-h5,e6] shift {[a-h2,c4] == X}", false},
		{"X=[c4,f6] shift {[a1,d3] == X}", true},
	})
}

func TestTransformedDirections(t *testing.T) {
	checkPosition(t, "4k3/8/8/8/3R4/8/8/4K3 w - - 0 1", []matchCase{
		{"{flip up R} == {orthogonal R}", true},
		{"{rotate90 up 1 R} == [c4,d5,e4,d3]", true},
		{"{fliphorizontal up 1 R} == [d3,d5]", true},
		{"{flipvertical up 1 R} == d5", true},
		{"{flipvertical left 1 R} == [c4,e4]", true},
		{"{rotate45 up 1 R} == {anydirection 1 R}", true},
		{"{rotate45 orthogonal 1 R} == {anydirection 1 R}", true},
		{"rotate45 {up 1 R a1}", true},              // the version without a rotation
		{"{rotate45 count {up 1 R a1}} == 1", true}, // the others would need to turn a1
		{"{flip northeast 1 R} == {diagonal 1 R}", true},
	})
}

func TestTransformedColors(t *testing.T) {
	checkPosition(t, "4k3/8/8/8/8/8/3q4/4K3 w - - 0 1", []matchCase{
		{"flipcolor {k->Q wtm}", false},
		{"flipcolor {K->q wtm}", true},
		{"flipcolor {k->Q btm}", true},
		{"flipcolor {sidetomove == black}", true},
		{"{reversecolor power A} == 9", true},
		{"{flipcolor power A} == 9", true}, // the maximum of 0 and 9
		{"{reversecolor light .} == {dark .}", true},
		{"{flipcolor light K} == []", true}, // e1 is dark, and e8 is light
		{"{flipcolor dark K} == [e1,e8]", true},
		{"flipcolor {x=K x == e1 btm}", true},
		{"reversecolor {x=K x == e1 wtm}", false},
	})
}

func TestFiltersThatDoNotChange(t *testing.T) {
	checkPosition(t, "4k3/8/8/1P6/8/8/8/K7 w - - 0 1", []matchCase{
		{"{rotate90 passedpawns} == passedpawns", true},
		{"{flip notransform a1} == a1", true},
		{"{flip count notransform a1} == 1", true},
		{"flip {file K == 8}", false}, // file is not turned
		{"flip {rank K == 8}", false},
		{`{flip makesquare "a1"} == a1`, true},
		{"X=a1 flip {X == h8}", true}, // h8 becomes a1
		{"X=a1 flip {X == h8 X == a1}", false},
	})
}

func TestCurrentTransform(t *testing.T) {
	checkPosition(t, engine.InitialFEN, []matchCase{
		{`currenttransform == "<>"`, true},
		{`X=a1 flipvertical {X == h1 currenttransform == "<reflect_v>"}`, true},
		{`X=a1 flipvertical {X == a1 currenttransform == "<>"}`, true},
		{`X=a1 flipvertical {X == h1 currenttransform == "<>"}`, false},
	})
}
