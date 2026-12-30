package engine

import "github.com/lgbarn/pgn-extract-go/internal/chess"

// applyCastle applies a castling move.
// It returns false if the king and the rook are not on their squares.
func applyCastle(board *chess.Board, kingside bool) bool {
	colour := board.ToMove
	rank, kingFromCol, rookFromCol := CastlingSquares(board, kingside)

	kingToCol, rookToCol := chess.Col('g'), chess.Col('f')
	if !kingside {
		kingToCol, rookToCol = 'c', 'd'
	}

	king := chess.MakeColouredPiece(colour, chess.King)
	rook := chess.MakeColouredPiece(colour, chess.Rook)
	if board.Get(kingFromCol, rank) != king || board.Get(rookFromCol, rank) != rook {
		return false
	}

	// Clear both squares first. In Chess960 a piece can move to the square of the other.
	board.Set(kingFromCol, rank, chess.Empty)
	board.Set(rookFromCol, rank, chess.Empty)
	board.Set(kingToCol, rank, king)
	board.Set(rookToCol, rank, rook)

	// Update king position and remove castling rights
	if colour == chess.White {
		board.WKingCol = kingToCol
		board.WKingCastle = 0
		board.WQueenCastle = 0
	} else {
		board.BKingCol = kingToCol
		board.BKingCastle = 0
		board.BQueenCastle = 0
	}

	board.EnPassant = false
	board.HalfmoveClock++
	if colour == chess.Black {
		board.MoveNumber++
	}
	board.ToMove = colour.Opposite()

	return true
}

// AddCastlingRights gives a position without castling rights the rights of each king and rook on
// the squares of the usual start position. It returns true if it added a right.
func AddCastlingRights(board *chess.Board) bool {
	hasRight := func() bool {
		return board.WKingCastle != 0 || board.WQueenCastle != 0 || board.BKingCastle != 0 || board.BQueenCastle != 0
	}
	if hasRight() {
		return false
	}
	if board.Get('e', '1') == chess.W(chess.King) {
		if board.Get('h', '1') == chess.W(chess.Rook) {
			board.WKingCastle = 'h'
		}
		if board.Get('a', '1') == chess.W(chess.Rook) {
			board.WQueenCastle = 'a'
		}
	}
	if board.Get('e', '8') == chess.B(chess.King) {
		if board.Get('h', '8') == chess.B(chess.Rook) {
			board.BKingCastle = 'h'
		}
		if board.Get('a', '8') == chess.B(chess.Rook) {
			board.BQueenCastle = 'a'
		}
	}
	return hasRight()
}

// CastlingSquares returns the rank and the files where the king and the rook of the
// side to move start to castle. The rook file is 0 if it is not known.
func CastlingSquares(board *chess.Board, kingside bool) (rank chess.Rank, kingCol, rookCol chess.Col) {
	rank, kingCol, rookCol, queenSideRook := getCastlingInfo(board, board.ToMove)
	usualRookCol := chess.Col('h')
	if !kingside {
		rookCol, usualRookCol = queenSideRook, 'a'
	}

	// Some FEN tags omit the castling right. Use the usual rook square then.
	if rookCol == 0 && kingCol == 'e' {
		rookCol = usualRookCol
	}
	return rank, kingCol, rookCol
}

// getCastlingInfo returns castling-related board state for a colour.
func getCastlingInfo(board *chess.Board, colour chess.Colour) (rank chess.Rank, kingCol, kingSideCastle, queenSideCastle chess.Col) {
	if colour == chess.White {
		return '1', board.WKingCol, board.WKingCastle, board.WQueenCastle
	}
	return '8', board.BKingCol, board.BKingCastle, board.BQueenCastle
}

// updateCastlingRightsForRook removes castling rights when a rook moves or is captured.
func updateCastlingRightsForRook(board *chess.Board, colour chess.Colour, col chess.Col, rank chess.Rank) {
	if colour == chess.White && rank == '1' {
		if col == board.WKingCastle {
			board.WKingCastle = 0
		}
		if col == board.WQueenCastle {
			board.WQueenCastle = 0
		}
	} else if colour == chess.Black && rank == '8' {
		if col == board.BKingCastle {
			board.BKingCastle = 0
		}
		if col == board.BQueenCastle {
			board.BQueenCastle = 0
		}
	}
}
