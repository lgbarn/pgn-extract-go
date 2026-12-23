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
			node, err := Parse(tt.cql)
			if err != nil {
				t.Fatalf("Parse error: %v", err)
			}

			eval := NewEvaluator(board)
			result := eval.Evaluate(node)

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
			node, err := Parse(tt.cql)
			if err != nil {
				t.Fatalf("Parse error: %v", err)
			}

			eval := NewEvaluator(board)
			result := eval.Evaluate(node)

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
			node, err := Parse(tt.cql)
			if err != nil {
				t.Fatalf("Parse error: %v", err)
			}

			eval := NewEvaluator(board)
			result := eval.Evaluate(node)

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
			node, err := Parse(tt.cql)
			if err != nil {
				t.Fatalf("Parse error: %v", err)
			}

			eval := NewEvaluator(board)
			result := eval.Evaluate(node)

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
			node, err := Parse(tt.cql)
			if err != nil {
				t.Fatalf("Parse error: %v", err)
			}

			eval := NewEvaluator(board)
			result := eval.Evaluate(node)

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
			node, err := Parse(tt.cql)
			if err != nil {
				t.Fatalf("Parse error: %v", err)
			}

			eval := NewEvaluator(board)
			result := eval.Evaluate(node)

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
			node, err := Parse(tt.cql)
			if err != nil {
				t.Fatalf("Parse error: %v", err)
			}

			eval := NewEvaluator(board)
			result := eval.Evaluate(node)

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
		{"flipvertical mirrors a file range", "k6R/8/8/8/8/8/8/K7 w - - 0 1", "(flipvertical (piece R [a-h]1))", true},
		{"flipvertical range rejects other ranks", "k7/8/8/7R/8/8/8/K7 w - - 0 1", "(flipvertical (piece R [a-h]1))", false},
		{"flip mirrors a square block", "k7/8/8/8/8/6N1/8/K7 w - - 0 1", "(flip (piece N [a-c][1-4]))", true},
		{"shiftvertical moves a rank range", "k7/8/8/8/8/8/8/K6R w - - 0 1", "(shiftvertical (piece R h[3-4]))", true},
		{"flipcolor swaps the side to move", "4k3/8/8/8/8/8/8/K7 b - - 0 1", "(flipcolor (and wtm (piece K e1)))", true},
		{"flipcolor rejects the wrong side to move", "4k3/8/8/8/8/8/8/K7 w - - 0 1", "(flipcolor (and wtm (piece K e1)))", false},
		{"flipcolor applies inside a comparison", "kqq5/8/8/8/8/8/8/K7 w - - 0 1", "(flipcolor (> (count Q) 1))", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			node, err := Parse(tt.cql)
			if err != nil {
				t.Fatalf("Parse(%q): %v", tt.cql, err)
			}
			board := engine.MustBoardFromFEN(tt.fen)
			if got := NewEvaluator(board).Evaluate(node); got != tt.want {
				t.Errorf("Evaluate(%q) on %q = %v; want %v", tt.cql, tt.fen, got, tt.want)
			}
		})
	}
}

func TestComparisonWithNonNumericOperandNeverMatches(t *testing.T) {
	board := engine.MustBoardFromFEN(engine.InitialFEN)
	king := &PieceNode{Designator: "K"}
	// Parse rejects these operands, so the test builds the nodes directly.
	for _, node := range []*ComparisonNode{
		{Op: "<", Left: king, Right: &NumberNode{Value: 3}},
		{Op: ">", Left: &NumberNode{Value: 3}, Right: king},
		{Op: "==", Left: &FilterNode{Name: "mate"}, Right: &NumberNode{Value: 0}},
	} {
		t.Run(node.String(), func(t *testing.T) {
			if NewEvaluator(board).Evaluate(node) {
				t.Errorf("Evaluate(%q) = true; want false", node)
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
		{"twelve flips are at the limit", strings.Repeat("(flip ", 12) + "(piece K e1)" + strings.Repeat(")", 12), false},
		{"thirteen flips exceed the limit", strings.Repeat("(flip ", 13) + "(piece K e1)" + strings.Repeat(")", 13), true},
		{"nested full shifts", "(shift (shift (piece K e1)))", true},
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
