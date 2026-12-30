package engine

import "github.com/lgbarn/pgn-extract-go/internal/chess"

// pieceValues are the usual values of the pieces in pawns.
var pieceValues = map[chess.Piece]int{chess.Pawn: 1, chess.Knight: 3, chess.Bishop: 3, chess.Rook: 5, chess.Queen: 9}

// Evaluate returns a simple evaluation of a position in tenths of a pawn. It uses two parts of
// Shannon's evaluation: the values of the pieces, and one tenth of a pawn for each legal move.
// A positive number is better for White.
func Evaluate(board *chess.Board) int {
	const tenths = 10
	evaluation := CountLegalMoves(board, chess.White) - CountLegalMoves(board, chess.Black)
	for rank := chess.Rank('1'); rank <= '8'; rank++ {
		for col := chess.Col('a'); col <= 'h'; col++ {
			piece := board.Get(col, rank)
			if piece == chess.Empty {
				continue
			}
			value := tenths * pieceValues[chess.ExtractPiece(piece)]
			if chess.ExtractColour(piece) == chess.Black {
				value = -value
			}
			evaluation += value
		}
	}
	return evaluation
}
