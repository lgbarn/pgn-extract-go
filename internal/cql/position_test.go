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
		apply(&next, &m)
		nodes += perft(&next, depth-1)
	}
	return nodes
}

func apply(p *position, m *move) {
	mover := p.turn
	p.enPassant = noSquare
	if m.isCastling() {
		p.clear(m.from)
		p.clear(m.rookFrom)
		p.put(m.to, makePiece(mover, king), 1)
		p.put(m.rookTo, makePiece(mover, rook), 2)
	} else {
		content := p.board[m.from]
		if content.kind() == pawn && (m.to-m.from == 16 || m.from-m.to == 16) {
			p.enPassant = (m.from + m.to) / 2
		}
		if m.captured != noSquare {
			p.clear(m.captured)
		}
		p.clear(m.from)
		if m.promotion != empty {
			content = m.promotion
		}
		p.put(m.to, content, 1)
	}
	for c := range p.castling {
		for side, s := range p.castling[c] {
			if s != noSquare && (s == m.from || s == m.to || (c == int(mover) && p.board[m.to].kind() == king)) {
				p.castling[c][side] = noSquare
			}
		}
	}
	p.turn = mover.other()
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
