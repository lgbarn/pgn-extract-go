package engine

import "github.com/lgbarn/pgn-extract-go/internal/chess"

// FindSource returns the square that a pawn or piece move starts from.
// It returns (0, 0) if no piece can make the move, and for a castling or null move.
func FindSource(board *chess.Board, move *chess.Move) (chess.Col, chess.Rank) {
	move = ResolveMove(board, move)
	if move.FromCol != 0 && move.FromRank != 0 {
		return move.FromCol, move.FromRank
	}
	switch move.Class {
	case chess.PawnMove, chess.PawnMoveWithPromotion, chess.EnPassantPawnMove:
		return findPawnSource(board, move, board.ToMove)
	case chess.PieceMove:
		col, rank, _ := findPieceSource(board, move, board.ToMove)
		return col, rank
	default:
		return 0, 0
	}
}

// IsAmbiguousMove reports whether more than one piece can make the move legally, so that its
// text does not show which piece moves.
func IsAmbiguousMove(board *chess.Board, move *chess.Move) bool {
	if move.Class != chess.PieceMove || (move.FromCol != 0 && move.FromRank != 0) ||
		isOwnPiece(board, move.ToCol, move.ToRank, board.ToMove) {
		return false
	}
	_, _, ambiguous := findPieceSource(board, move, board.ToMove)
	return ambiguous
}

// ResolveMove adds the details of a move that only the position shows. The parser reads
// each move without a piece letter as a pawn move, so this function finds the piece of a
// move such as g1f3, the rank of a capture such as exd, and the bishop in a move such as
// bc4. The result is a copy, or the move itself if there is nothing to add.
func ResolveMove(board *chess.Board, move *chess.Move) *chess.Move {
	isPawnMove := move.Class == chess.PawnMove || move.Class == chess.PawnMoveWithPromotion
	switch {
	case !isPawnMove || move.FromCol == 0:
		return move
	case move.IsIncomplete():
		return resolveCaptureWithoutRank(board, move)
	case move.Class != chess.PawnMove:
		return move
	case move.FromRank != 0:
		return resolveCoordinateMove(board, move)
	case move.FromCol == 'b':
		return resolveLowerCaseBishop(board, move)
	default:
		return move
	}
}

// resolveCaptureWithoutRank finds the pawn of a capture that names only the files, such
// as exd. The move stays as it is if no pawn or more than one pawn can make it.
func resolveCaptureWithoutRank(board *chess.Board, move *chess.Move) *chess.Move {
	resolved := move
	for rank := chess.Rank('2'); rank <= '7'; rank++ {
		candidate := *move
		candidate.FromRank, candidate.ToRank = rank, rank+1
		if board.ToMove == chess.Black {
			candidate.ToRank = rank - 1
		}
		if !isLegalPawnMove(board, &candidate) {
			continue
		}
		if resolved != move {
			return move
		}
		resolved = &candidate
	}
	return resolved
}

// resolveLowerCaseBishop finds the bishop of a move such as bc4 or bxc6. As in SAN, a
// pawn on the b file has priority.
func resolveLowerCaseBishop(board *chess.Board, move *chess.Move) *chess.Move {
	fromCol, fromRank := findPawnSource(board, move, board.ToMove)
	isCapture := fromCol != 0 && fromCol != move.ToCol
	if isCapture && pawnReaches(board, fromCol, fromRank, move.ToCol, move.ToRank, board.ToMove) {
		return move
	}
	bishopMove := *move
	bishopMove.Class = chess.PieceMove
	bishopMove.PieceToMove = chess.Bishop
	bishopMove.FromCol = 0
	if !isLegalPieceMove(board, &bishopMove) {
		return move
	}
	return &bishopMove
}

// resolveCoordinateMove finds the piece of a move that names both squares, such as g1f3.
// UCI and long algebraic text omit the letter for all pieces.
func resolveCoordinateMove(board *chess.Board, move *chess.Move) *chess.Move {
	if !isOwnPiece(board, move.FromCol, move.FromRank, board.ToMove) {
		return move
	}
	piece := chess.ExtractPiece(board.Get(move.FromCol, move.FromRank))
	if piece == chess.Pawn {
		return move
	}

	resolved := *move
	resolved.PieceToMove = piece
	resolved.Class = chess.PieceMove
	if piece == chess.King {
		if isCoordinateCastle(board, move, true) {
			resolved.Class = chess.KingsideCastle
		} else if isCoordinateCastle(board, move, false) {
			resolved.Class = chess.QueensideCastle
		}
	}
	return &resolved
}

// isCoordinateCastle reports whether a king move is castling to the given side. The
// king moves two files from the e file, or in Chess960 to its own castling rook.
func isCoordinateCastle(board *chess.Board, move *chess.Move, kingside bool) bool {
	rank, kingCol, rookCol := CastlingSquares(board, kingside)
	if move.FromCol != kingCol || move.FromRank != rank || move.ToRank != rank {
		return false
	}
	toCol := chess.Col('g')
	if !kingside {
		toCol = 'c'
	}
	return move.ToCol == rookCol || (kingCol == 'e' && move.ToCol == toCol)
}

// CapturedPiece returns the type of the piece that the move captures.
// It returns chess.Empty if the move is not a capture. The board must show the
// position before the move.
func CapturedPiece(board *chess.Board, move *chess.Move) chess.Piece {
	move = ResolveMove(board, move)
	switch move.Class {
	case chess.KingsideCastle, chess.QueensideCastle, chess.NullMove:
		return chess.Empty
	case chess.EnPassantPawnMove:
		return chess.Pawn
	}

	target := board.Get(move.ToCol, move.ToRank)
	if target != chess.Empty && target != chess.Off {
		return chess.ExtractPiece(target)
	}
	if move.Class == chess.PawnMove && isEnPassantCapture(board, move.FromCol, move.ToCol, move.ToRank) {
		return chess.Pawn
	}
	return chess.Empty
}

// isEnPassantCapture reports whether a pawn move from fromCol to the given
// square captures en passant. A fromCol of 0 means a move without a capture.
func isEnPassantCapture(board *chess.Board, fromCol chess.Col, toCol chess.Col, toRank chess.Rank) bool {
	return board.EnPassant && fromCol != 0 && fromCol != toCol &&
		toCol == board.EPCol && toRank == board.EPRank
}

// IsLegalMove reports whether the side to move can make the move under the
// rules of chess. A null move is accepted, because PGN annotations use it. An
// ambiguous move is not legal.
func IsLegalMove(board *chess.Board, move *chess.Move) bool {
	if move == nil {
		return false
	}

	move = ResolveMove(board, move)
	switch move.Class {
	case chess.NullMove:
		return true
	case chess.KingsideCastle:
		return isLegalCastle(board, true)
	case chess.QueensideCastle:
		return isLegalCastle(board, false)
	case chess.PawnMove, chess.PawnMoveWithPromotion, chess.EnPassantPawnMove:
		return isLegalPawnMove(board, move)
	case chess.PieceMove:
		return isLegalPieceMove(board, move)
	default:
		return false
	}
}

// isLegalPieceMove checks a move of a king, queen, rook, bishop or knight.
func isLegalPieceMove(board *chess.Board, move *chess.Move) bool {
	colour := board.ToMove
	if !isOnBoard(move.ToCol, move.ToRank) || isOwnPiece(board, move.ToCol, move.ToRank, colour) {
		return false
	}

	fromCol, fromRank := move.FromCol, move.FromRank
	if fromCol == 0 || fromRank == 0 {
		var ambiguous bool
		if fromCol, fromRank, ambiguous = findPieceSource(board, move, colour); ambiguous {
			return false
		}
	}
	if fromCol == 0 || board.Get(fromCol, fromRank) != chess.MakeColouredPiece(colour, move.PieceToMove) {
		return false
	}
	return canPieceMove(board, move.PieceToMove, fromCol, fromRank, move.ToCol, move.ToRank) &&
		tryMove(board, fromCol, fromRank, move.ToCol, move.ToRank, colour)
}

// isLegalPawnMove checks a pawn move.
func isLegalPawnMove(board *chess.Board, move *chess.Move) bool {
	colour := board.ToMove
	toCol, toRank := move.ToCol, move.ToRank
	if !isOnBoard(toCol, toRank) {
		return false
	}

	// A pawn must promote on the last rank, and on no other rank.
	isLastRank := (colour == chess.White && toRank == '8') || (colour == chess.Black && toRank == '1')
	if isLastRank != (move.Class == chess.PawnMoveWithPromotion) {
		return false
	}
	if isLastRank && (move.PromotedPiece == chess.King || move.PromotedPiece == chess.Pawn) {
		return false
	}

	fromCol, fromRank := FindSource(board, move)
	if fromCol == 0 || board.Get(fromCol, fromRank) != chess.MakeColouredPiece(colour, chess.Pawn) {
		return false
	}
	return pawnReaches(board, fromCol, fromRank, toCol, toRank, colour) &&
		tryMove(board, fromCol, fromRank, toCol, toRank, colour)
}

// pawnReaches reports whether a pawn can move between the squares. It does not
// examine the safety of the king.
func pawnReaches(board *chess.Board, fromCol chess.Col, fromRank chess.Rank, toCol chess.Col, toRank chess.Rank, colour chess.Colour) bool {
	direction := chess.ColourOffset(colour)
	steps := (int(toRank) - int(fromRank)) * direction
	target := board.Get(toCol, toRank)

	if fromCol != toCol {
		if steps != 1 || abs(int(toCol)-int(fromCol)) != 1 {
			return false
		}
		if target == chess.Empty {
			return isEnPassantCapture(board, fromCol, toCol, toRank)
		}
		return !isOwnPiece(board, toCol, toRank, colour)
	}

	if target != chess.Empty {
		return false
	}
	if steps == 2 {
		isStartRank := (colour == chess.White && fromRank == '2') || (colour == chess.Black && fromRank == '7')
		return isStartRank && board.Get(fromCol, chess.Rank(int(fromRank)+direction)) == chess.Empty
	}
	return steps == 1
}

// isLegalCastle checks a castling move. It also supports the Chess960 rules,
// where the king and the rook can start on other files.
func isLegalCastle(board *chess.Board, kingside bool) bool {
	colour := board.ToMove
	rank, kingCol, rookCol, queenSideRook := getCastlingInfo(board, colour)
	kingToCol, rookToCol := chess.Col('g'), chess.Col('f')
	if !kingside {
		rookCol = queenSideRook
		kingToCol, rookToCol = 'c', 'd'
	}

	// The castling right includes the condition that king and rook did not move.
	if rookCol == 0 ||
		board.Get(kingCol, rank) != chess.MakeColouredPiece(colour, chess.King) ||
		board.Get(rookCol, rank) != chess.MakeColouredPiece(colour, chess.Rook) {
		return false
	}

	// All squares that the king and the rook cross must be empty.
	first := min(kingCol, rookCol, kingToCol, rookToCol)
	last := max(kingCol, rookCol, kingToCol, rookToCol)
	for col := first; col <= last; col++ {
		if col != kingCol && col != rookCol && board.Get(col, rank) != chess.Empty {
			return false
		}
	}

	// The king must not start on, cross, or reach an attacked square.
	for col := min(kingCol, kingToCol); col <= max(kingCol, kingToCol); col++ {
		if isSquareAttacked(board, col, rank, colour.Opposite()) {
			return false
		}
	}

	// In Chess960 the rook can uncover an attack on the king when it moves.
	after := board.Copy()
	return applyCastle(after, kingside) && !IsInCheck(after, colour)
}

// isOwnPiece reports whether a piece of the given colour is on the square.
func isOwnPiece(board *chess.Board, col chess.Col, rank chess.Rank, colour chess.Colour) bool {
	piece := board.Get(col, rank)
	return piece != chess.Empty && piece != chess.Off && chess.ExtractColour(piece) == colour
}
