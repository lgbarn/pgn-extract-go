package engine

import "github.com/lgbarn/pgn-extract-go/internal/chess"

// SAN returns the Standard Algebraic Notation of a move, with its check or mate symbol.
// The move must be legal in the position.
func SAN(board *chess.Board, move *chess.Move) string {
	move = ResolveMove(board, move)

	var text string
	switch move.Class {
	case chess.NullMove:
		return chess.NullMoveString
	case chess.KingsideCastle:
		text = "O-O"
	case chess.QueensideCastle:
		text = "O-O-O"
	case chess.PieceMove:
		text = pieceSAN(board, move)
	default:
		text = pawnSAN(board, move)
	}

	after := board.Copy()
	ApplyMove(after, move)
	return text + CheckSign(after)
}

// CheckSign returns the check or mate symbol of the move that led to the position, or an empty
// text for a move without one.
func CheckSign(board *chess.Board) string {
	switch {
	case !IsInCheck(board, board.ToMove):
		return ""
	case HasLegalMoves(board, board.ToMove):
		return "+"
	default:
		return "#"
	}
}

// pawnSAN returns the text of a pawn move without a check symbol.
func pawnSAN(board *chess.Board, move *chess.Move) string {
	var text []byte
	if CapturedPiece(board, move) != chess.Empty {
		fromCol, _ := FindSource(board, move)
		text = append(text, byte(fromCol), 'x')
	}
	text = append(text, byte(move.ToCol), byte(move.ToRank))
	if move.Class == chess.PawnMoveWithPromotion {
		text = append(text, '=', SANPieceLetter(move.PromotedPiece))
	}
	return string(text)
}

// pieceSAN returns the text of a king, queen, rook, bishop or knight move without a
// check symbol.
func pieceSAN(board *chess.Board, move *chess.Move) string {
	fromCol, fromRank := FindSource(board, move)
	piece := board.Get(fromCol, fromRank)

	// Name the source square only as far as another piece of the same kind can also
	// make the move: first the file, then the rank, then both.
	hasOther, sameFile, sameRank := false, false, false
	for col := chess.Col('a'); col <= 'h'; col++ {
		for rank := chess.Rank('1'); rank <= '8'; rank++ {
			if (col == fromCol && rank == fromRank) || board.Get(col, rank) != piece ||
				!canPieceMove(board, move.PieceToMove, col, rank, move.ToCol, move.ToRank) ||
				!tryMove(board, col, rank, move.ToCol, move.ToRank, board.ToMove) {
				continue
			}
			hasOther = true
			sameFile = sameFile || col == fromCol
			sameRank = sameRank || rank == fromRank
		}
	}

	text := []byte{SANPieceLetter(move.PieceToMove)}
	if hasOther && (!sameFile || sameRank) {
		text = append(text, byte(fromCol))
	}
	if sameFile {
		text = append(text, byte(fromRank))
	}
	if CapturedPiece(board, move) != chess.Empty {
		text = append(text, 'x')
	}
	return string(append(text, byte(move.ToCol), byte(move.ToRank)))
}
