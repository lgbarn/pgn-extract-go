package engine

import "github.com/lgbarn/pgn-extract-go/internal/chess"

// applyPieceMove applies a piece (non-pawn) move.
func applyPieceMove(board *chess.Board, move *chess.Move) bool {
	colour := board.ToMove
	fromCol, fromRank := move.FromCol, move.FromRank
	toCol, toRank := move.ToCol, move.ToRank
	pieceType := move.PieceToMove

	if fromCol == 0 || fromRank == 0 {
		fromCol, fromRank, _ = findPieceSource(board, move, colour)
		if fromCol == 0 {
			return false
		}
	}

	piece := board.Get(fromCol, fromRank)
	capturedPiece := board.Get(toCol, toRank)

	// Move the piece
	board.Set(fromCol, fromRank, chess.Empty)
	board.Set(toCol, toRank, piece)

	// Update king position and castling rights if king moved
	if pieceType == chess.King {
		if colour == chess.White {
			board.WKingCol, board.WKingRank = toCol, toRank
			board.WKingCastle, board.WQueenCastle = 0, 0
		} else {
			board.BKingCol, board.BKingRank = toCol, toRank
			board.BKingCastle, board.BQueenCastle = 0, 0
		}
	}

	// Update castling rights if rook moved
	if pieceType == chess.Rook {
		updateCastlingRightsForRook(board, colour, fromCol, fromRank)
	}

	// Update castling rights if rook captured
	if capturedPiece != chess.Empty && chess.ExtractPiece(capturedPiece) == chess.Rook {
		updateCastlingRightsForRook(board, chess.ExtractColour(capturedPiece), toCol, toRank)
	}

	board.EnPassant = false

	if capturedPiece != chess.Empty {
		board.HalfmoveClock = 0
	} else {
		board.HalfmoveClock++
	}

	if colour == chess.Black {
		board.MoveNumber++
	}
	board.ToMove = colour.Opposite()

	return true
}

// findPieceSource finds the source square of a piece move, and reports whether the move is
// ambiguous because more than one piece can make it.
// PGN omits the source square when only one of two pieces can move legally, so
// a piece that would leave its own king in check is not a candidate. If no
// candidate is legal, the first one is used, to keep damaged games readable.
func findPieceSource(board *chess.Board, move *chess.Move, colour chess.Colour) (chess.Col, chess.Rank, bool) {
	toCol, toRank := move.ToCol, move.ToRank
	pieceType := move.PieceToMove
	fromCol, fromRank := move.FromCol, move.FromRank
	piece := chess.MakeColouredPiece(colour, pieceType)

	var firstCol chess.Col
	var firstRank chess.Rank
	firstIsLegal := false

	for c := chess.Hedge; c < chess.Hedge+chess.BoardSize; c++ {
		col := chess.ToCol(c)
		if fromCol != 0 && col != fromCol {
			continue
		}
		for r := chess.Hedge; r < chess.Hedge+chess.BoardSize; r++ {
			if board.Squares[c][r] != piece {
				continue
			}
			rank := chess.ToRank(r)
			if fromRank != 0 && rank != fromRank {
				continue
			}
			if !canPieceMove(board, pieceType, col, rank, toCol, toRank) {
				continue
			}
			if firstCol == 0 {
				firstCol, firstRank = col, rank
				continue
			}
			// More than one candidate: the safety of the king decides.
			firstIsLegal = firstIsLegal || tryMove(board, firstCol, firstRank, toCol, toRank, colour)
			if !tryMove(board, col, rank, toCol, toRank, colour) {
				continue
			}
			if firstIsLegal {
				return firstCol, firstRank, true
			}
			firstCol, firstRank, firstIsLegal = col, rank, true
		}
	}

	return firstCol, firstRank, false
}
