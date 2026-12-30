// Package engine provides chess move validation and board manipulation.
package engine

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/lgbarn/pgn-extract-go/internal/chess"
	"github.com/lgbarn/pgn-extract-go/internal/errors"
)

// InitialFEN is the FEN string for the standard starting position.
const InitialFEN = "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1"

// SAN piece characters for FEN strings (always English).
var sanPieceChars = map[chess.Piece]byte{
	chess.Pawn:   'P',
	chess.Knight: 'N',
	chess.Bishop: 'B',
	chess.Rook:   'R',
	chess.Queen:  'Q',
	chess.King:   'K',
}

// ConvertFENCharToPiece converts a FEN character to a piece type.
func ConvertFENCharToPiece(c byte) chess.Piece {
	switch c {
	case 'K', 'k':
		return chess.King
	case 'Q', 'q':
		return chess.Queen
	case 'R', 'r':
		return chess.Rook
	case 'N', 'n':
		return chess.Knight
	case 'B', 'b':
		return chess.Bishop
	case 'P', 'p':
		return chess.Pawn
	default:
		return chess.Empty
	}
}

// SANPieceLetter returns the SAN letter for a piece.
func SANPieceLetter(piece chess.Piece) byte {
	if c, ok := sanPieceChars[piece]; ok {
		return c
	}
	return '?'
}

// ColouredPieceToSANLetter returns the SAN letter for a coloured piece.
func ColouredPieceToSANLetter(colouredPiece chess.Piece) byte {
	piece := chess.ExtractPiece(colouredPiece)
	letter := SANPieceLetter(piece)
	if chess.ExtractColour(colouredPiece) == chess.Black {
		letter = byte(unicode.ToLower(rune(letter)))
	}
	return letter
}

// NewBoardFromFEN creates a board from a FEN string.
func NewBoardFromFEN(fen string) (*chess.Board, error) {
	parts := strings.Fields(fen)
	if len(parts) < 1 {
		return nil, fmt.Errorf("empty FEN string: %w", errors.ErrInvalidFEN)
	}

	board := chess.NewBoard()

	if err := parsePiecePositions(board, parts[0]); err != nil {
		return nil, err
	}

	if err := parseSideToMove(board, parts); err != nil {
		return nil, err
	}

	parseCastlingRights(board, parts)
	parseEnPassant(board, parts)
	parseClocks(board, parts)

	return board, nil
}

// parsePiecePositions parses the piece placement field of a FEN string.
func parsePiecePositions(board *chess.Board, positions string) error {
	ranks := strings.Split(positions, "/")
	if len(ranks) != chess.BoardSize {
		return fmt.Errorf("%d ranks instead of %d: %w", len(ranks), chess.BoardSize, errors.ErrInvalidFEN)
	}
	for i, squares := range ranks {
		if err := parseRank(board, chess.ToRank(chess.Hedge+chess.BoardSize-1-i), squares); err != nil {
			return err
		}
	}
	return nil
}

// parseRank parses the squares of one rank from the piece placement field.
func parseRank(board *chess.Board, rank chess.Rank, squares string) error {
	col := 0
	for i, c := range squares {
		if c >= '1' && c <= '8' {
			col += int(c - '0')
			continue
		}
		piece := ConvertFENCharToPiece(squares[i])
		if piece == chess.Empty {
			return fmt.Errorf("invalid piece character: %q: %w", c, errors.ErrInvalidFEN)
		}
		if col < chess.BoardSize {
			colour := chess.White
			if unicode.IsLower(c) {
				colour = chess.Black
			}
			placePiece(board, chess.ToCol(chess.Hedge+col), rank, colour, piece)
		}
		col++
	}
	if col != chess.BoardSize {
		return fmt.Errorf("rank %c does not have %d squares: %w", rank, chess.BoardSize, errors.ErrInvalidFEN)
	}
	return nil
}

// placePiece puts a piece on the board and records the square of a king.
func placePiece(board *chess.Board, col chess.Col, rank chess.Rank, colour chess.Colour, piece chess.Piece) {
	board.Set(col, rank, chess.MakeColouredPiece(colour, piece))
	switch {
	case piece != chess.King:
	case colour == chess.White:
		board.WKingCol, board.WKingRank = col, rank
	default:
		board.BKingCol, board.BKingRank = col, rank
	}
}

// parseSideToMove parses the side to move field.
func parseSideToMove(board *chess.Board, parts []string) error {
	if len(parts) < 2 {
		return nil
	}
	switch parts[1] {
	case "w":
		board.ToMove = chess.White
	case "b":
		board.ToMove = chess.Black
	default:
		return fmt.Errorf("invalid side to move: %q: %w", parts[1], errors.ErrInvalidFEN)
	}
	return nil
}

// parseCastlingRights parses the castling availability field.
func parseCastlingRights(board *chess.Board, parts []string) {
	board.WKingCastle = 0
	board.WQueenCastle = 0
	board.BKingCastle = 0
	board.BQueenCastle = 0

	if len(parts) < 3 || parts[2] == "-" {
		return
	}

	for _, c := range parts[2] {
		switch c {
		case 'K':
			board.WKingCastle = outermostRook(board, chess.White, true)
		case 'Q':
			board.WQueenCastle = outermostRook(board, chess.White, false)
		case 'k':
			board.BKingCastle = outermostRook(board, chess.Black, true)
		case 'q':
			board.BQueenCastle = outermostRook(board, chess.Black, false)
		default:
			// Chess960 notation - column letter
			parseCastling960(board, c)
		}
	}
}

// outermostRook returns the file of the rook that the letter K, Q, k or q names. As in
// X-FEN, that is the rook nearest to the corner. It returns the corner file if there is no rook.
func outermostRook(board *chess.Board, colour chess.Colour, kingside bool) chess.Col {
	rank, kingCol, _, _ := getCastlingInfo(board, colour)
	rook := chess.MakeColouredPiece(colour, chess.Rook)
	if kingside {
		for col := chess.Col('h'); col >= 'a' && col > kingCol; col-- {
			if board.Get(col, rank) == rook {
				return col
			}
		}
		return 'h'
	}
	for col := chess.Col('a'); col < kingCol; col++ {
		if board.Get(col, rank) == rook {
			return col
		}
	}
	return 'a'
}

// parseCastling960 handles Chess960 castling notation.
func parseCastling960(board *chess.Board, c rune) {
	if c >= 'A' && c <= 'H' {
		col := chess.Col(unicode.ToLower(c))
		if col > board.WKingCol {
			board.WKingCastle = col
		} else {
			board.WQueenCastle = col
		}
	} else if c >= 'a' && c <= 'h' {
		col := chess.Col(c)
		if col > board.BKingCol {
			board.BKingCastle = col
		} else {
			board.BQueenCastle = col
		}
	}
}

// parseEnPassant parses the en passant target square field.
func parseEnPassant(board *chess.Board, parts []string) {
	board.EnPassant = false
	if len(parts) < 4 || parts[3] == "-" || len(parts[3]) != 2 {
		return
	}
	col := chess.Col(parts[3][0])
	rank := chess.Rank(parts[3][1])
	if col < 'a' || col > 'h' || (rank != '3' && rank != '6') {
		return
	}
	board.EnPassant = true
	board.EPCol = col
	board.EPRank = rank
}

// parseClocks parses the halfmove clock and fullmove number fields.
func parseClocks(board *chess.Board, parts []string) {
	if len(parts) >= 5 {
		fmt.Sscanf(parts[4], "%d", &board.HalfmoveClock) //nolint:gosec // G104: default 0 is acceptable
	}
	if len(parts) >= 6 {
		fmt.Sscanf(parts[5], "%d", &board.MoveNumber) //nolint:gosec // G104: default 0 is acceptable
	}
}

// BoardToFEN converts a board to a FEN string.
func BoardToFEN(board *chess.Board) string {
	return FENForm{}.Write(board)
}

// FENForm selects the form of a FEN. The zero value is the usual form.
type FENForm struct {
	// RookFiles gives the castling rights as the files of the rooks, such as HAha for KQkq.
	// This form has the name Shredder-FEN.
	RookFiles bool
	// LegalEnPassant leaves out the en passant square if no pawn can capture there.
	LegalEnPassant bool
}

// Write converts a board to a FEN string of this form.
func (form FENForm) Write(board *chess.Board) string {
	var sb strings.Builder

	writePiecePositions(&sb, board)
	sb.WriteByte(' ')
	writeSideToMove(&sb, board)
	sb.WriteByte(' ')
	writeCastlingRights(&sb, board, form.RookFiles)
	sb.WriteByte(' ')
	writeEnPassant(&sb, board, form.LegalEnPassant)
	sb.WriteByte(' ')
	fmt.Fprintf(&sb, "%d %d", board.HalfmoveClock, board.MoveNumber)

	return sb.String()
}

// writePiecePositions writes the piece placement to the builder.
func writePiecePositions(sb *strings.Builder, board *chess.Board) {
	for rank := chess.Rank('8'); rank >= '1'; rank-- {
		emptyCount := 0
		for col := chess.Col('a'); col <= 'h'; col++ {
			piece := board.Get(col, rank)
			if piece == chess.Empty {
				emptyCount++
				continue
			}
			if emptyCount > 0 {
				sb.WriteByte(byte('0' + emptyCount))
				emptyCount = 0
			}
			sb.WriteByte(ColouredPieceToSANLetter(piece))
		}
		if emptyCount > 0 {
			sb.WriteByte(byte('0' + emptyCount))
		}
		if rank > '1' {
			sb.WriteByte('/')
		}
	}
}

// writeSideToMove writes the side to move to the builder.
func writeSideToMove(sb *strings.Builder, board *chess.Board) {
	if board.ToMove == chess.White {
		sb.WriteByte('w')
	} else {
		sb.WriteByte('b')
	}
}

// writeCastlingRights writes the castling availability to the builder. As in X-FEN, it
// writes the file of the rook if the letters K, Q, k and q would name a different rook, or
// for each rook if rookFiles is true.
func writeCastlingRights(sb *strings.Builder, board *chess.Board, rookFiles bool) {
	hasCastling := false
	for _, colour := range []chess.Colour{chess.White, chess.Black} {
		_, _, kingSideRook, queenSideRook := getCastlingInfo(board, colour)
		letters, firstFile := "KQ", byte('A')
		if colour == chess.Black {
			letters, firstFile = "kq", 'a'
		}
		for i, rookCol := range []chess.Col{kingSideRook, queenSideRook} {
			if rookCol == 0 {
				continue
			}
			hasCastling = true
			if !rookFiles && rookCol == outermostRook(board, colour, i == 0) {
				sb.WriteByte(letters[i])
			} else {
				sb.WriteByte(byte(rookCol-'a') + firstFile)
			}
		}
	}
	if !hasCastling {
		sb.WriteByte('-')
	}
}

// writeEnPassant writes the en passant target square to the builder. With onlyLegal, it
// leaves out a square where no pawn can capture.
func writeEnPassant(sb *strings.Builder, board *chess.Board, onlyLegal bool) {
	if board.EnPassant && (!onlyLegal || canCaptureEnPassant(board)) {
		sb.WriteByte(byte(board.EPCol))
		sb.WriteByte(byte(board.EPRank))
	} else {
		sb.WriteByte('-')
	}
}

// canCaptureEnPassant reports whether a pawn can legally capture on the en passant square.
func canCaptureEnPassant(board *chess.Board) bool {
	pawn := chess.MakeColouredPiece(board.ToMove, chess.Pawn)
	fromRank := board.EPRank - 1
	if board.ToMove == chess.Black {
		fromRank = board.EPRank + 1
	}
	for _, fromCol := range []chess.Col{board.EPCol - 1, board.EPCol + 1} {
		if board.Get(fromCol, fromRank) == pawn && tryMove(board, fromCol, fromRank, board.EPCol, board.EPRank, board.ToMove) {
			return true
		}
	}
	return false
}

// MustBoardFromFEN creates a board from a FEN string, panicking on error.
// Use only with known-valid FEN constants (e.g., InitialFEN).
func MustBoardFromFEN(fen string) *chess.Board {
	board, err := NewBoardFromFEN(fen)
	if err != nil {
		panic(fmt.Sprintf("MustBoardFromFEN: invalid FEN %q: %v", fen, err))
	}
	return board
}

// cachedInitialBoard holds the pre-parsed initial position as a value.
// Board is a pure value type (fixed arrays + scalars, no pointers/slices),
// so assignment copies it fully.
var cachedInitialBoard = *MustBoardFromFEN(InitialFEN)

// NewInitialBoard creates a board with the standard starting position.
// Returns a fresh copy each time since callers mutate the board.
func NewInitialBoard() *chess.Board {
	b := cachedInitialBoard // value copy
	return &b
}

// CheckSideToMove returns an error if the side that is not to move is in check. No legal move
// leads to such a position.
func CheckSideToMove(board *chess.Board) error {
	if IsInCheck(board, board.ToMove.Opposite()) {
		return fmt.Errorf("the side that is not to move is in check")
	}
	return nil
}

// NewBoardForGame creates a board for a game, using FEN tag if present.
// Falls back to initial position if FEN is missing or invalid.
func NewBoardForGame(game *chess.Game) *chess.Board {
	if fen, ok := game.Tags["FEN"]; ok {
		if board, err := NewBoardFromFEN(fen); err == nil {
			return board
		}
	}
	return NewInitialBoard()
}
