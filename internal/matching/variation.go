// Package matching provides game filtering by tags and positions.
package matching

import (
	"bufio"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/lgbarn/pgn-extract-go/internal/chess"
	"github.com/lgbarn/pgn-extract-go/internal/engine"
	"github.com/lgbarn/pgn-extract-go/internal/parser"
	"github.com/lgbarn/pgn-extract-go/internal/processing"
)

// VariationMatcher matches games against move sequences.
type VariationMatcher struct {
	// Textual move sequences to match
	moveSequences [][]string
	// Positional variations (FEN positions to match in sequence)
	positionSequences [][]string
	// If true, match move sequences anywhere in the game (not just from the beginning)
	matchAnywhere bool
	// If true, match the moves only in the order of the sequence
	exactOrder bool
}

// NewVariationMatcher creates a new variation matcher.
func NewVariationMatcher() *VariationMatcher {
	return &VariationMatcher{}
}

// LoadFromFile loads move sequences from a file.
// Each line is a move sequence like: "1. e4 e5 2. Nf3"
func (vm *VariationMatcher) LoadFromFile(filename string) error {
	file, err := os.Open(filename) //nolint:gosec // G304: CLI tool opens user-specified files
	if err != nil {
		return err
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for lineNum := 1; scanner.Scan(); lineNum++ {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		// Parse move sequence
		moves := parseMoveSequence(line)
		if err := convertToSAN(moves); err != nil {
			return fmt.Errorf("line %d: %w", lineNum, err)
		}
		if len(moves) > 0 {
			vm.moveSequences = append(vm.moveSequences, moves)
		}
	}

	return scanner.Err()
}

// convertToSAN changes the moves to SAN, because the moves of the games are in SAN. The
// conversion needs the position, so it works only for a line from the start position.
func convertToSAN(moves []string) error {
	game := chess.NewGame()
	for _, text := range moves {
		move := parser.DecodeMove(normalizeMove(text))
		if move.Class == chess.UnknownMove {
			return fmt.Errorf("%q is not a move", text)
		}
		game.AppendMove(move)
	}
	processing.ConvertToSAN(game)
	for i, move := 0, game.Moves; move != nil; i, move = i+1, move.Next {
		if !processing.IsSAN(move.Text) {
			return fmt.Errorf("%q is not in SAN, and the line is not legal from the start position", moves[i])
		}
		moves[i] = move.Text
	}
	return nil
}

// LoadPositionalFromFile loads positional variations from a file.
// Each line is a FEN position.
func (vm *VariationMatcher) LoadPositionalFromFile(filename string) error {
	file, err := os.Open(filename) //nolint:gosec // G304: CLI tool opens user-specified files
	if err != nil {
		return err
	}
	defer file.Close()

	var currentSequence []string
	scanner := bufio.NewScanner(file)
	for lineNum := 1; scanner.Scan(); lineNum++ {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			// Empty line separates sequences
			if len(currentSequence) > 0 {
				vm.positionSequences = append(vm.positionSequences, currentSequence)
				currentSequence = nil
			}
			continue
		}
		if strings.HasPrefix(line, "#") {
			continue
		}

		if _, err := engine.NewBoardFromFEN(line); err != nil {
			return fmt.Errorf("line %d: %q: %w", lineNum, line, err)
		}
		currentSequence = append(currentSequence, line)
	}

	// Don't forget the last sequence
	if len(currentSequence) > 0 {
		vm.positionSequences = append(vm.positionSequences, currentSequence)
	}

	return scanner.Err()
}

// AddMoveSequence adds a move sequence to match.
func (vm *VariationMatcher) AddMoveSequence(moves []string) {
	vm.moveSequences = append(vm.moveSequences, moves)
}

// MatchGame checks if a game contains any of the move sequences or positions.
func (vm *VariationMatcher) MatchGame(game *chess.Game) bool {
	// Check textual move sequences
	for _, seq := range vm.moveSequences {
		if vm.matchMoveSequence(game, seq) {
			return true
		}
	}

	// Check positional sequences
	for _, seq := range vm.positionSequences {
		if vm.matchPositionSequence(game, seq) {
			return true
		}
	}

	return len(vm.moveSequences) == 0 && len(vm.positionSequences) == 0
}

// matchMoveSequence checks if the game starts with the move sequence, or contains
// it at any point when matchAnywhere is set.
func (vm *VariationMatcher) matchMoveSequence(game *chess.Game, seq []string) bool {
	if len(seq) == 0 {
		return true
	}

	for move := game.Moves; move != nil; move = move.Next {
		if vm.startsWithSequence(move, seq) {
			return true
		}
		if !vm.matchAnywhere {
			return false
		}
	}

	return false
}

// startsWithSequence reports whether the moves from move onward start with the moves of seq.
// Each side can make its moves in any order, unless exactOrder is set.
func (vm *VariationMatcher) startsWithSequence(move *chess.Move, seq []string) bool {
	left := slices.Clone(seq) // the elements from ply onward are not found yet
	for ply := range left {
		if move == nil {
			return false
		}
		text := normalizeMove(move.Text)
		found := ply
		for !vm.exactOrder && found+2 < len(left) && normalizeMove(left[found]) != text {
			found += 2 // the next move of the same side
		}
		if normalizeMove(left[found]) != text {
			return false
		}
		left[ply], left[found] = left[found], left[ply]
		move = move.Next
	}
	return true
}

// matchPositionSequence checks if the game passes through all positions in sequence.
func (vm *VariationMatcher) matchPositionSequence(game *chess.Game, seq []string) bool {
	if len(seq) == 0 {
		return true
	}

	board := engine.NewBoardForGame(game)
	seqIdx := 0

	// Check initial position
	if matchesFENPosition(board, seq[seqIdx]) {
		seqIdx++
		if seqIdx >= len(seq) {
			return true
		}
	}

	// Check after each move
	for move := game.Moves; move != nil; move = move.Next {
		if !engine.ApplyMove(board, move) {
			break
		}

		if matchesFENPosition(board, seq[seqIdx]) {
			seqIdx++
			if seqIdx >= len(seq) {
				return true
			}
		}
	}

	return false
}

// parseMoveSequence parses a line of moves into individual move texts.
func parseMoveSequence(line string) []string {
	var moves []string

	for part := range strings.FieldsSeq(line) {
		// Remove a move number with its dots ("1.", "1...", "1.e4", "...")
		if i := strings.LastIndexByte(part, '.'); i >= 0 && strings.Trim(part[:i], "0123456789.") == "" {
			part = part[i+1:]
		}
		if part != "" {
			moves = append(moves, part)
		}
	}

	return moves
}

// normalizeMove normalizes a move text for comparison.
func normalizeMove(text string) string {
	// Remove annotations, check symbols, etc.
	return strings.TrimRight(strings.TrimSpace(text), "+#!?")
}

// matchesFENPosition checks if the board matches a FEN position string.
// The FEN can be partial (just the piece placement).
func matchesFENPosition(board *chess.Board, fen string) bool {
	boardFEN := engine.BoardToFEN(board)

	// Compare just the piece placement part
	boardParts := strings.Split(boardFEN, " ")
	fenParts := strings.Split(fen, " ")

	if len(boardParts) == 0 || len(fenParts) == 0 {
		return false
	}

	return boardParts[0] == fenParts[0]
}

// HasCriteria returns true if any matching criteria are set.
func (vm *VariationMatcher) HasCriteria() bool {
	return len(vm.moveSequences) > 0 || len(vm.positionSequences) > 0
}

// SetMatchAnywhere enables matching move sequences anywhere in the game.
func (vm *VariationMatcher) SetMatchAnywhere(anywhere bool) {
	vm.matchAnywhere = anywhere
}

// SetExactOrder makes move sequences match only in their own move order.
func (vm *VariationMatcher) SetExactOrder(exact bool) {
	vm.exactOrder = exact
}

// Match implements GameMatcher interface.
func (vm *VariationMatcher) Match(game *chess.Game) bool {
	return vm.MatchGame(game)
}

// Name implements GameMatcher interface.
func (vm *VariationMatcher) Name() string {
	return "VariationMatcher"
}
