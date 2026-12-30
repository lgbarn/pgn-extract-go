package cql

import (
	"strings"
	"testing"

	"github.com/lgbarn/pgn-extract-go/internal/chess"
	"github.com/lgbarn/pgn-extract-go/internal/config"
	pgn "github.com/lgbarn/pgn-extract-go/internal/parser"
)

func parseGame(t testing.TB, text string) *chess.Game {
	t.Helper()
	game, err := pgn.NewParser(strings.NewReader(text), config.NewConfig()).ParseGame()
	if err != nil || game == nil {
		t.Fatalf("ParseGame(%q) = %v, %v", text, game, err)
	}
	return game
}

// perft counts the lines of legal moves with the given length.
func perft(p *position, depth int) int {
	if depth == 0 {
		return 1
	}
	nodes := 0
	for m := range p.legalMoves {
		next := *p
		next.play(&m)
		nodes += perft(&next, depth-1)
	}
	return nodes
}

// TestLegalMoves compares the number of lines with the published perft results:
// https://www.chessprogramming.org/Perft_Results
func TestLegalMoves(t *testing.T) {
	tests := []struct {
		name, fen string
		want      []int
	}{
		{"initial position", "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1", []int{20, 400, 8902, 197281}},
		{"position 2", "r3k2r/p1ppqpb1/bn2pnp1/3PN3/1p2P3/2N2Q1p/PPPBBPPP/R3K2R w KQkq - 0 1", []int{48, 2039, 97862}},
		{"position 3", "8/2p5/3p4/KP5r/1R3p1k/8/4P1P1/8 w - - 0 1", []int{14, 191, 2812, 43238}},
		{"position 4", "r3k2r/Pppp1ppp/1b3nbN/nP6/BBP1P3/q4N2/Pp1P2PP/R2Q1RK1 w kq - 0 1", []int{6, 264, 9467}},
		{"position 5", "rnbq1k1r/pp1Pbppp/2p5/8/2B5/8/PPP1NnPP/RNBQK2R w KQ - 1 8", []int{44, 1486, 62379}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var tree gameTree
			tree.load(parseGame(t, "[FEN \""+tt.fen+"\"]\n[SetUp \"1\"]\n\n*\n"), false)
			for i, want := range tt.want {
				if got := perft(&tree.positions[0], i+1); got != want {
					t.Errorf("perft(%d) = %d, want %d", i+1, got, want)
				}
			}
		})
	}
}
