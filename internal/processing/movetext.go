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
	if last := lastOtherNotation(game.Moves); last != nil {
		convertLineToSAN(engine.NewBoardForGame(game), game.Moves, last)
	}
}

// lastOtherNotation returns the last move of a line that needs the conversion, or has a
// variation with such a move. It returns nil if there is none.
func lastOtherNotation(moves *chess.Move) *chess.Move {
	var last *chess.Move
	for move := moves; move != nil; move = move.Next {
		if needsConversion(move.Text) {
			last = move
			continue
		}
		for _, variation := range move.Variations {
			if lastOtherNotation(variation.Moves) != nil {
				last = move
				break
			}
		}
	}
	return last
}

// convertLineToSAN converts a line and its variations, up to the given last move. The board
// shows the position before the first move, and the function changes it.
func convertLineToSAN(board *chess.Board, moves, last *chess.Move) {
	for move := moves; move != nil; move = move.Next {
		for _, variation := range move.Variations {
			if lastInVariation := lastOtherNotation(variation.Moves); lastInVariation != nil {
				convertLineToSAN(board.Copy(), variation.Moves, lastInVariation)
			}
		}
		if needsConversion(move.Text) && engine.IsLegalMove(board, move) {
			setSAN(move, engine.SAN(board, move))
		}
		if move == last || !engine.ApplyMove(board, move) {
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

// CorrectSigns corrects the signs for a capture, a check and a mate in the legal moves of a game
// in SAN. A game with other rules or with an invalid start position keeps its signs.
func CorrectSigns(game *chess.Game) {
	board, err := startBoard(game)
	if err == nil && engine.HasStandardRules(game) {
		correctLineSigns(board, game.Moves)
	}
}

// correctLineSigns corrects a move list and its variations. The board shows the position before
// the first move, and the function changes it.
func correctLineSigns(board *chess.Board, moves *chess.Move) {
	for move := moves; move != nil; move = move.Next {
		for _, variation := range move.Variations {
			correctLineSigns(board.Copy(), variation.Moves)
		}
		if !engine.IsLegalMove(board, move) {
			return
		}
		isCapture := engine.CapturedPiece(board, move) != chess.Empty
		engine.ApplyMove(board, move)
		if move.Class != chess.NullMove {
			correctSigns(move, isCapture, engine.CheckSign(board))
		}
	}
}

// correctSigns changes the text of a legal move in SAN if its signs are not right. The capture sign
// can be wrong only for a piece, because a pawn does not go to another file without a capture.
func correctSigns(move *chess.Move, isCapture bool, checkSign string) {
	text := strings.TrimRight(move.Text, "+#")
	hasRightCapture := strings.Contains(text, "x") == isCapture
	if hasRightCapture && move.Text[len(text):] == checkSign {
		return
	}
	if !hasRightCapture {
		source, target := strings.TrimSuffix(text[:len(text)-2], "x"), text[len(text)-2:]
		if isCapture {
			source += "x"
		}
		text = source + target
	}
	if move.SourceText == "" {
		move.SourceText = move.Text
	}
	move.Text = text + checkSign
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
		variations := move.Variations
		move.Variations = nil
		for _, variation := range variations {
			if !isLegalLine(board.Copy(), variation.Moves) {
				removed++
				move.AppendCommentsAfter(variation.SuffixComment)
				continue
			}
			removed += removeIllegalVariations(board.Copy(), variation.Moves)
			move.Variations = append(move.Variations, variation)
		}
		engine.ApplyMove(board, move)
	}
	return removed
}

// CutIllegalMoves ends the main line and each variation before its first illegal move, and puts
// the texts of the other moves in a comment. It returns the number of lines that it changed.
func CutIllegalMoves(game *chess.Game) int {
	mainLine := &chess.Variation{PrefixComment: game.PrefixComment, Moves: game.Moves}
	count := cutLine(engine.NewBoardForGame(game), mainLine)
	game.PrefixComment, game.Moves = mainLine.PrefixComment, mainLine.Moves
	return count
}

// cutLine does the work of CutIllegalMoves for one line and its variations. The board shows the
// position before the first move, and the function changes it.
func cutLine(board *chess.Board, line *chess.Variation) int {
	count := 0
	var last *chess.Move // the last legal move
	for move := line.Moves; move != nil; last, move = move, move.Next {
		before := board
		if len(move.Variations) > 0 {
			before = board.Copy()
		}
		if engine.IsLegalMove(board, move) && engine.ApplyMove(board, move) {
			count += cutVariations(before, move)
			continue
		}

		var texts []string
		var result string
		for other := move; other != nil; other = other.Next {
			texts = append(texts, other.Text)
			result = other.TerminatingResult
		}
		rest := &chess.Comment{Text: strings.Join(texts, " ")}
		if last == nil {
			line.Moves = nil
			line.PrefixComment = append(line.PrefixComment, rest)
		} else {
			last.Next = nil
			last.TerminatingResult = result
			last.AppendCommentsAfter([]*chess.Comment{rest})
		}
		return count + 1
	}
	return count
}

// cutVariations does the work of CutIllegalMoves for the variations of a move. A variation that
// starts with an illegal move becomes a comment in parentheses. The board shows the position
// before the move.
func cutVariations(board *chess.Board, move *chess.Move) int {
	count := 0
	variations := move.Variations
	move.Variations = nil
	for _, variation := range variations {
		hadMoves := variation.Moves != nil
		count += cutLine(board.Copy(), variation)
		if hadMoves && variation.Moves == nil {
			rest := variation.PrefixComment[len(variation.PrefixComment)-1]
			rest.Text = "(" + rest.Text + ")"
			move.AppendCommentsAfter(slices.Concat(variation.PrefixComment, variation.SuffixComment))
			continue
		}
		move.Variations = append(move.Variations, variation)
	}
	return count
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
