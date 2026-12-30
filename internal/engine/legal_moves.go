package engine

import "github.com/lgbarn/pgn-extract-go/internal/chess"

// HasLegalMoves returns true if the given colour has at least one legal move.
func HasLegalMoves(board *chess.Board, colour chess.Colour) bool {
	return searchMoves(board, colour, func(fromCol chess.Col, fromRank chess.Rank, toCol chess.Col, toRank chess.Rank) bool {
		return tryMove(board, fromCol, fromRank, toCol, toRank, colour)
	})
}

// CountLegalMoves returns the number of legal moves of a side, also if the other side has the
// move. A promotion counts as one move.
func CountLegalMoves(board *chess.Board, colour chess.Colour) int {
	if board.ToMove != colour {
		board = board.Copy()
		board.ToMove = colour
		board.EnPassant = false // only the side that has the move can capture en passant
	}
	count := 0
	searchMoves(board, colour, func(fromCol chess.Col, fromRank chess.Rank, toCol chess.Col, toRank chess.Rank) bool {
		if tryMove(board, fromCol, fromRank, toCol, toRank, colour) {
			count++
		}
		return false
	})
	for _, kingside := range []bool{true, false} {
		if isLegalCastle(board, kingside) {
			count++
		}
	}
	return count
}

// moveTest examines a move of a piece between two squares. It returns true to end a search.
type moveTest func(fromCol chess.Col, fromRank chess.Rank, toCol chess.Col, toRank chess.Rank) bool

// searchMoves calls test for the moves of a side without castling. These moves can leave the
// king in check. It returns true if test ended the search.
func searchMoves(board *chess.Board, colour chess.Colour, test moveTest) bool {
	for col := chess.Col('a'); col <= 'h'; col++ {
		for rank := chess.Rank('1'); rank <= '8'; rank++ {
			piece := board.Get(col, rank)
			if piece == chess.Empty || piece == chess.Off {
				continue
			}
			if chess.ExtractColour(piece) != colour {
				continue
			}
			if searchPieceMoves(board, col, rank, chess.ExtractPiece(piece), colour, test) {
				return true
			}
		}
	}
	return false
}

// searchPieceMoves calls test for the moves of a specific piece.
func searchPieceMoves(board *chess.Board, fromCol chess.Col, fromRank chess.Rank, pieceType chess.Piece, colour chess.Colour, test moveTest) bool {
	switch pieceType {
	case chess.Pawn:
		return searchPawnMoves(board, fromCol, fromRank, colour, test)
	case chess.Knight:
		return searchJumpMoves(board, fromCol, fromRank, colour, knightOffsets, test)
	case chess.King:
		return searchJumpMoves(board, fromCol, fromRank, colour, kingOffsets, test)
	case chess.Bishop:
		return searchSlidingMoves(board, fromCol, fromRank, colour, diagonalDirs, test)
	case chess.Rook:
		return searchSlidingMoves(board, fromCol, fromRank, colour, straightDirs, test)
	case chess.Queen:
		return searchSlidingMoves(board, fromCol, fromRank, colour, diagonalDirs, test) ||
			searchSlidingMoves(board, fromCol, fromRank, colour, straightDirs, test)
	}
	return false
}

// searchPawnMoves calls test for the moves of a pawn.
func searchPawnMoves(board *chess.Board, fromCol chess.Col, fromRank chess.Rank, colour chess.Colour, test moveTest) bool {
	dir := chess.ColourOffset(colour)
	toRank := chess.Rank(int(fromRank) + dir)

	if !isOnBoard(fromCol, toRank) {
		return false
	}

	// Forward move
	if board.Get(fromCol, toRank) == chess.Empty {
		if test(fromCol, fromRank, fromCol, toRank) {
			return true
		}
		// Double push from starting rank
		startRank := chess.Rank('2')
		if colour == chess.Black {
			startRank = '7'
		}
		if fromRank == startRank {
			toRank2 := chess.Rank(int(fromRank) + 2*dir)
			if board.Get(fromCol, toRank2) == chess.Empty {
				if test(fromCol, fromRank, fromCol, toRank2) {
					return true
				}
			}
		}
	}

	// Captures (including en passant)
	for _, dc := range []int{-1, 1} {
		toCol := chess.Col(int(fromCol) + dc)
		if !isOnBoard(toCol, toRank) {
			continue
		}
		target := board.Get(toCol, toRank)
		isCapture := target != chess.Empty && chess.ExtractColour(target) != colour
		isEnPassant := board.EnPassant && toCol == board.EPCol && toRank == board.EPRank
		if (isCapture || isEnPassant) && test(fromCol, fromRank, toCol, toRank) {
			return true
		}
	}

	return false
}

// searchJumpMoves calls test for the moves of a knight or king.
func searchJumpMoves(board *chess.Board, fromCol chess.Col, fromRank chess.Rank, colour chess.Colour, offsets [][2]int, test moveTest) bool {
	for _, offset := range offsets {
		toCol := chess.Col(int(fromCol) + offset[0])
		toRank := chess.Rank(int(fromRank) + offset[1])
		if !isOnBoard(toCol, toRank) {
			continue
		}
		target := board.Get(toCol, toRank)
		if target == chess.Empty || chess.ExtractColour(target) != colour {
			if test(fromCol, fromRank, toCol, toRank) {
				return true
			}
		}
	}
	return false
}

// searchSlidingMoves calls test for the moves of a sliding piece (bishop, rook, queen).
func searchSlidingMoves(board *chess.Board, fromCol chess.Col, fromRank chess.Rank, colour chess.Colour, dirs [][2]int, test moveTest) bool {
	for _, dir := range dirs {
		toCol := chess.Col(int(fromCol) + dir[0])
		toRank := chess.Rank(int(fromRank) + dir[1])
		for isOnBoard(toCol, toRank) {
			target := board.Get(toCol, toRank)
			if target != chess.Empty {
				if chess.ExtractColour(target) != colour {
					if test(fromCol, fromRank, toCol, toRank) {
						return true
					}
				}
				break
			}
			if test(fromCol, fromRank, toCol, toRank) {
				return true
			}
			toCol = chess.Col(int(toCol) + dir[0])
			toRank = chess.Rank(int(toRank) + dir[1])
		}
	}
	return false
}

// tryMove makes a move on a copied board and checks if it leaves the king in check.
func tryMove(board *chess.Board, fromCol chess.Col, fromRank chess.Rank, toCol chess.Col, toRank chess.Rank, colour chess.Colour) bool {
	testBoard := board.Copy()
	piece := testBoard.Get(fromCol, fromRank)
	if chess.ExtractPiece(piece) == chess.Pawn && isEnPassantCapture(board, fromCol, toCol, toRank) {
		testBoard.Set(toCol, fromRank, chess.Empty)
	}
	testBoard.Set(fromCol, fromRank, chess.Empty)
	testBoard.Set(toCol, toRank, piece)

	if chess.ExtractPiece(piece) == chess.King {
		if colour == chess.White {
			testBoard.WKingCol = toCol
			testBoard.WKingRank = toRank
		} else {
			testBoard.BKingCol = toCol
			testBoard.BKingRank = toRank
		}
	}

	return !IsInCheck(testBoard, colour)
}
