package hashing

import (
	"testing"

	"github.com/lgbarn/pgn-extract-go/internal/engine"
)

// TestZobristHash_PolyglotKnownAnswers pins GenerateZobristHash to the canonical
// Polyglot reference hashes. The other hashing tests only assert self-consistency
// (same board -> same hash), which stays green even if Random64 is truncated or
// reordered. These known-answer checks are what catch a Polyglot-compatibility
// regression — e.g. the castling (768-771) and en-passant (772-779) keys silently
// being zero, which collapses distinct positions to the same hash.
//
// Vectors are the published Polyglot test set. They also exercise the rule that
// the en-passant key is only mixed in when an enemy pawn can actually capture:
// after 1.e4 (e3) and 1.e4 d5 (d6) no pawn can capture, so no ep key is mixed;
// after 1.e4 d5 2.e5 f5 (f6) the e5 pawn can take, so the f-file ep key IS mixed.
func TestZobristHash_PolyglotKnownAnswers(t *testing.T) {
	tests := []struct {
		name string
		fen  string
		want uint64
	}{
		{
			name: "starting position (all castling rights + turn key)",
			fen:  "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1",
			want: 0x463b96181691fc9c,
		},
		{
			name: "after 1.e4 — ep target e3 but not capturable",
			fen:  "rnbqkbnr/pppppppp/8/8/4P3/8/PPPP1PPP/RNBQKBNR b KQkq e3 0 1",
			want: 0x823c9b50fd114196,
		},
		{
			name: "after 1.e4 d5 — ep target d6 but not capturable",
			fen:  "rnbqkbnr/ppp1pppp/8/3p4/4P3/8/PPPP1PPP/RNBQKBNR w KQkq d6 0 2",
			want: 0x0756b94461c50fb0,
		},
		{
			name: "after 1.e4 d5 2.e5 — no ep target",
			fen:  "rnbqkbnr/ppp1pppp/8/3pP3/8/8/PPPP1PPP/RNBQKBNR b KQkq - 0 2",
			want: 0x662fafb965db29d4,
		},
		{
			name: "after 1.e4 d5 2.e5 f5 — ep target f6, capturable by e5 pawn",
			fen:  "rnbqkbnr/ppp1p1pp/8/3pPp2/8/8/PPPP1PPP/RNBQKBNR w KQkq f6 0 3",
			want: 0x22a48b5a8e47ff78,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			board := engine.MustBoardFromFEN(tt.fen)
			got := GenerateZobristHash(board)
			if got != tt.want {
				t.Errorf("GenerateZobristHash(%q) = 0x%016X, want 0x%016X", tt.fen, got, tt.want)
			}
		})
	}
}
