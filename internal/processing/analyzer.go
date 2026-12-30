// Package processing provides game analysis, validation, and processing logic.
package processing

import (
	"fmt"
	"iter"
	"maps"
	"math"
	"slices"

	"github.com/lgbarn/pgn-extract-go/internal/chess"
	"github.com/lgbarn/pgn-extract-go/internal/engine"
	"github.com/lgbarn/pgn-extract-go/internal/hashing"
)

// GameAnalysis holds analysis results from replaying a game.
type GameAnalysis struct {
	FinalBoard        *chess.Board
	HasFiftyMoveRule  bool
	HasRepetition     bool
	HasUnderpromotion bool
	Positions         []uint64 // Zobrist hashes for repetition detection
	DrawPositions     []DrawPosition

	// Extended draw rule detection
	Has75MoveRule           bool
	Has5FoldRepetition      bool
	HasInsufficientMaterial bool
	HasMaterialOdds         bool
}

// DrawPosition is a position after 50 moves without a capture or pawn move, or a position
// that occurs for the third time or more often.
type DrawPosition struct {
	Move  *chess.Move // the last move before the position
	Board *chess.Board
	Count int // how often the position occurred
}

// FiftyMoveTriggered returns true if the game triggered the fifty-move rule.
func (ga *GameAnalysis) FiftyMoveTriggered() bool {
	return ga.HasFiftyMoveRule
}

// RepetitionDetected returns true if the game has a threefold repetition.
func (ga *GameAnalysis) RepetitionDetected() bool {
	return ga.HasRepetition
}

// UnderpromotionFound returns true if any pawn promoted to non-queen.
func (ga *GameAnalysis) UnderpromotionFound() bool {
	return ga.HasUnderpromotion
}

// ValidationResult holds the result of game validation.
type ValidationResult struct {
	Valid       bool
	ErrorPly    int
	ErrorMsg    string
	ParseErrors []string
}

// AnalyzeGame replays a game and analyzes it for various features.
func AnalyzeGame(game *chess.Game) (*chess.Board, *GameAnalysis) {
	board := engine.NewBoardForGame(game)
	analysis := &GameAnalysis{}

	// Check for material odds (non-standard starting position)
	if game.FEN() != "" {
		analysis.HasMaterialOdds = engine.CheckMaterialOdds(game)
	}

	posHash := hashing.GenerateZobristHash(board)
	analysis.Positions = append(analysis.Positions, posHash)
	positionCount := map[uint64]int{posHash: 1}
	sequence := addToSequence(0, posHash)

	for move := game.Moves; move != nil; move = move.Next {
		if !engine.ApplyMove(board, move) {
			break
		}

		// 50-move rule (100 half-moves)
		if board.HalfmoveClock >= 100 {
			analysis.HasFiftyMoveRule = true
		}

		// 75-move rule (150 half-moves - automatic draw)
		if board.HalfmoveClock >= 150 {
			analysis.Has75MoveRule = true
		}

		if isUnderpromotion(move) {
			analysis.HasUnderpromotion = true
		}

		posHash = hashing.GenerateZobristHash(board)
		analysis.Positions = append(analysis.Positions, posHash)
		positionCount[posHash]++
		sequence = addToSequence(sequence, posHash)

		if board.HalfmoveClock >= 100 || positionCount[posHash] >= 3 {
			analysis.DrawPositions = append(analysis.DrawPositions, DrawPosition{Move: move, Board: board.Copy(), Count: positionCount[posHash]})
		}

		// 3-fold repetition
		if positionCount[posHash] >= 3 {
			analysis.HasRepetition = true
		}

		// 5-fold repetition (automatic draw)
		if positionCount[posHash] >= 5 {
			analysis.Has5FoldRepetition = true
		}
	}

	// Check for insufficient material at final position
	analysis.HasInsufficientMaterial = engine.HasInsufficientMaterial(board)

	analysis.FinalBoard = board
	game.CumulativeHashValue = sequence
	return board, analysis
}

// addToSequence adds the hash of the next position to the hash of a position
// sequence. The result depends on the order of the positions.
func addToSequence(sequence chess.HashCode, position uint64) chess.HashCode {
	const prime = 1099511628211 // 64-bit FNV prime
	return (sequence ^ chess.HashCode(position)) * prime
}

// isUnderpromotion reports whether move promotes a pawn to a piece other than a queen.
func isUnderpromotion(move *chess.Move) bool {
	if move.Class != chess.PawnMoveWithPromotion {
		return false
	}
	switch move.PromotedPiece {
	case chess.Knight, chess.Bishop, chess.Rook:
		return true
	default:
		return false
	}
}

// ReplayGame replays a game from the initial position to get the final board state.
// It stores the hash of the position sequence in the game.
func ReplayGame(game *chess.Game) *chess.Board {
	board := engine.NewBoardForGame(game)
	sequence := addToSequence(0, hashing.GenerateZobristHash(board))

	for move := game.Moves; move != nil; move = move.Next {
		if !engine.ApplyMove(board, move) {
			break
		}
		sequence = addToSequence(sequence, hashing.GenerateZobristHash(board))
	}

	game.CumulativeHashValue = sequence
	return board
}

// ValidateGame checks the tags and the main line of a game. ParseErrors holds the
// syntax problems that the parser recorded and the tag problems found here. Valid
// is false when the FEN tag is invalid or a move is illegal or ambiguous. ErrorPly is then the
// ply of that move, or 0 for the FEN tag.
func ValidateGame(game *chess.Game) *ValidationResult {
	result := &ValidationResult{Valid: true, ParseErrors: slices.Clone(game.ParseErrors)}

	// Check for missing required tags
	requiredTags := []string{"Event", "Site", "Date", "Round", "White", "Black", "Result"}
	for _, tag := range requiredTags {
		if game.GetTag(tag) == "" {
			result.ParseErrors = append(result.ParseErrors, fmt.Sprintf("missing required tag: %s", tag))
		}
	}

	resultTag := game.GetTag("Result")
	if resultTag != "" && !isValidResult(resultTag) {
		result.ParseErrors = append(result.ParseErrors, fmt.Sprintf("invalid result: %q", resultTag))
	}

	// Replay game to validate moves
	board, err := startBoard(game)
	if err != nil {
		result.Valid = false
		result.ErrorMsg = err.Error()
		return result
	}

	plyCount := 0
	for move := game.Moves; move != nil; move = move.Next {
		plyCount++
		if !engine.IsLegalMove(board, move) || !engine.ApplyMove(board, move) {
			result.Valid = false
			result.ErrorPly = plyCount
			problem := "illegal"
			if engine.IsAmbiguousMove(board, move) {
				problem = "ambiguous"
			}
			result.ErrorMsg = fmt.Sprintf("%s move at ply %d: %s", problem, plyCount, move.Text)
			return result
		}
	}

	// Mark game as validated
	game.MovesChecked = true
	game.MovesOK = true

	return result
}

// startBoard returns a board with the start position of a game, or an error if the FEN tag is not
// valid.
func startBoard(game *chess.Game) (*chess.Board, error) {
	fen, hasFEN := game.Tags["FEN"]
	if !hasFEN {
		return engine.NewInitialBoard(), nil
	}
	board, err := engine.NewBoardFromFEN(fen)
	if err != nil {
		return nil, fmt.Errorf("invalid FEN: %q", fen)
	}
	if err := engine.CheckSideToMove(board); err != nil {
		return nil, fmt.Errorf("invalid FEN: %q: %w", fen, err)
	}
	return board, nil
}

// CountPlies counts the number of plies (half-moves) in a game.
func CountPlies(game *chess.Game) int {
	count := 0
	for move := game.Moves; move != nil; move = move.Next {
		count++
	}
	return count
}

// CountAllPlies counts the half-moves of a line and of all its variations.
func CountAllPlies(moves *chess.Move) int {
	count := 0
	for move := moves; move != nil; move = move.Next {
		count++
		for _, variation := range move.Variations {
			count += CountAllPlies(variation.Moves)
		}
	}
	return count
}

// HasComments checks if a game has any comments. It includes comments before the
// first move, comments attached to NAGs and comments in variations.
func HasComments(game *chess.Game) bool {
	return len(game.PrefixComment) > 0 || moveListHasComments(game.Moves)
}

// moveListHasComments checks a move list and its variations for comments.
func moveListHasComments(moves *chess.Move) bool {
	for move := moves; move != nil; move = move.Next {
		if move.HasComments() {
			return true
		}
		for _, nag := range move.NAGs {
			if len(nag.Comments) > 0 {
				return true
			}
		}
		for _, v := range move.Variations {
			if len(v.PrefixComment) > 0 || len(v.SuffixComment) > 0 || moveListHasComments(v.Moves) {
				return true
			}
		}
	}
	return false
}

// isValidResult checks if a result string is a valid PGN result.
func isValidResult(result string) bool {
	switch result {
	case "1-0", "0-1", "1/2-1/2", "*":
		return true
	default:
		return false
	}
}

// SplitVariations splits a game with variations into multiple games.
// It gives the main line game, then a game for each variation to the depth: 1 for the
// variations of the main line, 2 also for the variations in them, and 0 for all variations.
// Each split game is a copy with the same header tags as the original, except the result of
// a variation. It repeats the moves before the variation, so the caller must not collect the
// games of a large input.
func SplitVariations(game *chess.Game, depth int) iter.Seq[*chess.Game] {
	if depth == 0 {
		depth = math.MaxInt
	}
	return func(yield func(*chess.Game) bool) {
		mainGame := copyGameHeaders(game)
		mainGame.PrefixComment = copyComments(game.PrefixComment)
		mainGame.Moves = copyMainLine(game.Moves)
		if yield(mainGame) {
			extractVariations(game.Moves, game, depth, yield, game.PrefixComment, nil)
		}
	}
}

// copyGameHeaders creates a new game with the tags, the line numbers and the file names of
// another game.
func copyGameHeaders(original *chess.Game) *chess.Game {
	newGame := chess.NewGame()
	maps.Copy(newGame.Tags, original.Tags)
	newGame.StartLine, newGame.EndLine = original.StartLine, original.EndLine
	newGame.SourceFile, newGame.FirstFile = original.SourceFile, original.FirstFile
	return newGame
}

// copyMainLine creates a copy of the main line moves (without variations).
func copyMainLine(moves *chess.Move) *chess.Move {
	if moves == nil {
		return nil
	}

	var head, tail *chess.Move
	for m := moves; m != nil; m = m.Next {
		newMove := copyMoveWithoutVariations(m)
		if head == nil {
			head = newMove
			tail = newMove
		} else {
			tail.Next = newMove
			newMove.Prev = tail
			tail = newMove
		}
	}
	return head
}

// copyMoveWithoutVariations copies a move without its variations. A comment after
// a variation belongs to the line that contains the variation, so it stays.
func copyMoveWithoutVariations(m *chess.Move) *chess.Move {
	newMove := chess.NewMove()
	newMove.Text = m.Text
	newMove.SourceText = m.SourceText
	newMove.Class = m.Class
	newMove.PieceToMove = m.PieceToMove
	newMove.PromotedPiece = m.PromotedPiece
	newMove.FromCol = m.FromCol
	newMove.FromRank = m.FromRank
	newMove.ToCol = m.ToCol
	newMove.ToRank = m.ToRank
	newMove.CapturedPiece = m.CapturedPiece
	newMove.TerminatingResult = m.TerminatingResult
	// Copy NAGs
	for _, nag := range m.NAGs {
		if nag != nil {
			newNag := &chess.NAG{
				Text: append([]string{}, nag.Text...),
			}
			for _, c := range nag.Comments {
				if c != nil {
					newNag.Comments = append(newNag.Comments, &chess.Comment{Text: c.Text})
				}
			}
			newMove.NAGs = append(newMove.NAGs, newNag)
		}
	}
	newMove.Comments = copyComments(m.Comments)
	for _, variation := range m.Variations {
		if variation != nil {
			newMove.Comments = append(newMove.Comments, copyComments(variation.SuffixComment)...)
		}
	}
	return newMove
}

// copyComments returns a copy of comments.
func copyComments(comments []*chess.Comment) []*chess.Comment {
	var copied []*chess.Comment
	for _, c := range comments {
		if c != nil {
			copied = append(copied, &chess.Comment{Text: c.Text})
		}
	}
	return copied
}

// extractVariations recursively extracts the variations to the depth, which is 1 or more,
// from a move list. start is the comments before the first move of the line, and prefix is the
// moves leading up to the current position. It returns false when yield stops the split.
func extractVariations(moves *chess.Move, original *chess.Game, depth int, yield func(*chess.Game) bool, start []*chess.Comment, prefix []*chess.Move) bool {
	for m := moves; m != nil; m = m.Next {
		// Check if this move has variations
		for _, variation := range m.Variations {
			if variation == nil || variation.Moves == nil {
				continue
			}

			// A comment before the variation comes after the last shared move, or
			// before the game if the variation replaces the first move. The copies
			// stop the calls from sharing storage.
			varStart, varPrefix := start, slices.Clone(prefix)
			if len(prefix) == 0 {
				varStart = slices.Concat(start, variation.PrefixComment)
			} else {
				last := copyMoveWithoutVariations(prefix[len(prefix)-1])
				last.Comments = append(last.Comments, copyComments(variation.PrefixComment)...)
				varPrefix[len(varPrefix)-1] = last
			}

			// Create a new game for this variation
			varGame := copyGameHeaders(original)
			varGame.PrefixComment = copyComments(varStart)

			// Build move list: prefix + variation moves
			var head, tail *chess.Move
			for _, pm := range varPrefix {
				newMove := copyMoveWithoutVariations(pm)
				if head == nil {
					head = newMove
					tail = newMove
				} else {
					tail.Next = newMove
					newMove.Prev = tail
					tail = newMove
				}
			}

			// Add the variation moves
			for vm := variation.Moves; vm != nil; vm = vm.Next {
				newMove := copyMoveWithoutVariations(vm)
				if head == nil {
					head = newMove
					tail = newMove
				} else {
					tail.Next = newMove
					newMove.Prev = tail
					tail = newMove
				}
			}

			varGame.Moves = head
			// The result of the game does not belong to the variation.
			varGame.Tags["Result"] = "*"
			if tail.TerminatingResult != "" {
				varGame.Tags["Result"] = tail.TerminatingResult
			}
			if !yield(varGame) {
				return false
			}

			// Recursively extract nested variations. The variation replaces m, so m
			// is not part of the prefix.
			if depth > 1 && !extractVariations(variation.Moves, original, depth-1, yield, varStart, varPrefix) {
				return false
			}
		}

		// Add current move to prefix for nested variations
		prefix = append(prefix, m)
	}
	return true
}
