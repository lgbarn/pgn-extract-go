package processing

import (
	"slices"
	"strings"

	"github.com/lgbarn/pgn-extract-go/internal/chess"
	"github.com/lgbarn/pgn-extract-go/internal/engine"
	"github.com/lgbarn/pgn-extract-go/internal/parser"
)

// ConvertToSAN rewrites the legal moves that have another notation, such as g1f3, Sf3 or
// OO, so that the program handles them like the same moves in SAN.
func ConvertToSAN(game *chess.Game) {
	if hasOtherNotation(game.Moves) {
		convertLineToSAN(engine.NewBoardForGame(game), game.Moves)
	}
}

// hasOtherNotation reports whether a move or a move in a variation needs the conversion.
func hasOtherNotation(moves *chess.Move) bool {
	for move := moves; move != nil; move = move.Next {
		if needsConversion(move.Text) {
			return true
		}
		for _, variation := range move.Variations {
			if hasOtherNotation(variation.Moves) {
				return true
			}
		}
	}
	return false
}

// convertLineToSAN converts a move list and its variations. The board shows the position
// before the first move, and the function changes it.
func convertLineToSAN(board *chess.Board, moves *chess.Move) {
	for move := moves; move != nil; move = move.Next {
		for _, variation := range move.Variations {
			convertLineToSAN(board.Copy(), variation.Moves)
		}
		if needsConversion(move.Text) && engine.IsLegalMove(board, move) {
			setSAN(move, engine.SAN(board, move))
		}
		if !engine.ApplyMove(board, move) {
			return
		}
	}
}

// setSAN changes the notation of a move. It keeps a text that differs only in the check
// symbol.
func setSAN(move *chess.Move, text string) {
	if strings.TrimRight(move.Text, "+#") == strings.TrimRight(text, "+#") {
		return
	}
	san := parser.DecodeMove(text)
	if move.SourceText == "" {
		move.SourceText = move.Text
	}
	move.Text, move.Class = san.Text, san.Class
	move.PieceToMove, move.PromotedPiece = san.PieceToMove, san.PromotedPiece
	move.FromCol, move.FromRank = san.FromCol, san.FromRank
	move.ToCol, move.ToRank = san.ToCol, san.ToRank
}

// needsConversion reports whether a move text is not SAN, or is SAN only in some positions:
// SAN for Ngf3 is Nf3 if no other knight can go there, and bxc6 can be the move of a
// bishop with a small letter.
func needsConversion(text string) bool {
	source, ok := sanSource(text)
	isPawnMove := ok && isFile(text[0])
	return !ok || source == "b" || (source != "" && !isPawnMove)
}

// IsSAN reports whether a move text has the form of SAN.
func IsSAN(text string) bool {
	_, ok := sanSource(text)
	return ok
}

// sanSource returns the file, the rank or the square that a SAN text names before the
// target square, such as g for Ngf3 and e for exd5. It returns false if the text does not
// have the form of SAN.
func sanSource(text string) (string, bool) {
	text = strings.TrimRight(text, "+#")
	switch text {
	case "O-O", "O-O-O", chess.NullMoveString:
		return "", true
	}

	text, promotion, isPromotion := strings.Cut(text, "=")
	if isPromotion && (len(promotion) != 1 || !strings.Contains("QRBN", promotion)) {
		return "", false
	}
	target := len(text) - 2
	if target < 0 || !isFile(text[target]) || !isRank(text[target+1]) {
		return "", false
	}

	source, isCapture := strings.CutSuffix(text[:target], "x")
	if source == "" {
		return "", !isCapture
	}
	if isFile(source[0]) {
		return source, isCapture && len(source) == 1
	}
	if isPromotion || !strings.Contains("KQRBN", source[:1]) {
		return "", false
	}
	source = source[1:]
	switch len(source) {
	case 0:
		return "", true
	case 1:
		return source, isFile(source[0]) || isRank(source[0])
	default:
		return source, len(source) == 2 && isFile(source[0]) && isRank(source[1])
	}
}

func isFile(c byte) bool { return c >= chess.FirstCol && c <= chess.LastCol }

func isRank(c byte) bool { return c >= chess.FirstRank && c <= chess.LastRank }

// RemoveIllegalVariations removes each variation that has an illegal move, and returns
// the number of removed variations. The main line must be legal.
func RemoveIllegalVariations(game *chess.Game) int {
	return removeIllegalVariations(engine.NewBoardForGame(game), game.Moves)
}

func removeIllegalVariations(board *chess.Board, moves *chess.Move) int {
	removed := 0
	for move := moves; move != nil; move = move.Next {
		count := len(move.Variations)
		move.Variations = slices.DeleteFunc(move.Variations, func(variation *chess.Variation) bool {
			return !isLegalLine(board.Copy(), variation.Moves)
		})
		removed += count - len(move.Variations)
		for _, variation := range move.Variations {
			removed += removeIllegalVariations(board.Copy(), variation.Moves)
		}
		engine.ApplyMove(board, move)
	}
	return removed
}

// isLegalLine reports whether all moves of a line are legal. It changes the board.
func isLegalLine(board *chess.Board, moves *chess.Move) bool {
	for move := moves; move != nil; move = move.Next {
		if !engine.IsLegalMove(board, move) || !engine.ApplyMove(board, move) {
			return false
		}
	}
	return true
}
